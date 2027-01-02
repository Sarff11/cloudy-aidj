package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// queueLook is how the rows of the queue are colored: white over Now
// Playing, the pane's ink in the bar's popover.
type queueLook struct {
	text, head, artist, time s.Color
	on, hover, pill          s.Color
	dark                     bool                  // its menus go over dark
	bar                      func(list ui.Element) // where the bar of its list runs
}

// A queued is the queue as its rows read it: once for all of them, each time
// something may have changed it.
type queued struct {
	rev    int
	tracks []music.Track
	order  []int
	at     int
	pos    map[music.TrackKey]int // where each song is in the play order
}

// queueRows lists the songs to play, in the order they will, the one
// playing lit: a click plays one, a drag moves it, and the ✕ takes it out.
// It opens at the song playing, and follows it as little as keeps it in view.
func (a *app) queueRows(look queueLook, rowH, coverSize float32) {
	pl, l := a.pl, here()
	q := queued{rev: -1}
	queue := func() *queued {
		if rev := l.rev.Get(); rev != q.rev {
			q.rev, q.tracks = rev, pl.Queue()
			q.order, q.at = pl.PlayOrder()
			// The rows keep their song as the order changes under them: a
			// click finds it by its key, not by the row's place then (#780).
			q.pos = make(map[music.TrackKey]int, len(q.order))
			for i, at := range q.order {
				q.pos[q.tracks[at].Key()] = i
			}
		}
		return &q
	}
	count := func() int { return len(queue().order) }
	ui.Show(func() bool { return count() > 0 }, func() {
		ui.Row().Style(s.Height(36), s.Shrink(0), s.PaddingX(10), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				q := queue()
				return fmt.Sprintf("共 %d 首 · 接下来 %d 首", len(q.order), len(q.order)-max(q.at, 0)-1)
			}).Style(s.FontSize(12), s.TextColor(look.head), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip("拖动歌曲可调整顺序")
			// A playlist of theirs onto the end of the queue. The playlists
			// open in a drawer under the head, not a menu: over the queue's
			// pane a menu's press closed the pane, and the menu with it,
			// before it chose.
			iconButton(iconRadio, 14, now(func() s.Color {
				if a.settings.AutoSimilarContinue {
					return pal.accent
				}
				return look.text
			}), "播完自动相似续播").Style(square(28), s.When(now(func() bool { return a.settings.AutoSimilarContinue }), s.Background(look.hover))).
				Tooltip(now(func() string {
					if a.settings.AutoSimilarContinue {
						return "播完自动相似续播：已开启"
					}
					return "播完自动相似续播：已关闭"
				})).
				OnClick(func() {
					a.settings.AutoSimilarContinue = !a.settings.AutoSimilarContinue
					a.changed()
					if a.settings.AutoSimilarContinue {
						a.say("auto-similar", "已开启播完自动相似续播")
					} else {
						a.say("auto-similar", "已关闭播完自动相似续播")
					}
				})
			iconButton(iconPlus, 14, look.text, "添加歌单到播放列表").Style(square(28), s.When(now(func() bool { return a.queueAdding }), s.Background(look.hover))).
				OnClick(func() {
					if a.profile == nil {
						a.more.queue.open = false
						a.toast = "登录后才能添加歌单"
						a.openLogin()
						return
					}
					a.queueAdding = !a.queueAdding
				})
			pillButton(nil, "清空待播", look.pill, look.text).Tooltip("清空整个播放列表，正在播放的歌曲也会停止").OnClick(func() {
				a.queueAdding = false
				pl.Clear()
				a.toast = "已清空播放列表"
			})
		})
		a.queueAddDrawer(look)
	})

	// Keyed by the song: removing one shifts the indices of those after it.
	// Taken out, a song's row leaves where it was as those after it close up
	// (list_leave.go): the rows of the list are the songs and those.
	rows := newLeaving[music.TrackKey](a, 8)
	keys := ui.NewMemoFunc(func() []music.TrackKey {
		q := queue()
		keys := make([]music.TrackKey, len(q.order))
		for i, at := range q.order {
			keys[i] = q.tracks[at].Key()
		}
		return keys
	}, slices.Equal[[]music.TrackKey])
	built := map[music.TrackKey]func() *music.Track{}
	ui.Watch(func() listID { return sliceID(keys.Get()) }, func(_, _ listID) {
		rows.set(keys.Peek(), true, func(k music.TrackKey) (float32, func()) {
			tr, ok := built[k]
			if !ok {
				return 0, nil // out of view: nothing to see go
			}
			gone := *ui.Untrack(tr)
			return rowH, func() { a.queueGhost(&gone, look, rowH, coverSize) }
		})
	})

	// A row is in the hand: none lights up under the pointer.
	moving := ui.NewSignal(false)
	list := ui.List(rows.rows, func(r leaveRow[music.TrackKey]) leaveRow[music.TrackKey] { return r }, func(r leaveRow[music.TrackKey], at ui.ListRow) {
		if rows.ghost(r) {
			return
		}
		own := &music.Track{}
		// n is where the song is in the order, -1 once it is not there.
		n := func() int {
			if n, ok := queue().pos[r.key]; ok {
				return n
			}
			return -1
		}
		tr := func() *music.Track {
			if n := n(); n >= 0 {
				t := q.tracks[q.order[n]]
				own = &t
			}
			return own
		}
		built[r.key] = tr
		ui.OnCleanup(func() { delete(built, r.key) })
		// Where the row was, faint, while a copy of it moves with the pointer.
		held := ui.NewSignal(false)
		at.Element().OnDragging(func(on bool) {
			held.Set(on)
			moving.Set(on)
		})
		a.queuedRow(tr, n, func() bool { return n() == queue().at }, held.Get, moving.Get, look, rowH, coverSize)
	})
	// Dragged, the rows move in the play order; the song playing plays on.
	list.Reorder(func(moved []int, to int) {
		var songs []int
		for _, row := range moved {
			if rows.rows.Peek()[row].gone == 0 {
				songs = append(songs, ui.Untrack(func() int { return rows.index(row) }))
			}
		}
		pl.Reorder(songs, ui.Untrack(func() int { return rows.index(to) }))
	})
	list.Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 0, 40, 0), s.Gap(2)).EstimatedRowHeight(rowH)
	look.bar(list.Element)
	rows.moving(func(anim ui.Animation) { list.MoveAnimation(anim) })
	shown := false
	ui.Watch(func() int { return queue().at }, func(at, _ int) {
		switch {
		case at < 0:
		case !shown:
			list.ScrollTo(at, s.Start)
			shown = true
		default:
			list.ScrollTo(at, 0)
		}
	})
}

// queuedRow is the row of the song tr, the n-th to play, lit while playing.
// inHand is whether it is dragged, and moving whether any row is.
func (a *app) queuedRow(tr func() *music.Track, n func() int, playing, inHand, moving func() bool, look queueLook, rowH, coverSize float32) {
	pl := a.pl
	remove := func() { pl.RemoveAt(ui.Untrack(n)) }
	row := ui.ButtonBase().FocusRing(false).Label(func() string { return tr().Name }).OnClick(func() {
		if ui.Untrack(playing) {
			return
		}
		pos := ui.Untrack(n)
		if pos < 0 {
			return
		}
		tr := tr()
		order, _ := pl.PlayOrder()
		at := order[pos]
		if !tr.Unavailable || tr.Source != accountSource() {
			pl.Jump(at)
			return
		}
		// It may play now, a membership renewed: the player takes the
		// answer by ID.
		a.playGrey([]music.Track{*tr}, 0, func(music.Track) { pl.Jump(at) })
	})
	a.contextMenu(row, look.dark, func() [][]menuAction {
		acts := a.songActions(tr(), music.Ref{})
		if !ui.Untrack(playing) {
			acts = append([][]menuAction{{{label: "从待播清单移除", icon: iconX, do: remove}}}, acts...)
		}
		return acts
	}, func(ink paneInk) { a.songHead(tr())(ink) })
	hovered := hovering(row)
	held := now(func() bool { return a.menuHeld(row) })
	// In a room, what cannot be shared is skipped there (#185).
	apart := now(func() bool { return a.inTogether() && !shareable(tr()) })
	row.Style(s.Height(rowH), s.PaddingX(10), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Justify(s.Start), turnColors,
		s.Background(func() s.Color {
			switch {
			case playing():
				return look.on
			case hovered.Get() && !moving() || held():
				return look.hover
			}
			return look.hover.Alpha(0)
		}), s.When(func() bool { return (tr().Unavailable && !a.canFallback(tr())) || apart() || inHand() }, s.Opacity(0.4)),
		s.When(func() bool { return tr().Unavailable && a.canFallback(tr()) && !apart() && !inHand() }, s.Opacity(0.78)))
	row.Children(func() {
		a.trackCover(tr, 96, coverSize, 8)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(func() string { return tr().Name }).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true),
				s.When(func() bool { return playing() && !look.dark }, s.TextColor(pal.accent)))
			a.artistLinks(tr, look.artist, look.text).Style(s.FontSize(12.5), s.SingleLine(true))
		})
		ui.Show(apart, func() {
			ui.Text("不能共享").Style(s.FontSize(10.5), s.Padding(2, 8), s.Radius(999), s.Background(look.hover), s.TextColor(look.time), s.Shrink(0))
		})
		ui.Text(func() string { return clock(tr().Length()) }).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(look.time))
		// 播放中的歌曲不可移除，但仍保留操作区，让各行时长对齐。
		reveal(ui.Box().Style(square(26), s.Shrink(0)), func() bool { return hovered.Get() && !moving() }).Children(func() {
			ui.Show(func() bool { return !playing() }, func() {
				iconButton(iconX, 12, look.artist, "从待播清单移除").Style(square(26)).OnClick(remove)
			})
		})
	})
}

// queueButton opens the queue from the player bar, in a pane over the
// page: the songs to play, the one playing in view.
func (a *app) queueButton(color s.Color, size float32) {
	open := &a.more.queue.open
	b := iconButton(crisp(iconQueue), size, now(func() s.Color {
		if *open {
			return pal.accent
		}
		return color
	}), "播放列表").Style(square(size + 18)).OnClick(func() { *open = !*open && !a.growJustShut("queue") })
	win := ui.Current().Size()
	// It grows out of its button, up and to the left, and goes back into it.
	a.pop(popSpec{key: "queue", open: func() bool { return *open }, anchor: b, anchorR: 14, above: true, align: s.End, gap: 12, width: 400, radius: 20,
		height: func() float32 { return max(240, min(600, win.Get().Height-160)) },
		shut:   func() { *open = false }}, func(panel ui.Element, _ *grown) {
		ink := a.inkOn(false)
		panel.Style(s.Padding(10, 8, 0, 8), s.TextColor(ink.text)).Label("播放列表")
		ui.Row().Style(s.PaddingX(10), s.Height(30), s.Shrink(0), s.Align(s.Center)).Children(func() {
			ui.Text("播放列表").Style(s.FontSize(15), s.FontWeight(700), s.Grow(1))
			iconButton(iconX, 12, ink.muted, "关闭").Style(square(26)).OnClick(func() { *open = false })
		})
		when(func() bool { return len(a.pl.Queue()) == 0 }, func() { a.queueEmpty(ink) }, func() {
			a.queueRows(queueLook{
				text: ink.text, head: ink.muted, artist: ink.muted, time: ink.faint,
				on: pal.accent.Alpha(0.12), hover: ink.hover, pill: ink.hover,
				bar: func(list ui.Element) { slimBar(list, 8, 0, 12) },
			}, 52, 38)
		})
	})
}

// queueEmpty is the queue's pane with nothing queued: says so, and, signed
// in, lists the listener's own playlists, the liked songs first, each
// playing all its songs from the start when clicked.
func (a *app) queueEmpty(ink paneInk) {
	nothing := func() { ui.Text("还没有要播放的歌曲").Style(s.FontSize(13), s.TextColor(ink.muted)) }
	when(func() bool { return a.profile != nil && len(a.mine) > 0 }, func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Padding(28, 10, 14, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
				nothing()
				ui.Text("从你的歌单开始播放").Style(s.FontSize(12), s.TextColor(ink.faint))
			})
			slimBar(ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, 12, 0)), 8, 0, 12).Children(func() {
				a.eachOwnList(func(pl *music.Playlist, name string) {
					ref := listRef(pl)
					b := ui.ButtonBase().FocusRing(false).Label("播放歌单 "+name).OnClick(func() { a.loadPlaylist(ref, true) }).
						Style(s.Height(52), s.PaddingX(10), s.Gap(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
							s.Background(ink.hover.Alpha(0)), s.Hover(s.Background(ink.hover)), turnColors)
					hovered := hovering(b)
					b.Children(func() {
						ui.Box().Style(square(38), s.Radius(8), s.Shrink(0)).Children(func() {
							a.coverFill(func() string { return a.playlistCover(ref, pl) }, 120, 8)
						})
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(ink.text), s.SingleLine(true))
							ui.Text(now(func() string {
								if a.loadingPl[ref] {
									return "正在载入…"
								}
								return fmt.Sprintf("%d 首", pl.TrackCount)
							})).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
						})
						ui.Icon(iconPlay).Style(square(14), s.TextColor(ink.muted), s.Shrink(0), ui.LiveOpacity(easedOn(hovered.Get, ui.Snappy)))
					})
				})
			})
		})
	}, func() { ui.Column().Style(s.Grow(1), centered).Children(nothing) })
}

// eachOwnList makes a row for each of the listener's own playlists, with
// the name the queue shows it by, all anew as they change.
func (a *app) eachOwnList(row func(pl *music.Playlist, name string)) {
	by(func() listID { return sliceID(a.mine) }, func(listID) {
		lists, names := a.ownLists()
		for i, pl := range lists {
			row(pl, names[i])
		}
	})
}

// ownLists is the listener's own playlists, the liked songs first, each
// with the name the queue shows it by.
func (a *app) ownLists() (lists []*music.Playlist, names []string) {
	if a.profile == nil {
		return nil, nil
	}
	for i := range a.mine {
		pl := &a.mine[i]
		if pl.Fixed {
			lists = append([]*music.Playlist{pl}, lists...)
			names = append([]string{"我喜欢的音乐"}, names...)
		} else {
			lists = append(lists, pl)
			names = append(names, pl.Name)
		}
	}
	return lists, names
}

// queueAddDrawer is the listener's playlists, under the queue's head while
// they add one to the queue: the liked songs first, then the others; the
// one chosen goes onto the end of the queue, and the drawer closes.
func (a *app) queueAddDrawer(look queueLook) {
	drawer(func() bool { return a.queueAdding && a.profile != nil }, func() {
		ui.Column().Style(s.Padding(2, 6, 8, 6), s.Gap(2)).Children(func() {
			ui.Text("添加歌单到播放列表").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(look.head), s.Margin(2, 0, 4, 6))
			a.eachOwnList(func(pl *music.Playlist, name string) {
				ref := listRef(pl)
				ui.ButtonBase().FocusRing(false).Label("加入播放列表 "+name).
					Style(s.Height(40), s.PaddingX(10), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start), s.TextColor(look.text),
						s.Background(look.hover.Alpha(0)), s.Hover(s.Background(look.hover)), turnColors).
					OnClick(func() {
						a.queueAdding = false
						a.queuePlaylist(ref)
					}).Children(func() {
					ui.Box().Style(square(28), s.Radius(8), s.Shrink(0)).Children(func() {
						a.coverFill(func() string { return a.playlistCover(ref, pl) }, 80, 8)
					})
					ui.Text(name).Style(s.FontSize(13.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					ui.Spacer()
					ui.Text(fmt.Sprintf("%d 首", pl.TrackCount)).Style(s.FontSize(12), s.TextColor(look.time), s.SingleLine(true), s.Shrink(0))
				})
			})
		})
	})
}

// queuePlaylist puts the playlist id's songs onto the end of the queue,
// loading the playlist first if it has not been.
func (a *app) queuePlaylist(ref music.Ref) {
	if pl := a.playlists[ref]; pl != nil && len(pl.Tracks) > 0 {
		a.addAllToQueue(pl.Tracks)
		return
	}
	a.toast = "正在载入歌单…"
	gen := a.accountGen
	go func() {
		pl, err := sourcePlaylist(ref)
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			if err != nil || pl == nil {
				a.toast = "歌单载入失败，请稍后再试"
				return
			}
			a.addAllToQueue(pl.Tracks)
		})
	}()
}

// queueGhost draws the row of tr, a song just taken out of the queue, as
// it was as it was taken out: under the pointer, its ✕ showing.
func (a *app) queueGhost(tr *music.Track, look queueLook, rowH, coverSize float32) {
	ui.Row().Style(s.Height(rowH), s.PaddingX(10), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Background(look.hover)).Children(func() {
		a.trackCover(just(tr), 96, coverSize, 8)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(just(tr), look.artist, look.text).Style(s.FontSize(12.5), s.SingleLine(true))
		})
		ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(look.time))
		ui.Box().Style(square(26), s.Shrink(0), centered).Children(func() { ui.Icon(iconX).Style(square(12), s.TextColor(look.artist)) })
	})
}
