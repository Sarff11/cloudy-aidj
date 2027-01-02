package app

import (
	"context"
	"math/rand/v2"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

// The personal feed and heart mode are the account source's Radio; tests
// replace them without signing in to a real account.
var (
	personalFM = func(mode string) (ts []music.Track, err error) {
		err = accountRadio(func(ctx context.Context, r music.Radio) (err error) {
			ts, err = r.FM(ctx, mode)
			return err
		})
		return ts, err
	}
	heartMode = func(song, start, playlist string) (ts []music.Track, err error) {
		err = accountRadio(func(ctx context.Context, r music.Radio) (err error) {
			ts, err = r.HeartMode(ctx, song, start, playlist)
			return err
		})
		return ts, err
	}
)

// accountRadio gives f the account source's Radio, and a while.
func accountRadio(f func(context.Context, music.Radio) error) error {
	r := accountExtensions().Radio
	if r == nil {
		return music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return f(ctx, r)
}

var fmModes = []struct{ mode, label string }{
	{music.FMDefault, "推荐"},
	{music.FMFamiliar, "熟悉"},
	{music.FMExplore, "探索"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	if isRoam(name) {
		return "风格漫游 · " + strings.ReplaceAll(strings.TrimPrefix(name, stylePrefix), "|", " · ")
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func playable(tracks []music.Track) []music.Track {
	var out []music.Track
	for _, t := range tracks {
		if !t.Unavailable {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the listener's liked songs, or none.
func (a *app) likedPlaylist() music.Ref {
	for i := range a.mine {
		if a.mine[i].Fixed {
			return listRef(&a.mine[i])
		}
	}
	return music.Ref{}
}

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]music.Track)) {
	return func(got func([]music.Track)) {
		var fetch func() ([]music.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]music.Track, error) { return personalFM(mode) }
		case isRoam(name):
			label := strings.TrimPrefix(name, stylePrefix)
			if a.roam == nil {
				a.roam = &roamer{}
			}
			roam := a.roam
			subMode := styleSceneSubMode(label)
			useScene := a.profile != nil && subMode != ""
			fetch = func() ([]music.Track, error) {
				if useScene {
					if tracks, err := personalFM(music.FMScene + ":" + subMode); err == nil {
						if ok := playable(tracks); len(ok) > 0 {
							return ok, nil
						}
					}
				}
				return roam.next(label)
			}
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid.IsZero() {
				got(nil)
				return
			}
			start, last := accountTrackID(q[0]), accountTrackID(q[len(q)-1])
			fetch = func() ([]music.Track, error) { return heartMode(last, start, pid.ID) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []music.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			if len(tracks) > 0 && a.aidjEnabledAtomic() {
				a.aidjFetchBatch(tracks)
			}
			a.post(func() {
				got(tracks)
			})
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.startRadio(name, "私人 FM 暂时无法播放，请稍后再试")
}

// startRadio plays the radio name, or says it can't, as failed.
func (a *app) startRadio(name, failed string) {
	req := a.requestRadio(name)
	feed := a.radioFeed(name)
	feed(func(tracks []music.Track) {
		if !a.acceptRadio(req) {
			return
		}
		if len(tracks) == 0 {
			a.toast = failed
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// requestRadio asks for the first songs of the radio name.
func (a *app) requestRadio(name string) playRequest {
	req := a.requestPlay()
	a.radioStarting = name
	return req
}

// cancelRadioStart forgets the radio asked for, if one is.
func (a *app) cancelRadioStart() {
	if a.radioStarting != "" {
		a.requestPlay()
	}
}

func (a *app) acceptRadio(req playRequest) bool {
	if req.gen != a.playGen {
		return false
	}
	a.radioStarting = ""
	return a.acceptPlay(req)
}

// chooseFMMode leaves style roaming, including a pending first response.
func (a *app) chooseFMMode(mode int) {
	a.fmMode = mode
	if a.radioStarting == fmRadio(fmModes[mode].mode) {
		return
	}
	on := a.pl.Radio()
	pending := a.radioStarting != ""
	a.cancelRadioStart()
	if strings.HasPrefix(on, "fm:") || isRoam(on) || pending {
		a.playFM()
	}
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	a.cancelRadioStart()
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	switch {
	case isRoam(name):
		label = "风格漫游"
	case name != heartRadio:
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id, roaming := accountTrackID(*tr), isRoam(a.pl.Radio())
	a.pl.Next()
	if !roaming && id != "" {
		go accountRadio(func(ctx context.Context, r music.Radio) error { return r.Trash(ctx, id) })
	}
}

// accountTrackID is tr's ID when it is a song of the account's source, the
// radio's, or "".
func accountTrackID(tr music.Track) string {
	if tr.Source != accountSource() {
		return ""
	}
	return tr.ID
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid.IsZero() {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *music.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.Ref()] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	req := a.requestRadio(heartRadio)
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = fetchPlaylist(pid)
			}
			if liked != nil {
				var ok []music.Track
				for _, t := range liked.Tracks {
					if !t.Unavailable {
						ok = append(ok, t)
					}
				}
				if len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []music.Track
		var songs []music.Track
		var err error
		if seed != nil {
			id := seed.ID
			more, err = heartMode(id, id, pid.ID)
			if err == nil {
				songs = playable(more)
				if a.aidjEnabledAtomic() {
					if !fromPlaying {
						a.aidjFetchBatch(append([]music.Track{*seed}, songs...))
					} else {
						a.aidjFetchBatch(songs)
					}
				}
			}
		}
		a.post(func() {
			if !a.acceptRadio(req) {
				return
			}
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().Key() == seed.Key() {
				a.pl.RadioFrom(heartRadio, songs, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]music.Track{*seed}, songs...), a.radioFeed(heartRadio))
		})
	}()
}

// heartPick reports whether tr, picked in the list the page shows, goes on
// in heart mode rather than ending it: heart mode plays, and the list is
// the liked songs, which heart mode is made of (#235).
func (a *app) heartPick(tr *music.Track) bool {
	return a.pl.Radio() == heartRadio && a.route.page == pagePlaylist &&
		a.isLikedPlaylist(a.route.ref) && tr.Source == accountSource() && !tr.IsEpisode() && tr.LocalPath == ""
}

// heartFrom plays tr in heart mode, which goes on with songs like it.
func (a *app) heartFrom(tr music.Track) {
	a.cancelRadioStart()
	a.pl.PlayRadio(heartRadio, []music.Track{tr}, a.radioFeed(heartRadio))
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls, and heart mode below.
func (a *app) fmPage() {
	// Keep a pending choice visible while the previous station plays on.
	chosen := func() string {
		if a.radioStarting != "" {
			return a.radioStarting
		}
		return a.pl.Radio()
	}
	follow(chosen, func(chosen, _ string) {
		for i, m := range fmModes {
			if chosen == fmRadio(m.mode) && a.fmMode != i {
				a.fmMode = i
				a.redraw()
			}
		}
	})
	a.pageScroller(pagePad, 48, func() {
		ui.Row().Style(s.Align(s.End)).Children(func() {
			ui.Box().Style(s.Grow(1)).Children(func() { a.heading(just("私人 FM"), just("无尽推荐")) })
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(0, 0, 22, 0)).Children(func() {
				a.fmAIDJPill()
				labels := make([]string, len(fmModes))
				for i, m := range fmModes {
					labels[i] = m.label
				}
				a.segmentedOf(func() int { return a.fmMode }, a.chooseFMMode, wordSegments(labels),
					func() bool { return !isRoam(chosen()) })
			})
		})
		a.fmCard()
		a.sectionLarge("心动模式")
		a.heartCard()
		a.roamSection()
	})
}

const (
	fmCoverMost   = 232 // the FM card's cover, where the page has room
	fmCoverLeast  = 160
	fmCoverBeside = 36  // how far the next cover shows beside it
	fmWordsLeast  = 220 // the four buttons, and a title of a few words
)

// fmFit is how large the FM card's cover is in a card w wide, the padding at
// the card's sides and the gap after the covers: in a narrow window they give
// way, so that the buttons stay on the card.
func fmFit(w float32) (cover, side, gap float32) {
	side, gap = 40, 40
	if w < 2*side+fmCoverMost+fmCoverBeside+gap+fmWordsLeast {
		side, gap = 28, 28
	}
	return min(max(w-2*side-fmCoverBeside-gap-fmWordsLeast, fmCoverLeast), fmCoverMost), side, gap
}

// fmCoverSize is the cover's size on the page as it is.
func (a *app) fmCoverSize() float32 {
	cover, _, _ := fmFit(a.pageWidth() - 2*pagePad)
	return cover
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard() {
	pl := a.pl
	onFM := func() bool { return strings.HasPrefix(pl.Radio(), "fm:") || isRoam(pl.Radio()) }
	tr := func() *music.Track {
		if !onFM() {
			return nil
		}
		return pl.Current()
	}
	pic := ui.NewMemo(now(func() *ui.Bitmap {
		t := tr()
		if t == nil {
			return nil
		}
		return backdrop(a.art.get(sizedImage(t.Album.ImageURL, 600), true))
	}))
	in := nArtIn(func() bool { return pic.Get() != nil })
	// With no cover of its own the card takes the page's color and the cover
	// playing's, as the calendar's pages do.
	shade := func(of func(deep, rich s.Color) s.Color) *ui.AnimatedColor {
		return inkTo(func() s.Color {
			deep, rich, _ := deckColors(a.npArt, a.pageTone())
			return of(deep, rich)
		}, ui.Animation{Duration: 600 * time.Millisecond})
	}
	deep := shade(func(deep, _ s.Color) s.Color { return deep })
	rich := shade(func(_, rich s.Color) s.Color { return rich })
	card := ui.Box().Style(s.Height(func() float32 { return a.fmCoverSize() + 88 }), s.Radius(26), s.Background(s.Hex("#232328")), s.TextColor(white),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Spread: -16, Color: pal.cardShade}))
	card.Children(func() {
		ui.Show(func() bool { return in.Get() < 1 }, func() {
			ground := ui.Box().PassThrough(true).Style(fills)
			ground.Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, From: rich.Get(), To: deep.Get()}, 26)
			})
			redrawn(ground, func() { rich.Get(); deep.Get() })
		})
		artImage(pic.Get, 26, in)
		// Over the cover only: the ground is deep enough for white as it is.
		ui.Box().PassThrough(true).Style(fills, s.Radius(26), ui.LiveOpacity(in),
			ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: s.RGBA(0, 0, 0, 0.35), At: 0},
				{Color: s.RGBA(0, 0, 0, 0.1), At: 1},
			}}))
		room := now(func() s.Attr {
			_, side, gap := fmFit(a.pageWidth() - 2*pagePad)
			return s.Of(s.Padding(36, side), s.Gap(gap))
		})
		ui.Row().Style(fills, s.Dynamic(room), s.Align(s.Center)).Children(func() {
			a.fmCovers(tr)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconRadio).Style(square(14), s.TextColor(white.Alpha(0.75)))
					ui.Text(now(func() string {
						if onFM() {
							return radioLabel(pl.Radio())
						}
						return "私人 FM · " + fmModes[a.fmMode].label
					})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(white.Alpha(0.75)))
					when(a.aidjOverlayActive, a.djVoiceBadge)
				})
				when(func() bool { return tr() == nil }, a.fmIdle, func() { a.fmSong(tr) })
			})
		})
	})
}

// fmIdle says what the FM is, before it plays.
func (a *app) fmIdle() {
	ui.Text("听见更多好音乐").Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6))
	ui.Text("根据你的口味，一首接一首，不停推荐").Style(s.FontSize(13.5), s.TextColor(white.Alpha(0.75)))
	ui.Row().Style(s.Margin(18, 0, 0, 0)).Children(func() {
		label := now(func() string {
			if strings.HasPrefix(a.radioStarting, "fm:") {
				return "正在调频…"
			}
			return "开始收听"
		})
		pillButton(iconPlay, label, white, s.Hex("#1d1d1f")).OnClick(a.playFM)
	})
}

// fmSong is the song the FM plays, with the FM's controls.
func (a *app) fmSong(tr func() *music.Track) {
	pl := a.pl
	ui.Text(now(func() string {
		if t := tr(); t != nil {
			return t.Name
		}
		return ""
	})).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
	by(func() int {
		switch {
		case pl.Loading():
			return 0
		case pl.Err() != "":
			return 1
		}
		return 2
	}, func(state int) {
		switch state {
		case 0:
			ui.Text("正在缓冲…").Style(s.FontSize(14), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
		case 1:
			ui.Text(now(pl.Err)).Style(s.FontSize(14), s.TextColor(white), s.SingleLine(true))
		default:
			a.artistLinks(tr, white.Alpha(0.7), white, true).Style(s.FontSize(14), s.SingleLine(true))
		}
	})
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Margin(20, 0, 0, -8)).Children(func() {
		when(func() bool { return a.profile != nil }, func() {
			iconButton(iconTrash, 20, white.Alpha(0.8), "不喜欢").OnClick(a.trashFM)
		})
		a.likeButton(tr, 20, white.Alpha(0.8))
		ui.ButtonBase().Label("播放/暂停").OnClick(pl.TogglePlay).Style(square(56), centered, s.Radius(999), s.Shrink(0),
			s.Background(white), s.TextColor(s.Hex("#1d1d1f")), s.Hover(s.Scale(1.05)), s.Pressed(s.Scale(0.92)),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy})).
			Children(func() { nPlayPause(now(pl.Playing), just(float32(22))) })
		iconButton(iconNext, 20, white.Alpha(0.8), "下一首").OnClick(pl.Next)
		a.djToggleButton(just(white.Alpha(0.8)), just(white), 20, 36)
	})
}

// fmCoverKey keeps each queued cover's identity as it moves through the stack.
type fmCoverKey struct {
	id    music.TrackKey
	index int
}

type fmCoverItem struct {
	key   fmCoverKey
	track music.Track
	until time.Time
}

// Keep the departing cover above its successor until it has faded away.
type fmCoverStack struct {
	current fmCoverItem
	leaving []fmCoverItem
}

const fmCoverExit = 340 * time.Millisecond

var fmCoverMove = ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond}}
var fmCoverLeave = ui.Animation{Duration: fmCoverExit, Ease: ui.CubicBezier(0.3, 0, 0.7, 1)}

// A fmCoverSlot is a cover of the stack and where it stands in it.
type fmCoverSlot struct {
	fmCoverItem
	role int
}

const (
	fmCoverNext = iota
	fmCoverCurrent
	fmCoverLeaving
)

// fmCovers lets the next queued cover come forward as the current one leaves.
func (a *app) fmCovers(tr func() *music.Track) {
	size := now(a.fmCoverSize)
	c := ui.Current()
	// The covers there are, from the back of the stack to the front.
	slots := ui.NewMemoFunc(now(func() []fmCoverSlot {
		t := tr()
		if t == nil {
			a.fmCoversState = fmCoverStack{}
			return nil
		}
		queue := a.pl.Queue()
		order, at := a.pl.PlayOrder()
		if at < 0 || at >= len(order) {
			return nil
		}
		current, next := order[at], a.pl.NextIndex()
		key := fmCoverKey{t.Key(), current}
		state, now := &a.fmCoversState, c.Now()
		if state.current.key != key {
			if state.current.track.ID != "" {
				old := state.current
				old.until = now.Add(fmCoverExit)
				state.leaving = append(state.leaving, old)
				// Read again once it has faded, to let it go.
				c.After(fmCoverExit, func() {})
			}
			state.current = fmCoverItem{key: key, track: *t}
		}
		// A quick reversal can put a departing cover back into the queue.
		kept := state.leaving[:0]
		for _, item := range state.leaving {
			if !now.Before(item.until) || item.key == key || next >= 0 && item.key == (fmCoverKey{queue[next].Key(), next}) {
				continue
			}
			kept = append(kept, item)
		}
		clear(state.leaving[len(kept):])
		state.leaving = kept
		var list []fmCoverSlot
		if next >= 0 && next != current {
			list = append(list, fmCoverSlot{fmCoverItem{key: fmCoverKey{queue[next].Key(), next}, track: queue[next]}, fmCoverNext})
		}
		list = append(list, fmCoverSlot{state.current, fmCoverCurrent})
		for i := len(state.leaving) - 1; i >= 0; i-- {
			list = append(list, fmCoverSlot{state.leaving[i], fmCoverLeaving})
		}
		return list
	}), nil)
	move := ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: fmCoverMove})
	leave := ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: fmCoverLeave})
	ui.Box().Style(s.Width(func() float32 { return size() + fmCoverBeside }), s.Height(size), s.Shrink(0)).Children(func() {
		when(func() bool { return tr() == nil }, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), square(size), s.Radius(14), s.Background(white.Alpha(0.12)), centered).Children(func() {
				ui.Icon(iconRadio).Style(square(64), s.TextColor(white.Alpha(0.85)))
			})
		})
		// By their keys alone, so that a cover stays as it changes place.
		keys := func() []fmCoverKey {
			list := slots.Get()
			out := make([]fmCoverKey, len(list))
			for i, x := range list {
				out[i] = x.key
			}
			return out
		}
		ui.For(now(keys), func(k fmCoverKey) fmCoverKey { return k }, func(k fmCoverKey) {
			var it fmCoverSlot
			slot := func() fmCoverSlot {
				for _, x := range slots.Get() {
					if x.key == k {
						it = x
					}
				}
				return it
			}
			track := slot().track
			label := now(func() string {
				switch x := slot(); x.role {
				case fmCoverNext:
					return "下一首封面：" + x.track.Name
				case fmCoverCurrent:
					return "当前封面：" + x.track.Name
				}
				return ""
			})
			pose := now(func() s.Attr {
				switch slot().role {
				case fmCoverNext:
					return s.Of(s.X(34), s.Y(0), s.Scale((size()-32)/size()), s.Rotate(4), s.Opacity(1), move)
				case fmCoverCurrent:
					scale := float32(1)
					if !a.pl.Playing() {
						scale = 0.94
					}
					return s.Of(s.X(0), s.Y(0), s.Scale(scale), s.Rotate(0), s.Opacity(1), move)
				}
				return s.Of(s.X(-42), s.Y(3), s.Scale(0.96), s.Rotate(-2), s.Opacity(0), leave)
			})
			// Fixed geometry keeps the cover on the compositor throughout the move.
			ui.Box().Label(label).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), square(size), s.Radius(14), s.Background(white.Alpha(0.12)),
				s.Shadow(s.BoxShadow{Y: 20, Blur: 44, Spread: -10, Color: s.RGBA(0, 0, 0, 0.55)}), s.Dynamic(pose), s.Enter(s.Opacity(0))).
				Children(func() { a.coverFill(just(track.Album.ImageURL), 600, 14) })
		})
	})
}

// heartCard starts heart mode: songs like those the listener likes. A card
// as the settings' are, quiet under the FM card, the one banner of the page:
// a heart on a square of the accent, what it does, and its button.
func (a *app) heartCard() {
	on := func() bool { return a.pl.Radio() == heartRadio }
	row := ui.Row().Style(s.Padding(18, 22), s.Gap(18), s.Radius(20), s.Align(s.Center), s.Background(pal.hover), s.BorderWidth(0.5), s.BorderColor(pal.hairline))
	row.Children(func() {
		ui.Box().Style(square(48), s.Radius(14), centered, s.Shrink(0), s.Background(pal.accent.Alpha(0.16)), s.TextColor(pal.accent)).
			Children(func() { ui.Icon(iconHeartFill).Style(square(22)) })
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text("从你喜欢的音乐出发").Style(s.FontSize(16), s.FontWeight(700))
			ui.Text("根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").Style(s.FontSize(13), s.TextColor(pal.muted), s.LineHeight(1.4))
		})
		when(on, func() {
			pillButton(iconX, "退出心动模式", pal.press, pal.text).OnClick(a.exitRadio)
		})
		label := now(func() string {
			switch {
			case a.profile == nil:
				return "登录后开启"
			case on():
				return "正在播放"
			case a.radioStarting == heartRadio:
				return "正在开启…"
			}
			return "开启心动模式"
		})
		pillButton(iconHeartFill, label, pal.accent, pal.onAccent).OnClick(a.startHeartMode)
	})
}
