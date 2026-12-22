package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// With NM_BURN set to a folder, saves one card burning at the times in
// NM_BURN_AT (ms, comma separated), on the CPU.
func TestBurnCardFrames(t *testing.T) {
	dir := os.Getenv("NM_BURN")
	if dir == "" {
		t.Skip("NM_BURN not set")
	}
	os.MkdirAll(dir, 0o755)
	src, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", "cover-colors.jpg"))
	thumb := readPageThumb(src)
	var ms []int
	for _, f := range strings.Split(os.Getenv("NM_BURN_AT"), ",") {
		var v int
		fmt.Sscan(f, &v)
		ms = append(ms, v)
	}
	dark := os.Getenv("NM_BURN_DARK") != ""
	for _, at := range ms {
		now := time.Duration(at) * time.Millisecond
		tt := ui.NewTester(func() {
			c := ui.Current()
			pal := paletteFor(c.Theme())
			ui.Box().Style(s.Width(300), s.Height(260), s.Background(pal.bg)).Children(func() {
				card := ui.Box().Key("card").Style(s.Position(s.Absolute), s.Left(64), s.Top(110), s.Width(pageCardW), s.Height(pageCardH), s.Radius(14))
				card.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(r, 14, func() { drawPagePreview(p, r, thumb, 1, false, pal.dark, pal.bg, pal.text) })
					p.Border(r, pal.text.Alpha(0.08), 1, 14)
				})
				card.Effect(burnEffect(now, pageBurnFrom(24), pageCardW, pageCardH, 14, pal.dark))
				card.Children(func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(8), s.Top(8), s.Width(24), s.Height(24), s.Radius(999), s.Background(dangerColor))
				})
				ui.Box().Style(s.Position(s.Absolute), s.Left(64), s.Top(110), s.Width(pageCardW), s.Height(pageCardH)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
					drawBurnParticles(p, r, now, pageBurnFrom(24), pal.dark)
				})
			})
		}, 300, 260)
		tt.SetDark(dark)
		start := time.Now()
		tt.Frame()
		f, _ := os.Create(filepath.Join(dir, fmt.Sprintf("burn-%04d.png", at)))
		png.Encode(f, tt.Image())
		f.Close()
		t.Logf("%d ms drawn in %v", at, time.Since(start))
	}
}
