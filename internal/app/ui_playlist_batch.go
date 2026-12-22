package app

import (
	"cmp"
	"fmt"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
		return append([][]menuAction{songs}, a.playlistMenu(mine)...)
	}
	return [][]menuAction{songs, {a.shareAction(pl)}}
}

// shareAction is the ways to share pl.
func (a *app) shareAction(pl *music.Playlist) menuAction {
	return menuAction{label: "分享", icon: iconLink, sub: [][]menuAction{a.linkActions("歌单", pl.Name, pl.URL)}}
}

// playlistDetailsHead is the playlist the details menu acts on.
func (a *app) playlistDetailsHead(ref music.Ref, pl *music.Playlist) func(c *ui.Context, ink paneInk) {
	return func(c *ui.Context, ink paneInk) {
		ui.Row(c).Height(58).Padding(0, 8, 0, 8).Gap(11).AlignItems(ui.Center).Children(func() {
			a.cover(c, a.playlistCover(ref, pl), 96, 40, 8).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, pl.Name).FontSize(13.5).FontWeight(600).SingleLine()
				meta := "歌单"
				if pl.Owner != "" {
					meta += " · " + pl.Owner
				}
				if n := max(pl.TrackCount, len(pl.Tracks)); n > 0 {
					meta += fmt.Sprintf(" · %d 首", n)
				}
				ui.Text(c, meta).FontSize(12).TextColor(ink.muted).SingleLine()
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
		edits[id] = a.newLikeEdit(tr)
		ids = append(ids, id)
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
	for _, id := range ids {
		a.applyLike(edits[id], like)
	}
	a.likeBatches++
	doing, done := "正在喜欢 %d 首…", "已喜欢 %d 首"
	if !like {
		doing, done = "正在取消喜欢 %d 首…", "已取消喜欢 %d 首"
	}
	a.toast = fmt.Sprintf(doing, len(ids))
	gen, ends := a.accountGen, a.loginEnds()
	go func() {
		failed, reason := 0, ""
		for i, id := range ids {
			// Another account's hearts are not to change.
			select {
			case <-ends:
				return
			default:
			}
			if err := likeSong(edits[id].track, like); err != nil {
				failed++
				reason = cmp.Or(refusal(err), reason)
				a.post(func() {
					if gen == a.accountGen {
						if a.likeEdits[id] == nil && a.liked[id] == like {
							a.applyLike(edits[id], !like)
						}
					}
				})
			} else {
				a.post(func() {
					if gen == a.accountGen {
						a.heartMade(id, like, time.Now())
					}
				})
			}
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
			a.likeBatches--
			if failed == 0 {
				a.toast = fmt.Sprintf(done, len(ids))
			} else if reason != "" {
				a.toast = fmt.Sprintf("操作完成，%d 首失败：%s", failed, reason)
			} else {
				a.toast = fmt.Sprintf("操作完成，%d 首失败", failed)
			}
		})
	}()
	a.redraw()
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func (a *app) addAllToQueue(tracks []music.Track) {
	var add []music.Track
	skipped := 0
	for _, tr := range tracks {
		if !tr.Unavailable && tr.LocalPath == "" && tr.EpisodeID == "" {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	added := a.pl.AddToQueue(add)
	switch {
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

// batchEntry is the button that starts choosing among the page's songs.
func (a *app) batchEntry(c *ui.Context) {
	if a.songsBatchActive() {
		return
	}
	p := a.pal
	if pillButton(c.Key("batch-start"), iconCheck, "批量操作", p.hover.Over(p.bg), p.text).Clicked() {
		a.startSongsBatch()
	}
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

// Count without copying the selected songs each frame. NetEase actions
// must never silently discard the part of a selection from another source.
func (a *app) batchStats(tracks []music.Track) (count int, foreign bool) {
	for i := range tracks {
		tr := &tracks[i]
		if a.batch.selected[tr.Key()] {
			count++
			if tr.Source != music.NetEase && tr.Source != music.Local {
				foreign = true
			}
		}
	}
	return count, foreign
}

func (a *app) batchCount(pl *music.Playlist) int {
	n, _ := a.batchStats(pl.Tracks)
	return n
}

func (a *app) batchAll(pl *music.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int {
	n, _ := a.batchStats(a.downloadTracks())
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
func (a *app) batchCheck(c *ui.Context, selected bool) {
	pal := a.pal
	// Round, as every check of the app is.
	box := ui.Box(c).Size(18, 18).Radius(999).Shrink(0).Center().Border(1.5, pal.faint)
	if selected {
		box.Background(pal.accent).Border(1.5, pal.accent).Children(func() {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(pal.onAccent)
		})
	}
}

// batchBar is the row over the player bar while a playlist is being chosen:
// how many are chosen, Select All, the three actions, and Cancel.
func (a *app) batchBar(c *ui.Context, foreground float32) {
	if !a.batch.on {
		return
	}
	if a.batch.downloads {
		if a.route.page == pageDownloads {
			a.downloadBatchBar(c, foreground)
		}
		return
	}
	if a.songsBatchActive() {
		a.songsBar(c, a.shownTracks, false, foreground)
		return
	}
	if a.route.page != pagePlaylist {
		return
	}
	pl := a.playlists[a.route.ref]
	if pl == nil {
		return
	}
	if a.batch.order {
		a.orderBar(c, pl, foreground)
		return
	}
	a.songsBar(c, pl.Tracks, pl.Fixed, foreground)
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(c *ui.Context, tracks []music.Track, liked bool, foreground float32) {
	pal := a.pal
	chosenN, foreign := a.batchStats(tracks)
	all := len(tracks) > 0 && chosenN == len(tracks)
	pid := a.openPlaylist()
	canRemove := !foreign && a.batchActive(pid) && a.profile != nil && a.editable(pid) != nil
	w, _ := c.Size()
	page := w - a.sideWidth(w)
	compact, narrow := canRemove && page < 960, canRemove && page < 740
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	if narrow {
		bar.Gap(4)
	}
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", chosenN).FontSize(12.5).FontWeight(600).TextColor(pal.text).SingleLine()
		pill := func(key string, icon *ui.SVG, label string, bg, fg ui.Color, compact bool) ui.Element {
			if compact {
				return pillIcon(c.Key(key), icon, label, bg, fg)
			}
			return pillButton(c.Key(key), icon, label, bg, fg)
		}
		label := "全选"
		if all {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			if all {
				a.batch.selected = map[music.TrackKey]bool{}
			} else {
				a.batch.selected = make(map[music.TrackKey]bool, len(tracks))
				for _, tr := range tracks {
					a.batch.selected[tr.Key()] = true
				}
			}
		}
		ui.Spacer(c)
		var download, like, toList ui.Element
		var buttons []ui.Element
		if !foreign {
			download = pill("batch-download", iconDownload, "下载", pal.accent, pal.onAccent, narrow)
			// 喜欢, as the heart says everywhere else: 收藏 is for playlists
			// and albums.
			likeLabel, likeIcon := "喜欢", iconHeart
			if liked {
				likeLabel, likeIcon = "取消喜欢", iconHeartFill
			}
			like = pill("batch-like", likeIcon, likeLabel, pal.hover.Over(pal.bg), pal.text, narrow)
			buttons = append(buttons, download, like)
		}
		next := pill("batch-next", iconNext, "下一首播放", pal.hover.Over(pal.bg), pal.text, compact)
		queue := pill("batch-queue", iconQueue, "加入队列", pal.hover.Over(pal.bg), pal.text, compact)
		buttons = append(buttons, next, queue)
		if !foreign {
			toList = pill("batch-playlist", iconPlus, "加入歌单", pal.hover.Over(pal.bg), pal.text, compact)
			buttons = append(buttons, toList)
		}
		// Songs leave the drive or the listener's playlist after a dialog.
		var cloudDel, remove ui.Element
		onCloud := !foreign && a.route.page == pageCloud
		if onCloud {
			cloudDel = pillButton(c.Key("batch-cloud-delete"), iconTrash, "删除", pal.hover.Over(pal.bg), dangerColor)
			buttons = append(buttons, cloudDel)
		}
		if canRemove {
			remove = pillButton(c.Key("batch-playlist-remove"), iconTrash, "移除", pal.hover.Over(pal.bg), dangerColor)
			buttons = append(buttons, remove)
		}
		if chosenN == 0 {
			for _, b := range buttons {
				b.Disabled(true).Opacity(0.5)
			}
		}
		take := func() []music.Track {
			chosen := a.chosenOf(tracks)
			a.batch = batchSelection{}
			return chosen
		}
		switch {
		case !foreign && download.Clicked():
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			a.confirmBatchDownload(a.chosenOf(tracks))
		case !foreign && like.Clicked():
			if liked {
				a.unlikeAll(take())
			} else {
				a.likeAll(take())
			}
		case next.Clicked():
			a.playNext(take())
		case queue.Clicked():
			a.addAllToQueue(take())
		case !foreign && toList.Clicked():
			// The choice stays until a playlist is picked: the menu may
			// be closed without one.
			a.addAllMenu(toList, false, a.chosenOf(tracks))
		case onCloud && cloudDel.Clicked():
			// The choice stays until the songs are deleted.
			a.confirmCloudDelete(a.chosenOf(tracks))
		case canRemove && remove.Clicked():
			songs := make([]music.Track, 0, chosenN)
			for _, tr := range a.chosenOf(tracks) {
				if !tr.IsEpisode() {
					songs = append(songs, tr)
				}
			}
			a.growFrom("playlist-delete", remove, 999)
			a.deleting = deleteDialog{open: true, id: pid, songs: songs, gen: a.accountGen}
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}

// floatBar is a bar floating over the player bar, as wide as it and of its
// glass, its corners as round: the batch actions' while songs are chosen.
func (a *app) floatBar(c *ui.Context) ui.Element {
	const h = 52
	bar := ui.Row(c).Absolute().Left(glassBarSide).Right(glassBarSide).Bottom(playerBarHeight + 10).
		Height(h).Gap(8).AlignItems(ui.Center)
	if !a.settings.playerGlass() {
		a.pane(bar, h/2, false)
		return bar.PaddingX(14)
	}
	// The player bar's own glass, shadow and insets: its edges, its first
	// and its last control line up with the bar's under it.
	p := a.pal
	return bar.Padding(0, 20, 0, glassBarInset+6).Radius(h/2).Shadow(0, 6, 24, -6, ui.RGBA(0, 0, 0, 0.3)).
		Material(a.barMaterial(p.dark))
}

// downloadBatchBar is the row over the player bar while downloaded songs
// are chosen for deletion.
func (a *app) downloadBatchBar(c *ui.Context, foreground float32) {
	pal := a.pal
	count := a.downloadBatchCount()
	bar := a.floatBar(c.Key("batch-bar")).Opacity(foreground)
	bar.Children(func() {
		ui.Icon(c, iconCheck).Size(15, 15).TextColor(pal.accent)
		ui.Textf(c, "已选 %d 首", count).FontSize(12.5).FontWeight(600).TextColor(pal.text)
		label := "全选"
		if a.downloadBatchAll() {
			label = "取消全选"
		}
		if pillButton(c.Key("batch-all"), nil, label, pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.downloadBatchSelectAll()
		}
		ui.Spacer(c)
		remove := pillButton(c.Key("download-batch-delete"), iconTrash, "删除选中", pal.accent, pal.onAccent)
		if count == 0 {
			remove.Disabled(true).Opacity(0.5)
		}
		if remove.Clicked() {
			a.confirmDeleteSelectedDownloads()
		}
		if pillButton(c.Key("batch-cancel"), nil, "取消", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.cancelBatch()
		}
	})
}
