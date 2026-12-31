package app

import (
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A style whose playlists are slow to come does not hold up the one chosen
// after it.
func TestRoamStylesDoNotWait(t *testing.T) {
	old := fetchPlaylist
	defer func() { fetchPlaylist = old }()
	slow, asked := make(chan struct{}), make(chan struct{}, 1)
	fetchPlaylist = func(ref music.Ref) (*music.Playlist, error) {
		if ref.ID == "1" {
			asked <- struct{}{}
			<-slow
		}
		return &music.Playlist{ID: ref.ID, Tracks: []music.Track{song(neteaseNum(ref.ID), "x")}}, nil
	}
	r := &roamer{pools: map[string][]music.Playlist{"运动": {{ID: "1"}}, "助眠": {{ID: "2"}}}, dealing: map[string][]music.Track{}, played: map[music.Ref]bool{}}
	type dealt struct {
		songs []music.Track
		err   error
	}
	got := map[string]chan dealt{"运动": make(chan dealt, 1), "助眠": make(chan dealt, 1)}
	next := func(label string) {
		songs, err := r.next(label)
		got[label] <- dealt{songs, err}
	}
	go next("运动")
	wait(t, asked, "the slow style's playlist")
	go next("助眠")
	select {
	case d := <-got["助眠"]:
		if d.err != nil || len(d.songs) != 1 {
			t.Errorf("%+v", d)
		}
	case <-time.After(5 * time.Second):
		t.Error("the second style waits for the first")
	}
	close(slow)
	if d := wait(t, got["运动"], "the slow style"); d.err != nil || len(d.songs) != 1 {
		t.Errorf("%+v", d)
	}
}

// A style plays what the source has of it, and out of playlists only once the
// source has no more, or can't tell the style.
func TestRoamAsksTheSourceFirst(t *testing.T) {
	oldSongs, oldList := styleSongs, fetchPlaylist
	defer func() { styleSongs, fetchPlaylist = oldSongs, oldList }()
	asked := 0
	styleSongs = func(style, language string) ([]music.Track, error) {
		asked++
		if style != "sad" || language != "cantonese" {
			t.Errorf("asked for %q in %q", style, language)
		}
		return []music.Track{song(1, "a")}, nil
	}
	fetchPlaylist = func(ref music.Ref) (*music.Playlist, error) {
		return &music.Playlist{ID: ref.ID, Tracks: []music.Track{song(2, "b")}}, nil
	}
	r := &roamer{pools: map[string][]music.Playlist{"伤感|粤语": {{ID: "9"}}}, dealing: map[string][]music.Track{}, played: map[music.Ref]bool{}}
	for i, want := range []string{"1", "2"} {
		got, err := r.next("伤感|粤语")
		if err != nil || len(got) != 1 || got[0].ID != want {
			t.Fatalf("batch %d: %+v, %v", i, got, err)
		}
	}
	if asked != 2 {
		t.Errorf("asked the source %d times", asked)
	}
}

// 伤感 found a playlist of DJ remixes by its name and played it to its end.
// Out of playlists come no remixes, nor any song of a playlist full of them,
// unless the style is of remixes.
func TestRoamKeepsOutRemixes(t *testing.T) {
	oldSongs, oldList := styleSongs, fetchPlaylist
	defer func() { styleSongs, fetchPlaylist = oldSongs, oldList }()
	styleSongs = func(string, string) ([]music.Track, error) { return nil, music.ErrUnsupported }
	fetchPlaylist = func(ref music.Ref) (*music.Playlist, error) {
		if ref.ID == "1" {
			return &music.Playlist{ID: "1", Tracks: []music.Track{song(1, "一首歌 (DJ版)"), song(2, "另一首 Remix"), song(3, "没写明的")}}, nil
		}
		return &music.Playlist{ID: "2", Tracks: []music.Track{song(4, "a"), song(5, "b"), song(6, "c"), song(7, "d"), song(8, "e"), song(9, "伴奏")}}, nil
	}
	for label, want := range map[string]int{"经典": 5, "慢摇 DJ": 8} {
		r := &roamer{pools: map[string][]music.Playlist{label: {{ID: "1"}, {ID: "2"}}}, dealing: map[string][]music.Track{}, played: map[music.Ref]bool{}}
		got, err := r.next(label)
		if err != nil || len(got) != want {
			t.Errorf("%s: %d songs, want %d: %+v, %v", label, len(got), want, got, err)
		}
	}
}
