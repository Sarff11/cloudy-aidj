package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// The download layout's presets as the settings name them, in the order of
// download.FolderPresets and download.NamePresets, and 自定义 after them.
var (
	downloadFolderLabels = []string{"不分类", "歌手", "歌手 / 专辑", "专辑", "自定义"}
	downloadNameLabels   = []string{"歌手 - 歌名", "歌名 - 歌手", "曲目号 - 歌名", "歌名", "自定义"}
)

// downloadLayoutView is what the settings' layout rows hold between
// frames: which of the two the listener writes a template of.
type downloadLayoutView struct {
	customFolder, customName bool
}

// downloadLayoutSample is the song the settings show a path of.
var downloadLayoutSample = music.Track{
	Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}}, Album: music.Album{Name: "叶惠美"}, No: 3, Disc: 1,
}

// downloadLayoutRows are the settings of how downloads go in the download
// folder: in folders of their artist or album, and what they are called,
// a preset or a template of the listener's own (#83).
func (a *app) downloadLayoutRows(k *settingsKit) {
	ink, s, v := k.ink, &a.settings, &a.dlLayout
	chosen := func(value string, presets, labels []string, custom bool) string {
		if i := slices.Index(presets, value); i >= 0 && !custom {
			return labels[i]
		}
		return labels[len(labels)-1]
	}
	k.row("按文件夹整理", "新下载的歌曲放进歌手、专辑的子文件夹", func() {
		k.choose("download-folder-layout", "按文件夹整理", func() string {
			return chosen(s.DownloadDirs, download.FolderPresets, downloadFolderLabels, v.customFolder)
		}, downloadFolderLabels, func(i int) {
			v.customFolder = i == len(download.FolderPresets)
			if !v.customFolder {
				s.DownloadDirs = download.FolderPresets[i]
			}
			a.changed()
		})
	})
	settingsBy(k, a.downloadLayoutSays, func(k *settingsKit) {
		k.row("文件名", a.downloadLayoutSays(), func() {
			k.choose("download-name-layout", "文件名", func() string {
				name := s.DownloadName
				if name == "" {
					name = download.DefaultName
				}
				return chosen(name, download.NamePresets, downloadNameLabels, v.customName)
			}, downloadNameLabels, func(i int) {
				v.customName = i == len(download.NamePresets)
				if !v.customName {
					s.DownloadName = download.NamePresets[i]
					if i == 0 {
						s.DownloadName = ""
					}
				}
				a.changed()
			})
		})
	})
	field := func(key, label, placeholder string, value *string) {
		box := ui.Row().Style(style.Width(260)).Style(style.Height(32)).Style(style.PaddingX(10)).Style(style.Radius(8)).Style(style.Align(style.Center)).Style(style.Background(ink.hover))
		box.Children(func() {
			text := a.typed(func() *string { return value })
			ui.TextInputBase(text).Placeholder(placeholder).OnChange(func() { *value = text.Peek(); a.changed() }).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.Font("Cascadia Mono, Consolas, monospace")).Label(label)
		})
	}
	k.sub("文件夹模板", "用 / 分出下一层文件夹", func() bool { return v.customFolder }, func() {
		field("download-folder-template", "文件夹模板", "{artist}/{album}", &s.DownloadDirs)
	})
	k.sub("文件名模板", "可用 {title} 歌名、{artist} 歌手、{album} 专辑、{track} 曲目号、{disc} 碟号", func() bool { return v.customName }, func() {
		field("download-name-template", "文件名模板", download.DefaultName, &s.DownloadName)
	})
}

// downloadLayoutSays is the file name row's description: where a song goes
// as the layout stands.
func (a *app) downloadLayoutSays() string {
	sample := a.downloadLayout().RelPath(downloadLayoutSample, "flac")
	sample = strings.ReplaceAll(sample, string(filepath.Separator), " / ")
	return "新下载的歌会存成 " + sample + "，已经下载的不会移动"
}
