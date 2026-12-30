package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v float64
	// chorusNamed is the chorus the pointer was last over, named as it
	// goes (#94).
	chorusNamed songChorus
	// flownChoruses is how many choruses the progress flying between the
	// player bar and Now Playing drew last, for the tests.
	flownChoruses int
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	// lens makes the knob a lens of glass, as the sliders of iOS 26 have,
	// for a bar on glass.
	lens bool
	// lamp gives the bar its glow in Now Playing (ui_light.go).
	lamp bool
	// wave shows the track's loudness along it behind the bar
	// (player.Wave), in Now Playing.
	wave  bool
	level barState
	// drops are the two of a 一起听 room, on Now Playing's bar
	// (ui_together_drops.go).
	drops togetherDrops
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubTouch is how far over and under a progress bar it can be taken
// hold of.
const scrubTouch = 6

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder. Its colors are painted,
// not the theme's names for them.
func (a *app) scrubber(st *scrubState, track, fill, smoke func() style.Color, height float32) ui.Element {
	l := here()
	return a.nScrubber(l, st, a.nTicks(l, false), track, fill, smoke, height)
}

// scrubLook is how a progress bar looks at a moment: its colors, how high
// it is and its bar thick, and how far in its knob, its smoke, the choruses
// as the pointer comes near and the name of the one under it are.
type scrubLook struct {
	track, fill, smoke style.Color
	height, thick      float32
	knob, smoking      float32
	choruses           []songChorus
	since              time.Time // when the choruses came
	near, named        float32
}

// drawScrub draws the progress bar st in r.
func (a *app) drawScrub(p painter, r ui.Rect, st *scrubState, k scrubLook) {
	pl := a.pl
	dur, pressed := pl.Duration().Seconds(), st.held
	track, fill, smoke, thick, knob, smoking, named := k.track, k.fill, k.smoke, k.thick, k.knob, k.smoking, k.named
	at := st.v
	if !st.active {
		at = pl.Position().Seconds()
	}
	frac := float32(0)
	if dur > 0 {
		frac = float32(min(1, max(0, at/dur)))
	}
	y := r.Y + (r.H-thick)/2
	head, cy := r.X+r.W*frac, r.Y+r.H/2
	// In a room, the listener's drop, gliding where the song jumped.
	drops := false
	if st == &a.npScrub && !st.active && !pressed {
		head, drops = a.stepTogetherDrops(p, st, r, head, dur)
	} else {
		st.drops.set = false
	}
	if st.wave {
		drawWave(p, r, head, cy, k.height, thick, pl)
	}
	p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
	// What has downloaded, a shade lighter.
	if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
	}
	if len(k.choruses) > 0 {
		in := a.chorusAlpha(k.since, p.Now())
		if in < 1 {
			p.AnimationFrame()
		}
		for _, ch := range k.choruses {
			if x0, x1, ok := chorusSpan(ch, r.X, r.W, dur); ok {
				hot := k.near * 0.5
				if ch == st.chorusNamed {
					hot = max(hot, named)
				}
				drawChorus(p, x0, x1, y, thick, chorusColor(fill, smoke), in, hot)
			}
		}
	}
	played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
	if st.lamp {
		drawBarGlow(p, played, cy, a.glowColor, a.glowGain())
	}
	if smoking > 0.01 {
		lv, live := pl.Levels()
		st.level.step(p.Now(), lv, live)
		drawStreak(p, played, head, cy, thick, st.level.group(0, 6), fill, smoke, smoking)
	} else {
		p.Fill(played, fill, thick/2)
	}
	if drops {
		a.drawTogetherDrops(p, st, r, cy, fill, knob)
	} else if st.lens && knob > 0.01 {
		w, h := 30*knob, 18*knob
		p.Fill(ui.Rect{X: head - w/2, Y: cy - h/2, W: w, H: h}, white, h/2)
	} else if knob > 0.01 {
		d := 12 * knob
		p.Shadow(ui.Rect{X: head - d/2, Y: r.Y + (r.H-d)/2, W: d, H: d}, d/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
		fillCircle(p, head, cy, d/2, solid(fill))
	}
	if pressed || st.active {
		// Dragged, the time it would go to, to a tenth of a second,
		// over the knob.
		drawScrubTime(p, r, head, cy-max(thick, 12*knob)/2, at)
	} else if named > 0.01 {
		if x0, x1, ok := chorusSpan(st.chorusNamed, r.X, r.W, dur); ok {
			drawChorusName(p, r, (x0+x1)/2, cy-thick/2, st.chorusNamed, named)
		}
	}
	switch {
	case smoking > 0.01 && (pl.Playing() || smoking < 1):
		// The smoke drifts slowly, under a point a frame at 30 frames
		// a second, which show it smooth for a quarter of what a 120 Hz
		// display would draw.
		p.After(time.Second / 30)
		a.smokedAt = p.Now()
	case pl.Playing() && !st.active && dur > 0:
		// Again when the fill has moved a pixel of the screen, which
		// takes a good part of a second, rather than every frame, and in
		// a frame of what moves beside it, the cover or the backdrop.
		perPixel := max(16*time.Millisecond, secs(dur/float64(r.W*p.Scale())))
		p.Within(perPixel, min(perPixel, discFrame))
	}
}

// drawWave draws the loudness of the track playing along r as its
// waveform: an outline swelling over and under the bar where the music
// is loud and narrowing where it is quiet, measured against the track's
// own loudest, what has played (left of head) lighter; as far as it is
// measured yet.
func drawWave(p painter, r ui.Rect, head, cy, height, thick float32, pl *player.Player) {
	vals, filled := pl.Wave()
	if filled < 2 {
		if pl.Current() != nil {
			p.After(300 * time.Millisecond)
		}
		return
	}
	drawWaveOf(p, r, head, cy, height, thick, &vals, filled)
	if filled < player.WaveBuckets {
		// Measuring still: it fills in as it goes.
		p.After(250 * time.Millisecond)
	}
}

// drawWaveOf is drawWave of vals, measured as far as filled.
func drawWaveOf(p painter, r ui.Rect, head, cy, height, thick float32, vals *[player.WaveBuckets]float32, filled int) {
	// Against the loud parts of the song, not its one loudest moment,
	// which would flatten the rest.
	sorted := slices.Clone(vals[:filled])
	slices.Sort(sorted)
	loudest := sorted[int(0.97*float32(filled-1))]
	if loudest <= 0 {
		return
	}
	// Eased over its neighbors, for an outline rather than a comb, and
	// curved, for the swells and the quiet parts to stand apart.
	full := height + 16
	at := func(i int) (x, h float32) {
		var v, wsum float32
		for d, wt := range [5]float32{0.1, 0.2, 0.4, 0.2, 0.1} {
			if j := i + d - 2; j >= 0 && j < filled {
				v += vals[j] * wt
				wsum += wt
			}
		}
		v /= wsum
		k := float32(math.Pow(float64(clamp01(v/loudest)), 2.2))
		// The quiet goes thinner than the bar, the loud well over it.
		return r.X + r.W*(float32(i)+0.5)/player.WaveBuckets, 1.5 + k*(full-1.5)
	}
	var path ui.Path
	x0, h0 := at(0)
	path.MoveTo(r.X, cy-h0/2)
	path.LineTo(x0, cy-h0/2)
	for i := 1; i < filled; i++ {
		x, h := at(i)
		path.LineTo(x, cy-h/2)
	}
	for i := filled - 1; i >= 0; i-- {
		x, h := at(i)
		path.LineTo(x, cy+h/2)
	}
	path.LineTo(r.X, cy+h0/2).Close()
	p.FillPath(&path, white.Alpha(0.14))
	if head > r.X {
		p.Clip(ui.Rect{X: r.X, Y: cy - full, W: head - r.X, H: 2 * full}, 0, func() { p.FillPath(&path, white.Alpha(0.3)) })
	}
}

// drawScrubTime draws the time at, in seconds, in a little bubble over
// (x, top), kept within r's width.
func drawScrubTime(p painter, r ui.Rect, x, top float32, at float64) {
	// To the second, as the times either side show it (the user,
	// 1.3.7-test.6: tenths were more than anyone drags to).
	s := int(max(0, at))
	text := fmt.Sprintf("%d:%02d", s/60, s%60)
	sp := ui.Span{Text: text, Style: style.Of(style.FontSize(12), style.FontWeight(700), style.TextColor(white), style.FontFeatures("tnum"))}
	tw, th := p.MeasureText(200, sp)
	w, h := tw+16, th+8
	bx := min(max(x-w/2, r.X), r.X+r.W-w)
	b := ui.Rect{X: bx, Y: top - 8 - h, W: w, H: h}
	p.Shadow(b, h/2, 0, 2, 8, 0, style.RGBA(0, 0, 0, 0.3))
	p.Fill(b, style.RGBA(24, 24, 28, 0.92), h/2)
	p.RichText(b.X+8, b.Y+4, 200, sp)
}

// solid is c with no transparency: a knob's color, the bar not showing
// through it.
func solid(c style.Color) style.Color { return style.RGB(c.R, c.G, c.B) }

// fillCircle paints a disc of radius r at (cx, cy). A rounded box's corners
// snap to whole pixels while the radius given them stays in DIPs, so a dot
// only a few points wide grew flat sides, and changed them as it moved: the
// stage's playhead wobbled between a circle and a square (#641). A path is
// flattened at the screen's scale, so it keeps its shape between pixels.
func fillCircle(p painter, cx, cy, r float32, c style.Color) {
	var disc ui.Path
	disc.Circle(cx, cy, r)
	p.FillPath(&disc, c)
}

// drawStreak draws what has played, as music plays: a streak of light,
// brightest at its head, with the smoke of the head and its glow, swelling
// with the bass.
func drawStreak(p painter, played ui.Rect, head, cy, thick, bass float32, fill, smoke style.Color, smoking float32) {
	p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
		From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
	drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
	glow := 9 + 8*bass
	// A box of its own, round: a box with no size gives a square glow,
	// whose corners made the playhead look square as it swelled.
	p.Shadow(ui.Rect{X: head - 0.5, Y: cy - 0.5, W: 1, H: 1}, 0.5, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
	core := thick * (1 + 0.25*bass)
	fillCircle(p, head, cy, core/2, white.Mix(smoke, 0.15).Alpha(smoking))
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// nextTimeTick is how long until clock shows another time played, pos, or
// another time left of dur, at speed, with a moment to spare.
func nextTimeTick(pos, dur time.Duration, speed float64) time.Duration {
	until := func(at time.Duration) time.Duration {
		// The next time pos is at at, past whole seconds.
		d := (at - pos%time.Second + time.Second) % time.Second
		if d == 0 {
			d = time.Second
		}
		return d
	}
	d := until(time.Second / 2)
	if dur > 0 {
		d = min(d, until(((dur-time.Second/2)%time.Second+time.Second)%time.Second))
	}
	if speed > 0 {
		d = time.Duration(float64(d) / speed)
	}
	return d + 10*time.Millisecond
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. It opens as the pointer comes over the speaker, which
// shows that the wheel there turns it, and closes a moment after the
// pointer has left both; a click mutes, and keeps it open until a click
// elsewhere.
func (a *app) volumeButton(color func() style.Color, size float32) {
	b := iconButton(now(func() *ui.SVG { return crisp(volumeIcon(a.volume)) }), size, color, "音量").Style(square(size + 18)).
		OnClick(a.toggleMute).OnScroll(a.scrollVolume)
	c, over, inPane := ui.Current(), hovering(b), ui.NewSignal(false)
	stop := func() {}
	ui.Watch(func() bool { return over.Get() || inPane.Get() }, func(on, _ bool) {
		stop()
		stop = func() {}
		switch {
		case on && !a.volumeOpen && over.Peek():
			a.volumeOpen, a.volumeHovered = true, true
			a.redraw()
		case !on && a.volumeOpen && a.volumeHovered:
			stop = c.After(volumeLinger, func() { a.volumeOpen, a.volumeHovered = false, false })
		}
	})
	// It grows out of the speaker, up, as a capsule, and goes back into it:
	// quicker than a pane a click opens, as the pointer passing opens it.
	a.pop(popSpec{key: "volume", open: func() bool { return a.volumeOpen }, anchor: b, anchorR: 14, above: true, align: style.Center,
		gap: 10, width: 52, radius: 26, height: just(float32(174)), opening: growQuick, shut: func() {
			// A press on the speaker mutes, and keeps it open.
			if !over.Peek() {
				a.volumeOpen, a.volumeHovered = false, false
			}
		}}, func(body ui.Element, _ *grown) {
		body.OnHover(inPane.Set).Style(style.Padding(11, 0, 12, 0), style.Align(style.Center), style.Gap(8)).Label("音量")
		ui.OnCleanup(func() { inPane.Set(false) })
		ui.Text(now(func() string { return fmt.Sprintf("%d%%", int(a.volume*100+0.5)) })).
			Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(pal.muted))
		a.nativeVolumeSlider()
	})
}

// volumeLinger is how long the volume stays after the pointer left it, for
// a pointer passing from the speaker up to the slider, or out a moment.
const volumeLinger = 350 * time.Millisecond

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, ink style.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: style.Hex("#2b2b2e"), edge: style.RGBA(255, 255, 255, 0.14), ink: white}
	}
	return popover{fill: style.Hex("#f6f6f6"), edge: style.RGBA(0, 0, 0, 0.12), ink: style.Hex("#1d1d1f")}
}

// nativeVolumeSlider is the volume standing up, its ticks lit from the foot.
func (a *app) nativeVolumeSlider() {
	v := ui.NewSignal(a.volume)
	follow(func() float64 { return a.volume }, func(now, _ float64) { v.Set(now) })
	sl := ui.SliderBase(v, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).FocusRing(false).Label("音量").
		Style(style.Width(28), style.Height(126), style.PaddingY(tickInset), style.Cursor(style.CursorPointer)).OnScroll(a.scrollVolume).
		OnChange(func() {
			a.volume = v.Peek()
			a.pl.SetVolume(a.volume)
			a.keepVolume()
		})
	// Opened by a click, the keys move it; opened by the pointer passing,
	// it leaves the keys where they were, as in the search field.
	if !a.volumeHovered {
		sl.AutoFocus()
	}
	over, pressed := hovering(sl), pressing(sl)
	lift, warm := tickHands(func() bool { return over.Get() || sl.FocusVisible() }, pressed.Get)
	sl.Draw(drawn(func(p painter, r ui.Rect) {
		ink := popoverColors(a.pal.dark).ink
		ticks{at: float32(v.Peek()), lift: lift.Get(), size: 0.9, lit: ink.Mix(a.pal.accent, warm.Get()), rest: ink.Alpha(0.24), upright: true}.draw(p, r)
	}))
	redrawn(sl, func() { v.Get(); lift.Get(); warm.Get() })
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	// One wheel notch is about 100 DIPs, and should be one percent; a
	// touchpad's finer deltas stay fine.
	a.volume = min(1, max(0, a.volume-float64(ev.DY)/10000))
	a.pl.SetVolume(a.volume)
	a.keepVolume()
	return true
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

func (a *app) toggleMute() {
	if a.volume > 0 {
		a.mutedFrom, a.volume = a.volume, 0
	} else if a.mutedFrom > 0 {
		a.volume = a.mutedFrom
	} else {
		a.volume = 0.5
	}
	a.pl.SetVolume(a.volume)
	a.keepVolume()
}

// transport is the row of controls: the play mode, previous, play, next.
func (a *app) transport(color, dim, on func() style.Color, size float32) (row, play ui.Element) {
	return a.transportRow(color, dim, on, size, just(false))
}

// transportRow keeps only previous/play/next in a bar too narrow for the
// play mode (noMode): it moves to the details menu then, instead of
// squeezing the song's title. A compact bar keeps it: listeners missed
// 单曲循环 most of what a compact bar puts away. play is its button that
// plays, for what flies from it.
func (a *app) transportRow(color, dim, on func() style.Color, size float32, noMode func() bool) (row, play ui.Element) {
	l, pl := here(), a.pl
	row = ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		mode := from(l, pl.Mode)
		withMode := func() bool { return !noMode() }
		ui.Show(withMode, func() {
			// One button goes through the modes, lit but in order.
			iconButton(func() *ui.SVG { return modeIcon(mode()) }, size*0.62, func() style.Color {
				if mode() == player.ModeOrder {
					return dim()
				}
				return on()
			}, func() string { return mode().Name() }).OnClick(func() { a.say("mode", pl.CycleMode().Name()) })
		})
		iconButton(iconPrev, size*0.85, color, "上一首").OnClick(pl.Prev)
		play = playButton(pl.Playing, size*1.25, color).OnClick(pl.TogglePlay)
		iconButton(iconNext, size*0.85, color, "下一首").OnClick(pl.Next)
		// As wide as the mode's button, for play to stay in the middle.
		ui.Show(withMode, func() { ui.Box().Style(style.Width(size*0.62+16), style.Height(1)) })
	})
	return row, play
}

// modeIcon is the icon of play mode m.
func modeIcon(m player.PlayMode) *ui.SVG {
	switch m {
	case player.ModeLoop:
		return iconRepeat
	case player.ModeOne:
		return iconRepeat1
	case player.ModeShuffle:
		return iconShuffle
	}
	return iconOrder
}

// barNoModeWidth is the room in the player bar under which its play mode
// button moves into the details menu.
const barNoModeWidth = 620

// barCenteredMiddle is the least middle, controls over the progress, kept
// centered between sides of one width.
const barCenteredMiddle = 400

// The bar of glass floats as a capsule, its corners concentric with those of
// the cover it holds, in the room the bar along the foot takes: pages don't
// change for it.
const (
	glassBarSide  = 14
	glassBarFoot  = 12
	glassBarInset = 12 // around the cover
)

// barRoom is how the player bar shares out the room it has.
type barRoom struct {
	compact, noMode bool
	centered        bool    // the controls keep the middle, between sides of one width
	middle          float32 // the controls over the progress
	gap             float32
	tools, songMin  float32 // what the sides need
}

const (
	barToolIcon, barToolGap = 18, 4
	barToolButton           = barToolIcon + 16 // icon and the padding of roundButton
	// barToolGlyph is what the tools draw in their room: 16 in a 2-point
	// stroke (crisp), sharp on a screen at 150 %, as heavy as 18 in 1.75.
	barToolGlyph = 16
)

// barRoomIn shares out the room of the bar in a window ww wide.
func (a *app) barRoomIn(ww float32, floats bool) (r barRoom) {
	// Budget the room INSIDE the bar, not the window (whose sidebar can
	// grow). The title gets its own share before progress takes the rest.
	available := ww - a.sideWidth(ww) - 40
	if floats {
		available = ww - a.sideWidth(ww) - 2*glassBarSide - glassBarInset - 20
	}
	r.compact = available < 840
	// The play mode goes into the menu only well under that.
	r.noMode = available < barNoModeWidth
	// The controls and the progress keep the middle, between sides that
	// share what is left, as up to 1.2.12: in 1.3.0 the song took a fixed
	// share with the counts beside its heart, which squeezed the progress
	// and pushed the controls off center. The counts sit in notches of the
	// icons now, and a compact bar keeps them in the tooltips.
	// The song side keeps its cover, a readable title (96), the heart and
	// the comments. The queue always sits with the tools on the other side.
	r.gap = 16
	r.tools = 7*barToolButton + 6*barToolGap
	if r.compact {
		r.gap = 12
		r.tools = 4*barToolButton + 3*barToolGap // translation, the queue, the speaker, the details
	}
	r.songMin = 48 + 12 + 96 + 2*(countSlot(16, !r.compact)+4)
	if a.inTogether() {
		// The two of the room, before the tools (togetherAvatars).
		r.tools += togetherAvatarsWidth(barToolIcon+2) + barToolGap
	}
	// Sides of one width keep the controls centered when that leaves the
	// middle a long progress; short of it, the sides keep only what they
	// need and the middle takes the rest, off center but longest.
	most := available - 2*r.gap - 2*max(r.songMin, r.tools)
	r.middle = 160
	if r.centered = most >= barCenteredMiddle; r.centered {
		r.middle = min(600, max(available*0.45, barCenteredMiddle), most)
	}
	return r
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume. With LiquidGlass, it floats over the
// page as a capsule of glass, which what scrolls under it bends through.
func (a *app) playerBar() {
	follow(func() bool {
		tr := a.pl.Current()
		return !a.picked.song.IsZero() && (tr == nil || tr.Ref() != a.picked.song || a.pl.Playing())
	}, func(over, _ bool) {
		if over {
			// Played, or gone: it says what it is again.
			a.picked = pickedUp{}
			a.redraw()
		}
	})
	type look struct{ liquid, floats bool }
	// Floating is the bar's shape, glass its material: a capsule may be
	// plain, where glass is off or the desktop asks for opaque (#69).
	by(func() look { return look{a.settings.playerGlass(), a.settings.barFloats()} }, func(k look) { a.playerBarIn(k.liquid, k.floats) })
}

func (a *app) playerBarIn(liquid, floats bool) {
	pl, win := a.pl, ui.Current().Size()
	a.barScrub.lens = liquid && floats
	room := ui.NewMemo(now(func() barRoom { return a.barRoomIn(win.Get().Width, floats) })).Get
	counted := func() bool { return !room().compact }
	// Glass shows anything through: what is on it keeps its contrast by
	// being stronger than over the plain page.
	muted, faint := pal.muted, pal.faint
	const glassH = playerBarHeight - glassBarFoot
	along := style.Of(style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0), style.Height(playerBarHeight))
	round := float32(8)
	if liquid {
		muted, faint = pal.text.Alpha(0.84), pal.text.Alpha(0.74)
	}
	if floats {
		round = glassH/2 - glassBarInset - 8
	} else {
		// Over the foot of the page: while content is under it, its edge
		// frosts it, with a hairline along the top.
		edgeShown(ui.Box().PassThrough(true).Style(along), a.underBottom).
			MaterialFunc(now(func() ui.Material { return glass.ScrollEdge{Hard: true, Bottom: true, Background: a.pal.bg} }))
	}
	tr := lasting(pl.Current)
	playing := now(func() bool { return pl.Current() != nil })
	// A record, as it turns.
	spinning := now(func() bool { return pl.Current() != nil && a.spins() })
	cover := func() float32 {
		if spinning() {
			return 24
		}
		return round
	}
	a.barSpot.track = func() style.Color {
		if liquid {
			return a.pal.text.Alpha(0.22)
		}
		return a.pal.press
	}
	a.barSpot.fill = func() style.Color { return a.pal.text.Alpha(0.75) }
	a.barSpot.smoke = func() style.Color { return a.pal.accent }
	follow(cover, func(r, _ float32) { a.barSpot.radius = r })

	bar := ui.Row().Style(along, style.Gap(func() float32 { return room().gap }), style.Align(style.Center))
	a.barBox = covers(bar)
	if floats {
		bar.Style(style.Left(glassBarSide), style.Right(glassBarSide), style.Bottom(glassBarFoot), style.Height(glassH),
			style.Padding(0, 20, 0, glassBarInset), style.Radius(glassH/2), style.Shadow(style.BoxShadow{Y: 6, Blur: 24, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}))
		if liquid {
			bar.MaterialFunc(now(func() ui.Material { return a.barMaterial(a.pal.dark) }))
		} else {
			bar.Style(style.Background(pal.pane), style.BorderWidth(0.5), style.BorderColor(style.LightDark(style.RGBA(0, 0, 0, 0.12), white.Alpha(0.12))))
		}
	} else {
		bar.Style(style.PaddingX(20))
	}
	fore := ui.LiveOpacity(now(a.npFore))
	side := func(need func(barRoom) float32) style.Attr {
		return style.Of(style.Basis(0), style.Align(style.Center), style.Gap(barToolGap), fore,
			style.Grow(func() float32 { return b2f(room().centered) }), style.MinWidth(func() float32 { return need(room()) }))
	}
	bar.Children(func() {
		// What plays, with the heart and the comments.
		ui.Row().Style(side(func(r barRoom) float32 { return r.songMin })).Children(func() {
			ui.Show(playing, func() {
				a.barSong(tr, spinning, cover, muted)
				// Each in a slot of one width, so that they stand at even
				// steps; roomy, the counts sit in notches of their icons.
				when(func() bool { return installedSource(tr().Source) }, func() {
					a.countedHeart(tr, 16, just(muted), counted).Style(style.Shrink(0))
				})
				a.barCommentButton(tr, 16, just(muted), counted).Style(style.Shrink(0))
			}, func() {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Box().Style(square(48), style.Radius(cover), style.Background(pal.hover), centered).Children(func() {
						ui.Icon(iconNote).Style(square(18), style.TextColor(faint))
					})
					ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(muted))
				})
			})
		})

		// Controls over the progress.
		ui.Column().Style(style.Shrink(0), style.Align(style.Stretch), fore, style.Width(func() float32 { return room().middle }),
			style.Grow(func() float32 { return b2f(!room().centered) })).Children(func() {
			_, play := a.transportRow(just(pal.text), just(muted), just(pal.accent), 21, func() bool { return room().noMode })
			a.barSpot.play = a.lifted(play)
			ui.Show(playing, func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {
					ticks := a.nTicks(here(), false)
					digits := style.Of(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(faint), style.Width(34))
					ui.Text(func() string { ticks(); return clock(pl.Position()) }).Style(digits, style.TextAlign(style.End))
					a.barSpot.scrub = a.lifted(a.scrubber(&a.barScrub, a.barSpot.track, a.barSpot.fill, a.barSpot.smoke, 14).Style(style.Grow(1)))
					ui.Text(now(func() string { return clock(pl.Duration()) })).Style(digits)
				})
			}, func() {
				// Nothing to show the progress of: what to do, where the
				// times and an empty bar said 0:00 of nothing.
				ui.Row().Style(style.Height(14), style.Margin(-4, 0, 0, 0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					ui.Text("从左侧挑一张歌单，或搜索一首歌开始播放").Style(style.FontSize(10.5), style.TextColor(faint), style.SingleLine(true))
				})
			})
		})

		// The floating windows, the volume, and the song's details.
		ui.Row().Style(side(func(r barRoom) float32 { return r.tools }), style.Justify(style.End)).Children(func() {
			a.barTools(tr, playing, func() bool { return room().compact }, muted)
		})
	})
}

// barTools are the buttons at the end of the player bar: a compact one keeps
// some of them in the menu of the song's details.
func (a *app) barTools(tr func() *music.Track, playing, compact func() bool, muted style.Color) {
	lit := func(on *bool) func() style.Color {
		return now(func() style.Color {
			if *on {
				return pal.accent
			}
			return muted
		})
	}
	when(a.inTogether, func() {
		// In a room, the two, first: what opens it.
		a.togetherAvatars(barToolIcon+2, pal.text, pal.bg)
	})
	ui.Show(func() bool { return !compact() }, func() {
		a.djToggleButton(just(muted), now(func() style.Color { return a.pal.text }), barToolGlyph, barToolButton)
		a.deskBtn = iconButton(crisp(iconSubtitles), barToolGlyph, lit(&a.settings.DeskLyrics), "桌面歌词").Style(square(barToolButton)).OnClick(a.toggleDeskLyrics)
		ui.OnCleanup(func() { a.deskBtn = ui.Element{} })
	})
	// The song's translation under each line of its lyrics, lit while it
	// shows: Now Playing's and the desktop lyrics'.
	iconButton(crisp(iconTranslate), barToolGlyph, lit(&a.settings.LyricTrans), "歌词翻译").Style(square(barToolButton)).OnClick(a.toggleLyricTrans)
	when(func() bool {
		return !compact() && playing() && listable(tr())
	}, func() {
		add := iconButton(crisp(iconBarAdd), barToolGlyph, muted, "添加到歌单").Style(square(barToolButton))
		add.OnClick(func() { a.addToPlaylistMenu(add, tr()) })
	})
	a.queueButton(muted, barToolGlyph)
	a.volumeButton(just(pal.text.Alpha(0.75)), barToolGlyph)
	ui.Show(playing, func() {
		a.songMenuOf(tr, false, barToolGlyph, just(muted), "歌曲详情", func() [][]menuAction {
			if compact() {
				return [][]menuAction{a.compactPlayerActions(tr())}
			}
			return nil
		}).Style(square(barToolButton))
	})
}

// barSong is what plays, in the player bar: its cover, turning if spinning,
// its corners cover round, its name and its artists. A click opens Now
// Playing, which the cover and the name fly to.
func (a *app) barSong(tr func() *music.Track, spinning func() bool, cover func() float32, muted style.Color) {
	pl := a.pl
	info := ui.ButtonBase().FocusRing(false).Label("打开正在播放").OnClick(func() { a.nowPlaying = true }).
		Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center), style.Justify(style.Start))
	hovered := hovering(info)
	info.Children(func() {
		art := ui.Box().Label("播放栏封面").Style(square(48), style.Shrink(0))
		a.coverContext(art, tr)
		a.barSpot.cover = a.lifted(art)
		art.Children(func() {
			// Another song's comes in over the last one's.
			type shown struct {
				song music.TrackKey
				disc bool
			}
			by(func() shown { return shown{tr().Key(), spinning()} }, func(k shown) {
				tr := staying(tr)
				var pic ui.Element
				if k.disc {
					pic = a.barDisc(func() string { return tr().Album.ImageURL }, 48, discFrame)
				} else {
					pic = a.trackCover(tr, 120, 48, ui.Untrack(cover))
				}
				pic.Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: pal.cardShade}),
					style.Enter(style.Opacity(0), style.Scale(0.9)), style.Exit(style.Opacity(0), style.Scale(0.9)),
					ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionPane}))
			})
			ui.Show(hovered.Get, func() {
				ui.Box().PassThrough(true).Style(fills, style.Radius(cover), centered, style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(white)).Children(func() {
					ui.Icon(iconDown).Style(square(18), style.Rotate(180))
				})
			})
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			by(func() music.TrackKey { return tr().Key() }, func(music.TrackKey) {
				tr := staying(tr)
				line, title := a.marqueeLine("bar-title", func() string { return tr().Name }, just(float32(13.5)), 600, 0)
				line.Label("播放栏歌名").Tooltip(now(func() string { return tr().Name })).Style(
					style.Enter(style.Opacity(0), style.Y(10)), style.Exit(style.Opacity(0), style.Y(-10)),
					ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionPane}))
				a.barSpot.title = title.Style(ui.LiveOpacity(func() float32 { return b2f(!a.npTitleFlying()) }))
			})
			// What it is waiting on shows in place of the artists.
			sub := now(func() string {
				switch {
				case !a.picked.song.IsZero() && a.picked.song == tr().Ref():
					return a.picked.heard
				case pl.Loading():
					return "正在缓冲…"
				}
				return pl.Err()
			})
			small := style.Of(style.FontSize(12), style.SingleLine(true))
			ui.Show(func() bool { return sub() == "" }, func() {
				a.artistLinks(tr, muted, pal.text).Style(small).Label("播放栏歌手").Tooltip(now(func() string { return tr().ArtistNames() }))
			}, func() {
				ui.Text(sub).Style(small, style.TextColor(now(func() style.Color {
					if s := sub(); s == pl.Err() && !pl.Loading() && s != a.picked.heard {
						return pal.accent
					}
					return muted
				})))
			})
		})
	})
}

// lasting is what playing gives, or once it gives none, the song it gave
// last, for what shows it on its way out.
func lasting(playing func() *music.Track) func() *music.Track {
	playing = now(playing)
	last := &music.Track{}
	return func() *music.Track {
		if tr := playing(); tr != nil {
			last = tr
		}
		return last
	}
}

// staying is tr for as long as it is the song it is now, and that one after:
// what shows a song stays its as it leaves for another's.
func staying(tr func() *music.Track) func() *music.Track {
	own := *ui.Untrack(tr)
	return func() *music.Track {
		if t := tr(); t.Key() == own.Key() {
			own = *t
		}
		return &own
	}
}
