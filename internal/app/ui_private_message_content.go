package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// privateMediaLabel says what kind of thing a message shares.
func privateMediaLabel(m *music.MessageMedia) string {
	switch m.Kind {
	case "song":
		return "分享歌曲"
	case "playlist":
		return "分享歌单"
	case "album":
		return "分享专辑"
	}
	return "分享资源"
}

// privateSummary is msg in a line or two, as a conversation's latest.
func privateSummary(msg music.PrivateMessage) string {
	if msg.Sticker != nil {
		return "[表情]"
	}
	if m := msg.Media; m != nil {
		text := "[" + privateMediaLabel(m) + "]"
		if m.Title != "" {
			text += " " + m.Title
		}
		if msg.Text != "" {
			text += "\n" + msg.Text
		}
		return text
	}
	return msg.Text
}

func (a *app) privateMessageBubble(msg music.PrivateMessage, own bool) {
	ink := a.inkOn(false)
	bg := ink.hover
	if own {
		bg = pal.accent.Alpha(0.16)
	}
	bubble := ui.Column().Style(s.MaxWidth(420), s.Shrink(1), s.MinWidth(0), s.Padding(10, 14), s.Radius(14), s.Gap(10), s.Background(bg))
	if msg.Media != nil {
		bubble.Style(s.Width(320))
	}
	bubble.Children(func() {
		if msg.Media != nil {
			by(func() music.MessageMedia { return a.privateMedia(*msg.Media) }, func(resolved music.MessageMedia) {
				media := &resolved
				label := privateMediaLabel(media)
				title := media.Title
				if title == "" {
					title = label
				}
				ui.Row().Key("media").Style(s.Gap(12), s.Align(s.Center)).Role(ui.RoleGroup).Label(label + "：" + title).Children(func() {
					a.privateMediaCover(*media)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(label).Style(s.FontSize(10.5), s.TextColor(ink.faint))
						ui.Text(title).Style(s.FontSize(13), s.FontWeight(600)).Style(s.MaxLines(2), s.LineHeight(1.3))
						if media.Subtitle != "" {
							ui.Text(media.Subtitle).Style(s.FontSize(11.5), s.TextColor(ink.muted)).Style(s.MaxLines(2), s.LineHeight(1.3))
						}
					})
				})
			})
		}
		if msg.Text != "" {
			a.privateMessageText(msg.Text)
		}
	})
}

func (a *app) privateMediaCover(media music.MessageMedia) {
	if media.Kind == "playlist" {
		media.CoverURL = a.playlistImage(accountRef(media.ID), media.CoverURL)
	}
	cover := a.cover(media.CoverURL, 120, 56, 8).Style(s.Shrink(0)).Label("分享封面")
	if !privateMediaPlayable(media) {
		cover.Tooltip("此分享缺少可播放的资源编号")
		return
	}
	hovered := hovering(cover).Get
	label := "播放" + privateMediaLabel(&media)
	cover.Children(func() {
		a.coverPlayControl(hovered, 30, label).Key("play").Style(s.Position(s.Absolute), s.Top(13), s.Left(13)).Tooltip(label).OnClick(func() { a.playPrivateMedia(media) })
	})
}
