package app

import (
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The thanks wall: a hall of seats (ui_support_hall.go), one for each
// supporter in the order they came, and in the whole wall their names under
// it, each with its number.

// supportNumFamily is the family of the wall's numbers: Barlow Condensed
// SemiBold (SIL OFL 1.1, support/BarlowCondensed-OFL.txt), narrow figures
// as on a ticket.
const supportNumFamily = "Cloudy Numerals"

// supportNumerals registers the numbers' font, the first time the wall
// shows.
var supportNumerals = sync.OnceFunc(func() {
	b, err := supportFiles.ReadFile("support/BarlowCondensed-SemiBold.ttf")
	if err == nil {
		err = ui.RegisterFont(b, supportNumFamily)
	}
	if err != nil {
		log.Printf("support: numerals: %v", err)
	}
})

// supportNum is text in the numbers' font.
func supportNum(s string, size float32) ui.Element {
	supportNumerals()
	return ui.Text(s).Style(style.Font(supportNumFamily), style.FontSize(size), style.FontWeight(600), style.FontFeatures("tnum"))
}

// seatNo is a seat's number as the wall writes it: 007.
func seatNo(no int) string { return fmt.Sprintf("%03d", no) }

// hallRange is the numbers of hall h's seats: No.101 – 200.
func hallRange(h int) string {
	return fmt.Sprintf("No.%s – %s", seatNo(hallFirst(h)), seatNo(hallFirst(h)+supportBlock-1))
}

// supportSeatRows are names in rows of three, each with its round and its
// number: a click has its seat's ticket show, and the whole name where the
// row cuts it short.
func (a *app) supportSeatRows(ink paneInk, seated []supporter) {
	grid(just(3)).Style(style.GapX(8), style.GapY(8)).Children(func() {
		for _, s := range seated {
			a.supportSeatRow(ink, s, 54, 32, 14, 21)
		}
	})
}

func (a *app) supportSeatRow(ink paneInk, s supporter, height, round, font, num float32) {
	st := &a.support
	b := ui.ButtonBase().Style(style.Height(height), style.Padding(0, 14, 0, 10), style.Gap(10), style.Radius(14),
		style.Align(style.Center), style.MinWidth(0)).FocusRing(false).Label(fmt.Sprintf("No.%s %s", seatNo(s.No), s.Name))
	// Cut short? What the row leaves the name, as laid out, against what
	// the name takes.
	size := b.Size()
	cut := func() bool {
		bw := size.Get().Width
		if bw <= 0 {
			return false
		}
		supportNumerals()
		nw := ui.ShapeText(seatNo(s.No), style.Of(style.Font(supportNumFamily), style.FontSize(num), style.FontWeight(600)), 0).Width
		tw := ui.ShapeText(s.Name, style.Of(style.FontSize(font), style.FontWeight(500)), 0).Width
		return tw > bw-24-round-20-nw+0.5
	}
	b.Tooltip(now(func() string {
		if cut() {
			return "点一下看完整的名字"
		}
		return ""
	}))
	b.Style(style.Background(now(func() style.Color {
		if st.name == s.No {
			return ink.press
		}
		return ink.hover
	})), style.Hover(style.Background(ink.press)), turnColors,
		style.BorderColor(pal.accent), style.BorderWidth(now(func() float32 { return 2 * b2f(st.seat == s.No) })))
	b.Children(func() {
		a.supportRound(s, round, round*0.43)
		ui.Text(s.Name).Style(style.FontSize(font), style.FontWeight(500), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		supportNum(seatNo(s.No), num).Style(style.TextColor(ink.muted))
	})
	b.OnClick(func() {
		st.seat = s.No
		if cut() && st.name != s.No {
			st.name = s.No
		} else {
			st.name = 0
		}
	})
	open := ui.NewSignal(false)
	follow(func() bool { return st.name == s.No }, func(is, _ bool) { open.Set(is) })
	// Dismissed by a press outside, or Escape.
	ui.Watch(open.Get, func(is, was bool) {
		if was && !is && st.name == s.No {
			st.name = 0
			a.redraw()
		}
	})
	ui.PopoverBase(b, open, func(panel ui.Element) {
		pink := a.inkOn(false)
		panel.Style(style.MaxWidth(360), style.Padding(12, 16, 12, 16), style.TextColor(pink.text)).Label("完整的名字")
		a.pane(panel, 14, false)
		panel.Children(func() {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(s.Name).Style(style.FontSize(15), style.FontWeight(600), style.LineHeight(1.6))
				row, seat := seatPlace(s.No)
				ui.Row().Style(style.Gap(8), style.Align(style.Baseline)).Children(func() {
					supportNum("No."+seatNo(s.No), 15).Style(style.TextColor(pal.accent))
					ui.Text(fmt.Sprintf("第 %d 排 %d 座", row, seat)).Style(style.FontSize(12), style.TextColor(pink.muted))
				})
			})
		})
	}, ui.Placement{Offset: 6})
}

// wallHeadH is how tall the strip between the hall and the names is.
const wallHeadH = 84

// supportWallDialog is the whole wall, 进场看全部's: one hall, as wide as
// the pane, and the name of everyone in it under it. A seat clicked shows
// in the list, and a name clicked on the ticket.
func (a *app) supportWallDialog() {
	st := &a.support
	follow(func() bool { return st.all && (!a.settingsView.open || !st.page) }, func(gone, _ bool) {
		if gone {
			st.all = false
			a.redraw()
		}
	})
	follow(func() bool { return st.all }, func(all, _ bool) {
		if !all {
			st.hall = 0
		}
	})
	a.dialogOf("support-wall", 0.35, &st.all, func(panel ui.Element, d *dialogCome) {
		ink := a.inkOn(false)
		win := ui.Current().Size()
		// No wider than the window leaves: 940 across, it was cut off at
		// both sides in the smallest window, 880 wide (#98).
		width := func() float32 { return min(940, win.Get().Width-48) }
		panel.Style(style.Width(width), style.TextColor(ink.text)).Label("感谢墙")
		a.dialogPane(panel, 26, false)
		type shown struct {
			hall          int
			width, height float32
			wall          listID
		}
		panel.Children(func() {
			dialogBody(d, func() {
				by(func() shown {
					wall := a.supportWall()
					_, next := supportSeats(wall.seated())
					open := supportHall(next)
					hall := st.hall
					if hall < 1 || hall > open {
						hall = open
					}
					return shown{hall, width(), win.Get().Height, sliceID(wall.Supporters)}
				}, func(is shown) {
					hall, width := is.hall, is.width
					seated := a.supportWall().seated()
					_, next := supportSeats(seated)
					open := supportHall(next)
					those := inHall(seated, hall)
					// The hall leaves the names the larger half of the pane.
					room := is.height - 72
					scale := min(width/hallW, room*0.46/hallBareH)
					v := hallView{hall: hall, open: open, next: next, seated: seated, radii: [2]float32{26, 0}, enter: just(float32(1)), bare: true, pick: func(h int) {
						st.hall, st.name = h, 0
					}}
					ticket := a.supportHallView(v, width, scale)
					ui.Box().Style(style.Position(style.Absolute), style.Top(16), style.Right(16)).Children(func() {
						iconButton(iconX, 16, white, "关闭").Style(style.Background(style.RGBA(20, 15, 40, 0.55))).OnClick(func() { st.all = false })
					})
					ui.Row().Style(style.Height(wallHeadH), style.Padding(6, 30, 0, 30), style.Gap(16), style.Align(style.Center)).Children(func() {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
							ui.Text(hallName(hall)).Style(style.FontSize(22), style.FontWeight(700))
							said := fmt.Sprintf("已入座 %d 位，还剩 %d 个座位", len(those), supportBlock-len(those))
							if len(those) >= supportBlock {
								said = fmt.Sprintf("%d 位全部入座，座位从此不再变动", supportBlock)
							}
							ui.Text(said).Style(style.FontSize(13), style.TextColor(ink.muted), style.SingleLine(true))
						})
						by(ticket, func(no int) { a.supportTicket(v, no) })
					})
					// The same for every hall, so a switch doesn't move the dialog.
					height := max(room-wallHeadH-hallBareH*scale, 120)
					if open == 1 {
						height = min(height, float32((len(those)+2)/3)*62+32)
					}
					ui.ScrollView().Style(style.Height(max(height, 80)), style.Padding(8, 30, 26, 30)).ScrollbarInsets(style.Pad(0, 0, 20, 0)).Children(func() {
						if len(those) == 0 {
							ui.Text(supportNoOne(hall, next)).Style(style.FontSize(13), style.TextColor(ink.muted))
							return
						}
						a.supportSeatRows(ink, those)
					})
				})
			})
		})
	})
}

// supportNoOne says that a hall has no one in it yet.
func supportNoOne(hall, next int) string {
	if next == 1 {
		return "还没有人入座。第一个支持的朋友，会坐在 No.001。"
	}
	return fmt.Sprintf("%s刚开放，下一位支持的朋友会坐在 No.%s。", hallName(hall), seatNo(next))
}
