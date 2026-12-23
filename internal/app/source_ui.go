package app

import (
	"github.com/egoist/mygo/ui"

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
	return "还没有可用音源，装一个插件才能" + action
}

func (a *app) addSourceButton() {
	ui.Button("添加音源").OnClick(func() {
		a.npComments, a.more.social.out = false, false
		a.open(route{page: pageHome})
	})
}

func accountSourceName() string {
	if !installedSource(accountSource()) {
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
