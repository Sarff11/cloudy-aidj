package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return min(float32(x-math.Floor(x)), below1) // rounding may make it 1
}

// below1 is the largest float32 less than 1.
const below1 = 1 - 1.0/(1<<24)

// inThree is which of three a line or word takes by n, which may be below 0.
func inThree(n float64) int {
	return ((int(n) % 3) + 3) % 3
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageMeasure measures the words once when their line is laid out.
func stageMeasure(text string, size float32, weight int, family string) (float32, float32) {
	l := ui.ShapeText(text, style.Of(style.Font(family), style.FontSize(size), style.FontWeight(weight)), 0)
	return l.Width, l.Height
}

// stageShapes lays out the words of a line at font size f.
func stageShapes(family string, l *lyrics.Line, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i], _ = stageMeasure(w.Text, f, 800, family)
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next: half of each one's growth, and how
// far it is moved towards the next, as Folia spaces them, and gap.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stageVisible keeps the stage alive through the flight back to the bar.
func (a *app) stageVisible() bool {
	return a.npPane == paneStage && (a.nowPlaying || a.npAt() > 0)
}

// stage shows the lyrics of tr on the whole stage.
func (a *app) stage(tr func() *music.Track, accent func() style.Color) {
	c := ui.Current()
	win, hidden := c.Size(), c.WindowHidden()
	w := func() float32 { return win.Get().Width }
	size := func() float32 { return min(64, max(36, w()*0.045)) }
	visible := ui.NewMemo(now(func() bool { return !hidden.Get() && a.stageVisible() })).Get
	box := ui.Box().Style(style.Grow(1), style.Font(now(a.lyricFamily)), style.Invisible(func() bool { return !visible() }))
	type song struct {
		track  music.TrackKey
		id     listID
		loaded bool
	}
	box.Children(func() {
		by(func() song { lines, loaded := a.shownLyrics(); return song{tr().Key(), sliceID(lines), loaded} }, func(key song) {
			lines, _ := a.shownLyrics()
			if lyrics.IsPlain(lines) {
				ui.Column().Style(fills, style.PaddingX(func() float32 { return max(24, w()*0.12) })).Children(func() {
					a.plainLyrics(lines, func() float32 { return min(34, size()*0.6) }, true)
				})
				return
			}
			// During a break the comment owns the clock until the singing resumes.
			playing := func() bool {
				return visible() && a.pl.Playing()
			}
			q := a.quietShown(tr(), lines, key.loaded)
			ui.Watch(q.dim, func(v, _ float32) {
				a.scene.dim = v
				if a.scene.repaint != nil {
					a.scene.repaint()
				}
			})
			defer a.stageQuiet(q, size, w)
			if len(lines) == 0 {
				quietUnder(ui.Column(), q.dim).Style(fills, centered).Children(func() {
					if !key.loaded {
						by(playing, func(on bool) {
							m := ui.Untrack(npShimmer)
							m.still = m.still || !on
							stageSkeleton(m, size, w)
						})
						return
					}
					ui.Text(now(a.noLyricsText)).Style(style.FontSize(28), style.FontWeight(800), style.TextColor(white.Alpha(0.4)))
				})
				return
			}
			frame := ui.NewSignal(0)
			// Read the position afresh when the window or the words return.
			pos := ui.NewMemo(now(func() time.Duration {
				frame.Get()
				visible()
				q.on()
				return a.lyricPos()
			})).Get
			cur := ui.NewMemo(func() int { return lyrics.Index(lines, pos()) }).Get
			tick := func() { frame.Update(func(n int) int { return n + 1 }) }
			l := here()
			loop := ui.OnFrame(func(ui.Frame) bool { tick(); return true })
			stop := func() {}
			ui.OnCleanup(func() { stop() })
			ui.Effect(func() {
				l.rev.Get()
				frame.Get()
				stop()
				if !playing() || q.on() && q.dim() > 0.98 {
					loop.Stop()
					return
				}
				t, i := pos(), cur()
				lead := 80 * time.Millisecond
				switch a.settings.StageStyle {
				case "scene", "chisu":
					loop.Stop()
					if i+1 < len(lines) {
						stop = c.After(min(max(lines[i+1].At-t, 20*time.Millisecond), time.Second), tick)
					}
					return
				case "tilt":
					lead = tiltLead
				case "cadenza":
					lead = cadenzaLead
					if i >= 0 && !stageBreak(lines, i, t) && a.motion != motionOff {
						loop.Start()
						return
					}
				}
				if wait := stageNextFrame(lines, i, t, lead); wait > 0 {
					loop.Stop()
					stop = c.After(wait, tick)
				} else {
					loop.Start()
				}
			})
			quietUnder(ui.Box(), q.dim).Style(fills).PassThrough(true).Children(func() {
				// Keep the same foot clear whether this line has a translation or not.
				foot := now(func() float32 {
					if a.settings.StageStyle == "partita" || a.settings.StageStyle == "cadenza" {
						return stageFootRoom(a.settings.LyricTrans || a.settings.LyricRoman)
					}
					return 0
				})
				lb := ui.Box().Style(fills, style.Bottom(foot)).PassThrough(true)
				room := lb.Size()
				lb.Children(func() {
					by(func() string { return a.settings.StageStyle }, func(kind string) {
						if kind == "chisu" {
							a.chisuStage(lines, accent)
							return
						}
						if kind == "scene" {
							return
						}
						type layout struct {
							win, room ui.Size
							family    string
							hires     bool
						}
						by(func() layout { return layout{win.Get(), room.Get(), a.lyricFamily(), a.settings.StageHiRes} }, func(k layout) {
							w, h := k.win.Width, k.win.Height
							f := min(64, max(36, w*0.045))
							r := ui.Rect{W: k.room.Width, H: k.room.Height}
							if r.W <= 0 || r.H <= 0 {
								r = ui.Rect{W: w, H: h - ui.Untrack(foot)}
							}
							ui.DynamicOn(cur, func(i int) {
								if i > 0 {
									gone := func() float32 { return float32((pos() - lines[i].At).Seconds()) / 0.4 }
									ui.Show(func() bool { return gone() < 1 }, func() {
										a.stageLine(&lines[i-1], pos, f, w, h, r, func() float32 { return 1 - easeOutCubic(gone()) }, accent)
									})
								}
								if i < 0 {
									a.interlude(pos, 0, lines[0].At)
									return
								}
								ui.Show(func() bool { return stageBreak(lines, i, pos()) }, func() { a.interlude(pos, lines[i].End, lines[i+1].At) }, func() {
									a.stageLine(&lines[i], pos, f, w, h, r, just(float32(1)), accent)
								})
							})
						})
					})
				})
				ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(24), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
					ui.DynamicOn(cur, func(i int) {
						sub := now(func() string {
							if i >= 0 {
								if lines[i].Translation != "" && a.settings.LyricTrans {
									return lines[i].Translation
								}
								if a.settings.LyricRoman {
									return lines[i].Roman
								}
							}
							return ""
						})
						ui.Show(func() bool { return sub() != "" }, func() {
							ui.Text(sub).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(white.Alpha(0.72)), style.TextAlign(style.Center))
						})
						when(func() bool { return i+1 < len(lines) && a.settings.StageStyle != "chisu" && !a.sceneOn(lines) }, func() {
							ui.Text(lines[i+1].Text).Style(style.FontSize(14), style.TextColor(white.Alpha(0.32)), style.TextAlign(style.Center), style.SingleLine(true))
						})
					})
				})
			})
		})
	})
}

// stageBreak says the stage is in a long break before the line after
// cur, showing the interlude.
func stageBreak(lines []lyrics.Line, cur int, pos time.Duration) bool {
	return cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second
}

// stageFootRoom is the height along the stage's foot its lines keep clear
// of: the foot's 24, the line coming next at 14, with the translation at 18
// over it if one may show, and air above them.
func stageFootRoom(trans bool) float32 {
	room := float32(24 + 20 + 20)
	if trans {
		room += 26 + 8
	}
	return room
}

// stageNextFrame returns how long until the stage changes: at once while
// a word springs in or its glow changes, a few
// times a second while words only drift, and else when the next word is
// due, lead before it. Most of a song is the slow kind.
func stageNextFrame(lines []lyrics.Line, cur int, pos, lead time.Duration) time.Duration {
	if cur < 0 {
		return min(100*time.Millisecond, lines[0].At-pos)
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				// Springing in, filling, or its glow fading.
				return 0
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	wait := 100 * time.Millisecond // the drift, and the breathing of a break
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	return wait
}

// stageLine shows the words of l as they are at pos, the whole line at
// opacity fade; room is where the lines show, for 云阶 to fit in.
func (a *app) stageLine(l *lyrics.Line, pos func() time.Duration, f, w, h float32, room ui.Rect, fade func() float32, accent func() style.Color) {
	switch a.settings.StageStyle {
	case "partita":
		a.partitaLine(l, pos, f, h, room, fade, accent)
		return
	case "tilt":
		a.tiltLine(l, pos, w, fade, accent)
		return
	case "cadenza":
		a.cadenzaLine(l, pos, room, fade, accent)
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(a.lyricFamily(), l, f)
	// Where the line sits: to one side or the middle, a little up or down.
	justify := []style.Alignment{style.Start, style.Center, style.End}[inThree(seed)]
	lift := []float32{-0.14, 0, 0.12}[inThree(seed*2)] * h

	ui.Row().Style(fills, style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify), style.AlignContent(style.Center), style.Align(style.Center), style.Translate(0, lift), ui.LiveOpacity(fade)).PassThrough(true).Children(func() {
		for i, word := range l.Words {
			a.stageWord(word, shapes[i], pos, f, accent)
		}
	})
}

type stageInk struct {
	pose                style.Transform
	opacity, blur, glow float32
	color               style.Color
}

// stageWord shows a word as it is at pos: waiting to be sung, being sung,
// or sung.
func (a *app) stageWord(word lyrics.Word, s wordShape, at func() time.Duration, f float32, accent func() style.Color) {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	ink := ui.NewMemo(now(func() stageInk {
		pos := at()
		since := float32((pos - start).Seconds())
		after := float32((pos - end).Seconds())
		singing := float32(max(0.08, (end - word.Start).Seconds()))
		amp := float32(a.stageAmp())

		// Waiting: small, off to the side, turned and unseen.
		// Keep the sideways travel in the room left for a word coming in.
		x := s.x + clampF(float32(math.Sin(float64(s.y)))*100*amp, -100, 100)
		y := s.y + float32(math.Cos(float64(s.x)))*50*amp
		scale, rotate, opacity, blur := float32(0.5), s.rotate+20*amp, float32(0), float32(10)
		color := white.Alpha(0.5)
		glow := float32(0)
		if since > 0 {
			// Sung: springing to its place, larger, sharp, filling with light.
			e := springStep(since)
			x, y = lerp(x, s.x, e), lerp(y, s.y, e)
			scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(rotate, s.rotate, e)
			opacity = clamp01(since / 0.1)
			blur = 10 * (1 - clamp01(since/0.2))
			color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
			glow = clamp01(since / max(0.08, 0.3*singing))
		}
		if after > 0 {
			// Past: back to its size, a little dimmer, drifting as it rests.
			q := easeOutCubic(after / 0.5)
			scale = lerp(s.scale*1.4, s.scale, q)
			opacity = lerp(1, 0.82, q)
			rotate = s.rotate + s.drift*clamp01(after/5)*amp
			color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
			glow = 1 - clamp01(after/0.9)
		}

		return stageInk{style.Transform{X: x, Y: y, Rotate: rotate, Scale: scale}, opacity, blur, glow, color}
	})).Get
	box := ui.Box().Style(style.MarginEnd(s.margin), ui.LivePose(func() style.Transform { return ink().pose }), style.Invisible(func() bool { return ink().opacity < 0.004 }))
	box.Children(func() {
		a.stageWordBody(word.Text, f, s.scale, ink)
		ui.Show(func() bool { return ink().glow > 0.01 }, func() {
			ui.Text(word.Text).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.FontSize(f), style.FontWeight(800), style.NoWrap(true), style.TextColor(now(func() style.Color { return accent().Alpha(0.85 * ink().glow * ink().opacity) })), style.Blur(f*0.2)).PassThrough(true)
		})
	})
	a.stageSparks(box, func() float32 { return float32((at() - word.Start).Seconds()) }, float64(word.Start/time.Millisecond), s.last, accent, func() float32 { return ink().opacity })
}

// stageWordBody shows a word as ink has it. Its opacity is in its color, as
// the glow and the sparks over it have it in theirs: given to the word whole,
// it would have them painted into a layer of their own in each frame.
func (a *app) stageWordBody(word string, size, wordScale float32, ink func() stageInk) {
	color := style.TextColor(func() style.Color { return ink().color.Alpha(ink().opacity) })
	blur := style.Blur(func() float32 {
		if b := ink().blur; b > 0.3 {
			return b
		}
		return 0
	})
	text := style.Of(style.FontSize(size), style.FontWeight(800), style.NoWrap(true))
	if !a.settings.StageHiRes {
		ui.Text(word).Style(text, color, blur)
		return
	}
	rasterSize := stageWordRasterSize(size, wordScale)
	ui.Box().Style(blur).Children(func() {
		ui.Text(word).Style(text, style.Invisible(true))
		ui.Text(word).Style(text, style.FontSize(rasterSize), color, style.Position(style.Absolute), style.Left(0), style.Top(0), style.Origin(0, 0), style.Scale(size/rasterSize))
	})
}

// stageWordRasterSize keeps the ink size stable through the animation, with
// room for spring overshoot and the enclosing row's swell.
func stageWordRasterSize(size, wordScale float32) float32 {
	rasterSize := float32(128)
	switch {
	case size <= 32:
		rasterSize = 64
	case size <= 48:
		rasterSize = 96
	}
	peak := size * wordScale * 1.4 * 1.1
	switch {
	case peak*1.25 <= rasterSize:
		return rasterSize
	case peak*1.5 <= 128:
		return 128
	case peak*1.5 <= 160:
		return 160
	default:
		return 192
	}
}

// interlude shows three dots breathing through a break, filling as the
// next line nears.
func (a *app) interlude(pos func() time.Duration, from, to time.Duration) {
	c := ui.Current()
	breath := ui.NewMemo(func() float32 { pos(); return 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420)) })
	ui.Row().Style(fills, centered, style.Gap(18)).PassThrough(true).Children(func() {
		for i := range 3 {
			ui.Box().Style(square(16), style.Radius(8), style.Background(func() style.Color {
				progress := clamp01(float32((pos() - from).Seconds() / max(0.1, (to-from).Seconds())))
				lit := clamp01(progress*3 - float32(i))
				return white.Alpha(0.2 + 0.7*lit)
			}), style.Scale(breath.Get))
		}
	})
}
