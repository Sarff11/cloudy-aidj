package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

func heldLine(words ...lyrics.Word) lyrics.Line {
	l := lyrics.Line{Timed: true, Words: words, At: words[0].Start, End: words[len(words)-1].End}
	for _, wd := range words {
		l.Text += wd.Text
	}
	return l
}

func heldLayout(l lyrics.Line) *sweepLayout {
	return layoutSweep(l.Words, lineFont{size: 40, weight: 800, lineHeight: 1.25}, 600, npLyricSpacing, false)
}

func TestHeldForce(t *testing.T) {
	for _, c := range []struct {
		text string
		held time.Duration
		want bool
	}{
		{"云", 900 * time.Millisecond, false},
		{"云", 1100 * time.Millisecond, true},
		{"stay ", 2 * time.Second, true},
		{"unbelievable", 1200 * time.Millisecond, false}, // only sung slowly
		{"把心事说给", 1500 * time.Millisecond, false},        // timed by the phrase
		{" ", 3 * time.Second, false},
	} {
		if got := heldForce(c.text, c.held.Seconds()) > 0; got != c.want {
			t.Errorf("%q held %v moves: %v, want %v", c.text, c.held, got, c.want)
		}
	}
}

// The letters of a word held move one after another, and are at rest before
// it is sung, once it has settled, and by the time the next line begins.
func TestHeldPoses(t *testing.T) {
	ms := time.Millisecond
	l := heldLine(lyrics.Word{Text: "we ", End: 400 * ms}, lyrics.Word{Text: "stay", Start: 400 * ms, End: 2800 * ms})
	lay := heldLayout(l)
	at := func(next, pos time.Duration) []heldPose { return lay.heldPoses(l, next, pos, 40, 1) }
	up := func(ps []heldPose) (n int) {
		for i := range ps {
			if ps[i].dy != 0 || ps[i].light > 0 {
				n++
			}
		}
		return
	}
	if n := up(at(0, 300*ms)); n != 0 {
		t.Errorf("%d letters up before the word is sung", n)
	}
	early, late := at(0, 700*ms), at(0, 2600*ms)
	if len(late) != 4 || up(early) != 1 || up(late) != 4 {
		t.Errorf("%d letters up early and %d late, want 1 and 4", up(early), up(late))
	}
	if early[0].dy >= 0 || early[0].scale <= 1 {
		t.Errorf("the first letter is at %+v, want it up and larger", early[0])
	}
	if n := up(at(0, 3600*ms)); n != 0 {
		t.Errorf("%d letters up once settled", n)
	}
	if n := up(at(2800*ms, 2800*ms)); n != 0 {
		t.Errorf("%d letters up as the next line begins", n)
	}
	for _, hp := range lay.heldPoses(l, 0, 2600*ms, 40, 0) {
		if hp.moved() || hp.light == 0 {
			t.Errorf("without motion a letter is at %+v, want it lit and still", hp)
		}
	}
}

// A script whose letters join moves as whole words.
func TestHeldJoined(t *testing.T) {
	l := heldLine(lyrics.Word{Text: "سلام", End: 3 * time.Second})
	if ps := heldLayout(l).piecesOf(0, l.Words[0].Text); len(ps) != 1 {
		t.Errorf("%d pieces of a joined word, want 1", len(ps))
	}
}

// heldShot is the line at pos, with its glow at level, the next one at next,
// 0 for none.
func heldShot(l lyrics.Line, next, pos time.Duration, level float64, motion int) *image.RGBA {
	a := &app{settings: settings{GlowLevel: level, LyricHeld: true}, glowColor: style.RGB(255, 236, 222), sweepPosFixed: pos, motion: motion}
	st := linesStyle{size: 40, weight: 800, lineHeight: 1.25}
	tt := ui.NewTester(func() {
		a.liveHere()
		ui.Current().Root().Style(style.Background(style.RGB(58, 30, 50)))
		ui.Box().Style(style.Position(style.Absolute), style.Left(24), style.Top(20), style.Width(420), style.Height(60)).Children(func() {
			if level > 0 {
				a.lineGlow(l, next, st)
			}
			ui.Box().Style(fills).Draw(func(p *ui.Painter, r ui.Rect) { a.paintLineSung(p, r, l, next, st) })
		})
	}, 460, 96)
	return tt.Image()
}

// Drawn apart, the letters at rest are where the line has them, to the pixel.
func TestHeldAtRestIsTheLine(t *testing.T) {
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	word := func(end time.Duration) lyrics.Line {
		return heldLine(lyrics.Word{Text: "把心事", End: 600 * time.Millisecond}, lyrics.Word{Text: "stay", Start: 600 * time.Millisecond, End: end})
	}
	// Both sung long ago: one held, one not.
	if !bytes.Equal(heldShot(word(3*time.Second), 0, 6*time.Second, 0, motionFull).Pix, heldShot(word(1100*time.Millisecond), 0, 6*time.Second, 0, motionFull).Pix) {
		t.Error("a word held is not back where the line has it")
	}
	if bytes.Equal(heldShot(word(3*time.Second), 0, 2800*time.Millisecond, 0, motionFull).Pix, heldShot(word(3*time.Second), 0, 2800*time.Millisecond, 0, motionOff).Pix) {
		t.Error("a word held does not move")
	}
}

// With NM_FRAMES set, saves words held as they are sung, for looking at.
func TestHeldFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	ms := time.Millisecond
	for name, l := range map[string]lyrics.Line{
		"zh":  heldLine(lyrics.Word{Text: "把心事说给", End: 600 * ms}, lyrics.Word{Text: "云", Start: 600 * ms, End: 3200 * ms}),
		"en":  heldLine(lyrics.Word{Text: "we could ", End: 600 * ms}, lyrics.Word{Text: "stay", Start: 600 * ms, End: 3200 * ms}),
		"run": heldLine(lyrics.Word{Text: "等晚霞", End: 600 * ms}, lyrics.Word{Text: "散", Start: 600 * ms, End: 1800 * ms}, lyrics.Word{Text: "开", Start: 1800 * ms, End: 3200 * ms}),
	} {
		sheet := image.NewRGBA(image.Rect(0, 0, 460, 96*8))
		for i := range 8 {
			img := heldShot(l, 0, time.Duration(500+i*450)*ms, 0.5, motionFull)
			copy(sheet.Pix[i*96*sheet.Stride:], img.Pix)
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("held-%s.png", name)))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, sheet)
		f.Close()
	}
}

// A letter is lit by where the line has it, not by where it is moved to: far
// along a line, that was tens of pixels off, and a word lit ahead of the
// singing went dim again as it settled.
func TestHeldLitInPlace(t *testing.T) {
	sweepShaderAlways = true
	defer func() { sweepShaderAlways = false }()
	ms := time.Millisecond
	l := heldLine(lyrics.Word{Text: "And we could ", End: 600 * ms}, lyrics.Word{Text: "stay", Start: 600 * ms, End: 3200 * ms})
	lit := func(pos time.Duration, motion int) int {
		n, img := 0, heldShot(l, 3500*ms, pos, 0, motion)
		for i := 0; i < len(img.Pix); i += 4 {
			if min(img.Pix[i], img.Pix[i+1], img.Pix[i+2]) > 200 {
				n++
			}
		}
		return n
	}
	for _, pos := range []time.Duration{1600 * ms, 2600 * ms, 3000 * ms} {
		// Larger, the letters are of a few more pixels.
		if n, still := lit(pos, motionFull), lit(pos, motionOff); n < still || n > still+still/20 {
			t.Errorf("%d pixels lit at %v, want about the %d of the word at rest", n, pos, still)
		}
	}
}

// The setting is on by default, and is kept once off; a file from before it
// has it on.
func TestLyricHeldSettingKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"npLight":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if !s.LyricHeld {
		t.Error("off in a file from before the setting")
	}
	s.LyricHeld = false
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if loadSettingsFrom(path).LyricHeld {
		t.Error("on again after it was put off")
	}
}
