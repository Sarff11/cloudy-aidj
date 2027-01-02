package app

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The 百科 pane of Now Playing: what the song's source's wiki says of the
// song playing, as NetEase's app shows it, with the songs and playlists
// like it.

// fetchSongWiki asks the song's source for its wiki; tests replace it.
var fetchSongWiki = func(ref music.Ref) (w *music.SongWiki, err error) {
	ctx, cancel := sourceContext()
	defer cancel()
	return sourceExtensions(ref).SongInfo.Wiki(ctx, ref.ID)
}

// wikiState is the wiki of one song, as it loads.
type wikiState struct {
	track   music.Ref
	wiki    *music.SongWiki
	loading bool
	err     string
	scroll  *ui.ScrollState // kept as the pane is made again
	opening string          // the similar song being looked up to play

	introOpen  bool            // 创作信息 shown whole
	artistOpen map[string]bool // the artists whose introductions show whole
}

// wikiShown reports whether tr has a wiki: a song of a source with one.
func wikiShown(tr *music.Track) bool {
	return tr != nil && tr.LocalPath == "" && !tr.IsEpisode() && sourceExtensions(tr.Ref()).SongInfo != nil
}

// wikiFor returns the wiki of tr, loading it the first time.
func (a *app) wikiFor(tr *music.Track) *wikiState {
	ws := &a.more.wiki
	if ref := tr.Ref(); ws.track != ref {
		*ws = wikiState{track: ref}
		a.loadWiki()
	}
	return ws
}

func (a *app) loadWiki() {
	ws := &a.more.wiki
	if ws.loading {
		return
	}
	ref := ws.track
	ws.loading, ws.err = true, ""
	go func() {
		w, err := fetchSongWiki(ref)
		a.post(func() {
			if ws.track != ref {
				return
			}
			ws.loading = false
			if err != nil {
				ws.err = "百科加载失败"
				return
			}
			ws.wiki = w
		})
	}()
}

// playSimilar plays a song the wiki says is like the one playing, once
// its source has said what it is.
func (a *app) playSimilar(s music.WikiSong) {
	ws := &a.more.wiki
	if ws.opening != "" {
		return
	}
	ws.opening = s.ID
	source, req := ws.track.Source, a.requestPlay()
	go func() {
		tracks, err := trackDetails(source, []string{s.ID})
		a.post(func() {
			ws.opening = ""
			if !a.acceptPlay(req) {
				return
			}
			if err != nil || len(tracks) == 0 {
				a.say("wiki", "没能播放「"+s.Name+"」")
				return
			}
			a.pl.PlayNext(tracks[:1])
			a.pl.Next()
		})
	}()
}

func (a *app) wikiPane(tr *music.Track) {
	if !wikiShown(tr) {
		wikiNote("本地歌曲和节目没有百科")
		return
	}
	ws := a.wikiFor(tr)
	type at struct {
		wiki  *music.SongWiki
		err   string
		cols  int
		cardW float32
	}
	by(func() at {
		cols, cardW := wikiGrid(a.more.npPaneW)
		return at{ws.wiki, ws.err, cols, cardW}
	}, func(k at) {
		a.wikiBody(ws, k.cols, k.cardW)
	})
}

// wikiCoverPx is the size the wiki's cards ask their covers at, whatever
// their width: a size of their own for each width had them load anew, and
// show blank meanwhile, each time the pane changed width (#201).
const wikiCoverPx = 300

// wikiGrid is how many cards go in a row of the wiki pane width wide, and
// how wide each is: those of songs and playlists, a cover and two lines.
// Each is a whole DIP wide, rounded down: the layout puts the cards on whole
// pixels, a fraction wider each, and a row that came out wider than the pane
// wrapped its last card under the others. Dragging the window's edge, the
// cards jumped between that and the rows they were meant to be in (#201).
func wikiGrid(width float32) (int, float32) {
	const gap, pad = 10, 2*12 + 8
	inner := max(200, width-pad)
	cols := max(2, min(6, int((inner+gap)/(130+gap))))
	return cols, float32(math.Floor(float64((inner - gap*float32(cols-1)) / float32(cols))))
}

// wikiTile is a moment of the listener's history, as a small card: what it
// is over what it says.
func wikiTile(l music.WikiLine, width float32) {
	ui.Column().Style(style.Width(width-4), style.Padding(12, 14), style.Gap(4), style.Radius(14), style.Background(white.Alpha(0.07))).Children(func() {
		ui.Text(l.Title).Style(style.FontSize(12), style.TextColor(white.Alpha(0.55)))
		ui.Text(l.Detail).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.MaxLines(2))
	})
}

// wikiMore is text cut to lines lines, with 展开 to show it all.
func wikiMore(text string, lines int, open func() bool, toggle func()) {
	open = now(open)
	ui.Column().Style(style.Padding(4, 12, 6, 12), style.Gap(4)).Children(func() {
		ui.Text(text).Style(style.FontSize(13.5), style.LineHeight(1.6), style.TextColor(white.Alpha(0.8)),
			style.MaxLines(func() int {
				if open() {
					return 0
				}
				return lines
			}))
		if utf8.RuneCountInString(text) <= lines*28 {
			return
		}
		label := func() string {
			if open() {
				return "收起"
			}
			return "展开"
		}
		ui.ButtonBase().Label(label).FocusRing(false).Style(style.AlignSelf(style.End)).Children(func() {
			ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.6)))
		}).OnClick(toggle)
	})
}

// wikiCredit is a row of the credits table: a part in making the song,
// in a column of its own, and everyone who had it after it, wrapping under
// one another rather than under the part, those with a page as links.
func (a *app) wikiCredit(cr music.WikiCredit, rule bool) {
	row := ui.Row().Style(style.Padding(9, 0), style.Gap(14), style.Align(style.Start))
	if rule {
		row.Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(white.Alpha(0.07)))
	}
	row.Children(func() {
		ui.Text(cr.Role).Style(style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(white.Alpha(0.5)), style.Width(76), style.Shrink(0), style.SingleLine(true))
		ui.RichText(func() {
			for i, p := range cr.People {
				if i > 0 {
					ui.Text("  ·  ").Style(style.TextColor(white.Alpha(0.35)))
				}
				if p.ID != "" {
					a.link(p.Name, white.Alpha(0.88), white, route{page: pageArtist, ref: a.wikiRef(p.ID)})
				} else {
					ui.Text(p.Name)
				}
			}
		}).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.FontSize(13), style.LineHeight(1.5), style.FontWeight(600), style.TextColor(white.Alpha(0.88)))
	})
}

// wikiAlbum is the album the song is on, as a row that opens it.
func (a *app) wikiAlbum(al music.WikiSong) {
	ui.ButtonBase().Label("打开专辑 "+al.Name).FocusRing(false).Style(style.Padding(8, 12), style.Margin(0, 0, 4, 0), style.Gap(12), style.Radius(14), style.Align(style.Center),
		style.Hover(style.Background(white.Alpha(0.06)))).Children(func() {
		a.coverBox(coverOf{url: just(al.ImageURL), px: just(96)}, 44, 8)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text("专辑").Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)))
			ui.Text(al.Name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
		})
		ui.Icon(iconForward).Style(square(14), style.TextColor(white.Alpha(0.45)))
	}).OnClick(func() { a.openPage(route{page: pageAlbum, ref: a.wikiRef(al.ID)}) })
}

// wikiArtist introduces an artist of the song: who, in what parts, and
// what their page says, cut short until 展开.
func (a *app) wikiArtist(ar music.WikiArtist, ws *wikiState) {
	ui.Column().Style(style.Margin(0, 12, 8, 12), style.Padding(12), style.Gap(10), style.Radius(14), style.Background(white.Alpha(0.06))).Children(func() {
		ui.ButtonBase().Label("打开艺人 "+ar.Name).FocusRing(false).Group().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			a.avatar(just(ar.ImageURL), 44, white.Alpha(0.1))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(ar.Name).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(white.Alpha(0.92)), style.SingleLine(true),
					style.GroupHover(style.TextColor(white)))
				if len(ar.Roles) > 0 {
					ui.Text(strings.Join(ar.Roles, " · ")).Style(style.FontSize(12), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
				}
			})
			ui.Icon(iconForward).Style(square(14), style.TextColor(white.Alpha(0.45)))
		}).OnClick(func() {
			if ar.ID != "" {
				a.openArtist(a.wikiRef(ar.ID))
			}
		})
		if ar.Brief != "" {
			wikiMore(ar.Brief, 3, func() bool { return ws.artistOpen[ar.ID] }, func() {
				if ws.artistOpen == nil {
					ws.artistOpen = map[string]bool{}
				}
				ws.artistOpen[ar.ID] = !ws.artistOpen[ar.ID]
			})
		}
	})
}

func wikiNote(text string) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
		ui.Icon(iconInfo).Style(style.Width(40), style.Height(40), style.TextColor(white.Alpha(0.3)))
		ui.Text(text).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
	})
}

// wikiFact is a label and its values, the values as chips.
func wikiFact(label string, values []string) {
	ui.Row().Style(style.Padding(8, 12), style.Gap(14), style.Align(style.Start)).Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.TextColor(white.Alpha(0.5)), style.Width(64), style.NoShrink(true), style.Margin(4, 0, 0, 0))
		ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Wrap(true), style.Gap(6)).Children(func() {
			for _, v := range values {
				ui.Text(v).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.88)), style.Padding(3, 10), style.Radius(999), style.Background(white.Alpha(0.08)))
			}
		})
	})
}

func wikiLine(title, detail string) {
	ui.Column().Style(style.Padding(8, 12), style.Gap(3)).Children(func() {
		ui.Text(title).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.88)))
		if detail != "" {
			ui.Text(detail).Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.55)))
		}
	})
}

// wikiSong is a song like the one playing, as a card: its cover, name and
// artist; a click plays it next.
func (a *app) wikiSong(s music.WikiSong, opening func() bool, width float32) {
	card := ui.ButtonBase().Label("播放 "+s.Name).Tooltip(s.Name+" - "+s.Artist).FocusRing(false).
		Style(style.Width(width), style.Direction(style.Vertical), style.Gap(6), style.Padding(0, 0, 4, 0))
	hot := hovering(card)
	card.Children(func() {
		ui.Box().Style(square(width)).Children(func() {
			if s.ImageURL != "" {
				a.coverBox(coverOf{url: just(s.ImageURL), px: just(wikiCoverPx)}, width, 14)
			} else {
				ui.Column().Style(square(width), style.Radius(14), style.Background(white.Alpha(0.08)), centered).Children(func() {
					ui.Icon(iconNote).Style(square(width*0.28), style.TextColor(white.Alpha(0.35)))
				})
			}
			ui.Show(func() bool { return hot.Get() || opening() }, func() {
				ui.Column().PassThrough(true).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), square(width), style.Radius(14),
					style.Background(style.RGBA(0, 0, 0, 0.35)), centered).Children(func() {
					ui.Show(opening, func() {
						ui.Text("正在打开…").Style(style.FontSize(12), style.TextColor(white))
					}, func() {
						ui.Icon(iconPlay).Style(square(26), style.TextColor(white))
					})
				})
			})
		})
		ui.Text(s.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
		ui.Text(strings.ReplaceAll(s.Artist, "/", " / ")).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
	}).OnClick(func() { a.playSimilar(s) })
}

// wikiVersion is another version of the song, as a small card without a
// cover (NetEase gives none): its name and who sings it.
func (a *app) wikiVersion(s music.WikiSong, opening func() bool, width float32) {
	ui.ButtonBase().Label("播放 "+s.Name).FocusRing(false).Style(style.Width(width), style.Padding(10, 12), style.Gap(10), style.Radius(14), style.Align(style.Center),
		style.Background(white.Alpha(0.06)), style.Hover(style.Background(white.Alpha(0.11)))).Children(func() {
		ui.Icon(func() *ui.SVG {
			if opening() {
				return iconReload
			}
			return iconPlay
		}).Style(square(14), style.TextColor(white.Alpha(0.6)), style.Shrink(0))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(s.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
			ui.Text(strings.ReplaceAll(s.Artist, "/", " / ")).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
		})
	}).OnClick(func() { a.playSimilar(s) })
}

// wikiPlaylist is a playlist with the song in it, as a card that opens it.
func (a *app) wikiPlaylist(p music.WikiPlaylist, width float32) {
	card := ui.ButtonBase().Label("打开歌单 "+p.Name).Tooltip(p.Name).FocusRing(false).
		Style(style.Width(width), style.Direction(style.Vertical), style.Gap(6), style.Padding(0, 0, 4, 0))
	hot := hovering(card)
	card.Children(func() {
		image := now(func() string { return a.playlistImage(a.wikiRef(p.ID), p.ImageURL) })
		a.coverBox(coverOf{url: image, px: just(wikiCoverPx)}, width, 14).Style(style.When(hot.Get, style.Opacity(0.85)))
		ui.Text(p.Name).Style(style.FontSize(12.5), style.FontWeight(600), style.LineHeight(1.35), style.TextColor(white.Alpha(0.9)), style.MaxLines(2))
	}).OnClick(func() { a.openPage(route{page: pagePlaylist, ref: a.wikiRef(p.ID)}) })
}

// wikiRef is what id of the wiki's names: of the source of the song the
// wiki is of.
func (a *app) wikiRef(id string) music.Ref {
	return music.Ref{Source: a.more.wiki.track.Source, ID: id}
}

// wikiBody is the pane as the wiki of ws stands, its cards cardW wide,
// cols in a row.
func (a *app) wikiBody(ws *wikiState, cols int, cardW float32) {
	w := ws.wiki
	if w == nil {
		if ws.err != "" {
			ui.Column().Style(style.Grow(1), centered, style.Gap(14)).Children(func() {
				ui.Text(ws.err).Style(style.FontSize(15), style.TextColor(white.Alpha(0.5)))
				pillButton(iconInfo, "重试", white.Alpha(0.14), white).OnClick(a.loadWiki)
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(10)).Children(func() {
			m := npShimmer()
			m.text(13, 1.3).Style(style.Width(72), style.Margin(18, 12, 6, 12))
			for i := range 5 {
				m.text(14, 1.4).Style(style.Width(float32(220+40*(i%3))), style.Margin(0, 12, 0, 12))
			}
		})
		return
	}
	if w.Empty() {
		wikiNote("这首歌还没有百科")
		return
	}
	if ws.scroll == nil {
		ws.scroll = ui.NewScrollState()
	}
	opening := func(id string) func() bool { return now(func() bool { return ws.opening == id }) }
	ui.ScrollView().TrackScroll(ws.scroll).Style(style.Grow(1), style.Padding(4, barLane, 48, 0), style.MarginRight(8-barLane)).Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			if len(w.Memory) > 0 {
				commentHeading("回忆坐标")
				ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(0, 12)).Children(func() {
					for _, l := range w.Memory {
						wikiTile(l, cardW*float32(min(2, cols))/2)
					}
				})
			}
			if w.Album != nil || len(w.Facts) > 0 || len(w.Shows) > 0 || w.Sheets > 0 {
				commentHeading("歌曲详情")
				if w.Album != nil {
					a.wikiAlbum(*w.Album)
				}
				for _, f := range w.Facts {
					wikiFact(f.Label, f.Values)
				}
				if len(w.Shows) > 0 {
					wikiFact("影视节目", w.Shows)
				}
			}
			if w.Intro != "" || len(w.Credits) > 0 {
				commentHeading("创作信息")
				if w.Intro != "" {
					wikiMore(w.Intro, 4, func() bool { return ws.introOpen }, func() { ws.introOpen = !ws.introOpen })
				}
				ui.Column().Style(style.Margin(4, 12, 0, 12), style.Padding(4, 14), style.Radius(14), style.Background(white.Alpha(0.05))).Children(func() {
					for i, cr := range w.Credits {
						a.wikiCredit(cr, i > 0)
					}
				})
			}
			if len(w.Awards) > 0 || len(w.AlbumAwards) > 0 {
				commentHeading("获奖成就")
				for _, l := range w.Awards {
					wikiLine(l.Title, l.Detail)
				}
				for _, l := range w.AlbumAwards {
					wikiLine(l.Title, "专辑 · "+l.Detail)
				}
			}
			if w.Review != nil {
				commentHeading("乐评")
				ui.Column().Style(style.Padding(12), style.Margin(0, 12, 0, 12), style.Gap(8), style.Radius(14), style.Background(white.Alpha(0.06))).Children(func() {
					ui.Text(w.Review.Text).Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(white.Alpha(0.86)))
					if w.Review.By != "" {
						ui.Text("—— "+w.Review.By).Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)), style.AlignSelf(style.End))
					}
				})
			}
			if len(w.Artists) > 0 {
				commentHeading("关于艺人")
				for _, ar := range w.Artists {
					a.wikiArtist(ar, ws)
				}
			}
			if len(w.Similar) > 0 {
				commentHeading("相似歌曲")
				ui.Row().Style(style.Wrap(true), style.Gap(10), style.Padding(0, 12)).Children(func() {
					for _, song := range w.Similar {
						a.wikiSong(song, opening(song.ID), cardW)
					}
				})
			}
			if len(w.Versions) > 0 {
				commentHeading("更多版本")
				ui.Row().Style(style.Wrap(true), style.Gap(8), style.Padding(0, 12)).Children(func() {
					for _, song := range w.Versions {
						a.wikiVersion(song, opening(song.ID), cardW*float32(min(2, cols))/2-4)
					}
				})
			}
			if len(w.Playlists) > 0 {
				commentHeading("相关歌单")
				ui.Row().Style(style.Wrap(true), style.Gap(10), style.Padding(0, 12)).Children(func() {
					for _, p := range w.Playlists {
						a.wikiPlaylist(p, cardW)
					}
				})
			}
		})
	})
}
