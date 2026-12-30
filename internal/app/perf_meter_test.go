package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/memuse"
	"github.com/nya-owo/cloudy/internal/music"
)

const perfMs = time.Millisecond

// perfSecondOf has m take a second of n frames of ms each, and then tick.
func perfSecondOf(m *perfMeter, at *time.Time, n int, took time.Duration, jump perfJumped, did string) {
	for range n {
		m.frame(ui.FrameTiming{Total: took, Paint: took})
	}
	*at = at.Add(time.Second)
	m.tick(perfSample{at: *at, use: memuse.Use{Private: 186 << 20, Commit: 412 << 20, GoUsed: 90 << 20, GoFree: 38 << 20}, cpu: 1.24, gpu: 3},
		ui.GraphicsMemory{Images: 40 << 20, Drawings: 20 << 20, Process: 142 << 20}, did, jump)
}

func newTestMeter() (*perfMeter, *time.Time) {
	at := time.Date(2026, 12, 28, 14, 26, 0, 0, time.Local)
	m := &perfMeter{shown: ui.NewSignal(perfShown{}).OwnedWrite(), refresh: 60, from: at, out: true}
	return m, &at
}

// The verdict, the slow frames and the mark on them come and go together.
func TestPerfVerdict(t *testing.T) {
	m, at := newTestMeter()
	tick := func(n int, took time.Duration, did string) perfShown {
		perfSecondOf(m, at, n, took, perfJumped{}, did)
		return m.full
	}
	if v := tick(60, 5*perfMs, ""); v.verdict != perfSmooth || v.frames != "60 帧/秒" || v.slow != 0 || v.why != "最近一分钟没有卡顿" {
		t.Errorf("smooth: %+v", v)
	}
	if v := tick(2, 5*perfMs, ""); v.verdict != perfIdle || v.frames != "空闲" {
		t.Errorf("idle: %v %q", v.verdict, v.frames)
	}
	// One frame a little late nobody sees.
	m.frame(ui.FrameTiming{Total: 25 * perfMs, Paint: 25 * perfMs})
	if v := tick(59, 5*perfMs, ""); v.verdict != perfSmooth || v.slow != 0 {
		t.Errorf("one late frame: %v, %d slow", v.verdict, v.slow)
	}
	if v := tick(20, 40*perfMs, "打开「每日推荐」"); v.verdict != perfJanky || v.slow != 21 || v.why != "14:26 打开「每日推荐」，最慢一帧 40 ms" || !v.bars[perfBars-1].bad {
		t.Errorf("janky: %v, %d slow, %q", v.verdict, v.slow, v.why)
	}
	var v perfShown
	for range 11 {
		v = tick(60, 5*perfMs, "")
	}
	if v.verdict != perfSmooth || v.slow != 0 || !strings.HasPrefix(v.why, "上次 14:26 ") {
		t.Errorf("over: %v, %d slow, %q", v.verdict, v.slow, v.why)
	}
}

// Memory that jumped is what the pane tells of, and its parts add up.
func TestPerfMemory(t *testing.T) {
	m, at := newTestMeter()
	perfSecondOf(m, at, 60, 5*perfMs, perfJumped{at: *at, grown: 420 << 20, after: "打开「每日推荐」"}, "")
	v := m.full
	if !v.memHot || v.why != "14:26 打开「每日推荐」，内存涨了 420 MB" {
		t.Errorf("hot %v, %q", v.memHot, v.why)
	}
	if v.mem != 186 || v.used+v.spare+v.rest != v.mem || v.video != "142 MB" {
		t.Errorf("%d = %d + %d + %d, video %q", v.mem, v.used, v.spare, v.rest, v.video)
	}
}

// Shut, the pane's own numbers change nothing on screen, so draw nothing;
// and a frame the pane drew itself is not one of the app's.
func TestPerfDrawsLittle(t *testing.T) {
	m, at := newTestMeter()
	m.out = false
	perfSecondOf(m, at, 0, 0, perfJumped{}, "")
	perfSecondOf(m, at, 1, 5*perfMs, perfJumped{}, "")
	if n := m.secs[1].frames; n != 0 {
		t.Errorf("counted the pane's own frame: %d", n)
	}
	was := m.shown.Peek()
	perfSecondOf(m, at, 3, 5*perfMs, perfJumped{}, "")
	if m.own || m.shown.Peek() != was {
		t.Error("shut, it showed numbers that did not change")
	}
}

// Every page has its name.
func TestPerfPagesNamed(t *testing.T) {
	for page := range automationPages {
		if int(page) >= len(perfPages) || perfPages[page] == "" {
			t.Errorf("page %q has no name", automationPages[page])
		}
	}
}

// Less room takes the GPU first, then the CPU, the frames and the memory:
// what is wrong stays.
func TestPerfFit(t *testing.T) {
	last := 9
	for room := float32(600); room > 0; room-- {
		f := perfFits(room, perfShown{mem: 1234, memHot: true, slow: 30})
		if f.gpu && !f.cpu || f.cpu && !f.frames || f.frames && !f.mem || f.mem && !f.slow {
			t.Fatalf("%v: %+v", room, f)
		}
		n := int(b2f(f.slow) + b2f(f.mem) + b2f(f.frames) + b2f(f.cpu) + b2f(f.gpu))
		if n > last {
			t.Fatalf("%v: less room shows more", room)
		}
		last = n
	}
}

// Frames a busy GPU holds back are slow, though the app spends little on
// them; as far apart with the GPU free, they are meant to be.
func TestPerfBusyGPU(t *testing.T) {
	for gpu, want := range map[float64]perfVerdict{97: perfJanky, 12: perfSmooth} {
		m, at := newTestMeter()
		for i := range 40 {
			m.frame(ui.FrameTiming{Start: at.Add(time.Duration(i) * 25 * perfMs), Total: 3 * perfMs})
		}
		*at = at.Add(time.Second)
		m.tick(perfSample{at: *at, gpu: gpu}, ui.GraphicsMemory{}, "", perfJumped{})
		if v := m.full; v.verdict != want || (v.slow > 0) != (want == perfJanky) {
			t.Errorf("GPU %v%%: %v, %d slow, %q", gpu, v.verdict, v.slow, v.why)
		}
	}
}

// A display of 240 Hz makes no frame of 5 ms slow.
func TestPerfFastDisplay(t *testing.T) {
	m, at := newTestMeter()
	m.refresh = 240
	perfSecondOf(m, at, 200, 5*perfMs, perfJumped{}, "")
	if m.full.verdict != perfSmooth {
		t.Errorf("%+v", m.full)
	}
}

// The pane goes on a press outside and on Esc, which leaves Now Playing
// under it open; and a press where the line is only shuts it.
func TestPerfPaneShuts(t *testing.T) {
	for _, np := range []bool{false, true} {
		a := perfTestApp()
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
		a.pl.SetLyrics(nil)
		a.nowPlaying = np
		tt := ui.NewTester(a.view, 880, 780)
		settle(tt)
		at := time.Now()
		a.meter.from = at
		perfSecondOf(a.meter, &at, 60, 5*perfMs, perfJumped{}, "")
		settle(tt)
		line, _ := tt.Find("性能面板")
		p := ui.Point{X: line.X + line.W/2, Y: line.Y + line.H/2}
		for name, shut := range map[string]func(){
			"a press outside": func() { tt.ClickAt(ui.Point{X: 300, Y: 760}) },
			"Esc":             func() { tt.Key(0, ui.KeyEscape) },
		} {
			tt.ClickAt(p)
			settle(tt)
			settle(tt)
			if !a.meter.open {
				t.Fatalf("now playing %v: did not open", np)
			}
			shut()
			settle(tt)
			if a.meter.open {
				t.Errorf("now playing %v: %s left it open", np, name)
			}
			if a.nowPlaying != np {
				t.Errorf("now playing %v: %s went through to what is under it", np, name)
			}
			settle(tt)
		}
		if np {
			tt.ClickAt(p)
			settle(tt)
			settle(tt)
			tt.ClickAt(p)
			settle(tt)
			if a.meter.open {
				t.Error("under it, the line opened it again")
			}
		}
	}
}

func perfTestApp() *app {
	a := newTestApp()
	accentHome(a)
	a.perf = &perfLog{read: func() memuse.Use { return memuse.Use{} }, note: func(string, ...any) {}}
	a.settings.PerfPane = true
	return a
}

// The line opens the pane and the chevron shuts it. The report names no song.
func TestPerfPane(t *testing.T) {
	a := perfTestApp()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "秘密歌名", Duration: 200000})})
	copied := ""
	was := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = was }()
	tt := ui.NewTester(a.view, 1180, 780)
	settle(tt)
	at := time.Now()
	a.meter.from = at
	perfSecondOf(a.meter, &at, 60, 5*perfMs, perfJumped{}, "")
	settle(tt)
	if !tt.HasText("186 MB") {
		t.Fatal("no line in the title bar")
	}
	if err := tt.Click("性能面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	for _, want := range []string{"流畅", "可回收 38", "142 MB", "复制报告"} {
		if !tt.HasText(want) {
			t.Errorf("the pane does not say %q", want)
		}
	}
	if err := tt.Click("复制报告"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !strings.Contains(copied, "内存 186 MB（程序 90 + 可回收 38 + 图形和系统 58），已提交 412 MB") || strings.Contains(copied, "秘密") {
		t.Errorf("copied:\n%s", copied)
	}
	t.Logf("copied:\n%s", copied)
	if err := tt.Click("收起性能面板"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	if tt.HasText("复制报告") {
		t.Error("the pane stayed")
	}
	a.settings.PerfPane = false
	a.redraw()
	settle(tt)
	if tt.HasText("186 MB") {
		t.Error("switched off, the line stayed")
	}
}

// With NM_FRAMES set, saves the line and the pane as they come, for looking
// at them.
func TestPerfFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, c := range []struct {
		name     string
		w, h     float32
		dark, np bool
		bad      bool
	}{{"light", 1180, 780, false, false, false}, {"dark-bad", 1180, 780, true, false, true}, {"light-bad", 1180, 780, false, false, true},
		{"narrow-bad", 880, 580, false, false, true}, {"np", 1180, 780, false, true, false}, {"np-narrow-bad", 880, 580, false, true, true}} {
		a := perfTestApp()
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
		a.pl.SetLyrics(nil)
		a.nowPlaying = c.np
		tt := ui.NewTester(a.view, c.w, c.h)
		tt.SetDark(c.dark)
		settle(tt)
		at := time.Now()
		a.meter.from = at
		for i := range 60 {
			n, took := 60, time.Duration(3+i%5)*perfMs
			switch {
			case i > 20 && i < 30:
				n = 0
			case c.bad && i > 52:
				n, took = 30, 45*perfMs
			}
			perfSecondOf(a.meter, &at, n, took, perfJumped{}, "打开「每日推荐」")
		}
		save := func(what string) {
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("perf-%s-%s.png", c.name, what)))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		settle(tt)
		tt.MoveTo(ui.Point{X: c.w / 2, Y: c.h / 2})
		settle(tt)
		save("line")
		if line, ok := tt.Find("性能面板"); c.np && (!ok || line.X < c.w/2+19) {
			t.Errorf("%s: the line at %v is over the chevron", c.name, line)
		}
		if err := tt.Click("性能面板"); err != nil {
			t.Fatal(c.name, err)
		}
		for i := range 3 {
			tt.Frame()
			tt.Advance(60 * perfMs)
			if c.name == "light" {
				save(fmt.Sprint("grow", i))
			}
		}
		settle(tt)
		settle(tt)
		save("pane")
	}
}

// Pressed again while it shuts, the line opens the pane again, wherever it
// has got to: over the line, as on a page, or under it, as in a narrow Now
// Playing.
func TestPerfPaneTurnsBack(t *testing.T) {
	for _, np := range []bool{false, true} {
		for _, after := range []time.Duration{20, 60, 100, 140, 180, 220, 260, 320, 400} {
			a := perfTestApp()
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
			a.pl.SetLyrics(nil)
			a.nowPlaying = np
			w := float32(1180)
			if np {
				w = 880
			}
			tt := ui.NewTester(a.view, w, 780)
			settle(tt)
			at := time.Now()
			a.meter.from = at
			perfSecondOf(a.meter, &at, 60, 5*perfMs, perfJumped{}, "")
			settle(tt)
			line, _ := tt.Find("性能面板")
			p := ui.Point{X: line.X + line.W/2, Y: line.Y + line.H/2}
			tt.ClickAt(p)
			settle(tt)
			settle(tt)
			if err := tt.Click("收起性能面板"); err != nil {
				t.Fatal(err)
			}
			for d := time.Duration(0); d < after; d += 20 {
				tt.Frame()
				tt.Advance(20 * perfMs)
			}
			tt.Frame()
			tt.ClickAt(p)
			if !a.meter.open {
				t.Errorf("now playing %v: %v ms into shutting, a press did not open it", np, int(after))
			}
		}
	}
}
