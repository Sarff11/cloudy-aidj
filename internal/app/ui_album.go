package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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

func (a *app) albumPage(c *ui.Context) {
	r := a.route
	d := a.albums[r.ref]
	if d == nil {
		return
	}
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.load(r) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.toolRows(c, d.album.Tracks, false, func(c *ui.Context) { a.albumHeader(c, d) })
}

func (a *app) albumHeader(c *ui.Context, d *albumData) {
	p, al := a.pal, &d.album.Album
	ref := a.route.ref
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		a.headCover(c, al.ImageURL)
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "专辑").FontSize(12).FontWeight(600).TextColor(p.accent)
				if al.Explicit {
					explicitBadge(c, p.muted, p.bg, 15)
				}
			})
			ui.Text(c, al.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(c).FontSize(13).TextColor(p.muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					a.link(c.Key(i), ar.Name, p.muted, p.text, route{page: pageArtist, ref: music.Ref{Source: ref.Source, ID: ar.ID}})
				}
				meta := fmt.Sprintf(" · %d 首", len(d.album.Tracks))
				if al.ReleasedAt > 0 {
					meta = " · " + time.UnixMilli(al.ReleasedAt).Format("2006-01-02") + meta
				}
				ui.Text(c, meta)
			})
			a.introLine(c, "专辑介绍", al.Description, music.Ref{})
			buttons, fit := a.headRow(c, a.pageWidth(c), a.pageWidth(c) < socialWide)
			buttons.Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
					a.playList(d.album.Tracks, false)
				}
				if ref.Source != music.NetEase {
					return
				}
				if a.savePill(c, a.albumSaved(ref), d.counts.Saved, fit).Clicked() {
					a.toggleAlbum(*al)
				}
				a.commentPill(c, d.counts.Comments, fit)
				a.sharePill(c, "专辑", al.Name, al.URL, d.counts.Shares, fit)
				if sourceExtensions(ref).Download == nil {
					return
				}
				// The whole album at once (#86). It says 已下载 once every
				// song it may download is on the disk, and still downloads
				// again one deleted by hand since.
				label, icon, color := "下载", iconDownload, p.text
				switch a.albumDownloadState(d.album.Tracks) {
				case albumDownloaded:
					label, icon, color = "已下载", iconCheck, p.muted
				case albumDownloading:
					label = "下载中"
				}
				if b := pillIcon(c.Key("download"), icon, label, p.hover.Over(p.bg), color); b.Clicked() {
					a.growFrom("download-confirm", b, 18)
					a.confirmAlbumDownload(d.album)
				}
			})
		})
	})
}

// albumGrid shows albums of source as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, source string, albums []music.Album) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			al := &albums[i]
			a.albumTile(c.Key(al.ID), music.Ref{Source: source, ID: al.ID}, al.Name, al.ImageURL, music.Track{Artists: al.Artists}.ArtistNames(), al.ReleasedAt, al.Explicit)
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out. It returns the card, for a menu of its own.
// al is of the account's source, as the listener's saved albums are.
func (a *app) albumCard(c *ui.Context, al *music.Album) ui.Element {
	return a.albumTile(c, accountRef(al.ID), al.Name, al.ImageURL, albumArtists(al), al.ReleasedAt, al.Explicit)
}

func (a *app) albumTile(c *ui.Context, ref music.Ref, name, image, artists string, released int64, explicit bool) ui.Element {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(name)
	hovered := card.Hovered()
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(14)
		artAt = art.Bounds()
		a.landBack(c, art, image)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(a.pressedLift(card, lift), motionPress)
		art.Children(func() { a.coverFill(c, image, 400, 14) })
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, artists)
		}
		if released > 0 {
			meta = append(meta, time.UnixMilli(released).Format("2006"))
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Margin(-6, 0, 0, 0).Children(func() {
			if explicit {
				explicitBadge(c, p.muted, p.bg, 12)
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
		})
	})
	if card.Clicked() {
		a.flyFrom(c, image, artAt, 14)
		a.open(route{page: pageAlbum, ref: ref})
	}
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
