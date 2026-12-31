package app

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener comments on the song playing from Now Playing, or on an
// album, a playlist or a podcast from its page, as on
// NetEase's own apps, where the comment shows too; and deletes their own.

// These post a comment and delete one with the Threads of the thread's
// source; tests replace them.
var (
	addComment = func(source, thread, text string) (cm *music.Comment, err error) {
		err = sourceThreads(source, func(ctx context.Context, th music.Threads) (err error) {
			cm, err = th.Post(ctx, thread, text)
			if err == nil && cm == nil {
				cm = &music.Comment{}
			}
			return err
		})
		return cm, err
	}
	deleteComment = func(source, thread, id string) error {
		return sourceThreads(source, func(ctx context.Context, th music.Threads) error { return th.Delete(ctx, thread, id) })
	}
)

// commentLimit is how long a comment NetEase takes, in characters.
const commentLimit = 140

// commentDraft is the comment being written, in the thread it is kept with.
type commentDraft struct {
	text    string
	sending bool
	// armed is the comment of the listener's a first click on 删除 asked
	// about, until when a second deletes it.
	armed     string
	armedTill time.Time
}

// Keep a missing song's drawer reachable so it can explain how to add its source.
func commentable(tr *music.Track) bool {
	return tr.Thread != "" && tr.Source != "" && (!installedSource(tr.Source) || sourceExtensions(tr.Ref()).Threads != nil)
}

// commentComposer is the field to write a comment in, over the comments,
// with its button to send it. Signed out, it asks the listener to sign in.
func (a *app) commentComposer(cs *commentState) {
	ink := a.cmInk()
	d := &cs.draft
	when(func() bool { return cs.source == accountSource() }, func() {
		ui.Row().Style(s.Margin(4, 8, 6, 12), s.Padding(4, 4, 4, 16), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Shrink(0),
			s.Background(ink.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(ink.Alpha(0.1))).Children(func() {
			by(func() bool { return a.profile == nil }, func(out bool) {
				if out {
					ui.ButtonBase().Label("登录后发表评论").FocusRing(false).Style(s.Grow(1), s.Height(32), s.Align(s.Center)).Children(func() {
						ui.Text(now(func() string { return "登录后发表评论，评论会同步到" + sourceName(cs.source) })).
							Style(s.FontSize(13), s.TextColor(ink.Alpha(0.5)))
					}).OnClick(a.openLogin)
					return
				}
				n := now(func() int { return utf8.RuneCountInString(d.text) })
				ready := now(func() bool { return n() > 0 && n() <= commentLimit && !d.sending })
				send := func() {
					if ready() {
						a.sendComment(cs)
					}
				}
				in := ui.TextInputBase(a.typed(func() *string { return &d.text })).
					Placeholder("说点什么，评论会同步到" + sourceName(cs.source))
				in.OnSubmit(send)
				in.Label("发表评论").Style(s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.TextColor(ink))
				ui.Show(func() bool { return n() > 0 }, func() {
					ui.Text(func() string { return fmt.Sprintf("%d/%d", n(), commentLimit) }).Style(s.FontSize(11), s.FontFeatures("tnum"),
						s.TextColor(func() s.Color {
							if n() > commentLimit {
								return pal.accent
							}
							return ink.Alpha(0.4)
						}))
				})
				ui.ButtonBase().Label("发送").FocusRing(false).Style(s.Height(32), s.PaddingX(16), s.Radius(999), s.Align(s.Center),
					s.Background(func() s.Color {
						if ready() {
							return pal.accent
						}
						return ink.Alpha(0.1)
					}), turnColors).Children(func() {
					ui.Text(now(func() string {
						if d.sending {
							return "发送中…"
						}
						return "发送"
					})).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(func() s.Color {
						if ready() {
							return white // on the accent
						}
						return ink.Alpha(0.55)
					}))
				}).OnClick(send)
			})
		})
	})
}

// sendComment posts the draft, and puts it first among the latest once
// NetEase took it.
func (a *app) sendComment(cs *commentState) {
	d := &cs.draft
	source, thread, text := cs.source, cs.thread, d.text
	d.sending = true
	go func() {
		cm, err := addComment(source, thread, text)
		a.post(func() {
			if cs.thread == thread {
				d.sending = false
			}
			if err != nil {
				a.say("comment", commentFailure(err))
				return
			}
			if cs.thread == thread {
				d.text = ""
			}
			a.say("comment", "评论已发送，已同步到"+sourceName(cs.source))
			if cs.thread != thread {
				return
			}
			if cm.ID == "" || cm.Text == "" {
				// The source took it but said nothing of it: load them again.
				*cs = commentState{track: cs.track, source: source, thread: thread}
				a.loadComments(cs)
				return
			}
			if cm.AuthorID == "" && a.profile != nil {
				cm.AuthorID, cm.Author, cm.AvatarURL = a.profile.ID, a.profile.Name, a.profile.ImageURL
			}
			if cm.Time == 0 {
				cm.Time = time.Now().UnixMilli()
			}
			cs.latest = append([]music.Comment{*cm}, cs.latest...)
			cs.total++
			cs.next++
			// It shows first of the latest, which come to it.
			cs.showNewest(true)
			if cs.scrollNew != nil {
				cs.scrollNew.ScrollTo(0, 0, motionPage)
			}
		})
	}()
}

// commentFailure says why a comment did not go, as far as its source said.
func commentFailure(err error) string {
	if r := refusal(err); r != "" {
		return "评论未发送：" + r
	}
	return "评论发送失败，请稍后再试"
}

// commentDelete is the button on a comment of the listener's own that
// deletes it: a first click asks, a second within a few seconds deletes.
func (a *app) commentDelete(cs *commentState, cm *music.Comment) {
	ink := a.cmInk()
	id, author := cm.ID, cm.AuthorID
	d := &cs.draft
	when(func() bool {
		return a.profile != nil && cs.source == accountSource() && author == a.profile.ID && id != ""
	}, func() {
		asked := func() bool { return d.armed == id && time.Now().Before(d.armedTill) }
		tick := ticking(func() time.Duration { return time.Until(d.armedTill) }, asked)
		armed := now(func() bool { tick(); return asked() })
		label := func() string {
			if armed() {
				return "确认删除"
			}
			return "删除"
		}
		ui.ButtonBase().Label(func() string { return label() + "评论" }).FocusRing(false).Style(s.Padding(3, 6), s.Margin(-3, 0), s.Radius(999),
			s.TextColor(ink.Alpha(0.42)), s.Hover(s.TextColor(ink.Alpha(0.8))),
			s.When(armed, s.TextColor(pal.accent), s.Hover(s.TextColor(pal.accent)))).Children(func() {
			ui.Text(label).Style(s.FontSize(12))
		}).OnClick(func() {
			if asked() {
				d.armed = ""
				a.removeComment(cs, id)
			} else {
				d.armed, d.armedTill = id, time.Now().Add(4*time.Second)
			}
		})
	})
}

// removeComment deletes the listener's comment id, from the list at once,
// back if its source refuses.
func (a *app) removeComment(cs *commentState, id string) {
	source, thread := cs.source, cs.thread
	var kept *music.Comment
	for i := range cs.latest {
		if cs.latest[i].ID == id {
			cm := cs.latest[i]
			kept = &cm
			cs.latest = append(cs.latest[:i:i], cs.latest[i+1:]...)
			cs.total, cs.next = max(0, cs.total-1), max(0, cs.next-1)
			break
		}
	}
	// One of the listener's own among the popular ones goes from there too,
	// for good: they come back with the next load if NetEase keeps it.
	for i := range cs.hot {
		if cs.hot[i].ID == id {
			cs.hot = append(cs.hot[:i:i], cs.hot[i+1:]...)
			break
		}
	}
	go func() {
		err := deleteComment(source, thread, id)
		a.post(func() {
			if err == nil {
				a.say("comment", "评论已删除")
				return
			}
			a.say("comment", "删除失败，请稍后再试")
			if kept != nil && cs.thread == thread {
				cs.latest = append([]music.Comment{*kept}, cs.latest...)
				cs.total++
				cs.next++
			}
		})
	}()
}

// commentCountButton is a speech bubble with how many comments the song
// has, by its heart in Now Playing: a click brings the comments out in
// their drawer, at the right, and another puts them away.
func (a *app) commentCountButton(tr func() *music.Track, size float32, color func() s.Color) ui.Element {
	return a.commentsButton(tr, size, now(func() s.Color {
		if a.npCommentsOut() {
			return white
		}
		return color()
	}), just(true), func() {
		if a.npCommentsOut() {
			a.npComments = false
		} else {
			a.openNpComments()
		}
	})
}

// commentBadge is a count by a button: the number itself up to 9999, then
// in 万 (w) as NetEase's apps show one, up to 100w+.
func commentBadge(n int) string {
	switch {
	case n < 10000:
		return fmt.Sprint(n)
	case n < 100000:
		return fmt.Sprintf("%dw+", n/10000)
	case n < 1000000:
		return "10w+"
	}
	return "100w+"
}

// barCommentButton is commentCountButton in the player bar, by the heart:
// a click brings the song's comments out over the page shown, as a row's
// button does, and again puts them away; on Now Playing, they come out in
// its own drawer.
// Without counted, the count is only in its tooltip.
func (a *app) barCommentButton(tr func() *music.Track, size float32, color func() s.Color, counted func() bool) ui.Element {
	return a.commentsButton(tr, size, now(func() s.Color {
		if t := tr(); !a.nowPlaying && t != nil && a.songCommentsOut(t.Key()) {
			return a.pal.text
		}
		return color()
	}), counted, func() {
		if a.nowPlaying {
			a.openNpComments()
		} else {
			a.toggleSongComments(*tr())
		}
	}).Label("播放栏评论")
}

// commentsButton is the speech bubble of the comments of the song tr is, if
// it can have any, which press opens: how many there are sits in its notch
// if counted.
func (a *app) commentsButton(tr func() *music.Track, size float32, color func() s.Color, counted func() bool, press func()) ui.Element {
	total := now(func() int {
		t := tr()
		if t == nil || !commentable(t) {
			return -1
		}
		if cs := a.commentsFor(t); cs.loaded && installedSource(t.Source) {
			return cs.total
		}
		return -1
	})
	notched := func() bool { return counted() && total() > 0 }
	has := now(func() bool { t := tr(); return t != nil && commentable(t) })
	return ui.Box().Style(s.Height(size+16), s.Align(s.Start), s.Width(func() float32 {
		if !has() {
			return 0
		}
		return countSlot(size, counted())
	})).Children(func() {
		ui.Show(has, func() {
			commentIcon(size, color, notched).OnClick(press).Tooltip(func() string {
				if n := total(); n >= 0 {
					return fmt.Sprintf("%d 条评论", n)
				}
				return "评论"
			})
			ui.Show(notched, func() { notchCount(func() string { return commentBadge(total()) }, size, color) })
		})
	})
}

// commentIcon is the speech bubble of the comments, a little smaller than
// the heart beside it, in a button as big as the heart's; notched, its
// upper right is open for the count.
func commentIcon(size float32, color func() s.Color, notched func() bool) ui.Element {
	return iconButton(func() *ui.SVG {
		if notched() {
			return iconCommentNotch
		}
		return iconComment
	}, size*0.9, color, "评论").Style(square(size + 16))
}
