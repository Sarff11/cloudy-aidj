package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// albumDetail loads an album from its source; tests replace it.
var albumDetail = sourceAlbum

// albumData is what the app has of an album.
type albumData struct {
	album   *music.AlbumPage
	loading bool
	err     string
	// counts are how many saved it and the like; countsRev counts the
	// listener saving it or not since, for numbers from before to go.
	counts    music.Counts
	counting  bool
	countsRev int
}

func (a *app) loadAlbum(ref music.Ref) {
	d := a.albums[ref]
	if d == nil {
		d = &albumData{}
		a.albums[ref] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := albumDetail(ref)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
		})
	}()
}

func (a *app) albumPage() {
	r := a.route
	by(func() int {
		switch d := a.albums[r.ref]; {
		case d == nil:
			return 0
		case d.album != nil:
			return 3
		case d.loading:
			return 2
		}
		return 1
	}, func(kind int) {
		d := a.albums[r.ref]
		switch kind {
		case 1:
			a.centered(func() string { return d.err }, func() { a.load(r) })
		case 2:
			m := a.pageShimmer()
			a.trackSkeleton(m, false, func() { a.playlistHeaderSkeleton(m) })
		case 3:
			a.toolRows(func() []music.Track { return d.album.Tracks }, false, func() { a.albumHeader(d) })
		}
	})
}

func (a *app) albumHeader(d *albumData) {
	al := &d.album.Album
	ref := a.route.ref
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
		a.headCover(func() string { return al.ImageURL })
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("专辑").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
				if al.Explicit {
					explicitBadge(pal.muted, pal.bg, 15)
				}
			})
			ui.Text(al.Name).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			ui.RichText(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					a.link(ar.Name, pal.muted, pal.text, route{page: pageArtist, ref: music.Ref{Source: ref.Source, ID: ar.ID}})
				}
				meta := fmt.Sprintf(" · %d 首", len(d.album.Tracks))
				if al.ReleasedAt > 0 {
					meta = " · " + time.UnixMilli(al.ReleasedAt).Format("2006-01-02") + meta
				}
				ui.Text(meta)
			}).Style(s.FontSize(13), s.TextColor(pal.muted))
			a.introLine("专辑介绍", func() string { return al.Description }, music.Ref{})
			w := now(a.pageWidth)
			buttons, fit := a.headRow(func() bool { return w() < socialWide })
			buttons.Children(func() {
				pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playList(d.album.Tracks, false) })
				when(func() bool { return ref.Source == accountSource() && accountCan("saveAlbum") }, func() {
					a.savePill(func() bool { return a.albumSaved(ref) }, func() int { return d.counts.Saved }, fit).OnClick(func() { a.toggleAlbum(*al) })
				})
				a.commentPill(func() int { return d.counts.Comments }, fit)
				a.sharePill("专辑", func() (string, string) { return al.Name, al.URL }, func() int { return d.counts.Shares }, fit)
				if sourceExtensions(ref).Download == nil {
					return
				}
				// The whole album at once (#86). It says 已下载 once every
				// song it may download is on the disk, and still downloads
				// again one deleted by hand since.
				by(func() int { return a.albumDownloadState(d.album.Tracks) }, func(state int) {
					label, icon, color := "下载", iconDownload, pal.text
					switch state {
					case albumDownloaded:
						label, icon, color = "已下载", iconCheck, pal.muted
					case albumDownloading:
						label = "下载中"
					}
					b := roundPill(bareBase(color), icon, label).Style(s.MarginLeft(fit.bareGap))
					b.OnClick(func() {
						a.growFrom("download-confirm", b, 18)
						a.confirmAlbumDownload(d.album)
					})
				})
			})
		})
	})
}

// albumGrid shows albums of source as cards, each opening its page.
func (a *app) albumGrid(source string, albums func() []music.Album) {
	grid(a.columns(156)).Style(s.GapX(20), s.GapY(28)).Children(func() {
		ui.For(now(albums), func(al music.Album) string { return al.ID }, func(al music.Album) {
			a.albumTile(music.Ref{Source: source, ID: al.ID}, al.Name, al.ImageURL, albumArtists(&al), al.ReleasedAt, al.Explicit)
		})
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out. It returns the card, for a menu of its own.
// al is of the account's source, as the listener's saved albums are.
func (a *app) albumCard(al *music.Album) ui.Element {
	return a.albumTile(accountRef(al.ID), al.Name, al.ImageURL, albumArtists(al), al.ReleasedAt, al.Explicit)
}

func (a *app) albumTile(ref music.Ref, name, image, artists string, released int64, explicit bool) ui.Element {
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch), s.Justify(s.Start)).FocusRing(false).Label(name)
	hovered := a.hoverOr(card)
	var art ui.Element
	card.Children(func() {
		// Not cardArt: an album's cover lifts less, and does not grow.
		pressed := pressing(card)
		art = ui.Box().Style(s.AspectRatio(1), s.Radius(14), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: pal.cardShade}),
			s.When(hovered, s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: pal.cardShade}), s.Y(-3)),
			ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: motionPress}))
		if a.motion == motionFull {
			art.Style(s.When(pressed.Get, s.Y(-1), s.Scale(0.97)))
		}
		art.Children(func() { a.coverFill(func() string { return image }, 400, 14) })
		a.landBack(art, image)
		ui.Text(name).Style(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, artists)
		}
		if released > 0 {
			meta = append(meta, time.UnixMilli(released).Format("2006"))
		}
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Margin(-6, 0, 0, 0)).Children(func() {
			if explicit {
				explicitBadge(pal.muted, pal.bg, 12)
			}
			ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		})
	})
	card.OnClick(func() {
		a.flyFrom(image, art.Bounds(), 14)
		a.open(route{page: pageAlbum, ref: ref})
	})
	return card
}

// How far an album's songs are downloaded, for its 下载 button.
const (
	albumNotDownloaded = iota
	albumDownloading   // the rest wait in the download queue
	albumDownloaded    // every song that may download is on the disk
)

// albumDownloadState says how far the album's songs are downloaded, by the
// index the player keeps (no disk read each frame).
func (a *app) albumDownloadState(tracks []music.Track) int {
	files, _ := a.dl.files.Load().(map[music.Ref]string)
	may, have, pending := 0, 0, 0
	for i := range tracks {
		tr := &tracks[i]
		if tr.IsEpisode() || tr.Unavailable {
			continue
		}
		may++
		switch {
		case files[tr.Ref()] != "":
			have++
		case a.downloadPending(tr.Ref()):
			pending++
		}
	}
	switch {
	case may == 0 || have+pending < may:
		return albumNotDownloaded
	case pending > 0:
		return albumDownloading
	}
	return albumDownloaded
}

// confirmAlbumDownload asks before queueing the album's songs not
// downloaded yet. The album's own cover and name go with songs the album's
// answer left without them, for their tags.
func (a *app) confirmAlbumDownload(page *music.AlbumPage) {
	al := page.Album
	tracks := slices.Clone(page.Tracks)
	for i := range tracks {
		if tracks[i].Album.ImageURL == "" {
			tracks[i].Album.ImageURL = al.ImageURL
		}
		if tracks[i].Album.Name == "" {
			tracks[i].Album.Name = al.Name
		}
		if tracks[i].Album.ID == "" {
			tracks[i].Album.ID = al.ID
		}
	}
	a.confirmDownload(tracks, al.Name)
}
