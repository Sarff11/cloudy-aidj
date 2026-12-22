package app

import (
	"cmp"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The memberships of who is signed in, as their source tells them, and the
// marks that show them and the qualities that need one, each in the color
// the source gives it.

// The black and gold of NetEase's vinyl memberships.
const (
	vinylBlack = "#2b2622"
	vinylGold  = "#ecca90"
)

// planTag is a small mark of a membership: by a quality that needs it, or by
// the listener's name. It is filled with color, or grey where that is none.
func planTag(text, color string, size float32) ui.Element {
	bg, ok := hexColor(color)
	if !ok {
		bg = neutralColor
	}
	return ui.Text(text).Style(s.FontSize(size), s.FontWeight(800), s.LetterSpacing(0.2), s.LineHeight(1.25), s.TextColor(planInk(bg)), s.Background(bg), s.Padding(0, size/2), s.Radius(4), s.MaxWidth(size*11), s.NoShrink(true), s.SingleLine(true))
}

// planInk is the color words read best in on bg: white, or bg all but black.
// On the vinyl's black they are its gold.
func planInk(bg s.Color) s.Color {
	if black, _ := hexColor(vinylBlack); bg == black {
		return s.Hex("#f0d3a0")
	}
	dark := bg.Mix(s.RGB(0, 0, 0), 0.85)
	if contrast(white, bg) >= contrast(dark, bg) {
		return white
	}
	return dark
}

// contrast is the WCAG contrast ratio of a and b, as their sRGB shows
// them.
func contrast(a, b s.Color) float64 {
	rel := func(c s.Color) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	la, lb := rel(a)+0.05, rel(b)+0.05
	return math.Max(la, lb) / math.Min(la, lb)
}

// neteaseNeeds is the membership a level of NetEase's needs, for a plugin of
// it that names none: none for the lossy ones.
func neteaseNeeds(level string) *music.Needs {
	switch level {
	case "lossless", "hires":
		return &music.Needs{Label: "VIP", Name: "黑胶 VIP", Color: vinylBlack, Plans: []string{"vip", "svip"}}
	case "jymaster":
		return &music.Needs{Label: "SVIP", Name: "黑胶 SVIP", Color: vinylGold, Plans: []string{"svip"}}
	}
	return nil
}

// namedPlans gives NetEase's memberships the ID and color a plugin from
// before there were any leaves out, by their names.
func namedPlans(plans []music.MemberPlan) []music.MemberPlan {
	plans = slices.Clone(plans)
	for i := range plans {
		p := &plans[i]
		id, color := "other", vinylBlack
		switch p.Name {
		case "黑胶SVIP":
			id, color = "svip", vinylGold
		case "黑胶VIP":
			id = "vip"
		}
		p.ID, p.Color = cmp.Or(p.ID, id), cmp.Or(p.Color, color)
	}
	return plans
}

// needsTag marks what needs a membership, if it does.
func needsTag(n *music.Needs) {
	if n != nil {
		planTag(n.Label, n.Color, 9.5)
	}
}

// needsName is a membership in full.
func needsName(n *music.Needs) string { return cmp.Or(n.Name, n.Label) }

// memberTag marks a membership by the listener's name: its name and level,
// in full, or short where room is short ("SVIP 7").
func memberTag(m music.MemberPlan, short bool) ui.Element {
	name, size := m.Name, float32(9.5)
	if short {
		name, size = strings.TrimPrefix(name, "黑胶"), 8.5
	}
	if m.Level > 0 {
		name += fmt.Sprintf(pick2(short, " %d", " · Lv.%d"), m.Level)
	}
	return planTag(name, m.Color, size)
}

// loadMemberships asks the account's source what memberships the listener
// signed in holds, for the account row and the settings: kept for that
// sign-in only.
func (a *app) loadMemberships(prof *music.Account) {
	a.vip = nil
	a.vipKnown = false
	m := accountExtensions().Membership
	if prof == nil || m == nil {
		return
	}
	gen, netease := a.accountGen, accountSource() == music.NetEase
	go func() {
		ctx, cancel := sourceContext()
		defer cancel()
		ms, err := m.Memberships(ctx)
		if err != nil {
			log.Printf("vip info: %v", err)
			return
		}
		if netease {
			ms = namedPlans(ms)
		}
		a.post(func() {
			if gen == a.accountGen {
				a.vip = ms
				a.vipKnown = true
				a.redraw()
			}
		})
	}()
}

// levelLocked reports why q, a level of source's, is of no use to who
// listens, or "": it needs a membership they don't hold. Signed in, it waits
// for the source to say what they hold, and one without an ID may be any.
// Nothing is known of a source other than the main one, whose account
// a.profile is, nor of one that tells no memberships.
func (a *app) levelLocked(source string, q music.Quality) string {
	if neteaseLevels(source) {
		source = music.NetEase
	}
	n := q.Needs
	if n == nil || len(n.Plans) == 0 || source != accountSource() || accountExtensions().Membership == nil {
		return ""
	}
	if a.profile == nil {
		return "登录并开通" + needsName(n) + "后才能使用"
	}
	if !a.vipKnown || slices.ContainsFunc(a.vip, func(m music.MemberPlan) bool { return m.ID == "" || slices.Contains(n.Plans, m.ID) }) {
		return ""
	}
	return "开通" + needsName(n) + "后才能使用"
}
