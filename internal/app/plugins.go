package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// All methods below are called on the UI thread. Only the worker touches disk.
type installedPlugin struct {
	Info                     music.Info
	Manifest                 plugin.Manifest
	Permissions              plugin.Permissions
	Granted, Active, Checked bool
	Update                   *plugin.Release
}

func (a *app) pluginList() []installedPlugin {
	var list []installedPlugin
	for id, p := range a.plugins.installed {
		rel, checked := a.plugins.updates[id]
		list = append(list, installedPlugin{p.Info(), p.Manifest(), p.Permissions(), p.Granted(), pluginActive(p), checked, rel})
	}
	slices.SortFunc(list, func(a, b installedPlugin) int { return strings.Compare(a.Info.ID, b.Info.ID) })
	return list
}

var errPluginBusy = errors.New("插件管理正在忙或尚未就绪")
var errReservedSource = errors.New("只有认领网易云的官方插件可以使用 netease 标识")

// Return a closure for changes to the app, including recovery after a failed swap.
func (a *app) pluginJob(work func() (func(), error)) error {
	m := &a.plugins
	if m.busy || m.installed == nil {
		return errPluginBusy
	}
	m.busy, m.err = true, nil
	a.pluginUI.said = nil // the same error again is told again
	go func() {
		finish, err := work()
		a.post(func() {
			m.busy, m.err = false, err
			if finish != nil {
				finish()
				a.refreshPluginPlayer()
			}
			a.consumePluginLink()
			a.writePluginSetting()
			a.tryOfficialUpdate()
		})
	}()
	return nil
}

func (a *app) pluginLink(link string) {
	if isolatedProfile {
		return
	}
	repo, err := plugin.ParseInstallLink(link)
	if err != nil {
		return
	}
	m := &a.plugins
	if m.pending != nil || m.link != "" || (m.busy && m.installed != nil) {
		return
	}
	m.link = repo
	a.consumePluginLink()
}

func (a *app) consumePluginLink() {
	m := &a.plugins
	if m.link == "" || m.busy || m.installed == nil || m.pending != nil {
		return
	}
	repo := m.link
	m.link = ""
	if !a.showsPlugins() {
		return
	}
	if err := a.preparePluginRepo(repo); err != nil {
		m.err = err
	}
}

func (a *app) preparePluginRepo(input string) error {
	repo, err := plugin.ParseRepo(input)
	if err != nil {
		return err
	}
	return a.preparePlugin("", func(dir string) (*plugin.Pending, error) { return plugin.Fetch(repo, dir) })
}

func (a *app) preparePluginPath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("请选择插件目录或 zip 文件")
	}
	return a.preparePlugin("", func(dir string) (*plugin.Pending, error) { return plugin.Open(path, dir) })
}

func (a *app) preparePluginUpdate(id string) error {
	rel := a.plugins.updates[id]
	if rel == nil {
		return errors.New("没有可用更新")
	}
	return a.preparePlugin(id, func(dir string) (*plugin.Pending, error) { return plugin.FetchRelease(rel, dir) })
}

func (a *app) preparePlugin(expected string, fetch func(string) (*plugin.Pending, error)) error {
	m := &a.plugins
	if m.pending != nil {
		return errPluginBusy
	}
	return a.pluginJob(func() (func(), error) {
		p, err := fetch(m.dir)
		if err != nil {
			return nil, err
		}
		id := p.Manifest.ID
		switch {
		case expected != "" && expected != id:
			err = errors.New("更新的插件标识与已装版本不一致")
		case id == music.NetEase && (!p.Official || p.Manifest.Cloudy.Claims != music.NetEase):
			err = errReservedSource
		case m.installed[id] != nil && filepath.Clean(m.installed[id].Dir()) != filepath.Join(m.dir, id):
			err = errors.New("已装插件的目录名与标识不一致")
		case m.installed[id] != nil && m.installed[id].Info().Official && !p.Official:
			err = errors.New("不能用未签名的版本替换官方插件")
		default:
			err = p.Check(m.dir)
		}
		if err != nil {
			p.Discard()
			return nil, err
		}
		return func() {
			m.pending = p
			if expected == music.NetEase && p.Official && p.Repo == netEaseRepo && officialOrigin(m.installed[id]) {
				m.autoUpdate = false
				if err := a.confirmPlugin(p, true); err != nil {
					m.err = err
				}
			}
		}, nil
	})
}

// Only the exact proposal the listener saw can be accepted.
func (a *app) confirmPlugin(p *plugin.Pending, accept bool) error {
	m := &a.plugins
	if m.busy || m.installed == nil || p == nil || m.pending != p {
		return errPluginBusy
	}
	m.pending = nil
	if !accept {
		go p.Discard()
		a.consumePluginLink()
		a.tryOfficialUpdate()
		return nil
	}
	id := p.Manifest.ID
	old := m.installed[id]
	return a.pluginJob(func() (func(), error) {
		if old != nil {
			old.StopAndWait()
		}
		err := p.Install(m.dir)
		if err != nil && old == nil {
			return nil, err
		}
		// Install rolls back on failure. Reload even then: old is already closed.
		return a.reloadPlugin(id, filepath.Join(m.dir, id), err)
	})
}

func (a *app) reloadPlugin(id, path string, prior error) (func(), error) {
	m := &a.plugins
	next, err := plugin.Load(path, m.data, m.host)
	return func() {
		delete(m.updates, id)
		if err == nil {
			m.installed[id] = next
			if id == music.NetEase {
				a.netEaseSeen()
			}
		} else {
			delete(m.installed, id)
		}
		a.publishSourceStates() // what finds lyrics, and the main source, are the new one's
		a.refreshPluginPages(id)
		if id == accountSource() && !m.mainSwitching {
			if _, missing := sources.Of(accountRef("")); missing != nil {
				a.signedIn(nil)
			} else if a.profile == nil {
				// Installed just now: sign in with the login it took
				// over, and load the home page from it.
				a.boot()
			} else {
				// What holds on to the plugin asks the new one.
				if a.dm.client != nil {
					a.dm.client = newPrivateMessageBackend()
				}
				a.togetherSignedIn(a.profile)
			}
		}
	}, errors.Join(prior, err)
}

func (a *app) removePlugin(id string, clearLogin bool) error {
	m := &a.plugins
	if m.pending != nil {
		return errPluginBusy
	}
	p := m.installed[id]
	if p == nil {
		return music.ErrNoSource
	}
	active := pluginActive(p)
	return a.pluginJob(func() (func(), error) {
		if err := p.Remove(mygo.Shell.TrashItem); err != nil {
			return a.reloadPlugin(id, p.Dir(), err)
		}
		var cleanup error
		if clearLogin {
			cleanup = p.ClearData()
		}
		return func() {
			if a.pluginUI.detail == id {
				a.pluginUI.detail = ""
			}
			delete(m.installed, id)
			delete(m.updates, id)
			if a.settingsView.tab == settingsPlugins && !a.showsPlugins() {
				a.settingsView.tab = settingsSystem // the page went with the last of them
			}
			a.keepSourceState(id, stateOn) // installed again, it is on
			a.publishSourceStates()
			a.refreshPluginPages(id)
			if active && id == accountSource() {
				a.signedIn(nil)
			}
		}, cleanup
	})
}

func (a *app) checkPluginUpdate(id string) error {
	m := &a.plugins
	p := m.installed[id]
	if p == nil {
		return music.ErrNoSource
	}
	return a.pluginJob(func() (func(), error) {
		rel, err := p.CheckUpdate()
		if err != nil {
			return nil, err
		}
		return func() { a.pluginChecked(id, p, rel) }, nil
	})
}

func (a *app) grantPlugin(id string, on bool) error {
	p := a.plugins.installed[id]
	if p == nil {
		return music.ErrNoSource
	}
	return a.pluginJob(func() (func(), error) { return nil, p.Grant(on) })
}

// pluginWrite is a setting of plugin id on its way to it: one that is a file
// has the file's name for its value.
type pluginWrite struct{ id, key, value, file string }

// pluginSetting is a setting as the listener has it, kept by now or waiting
// to be.
func (a *app) pluginSetting(id, key string) string {
	for _, w := range slices.Backward(a.plugins.writes) {
		if w.id == id && w.key == key {
			return w.value
		}
	}
	if p := a.plugins.installed[id]; p != nil {
		return p.Setting(key)
	}
	return ""
}

// setPluginSetting has the plugin take a setting once it is done with what
// it does: with one before, which it may ask a server about.
func (a *app) setPluginSetting(id, key, value string) error {
	return a.queuePluginWrite(pluginWrite{id: id, key: key, value: value})
}

// setPluginFile has the plugin take the file at path the same way.
func (a *app) setPluginFile(id, key, path string) error {
	return a.queuePluginWrite(pluginWrite{id: id, key: key, value: filepath.Base(path), file: path})
}

func (a *app) queuePluginWrite(w pluginWrite) error {
	p := a.plugins.installed[w.id]
	if p == nil || !pluginActive(p) {
		return music.ErrNoSource
	}
	m := &a.plugins
	same := func(o pluginWrite) bool { return o.id == w.id && o.key == w.key }
	at := slices.IndexFunc(m.writes, same)
	if at == 0 && m.writing {
		at = 1 + slices.IndexFunc(m.writes[1:], same)
	}
	if at > 0 || at == 0 && !m.writing {
		m.writes[at] = w
	} else {
		m.writes = append(m.writes, w)
	}
	a.writePluginSetting()
	return nil
}

// writePluginSetting gives a plugin the setting waiting longest, unless the
// plugins are busy: it is called again as they are done.
func (a *app) writePluginSetting() {
	m := &a.plugins
	for len(m.writes) > 0 && !m.busy {
		w := m.writes[0]
		p := m.installed[w.id]
		if p == nil || !pluginActive(p) {
			m.writes = m.writes[1:]
			continue
		}
		m.writing = true
		a.pluginJob(func() (func(), error) {
			var err error
			if w.file != "" {
				err = p.SetFile(w.key, w.file)
			} else {
				err = p.SetSetting(w.key, w.value)
			}
			a.post(func() { a.pluginSettingWritten(p, w, err) })
			return nil, err
		})
	}
}

// pluginSettingWritten ends the write w, the first waiting. Text p refuses
// stays in its field, to be put right.
func (a *app) pluginSettingWritten(p *plugin.Plugin, w pluginWrite, err error) {
	m := &a.plugins
	m.writes, m.writing = m.writes[1:], false
	if err == nil {
		return
	}
	// Said now: the next write begins without it.
	a.pluginUI.said = err
	a.say("plugin", pluginError(err))
	for _, st := range p.Manifest().Settings {
		if st.Key == w.key && typedSetting(st) {
			a.pluginUI.refuse(pluginSettingKey(w.id, w.key), w.value)
		}
	}
}

// Checking releases must not block adding or removing plugins.
func (a *app) checkInstalledPlugins() {
	a.plugins.checked = time.Now()
	for id, p := range a.plugins.installed {
		if p.Repository() == "" {
			continue
		}
		go func() {
			rel, err := p.CheckUpdate()
			if err == nil {
				a.post(func() { a.pluginChecked(id, p, rel) })
			}
		}()
	}
}

func officialOrigin(p *plugin.Plugin) bool {
	return p != nil && p.Repository() == netEaseRepo && claimsNetEase(p.Info(), p.Manifest())
}

func (a *app) pluginChecked(id string, p *plugin.Plugin, rel *plugin.Release) {
	m := &a.plugins
	if m.installed[id] != p {
		return
	}
	m.updates[id] = rel
	if id == music.NetEase {
		m.autoUpdate = rel != nil && rel.Repo == netEaseRepo && officialOrigin(p)
		a.tryOfficialUpdate()
	}
}

func (a *app) tryOfficialUpdate() {
	m := &a.plugins
	if !m.autoUpdate || m.busy || m.pending != nil || a.login.open {
		return // the code on screen would be the old one's (stopPluginLogin)
	}
	m.autoUpdate = false
	if officialOrigin(m.installed[music.NetEase]) && m.updates[music.NetEase] != nil {
		if err := a.preparePluginUpdate(music.NetEase); err != nil {
			m.err = err
		}
	}
}

// Public page caches contain opaque IDs that cannot follow a different provider.
func (a *app) refreshPluginPages(id string) {
	a.clearFallbackCache()
	if a.comments.source == id {
		a.comments = commentState{}
	}
	if a.more.social.cs.source == id {
		a.more.social.cs = commentState{}
	}
	if id == accountSource() && (a.profile == nil || !installedSource(id)) {
		return
	}
	a.podcastTab = &podcastTab{}
	if a.route.page == pagePodcasts {
		a.loadPodcastTab()
	}
	if id == accountSource() || publicSource("charts") != accountSource() {
		a.charts = nil
		a.loadHome()
	}
	for r := range a.searches {
		if r.searchSource() == id {
			delete(a.searches, r)
		}
	}
	if a.route.page == pageSearch && a.route.searchSource() == id && installedSource(id) {
		a.loadSearch(a.route, true)
	}
}
