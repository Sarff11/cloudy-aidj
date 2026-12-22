package app

import (
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

func (a *app) privateMessageText(text string) {
	by(func() *regexp.Regexp { return a.dm.emoji.pattern }, func(pattern *regexp.Regexp) {
		if pattern == nil || !pattern.MatchString(text) {
			ui.Text(text).Style(s.FontSize(13), s.LineHeight(1.5))
			return
		}
		ui.RichText(func() {
			end := 0
			for _, at := range pattern.FindAllStringIndex(text, -1) {
				if end < at[0] {
					ui.Text(text[end:at[0]])
				}
				marker := text[at[0]:at[1]]
				by(func() *ui.Bitmap { return a.privateSmallEmojiBitmap(marker) }, func(pic *ui.Bitmap) {
					if pic == nil {
						ui.Text(marker)
						return
					}
					w, h := float32(20), float32(16)
					if a.dm.emoji.square[marker] {
						w, h = 18, 18
					}
					ui.Image(pic).Style(s.Width(w), s.Height(h), s.Y(4))
				})
				end = at[1]
			}
			if end < len(text) {
				ui.Text(text[end:])
			}
		}).Style(s.FontSize(13), s.LineHeight(1.5)).Label(text)
	})
}
