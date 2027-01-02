package app

import (
	"cmp"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A question is what a job off the main thread asks the listener before it
// goes on.
type question struct {
	title, detail string
	files         []string // the names of files it is about, listed
	icon          *ui.SVG  // theirs; lyrics' if none
	more          string   // under them, what it says of those not listed
	action        string   // the button that says yes
	danger        bool     // yes loses something
}

// asking is the question the window shows.
type asking struct {
	question
	n      int // counts the questions: one asked as the last fades takes its place
	open   bool
	onDark bool
	reply  func(yes bool)
}

// asks is held by the job whose question shows; others wait.
var asks sync.Mutex

// confirm shows q over the window and waits for the answer, away from the main
// thread. Closing it is no, and so is done closing, for a job given up.
func (a *app) confirm(q question, done <-chan struct{}) bool {
	k := &a.asking
	asks.Lock()
	defer asks.Unlock()
	select {
	case <-done:
		return false
	default:
	}
	if a.win == nil {
		return false
	}
	answer := make(chan bool, 1)
	a.post(func() {
		a.showMain() // it may be in the tray
		a.askNow(q, func(yes bool) { answer <- yes })
	})
	select {
	case yes := <-answer:
		return yes
	case <-done:
		a.post(func() { k.open = false })
		<-answer // shut: the next may be asked
		return false
	}
}

// askNow shows q, and has reply hear the answer, once.
func (a *app) askNow(q question, reply func(yes bool)) {
	k := &a.asking
	k.question, k.onDark, k.open = q, a.nowPlaying, true
	k.n++
	k.reply = func(yes bool) {
		k.reply = nil
		reply(yes)
	}
	a.redraw()
}

func (a *app) askDialog() {
	k := &a.asking
	// However it closes, it is answered.
	follow(func() bool { return k.open }, func(open, _ bool) {
		if !open && k.reply != nil {
			k.reply(false)
		}
	})
	a.dialog("ask", 0.35, &k.open, func(panel ui.Element) {
		ink := a.inkOn(k.onDark)
		panel.Label(now(func() string { return k.title })).Style(s.Width(440), s.TextColor(ink.text))
		a.dialogPane(panel, 26, k.onDark)
		panel.Children(func() {
			by(func() int { return k.n }, func(int) {
				q := k.question
				dialogHeader(ink, q.title, q.detail, nil)
				if len(q.files) > 0 {
					icon := cmp.Or(q.icon, iconLyrics)
					ui.Column().Style(s.Margin(0, 28), s.Padding(4, 14), s.Radius(14), s.Background(ink.hover)).Children(func() {
						for _, name := range q.files {
							ui.Row().Style(s.Height(34), s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Icon(icon).Style(square(15), s.Shrink(0), s.TextColor(ink.muted))
								ui.Text(name).Style(s.FontSize(13), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
							})
						}
						if q.more != "" {
							ui.Row().Style(s.Height(34), s.Padding(0, 0, 0, 25), s.Align(s.Center)).Children(func() {
								ui.Text(q.more).Style(s.FontSize(13), s.TextColor(ink.muted))
							})
						}
					})
				}
				dialogFooter(func() {
					settingButton(ink, "取消", nil, false, false).OnClick(func() { k.open = false })
					yes := primaryButton[string]
					if q.danger {
						yes = dangerButton[string]
					}
					yes(q.action, nil).OnClick(func() {
						if k.reply != nil {
							k.reply(true)
						}
						k.open = false
					})
				})
			})
		})
	})
}
