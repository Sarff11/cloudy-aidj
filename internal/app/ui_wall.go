package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState is the wall as the pointer and the trackpad move it.
type wallState struct {
	off   ui.Point // where Draggable rests it
	pan   ui.Point // where the trackpad moved it, besides
	shown ui.Point // where Draggable showed it in the last frame
	// The song the wall last brought into view, none until it shows.
	track music.TrackKey
	find  wallFind
}

// wallLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func (a *app) wallPane(v *npView) {
	// The song starts under the tabs, which are over its left.
	top := topBar() + npTabsHeight
	songH := func() float32 { return min(max(v.h()*0.36, 200), 320) }
	// The wall goes on under the foot of the song, into the frost; at
	// rest, its first row is clear of the frost and its last of the
	// controls' blur, which only covers going by pass under.
	const frost, foot = 72, 112
	wallY := func() float32 { return top + songH() - frost/2 }
	a.wall(wallY, v.w, func() float32 { return v.h() - wallY() }, frost, foot, frost)
	whole := func() ui.Rect { return ui.Rect{W: ui.Untrack(v.w), H: ui.Untrack(v.h)} }
	// Up into the frost, covers blur more and more and fade into the
	// backdrop, painted again over them, opaque by the frost's top: there
	// it shows what shows above it, so that no edge does.
	frosted := ui.Box().Key("wall-frost").Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, whole(), r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// Down under the controls, they blur and fade most of the way, for
	// the controls to read over them.
	footed := ui.Box().Key("wall-foot").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, whole(), r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	// Another song's backdrop is another canvas, which they paint from.
	for _, el := range []ui.Element{frosted, footed} {
		redrawn(el, func() { v.accent() })
	}
	a.wallSong(top, songH)
	a.wallBar(v.accent)
	// Searching, they show with the pointer out of the window too.
	a.npTabsRow(v, func() bool { return v.controls() || a.wallState.find.open }, a.wallFindField)
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func (a *app) wallSong(top float32, h func() float32) {
	pl := a.pl
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h),
		s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		by(func() music.TrackKey {
			if tr := pl.Current(); tr != nil {
				return tr.Key()
			}
			return music.TrackKey{}
		}, func(key music.TrackKey) {
			if tr := ui.Untrack(pl.Current); tr != nil {
				a.wallPlaying(*tr, func() float32 { return h() - 48 })
			}
		})
	})
}

// wallPlaying is the cover, size across, and the words of the song tr,
// the one playing.
func (a *app) wallPlaying(tr music.Track, size func() float32) {
	pl, c := a.pl, ui.Current()
	// The song playing while it is tr still, as what has changed about it.
	song := func() *music.Track {
		if cur := pl.Current(); cur != nil && cur.Key() == tr.Key() {
			return cur
		}
		return &tr
	}
	// Not Now Playing's cover, which the pointer tilts and flings: here
	// the wall is what the pointer moves.
	pic := ui.NewMemo(now(func() *ui.Bitmap { return bitmap(a.art.get(sizedImage(song().Album.ImageURL, 600), true)) }))
	in := nArtIn(func() bool { return pic.Get() != nil })
	breathes := ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}})
	cov := ui.Box().Style(square(size), s.Radius(14), s.Shadow(s.BoxShadow{Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}),
		s.Dynamic(now(func() s.Attr {
			if pl.Playing() {
				return s.Of(s.Scale(1), breathes)
			}
			return s.Of(s.Scale(0.92), breathes)
		})))
	cov.Children(func() {
		ui.Show(func() bool { return in.Get() < 1 }, func() {
			ui.Box().Style(fills, s.Radius(14), s.Background(white.Alpha(0.08)))
		})
		artImage(pic.Get, 14, in)
	})
	ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
		by(pl.Radio, func(r string) {
			if r != "" {
				a.radioChip(r)
			}
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(now(func() string { return song().Name })).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			a.likeButton(song, 20, white.Alpha(0.7))
			a.songMenu(&tr, 20, white.Alpha(0.7)).Style(s.Margin(0, -8, 0, 0))
		})
		a.artistLinks(song, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
		a.wallLines(c)
	})
}

// wallLines are the line sung of the song playing, and the next.
func (a *app) wallLines(c *ui.Context) {
	pl := a.pl
	// The line sung and the one after it, "" where there is none, and when
	// that one begins.
	at := func() (sung, next string, until time.Duration) {
		lines, _ := pl.Lyrics()
		if len(lines) == 0 {
			return "", "", 0
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		if cur >= 0 {
			sung = lines[cur].Text
		}
		if cur+1 < len(lines) {
			next, until = lines[cur+1].Text, lines[cur+1].At-pos+20*time.Millisecond
		}
		return sung, next, until
	}
	// Read again as the next line begins.
	turn := ticking(func() time.Duration {
		_, _, until := at()
		return until
	}, func() bool {
		_, _, until := at()
		return pl.Playing() && until > 0
	})
	when(func() bool { lines, _ := pl.Lyrics(); return len(lines) > 0 }, func() {
		ui.Text(now(func() string {
			turn()
			sung, _, _ := at()
			return sung
		})).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
		ui.Text(now(func() string {
			turn()
			_, next, _ := at()
			return next
		})).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
	})
}

// wallKey keys a cover of the wall: where it is in the queue, and the song.
type wallKey struct {
	i  int
	id music.TrackKey
}

// wall lays the queue's covers out in an area from y down to the
// window's foot, w×h, its first row top down from the area's top and its
// last foot above its foot, frost the height of the frost over its top.
func (a *app) wall(y, w, h func() float32, top, foot, frost float32) {
	pl, ws, c := a.pl, &a.wallState, ui.Current()
	lay := func() wallLayout { return layWall(len(pl.Queue()), w(), h(), top, foot) }
	playing := func() int {
		if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
			return order[at]
		}
		return -1
	}
	// bring takes the wall to what it is to show.
	bring := func() {
		queue, l, playing := pl.Queue(), lay(), playing()
		// Shown, the wall brings the song playing to its middle; after, it
		// glides to the next as little as shows it, unless held.
		if tr := pl.Current(); tr != nil && tr.Key() != ws.track && playing >= 0 {
			if ws.track == (music.TrackKey{}) {
				ws.pan, ws.off = ui.Point{}, l.centre(playing, w(), h(), top, foot)
				ws.shown = ws.off
			} else if ws.find.finding() {
				// The wall is where the search took it.
			} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w(), h(), top, foot) {
				ws.off = subPoint(l.centre(playing, w(), h(), top, foot), ws.pan)
			}
			ws.track = tr.Key()
		}
		// Searched, it goes to the song found, its cover to the middle, and
		// from there as the pointer moves it.
		f := &ws.find
		f.search(queue)
		foundAt := f.current()
		if !f.finding() {
			f.shown = -1
		} else if foundAt >= 0 && foundAt != f.shown {
			ws.off = subPoint(l.centre(foundAt, w(), h(), top, foot), ws.pan)
			f.shown = foundAt
		}
	}
	ui.Untrack(func() int { bring(); return 0 })
	off, shown := ui.NewSignal(ws.off), ui.NewSignal(ws.off)
	ui.Watch(shown.Get, func(at, _ ui.Point) { ws.shown = at })
	bounds := &ui.Rect{}
	last := ws.off
	type due struct {
		rev  int
		off  ui.Point
		w, h float32
	}
	view := here()
	ui.Watch(func() due { return due{view.rev.Get(), off.Get(), w(), h()} }, func(at, _ due) {
		if at.off != last {
			ws.off, last = at.off, at.off // let go of, it rests there
		}
		bring()
		*bounds = lay().bounds
		bounds.X -= ws.pan.X
		bounds.Y -= ws.pan.Y
		if ws.off != last {
			last = ws.off
			off.Set(ws.off)
		}
	})
	glide := wallGlide
	if a.motion == motionOff {
		glide = ui.Animation{Duration: time.Millisecond}
	}

	// Covers go only into the frost, never past it over the song: the area
	// clips them, standing still as they move in it.
	area := ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	// The trackpad and the wheel move it at once: the fingers carry it,
	// and their momentum, as far as it goes.
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		dx, dy := ev.Distance()
		ws.off = ws.shown // a glide stops where it shows
		at := addPoint(ws.shown, ws.pan)
		ws.pan = subPoint(lay().clamp(ui.Point{X: at.X - dx, Y: at.Y - dy}), ws.shown)
		return true
	})
	area.Children(func() {
		dragging, pressed := ui.NewSignal(false), ui.NewSignal(false)
		over, py := ui.NewSignal(-1), ui.NewSignal(float32(0))
		// The cover under the pointer. Not one under the controls, nor deep
		// in the frost.
		pointed := func() int {
			i := over.Get()
			if i < 0 || i >= len(pl.Queue()) || dragging.Get() {
				return -1
			}
			if at := shown.Get().Y + ws.pan.Y + py.Get(); at <= frost/2 || at >= ui.Untrack(h)-foot {
				return -1
			}
			return i
		}
		plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Dynamic(now(func() s.Attr {
				l := lay()
				return s.Of(s.Width(float32(l.cols)*wallPitch), s.Height(float32(l.rows)*wallPitch))
			})),
			ui.LivePose(now(func() s.Transform { return s.Transform{X: ws.pan.X, Y: ws.pan.Y} })),
		).Draggable(off, ui.DraggableOptions{Bounds: bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: glide,
			Dragging: dragging, Shown: shown})
		plane.Style(s.When(func() bool { return pointed() >= 0 }, s.Cursor(s.CursorPointer)))
		// The covers take no press of their own, which would keep it from
		// dragging the wall: a click is the plane's, on the one under the
		// pointer.
		plane.OnPointerMove(func(_, y float32) { py.Set(y) })
		plane.OnPointer(func(ev ui.PointerEvent) { py.Set(ev.Y) })
		plane.OnPress(pressed.Set)
		plane.OnClick(func() {
			i, queue := pointed(), pl.Queue()
			if i >= 0 && i != playing() && !queue[i].Unavailable {
				if ws.find.finding() {
					a.closeWallFind()
				}
				pl.Jump(i)
			}
		})
		// The rows sway while the song plays, and settle while it is paused.
		swaying := func() bool { return pl.Playing() && !c.Preferences().ReduceMotion }
		turn := ticking(func() time.Duration {
			_, d := rowSwayTarget(0, c.Now())
			return d
		}, swaying)
		sway := ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut}})
		settle := ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}}})
		// Only the covers in view, or nearly, as far as the rows sway.
		rows := ui.NewMemoFunc(now(func() []int {
			at, l := addPoint(shown.Get(), ws.pan), lay()
			r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
			r1 := min(l.rows-1, int(math.Floor(float64((h()-at.Y)/wallPitch))))
			var list []int
			for r := r0; r <= r1; r++ {
				// Under the frost's opaque top, a row is not built.
				if at.Y+float32(r)*wallPitch+wallTile >= frost*0.1 {
					list = append(list, r)
				}
			}
			return list
		}), slices.Equal)
		plane.Children(func() {
			ui.For(rows, func(r int) wallRow { return wallRow(r) }, func(r int) {
				covers := ui.NewMemoFunc(now(func() []wallKey {
					at, l, queue := addPoint(shown.Get(), ws.pan), lay(), pl.Queue()
					c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
					c1 := min(l.cols-1, int(math.Floor(float64((w()-at.X+wallSway)/wallPitch))))
					var list []wallKey
					for col := c0; col <= c1; col++ {
						if i := r*l.cols + col; i < len(queue) {
							list = append(list, wallKey{i, queue[i].Key()})
						}
					}
					return list
				}), slices.Equal)
				// A row sways as a pose, in frames that only paint.
				row := ui.Box().Style(s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0), s.Height(wallTile),
					s.Dynamic(now(func() s.Attr { return s.Width(float32(lay().cols) * wallPitch) })),
					s.Enter(s.X(0)), s.Dynamic(now(func() s.Attr {
						turn()
						if !swaying() {
							return s.Of(s.X(0), settle)
						}
						to, _ := rowSwayTarget(r, c.Now())
						return s.Of(s.X(to), sway)
					})))
				row.Children(func() {
					ui.For(covers, func(k wallKey) wallKey { return k }, func(k wallKey) {
						queue := pl.Queue()
						if k.i >= len(queue) {
							return
						}
						look := ui.NewMemo(now(func() wallLook {
							f, hover, playing := &ws.find, pointed() == k.i, playing() == k.i
							foundAt := f.current()
							look := wallLook{playing: playing, caption: hover, lift: 1}
							switch {
							case playing || f.finding() && k.i == foundAt:
								look.lift = 1.08
							case hover && pressed.Get():
								look.lift = 0.96
							case hover:
								look.lift = 1.04
							}
							if f.finding() {
								f.search(pl.Queue())
								look.match, look.at = f.hit[k.i], k.i == f.current()
								look.dim = !look.match && !hover
								look.caption = look.caption || look.at
							}
							return look
						}))
						tile := a.wallTile(k.i, queue[k.i], look.Get)
						// A queue grown lays its rows longer.
						tile.Style(s.Dynamic(now(func() s.Attr { return s.Left(float32(k.i%max(1, lay().cols)) * wallPitch) })))
						tile.OnHover(func(in bool) {
							if in {
								over.Set(k.i)
							} else if over.Peek() == k.i {
								over.Set(-1)
							}
						})
					})
				})
			})
		})
	})
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallLook is how a cover of the wall shows: the song playing ringed, the
// one under the pointer saying what it is, and searched, those that match
// glowing, the one the wall is at the most, and the others dim.
type wallLook struct {
	playing, caption bool
	match, at, dim   bool
	lift             float32
}

// wallTile is the cover of the i-th song of the queue, tr, on its row.
func (a *app) wallTile(i int, tr music.Track, look func() wallLook) ui.Element {
	unavailable := func() bool {
		if q := a.pl.Queue(); i < len(q) && q[i].Key() == tr.Key() {
			return q[i].Unavailable
		}
		return tr.Unavailable
	}
	lift := ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}}})
	tile := ui.Box().Label(tr.Name).Style(s.Position(s.Absolute), s.Top(0), square(wallTile), s.Radius(14),
		s.Dynamic(now(func() s.Attr { return s.Of(s.Scale(look().lift), lift) })),
		s.When(now(unavailable), s.Opacity(0.4)),
		s.When(func() bool { return look().playing }, s.Shadow(s.BoxShadow{Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)})))
	a.songContext(tile, &tr, music.Ref{})
	tile.Children(func() {
		when(func() bool { return a.wallState.find.used }, func() { a.wallGlow(&tr, look) })
		// It dims apart from the pose of the tile, whose spring overshoots.
		fade := ui.Animate(&ui.Transition{Opacity: true, Animation: a.wallFade()})
		art := ui.Box().Style(square(wallTile), s.Dynamic(now(func() s.Attr {
			if look().dim {
				return s.Of(s.Opacity(wallDim), fade)
			}
			return s.Of(s.Opacity(1), fade)
		})))
		art.Children(func() { a.cover(tr.Album.ImageURL, 240, wallTile, 14) })
		ui.Show(func() bool { return look().caption }, func() {
			// Its name and artists over a shade along its foot, on the
			// cover, so that they move with it.
			ui.Column().PassThrough(true).Style(fills, s.Radius(14), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white),
				ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0})).
				Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
					if names := tr.ArtistNames(); names != "" {
						ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
					}
				})
		})
		ui.Show(func() bool { return look().playing }, func() {
			ui.Box().PassThrough(true).Style(fills, s.Radius(14), s.BorderWidth(2), s.BorderColor(now(func() s.Color {
				if look().dim {
					return white.Alpha(0.35) // what is found stands out, not what plays
				}
				return white.Alpha(0.9)
			})))
		})
	})
	return tile
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func (a *app) wallBar(accent func() s.Color) {
	ticks := a.nTicks(here(), true)
	pl := a.pl
	ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)).Children(func() {
		a.scrubber(&a.npScrub, just(white.Alpha(0.18)), just(white.Alpha(0.9)), func() s.Color { return accent().Mix(white, 0.35) }, 14)
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(now(func() string {
					ticks()
					return clock(pl.Position())
				})).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(just(white), just(white.Alpha(0.45)), just(white), 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(now(func() string {
					ticks()
					return "-" + clock(pl.Duration()-pl.Position())
				})).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
