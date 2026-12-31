package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/plugin"
)

// The update check and the install, which tests swap: they need a build
// with updates, and the network.
var (
	checkUpdate = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.Check(ctx) }
	// checkAnyUpdate also finds the version of the channel that is older
	// than the one running.
	checkAnyUpdate = func(ctx context.Context) (*mygo.Update, error) { return mygo.Updater.CheckAny(ctx) }
	installUpdate  = func(up *mygo.Update, progress func(got, total int64)) error {
		return up.Install(context.Background(), progress)
	}
	relaunchApp = mygo.App.Relaunch
)

// updateState is what the update pane shows: the check under way, the update
// it found, and the download of it.
type updateState struct {
	open        bool
	checking    bool
	auto        bool // the check is the app's own, not the listener's
	checked     bool // a check finished
	up          *mygo.Update
	err         string
	byHand      bool // the release is one only its installer goes back to
	downloading bool
	installing  bool // err is of the installing, not of the check
	later       bool // the app's own check is not the start's
	got, total  int64
	ready       bool // installed, waiting for the restart
}

// useUpdater makes the app one that checks for its updates itself, and
// offers them in the update pane rather than in a window of the updater
// plugin, whose plain UI sat apart from the app's glass.
func (a *app) useUpdater() {
	a.updates = true
	a.applyUpdateSource()
	a.applyUpdateChannel()
}

// updateSources are the sources the listener may download updates from, in
// the settings, as UpdateSource holds them: the first tries GitHub and then
// each mirror, the others keep to one.
func updateSources() []struct{ source, label string } {
	sources := []struct{ source, label string }{
		{"", "自动"},
		{"github", "官方源"},
	}
	for i, m := range updateMirrors {
		sources = append(sources, struct{ source, label string }{m, fmt.Sprintf("镜像源 %d", i+1)})
	}
	return sources
}

// applyUpdateSource has the updater, and the plugins' downloads, fetch from
// the source the listener chose.
func (a *app) applyUpdateSource() {
	f := feedOf(a.settings.UpdateSource)
	plugin.SetMirrors(f.mirrors...)
	mygo.Updater.SetSource(f)
}

// checkForUpdates checks for updates as the listener asked, and shows what
// it finds in the update pane, which is in the main window: asked for from
// the tray, that may be hidden.
func (a *app) checkForUpdates() {
	a.showMain()
	a.startCheck(false)
}

// startCheck checks for updates: auto for the app's own check, which tells
// the listener only when there is one, else for the listener, who sees the
// pane from the start.
func (a *app) startCheck(auto bool) {
	u := &a.update
	// Installed, the update waits for the restart: checking again would
	// find it once more, as this is still the version before, and installing
	// it again fails, its files in use. The pane says to restart.
	if u.checking || u.downloading || u.ready {
		if !auto {
			// The listener asking while the app's own check runs takes it
			// over: what it finds is offered, not installed unasked (#129).
			if u.checking {
				u.auto = false
			}
			u.open = true
			a.redraw()
		}
		return
	}
	u.checking, u.auto, u.err, u.ready = true, auto, "", false
	u.byHand, u.installing = false, false
	if !auto {
		u.open = true
		a.redraw()
	}
	// Only the listener goes back, from a preview to the release, when they
	// chose the releases and asked; the app's own check waits for the next.
	check, channel := checkUpdate, a.settings.UpdateChannel
	if !auto && !a.settings.takesPreviews() && isPreview(appVersion()) {
		check = checkAnyUpdate
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := check(ctx)
		a.post(func() {
			if a.settings.UpdateChannel != channel {
				// The listener changed the channel meanwhile: what came is
				// the other's. Waiting for it, they get the one they chose.
				a.update.checking = false
				if a.update.open {
					a.startCheck(false)
				}
				a.redraw()
				return
			}
			a.checkedUpdates(up, err)
		})
	}()
}

// checkedUpdates applies what a check found, or why it failed.
func (a *app) checkedUpdates(up *mygo.Update, err error) {
	u := &a.update
	u.checking, u.checked = false, true
	if err == nil {
		a.settings.UpdateChecked = time.Now().Unix()
		a.settings.save()
	}
	switch {
	case err != nil:
		u.up, u.err, u.byHand = nil, updateError(err), oldRelease(err)
	case up == nil:
		u.up, u.err = nil, ""
	default:
		u.up, u.err = up, ""
	}
	switch {
	case u.up != nil && a.settings.UpdateInstall && u.auto:
		// The app's own check installs in the background, for the next
		// launch: nothing to ask. One the listener asked for offers the
		// update, for them to choose to install it now or not.
		a.installUpdate()
	case u.up != nil && a.tellsLater(a.win == nil || a.win.IsVisible() && !a.win.IsMinimized()):
		a.toast = "有新版本 " + u.up.Version + "，在「设置 › 关于」里更新"
	case u.up != nil:
		u.open = true
	default:
		if u.auto {
			u.open = false
		}
	}
	a.redraw()
}

// tellsLater reports whether an update found is only told of in passing: hours
// into listening, no pane comes up over what the listener does. With the
// window out of sight nobody would read that, and the pane waits there.
func (a *app) tellsLater(inSight bool) bool { return a.update.auto && a.update.later && inSight }

// installUpdate downloads the update found, and installs it.
func (a *app) installUpdate() {
	u := &a.update
	if u.up == nil || u.downloading || u.ready {
		return
	}
	u.downloading, u.installing, u.err, u.got, u.total = true, true, "", 0, 0
	up := u.up
	if up.Older {
		if err := a.backupSettings(appVersion()); err != nil {
			u.downloading, u.err = false, "没能备份设置，所以没有安装："+err.Error()
			a.redraw()
			return
		}
	}
	a.redraw()
	go func() {
		err := installUpdate(up, func(got, total int64) {
			a.post(func() {
				a.update.got, a.update.total = got, total
				a.redraw()
			})
		})
		a.post(func() {
			u := &a.update
			u.downloading = false
			if err != nil {
				u.err = "安装失败：" + err.Error()
			} else {
				u.ready = true
				// Said at the first launch of it.
				a.settings.UpdateNotes = &updateNotes{Version: up.Version, Notes: up.Notes, Back: up.Older}
				a.settings.save()
				if !u.open {
					a.toast = "新版本已装好，下次打开软件时生效"
				}
			}
			a.redraw()
		})
	}()
}

// updateError says why a check failed, in the listener's words.
func updateError(err error) string {
	if errors.Is(err, mygo.ErrUpdatesDisabled) {
		return "这个版本不能自动更新：开发版、用 .deb 安装的版本，或安装位置不可写。请到 GitHub 下载新版本。"
	}
	if oldRelease(err) {
		return "现在的稳定版还是换界面引擎之前的，不能在这里直接换回去。要用它，请下载安装包，装在现在的版本上面。"
	}
	return "检查更新失败，请检查网络，或到设置里换一个下载源后重试。"
}

// oldRelease reports whether err is of a release from before MyGo 1.0
// (Cloudy 1.5.4 and earlier), found by a listener going back from a preview:
// it lacks the signature this updater asks for (signature2), or on Linux the
// manifest (manifestName), and only its installer goes back to it.
func oldRelease(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "has no signature2") || notFound(err))
}

// startSettles is how long the app is given to open, and the first page to
// load, before it asks GitHub for updates, and to run before a start in the
// tray counts as gone well.
const startSettles = 12 * time.Second

// autoCheckUpdates looks for updates soon after launch, and then once a day,
// while the listener asked to be told of new versions. One that failed, as
// before the network is up, is tried again an hour later.
func (a *app) autoCheckUpdates() {
	for wait := startSettles; ; wait = time.Hour {
		time.Sleep(wait)
		mygo.RunOnMain(func() {
			if a.updateCheckDue(time.Now()) {
				a.update.later = wait != startSettles
				a.startCheck(true)
			}
			if a.pluginCheckDue(time.Now(), !a.win.IsVisible() || a.win.IsMinimized()) {
				a.checkInstalledPlugins()
			}
		})
	}
}

// pluginCheckDue reports whether the plugins are to be looked for updates
// again, as they are at each start: a day later, while the window is out of
// sight, for the official one is taken at once and its pages load anew. Not
// in a room, which the plugin taken anew would have to find again.
func (a *app) pluginCheckDue(now time.Time, outOfSight bool) bool {
	m := &a.plugins
	return outOfSight && !isolatedProfile && !a.together.in && !m.checked.IsZero() && now.Sub(m.checked) >= 20*time.Hour
}

// updateCheckDue reports whether the app is to look for updates by itself.
// Not while the pane shows, which it would change under the listener.
func (a *app) updateCheckDue(now time.Time) bool {
	since := now.Sub(time.Unix(a.settings.UpdateChecked, 0))
	return a.settings.UpdateChecks && !a.update.open && (since >= 20*time.Hour || since < 0)
}
