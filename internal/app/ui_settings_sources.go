package app

import (
	"hash/fnv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// 插件's picture is a rack the plugins are plugged into as cartridges: all
// the way in while on, half while only for matching, out while off. The one
// chosen is set under it.

const (
	rackH     = 262
	rackFront = 84
	rackEdge  = 26
	rackGap   = 14
)

// cartridge is a plugin's in the rack: its color and the letter on it.
func cartridge(id, name string) (ui.Color, string) {
	if id == music.NetEase {
		return ui.Hex("#c8434d"), "云"
	}
	tints := []string{"#3f8f62", "#5a6fc4", "#a5743f", "#8a5aa8", "#3a8a94", "#b0578a"}
	h := fnv.New32a()
	h.Write([]byte(id))
	letter := "?"
	for _, r := range name {
		letter = string(unicode.ToUpper(r))
		break
	}
	return ui.Hex(tints[h.Sum32()%uint32(len(tints))]), letter
}

// pluginName is what the settings call it.
func pluginName(info music.Info) string {
	if info.Name == "" {
		return info.ID
	}
	return info.Name
}

// stateLook is a plugin's state in the rack: its words, its light, and how
// far up out of it the cartridge stands.
func stateLook(p installedPlugin, dark bool) (words string, led ui.Color, up float32) {
	switch state := sourceStateOf(p.Info.ID); {
	case state == stateOff:
		return "停用", ui.Hex(pick2(dark, "#6c6879", "#a9a3ba")), 58
	case state == stateMatching:
		return "只用于匹配", ui.Hex("#e8b04b"), 32
	case !p.Active:
		return "未启用", dangerColor, 32
	}
	return "启用", ui.Hex("#58c777"), 6
}

// pluginRack is the rack, as many tiers as the plugins take, with a place
// for one more where a tier has it: with none, a row under them adds one. chosen is the plugin set under it.
func (a *app) pluginRack(k *settingsKit, list []installedPlugin, chosen string) (full bool) {
	c, ink, dark := k.c, k.ink, a.pal.dark
	box := ui.Column(c.Key("rack"))
	across := 5
	if w := box.LayoutBounds().W; w > 0 {
		across = max(3, min(5, int((w-2*rackEdge+rackGap)/100)))
	}
	full = len(list) > 0 && len(list)%across == 0
	box.Children(func() {
		for from := 0; from < max(1, len(list)); from += across {
			tier := list[from:min(len(list), from+across)]
			// A shelf over another shows less of its front.
			frontH := float32(rackFront)
			if from+across < len(list) {
				frontH = 50
			}
			high := rackH - rackFront + frontH
			ui.Box(c.Key(from)).Height(high).Clip().Draw(func(p *ui.Painter, r ui.Rect) {
				back := pick2(dark, stops(180, "#2d2b36", 0.0, "#211f28", 1.0), stops(180, "#e3dfec", 0.0, "#d3cedf", 1.0))
				if from == 0 {
					clipTop(p, r, mainRadius, func() { p.FillGradient(r, back, 0) })
					return
				}
				p.FillGradient(r, back, 0)
			}).Children(func() {
				ui.Row(c.Key("slots")).Absolute().Left(rackEdge).Right(rackEdge).Top(0).Bottom(0).Gap(rackGap).AlignItems(ui.Start).Children(func() {
					for i := range across {
						slot := ui.Box(c.Key(i)).Grow(1).Basis(0).MinWidth(0).Height(high)
						slot.Children(func() {
							switch {
							case i < len(tier):
								a.cartridgeButton(k, tier[i], tier[i].Info.ID == chosen)
							case i == len(tier):
								a.addCartridge(k)
							}
						})
					}
				})
				front := ui.Row(c.Key("front")).Absolute().Left(0).Right(0).Bottom(0).Height(frontH).Padding(0, rackEdge).Gap(rackGap).AlignItems(ui.Start).PassThrough()
				front.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(ui.Rect{X: r.X, Y: r.Y - 24, W: r.W, H: r.H + 24}, 0, func() {
						p.Shadow(ui.Rect{X: r.X - 20, Y: r.Y, W: r.W + 40, H: r.H}, 0, 0, -6, 18, 0, ui.RGBA(0, 0, 0, pick2(dark, float32(0.34), 0.16)))
					})
					p.FillGradient(r, pick2(dark, stops(180, "#45424f", 0.0, "#34313d", 1.0), stops(180, "#fdfcff", 0.0, "#ebe8f2", 1.0)), 0)
				})
				front.Children(func() {
					for i := range across {
						col := ui.Column(c.Key(i)).Grow(1).Basis(0).MinWidth(0).Gap(13).AlignItems(ui.Center)
						col.Children(func() {
							ui.Box(c.Key("slot")).AlignSelf(ui.Stretch).Height(7).Radius(0, 0, 6, 6).Background(ui.Hex(pick2(dark, "#17151c", "#a9a3ba")).Alpha(pick2(i < len(tier), float32(1), 0.35)))
							if i >= len(tier) {
								return
							}
							words, led, _ := stateLook(tier[i], dark)
							ui.Row(c.Key("state")).Gap(7).AlignItems(ui.Center).MinWidth(0).Children(func() {
								light := ui.Box(c.Key("led")).Size(9, 9).Shrink(0)
								led = light.AnimateColor("led", led, motionHover)
								light.Draw(func(p *ui.Painter, r ui.Rect) {
									p.Shadow(r, 4.5, 0, 0, 8, 0, led.Alpha(0.8))
									p.Fill(r, led, 4.5)
								})
								ui.Text(c, words).FontSize(12.5).TextColor(ink.text).SingleLine().Shrink(1).MinWidth(0)
							})
						})
					}
				})
			})
		}
	})
	return full
}

// cartridgeButton is a plugin's cartridge, which chooses it.
func (a *app) cartridgeButton(k *settingsKit, p installedPlugin, on bool) {
	c, dark, id := k.c, a.pal.dark, p.Info.ID
	name := pluginName(p.Info)
	tint, letter := cartridge(id, name)
	words, _, up := stateLook(p, dark)
	if sourceStateOf(id) == stateOff {
		grey := ui.Hex(pick2(dark, "#55525f", "#8f8a9c"))
		tint = tint.Mix(grey, 0.7)
	}
	b := ui.ButtonBase(c.Key(id)).Label(name+"，"+words).FocusRing(false).Selected(on).Cursor(ui.CursorPointer).
		Absolute().Left(0).Right(0).Top(62).Height(158).Padding(12, 6, 0, 6).Justify(ui.Center).AlignItems(ui.Start)
	b.TextColor(white).Background(ui.Transparent)
	if b.Hovered() && !on {
		up += 4
	}
	y := b.AnimateTo("y", -up, ui.Snappy)
	fill := b.AnimateColor("fill", tint, motionHover)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	b.Translate(0, y)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		body := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H + 40}
		p.Shadow(body, 14, 0, 8, 18, 0, ui.RGBA(0, 0, 0, 0.25))
		p.Fill(body, fill, 14)
		if ring > 0.01 {
			p.Stroke(body, ui.Hex(pick2(dark, "#ffffff", "#1d1d1f")).Alpha(ring), 14, 2)
		}
	})
	b.Children(func() {
		ui.Column(c).Shrink(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(44, 44).Radius(14).Center().Shrink(0).Background(white.Alpha(0.22)).Children(func() {
				ui.Text(c, letter).FontSize(20).FontWeight(700)
			})
			ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().MaxWidth(100)
		})
	})
	if p.Update != nil {
		b.Tooltip("有新版本 " + p.Update.Version)
	}
	if b.Clicked() {
		a.choosePlugin(id)
	}
}

// addCartridge is the empty place, which adds a plugin.
func (a *app) addCartridge(k *settingsKit) {
	c, dark := k.c, a.pal.dark
	b := ui.ButtonBase(c.Key("add-plugin")).Label("添加插件…").FocusRing(false).Cursor(ui.CursorPointer).
		Absolute().Left(0).Right(0).Top(62).Height(104).Radius(14).Center().TextColor(k.ink.text)
	b.Background(b.AnimateColor("bg", pick2(b.Hovered(), k.ink.hover, k.ink.hover.Alpha(0)), motionHover))
	line := ui.Hex(pick2(dark, "#6c6879", "#8f88a2"))
	b.Draw(func(p *ui.Painter, r ui.Rect) { p.StrokeDashed(r, line, 14, 2) })
	b.Children(func() {
		ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPlus).Size(20, 20)
			ui.Text(c, "添加插件…").FontSize(13).FontWeight(500).SingleLine()
		})
	})
	if b.Clicked() {
		a.growFrom("plugin-add", b, 14)
		a.pluginUI.adding, a.pluginUI.asked = true, false
	}
}

// 账号's picture is the listener's own record: their picture its sleeve,
// the record out of it while they are signed in.
func (a *app) accountSleeve(k *settingsKit) {
	c := k.c
	in := a.profile != nil
	box := ui.Box(c.Key("account")).Height(262).TextColor(white)
	size := float32(200)
	if w := box.LayoutBounds().W; w > 0 && w < 500 {
		size = 132
	}
	out := box.AnimateTo("out", b2f(in), ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond}})
	top := (262 - size) / 2
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() { p.FillGradient(r, stops(130, "#3a1b25", 0.0, "#7a2f3b", 0.6, "#b3584f", 1.0), 0) })
		disc := ui.Rect{X: r.X + 30 + size*(0.13+0.39*out), Y: r.Y + top + 4, W: size - 8, H: size - 8}
		p.Shadow(disc, disc.W/2, 0, 12, 28, 0, ui.RGBA(0, 0, 0, 0.4*out))
		drawRecord(p, disc, nil, 0)
	})
	box.Children(func() {
		sleeve := ui.Box(c.Key("sleeve")).Absolute().Left(30).Top(top).Size(size, size).Radius(14).Center().Background(ui.Hex("#55303a")).Shadow(8, 10, 26, 0, ui.RGBA(0, 0, 0, 0.35))
		sleeve.Children(func() {
			if in && a.profile.ImageURL != "" {
				bmp := bitmap(a.art.get(sizedImage(a.profile.ImageURL, 400), false))
				artImage(c, bmp, 14, artIn(sleeve, bmp))
				return
			}
			ui.Icon(c, iconUser).Size(size*0.32, size*0.32).TextColor(ui.Hex("#d9b3b6"))
		})
		soft := ui.Hex("#f1d5d3")
		ui.Column(c.Key("words")).Absolute().Left(30 + size*1.63).Right(22).Top(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Start).Children(func() {
			if !in {
				ui.Text(c, "还没有登录").FontSize(26).FontWeight(700)
				ui.Text(c, "登录后，每日推荐和歌单会按你的口味生成").FontSize(13.5).LineHeight(1.55).TextColor(soft).Margin(6, 0, 18, 0)
				if heroButton(c.Key("login"), "扫码登录", white, ui.Hex("#5a2029")).Clicked() {
					a.settingsView.open = false
					a.openLogin()
				}
				return
			}
			name := a.profile.Name
			text := float32(34)
			if w, _ := c.MeasureText(0, ui.Span{Text: name, Size: text, Weight: 700}); w > 190 {
				text = 24
			}
			ui.Text(c, name).FontSize(text).FontWeight(700).LineHeight(1.24).MaxLines(2).Label("昵称 " + name)
			for i, m := range a.vip {
				ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Center).Wrap().Margin(6, 0, 0, 0).Children(func() {
					memberTag(c, m, false)
					if m.Expires > 0 {
						ui.Text(c, time.UnixMilli(m.Expires).Format("2006.01.02")+" 到期").FontSize(13).TextColor(soft).SingleLine()
					}
				})
			}
			ui.Text(c, accountSourceName()+"账号").FontSize(13).TextColor(soft).Margin(6, 0, 18, 0)
			if b := heroButton(c.Key("logout"), "退出登录", white.Alpha(0.18), white); b.Clicked() {
				a.growFrom("sign-out", b, 18)
				a.askSignOut()
			}
		})
	})
}

func (a *app) settingsAccountPage(k *settingsKit) {
	k.lead("", func() {
		words := "账号 登录 扫码登录 头像 昵称 退出登录 " + accountSourceName()
		if a.profile != nil {
			words += " " + a.profile.Name
		}
		k.block(words, func() { a.accountSleeve(k) })
		a.scrobbleRow(k)
	})
	var others []*plugin.Plugin
	for _, item := range a.pluginList() {
		if p := a.plugins.installed[item.Info.ID]; hasPluginAccount(p) {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return
	}
	k.group("其他音源的账号", func() {
		for _, p := range others {
			a.pluginAccountRowAs(k, p, pluginName(p.Info()))
		}
	})
}

// choosePlugin has the settings show plugin id under the rack.
func (a *app) choosePlugin(id string) {
	a.pluginUI.detail = id
	if s := a.pluginUI.accounts[id]; s != nil {
		s.asked = false // asked again as it shows
	}
}

// chosenPlugin is the one shown under the rack: the first until another is
// chosen.
func (a *app) chosenPlugin(list []installedPlugin) (installedPlugin, bool) {
	for _, p := range list {
		if p.Info.ID == a.pluginUI.detail {
			return p, true
		}
	}
	if len(list) == 0 {
		return installedPlugin{}, false
	}
	return list[0], true
}

func (a *app) settingsPluginsPage(k *settingsKit) {
	m := &a.plugins
	list := a.pluginList()
	if k.probe || k.searching {
		k.group("", func() { // the page is named 插件 already
			for _, p := range list {
				a.pluginRow(k, p)
			}
			a.addPluginRow(k)
		})
		for _, item := range list { // what plugins keep on their own pages
			if p := m.installed[item.Info.ID]; p != nil && pluginActive(p) {
				a.pluginSettingGroup(k, p, pluginName(item.Info), ownPageSetting)
			}
		}
		return
	}
	cur, some := a.chosenPlugin(list)
	k.lead("", func() {
		full := a.pluginRack(k, list, cur.Info.ID)
		if !some {
			words := "还没有插件。音源和扩展都装在这里"
			if m.installed == nil && m.busy {
				words = "正在加载…"
			}
			ui.Text(k.c, words).FontSize(14).TextColor(k.ink.muted).Margin(16)
			return
		}
		ui.Column(k.c.Key("plugin").Key(cur.Info.ID)).Children(func() { a.pluginDetails(k, cur) })
		if full {
			a.addPluginRow(k)
		}
	})
	if p := m.installed[cur.Info.ID]; p != nil && pluginActive(p) { // one that doesn't run takes no settings
		a.pluginSettingGroup(k, p, pluginName(cur.Info)+"的设置", ownPageSetting)
	}
}

// addPluginRow adds a plugin.
func (a *app) addPluginRow(k *settingsKit) {
	k.addRow("add-plugin", "添加插件…", func() { a.pluginUI.adding, a.pluginUI.asked = true, false })
}

// pluginDetails is the plugin chosen: how it runs, its account, version and
// where it came from.
func (a *app) pluginDetails(k *settingsKit, item installedPlugin) {
	c, ink, id := k.c, k.ink, item.Info.ID
	p := a.plugins.installed[id]
	what, warn := pluginSummary(item), false
	if sourceStateOf(id) != stateOff && !item.Active && sourceStateOf(id) != stateMatching {
		what, warn = "已安装，未启用", true
		if id == music.NetEase && !item.Info.Official {
			what = "已安装，未启用：网易云只能由官方插件提供"
		}
	}
	ui.Row(c.Key("head")).Padding(13, 16).Gap(14).AlignItems(ui.Center).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barMiddle) }).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, pluginName(item.Info)).FontSize(16).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if item.Info.Official {
					ui.Text(c, "官方").FontSize(12).Padding(1, 8).Radius(8).Background(ink.press).Shrink(0)
				}
			})
			ui.Text(c, what).FontSize(12.5).LineHeight(1.4).TextColor(pick2(warn, warnColor, ink.muted))
		})
		a.sourceStatePick(k, p, "source-state-"+id)
	})
	repo := p.Repository()
	local := repo == "" || strings.Contains(repo, ":")
	if local {
		repo = "本地安装"
	}
	do := func(run func() error) {
		if err := run(); err != nil {
			a.say("plugin", pluginError(err))
		}
	}
	a.pluginAccountRow(k, p)
	k.stateRow("版本 "+item.Info.Version, "", func() {
		rel, checked := a.plugins.updates[id]
		switch {
		case rel != nil:
			if k.button(id+"-update", "更新到 "+rel.Version, nil, false, false).Clicked() {
				do(func() error { return a.preparePluginUpdate(id) })
			}
		case !local:
			if checked {
				ui.Text(c, "已是最新版本").FontSize(13).TextColor(ink.muted).Margin(0, 6, 0, 0)
			}
			if k.button(id+"-check", pick2(checked, "重新检查", "检查更新"), nil, false, false).Clicked() {
				do(func() error { return a.checkPluginUpdate(id) })
			}
		}
	})
	k.stateRow("来源", "", func() {
		ui.Text(c, repo).FontSize(14).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0)
	})
	if len(p.Permissions().Process) > 0 {
		k.row("程序权限", "", func() {
			if k.button(id+"-grant", pick2(p.Granted(), "不再允许运行程序", "允许运行程序"), nil, false, false).Clicked() {
				do(func() error { return a.grantPlugin(id, !p.Granted()) })
			}
		})
	}
	k.row("卸载插件", "", func() {
		if b := k.button(id+"-remove", "卸载…", nil, false, true); b.Clicked() {
			a.pluginUI.removing, a.pluginUI.clearLogin, a.pluginUI.removeTarget = true, false, p
		}
	})
}
