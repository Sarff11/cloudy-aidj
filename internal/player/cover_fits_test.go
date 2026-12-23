package player

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// The media controls get a cover no larger than the setting says from every
// source, and the whole one where it says so.
func TestCoverFitsItsSetting(t *testing.T) {
	var whole bytes.Buffer
	if err := png.Encode(&whole, image.NewRGBA(image.Rect(0, 0, 1000, 800))); err != nil {
		t.Fatal(err)
	}
	old := CoverSize.Load()
	oldFetch := fetchCover
	t.Cleanup(func() { CoverSize.Store(old); fetchCover = oldFetch })
	fetchCover = func(music.Track) ([]byte, error) { return whole.Bytes(), nil }
	plugin := func(music.Track) ([]byte, error, bool) { return whole.Bytes(), nil, true }
	for _, p := range []*Player{{}, {PluginCover: plugin}} {
		for _, c := range []struct {
			set  int32
			w, h int
		}{{600, 600, 480}, {2000, 1000, 800}, {0, 1000, 800}} {
			CoverSize.Store(c.set)
			b, err := p.fetchCover(music.Track{})
			if err != nil {
				t.Fatal(err)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width != c.w || cfg.Height != c.h {
				t.Errorf("plugin %v, size %d: the cover is %dx%d, want %dx%d (%v)", p.PluginCover != nil, c.set, cfg.Width, cfg.Height, c.w, c.h, err)
			}
		}
	}
}
