package music

import (
	"errors"
	"net/http"
	"strings"
)

// maxRedirects is how many redirects a song's address may take.
const maxRedirects = 10

// CheckRedirect is an http.Client's, for one that fetches what a Stream is
// of: sent on to another site, as a server that keeps its songs with a
// storage service does, the request leaves the headers the source gave
// behind, a token of the listener's above all. net/http itself leaves only
// those it knows, as Cookie. A subdomain is the same site, as it is there.
func CheckRedirect(r *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after too many redirects")
	}
	first := strings.ToLower(via[0].URL.Hostname())
	for _, hop := range append(via[1:len(via):len(via)], r) {
		host := strings.ToLower(hop.URL.Hostname())
		if host == first || strings.HasSuffix(host, "."+first) {
			continue
		}
		for name := range r.Header {
			if !openHeader(name) {
				r.Header.Del(name)
			}
		}
		break
	}
	return nil
}

// Private reports whether headers, a Stream's, may say who the listener is:
// any may that does not only say what asks, and from where.
func Private(headers map[string]string) bool {
	for name := range headers {
		if !openHeader(name) {
			return true
		}
	}
	return false
}

func openHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "User-Agent", "Referer", "Accept", "Accept-Encoding", "Accept-Language", "Range":
		return true
	}
	return false
}
