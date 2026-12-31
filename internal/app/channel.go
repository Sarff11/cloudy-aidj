package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/store"
)

// Cloudy comes out on two channels: releases (1.4.5), and previews of the
// next one (1.4.5-preview.7), which preview.yml makes of main. The version
// they lead to is in NEXT_VERSION, left far enough that a fix of the
// release before (1.4.3) comes before it.

// channelPreview is settings.UpdateChannel's value for the previews; empty
// is the releases.
const channelPreview = "preview"

// previewTag is the release that holds the manifests of the newest preview,
// put over those before: its address stays, so mirrors carry it.
const previewTag = "preview"

// channelChoice is a channel as the listener chooses it.
type channelChoice struct{ channel, label, about string }

// updateChannels are the channels, in the order they are offered.
func updateChannels() []channelChoice {
	return []channelChoice{
		{"", "稳定版", "先在预览版里试过再发布，更新较慢，适合大多数人"},
		{channelPreview, "预览版", "最先用上新功能和修复，更新频繁，偶尔会遇到 bug"},
	}
}

// previewsHere reports whether previews are made for this system; tests
// swap it. Elsewhere there is no channel to choose.
var previewsHere = previewsOn(runtime.GOOS)

// previewsOn reports whether preview.yml builds previews for goos: the
// systems releases are made for, since 1.5.0-preview.2 (Windows alone
// before it).
func previewsOn(goos string) bool {
	switch goos {
	case "windows", "darwin", "linux":
		return true
	}
	return false
}

// updatesEnabled reports whether this copy can update itself; tests swap it.
var updatesEnabled = func() bool { return mygo.Updater.Enabled() }

// appVersion is the version running; tests swap it.
var appVersion = func() string { return mygo.App.Version() }

// isPreview reports whether version is one of the previews.
func isPreview(version string) bool { return strings.Contains(version, "-preview.") }

// isRelease reports whether version is out of the previews: a release, or a
// test build of one. A development build has no version.
func isRelease(version string) bool { return version != "" && !isPreview(version) }

// releaseTag is the tag of the release on GitHub of version.
func releaseTag(version string) string {
	version = strings.TrimPrefix(version, "v")
	if isPreview(version) {
		return "preview-" + version
	}
	return "v" + version
}

// takesPreviews reports whether the listener chose the previews.
func (s *settings) takesPreviews() bool { return previewsHere && s.UpdateChannel == channelPreview }

// applyUpdateChannel has the updater look on the channel chosen.
func (a *app) applyUpdateChannel() {
	mygo.Updater.SetPrereleases(a.settings.takesPreviews())
}

// setUpdateChannel chooses a channel. What a check found on the other one
// is dropped; the next check looks on this.
func (a *app) setUpdateChannel(channel string) {
	if a.settings.UpdateChannel == channel {
		return
	}
	a.settings.UpdateChannel = channel
	a.applyUpdateChannel()
	if u := &a.update; !u.downloading && !u.ready {
		u.up, u.err, u.checked = nil, "", false
	}
	a.changed()
}

// backupSettings keeps a copy of the settings before an older version takes
// over, which drops what it doesn't know of them as it saves: beside them,
// named by the version that wrote them. It is of the whole settings, not of
// the copy for an older version, which lacks what that has no words for.
func (a *app) backupSettings(version string) error {
	if a.settings.path == "" {
		return nil
	}
	path := store.Path(a.settings.path)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(filepath.Dir(path), "settings-"+version+".json"), b, 0o600)
}

// settleChannel settles, once, the channel of a listener who never chose
// one: no pane asks it any more. A preview running keeps to the previews;
// an update keeps the channel it came on, and a first install the
// releases.
func (a *app) settleChannel(version string) {
	s := &a.settings
	if s.ChannelAsked || !previewsHere || !a.updates {
		return
	}
	if isPreview(version) {
		s.UpdateChannel = channelPreview
	}
	s.ChannelAsked = true
	a.applyUpdateChannel()
	s.save()
}

// channelRow is the settings' choice of a channel, each said as the pointer
// rests on it. It takes effect at the next check.
func (a *app) channelRow(k *settingsKit) {
	if !previewsHere {
		return
	}
	k.row("发布渠道", "切换后点「检查更新」，就会更新到那个渠道的版本；回到 1.5.4 或更早的稳定版要重新下载安装", func() {
		channels := updateChannels()
		labels, tips := make([]string, len(channels)), make([]string, len(channels))
		for i, ch := range channels {
			labels[i], tips[i] = ch.label, ch.about
		}
		k.pickWithTips("update-channel", func() int {
			for i, ch := range channels {
				if ch.channel == a.settings.UpdateChannel {
					return i
				}
			}
			return 0
		}, tips, func(i int) { a.setUpdateChannel(channels[i].channel) }, labels...)
	})
}
