package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// dailyArt is the cover of the day's songs: their first cover, blurred,
// with the date set large over it.
func (a *app) dailyArt(size float32) {
	c := ui.Current()
	blurred := now(func() *ui.Bitmap {
		if len(a.daily) == 0 {
			return nil
		}
		return backdrop(a.art.get(sizedImage(a.daily[0].Album.ImageURL, 600), true))
	})
	radius := size * 0.07
	ui.Box().Style(square(size), s.Radius(radius), s.Background(s.Hex("#3a3a40")),
		s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Spread: -10, Color: pal.cardShade})).Children(func() {
		artImage(blurred, radius, nArtIn(func() bool { return blurred() != nil }))
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(radius),
			ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: s.RGBA(0, 0, 0, 0), At: 0.35},
				{Color: s.RGBA(0, 0, 0, 0.4), At: 1},
			}}))
		ui.Column().Style(s.Position(s.Absolute), s.Left(size*0.09), s.Bottom(size*0.08), s.TextColor(white)).Children(func() {
			ui.Text(now(func() string { return fmt.Sprint(c.Now().Day()) })).Style(s.FontSize(size*0.44), s.FontWeight(300), s.LetterSpacing(-size*0.02), s.FontFeatures("tnum"), s.LineHeight(1))
			ui.Text(now(func() string { return fmt.Sprintf("%d月 · %s", c.Now().Month(), weekday(c.Now())) })).Style(s.FontSize(max(11, size*0.075)), s.FontWeight(600), s.TextColor(white.Alpha(0.85)))
		})
	})
}

// dailyCard leads the home page: the day's songs, in the page's colors
// (deckColors), their first cover's glowing behind its record, the day's
// date set huge and faint behind them. The first
// cover is a sleeve with its record peeking out, the next two behind it;
// on wide pages the first picks are listed between. Under the pointer the
// covers fan and the record slides out, turning; while the day's songs
// play it turns on, and grooves ripple out from it across the card.
// Lying under another page of the home page's calendar (back), it keeps
// still and takes no pointer.
func (a *app) dailyCard(back func() bool) {
	c := ui.Current()
	cover := func() string {
		if len(a.daily) == 0 {
			return ""
		}
		return a.daily[0].Album.ImageURL
	}
	art := now(func() *artwork {
		if url := cover(); url != "" {
			return a.art.get(sizedImage(url, 600), true)
		}
		return nil
	})
	// What has room in a card this wide: the stack of covers, the first
	// picks, the day set huge.
	room := func(w float32) func() bool { return now(func() bool { return a.pageWidth()-2*pagePad >= w }) }
	showStack, showPicks, showDay := room(620), room(1040), room(900)
	card := ui.ButtonBase().Style(s.Height(dailyHeight), s.Radius(dailyRadius), s.TextColor(white)).FocusRing(false).Label("每日推荐")
	over := hovering(card)
	hovered := now(func() bool { return over.Get() && !back() })
	a.deckGrip(card, deckDaily)
	ours := now(func() bool { ours, _ := a.dailyPlaying(); return ours })
	playing := now(func() bool { _, playing := a.dailyPlaying(); return playing })
	still := func() bool { return c.Preferences().ReduceMotion }
	fanned := func() bool { return hovered() && !still() }

	// The cover's colors, eased in as it loads.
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
	a.deckCardShadow(card, deckDaily, lift.Get)
	// A sheen sweeps across once as the pointer comes in.
	sweep := a.deckSweep(fanned)

	// The record: tucked in, out a little under the pointer, out while it
	// plays.
	out := eased(func() float32 {
		switch {
		case ours():
			return 1
		case hovered():
			return 0.6
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25}})
	turn := now(func() float64 {
		switch {
		case still(), back():
		case playing():
			return 1
		case hovered():
			return 0.12
		}
		return 0
	})

	card.OnClick(a.dailyOpen)
	card.Children(func() {
		ground := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true)
		seen := inSight(ground)
		ground.Draw(func(p *ui.Painter, r ui.Rect) {
			spin := &a.dailySpin
			// At the display's rate: paced to dailyRate, the frames that only
			// paint came unevenly on Windows once the pointer rested, the
			// refreshes between skipped by more than they should be.
			spin.to = turn()
			if spin.step(p.Now(), spin.to) && seen.Peek() {
				p.AnimationFrame()
			}
			// Where the record turns: at the right, in its sleeve's stack.
			cx := r.X + r.W - dailyPadX - 12 - deckSmallCover/2
			if showStack() {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out.Get())
			}
			drawDailyBackdrop(p, r, backdrop(art()), deep.Get(), rich.Get(), glow.Get(), cx, float32(spin.angle), sweep.Get())
			// The day, set huge and faint after the words, cut off by the
			// foot, where the covers leave it room.
			if showDay() {
				day := spanOf(fmt.Sprint(c.Now().Day()), 240, white.Alpha(0.055), s.FontWeight(800), s.LetterSpacing(-12), s.FontFeatures("tnum"))
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		type look struct {
			seen, stack bool
			day         int
			turn        float64
			blurred     *ui.Bitmap
			colors      [3]s.Color
			out, sweep  float32
		}
		redrawnAs(ground, func() look {
			l := look{seen: seen.Get(), stack: showStack(), turn: turn(), blurred: backdrop(art()),
				colors: [3]s.Color{deep.Get(), rich.Get(), glow.Get()}, out: out.Get(), sweep: sweep.Get()}
			if showDay() {
				l.day = c.Now().Day()
			}
			return l
		})
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, dailyPadX), s.Gap(28), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				ui.Text(now(func() string {
					day := c.Now()
					return fmt.Sprintf("%d月%d日 %s · %s", day.Month(), day.Day(), weekday(day), a.dailyNote())
				})).Style(s.FontSize(12), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(white.Alpha(0.66)), s.MaxLines(1))
				ui.Text("每日推荐").Style(s.FontSize(32), s.FontWeight(800), s.LetterSpacing(-0.8), s.LineHeight(1.15))
				ui.Text(now(func() string { return dailyArtists(a.daily) })).Style(s.FontSize(13), s.TextColor(white.Alpha(0.8)), s.MaxLines(1))
				ui.Row().Style(s.Gap(10), s.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(func() []music.Track { return a.daily }, ours, playing)
					when(func() bool { return a.profile == nil }, func() {
						pillButton(iconUser, "登录", white.Alpha(0.16), white).OnClick(a.openLogin)
					})
				})
			})
			when(showPicks, func() { a.dailyPicks(func() []music.Track { return a.daily }, ours) })
			by(func() float32 {
				switch {
				case showStack():
					return stackWidth
				case a.pageWidth()-2*pagePad >= deckSmallMin:
					return deckSmallCover
				}
				return 0
			}, func(w float32) {
				switch w {
				case stackWidth:
					a.dailyStack(fanned, out.Get, turn)
				case deckSmallCover:
					a.deckCoverArt("small", cover, iconNote, fanned, deckSmallCover)
				}
			})
		})
	})
}

// dailyOpen opens the day's songs, as a click on their card does.
func (a *app) dailyOpen() {
	if a.deckClicked(true) {
		a.open(route{page: pageDaily})
	}
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate is how many frames a second the daily card draws the bars on
// its play button and its picks: every frame of a 120 Hz display redrew
// the whole card 120 times a second, for motion that looks as smooth at
// half of that. The record turns at the display's rate.
const dailyRate = 60

// recordOut is how far right of its sleeve's middle the record's is, as
// far out as out.
func recordOut(out float32) float32 { return 30 + 46*out }

// dailyPlaying reports whether the day's songs are what plays, and whether
// they play now rather than paused.
func (a *app) dailyPlaying() (ours, playing bool) {
	if !a.queueIs(a.daily) {
		return false, false
	}
	return true, a.pl.Playing()
}

// queueIs reports whether songs are what the player plays from.
func (a *app) queueIs(songs []music.Track) bool {
	q, cur := a.pl.Queue(), a.pl.Current()
	return cur != nil && len(q) == len(songs) && len(q) > 0 && q[0].Key() == songs[0].Key() && q[len(q)-1].Key() == songs[len(q)-1].Key()
}

// pickMark is what a song's row on the daily and style cards shows before
// its name, in a box size across: its number, or a play button under the
// pointer; on the song that plays, a round button lit up, its bars moving
// with the music as it plays, which turn to pause under the pointer, or to
// play when paused. The row's click is the button's.
func (a *app) pickMark(num string, numColor s.Color, size float32, hovered, current, playing func() bool) {
	box := ui.Box().Style(square(size), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(999))
	on := easedOn(current, ui.Snappy)
	box.Style(s.Background(now(func() s.Color {
		lit := float32(0.2)
		if hovered() {
			lit = 0.3
		}
		return white.Alpha(lit * max(on.Get(), 0))
	})), ui.LivePose(now(func() s.Transform {
		if on := on.Get(); on > 0.005 {
			return s.Transform{Scale: 0.7 + 0.3*on}
		}
		return s.Transform{}
	})))
	icon := size * 0.42
	type mark struct{ current, playing, hovered bool }
	box.Children(func() {
		by(func() mark { return mark{current(), playing(), hovered()} }, func(m mark) {
			switch {
			case m.current && m.playing && !m.hovered:
				bars := ui.Box().Style(s.Width(size*0.48), s.Height(size*0.42))
				seen := inSight(bars)
				bars.Draw(func(p *ui.Painter, r ui.Rect) {
					lv, live := a.pl.Levels()
					a.pickBars.step(p.Now(), lv, live)
					drawBars(winPainter{p}, r, &a.pickBars, 3, white, 2)
					if (live || a.pickBars.group(0, player.Bands) > 0.01) && seen.Peek() {
						p.AnimationFrameRate(dailyRate)
					}
				})
				// Fallen flat while the song loads, they ask for no frames:
				// the sound coming in has them drawn again.
				redrawnAs(bars, func() barsLook { return a.barsLook(seen) })
			case m.current && m.playing:
				ui.Icon(iconPause).Style(square(icon))
			case m.current || m.hovered:
				// A play icon sits a little right of its middle, as it looks.
				ui.Icon(iconPlay).Style(square(icon), s.Margin(0, 0, 0, 1))
			default:
				ui.Text(num).Style(s.FontSize(12), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(numColor))
			}
		})
	})
}

// barsLook is what has the bars of a card of the calendar drawn again, but
// for the sound, for which they ask for frames.
type barsLook struct {
	seen, live bool
	song       music.TrackKey
	ink        s.Color
}

func (a *app) barsLook(seen ui.Reader[bool]) barsLook {
	_, live := a.pl.Levels()
	l := barsLook{seen: seen.Get(), live: live, ink: a.pal.accent}
	if tr := a.pl.Current(); tr != nil {
		l.song = tr.Key()
	}
	return l
}

// dailyColors returns the card's colors for the day's first cover: a deep
// and a rich shade of its hue, a little turned, and a bright one to glow,
// at depths that white reads over whatever the cover. A gray cover, or one
// still loading, takes NetEase's red.
func dailyColors(art *artwork) (deep, rich, glow s.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
}

// drawDailyBackdrop paints the daily card in r: a gradient of the cover's
// colors, the cover itself blurred faintly through it, a glow where the
// record turns at cx, and grooves rippling out from it, which travel as
// the record turns to angle; and, as sweep goes from 0 to 1, a sheen
// crossing it.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow s.Color, cx, angle, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.12)})
		}
		// Deeper behind the words, at the left.
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		// The glow behind the record, and light from above.
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.45))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.08))
		// Grooves rippling out, fainter as they go, travelling a groove a
		// turn by whole pixels of the screen, which the rings are drawn
		// at: the card around the record is drawn again only as they move
		// one, not for each frame the record turns.
		const gap = 18
		off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
		for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// Faded in as each leaves the record.
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 1, rr)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	// A hairline of light around its edge, as on glass.
	p.Border(r, white.Alpha(0.1), 1, dailyRadius)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState turns the daily card's record: its angle, in degrees, and how
// fast it turns, as a part of a turntable's speed, which eases up and
// glides to a stop.
type spinState struct {
	angle, speed float64
	// to is the speed it eases to, which every painter of it steps by.
	to   float64
	last time.Time
}

// step turns the record on to now, its speed easing to to, and reports
// whether it still turns.
func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 33⅓ turns a minute.
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	return s.speed > 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []music.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(songs))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(songs))
}

// dailyPlayButton plays songs, ours while they are what plays; while they
// play it says so, its bars dancing, and pauses them; paused, it goes on.
func (a *app) dailyPlayButton(songs func() []music.Track, ours, playing func() bool) {
	b := ui.ButtonBase().Style(s.Height(38), s.PaddingX(20), s.Gap(8), s.Radius(999), s.Align(s.Center), s.TextColor(s.Hex("#1d1d1f")),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}), a.pressTo(0.95))
	over := hovering(b)
	fill := inkTo(func() s.Color {
		if over.Get() {
			return s.Hex("#f2f2f4")
		}
		return white
	}, motionHover)
	// As wide hovered as not, its icon and its four characters: narrower,
	// it would leave the pointer, and flicker between the two.
	label := now(func() string {
		switch {
		case playing() && over.Get():
			return "暂停播放"
		case playing():
			return "正在播放"
		case ours():
			return "继续播放"
		}
		return "播放"
	})
	b.Style(s.Background(fill.Get)).Label(label)
	b.OnClick(func() {
		if ours() {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs(), firstPlayable(songs()))
		}
	})
	b.Children(func() {
		when(func() bool { return playing() && !over.Get() }, func() {
			bars := ui.Box().Style(s.Width(14), s.Height(13))
			seen := inSight(bars)
			bars.Draw(func(p *ui.Painter, r ui.Rect) {
				lv, live := a.pl.Levels()
				a.dailyBars.step(p.Now(), lv, live)
				drawBars(winPainter{p}, r, &a.dailyBars, 4, a.pal.accent, 2.5)
				if (live || a.dailyBars.group(0, player.Bands) > 0.01) && seen.Peek() {
					p.AnimationFrameRate(dailyRate)
				}
			})
			redrawnAs(bars, func() barsLook { return a.barsLook(seen) })
		}, func() {
			ui.Icon(func() *ui.SVG {
				if playing() {
					return iconPause
				}
				return iconPlay
			}).Style(square(14))
		})
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(650), s.SingleLine(true))
	})
}

// dailyPicks lists the first songs of songs, numbered, the one playing
// with its bars; each plays songs from it.
func (a *app) dailyPicks(songs func() []music.Track, ours func() bool) {
	ui.Column().Style(s.Width(236), s.Shrink(0), s.Gap(2)).Children(func() {
		each(func() []music.Track { return songs()[:min(3, len(songs()))] }, func(i int, tr *music.Track) {
			row := ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Gap(12), s.Padding(7, 12), s.Radius(14), s.Align(s.Center)).FocusRing(false)
			a.songContext(row, tr, music.Ref{})
			over := hovering(row)
			bg := inkTo(func() s.Color {
				if over.Get() || a.menuHeld(row) {
					return white.Alpha(0.1)
				}
				return white.Alpha(0)
			}, motionHover)
			current := now(func() bool {
				cur := a.pl.Current()
				return ours() && cur != nil && cur.Ref() == tr.Ref()
			})
			playing := now(func() bool { return a.pl.Playing() })
			row.Style(s.Background(bg.Get)).Label(now(func() string {
				if current() && playing() {
					return "暂停 " + tr.Name
				}
				return tr.Name
			}))
			row.OnClick(func() {
				if current() {
					a.pl.TogglePlay()
				} else {
					a.playPicked(songs(), i)
				}
			})
			row.Children(func() {
				a.pickMark(fmt.Sprintf("%02d", i+1), white.Alpha(0.45), 24, over.Get, current, playing)
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(13), s.FontWeight(600), s.MaxLines(1))
					a.artistLinks(func() *music.Track { return tr }, white.Alpha(0.6), white).Style(s.FontSize(11.5), s.MaxLines(1))
				})
			})
		})
	})
}

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(fanned func() bool, out func() float32, turn func() float64) {
	spread := easedOn(fanned, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}})
	cover := func(i int) string {
		if i >= len(a.daily) {
			return ""
		}
		return a.daily[i].Album.ImageURL
	}
	ui.Box().Style(s.Width(stackWidth), s.Height(sleeveSize), s.Shrink(0)).Children(func() {
		// The covers behind, the farthest first.
		by(func() int { return max(min(2, len(a.daily)-1), 0) }, func(behind int) {
			for i := behind; i >= 1; i-- {
				size, n := float32(sleeveSize-18*i), float32(i)
				ui.Box().Style(s.Position(s.Absolute), s.Left(sleeveLeft-30*n), s.Top((sleeveSize-size)/2), square(size), s.Radius(14),
					s.Opacity(1-0.12*n), s.Shadow(s.BoxShadow{Y: 10, Blur: 22, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}),
					ui.LivePose(func() s.Transform {
						k := spread.Get()
						return s.Transform{Rotate: lerp(-5*n, -9*n, k), X: -10 * n * k, Y: lerp(2, -2, k)}
					})).Children(func() { a.coverFill(func() string { return cover(i) }, 240, 14) })
			}
		})
		// The record, behind its sleeve.
		mid := float32(sleeveLeft + sleeveSize/2)
		label := now(func() *ui.Bitmap { return bitmap(a.art.get(sizedImage(cover(0), 240), false)) })
		record := ui.Box().Style(s.Position(s.Absolute), s.Left(func() float32 { return mid + recordOut(out()) - recordSize/2 }), s.Top((sleeveSize-recordSize)/2),
			square(recordSize), s.Radius(recordSize/2), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Spread: -4, Color: s.RGBA(0, 0, 0, 0.5)}))
		seen := inSight(record)
		record.Draw(func(p *ui.Painter, r ui.Rect) {
			// It turns in its own frames too: those of the backdrop alone
			// left it as it was painted once the pointer rested, and it
			// stepped on as the view built again (a viewer, 1.3.1).
			spin := &a.dailySpin
			if spin.step(p.Now(), spin.to) && seen.Peek() {
				p.AnimationFrame()
			}
			drawRecord(p, r, label(), float32(spin.angle))
		})
		type look struct {
			seen, playing bool
			// The backdrop sets the speed it turns at.
			turn  float64
			label *ui.Bitmap
		}
		redrawnAs(record, func() look { return look{seen.Get(), a.pl.Playing(), turn(), label()} })
		// The sleeve.
		ui.Box().Style(s.Position(s.Absolute), s.Left(sleeveLeft), s.Top(0), square(sleeveSize), s.Radius(14),
			s.Shadow(s.BoxShadow{Y: 16, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.5)}),
			ui.LivePose(func() s.Transform { k := spread.Get(); return s.Transform{Rotate: -2 * k, Y: -3 * k} })).Children(func() {
			a.coverFill(func() string { return cover(0) }, 400, 14)
			// Light on its gloss, and its edge.
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.BorderWidth(1), s.BorderColor(white.Alpha(0.14)),
				ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
					{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
					{Color: s.RGBA(0, 0, 0, 0), At: 0.7}, {Color: s.RGBA(0, 0, 0, 0.18), At: 1},
				}})).PassThrough(true)
		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, s.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, s.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, s.RGBA(0, 0, 0, 0.35), 1.5, lr)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, s.Hex("#0e0e10"), 2.5)
}

// dailyNote says, shortly, how the day's songs are picked.
func (a *app) dailyNote() string {
	if a.profile == nil {
		return "登录后为你专属生成"
	}
	return "每天 6:00 更新"
}

// dailyBlurb says whose taste the day's songs follow.
func (a *app) dailyBlurb() string {
	if a.profile == nil {
		return "大家都在听的好歌，登录后为你专属生成"
	}
	return "根据你的音乐口味生成，每天 6:00 更新"
}

func (a *app) dailyPage() {
	loading := func() bool { return len(a.daily) == 0 }
	shimmer := a.pageShimmer()
	header := func() {
		ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
			a.dailyArt(212)
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text("每日推荐").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
				ui.Text("每日歌曲推荐").Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6))
				when(loading, func() {
					shimmer.text(13, 1.3).Style(s.Width(240))
					ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0)).Children(func() {
						shimmer.bone(18).Style(s.Width(112), s.Height(36))
						shimmer.bone(18).Style(s.Width(112), s.Height(36))
					})
				}, func() {
					line := ui.Text(now(func() string { return fmt.Sprintf("%d 首 · %s", len(a.daily), a.dailyBlurb()) })).Style(s.FontSize(13), s.TextColor(pal.muted))
					a.loadedIn(line, 1)
					buttons := ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0))
					a.loadedIn(buttons, 2)
					buttons.Children(func() {
						pillButton(iconPlay, "播放全部", pal.accent, pal.onAccent).OnClick(func() { a.playList(a.daily, false) })
						softPill(iconShuffle, "随机播放", pal.text).OnClick(func() { a.playList(a.daily, true) })
						softPill(iconHistory, "历史日推", pal.text).OnClick(func() { a.open(route{page: pageHistoryDaily}) })
						a.batchEntry()
					})
				})
			})
		})
	}
	when(func() bool { return loading() && !a.homeLoading }, func() {
		a.centered(func() string { return "暂时没有推荐" }, a.loadHome)
	}, func() {
		when(loading, func() {
			a.trackSkeleton(shimmer, true, header)
		}, func() {
			a.trackRows(func() []music.Track { return a.daily }, true, header)
		})
	})
}

// inSight tells whether any of el shows, for a drawing that asks for frames
// only then, and is drawn again as it comes back (redrawn). An element
// scrolled away is still drawn once it asked for a frame, and asked for the
// next: the home page went on at the display's rate with its calendar out of
// view. Its Painter does not know: a page of the calendar draws into its
// bitmap, where all of it shows.
func inSight(el ui.Element) ui.Reader[bool] { return el.InView(ui.InViewOptions{}) }
