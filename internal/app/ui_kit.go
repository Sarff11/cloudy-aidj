package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// fadeEdges fades what scrolls in el, by at, out over depth DIPs at its top
// and its bottom, as far as there is more there: all of it from near DIPs on.
// always has the bottom fade though there is no more.
func fadeEdges(el ui.Element, at *ui.ScrollState, depth, near float32, always bool) {
	size := el.Size()
	type fade struct{ top, bottom, edge float32 }
	ui.Watch(func() fade {
		h := size.Get().Height
		if h <= 0 {
			return fade{}
		}
		f := fade{top: easeRange(at.Y(), 0, near), bottom: easeRange(at.MaxY()-at.Y(), 0, near), edge: min(depth, h/4) / h}
		if always {
			f.bottom = 1
		}
		return f
	}, func(f, _ fade) {
		if f.top == 0 && f.bottom == 0 {
			el.Mask()
			return
		}
		// Smoothly between, by a few stops.
		const steps = 6
		var stops []ui.GradientStop
		for i := range steps + 1 {
			k := float32(i) / steps
			stops = append(stops, ui.GradientStop{At: f.edge * k, Color: white.Alpha(lerp(1, easeRange(k, 0, 1), f.top))})
		}
		for i := range steps + 1 {
			k := float32(i) / steps
			stops = append(stops, ui.GradientStop{At: 1 - f.edge*(1-k), Color: white.Alpha(lerp(1, easeRange(1-k, 0, 1), f.bottom))})
		}
		el.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: stops}})
	})
}

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        s.Color // the content's background
	sidebar   s.Color // under the sidebar where no material shows
	text      s.Color
	muted     s.Color
	faint     s.Color
	hairline  s.Color
	hover     s.Color
	press     s.Color
	accent    s.Color
	onAccent  s.Color
	cardShade s.Color
	// pane is a pane with no glass, a drawer's or a menu's: the content's
	// grey, lifted in the dark and dipped in the light, in the color the
	// listener chose (themeAccent).
	pane s.Color
	// solid is hover over the page, opaque: a button's fill on a bar that
	// floats. solidLit is solid under the pointer.
	solid, solidLit s.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        s.Hex("#141416"),
			sidebar:   s.Hex("#1c1c1f"),
			text:      s.Hex("#f5f5f7"),
			muted:     s.RGBA(235, 235, 245, 0.56),
			faint:     s.RGBA(235, 235, 245, 0.3),
			hairline:  s.RGBA(255, 255, 255, 0.07),
			hover:     s.RGBA(255, 255, 255, 0.06),
			press:     s.RGBA(255, 255, 255, 0.1),
			accent:    s.Oklch(0.66, 0.2, 22),
			onAccent:  s.Hex("#ffffff"),
			cardShade: s.RGBA(0, 0, 0, 0.45),
			pane:      s.Hex("#232327"),
		}
	}
	return palette{
		bg:        s.Hex("#ffffff"),
		sidebar:   s.Hex("#f4f4f6"),
		text:      s.Hex("#1d1d1f"),
		muted:     s.RGBA(60, 60, 67, 0.62),
		faint:     s.RGBA(60, 60, 67, 0.32),
		hairline:  s.RGBA(0, 0, 0, 0.07),
		hover:     s.RGBA(0, 0, 0, 0.04),
		press:     s.RGBA(0, 0, 0, 0.08),
		accent:    s.Oklch(0.6, 0.21, 24),
		onAccent:  s.Hex("#ffffff"),
		cardShade: s.RGBA(0, 0, 0, 0.16),
		pane:      s.Hex("#f6f6f8"),
	}
}

// pal is the palette the views draw in: the colors of the window's theme,
// which app.dress sets from the listener's choices, so that what is drawn in
// them follows a change of theme, of accent or of cover by itself. The app's
// own, app.pal, holds the same as plain colors, for what is worked out from
// them and for drawings.
var pal = palette{
	bg:        s.Palette.Background,
	text:      s.Palette.Text,
	muted:     s.Palette.TextMuted,
	faint:     s.LightDark(paletteFor(&ui.Theme{}).faint, paletteFor(&ui.Theme{Dark: true}).faint),
	hairline:  s.Palette.Border,
	hover:     s.Palette.SurfaceHover,
	press:     s.Palette.SurfacePressed,
	accent:    s.Palette.Accent,
	onAccent:  s.Palette.AccentText,
	cardShade: s.LightDark(paletteFor(&ui.Theme{}).cardShade, paletteFor(&ui.Theme{Dark: true}).cardShade),
	pane:      s.Palette.Surface,
	// Colors of the theme the app has no other use for.
	solid:    s.Palette.Warning,
	solidLit: s.Palette.Success,
}

// themed is t in the colors of p, for pal to name.
func (p palette) themed(t *ui.Theme) *ui.Theme {
	n := *t
	n.Background, n.Text, n.TextMuted, n.Border = p.bg, p.text, p.muted, p.hairline
	n.Surface, n.SurfaceHover, n.SurfacePressed = p.pane, p.hover, p.press
	n.Accent, n.AccentText = p.accent, p.onAccent
	n.Warning = p.hover.Over(p.bg)
	n.Success = n.Warning.Mix(white, 0.12)
	n.AccentHover, n.AccentPressed = p.accent.Mix(white, 0.12), p.accent
	// A player mostly plays behind other windows: its accent stays there.
	n.InactiveAccent = s.Color{}
	n.Selection = p.accent.Alpha(0.3)
	return &n
}

// lighter is a button's fill under the pointer.
func lighter(fill s.Color) s.Color {
	switch fill {
	case pal.accent:
		return s.Palette.AccentHover
	case pal.solid:
		return pal.solidLit
	case pal.hover:
		return themeLit(func(p palette) s.Color { return p.hover })
	case pal.press:
		return themeLit(func(p palette) s.Color { return p.press })
	}
	return fill.Mix(white, 0.12)
}

// themeLit is a color of the theme lighter, as under the pointer: the
// theme's own names do not mix.
func themeLit(of func(palette) s.Color) s.Color {
	light, dark := of(paletteFor(&ui.Theme{})), of(paletteFor(&ui.Theme{Dark: true}))
	return s.LightDark(light.Mix(white, 0.12), dark.Mix(white, 0.12))
}

// The motion of the app's controls: colors turn as the pointer comes, and a
// press gives and springs back.
var (
	turnColors = ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})
	turnCard   = ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: ui.Snappy})
	fills      = s.Of(s.Position(s.Absolute), s.Insets(0))
	centered   = s.Of(s.Align(s.Center), s.Justify(s.Center))
)

// square is size on both sides.
func square[V s.LengthValue](size V) s.Attr { return s.Of(s.Width(size), s.Height(size)) }

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton[I ui.SVGValue, C s.ColorValue, L ui.StringValue](icon I, size float32, color C, label L) ui.Element {
	return roundButton(size, color, label).Children(func() { ui.Icon(icon).Style(square(size)) })
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton[C s.ColorValue](playing func() bool, size float32, color C) ui.Element {
	return roundButton(size, color, "播放/暂停").Children(func() { nPlayPause(now(playing), just(size)) })
}

// roundButton is the button of iconButton, without its icon.
func roundButton[C s.ColorValue, L ui.StringValue](size float32, color C, label L) ui.Element {
	return ui.ButtonBase().Label(label).Style(square(size+16), centered, s.Radius(999), s.Shrink(0), s.TextColor(color),
		s.Background(s.RGBA(128, 128, 128, 0)), s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))), s.Pressed(s.Scale(0.88)), turnCard)
}

// pillButton is a rounded button with an icon and a label.
func pillButton[L ui.StringValue](icon *ui.SVG, label L, bg, fg s.Color) ui.Element {
	return pillWords(pillBase(bg, fg), icon, label)
}

// softPill is a pillButton for what a page offers beside its main button:
// a veil the page's backdrop shows through, as the list's search and sort
// are, not a solid grey, which sat on a colored backdrop like a patch.
func softPill[L ui.StringValue](icon *ui.SVG, label L, fg s.Color) ui.Element {
	return pillWords(softBase(fg), icon, label)
}

// pillWords puts icon and label on b, a pill.
func pillWords[L ui.StringValue](b ui.Element, icon *ui.SVG, label L) ui.Element {
	return b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(square(14))
		}
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
	})
}

// pillIcon is a pillButton with no words, round, label its tooltip.
func pillIcon(icon *ui.SVG, label string, bg, fg s.Color) ui.Element {
	return roundPill(pillBase(bg, fg), icon, label)
}

// roundPill makes b, a pill, a round one with icon alone.
func roundPill(b ui.Element, icon *ui.SVG, label string) ui.Element {
	return b.Style(s.Padding(0), s.Width(36), s.Justify(s.Center), s.Shrink(0)).Label(label).Tooltip(label).
		Children(func() { ui.Icon(icon).Style(square(14)) })
}

// pillBase is the capsule of a pillButton, with nothing on it yet.
func pillBase(bg, fg s.Color) ui.Element {
	return pillFilled(bg, lighter(bg), fg)
}

// softBase is the capsule of a softPill.
func softBase(fg s.Color) ui.Element { return pillFilled(pal.hover, pal.press, fg) }

// bareBase is a capsule that shows under the pointer alone: for what matters
// least in a header.
func bareBase(fg s.Color) ui.Element { return pillFilled(s.RGBA(128, 128, 128, 0), pal.hover, fg) }

// pillFilled is a pill filled with bg, and with over under the pointer.
func pillFilled(bg, over, fg s.Color) ui.Element {
	return ui.ButtonBase().Style(s.Height(36), s.PaddingX(18), s.Gap(8), s.Radius(999), s.Align(s.Center), s.TextColor(fg),
		s.Background(bg), s.Hover(s.Background(over)), s.Pressed(s.Scale(0.96)), turnCard)
}

// A coverOf is what a cover shows.
type coverOf struct {
	url func() string
	px  func() int
	// same, if set, tells whose the cover is: another url of the same song
	// leaves the cover before it showing until it has loaded.
	same func() any
	// small, if not 0, is the size of a cover already here that fills in
	// while px loads.
	small int
}

// picture is what c shows, nil while there is nothing to.
func (a *app) picture(c coverOf) *ui.Memo[*ui.Bitmap] {
	// The artwork rather than its bitmap alone: while it is held, the cache
	// finds it again after letting it go, rather than load it anew.
	var held *artwork
	var of any
	return ui.NewMemo(now(func() *ui.Bitmap {
		url := c.url()
		whose := any(url)
		if c.same != nil {
			whose = c.same()
		}
		if whose != of || url == "" {
			held, of = nil, whose
		}
		if url == "" {
			return nil
		}
		if art := a.art.get(sizedImage(url, c.px()), false); bitmap(art) != nil {
			held = art
		} else if bitmap(held) == nil && c.small > 0 {
			held = a.art.peek(sizedImage(url, c.small))
		}
		return bitmap(held)
	}))
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover[U ui.StringValue](url U, px int, size, radius float32) ui.Element {
	return a.coverBox(coverOf{url: saidText(url), px: just(px)}, size, radius)
}

// trackCover shows a song's cover and keeps its last displayed image while a
// replacement URL for the same song loads.
func (a *app) trackCover(tr func() *music.Track, px int, size, radius float32) ui.Element {
	return a.coverBox(coverOf{
		url:  func() string { return tr().Album.ImageURL },
		px:   just(px),
		same: func() any { return a.trackCoverKey(tr()) },
	}, size, radius)
}

func (a *app) coverBox(of coverOf, size, radius float32) ui.Element {
	return ui.Box().Style(square(size), s.Radius(radius), s.Shrink(0), centered).Children(func() {
		a.coverIn(of, radius, func(in *ui.Animated) {
			ui.Icon(iconNote).Style(square(size*0.3), s.TextColor(pal.faint), ui.LiveOpacity(func() float32 { return 1 - in.Get() }))
		})
	})
}

// coverIn fills its parent with a cover, its corners rounded by radius, over
// a placeholder with waiting on it, if given, which it fades in over. The
// cover rounds itself rather than its parent clipping it.
func (a *app) coverIn(of coverOf, radius float32, waiting func(in *ui.Animated)) {
	pic := a.picture(of)
	in := nArtIn(func() bool { return pic.Get() != nil })
	ui.Show(func() bool { return in.Get() < 1 }, func() {
		ui.Box().Style(fills, s.Radius(radius), s.Background(pal.hover), centered).Children(func() {
			if waiting != nil {
				waiting(in)
			}
		})
	})
	artImage(pic.Get, radius, in)
}

// artImage fills its parent with pic, its corners rounded by radius, as far
// faded in as in, if given.
func artImage(pic func() *ui.Bitmap, radius float32, in *ui.Animated) {
	ui.Show(func() bool { return pic() != nil }, func() {
		img := ui.Image(func() ui.ImageSource { return pic() }).Fit(ui.Cover).PassThrough(true).Style(fills, s.Radius(radius))
		if in != nil {
			img.Style(ui.LiveOpacity(in))
		}
	})
}

type trackCoverKey struct {
	track   music.TrackKey
	account int
	local   string
}

// trackCoverKey keys the cover of tr apart from other songs', so that it
// keeps its last image while a new URL of it loads.
func (a *app) trackCoverKey(tr *music.Track) any {
	key := trackCoverKey{account: a.accountGen, track: tr.Key()}
	if tr.ID == "" {
		key.local = tr.LocalPath
	}
	return key
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p painter, r ui.Rect, st *barState, n int, color s.Color, minH float32) {
	for _, b := range barRects(r, st, n, minH) {
		p.Fill(b, color, b.W/2)
	}
}

// barRects are n bars of st across r, each at least minH tall.
func barRects(r ui.Rect, st *barState, n int, minH float32) []ui.Rect {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	out := make([]ui.Rect, n)
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		out[i] = ui.Rect{X: r.X + float32(i)*(w+gap), Y: r.Y + (r.H-h)/2, W: w, H: h}
	}
	return out
}

// segment is one segment of a segmented control: its words, or an icon
// with the words as its name and tooltip.
type segment struct {
	label string
	icon  *ui.SVG
	tip   string
}

// The segmented control's measures: a track 30 tall, the capsule inset by
// 3, both round at the ends (999); an icon's segment is 38 wide.
const (
	segHeight = 30
	segInset  = 3
	segIconW  = 38
)

// segTrack, segCapsule and segPress are a segmented control's track, its
// capsule and a held segment's shade: the albums' switch has them too.
var (
	segTrack   = s.LightDark(s.RGBA(0, 0, 0, 0.055), white.Alpha(0.07))
	segCapsule = s.LightDark(white, white.Alpha(0.17))
	segPress   = s.LightDark(s.RGBA(0, 0, 0, 0.06), white.Alpha(0.07))
	segShadeA  = s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.28))
	segShadeB  = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.Transparent)
)

// segmented is a segmented control: segments of one width in a quiet
// track, with nothing between them, the one chosen raised on a capsule
// that slides to the next as it changes, its name in the text's own
// color and weight where the others' are muted. at says which is chosen,
// and pick is told of another. It is the app's one segmented control: the
// settings, the pages' tabs, the effects and the support page all use
// it (the albums' list/grid switch draws the same with its own glide).
func (a *app) segmented(at func() int, pick func(int), labels ...string) ui.Element {
	return a.segmentedOf(at, pick, wordSegments(labels), nil)
}

// segmentedIcons is a segmented control of icons, named by labels.
func (a *app) segmentedIcons(at func() int, icons []*ui.SVG, labels []string, pick func(int)) ui.Element {
	segs := wordSegments(labels)
	for i := range segs {
		segs[i].icon = icons[i]
	}
	return a.segmentedOf(at, pick, segs, nil)
}

// segmentedTips is a segmented control of words, each explained by its tip
// as the pointer rests on it.
func (a *app) segmentedTips(at func() int, labels, tips []string, pick func(int)) ui.Element {
	segs := wordSegments(labels)
	for i := range segs {
		segs[i].tip = tips[i]
	}
	return a.segmentedOf(at, pick, segs, nil)
}

func wordSegments(labels []string) []segment {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return segs
}

// segmentedOf is segmented, of segs. active, if given, hides the selection
// while it does not hold, as another mode plays: a press on the segment
// chosen is picked then too. Named as a whole, as 歌词文件格式 for LRC / SRT,
// it has a Label.
func (a *app) segmentedOf(at func() int, pick func(int), segs []segment, active func() bool) ui.Element {
	c := ui.Current()
	const inset = segInset
	width := float32(0)
	for _, sg := range segs {
		if sg.icon != nil {
			width = max(width, segIconW)
			continue
		}
		width = max(width, c.ShapeText(sg.label, s.FontSize(13), 0).Width+30)
	}
	chosen, held := ui.NewSignal(at()), ui.NewSignal(false)
	follow(at, func(i, _ int) { chosen.Set(i) })
	shown := now(func() bool { return (active == nil || active()) && at() >= 0 && at() < len(segs) })
	parts := ui.SegmentedBase(chosen)
	els := make([]ui.Element, len(segs))
	ui.Watch(chosen.Get, func(i, _ int) {
		if i != at() && i >= 0 && i < len(segs) {
			a.mk.segAt = els[i].Bounds()
			pick(i)
			// A signal's watcher is no input handler, after which what pick
			// changed would show by itself.
			a.redraw()
			chosen.Set(at()) // back, where it was not taken
		}
	})
	slide := ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}}
	liquid := a.liquidOK()
	if liquid {
		slide = lensSlide
	}
	pos := ui.AnimateTo(func() float32 { return float32(max(chosen.Get(), 0)) }, slide)
	lift := func() float32 { return 0 }
	if liquid {
		lift = lensLift(pos, func() float32 { return float32(max(chosen.Get(), 0)) }, held.Get)
	}
	parts.Group.Style(s.Height(segHeight), s.Padding(inset), s.Gap(0), s.Radius(999), s.Background(segTrack), s.BorderWidth(0)).Children(func() {
		ui.Show(shown, func() {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(inset), s.Top(inset), s.Width(width), s.Height(segHeight-2*inset),
				s.Radius(999), s.Background(segCapsule), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: segShadeA}, s.BoxShadow{Y: 2, Blur: 6, Color: segShadeB}),
				ui.LivePose(func() s.Transform { return s.Transform{X: pos.Get() * width} }),
				ui.LiveOpacity(func() float32 { return 1 - lift() }))
		})
		for i, sg := range segs {
			on := func() bool { return shown() && chosen.Get() == i }
			seg := parts.Segment().Label(sg.label)
			els[i] = seg
			seg.Style(s.Width(width), s.Height(segHeight-2*inset), s.Padding(0), centered, s.Radius(999), s.BorderWidth(0),
				s.Background(s.Transparent), s.TextColor(pal.text.Alpha(0.62)), s.FontWeight(s.Regular), s.Hover(s.TextColor(pal.text)),
				s.When(func() bool { return !on() }, s.Pressed(s.Background(segPress))),
				s.When(on, s.TextColor(pal.text), s.FontWeight(s.Semibold)), turnColors)
			if sg.icon != nil {
				seg.Tooltip(sg.label)
			} else if sg.tip != "" {
				seg.Tooltip(sg.tip)
			}
			again := false
			seg.OnPress(func(down bool) {
				if down {
					again = at() == i && !shown()
				}
				held.Set(down && at() == i)
			})
			if active != nil {
				// In place of the segment's own, which chooses it.
				seg.OnClick(func() {
					if again {
						pick(i)
						return
					}
					chosen.Set(i)
				})
			}
			seg.Children(func() {
				if sg.icon != nil {
					ui.Icon(sg.icon).Style(square(15))
					return
				}
				ui.Text(sg.label).Style(s.FontSize(13), s.SingleLine(true))
			})
		}
		if liquid {
			// The lens: larger than the capsule, the names under it bent
			// through it.
			ui.Show(shown, func() {
				a.liquidLens(func() ui.Rect {
					return ui.Rect{X: inset + pos.Get()*width, Y: inset, W: width, H: segHeight - 2*inset}
				}, lift, 0.1, 0.2)
			})
		}
	})
	return parts.Group
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg func() *paged, next func()) {
	c := ui.Current()
	foot := ui.Row().Style(s.Height(56), s.Gap(12), centered).Children(func() {
		says := func() string {
			if p := pg(); p.loading {
				return "正在加载…"
			} else {
				return p.err
			}
		}
		ui.Text(now(says)).Style(s.FontSize(12.5), s.TextColor(pal.muted))
		when(func() bool { p := pg(); return !p.loading && p.err != "" }, func() { ui.Button("重试").OnClick(next) })
	})
	near := foot.InView(ui.InViewOptions{Margin: s.Pad(c.Size().Peek().Height)})
	ui.Watch(now(func() bool { p := pg(); return near.Get() && p.more && !p.loading && p.err == "" }), func(ask, _ bool) {
		if ask {
			next()
		}
	})
}

// grid lays its children out in cols columns of one width.
func grid(cols func() int) ui.Element {
	return ui.Box().Style(s.Columns(func() s.TrackList { return s.Repeat(max(cols(), 1), s.Fr(1)) }))
}

// hoverOr is whether the pointer is over el, or its menu open.
func (a *app) hoverOr(el ui.Element, also ...func() bool) func() bool {
	in, held := hovering(el), now(func() bool { return a.menuHeld(el) })
	return func() bool {
		for _, f := range also {
			if f() {
				return true
			}
		}
		return in.Get() || held()
	}
}
