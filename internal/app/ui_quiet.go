package app

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along, and so does every song in 热评模式 all
// along (settings.HotAll), as NetEase’s 心动乐评 does. A click on one opens
// the comments. The listener turns them on (settings.HotComments).

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows.
type quietState struct {
	track  music.TrackKey
	lines  int  // how many lines they were found among
	all    bool // the whole song is one quiet (settings.HotAll)
	quiets []lyrics.Quiet
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (a *app) quietComment(tr *music.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*music.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	all := a.settings.HotAll
	if qs.track != tr.Key() || qs.lines != len(lines) || qs.all != all || qs.quiets == nil {
		qs.track, qs.lines, qs.all = tr.Key(), len(lines), all
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if (all || len(lines) == 0 && loaded) && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*music.Comment
	if cs := &a.comments; cs.track == tr.Key() {
		for i := range cs.hot {
			if n := utf8.RuneCountInString(cs.hot[i].Text); n > 0 && n <= quietRunes {
				hot = append(hot, &cs.hot[i])
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietLook is a hot comment over the lyrics: how far it has come in, 0 to 1,
// whether one shows now, and which, kept as it goes.
type quietLook struct {
	dim func() float32
	on  func() bool
	cm  func() *music.Comment
}

// quietShown is the hot comment that shows through the quiet parts of tr,
// whose lyrics are lines.
func (a *app) quietShown(tr *music.Track, lines []lyrics.Line, loaded bool) quietLook {
	pl := a.pl
	look := func() (*music.Comment, time.Duration) { return a.quietComment(tr, lines, loaded, pl.Position()) }
	tick := ticking(func() time.Duration {
		_, next := look()
		return next + 20*time.Millisecond
	}, func() bool {
		_, next := look()
		return pl.Playing() && next > 0
	})
	cm := ui.NewMemo(now(func() *music.Comment {
		tick()
		cm, _ := look()
		return cm
	}))
	last := ui.NewSignal[*music.Comment](nil)
	ui.Watch(cm.Get, func(cm, _ *music.Comment) {
		if cm != nil {
			last.Set(cm)
		}
	})
	on := func() bool { return cm.Get() != nil }
	return quietLook{ui.AnimateTo(func() float32 { return b2f(on()) }, ui.Animation{Duration: 600 * time.Millisecond, NonMotion: true}).Get, on, last.Get}
}

// quietFaded is how much of the lyrics shows under a hot comment.
const quietFaded = 0.06

// quietUnder fades e, the lyrics, under a hot comment as far in as dim,
// and hides it once the comment is all in.
func quietUnder(e ui.Element, dim func() float32) ui.Element {
	return e.Style(ui.LiveOpacity(func() float32 {
		if dim() > 0.98 {
			return 0
		}
		return 1 - (1-quietFaded)*dim()
	}))
}

// quietCard shows the hot comment q, top down the pane.
func (a *app) quietCard(q quietLook, top func() float32) {
	a.hotCard(q, just(float32(22)), func(card ui.Element) {
		card.Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(24))
	})
}

// stageQuiet shows the hot comment q in the middle of the stage, w wide, its
// lines sung at f.
func (a *app) stageQuiet(q quietLook, f, w func() float32) {
	ui.Column().Style(fills, centered).PassThrough(true).Children(func() {
		a.hotCard(q, func() float32 { return min(34, max(24, f()*0.55)) }, func(card ui.Element) {
			card.Style(s.Width(func() float32 { return min(760, w()*0.6) }))
		})
	})
}

// hotCard shows the hot comment q, its words at size; place puts it where it
// goes. Each comment rises in on its own as it takes the last one's place.
func (a *app) hotCard(q quietLook, size func() float32, place func(ui.Element)) {
	ui.Show(func() bool { return q.dim() > 0.01 && q.cm() != nil }, func() {
		ui.DynamicOn(q.cm, func(cm *music.Comment) {
			in := ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}})
			ui.Watch(func() bool { return true }, func(_, _ bool) { in.Set(1) })
			card := ui.ButtonBase().FocusRing(false).Label("查看评论").OnClick(a.openNpComments).
				Style(s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14), s.Hover(s.Background(white.Alpha(0.06))),
					ui.LiveOpacity(func() float32 { return min(q.dim(), max(0, in.Get())) }),
					ui.LivePose(func() s.Transform { return s.Transform{Y: (1 - in.Get()) * 16} }))
			place(card)
			card.Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
					ui.Icon(iconComment).Style(square(14))
					ui.Text("热评").Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
				})
				ui.Text(cm.Text).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.avatar(just(cm.AvatarURL), 22, white.Alpha(0.1))
					ui.Text(cm.Author).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					if cm.Likes > 0 {
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MarginLeft(6), s.TextColor(white.Alpha(0.45))).Children(func() {
							ui.Icon(iconThumb).Style(square(13))
							ui.Text(count(cm.Likes)).Style(s.FontSize(12), s.FontFeatures("tnum"))
						})
					}
				})
			})
		})
	})
}
