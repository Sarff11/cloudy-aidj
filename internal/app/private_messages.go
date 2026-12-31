package app

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// privateMessageBackend is the account's Messages, held to the login that
// opened the pane.
type privateMessageBackend = music.Messages

// Freeze shared credentials for the pane when the source supports it.
func newPrivateMessageBackend() music.Messages {
	group := accountExtensions().Messages
	if m, ok := group.(interface{ ForSession() music.Messages }); ok {
		return m.ForSession()
	}
	return group
}

type privateChat struct {
	user                           music.User
	messages                       []music.PrivateMessage
	draft, err                     string
	loaded, loading, sending, more bool
	refreshSent, refreshingSent    bool
	admittingHistory               bool
	before                         int64
	gen                            int
	history                        privateHistoryList
	historyRows                    []privateHistoryEntry
	historyCount                   int
	bottom                         bool
	outgoing                       []*privateOutgoing
	nextOutgoing                   uint64
	activeOutgoing                 *privateOutgoing
	unread                         int
	contactAt                      int64 // Latest Conversations(0) snapshot time observed for this chat.
	serverUnreadAt                 int64 // Latest authoritative Conversations snapshot coverage time.
	readAt                         int64 // Latest locally read/confirmed message time (never bumped by incoming).
	gapUntil                       int64 // Unfetched history boundary between cached messages and newer arrivals.
	unreadEstimated                bool  // Local unread count includes unconfirmed History delta beyond serverUnreadAt.
	hasNewTail                     bool  // Observed loaded incoming message at/after tail while not reading at end.
	arriving                       map[privateMessageIdentity]*privateBubbleEntrance
	read                           privateReadState
}

// privateMessagesState is memory-only and is discarded at every account change.
type privateMessagesState struct {
	open, loaded, loading, more bool
	epoch                       int
	query, err                  string
	contacts                    []music.Conversation
	next, contactsOffset        int
	selected                    string // the user of the chat open, "" for none
	chats                       map[string]*privateChat
	media                       *privateMediaCache
	emoji                       messageEmoji
	play                        *privatePlayRequest
	contactsIn, messagesIn      privateRowEntrance
	searchBox                   ui.Element
	// listScroll is where the contacts are scrolled to, kept while closed.
	listScroll *ui.ScrollState
	composer   *ui.TextAreaElement
	stickers   privateStickerPicker
	client     privateMessageBackend
	ctx        context.Context
	cancel     context.CancelFunc
	// sends is what messages go out under, the account's and not the
	// panel's: one on its way as the panel closes still goes.
	sends        context.Context
	stopSends    context.CancelFunc
	presentation privatePresentation
	inbox        *privateInbox
	retryAt      time.Time
	failures     int
	rateLimits   int
	// shown is whether the panel was built: once its exit ends, what it
	// held is given back (releaseSoon).
	shown bool
	// stickerArt is the cover cache keys of the stickers shown, let go of
	// as the panel goes.
	stickerArt map[string]bool
}

func (a *app) resetPrivateMessages() {
	a.closePrivateMessages()
	if a.dm.stopSends != nil {
		a.dm.stopSends()
	}
	a.dm = privateMessagesState{}
}

func (a *app) closePrivateMessages() {
	d := &a.dm
	d.presentation = privatePresentation{}
	if !d.open {
		return
	}
	d.open = false
	a.stopPrivateInbox()
	// Keep fetched sticker pages until resetPrivateMessages clears the account.
	d.stickers = d.stickers.afterClose()
	d.epoch++
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.loading = false
	d.contactsIn, d.messagesIn = privateRowEntrance{}, privateRowEntrance{}
	for _, chat := range d.chats {
		clear(chat.arriving)
		chat.read.busy = false // The panel context cancels any in-flight read.
		chat.refreshSent = chat.refreshSent || chat.refreshingSent
		chat.refreshingSent = false
		chat.loading = false
		if chat.sending {
			chat.sending = false
			chat.activeOutgoing.fail(nil)
			chat.activeOutgoing = nil
			chat.refreshSent = true
		}
	}
}

// messageUser opens the chat with u, a user of the account's source.
func (a *app) messageUser(u music.User) {
	a.openPrivateMessages(&u)
}

func (a *app) openPrivateMessages(user *music.User) {
	if accountExtensions().Messages == nil {
		return
	}
	a.accountOpen = false
	a.settingsView.open = false
	if a.login.open {
		a.login.open = false
		a.login.gen++
	}
	d := &a.dm
	opening := !d.open
	if opening {
		d.open = true
		d.epoch++
		d.ctx, d.cancel = context.WithCancel(context.Background())
		d.loaded = false
		if !d.presentation.contents {
			d.contactsIn = privateRowEntrance{pending: true}
		}
		d.messagesIn = privateRowEntrance{pending: true}
	}
	if a.profile != nil {
		if d.client == nil {
			d.client = newPrivateMessageBackend()
		}
		if opening {
			a.startPrivateInbox()
			a.loadPrivateEmoji()
			a.preloadPrivateStickers()
		}
		if d.chats == nil {
			d.chats = map[string]*privateChat{}
		}
		if !d.loaded && !d.loading {
			a.loadPrivateContacts(false)
		}
		if user != nil && user.ID != "" && user.ID != a.profile.ID {
			a.selectPrivateChat(*user)
		}
		if chat := d.chats[d.selected]; opening && chat != nil {
			chat.bottom = true
			if !chat.loading {
				a.requestPrivateHistory(false, true)
			}
		}
	}
	a.showMain()
	a.redraw()
}

func (a *app) selectPrivateChat(user music.User) {
	d := &a.dm
	prevID := d.selected
	changed := prevID != user.ID
	chat := a.privateChatFor(user)
	if changed {
		d.stickers.open = false
		if previous := d.chats[prevID]; previous != nil {
			clear(previous.arriving)
		}
		if in := d.inbox; in != nil && prevID != "" {
			if in.pending != nil && in.pending.id == prevID {
				in.pending = nil
			}
			a.yieldPrivateInbox(prevID)
		}
		chat.bottom = true
		d.messagesIn = privateRowEntrance{pending: true}
	}
	d.selected = user.ID
	if (changed || !chat.loaded || chat.refreshSent) && !chat.loading {
		a.requestPrivateHistory(false, changed)
	} else if changed {
		a.schedulePrivateInbox(time.Now())
	}
}

func (a *app) privateRequestCurrent(account, epoch int) bool {
	return a.profile != nil && a.accountGen == account && a.dm.epoch == epoch && a.dm.open
}

func (a *app) loadPrivateContacts(older bool) {
	d := &a.dm
	if a.profile == nil || !d.open || d.client == nil || d.loading {
		return
	}
	offset := 0
	if older {
		if !d.more {
			return
		}
		offset = d.next
	}
	a.yieldPrivateInbox("")
	if offset == 0 {
		a.notePrivateContactsStart(time.Now())
	}
	d.loading = true
	d.contactsOffset = offset
	d.err = ""
	account, epoch, client, ctx := a.accountGen, d.epoch, d.client, d.ctx
	go func() {
		page, err := client.Conversations(ctx, offset)
		a.post(func() { a.privateContactsAnswered(account, epoch, offset, page, err) })
	}()
}

func (a *app) privateContactsAnswered(account, epoch, offset int, page music.ConversationsPage, err error) {
	if !a.privateRequestCurrent(account, epoch) {
		return
	}
	d := &a.dm
	d.loading = false
	now := time.Now()
	defer a.schedulePrivateInbox(now)
	if err != nil {
		a.recordPrivateBackoff(err, now)
		d.err = err.Error()
		return
	}
	a.clearPrivateBackoff(now)
	a.applyPrivateContactsSnapshot(offset, page.Items, false, now)
	d.loaded = true
	d.more = page.More && page.Next > offset
	d.next = page.Next
}

func (a *app) loadPrivateHistory(older bool) {
	a.requestPrivateHistory(older, false)
}

func (a *app) requestPrivateHistory(older, admission bool) {
	d := &a.dm
	chat := d.chats[d.selected]
	if a.profile == nil || !d.open || d.client == nil || chat == nil || chat.loading {
		return
	}
	before := int64(0)
	if older {
		if !chat.more {
			return
		}
		before = chat.before
	}
	a.yieldPrivateInbox(d.selected)
	chat.loading = true
	chat.admittingHistory = admission
	chat.refreshingSent = !older && chat.refreshSent
	if chat.refreshingSent {
		chat.refreshSent = false
	}
	if chat.err != "" {
		chat.historyRows = nil
	}
	chat.err = ""
	chat.gen++
	account, epoch, gen, id, client, ctx := a.accountGen, d.epoch, chat.gen, d.selected, d.client, d.ctx
	go func() {
		page, err := client.History(ctx, id, before)
		a.post(func() { a.privateHistoryAnswered(account, epoch, id, gen, before, page, err) })
	}()
}

func (a *app) privateHistoryAnswered(account, epoch int, id string, gen int, before int64, page music.HistoryPage, err error) {
	if !a.privateRequestCurrent(account, epoch) {
		return
	}
	chat := a.dm.chats[id]
	if chat == nil || chat.gen != gen {
		return
	}
	chat.loading = false
	now := time.Now()
	defer a.schedulePrivateInbox(now)
	afterSend := chat.refreshingSent && before == 0
	chat.refreshingSent = false
	if err != nil {
		a.recordPrivateBackoff(err, now)
		chat.err = err.Error()
		chat.historyRows = nil
		if afterSend {
			chat.refreshSent = true
			if a.dm.selected == id {
				a.toast = "消息刷新失败，请稍后重试"
			}
		}
		return
	}
	a.clearPrivateBackoff(now)
	if len(chat.messages) == 0 && len(chat.outgoing) == 0 {
		// Loading can have cached rows without the empty state.
		chat.historyRows = nil
	}
	after := int64(-1)
	if before == 0 {
		if in := a.dm.inbox; in != nil && in.pending != nil && in.pending.id == id {
			after = in.pending.after
		}
		if afterSend && page.Authoritative && privateMessagesTailTime(page.Items) < privateMessagesTailTime(chat.messages) {
			page.Authoritative = false
			page.Exhausted = false
		}
	}
	a.applyPrivateHistory(id, before, page, !chat.admittingHistory, after, false)
	if before == 0 {
		if in := a.dm.inbox; in != nil && in.pending != nil && in.pending.id == id &&
			privateMessagesTailTime(chat.messages) >= chat.contactAt {
			in.pending = nil
		}
	}
}

// All history sources share the existing server collection and native list.
// A nonnegative after enables bounded local unread fallback beyond serverUnreadAt.
func (a *app) updatePrivateHistory(id string, before int64, page music.HistoryPage, incremental bool, after int64) bool {
	return a.applyPrivateHistory(id, before, page, incremental, after, false)
}

func (a *app) applyPrivateHistory(id string, before int64, page music.HistoryPage, incremental bool, after int64, fromAuto bool) bool {
	chat := a.dm.chats[id]
	initial := !chat.loaded
	known := make(map[privateMessageIdentity]bool, len(chat.messages))
	for _, msg := range chat.messages {
		known[privateMessageID(msg)] = true
	}
	selfID := ""
	if a.profile != nil {
		selfID = a.profile.ID
	}
	oldCount := len(chat.messages)
	var oldTail music.PrivateMessage
	if oldCount > 0 {
		oldTail = chat.messages[oldCount-1]
	}
	if before == 0 && page.Authoritative {
		pageTail := privateMessagesTailTime(page.Items)
		lagging := (fromAuto && (pageTail < chat.contactAt || (chat.gapUntil > 0 && pageTail < oldTail.Time))) ||
			(!fromAuto && chat.contactAt > oldTail.Time && pageTail < chat.contactAt)
		if lagging {
			page.Authoritative = false
			page.Exhausted = false
		}
	}
	wasUnread := chat.unread
	authoritative := before == 0 && page.Authoritative && (!page.More || page.Before > 0)
	var gapTarget int64
	if before == 0 && page.Before > 0 {
		incomplete := page.More || (!authoritative && !page.Exhausted)
		if incomplete {
			if oldCount > 0 && oldTail.Time > 0 && page.Before > oldTail.Time {
				gapTarget = oldTail.Time
			} else if oldCount == 0 && after > 0 && page.Before > after && page.More {
				gapTarget = after
			}
		}
	}
	nextGapUntil := chat.gapUntil
	if gapTarget > 0 {
		if nextGapUntil == 0 || gapTarget < nextGapUntil {
			nextGapUntil = gapTarget
		}
	} else if nextGapUntil > 0 {
		if before == 0 {
			if authoritative && !page.More || page.Before > 0 && page.Before <= nextGapUntil {
				nextGapUntil = 0
			}
		} else {
			progressed := page.Before > 0 && page.Before < before
			if progressed && (page.Before <= nextGapUntil || page.Exhausted) {
				nextGapUntil = 0
			}
		}
	}
	reading := a.privateReading(id) && chat.history.AtEnd() && nextGapUntil == 0
	if after >= 0 {
		after = max(after, chat.serverUnreadAt)
	}
	newUnread := 0
	newTailIncoming := false
	live := incremental && before == 0 && !initial && a.dm.open && a.dm.selected == id
	var arrivals []privateMessageIdentity
	for _, msg := range page.Items {
		key := privateMessageID(msg)
		if known[key] {
			continue
		}
		known[key] = true
		if live {
			arrivals = append(arrivals, key)
		}
		isPeerIncoming := msg.From.ID != "" && msg.From.ID != selfID
		if before == 0 && isPeerIncoming {
			atOrAfterTail := oldCount == 0 || msg.Time >= oldTail.Time
			if live && !reading && atOrAfterTail {
				newTailIncoming = true
			}
			if after >= 0 && !reading {
				sameMsUncounted := oldCount > 0 && msg.Time == after && msg.Time >= oldTail.Time && wasUnread == 0
				if msg.Time > after || sameMsUncounted {
					newUnread++
				}
			}
		}
	}
	removed, tailRemoved := chat.mergePrivateMessages(page, authoritative)
	changed := initial || removed || oldCount != len(chat.messages)
	if before == 0 {
		if tailRemoved {
			a.refreshPrivateDeletedPreview(chat, oldTail)
		}
		changed = chat.reconcileOutgoing(selfID) || changed
		if initial {
			chat.bottom = true
		}
	}
	chat.loaded = true
	gap := before == 0 && gapTarget > 0 && oldCount > 0
	if before > 0 {
		progressed := page.Before > 0 && page.Before < before
		if progressed {
			more := page.More || nextGapUntil > 0
			changed = changed || chat.more != more || chat.before != page.Before
			chat.more = more
			chat.before = page.Before
		} else if nextGapUntil == 0 {
			changed = changed || chat.more
			chat.more = false
		}
	} else if initial || oldCount == 0 || gap || authoritative && !page.More {
		more := (page.More || gap) && page.Before > 0
		changed = changed || chat.more != more
		chat.more = more
		chat.before = page.Before
	}
	changed = changed || chat.gapUntil != nextGapUntil
	chat.gapUntil = nextGapUntil
	if changed {
		chat.historyRows = nil
	}
	if len(arrivals) > 0 {
		var aliases map[privateMessageIdentity]*privateOutgoing
		if len(chat.outgoing) > 0 {
			aliases = chat.outgoingAliases()
		}
		for _, key := range arrivals {
			if aliases[key] == nil {
				if chat.arriving == nil {
					chat.arriving = make(map[privateMessageIdentity]*privateBubbleEntrance)
				}
				chat.arriving[key] = &privateBubbleEntrance{}
			}
		}
	}
	if newTailIncoming && !chat.hasNewTail {
		chat.hasNewTail = true
		changed = true
	}
	if newUnread > 0 {
		chat.unread += min(newUnread, math.MaxInt-chat.unread)
		chat.unreadEstimated = true
		a.notifyPrivateIncoming(id)
		changed = true
	}
	return changed
}

func (chat *privateChat) mergePrivateMessages(page music.HistoryPage, authoritative bool) (removed, tailRemoved bool) {
	old := chat.messages
	var result []music.PrivateMessage
	if authoritative && len(old) > 0 {
		present := make(map[privateMessageIdentity]bool, len(page.Items))
		for _, msg := range page.Items {
			present[privateMessageID(msg)] = true
		}
		result = make([]music.PrivateMessage, 0, len(old))
		for i, msg := range old {
			key := privateMessageID(msg)
			// The cursor is the newest page's oldest time. Other messages at
			// that exact time can be on the next page.
			if present[key] || page.More && msg.Time <= page.Before {
				result = append(result, msg)
			} else {
				tailRemoved = i == len(old)-1
				delete(chat.arriving, key)
			}
		}
		removed = len(result) != len(old)
	} else {
		result = append(result, old...)
	}
	for _, msg := range page.Items {
		found := false
		for _, prior := range result {
			if (msg.ID != "" && prior.ID == msg.ID) || (msg.ID == "" && prior.ID == "" && msg.Time == prior.Time && msg.From.ID == prior.From.ID && msg.Key == prior.Key) {
				found = true
				break
			}
		}
		if !found {
			result = append(result, msg)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Time == result[j].Time {
			return cmpID(result[i].ID, result[j].ID) < 0
		}
		return result[i].Time < result[j].Time
	})
	chat.messages = result
	return removed, tailRemoved
}

func (a *app) refreshPrivateDeletedPreview(chat *privateChat, oldTail music.PrivateMessage) {
	newTailTime, newTailSummary := int64(0), ""
	if n := len(chat.messages); n > 0 {
		latest := chat.messages[n-1]
		newTailTime, newTailSummary = latest.Time, privateSummary(latest)
	}
	rolledBack := len(chat.messages) == 0 || newTailTime < oldTail.Time
	if rolledBack {
		if chat.serverUnreadAt == oldTail.Time {
			chat.serverUnreadAt = newTailTime
		}
		if chat.contactAt == oldTail.Time {
			chat.contactAt = newTailTime
		}
	}
	for i := range a.dm.contacts {
		item := &a.dm.contacts[i]
		// A conversation snapshot may already refer to something newer.
		if item.User.ID != chat.user.ID || item.Time != oldTail.Time {
			continue
		}
		if !rolledBack && item.Summary != privateSummary(oldTail) {
			continue
		}
		item.Time, item.Summary = newTailTime, newTailSummary
		sort.SliceStable(a.dm.contacts, func(i, j int) bool { return a.dm.contacts[i].Time > a.dm.contacts[j].Time })
		return
	}
}

// privateSendTime is how long a message may take to go.
const privateSendTime = 30 * time.Second

// sendContext is one message's, until the account changes.
func (d *privateMessagesState) sendContext() (context.Context, context.CancelFunc) {
	if d.sends == nil {
		d.sends, d.stopSends = context.WithCancel(context.Background())
	}
	return context.WithTimeout(d.sends, privateSendTime)
}

func (a *app) sendPrivateMessage(at time.Time) {
	d := &a.dm
	chat := d.chats[d.selected]
	if a.profile == nil || !d.open || d.client == nil || chat == nil || chat.sending || strings.TrimSpace(chat.draft) == "" || len([]rune(chat.draft)) > 1000 {
		return
	}
	chat.sending = true
	d.messagesIn = privateRowEntrance{}
	account, epoch, id, text, client := a.accountGen, d.epoch, d.selected, chat.draft, d.client
	ctx, cancel := d.sendContext()
	out := chat.addOutgoing(text, at, a.profile.ID)
	if !chat.bottom && !chat.history.AtEnd() {
		out.entrance.done = true
	}
	chat.activeOutgoing = out
	chat.draft = ""
	go func() {
		defer cancel()
		err := client.Send(ctx, id, music.Outgoing{Kind: "text", Text: text})
		a.post(func() { a.privateSendAnswered(account, epoch, id, out.key, err) })
	}()
}

func (a *app) privateSendAnswered(account, epoch int, id string, key uint64, err error) {
	chat := a.dm.chats[id]
	if !a.privateRequestCurrent(account, epoch) {
		if chat := a.privateSentClosed(account, id, err); chat != nil && err != nil && !privateSendUncertain(err) {
			for _, out := range chat.outgoing {
				if out.key == key && out.confirmed == nil {
					out.uncertain, out.detail = false, privateSendFailure(err)
				}
			}
		}
		return
	}
	if chat == nil || chat.activeOutgoing == nil || chat.activeOutgoing.key != key {
		return
	}
	chat.sending = false
	out := chat.activeOutgoing
	chat.activeOutgoing = nil
	if err != nil {
		out.fail(err)
		if !out.uncertain {
			return
		}
	}
	// ACK has no message ID. Only unique server history may reconcile the local row.
	a.refreshPrivateAfterSend(chat)
}

// privateSentClosed takes the answer to a message whose panel was closed
// meanwhile, and gives its chat, if it is still this account's: what came of
// it is looked up in a panel open again, and a failure said without one.
func (a *app) privateSentClosed(account int, id string, err error) *privateChat {
	chat := a.dm.chats[id]
	if a.profile == nil || a.accountGen != account || chat == nil {
		return nil
	}
	switch {
	case a.dm.open:
		a.refreshPrivateAfterSend(chat)
	case err == nil:
	case privateSendUncertain(err):
		a.say("dm", "发给「"+chat.user.Name+"」的私信可能没有发出，请打开私信看看")
	default:
		a.say("dm", "发给「"+chat.user.Name+"」的私信没有发出")
	}
	return chat
}

// A lost response (including a stopped VM) says nothing about delivery.
func privateSendUncertain(err error) bool {
	return !errors.Is(err, music.ErrSendRejected) && !errors.Is(err, music.ErrRateLimited) &&
		!errors.Is(err, music.ErrSignIn) && !errors.Is(err, music.ErrUnsupported) && !errors.Is(err, music.ErrUnavailable)
}

func (a *app) refreshPrivateAfterSend(chat *privateChat) {
	chat.refreshSent = true
	chat.loading = false
	chat.gen++ // supersede every pre-send history request, including another chat
	if a.dm.selected == chat.user.ID {
		a.loadPrivateHistory(false)
	} else {
		a.schedulePrivateInbox(time.Now())
	}
}

type privateHistoryList struct {
	trackListAt
	end      func() bool
	viewport ui.Element
}

func (l privateHistoryList) AtEnd() bool { return l.end == nil || l.end() }
