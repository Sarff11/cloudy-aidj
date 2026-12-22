package app

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const (
	privateSmallEmojiTitle   = "多多西西"
	privateClassicEmojiTitle = "经典表情"
)

type messageEmoji struct {
	small, classic []string
	urls           map[string]string
	square         map[string]bool
	pattern        *regexp.Regexp
}

func privateEmojiSet(items []music.SmallEmoji) messageEmoji {
	set := messageEmoji{urls: map[string]string{}, square: map[string]bool{}}
	var names []string
	for _, item := range items {
		if item.Marker == "" || item.URL == "" {
			continue
		}
		set.urls[item.Marker] = item.URL
		names = append(names, regexp.QuoteMeta(item.Marker))
		if item.Classic {
			set.classic = append(set.classic, item.Marker)
			set.square[item.Marker] = true
		} else {
			set.small = append(set.small, item.Marker)
		}
	}
	if len(names) > 0 {
		set.pattern, _ = regexp.Compile(strings.Join(names, "|"))
	}
	return set
}

func (a *app) loadPrivateEmoji() {
	d := &a.dm
	if d.client == nil || d.emoji.urls != nil {
		return
	}
	client, ctx, account, epoch := d.client, d.ctx, a.accountGen, d.epoch
	go func() {
		items, err := client.Emoji(ctx)
		if err != nil {
			return
		}
		set := privateEmojiSet(items)
		a.post(func() {
			if a.privateRequestCurrent(account, epoch) {
				a.dm.emoji = set
			}
		})
	}()
}

func (a *app) privateSmallEmojiBitmap(marker string) *ui.Bitmap {
	return bitmap(a.art.get(a.dm.emoji.urls[marker], false))
}

func (a *app) privateMessageText(c *ui.Context, text string) {
	if a.dm.emoji.pattern == nil {
		ui.Text(c, text).FontSize(13).LineHeight(1.5)
		return
	}
	var spans []ui.Span
	var images map[int]*ui.Bitmap
	end, offset := 0, 0
	for _, at := range a.dm.emoji.pattern.FindAllStringIndex(text, -1) {
		marker := text[at[0]:at[1]]
		bmp := a.privateSmallEmojiBitmap(marker)
		if bmp == nil {
			continue // Keep the marker readable while its image loads.
		}
		if images == nil {
			images = make(map[int]*ui.Bitmap)
		}
		if plain := text[end:at[0]]; plain != "" {
			spans = append(spans, ui.Span{Text: plain})
			offset += utf8.RuneCountInString(plain)
		}
		images[offset] = bmp
		object := ui.Span{Text: "￼", ObjectWidth: 20, ObjectHeight: 16, ObjectDescent: 4}
		if a.dm.emoji.square[marker] {
			// Square, and only 21 pixels as NetEase serves them.
			object.ObjectWidth, object.ObjectHeight = 18, 18
		}
		spans = append(spans, object)
		end, offset = at[1], offset+1
	}
	if len(spans) == 0 {
		ui.Text(c, text).FontSize(13).LineHeight(1.5)
		return
	}
	if end < len(text) {
		spans = append(spans, ui.Span{Text: text[end:]})
	}
	ui.RichText(c, spans...).FontSize(13).LineHeight(1.5).Label(text).
		DrawObjects(func(p *ui.Painter, at int, bounds ui.Rect) {
			p.Image(images[at], bounds, ui.Contain)
		})
}
