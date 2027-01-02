package player

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A cover that fails to come once is asked for again, and the media
// controls get it: fetched once, a dropped moment left them without one
// for the whole song (#446).
func TestCoverAskedForAgainAfterAFailure(t *testing.T) {
	quietNavigation(t)
	oldRetry := coverRetry
	coverRetry = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	t.Cleanup(func() { coverRetry = oldRetry })
	songURL = func(context.Context, int64, string) (*Stream, error) {
		return nil, errors.New("songs come from the cache")
	}
	p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1", Duration: 60000}})
	var asked atomic.Int32
	p.PluginCover = func(music.Track) ([]byte, error, bool) {
		if asked.Add(1) == 1 {
			return nil, errors.New("the network dropped"), true
		}
		return []byte("cover"), nil, true
	}
	cacheNavigationTrack(t, p, 1)
	p.load(0)
	finishNavigation(t, p, ch)
	for end := time.Now().Add(3 * time.Second); p.cover == nil && time.Now().Before(end); {
		select {
		case fn := <-ch:
			fn()
		case <-time.After(20 * time.Millisecond):
		}
	}
	if string(p.cover) != "cover" {
		t.Fatalf("after a failed fetch the cover is %q, asked %d times", p.cover, asked.Load())
	}
}

// A song skipped while its cover waits to be asked again is not asked of
// (review).
func TestCoverNotAskedAgainOfASongGone(t *testing.T) {
	oldCover := fetchCover
	t.Cleanup(func() { fetchCover = oldCover })
	var asked atomic.Int32
	fetchCover = func(music.Track) ([]byte, error) {
		asked.Add(1)
		return nil, errors.New("the network dropped")
	}
	p := &Player{post: func(f func()) { f() }, gen: 2}
	p.coverCame(1, music.Track{Source: "netease", ID: "1"}, nil, errors.New("the network dropped"), []time.Duration{time.Millisecond})
	time.Sleep(100 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Fatalf("asked %d times of a song no longer playing", n)
	}
}
