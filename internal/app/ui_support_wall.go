package app

import (
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo/legacy/ui"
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
func supportNum(c *ui.Context, s string, size float32) ui.Element {
	supportNumerals()
	return ui.Text(c, s).Font(supportNumFamily).FontSize(size).FontWeight(600).FontFeatures("tnum")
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
func (a *app) supportSeatRows(c *ui.Context, ink paneInk, seated []supporter) {
	ui.Grid(c).Columns(3).GapX(8).GapY(8).Children(func() {
		for _, s := range seated {
			a.supportSeatRow(c.Key(s.No), ink, s, 54, 32, 14, 21)
		}
	})
}

func (a *app) supportSeatRow(c *ui.Context, ink paneInk, s supporter, height, round, font, num float32) {
	st := &a.support
	b := ui.ButtonBase(c).Height(height).Padding(0, 14, 0, 10).Gap(10).Radius(14).
		AlignItems(ui.Center).MinWidth(0).FocusRing(false).Label(fmt.Sprintf("No.%s %s", seatNo(s.No), s.Name))
	// Cut short? What the row leaves the name, as laid out last frame,
	// against what the name takes.
	cut := false
	if bw := b.LayoutBounds().W; bw > 0 {
		nw, _ := c.MeasureText(0, ui.Span{Text: seatNo(s.No), Font: supportNumFamily, Size: num, Weight: 600})
		tw, _ := c.MeasureText(0, ui.Span{Text: s.Name, Size: font, Weight: 500})
		cut = tw > bw-24-round-20-nw+0.5
	}
	bg := ink.hover
	if cut {
		b.Tooltip("点一下看完整的名字")
	}
	if b.Hovered() || st.name == s.No {
		bg = ink.press
	}
	if st.seat == s.No {
		b.Border(2, a.pal.accent)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).Children(func() {
		a.supportRound(c, s, round, round*0.43)
		ui.Text(c, s.Name).FontSize(font).FontWeight(500).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		supportNum(c, seatNo(s.No), num).TextColor(ink.muted)
	})
	if b.Clicked() {
		st.seat = s.No
		if cut && st.name != s.No {
			st.name = s.No
		} else {
			st.name = 0
		}
	}
	open := st.name == s.No
	if !open {
		return
	}
	ui.PopoverBase(c.Key(fmt.Sprint("whole-", s.No)), b, &open, func(panel ui.Element) {
		pink := a.inkOn(false)
		panel.AttachTo(b, ui.AnchorBottomStart, ui.AnchorTopStart).Margin(6, 0, 0, 0).MaxWidth(360).
			Padding(12, 16, 12, 16).TextColor(pink.text).Label("完整的名字")
		a.pane(panel, 14, false)
		panel.Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, s.Name).FontSize(15).FontWeight(600).LineHeight(1.6)
				row, seat := seatPlace(s.No)
				ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
					supportNum(c, "No."+seatNo(s.No), 15).TextColor(a.pal.accent)
					ui.Text(c, fmt.Sprintf("第 %d 排 %d 座", row, seat)).FontSize(12).TextColor(pink.muted)
				})
			})
		})
	})
	if !open {
		st.name = 0
	}
}

// wallHeadH is how tall the strip between the hall and the names is.
const wallHeadH = 84

// supportWallDialog is the whole wall, 进场看全部's: one hall, as wide as
// the pane, and the name of everyone in it under it. A seat clicked shows
// in the list, and a name clicked on the ticket.
func (a *app) supportWallDialog(c *ui.Context) {
	st := &a.support
	if !a.settingsView.open || !st.page {
		st.all = false
	}
	if !st.all {
		st.hall = 0
	}
	a.dialog(c, "support-wall", 0.35, &st.all, func(panel ui.Element) {
		ink := a.inkOn(false)
		seated := a.supportWall().seated()
		_, next := supportSeats(seated)
		open := supportHall(next)
		hall := st.hall
		if hall < 1 || hall > open {
			hall = open
		}
		those := inHall(seated, hall)
		// No wider than the window leaves: 940 across, it was cut off at
		// both sides in the smallest window, 880 wide (#98).
		winW, winH := c.Size()
		width := min(940, winW-48)
		// The hall leaves the names the larger half of the pane.
		room := winH - 72
		scale := min(width/hallW, room*0.46/hallBareH)
		panel.Width(width).TextColor(ink.text).Label("感谢墙")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			a.scalingBody(c, func() {
				v := hallView{hall: hall, open: open, next: next, seated: seated, radii: [2]float32{26, 0}, enter: 1, bare: true, pick: func(h int) {
					st.hall, st.name = h, 0
				}}
				shown := a.supportHallView(c, v, width, scale)
				ui.Box(c).Absolute().Top(16).Right(16).Children(func() {
					if iconButton(c.Key("close"), iconX, 16, white, "关闭").Background(ui.RGBA(20, 15, 40, 0.55)).Clicked() {
						st.all = false
					}
				})
				ui.Row(c).Height(wallHeadH).Padding(6, 30, 0, 30).Gap(16).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, hallName(hall)).FontSize(22).FontWeight(700)
						said := fmt.Sprintf("已入座 %d 位，还剩 %d 个座位", len(those), supportBlock-len(those))
						if len(those) >= supportBlock {
							said = fmt.Sprintf("%d 位全部入座，座位从此不再变动", supportBlock)
						}
						ui.Text(c, said).FontSize(13).TextColor(ink.muted).SingleLine()
					})
					a.supportTicket(c, v, shown)
				})
				// The same for every hall, so a switch doesn't move the dialog.
				height := max(room-wallHeadH-hallBareH*scale, 120)
				if open == 1 {
					height = min(height, float32((len(those)+2)/3)*62+32)
				}
				ui.Scroll(c.Key(fmt.Sprint("names-", hall))).Height(max(height, 80)).Padding(8, 30, 26, 30).ScrollbarInsets(0, 0, 20, 0).Children(func() {
					if len(those) == 0 {
						ui.Text(c, supportNoOne(hall, next)).FontSize(13).TextColor(ink.muted)
						return
					}
					a.supportSeatRows(c, ink, those)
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
