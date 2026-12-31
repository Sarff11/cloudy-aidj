package music

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The headers a source gave with a song stay with its server: sent on to
// another, the request takes along only what does not say who asks.
func TestCheckRedirect(t *testing.T) {
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if to := r.URL.Query().Get("to"); to != "" {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		got = r.Header.Clone()
	}))
	defer srv.Close()
	here := srv.URL                                                // 127.0.0.1
	there := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) // another host to a client
	client := http.Client{CheckRedirect: CheckRedirect}
	for _, tc := range []struct {
		name, url string
		sent      bool
	}{
		{"no redirect", here + "/song", true},
		{"the same host", here + "/a?to=" + here + "/song", true},
		{"another host", here + "/a?to=" + there + "/song", false},
		{"another host and back", here + "/a?to=" + there + "/b?to=" + here + "/song", false},
	} {
		req, err := http.NewRequest("GET", tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]string{"X-Token": "t", "Cookie": "c=1", "User-Agent": "cloudy-test", "Referer": "https://ref.test/", "Range": "bytes=5-"} {
			req.Header.Set(name, value)
		}
		got = nil
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		res.Body.Close()
		if sent := got.Get("X-Token") != ""; sent != tc.sent || (got.Get("Cookie") != "") != tc.sent {
			t.Errorf("%s: the song's server was sent X-Token %q, Cookie %q", tc.name, got.Get("X-Token"), got.Get("Cookie"))
		}
		if got.Get("User-Agent") != "cloudy-test" || got.Get("Referer") != "https://ref.test/" || got.Get("Range") != "bytes=5-" {
			t.Errorf("%s: the song's server was sent %v", tc.name, got)
		}
	}
	loop := httptest.NewServer(http.RedirectHandler("/", http.StatusFound))
	defer loop.Close()
	if _, err := client.Get(loop.URL); err == nil {
		t.Error("redirected for ever")
	}
}

func TestPrivateHeaders(t *testing.T) {
	for _, tc := range []struct {
		headers map[string]string
		want    bool
	}{
		{nil, false},
		{map[string]string{"user-agent": "x", "referer": "y"}, false},
		{map[string]string{"User-Agent": "x", "Cookie": "y"}, true},
		{map[string]string{"X-Token": "y"}, true},
		{map[string]string{"authorization": "y"}, true},
	} {
		if got := Private(tc.headers); got != tc.want {
			t.Errorf("Private(%v) = %v", tc.headers, got)
		}
	}
}
