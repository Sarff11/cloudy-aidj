package app

import (
	"cmp"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// An album's, a playlist's and a podcast's page say how many saved it,
// commented on it and shared it, as NetEase's own apps do, each number on
// the button that does it (#115); the comments come out in the drawer of
// Now Playing's, beside the songs they speak of.

// albumCounts loads how many saved an album, and the like, from the
// threads of its source; tests replace it.
var albumCounts = func(ref music.Ref, thread string) (music.Counts, error) {
	th := sourceExtensions(ref).Threads
	if th == nil || thread == "" {
		return music.Counts{}, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	n, err := th.Counts(ctx, thread)
	if err != nil || n == nil {
		return music.Counts{}, cmp.Or(err, music.ErrUnavailable)
	}
	return *n, nil
}

// pageSocial is the comments' drawer over the pages, and the numbers on the
// buttons of the page shown, as they roll.
type pageSocial struct {
	out     bool
	at      route        // the page the comments are of
	cs      commentState // the comments, kept as the drawer goes back
	gen     int          // the login they were loaded for
	k, lift *ui.Animated // how far out the drawer is, 0 to 1, and how far up its foot is, over the bar of a batch
	// song is the song whose comments are out in place of the page's, from
	// its row's button (#245); songOn, whether they are.
	song   music.Track
	songOn bool
}

// drawerThread names the comments the drawer over the page holds: a
// song's, or those of what the page is about.
func (a *app) drawerThread() string {
	if s := &a.more.social; s.songOn {
		return s.song.Thread
	}
	return a.pageThread()
}

// drawerSource is the source of the comments the drawer holds.
func (a *app) drawerSource() string {
	if s := &a.more.social; s.songOn {
		return s.song.Source
	}
	return a.route.ref.Source
}

// songCommentsOut reports whether the comments of the song k are out over
// the page.
func (a *app) songCommentsOut(k music.TrackKey) bool {
	s := &a.more.social
	return a.pageCommentsOut() && s.songOn && s.song.Key() == k
}

// toggleSongComments brings the comments of tr out over the page, beside
// its songs, without playing it, or puts them away (#245).
func (a *app) toggleSongComments(tr music.Track) {
	s := &a.more.social
	if a.songCommentsOut(tr.Key()) {
		s.out = false
		return
	}
	s.out, s.at, s.song, s.songOn = true, a.route, tr, true
	a.loadDrawerComments()
}

// loadDrawerComments loads the comments the drawer holds, unless they are
// those loaded, for the login signed in.
func (a *app) loadDrawerComments() {
	s := &a.more.social
	thread := a.drawerThread()
	if s.cs.thread != thread || s.gen != a.accountGen {
		s.cs, s.gen = commentState{source: a.drawerSource(), thread: thread}, a.accountGen
		a.loadComments(&s.cs)
	}
}

// pageThread names the comments of what the page shown is about, or "" if
// it has none.
func (a *app) pageThread() string { return a.threadOf(a.route) }

// threadOf is pageThread for the page of r.
func (a *app) threadOf(r route) string {
	ref := r.ref
	if sourceExtensions(ref).Threads == nil {
		return ""
	}
	// NetEase's go by its IDs, known before the page comes; another
	// source's page names its own.
	netease := ref.Source == music.NetEase
	switch r.page {
	case pageAlbum:
		if netease {
			return "R_AL_3_" + ref.ID
		}
		if d := a.albums[ref]; d != nil && d.album != nil {
			return d.album.Album.Thread
		}
	case pagePlaylist:
		if netease {
			return "A_PL_0_" + ref.ID
		}
		if pl := a.playlists[ref]; pl != nil {
			return pl.Thread
		}
	case pagePodcast:
		if netease {
			return "A_DR_14_" + ref.ID
		}
		if d := a.podcasts[ref]; d != nil && d.show != nil {
			return d.show.Thread
		}
	}
	return ""
}

// pageCommentsOut reports whether the drawer of comments is out over the
// page shown: its own, or a song's of it.
func (a *app) pageCommentsOut() bool {
	return a.more.social.out && a.more.social.at == a.route && a.drawerThread() != ""
}

// ownCommentsOut reports whether the comments of the page shown are out,
// not a song's.
func (a *app) ownCommentsOut() bool { return a.pageCommentsOut() && !a.more.social.songOn }

// togglePageComments brings the comments of the page shown out, in place
// of a song's, or puts them away.
func (a *app) togglePageComments() {
	s := &a.more.social
	if a.ownCommentsOut() {
		s.out = false
		return
	}
	s.out, s.at, s.songOn = true, a.route, false
	a.loadDrawerComments()
}

// pageCommentCount is how many comments the page shown has: as many as
// NetEase said with the page, or as its comments said since.
func (a *app) pageCommentCount(n int) int {
	if cs := &a.more.social.cs; cs.loaded && cs.thread == a.pageThread() && a.more.social.gen == a.accountGen {
		return cs.total
	}
	return n
}

// socialWide is how wide a page is, at least, for the buttons of its header
// to have all their room; playlistStack, for a playlist's to leave room for
// its covers beside.
const (
	socialWide    = 760
	playlistStack = 960
)

// headFit is how close the buttons of a header are set, and their words in
// them.
type headFit struct{ pad, gap float32 }

// headFitFor is how close they are on a page w wide: in the narrowest
// windows, all in a line still.
func headFitFor(w float32, tight bool) headFit {
	switch {
	case w < 700:
		return headFit{pad: 7, gap: 5}
	case tight:
		return headFit{pad: 12, gap: 8}
	}
	return headFit{pad: 15, gap: 10}
}

// A headFitting is a headFit on its way to what the page has room for.
type headFitting struct{ pad, gap func() float32 }

// bareGap is the margin before a button with no fill of its own at rest: its
// padding reads as space, so it stands closer than the capsules do.
func (fit headFitting) bareGap() float32 { return min(0, 4-fit.gap()) }

// fitting is fit followed, as the buttons come to it.
func (a *app) fitting(fit func() headFit) headFitting {
	pad, gap := now(func() float32 { return fit().pad }), now(func() float32 { return fit().gap })
	if a.motion != motionFull {
		return headFitting{pad, gap}
	}
	return headFitting{eased(pad, npDrawerMove).Get, eased(gap, npDrawerMove).Get}
}

// headRow is the row of a header's buttons, in a line where they fit in
// one.
func (a *app) headRow(tight func() bool) (ui.Element, headFitting) {
	w := now(a.pageWidth)
	fit := a.fitting(func() headFit { return headFitFor(w(), tight()) })
	row := ui.Row().Style(s.Wrap(func() bool { return w() < 860 }), s.GapX(fit.gap), s.GapY(8), s.Margin(10, 0, 0, 0))
	return row, fit
}

// playlistTight reports whether the buttons of a playlist's page w wide do
// without what words they can: the covers beside them take room too.
func playlistTight(w float32) bool {
	return w < 860 || w >= playlistStack && w < 1080
}

// wordPill is a pillButton that closes up round its icon, its words going,
// where there is no room for them.
func (a *app) wordPill(icon *ui.SVG, label func() string, words func() bool) ui.Element {
	return a.countPill(icon, label, just(0), words)
}

// countPill is a wordPill with how many things wait in what it opens (下载队列,
// 上传列表) as a badge: after its words, or on the corner of its icon once
// they go. A plain number after the words read as which queue it was.
func (a *app) countPill(icon *ui.SVG, label func() string, n func() int, words func() bool) ui.Element {
	label, n, words = now(label), now(n), now(words)
	name := func() string {
		if n := n(); n > 0 {
			return fmt.Sprintf("%s，%d 首", label(), n)
		}
		return label()
	}
	k := func() float32 { return b2f(words()) }
	if a.motion == motionFull {
		k = easedOn(words, npDrawerMove).Get
	}
	b := softBase(pal.text).Label(name).Style(s.Gap(0), s.PaddingX(func() float32 { return lerp(11, 18, k()) }))
	b.Tooltip(func() string {
		if words() {
			return ""
		}
		return name()
	})
	return b.Children(func() {
		ui.Box().Style(square(14), s.Shrink(0)).Children(func() {
			ui.Icon(icon).Style(square(14))
			ui.Show(func() bool { return n() > 0 && k() < 0.5 }, func() {
				countBadge(n, pal.accent, pal.onAccent).Style(s.Position(s.Absolute), s.Top(-7), s.Left(9))
			})
		})
		ui.Show(func() bool { return k() > 0.01 }, func() {
			// The words stay whole, cut off by the pill as it closes.
			room := func() float32 { return max(0, (wordPillText(label())+8+countBadgeWidth(n()))*k()) }
			row := ui.Row().Style(s.Width(room), s.Height(20), s.Shrink(0), s.Overflow(s.Clip), s.Align(s.Center), ui.LiveOpacity(func() float32 { return easeRange(k(), 0.2, 0.9) }))
			ui.Effect(func() {
				if k := k(); k < 0.99 {
					row.Effect(sideEdgeFade{depth: 22 * clamp01((1-k)*5)})
				} else {
					row.Effect(nil)
				}
			})
			row.Children(func() {
				ui.Text(label).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.Width(func() float32 { return wordPillText(label()) }), s.Shrink(0), s.Margin(0, 0, 0, 8))
				ui.Show(func() bool { return n() > 0 && k() >= 0.5 }, func() {
					countBadge(n, pal.accent, pal.onAccent).Style(s.Margin(0, 0, 0, 6))
				})
			})
		})
	})
}

// sideEdgeFade fades the right end of what it is on, depth DIPs of it.
type sideEdgeFade struct{ depth float32 }

func (sideEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f sideEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X + from*scale, Y: inset.Y, W: (to - from) * scale, H: box.H * scale}
		dst := ui.Rect{X: box.X + from, Y: box.Y, W: to - from, H: box.H}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	depth := min(f.depth, box.W)
	solid := box.W - depth
	if solid > 0 {
		draw(0, solid, 1)
	}
	const steps = 12
	for i := range steps {
		t := float32(i) / steps
		draw(solid+depth*t, solid+depth*(t+1.0/steps), 1-(t+0.5/steps))
	}
}

// wordPillText is how wide the words of a wordPill are, full-width
// characters all.
func wordPillText(label string) float32 { return float32(utf8.RuneCountInString(label))*14 + 1 }

// pageDrawerFrom is how wide a page is, at least, to make room for the
// drawer: in a narrower one it goes over the songs.
const pageDrawerFrom = 1200

// pageDrawerWidth is how wide the drawer is over a page w wide.
func pageDrawerWidth(w float32) float32 { return min(npDrawerW, w-32) }

// pageDrawerGap is between the page, its scroll bar at its edge, and the
// drawer, which is 16 from the window's.
const pageDrawerGap = 8

// pageRoom is how much of a page w wide the drawer takes from its right, k
// of the way out.
func pageRoom(w, k float32) float32 {
	if w < pageDrawerFrom {
		return 0
	}
	return k * (pageDrawerWidth(w) + 16 + pageDrawerGap)
}

// pageRoomNow is the room the drawer takes as it moves: none from another
// page than its own, which it leaves over.
func (a *app) pageRoomNow(w float32) float32 {
	if a.more.social.at != a.route {
		return 0
	}
	if a.motion == motionLite {
		// It only fades: the songs make room at once.
		return pageRoom(w, b2f(a.pageCommentsOut()))
	}
	return pageRoom(w, a.more.social.out01())
}

// pageWidth is how wide the page is, beside the sidebar and the drawer, as
// it will be once the drawer has come to rest: what shows for a width
// changes as the drawer starts, not somewhere on its way.
func (a *app) pageWidth() float32 {
	w := a.wc.Size().Get().Width
	w -= a.sideWidth(w)
	return w - pageRoom(w, b2f(a.pageCommentsOut()))
}

// stackFits reports whether the covers beside a playlist have room: those
// showing stay while the drawer moves, others come once it made room.
func (a *app) stackFits() func() bool {
	kept := false
	return now(func() bool {
		to := a.pageWidth()
		w := a.wc.Size().Get().Width
		w -= a.sideWidth(w)
		kept = to >= playlistStack && (kept || w-a.pageRoomNow(w) >= to-60)
		return kept
	})
}

// pageDrawerStep has the drawer come out and go back.
func (a *app) pageDrawerStep() {
	d := &a.more.social
	move := npDrawerMove
	switch a.motion {
	case motionOff:
		move = ui.Animation{Duration: time.Nanosecond}
	case motionLite:
		move = motionFade
	}
	d.k = easedOn(a.pageCommentsOut, move)
	// Above the bar of a batch, too.
	d.lift = eased(func() float32 { return b2f(a.batch.on) * 60 }, motionPane)
}

// out01 is how far out the drawer is, 0 to 1.
func (d *pageSocial) out01() float32 {
	if d.k == nil {
		return 0
	}
	if k := d.k.Get(); k >= 0.001 {
		return k
	}
	return 0
}

// pageDrawer is the drawer of the page's comments, over the page and under
// the player's bar.
func (a *app) pageDrawer() {
	d := &a.more.social
	win := ui.Current().Size()
	ui.Show(func() bool { return d.out01() > 0 }, func() {
		a.drawComments(commentDrawerLook{
			key: "page-comments", k: d.out01, opacity: a.npFore, out: now(a.pageCommentsOut),
			w:   now(func() float32 { w := win.Get().Width; return pageDrawerWidth(w - a.sideWidth(w)) }),
			top: topBar() + 4, bottom: func() float32 { return playerBarHeight + 12 + d.lift.Get() },
			still: a.motion == motionLite,
			cs:    &d.cs, count: now(func() int { return d.cs.total }), close: func() { d.out = false },
			about: now(a.drawerAbout),
		})
	})
}

// socialPill is a button of a page's header with how many did what it does:
// the label where none did, or NetEase has not said, or its icon alone
// where bare. what is said of the number as the pointer rests on it, as
// 人收藏. It has a softPill's veil where soft, its icon in the accent while
// on; else none until the pointer is on it or what it opens is out (on).
func (a *app) socialPill(icon func() *ui.SVG, label func() string, bare bool, n func() int, what func() string, soft bool, on func() bool, fit headFitting) ui.Element {
	icon, label, n, what, on = now(icon), now(label), now(n), now(what), now(on)
	round := func() bool { return bare && n() == 0 }
	base := bareBase
	if soft {
		base = softBase
	}
	b := base(pal.text).Label(label).Tooltip(func() string {
		if n := n(); n > 0 {
			return grouped(n) + " " + what()
		}
		return label()
	}).Style(s.PaddingX(func() float32 {
		if round() {
			return 0
		}
		return fit.pad()
	}))
	if !soft {
		b.Style(s.MarginLeft(fit.bareGap), s.When(on, s.Background(pal.press), s.Hover(s.Background(pal.press))))
	}
	// A round button, as wide as it is high.
	b.Style(s.When(round, s.Width(36), s.Justify(s.Center), s.Shrink(0)))
	return b.Children(func() {
		glyph := ui.Icon(func() *ui.SVG { return icon() }).Style(square(15))
		if soft {
			// The icon alone: words in the accent are lost on a backdrop near it.
			glyph.Style(s.When(on, s.TextColor(pal.accent)))
		}
		ui.Show(func() bool { return !round() }, func() {
			text := func() string {
				if n := n(); n > 0 {
					return count(n)
				}
				return label()
			}
			if a.motion != motionFull {
				ui.Text(text).Style(s.FontSize(14), s.FontWeight(600), s.FontFeatures("tnum"), s.SingleLine(true))
				return
			}
			rollText(n, text, just(pal.text), 14)
		})
	})
}

// grouped writes n with its thousands apart, as 15,381.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// commentPill brings out the comments of the page, n of them, where it has
// any to bring.
func (a *app) commentPill(n func() int, fit headFitting) {
	r := a.route
	when(func() bool { return a.threadOf(r) != "" }, func() {
		a.socialPill(just(iconComment), just("评论"), false, func() int { return a.pageCommentCount(n()) }, just("条评论"), false, a.ownCommentsOut, fit).OnClick(a.togglePageComments)
	})
}

// sharePill offers the link of a page, of kind, named and at what of gives,
// shared n times, where it has one.
func (a *app) sharePill(kind string, of func() (name, url string), n func() int, fit headFitting) {
	when(func() bool { _, url := of(); return url != "" }, func() {
		b := a.socialPill(just(iconShare), just("分享"), true, n, just("次分享"), false, just(false), fit)
		b.OnClick(func() {
			name, url := of()
			a.menuBelow(b, false, [][]menuAction{a.linkActions(kind, name, url)}, nil)
		})
	})
}

// savePill saves what the page shows or unsaves it, saved by n listeners.
func (a *app) savePill(saved func() bool, n func() int, fit headFitting) ui.Element {
	pick := func(yes, no string) func() string {
		return func() string {
			if saved() {
				return yes
			}
			return no
		}
	}
	return a.socialPill(func() *ui.SVG {
		if saved() {
			return iconHeartFill
		}
		return iconHeart
	}, pick("已收藏", "收藏"), false, n, pick("人收藏，你已收藏", "人收藏"), true, saved, fit)
}

// linkActions are what there is to do with the link of a kind of page, as
// 歌单, named name.
func (a *app) linkActions(kind, name, url string) []menuAction {
	return []menuAction{
		{label: "复制" + kind + "链接", icon: iconCopy, do: func() { copyText(url) }},
		{label: "复制" + kind + "名和链接", icon: iconCopy, do: func() { copyText(name + "\n" + url) }},
		{label: "在浏览器中打开", icon: iconLink, do: func() {
			if err := mygo.Shell.OpenExternal(url); err != nil {
				a.toast = "无法打开浏览器"
			}
		}},
	}
}

// savedBy says how many saved a playlist of the listener's own, who cannot
// save it themselves and so has no button that says it.
func savedBy(n int) string { return fmt.Sprintf("%s 人收藏", count(n)) }

// loadAlbumCounts asks how many saved the album ref and the like, anew
// each time its page shows: at once for NetEase's, whose thread its ID
// names, once the page came for another source's.
func (a *app) loadAlbumCounts(ref music.Ref) {
	d := a.albums[ref]
	if d == nil || d.counting {
		return
	}
	thread := ""
	switch {
	case d.album != nil:
		thread = d.album.Album.Thread
	case ref.Source == music.NetEase:
		thread = "R_AL_3_" + ref.ID
	}
	if thread == "" {
		return
	}
	d.counting = true
	rev := d.countsRev
	go func() {
		n, err := albumCounts(ref, thread)
		a.post(func() { d.countsCame(n, rev, err) })
	}()
}

// countsCame takes n, the numbers asked for at rev: not those from before
// the listener saved the album, or unsaved it.
func (d *albumData) countsCame(n music.Counts, rev int, err error) {
	d.counting = false
	if err == nil && rev == d.countsRev {
		d.counts = n
	}
}

// savedCounted counts the listener in among those who saved the album, or
// out.
func (d *albumData) savedCounted(saved bool) {
	d.countsRev++
	if d.counts.Saved == 0 && !saved {
		return
	}
	if saved {
		d.counts.Saved++
	} else {
		d.counts.Saved--
	}
}

// refreshPodcastCounts asks for the numbers of a podcast already loaded
// anew, as its page shows again.
func (a *app) refreshPodcastCounts(d *podcastData, ref music.Ref) {
	if d.counting || time.Since(d.countedAt) < personalRefreshGap {
		return
	}
	d.counting = true
	go func() {
		page, err := sourceShow(ref)
		a.post(func() {
			d.counting, d.countedAt = false, time.Now()
			if err != nil || d.show == nil || d.subscribing || page.Show.Subscribed != d.show.Subscribed {
				return
			}
			fresh := page.Show
			d.show.Subscribers, d.show.Comments, d.show.Shares = fresh.Subscribers, fresh.Comments, fresh.Shares
		})
	}()
}

// drawerAbout is the song the drawer's comments are of, under its title,
// or "" for the page's own.
func (a *app) drawerAbout() string {
	s := &a.more.social
	if !s.songOn {
		return ""
	}
	if artists := s.song.ArtistNames(); artists != "" {
		return s.song.Name + " · " + artists
	}
	return s.song.Name
}
