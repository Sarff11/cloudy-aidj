package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

func (a *app) privateMessagesPanel() {
	d := &a.dm
	p := &d.presentation
	win := ui.Current().Size()
	ink := a.inkOn(false)
	// open is the dialog's: cleared by Escape or a press outside, the panel
	// follows. Here rather than in the dialog, which with motion off is gone
	// as soon as it is cleared.
	open, was := d.open, d.open
	rev := here().rev
	ui.Effect(func() {
		rev.Get()
		if d.open != was {
			open, was = d.open, d.open
		} else if !open && d.open {
			a.requestPrivateClose()
		}
	})
	a.dialogOf("private-messages", .3, &open, func(panel ui.Element, come *dialogCome) {
		d.shown = true
		ui.OnCleanup(func() {
			*p = privatePresentation{}
			d.shown = false
			a.art.letGo(d.stickerArt)
			d.stickerArt = nil
			a.releaseSoon()
		})
		rev := here().rev
		ui.Effect(func() {
			rev.Get()
			was := *p
			p.admit(a.redraw, come.at(), d.open, a.motion)
			if *p != was {
				a.redraw()
			}
		})
		panel.Label("私信").Style(s.Width(func() float32 { return min(940, win.Get().Width-48) }), s.Height(func() float32 { return max(win.Get().Height-72, 320) }), s.TextColor(ink.text))
		a.privateMessagePane(panel, func() {
			when(func() bool { return p.contents }, func() {
				ui.Column().Key("dm-visible-content").Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Row().Style(s.Height(68), s.Padding(0, 20, 0, 34), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text("私信").Style(s.FontSize(20), s.FontWeight(700))
						ui.Box().Style(s.Grow(1))
						iconButton(iconX, 16, ink.muted, "关闭私信").Key("close-dm").OnClick(a.requestPrivateClose)
					})
					when(func() bool { return a.profile == nil }, func() {
						ui.Column().Style(s.Grow(1), centered, s.Gap(16)).Children(func() {
							ui.Text("登录后查看私信").Style(s.TextColor(ink.muted))
							primaryButton("登录", nil).OnClick(a.openLogin)
						})
					}, func() {
						ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
							a.privateContacts(func() float32 { return min(264, (win.Get().Width-48)*.34) })
							ui.Box().Style(s.Width(.5), s.Background(ink.line))
							when(func() bool { return p.chat || d.selected == "" }, func() {
								by(func() *privateChat { return d.chats[d.selected] }, func(*privateChat) { a.privateChatBody() })
							}, func() { ui.Box().Key("dm-chat-wait").Style(s.Grow(1), s.MinWidth(0)) })
						})
					})
				})
			})
		})
	})
}

func (a *app) privateContacts(width func() float32) {
	d := &a.dm
	ink := a.inkOn(false)
	ui.Column().Key("dm-contacts").Style(s.Width(width), s.Shrink(0), s.Padding(2, 4, 16, 22), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Height(36), s.Margin(0, 10, 0, 0), s.Padding(0, 12), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
			ui.Icon(iconSearch).Style(s.Width(15), s.Height(15), s.TextColor(ink.muted))
			ui.TextInputBase(a.typed(func() *string { return &d.query })).Placeholder("搜索会话").Key("dm-query").Ref(&d.searchBox).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13)).Label("搜索会话")
		})
		scroll := ui.ScrollView().Key("dm-contact-list").Style(s.Grow(1), s.MinHeight(0), s.Padding(0, barLane, 0, 0), s.MarginRight(10-barLane), s.Gap(4)).Label("私信会话列表")
		if d.listScroll == nil {
			d.listScroll = ui.NewScrollState()
		}
		scroll.TrackScroll(d.listScroll)
		scroll.Children(func() {
			query := now(func() string { return strings.ToLower(strings.TrimSpace(d.query)) })
			ids := ui.NewMemoFunc(now(func() []string {
				var list []string
				for _, item := range d.contacts {
					if strings.Contains(strings.ToLower(privateDisplayName(item.User.Name)), query()) {
						list = append(list, item.User.ID)
					}
				}
				return list
			}), slices.Equal[[]string])
			rows := map[string]ui.Element{}
			// A row stays while its conversation does, and its avatar with it.
			ui.For(ids.Get, func(id string) string { return id }, func(id string) {
				contact := now(func() music.Conversation {
					for _, item := range d.contacts {
						if item.User.ID == id {
							return item
						}
					}
					return music.Conversation{}
				})
				name := func() string { return privateDisplayName(contact().User.Name) }
				row := ui.ButtonBase().Key(id).Style(s.Padding(10, 8), s.Radius(14), s.Gap(10), s.Align(s.Center)).FocusRing(false).Label(func() string { return "会话：" + name() }).Style(s.BorderWidth(0.5), s.BorderColor(s.Transparent))
				rows[id] = row
				ui.OnCleanup(func() { delete(rows, id) })
				selected := now(func() bool { return d.selected == id })
				hover := hovering(row)
				row.Style(s.When(func() bool { return !selected() && hover.Get() }, s.Background(ink.hover)))
				key := privateMessageIdentity{id: id}
				a.privateEntranceStyle(row, d.contactsIn.progress(key, a.motion), 8)
				row.Children(func() {
					ui.Show(selected, func() {
						pill := ui.Box().Key("dm-contact-pill").PassThrough(true).Style(fills, s.Radius(14), s.Background(ink.hover), s.BorderWidth(.5), s.BorderColor(ink.line))
						if a.motion == motionFull {
							pill.Style(ui.Animate(&ui.Transition{Animation: motionPane, Match: dmContactPillMatch{}, Position: true, Size: true}))
						}
					})
					visible := ui.NewSignal(false)
					ui.AfterFrame(func() { visible.Set(privateVisible(row, scroll)) })
					a.privateAvatar(func() music.User { return contact().User }, 38, ink.hover, visible.Get)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
						ui.Text(func() string { return contact().Summary }).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
						when(func() bool { return contact().Time > 0 }, func() {
							ui.Text(func() string { return privateMessageTime(contact().Time) }).Style(s.FontSize(10.5), s.TextColor(ink.faint))
						})
					})
					privateUnreadBadge(func() int {
						if chat := d.chats[id]; chat != nil {
							return chat.unread
						}
						return 0
					}, just("会话未读私信"))
				})
				row.OnClick(func() { a.selectPrivateChat(contact().User) })
			})
			ui.AfterFrame(func() {
				if !d.contactsIn.pending && d.contactsIn.query == query() {
					return
				}
				var keys []privateMessageIdentity
				ready := scroll.LayoutBounds().H > 0
				for _, id := range ids.Get() {
					row, made := rows[id]
					ready = ready && made && row.LayoutBounds().H > 0
					if made && privateVisible(row, scroll) {
						keys = append(keys, privateMessageIdentity{id: id})
					}
				}
				was := d.contactsIn.pending
				a.preparePrivateContactsIn(query(), keys, ready)
				if was && !d.contactsIn.pending {
					a.redraw()
				}
			})
			when(func() bool { return d.err != "" }, func() {
				ui.Text(now(func() string { return d.err })).Style(s.FontSize(12), s.TextColor(ink.muted), s.LineHeight(1.4))
				textLink("重试会话", ink.text).Key("dm-list-retry").Disabled(now(func() bool { return d.loading })).OnClick(func() { a.loadPrivateContacts(false) })
			}, func() {
				when(func() bool { return d.loaded && len(ids.Get()) == 0 }, func() {
					ui.Text(now(func() string {
						if query() != "" {
							return "没有匹配的会话"
						}
						return "暂无私信"
					})).Style(s.FontSize(12), s.TextColor(ink.muted))
				})
			})
			when(func() bool { return d.more }, func() {
				textLink("更多会话", ink.text).Key("dm-more-contacts").Disabled(now(func() bool { return d.loading })).OnClick(func() { a.loadPrivateContacts(true) })
			})
		})
	})
}

func privateVisible(row, scroll ui.Element) bool {
	r, v := row.LayoutBounds(), scroll.LayoutBounds()
	return v.H > 0 && r.H > 0 && r.Y < v.Y+v.H && r.Y+r.H > v.Y
}

func (a *app) privateChatBody() {
	d := &a.dm
	ink := a.inkOn(false)
	chat := d.chats[d.selected]
	ui.Column().Key("dm-body").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 24, 20, 20), s.Gap(12)).Children(func() {
		if chat == nil {
			ui.Column().Style(s.Grow(1), centered).Children(func() { ui.Text("选择一个会话开始聊天").Style(s.FontSize(14), s.TextColor(ink.muted)) })
			return
		}
		// Out into the margin, for the bar of the messages to run beside them.
		ui.Column().Key("dm-viewport").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.MarginRight(-barLane), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Key(chat.user.ID).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(12)).Children(func() { a.privateChatContent(chat) })
		})
		c := ui.Current()
		draft := a.typed(func() *string { return &chat.draft })
		composer := ui.TextAreaBase(draft).Placeholder("输入消息")
		d.composer = composer
		ui.OnCleanup(func() {
			if d.composer == composer {
				d.composer = nil
			}
		})
		composer.Key("dm-compose-" + chat.user.ID).Label("私信内容").FocusRing(false).Style(s.Dynamic(func() s.Attr {
			t := c.Theme()
			return s.Of(s.Padding(t.Space(1.5), t.Space(2.5)), s.Height(80), s.MinHeight(t.Space(20)), s.Radius(14), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border), s.FontSize(13))
		}))
		// After the frame, when the field has the draft with the face in it:
		// set sooner, the caret is held within the draft before it.
		ui.AfterFrame(func() {
			if caret := d.stickers.emojiCaret; caret != nil {
				composer.SetTextSelection(*caret, *caret)
				d.stickers.emojiCaret = nil
			}
		})
		composer.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if !composer.Composing() {
				chat.draft = k.Text()
				a.sendPrivateMessage(time.Now())
				if chat.draft == "" {
					k.SetText("")
				}
			}
			return true
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			a.privateStickerButton(chat, ink)
			ui.Text(now(func() string {
				return fmt.Sprintf("%d / 1000 · Enter 发送 · Shift+Enter 换行", len([]rune(chat.draft)))
			})).Style(s.FontSize(10.5), s.TextColor(ink.faint), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			primaryButton("发送", nil).Key("dm-send").Disabled(now(func() bool {
				return chat.sending || strings.TrimSpace(chat.draft) == "" || len([]rune(chat.draft)) > 1000
			})).OnClick(func() { a.sendPrivateMessage(c.Now()); composer.Focus() })
		})
	})
}

func (a *app) privateChatContent(chat *privateChat) {
	ink := a.inkOn(false)
	loading := now(func() bool { return chat.loading })
	ui.Row().Style(s.Height(46), s.PaddingRight(barLane), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.privateAvatar(func() music.User { return chat.user }, 36, ink.hover, just(true))
		ui.Text(now(func() string { return privateDisplayName(chat.user.Name) })).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		when(func() bool { return chat.unread > 0 || chat.hasNewTail }, func() {
			textLink("有新消息", pal.accent).Key("dm-new-messages").OnClick(func() { chat.history.ScrollTo(len(chat.historyRows)-1, s.End) })
		})
		textLink("查看主页", ink.muted).Key("dm-profile").OnClick(func() {
			id := chat.user.ID
			a.closePrivateMessages()
			a.open(route{page: pageUser, ref: accountRef(id)})
		})
		iconButton(iconRefresh, 15, ink.muted, "刷新消息").Key("dm-refresh-history").Disabled(loading).Tooltip(now(func() string { return chat.err })).OnClick(func() { a.loadPrivateHistory(false) })
	})
	entries := ui.NewMemoFunc(now(func() []privateHistoryEntry { chat.prepareHistoryRows(); return chat.historyRows }), func(a, b []privateHistoryEntry) bool { return sliceID(a) == sliceID(b) })
	list := ui.List(entries, func(entry privateHistoryEntry) privateHistoryKey { return entry.key }, func(entry privateHistoryEntry, item ui.ListRow) {
		switch entry.key.kind {
		case privateHistoryOlder:
			textLink("加载更早消息", ink.muted).Key("dm-older").Disabled(loading).OnClick(func() { a.loadPrivateHistory(true) })
		case privateHistoryTime:
			ui.Text(privateMessageTime(entry.time)).Style(s.FontSize(11), s.TextColor(ink.faint), s.TextAlign(s.Center))
		case privateHistoryError:
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text(now(func() string { return chat.err })).Style(s.FontSize(12), s.TextColor(ink.muted))
				textLink("重试消息", ink.text).Key("dm-history-retry").Disabled(loading).OnClick(func() { a.loadPrivateHistory(false) })
			})
		case privateHistoryEmpty:
			ui.Text("暂无消息").Style(s.FontSize(13), s.TextColor(ink.muted))
		case privateHistoryEnd:
			ui.Box().Style(s.Height(1))
		case privateHistoryOutgoing:
			a.privateOutgoingRow(entry.outgoing, &chat.history)
		case privateHistoryMessage:
			msg := chat.messages[entry.message]
			own := a.profile != nil && msg.From.ID == a.profile.ID
			row := ui.Row().Key(entry.key.message).Style(s.Align(s.Start))
			a.privateMessageMotion(row, chat, msg)
			row.Children(func() {
				if own {
					ui.Box().Style(s.Grow(1))
				}
				if sticker := msg.Sticker; sticker != nil {
					a.privateStickerImage(*sticker, 112, true)
				} else {
					a.privateMessageBubble(msg, own)
				}
				if !own {
					ui.Box().Style(s.Grow(1))
				}
			})
		}
	}).Label("私信消息列表").Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(4, barLane, 4, 0), s.When(now(func() bool { return a.dm.messagesIn.pending && (len(chat.messages) > 0 || len(chat.outgoing) > 0) }), s.Opacity(0))).FollowEnd()
	list.Key("dm-history-" + chat.user.ID)
	if a.motion == motionFull {
		list.FollowAnimation(privateHistoryFollow)
	}
	chat.history = privateHistoryList{trackListAt: trackListAt{visible: func() (int, int) { first, last := list.Visible(); return first, last - 1 }, scrollTo: list.ScrollTo}, end: list.AtEnd, viewport: list.Element}
	ui.OnCleanup(func() { chat.history = privateHistoryList{} })
	rev := here().rev
	ui.Effect(func() {
		rev.Get()
		entries.Get()
		if chat.bottom {
			list.ScrollToEnd()
		}
	})
	ui.AfterFrame(func() {
		if !a.dm.open || a.dm.chats[a.dm.selected] != chat {
			return
		}
		pending := a.dm.messagesIn.pending
		a.preparePrivateMessagesIn(chat, true)
		if pending && !a.dm.messagesIn.pending {
			a.redraw()
		}
		if chat.bottom {
			// Again once laid out: before, the list knows only the rows it had.
			list.ScrollToEnd()
			chat.bottom = false
			a.redraw()
		}
		if chat.loaded && a.privateReading(chat.user.ID) && list.AtEnd() && (chat.unread > 0 || chat.hasNewTail) && a.privateChatReadReady(chat) {
			chat.clearPrivateUnread()
			a.redraw()
		}
		a.markPrivateRead(chat)
	})
}

func privateMessageTime(ms int64) string { return time.UnixMilli(ms).Format("01-02 15:04") }

func privateDisplayName(nickname string) string {
	if strings.TrimSpace(nickname) == "" {
		return "私信联系人"
	}
	return nickname
}
