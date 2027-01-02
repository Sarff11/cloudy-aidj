package app

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// batchLikePause spaces the likes of a playlist so that NetEase does not
// take a whole batch for one burst. Tests set it to zero.
var batchLikePause = 100 * time.Millisecond

// playlistDetailsMenu is what a playlist's three dots opens: what to do with
// its songs, then, for the listener's own, how it looks, the ways to share
// it, and last what deletes it.
func (a *app) playlistDetailsMenu(ref music.Ref, pl *music.Playlist) [][]menuAction {
	mine := a.editable(ref)
	var songs []menuAction
	if (mine != nil || a.profile != nil && a.isLikedPlaylist(ref) && a.orderedHere(ref)) && len(pl.Tracks) > 1 && sourceExtensions(ref).Library != nil {
		songs = append(songs, menuAction{label: "调整顺序", icon: iconReorder, do: func() { a.startOrder(ref) }})
	}
	songs = append(songs, menuAction{label: "批量操作", icon: iconCheck, do: func() { a.startBatch(ref) }})
	if mine != nil {
		return append([][]menuAction{songs}, a.playlistMenu(mine, false)...)
	}
	return [][]menuAction{songs, {a.shareAction(pl)}}
}

// shareAction is the ways to share pl.
func (a *app) shareAction(pl *music.Playlist) menuAction {
	return menuAction{label: "分享", icon: iconLink, sub: [][]menuAction{a.linkActions("歌单", pl.Name, pl.URL)}}
}

// playlistDetailsHead is the playlist the details menu acts on.
func (a *app) playlistDetailsHead(ref music.Ref, pl *music.Playlist) func(ink paneInk) {
	return func(ink paneInk) {
		ui.Row().Style(s.Height(58), s.Padding(0, 8, 0, 8), s.Gap(11), s.Align(s.Center)).Children(func() {
			a.cover(a.playlistCover(ref, pl), 96, 40, 8).Style(s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(pl.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
				meta := "歌单"
				if pl.Owner != "" {
					meta += " · " + pl.Owner
				}
				if n := max(pl.TrackCount, len(pl.Tracks)); n > 0 {
					meta += fmt.Sprintf(" · %d 首", n)
				}
				ui.Text(meta).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
			})
		})
	}
}

// downloadAll queues every song of tracks the listener may play and does
// not have yet, in their order.
func (a *app) downloadAll(tracks []music.Track) {
	a.loadDownloads(false)
	queued, skipped, have := 0, 0, 0
	for _, tr := range tracks {
		if tr.LocalPath != "" || a.downloaded(tr.Ref()) {
			skipped++
			have++
			continue
		}
		if tr.IsEpisode() || tr.Unavailable || a.downloadPending(tr.Ref()) {
			skipped++
			continue
		}
		a.dl.queue.add(tr)
		queued++
	}
	switch {
	case queued == 0 && have > 0 && have == len(tracks):
		a.toast = "这些歌都已经下载过了"
	case queued == 0:
		a.toast = "没有可下载的歌曲"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首下载，跳过 %d 首", queued, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首下载", queued)
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// downloadPending reports whether the song is being saved or waits in the
// download queue.
func (a *app) downloadPending(ref music.Ref) bool {
	return a.dl.queue.pending(ref.Key())
}

// likeAll likes every song of tracks not liked yet. The hearts fill at
// once; the requests go one by one, and one NetEase refuses goes back.
func (a *app) likeAll(tracks []music.Track) {
	a.setLikedAll(tracks, true)
}

func (a *app) unlikeAll(tracks []music.Track) {
	a.setLikedAll(tracks, false)
}

// setLikedAll likes or unlikes the songs of tracks that are not already in
// that state. The hearts change at once; the requests go one by one, and
// one NetEase refuses goes back.
func (a *app) setLikedAll(tracks []music.Track, like bool) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	seen := map[music.Ref]bool{}
	edits := map[music.Ref]*likeEdit{}
	var ids []music.Ref
	again := 0 // those whose hearts are being told already
	for i := range tracks {
		tr := &tracks[i]
		if heartless(tr) || tr.IsEpisode() {
			continue
		}
		id := tr.Ref()
		if id.ID == "" || seen[id] || a.liked[id] == like {
			continue
		}
		seen[id] = true
		if a.likeEdits[id] != nil || a.inLikeBatch(id) {
			a.editLikeTo(tr, like)
			again++
			continue
		}
		edits[id] = a.newLikeEdit(tr)
		ids = append(ids, id)
	}
	if len(ids) == 0 && again > 0 {
		a.redraw()
		return
	}
	if len(ids) == 0 {
		if like {
			a.toast = "这些歌曲都已经在我喜欢的音乐里"
		} else {
			a.toast = "这些歌曲都不在我喜欢的音乐里"
		}
		a.redraw()
		return
	}
	batch := &likeBatch{like: like, left: make(map[music.Ref]bool, len(ids))}
	for _, id := range ids {
		a.applyLike(edits[id], like)
		batch.left[id] = false
	}
	a.likeBatches = append(a.likeBatches, batch)
	doing, done := "正在喜欢 %d 首…", "已喜欢 %d 首"
	if !like {
		doing, done = "正在取消喜欢 %d 首…", "已取消喜欢 %d 首"
	}
	a.toast = fmt.Sprintf(doing, len(ids))
	gen, ends := a.accountGen, a.loginEnds()
	go func() {
		sent, failed, reason := 0, 0, ""
		for i, id := range ids {
			// Another account's hearts are not to change.
			select {
			case <-ends:
				return
			default:
			}
			if !batch.send(id) {
				continue // changed again by the listener
			}
			err := likeSong(edits[id].track, like)
			sent++
			if err != nil {
				failed++
				reason = cmp.Or(refusal(err), reason)
			}
			a.post(func() {
				if gen == a.accountGen {
					a.batchLiked(batch, edits[id], err)
				}
			})
			if i+1 < len(ids) && batchLikePause > 0 {
				select {
				case <-ends:
					return
				case <-time.After(batchLikePause):
				}
			}
		}
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.likeBatches = slices.DeleteFunc(a.likeBatches, func(b *likeBatch) bool { return b == batch })
			if failed == 0 {
				a.toast = fmt.Sprintf(done, sent)
			} else if reason != "" {
				a.toast = fmt.Sprintf("操作完成，%d 首失败：%s", failed, reason)
			} else {
				a.toast = fmt.Sprintf("操作完成，%d 首失败", failed)
			}
		})
	}()
	a.redraw()
}

// batchLiked settles the heart of a song of b once the source answered.
func (a *app) batchLiked(b *likeBatch, e *likeEdit, err error) {
	id := e.track.Ref()
	b.drop(id)
	switch {
	case a.likeEdits[id] != nil: // changed again while the request ran
		a.likeAnswered(a.accountGen, id, b.like, err)
	case err == nil:
		a.heartMade(id, b.like, time.Now())
	case a.liked[id] == b.like:
		a.applyLike(e, !b.like)
	}
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func (a *app) addAllToQueue(tracks []music.Track) {
	var add []music.Track
	skipped := 0
	for _, tr := range tracks {
		if !tr.Unavailable && tr.EpisodeID == "" {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	added := a.pl.AddToQueue(add)
	switch {
	case len(add) == 0 && skipped > 0:
		a.toast = "这些歌曲暂时不能播放"
	case added == 0:
		a.toast = "这些歌曲已经在播放队列里"
	case skipped > 0:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列，跳过 %d 首", added, skipped)
	default:
		a.toast = fmt.Sprintf("已加入 %d 首到播放队列", added)
	}
	a.redraw()
}

type batchSelection struct {
	on        bool
	playlist  music.Ref
	songs     bool  // the songs a page other than a playlist lists
	at        route // that page
	downloads bool
	order     bool // to change the playlist's order (ui_order_mode.go)
	selected  map[music.TrackKey]bool
	// anchor is the song last clicked without Shift: a Shift-click chooses
	// the songs from it to the one clicked, as in Explorer.
	anchor music.TrackKey
}

// startBatch enters selection in the playlist itself: no dialog, just the
// songs, a check box each, and the actions that wait until songs are chosen.
func (a *app) startBatch(ref music.Ref) {
	a.batch = batchSelection{on: true, playlist: ref, selected: map[music.TrackKey]bool{}}
	a.redraw()
}

func (a *app) startDownloadBatch() {
	a.batch = batchSelection{on: true, downloads: true, selected: map[music.TrackKey]bool{}}
	a.redraw()
}

func (a *app) cancelBatch() {
	if !a.batch.on {
		return
	}
	a.batch = batchSelection{}
	a.redraw()
}

func (a *app) batchActive(ref music.Ref) bool {
	return a.batch.on && !a.batch.downloads && a.route.page == pagePlaylist && !ref.IsZero() && a.route.ref == ref && a.batch.playlist == ref
}

func (a *app) downloadBatchActive() bool {
	return a.batch.on && a.batch.downloads && a.route.page == pageDownloads
}

func (a *app) rowsBatchActive() bool {
	if !a.batch.on {
		return false
	}
	if a.batch.songs {
		return a.route == a.batch.at
	}
	if a.batch.downloads {
		return a.route.page == pageDownloads
	}
	return a.batchActive(a.batch.playlist)
}

// startSongsBatch chooses among the songs the page lists, as a playlist's
// batch does: an album's, an artist's, the daily songs, those found, those
// played lately.
func (a *app) startSongsBatch() {
	a.batch = batchSelection{on: true, songs: true, at: a.route, selected: map[music.TrackKey]bool{}}
	a.redraw()
}

// songsBatchActive reports whether the page's songs are being chosen.
func (a *app) songsBatchActive() bool {
	return a.batch.on && a.batch.songs && a.route == a.batch.at
}

func (a *app) batchEntry() {
	when(func() bool { return !a.songsBatchActive() }, func() {
		softPill(iconCheck, "批量操作", pal.text).OnClick(a.startSongsBatch)
	})
}

// chosenOf returns those of tracks chosen.
func (a *app) chosenOf(tracks []music.Track) []music.Track {
	var out []music.Track
	for _, tr := range tracks {
		if a.batch.selected[tr.Key()] {
			out = append(out, tr)
		}
	}
	return out
}

func (a *app) toggleBatch(id music.TrackKey) {
	if !a.batch.on {
		return
	}
	if a.batch.selected[id] {
		delete(a.batch.selected, id)
	} else {
		a.batch.selected[id] = true
	}
	a.batch.anchor = id
	a.redraw()
}

// clickBatch is a click on the at-th of tracks while they are chosen: with
// Shift, every song from the anchor to it takes the anchor's state, chosen
// or not; otherwise the song alone turns, and becomes the anchor.
func (a *app) clickBatch(tracks []music.Track, at int, mods ui.Modifiers) {
	if !a.batch.on || at < 0 || at >= len(tracks) {
		return
	}
	from := -1
	if mods&ui.Shift != 0 && a.batch.anchor != (music.TrackKey{}) {
		for i := range tracks {
			if tracks[i].Key() == a.batch.anchor {
				from = i
				break
			}
		}
	}
	if from < 0 {
		a.toggleBatch(tracks[at].Key())
		return
	}
	lo, hi := min(from, at), max(from, at)
	choose := a.batch.selected[a.batch.anchor]
	for i := lo; i <= hi; i++ {
		if choose {
			a.batch.selected[tracks[i].Key()] = true
		} else {
			delete(a.batch.selected, tracks[i].Key())
		}
	}
	a.redraw()
}

// Count without copying the selected songs each frame. What a source does
// with songs must never silently leave out a part of the selection: foreign
// says some are not the account's source's, which has the hearts and the
// playlists, and undownloadable that some can't be downloaded.
func (a *app) batchStats(tracks []music.Track) (count int, foreign, undownloadable bool) {
	may := map[string]bool{music.Local: true}
	for i := range tracks {
		tr := &tracks[i]
		if a.batch.selected[tr.Key()] {
			count++
			if tr.Source != accountSource() && tr.Source != music.Local {
				foreign = true
			}
			ok, asked := may[tr.Source]
			if !asked {
				ok = sourceExtensions(tr.Ref()).Download != nil
				may[tr.Source] = ok
			}
			if !ok && !a.downloadedSong(tr) {
				undownloadable = true
			}
		}
	}
	return count, foreign, undownloadable
}

func (a *app) batchCount(pl *music.Playlist) int {
	n, _, _ := a.batchStats(pl.Tracks)
	return n
}

func (a *app) batchAll(pl *music.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int {
	n, _, _ := a.batchStats(a.downloadTracks())
	return n
}

func (a *app) downloadBatchAll() bool {
	return len(a.dl.items) > 0 && a.downloadBatchCount() == len(a.dl.items)
}

func (a *app) downloadBatchSelectAll() {
	if a.downloadBatchAll() {
		a.batch.selected = map[music.TrackKey]bool{}
	} else {
		tracks := a.downloadTracks()
		a.batch.selected = make(map[music.TrackKey]bool, len(tracks))
		for _, tr := range tracks {
			a.batch.selected[tr.Key()] = true
		}
	}
	a.redraw()
}

func (a *app) downloadBatchItems() []download.Item {
	var out []download.Item
	for i, tr := range a.downloadTracks() {
		if a.batch.selected[tr.Key()] {
			out = append(out, a.dl.items[i])
		}
	}
	return out
}

// batchCheck is the mark of a song chosen in the playlist.
func (a *app) batchCheck(selected func() bool) {
	selected = now(selected)
	// Round, as every check of the app is.
	ui.Box().Style(square(18), s.Radius(999), s.Shrink(0), centered, s.BorderWidth(1.5), s.BorderColor(pal.faint),
		s.When(selected, s.Background(pal.accent), s.BorderColor(pal.accent))).Children(func() {
		ui.Show(selected, func() { ui.Icon(iconCheck).Style(square(12), s.TextColor(pal.onAccent)) })
	})
}

// batchBar is the row over the player bar while a playlist is being chosen:
// how many are chosen, Select All, the three actions, and Cancel.
func (a *app) batchBar() {
	const (
		none = iota
		downloads
		songs
		order
		list
	)
	ui.Box().PassThrough(true).Style(fills, ui.LiveOpacity(now(a.npFore))).Children(func() {
		type shown struct {
			kind int
			ref  music.Ref
		}
		by(func() shown {
			pl := a.playlists[a.route.ref]
			switch {
			case !a.batch.on:
			case a.batch.downloads:
				if a.route.page == pageDownloads {
					return shown{kind: downloads}
				}
			case a.songsBatchActive():
				return shown{kind: songs}
			case a.route.page != pagePlaylist || pl == nil:
			case a.batch.order:
				return shown{order, a.route.ref}
			default:
				return shown{list, a.route.ref}
			}
			return shown{}
		}, func(k shown) {
			held := a.playlists[k.ref]
			pl := func() *music.Playlist {
				if got := a.playlists[k.ref]; got != nil {
					held = got
				}
				return held
			}
			switch k.kind {
			case downloads:
				a.downloadBatchBar()
			case songs:
				a.songsBar(func() []music.Track { return a.shownTracks }, false)
			case order:
				a.orderBar(pl)
			case list:
				a.songsBar(func() []music.Track { return pl().Tracks }, held.Fixed)
			}
		})
	})
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(tracks func() []music.Track, liked bool) {
	win := ui.Current().Size()
	chosen := now(func() int { n, _, _ := a.batchStats(tracks()); return n })
	foreign := now(func() bool { _, f, _ := a.batchStats(tracks()); return f })
	loadable := now(func() bool { _, _, no := a.batchStats(tracks()); return !no })
	all := now(func() bool { n, _, _ := a.batchStats(tracks()); return len(tracks()) > 0 && n == len(tracks()) })
	canRemove := now(func() bool {
		pid := a.openPlaylist()
		return !foreign() && a.batchActive(pid) && a.profile != nil && a.editable(pid) != nil && accountCan("removeFromPlaylist")
	})
	page := now(func() float32 { w := win.Get().Width; return w - a.sideWidth(w) })
	compact, narrow := func() bool { return canRemove() && page() < 960 }, func() bool { return canRemove() && page() < 740 }
	gap := func() float32 {
		if narrow() {
			return 4
		}
		return 8
	}
	a.floatBar().Style(s.Gap(gap)).Children(func() {
		ui.Icon(iconCheck).Style(square(15), s.TextColor(pal.accent))
		ui.Text(func() string { return fmt.Sprintf("已选 %d 首", chosen()) }).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(0))
		pill := func(icon *ui.SVG, label string, bg, fg s.Color, short func() bool, do func(b ui.Element)) {
			ui.DynamicOn(short, func(short bool) {
				var b ui.Element
				if short {
					b = pillIcon(icon, label, bg, fg)
				} else {
					b = pillButton(icon, label, bg, fg)
				}
				b.Disabled(func() bool { return chosen() == 0 }).Style(s.Disabled(s.Opacity(0.5)))
				b.OnClick(func() { do(b) })
			})
		}
		pillButton(nil, func() string {
			if all() {
				return "取消全选"
			}
			return "全选"
		}, pal.solid, pal.text).OnClick(func() {
			was := ui.Untrack(all)
			a.batch.selected = map[music.TrackKey]bool{}
			if !was {
				for _, tr := range tracks() {
					a.batch.selected[tr.Key()] = true
				}
			}
		})
		ui.Spacer()
		chosenOf := func() []music.Track { return a.chosenOf(tracks()) }
		take := func() []music.Track {
			got := chosenOf()
			a.batch = batchSelection{}
			return got
		}
		never := just(false)
		ours := func() bool { return !foreign() }
		ui.Show(loadable, func() {
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			pill(iconDownload, "下载", pal.accent, pal.onAccent, narrow, func(ui.Element) { a.confirmBatchDownload(chosenOf()) })
		})
		ui.Show(ours, func() {
			// 喜欢, as the heart says everywhere else: 收藏 is for playlists
			// and albums.
			if liked {
				pill(iconHeartFill, "取消喜欢", pal.solid, pal.text, narrow, func(ui.Element) { a.unlikeAll(take()) })
			} else {
				pill(iconHeart, "喜欢", pal.solid, pal.text, narrow, func(ui.Element) { a.likeAll(take()) })
			}
		})
		pill(iconNext, "下一首播放", pal.solid, pal.text, compact, func(ui.Element) { a.playNext(take()) })
		pill(iconQueue, "加入队列", pal.solid, pal.text, compact, func(ui.Element) { a.addAllToQueue(take()) })
		when(func() bool { return ours() && accountCan("addToPlaylist") }, func() {
			// The choice stays until a playlist is picked: the menu may
			// be closed without one.
			pill(iconPlus, "加入歌单", pal.solid, pal.text, compact, func(b ui.Element) { a.addAllMenu(b, false, chosenOf()) })
		})
		// Songs leave the drive or the listener's playlist after a dialog,
		// the choice staying until they do.
		when(func() bool { return ours() && a.route.page == pageCloud }, func() {
			pill(iconTrash, "删除", pal.solid, dangerColor, never, func(ui.Element) { a.confirmCloudDelete(chosenOf()) })
		})
		ui.Show(canRemove, func() {
			pill(iconTrash, "移除", pal.solid, dangerColor, never, func(b ui.Element) {
				var songs []music.Track
				for _, tr := range chosenOf() {
					if !tr.IsEpisode() {
						songs = append(songs, tr)
					}
				}
				a.growFrom("playlist-delete", b, 999)
				a.deleting = deleteDialog{open: true, id: a.openPlaylist(), songs: songs, gen: a.accountGen}
			})
		})
		pillButton(nil, "取消", pal.solid, pal.text).OnClick(a.cancelBatch)
	})
}

// floatBar is a bar floating over the player bar, as wide as it and of its
// glass, its corners as round: the batch actions' while songs are chosen.
func (a *app) floatBar() ui.Element {
	const h = 52
	bar := ui.Row().Style(s.Position(s.Absolute), s.Left(glassBarSide), s.Right(glassBarSide), s.Bottom(playerBarHeight+10),
		s.Height(h), s.Gap(8), s.Align(s.Center))
	if !a.settings.playerGlass() {
		return a.pane(bar, h/2, false).Style(s.PaddingX(14))
	}
	// The player bar's own glass, shadow and insets: its edges, its first
	// and its last control line up with the bar's under it.
	return covers(bar).Style(s.Padding(0, 20, 0, glassBarInset+6), s.Radius(h/2), s.Shadow(s.BoxShadow{Y: 6, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.3)})).
		MaterialFunc(now(func() ui.Material { return a.barMaterial(a.pal.dark) }))
}

// downloadBatchBar is the row over the player bar while downloaded songs
// are chosen for deletion.
func (a *app) downloadBatchBar() {
	count := now(a.downloadBatchCount)
	a.floatBar().Children(func() {
		ui.Icon(iconCheck).Style(square(15), s.TextColor(pal.accent))
		ui.Text(func() string { return fmt.Sprintf("已选 %d 首", count()) }).Style(s.FontSize(12.5), s.FontWeight(600))
		pillButton(nil, now(func() string {
			if a.downloadBatchAll() {
				return "取消全选"
			}
			return "全选"
		}), pal.solid, pal.text).OnClick(a.downloadBatchSelectAll)
		ui.Spacer()
		pillButton(iconTrash, "删除选中", pal.accent, pal.onAccent).Disabled(func() bool { return count() == 0 }).Style(s.Disabled(s.Opacity(0.5))).
			OnClick(a.confirmDeleteSelectedDownloads)
		pillButton(nil, "取消", pal.solid, pal.text).OnClick(a.cancelBatch)
	})
}
