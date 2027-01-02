package app

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

func openLyricMenu(t *testing.T, lines []lyrics.Line, pos time.Duration, target string) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "曲", Duration: 180000})})
	a.pl.SetLyrics(lines)
	a.pl.Seek(pos)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	settle(tt)
	if err := tt.RightClick(target); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.menu.open || a.pl.Position() != pos {
		t.Fatalf("right click: menu open %v, position %v, want open at %v", a.menu.open, a.pl.Position(), pos)
	}
	return a, tt
}

func checkLyricCopy(t *testing.T, tt *ui.Tester, action, want string) {
	t.Helper()
	var copied string
	old := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = old }()
	if err := chooseItem(tt, action); err != nil {
		t.Fatal(err)
	}
	if copied != want {
		t.Fatalf("copied %q, want %q", copied, want)
	}
}

// Right-clicking either part of a line copies only the requested text.
// Left-clicking the line still seeks to it.
func TestCopyLyricLine(t *testing.T) {
	lines := lyrics.FromText("[00:00.00]上一句\n[00:08.00]示例原文\n[00:16.00]下一句")
	lines[1].Translation = "示例译文"
	lines[1].Roman = "example"
	a, tt := openLyricMenu(t, lines, 0, "示例原文")
	checkLyricCopy(t, tt, "复制原文", "示例原文")
	settle(tt)
	if err := tt.Click("示例原文"); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Position(); got != 8*time.Second {
		t.Fatalf("left click sought to %v", got)
	}
	_, tt = openLyricMenu(t, lines, 0, "示例译文")
	checkLyricCopy(t, tt, "复制原文和翻译", "示例原文\n示例译文")
}

// Lines without a translation offer only the original, with or without times.
func TestCopyLyricLineWithoutTranslation(t *testing.T) {
	for _, lines := range [][]lyrics.Line{
		lyrics.FromText("[00:00.00]第一句\n[00:08.00]第二句"),
		lyrics.FromText("第一句\n\n第二句"),
	} {
		_, tt := openLyricMenu(t, lines, 0, "第二句")
		if _, ok := tt.Find("复制原文和翻译"); ok {
			t.Fatal("offered a missing translation")
		}
		checkLyricCopy(t, tt, "复制原文", "第二句")
	}
}

// Following the next line used to dismiss the menu before a choice was made.
func TestLyricMenuDuringPlayback(t *testing.T) {
	lines := make([]lyrics.Line, 24)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * time.Second, End: time.Duration(i+1) * time.Second, Text: "行" + strconv.Itoa(i)}
	}
	a, tt := openLyricMenu(t, lines, 10*time.Second, "行10")
	a.pl.Seek(11 * time.Second)
	a.redraw()
	settle(tt)
	checkLyricCopy(t, tt, "复制原文", "行10")
}
