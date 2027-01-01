package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// Polls report new lyrics and shifts independently, and only a read gets
// the real word times, on the original timeline with spaces and gaps intact.
func TestAutomationLyrics(t *testing.T) {
	a := newTestApp()
	tr := testmusic.TrackFrom("demo", "0007:曲")
	a.pl.Cue([]music.Track{tr})
	a.settings.LyricShift = savedMap[int]{tr.Ref(): -175}
	req := automationRequest{Action: "get_lyrics", Source: tr.Source, ID: tr.ID}
	a.pl.SetLyrics(lyrics.FromText("[00:01.25]Test one"))
	poll := a.automationState()
	if poll.Lyrics != nil || poll.LyricsInfo.Status != "ready" || poll.LyricsInfo.HasWordTiming || poll.LyricsInfo.OffsetMS != -175 {
		t.Fatalf("line-timed poll: %+v", poll.LyricsInfo)
	}
	lines := lyrics.Build("", "[00:01.25]测试一", "[1250,2400](1250,500,0)Test (1910,900,0)one")
	lines[0].Roman = "test one"
	a.pl.SetLyrics(lines)
	read, err := a.automationGetLyrics(req)
	if err != nil {
		t.Fatal(err)
	}
	info := read.LyricsInfo
	if info.Revision <= poll.LyricsInfo.Revision || !info.HasWordTiming || !info.HasTranslation || !info.HasRomanization {
		t.Fatalf("word times arrived: %+v -> %+v", poll.LyricsInfo, info)
	}
	if len(read.Lyrics.Lines) != 1 {
		t.Fatalf("lines %+v", read.Lyrics)
	}
	line := read.Lyrics.Lines[0]
	want := []automationLyricWord{{Text: "Test ", StartMS: 1250, EndMS: 1750}, {Text: "one", StartMS: 1910, EndMS: 2810}}
	if !line.Timed || line.Text != "Test one" || line.Translation != "测试一" || line.Roman != "test one" ||
		line.StartMS != 1250 || line.EndMS != 3650 || !slices.Equal(line.Words, want) {
		t.Fatalf("word-timed line: %+v", line)
	}
	a.settings.LyricShift[tr.Ref()] = 210
	after := a.automationState()
	if after.Lyrics != nil || after.LyricsInfo.Revision != info.Revision || after.LyricsInfo.OffsetMS != 210 || info.OffsetMS != -175 {
		t.Fatalf("shift changed: %+v -> %+v", info, after.LyricsInfo)
	}
	// A change only to a word's end is still a new revision.
	changed := slices.Clone(lines)
	changed[0].Words = slices.Clone(lines[0].Words)
	changed[0].Words[0].End += time.Millisecond
	a.pl.SetLyrics(changed)
	if a.automationState().LyricsInfo.Revision <= after.LyricsInfo.Revision {
		t.Fatal("a word's time changed without a new revision")
	}
}

// No track, loading, no lyrics and an explicit instrumental marker are
// distinct, and plain text never exposes the player's sentinel times.
func TestAutomationLyricsStates(t *testing.T) {
	a := newTestApp()
	if s := a.automationState(); s.LyricsInfo != nil || s.Lyrics != nil {
		t.Fatal("lyrics without a track")
	}
	tr := testmusic.TrackFrom(music.Local, "file-1")
	a.pl.Cue([]music.Track{tr})
	read := func(status string) *automationLyrics {
		t.Helper()
		s, err := a.automationGetLyrics(automationRequest{Action: "get_lyrics", Source: tr.Source, ID: tr.ID})
		if err != nil {
			t.Fatal(err)
		}
		if s.LyricsInfo.Status != status || s.Lyrics == nil || s.Lyrics.Lines == nil || s.LyricsInfo.HasWordTiming {
			t.Fatalf("want %s, got %+v, lyrics %+v", status, s.LyricsInfo, s.Lyrics)
		}
		if status != "ready" && len(s.Lyrics.Lines) != 0 {
			t.Fatalf("%s gave lines %+v", status, s.Lyrics.Lines)
		}
		return s.Lyrics
	}
	read("loading")
	a.pl.SetLyrics(nil)
	read("none")
	a.pl.SetLyrics(lyrics.FromText("[00:00]作曲 : 示例\n[00:01]纯音乐，请欣赏"))
	read("instrumental")
	a.pl.SetLyrics(lyrics.FromText("plain\ntext"))
	plain := read("ready")
	if !plain.Plain || len(plain.Lines) != 2 || plain.Lines[0].StartMS != 0 || plain.Lines[1].EndMS != 0 || plain.Lines[1].Text != "text" {
		t.Fatalf("plain text: %+v", plain)
	}
	a.pl.SetLyrics(lyrics.FromText("[00:00]two words"))
	b, err := json.Marshal(read("ready"))
	if err != nil || strings.Contains(string(b), `"words":`) || !strings.Contains(string(b), `"timed":false`) {
		t.Fatalf("line-timed lyrics: %s, %v", b, err)
	}
}

// Reading a failed fetch reports the failure without asking the source
// again, and lyrics supplied afterwards replace the cached failure.
func TestAutomationLyricsFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		tr := testmusic.TrackFrom("demo", "007")
		calls := 0
		media := new(music.Sources)
		media.Set(&testmusic.Source{ID: tr.Source, Lyric: func(string) (*music.Lyrics, error) {
			calls++
			return nil, errors.New("offline")
		}})
		posts := make(chan func(), 1)
		a.pl = player.New(func(f func()) { posts <- f })
		a.pl.Media = media
		a.pl.Cue([]music.Track{tr})
		a.pl.ReloadLyrics(func(music.Track) bool { return true })
		(<-posts)() // The player's retries run on the test clock.
		before := calls
		poll := a.automationState()
		read, err := a.automationGetLyrics(automationRequest{Action: "get_lyrics", Source: tr.Source, ID: tr.ID})
		if err != nil || poll.LyricsInfo.Status != "failed" || *read.LyricsInfo != *poll.LyricsInfo ||
			read.Lyrics.Lines == nil || len(read.Lyrics.Lines) != 0 {
			t.Fatalf("failed fetch: poll %+v, read %+v, err %v", poll.LyricsInfo, read, err)
		}
		synctest.Wait()
		if calls != before {
			t.Fatalf("poll or read asked the source again: %d -> %d", before, calls)
		}
		a.pl.SetLyrics(lyrics.FromText("[00:00]recovered"))
		if info := a.automationState().LyricsInfo; info.Status != "ready" || info.Revision <= poll.LyricsInfo.Revision {
			t.Fatalf("failure survived new lyrics: %+v", info)
		}
	})
}

// A read must name the current source, audio and episode, even when
// several episodes share the audio or two sources share an ID.
func TestAutomationLyricsTarget(t *testing.T) {
	a := newTestApp()
	tr := testmusic.Episode("show", "e1", "007")
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(lyrics.FromText("[00:00]episode"))
	for _, tc := range []struct {
		source, id string
		episode    any
		code       string
	}{
		{"", tr.ID, "e1", "invalid_ref:"},
		{tr.Source, "", "e1", "invalid_ref:"},
		{tr.Source, tr.ID, 1, "invalid_args:"},
		{"other", tr.ID, "e1", "stale_target:"},
		{tr.Source, "7", "e1", "stale_target:"},
		{tr.Source, tr.ID, nil, "stale_target:"},
		{tr.Source, tr.ID, "e2", "stale_target:"},
	} {
		req := automationRequest{Action: "get_lyrics", Source: tc.source, ID: tc.id, Args: map[string]any{"episode_id": tc.episode}}
		if s, err := a.automationGetLyrics(req); s != nil || err == nil || !strings.HasPrefix(err.Error(), tc.code) {
			t.Errorf("read %+v: state %v error %v, want %s", req, s, err, tc.code)
		}
	}
	req := automationRequest{Action: "get_lyrics", Source: tr.Source, ID: tr.ID, Args: map[string]any{"episode_id": tr.EpisodeID}}
	if s, err := a.automationGetLyrics(req); err != nil || s.Track.EpisodeID != tr.EpisodeID || len(s.Lyrics.Lines) != 1 {
		t.Fatalf("current episode: %+v, %v", s, err)
	}
}
