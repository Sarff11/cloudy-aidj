package app

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// Plugin artwork uses its original URL and headers, never the legacy cookie jar.
func pluginCover(t music.Track) ([]byte, error, bool) {
	src, _ := sources.Of(t.Ref())
	p, ok := src.(*plugin.Plugin)
	if !ok || t.LocalPath != "" {
		return nil, nil, false
	}
	u := music.FullImage(t.Album.ImageURL)
	if n := int(player.CoverSize.Load()); n > 0 {
		u = music.SizedImage(t.Album.ImageURL, n)
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err, true
	}
	headers := func(r *http.Request) {
		for k, v := range p.HeadersFor(r.URL, "image") {
			r.Header.Set(k, v)
		}
	}
	headers(req)
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		r.Header = make(http.Header)
		headers(r)
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err, true
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status), true
	}
	const limit = 32 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(b) > limit {
		return nil, errors.New("cover too large"), true
	}
	return b, err, true
}
