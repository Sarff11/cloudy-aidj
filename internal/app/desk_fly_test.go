package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// deskTestLine is a line of mixed scripts sung word by word, half sung at
// deskTestPos.
func deskTestLine(words bool) deskMain {
	parts := []string{"我们在", "晚风里", "说再见 ", "Goodbye ", "かな"}
	m := deskMain{size: 32}
	at := time.Duration(0)
	for _, p := range parts {
		m.text += p
		if words {
			m.words = append(m.words, lyrics.Word{Text: p, Start: at, End: at + 400*time.Millisecond})
		}
		at += 400 * time.Millisecond
	}
	return m
}

// Down, the characters are the line as the lyrics' window shows it, to the
// pixel, in every style, sung word by word or not: that window takes over
// from them with nothing to see.
func TestDeskGlyphsLandOnTheLine(t *testing.T) {
	for _, style := range deskStyles {
		for _, words := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s-words-%v", style.id, words), func(t *testing.T) {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.DeskStyle = style.id
				a.settings.DeskWords = true
				m := deskTestLine(words)
				look := a.deskLookOf(style.id)
				pos := 900 * time.Millisecond
				draw := func(fn func(p nPainter)) *image.RGBA {
					// On nothing, as the lyrics' window is.
					tt := nui.NewTester(func() {
						nui.Box().Style(deskLayer).Draw(func(p *nui.Painter, _ nui.Rect) { fn(nPainter{p}) })
					}, 760, 120)
					defer tt.Close()
					tt.Frame()
					return tt.Image()
				}
				own := draw(func(p nPainter) {
					line := a.deskLie(m, "", pos, look, 1, 0, nil)
					line.move(40.4, 30.6)
					a.paintDeskMain(p, &line)
				})
				flown := draw(func(p nPainter) {
					a.paintDeskGlyphs(p, m, look, pos, 40.4, 30.6, func(int, ui.Rect) (float32, float32) { return 1, 0 }, 0, 0)
				})
				if n := pixelsApart(own, flown, 2); n > 0 {
					t.Errorf("%d pixels differ between the line and the characters down", n)
				}
			})
		}
	}
}

// pixelsApart counts the pixels of a and b more than by apart in a channel.
func pixelsApart(a, b *image.RGBA, by int) int {
	n := 0
	for i := 0; i+3 < len(a.Pix) && i+3 < len(b.Pix); i += 4 {
		for j := range 4 {
			d := int(a.Pix[i+j]) - int(b.Pix[i+j])
			if d > by || d < -by {
				n++
				break
			}
		}
	}
	return n
}

// The characters set off one after another, the last no later than
// deskGlyphLags after the first, however long the line.
func TestDeskFlyLags(t *testing.T) {
	for _, n := range []int{1, 2, 8, 40} {
		lag, total := deskFlyLags(n)
		if lag > deskGlyphLag || total > deskGlyphLags+deskGlyphFly || total < deskGlyphFly {
			t.Errorf("%d characters: %v apart, %v in all", n, lag, total)
		}
	}
}

// With NM_FRAMES set, saves the characters on their way out of the button,
// and back, a frame every 40 ms, in each style.
func TestDeskFlyFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, style := range []string{"glass", "outline"} {
		for _, opening := range []bool{true, false} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.DeskStyle = style
			m := deskTestLine(true)
			f := &deskFlight{opening: opening, line: m, from: ui.Rect{X: 900, Y: 330, W: 32, H: 32},
				desk: ui.Point{X: 40, Y: 10}, at: ui.Rect{X: 120, Y: 50, W: 600, H: 45}}
			_, total := deskFlyLags(len(deskGlyphs(a.deskShape(m), m)))
			for i, gone := 0, time.Duration(0); gone <= total+40*time.Millisecond; i, gone = i+1, gone+40*time.Millisecond {
				tt := nui.NewTester(func() {
					nui.Box().Style(deskLayer, s.Background(nc(ui.Hex("#5b6b7a")))).Draw(func(p *nui.Painter, _ nui.Rect) {
						a.paintDeskFly(nPainter{p}, f, min(gone, total))
					})
				}, 980, 380)
				tt.Frame()
				file, err := os.Create(filepath.Join(dir, fmt.Sprintf("deskfly-%s-%v-%02d.png", style, opening, i)))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, tt.Image()); err != nil {
					t.Fatal(err)
				}
				file.Close()
				tt.Close()
			}
		}
	}
}

// Standing, the character being sung is lit down its glyph as far as it is
// sung, not down its room: half sung, to about the middle of its ink.
func TestDeskStandingLitDownTheGlyph(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	look := a.deskLookOf("plain")
	look.unsung, look.sung, look.edge = ui.RGB(0, 0, 255), ui.RGB(255, 0, 0), ui.Color{}
	const size = 64
	pieces := []deskPiece{{text: "爱", h: size * deskStep}}
	tt := nui.NewTester(func() {
		nui.Box().Style(deskLayer, s.Background(s.RGB(0, 0, 0))).Draw(func(p *nui.Painter, _ nui.Rect) {
			a.paintDeskStood(nPainter{p}, standDesk(pieces, size, 800, 10, 10), look, func(int) ui.Color { return look.unsung }, 0.5, nil)
		})
	}, 100, 120)
	defer tt.Close()
	tt.Frame()
	img := tt.Image()
	top, bottom, lit := -1, -1, -1
	for y := range 120 {
		for x := range 100 {
			p := img.RGBAAt(x, y)
			if p.R > 100 || p.B > 100 {
				if top < 0 {
					top = y
				}
				bottom = y
			}
			if p.R > 100 && int(p.R)+20 >= int(p.B) { // at least half lit: the middle of the edge
				lit = y
			}
		}
	}
	if top < 0 {
		t.Fatal("nothing drawn")
	}
	if k := float32(lit-top) / float32(bottom-top); k < 0.4 || k > 0.62 {
		t.Errorf("half sung, lit down to %.2f of the glyph (rows %d–%d, lit to %d)", k, top, bottom, lit)
	}
}
