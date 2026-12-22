package app

import (
	"github.com/egoist/mygo/legacy/ui"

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

func (a *app) privateMessageBubble(c *ui.Context, msg music.PrivateMessage, own bool) {
	var shared *music.MessageMedia
	if msg.Media != nil {
		media := a.privateMedia(*msg.Media)
		shared = &media
	}
	ink := a.inkOn(false)
	bg := ink.hover
	if own {
		bg = a.pal.accent.Alpha(0.16)
	}
	bubble := ui.Column(c).MaxWidth(420).Shrink(1).MinWidth(0).Padding(10, 14).Radius(14).Gap(10).Background(bg)
	if shared != nil {
		bubble.Width(320)
	}
	bubble.Children(func() {
		if media := shared; media != nil {
			label := privateMediaLabel(media)
			title := media.Title
			if title == "" {
				title = label
			}
			ui.Row(c.Key("media")).Gap(12).AlignItems(ui.Center).Role(ui.RoleGroup).Label(label + "：" + title).Children(func() {
				a.privateMediaCover(c, *media)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, label).FontSize(10.5).TextColor(ink.faint)
					ui.Text(c, title).FontSize(13).FontWeight(600).MaxLines(2).LineHeight(1.3)
					if media.Subtitle != "" {
						ui.Text(c, media.Subtitle).FontSize(11.5).TextColor(ink.muted).MaxLines(2).LineHeight(1.3)
					}
				})
			})
		}
		if msg.Text != "" {
			a.privateMessageText(c, msg.Text)
		}
	})
}

func (a *app) privateMediaCover(c *ui.Context, media music.MessageMedia) {
	if media.Kind == "playlist" {
		media.CoverURL = a.playlistImage(accountRef(media.ID), media.CoverURL)
	}
	cover := a.cover(c, media.CoverURL, 120, 56, 8).Shrink(0).Label("分享封面")
	if !privateMediaPlayable(media) {
		cover.Tooltip("此分享缺少可播放的资源编号")
		return
	}
	hovered := cover.Hovered()
	label := "播放" + privateMediaLabel(&media)
	cover.Children(func() {
		a.coverPlayControl(c.Key("play"), hovered, 30, label).
			Absolute().Top(13).Left(13).Tooltip(label).
			OnClick(func() { a.playPrivateMedia(media) })
	})
}
