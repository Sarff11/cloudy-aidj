package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The player's controls of the windows on the new engine (nui_kit.go):
// those of ui_player.go, ui_like.go and ui_artist.go there.

// just is v at all times, for what may follow something but does not.
func just[T any](v T) func() T { return func() T { return v } }

// did is an event's fn, after which the windows show what it changed.
func (a *app) did(fn func()) func() {
	return func() {
		fn()
		a.redraw()
	}
}

// nTicks changes as the times shown next change (tickTimes), the time left
// too if left: a time shown reads it.
func (a *app) nTicks(l *live, left bool) func() int {
	n, c := ui.NewSignal(0), ui.Current()
	stop := func() {}
	ui.Effect(func() {
		l.rev.Get()
		n.Get()
		stop()
		stop = func() {}
		if !a.pl.Playing() || !a.pl.Ready() {
			return
		}
		var dur time.Duration
		if left {
			dur = a.pl.Duration()
		}
		stop = c.After(nextTimeTick(a.pl.Position(), dur, a.pl.Speed()), func() { n.Set(n.Peek() + 1) })
	})
	return from(l, n.Get)
}

// nScrubber is scrubber: how far the track is, to be dragged elsewhere.
// ticks (nTicks) has the slider's value follow the music, for the keys and
// for assistive technology; the bar itself paints as often as it moves.
func (a *app) nScrubber(l *live, st *scrubState, ticks func() int, track, fill, smoke func() s.Color, height float32) ui.Element {
	pl := a.pl
	dur := from(l, func() float64 { return max(pl.Duration().Seconds(), 1) })
	at := ui.NewSignal(0.0)
	over, held, px := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(float32(0))
	seek := func() { pl.Seek(secs(min(at.Peek(), max(0, pl.Duration().Seconds()-1)))) }

	bar := ui.SliderBase(at, 0, dur).Label("播放进度").FocusRing(false).
		OnHover(over.Set).
		OnPointerMove(func(x, _ float32) { px.Set(x) }).
		OnPress(func(down bool) {
			held.Set(down)
			st.held, st.active = down, down
			if !down {
				// Let go: there, but not right at the end, which would end
				// the song as it begins to play.
				seek()
				a.redraw()
			}
		}).
		OnChange(func() {
			st.v = at.Peek()
			if !st.held {
				seek() // by the keys
				a.redraw()
			}
		})
	// It takes hold scrubTouch over and under what it takes up, as scrubber.
	bar.Style(s.Height(height+2*scrubTouch), s.Margin(-scrubTouch, 0), s.Cursor(s.CursorPointer))
	ui.Watch(func() float64 {
		ticks()
		if held.Get() {
			return at.Get()
		}
		return pl.Position().Seconds()
	}, func(v, _ float64) {
		st.v = v
		at.Set(v)
	})

	hot := func() bool { return over.Get() || held.Get() }
	thick := ui.AnimateTo(func() float32 {
		if hot() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knobs := ui.Snappy
	if st.lens {
		knobs = nSwap
	}
	knob := ui.AnimateTo(func() float32 {
		if st.lens && held.Get() {
			return 1.25
		}
		return b2f(hot())
	}, knobs)
	smoking := ui.AnimateTo(from(l, func() float32 {
		return b2f(smoke().A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !held.Get())
	}), ui.Animation{Duration: 600 * time.Millisecond})
	named := ui.AnimateTo(from(l, func() float32 {
		if over.Get() && !held.Get() {
			if ch, ok := chorusUnder(a.chorus.shown, px.Get(), 0, bar.LayoutBounds().W, pl.Duration().Seconds()); ok {
				st.chorusNamed = ch
				return 1
			}
		}
		return 0
	}), ui.Animation{Duration: 120 * time.Millisecond})
	near := ui.AnimateTo(func() float32 { return b2f(hot()) }, nHover.Animation)

	bar.Draw(drawn(func(p painter, r ui.Rect) {
		choruses, since := a.choruses(p.Now())
		a.drawScrub(p, r, st, scrubLook{track: track(), fill: fill(), smoke: smoke(), height: height,
			thick: thick.Peek(), knob: knob.Peek(), smoking: smoking.Peek(),
			choruses: choruses, since: since, near: near.Peek(), named: named.Peek()})
	}))
	ui.Effect(func() {
		l.rev.Get()
		at.Get()
		thick.Get()
		knob.Get()
		smoking.Get()
		named.Get()
		near.Get()
		bar.Repaint()
	})
	return bar
}

// plus is size, more larger.
func plus(size func() float32, more float32) func() float32 {
	return func() float32 { return size() + more }
}

// nIconButton is iconButton: an icon size across in the color ink, on a
// round button.
func (a *app) nIconButton(icon func() *ui.SVG, size func() float32, ink func() s.Color, label func() string, press func()) ui.Element {
	return a.nRoundButton(plus(size, 16), ink, label, press, func() {
		ui.Icon(func() *ui.SVG { return icon() }).Style(s.Width(size), s.Height(size))
	})
}

// nTransport is transport: the play mode, previous, play and next, in color,
// the mode in on, or dim in order.
func (a *app) nTransport(l *live, color, dim, on func() s.Color, size float32) ui.Element {
	pl := a.pl
	return ui.Row().Style(s.Gap(size*0.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		mode := from(l, pl.Mode)
		a.nIconButton(func() *ui.SVG { return modeIcon(mode()) }, just(size*0.62), func() s.Color {
			if mode() == player.ModeOrder {
				return dim()
			}
			return on()
		}, func() string { return mode().Name() }, a.did(func() { a.say("mode", pl.CycleMode().Name()) }))
		a.nIconButton(just(iconPrev), just(size*0.85), color, says("上一首"), a.did(pl.Prev))
		a.nPlayButton(l, just(size*1.25), color)
		a.nIconButton(just(iconNext), just(size*0.85), color, says("下一首"), a.did(pl.Next))
		// As wide as the mode's button, for play to stay in the middle.
		ui.Box().Style(s.Width(size*0.62+16), s.Height(1))
	})
}

// nPlayButton is playButton, which plays and pauses.
func (a *app) nPlayButton(l *live, size func() float32, color func() s.Color) ui.Element {
	return a.nRoundButton(plus(size, 16), color, says("播放/暂停"), a.did(a.pl.TogglePlay), func() { nPlayPause(from(l, a.pl.Playing), size) })
}

// nLikeButton is likeButton for the track tr is: its heart, in color until
// it is liked, or the heart's room where it has none.
func (a *app) nLikeButton(l *live, tr func() *music.Track, size func() float32, color, likedColor func() s.Color) ui.Element {
	return a.heartOf(l, tr, size, color, likedColor, just(iconHeart), just(iconHeartFill))
}

// heartOf is nLikeButton of the icons outline and, once liked, filled.
func (a *app) heartOf(l *live, tr func() *music.Track, size func() float32, color, likedColor func() s.Color, outline, filled func() *ui.SVG) ui.Element {
	tr = from(l, tr)
	liked := ui.NewMemo(func() bool { t := tr(); return t != nil && a.isLiked(t) })
	pop := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := ui.Box().Style(s.Width(plus(size, 16)), s.Height(plus(size, 16)), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))
	bursting, start := false, time.Time{}
	wrap.Children(func() {
		ui.Show(func() bool { t := tr(); return t != nil && !heartless(t) }, func() {
			ui.Box().Style(ui.LivePose(func() s.Transform { return s.Transform{Scale: pop.Get()} })).Children(func() {
				a.nIconButton(func() *ui.SVG {
					if liked.Get() {
						return filled()
					}
					return outline()
				}, size, func() s.Color {
					if liked.Get() {
						return likedColor()
					}
					return color()
				}, func() string {
					if liked.Get() {
						return "取消喜欢"
					}
					return "喜欢"
				}, a.did(func() {
					t := a.pl.Current()
					if now := ui.Untrack(tr); now != nil {
						t = now
					}
					if t == nil {
						return
					}
					switch {
					case a.profile == nil:
					case liked.Peek():
						pop.Jump(0.8)
						pop.Set(1)
					default:
						pop.Jump(0.2)
						pop.Set(1)
						bursting, start = true, time.Time{}
						wrap.Repaint()
					}
					a.toggleLike(t)
				}))
			})
		})
	})
	wrap.DrawOver(drawn(func(p painter, r ui.Rect) {
		if !bursting {
			return
		}
		if start.IsZero() {
			start = p.Now()
		}
		if bursting = drawBurst(p, r, size(), p.Now().Sub(start), likedColor()); bursting {
			p.AnimationFrame()
		}
	}))
	ui.Effect(func() {
		if t := tr(); t != nil && t.IsEpisode() {
			a.askProgramLikes([]music.Ref{t.EpisodeRef()})
		}
	})
	return wrap
}

// nArtistLinks is artistLinks of the track tr is.
func (a *app) nArtistLinks(l *live, tr func() *music.Track, color, hover s.Color, st s.Attr) {
	type credits struct {
		track music.TrackKey
		names string
	}
	tr = from(l, tr)
	ui.DynamicOn(func() credits {
		t := tr()
		if t == nil {
			return credits{}
		}
		return credits{t.Key(), t.ArtistNames()}
	}, func(credits) {
		t := ui.Untrack(tr)
		if t == nil {
			return
		}
		ui.RichText(func() {
			for i, ar := range t.Artists {
				if i > 0 {
					ui.Text(", ")
				}
				to := route{page: pageArtist, ref: music.Ref{Source: t.Source, ID: ar.ID}}
				if t.ShowID != "" {
					to = route{page: pagePodcast, ref: music.Ref{Source: t.Source, ID: t.ShowID}}
				} else if ar.ID == "" {
					ui.Text(ar.Name)
					continue
				}
				ui.Link(ar.Name, "").OnClick(func() { a.openPage(to) }).Style(s.TextColor(color), s.Hover(s.TextColor(hover)))
			}
		}).Style(s.TextColor(color), st)
	})
}

// nLevels are n bars of the music's levels, w by h, in color.
func (a *app) nLevels(l *live, bars *barState, w, h float32, n int, minH float32, color func() s.Color) ui.Element {
	box := ui.Box().Style(s.Width(w), s.Height(h), s.Shrink(0))
	box.Draw(drawn(func(p painter, r ui.Rect) {
		lv, on := a.pl.Levels()
		bars.step(p.Now(), lv, on)
		drawBars(p, r, bars, n, color(), minH)
		if on || bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	}))
	// They stopped asking for frames as the music did.
	ui.Effect(func() {
		l.rev.Get()
		box.Repaint()
	})
	return box
}

// nScrollVolume is scrollVolume.
func (a *app) nScrollVolume(ev ui.ScrollEvent) bool {
	return a.scrollVolume(ev)
}

// nDisc is barDisc of the track tr is: its cover, turning as a record.
func (a *app) nDisc(l *live, tr func() *music.Track, size func() float32, frame func() time.Duration) ui.Element {
	tr = from(l, tr)
	art := func() *artwork {
		t := tr()
		if t == nil {
			return nil
		}
		return a.art.get(sizedImage(t.Album.ImageURL, 120), false)
	}
	pic := ui.NewMemo(func() *ui.Bitmap { return bitmap(art()) })
	in := nArtIn(func() bool { return pic.Get() != nil })
	box := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(999), s.Shrink(0),
		s.Background(from(l, func() s.Color {
			if pic.Get() != nil {
				return a.pal.hover.Alpha(0)
			}
			return a.pal.hover
		})))
	box.Draw(drawn(func(p painter, r ui.Rect) {
		if a.drawDisc(p, r, pic.Peek(), in.Peek()) {
			p.After(frame())
		}
	}))
	ui.Effect(func() {
		l.rev.Get()
		pic.Get()
		in.Get()
		box.Repaint()
	})
	return box
}

// A nFlash is on for volumeShown after each touch.
type nFlash struct {
	on   *ui.Signal[bool]
	c    *ui.Context
	stop func()
}

func newFlash() *nFlash {
	return &nFlash{on: ui.NewSignal(false), c: ui.Current(), stop: func() {}}
}

func (f *nFlash) touch() {
	f.stop()
	f.on.Set(true)
	f.stop = f.c.After(volumeShown, func() { f.on.Set(false) })
}

// nMuteButton is muteButton.
func (a *app) nMuteButton(l *live, color func() s.Color) ui.Element {
	return a.nIconButton(from(l, func() *ui.SVG {
		if a.volume == 0 {
			return iconMute
		}
		return iconVolume
	}), just(float32(16)), color, says("静音"), a.did(a.toggleMute))
}

// nVolumeBar is volumeBar: a slim volume slider, its percent over it while
// it moves and as moved says.
func (a *app) nVolumeBar(l *live, width func() float32, color, track, digits, back func() s.Color, moved *nFlash) ui.Element {
	v := ui.NewSignal(a.volume)
	ui.Watch(from(l, func() float64 { return a.volume }), func(now, _ float64) { v.Set(now) })
	over, held := ui.NewSignal(false), ui.NewSignal(false)
	hot := func() bool { return over.Get() || held.Get() }
	thick := ui.AnimateTo(func() float32 {
		if hot() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 { return b2f(hot()) }, ui.Snappy)
	shown := ui.AnimateTo(func() float32 { return b2f(held.Get() || moved.on.Get()) }, ui.Animation{Duration: 220 * time.Millisecond, NonMotion: true})
	return ui.Box().Style(s.Width(width), s.Height(16)).Children(func() {
		sl := ui.SliderBase(v, 0, 1).FocusRing(false).Label("音量").OnHover(over.Set).
			OnPress(func(down bool) {
				held.Set(down)
				moved.touch()
			}).
			OnChange(func() {
				a.volume = v.Peek()
				a.pl.SetVolume(a.volume)
				a.keepVolume()
				moved.touch()
				l.changed()
			}).
			Style(s.Width(width), s.Height(16+2*volumeTouch), s.Position(s.Absolute), s.Top(-volumeTouch), s.Left(0), s.Cursor(s.CursorPointer))
		sl.Draw(drawn(func(p painter, r ui.Rect) {
			a.drawVolume(p, r, float32(v.Peek()), thick.Peek(), knob.Peek(), ui.Untrack(color), ui.Untrack(track))
		}))
		ui.Effect(func() {
			l.rev.Get()
			v.Get()
			thick.Get()
			knob.Get()
			sl.Repaint()
		})
		label := ui.Text(func() string { return fmt.Sprintf("%d%%", int(v.Get()*100+0.5)) }).PassThrough(true).Style(
			s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(func() s.Color { return digits() }), s.TextAlign(s.Center),
			s.Position(s.Absolute), s.Top(-17), ui.LiveOpacity(shown))
		if back != nil {
			label.Style(s.Left(func() float32 { return width()/2 - 22 }), s.Width(44), s.PaddingY(1), s.Radius(8),
				s.Background(func() s.Color { return back() }))
		} else {
			label.Style(s.Left(0), s.Right(0))
		}
	})
}

// nSeekKeys is seekKeys.
func (a *app) nSeekKeys() {
	for key, d := range map[ui.Key]time.Duration{ui.KeyLeft: -seekStep, ui.KeyRight: seekStep} {
		ui.Shortcut(0, key, a.did(func() { a.seekBy(d) }))
	}
}
