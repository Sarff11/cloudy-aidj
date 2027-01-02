package app

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

var newSongAreas = []struct {
	label string
	area  int
}{
	{"全部", 0},
	{"华语", 7},
	{"欧美", 96},
	{"日本", 8},
	{"韩国", 16},
}

var newAlbumAreas = []struct {
	label string
	area  string
}{
	{"全部", "ALL"},
	{"华语", "ZH"},
	{"欧美", "EA"},
	{"日本", "JP"},
	{"韩国", "KR"},
}

const (
	newSongsLimit  = 20
	newAlbumsLimit = 20
	plazaPageLimit = 30
)

// Test hooks so unit tests run without a live plugin host.
var (
	fetchNewSongs = func(area, limit int) ([]music.Track, error) {
		ex := accountExtensions().Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		tracks, err := ex.NewSongs(ctx, area, limit)
		if err != nil {
			return nil, err
		}
		music.FromSource(accountSource(), tracks)
		return tracks, nil
	}
	fetchNewAlbums = func(area string, limit, offset int) (*music.NewAlbumsPage, error) {
		ex := accountExtensions().Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.NewAlbums(ctx, area, limit, offset)
	}
	fetchPlaylistTags = func() (*music.PlaylistTagCatalog, error) {
		ex := accountExtensions().Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.PlaylistTags(ctx)
	}
	fetchHighQualityByTag = func(tag string, limit int, before int64) (*music.HighQualityPage, error) {
		ex := accountExtensions().Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.HighQualityByTag(ctx, tag, limit, before)
	}
)

type newSongAreaData struct {
	tracks  []music.Track
	loaded  bool
	loading bool
	err     string
}

type newAlbumAreaData struct {
	albums []music.Album
	total  int
	page   paged
}

// newReleasesState stores 新歌速递 and 新碟上架 tab, area selection, and cached
// results. All fields stay on the UI main thread (no embedded mutexes).
type newReleasesState struct {
	tab        int // 0: 新歌速递, 1: 新碟上架
	songArea   int // index into newSongAreas
	albumArea  int // index into newAlbumAreas
	songs      map[int]*newSongAreaData
	albums     map[int]*newAlbumAreaData
	accountGen int
}

type plazaListData struct {
	lists    []music.Playlist
	page     paged
	lastTime int64
}

// playlistPlazaState stores 歌单广场 full category tags and 精品歌单 tag filters.
// All fields stay on the UI main thread (no embedded mutexes).
type playlistPlazaState struct {
	open        bool
	mode        int    // 0: 分类歌单, 1: 精品歌单
	activeTag   string // "" means 全部
	activeHQTag string // "" means 全部
	catalog     *music.PlaylistTagCatalog
	tagsLoaded  bool
	tagsLoading bool
	tagsErr     string
	byTag       map[string]*plazaListData
	hqByTag     map[string]*plazaListData
	accountGen  int
}

func (a *app) newReleasesAvailable() bool {
	return accountExtensions().Extras != nil
}

func (a *app) syncNewReleasesGen() {
	nr := &a.newReleases
	if nr.accountGen != a.accountGen {
		*nr = newReleasesState{
			tab:        nr.tab,
			songArea:   nr.songArea,
			albumArea:  nr.albumArea,
			accountGen: a.accountGen,
		}
	}
}

func (a *app) syncPlaylistPlazaGen() {
	pp := &a.playlistPlaza
	if pp.accountGen != a.accountGen {
		*pp = playlistPlazaState{
			open:       pp.open,
			mode:       pp.mode,
			accountGen: a.accountGen,
		}
	}
}

func (a *app) loadNewSongs(areaIdx int) {
	if areaIdx < 0 || areaIdx >= len(newSongAreas) || !a.newReleasesAvailable() {
		return
	}
	a.syncNewReleasesGen()
	nr := &a.newReleases
	if nr.songs == nil {
		nr.songs = map[int]*newSongAreaData{}
	}
	if d := nr.songs[areaIdx]; d != nil && (d.loading || d.loaded) {
		return
	}
	d := &newSongAreaData{loading: true}
	nr.songs[areaIdx] = d
	area := newSongAreas[areaIdx].area
	gen := a.accountGen
	go func() {
		tracks, err := fetchNewSongs(area, newSongsLimit)
		a.post(func() {
			if gen != a.accountGen || a.newReleases.songs[areaIdx] != d {
				return
			}
			d.loading = false
			if err != nil {
				d.err = "新歌加载失败，请重试"
				return
			}
			d.loaded = true
			d.tracks = tracks
		})
	}()
}

func (a *app) loadNewAlbums(areaIdx int, more bool) {
	if areaIdx < 0 || areaIdx >= len(newAlbumAreas) || !a.newReleasesAvailable() {
		return
	}
	a.syncNewReleasesGen()
	nr := &a.newReleases
	if nr.albums == nil {
		nr.albums = map[int]*newAlbumAreaData{}
	}
	d := nr.albums[areaIdx]
	if d == nil {
		d = &newAlbumAreaData{}
		nr.albums[areaIdx] = d
	}
	if d.page.loading || (more && d.page.loaded && !d.page.more) || (!more && d.page.loaded) {
		return
	}
	offset := 0
	if more {
		offset = len(d.albums)
	}
	d.page.loading, d.page.err = true, ""
	area := newAlbumAreas[areaIdx].area
	gen := a.accountGen
	go func() {
		page, err := fetchNewAlbums(area, newAlbumsLimit, offset)
		a.post(func() {
			if gen != a.accountGen || a.newReleases.albums[areaIdx] != d {
				return
			}
			d.page.loading = false
			if err != nil || page == nil {
				d.page.err = "新碟加载失败，请重试"
				return
			}
			if offset == 0 {
				d.albums = page.Albums
			} else {
				seen := make(map[string]bool, len(d.albums))
				for i := range d.albums {
					seen[d.albums[i].ID] = true
				}
				for _, al := range page.Albums {
					if !seen[al.ID] {
						seen[al.ID] = true
						d.albums = append(d.albums, al)
					}
				}
			}
			d.total = page.Total
			d.page.loaded = true
			d.page.more = page.More && len(page.Albums) > 0
		})
	}()
}

func (a *app) loadPlaylistTags() {
	if !a.newReleasesAvailable() {
		return
	}
	a.syncPlaylistPlazaGen()
	pp := &a.playlistPlaza
	if pp.tagsLoading || pp.tagsLoaded {
		return
	}
	pp.tagsLoading, pp.tagsErr = true, ""
	gen := a.accountGen
	go func() {
		cat, err := fetchPlaylistTags()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.playlistPlaza.tagsLoading = false
			if err != nil || cat == nil {
				a.playlistPlaza.tagsErr = "分类加载失败，请重试"
				return
			}
			a.playlistPlaza.tagsLoaded = true
			a.playlistPlaza.catalog = cat
		})
	}()
}

func (a *app) loadPlazaCategory(tag string) {
	a.syncPlaylistPlazaGen()
	pp := &a.playlistPlaza
	if pp.byTag == nil {
		pp.byTag = map[string]*plazaListData{}
	}
	key := tag
	if key == "" {
		key = "全部"
	}
	if d := pp.byTag[key]; d != nil && (d.page.loading || d.page.loaded) {
		return
	}
	d := &plazaListData{page: paged{loading: true}}
	pp.byTag[key] = d
	gen := a.accountGen
	go func() {
		lists, err := categoryPlaylists(key, plazaPageLimit)
		a.post(func() {
			if gen != a.accountGen || a.playlistPlaza.byTag[key] != d {
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "歌单加载失败，请重试"
				return
			}
			d.lists = lists
			d.page.loaded = true
			d.page.more = false
		})
	}()
}

func (a *app) loadPlazaHighQuality(tag string, more bool) {
	if !a.newReleasesAvailable() {
		return
	}
	a.syncPlaylistPlazaGen()
	pp := &a.playlistPlaza
	if pp.hqByTag == nil {
		pp.hqByTag = map[string]*plazaListData{}
	}
	key := tag
	if key == "" {
		key = "全部"
	}
	d := pp.hqByTag[key]
	if d == nil {
		d = &plazaListData{}
		pp.hqByTag[key] = d
	}
	if d.page.loading || (more && d.page.loaded && !d.page.more) || (!more && d.page.loaded) {
		return
	}
	var before int64
	if more {
		before = d.lastTime
	}
	d.page.loading, d.page.err = true, ""
	gen := a.accountGen
	go func() {
		page, err := fetchHighQualityByTag(key, plazaPageLimit, before)
		a.post(func() {
			if gen != a.accountGen || a.playlistPlaza.hqByTag[key] != d {
				return
			}
			d.page.loading = false
			if err != nil || page == nil {
				d.page.err = "精品歌单加载失败，请重试"
				return
			}
			if !more {
				d.lists = page.Playlists
			} else {
				seen := make(map[string]bool, len(d.lists))
				for i := range d.lists {
					seen[d.lists[i].ID] = true
				}
				for _, pl := range page.Playlists {
					if !seen[pl.ID] {
						seen[pl.ID] = true
						d.lists = append(d.lists, pl)
					}
				}
			}
			d.lastTime = page.LastTime
			d.page.loaded = true
			d.page.more = page.More && len(page.Playlists) > 0
		})
	}()
}

// filterChip renders a compact selectable pill chip for area and tag bars.
func (a *app) filterChip(label, ariaLabel string, selected func() bool, onClick func()) ui.Element {
	sel := now(selected)
	btn := ui.ButtonBase().FocusRing(false).Label(ariaLabel).Checked(sel).
		Style(s.Height(28), s.PaddingX(12), s.Radius(999), centered, s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if sel() {
					return pal.accent.Alpha(0.55)
				}
				return pal.hairline
			}),
			s.Background(func() s.Color {
				if sel() {
					return pal.accent.Alpha(0.14)
				}
				return pal.hover
			}),
			s.Hover(s.Background(pal.press)), turnColors, a.pressTo(0.96))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(func() s.Color {
			if sel() {
				return pal.text
			}
			return pal.muted
		}))
	})
	return btn
}

// newReleasesSection displays 新歌速递 and 新碟上架 when the active source
// provides Extras. When Extras is absent, it renders nothing cleanly.
func (a *app) newReleasesSection() {
	when(a.newReleasesAvailable, func() {
		a.syncNewReleasesGen()
		ui.Row().Style(s.Margin(34, 0, 14, 0), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Text("新歌新碟").Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
			a.segmented(func() int { return a.newReleases.tab }, func(i int) {
				a.newReleases.tab = i
				if i == 0 {
					a.loadNewSongs(a.newReleases.songArea)
				} else {
					a.loadNewAlbums(a.newReleases.albumArea, false)
				}
			}, "新歌速递", "新碟上架")
		})
		by(func() int { return a.newReleases.tab }, func(tab int) {
			if tab == 0 {
				a.newSongsSection()
			} else {
				a.newAlbumsSection()
			}
		})
	})
}

// newSongsSection renders area tabs (全部/0, 华语/7, 欧美/96, 日本/8, 韩国/16)
// and playable track rows for 新歌速递.
func (a *app) newSongsSection() {
	follow(func() int { return a.newReleases.songArea }, func(idx, _ int) {
		a.loadNewSongs(idx)
	})
	if a.newReleases.songs == nil || a.newReleases.songs[a.newReleases.songArea] == nil {
		a.loadNewSongs(a.newReleases.songArea)
	}
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
		for i, item := range newSongAreas {
			idx := i
			a.filterChip(item.label, "新歌地区："+item.label, func() bool { return a.newReleases.songArea == idx }, func() {
				a.newReleases.songArea = idx
				a.loadNewSongs(idx)
			})
		}
	})
	type shown struct {
		area    int
		loading bool
		err     string
		tracks  listID
	}
	current := func() *newSongAreaData {
		if a.newReleases.songs == nil {
			return nil
		}
		return a.newReleases.songs[a.newReleases.songArea]
	}
	by(func() shown {
		d := current()
		k := shown{area: a.newReleases.songArea}
		switch {
		case d == nil || d.loading:
			k.loading = true
		case d.err != "":
			k.err = d.err
		default:
			k.tracks = sliceID(d.tracks)
		}
		return k
	}, func(k shown) {
		switch {
		case k.loading:
			a.trackSkeleton(a.pageShimmer(), true, func() {})
		case k.err != "":
			ui.Row().Style(s.Gap(12), s.Padding(12, 0), s.Align(s.Center)).Children(func() {
				ui.Text(k.err).Style(s.FontSize(13), s.TextColor(pal.muted))
				a.retryButton("重新加载", func() {
					delete(a.newReleases.songs, k.area)
					a.loadNewSongs(k.area)
				})
			})
		default:
			d := current()
			if d == nil || len(d.tracks) == 0 {
				a.empty("暂无新歌速递")
				return
			}
			tracks := slices.Clone(d.tracks)
			cols := now(func() int {
				if a.pageWidth()-2*pagePad >= 900 {
					return 2
				}
				return 1
			})
			grid(cols).Style(s.GapX(16), s.GapY(6)).Children(func() {
				for i := range tracks {
					idx := i
					tr := tracks[idx]
					a.newSongRow(tracks, idx, tr)
				}
			})
		}
	})
}

func (a *app) newSongRow(queue []music.Track, idx int, tr music.Track) {
	row := ui.ButtonBase().FocusRing(false).Label("播放 "+tr.Name).
		Style(s.Height(56), s.PaddingX(10), s.Gap(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
			s.Background(func() s.Color {
				if a.isPlaying(&tr) {
					return pal.accent.Alpha(0.1)
				}
				return s.Transparent
			}),
			s.Hover(s.Background(pal.hover)), turnColors, a.pressTo(0.99))
	if tr.Unavailable && !a.canFallback(&tr) {
		row.Style(s.Opacity(0.45))
	} else if tr.Unavailable {
		row.Style(s.Opacity(0.78))
	}
	row.OnClick(func() {
		if !tr.Unavailable {
			a.playPicked(queue, idx)
			return
		}
		a.playGrey(queue, idx, func(now music.Track) {
			next := slices.Clone(queue)
			next[idx] = now
			a.playPicked(next, idx)
		})
	})
	row.Children(func() {
		ui.Text(fmt.Sprintf("%02d", idx+1)).Style(s.Width(22), s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(pal.faint))
		a.cover(tr.Album.ImageURL, 120, 40, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
			ui.Text(tr.ArtistNames()).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true))
		})
		if tr.Duration > 0 {
			ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.faint))
		}
		ui.Icon(iconPlay).Style(square(13), s.TextColor(pal.muted))
	})
}

// newAlbumsSection renders area tabs (ALL/ZH/EA/JP/KR) and an album grid for 新碟上架.
func (a *app) newAlbumsSection() {
	follow(func() int { return a.newReleases.albumArea }, func(idx, _ int) {
		a.loadNewAlbums(idx, false)
	})
	if a.newReleases.albums == nil || a.newReleases.albums[a.newReleases.albumArea] == nil {
		a.loadNewAlbums(a.newReleases.albumArea, false)
	}
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.Margin(0, 0, 14, 0)).Children(func() {
		for i, item := range newAlbumAreas {
			idx := i
			a.filterChip(item.label, "新碟地区："+item.label, func() bool { return a.newReleases.albumArea == idx }, func() {
				a.newReleases.albumArea = idx
				a.loadNewAlbums(idx, false)
			})
		}
	})
	type shown struct {
		area    int
		loading bool
		err     string
		more    bool
		albums  listID
	}
	current := func() *newAlbumAreaData {
		if a.newReleases.albums == nil {
			return nil
		}
		return a.newReleases.albums[a.newReleases.albumArea]
	}
	by(func() shown {
		d := current()
		k := shown{area: a.newReleases.albumArea}
		switch {
		case d == nil || (!d.page.loaded && d.page.loading):
			k.loading = true
		case d.page.err != "" && len(d.albums) == 0:
			k.err = d.page.err
		default:
			k.more = d.page.more
			k.albums = sliceID(d.albums)
		}
		return k
	}, func(k shown) {
		switch {
		case k.loading:
			a.playlistCardsSkeleton(a.pageShimmer(), 1, 156, false)
		case k.err != "":
			ui.Row().Style(s.Gap(12), s.Padding(12, 0), s.Align(s.Center)).Children(func() {
				ui.Text(k.err).Style(s.FontSize(13), s.TextColor(pal.muted))
				a.retryButton("重新加载", func() {
					delete(a.newReleases.albums, k.area)
					a.loadNewAlbums(k.area, false)
				})
			})
		default:
			d := current()
			if d == nil || len(d.albums) == 0 {
				a.empty("暂无新碟上架")
				return
			}
			a.albumGrid(accountSource(), func() []music.Album { return d.albums })
			when(func() bool { return k.more }, func() {
				ui.Row().Style(s.Margin(16, 0, 0, 0), centered).Children(func() {
					softPill(nil, func() string {
						if d.page.loading {
							return "正在加载…"
						}
						return "加载更多新碟"
					}, pal.text).OnClick(func() { a.loadNewAlbums(k.area, true) })
				})
			})
		}
	})
}

// plazaToggleButton toggles the full 歌单广场 category & 精品歌单 tag panel.
func (a *app) plazaToggleButton() {
	when(a.newReleasesAvailable, func() {
		by(func() bool { return a.playlistPlaza.open }, func(open bool) {
			label := "全部歌单分类"
			if open {
				label = "收起歌单广场"
			}
			a.filterChip(label, label, func() bool { return a.playlistPlaza.open }, func() {
				a.playlistPlaza.open = !a.playlistPlaza.open
				if a.playlistPlaza.open {
					a.loadPlaylistTags()
					if a.playlistPlaza.mode == 0 {
						a.loadPlazaCategory(a.playlistPlaza.activeTag)
					} else {
						a.loadPlazaHighQuality(a.playlistPlaza.activeHQTag, false)
					}
				}
			})
		})
	})
}

// playlistPlazaSection renders the full 歌单广场 category filter and 精品歌单
// tag filter using Extras.PlaylistTags, Extras.HighQualityByTag, and existing
// Discover.Category. Gracefully renders nothing when Extras is nil.
func (a *app) playlistPlazaSection() {
	when(func() bool { return a.newReleasesAvailable() && a.playlistPlaza.open }, func() {
		a.syncPlaylistPlazaGen()
		if !a.playlistPlaza.tagsLoaded && !a.playlistPlaza.tagsLoading && a.playlistPlaza.tagsErr == "" {
			a.loadPlaylistTags()
		}
		ui.Column().Style(s.Margin(14, 0, 18, 0), s.Padding(16), s.Radius(20), s.Gap(12), s.Background(pal.hover), s.BorderWidth(1), s.BorderColor(pal.hairline)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("歌单广场").Style(s.FontSize(15), s.FontWeight(700))
				a.segmented(func() int { return a.playlistPlaza.mode }, func(i int) {
					a.playlistPlaza.mode = i
					if i == 0 {
						a.loadPlazaCategory(a.playlistPlaza.activeTag)
					} else {
						a.loadPlazaHighQuality(a.playlistPlaza.activeHQTag, false)
					}
				}, "分类歌单", "精品歌单")
			})

			by(func() [3]bool {
				return [3]bool{a.playlistPlaza.tagsLoading, a.playlistPlaza.tagsErr != "", a.playlistPlaza.tagsLoaded}
			}, func(st [3]bool) {
				switch {
				case st[0]:
					ui.Text("正在加载分类…").Style(s.FontSize(12.5), s.TextColor(pal.muted))
				case st[1]:
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(a.playlistPlaza.tagsErr).Style(s.FontSize(12.5), s.TextColor(pal.muted))
						a.retryButton("重新加载", func() {
							a.playlistPlaza.tagsErr = ""
							a.loadPlaylistTags()
						})
					})
				case a.playlistPlaza.catalog != nil:
					a.plazaTagPanel()
				}
			})

			a.plazaGrid()
		})
	})
}

func (a *app) plazaTagPanel() {
	cat := a.playlistPlaza.catalog
	by(func() int { return a.playlistPlaza.mode }, func(mode int) {
		if mode == 1 {
			ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
				a.filterChip("全部", "精品标签：全部", func() bool { return a.playlistPlaza.activeHQTag == "" }, func() {
					a.playlistPlaza.activeHQTag = ""
					a.loadPlazaHighQuality("", false)
				})
				for _, tag := range cat.HighQualityTags {
					tg := tag
					a.filterChip(tg, "精品标签："+tg, func() bool { return a.playlistPlaza.activeHQTag == tg }, func() {
						a.playlistPlaza.activeHQTag = tg
						a.loadPlazaHighQuality(tg, false)
					})
				}
			})
			return
		}
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				a.filterChip("全部", "歌单分类：全部", func() bool { return a.playlistPlaza.activeTag == "" }, func() {
					a.playlistPlaza.activeTag = ""
					a.loadPlazaCategory("")
				})
			})
			for _, group := range cat.Categories {
				if len(group.Tags) == 0 {
					continue
				}
				g := group
				ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
					ui.Text(g.Name).Style(s.Width(44), s.Padding(4, 0, 0, 0), s.FontSize(12), s.FontWeight(600), s.TextColor(pal.muted), s.Shrink(0))
					ui.Row().Style(s.Wrap(true), s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
						for _, tag := range g.Tags {
							tg := tag
							a.filterChip(tg, "歌单分类："+tg, func() bool { return a.playlistPlaza.activeTag == tg }, func() {
								a.playlistPlaza.activeTag = tg
								a.loadPlazaCategory(tg)
							})
						}
					})
				})
			}
		})
	})
}

func (a *app) plazaGrid() {
	type shown struct {
		mode    int
		tag     string
		loading bool
		err     string
		more    bool
		lists   listID
	}
	current := func() (int, string, *plazaListData) {
		mode := a.playlistPlaza.mode
		if mode == 1 {
			key := a.playlistPlaza.activeHQTag
			if key == "" {
				key = "全部"
			}
			return mode, key, a.playlistPlaza.hqByTag[key]
		}
		key := a.playlistPlaza.activeTag
		if key == "" {
			key = "全部"
		}
		return mode, key, a.playlistPlaza.byTag[key]
	}
	by(func() shown {
		mode, key, d := current()
		k := shown{mode: mode, tag: key}
		switch {
		case d == nil || (!d.page.loaded && d.page.loading):
			k.loading = true
		case d.page.err != "" && len(d.lists) == 0:
			k.err = d.page.err
		default:
			k.more = d.page.more
			k.lists = sliceID(d.lists)
		}
		return k
	}, func(k shown) {
		switch {
		case k.loading:
			a.playlistCardsSkeleton(a.pageShimmer(), 1, 168, false)
		case k.err != "":
			ui.Row().Style(s.Gap(12), s.Padding(12, 0), s.Align(s.Center)).Children(func() {
				ui.Text(k.err).Style(s.FontSize(13), s.TextColor(pal.muted))
				a.retryButton("重新加载", func() {
					if k.mode == 1 {
						delete(a.playlistPlaza.hqByTag, k.tag)
						a.loadPlazaHighQuality(k.tag, false)
					} else {
						delete(a.playlistPlaza.byTag, k.tag)
						a.loadPlazaCategory(k.tag)
					}
				})
			})
		default:
			_, _, d := current()
			if d == nil || len(d.lists) == 0 {
				a.empty("这个标签暂时没有歌单")
				return
			}
			grid(a.columns(168)).Style(s.GapX(20), s.GapY(24)).Children(func() {
				for i := range d.lists {
					a.playlistCard(&d.lists[i])
				}
			})
			when(func() bool { return k.mode == 1 && k.more }, func() {
				ui.Row().Style(s.Margin(12, 0, 0, 0), centered).Children(func() {
					softPill(nil, func() string {
						if d.page.loading {
							return "正在加载…"
						}
						return "加载更多精品歌单"
					}, pal.text).OnClick(func() { a.loadPlazaHighQuality(k.tag, true) })
				})
			})
		}
	})
}
