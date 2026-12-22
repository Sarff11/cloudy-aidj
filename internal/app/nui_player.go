package app

import (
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

// nIconButton is iconButton: an icon size across in the color ink, on a
// round button.
func (a *app) nIconButton(icon func() *ui.SVG, size float32, ink func() ui.Color, label func() string, press func()) nui.Element {
	return a.nRoundButton(size+16, ink, label, press, func() {
		nui.Icon(func() *nui.SVG { return nIcon(icon()) }).Style(s.Width(size), s.Height(size))
	})
}

// nTransport is transport: the play mode, previous, play and next, in color,
// the mode in on, or dim in order.
func (a *app) nTransport(l *live, color, dim, on func() ui.Color, size float32) nui.Element {
	pl := a.pl
	return nui.Row().Style(s.Gap(size*0.5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		mode := from(l, pl.Mode)
		a.nIconButton(func() *ui.SVG { return modeIcon(mode()) }, size*0.62, func() ui.Color {
			if mode() == player.ModeOrder {
				return dim()
			}
			return on()
		}, func() string { return mode().Name() }, a.did(func() { a.say("mode", pl.CycleMode().Name()) }))
		a.nIconButton(just(iconPrev), size*0.85, color, says("上一首"), a.did(pl.Prev))
		a.nPlayButton(l, size*1.25, color)
		a.nIconButton(just(iconNext), size*0.85, color, says("下一首"), a.did(pl.Next))
		// As wide as the mode's button, for play to stay in the middle.
		nui.Box().Style(s.Width(size*0.62+16), s.Height(1))
	})
}

// nPlayButton is playButton, which plays and pauses.
func (a *app) nPlayButton(l *live, size float32, color func() ui.Color) nui.Element {
	return a.nRoundButton(size+16, color, says("播放/暂停"), a.did(a.pl.TogglePlay), func() { nPlayPause(from(l, a.pl.Playing), size) })
}

// nLikeButton is likeButton for the track tr is: its heart, in color until
// it is liked, or the heart's room where it has none.
func (a *app) nLikeButton(l *live, tr func() *music.Track, size float32, color, likedColor func() ui.Color) nui.Element {
	tr = from(l, tr)
	liked := nui.NewMemo(func() bool { t := tr(); return t != nil && a.isLiked(t) })
	pop := nui.NewAnimated(1, nui.Animation{Spring: nui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := nui.Box().Style(s.Width(size+16), s.Height(size+16), s.Shrink(0))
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
		if bursting = drawBurst(p, r, size, p.Now().Sub(start), likedColor()); bursting {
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
