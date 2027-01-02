package app

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

var playlistFilters = [...]struct {
	label, category string
	quality         bool
}{
	{"推荐", "", false},
	{"精品", "", true},
	{"华语", "华语", false},
	{"R&B", "R&B/Soul", false},
	{"轻音乐", "轻音乐", false},
	{"电子", "电子", false},
	{"学习", "学习", false},
	{"运动", "运动", false},
}

// These ask the account's source for playlists of a category and its
// best; tests replace them.
var (
	categoryPlaylists = func(category string, limit int) ([]music.Playlist, error) {
		return discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.Category(ctx, category, limit)
		})
	}
	qualityPlaylists = func(limit int) ([]music.Playlist, error) {
		return discoverPlaylists(func(ctx context.Context, d music.Discover) ([]music.Playlist, error) {
			return d.HighQuality(ctx, limit)
		})
	}
)

type playlistBrowseData struct {
	lists   []music.Playlist
	loading bool
	err     string
}

// playlistFilterMenu keeps all eight destinations on their own line.
func (a *app) playlistFilterMenu() {
	// Its bar runs under them.
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(34+barLane), s.Shrink(0), s.Margin(0, 0, 10, 0)).Children(func() {
		row := ui.Row().Style(s.Height(34), s.Gap(8), s.Align(s.Center), s.Shrink(0))
		move := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
		x, width := ui.NewAnimated(a.playlistPill.X, move), ui.NewAnimated(a.playlistPill.W, move)
		// Paint the flat selection tint under the labels.
		row.Draw(func(painter *ui.Painter, r ui.Rect) {
			w, height := width.Get(), a.playlistPill.H
			if w <= 0 || height <= 0 {
				return
			}
			tint := s.RGBA(255, 255, 255, 0.82)
			if a.pal.dark {
				tint = s.RGBA(255, 255, 255, 0.16)
			}
			pill := ui.Rect{X: r.X + x.Get(), Y: r.Y + (r.H-height)/2, W: w, H: height}
			painter.Shadow(pill, height/2, 0, 2, 6, -2, a.pal.cardShade)
			painter.Fill(pill, tint, height/2)
		})
		redrawn(row, func() {
			x.Get()
			width.Get()
		})
		var buttons [len(playlistFilters)]ui.Element
		row.Children(func() {
			for i, filter := range playlistFilters {
				selected := now(func() bool { return a.playlistFilter == i })
				button := ui.ButtonBase().Style(s.Height(34), s.PaddingX(15), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).
					Label("歌单分类：" + filter.label).Checked(selected)
				buttons[i] = button
				over := hovering(button)
				bg := inkTo(func() s.Color {
					if !selected() && over.Get() {
						return a.pal.hover
					}
					return s.Transparent
				}, motionHover)
				button.Style(s.Background(bg.Get))
				button.OnClick(func() { a.choosePlaylistFilter(i) })
				button.Children(func() {
					ui.Text(filter.label).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(now(func() s.Color {
						if selected() || over.Get() {
							return a.pal.text
						}
						return a.pal.muted
					})))
				})
			}
		})
		// The tint goes to where the one chosen was laid out.
		ui.AfterFrame(func() {
			i := a.playlistFilter
			if i < 0 || i >= len(buttons) {
				return
			}
			b, r := buttons[i].LayoutBounds(), row.LayoutBounds()
			at := ui.Rect{X: b.X - r.X, W: b.W, H: b.H}
			if at == a.playlistPill || b.W <= 0 {
				return
			}
			a.playlistPill = at
			if a.motion == motionFull {
				x.Set(at.X)
				width.Set(at.W)
			} else {
				x.Jump(at.X)
				width.Jump(at.W)
			}
			row.Repaint()
		})
	})
}

func (a *app) choosePlaylistFilter(filter int) {
	a.playlistFilter = filter
	a.loadPlaylistFilter(filter)
}

// loadPlaylistFilter caches each result separately, including an empty result or error.
func (a *app) loadPlaylistFilter(filter int) {
	if filter == 0 || a.filteredPlaylists[filter] != nil {
		return
	}
	data := &playlistBrowseData{loading: true}
	a.filteredPlaylists[filter] = data
	gen := a.accountGen
	pick := playlistFilters[filter]
	go func() {
		var lists []music.Playlist
		var err error
		if pick.quality {
			lists, err = qualityPlaylists(30)
		} else {
			lists, err = categoryPlaylists(pick.category, 30)
		}
		a.post(func() { a.playlistFilterAnswered(gen, filter, data, lists, err) })
	}()
}

func (a *app) playlistFilterAnswered(gen, filter int, data *playlistBrowseData, lists []music.Playlist, err error) {
	if gen != a.accountGen || a.filteredPlaylists[filter] != data {
		return
	}
	data.loading, data.lists = false, lists
	if err != nil {
		data.err = "歌单加载失败，请重试"
	}
}

// recommendedPlaylists changes only the grid below the category menu.
func (a *app) recommendedPlaylists() {
	ui.Row().Style(s.Margin(34, 0, 14, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text("推荐歌单").Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
		a.plazaToggleButton()
	})
	a.playlistFilterMenu()
	a.playlistPlazaSection()
	// The category shown is asked for, if it has not been.
	follow(func() bool { return a.playlistFilter != 0 && a.filteredPlaylists[a.playlistFilter] == nil }, func(unasked, _ bool) {
		if unasked {
			a.loadPlaylistFilter(a.playlistFilter)
			a.redraw()
		}
	})
	type shown struct {
		filter  int
		loading bool
		note    string
		lists   listID
	}
	lists := func() []music.Playlist {
		if a.playlistFilter == 0 {
			return a.featured
		}
		if data := a.filteredPlaylists[a.playlistFilter]; data != nil {
			return data.lists
		}
		return nil
	}
	by(func() shown {
		now := shown{filter: a.playlistFilter, lists: sliceID(lists())}
		if now.filter == 0 {
			now.loading = len(a.featured) == 0 && a.homeLoading
			return now
		}
		switch data := a.filteredPlaylists[now.filter]; {
		case data == nil || data.loading:
			now.loading = true
		case data.err != "":
			now.note = data.err
		case len(data.lists) == 0:
			now.note = "这个分类暂时没有歌单"
		}
		return now
	}, func(k shown) {
		switch {
		case k.loading:
			a.playlistCardsSkeleton(a.pageShimmer(), 2, 168, false)
		case k.note != "":
			ui.Row().Style(s.Gap(14), s.Padding(18, 0), s.Align(s.Center)).Children(func() {
				ui.Text(k.note).Style(s.FontSize(13), s.TextColor(pal.muted))
				a.retryButton("重新加载", func() {
					a.filteredPlaylists[k.filter] = nil
					a.loadPlaylistFilter(k.filter)
				})
			})
		default:
			grid(a.columns(168)).Style(s.GapX(20), s.GapY(28)).Children(func() {
				list := lists()
				for i := range list {
					a.playlistCard(&list[i])
				}
			})
		}
	})
}
