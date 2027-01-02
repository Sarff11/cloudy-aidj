package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

var iconPrivateSmile = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M8 14a4 4 0 0 0 8 0M9 10h.01M15 10h.01"/>`)

const (
	privateStickerPanelWidth   = 350
	privateStickerPanelPadding = 12
)

type privateStickerPicker struct {
	open, loading               bool
	groupsLoading, groupsLoaded bool
	groupsErr                   string
	groups                      []music.StickerGroup
	pages                       map[string]music.StickerPage
	pageRequests                map[string]privateStickerPageRequest
	group, err                  string
	page                        music.StickerPage
	pageGroup                   string // The group on screen can lag behind the requested group.
	scroll                      *ui.ScrollState
	emojiAt                     map[string]*ui.ScrollState
	tabsScroll                  *ui.ScrollState
	emoji, smallEmoji, classic  bool
	emojiCaret                  *int
}

func privateFavoriteStickerGroup(id string) bool {
	return id == "1" || id == "-2"
}

func privateStickerGroupName(group music.StickerGroup) string {
	if group.Name == "" {
		return "表情"
	}
	return group.Name
}

func (p *privateStickerPicker) title() string {
	if p.smallEmoji {
		return privateSmallEmojiTitle
	}
	if p.classic {
		return privateClassicEmojiTitle
	}
	if p.emoji {
		return "Emoji"
	}
	for _, group := range p.groups {
		if group.ID == p.group {
			return privateStickerGroupName(group)
		}
	}
	return "表情"
}

func (a *app) privateStickerButton(chat *privateChat, ink paneInk) {
	p := &a.dm.stickers
	button := iconButton(iconPrivateSmile, 18, ink.muted, "平台表情").Key("dm-stickers").Style(s.Width(32), s.Height(32)).Disabled(now(func() bool { return chat.sending }))
	// The press on the button also lands outside the picker, which shuts it
	// before the click: the click goes by how the picker was as it was pressed.
	wasOpen := false
	button.OnPressInside(func() { wasOpen = p.open })
	button.OnClick(func() {
		p.open = !p.open && !wasOpen
		wasOpen = false
		if !p.open || p.loading {
			return
		}
		if p.group == "" && len(p.groups) != 0 {
			a.selectPrivateStickerGroup(p.firstGroup())
		}
	})
	const key = "dm-sticker-picker"
	// It grows up out of its button, and goes back into it.
	a.pop(popSpec{key: key, open: func() bool { return p.open }, shut: func() { p.open = false }, anchor: button, anchorR: 14, above: true, align: s.Start, width: privateStickerPanelWidth, radius: 20, height: just(float32(310))}, func(body ui.Element, g *grown) {
		body.Label("选择平台表情").Style(s.Padding(privateStickerPanelPadding), s.Gap(8), s.TextColor(ink.text)).Children(func() {
			title := now(p.title)
			ui.Text(title).Key("sticker-title").Style(s.FontSize(16), s.FontWeight(600), s.Shrink(0), s.SingleLine(true)).Label(func() string { return "表情分组：" + title() })
			// Where each list of emoji is scrolled to, while the picker shows.
			p.emojiAt, p.tabsScroll = map[string]*ui.ScrollState{}, ui.NewScrollState()
			type state struct {
				group                        string
				open, emoji, small, classic  bool
				groups, smallSet, classicSet listID
			}
			by(func() state {
				return state{p.group, p.open, p.emoji, p.smallEmoji, p.classic, sliceID(p.groups), sliceID(a.dm.emoji.small), sliceID(a.dm.emoji.classic)}
			}, func(state) {
				if p.emoji || p.smallEmoji || p.classic {
					a.privateEmojiGrid(chat, ink)
				} else {
					// Kept as the grid is made anew, as the picker closes too.
					if p.scroll == nil {
						p.scroll = ui.NewScrollState()
					}
					scroll := p.scroll
					ui.ScrollView().Key("sticker-grid").Style(s.Grow(1), s.MinHeight(0), s.Gap(5)).TrackScroll(scroll).Children(func() {
						type page struct {
							items                             listID
							loading, groupsLoading            bool
							pageGroup, err, groupsErr, cursor string
						}
						by(func() page {
							return page{sliceID(p.page.Items), p.loading, p.groupsLoading, p.pageGroup, p.err, p.groupsErr, p.page.Cursor}
						}, func(page) {
							passive := !p.open || p.loading && p.pageGroup != p.group
							ui.Row().Key("sticker-tiles").Style(s.Wrap(true)).Style(s.Gap(5), s.Align(s.Center)).Children(func() {
								for _, sticker := range p.page.Items {
									a.privateStickerTile(chat, sticker, passive, ink)
								}
							})
							err := p.err
							if p.group == "" {
								err = p.groupsErr
							}
							switch {
							case p.loading || p.group == "" && p.groupsLoading:
								ui.Text("正在加载表情…").Style(s.FontSize(12), s.TextColor(ink.muted))
							case err != "":
								ui.Text(err).Style(s.FontSize(12), s.TextColor(ink.muted))
								textLink("重试", ink.text).Key("sticker-retry").Label("重试加载表情").OnClick(func() {
									if !p.open {
										return
									}
									if p.group == "" {
										a.loadPrivateStickerGroups()
									} else {
										a.loadPrivateStickerPage()
									}
								})
							case p.page.Cursor != "":
								// A short page can have a cursor without providing anything to scroll.
								textLink("加载更多表情", ink.text).Key("sticker-more").OnClick(func() {
									if p.open {
										a.loadPrivateStickerPage()
									}
								})
								follow(func() bool { return p.open && scroll.Y() > 0 && scroll.MaxY()-scroll.Y() <= 20 }, func(load, _ bool) {
									if load {
										a.loadPrivateStickerPage()
										a.redraw()
									}
								})
							case len(p.page.Items) == 0:
								ui.Text("暂无可用表情").Style(s.FontSize(12), s.TextColor(ink.muted))
							}
						})
					})
				}
				a.privateStickerTabs(ink)
			})
		})
	})
}

func (a *app) privateStickerTile(chat *privateChat, sticker music.Sticker, passive bool, ink paneInk) {
	size, imageSize := float32(52), float32(42)
	if sticker.Width > 0 && sticker.Height > 0 && max(sticker.Width, sticker.Height) <= 64 {
		size, imageSize = 40, 30
	}
	var cell ui.Element
	if passive {
		cell = ui.Row().Style(s.Shrink(0))
	} else {
		label := "发送表情"
		if sticker.Name != "" {
			label += "：" + sticker.Name
		}
		cell = ui.ButtonBase().Label(label).Tooltip(label).Style(s.Hover(s.Background(ink.hover)))
	}
	var src func() string
	cell.Key(sticker.ID).Style(square(size), centered, s.Radius(8)).Children(func() { src = a.privateStickerImage(sticker, imageSize, false) })
	if !passive {
		c := ui.Current()
		cell.Disabled(now(func() bool { return chat.sending || src() == "" })).OnClick(func() { st := sticker; st.URL = src(); a.sendPrivateSticker(chat, st, c.Now()) })
	}
}

func (a *app) privateStickerTabs(ink paneInk) {
	ui.Box().Key("sticker-tabs-divider").Style(s.Height(1), s.Shrink(0)).Style(s.AlignSelf(s.Stretch), s.Margin(0, -privateStickerPanelPadding)).Style(s.Background(ink.line))
	p := &a.dm.stickers
	const size, gap = 40, 6
	const width = privateStickerPanelWidth - 2*privateStickerPanelPadding
	tabButton := func(key, name, hint string) ui.Element {
		if !p.open {
			return ui.Row().Key(key).Style(s.Width(size), s.Height(size), s.Shrink(0), centered).Style(s.TextColor(ink.muted))
		}
		return ui.ButtonBase().Key(key).Style(s.Width(size), s.Height(size), s.Radius(8)).Label(name).Tooltip(hint).Style(s.TextColor(ink.muted))
	}
	tabContent := func(tab ui.Element, selected bool, content func()) {
		if selected {
			tab.Style(s.TextColor(ink.text))
		}
		tab.Children(func() {
			if selected {
				pill := ui.Box().Key("dm-sticker-tab-pill").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(8)).PassThrough(true).Style(s.Background(ink.hover))
				if a.motion == motionFull {
					pill.Style(ui.Animate(&ui.Transition{Animation: motionPane, Position: true, Size: true, Match: dmContactPillMatch{stickers: true}}))
				}
			}
			// Keep the glyph above the absolute selection background.
			ui.Row().Key("dm-sticker-tab-icon").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), centered).PassThrough(true).Children(content)
		})
	}
	remoteTab := func(group music.StickerGroup, favorites bool) {
		id, name := group.ID, privateStickerGroupName(group)
		type cover struct {
			pic    *ui.Bitmap
			detail string
		}
		by(func() cover {
			if favorites {
				return cover{}
			}
			pic, note := a.privateStickerTabBitmap(id)
			return cover{pic, note}
		}, func(c cover) {
			bmp, hint := c.pic, name
			if c.detail != "" {
				hint += " · " + c.detail
			}
			tab := tabButton(id, name, hint)
			tabContent(tab, !p.emoji && !p.smallEmoji && !p.classic && id == p.group, func() {
				if favorites {
					ui.Icon(iconHeart).Style(s.Width(22), s.Height(22), s.TextColor(ink.text))
				} else if bmp != nil {
					ui.Image(bmp).Style(s.Width(26), s.Height(26))
				} else {
					ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.Background(ink.hover), s.BorderWidth(1), s.BorderColor(ink.muted))
				}
			})
			if p.open {
				tab.OnClick(func() {
					p.emoji, p.smallEmoji, p.classic = false, false, false
					if p.group != id {
						a.selectPrivateStickerGroup(id)
					}
				})
			}
		})
	}
	tabs := func() {
		emoji := tabButton("local-emoji", "Emoji 分类", "Emoji")
		tabContent(emoji, p.emoji, func() { ui.Icon(iconPrivateSmile).Style(s.Width(22), s.Height(22), s.TextColor(ink.text)) })
		if p.open {
			emoji.OnClick(func() { p.emoji, p.smallEmoji, p.classic = true, false, false })
		}
		for _, group := range p.groups {
			if privateFavoriteStickerGroup(group.ID) {
				remoteTab(group, true)
			}
		}
		small := tabButton("local-small-emoji", privateSmallEmojiTitle, privateSmallEmojiTitle)
		tabContent(small, p.smallEmoji, func() {
			if len(a.dm.emoji.small) == 0 {
				ui.Text("多").Style(s.FontSize(16), s.FontWeight(600))
				return
			}
			marker := a.dm.emoji.small[0]
			by(func() *ui.Bitmap {
				if p.open {
					return a.privateSmallEmojiBitmap(marker)
				}
				return bitmap(a.art.peek(a.dm.emoji.urls[marker]))
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Style(s.Width(26), s.Height(26))
				} else {
					ui.Text("多").Style(s.FontSize(16), s.FontWeight(600), s.SingleLine(true))
				}
			})
		})
		if p.open {
			small.OnClick(func() { p.emoji, p.smallEmoji, p.classic = false, true, false })
		}
		classic := tabButton("local-classic-emoji", privateClassicEmojiTitle, privateClassicEmojiTitle)
		tabContent(classic, p.classic, func() {
			if len(a.dm.emoji.classic) == 0 {
				ui.Text("经典").Style(s.FontSize(11), s.FontWeight(600))
				return
			}
			marker := a.dm.emoji.classic[0]
			// Only a picture already loaded: the tab alone never asks for one.
			by(func() *ui.Bitmap { return bitmap(a.art.peek(a.dm.emoji.urls[marker])) }, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Style(s.Width(21), s.Height(21))
				} else {
					ui.Text("经典").Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true))
				}
			})
		})
		if p.open {
			classic.OnClick(func() { p.emoji, p.smallEmoji, p.classic = false, false, true })
		}
		for _, group := range p.groups {
			if !privateFavoriteStickerGroup(group.ID) {
				remoteTab(group, false)
			}
		}
	}
	if (len(p.groups)+3)*size+(len(p.groups)+2)*gap <= width {
		ui.Row().Key("sticker-groups").Style(s.Height(size), s.Shrink(0), s.Gap(gap), s.Justify(s.Start)).Children(tabs)
	} else {
		// Kept as a chosen tab makes them anew.
		if p.tabsScroll == nil {
			p.tabsScroll = ui.NewScrollState()
		}
		// Its bar runs in the panel's own margin, under the tabs.
		ui.ScrollView().TrackScroll(p.tabsScroll).Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX)).Key("sticker-groups").Style(s.Height(size+barLane), s.MarginBottom(-barLane), s.Shrink(0), s.Gap(gap), s.Justify(s.Start)).Children(tabs)
	}
}

func (a *app) privateStickerTabBitmap(id string) (*ui.Bitmap, string) {
	page, visited := a.dm.stickers.pages[id]
	if !visited {
		return nil, "封面等待贴图加载"
	}
	for _, sticker := range page.Items {
		// The page may outlive its artwork in the shared cache.
		art, _ := a.privateStickerArtwork(sticker, false)
		if bmp := bitmap(art); bmp != nil {
			return bmp, ""
		}
		if art == nil {
			return nil, "封面等待贴图加载"
		}
	}
	return nil, "封面暂不可用"
}

func (a *app) privateStickerArtwork(sticker music.Sticker, animate bool) (*artwork, string) {
	src := sticker.URL
	art := a.privateStickerGet(src, animate)
	if art != nil && art.failed && sticker.AlternateURL != "" {
		src = sticker.AlternateURL
		art = a.privateStickerGet(src, animate)
	}
	return art, src
}

// privateStickerGet asks the cover cache for a sticker and notes it, so
// that closing the messages lets go of every sticker they loaded.
func (a *app) privateStickerGet(src string, animate bool) *artwork {
	key := src
	if animate {
		key += "#sticker" // as getArtwork keys it
	}
	if a.dm.stickerArt == nil {
		a.dm.stickerArt = map[string]bool{}
	}
	a.dm.stickerArt[key] = true
	return a.art.getSticker(src, animate)
}

// Return the same official image URL the picker is showing.
func (a *app) privateStickerImage(sticker music.Sticker, size float32, animate bool) func() string {
	type image struct {
		pic    *ui.Bitmap
		art    *artwork
		src    string
		failed bool
		motion bool
	}
	state := ui.NewMemo(now(func() image {
		art, src := a.privateStickerArtwork(sticker, animate)
		failed := art != nil && art.failed
		if failed {
			src = ""
		}
		return image{bitmap(art), art, src, failed, a.motion != motionOff}
	}))
	label := "表情"
	if sticker.Name != "" {
		label += "：" + sticker.Name
	}
	// Only history fades in; a thumbnail shows at once, with nothing moving.
	in := nArtIn(func() bool { return animate && state.Get().pic != nil })
	ui.DynamicOn(state.Get, func(v image) {
		if !animate && v.pic != nil {
			ui.Image(v.pic).Key("sticker-image").Style(square(size)).Label(label)
			return
		}
		box := ui.Box().Key("sticker-image").Style(square(size), centered, s.Radius(8)).Role(ui.RoleImage).Label(label)
		if v.pic == nil {
			box.Style(s.Background(pal.hover))
			if v.failed {
				box.Role(ui.RoleGroup).Label("图片加载失败").Children(func() { ui.Text("加载失败").Style(s.FontSize(10), s.TextColor(pal.muted)) })
			}
			return
		}
		shown := func() float32 {
			if !v.motion {
				return 1
			}
			return in.Get()
		}
		box.Style(s.Background(now(func() s.Color { return a.pal.hover.Alpha(1 - shown()) }))).Children(func() {
			if animate && v.art.sticker != nil && v.motion {
				ui.Box().Style(square(size), ui.LiveOpacity(shown)).Draw(v.art.sticker.paint)
			} else {
				ui.Image(v.pic).Style(square(size), ui.LiveOpacity(shown))
			}
		})
	})
	return func() string { return state.Get().src }
}

// Use the server history row for a sent sticker, so it only enters once.
func (a *app) sendPrivateSticker(chat *privateChat, sticker music.Sticker, at time.Time) {
	d := &a.dm
	id := chat.user.ID
	if !d.open || d.selected != id || chat.sending {
		return
	}
	d.stickers.open, chat.sending = false, true
	account, epoch, client := a.accountGen, d.epoch, d.client
	ctx, cancel := d.sendContext()
	go func() {
		defer cancel()
		err := client.Send(ctx, id, music.Outgoing{Kind: "sticker", Sticker: &sticker})
		a.post(func() { a.privateStickerAnswered(account, epoch, id, err) })
	}()
}

func (a *app) privateStickerAnswered(account, epoch int, id string, err error) {
	if !a.privateRequestCurrent(account, epoch) {
		a.privateSentClosed(account, id, err)
		return
	}
	chat := a.dm.chats[id]
	chat.sending = false
	if err != nil {
		if !privateSendUncertain(err) {
			a.toast = "表情发送失败"
			return
		}
		a.toast = "表情发送结果待确认，请勿重复发送"
	}
	a.refreshPrivateAfterSend(chat)
}
