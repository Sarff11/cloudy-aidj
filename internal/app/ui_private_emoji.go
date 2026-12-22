package app

import (
	"runtime"
	"slices"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var privateEmojiGlyphs = []string{
	"😀", "😂", "😊", "😍", "❤️", "👍", "🎵",
	"😁", "😆", "😅", "🤣", "😉", "😎", "🎧",
	"🥰", "😘", "🤔", "😮", "😴", "😭", "😤",
	"😢", "🙃", "😋", "😜", "😇", "🙄", "😬",
	"👋", "🙌", "👏", "🙏", "💪", "✌️", "🤝",
	"💖", "💔", "💕", "🔥", "✨", "⭐", "🎉",
	"🎶", "🎤", "🎸", "🎹", "🥁", "🎼", "💿",
	"🌙", "☀️", "☕", "🍕", "🎂", "🐱", "🐶",
}

func privateEmojiGlyph(glyph string, size float32) {
	text := ui.Text(glyph).Style(s.FontSize(size), s.SingleLine(true))
	if runtime.GOOS == "windows" {
		text.Style(s.Font("Segoe UI Emoji"))
	}
}

func (a *app) privateEmojiGrid(chat *privateChat, ink paneInk) {
	glyphs, key := privateEmojiGlyphs, "emoji-list"
	small, classic := a.dm.stickers.smallEmoji, a.dm.stickers.classic
	if small {
		glyphs, key = a.dm.emoji.small, "small-emoji-list"
	} else if classic {
		glyphs, key = a.dm.emoji.classic, "classic-emoji-list"
		small = true
	}
	p := &a.dm.stickers
	if p.emojiAt == nil {
		p.emojiAt = map[string]*ui.ScrollState{}
	}
	if p.emojiAt[key] == nil {
		p.emojiAt[key] = ui.NewScrollState()
	}
	ui.ScrollView().Key(key).TrackScroll(p.emojiAt[key]).Style(s.Grow(1), s.MinHeight(0), s.Gap(3)).Children(func() {
		for row := range slices.Chunk(glyphs, 7) {
			ui.Row().Style(s.Height(35), s.Gap(4)).Children(func() {
				for _, glyph := range row {
					open := a.dm.stickers.open
					var tile ui.Element
					if open {
						label := "插入 Emoji：" + glyph
						if small {
							label = "插入表情：" + glyph
						}
						tile = ui.ButtonBase().Key(glyph).Label(label)
					} else {
						tile = ui.Row().Key(glyph).Style(centered).Style(s.Shrink(0))
					}
					tile.Style(s.Width(40), s.Height(35), s.Radius(8), s.Overflow(s.Clip))
					if open {
						tile.Style(s.Hover(s.Background(ink.hover)))
					}
					tile.Children(func() {
						if !small {
							privateEmojiGlyph(glyph, 24)
						} else {
							size := float32(28)
							if classic {
								size = 22 // NetEase serves these at 21 pixels
							}
							ui.Image(now(func() ui.ImageSource { return a.privateSmallEmojiBitmap(glyph) })).Style(square(size))
						}
					})
					if open {
						tile.OnClick(func() { a.insertPrivateEmoji(chat, glyph) })
					}
				}
			})
		}
	})
}

func (a *app) insertPrivateEmoji(chat *privateChat, glyph string) {
	d := &a.dm
	draft := []rune(chat.draft)
	start, end := len(draft), len(draft)
	if composer := d.composer; composer != nil {
		if composer.Composing() {
			return
		}
		start, end = composer.TextSelection()
		start = max(0, min(start, len(draft)))
		end = max(start, min(end, len(draft)))
	}
	glyphSize := utf8.RuneCountInString(glyph)
	if len(draft)-(end-start)+glyphSize > 1000 {
		return
	}
	chat.draft = string(draft[:start]) + glyph + string(draft[end:])
	caret := start + glyphSize
	d.stickers.emojiCaret = &caret
	d.stickers.open = false
	if d.composer != nil {
		d.composer.Focus()
	}
}
