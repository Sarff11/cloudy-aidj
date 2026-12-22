package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A song's row, under the pointer, shows what can be done with it without
// playing it, after its title, as NetEase's own app does (#245): download
// it, add it to a playlist, read its comments, and its menu. They keep
// their room in the row, which they come into as it is looked at, and stay
// while a menu one of them opened is open.

// The icons of a row's buttons, drawn round as NetEase draws them.
var (
	iconRowDownload   = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7.5v8"/><path d="m8.5 12.5 3.5 3.5 3.5-3.5"/>`)
	iconRowDownloaded = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="m8 12.4 2.8 2.8 5.2-5.6"/>`)
	iconRowAdd        = strokeIcon(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/><path d="M12 8.5v7"/><path d="M8.5 12h7"/>`)
	// iconBarAdd is iconRowAdd for the player bar, its lines on whole units
	// so that crisp draws them on whole pixels at 150 % (TestBarToolsCrisp).
	iconBarAdd = strokeIcon(`<rect x="4" y="4" width="16" height="16" rx="4.5"/><path d="M12 8v8"/><path d="M8 12h8"/>`)
)

// rowActsSize is how large a row's icons are, and rowActsW how wide its
// four buttons are together: each the icon and 12 round it, 2 apart.
const (
	rowActsSize = 16
	rowActsW    = 4*(rowActsSize+12) + 3*2
)

// rowActsFit reports whether a page w wide has room for a row's buttons.
func rowActsFit(w float32) bool { return w >= 640 }

// rowActsHeld reports whether a menu one of tr's row's buttons opened is
// open: the row keeps them, and its hover.
func (a *app) rowActsHeld(tr *music.Track) bool {
	return a.menu.open && a.more.rowActs == tr.Key() && tr.ID != ""
}

// rowActs are tr's buttons in its row, as shown says. A file NetEase knows
// nothing of has its menu only.
func (a *app) rowActs(tr func() *music.Track, shown func() bool) {
	ui.Row().Style(s.Width(rowActsW), s.Height(rowActsSize+12), s.Shrink(0), s.Margin(0, 10, 0, 0)).Children(func() {
		// Away, they are not there, their room kept: a long list's rows
		// would have four buttons each, read out and clicked by name.
		ui.Show(shown, func() {
			acts := ui.Row().Style(s.Width(rowActsW), s.Gap(2), s.Align(s.Center), s.Justify(s.End))
			if a.motion != motionOff {
				acts.Style(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover}))
			}
			acts.Children(func() { a.rowActButtons(tr) })
		})
	})
}

func (a *app) rowActButtons(tr func() *music.Track) {
	pid := a.openPlaylist
	button := func(icon *ui.SVG, size float32, ink func() s.Color, label, tip string) ui.Element {
		return iconButton(icon, size, now(ink), label).Tooltip(tip)
	}
	room := func() { ui.Box().Style(square(rowActsSize + 12)) }
	netEase := func() bool { return tr().Source == music.NetEase && !tr().IsEpisode() }
	by(func() int {
		switch {
		case !netEase() && !a.downloadable(tr()):
			return 0 // their room kept, the rows' columns stay in line
		case a.downloadedSong(tr()):
			return 1
		}
		return 2
	}, func(kind int) {
		switch kind {
		case 0:
			room()
		case 1:
			button(iconRowDownloaded, rowActsSize, just(pal.accent.Alpha(0.85)), "已下载", "已下载").Style(square(rowActsSize + 12))
		default:
			button(iconRowDownload, rowActsSize, just(pal.muted), "下载", "下载").Style(square(rowActsSize + 12)).OnClick(func() { a.startDownload(*tr()) })
		}
	})
	when(netEase, func() {
		add := button(iconRowAdd, rowActsSize, just(pal.muted), "添加到歌单", "添加到歌单").Style(square(rowActsSize + 12))
		add.OnClick(func() { a.rowAddTo(add, *tr(), pid()) })
	}, room)
	when(func() bool { return commentable(tr()) }, func() {
		button(iconComment, rowActsSize-1, func() s.Color {
			if a.songCommentsOut(tr().Key()) {
				return pal.text
			}
			return pal.muted
		}, "查看评论", "评论").Style(square(rowActsSize + 12)).OnClick(func() { a.toggleSongComments(*tr()) })
	}, room)
	more := button(iconMore, rowActsSize, just(pal.muted), "更多", "更多").Style(square(rowActsSize + 12))
	more.OnClick(func() {
		song := *tr()
		a.more.rowActs = song.Key()
		a.menuBelow(more, false, a.songActions(&song, pid()), a.songHead(&song))
	})
}

// downloadedSong reports whether tr is downloaded, its file in the
// downloads.
func (a *app) downloadedSong(tr *music.Track) bool {
	if tr.LocalPath != "" {
		return a.inDownloads(tr.LocalPath)
	}
	return a.downloaded(tr.Ref())
}

// rowAddTo opens, under b, the playlists to add tr to, as 添加到歌单 of its
// menu lists them; signed out, it asks to sign in.
func (a *app) rowAddTo(b ui.Element, tr music.Track, pid music.Ref) {
	if a.profile == nil {
		a.toast = "登录后才能添加到歌单"
		a.openLogin()
		return
	}
	for _, act := range a.playlistActions(&tr, pid) {
		if act.sub != nil {
			a.more.rowActs = tr.Key()
			a.menuBelow(b, false, act.sub, a.songHead(&tr))
			return
		}
	}
}

// withComments adds 查看评论 to group, a group of tr's menu: its comments
// come out over the page. The song playing has none: the bar and Now
// Playing have its comments' button, and the bar's menu, a row longer, no
// longer fit a short window. On Now Playing, another song's drawer would
// come out behind it.
func (a *app) withComments(group []menuAction, tr music.Track) []menuAction {
	if !commentable(&tr) || a.nowPlaying {
		return group
	}
	if cur := a.pl.Current(); cur != nil && cur.Ref() == tr.Ref() {
		return group
	}
	return append(group, menuAction{label: "查看评论", icon: iconComment, do: func() { a.openSongComments(tr) }})
}

// openSongComments brings the comments of tr out over the page.
func (a *app) openSongComments(tr music.Track) {
	if !a.songCommentsOut(tr.Key()) {
		a.toggleSongComments(tr)
	}
}

// commentAbout keys the line of the comments' drawer saying whose they
// are (drawComments).
type commentAbout struct{ text string }
