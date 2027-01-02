package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// These load a page of a thread's comments, and like a comment or unlike
// it, with the Threads of the thread's source; tests replace them.
var (
	threadComments = func(source, thread string, offset, limit int) (page *music.CommentPage, err error) {
		err = sourceThreads(source, func(ctx context.Context, th music.Threads) (err error) {
			page, err = th.Comments(ctx, thread, offset, limit)
			if err == nil && page == nil {
				err = music.ErrUnavailable
			}
			return err
		})
		return page, err
	}
	likeComment = func(source, thread, id string, like bool) error {
		return sourceThreads(source, func(ctx context.Context, th music.Threads) error { return th.Like(ctx, thread, id, like) })
	}
)

// sourceThreads gives f the Threads of source, and a while.
func sourceThreads(source string, f func(context.Context, music.Threads) error) error {
	th := sourceExtensions(music.Ref{Source: source}).Threads
	if th == nil {
		return music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return f(ctx, th)
}

// commentState is the comments of a thread, the song's or episode's Now
// Playing shows, or those of what a page is about (ui_social.go): the hot
// ones, and the latest, loaded a page at a time as they scroll.
type commentState struct {
	track   music.TrackKey // the song, for Now Playing's
	source  string         // the source of the thread
	thread  string         // whose comments they are, as their source names it
	hot     []music.Comment
	latest  []music.Comment
	next    int // where the next page starts, as the source counts them
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  *ui.ScrollState // made as the best first show
	draft   commentDraft    // the comment being written
	// newest shows the latest comments in place of the best: the
	// drawer's 精彩 / 最新. A thread with no best ones shows the latest.
	newest    bool
	swapped   bool            // the listener chose one or the other, which comes in
	scrollNew *ui.ScrollState // where the latest are scrolled to
}

// commentViews are the drawer's two lists of comments.
var commentViews = []string{"精彩", "最新"}

// showsNewest reports whether the latest comments show, rather than the best.
func (cs *commentState) showsNewest() bool { return cs.newest || cs.loaded && len(cs.hot) == 0 }

// choosable reports whether there is a choice of best or latest to make.
func (cs *commentState) choosable() bool { return len(cs.hot) > 0 }

// showNewest shows the latest comments, or the best.
func (cs *commentState) showNewest(on bool) {
	if cs.newest != on {
		cs.newest, cs.swapped = on, true
	}
}

// commentPage is how many comments a page loads.
const commentPage = 30

// commentsFor makes the comments those of tr, loading their first page
// once it changed: Now Playing does it as it shows, for the count on the
// pane's tab.
func (a *app) commentsFor(tr *music.Track) *commentState {
	cs := &a.comments
	if cs.track != tr.Key() {
		*cs = commentState{track: tr.Key(), source: tr.Source, thread: tr.Thread}
		if a.liveCount.sorts != nil {
			delete(a.liveCount.sorts, commentSortKey(cs))
		}
		if a.commentSortSupported(cs) {
			a.loadSortedComments(cs, commentSortRecommend, false)
		} else {
			a.loadComments(cs)
		}
	}
	return cs
}

// loadComments loads the next page of comments of cs.
func (a *app) loadComments(cs *commentState) {
	if cs.loading || !installedSource(cs.source) {
		return
	}
	source, thread, offset := cs.source, cs.thread, cs.next
	cs.loading, cs.err = true, ""
	go func() {
		page, err := threadComments(source, thread, offset, commentPage)
		a.post(func() {
			if cs.thread != thread || cs.source != source || a.commentSortActive(cs) {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = "评论加载失败"
				return
			}
			cs.came(offset, page)
		})
	}()
}

// came adds the page of comments from offset on.
func (cs *commentState) came(offset int, page *music.CommentPage) {
	cs.loaded = true
	if offset == 0 {
		cs.hot = page.Hot
	}
	// New comments shift the pages: those already shown come again.
	seen := make(map[string]bool, len(cs.latest))
	for _, cm := range cs.latest {
		seen[cm.ID] = true
	}
	for _, cm := range page.Comments {
		if !seen[cm.ID] {
			cs.latest = append(cs.latest, cm)
		}
	}
	// On past all that came, for a page of none but those shown not to be
	// asked for again.
	cs.next = offset + len(page.Comments)
	cs.total, cs.more = page.Total, page.More && len(page.Comments) > 0
}

// commentsTab names the comments' pane, with how many there are.
func (a *app) commentsTab() string {
	if n := a.commentCount(); n > 0 {
		return "评论 " + count(n)
	}
	return "评论"
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (a *app) commentCount() int {
	switch cs := &a.comments; {
	case cs.loaded:
		a.tabCount = cs.total
	case cs.err != "":
		a.tabCount = 0
	}
	return a.tabCount
}

// rollLine is how far a character rolls, about a line of the tab's text.
const rollLine = 16

// rollCount is rollText in the size of the comments' count.
func rollCount(n func() int, text func() string, fg func() s.Color) { rollText(n, text, fg, 13) }

// rollText is text, which says n, its characters rolling to the new ones as
// n changes, as the wheels of a counter: up as it grows, down as it shrinks.
func rollText(n func() int, text func() string, fg func() s.Color, size float32) {
	n, text = now(n), now(text)
	was, dir := ui.Untrack(n), float32(1)
	type rolled struct {
		k  int // the slot's place from the right: the units are always the last
		ch rune
	}
	chars := func() []rolled {
		rs := []rune(ui.Untrack(text))
		out := make([]rolled, len(rs))
		for i, ch := range rs {
			out[i] = rolled{len(rs) - 1 - i, ch}
		}
		return out
	}
	slots := ui.NewSignalFunc(chars(), slices.Equal[[]rolled])
	shown := map[int]ui.Element{}
	turn := func(k int) ui.Animation {
		return ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
	}
	follow(text, func(_, _ string) {
		if v := ui.Untrack(n); v != was {
			dir = 1
			if v < was {
				dir = -1
			}
			was = v
			for _, el := range shown {
				if el.Valid() {
					el.Style(s.Exit(s.Opacity(0), s.Y(-dir*rollLine)))
				}
			}
		}
		slots.Set(chars())
	})
	// Clipped to its line, a character leaves out of sight.
	ui.Row().Style(s.Overflow(s.ClipY)).Children(func() {
		ui.For(func() []int {
			ks := make([]int, len(slots.Get()))
			for i, r := range slots.Get() {
				ks[i] = r.k
			}
			return ks
		}, func(k int) int { return k }, func(k int) {
			slot := ui.Box()
			if k > 0 {
				slot.Style(s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)), ui.Animate(&ui.Transition{Animation: turn(k), Opacity: true, Size: true}))
			}
			slot.Children(func() {
				ui.For(func() []rune {
					for _, r := range slots.Get() {
						if r.k == k {
							return []rune{r.ch}
						}
					}
					return nil
				}, func(ch rune) rune { return ch }, func(ch rune) {
					shown[k] = ui.Text(string(ch)).Style(s.FontSize(size), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(now(fg)),
						s.Enter(s.Opacity(0), s.Y(dir*rollLine)), s.Exit(s.Opacity(0), s.Y(-dir*rollLine)),
						ui.Animate(&ui.Transition{Animation: turn(k), Colors: true, Opacity: true, Pose: true}))
				})
			})
		})
	})
}

// count formats a count as people in China read it, to a tenth of a 万.
func count(n int) string {
	if n >= 1e4 && n < 1e6 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return plays(float64(n))
}

type commentKey struct {
	hot bool
	id  string
}

// commentsPane lists the comments of cs: the hot ones, then the latest,
// which load on as they scroll into view.
// It is on the drawer, a pane that takes the theme (the user, 1.3.7-test.6),
// in the drawer's ink.
func (a *app) commentsPane(cs *commentState) {
	ink := a.cmInk()
	type at struct{ source, thread, none string }
	by(func() at {
		k := at{source: cs.source, thread: cs.thread}
		if cs.source != "" && sourceExtensions(music.Ref{Source: cs.source}).Threads == nil {
			k.none = a.missingSource("查看评论")
			if !installedSource(cs.source) && (cs == &a.comments || a.more.social.songOn) {
				k.none = music.MissingSongSource(cs.source)
			}
		}
		return k
	}, func(k at) {
		if k.none != "" {
			ui.Column().Style(s.Grow(1), centered, s.Gap(14)).Children(func() {
				ui.Text(k.none).Style(s.FontSize(13), s.TextColor(ink.Alpha(0.7)))
				a.addSourceButton()
			})
			return
		}
		a.commentComposer(cs)
		a.commentsBody(cs)
	})
}

func commentHeading(title string) { commentHeadingIn(title, white) }

// commentHeadingIn is commentHeading in ink.
func commentHeadingIn(title string, ink s.Color) {
	ui.Text(title).Style(s.FontSize(13), s.FontWeight(700), s.TextColor(ink.Alpha(0.55)), s.LetterSpacing(0.2), s.Padding(18, 12, 6, 12))
}

// commentRow is a comment: who wrote it, what, and what it replies to,
// when, from where, and how many liked it, with a thumb to like it too.
func (a *app) commentRow(cs *commentState, cm *music.Comment, now time.Time) {
	ink := a.cmInk()
	row := ui.Row().Style(s.Padding(12), s.Gap(12), s.Radius(14), s.Align(s.Start))
	a.commentIn(row)
	row.Children(func() {
		a.avatar(just(cm.AvatarURL), 34, ink.Alpha(0.1))
		// Its words select by dragging, a word by a double click, and
		// copy (#488). Selectable text takes the right click into the
		// framework's menu, so it is there, with the whole comment.
		content := cm.Text
		words := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6), s.SelectionColor(pal.accent.Alpha(0.32))).Selectable()
		words.ContextMenu(func(m *ui.Menu) {
			m.EditItems()
			m.Separator()
			m.Item("复制评论").OnClick(func() {
				copyText(content)
			})
		})
		words.Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(cm.Author).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(ink.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				ui.Spacer()
				a.commentDelete(cs, cm)
				a.commentLike(cs, cm)
			})
			ui.Text(cm.Text).Style(s.FontSize(15), s.LineHeight(1.55), s.TextColor(ink.Alpha(0.92)))
			if len(cm.Replied) > 0 {
				r := cm.Replied[0]
				if r.Text == "" {
					r.Text = "该评论已删除"
				}
				ui.Box().Style(s.Padding(8, 12), s.Radius(14), s.Background(ink.Alpha(0.07))).Children(func() {
					ui.RichText(func() {
						ui.Text("@"+r.Author+"：").Style(s.TextColor(ink.Alpha(0.75)), s.FontWeight(600))
						ui.Text(r.Text).Style(s.TextColor(ink.Alpha(0.6)))
					}).Style(s.FontSize(13), s.LineHeight(1.5), s.MaxLines(3))
				})
			}
			meta := commentTime(time.UnixMilli(cm.Time), now)
			if loc := cm.Location; loc != "" {
				meta += " · " + loc
			}
			ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(ink.Alpha(0.38)))
		})
	})
}

// commentLike is a comment's thumb, with how many liked it, which likes it
// or unlikes it: in red once liked.
func (a *app) commentLike(cs *commentState, cm *music.Comment) {
	ink := a.cmInk()
	id, was := cm.ID, *cm
	// As the lists have it now: liking changes it in place.
	is := func() *music.Comment {
		if cm := cs.find(id); cm != nil {
			return cm
		}
		return &was
	}
	liked := now(func() bool { return is().Liked })
	likes := now(func() int { return is().Likes })
	label := func() string {
		if liked() {
			return "取消赞"
		}
		return "赞"
	}
	fg := func() s.Color {
		if liked() {
			return pal.accent
		}
		return ink.Alpha(0.42)
	}
	ui.ButtonBase().Label(label).FocusRing(false).Style(s.Gap(4), s.Padding(3, 6), s.Margin(-3, -6), s.Radius(999), s.Align(s.Center),
		s.TextColor(fg), s.When(func() bool { return !liked() }, s.Hover(s.TextColor(ink.Alpha(0.75)))), turnColors).Children(func() {
		ui.Icon(func() *ui.SVG {
			if liked() {
				return iconThumbFill
			}
			return iconThumb
		}).Style(square(13))
		ui.Show(func() bool { return likes() > 0 }, func() {
			ui.Text(func() string { return count(likes()) }).Style(s.FontSize(12), s.FontFeatures("tnum"))
		})
	}).OnClick(func() { a.toggleCommentLike(cs, id) })
}

// toggleCommentLike likes a comment, or unlikes it, at once in the app and
// then with its source, which may refuse: it goes back then. Signed out,
// it asks the listener to sign in.
func (a *app) toggleCommentLike(cs *commentState, id string) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	source, thread, like := cs.source, cs.thread, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	go func() {
		err := likeComment(source, thread, id, like)
		a.post(func() {
			if err != nil && cs.thread == thread {
				cs.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// find returns the comment id, hot or latest, or nil.
func (cs *commentState) find(id string) *music.Comment {
	for _, list := range [][]music.Comment{cs.hot, cs.latest} {
		for i := range list {
			if list[i].ID == id {
				return &list[i]
			}
		}
	}
	return nil
}

// setLiked marks the comment id liked, or not, counting the listener in or
// out, both where it is hot and where it is latest.
func (cs *commentState) setLiked(id string, like bool) {
	for _, list := range [][]music.Comment{cs.hot, cs.latest} {
		for i := range list {
			if cm := &list[i]; cm.ID == id && cm.Liked != like {
				cm.Liked = like
				if like {
					cm.Likes++
				} else {
					cm.Likes = max(cm.Likes-1, 0)
				}
			}
		}
	}
}

// avatar shows a listener's picture, round, over empty while it loads.
func (a *app) avatar(url func() string, size float32, empty s.Color) ui.Element {
	pic := a.picture(coverOf{url: url, px: just(int(size * 3))})
	in := nArtIn(func() bool { return pic.Get() != nil })
	return ui.Box().Style(square(size), s.Radius(size/2), s.Shrink(0),
		s.When(func() bool { return in.Get() < 1 }, s.Background(empty))).Children(func() {
		artImage(pic.Get, size/2, in)
	})
}

// commentTime says when a comment was written, as NetEase does: in
// minutes or hours while recent, then by the day.
func commentTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d/time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return "昨天 " + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf("%d月%d日", m1, d1)
	default:
		return fmt.Sprintf("%d年%d月%d日", y1, m1, d1)
	}
}

// commentsBody is what is under the composer: the lists, or what stands in
// for them.
func (a *app) commentsBody(cs *commentState) {
	ink := a.cmInk()
	type at struct {
		skeleton, empty, newest, choosable bool
		err                                string
	}
	by(func() at {
		none := len(cs.hot) == 0 && len(cs.latest) == 0
		k := at{skeleton: none && (cs.loading || !cs.loaded && cs.err == "")}
		switch {
		case k.skeleton:
		case none:
			k.empty, k.err = true, cs.err
		default:
			k.newest, k.choosable = cs.showsNewest(), cs.choosable()
		}
		return k
	}, func(k at) {
		if k.skeleton {
			a.mk.comments = time.Now() // what comes in place of the skeleton fades in
			ui.Column().Style(s.Grow(1), s.Padding(4, 8, 0, 0), s.Gap(2)).Children(func() {
				m := a.cmShimmer()
				m.text(13, 1.3).Style(s.Width(56), s.Margin(18, 12, 6, 12))
				commentSkeleton(m, 6)
			})
			return
		}
		if k.empty {
			ui.Column().Style(s.Grow(1), centered, s.Gap(14)).Children(func() {
				if k.err != "" {
					ui.Text(k.err).Style(s.FontSize(15), s.TextColor(ink.Alpha(0.5)))
					pillButton(iconComment, "重试", ink.Alpha(0.14), ink).OnClick(func() { a.loadMoreComments(cs) })
					return
				}
				ui.Icon(iconComment).Style(square(40), s.TextColor(ink.Alpha(0.3)))
				ui.Text("还没有评论，快来抢沙发").Style(s.FontSize(17), s.FontWeight(600), s.TextColor(ink.Alpha(0.45)))
			})
			return
		}
		// The best and the latest are lists of their own, each scrolled where
		// it was left: the one chosen fades in, what it holds rising a little,
		// as a settings category does.
		at := &cs.scroll
		if k.newest && k.choosable {
			at = &cs.scrollNew
		}
		if *at == nil {
			*at = ui.NewScrollState()
		}
		scroll := ui.ScrollView().TrackScroll(*at).Style(s.Grow(1), s.MinHeight(0), s.Padding(4, barLane, 48, 0), s.MarginRight(8-barLane))
		swapped := cs.swapped
		if swapped {
			a.enters(scroll, came{fade: true}, motionSwap)
		}
		scroll.Children(func() {
			col := ui.Column()
			if swapped {
				a.enters(col, came{y: 8}, motionSwap)
			}
			col.Children(func() {
				if k.newest {
					a.latestComments(cs)
				} else {
					a.bestComments(cs)
				}
			})
		})
	})
}

// bestComments are the popular ones, and the way to the latest.
func (a *app) bestComments(cs *commentState) {
	ink := a.cmInk()
	ids := func() []string {
		out := make([]string, len(cs.hot))
		for i := range cs.hot {
			out[i] = cs.hot[i].ID
		}
		return out
	}
	ui.For(now(ids), func(id string) string { return id }, func(id string) {
		// Each gap is its row's own: a row going takes no room.
		ui.Column().Style(s.Margin(0, 0, 2, 0)).Children(func() {
			if cm := cs.find(id); cm != nil {
				held := *cm
				a.commentRow(cs, &held, time.Now())
			}
		})
	})
	ui.Row().Style(s.Height(56), centered).Children(func() {
		more := ui.ButtonBase().Label("查看最新评论").FocusRing(false).Style(s.Padding(6, 14), s.Radius(999),
			s.Hover(s.Background(a.inkOn(false).hover)), turnCard)
		more.Style(a.pressTo(0.96)).Children(func() {
			ui.Text("查看最新评论").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(ink.Alpha(0.6)))
		}).OnClick(func() { cs.showNewest(true) })
	})
}

// latestComments are the latest, and the foot that asks for the next page.
func (a *app) latestComments(cs *commentState) {
	ink := a.cmInk()
	// A comment deleted leaves where it was, those after it closing up
	// (list_leave.go).
	rows := newLeaving[string](a, 10)
	held, built := map[string]music.Comment{}, map[string]ui.Element{}
	ids := now(func() []string {
		out := make([]string, len(cs.latest))
		for i := range cs.latest {
			out[i] = cs.latest[i].ID
		}
		return out
	})
	follow(func() listID { return sliceID(cs.latest) }, func(_, _ listID) {
		rows.set(ids(), true, func(id string) (float32, func()) {
			cm, el := held[id], built[id]
			if !el.Valid() {
				return 0, nil
			}
			return el.LayoutBounds().H, func() { a.commentRow(cs, &cm, time.Now()) }
		})
		for _, cm := range cs.latest {
			held[cm.ID] = cm
		}
	})
	ui.For(rows.rows, func(r leaveRow[string]) leaveRow[string] { return r }, func(r leaveRow[string]) {
		if rows.ghost(r) {
			return
		}
		row := ui.Column().Style(s.Margin(0, 0, 2, 0))
		if a.motion != motionOff {
			_, shut := rowLeaveTimes(a.motion)
			row.Style(ui.Animate(&ui.Transition{Position: true, Animation: ui.Animation{Duration: shut, Ease: rowClose}}))
		}
		built[r.key] = row
		row.Children(func() {
			if cm := cs.find(r.key); cm != nil {
				c := *cm
				a.commentRow(cs, &c, time.Now())
			}
		})
	})
	when(func() bool { return cs.loading }, func() {
		a.mk.comments = time.Now()
		commentSkeleton(a.cmShimmer(), 2)
	})
	foot := ui.Row().Style(s.Height(56), centered).Children(func() {
		type at struct {
			loading, more bool
			err           string
		}
		by(func() at { return at{cs.loading, cs.more, cs.err} }, func(k at) {
			switch {
			case k.loading:
			case k.err != "":
				ui.ButtonBase().Label("重试").Style(s.Padding(6, 14), s.Radius(999), s.Background(ink.Alpha(0.1))).Children(func() {
					ui.Text("加载失败，点按重试").Style(s.FontSize(12.5), s.TextColor(ink.Alpha(0.7)))
				}).OnClick(func() { a.loadMoreComments(cs) })
			case !k.more:
				ui.Text("没有更多评论了").Style(s.FontSize(12), s.TextColor(ink.Alpha(0.35)))
			}
		})
	})
	// The next page, once the foot is within a screen of coming into view.
	near := foot.InView(ui.InViewOptions{Margin: s.Pad(ui.Current().Size().Peek().Height)})
	// Which page to ask for, from 1, and not whether to: one that came in
	// with too little to push the foot away has the next asked for too.
	ui.Watch(now(func() int {
		if near.Get() && cs.more && !cs.loading && cs.err == "" {
			return cs.next + 1
		}
		return 0
	}), func(ask, _ int) {
		if ask > 0 {
			a.loadMoreComments(cs)
		}
	})
}
