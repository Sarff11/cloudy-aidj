package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The day's songs in the styles the listener picked, the official client's
// 风格推荐: a page of the home page's calendar under the daily card, opening a page of the
// songs, whose styles a dialog changes.

// styleState is the day's style songs, and the dialog that picks their
// styles.
type styleState struct {
	songs   music.StyleSongs
	loaded  bool
	loading bool
	err     string
	missed  bool // they did not come, and are asked for again (freshenHome)

	// The dialog: the categories of styles, the one shown, and the tags
	// picked, all of one category.
	open        bool
	cats        []music.StyleCategory
	catsLoading bool
	catsErr     string
	tab         string
	cat         string
	picked      []string
	saving      bool
	saveErr     string
}

// The account's source's, through variables so tests answer without it.
var (
	dailyStyleSongs = func() (music.StyleSongs, error) {
		d := accountExtensions().Discover
		if d == nil {
			return music.StyleSongs{}, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		songs, err := d.StyleDaily(ctx)
		if err != nil || songs == nil {
			return music.StyleSongs{}, err
		}
		music.FromSource(accountSource(), songs.Tracks)
		return *songs, nil
	}
	styleCategories = func() ([]music.StyleCategory, error) {
		d := accountExtensions().Discover
		if d == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return d.Styles(ctx)
	}
	saveStyleTags = func(category string, tags []string) error {
		d := accountExtensions().Discover
		if d == nil {
			return music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return d.SaveStyleTags(ctx, category, tags)
	}
)

// loadStyle loads the day's style songs for whoever is signed in.
func (a *app) loadStyle() {
	if a.profile == nil {
		a.style = styleState{}
		return
	}
	if a.style.loading {
		return
	}
	a.style.loading, a.style.err = true, ""
	gen := a.accountGen
	go func() {
		songs, err := dailyStyleSongs()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s := &a.style
			s.loading = false
			if s.missed = err != nil && !errors.Is(err, music.ErrUnsupported); s.missed {
				a.homeLater()
			}
			if err != nil {
				s.err = "风格推荐加载失败"
				return
			}
			songs.Tracks = withPrivileges(songs.Tracks, a.privKnown)
			s.songs, s.loaded = songs, true
		})
	}()
}

// styleNames names the styles picked, as "R&B · 欧美流行".
func styleNames(picked music.StyleCategory) string {
	names := make([]string, 0, len(picked.Tags))
	for _, t := range picked.Tags {
		names = append(names, t.Name)
	}
	return strings.Join(names, " · ")
}

// styleCover is the cover of the style songs: their first song's.
func styleCover(songs []music.Track) string {
	for _, tr := range songs {
		if tr.Album.ImageURL != "" {
			return tr.Album.ImageURL
		}
	}
	return ""
}

// styleCardShown reports whether the home page has the style songs' page.
func (a *app) styleCardShown() bool {
	return a.profile != nil && a.style.loaded && len(a.style.songs.Tracks) > 0
}

// recommendedGrid is the day's playlists picked for the listener, two rows
// of them.
func (a *app) recommendedGrid() {
	cols := a.columns(168)
	by(func() listID { return sliceID(a.recPlaylists) }, func(listID) {
		// 私人雷达 shows in the radars' section, under this one.
		recs := slices.DeleteFunc(slices.Clone(a.recPlaylists), func(pl music.Playlist) bool { return isRadar(pl.ID) })
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Margin(34, 0, 14, 0)).Children(func() {
			ui.Text("今日为你推荐").Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
			ui.Box().Style(s.Grow(1))
			// Two rows of them, and all NetEase picked unfolded: 20 a day,
			// the radars among them.
			when(func() bool { return len(recs) > cols()*2 }, func() {
				a.foldButton(func() bool { return a.recOpen }, func() int { return len(recs) }, func() { a.recOpen = !a.recOpen })
			})
		})
		foldGrid(a, func() bool { return a.recOpen }, just(recs), func() int { return cols() * 2 }, 28, func() ui.Element {
			return grid(cols).Style(s.GapX(20), s.GapY(28))
		}, func(pl music.Playlist) string { return pl.ID }, nil, func(pl music.Playlist) { a.playlistCard(&pl) })
	})
}

// The style page's measures, beside the daily card's.
const (
	styleFan      = 150 // its first cover, the others a little smaller
	styleFanWidth = 280 // the room they fan out in
)

// styleCard is the style songs' page of the home page's calendar, laid out
// as the daily card is, in the colors of their first cover: the styles, a
// button that plays the songs and one that changes the styles; on wide
// pages the first songs, each of which plays from there; at the right
// their first three covers, fanned, spreading under the pointer. The rest
// of it opens their page. Lying under another page (back), it keeps still
// and takes no pointer.
func (a *app) styleCard(back func() bool) {
	c := ui.Current()
	songs := func() []music.Track { return a.style.songs.Tracks }
	cover := func() string { return styleCover(songs()) }
	art := now(func() *artwork {
		if url := cover(); url != "" {
			return a.art.get(sizedImage(url, 600), true)
		}
		return nil
	})
	room := func(w float32) func() bool { return now(func() bool { return a.pageWidth()-2*pagePad >= w }) }
	showFan, showSongs := room(620), room(1040)
	card := ui.ButtonBase().Style(s.Height(dailyHeight), s.Radius(dailyRadius), s.TextColor(white)).FocusRing(false).Label("风格推荐")
	over := hovering(card)
	hovered := now(func() bool { return over.Get() && !back() })
	fanned := func() bool { return hovered() && !c.Preferences().ReduceMotion }
	a.deckGrip(card, deckStyle)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	shade := func(i int) *ui.AnimatedColor {
		return inkTo(func() s.Color {
			var three [3]s.Color
			three[0], three[1], three[2] = deckColors(art(), a.pageTone())
			return three[i]
		}, fade)
	}
	deep, rich, glow := shade(0), shade(1), shade(2)
	card.Style(s.Background(deep.Get))
	lift := easedOn(hovered, ui.Snappy)
	a.deckCardShadow(card, deckStyle, lift.Get)
	sweep := a.deckSweep(fanned)
	ours := now(func() bool { return a.queueIs(songs()) })
	playing := now(func() bool { return a.queueIs(songs()) && a.pl.Playing() })

	card.Draw(func(p *ui.Painter, r ui.Rect) {
		// The glow is behind the covers.
		cx := r.X + r.W - dailyPadX - 12 - deckSmallCover/2
		if showFan() {
			cx = r.X + r.W - dailyPadX - styleFanWidth/2
		}
		drawStyleBackdrop(p, r, backdrop(art()), deep.Get(), rich.Get(), glow.Get(), true, cx, r.Y+r.H/2, lift.Get(), sweep.Get())
	})
	redrawnAs(card, func() sheetLook {
		return sheetLook{backdrop(art()), [3]s.Color{deep.Get(), rich.Get(), glow.Get()}, b2f(showFan()), lift.Get(), sweep.Get()}
	})
	// Where the first cover is, while the covers are fanned here.
	var artAt func() ui.Rect
	card.OnClick(func() {
		if !a.deckClicked(true) {
			return
		}
		var from ui.Rect
		if artAt != nil && showFan() {
			from = artAt()
		}
		a.flyFrom(cover(), from, 14)
		a.open(route{page: pageStyle})
	})
	card.Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, dailyPadX), s.Gap(28), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				deckLabel(iconWand, now(func() string { return fmt.Sprintf("风格推荐 · 今日 %d 首", len(songs())) }))
				deckTitle(now(func() string {
					if title := styleNames(a.style.songs.Picked); title != "" {
						return title
					}
					return "按你选的风格挑选"
				}))
				ui.Text(now(func() string { return dailyArtists(songs()) })).Style(s.FontSize(13), s.TextColor(white.Alpha(0.8)), s.MaxLines(1))
				ui.Row().Style(s.Gap(10), s.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs, ours, playing)
					pillButton(iconWand, "换风格", white.Alpha(0.16), white).OnClick(a.openStylePicker)
				})
			})
			when(showSongs, func() { a.dailyPicks(songs, ours) })
			by(func() float32 {
				switch {
				case showFan():
					return styleFanWidth
				case a.pageWidth()-2*pagePad >= deckSmallMin:
					return deckSmallCover
				}
				return 0
			}, func(w float32) {
				switch w {
				case styleFanWidth:
					artAt = a.styleFanned(songs, fanned, func() { a.playList(songs(), false) })
				case deckSmallCover:
					a.deckCoverArt("small", cover, iconWand, fanned, deckSmallCover)
				}
			})
		})
	})
}

// styleFanned is the style songs' first three covers, the first in front,
// the next two behind it at either side; fanned, they spread and the first
// shows a button that plays. It returns what tells where the first is.
func (a *app) styleFanned(songs func() []music.Track, fanned func() bool, play func()) func() ui.Rect {
	spread := easedOn(fanned, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}})
	var front ui.Element
	built := false
	ui.Box().Style(s.Width(styleFanWidth), s.Height(styleFan), s.Shrink(0)).Children(func() {
		by(func() int { return min(3, len(songs())) }, func(n int) {
			// The covers behind, then the first.
			for _, i := range []int{2, 1, 0} {
				if i >= n {
					continue
				}
				side := float32(0)
				switch i {
				case 1:
					side = -1
				case 2:
					side = 1
				}
				size := float32(styleFan)
				if i > 0 {
					size -= 22
				}
				cov := ui.Box().Style(s.Position(s.Absolute), s.Left((styleFanWidth-size)/2), s.Top((styleFan-size)/2), square(size), s.Radius(14),
					s.Shadow(s.BoxShadow{Y: 10, Blur: 22, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}),
					ui.LivePose(func() s.Transform {
						k := spread.Get()
						if i == 0 {
							return s.Transform{Y: -4 * k, Scale: 1 + 0.03*k}
						}
						return s.Transform{X: lerp(44, 64, k) * side, Rotate: lerp(7, 12, k) * side, Y: lerp(4, 8, k)}
					}))
				if i > 0 {
					cov.Style(s.Opacity(0.88))
				} else {
					front, built = cov, true
				}
				cov.Children(func() {
					a.coverFill(func() string {
						if list := songs(); i < len(list) {
							return list[i].Album.ImageURL
						}
						return ""
					}, 240, 14)
					if i == 0 {
						a.coverPlayButton(fanned, play)
					}
				})
			}
		})
	})
	return func() ui.Rect {
		if !built {
			return ui.Rect{}
		}
		return front.Bounds()
	}
}

// drawStyleBackdrop paints the style card in r, as the daily card is
// painted: a gradient of the cover's colors with the cover blurred faintly
// through it, deeper at the right, where its songs are, and a glow behind
// the cover, if glows, whose middle is at cx, cy, brighter and wider as lit
// goes to 1; and, as sweep goes from 0 to 1, a sheen crossing it.
func drawStyleBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow s.Color, glows bool, cx, cy, lit, sweep float32) {
	const angle = 90
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: angle + 10, Oklab: true, Stops: []ui.GradientStop{
			{Color: rich, At: 0}, {Color: deep, At: 0.8},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.1)})
		}
		p.FillGradient(r, ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0), At: 0.25}, {Color: deep.Alpha(0.8), At: 1},
		}}, 0)
		if glows {
			g := 50 + 20*lit
			p.Shadow(ui.Rect{X: cx - g, Y: cy - g, W: 2 * g, H: 2 * g}, g, 0, 0, 120+40*lit, 30, glow.Alpha(0.3+0.18*lit))
		}
		// Light from above, as the pointer comes.
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.1*lit))
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Border(r, white.Alpha(0.1+0.1*lit), 1, dailyRadius)
}

// stylePage is the day's songs in the styles picked, with a button that
// changes those.
func (a *app) stylePage() {
	const (
		signedOut = iota
		failed
		loading
		loaded
	)
	state := func() int {
		switch {
		case a.profile == nil:
			return signedOut
		case a.style.loaded:
			return loaded
		case a.style.loading:
			return loading
		}
		return failed
	}
	songs := func() []music.Track { return a.style.songs.Tracks }
	by(state, func(state int) {
		switch state {
		case signedOut:
			a.centered(func() string { return "登录后才能使用风格推荐" }, nil)
			return
		case failed:
			a.centered(func() string {
				if a.style.err != "" {
					return a.style.err
				}
				return "暂时没有风格推荐"
			}, a.loadStyle)
			return
		}
		sh := a.pageShimmer()
		header := func() {
			ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
				a.headCover(func() string { return styleCover(songs()) })
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
					ui.Text("每日推荐").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
					ui.Text("风格推荐").Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6))
					if state == loading {
						sh.text(13, 1.3).Style(s.Width(240))
						return
					}
					line := ui.Text(now(func() string { return fmt.Sprintf("%d 首 · 按你选的风格挑选，每天更新", len(songs())) })).Style(s.FontSize(13), s.TextColor(pal.muted))
					a.loadedIn(line, 1)
					buttons := ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0))
					a.loadedIn(buttons, 2)
					buttons.Children(func() {
						pillButton(iconPlay, "播放全部", pal.accent, pal.onAccent).OnClick(func() { a.playList(songs(), false) })
						softPill(iconShuffle, "随机播放", pal.text).OnClick(func() { a.playList(songs(), true) })
						label := now(func() string {
							if label := styleNames(a.style.songs.Picked); label != "" {
								return label
							}
							return "选择风格"
						})
						softPill(iconWand, label, pal.text).Label(now(func() string { return "选择风格：" + label() })).OnClick(a.openStylePicker)
						a.batchEntry()
					})
				})
			})
		}
		if state == loading {
			a.trackSkeleton(sh, true, header)
			return
		}
		a.trackRows(songs, true, header)
	})
}

// openStylePicker opens the dialog on the styles picked, loading what can
// be picked if it has not.
func (a *app) openStylePicker() {
	s := &a.style
	s.open, s.saveErr = true, ""
	s.cat = s.songs.Picked.ID
	s.picked = s.picked[:0]
	for _, t := range s.songs.Picked.Tags {
		s.picked = append(s.picked, t.ID)
	}
	s.tab = s.cat
	if len(s.cats) > 0 || s.catsLoading {
		a.styleTabFallback()
		return
	}
	s.catsLoading, s.catsErr = true, ""
	gen := a.accountGen
	go func() {
		cats, err := styleCategories()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s.catsLoading = false
			if err != nil || len(cats) == 0 {
				s.catsErr = "风格列表加载失败"
				return
			}
			s.cats = cats
			a.styleTabFallback()
		})
	}()
}

// styleTabFallback shows the first category if the one picked in isn't
// one there is.
func (a *app) styleTabFallback() {
	s := &a.style
	if len(s.cats) > 0 && !slices.ContainsFunc(s.cats, func(cat music.StyleCategory) bool { return cat.ID == s.tab }) {
		s.tab = s.cats[0].ID
	}
}

// pickStyle picks tag of category cat, or unpicks it. Tags are picked in
// one category: one of another starts the picking again.
func (a *app) pickStyle(cat, tag string) {
	s := &a.style
	if s.cat != cat {
		s.cat, s.picked = cat, []string{tag}
		return
	}
	if i := slices.Index(s.picked, tag); i >= 0 {
		s.picked = slices.Delete(s.picked, i, i+1)
		return
	}
	s.picked = append(s.picked, tag)
}

// saveStyles keeps the styles picked with the account, and loads the songs
// in them.
func (a *app) saveStyles() {
	s := &a.style
	if s.saving || len(s.picked) == 0 {
		return
	}
	s.saving, s.saveErr = true, ""
	cat, tags := s.cat, slices.Clone(s.picked)
	gen := a.accountGen
	go func() {
		err := saveStyleTags(cat, tags)
		var songs music.StyleSongs
		var songsErr error
		if err == nil {
			songs, songsErr = dailyStyleSongs()
		}
		a.post(func() {
			if gen == a.accountGen {
				a.stylesSaved(err, songs, songsErr)
			}
		})
	}()
}

// stylesSaved shows the songs in the styles the account now has, or says why
// they could not be kept. Kept, but with no songs come, they are asked for
// again with the home page's.
func (a *app) stylesSaved(err error, songs music.StyleSongs, songsErr error) {
	s := &a.style
	s.saving = false
	if err != nil {
		s.saveErr = "保存失败，请稍后再试"
		return
	}
	s.open = false
	if songsErr != nil {
		s.err, s.missed = "风格推荐加载失败", true
		a.toast = "风格已保存，歌曲稍后更新"
		a.homeLater()
		return
	}
	songs.Tracks = withPrivileges(songs.Tracks, a.privKnown)
	s.songs, s.loaded, s.missed = songs, true, false
}

// stylePickerDialog picks the styles of the style songs: a tab for each
// category, its tags under it.
func (a *app) stylePickerDialog() {
	a.dialog("style-picker", 0.35, &a.style.open, func(panel ui.Element) {
		st := &a.style
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(560), s.TextColor(ink.text))
		dialogHeader(ink, "选择风格", "同一类里可以多选，和"+accountSourceName()+"官方客户端同步", func() { st.open = false })
		muted := s.Of(s.FontSize(13), s.TextColor(ink.muted))
		ui.Column().Style(s.Padding(0, 28), s.Gap(16), s.MinHeight(250)).Children(func() {
			const (
				loading = iota
				failed
				listed
			)
			by(func() int {
				switch {
				case st.catsLoading:
					return loading
				case st.catsErr != "":
					return failed
				}
				return listed
			}, func(state int) {
				switch state {
				case loading:
					ui.Text("正在加载…").Style(muted)
				case failed:
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Text(now(func() string { return st.catsErr })).Style(muted)
						settingButton(ink, "重试", nil, false, false).OnClick(a.openStylePicker)
					})
				default:
					ui.Row().Style(s.Gap(6)).Children(func() {
						each(func() []music.StyleCategory { return st.cats }, func(_ int, cat *music.StyleCategory) { a.styleTab(ink, cat) })
					})
					type shown struct {
						cats listID
						tab  string
					}
					by(func() shown { return shown{sliceID(st.cats), st.tab} }, func(sh shown) {
						for i := range st.cats {
							if cat := &st.cats[i]; cat.ID == sh.tab {
								grid(just(5)).Style(s.Gap(10)).Children(func() {
									for i := range cat.Tags {
										a.styleTag(ink, cat.ID, &cat.Tags[i])
									}
								})
							}
						}
					})
					when(func() bool { return st.saveErr != "" }, func() {
						ui.Text(now(func() string { return st.saveErr })).Style(s.FontSize(12.5), s.TextColor(dangerColor))
					})
				}
			})
		})
		dialogFooter(func() {
			settingButton(ink, "取消", nil, false, false).OnClick(func() { st.open = false })
			label := now(func() string {
				if st.saving {
					return "正在保存…"
				}
				return "确认"
			})
			primaryButton(label, nil).Disabled(now(func() bool { return len(st.picked) == 0 || st.saving || len(st.cats) == 0 })).OnClick(a.saveStyles)
		})
	})
}

// styleTab is the style dialog's tab of the category cat, with how many of
// its tags are picked.
func (a *app) styleTab(ink paneInk, cat *music.StyleCategory) {
	on := now(func() bool { return cat.ID == a.style.tab })
	b := ui.ButtonBase().Style(s.Height(32), s.PaddingX(14), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).
		FocusRing(false).Label("风格分类：" + cat.Name).Checked(on)
	over := hovering(b)
	bg := inkTo(func() s.Color {
		if on() {
			return ink.hover
		}
		return s.Transparent
	}, motionHover)
	b.Style(s.Background(bg.Get))
	b.OnClick(func() { a.style.tab = cat.ID })
	b.Children(func() {
		ui.Text(now(func() string {
			if n := a.pickedIn(cat.ID); n > 0 {
				return fmt.Sprintf("%s %d", cat.Name, n)
			}
			return cat.Name
		})).Style(s.FontSize(14), s.FontWeight(650), s.SingleLine(true), s.TextColor(now(func() s.Color {
			if on() || over.Get() {
				return ink.text
			}
			return ink.muted
		})))
	})
}

// styleTag is the style dialog's button of tag t, of category cat.
func (a *app) styleTag(ink paneInk, cat string, t *music.StyleTag) {
	on := now(func() bool { return a.style.cat == cat && slices.Contains(a.style.picked, t.ID) })
	b := ui.ButtonBase().Style(s.Height(34), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).FocusRing(false).
		Label("风格：" + t.Name).Checked(on)
	over := hovering(b)
	lit := ink.hover.Mix(ink.text, 0.08)
	bg := inkTo(func() s.Color {
		switch {
		case on():
			return a.pal.accent
		case over.Get():
			return lit
		}
		return ink.hover
	}, motionHover)
	b.Style(s.Background(bg.Get))
	b.OnClick(func() { a.pickStyle(cat, t.ID) })
	b.Children(func() {
		ui.Text(t.Name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.TextColor(now(func() s.Color {
			if on() {
				return a.pal.onAccent
			}
			return ink.text
		})))
	})
}

// pickedIn says how many tags of category cat are picked.
func (a *app) pickedIn(cat string) int {
	if a.style.cat != cat {
		return 0
	}
	return len(a.style.picked)
}
