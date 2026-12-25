package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
func cartridge(id, name string) (s.Color, string) {
	if id == music.NetEase {
		return s.Hex("#c8434d"), "云"
	}
	tints := []string{"#3f8f62", "#5a6fc4", "#a5743f", "#8a5aa8", "#3a8a94", "#b0578a"}
	h := fnv.New32a()
	h.Write([]byte(id))
	letter := "?"
	for _, r := range name {
		letter = string(unicode.ToUpper(r))
		break
	}
	return s.Hex(tints[h.Sum32()%uint32(len(tints))]), letter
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
func stateLook(p installedPlugin, dark bool) (words string, led s.Color, up float32) {
	switch state := sourceStateOf(p.Info.ID); {
	case state == stateOff:
		return "停用", s.Hex(pick2(dark, "#6c6879", "#a9a3ba")), 58
	case state == stateMatching:
		return "只用于匹配", s.Hex("#e8b04b"), 32
	case !p.Active:
		return "未启用", dangerColor, 32
	}
	return "启用", s.Hex("#58c777"), 6
}

// pluginRack is the rack, as many tiers as the plugins take, with a place
// for one more where a tier has it: with none, a row under them adds one.
// chosen is the plugin set under it; full says whether it has no such place.
func (a *app) pluginRack(k *settingsKit, list []installedPlugin, chosen func() string) (full func() bool) {
	ink := k.ink
	box := ui.Column().Key("rack")
	across := func() int {
		if w := box.Size().Get().Width; w > 0 {
			return max(3, min(5, int((w-2*rackEdge+rackGap)/100)))
		}
		return 5
	}
	box.Children(func() {
		by(across, func(across int) {
			for from := 0; from < max(1, len(list)); from += across {
				tier := list[from:min(len(list), from+across)]
				// A shelf over another shows less of its front.
				frontH := float32(rackFront)
				if from+across < len(list) {
					frontH = 50
				}
				high := rackH - rackFront + frontH
				ui.Box().Key(from).Style(s.Height(high), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
					back := pick2(a.pal.dark, stops(180, "#2d2b36", 0.0, "#211f28", 1.0), stops(180, "#e3dfec", 0.0, "#d3cedf", 1.0))
					if from == 0 {
						clipTop(p, r, mainRadius, func() { p.FillGradient(r, back, 0) })
						return
					}
					p.FillGradient(r, back, 0)
				}).Children(func() {
					ui.Row().Key("slots").Style(s.Position(s.Absolute), s.Left(rackEdge), s.Right(rackEdge), s.Top(0), s.Bottom(0), s.Gap(rackGap), s.Align(s.Start)).Children(func() {
						for i := range across {
							ui.Box().Key(i).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(high)).Children(func() {
								switch {
								case i < len(tier):
									id := tier[i].Info.ID
									a.cartridgeButton(k, tier[i], func() bool { return chosen() == id })
								case i == len(tier):
									a.addCartridge(k)
								}
							})
						}
					})
					front := ui.Row().Key("front").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(frontH), s.Padding(0, rackEdge), s.Gap(rackGap), s.Align(s.Start)).PassThrough(true)
					front.Draw(func(p *ui.Painter, r ui.Rect) {
						dark := a.pal.dark
						p.Clip(ui.Rect{X: r.X, Y: r.Y - 24, W: r.W, H: r.H + 24}, 0, func() {
							p.Shadow(ui.Rect{X: r.X - 20, Y: r.Y, W: r.W + 40, H: r.H}, 0, 0, -6, 18, 0, s.RGBA(0, 0, 0, pick2(dark, float32(0.34), 0.16)))
						})
						p.FillGradient(r, pick2(dark, stops(180, "#45424f", 0.0, "#34313d", 1.0), stops(180, "#fdfcff", 0.0, "#ebe8f2", 1.0)), 0)
					})
					front.Children(func() {
						for i := range across {
							ui.Column().Key(i).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(13), s.Align(s.Center)).Children(func() {
								alpha := pick2(i < len(tier), float32(1), 0.35)
								ui.Box().Key("slot").Style(s.AlignSelf(s.Stretch), s.Height(7), s.Radius(0, 0, 6, 6),
									s.Background(s.LightDark(s.Hex("#a9a3ba").Alpha(alpha), s.Hex("#17151c").Alpha(alpha))))
								if i >= len(tier) {
									return
								}
								a.rackState(ink, tier[i].Info.ID)
							})
						}
					})
				})
			}
		})
	})
	return func() bool { return len(list) > 0 && len(list)%across() == 0 }
}

// rackPlugin is the plugin id as it stands now.
func (a *app) rackPlugin(id string) installedPlugin {
	for _, p := range a.pluginList() {
		if p.Info.ID == id {
			return p
		}
	}
	return installedPlugin{Info: music.Info{ID: id}}
}

// rackState is the light and words under a cartridge's slot.
func (a *app) rackState(ink paneInk, id string) {
	ui.Row().Key("state").Style(s.Gap(7), s.Align(s.Center), s.MinWidth(0)).Children(func() {
		light := ui.Box().Key("led").Style(square(9), s.NoShrink(true))
		led := inkTo(func() s.Color {
			_, led, _ := stateLook(a.rackPlugin(id), a.pal.dark)
			return led
		}, motionHover)
		light.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Shadow(r, 4.5, 0, 0, 8, 0, led.Get().Alpha(0.8))
			p.Fill(r, led.Get(), 4.5)
		})
		redrawn(light, func() { led.Get() })
		ui.Text(now(func() string {
			words, _, _ := stateLook(a.rackPlugin(id), a.pal.dark)
			return words
		})).Style(s.FontSize(12.5), s.TextColor(ink.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	})
}

// cartridgeButton is a plugin's cartridge, which chooses it.
func (a *app) cartridgeButton(k *settingsKit, p installedPlugin, on func() bool) {
	id := p.Info.ID
	name := pluginName(p.Info)
	_, letter := cartridge(id, name)
	b := ui.ButtonBase().Key(id).Label(now(func() string {
		words, _, _ := stateLook(a.rackPlugin(id), a.pal.dark)
		return name + "，" + words
	})).FocusRing(false).AccessSelected(on)
	b.Style(s.Cursor(s.CursorPointer), s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(62), s.Height(158), s.Padding(12, 6, 0, 6),
		s.Justify(s.Center), s.Align(s.Start), s.TextColor(white), s.Background(s.Transparent))
	hot := hovering(b)
	y := eased(func() float32 {
		_, _, up := stateLook(a.rackPlugin(id), a.pal.dark)
		if hot.Get() && !on() {
			up += 4
		}
		return -up
	}, ui.Snappy)
	fill := inkTo(func() s.Color {
		tint, _ := cartridge(id, name)
		if sourceStateOf(id) == stateOff {
			tint = tint.Mix(s.Hex(pick2(a.pal.dark, "#55525f", "#8f8a9c")), 0.7)
		}
		return tint
	}, motionHover)
	ring := easedOn(on, motionHover)
	b.Style(ui.LivePose(func() s.Transform { return s.Transform{Y: y.Get()} }))
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		body := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H + 40}
		p.Shadow(body, 14, 0, 8, 18, 0, s.RGBA(0, 0, 0, 0.25))
		p.Fill(body, fill.Get(), 14)
		if ring := ring.Get(); ring > 0.01 {
			p.Border(body, s.Hex(pick2(a.pal.dark, "#ffffff", "#1d1d1f")).Alpha(ring), 2, 14)
		}
	})
	redrawn(b, func() {
		fill.Get()
		ring.Get()
	})
	b.OnClick(func() { a.choosePlugin(id) })
	b.Children(func() {
		ui.Column().Style(s.Shrink(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Box().Style(square(44), s.Radius(14), centered, s.NoShrink(true), s.Background(white.Alpha(0.22))).Children(func() {
				ui.Text(letter).Style(s.FontSize(20), s.FontWeight(700))
			})
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.MaxWidth(100))
		})
	})
	if p.Update != nil {
		b.Tooltip("有新版本 " + p.Update.Version)
	}
}

// addCartridge is the empty place, which adds a plugin.
func (a *app) addCartridge(k *settingsKit) {
	b := ui.ButtonBase().Key("add-plugin").Label("添加插件…").FocusRing(false)
	b.Style(s.Cursor(s.CursorPointer), s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(62), s.Height(104), s.Radius(14), centered, s.TextColor(k.ink.text))
	hot := hovering(b)
	bg := inkTo(func() s.Color { return pick2(hot.Get(), k.ink.hover, k.ink.hover.Alpha(0)) }, motionHover)
	b.Style(s.Background(bg.Get))
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		p.StrokeDashed(r, s.Hex(pick2(a.pal.dark, "#6c6879", "#8f88a2")), 14, 2)
	})
	b.Children(func() {
		ui.Column().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(iconPlus).Style(square(20))
			ui.Text("添加插件…").Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true))
		})
	})
	b.OnClick(func() {
		a.growFrom("plugin-add", b, 14)
		a.pluginUI.adding, a.pluginUI.asked = true, false
	})
}

// 账号's picture is the listener's own record: their picture its sleeve,
// the record out of it while they are signed in.
func (a *app) accountSleeve(k *settingsKit) {
	box := ui.Box().Key("account").Style(s.Height(262), s.TextColor(white))
	size := func() float32 {
		if w := box.Size().Get().Width; w > 0 && w < 500 {
			return 132
		}
		return 200
	}
	out := easedOn(func() bool { return a.profile != nil }, ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond}})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		size, out := size(), out.Get()
		top := (262 - size) / 2
		clipTop(p, r, mainRadius, func() { p.FillGradient(r, stops(130, "#3a1b25", 0.0, "#7a2f3b", 0.6, "#b3584f", 1.0), 0) })
		disc := ui.Rect{X: r.X + 30 + size*(0.13+0.39*out), Y: r.Y + top + 4, W: size - 8, H: size - 8}
		p.Shadow(disc, disc.W/2, 0, 12, 28, 0, s.RGBA(0, 0, 0, 0.4*out))
		drawRecord(p, disc, nil, 0)
	})
	redrawn(box, func() {
		size()
		out.Get()
	})
	type shown struct {
		in          bool
		size        float32
		name, image string
		vip         string
	}
	box.Children(func() {
		by(func() shown {
			v := shown{in: a.profile != nil, size: size(), vip: fmt.Sprint(a.vip)}
			if v.in {
				v.name, v.image = a.profile.Name, a.profile.ImageURL
			}
			return v
		}, func(v shown) { a.sleeveFront(v.in, v.size, v.name, v.image) })
	})
}

// sleeveFront is the sleeve and the words beside it, the sleeve size wide.
func (a *app) sleeveFront(in bool, size float32, name, image string) {
	top := (262 - size) / 2
	sleeve := ui.Box().Key("sleeve").Style(s.Position(s.Absolute), s.Left(30), s.Top(top), square(size), s.Radius(14), centered,
		s.Background(s.Hex("#55303a")), s.Shadow(s.BoxShadow{X: 8, Y: 10, Blur: 26, Color: s.RGBA(0, 0, 0, 0.35)}))
	sleeve.Children(func() {
		if in && image != "" {
			pic := a.picture(coverOf{url: just(sizedImage(image, 400)), px: just(400)})
			artImage(pic.Get, 14, nArtIn(func() bool { return pic.Get() != nil }))
			return
		}
		ui.Icon(iconUser).Style(square(size*0.32), s.TextColor(s.Hex("#d9b3b6")))
	})
	soft := s.Hex("#f1d5d3")
	ui.Column().Key("words").Style(s.Position(s.Absolute), s.Left(30+size*1.63), s.Right(22), s.Top(0), s.Bottom(0), s.Justify(s.Center), s.Align(s.Start)).Children(func() {
		if !in {
			ui.Text("还没有登录").Style(s.FontSize(26), s.FontWeight(700))
			ui.Text("登录后，每日推荐和歌单会按你的口味生成").Style(s.FontSize(13.5), s.LineHeight(1.55), s.TextColor(soft), s.Margin(6, 0, 18, 0))
			heroButton("扫码登录", white, s.Hex("#5a2029")).Key("login").OnClick(func() {
				a.settingsView.open = false
				a.openLogin()
			})
			return
		}
		text := float32(34)
		font := ui.Untrack(ui.Current().Theme).Font
		if ui.ShapeRichText([]ui.Span{{Text: name}}, s.Of(s.Font(font), s.FontSize(text), s.FontWeight(700)), 0).Width > 190 {
			text = 24
		}
		ui.Text(name).Style(s.FontSize(text), s.FontWeight(700), s.LineHeight(1.24), s.MaxLines(2)).Label("昵称 " + name)
		for i, m := range a.vip {
			ui.Row().Key(i).Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.Margin(6, 0, 0, 0)).Children(func() {
				memberTag(m, false)
				if m.Expires > 0 {
					ui.Text(time.UnixMilli(m.Expires).Format("2006.01.02")+" 到期").Style(s.FontSize(13), s.TextColor(soft), s.SingleLine(true))
				}
			})
		}
		ui.Text(accountSourceName()+"账号").Style(s.FontSize(13), s.TextColor(soft), s.Margin(6, 0, 18, 0))
		out := heroButton("退出登录", white.Alpha(0.18), white).Key("logout")
		out.OnClick(func() {
			a.growFrom("sign-out", out, 18)
			a.askSignOut()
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
	others := func() (others []*plugin.Plugin) {
		for _, item := range a.pluginList() {
			if p := a.plugins.installed[item.Info.ID]; hasPluginAccount(p) {
				others = append(others, p)
			}
		}
		return others
	}
	settingsBy(k, func() string { return fmt.Sprint(others()) + a.pluginsKey() }, func(k *settingsKit) {
		list := others()
		if len(list) == 0 {
			return
		}
		k.group("其他音源的账号", func() {
			for _, p := range list {
				a.pluginAccountRowAs(k, p, pluginName(p.Info()))
			}
		})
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
	if k.probe || k.searching {
		settingsBy(k, a.pluginsKey, func(k *settingsKit) {
			list := a.pluginList()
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
		})
		return
	}
	cur := func() installedPlugin {
		p, _ := a.chosenPlugin(a.pluginList())
		return p
	}
	// The rack is made anew only as plugins come and go: a state changed
	// moves its cartridge.
	shelf := func() string {
		var b strings.Builder
		for _, p := range a.pluginList() {
			fmt.Fprintf(&b, "%s %s %t;", p.Info.ID, p.Info.Name, p.Update != nil)
		}
		return b.String()
	}
	k.lead("", func() {
		settingsBy(k, shelf, func(k *settingsKit) {
			list := a.pluginList()
			full := a.pluginRack(k, list, func() string { return cur().Info.ID })
			if len(list) == 0 {
				ui.Text(now(func() string {
					if m.installed == nil && m.busy {
						return "正在加载…"
					}
					return "还没有插件。音源和扩展都装在这里"
				})).Style(s.FontSize(14), s.TextColor(k.ink.muted), s.Margin(16))
				return
			}
			settingsBy(k, func() string {
				id := cur().Info.ID
				return fmt.Sprintf("%s %p", id, m.installed[id])
			}, func(k *settingsKit) {
				c := cur()
				ui.Column().Key("plugin " + c.Info.ID).Children(func() { a.pluginDetails(k, c) })
			})
			settingsBy(k, full, func(k *settingsKit) {
				if full() {
					a.addPluginRow(k)
				}
			})
		})
	})
	settingsBy(k, func() string {
		id := cur().Info.ID
		p := m.installed[id]
		return fmt.Sprintf("%s %p %t", id, p, p != nil && pluginActive(p))
	}, func(k *settingsKit) {
		c := cur()
		if p := m.installed[c.Info.ID]; p != nil && pluginActive(p) { // one that doesn't run takes no settings
			a.pluginSettingGroup(k, p, pluginName(c.Info)+"的设置", ownPageSetting)
		}
	})
}

// addPluginRow adds a plugin.
func (a *app) addPluginRow(k *settingsKit) {
	k.addRow("add-plugin", "添加插件…", func() { a.pluginUI.adding, a.pluginUI.asked = true, false })
}

// pluginDetails is the plugin chosen: how it runs, its account, version and
// where it came from.
func (a *app) pluginDetails(k *settingsKit, item installedPlugin) {
	ink, id := k.ink, item.Info.ID
	p := a.plugins.installed[id]
	what := func() (string, bool) {
		item := a.rackPlugin(id)
		if sourceStateOf(id) != stateOff && !item.Active && sourceStateOf(id) != stateMatching {
			if id == music.NetEase && !item.Info.Official {
				return "已安装，未启用：网易云只能由官方插件提供", true
			}
			return "已安装，未启用", true
		}
		return pluginSummary(item), false
	}
	ui.Row().Key("head").Style(s.Padding(13, 16), s.Gap(14), s.Align(s.Center)).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barMiddle) }).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				ui.Text(pluginName(item.Info)).Style(s.FontSize(16), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				if item.Info.Official {
					ui.Text("官方").Style(s.FontSize(12), s.Padding(1, 8), s.Radius(8), s.Background(ink.press), s.NoShrink(true))
				}
			})
			ui.Text(now(func() string { words, _ := what(); return words })).Style(s.FontSize(12.5), s.LineHeight(1.4),
				s.TextColor(now(func() s.Color { _, warn := what(); return pick2(warn, warnColor, ink.muted) })))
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
		type update struct {
			version string
			checked bool
		}
		by(func() update {
			rel, checked := a.plugins.updates[id]
			if rel != nil {
				return update{rel.Version, checked}
			}
			return update{checked: checked}
		}, func(u update) {
			switch {
			case u.version != "":
				k.button(id+"-update", "更新到 "+u.version, nil, false, false).OnClick(func() {
					do(func() error { return a.preparePluginUpdate(id) })
				})
			case !local:
				if u.checked {
					ui.Text("已是最新版本").Style(s.FontSize(13), s.TextColor(ink.muted), s.Margin(0, 6, 0, 0))
				}
				k.button(id+"-check", pick2(u.checked, "重新检查", "检查更新"), nil, false, false).OnClick(func() {
					do(func() error { return a.checkPluginUpdate(id) })
				})
			}
		})
	})
	k.stateRow("来源", "", func() {
		ui.Text(repo).Style(s.FontSize(14), s.TextColor(ink.muted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Margin(0, 6, 0, 0))
	})
	if len(p.Permissions().Process) > 0 {
		k.row("程序权限", "", func() {
			k.button(id+"-grant", func() string { return pick2(p.Granted(), "不再允许运行程序", "允许运行程序") }, nil, false, false).OnClick(func() {
				do(func() error { return a.grantPlugin(id, !p.Granted()) })
			})
		})
	}
	k.row("卸载插件", "", func() {
		k.button(id+"-remove", "卸载…", nil, false, true).OnClick(func() {
			a.pluginUI.removing, a.pluginUI.clearLogin, a.pluginUI.removeTarget = true, false, p
		})
	})
}
