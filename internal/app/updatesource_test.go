package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// fakeHosts answers the updater's requests: the body for a URL, or, for one
// it does not have, 404; "down" is a host that does not answer.
type fakeHosts struct {
	bodies map[string]string
	mu     sync.Mutex
	asked  []string
}

func (f *fakeHosts) RoundTrip(req *http.Request) (*http.Response, error) {
	url := req.URL.String()
	f.mu.Lock()
	f.asked = append(f.asked, url)
	f.mu.Unlock()
	body, ok := f.bodies[url]
	if body == "down" {
		return nil, errors.New("no answer")
	}
	resp := &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Request: req}
	if !ok {
		resp.StatusCode, resp.Status = http.StatusNotFound, "404 Not Found"
	}
	return resp, nil
}

func serveUpdates(t *testing.T, bodies map[string]string) *fakeHosts {
	t.Helper()
	hosts, old := &fakeHosts{bodies: bodies}, updateClient
	updateClient = &http.Client{Transport: hosts}
	t.Cleanup(func() { updateClient = old })
	return hosts
}

// The versions before GTK 4 read update-linux-<arch>.json for good: this
// one must not.
func TestManifestName(t *testing.T) {
	for _, c := range [][3]string{
		{"windows", "amd64", "update-windows-amd64.json"},
		{"darwin", "arm64", "update-darwin-arm64.json"},
		{"linux", "amd64", "update-linux-amd64-gtk4.json"},
		{"linux", "arm64", "update-linux-arm64-gtk4.json"},
	} {
		if got := manifestName(c[0], c[1]); got != c[2] {
			t.Errorf("manifestName(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestUpdateFeedTakesTheNewer(t *testing.T) {
	name := manifestName(runtime.GOOS, runtime.GOARCH)
	release, preview := releasesURL+"latest/download/"+name, releasesURL+"download/preview/"+name
	version := func(v string) string { return `{"version":"` + v + `"}` }
	for _, c := range []struct {
		name             string
		release, preview string // "" for none published
		previews         bool
		want             string // "" for an error
	}{
		{"the release alone", version("1.6.0"), version("1.6.1-preview.1"), false, version("1.6.0")},
		{"a newer preview", version("1.6.0"), version("1.6.1-preview.1"), true, version("1.6.1-preview.1")},
		{"an older preview", version("1.6.0"), version("1.6.0-preview.9"), true, version("1.6.0")},
		{"no preview yet", version("1.6.0"), "", true, version("1.6.0")},
		// Linux, until a release draws with GTK 4.
		{"no release yet", "", version("1.6.1-preview.1"), true, version("1.6.1-preview.1")},
		{"no release yet, nor asked for previews", "", version("1.6.1-preview.1"), false, ""},
		{"a preview that does not answer", version("1.6.0"), "down", true, ""},
		{"a release that does not answer", "down", version("1.6.1-preview.1"), true, ""},
		{"no manifest at all", version("1.6.0"), "<html>", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			bodies := map[string]string{}
			if c.release != "" {
				bodies[release] = c.release
			}
			if c.preview != "" {
				bodies[preview] = c.preview
			}
			serveUpdates(t, bodies)
			body, err := updateFeed{}.Manifest(context.Background(), c.previews)
			if err != nil {
				if c.want != "" {
					t.Fatal(err)
				}
				return
			}
			defer body.Close()
			if got, _ := io.ReadAll(body); string(got) != c.want {
				t.Errorf("the manifest is %q, want %q", got, c.want)
			}
		})
	}
}

func TestUpdateFeedMirrors(t *testing.T) {
	const url, a, b = releasesURL + "download/v1/x.tar.gz", "https://a.example/", "https://b.example/"
	const other = "https://elsewhere.example/x"
	for _, c := range []struct {
		name  string
		feed  updateFeed
		url   string
		has   map[string]string
		want  string // "" for an error
		asked []string
	}{
		{"GitHub first", updateFeed{mirrors: []string{a, b}}, url, map[string]string{url: "g", a + url: "a"}, "g", []string{url}},
		{"then the mirrors in turn", updateFeed{mirrors: []string{a, b}}, url, map[string]string{url: "down", b + url: "b"}, "b", []string{url, a + url, b + url}},
		{"a mirror alone", updateFeed{mirrors: []string{a}, only: true}, url, map[string]string{url: "g", a + url: "a"}, "a", []string{a + url}},
		{"GitHub alone", updateFeed{}, url, map[string]string{url: "down", a + url: "a"}, "", []string{url}},
		{"no mirror for others", updateFeed{mirrors: []string{a}, only: true}, other, map[string]string{other: "o"}, "o", []string{other}},
		{"none has it", updateFeed{mirrors: []string{a}}, url, nil, "", []string{url, a + url}},
	} {
		t.Run(c.name, func(t *testing.T) {
			hosts := serveUpdates(t, c.has)
			got := ""
			body, err := c.feed.Open(context.Background(), c.url)
			if err == nil {
				b, _ := io.ReadAll(body)
				body.Close()
				got = string(b)
			}
			if got != c.want || (err != nil) != (c.want == "") {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
			if !slices.Equal(hosts.asked, c.asked) {
				t.Errorf("asked %q, want %q", hosts.asked, c.asked)
			}
		})
	}
}

func TestFeedOf(t *testing.T) {
	if f := feedOf("github"); len(f.mirrors) != 0 || f.only {
		t.Errorf("GitHub's feed is %+v", f)
	}
	if f := feedOf(updateMirrors[0]); !slices.Equal(f.mirrors, updateMirrors[:1]) || !f.only {
		t.Errorf("a mirror's feed is %+v", f)
	}
	for _, source := range []string{"", "https://gone.example/"} {
		if f := feedOf(source); !slices.Equal(f.mirrors, updateMirrors) || f.only {
			t.Errorf("the feed of %q is %+v", source, f)
		}
	}
}
