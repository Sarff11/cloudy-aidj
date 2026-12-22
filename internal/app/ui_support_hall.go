package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
)

// The hall of the thanks wall, as a small theatre: the stage under its
// lights, four rows of twenty-five seats curved round it, a face in each
// one taken, and a ticket that says whose the seat pointed at is. It is
// dark in both themes, as a theatre is.

// The hall as drawn, before it is scaled to the room there is: its size,
// and the arcs its rows sit on, round a point above the stage.
const (
	hallW, hallH        = 660, 388
	hallArc             = 0.5 // how far each row turns, in radians, each way
	hallRow0, hallRowBy = 566, 26
	hallCY              = -356
	hallSeat            = 17
	hallTicketH         = 58
	hallStageH          = 272
	hallBareH           = 316 // how tall it is without the ticket under its seats
)

// hallArt is the stage under its lights, the hall down to hallStageH.
var hallArt = themed(hallW, hallStageH, func(bool) string {
	beam := func(d, opacity string) string {
		return `<path d="` + d + `" fill="url(#b)" opacity="` + opacity + `"/>`
	}
	const scale = 1.0
	return `<defs><linearGradient id="b" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffd9e0" stop-opacity=".5"/><stop offset="1" stop-color="#ffd9e0" stop-opacity="0"/></linearGradient>` +
		`<radialGradient id="g" gradientUnits="userSpaceOnUse" cx="0" cy="0" r="1" gradientTransform="translate(330 0) scale(330 272)"><stop offset="0" stop-color="#5d4387"/><stop offset="1" stop-color="#5d4387" stop-opacity="0"/></radialGradient>` +
		`<linearGradient id="m" x1=".2" y1="0" x2=".7" y2="1"><stop offset="0" stop-color="#e4dcff"/><stop offset="1" stop-color="#ffa6b3"/></linearGradient></defs>` +
		`<rect width="660" height="272" fill="url(#g)"/>` +
		beam("M238 0L132 240H343L257 0Z", ".5") + beam("M422 0L528 240H317L403 0Z", ".5") + beam("M320 0L238 194H422L340 0Z", ".6") +
		`<path d="M198 126V142A132 23 0 0 0 462 142V126Z" fill="#5d4385"/><ellipse cx="330" cy="126" rx="132" ry="23" fill="#a077b4"/><ellipse cx="330" cy="124" rx="79" ry="12" fill="#ffd9e0" fill-opacity=".55"/>` +
		fmt.Sprintf(`<g transform="translate(%.1f %.1f) scale(%.1f)"><path d="%s" fill="url(#m)"/></g>`, 330-cloudmark.CX*scale, 74-cloudmark.CY*scale, scale, markD())
})

// hallStage is hallArt painted once, for the page and the whole wall alike:
// drawn anew at the wall's size it held the wall's first frame, on its way
// out, for 50 ms. It is nil until the frame after the first that asks.
func (a *app) hallStage(p *ui.Painter) *ui.Bitmap {
	st := &a.support
	if st.stage != nil {
		return st.stage.Bitmap()
	}
	const w, h = 2 * hallW, 2 * hallStageH
	st.stage = ui.NewCanvas(w, h)
	st.stage.Draw(p, func(cp *ui.Painter) { cp.Image(hallArt(true), ui.Rect{W: w, H: h}, ui.Contain) })
	p.AnimationFrame()
	return nil
}

// hallPlace is where seat i of a hall is, from the middle of its top edge,
// and how far it turns to face the stage, in degrees.
func hallPlace(i int, scale float32) (x, y, turn float32) {
	row, col := i/supportRowSeats, i%supportRowSeats
	half := float64(supportRowSeats-1) / 2
	at := (float64(col) - half) / half * hallArc
	arc := float64(hallRow0 + row*hallRowBy)
	return scale * float32(arc*math.Sin(at)), scale * float32(hallCY+arc*math.Cos(at)), float32(-at * 180 / math.Pi)
}

// A hallView is a hall to draw.
type hallView struct {
	hall, open, next int         // the hall shown, the one open now, the next seat's number
	seated           []supporter // everyone, in seat order
	swept            time.Time   // when a light passes over it, if one does
	radii            [2]float32  // its corners, above and below
	enter            float32     // how far its seats have come in
	bare             bool        // the ticket is drawn elsewhere (supportTicket)
	pick             func(hall int)
}

// supportHallView draws a hall width wide at scale: its seats, the switch
// between the halls where there is more than one, and the ticket of the
// seat pointed at, or chosen, or the next one. It returns that seat.
func (a *app) supportHallView(c *ui.Context, v hallView, width, scale float32) int {
	st := &a.support
	who := map[int]supporter{}
	for _, s := range inHall(v.seated, v.hall) {
		who[s.No] = s
	}
	from := hallFirst(v.hall)
	shown := st.seat
	if supportHall(max(shown, 1)) != v.hall || shown == 0 {
		shown = from
		if v.hall == v.open {
			shown = v.next
		}
	}
	accent := ui.Hex("#f0525b")
	tall := float32(hallH)
	if v.bare {
		tall = hallBareH
	}
	box := ui.Box(c.Key("theatre")).Height(tall * scale).TextColor(white).
		Label(fmt.Sprintf("%s，%d 个座位，已入座 %d 个", hallName(v.hall), supportBlock, len(who)))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		paint := func() {
			p.FillGradient(r, stops(180, "#2a2147", 0.0, "#17132b", 1.0), 0)
			w := float32(hallW) * scale
			if stage := a.hallStage(p); stage != nil {
				p.Image(stage, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y, W: w, H: hallStageH * scale}, ui.FillBox)
			}
		}
		if v.radii[1] > 0 {
			p.Clip(r, v.radii[0], paint)
		} else {
			clipTop(p, r, v.radii[0], paint)
		}
	})
	box.Children(func() {
		seats := ui.Box(c.Key(fmt.Sprint("hall-", v.hall))).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		if v.enter < 1 {
			seats.Opacity(v.enter)
		}
		size := hallSeat * scale
		seats.Children(func() {
			for i := range supportBlock {
				no := from + i
				s, sat := who[no]
				x, y, turn := hallPlace(i, scale)
				name := "空座"
				switch {
				case sat:
					name = s.Name
				case no == v.next:
					name = "下一个座位"
				}
				b := ui.ButtonBase(c.Key(no)).Absolute().Left(width/2+x-size/2).Top(y-size/2).Size(size, size).
					FocusRing(false).Label(fmt.Sprintf("座位 %s，%s", seatNo(no), name))
				if b.Hovered() {
					shown = no
				}
				if b.Clicked() {
					st.seat = no
				}
				chosen := shown == no
				b.Children(func() {
					fill := white.Alpha(0.13)
					switch {
					case sat:
						fill = supportTint(s.Name).Mix(white, 0.18)
					case no == v.next:
						fill = accent
					}
					seat := ui.Box(c).Fill().Radius(size*0.45, size*0.45, size*0.28, size*0.28).Rotate(turn).Background(fill)
					if sat {
						seat.Shadow(0, 0, 9*scale, 0, fill.Alpha(0.4))
					}
					if chosen {
						seat.Border(1.5, white)
					}
					if no == v.next && !sat {
						seat.Draw(func(p *ui.Painter, r ui.Rect) {
							if !a.supportMoves() {
								return
							}
							// A ring that leaves it and fades, as a beat.
							k := wave(p, 1.8)
							g := 6 * k * scale
							p.Stroke(ui.Rect{X: r.X - g, Y: r.Y - g, W: r.W + 2*g, H: r.H + 2*g}, accent.Alpha(0.7*(1-k)), size*0.4+g, 1.5)
							p.AnimationFrameRate(30)
						})
					}
					if sat {
						// Their face, upright however the seat turns.
						in := size * 0.08
						if bmp := a.supportAvatar(s); bmp != nil {
							face := ui.Box(c).Absolute().Top(in).Left(in).Size(size-2*in, size-2*in)
							face.Children(func() { artImage(c, bmp, size, artIn(face, bmp)) })
						}
					}
					if !v.swept.IsZero() {
						supportSweep(c, i, v.swept)
					}
				})
			}
		})
		if v.open > 1 {
			a.supportHalls(c, v)
		}
		if !v.bare {
			ui.Row(c.Key("ticket")).Absolute().Bottom(12).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
				a.supportTicket(c, v, shown)
			})
		}
	})
	return shown
}

// supportHalls is the switch between the halls, over the corner of the one
// shown: how full each is said of the one chosen.
func (a *app) supportHalls(c *ui.Context, v hallView) {
	soft := ui.Hex("#d3cce6")
	ui.Row(c.Key("halls")).Absolute().Left(16).Top(14).Right(64).Wrap().Gap(4).Children(func() {
		ui.Row(c).Wrap().Padding(3).Radius(20).Background(ui.RGBA(20, 15, 40, 0.55)).Label("选择厅").Children(func() {
			for h := 1; h <= v.open; h++ {
				on := h == v.hall
				say := fmt.Sprintf("%d / %d", len(inHall(v.seated, h)), supportBlock)
				if h < v.open {
					say = "已满座"
				}
				b := ui.ButtonBase(c.Key(h)).Height(32).PaddingX(14).Gap(6).Radius(999).AlignItems(ui.Center).FocusRing(false).
					Label(hallName(h) + "，" + say).Selected(on)
				bg, weight := ui.Transparent, 400
				if on {
					bg, weight = white.Alpha(0.2), 600
				} else if b.Hovered() {
					bg = white.Alpha(0.08)
				}
				b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(white).Children(func() {
					ui.Text(c, hallName(h)).FontSize(13).FontWeight(weight)
					if on || v.open <= 2 {
						ui.Text(c, say).FontSize(12).TextColor(soft)
					}
				})
				if b.Clicked() && !on {
					a.support.seat = 0
					v.pick(h)
				}
			}
		})
	})
}

// supportTicket is the ticket of seat no: its number, whose it is and
// where it stands.
func (a *app) supportTicket(c *ui.Context, v hallView, no int) {
	ink, soft := ui.Hex("#2a2147"), ui.Hex("#665a78")
	row, seat := seatPlace(no)
	title, at := "空座", fmt.Sprintf("第 %d 排 %d 座", row, seat)
	dot := ui.Hex("#a59db5")
	if no == v.next {
		title, at, dot = "下一个座位", at+"，留给你", ui.Hex("#f0525b")
	}
	for _, s := range v.seated {
		if s.No == no {
			title, dot = s.Name, supportTint(s.Name)
		}
	}
	ui.Row(c).Shrink(0).Width(268).Height(hallTicketH).Radius(14).AlignItems(ui.Center).Background(ui.Hex("#fff8f4")).TextColor(ink).
		Shadow(0, 8, 22, -4, ui.RGBA(10, 6, 24, 0.5)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			for y := r.Y + 9; y < r.Y+r.H-9; y += 7 {
				p.Fill(ui.Rect{X: r.X + 88, Y: y, W: 2, H: 4}, ui.Hex("#cdbfd2"), 1)
			}
		}).Children(func() {
		ui.Row(c).Width(88).Shrink(0).Justify(ui.Center).Children(func() {
			supportNum(c, seatNo(no), 32)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Padding(0, 14).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(9, 9).Radius(999).Shrink(0).Background(dot)
				ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
			})
			ui.Text(c, at).FontSize(12).TextColor(soft).SingleLine()
		})
	})
}

// supportSweep is the light that passes once over a hall just full, from
// its first seat's corner to its last, on seat i of it.
func supportSweep(c *ui.Context, i int, from time.Time) {
	row, col := float32(i/supportRowSeats), float32(i%supportRowSeats)
	u := (col/float32(supportRowSeats-1) + row/float32(supportBlock/supportRowSeats-1)) / 2
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Draw(func(p *ui.Painter, r ui.Rect) {
		t := float32(p.Now().Sub(from).Seconds()) / supportSweepTime
		if t < 0 || t > 1 {
			return
		}
		band := t*1.5 - 0.25
		if k := 1 - abs32(u-band)/0.2; k > 0 {
			p.Fill(r, white.Alpha(0.6*k), r.W/2)
		}
		p.AnimationFrameRate(60)
	})
}

// supportSweepTime is how long the light takes over the hall, in seconds.
const supportSweepTime = 0.7
