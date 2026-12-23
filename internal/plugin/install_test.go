package plugin

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

func archive(t *testing.T, claims, script string) []byte { return versioned(t, claims, script, "1.0") }
func versioned(t *testing.T, claims, script, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{"plugin.json": fmt.Sprintf(`{"id":"sample","version":%q,"official":true,"cloudy":{"claims":%q}}`, version, claims), "index.js": script} {
		f, err := z.Create("sample/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func save(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

// Trust follows the signed bytes through discovery and is lost on modification.
func TestSignature(t *testing.T) {
	var config struct {
		Updates struct {
			PublicKey string
			Github    string
		}
	}
	b, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &config); err != nil {
		t.Fatal("release key changed", err)
	}
	if config.Updates.Github == "nya-owo/cloudy" && config.Updates.PublicKey != publicKey {
		t.Fatal("release key changed", err)
	}
	key, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := publicKey
	defer func() { publicKey = old }()
	publicKey = base64.StdEncoding.EncodeToString(key)
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.zip")
	for _, claim := range []string{"", "netease"} {
		original := archive(t, claim, "export function home() {}")
		save(t, filepath.Join(dir, "cloudy.sig"), []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, original))))
		for _, tamper := range []bool{false, true} {
			data := original
			if tamper {
				data = archive(t, claim, "export function home() {return 1}")
			}
			save(t, path, data)
			root := t.TempDir()
			pending, err := Open(path, root)
			if err != nil {
				t.Fatal(err)
			}
			if err = pending.Install(root); err != nil {
				t.Fatal(err)
			}
			dataDir := t.TempDir()
			ps := Discover(root, dataDir, Host{})
			if len(ps) != 1 || ps[0].Info().Official == tamper {
				t.Fatalf("tampered %v, plugins %v", tamper, ps)
			}
			p := ps[0]
			if (p.Manifest().Cloudy.Claims != "") != (claim != "" && !tamper) {
				t.Fatal("wrong claims")
			}
			p.Close()
			if !tamper {
				save(t, filepath.Join(p.Dir(), ".DS_Store"), []byte("metadata"))
				if !verified(p.Dir()) {
					t.Fatal("metadata changed trust")
				}
				save(t, filepath.Join(p.Dir(), "index.js"), []byte("export function home() {return 2}"))
				if changed, err := Load(p.Dir(), dataDir, Host{}); err != nil || changed.data != p.data || changed.Manifest().Cloudy.Claims != "" || changed.Info().Official {
					t.Fatal("trusted edited plugin")
				}
			}
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func mockDownloads(t *testing.T, reply func(string) (int, []byte)) {
	old := installClient
	installClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		status, body := reply(r.URL.String())
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})}
	SetMirrors("https://mirror.test/")
	t.Cleanup(func() { installClient = old; SetMirrors() })
}

// Only the API can select the release. Reject a mirror's changed bytes and keep the manifest version.
func TestUpdate(t *testing.T) {
	const asset = "https://github.com/a/b/releases/download/current/plugin.zip"
	zipBytes := versioned(t, "", "export function account(){return null}", "1.9")
	tag := "v9.3"
	bad := true
	mockDownloads(t, func(address string) (int, []byte) {
		switch address {
		case githubAPI + "/repos/a/b/releases/latest":
			return 200, fmt.Appendf(nil, `{"tag_name":"%s","assets":[{"name":"plugin.zip","browser_download_url":"%s","digest":"sha256:%x"}]}`, tag, asset, sha256.Sum256(zipBytes))
		case asset:
			return 503, nil
		case "https://mirror.test/" + asset:
			if bad {
				return 200, []byte("changed")
			}
			return 200, zipBytes
		default:
			t.Fatalf("unexpected download %s", address)
			return 404, nil
		}
	})
	if _, err := Fetch("a/b", t.TempDir()); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatal(err)
	}
	bad = false
	root, data := t.TempDir(), t.TempDir()
	rel, err := Latest("a/b")
	if err != nil {
		t.Fatal(err)
	}

	var sources music.Sources
	ref := music.Ref{Source: "sample"}
	for i := range 2 {
		if i == 1 {
			zipBytes = versioned(t, "", "export function account(){return null}", "1.10")
			rel, err = Latest("a/b")
			if err != nil {
				t.Fatal(err)
			}
		}
		pending, err := FetchRelease(rel, root)
		if err != nil {
			t.Fatal(err)
		}
		if err = pending.Install(root); err != nil {
			t.Fatal(err)
		}
		p := Discover(root, data, Host{Sources: &sources})[0]
		if src, _ := sources.Of(ref); src != p {
			t.Fatal("missing source")
		}
		if p.Origin().Version != p.Info().Version {
			t.Fatal(p.Origin())
		}
		if p.Origin().Tag != tag {
			t.Fatal(p.Origin())
		}
		if same, err := p.CheckUpdate(); err != nil || same != nil {
			t.Fatal(same, err)
		}
		if i == 0 {
			tag = "v9.4"
		}
		rel, err = p.CheckUpdate()
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if rel == nil {
				t.Fatal("missed update")
			}
			if err = p.SetSetting("key", "value"); err != nil {
				t.Fatal(err)
			}
		} else if rel != nil || p.Setting("key") != "value" {
			t.Fatal(rel, p.Setting("key"))
		}
		p.Close()
	}
	zipBytes = versioned(t, "", "export function account(){}", "1.8")
	pending, err := Fetch("a/b", root)
	if err != nil {
		t.Fatal(err)
	}
	if err = pending.Check(root); err == nil {
		t.Fatal("missed downgrade before shutdown")
	}
	if err = pending.Install(root); err == nil {
		t.Fatal("downgrade accepted")
	}
}

// Release metadata and non-GitHub URLs never go through the mirror.
func TestDownloadOrigin(t *testing.T) {
	root := t.TempDir()
	mockDownloads(t, func(address string) (int, []byte) {
		switch address {
		case githubAPI + "/repos/a/b/releases/latest":
			return 503, nil
		case githubAPI + "/repos/a/c/releases/latest":
			return 200, []byte(`{"zipball_url":"https://github.com.other.test/a.zip"}`)
		case "https://other.test/p.zip":
			return 404, nil
		default:
			t.Fatal(address)
			return 404, nil
		}
	})
	for _, repo := range []string{"a/b", "a/c"} {
		if _, err := Latest(repo); err == nil {
			t.Fatal(repo)
		}
	}
	for _, address := range []string{"http://github.com/p.zip", "https://other.test/p.zip"} {
		if _, err := Open(address, root); err == nil {
			t.Fatal(address)
		}
	}
}

// Abandoned staging directories expire while current installs remain intact.
func TestStaging(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, ".installing-stale")
	if err := os.Mkdir(stale, 0700); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, past, past); err != nil {
		t.Fatal(err)
	}
	p, err := Open("testdata", root)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Discard()
	if _, err = os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err = writeLimited(strings.NewReader("abcd"), filepath.Join(root, "limit"), 0600, 3); err == nil {
		t.Fatal("accepted oversized file")
	}
}

// A link names just one repository and can't pass an arbitrary URL.
func TestInstallLink(t *testing.T) {
	for _, link := range []string{"cloudy://install-plugin?repo=a/b", "cloudy://install-plugin?repo=a%2Fb"} {
		if repo, err := ParseInstallLink(link); err != nil || repo != "a/b" {
			t.Fatal(repo, err)
		}
	}
	for _, link := range []string{"https://install-plugin?repo=a/b", "cloudy://other?repo=a/b", "cloudy://install-plugin?repo=a/b&repo=c/d", "cloudy://install-plugin?repo=a/b#x", "cloudy://install-plugin?repo=../b", "cloudy://install-plugin?repo=a/b/c", "cloudy://install-plugin?repo=https://github.com/a/b"} {
		if _, err := ParseInstallLink(link); err == nil {
			t.Error(link)
		}
	}
}

// Replacing an identical folder keeps settings but needs approval and fresh credentials.
func TestLocalReplacement(t *testing.T) {
	dir, data := write(t, `{"id":"localtest","permissions":{"process":["bin/*"]},"cloudy":{"services":["secrets"]}}`, `
 export function signOut(){host.secrets.set("k","secret")}
 export function account(){return {id:host.secrets.get("k")||"empty"}}
 `)
	root := t.TempDir()
	h := Host{Secrets: vault{}}
	install := func() *Plugin {
		pending, err := Open(dir, root)
		if err != nil {
			t.Fatal(err)
		}
		if err = pending.Check(root); err != nil {
			t.Fatal(err)
		}
		if err = pending.Install(root); err != nil {
			t.Fatal(err)
		}
		return Discover(root, data, h)[0]
	}
	p := install()
	if err := p.Grant(true); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSetting("name", "old"); err != nil {
		t.Fatal(err)
	}
	if err := p.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.Close()
	q := install()
	defer q.Close()
	a, err := q.Account(t.Context())
	if err != nil || a.ID != "empty" || q.Granted() || q.Setting("name") != "old" {
		t.Fatal(a, err)
	}
	if _, err = os.Stat(filepath.Join(q.data, "granted.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// A change to either the script or a helper invalidates the same list of names.
func TestGrantDigest(t *testing.T) {
	dir, data := write(t, `{"id":"grant","permissions":{"process":["bin/*"]}}`, `export function recent(){return []}`)
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "bin", "helper")
	save(t, helper, []byte("one"))
	for _, path := range []string{helper, filepath.Join(dir, "index.js")} {
		p, err := Load(dir, data, Host{})
		if err != nil {
			t.Fatal(err)
		}
		if err = p.Grant(true); err != nil {
			t.Fatal(err)
		}
		p.Close()
		save(t, path, []byte("export function recent(){return [1]}"))
		p, err = Load(dir, data, Host{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Granted() {
			t.Fatal("grant survived change", path)
		}
		p.Close()
	}
}

// Once the API takes no more requests, a signed release is found from GitHub's
// pages and installs through a mirror too; an unsigned one is never taken (#640).
func TestLimitedAPI(t *testing.T) {
	key, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := publicKey
	defer func() { publicKey = old }()
	publicKey = base64.StdEncoding.EncodeToString(key)

	const files = "https://github.com/a/b/releases/download/v1.0/"
	zipBytes := archive(t, "netease", "export function home() {}")
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, zipBytes)))
	hasSig, limited := true, http.StatusForbidden
	was := installClient
	defer func() { installClient = was; SetMirrors() }()
	SetMirrors("https://mirror.test/")
	installClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Request: r}
		var body []byte
		switch address := r.URL.String(); {
		case strings.HasPrefix(address, githubAPI):
			res.StatusCode = limited
		case address == "https://github.com/a/b/releases/latest":
			res.StatusCode = http.StatusFound
			res.Header.Set("Location", "https://github.com/a/b/releases/tag/v1.0")
		case r.Method == http.MethodHead && (address == files+"b-v1.0.zip" || address == files+"cloudy.sig" && hasSig):
			res.StatusCode = http.StatusFound
			res.Header.Set("Location", "https://objects.githubusercontent.com/file")
		case address == "https://mirror.test/"+files+"b-v1.0.zip":
			res.StatusCode, body = http.StatusOK, zipBytes
		case address == "https://mirror.test/"+files+"cloudy.sig":
			res.StatusCode, body = http.StatusOK, sig
		}
		res.Status = http.StatusText(res.StatusCode)
		res.Body = io.NopCloser(bytes.NewReader(body))
		return res, nil
	})}

	for _, limited = range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		p, err := Fetch("a/b", t.TempDir())
		if err != nil {
			t.Fatal(limited, err)
		}
		if !p.Official || p.Version != "v1.0" {
			t.Fatal(p.Official, p.Version)
		}
		p.Discard()
	}
	good := zipBytes
	zipBytes = archive(t, "netease", "export function home() {return 1}")
	if _, err := Fetch("a/b", t.TempDir()); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatal("changed archive:", err)
	}
	zipBytes, hasSig = good, false
	if _, err := Fetch("a/b", t.TempDir()); !errors.Is(err, ErrLimited) {
		t.Fatal("unsigned release:", err)
	}
}
