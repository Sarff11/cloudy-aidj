package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with their source; tests replace them.
var (
	createPlaylist     = createAccountPlaylist
	renamePlaylist     = renameSourcePlaylist
	addToPlaylist      = addSourceTracks
	removeFromPlaylist = removeSourceTracks
	deletePlaylist     = deleteSourcePlaylist
	savePlaylist       = saveSourcePlaylist
)

// nameDialog asks for a playlist's name: a new one's, or one's new name. The
// sidebar asks in a row of its own (side_naming.go); what is far from there,
// as a song's menu, asks in a window.
type nameDialog struct {
	open   bool // the window asks for it
	inSide bool // the sidebar does, where the playlist is or will be
	n      int  // which asking it is, for what the source answers later
	name   string
	rename music.Ref     // the playlist renamed, or none to make one
	add    *music.Track  // the song to add to the playlist made, if any
	addAll []music.Track // or the songs, as the queue's 全部加入歌单
	busy   bool          // the source is making the playlist
	made   bool          // it made it: its row takes the place of the one asking
	failed string        // the name it did not make it by
	// The page open as the source was asked, and whether Now Playing was over
	// it: the playlist made opens unless the listener has gone elsewhere.
	from   route
	fromNP bool
}

// ask asks anew, for what d says.
func (a *app) ask(d nameDialog) {
	d.n = a.naming.n + 1
	a.naming = d
}

// shut stops asking; what the source is making goes on.
func (d *nameDialog) shut() { d.open, d.inSide = false, false }

// empty reports whether no name is written.
func (d *nameDialog) empty() bool { return strings.TrimSpace(d.name) == "" }

// err says that the source did not make the playlist, until its name is
// written anew.
func (d *nameDialog) err() string {
	if d.failed == "" || d.failed != d.name {
		return ""
	}
	return "没建成，请再试一次"
}

// songs says what goes into the playlist once made, "" for nothing.
func (d *nameDialog) songs() string {
	switch n := len(addableSongs(accountRef(""), d.addAll)) + len(addableFiles(d.addAll)); {
	case d.add != nil:
		return "会加入《" + d.add.Name + "》"
	case n > 0:
		return fmt.Sprintf("会加入 %d 首歌", n)
	}
	return ""
}

// deleteDialog asks whether to delete a playlist or remove songs from it.
type deleteDialog struct {
	open  bool
	id    music.Ref
	name  string
	songs []music.Track
	gen   int
	busy  bool
}

// myID is the listener's ID at their account's source; "" signed out.
func (a *app) myID() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.ID
}

// editable returns the listener's playlist ref if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(ref music.Ref) *music.Playlist {
	for i := range a.mine {
		if pl := &a.mine[i]; listRef(pl) == ref && !pl.Fixed {
			return pl
		}
	}
	return nil
}

// isSaved reports whether the listener saved playlist pl, at ref, as its
// page or the sidebar says.
func (a *app) isSaved(ref music.Ref, pl *music.Playlist) bool {
	return pl.Saved || slices.ContainsFunc(a.saved, func(p music.Playlist) bool { return listRef(&p) == ref })
}

// savable reports whether the listener may save playlist pl, at ref:
// anyone's of their account's source but their own. Signed out, saving
// asks them to sign in.
func (a *app) savable(ref music.Ref, pl *music.Playlist) bool {
	return ref.Source == accountRef("").Source && (a.profile == nil || pl.OwnerID != a.myID())
}

// toggleSaved saves playlist pl, at ref, for the listener, or unsaves it,
// at once in the app and then with its source, going back if the source
// refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleSaved(ref music.Ref, pl music.Playlist) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if a.savingPl[ref] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[music.Ref]bool{}
	}
	a.savingPl[ref] = true
	save := !a.isSaved(ref, &pl)
	at := a.setSaved(ref, pl, save, 0)
	uid := a.uid()
	go func() {
		err := savePlaylist(ref, save)
		a.post(func() {
			delete(a.savingPl, ref)
			switch {
			case a.profile == nil || a.uid() != uid:
				// Signed out or in as someone else meanwhile.
			case err != nil:
				a.setSaved(ref, pl, !save, max(at, 0))
				a.toast = "操作失败，请稍后再试"
			case save:
				a.say("save-playlist", "已收藏")
			default:
				a.say("save-playlist", "已取消收藏")
			}
		})
	}()
}

// setSaved marks playlist pl, at ref, saved or not, on its page and in the
// sidebar, where a saved one goes at index at, and returns where it was
// there, or -1.
func (a *app) setSaved(ref music.Ref, pl music.Playlist, save bool, at int) int {
	if loaded := a.playlists[ref]; loaded != nil {
		// Counted in among those who saved it, or out.
		if a.isSaved(ref, loaded) != save {
			if save {
				loaded.SavedCount++
			} else if loaded.SavedCount > 0 {
				loaded.SavedCount--
			}
		}
		loaded.Saved = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	saved := slices.Clone(a.saved)
	was := slices.IndexFunc(saved, func(p music.Playlist) bool { return listRef(&p) == ref })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Saved = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	a.saved = saved
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	fetch := fetchPersonalPlaylists
	go func() {
		made, saved, err := fetch(uid)
		a.post(func() {
			if err == nil && a.profile != nil && a.uid() == uid {
				a.mine, a.saved = made, saved
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist ref, which its
// source changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(ref music.Ref) {
	delete(a.playlists, ref)
	if a.route.page == pagePlaylist && a.route.ref == ref {
		a.loadPlaylist(ref, false)
	}
	if a.profile != nil {
		a.loadMine(a.uid())
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *music.Track) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.ask(nameDialog{open: true, add: tr})
}

// newPlaylistOf is newPlaylist for many songs: they are added to the
// playlist made.
func (a *app) newPlaylistOf(tracks []music.Track) {
	a.newPlaylist(nil)
	if a.naming.open {
		a.naming.addAll = tracks
	}
}

// startRename asks for a new name for the listener's playlist pl, in a
// window, or in its row of the sidebar.
func (a *app) startRename(pl *music.Playlist, inSide bool) {
	a.ask(nameDialog{open: !inSide, inSide: inSide, name: pl.Name, rename: listRef(pl)})
}

// submitName makes the playlist named, or renames one: at once in the app,
// as the source may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if !d.rename.IsZero() {
		ref := d.rename
		d.shut()
		pl := a.editable(ref)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(ref, name)
		go func() {
			err := renamePlaylist(ref, name)
			a.post(func() {
				if err != nil {
					a.setPlaylistName(ref, old)
					a.toast = "重命名失败，请稍后再试"
				}
			})
		}()
		return
	}
	d.busy, d.failed, d.from, d.fromNP = true, "", a.route, a.nowPlaying
	n, add, addAll := d.n, d.add, d.addAll
	gen := a.accountGen
	go func() {
		pl, err := createPlaylist(name)
		a.post(func() { a.playlistCreated(gen, n, pl, err, add, addAll) })
	}()
}

// playlistCreated shows a playlist just made, and adds the songs it was made
// for, unless another login took the place of the one that made it. n is the
// asking that made it: put away meanwhile, it leaves the page open alone.
func (a *app) playlistCreated(gen, n int, pl *music.Playlist, err error, add *music.Track, addAll []music.Track) {
	d, asked := &a.naming, false
	if d.n == n {
		asked, d.busy = d.open || d.inSide, false
	}
	if gen != a.accountGen {
		if asked {
			d.shut()
		}
		return
	}
	if err != nil {
		if !asked {
			a.toast = "创建歌单失败，请稍后再试"
			return
		}
		d.failed = d.name
		return
	}
	stays := asked && d.from == a.route && d.fromNP == a.nowPlaying
	if asked {
		d.made = true
		d.shut()
	}
	ref := listRef(pl)
	// The lists may have come anew since, with it.
	if a.editable(ref) == nil {
		// Under the liked songs, as NetEase lists the newest.
		a.mine = slices.Insert(a.mine, movableFrom(a.mine), *pl)
	}
	a.newestFirst(ref)
	pl.Tracks = nil
	a.playlists[ref] = pl
	if stays {
		a.open(route{page: pagePlaylist, ref: ref})
	} else {
		a.say("new-playlist", "已新建歌单“"+pl.Name+"”")
	}
	if add != nil {
		a.addTo(ref, add)
	}
	if len(addAll) > 0 {
		a.addAllTo(ref, addAll)
	}
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *music.Playlist) {
	a.deleting = deleteDialog{open: true, id: listRef(pl), name: pl.Name}
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with its source, which may
// refuse: it comes back then.
func (a *app) deleteChosen() {
	ref := a.deleting.id
	a.deleting.open = false
	i := slices.IndexFunc(a.mine, func(pl music.Playlist) bool { return listRef(&pl) == ref })
	if i < 0 || a.mine[i].Fixed {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.ref == ref }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	go func() {
		err := deletePlaylist(ref)
		a.post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				a.toast = "删除失败，请稍后再试"
				return
			}
			delete(a.playlists, ref)
			a.toast = "已删除歌单"
		})
	}()
}

func (a *app) setPlaylistName(ref music.Ref, name string) {
	if pl := a.editable(ref); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[ref]; pl != nil {
		pl.Name = name
	}
}

// addTo adds tr to the listener's playlist list; a toast says how it went.
func (a *app) addTo(list music.Ref, tr *music.Track) {
	song := *tr
	if ownFile(&song) {
		a.addFilesTo(list, nil, []music.Track{song})
		return
	}
	go func() {
		err := addToPlaylist(list, []music.Track{song})
		a.post(func() {
			switch {
			case errors.Is(err, music.ErrInPlaylist):
				a.toast = "歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = "已添加到歌单"
				a.playlistChanged(list)
			}
		})
	}()
}

// addableSongs are those of tracks playlist list can hold as they are, once
// each: songs of its source, not episodes or files of the computer.
func addableSongs(list music.Ref, tracks []music.Track) []music.Track {
	var songs []music.Track
	seen := map[music.Ref]bool{}
	for i := range tracks {
		t := &tracks[i]
		r := t.Ref()
		if t.Source == list.Source && t.ID != "" && !t.IsEpisode() && !seen[r] {
			seen[r] = true
			songs = append(songs, *t)
		}
	}
	return songs
}

// addableFiles are the files of the computer among tracks, once each.
func addableFiles(tracks []music.Track) []music.Track {
	var files []music.Track
	seen := map[string]bool{}
	for i := range tracks {
		t := &tracks[i]
		if key := uploadKey(t.LocalPath); ownFile(t) && !seen[key] {
			seen[key] = true
			files = append(files, *t)
		}
	}
	return files
}

// addAllTo adds tracks to the listener's playlist list at once; a toast
// says how it went.
func (a *app) addAllTo(list music.Ref, tracks []music.Track) {
	songs := addableSongs(list, tracks)
	if files := addableFiles(tracks); len(files) > 0 {
		a.addFilesTo(list, songs, files)
		return
	}
	if len(songs) == 0 {
		a.toast = "没有可以加入歌单的歌曲"
		return
	}
	go func() {
		err := addToPlaylist(list, songs)
		a.post(func() {
			switch {
			case errors.Is(err, music.ErrInPlaylist):
				a.toast = "这些歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = fmt.Sprintf("已添加 %d 首到歌单", len(songs))
				a.playlistChanged(list)
			}
		})
	}()
}

// menuPlaylist keys a row that names the listener's playlist of that ref.
type menuPlaylist music.Ref

// addAllMenu opens, under b, the listener's playlists tracks can all be
// added to, and 新建歌单; signed out, it asks the listener to sign in.
func (a *app) addAllMenu(b ui.Element, onDark bool, tracks []music.Track) {
	if a.profile == nil {
		a.toast = "登录后才能添加到歌单"
		a.openLogin()
		return
	}
	tracks = slices.Clone(tracks)
	var to []menuAction
	for i := range a.mine {
		if pl := &a.mine[i]; !pl.Fixed {
			ref := listRef(pl)
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: a.playlistCover(ref, pl), key: menuPlaylist(ref), do: func() { a.addAllTo(ref, tracks) }})
		}
	}
	var groups [][]menuAction
	if accountCan("createPlaylist") {
		groups = append(groups, []menuAction{{label: "新建歌单", icon: iconPlus, do: func() { a.newPlaylistOf(tracks) }}})
	}
	if len(to) > 0 {
		groups = append(groups, to)
	}
	a.menuBelow(b, onDark, groups, nil)
}

// removeFrom takes tr out of the listener's playlist list, at once in the
// app and then with its source, which may refuse: the song comes back
// then.
func (a *app) removeFrom(list music.Ref, tr *music.Track) {
	gone, song := *tr, tr.Ref()
	pl := a.playlists[list]
	var before []music.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t music.Track) bool { return t.Ref() == song && !t.IsEpisode() })
	}
	go func() {
		err := removeFromPlaylist(list, []music.Track{gone})
		a.post(func() {
			if err != nil {
				if pl != nil && a.playlists[list] == pl {
					pl.Tracks = before
				}
				a.toast = "移除失败，请稍后再试"
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.uid())
			}
		})
	}()
}

// postPlaylistRemoval hands the result back to the view; headless tests
// take the callback themselves.
var postPlaylistRemoval = (*app).post

// removeChosen removes all the songs named in the dialog in one request.
func (a *app) removeChosen() {
	d := &a.deleting
	list, songs, gen := d.id, d.songs, d.gen
	d.busy = true
	remove, post := removeFromPlaylist, postPlaylistRemoval
	go func() {
		err := remove(list, songs)
		post(a, func() {
			if gen != a.accountGen {
				return
			}
			d.busy = false
			if err != nil {
				a.toast = "移除失败，请稍后再试"
				return
			}
			d.open = false
			if pl := a.playlists[list]; pl != nil {
				removed := make(map[music.Ref]bool, len(songs))
				for _, song := range songs {
					removed[song.Ref()] = true
				}
				// A new list: the player may be playing the old one.
				pl.Tracks = slices.DeleteFunc(slices.Clone(pl.Tracks), func(t music.Track) bool { return !t.IsEpisode() && removed[t.Ref()] })
			}
			if a.batchActive(list) {
				a.cancelBatch()
			}
			a.say("playlist-remove", fmt.Sprintf("已从歌单移除 %d 首", len(songs)))
			a.loadMine(a.uid())
		})
	}()
}

// listable reports whether tr can go into the listener's playlists, where
// the account's source takes songs into them: a song of its own, or a file
// of the computer (addFilesTo).
func listable(tr *music.Track) bool {
	ours := tr.Source == accountSource() && tr.ID != "" && !tr.IsEpisode()
	return (ours || ownFile(tr)) && accountCan("addToPlaylist")
}

// playlistActions are the actions of a song's menu that put it in the
// listener's playlists, or take it out of list, the one it is listed in,
// if set.
func (a *app) playlistActions(t *music.Track, list music.Ref) []menuAction {
	if a.profile == nil || !listable(t) {
		return nil
	}
	// The list can move under the menu; the song it names cannot.
	song := *t
	tr := &song
	var to []menuAction
	for i := range a.mine {
		if pl := &a.mine[i]; !pl.Fixed && listRef(pl) != list {
			ref := listRef(pl)
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: a.playlistCover(ref, pl), key: menuPlaylist(ref), do: func() { a.addTo(ref, tr) }})
		}
	}
	var sub [][]menuAction
	if accountCan("createPlaylist") {
		sub = append(sub, []menuAction{{label: "新建歌单", icon: iconPlus, do: func() { a.newPlaylist(tr) }}})
	}
	if len(to) > 0 {
		sub = append(sub, to)
	}
	var acts []menuAction
	if len(sub) > 0 {
		acts = append(acts, menuAction{label: "添加到歌单", icon: iconPlus, sub: sub})
	}
	if a.editable(list) != nil && accountCan("removeFromPlaylist") {
		acts = append(acts, menuAction{label: "从歌单中移除", icon: iconTrash, do: func() { a.removeFrom(list, tr) }})
	}
	return acts
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one, in a window: beside the field, the cover it has, or will
// take from the songs it is made for.
func (a *app) playlistNameDialog() {
	d := &a.naming
	a.dialog("playlist-name", 0.35, &d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(420), s.TextColor(ink.text))
		// Asked again on its way out, for something else, it says so.
		n := d.n
		asking := func() int {
			if d.open {
				n = d.n
			}
			return n
		}
		panel.Children(func() {
			by(asking, func(int) {
				title, action := "新建歌单", "创建"
				if !d.rename.IsZero() {
					title, action = "重命名歌单", "保存"
				}
				songs := d.songs()
				panel.Label(title)
				dialogHeader(ink, title, "", nil)
				ui.Row().Style(s.Padding(0, 28), s.Gap(18), s.Align(s.Center)).Children(func() {
					a.nameCover(d, ink)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						fieldPill(ink).Children(func() {
							a.nameField(d).Style(s.FontSize(15))
						})
						when(func() bool { return songs != "" || d.err() != "" }, func() {
							ui.Text(now(func() string { return cmp.Or(d.err(), songs) })).Style(s.FontSize(12.5), s.SingleLine(true), s.Padding(0, 0, 0, 17),
								s.TextColor(now(func() s.Color {
									if d.err() != "" {
										return dangerColor
									}
									return ink.muted
								})))
						})
					})
				})
				dialogFooter(func() {
					settingButton(ink, func() string {
						if d.busy {
							return "关闭" // it goes on being made
						}
						return "取消"
					}, nil, false, false).OnClick(func() { d.open = false })
					primaryButton(now(func() string {
						if d.busy {
							return "正在创建…"
						}
						return action
					}), nil).Style(s.Justify(s.Center), s.MinWidth(104), s.Disabled(s.Opacity(0.7)),
						s.When(d.empty, s.Disabled(s.Background(ink.hover), s.TextColor(ink.muted), s.Opacity(1)))).
						Disabled(now(func() bool { return d.busy || d.empty() })).OnClick(a.submitName)
				})
			})
		})
	})
}

// nameField is the field a playlist's name is written in, bare. A name there
// already is chosen whole, to be written over.
func (a *app) nameField(d *nameDialog) *ui.TextInputElement {
	in := ui.TextInputBase(a.typed(func() *string { return &d.name })).OnSubmit(a.submitName).Placeholder("歌单名称").
		ReadOnly(now(func() bool { return d.busy }))
	in.Label("歌单名称").AutoFocus().Style(s.Grow(1), s.MinWidth(0))
	if n := len([]rune(d.name)); n > 0 {
		in.SetTextSelection(0, n)
	}
	return in
}

// nameCover is the cover of the playlist d names: its own, that of the song
// it is made for, over others if there are more, or a note.
func (a *app) nameCover(d *nameDialog, ink paneInk) {
	url, many := "", false
	switch pl := a.editable(d.rename); {
	case pl != nil:
		url = a.playlistCover(d.rename, pl)
	case d.add != nil:
		url = d.add.Album.ImageURL
	default:
		// The first of them with a cover shows over the others.
		songs := append(addableSongs(accountRef(""), d.addAll), addableFiles(d.addAll)...)
		if i := slices.IndexFunc(songs, func(t music.Track) bool { return t.Album.ImageURL != "" }); i >= 0 {
			url, many = songs[i].Album.ImageURL, len(songs) > 1
		}
	}
	ui.Box().Style(square(84), s.Shrink(0)).Children(func() {
		if many {
			for _, x := range []float32{10, 5} {
				ui.Box().Style(s.Position(s.Absolute), s.Left(20), s.Right(-x), s.Top(x*1.4), s.Bottom(x*1.4), s.Radius(14), s.Background(ink.press))
			}
		}
		if url == "" {
			ui.Box().Style(fills, s.Radius(14), s.Background(ink.hover), centered).Children(func() {
				ui.Icon(iconNote).Style(square(30), s.TextColor(ink.faint))
			})
			return
		}
		a.cover(url, 400, 84, 14)
	})
}

// deletePlaylistDialog asks before a playlist or its songs are removed.
func (a *app) deletePlaylistDialog() {
	d := &a.deleting
	// The songs named belong to the account signed in as it opened.
	follow(func() bool { return len(d.songs) > 0 && d.gen != a.accountGen }, func(stale, _ bool) {
		if stale {
			d.open, d.busy = false, false
			a.redraw()
		}
	})
	// The dialog closes a copy: while the source is removing, dismissing
	// it does nothing.
	open := d.open
	follow(func() bool { return d.open }, func(is, _ bool) { open = is })
	follow(func() bool { return open }, func(is, was bool) {
		if is || !was || !d.open {
			return
		}
		if d.busy {
			open = true
		} else {
			d.open = false
		}
		a.redraw()
	})
	a.dialog("playlist-delete", 0.35, &open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		width := float32(400)
		removing := len(d.songs) > 0
		title, body, label := "删除歌单", "确定删除歌单“"+d.name+"”吗？删除后无法恢复。", "删除"
		if removing {
			width = 420
			title, body, label = "从歌单移除", fmt.Sprintf("确定从歌单移除选中的 %d 首吗？", len(d.songs)), "确认移除"
		}
		panel.Style(s.Width(width), s.TextColor(ink.text))
		shut := func() {
			if !d.busy {
				d.open = false
			}
		}
		panel.Children(func() {
			dialogHeader(ink, title, body, shut)
			dialogFooter(func() {
				by(func() bool { return d.busy }, func(busy bool) {
					settingButton(ink, "取消", nil, busy, false).OnClick(shut)
				})
				dangerButton(now(func() string {
					if d.busy {
						return "正在移除…"
					}
					return label
				}), iconTrash).Disabled(now(func() bool { return !d.open || d.busy })).OnClick(func() {
					if removing {
						a.removeChosen()
					} else {
						a.deleteChosen()
					}
				})
			})
		})
	})
}

// playlistMenu is what can be done with a playlist of the listener's; inSide
// says that the menu is that of its row in the sidebar.
func (a *app) playlistMenu(pl *music.Playlist, inSide bool) [][]menuAction {
	look := append([]menuAction{{label: "重命名", icon: iconRename, do: func() { a.startRename(pl, inSide) }}},
		a.ownCoverActions(ownPlaylistKey(listRef(pl)), "")...)
	return [][]menuAction{
		look,
		{a.shareAction(pl)},
		{{label: "删除歌单", icon: iconTrash, danger: true, do: func() { a.confirmDelete(pl) }}},
	}
}
