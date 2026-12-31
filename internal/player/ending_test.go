package player

import (
	"math"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

// Paused as its last moment sounds out, a song still comes to its end: what
// is next, or the song again, waits for play.
func TestPausedAsTheSongEnds(t *testing.T) {
	for _, c := range []struct {
		mode  PlayMode
		again bool
		want  string
	}{{ModeOrder, false, "2"}, {ModeOne, false, "1"}, {ModeOrder, true, "1"}} {
		p, ch := gaplessPlayer(t)
		p.SetMode(c.mode)
		p.SetAgain(c.again)
		p.TogglePlay()
		p.out.Pause() // as the audio leaves it at its end
		p.ended()
		finishNavigation(t, p, ch)
		if p.Current().ID != c.want || p.Playing() || p.out.Playing() {
			t.Errorf("%s, again %v: song %s, playing %v, sounding %v; want %s, paused", c.mode.Name(), c.again, p.Current().ID, p.Playing(), p.out.Playing(), c.want)
		}
		p.TogglePlay()
		if !p.Playing() || !p.out.Playing() {
			t.Errorf("%s, again %v: play does not start it", c.mode.Name(), c.again)
		}
	}
}

// Moved back before the end of the song is heard of, it plays on from there
// rather than go to the next.
func TestMovedBackAsTheSongEnds(t *testing.T) {
	p, _ := gaplessPlayer(t)
	out, s, gen := p.out, p.stream.(*checkedStream), p.gen
	out.Pause() // as the audio leaves it at its end
	p.Seek(time.Second)
	p.outEnded(gen, out, s)
	if p.Current().ID != "1" || p.out != out || !p.Playing() || !out.Playing() {
		t.Errorf("song %s, playing %v, sounding %v", p.Current().ID, p.Playing(), out.Playing())
	}
}

// Paused while the radio is asked for more, what it gives waits for play, and
// the song that ended does not begin again.
func TestPausedWaitingForTheRadio(t *testing.T) {
	for _, skipped := range []bool{true, false} {
		p, ch := gaplessPlayer(t)
		var give func([]music.Track)
		p.PlayRadio("fm", []music.Track{{Source: "netease", ID: "1", Duration: 60000}}, func(got func([]music.Track)) { give = got })
		finishNavigation(t, p, ch)
		if skipped {
			p.Next()
		} else {
			p.out.Pause()
			p.ended()
		}
		if !p.Playing() || !p.Loading() {
			t.Fatalf("skipped %v: playing %v, loading %v as it waits", skipped, p.Playing(), p.Loading())
		}
		p.TogglePlay()
		if p.Playing() || !p.Loading() {
			t.Errorf("skipped %v: paused, playing %v, loading %v", skipped, p.Playing(), p.Loading())
		}
		give([]music.Track{{Source: "netease", ID: "2", Duration: 60000}})
		finishNavigation(t, p, ch)
		if p.Current().ID != "2" || p.Playing() || p.out == nil || p.out.Playing() {
			t.Errorf("skipped %v: then song %s, playing %v", skipped, p.Current().ID, p.Playing())
		}
		p.TogglePlay()
		if !p.Playing() || !p.out.Playing() {
			t.Errorf("skipped %v: play does not start it", skipped)
		}
		p.EndRadio()
	}
}

// The volume is that of both songs while one goes into the other: turned to
// nothing, neither is heard.
func TestVolumeOfBothSongsCrossing(t *testing.T) {
	audio.SetVolume(0) // no sound: the songs' own volumes are what is read
	t.Cleanup(func() { audio.SetVolume(1) })
	p, ch := gaplessPlayer(t)
	p.SetVolume(0.5)
	p.Normalize = func() bool { return true }
	p.gain = 0.5
	p.applyGain()
	p.Crossfade = func() time.Duration { return 8 * time.Second }
	p.nearEnd(20 * time.Second)
	waitPreload(t, p, ch)
	p.nearEnd(8 * time.Second)
	if p.tail == nil {
		t.Fatal("not crossing")
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-6 }
	if v := p.tail.out.Volume(); !near(v, 0.5*0.5*0.5) {
		t.Errorf("the song before plays at %.4f as the next comes in", v)
	}
	p.SetVolume(1)
	if v := p.tail.out.Volume(); !near(v, 0.5) {
		t.Errorf("turned up, the song before plays at %.4f, want its own gain", v)
	}
	p.SetVolume(0)
	if a, b := p.tail.out.Volume(), p.out.Volume(); a != 0 || b != 0 {
		t.Errorf("muted, the songs play at %.4f and %.4f", a, b)
	}
}

// A song that came in under another, played round and round, begins each
// round as it is rather than out of silence again.
func TestRoundAfterComingIn(t *testing.T) {
	p, ch := gaplessPlayer(t)
	p.Crossfade = func() time.Duration { return 8 * time.Second }
	p.nearEnd(20 * time.Second)
	waitPreload(t, p, ch)
	p.nearEnd(8 * time.Second)
	if p.Current().ID != "2" || p.deck.gainAt(0) > 0.1 {
		t.Fatalf("song %s begins at %.2f", p.Current().ID, p.deck.gainAt(0))
	}
	p.SetMode(ModeOne)
	p.ended()
	if g := p.deck.gainAt(0); p.Current().ID != "2" || g != 1 {
		t.Errorf("song %s begins its next round at %.2f", p.Current().ID, g)
	}
}

// Chosen to go round once its end is set to fade into the next, a song ends
// as it is.
func TestRoundChosenAtTheEnd(t *testing.T) {
	p, ch := gaplessPlayer(t)
	p.Crossfade = func() time.Duration { return 3 * time.Second }
	p.nearEnd(20 * time.Second)
	waitPreload(t, p, ch)
	p.nearEnd(5 * time.Second)
	if !p.isArmed() {
		t.Fatal("not armed")
	}
	p.SetMode(ModeOne)
	end := p.deck.frame(p.out.Duration())
	if g := p.deck.gainAt(end); p.isArmed() || g != 1 {
		t.Errorf("armed %v, ends at %.2f", p.isArmed(), g)
	}
}

// A song picked by hand comes in as one does, not over the long fade meant
// for the one that was to come next.
func TestPickedAsTheSongFades(t *testing.T) {
	for name, pick := range map[string]func(*Player){"next": (*Player).Next, "previous": (*Player).Prev, "picked": func(p *Player) { p.Jump(1) }} {
		p, ch := gaplessPlayer(t)
		p.Crossfade = func() time.Duration { return 8 * time.Second }
		p.nearEnd(8 * time.Second) // the next is not in yet
		if p.fadeInNext == 0 {
			t.Fatal("the next is not to fade in")
		}
		pick(p)
		finishNavigation(t, p, ch)
		p.fade.mu.Lock()
		if d := p.fade.dur; d > skipFade {
			t.Errorf("%s: fades in over %v", name, d)
		}
		p.fade.mu.Unlock()
	}
}
