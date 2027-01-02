package app

import (
	"github.com/nya-owo/cloudy/internal/music"
)

func sourceName(id string) string {
	if src, err := sources.Of(music.Ref{Source: id}); err == nil && src.Info().Name != "" {
		return src.Info().Name
	}
	return music.SourceLabel(id)
}

func installedSource(id string) bool {
	_, err := sources.Of(music.Ref{Source: id})
	return err == nil
}

// showsPlugins reports whether the app speaks of plugins and of other
// sources. A release does not: NetEase, which it carries, is all it has, and
// more are to come. The previews do, for who makes and tries plugins, and so
// does a release with another plugin installed, for it to be turned off or
// removed.
// forkAlwaysShowPlugins keeps plugin management and install links visible in
// Sarff11/cloudy-aidj release builds so new users can install companion
// plugins such as Sarff11/cloudy-netease-aidj. Upstream release-wording tests
// toggle this false via runsVersion.
var forkAlwaysShowPlugins = true

func (a *app) showsPlugins() bool {
	if forkAlwaysShowPlugins || !isRelease(appVersion()) {
		return true
	}
	for id, p := range a.plugins.installed {
		if id != music.NetEase || !p.Info().Official {
			return true
		}
	}
	return false
}

// accountsTitle is what the login window and the way to it are called.
func (a *app) accountsTitle() string {
	if a.showsPlugins() {
		return "音源账号"
	}
	return "账号"
}

func (a *app) missingPage(r route) string {
	if a.plugins.installed == nil {
		return ""
	}
	ext := accountExtensions()
	var action string
	var ok bool
	switch r.page {
	case pageSearch:
		src, err := sources.Of(music.Ref{Source: r.searchSource()})
		action, ok = "搜索", err == nil && src.Can("search")
	case pageFM:
		action, ok = "收听私人 FM", ext.Radio != nil
	case pageCharts:
		action, ok = "查看排行榜", publicSource("charts") != ""
	case pageDaily, pageHistoryDaily, pageStyle:
		action, ok = "查看推荐", ext.Discover != nil
	case pageCloud:
		action, ok = "查看云盘", ext.Cloud != nil
	case pagePodcasts:
		action, ok = "收听播客", publicSource("podcasts") != ""
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast:
		src, err := sources.Of(r.ref)
		if err != nil {
			return "此内容来自" + sourceName(r.ref.Source) + "，" + music.MissingWhy(r.ref.Source)
		}
		switch r.page {
		case pagePlaylist:
			action, ok = "查看歌单", src.Can("playlist")
		case pageArtist:
			action, ok = "查看歌手", src.Can("artist")
		case pageAlbum:
			action, ok = "查看专辑", src.Can("album")
		case pagePodcast:
			action, ok = "收听播客", src.Can("show") || sourceExtensions(r.ref).Podcasts != nil
		case pageUser:
			// The listener's own is their library, which needs no Social.
			action, ok = "查看主页", a.ownPage(r.ref) || sourceExtensions(r.ref).Social != nil
		}
	default:
		return ""
	}
	if ok {
		return ""
	}
	return a.missingSource(action)
}

// missingSource says that there is no source to do action with.
func (a *app) missingSource(action string) string {
	if a.showsPlugins() {
		return "还没有可用音源，装一个插件才能" + action
	}
	return "网易云音乐没有准备好，暂时不能" + action
}

func (a *app) addSourceButton() {
	label, icon := "添加音源", iconPlus
	if !a.showsPlugins() {
		label, icon = "去首页重试", iconReload
	}
	settingButton(a.inkOn(false), label, icon, false, false).OnClick(func() {
		a.npComments, a.more.social.out = false, false
		a.open(route{page: pageHome})
	})
}

func accountSourceName() string {
	if !installedSource(accountSource()) && !isRelease(appVersion()) {
		return "音源"
	}
	return sourceName(accountSource())
}

// Public pages prefer the account source. Personal requests never fall back.
func publicSource(kind string) string {
	supports := func(s music.Source) bool {
		if kind == "search" {
			return s.Can("search")
		}
		e := s.Ext()
		return e != nil && (kind == "charts" && e.Discover != nil || kind == "podcasts" && e.Podcasts != nil)
	}
	if s, err := sources.Of(accountRef("")); err == nil && supports(s) {
		return accountSource()
	}
	for _, s := range sources.All() {
		if supports(s) {
			return s.Info().ID
		}
	}
	return ""
}

func (a *app) sideAvailable(id string) bool {
	switch id {
	case "home", "local", "downloads", "recent":
		return true
	case "charts", "podcasts":
		return publicSource(id) != ""
	case "fm": // plays signed out too, as in 1.x
		return accountExtensions().Radio != nil
	}
	if a.profile == nil {
		return false
	}
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return false
	}
	switch id {
	case "cloud":
		return accountExtensions().Cloud != nil
	case "mine", "saved":
		return accountExtensions().Library != nil || src.Can("playlists")
	case "albums":
		return src.Can("savedAlbums")
	}
	return false
}
