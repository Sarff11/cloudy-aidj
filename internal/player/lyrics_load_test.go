package player

import (
	"errors"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// lyricsFixture is a player of a song whose posts the test runs, its lyrics
// timed by line on NetEase.
func lyricsFixture(t *testing.T) (*Player, func()) {
	t.Helper()
	own, more, of := OwnLyrics, MoreWords, lyricsOf
	t.Cleanup(func() { OwnLyrics, MoreWords, lyricsOf = own, more, of })
	OwnLyrics, MoreWords = nil, nil
	lyricsOf = func(int64) (music.Lyrics, error) {
		return music.Lyrics{LRC: "[00:01]line one\n[00:05]line two"}, nil
	}
	posts := make(chan func(), 8)
	p := &Player{Media: testMedia{}, track: &music.Track{Source: "netease", ID: "7"}, post: func(f func()) { posts <- f }}
	return p, func() {
		t.Helper()
		select {
		case f := <-posts:
			f()
		case <-time.After(3 * time.Second):
			t.Fatal("nothing was posted")
		}
	}
}

func every(music.Track) bool { return true }

// later holds back what fetch gives until the returned function is called:
// lyrics that are there as they are asked for show at once, with no post.
func later[A, B any](fetch func(A) B) (held func(A) B, let func()) {
	gate := make(chan struct{})
	return func(a A) B {
		<-gate
		return fetch(a)
	}, func() { close(gate) }
}

func words(text string) []lyrics.Line { return []lyrics.Line{{Text: text}} }

// Going back to a song's own lyrics looks for words elsewhere again (#139).
func TestReloadedLyricsLookForWords(t *testing.T) {
	p, run := lyricsFixture(t)
	MoreWords = func(music.Track) []lyrics.Line { return words("word by word") }
	var let func()
	OwnLyrics, let = later(func(music.Track) []lyrics.Line { return nil })
	p.ReloadLyrics(every)
	let()
	run()
	if len(p.lyrics) != 2 {
		t.Fatalf("lines %+v", p.lyrics)
	}
	run()
	if p.lyrics[0].Text != "word by word" {
		t.Fatalf("lines %+v", p.lyrics)
	}
}

// The lyrics of a song asked for twice are the later ones, whichever come
// last (#142).
func TestLateLyricsKeepNewer(t *testing.T) {
	p, run := lyricsFixture(t)
	old, newer := &lyricsLoad{done: make(chan struct{})}, &lyricsLoad{done: make(chan struct{})}
	p.showLyrics(*p.track, old)
	p.showLyrics(*p.track, newer)
	newer.lines = words("newer")
	close(newer.done)
	run()
	rev := p.LyricsRevision()
	old.lines = words("older")
	close(old.done)
	run()
	if p.lyrics[0].Text != "newer" || p.LyricsRevision() != rev {
		t.Fatalf("older lyrics replaced the newer: %+v", p.lyrics)
	}
}

// Words found after the listener chose lyrics of their own do not replace
// them (#142).
func TestLateWordsKeepOwnLyrics(t *testing.T) {
	p, run := lyricsFixture(t)
	asked, found := make(chan struct{}), make(chan struct{})
	MoreWords = func(music.Track) []lyrics.Line {
		close(asked)
		<-found
		return words("found late")
	}
	var let func()
	OwnLyrics, let = later(func(music.Track) []lyrics.Line { return nil })
	p.showLyrics(*p.track, p.startLyrics(*p.track))
	let()
	run()
	<-asked
	OwnLyrics, let = later(func(music.Track) []lyrics.Line { return words("own") })
	p.ReloadLyrics(every)
	let()
	run()
	close(found)
	run()
	if p.lyrics[0].Text != "own" {
		t.Fatalf("the listener's own lyrics were replaced: %+v", p.lyrics)
	}
}

// Lyrics chosen for the song loaded to play next are what it plays with
// (#141).
func TestPreloadTakesOwnLyrics(t *testing.T) {
	p, _ := lyricsFixture(t)
	next := music.Track{Source: "netease", ID: "8"}
	p.pre = &preload{ref: next.Ref(), track: next, words: p.startLyrics(next)}
	<-p.pre.words.done
	OwnLyrics = func(t music.Track) []lyrics.Line {
		if t.ID == "8" {
			return words("own")
		}
		return nil
	}
	p.ReloadLyrics(func(t music.Track) bool { return t.ID == "8" })
	<-p.pre.words.done
	if lines := p.pre.words.lines; len(lines) != 1 || lines[0].Text != "own" {
		t.Fatalf("next plays with %+v", lines)
	}
	if p.lyricsGen != 0 {
		t.Fatal("what plays was loaded again too")
	}
}

// A song that comes in preloaded looks for words elsewhere as any other.
func TestPreloadedLyricsLookForWords(t *testing.T) {
	p, run := lyricsFixture(t)
	MoreWords = func(music.Track) []lyrics.Line { return words("word by word") }
	load := p.startLyrics(*p.track)
	<-load.done
	p.showLyrics(*p.track, load)
	rev := p.LyricsRevision()
	if !p.lyricsLoaded || len(p.lyrics) != 2 || rev == 0 {
		t.Fatal("a preload's lyrics did not show at once")
	}
	run()
	if p.lyrics[0].Text != "word by word" || p.LyricsRevision() <= rev {
		t.Fatalf("lines %+v, revision %d -> %d", p.lyrics, rev, p.LyricsRevision())
	}
}

// Reloading the same result leaves readers' caches valid, but an edit to
// a translation or a change from a failed fetch to no lyrics does not.
func TestLyricsRevisionOnReload(t *testing.T) {
	p := new(Player)
	p.setLyrics(lyrics.FromText("[00:01]first"), false)
	first := p.LyricsRevision()
	p.setLyrics(lyrics.FromText("[00:01]first"), false)
	if p.LyricsRevision() != first {
		t.Fatal("an identical reload changed the revision")
	}
	p.setLyrics(lyrics.FromText("[00:01]first\n[00:01]第一"), false)
	if p.LyricsRevision() <= first {
		t.Fatal("a translation did not change the revision")
	}
	p.setLyrics(nil, true)
	failed := p.LyricsRevision()
	p.setLyrics(nil, false)
	if p.LyricsRevision() <= failed || p.LyricsFailed() {
		t.Fatal("a successful empty load still reports the failure")
	}
}

// A preload of the same lyrics used to change their revision on replay.
func TestLyricsRevisionOnPreloadedReplay(t *testing.T) {
	p, _ := lyricsFixture(t)
	p.Cue([]music.Track{*p.track})
	p.startPreload(0)
	<-p.pre.words.done
	<-p.pre.audio
	<-p.pre.art
	p.setLyrics(p.pre.words.lines, false)
	rev := p.LyricsRevision()
	p.load(0)
	defer p.stop()
	if !p.lyricsLoaded || p.LyricsRevision() != rev {
		t.Fatalf("same lyrics on replay: revision %d -> %d", rev, p.LyricsRevision())
	}
}

// Changing quality keeps the last result, but another episode with
// the same audio must never inherit it.
func TestRequalityKeepsLyricsRevision(t *testing.T) {
	p, _ := lyricsFixture(t)
	first, second := *p.track, *p.track
	first.EpisodeID, second.EpisodeID = "one", "two"
	p.Cue([]music.Track{first, second})
	p.setLyrics(nil, true)
	rev := p.LyricsRevision()
	var let func()
	OwnLyrics, let = later(func(music.Track) []lyrics.Line { return words("new") })
	p.Requality()
	if !p.LyricsFailed() || !p.lyricsLoaded || p.LyricsRevision() != rev {
		t.Error("changing quality discarded the failure or changed its revision")
	}
	reload := p.lyricsWait
	p.load(1)
	if p.lyricsLoaded || p.LyricsFailed() {
		t.Error("the next episode inherited the previous episode's lyrics")
	}
	let()
	<-reload.done
	<-p.lyricsWait.done
	p.stop()
}

// A lyrics fetch that fails is tried again, and lyrics that come on a later
// try show; one that keeps failing says so, not that the song has none
// (#545).
func TestFailedLyricsRetryThenSayFailed(t *testing.T) {
	p, _ := lyricsFixture(t)
	old := lyricsRetry
	t.Cleanup(func() { lyricsRetry = old })
	lyricsRetry = []time.Duration{time.Millisecond, time.Millisecond}
	tries := 0
	lyricsOf = func(int64) (music.Lyrics, error) {
		tries++
		if tries < 3 {
			return music.Lyrics{}, errors.New("connection reset")
		}
		return music.Lyrics{LRC: "[00:01]back"}, nil
	}
	load := p.startLyrics(*p.track)
	<-load.done
	if load.failed || len(load.lines) != 1 || tries != 3 {
		t.Fatalf("after %d tries: failed %v, lines %+v", tries, load.failed, load.lines)
	}
	tries = -10
	load = p.startLyrics(*p.track)
	<-load.done
	if !load.failed || len(load.lines) != 0 || tries != -7 {
		t.Fatalf("after %d tries: failed %v, lines %+v", tries+10, load.failed, load.lines)
	}
	p.showLyrics(*p.track, load)
	if !p.LyricsFailed() {
		t.Fatal("lyrics that could not be fetched show as none")
	}
}

// Lyrics a source has none to give of are not asked again, and show as
// none, not as failed; ones no one waits for stop being asked (review).
func TestLyricsRetryOnlyWhatMayCome(t *testing.T) {
	p, _ := lyricsFixture(t)
	old := lyricsRetry
	t.Cleanup(func() { lyricsRetry = old })
	lyricsRetry = []time.Duration{time.Millisecond, time.Millisecond}
	tries := 0
	lyricsOf = func(int64) (music.Lyrics, error) {
		tries++
		return music.Lyrics{}, music.ErrUnsupported
	}
	load := p.startLyrics(*p.track)
	<-load.done
	if load.failed || tries != 1 {
		t.Fatalf("unsupported: %d tries, failed %v", tries, load.failed)
	}
	lyricsRetry = []time.Duration{time.Hour}
	tries = 0
	lyricsOf = func(int64) (music.Lyrics, error) {
		tries++
		return music.Lyrics{}, errors.New("connection reset")
	}
	load = p.startLyrics(*p.track)
	load.abandon()
	select {
	case <-load.done:
	case <-time.After(3 * time.Second):
		t.Fatal("an abandoned load waits out its retry")
	}
	if tries != 1 {
		t.Fatalf("%d tries", tries)
	}
}
