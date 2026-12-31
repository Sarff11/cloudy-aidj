package app

import (
	"cmp"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/gpuuse"
	"github.com/nya-owo/cloudy/internal/memuse"
)

// The performance pane's numbers. The main window's frames come to perfMeter
// as they end (Context.WatchFrames), the rest once a second from perfSampler,
// beside the main thread. All of it runs only with settings.PerfPane.
const (
	perfBars = 56 // the seconds the pane shows, a bar each
	// perfStill is how many frames a second are too few to tell a rate by: a
	// window where little changes draws little.
	perfStill = 10
	// A second is bad with perfSlows slow frames in it, or one that took
	// perfStall: a single one a little late, as a page opens, nobody sees.
	perfSlows = 3
	perfStall = 100 * time.Millisecond
	// perfLate is how long a frame may take on any display: one of 240 Hz
	// that misses a refresh nobody sees.
	perfLate = time.Second / 60
	// A GPU this busy, in percent, holds the frames back: they come perfGap
	// apart or more, though each takes the app little. Further apart than
	// perfPause, nothing moved between them.
	perfFull  = 90
	perfGap   = 20 * time.Millisecond
	perfPause = 250 * time.Millisecond
	// perfBadFor is how long after a bad second the pane says so, and
	// perfTold how long it tells when that was.
	perfBadFor = 10 * time.Second
	perfTold   = 10 * time.Minute
	// perfJumpFor is how long memory that jumped is marked.
	perfJumpFor = 30 * time.Second
)

// perfVerdict is what the pane says first.
type perfVerdict int

const (
	perfSmooth perfVerdict = iota
	perfIdle
	perfJanky
)

// perfBar is a second in the pane: how tall its slowest frame stands, 0 for
// a second that drew nothing, and whether it was bad.
type perfBar struct {
	h   int
	bad bool
}

// perfShown is what the line in the title bar and the pane show. It is
// comparable: only one that differs is shown, and draws a frame.
type perfShown struct {
	verdict          perfVerdict
	mem              int // MB
	memHot, shared   bool
	cpu, gpu, frames string // gpu "" where the system doesn't tell
	slow             int    // slow frames in the last minute, while janky

	// The pane's own, left out while it is shut.
	why               string
	used, spare, rest int // MB, mem in all
	video             string
	bars              [perfBars]perfBar
}

// perfSample is what perfSampler reads.
type perfSample struct {
	at       time.Time
	use      memuse.Use
	cpu, gpu float64 // percent, less than 0 while unknown
}

// perfSecond is what the frames of a second came to.
type perfSecond struct {
	frames, slow int
	slowest      ui.FrameTiming
	apart        int           // frames that came perfGap after the last
	gap          time.Duration // the longest of those waits
	full         bool          // the GPU held them back: they are among the slow
}

// worst is how long the listener waited for a frame at most.
func (s perfSecond) worst() time.Duration {
	if s.full {
		return max(s.gap, s.slowest.Total)
	}
	return s.slowest.Total
}

func (s perfSecond) bad() bool { return s.slow >= perfSlows || s.slowest.Total >= perfStall }

type perfTrouble struct {
	at      time.Time // the last bad second
	since   time.Time // the first of those that followed each other
	after   string    // what the listener did just before, if anything
	slowest time.Duration
	full    bool // the GPU was too busy
}

// perfMeter is the performance pane's state, on the main thread.
type perfMeter struct {
	open    bool // the pane is out
	out     bool // it is on screen, on its way back too
	copied  time.Time
	failed  bool // the last copy
	shown   *ui.Signal[perfShown]
	beside  *ui.Signal[float32] // how wide the playlist's name is, in the title bar, while it shows
	full    perfShown           // what shown would be with the pane out
	sample  perfSample
	drawing ui.GraphicsMemory
	refresh float32
	asked   time.Time // when refresh was
	cur     perfSecond
	from    time.Time // when cur began
	last    time.Time // when the last frame began
	secs    []perfSecond
	trouble perfTrouble
	own     bool // the last tick changed what shows, which draws a frame of the pane's own
}

// perfOf returns the meter, made as it is first asked for.
func (a *app) perfOf() *perfMeter {
	if a.meter == nil {
		a.meter = &perfMeter{shown: ui.NewSignal(perfShown{}).OwnedWrite(), beside: ui.NewSignal(float32(0)).OwnedWrite()}
	}
	return a.meter
}

// frame counts a frame of the main window. It runs in every one.
func (m *perfMeter) frame(f ui.FrameTiming) {
	m.cur.frames++
	if f.Total > m.cur.slowest.Total {
		m.cur.slowest = f
	}
	if d := f.Start.Sub(m.last); d >= perfGap && d < perfPause {
		m.cur.apart++
		m.cur.gap = max(m.cur.gap, d)
	}
	m.last = f.Start
	// Late by its own work, or by twice that with the wait for the display,
	// which present may hold.
	every := perfLate
	if m.refresh > 0 {
		every = max(every, time.Duration(float64(time.Second)/float64(m.refresh)))
	}
	if f.Total-f.Present > every || f.Total > 2*every {
		m.cur.slow++
	}
}

// tick ends a second: s is what was read of the app, did and jump what
// perf.log knows.
func (m *perfMeter) tick(s perfSample, drawing ui.GraphicsMemory, did string, jump perfJumped) {
	sec, took := m.cur, s.at.Sub(m.from)
	m.cur, m.from = perfSecond{}, s.at
	if m.own && sec.frames == 1 {
		sec = perfSecond{} // the one the pane itself drew
	}
	if s.gpu >= perfFull && sec.apart >= perfSlows {
		sec.full, sec.slow = true, max(sec.slow, sec.apart)
	}
	if m.secs = append(m.secs, sec); len(m.secs) > perfBars {
		m.secs = m.secs[1:]
	}
	m.sample, m.drawing = s, drawing
	if sec.bad() {
		if t := &m.trouble; s.at.Sub(t.at) > perfBadFor {
			*t = perfTrouble{since: s.at, after: did}
		}
		m.trouble.at = s.at
		m.trouble.slowest = max(m.trouble.slowest, sec.worst())
		m.trouble.full = m.trouble.full || sec.full
	}
	m.full = m.work(sec, took, jump)
	m.own = m.show()
}

// work works out what shows.
func (m *perfMeter) work(sec perfSecond, took time.Duration, jump perfJumped) perfShown {
	const mb = 1 << 20
	u, now := m.sample.use, m.sample.at
	v := perfShown{mem: int(u.Private / mb), shared: u.Shared, cpu: perfPercent(m.sample.cpu), frames: "空闲"}
	// Go's memory may be out of the working set: never more than there is.
	v.used = min(int(u.GoUsed/mb), v.mem)
	v.spare = min(int(u.GoFree/mb), v.mem-v.used)
	v.rest = v.mem - v.used - v.spare
	if m.sample.gpu != perfNone {
		v.gpu = perfPercent(m.sample.gpu)
	}
	if m.drawing.Process > 0 {
		v.video = fmt.Sprintf("%d MB", m.drawing.Process/mb)
	}
	janky := !m.trouble.at.IsZero() && now.Sub(m.trouble.at) < perfBadFor
	v.verdict = perfIdle
	if rate := float64(sec.frames) / max(took.Seconds(), 0.5); sec.frames >= perfStill || janky && sec.frames > 0 {
		if m.refresh > 0 {
			rate = min(rate, float64(m.refresh))
		}
		v.verdict, v.frames = perfSmooth, fmt.Sprintf("%.0f 帧/秒", rate)
	}
	if janky {
		v.verdict = perfJanky
		for _, s := range m.secs {
			v.slow += s.slow
		}
	}
	v.memHot = !jump.at.IsZero() && now.Sub(jump.at) < perfJumpFor
	// Fewer than half the display's, and none late, as over a backdrop that
	// moves slowly on purpose.
	sparing := v.verdict == perfSmooth && float64(sec.frames)/max(took.Seconds(), 0.5) < float64(cmp.Or(m.refresh, 60))/2
	v.why = m.why(v, now, jump, sparing)
	at := perfBars - len(m.secs)
	for i, s := range m.secs {
		if s.frames > 0 {
			// By the root: 5 ms and 30 stay apart, and 34 ms fills it.
			ms := float64(s.worst()) / float64(time.Millisecond)
			v.bars[at+i] = perfBar{h: int(max(3, math.Round(30*min(1, math.Sqrt(ms/34))))), bad: s.bad()}
		}
	}
	return v
}

// why is the line under the verdict: what went wrong and when, or that
// nothing did; sparing, that so few frames are meant.
func (m *perfMeter) why(v perfShown, now time.Time, jump perfJumped, sparing bool) string {
	t := m.trouble
	slowed, jumped := !t.at.IsZero() && now.Sub(t.at) < perfTold, !jump.at.IsZero() && now.Sub(jump.at) < perfTold
	if slowed || jumped {
		at, after, what := t.since, t.after, fmt.Sprintf("最慢一帧 %d ms", t.slowest.Milliseconds())
		if t.full {
			what = "GPU 占满，画面跟不上"
		}
		if jumped && (!slowed || jump.at.After(t.since.Add(-perfWindow))) {
			// Memory that jumped says more than how long a frame took.
			at, after, what = jump.at, cmp.Or(jump.after, after), fmt.Sprintf("内存涨了 %d MB", jump.grown>>20)
		}
		when := at.Format("15:04")
		if v.verdict != perfJanky && !v.memHot {
			when = "上次 " + when
		}
		if after != "" {
			return when + " " + after + "，" + what
		}
		return when + " " + what
	}
	if v.verdict == perfIdle {
		return "画面没有变化，暂停重画"
	}
	if sparing {
		return "没有慢帧，画面更新得少"
	}
	return "最近一分钟没有卡顿"
}

// show shows what was worked out, as much of it as is on screen, and
// reports whether that changed anything.
func (m *perfMeter) show() bool {
	v := m.full
	if !m.out {
		v.why, v.used, v.spare, v.rest, v.video, v.bars = "", 0, 0, 0, "", [perfBars]perfBar{}
	}
	if v == m.shown.Peek() {
		return false
	}
	m.shown.Set(v)
	return true
}

// perfNone is a percentage the system never tells.
const perfNone = -2

func perfPercent(v float64) string {
	switch {
	case v < 0:
		return "–"
	case v < 9.95:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + "%"
	}
	return fmt.Sprintf("%.0f%%", v)
}

// perfSampler reads what the app takes once a second, beside the main
// thread, until stop closes, and gives it to got there. While away holds it
// reads nothing.
func perfSampler(stop <-chan struct{}, away *atomic.Bool, got func(perfSample)) {
	var gpu *gpuuse.Meter
	type spent struct {
		at time.Time
		ms int64
	}
	past := []spent{{time.Now(), cpuTime()}}
	read := func() {
		now := spent{time.Now(), cpuTime()}
		// Over the last two seconds: Windows counts by 16 ms.
		if past = append(past, now); len(past) > 3 {
			past = past[1:]
		}
		s := perfSample{at: now.at, use: memuse.Read(), cpu: -1, gpu: -1}
		if took := now.at.Sub(past[0].at); took > 500*time.Millisecond {
			s.cpu = float64(now.ms-past[0].ms) / float64(took.Milliseconds()) / float64(runtime.NumCPU()) * 100
		}
		if runtime.GOOS != "windows" {
			s.gpu = perfNone
		}
		if gpu != nil {
			if v, ok := gpu.Read(); ok {
				s.gpu = v
			}
		}
		got(s)
	}
	read()
	// About a second the first time, which the numbers above don't wait for.
	if m, err := gpuuse.Open(); err == nil {
		gpu = m
		defer m.Close()
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		if away.Load() {
			past = []spent{{time.Now(), cpuTime()}}
			continue
		}
		read()
	}
}

// watchPerfFrames measures for as long as the view made here shows.
func (a *app) watchPerfFrames() {
	m, c := a.perfOf(), ui.Current()
	m.cur, m.secs, m.trouble, m.from, m.own = perfSecond{}, nil, perfTrouble{}, time.Now(), false
	m.refresh = c.RefreshRate()
	ui.OnCleanup(c.WatchFrames(m.frame))
	if a.win == nil {
		return // a test, which ticks by itself
	}
	stop, away := make(chan struct{}), &atomic.Bool{}
	ui.OnCleanup(func() { close(stop) })
	hidden := c.WindowHidden()
	ui.Watch(hidden.Get, func(is, _ bool) {
		away.Store(is)
		if !is {
			// The minute before is long past, and no second lasted since.
			m.cur, m.secs, m.from = perfSecond{}, nil, time.Now()
		}
	})
	gone := false
	ui.OnCleanup(func() { gone = true })
	go perfSampler(stop, away, func(s perfSample) {
		// Not Context.Post, after which the whole window reads the app's
		// state again.
		mygo.RunOnMain(func() {
			if gone {
				return
			}
			if s.at.Sub(m.asked) > 5*time.Second {
				m.refresh, m.asked = c.RefreshRate(), s.at
			}
			did, jump, _ := a.perf.last()
			m.tick(s, c.GraphicsMemory(), did, jump)
		})
	})
}

// perfReport is what 复制报告 copies: what the pane shows and what it
// doesn't, with the last lines of perf.log. No names of songs or people.
func (a *app) perfReport() string {
	const mb = 1 << 20
	m := a.perfOf()
	u, set, v := m.sample.use, &a.settings, m.full
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("Cloudy %s · %s · %s", mygo.App.Version(), osVersion(), runtime.GOARCH)
	var screen []string
	if name := gpuuse.Name(); name != "" {
		screen = append(screen, "主屏显卡 "+name)
	}
	if m.refresh > 0 {
		screen = append(screen, fmt.Sprintf("屏幕 %.0f Hz", m.refresh))
	}
	if a.wc != nil {
		size := a.wc.Size().Peek()
		screen = append(screen, fmt.Sprintf("窗口 %.0f×%.0f @%.0f%%", size.Width, size.Height, a.wc.Scale().Peek()*100))
	}
	line("%s", strings.Join(screen, " · "))
	var on []string
	for _, e := range []struct {
		name string
		on   bool
	}{
		{"全局玻璃", set.GlobalGlass}, {"播放栏玻璃", set.playerGlass()}, {"弹窗玻璃", set.panelGlass()}, {"侧边栏玻璃", set.sidebarGlass()},
		{"页面玻璃", set.mainGlass()}, {"页面图片", a.pageImageOn()}, {"省电模式", set.PowerSaver}, {"兼容显示", set.CompatDisplay},
		{"桌面歌词", a.deskWin != nil}, {"迷你窗口", a.miniWin != nil}, {"播放页", a.npShown()},
	} {
		if e.on {
			on = append(on, e.name)
		}
	}
	if set.Fog {
		for _, scene := range backdropScenes {
			if scene.id == set.FogStyle {
				on = append(on, "动态背景（"+scene.label+"）")
			}
		}
	}
	if set.coverFlows() {
		on = append(on, "封面流动")
	}
	motion := map[int]string{motionOff: "关", motionLite: "精简", motionFull: "完整"}[a.motion]
	line("已开 %s · 动画 %s", cmp.Or(strings.Join(on, "、"), "无"), motion)
	shared := ""
	if u.Shared {
		shared = "，含与其他程序共享的部分"
	}
	commit := ""
	if u.Commit > 0 {
		commit = fmt.Sprintf("，已提交 %d MB", u.Commit/mb)
	}
	line("内存 %d MB（程序 %d + 可回收 %d + 图形和系统 %d%s）%s", v.mem, v.used, v.spare, v.rest, shared, commit)
	line("显存 %s，界面图片 %d MB，画布和模糊 %d MB，封面缓存 %d MB", cmp.Or(v.video, "未知"), m.drawing.Images/mb, m.drawing.Drawings/mb, a.art.size/mb)
	line("CPU %s · GPU %s · 画面 %s", v.cpu, cmp.Or(v.gpu, "未知"), v.frames)
	slow, worst := 0, ui.FrameTiming{}
	for _, s := range m.secs {
		slow += s.slow
		if s.slowest.Total > worst.Total {
			worst = s.slowest
		}
	}
	ms := func(d time.Duration) float64 { return d.Seconds() * 1000 }
	line("近 1 分钟慢帧 %d，最慢 %.1f ms（动画 %.1f · 布局 %.1f · 绘制 %.1f · 显示 %.1f）", slow, ms(worst.Total), ms(worst.Animate), ms(worst.Layout), ms(worst.Paint), ms(worst.Present))
	line("%s", v.why)
	_, _, lines := a.perf.last()
	if len(lines) > 0 {
		line("\n最近记录")
		slices.Reverse(lines)
		line("%s", strings.Join(lines, "\n"))
	}
	return strings.TrimSpace(b.String())
}
