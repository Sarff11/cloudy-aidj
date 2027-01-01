package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// The settings' 插件 page (ui_settings_sources.go) has the plugins installed
// in a rack, the settings of the one chosen under it. Whatever adds a plugin, this page or a cloudy:// link, ends in one dialog over the app
// that says what it is and asks before it goes in.

var iconPuzzle = strokeIcon(`<path d="M9 4.5a2 2 0 0 1 4 0V6h3.5a1.5 1.5 0 0 1 1.5 1.5V11h-1.5a2 2 0 0 0 0 4H18v3.5a1.5 1.5 0 0 1-1.5 1.5H13v-1.5a2 2 0 0 0-4 0V20H5.5A1.5 1.5 0 0 1 4 18.5V15h1.5a2 2 0 0 0 0-4H4V7.5A1.5 1.5 0 0 1 5.5 6H9z"/>`)

// pluginView is what the plugin dialogs show between frames.
type pluginView struct {
	removing, clearLogin bool
	removeTarget         *plugin.Plugin
	detail               string            // the plugin chosen on the plugins' page
	drafts               map[string]string // plugin settings being typed
	refused              map[string]bool   // those of drafts the plugin would not take
	adding               bool              // the dialog that adds a plugin is open
	repo                 string            // what is typed into it
	asked                bool              // it asked for something that hasn't answered yet
	confirm              bool              // the dialog that asks before installing is open
	// shown is the proposal the install dialog shows, kept while it fades
	// out after it was answered.
	shown *plugin.Pending
	said  error // the last error told, so it is told once
	// offer is the dialog that offers 1.x's listener the NetEase plugin,
	// which did not install by itself; oneClick, that the plugin fetched is
	// to install without asking again, as one click asked for it.
	offer, oneClick bool
	accounts        map[string]*pluginAccount // by plugin, who is signed in
	login           pluginLogin
	acting          map[string]bool // the actions under way, by their rows' keys
}

// pluginServiceNames say what each of the host's services lets a plugin do.
var pluginServiceNames = map[string]string{
	"secrets":     "在系统钥匙串里保存登录信息",
	"files":       "读取你选给它的文件",
	"playerState": "读取正在播放的歌和进度",
	"emit":        "向 Cloudy 发送通知",
	"audioClip":   "使用听歌识曲录下的片段",
}

// pluginRow opens the settings of one installed plugin.
func (a *app) pluginRow(k *settingsKit, p installedPlugin) {
	id := p.Info.ID
	name := p.Info.Name
	if name == "" {
		name = id
	}
	r := settingRow{label: name, desc: pluginSummary(p)}
	if p.Info.Official {
		r.badge = "官方"
	}
	switch {
	case sourceStateOf(id) != stateOn: // its switch says so
	case !p.Active:
		r.desc, r.warn = "已安装，未启用", true
		if id == music.NetEase && !p.Info.Official {
			r.desc = "已安装，未启用：网易云只能由官方插件提供"
		}
	}
	r.opens = &rowOpens{key: "plugin-" + id, name: just(name), open: just(false), toggle: func() { a.showPlugin(id) }}
	k.rowOf(r, func() {
		if p.Update != nil {
			ui.Text("有新版本 "+p.Update.Version).Style(s.FontSize(13), s.TextColor(k.ink.muted))
		}
		// How it runs is switched here, the most changed of what it has;
		// its page opens from the rest of the row.
		if plug := a.plugins.installed[id]; plug != nil {
			a.sourceStatePick(k, plug, "source-state-list-"+id)
		}
	})
}

// pluginsKey is what the settings show of the plugins: what is made of them
// is made anew as it changes.
func (a *app) pluginsKey() string { return fmt.Sprint(a.plugins.busy, a.pluginsHere()) }

// pluginsHere is pluginsKey but for their being busy, which what is typed
// into is not made anew for: half a word typed was taken for all of it.
func (a *app) pluginsHere() string {
	m := &a.plugins
	var b strings.Builder
	fmt.Fprint(&b, m.installed == nil)
	for _, it := range a.pluginList() {
		id := it.Info.ID
		fmt.Fprintf(&b, ";%p %s %s %t %v %t", m.installed[id], it.Info.Name, it.Info.Version, it.Active, sourceStateOf(id), m.updates[id] != nil)
	}
	return b.String()
}

// showPlugin opens the plugins' page with plugin id chosen.
func (a *app) showPlugin(id string) {
	a.settingsView.tab = settingsPlugins
	a.settingsView.query = ""
	a.settingsView.scroll[settingsPlugins].ScrollTo(0, 0)
	a.choosePlugin(id)
}

// sourceStatePick is the switch itself, on the plugin's page and in the
// list of plugins.
func (a *app) sourceStatePick(k *settingsKit, p *plugin.Plugin, key string) {
	id := p.Info().ID
	states := []sourceState{stateOn, stateMatching, stateOff}
	labels := []string{"启用", "只用于匹配", "停用"}
	if !canMatch(p) {
		states, labels = []sourceState{stateOn, stateOff}, []string{"启用", "停用"}
	}
	k.pickIndex(key, "音源", func() int { return max(0, slices.Index(states, sourceStateOf(id))) }, func(i int) {
		if err := a.setSourceState(id, states[i]); err != nil {
			a.say("plugin", pluginError(err))
		}
	}, labels...)
}

// settingsPages are the pages of Cloudy's settings a plugin's setting may
// name to show on. The account's is not one: it is NetEase's own.
var settingsPages = map[string]settingsCategory{
	"playback": settingsPlayback, "nowPlaying": settingsNowPlaying, "lyrics": settingsLyrics,
	"appearance": settingsAppearance, "home": settingsHome, "storage": settingsStorage, "shortcuts": settingsShortcuts, "system": settingsSystem,
}

func ownPageSetting(st plugin.Setting) bool {
	_, elsewhere := settingsPages[st.Page]
	return !elsewhere
}

// pluginSettingsOn are those plugins put on one of Cloudy's pages, below
// Cloudy's own, each plugin's under its name.
func (a *app) pluginSettingsOn(k *settingsKit, page settingsCategory) {
	settingsBy(k, a.pluginsHere, func(k *settingsKit) {
		for _, item := range a.pluginList() {
			p := a.plugins.installed[item.Info.ID]
			if p == nil || !pluginActive(p) {
				continue
			}
			a.pluginSettingGroup(k, p, item.Info.Name, func(st plugin.Setting) bool {
				on, ok := settingsPages[st.Page]
				return ok && on == page
			})
		}
	})
}

// pluginSettingGroup shows those of p's settings keep picks, as a group
// called title. Each value goes back through the plugin, which may refuse it.
func (a *app) pluginSettingGroup(k *settingsKit, p *plugin.Plugin, title string, keep func(plugin.Setting) bool) {
	var settings []plugin.Setting
	for _, st := range p.Manifest().Settings {
		if keep(st) {
			settings = append(settings, st)
		}
	}
	if len(settings) == 0 {
		return
	}
	id := p.Info().ID
	set := func(key, value string) {
		if err := a.setPluginSetting(id, key, value); err != nil {
			a.say("plugin", pluginError(err))
		}
	}
	k.group(title, func() {
		for _, st := range settings {
			value := func() string { return a.pluginSetting(id, st.Key) }
			key := pluginSettingKey(id, st.Key)
			k.row(st.Label, st.Help, func() {
				if st.Link != "" {
					k.button(key+"-link", "去获取", nil, false, false).OnClick(func() { openURL(st.Link) })
				}
				switch st.Type {
				case "boolean":
					on := func() bool { return value() == "true" }
					k.toggle(key, st.Label, on, false, func() { set(st.Key, strconv.FormatBool(!on())) })
				case "select":
					labels := make([]string, len(st.Options))
					for i, o := range st.Options {
						labels[i] = o.Label
					}
					chosen := func() string {
						v := value()
						for _, o := range st.Options {
							if o.Value == v {
								return o.Label
							}
						}
						return "未设置"
					}
					k.choose(key, st.Label, chosen, labels, func(i int) { set(st.Key, st.Options[i].Value) })
				case "action":
					a.pluginAction(k, key, p, st)
				case "file":
					a.pluginFileSetting(k, key, p, st, value, set)
				default: // text, password, and types this Cloudy doesn't know
					a.pluginTextSetting(k, key, st, value, set)
				}
			})
		}
	})
}

// pluginSettingKey names a plugin's setting among the drafts and controls.
func pluginSettingKey(id, key string) string { return "plugin-setting-" + id + "-" + key }

// typedSetting reports whether st is typed in: text, a password, and types
// this Cloudy doesn't know.
func typedSetting(st plugin.Setting) bool {
	return !slices.Contains([]string{"boolean", "select", "action", "file"}, st.Type)
}

// refuse keeps text a plugin would not take in its field, unless something
// else is typed there by now.
func (v *pluginView) refuse(key, text string) {
	if _, typing := v.drafts[key]; typing {
		return
	}
	if v.drafts == nil {
		v.drafts = map[string]string{}
	}
	if v.refused == nil {
		v.refused = map[string]bool{}
	}
	v.drafts[key], v.refused[key] = text, true
}

// pluginAction is a button of the plugin's own, which says what came of it.
func (a *app) pluginAction(k *settingsKit, key string, p *plugin.Plugin, st plugin.Setting) {
	label := st.Button
	if label == "" {
		label = "执行"
	}
	busy := func() bool { return a.pluginUI.acting[key] }
	said := func() string {
		if busy() {
			return "正在处理…"
		}
		return label
	}
	k.button(key, said, nil, func() bool { return busy() || !p.Can("action") }, false).OnClick(func() {
		if a.pluginUI.acting == nil {
			a.pluginUI.acting = map[string]bool{}
		}
		a.pluginUI.acting[key] = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), pluginActionTime)
			defer cancel()
			said, err := p.Act(ctx, st.Key)
			a.post(func() {
				delete(a.pluginUI.acting, key)
				if err != nil {
					a.say("plugin", pluginError(err))
				} else if said != "" {
					a.say("plugin", clampText(said, 200))
				}
			})
		}()
	})
}

// pluginActionTime is how long an action may take, as a speed test does.
const pluginActionTime = 2 * time.Minute

// pluginFileSetting hands the plugin a file the listener picks, and shows the
// name of the last.
func (a *app) pluginFileSetting(k *settingsKit, key string, p *plugin.Plugin, st plugin.Setting, value func() string, set func(key, value string)) {
	pick := func() {
		path, err := chooseSettingFile(a.win, st)
		if err == nil && path != "" {
			err = a.setPluginFile(p.Info().ID, st.Key, path)
		}
		if err != nil {
			a.say("plugin", pluginError(err))
		}
	}
	when(func() bool { return value() == "" }, func() {
		k.button(key, "选择文件", nil, func() bool { return !p.Can("setSetting") }, false).OnClick(pick)
	}, func() {
		k.menu(key, st.Label, value, []string{"选择其他文件", "移除"}, func(i int) {
			if i == 0 {
				pick()
				return
			}
			set(st.Key, "")
		})
	})
}

// chooseSettingFile asks for the file of a setting; tests replace it.
var chooseSettingFile = func(parent *mygo.Window, st plugin.Setting) (string, error) {
	o := mygo.OpenDialogOptions{Parent: parent, Title: st.Label}
	var exts []string
	for _, e := range st.Accept {
		if e = strings.TrimPrefix(e, "."); e != "" {
			exts = append(exts, e)
		}
	}
	if len(exts) > 0 {
		o.Filters = []mygo.FileFilter{{Name: st.Label, Extensions: exts}}
	}
	paths, err := mygo.Dialog.Open(o)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// pluginTextSetting is typed into a draft and written on Enter or on
// leaving the field, so the plugin isn't asked about every keystroke.
func (a *app) pluginTextSetting(k *settingsKit, key string, st plugin.Setting, value func() string, set func(key, value string)) {
	v := &a.pluginUI
	shown := func() string {
		if draft, typing := v.drafts[key]; typing {
			return draft
		}
		return value()
	}
	text, focused := ui.NewSignal(shown()), false
	follow(shown, func(is, _ string) { text.Set(is) })
	draft := func(is string) {
		if v.drafts == nil {
			v.drafts = map[string]string{}
		}
		v.drafts[key] = is
		delete(v.refused, key)
	}
	ui.Watch(text.Get, func(is, was string) {
		if focused && is != was {
			draft(is)
		}
	})
	write := func() {
		is, typing := v.drafts[key]
		if !typing {
			return
		}
		delete(v.drafts, key)
		if is != value() {
			set(st.Key, is)
		}
		a.redraw()
	}
	// What was typed into a field since gone, as by leaving the page, is
	// written as the setting shows again; not what was refused already.
	if v.refused[key] {
		delete(v.drafts, key)
		delete(v.refused, key)
		text.Set(value())
	} else if _, typing := v.drafts[key]; typing {
		ui.OnFrame(func(ui.Frame) bool {
			write()
			return false
		})
	}
	ui.Row().Key(key).Style(s.Width(220), s.Height(32), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Background(k.ink.press)).Children(func() {
		in := ui.TextInputBase(text).OnSubmit(write)
		if st.Type == "password" {
			in.Password(true)
		}
		in.Key("in").Label(st.Label).OnFocus(func(on bool) {
			focused = on
			if on {
				draft(text.Peek())
				return
			}
			write()
		}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(k.ink.text))
	})
}

// pluginSummary is what a plugin's row says as the pointer rests on its
// name: what it reaches and where it came from.
func pluginSummary(p installedPlugin) string {
	var parts []string
	if hosts := pluginHosts(p.Manifest); len(hosts) > 0 {
		parts = append(parts, "联网："+shortList(hosts, 3))
	}
	if progs := p.Permissions.Process; len(progs) > 0 {
		parts = append(parts, "运行程序："+shortList(progs, 2))
	}
	if len(parts) == 0 {
		return "不联网，也不运行程序"
	}
	return strings.Join(parts, "；")
}

// pluginHosts are the hosts m reaches, those of a setting by its name.
func pluginHosts(m plugin.Manifest) []string {
	hosts := slices.Clone(m.Permissions.Network)
	for i, h := range hosts {
		key, ok := plugin.SettingOf(h)
		if !ok {
			continue
		}
		for _, st := range m.Settings {
			if st.Key == key && st.Label != "" {
				key = st.Label
			}
		}
		hosts[i] = "你在“" + key + "”里填写的地址"
	}
	return hosts
}

// shortList names the first n of items, and how many more there are.
func shortList(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, "、")
	}
	return fmt.Sprintf("%s 等 %d 个", strings.Join(items[:n], "、"), len(items))
}

// pluginError is err as the listener reads it.
func pluginError(err error) string {
	switch {
	case errors.Is(err, plugin.ErrNoRepo):
		return "GitHub 上没有这个公开仓库"
	case errors.Is(err, plugin.ErrLimited):
		return "GitHub 暂时限制了当前网络的访问，请过一小时再试，或换个网络"
	case errors.Is(err, fs.ErrNotExist):
		// A repository with no release has its source, not a plugin built
		// to install.
		return "没有找到可安装的插件：仓库需要发布一个带 plugin.json 和 index.js 的版本"
	case errors.Is(err, errPluginBusy):
		return "插件正在处理上一件事，请稍后再试"
	case errors.Is(err, plugin.ErrFileTooBig):
		return "文件太大，最多 4 MB"
	case errors.Is(err, plugin.ErrFileNotText):
		return "这不是文本文件，插件读不了"
	}
	msg := err.Error()
	if msg == "" {
		return "插件操作失败"
	}
	return "插件操作失败：" + msg
}

// pluginDialogs are the plugins' dialogs over the app: adding one and the
// question before installing it, and the word on what went wrong.
func (a *app) pluginDialogs() {
	v, m := &a.pluginUI, &a.plugins
	type state struct {
		failed         string
		pending        *plugin.Pending
		busy, oneClick bool
		confirm        bool
	}
	follow(func() state {
		st := state{pending: m.pending, busy: m.busy, oneClick: v.oneClick, confirm: v.confirm}
		if m.err != nil {
			st.failed = m.err.Error()
		}
		return st
	}, func(is, was state) {
		// The backdrop or Esc dismissed it.
		if was.confirm && !is.confirm && m.pending != nil && m.pending == v.shown {
			a.answerPlugin(v.shown, false)
		}
		a.settlePluginDialogs()
	})
	a.pluginRemoveDialog()
	a.pluginAddDialog()
	a.pluginInstallDialog()
	a.netEaseOfferDialog()
}

// settlePluginDialogs has the dialogs follow where the plugins stand.
func (a *app) settlePluginDialogs() {
	v, m := &a.pluginUI, &a.plugins
	if m.err != nil && m.err != v.said && !m.busy {
		v.said = m.err
		switch {
		case v.adding:
		case a.showsPlugins():
			a.say("plugin", pluginError(m.err))
		default:
			log.Printf("plugin: %v", m.err)
			if v.oneClick {
				a.say("plugin", netEaseFailed)
			}
		}
	}
	if v.oneClick && !m.busy && (m.pending != nil || m.err != nil) {
		v.oneClick = false
		if p := m.pending; p != nil && p.Official && p.Manifest.ID == music.NetEase {
			a.answerPlugin(p, true)
		}
	}
	if m.pending != nil && v.shown != m.pending {
		v.shown, v.confirm, v.adding = m.pending, true, false
		a.redraw()
	}
	if v.confirm && m.pending != v.shown {
		v.confirm = false // answered, or taken away
		a.redraw()
	}
}

// pluginAddDialog asks where the plugin is: a GitHub repository, or a zip
// or folder on this machine.
func (a *app) pluginAddDialog() {
	v, m := &a.pluginUI, &a.plugins
	a.dialog("plugin-add", 0.25, &v.adding, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(440), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(ink, "添加插件", "", func() { v.adding = false })
			busy := func() bool { return m.busy && v.asked }
			ui.Column().Style(s.Padding(0, 28, 0, 28), s.Gap(6)).Children(func() {
				fieldPill(ink).Children(func() {
					ui.TextInputBase(a.typed(func() *string { return &v.repo })).Placeholder("owner/name 或 GitHub 链接").OnSubmit(a.addPluginRepo).
						Key("repo").Label("GitHub 仓库").Style(s.Grow(1), s.MinWidth(0), s.FontSize(14)).AutoFocus().Disabled(now(busy))
				})
				when(func() bool { return v.asked && !m.busy && m.err != nil }, func() {
					ui.Text(now(func() string {
						if m.err == nil {
							return ""
						}
						return pluginError(m.err)
					})).Style(s.FontSize(12), s.TextColor(dangerColor), s.LineHeight(1.4), s.Padding(0, 17))
				})
			})
			dialogFooter(func() {
				settingButton(ink, "选择 zip", nil, busy, false).Key("zip").OnClick(func() { a.addPluginFrom(false) })
				settingButton(ink, "选择文件夹", nil, busy, false).Key("folder").OnClick(func() { a.addPluginFrom(true) })
				ui.Box().Style(s.Grow(1))
				primaryButton(now(func() string {
					if busy() {
						return "正在获取…"
					}
					return "获取"
				}), nil).Key("fetch").Disabled(now(func() bool { return busy() || strings.TrimSpace(v.repo) == "" })).OnClick(a.addPluginRepo)
			})
		})
	})
}

func (a *app) addPluginRepo() {
	v := &a.pluginUI
	if strings.TrimSpace(v.repo) == "" {
		return
	}
	if err := a.preparePluginRepo(strings.TrimSpace(v.repo)); err != nil {
		a.plugins.err, v.asked = err, true
		return
	}
	v.asked = true
}

// choosePluginPath asks for a plugin's zip, or its folder; tests replace it.
var choosePluginPath = func(parent *mygo.Window, folder bool) (string, error) {
	o := mygo.OpenDialogOptions{Parent: parent, Title: "选择插件", ButtonLabel: "安装", Directory: folder}
	if !folder {
		o.Filters = []mygo.FileFilter{{Name: "插件", Extensions: []string{"zip"}}}
	}
	paths, err := mygo.Dialog.Open(o)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (a *app) addPluginFrom(folder bool) {
	path, err := choosePluginPath(a.win, folder)
	if err != nil || path == "" {
		return
	}
	v := &a.pluginUI
	if err := a.preparePluginPath(filepath.Clean(path)); err != nil {
		a.plugins.err = err
	}
	v.asked = true
}

// pluginInstallDialog says what the plugin downloaded is, where from, what
// it may reach, and installs it only when asked to.
func (a *app) pluginInstallDialog() {
	v, m := &a.pluginUI, &a.plugins
	a.dialog("plugin-install", 0.35, &v.confirm, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(460), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			by(func() *plugin.Pending { return v.shown }, func(p *plugin.Pending) {
				if p == nil {
					return
				}
				name := p.Manifest.Name
				if name == "" {
					name = p.Manifest.ID
				}
				title := "安装插件"
				if m.installed[p.Manifest.ID] != nil {
					title = "更新插件"
				}
				dialogHeader(ink, title, name+" "+pluginVersion(p), func() { a.answerPlugin(p, false) })
				ui.Column().Style(s.Padding(0, 28, 0, 28), s.Gap(8)).Children(func() {
					for _, f := range pluginFacts(p) {
						ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
							ui.Text(f[0]).Style(s.FontSize(13), s.TextColor(ink.muted), s.Width(64), s.NoShrink(true))
							ui.Text(f[1]).Style(s.FontSize(13), s.LineHeight(1.45), s.Grow(1), s.Shrink(1), s.MinWidth(0))
						})
					}
					if !p.Official {
						ui.Row().Style(s.Gap(6), s.Align(s.Start), s.Margin(6, 0, 0, 0)).Children(func() {
							ui.Icon(iconWarn).Style(square(13), s.NoShrink(true), s.AlignSelf(s.Start), s.TextColor(warnColor), s.Margin(2, 0, 0, 0))
							ui.Text("它没有 Cloudy 的官方签名。只安装你信任的来源。").Style(s.FontSize(12.5), s.TextColor(warnColor), s.LineHeight(1.4), s.Shrink(1), s.MinWidth(0))
						})
					}
				})
				dialogFooter(func() {
					settingButton(ink, "取消", nil, false, false).Key("cancel").OnClick(func() { a.answerPlugin(p, false) })
					label := "安装"
					if title == "更新插件" {
						label = "更新"
					}
					primaryButton(label, nil).Key("install").Disabled(now(func() bool { return m.busy })).OnClick(func() { a.answerPlugin(p, true) })
				})
			})
		})
	})
}

func (a *app) answerPlugin(p *plugin.Pending, accept bool) {
	a.pluginUI.confirm = false
	if err := a.confirmPlugin(p, accept); err != nil {
		a.say("plugin", pluginError(err))
	}
}

func pluginVersion(p *plugin.Pending) string {
	v := p.Manifest.Version
	if v == "" {
		v = p.Version
	}
	if v == "" {
		return ""
	}
	return "v" + strings.TrimPrefix(v, "v")
}

// pluginFacts are the install dialog's lines: what each says, and its
// value.
func pluginFacts(p *plugin.Pending) [][2]string {
	from := p.Path
	if p.Repo != "" {
		from = "github.com/" + p.Repo
	}
	sig := "官方签名"
	if !p.Official {
		sig = "未签名"
	}
	facts := [][2]string{{"来源", from}, {"大小", sizeText(p.Size)}, {"签名", sig}}
	net := "不联网"
	if hosts := pluginHosts(p.Manifest); len(hosts) > 0 {
		net = strings.Join(hosts, "、")
	}
	facts = append(facts, [2]string{"联网", net})
	if progs := p.Manifest.Permissions.Process; len(progs) > 0 {
		facts = append(facts, [2]string{"运行程序", strings.Join(progs, "、") + "（要你另外允许）"})
	}
	var can []string
	for _, s := range p.Manifest.Cloudy.Services {
		if n := pluginServiceNames[s]; n != "" {
			can = append(can, n)
		}
	}
	if len(can) > 0 {
		facts = append(facts, [2]string{"还可以", strings.Join(can, "；")})
	}
	return facts
}

func (a *app) pluginRemoveDialog() {
	v := &a.pluginUI
	a.dialog("plugin-remove", 0.25, &v.removing, func(panel ui.Element) {
		p := v.removeTarget
		ink := a.inkOn(false)
		panel.Style(s.Width(440), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(ink, "卸载"+p.Info().Name, "默认保留登录和插件数据，重新安装后照常使用。勾选后，登录和这个插件存在本机的数据一起删掉。", func() { v.removing = false })
			clear := ui.NewSignal(v.clearLogin)
			ui.Watch(clear.Get, func(is, _ bool) { v.clearLogin = is; a.redraw() })
			ui.CheckboxBase(clear).Key("clear-login").Label("同时清除登录").Style(s.PaddingX(28), s.Height(48), s.Gap(10), s.Align(s.Center)).Children(func() {
				a.batchCheck(clear.Get)
				ui.Text("同时清除登录").Style(s.FontSize(14))
			})
			dialogFooter(func() {
				settingButton(ink, "取消", nil, false, false).Key("cancel").OnClick(func() { v.removing = false })
				dangerButton("卸载", nil).Key("remove").Disabled(now(func() bool { return a.plugins.busy })).OnClick(func() {
					v.removing = false
					id := p.Info().ID
					if a.plugins.installed[id] != p {
						a.say("plugin", "插件已变更，请重新选择")
						return
					}
					if err := a.removePlugin(id, v.clearLogin); err != nil {
						a.say("plugin", pluginError(err))
					}
				})
			})
		})
	})
}
