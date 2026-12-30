package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/memuse"
	"github.com/nya-owo/cloudy/internal/music"
)

// perf.log says how much memory the app took as it changed page, song or
// window, so that a listener who sees it take too much has something to
// send in: by then what took it is mostly over. It names kinds of pages
// only, never what they show.
const (
	// perfSettle is how long after the last change a line says what it
	// came to: past the covers of a page.
	perfSettle = 4 * time.Second
	// perfJump is how much more memory within perfWindow gets a line.
	perfJump   = 150 << 20
	perfWindow = 10 * time.Second
)

// perfState is what of the app perf.log follows.
type perfState struct {
	page             pageKind
	song             music.TrackKey
	np, lyrics, mini bool
}

// perfLog writes perf.log. The main thread tells it what changes; what
// looks at the memory runs beside it.
type perfLog struct {
	mu      sync.Mutex
	known   bool // at is set
	at      perfState
	covers  int       // bytes the covers' cache holds
	changed time.Time // the last change without its line on what it came to; zero, none
	seen    []perfSeen
	// did is what the listener did last, in words for them, and jump the last
	// time memory jumped: the pane says both.
	did    perfDid
	jump   perfJumped
	recent []string // the last lines, for the pane's report

	// graphics is what drawing takes, read on the main thread; nil in tests.
	graphics func() ui.GraphicsMemory

	// Tests put their own.
	read func() memuse.Use
	note func(format string, args ...any)
	now  func() time.Time
}

// perfDid is something the listener did: 打开首页, 切歌.
type perfDid struct {
	what string
	at   time.Time
}

type perfJumped struct {
	at    time.Time
	grown uint64
	after string // what the listener did just before, if anything
}

// perfRecent is how many lines the pane's report ends with.
const perfRecent = 20

// perfPages is what the listener opened, by its page.
var perfPages = [...]string{
	pageHome: "首页", pageDaily: "「每日推荐」", pageCharts: "排行榜", pagePlaylist: "歌单",
	pageSearch: "搜索", pageFM: "私人 FM", pageArtist: "歌手页", pageAlbum: "专辑", pageUser: "用户主页",
	pagePodcast: "播客", pagePodcasts: "播客", pageDownloads: "下载", pageRecent: "最近播放",
	pageCloud: "音乐云盘", pageStyle: "曲风页", pageLocal: "本地音乐", pageWeek: "听歌报告", pageHistoryDaily: "历史日推",
}

type perfSeen struct {
	at    time.Time
	total uint64
}

// watchPerf tells perf.log what the app shows and plays. It is called as
// often as syncThumbs, and as cheap when nothing changed.
func (a *app) watchPerf() {
	if a.perf == nil || a.pl == nil || a.art == nil {
		return
	}
	st := perfState{page: a.route.page, np: a.npShown(), lyrics: a.deskWin != nil, mini: a.miniWin != nil}
	if tr := a.pl.Current(); tr != nil {
		st.song = tr.Key()
	}
	a.perf.follow(st, a.art.size)
}

// follow writes a line for each thing that changed.
func (p *perfLog) follow(st perfState, covers int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.covers = covers
	was := p.at
	if p.known && st == was {
		return
	}
	p.at = st
	if !p.known {
		p.known = true
		p.write("first page "+automationPages[st.page], true)
		return
	}
	var what []string
	did := ""
	if st.song != was.song {
		did = "切歌"
	}
	if st.page != was.page {
		did = "打开" + perfPages[st.page]
		what = append(what, "page "+automationPages[was.page]+" -> "+automationPages[st.page])
	}
	if st.song != was.song {
		what = append(what, "song changed")
	}
	for _, v := range []struct {
		name, says string
		is, was    bool
	}{{"now playing", "播放页", st.np, was.np}, {"desktop lyrics", "桌面歌词", st.lyrics, was.lyrics}, {"mini player", "迷你窗口", st.mini, was.mini}} {
		switch {
		case v.is && !v.was:
			what, did = append(what, v.name+" opened"), "打开"+v.says
		case !v.is && v.was:
			what, did = append(what, v.name+" closed"), "关闭"+v.says
		}
	}
	p.did = perfDid{did, p.time()}
	p.write(strings.Join(what, ", "), true)
}

// event writes a line for what follow doesn't see. Any goroutine may call
// it: it leaves out what drawing takes, which only the main thread can ask.
func (p *perfLog) event(what string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.write(what, false)
}

// look writes what the last change came to, once it settled, and a line
// when memory jumped. Call it every few seconds, on the main thread.
func (p *perfLog) look() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now, u := p.time(), p.use()
	for len(p.seen) > 0 && now.Sub(p.seen[0].at) > perfWindow {
		p.seen = p.seen[1:]
	}
	// The last of the lowest, for how long the jump took.
	least := perfSeen{now, u.Total()}
	for _, s := range p.seen {
		if s.total <= least.total {
			least = s
		}
	}
	p.seen = append(p.seen, perfSeen{now, u.Total()})
	if grown := u.Total() - least.total; grown >= perfJump {
		p.jump = perfJumped{at: now, grown: grown, after: p.lately(now)}
		p.line(fmt.Sprintf("jumped +%d MB in %.0f s", grown>>20, now.Sub(least.at).Seconds()), u, true)
		// The next line is for as much again.
		p.seen = p.seen[len(p.seen)-1:]
	}
	if !p.changed.IsZero() && now.Sub(p.changed) >= perfSettle {
		p.changed = time.Time{}
		p.line("settled", u, true)
	}
}

// write writes a line with the memory as it is; change has look write
// another once it settled. The caller holds p.mu, as for line.
func (p *perfLog) write(what string, change bool) {
	if change {
		p.changed = p.time()
	}
	p.line(what, p.use(), change)
}

// lately is what the listener did within perfWindow, "" if nothing. The
// caller holds p.mu.
func (p *perfLog) lately(now time.Time) string {
	if now.Sub(p.did.at) > perfWindow {
		return ""
	}
	return p.did.what
}

// last tells the pane what the listener did lately, when memory last jumped
// and the last lines.
func (p *perfLog) last() (did string, jump perfJumped, lines []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lately(p.time()), p.jump, slices.Clone(p.recent)
}

// line writes what with the numbers; drawn, those of drawing too, which
// takes the main thread.
func (p *perfLog) line(what string, u memuse.Use, drawn bool) {
	note := p.note
	if note == nil {
		note = diag.Perf
	}
	commit := ""
	if u.Commit > 0 {
		commit = fmt.Sprintf(", commit %d", u.Commit>>20)
	}
	at := []string{"on " + automationPages[p.at.page]}
	for _, v := range []struct {
		name string
		on   bool
	}{{"now playing", p.at.np}, {"desktop lyrics", p.at.lyrics}, {"mini player", p.at.mini}} {
		if v.on {
			at = append(at, v.name)
		}
	}
	pictures := ""
	if drawn && p.graphics != nil {
		g := p.graphics()
		pictures = fmt.Sprintf(", pictures %d + %d", g.Images>>20, g.Drawings>>20)
		if g.Process > 0 {
			pictures += fmt.Sprintf(" of video memory %d", g.Process>>20)
		}
	}
	line := fmt.Sprintf("%s | %d MB%s, go %d + %d free, covers %d%s | %s", what,
		u.Private>>20, commit, u.GoUsed>>20, u.GoFree>>20, p.covers>>20, pictures, strings.Join(at, ", "))
	if p.recent = append(p.recent, p.time().Format("15:04:05 ")+line); len(p.recent) > perfRecent {
		p.recent = p.recent[1:]
	}
	note("%s", line)
}

func (p *perfLog) use() memuse.Use {
	if p.read != nil {
		return p.read()
	}
	return memuse.Read()
}

func (p *perfLog) time() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}
