package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

// releasesURL is where Cloudy's releases are.
const releasesURL = "https://github.com/Sarff11/cloudy-aidj/releases/"

// manifestName is the manifest of the updates for a system.
//
// Linux has two: update-linux-<arch>.json stays at the last Cloudy that
// runs on GTK 3, which every Cloudy before MyGo 1.0 reads, for the systems
// whose GTK 4 is older than 4.14 (Ubuntu 22.04, Debian 12); those since are
// in one of their own.
func manifestName(goos, goarch string) string {
	name := "update-" + goos + "-" + goarch
	if goos == "linux" {
		name += "-gtk4"
	}
	return name + ".json"
}

// maxManifest is more than a manifest takes.
const maxManifest = 1 << 20

// updateFeed fetches the updates (mygo.UpdateSource): the newest preview
// from the manifests of the release previewTag, small files that mirrors
// carry where many refuse GitHub's API, and through mirrors when GitHub
// does not answer. The updater checks what it fetches against the app's
// key, so that a mirror only carries the bytes.
type updateFeed struct {
	// mirrors are the prefixes a GitHub URL is fetched through, and only
	// that GitHub itself is not asked, for a listener who chose one: on
	// networks that cannot reach it, each request would wait for it first.
	mirrors []string
	only    bool
}

var _ mygo.UpdateSource = updateFeed{}

// feedOf is the feed of a choice in the settings (updateSources). A mirror
// no longer in updateMirrors, kept from an older version, counts as the
// automatic choice.
func feedOf(source string) updateFeed {
	switch {
	case source == "github":
		return updateFeed{}
	case source != "" && slices.Contains(updateMirrors, source):
		return updateFeed{mirrors: []string{source}, only: true}
	}
	return updateFeed{mirrors: updateMirrors}
}

// Manifest returns the manifest of the newest release, or, with previews,
// of the newer of it and the newest preview.
func (f updateFeed) Manifest(ctx context.Context, previews bool) (io.ReadCloser, error) {
	name := manifestName(runtime.GOOS, runtime.GOARCH)
	release := releasesURL + "latest/download/" + name
	if !previews {
		return f.Open(ctx, release)
	}
	type answer struct {
		b       []byte
		version string
		err     error
	}
	get := func(url string) (a answer) {
		a.b, a.version, a.err = f.manifest(ctx, url)
		return a
	}
	// Both at once, as a check waits on slow networks.
	preview := make(chan answer, 1)
	go func() { preview <- get(releasesURL + "download/" + previewTag + "/" + name) }()
	r, p := get(release), <-preview
	none := notFound(p.err)
	switch {
	case p.err != nil && !none:
		return nil, p.err
	case !none && notFound(r.err):
		// On Linux only the previews have a manifest until a release draws
		// with GTK 4 (manifestName).
	case r.err != nil:
		return nil, r.err
	case none || mygo.CompareUpdateVersions(r.version, p.version) >= 0:
		p = r
	}
	return io.NopCloser(bytes.NewReader(p.b)), nil
}

// notFound reports whether err is of a file that is not there.
func notFound(err error) bool {
	var status *statusError
	return errors.As(err, &status) && status.code == http.StatusNotFound
}

// manifest fetches the manifest at url, and reads its version.
func (f updateFeed) manifest(ctx context.Context, url string) ([]byte, string, error) {
	body, err := f.Open(ctx, url)
	if err != nil {
		return nil, "", err
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, maxManifest))
	if err != nil {
		return nil, "", err
	}
	var m struct{ Version string }
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, "", err
	}
	if m.Version == "" {
		return nil, "", errors.New("incomplete manifest")
	}
	return b, m.Version, nil
}

// Open fetches url, one of GitHub's through the mirrors in turn when GitHub
// does not answer.
func (f updateFeed) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	if !onGitHub(url) {
		return updateGet(ctx, url)
	}
	var err error
	if !f.only {
		var body io.ReadCloser
		if body, err = updateGet(ctx, url); err == nil || ctx.Err() != nil {
			return body, err
		}
	}
	for _, prefix := range f.mirrors {
		body, merr := updateGet(ctx, prefix+url)
		if merr == nil || ctx.Err() != nil {
			return body, merr
		}
		if err == nil {
			err = merr
		}
	}
	return nil, err
}

// onGitHub reports whether rawURL is one of GitHub's, as a release's.
func onGitHub(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com")
}

// updateClient gives up on a server that does not answer within seconds, so
// that a mirror is tried while the listener still waits, and waits as long
// as it takes for the bytes once they come. It goes through the system's
// proxy; tests swap it.
var updateClient = func() *http.Client {
	t := netproxy.Transport().Clone()
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 10 * time.Second
	t.ResponseHeaderTimeout = 15 * time.Second
	return &http.Client{Transport: t, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return fmt.Errorf("refusing the redirect to %s", req.URL)
		}
		return nil
	}}
}()

// updateStall is how long a download may bring nothing before it is given
// up, as one whose connection the network dropped without a word.
const updateStall = time.Minute

func updateGet(ctx context.Context, url string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	// Not the app's name: the store of GitHub's release assets answers 400
	// to a User-Agent with bytes outside ASCII.
	req.Header.Set("User-Agent", "mygo-updater")
	resp, err := updateClient.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel()
		return nil, &statusError{url: url, status: resp.Status, code: resp.StatusCode}
	}
	return &updateBody{ReadCloser: resp.Body, cancel: cancel, stall: time.AfterFunc(updateStall, cancel)}, nil
}

// updateBody is a download that ends once nothing came for updateStall.
type updateBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	stall  *time.Timer
}

func (b *updateBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.stall.Reset(updateStall)
	}
	return n, err
}

func (b *updateBody) Close() error {
	b.stall.Stop()
	b.cancel()
	return b.ReadCloser.Close()
}

// statusError is an answer other than 200 OK.
type statusError struct {
	url, status string
	code        int
}

func (e *statusError) Error() string { return "GET " + e.url + ": " + e.status }
