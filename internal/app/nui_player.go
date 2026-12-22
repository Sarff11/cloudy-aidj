package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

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
	n, c := nui.NewSignal(0), nui.Current()
	stop := func() {}
	nui.Effect(func() {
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
func (a *app) nScrubber(l *live, st *scrubState, ticks func() int, track, fill, smoke func() ui.Color, height float32) nui.Element {
	pl := a.pl
	dur := from(l, func() float64 { return max(pl.Duration().Seconds(), 1) })
	at := nui.NewSignal(0.0)
	over, held, px := nui.NewSignal(false), nui.NewSignal(false), nui.NewSignal(float32(0))
	seek := func() { pl.Seek(secs(min(at.Peek(), max(0, pl.Duration().Seconds()-1)))) }

	bar := nui.SliderBase(at, 0, dur).Label("播放进度").FocusRing(false).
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
	nui.Effect(func() {
		ticks()
		if !held.Get() {
			st.v = pl.Position().Seconds()
			at.Set(st.v)
		}
	})

	hot := func() bool { return over.Get() || held.Get() }
	thick := nui.AnimateTo(func() float32 {
		if hot() {
			return 6
		}
		return 4
	}, nui.Snappy)
	knobs := nui.Snappy
	if st.lens {
		knobs = nSwap
	}
	knob := nui.AnimateTo(func() float32 {
		if st.lens && held.Get() {
			return 1.25
		}
		return b2f(hot())
	}, knobs)
	smoking := nui.AnimateTo(from(l, func() float32 {
		return b2f(smoke().A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !held.Get())
	}), nui.Animation{Duration: 600 * time.Millisecond})
	named := nui.AnimateTo(from(l, func() float32 {
		if over.Get() && !held.Get() {
			if ch, ok := chorusUnder(a.chorus.shown, px.Get(), 0, bar.LayoutBounds().W, pl.Duration().Seconds()); ok {
				st.chorusNamed = ch
				return 1
			}
		}
		return 0
	}), nui.Animation{Duration: 120 * time.Millisecond})
	near := nui.AnimateTo(func() float32 { return b2f(hot()) }, nHover.Animation)

	bar.Draw(drawn(func(p painter, r ui.Rect) {
		choruses, since := a.choruses(p.Now())
		a.drawScrub(p, r, st, scrubLook{track: track(), fill: fill(), smoke: smoke(), height: height,
			thick: thick.Peek(), knob: knob.Peek(), smoking: smoking.Peek(),
			choruses: choruses, since: since, near: near.Peek(), named: named.Peek()})
	}))
	nui.Effect(func() {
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
func (a *app) nIconButton(icon func() *ui.SVG, size func() float32, ink func() ui.Color, label func() string, press func()) nui.Element {
	return a.nRoundButton(plus(size, 16), ink, label, press, func() {
		nui.Icon(func() *nui.SVG { return nIcon(icon()) }).Style(s.Width(size), s.Height(size))
	})
}

// nTransport is transport: the play mode, previous, play and next, in color,
// the mode in on, or dim in order.
func (a *app) nTransport(l *live, color, dim, on func() ui.Color, size float32) nui.Element {
	pl := a.pl
	return nui.Row().Style(s.Gap(size*0.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		mode := from(l, pl.Mode)
		a.nIconButton(func() *ui.SVG { return modeIcon(mode()) }, just(size*0.62), func() ui.Color {
			if mode() == player.ModeOrder {
				return dim()
			}
			return on()
		}, func() string { return mode().Name() }, a.did(func() { a.say("mode", pl.CycleMode().Name()) }))
		a.nIconButton(just(iconPrev), just(size*0.85), color, says("上一首"), a.did(pl.Prev))
		a.nPlayButton(l, just(size*1.25), color)
		a.nIconButton(just(iconNext), just(size*0.85), color, says("下一首"), a.did(pl.Next))
		// As wide as the mode's button, for play to stay in the middle.
		nui.Box().Style(s.Width(size*0.62+16), s.Height(1))
	})
}

// nPlayButton is playButton, which plays and pauses.
func (a *app) nPlayButton(l *live, size func() float32, color func() ui.Color) nui.Element {
	return a.nRoundButton(plus(size, 16), color, says("播放/暂停"), a.did(a.pl.TogglePlay), func() { nPlayPause(from(l, a.pl.Playing), size) })
}

// nLikeButton is likeButton for the track tr is: its heart, in color until
// it is liked, or the heart's room where it has none.
func (a *app) nLikeButton(l *live, tr func() *music.Track, size func() float32, color, likedColor func() ui.Color) nui.Element {
	tr = from(l, tr)
	liked := nui.NewMemo(func() bool { t := tr(); return t != nil && a.isLiked(t) })
	pop := nui.NewAnimated(1, nui.Animation{Spring: nui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := nui.Box().Style(s.Width(plus(size, 16)), s.Height(plus(size, 16)), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))
	bursting, start := false, time.Time{}
	wrap.Children(func() {
		nui.Show(func() bool { t := tr(); return t != nil && !heartless(t) }, func() {
			nui.Box().Style(nui.LivePose(func() s.Transform { return s.Transform{Scale: pop.Get()} })).Children(func() {
				a.nIconButton(func() *ui.SVG {
					if liked.Get() {
						return iconHeartFill
					}
					return iconHeart
				}, size, func() ui.Color {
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
					if now := nui.Untrack(tr); now != nil {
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
	nui.Effect(func() {
		if t := tr(); t != nil && t.IsEpisode() {
			a.askProgramLikes([]music.Ref{t.EpisodeRef()})
		}
	})
	return wrap
}

// nArtistLinks is artistLinks of the track tr is.
func (a *app) nArtistLinks(l *live, tr func() *music.Track, color, hover ui.Color, st s.Attr) {
	type credits struct {
		track music.TrackKey
		names string
	}
	tr = from(l, tr)
	nui.DynamicOn(func() credits {
		t := tr()
		if t == nil {
			return credits{}
		}
		return credits{t.Key(), t.ArtistNames()}
	}, func(credits) {
		t := nui.Untrack(tr)
		if t == nil {
			return
		}
		nui.RichText(func() {
			for i, ar := range t.Artists {
				if i > 0 {
					nui.Text(", ")
				}
				to := route{page: pageArtist, ref: music.Ref{Source: t.Source, ID: ar.ID}}
				if t.ShowID != "" {
					to = route{page: pagePodcast, ref: music.Ref{Source: t.Source, ID: t.ShowID}}
				} else if ar.ID == "" {
					nui.Text(ar.Name)
					continue
				}
				nui.Link(ar.Name, "").OnClick(func() { a.openPage(to) }).Style(s.TextColor(nc(color)), s.Hover(s.TextColor(nc(hover))))
			}
		}).Style(s.TextColor(nc(color)), st)
	})
}

// nLevels are n bars of the music's levels, w by h, in color.
func (a *app) nLevels(l *live, bars *barState, w, h float32, n int, minH float32, color func() ui.Color) nui.Element {
	box := nui.Box().Style(s.Width(w), s.Height(h), s.Shrink(0))
	box.Draw(drawn(func(p painter, r ui.Rect) {
		lv, on := a.pl.Levels()
		bars.step(p.Now(), lv, on)
		drawBars(p, r, bars, n, color(), minH)
		if on || bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	}))
	// They stopped asking for frames as the music did.
	nui.Effect(func() {
		l.rev.Get()
		box.Repaint()
	})
	return box
}

// nScrollVolume is scrollVolume.
func (a *app) nScrollVolume(ev nui.ScrollEvent) bool {
	return a.scrollVolume(ui.InputEvent{Kind: ui.InputScroll, DY: ev.DY})
}

// nMarquee is marqueeLine: text on one line in the room it is given, sliding
// when it does not fit. key is whose place it keeps as it is made anew.
func (a *app) nMarquee(l *live, key string, text func() string, size func() float32, weight int, spacing float32) nui.Element {
	text = from(l, text)
	if a.more.marquees == nil {
		a.more.marquees = map[string]*marqueeState{}
	}
	face := func() s.Attr { return s.Of(s.FontSize(size()), s.FontWeight(weight), s.LetterSpacing(spacing)) }
	c, off := nui.Current(), nui.NewSignal(float32(0))
	box := nui.Box().Style(s.Shrink(1), s.MinWidth(0), s.Overflow(s.Clip))
	stop := func() {}
	var loop *nui.FrameLoop
	loop = nui.OnFrame(func(f nui.Frame) bool {
		stop()
		stop = func() {}
		now, t := time.Now(), nui.Untrack(text)
		st := a.more.marquees[key]
		if st == nil || st.text != t {
			st = &marqueeState{text: t, start: now}
			a.more.marquees[key] = st
		}
		room := box.LayoutBounds().W
		if room <= 0 {
			stop = c.After(100*time.Millisecond, loop.Start) // not laid out yet
			return false
		}
		run := c.ShapeText(t, s.Of(s.Font(c.Theme().Font), nui.Untrack(face)), 0).Width - room
		at, wait, moving := a.marqueeAt(st, now, run)
		off.Set(at)
		if wait > 0 {
			stop = c.After(wait, loop.Start)
		}
		return moving
	})
	size0 := c.Size()
	nui.Watch(func() [3]any { return [3]any{text(), size(), size0.Get()} }, func(_, _ [3]any) { loop.Start() })
	box.OnHover(func(in bool) {
		if st := a.more.marquees[key]; in && st != nil && a.marqueeDone(st, time.Now()) {
			st.start = time.Now()
			loop.Start()
		}
	})
	return box.Children(func() {
		nui.Text(text).Style(s.Dynamic(face), s.NoWrap(true),
			nui.LivePose(func() s.Transform { return s.Transform{X: -off.Get()} }))
	})
}

// nDisc is barDisc of the track tr is: its cover, turning as a record.
func (a *app) nDisc(l *live, tr func() *music.Track, size func() float32, frame func() time.Duration) nui.Element {
	tr = from(l, tr)
	art := func() *artwork {
		t := tr()
		if t == nil {
			return nil
		}
		return a.art.get(sizedImage(t.Album.ImageURL, 120), false)
	}
	pic := nui.NewMemo(func() *nui.Bitmap { return art().picture() })
	in := nArtIn(func() bool { return pic.Get() != nil })
	box := nui.Box().Style(s.Width(size), s.Height(size), s.Radius(999), s.Shrink(0),
		s.Background(from(l, func() s.Color {
			if pic.Get() != nil {
				return nc(a.pal.hover.Alpha(0))
			}
			return nc(a.pal.hover)
		})))
	box.Draw(drawn(func(p painter, r ui.Rect) { a.drawDisc(p, r, art(), in.Peek(), frame()) }))
	nui.Effect(func() {
		l.rev.Get()
		pic.Get()
		in.Get()
		box.Repaint()
	})
	return box
}

// A nFlash is on for volumeShown after each touch.
type nFlash struct {
	on   *nui.Signal[bool]
	c    *nui.Context
	stop func()
}

func newFlash() *nFlash {
	return &nFlash{on: nui.NewSignal(false), c: nui.Current(), stop: func() {}}
}

func (f *nFlash) touch() {
	f.stop()
	f.on.Set(true)
	f.stop = f.c.After(volumeShown, func() { f.on.Set(false) })
}

// nMuteButton is muteButton.
func (a *app) nMuteButton(l *live, color func() ui.Color) nui.Element {
	return a.nIconButton(from(l, func() *ui.SVG {
		if a.volume == 0 {
			return iconMute
		}
		return iconVolume
	}), just(float32(16)), color, says("静音"), a.did(a.toggleMute))
}

// nVolumeBar is volumeBar: a slim volume slider, its percent over it while
// it moves and as moved says.
func (a *app) nVolumeBar(l *live, width func() float32, color, track, digits, back func() ui.Color, moved *nFlash) nui.Element {
	v := nui.NewSignal(a.volume)
	nui.Watch(from(l, func() float64 { return a.volume }), func(now, _ float64) { v.Set(now) })
	over, held := nui.NewSignal(false), nui.NewSignal(false)
	hot := func() bool { return over.Get() || held.Get() }
	thick := nui.AnimateTo(func() float32 {
		if hot() {
			return 6
		}
		return 4
	}, nui.Snappy)
	knob := nui.AnimateTo(func() float32 { return b2f(hot()) }, nui.Snappy)
	shown := nui.AnimateTo(func() float32 { return b2f(held.Get() || moved.on.Get()) }, nui.Animation{Duration: 220 * time.Millisecond, NonMotion: true})
	return nui.Box().Style(s.Width(width), s.Height(16)).Children(func() {
		sl := nui.SliderBase(v, 0, 1).FocusRing(false).Label("音量").OnHover(over.Set).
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
			a.drawVolume(p, r, float32(v.Peek()), thick.Peek(), knob.Peek(), nui.Untrack(color), nui.Untrack(track))
		}))
		nui.Effect(func() {
			l.rev.Get()
			v.Get()
			thick.Get()
			knob.Get()
			sl.Repaint()
		})
		label := nui.Text(func() string { return fmt.Sprintf("%d%%", int(v.Get()*100+0.5)) }).PassThrough(true).Style(
			s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(func() s.Color { return nc(digits()) }), s.TextAlign(s.Center),
			s.Position(s.Absolute), s.Top(-17), nui.LiveOpacity(shown))
		if back != nil {
			label.Style(s.Left(func() float32 { return width()/2 - 22 }), s.Width(44), s.PaddingY(1), s.Radius(8),
				s.Background(func() s.Color { return nc(back()) }))
		} else {
			label.Style(s.Left(0), s.Right(0))
		}
	})
}

// nSeekKeys is seekKeys.
func (a *app) nSeekKeys() {
	for key, d := range map[nui.Key]time.Duration{nui.KeyLeft: -seekStep, nui.KeyRight: seekStep} {
		nui.Shortcut(0, key, a.did(func() { a.seekBy(d) }))
	}
}
