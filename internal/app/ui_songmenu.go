package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songActions lists what can be done with tr, in groups: playing it next
// (or, playing, once more), copying its title, its title with its artists,
// or the link to its page, opening its artists' or album's, and, signed in,
// adding it to a playlist or taking it out of pid, the playlist it is
// listed in, if set.
func (a *app) songActions(tr *music.Track, pid music.Ref) [][]menuAction {
	return a.songActionsNext(tr, pid, true)
}

// songActionsNext is songActions with 下一首播放 or without it: the player
// bar's menu has it under 音质 instead.
func (a *app) songActionsNext(t *music.Track, pid music.Ref, withNext bool) [][]menuAction {
	// The list can move under the menu; the song it names cannot.
	var next []menuAction
	if withNext {
		next = a.nextActions(*t)
	}
	if !legacy.Storable(*t) {
		return a.sourceSongActions(*t, next)
	}
	// A file put in the folder by hand is no NetEase song: only its file
	// can be acted on. A downloaded song is still one, with its file too.
	if t.Source == music.Local {
		groups := a.downloadedSongActions(t)
		if len(next) > 0 {
			groups = append([][]menuAction{next}, groups...)
		}
		return a.withCoverAction(groups, t)
	}
	song := *t
	if t.IsEpisode() {
		groups := a.programActions(t)
		if first := a.withComments(next, *t); len(first) > 0 {
			groups = append([][]menuAction{first}, groups...)
		}
		return a.withCoverAction(groups, t)
	}
	save := a.saveAction(song)
	if a.profile != nil && song.Source == accountSource() && accountExtensions().Together != nil {
		next = append([]menuAction{a.togetherAction(*t)}, next...)
	}
	groups := [][]menuAction{
		next,
		{
			{label: "复制歌名", icon: iconCopy, do: func() { copyText(t.Name) }},
			{label: "复制歌名和歌手", icon: iconCopy, do: func() { copyText(t.Name + " - " + t.ArtistNames()) }},
			{label: "复制链接", icon: iconLink, do: func() { copyText(song.URL) }},
		},
	}
	// 查看评论 beside the first (#245).
	groups[0] = a.withComments(groups[0], *t)
	if t.LocalPath != "" {
		groups = append(groups, fileActions(song))
	}
	files := []menuAction{save, {label: "下载歌词", icon: iconLyrics, do: func() { a.openLyricDownload(song) }}}
	files = append(files, a.ownLyricsActions(song)...)
	if t.Album.ImageURL != "" {
		files = append(files, a.coverAction(t))
	}
	groups = append(groups, files)
	// Its artists' and album's pages, those NetEase has.
	var pages []menuAction
	for _, ar := range t.Artists {
		if ar.ID != "" {
			ref := music.Ref{Source: t.Source, ID: ar.ID}
			pages = append(pages, menuAction{label: "查看歌手：" + ar.Name, title: ar.Name, note: "歌手", icon: iconUser,
				do: func() { a.openArtist(ref) }})
		}
	}
	if ref := albumRef(t); !ref.IsZero() {
		pages = append(pages, menuAction{label: "查看专辑：" + t.Album.Name, title: t.Album.Name, note: "专辑", icon: iconAlbum,
			do: func() { a.openPage(route{page: pageAlbum, ref: ref}) }})
	}
	if len(pages) > 0 {
		groups = append(groups, pages)
	}
	if lists := a.playlistActions(t, pid); len(lists) > 0 {
		groups = append(groups, lists)
	}
	if label, do := a.dislikeKind(t); do != nil {
		groups = append(groups, []menuAction{{label: label, icon: iconTrash, do: do}})
	}
	// On the drive's page, a song of the drive can leave it (#75).
	if a.route.page == pageCloud {
		if _, ok := a.cloud.drive.File(*t); ok {
			song := *t
			groups = append(groups, []menuAction{{label: "从云盘删除", icon: iconTrash, danger: true, do: func() {
				a.confirmCloudDelete([]music.Track{song})
			}}})
		}
	}
	return groups
}

// saveAction downloads song, or deletes the file it was downloaded to.
func (a *app) saveAction(song music.Track) menuAction {
	a.loadDownloads(false)
	if a.downloadedSong(&song) {
		return menuAction{label: "从本地删除", icon: iconTrash, danger: true, do: func() { a.confirmDeleteDownload(song) }}
	}
	return menuAction{label: "下载到本机", icon: iconDownload, do: func() {
		// It may be a file of the listener's own music, which NetEase knows.
		song.LocalPath = ""
		a.startDownload(song)
	}}
}

// fileActions are what can be done with the file of song.
func fileActions(song music.Track) []menuAction {
	return []menuAction{
		{label: "在文件夹中显示", icon: iconFolder, do: func() { mygo.Shell.ShowItemInFolder(song.LocalPath) }},
		{label: "复制文件路径", icon: iconCopy, do: func() { copyText(song.LocalPath) }},
	}
}

// downloadable reports whether tr's source lets it be downloaded, or it is
// already.
func (a *app) downloadable(tr *music.Track) bool {
	return !tr.IsEpisode() && tr.Source != music.Local && (sourceExtensions(tr.Ref()).Download != nil || a.downloadedSong(tr))
}

// sourceSongActions are what can be done with a song of a source other
// than NetEase's and the listener's files: playing it next, copying its
// title or link, downloading it where its source allows that, and opening
// its artists' and album's pages there.
func (a *app) sourceSongActions(song music.Track, next []menuAction) [][]menuAction {
	var groups [][]menuAction
	if len(next) > 0 {
		groups = append(groups, next)
	}
	copies := []menuAction{
		{label: "复制歌名", icon: iconCopy, do: func() { copyText(song.Name) }},
		{label: "复制歌名和歌手", icon: iconCopy, do: func() { copyText(song.Name + " - " + song.ArtistNames()) }},
	}
	if song.URL != "" {
		copies = append(copies, menuAction{label: "复制链接", icon: iconLink, do: func() { copyText(song.URL) }})
	}
	groups = append(groups, copies)
	if song.LocalPath != "" {
		groups = append(groups, fileActions(song))
	}
	if a.downloadable(&song) {
		groups = append(groups, []menuAction{a.saveAction(song)})
	}
	var pages []menuAction
	for _, ar := range song.Artists {
		if ar.ID != "" {
			ref := music.Ref{Source: song.Source, ID: ar.ID}
			pages = append(pages, menuAction{label: "查看歌手：" + ar.Name, title: ar.Name, note: "歌手", icon: iconUser,
				do: func() { a.openPage(route{page: pageArtist, ref: ref}) }})
		}
	}
	if ref := albumRef(&song); !ref.IsZero() {
		pages = append(pages, menuAction{label: "查看专辑：" + song.Album.Name, title: song.Album.Name, note: "专辑", icon: iconAlbum,
			do: func() { a.openPage(route{page: pageAlbum, ref: ref}) }})
	}
	if len(pages) > 0 {
		groups = append(groups, pages)
	}
	return groups
}

// nextActions is 下一首播放 for song, under 一起听 (the user, 2026-12-03),
// or, for the song playing, 再听一遍: it plays once more as it ends, and a
// second press takes that back. In a room, where both hear the same, it
// does not play again for one of them.
func (a *app) nextActions(song music.Track) []menuAction {
	cur := a.pl.Current()
	if cur == nil || cur.Key() != song.Key() || cur.LocalPath != song.LocalPath {
		return []menuAction{{label: "下一首播放", icon: iconNext, do: func() { a.playNext([]music.Track{song}) }}}
	}
	if a.together.in {
		return nil
	}
	on := a.pl.Again()
	return []menuAction{{label: "再听一遍", icon: iconRepeat1, checked: on, do: a.toggleAgain}}
}

// togetherAction is 一起听 in the menu of song: it opens the panel, to
// listen to song with a friend, or, in a room, to see it.
func (a *app) togetherAction(song music.Track) menuAction {
	act := menuAction{label: "一起听…", icon: iconTogether, do: func() { a.openTogether(&song) }}
	if t := &a.together; t.in {
		act.label, act.note = "一起听", "等对方加入"
		if t.room.Connected {
			act.note = a.togetherPartnerName()
		}
	}
	return act
}

// withCoverAction adds saving the cover, in a group of its own, to the
// menus that have no download row to put it beside.
func (a *app) withCoverAction(groups [][]menuAction, tr *music.Track) [][]menuAction {
	if tr.Album.ImageURL == "" {
		return groups
	}
	return append(groups, []menuAction{a.coverAction(tr)})
}

// playNext puts tracks right after the song playing, and says so.
func (a *app) playNext(tracks []music.Track) {
	n := a.pl.PlayNext(tracks)
	switch {
	case n == 0:
		a.toast = "已经是下一首了"
	case n == 1:
		a.toast = "下一首播放：" + tracks[0].Name
	default:
		a.toast = fmt.Sprintf("已安排 %d 首在下一首播放", n)
	}
	a.redraw()
}

// programActions lists what can be done with an episode: copying its title
// or the link to its page, or opening its podcast's.
func (a *app) programActions(tr *music.Track) [][]menuAction {
	return [][]menuAction{
		{
			{label: "复制节目名", icon: iconCopy, do: func() { copyText(tr.Name) }},
			{label: "复制链接", icon: iconLink, do: func() { copyText(tr.URL) }},
		},
		{{label: "查看播客", icon: iconPodcast, do: func() { a.openPage(route{page: pagePodcast, ref: music.Ref{Source: tr.Source, ID: tr.ShowID}}) }}},
	}
}

// songHead heads the menu of tr with what it is about.
func (a *app) songHead(tr *music.Track) func(ink paneInk) {
	return a.trackHead(tr.Name, tr.Album.ImageURL, tr.ArtistNames())
}

func (a *app) trackHead(name, cover, artists string) func(paneInk) {
	return func(ink paneInk) {
		ui.Row().Style(s.Height(58), s.Padding(0, 8, 0, 8), s.Gap(11), s.Align(s.Center)).Children(func() {
			a.cover(cover, 96, 40, 8).Style(s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
				ui.Text(artists).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
			})
		})
	}
}

// songMenu is three dots that open the menu of tr, over Now Playing. Its
// menu takes the theme, as the player bar's does: a dark glass in a light
// theme stood out (the user, 1.3.7-test.6).
func (a *app) songMenu(tr *music.Track, size float32, color s.Color) ui.Element {
	return a.songMenuOf(just(tr), false, size, just(color), "更多", nil)
}

// songMenuOf is songMenu of the song tr is, with the name its button is
// known by: the player bar calls it details. onDark makes its menu dark
// whatever the theme; both take the theme now. extra, if given, is what the
// menu has besides.
func (a *app) songMenuOf(tr func() *music.Track, onDark bool, size float32, color func() s.Color, label string, extra func() [][]menuAction) ui.Element {
	b := iconButton(iconMore, size, color, label)
	return b.OnClick(func() {
		tr := tr()
		// The details of what plays, which the sound effects shape too.
		fx := menuAction{label: "音效", icon: iconWave, note: a.effectsNote(), do: a.openEffects}
		// 下一首播放, or 再听一遍, under 音质 (the user, 2026-12-03).
		first := []menuAction{fx}
		if q := a.qualityAction(tr); len(q.sub[0]) > 1 {
			first = append(first, q)
		}
		groups := [][]menuAction{append(first, a.nextActions(*tr)...)}
		if extra != nil {
			groups = append(groups, extra()...)
		}
		a.menuBelow(b, onDark, append(groups, a.songActionsNext(tr, music.Ref{}, false)...), a.songHead(tr))
	})
}

// compactPlayerActions keeps the tools omitted from a narrow bar in its
// existing menu, including the playback mode and floating windows.
func (a *app) compactPlayerActions(tr *music.Track) []menuAction {
	var modes []menuAction
	for _, mode := range []player.PlayMode{player.ModeOrder, player.ModeLoop, player.ModeOne, player.ModeShuffle} {
		modes = append(modes, menuAction{label: mode.Name(), icon: modeIcon(mode), checked: a.pl.Mode() == mode, do: func() {
			a.pl.SetMode(mode)
			a.say("mode", mode.Name())
		}})
	}
	actions := []menuAction{
		{label: "播放模式", icon: modeIcon(a.pl.Mode()), note: a.pl.Mode().Name(), sub: [][]menuAction{modes}},
		{label: "桌面歌词", icon: iconSubtitles, checked: a.settings.DeskLyrics, do: a.toggleDeskLyrics},
		{label: "迷你窗口", icon: iconMiniWin, do: a.showMini},
	}
	// Signed in, the song actions already have the playlist submenu.
	if a.profile == nil && tr.Source == music.NetEase && !tr.IsEpisode() {
		actions = append(actions, menuAction{label: "添加到歌单", icon: iconListPlus, do: func() {
			a.toast = "登录后才能添加到歌单"
			a.openLogin()
		}})
	}
	return actions
}

// songContext opens the menu of tr, listed in pid if set, on a right click
// on el, what shows it.
func (a *app) songContext(el ui.Element, tr *music.Track, pid music.Ref) {
	a.contextMenu(el, false, func() [][]menuAction { return a.songActions(tr, pid) }, a.songHead(tr))
}

// qualityAction is 音质 in the menu of tr, what plays: the levels of its own
// source, the one chosen checked, each taking at once (#60). A song of the
// listener's cloud drive streams as uploaded whatever their membership, so
// nothing of it is locked or tagged (#253).
func (a *app) qualityAction(tr *music.Track) menuAction {
	source, cloud := "", false
	if tr != nil {
		source, cloud = tr.Source, tr.HasBadge(music.BadgeCloud)
	}
	now, note := a.qualityFor(source), ""
	var levels []menuAction
	for _, q := range levelsOf(source) {
		on := q.ID == now
		if on {
			note = qualityShort(q.Label)
		}
		act := menuAction{label: q.Label, checked: on, do: func() { a.setQuality(source, q.ID) }}
		if !cloud {
			act.needs, act.locked = q.Needs, a.levelLocked(source, q)
		}
		levels = append(levels, act)
	}
	return menuAction{label: "音质", icon: iconHeadset, note: note, sub: [][]menuAction{levels}}
}

// qualityShort is a level's label without what is in brackets: 极高 for
// 极高（320k）.
func qualityShort(label string) string {
	if i := strings.Index(label, "（"); i > 0 {
		return label[:i]
	}
	return label
}

// setQuality streams source's songs at level from now on, what plays too if
// it is one of them, again from where it is.
func (a *app) setQuality(source, level string) {
	if level == a.qualityFor(source) {
		return
	}
	if neteaseLevels(source) {
		a.settings.Quality = level
	} else {
		if a.settings.SourceQuality == nil {
			a.settings.SourceQuality = map[string]string{}
		}
		a.settings.SourceQuality[source] = level
	}
	a.changed()
	if t := a.pl.Current(); t != nil && (t.Source == source || neteaseLevels(t.Source) && neteaseLevels(source)) {
		a.pl.Requality()
	}
	for _, q := range levelsOf(source) {
		if q.ID != level {
			continue
		}
		if neteaseLevels(source) {
			a.toast = "已切换为" + qualityShort(q.Label) + "音质"
		} else {
			// A plugin's label may end in 音质 or 品质 itself.
			a.toast = "音质已切换为" + qualityShort(q.Label)
		}
	}
}
