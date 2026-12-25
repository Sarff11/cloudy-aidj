package app

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

type privateSendCall struct {
	id   int64
	text string
}
type fakePrivateMessages struct{ sent chan privateSendCall }

func (f *fakePrivateMessages) Conversations(context.Context, int) (music.ConversationsPage, error) {
	return music.ConversationsPage{}, nil
}
func (f *fakePrivateMessages) History(context.Context, string, int64) (music.HistoryPage, error) {
	return music.HistoryPage{}, nil
}
func (f *fakePrivateMessages) Send(_ context.Context, id string, m music.Outgoing) error {
	if m.Kind == "text" {
		f.sent <- privateSendCall{nid(id), m.Text}
	}
	return nil
}

func (f *fakePrivateMessages) Read(context.Context, string) error { return nil }

func (f *fakePrivateMessages) StickerGroups(context.Context) ([]music.StickerGroup, error) {
	return nil, nil
}
func (f *fakePrivateMessages) StickerPage(context.Context, string, string) (music.StickerPage, error) {
	return music.StickerPage{}, nil
}
func (f *fakePrivateMessages) Emoji(context.Context) ([]music.SmallEmoji, error) { return nil, nil }

func privateTestApp(t *testing.T) (*app, *fakePrivateMessages) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.profile = &music.Account{ID: "90001", Name: "演示账号"}
	f := &fakePrivateMessages{sent: make(chan privateSendCall, 8)}
	a.dm = privateMessagesState{loaded: true, client: f, chats: map[string]*privateChat{}}
	a.dm.emoji = privateEmojiSet(privateTestEmoji)
	for _, u := range []music.User{{ID: "90002", Name: "演示联系人甲"}, {ID: "90003", Name: "演示联系人乙"}} {
		a.dm.contacts = append(a.dm.contacts, music.Conversation{User: u, Summary: "仅用于离线界面演示", Time: 1794801600000})
		a.dm.chats[u.ID] = &privateChat{user: u, loaded: true}
	}
	return a, f
}

// The account menu opens a separate pane and Escape closes it without changing settings.
func TestPrivateMessagesMenuAndEscape(t *testing.T) {
	a, _ := privateTestApp(t)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := chooseItem(tt, "演示账号", "私信"); err != nil {
		t.Fatal(err)
	}
	if !a.dm.open || a.accountOpen || a.settingsView.open {
		t.Fatal("menu did not open an independent DM pane")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.dm.open {
		t.Fatal("Escape did not close DM")
	}
}

// Selecting A→B→A keeps contact rows and names fixed; selected-only borders used to shift their contents.
func TestPrivateContactSelectionKeepsBounds(t *testing.T) {
	a, _ := privateTestApp(t)
	a.openPrivateMessages(nil)
	a.selectPrivateChat(a.dm.contacts[0].User)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	want := map[string]ui.Rect{}
	for _, contact := range a.dm.contacts {
		for _, label := range []string{"会话：" + contact.User.Name, contact.User.Name} {
			r, ok := tt.Find(label)
			if !ok {
				t.Fatalf("missing contact geometry: %s", label)
			}
			want[label] = r
		}
	}
	checkBounds := func() {
		t.Helper()
		for label, before := range want {
			if after, ok := tt.Find(label); !ok || after != before {
				t.Fatalf("contact moved after selection: %s: %+v → %+v", label, before, after)
			}
		}
	}
	b := a.dm.contacts[1].User
	row := want["会话："+b.Name]
	// Sample only the row's empty right padding to check background coverage.
	x, y := int(row.X+row.W-4), int(row.Y+row.H/2)
	neutral := tt.Image().RGBAAt(x, y)
	tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	checkBounds()
	hover := tt.Image().RGBAAt(x, y)
	if hover == neutral {
		t.Fatal("contact hover lost its background")
	}
	for _, user := range []music.User{b, a.dm.contacts[0].User} {
		if err := tt.Click("会话：" + user.Name); err != nil {
			t.Fatal(err)
		}
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		tt.Frame()
		if a.dm.selected != user.ID {
			t.Fatal("contact click did not select its chat")
		}
		checkBounds()
		if user.ID == b.ID && tt.Image().RGBAAt(x, y) != hover {
			t.Fatal("selected contact lost its background after pointer exit")
		}
	}
}

// Composer Enter sends once, Shift+Enter breaks a line, and IME Enter leaves the draft unsent.
func TestPrivateMessagesComposerKeys(t *testing.T) {
	a, f := privateTestApp(t)
	a.openPrivateMessages(nil)
	a.selectPrivateChat(a.dm.contacts[0].User)
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("私信内容"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("测试")
	tt.Key(0, ui.KeySpace)
	tt.Type(" ")
	tt.Frame()
	chat := a.dm.chats["90002"]
	if chat.draft != "测试 " || !a.pl.Playing() {
		t.Fatalf("Space changed playback or lost input: %q", chat.draft)
	}
	tt.Key(ui.Ctrl, ui.KeyEnter)
	tt.Key(ui.Alt, ui.KeyEnter)
	if chat.sending || chat.draft != "测试 " {
		t.Fatal("modified Enter sent or changed the draft")
	}
	tt.Compose("输入法", 3)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if chat.sending {
		t.Fatal("IME Enter sent a message")
	}
	tt.Compose("", 0)
	tt.Command("selectAll")
	tt.Type("测试 草稿")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if chat.sending || chat.draft != "测试 草稿\n" {
		t.Fatalf("Shift+Enter did not insert newline: %q", chat.draft)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	select {
	case call := <-f.sent:
		if call.id != 90002 || call.text != "测试 草稿\n" {
			t.Fatalf("wrong send: %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Enter did not send")
	}
	if chat.draft != "" || !chat.sending || len(chat.outgoing) != 1 || !tt.Focused("私信内容") {
		t.Fatal("send did not immediately move input into a local bubble")
	}
	tt.Type("继续输入")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if chat.draft != "继续输入" || len(chat.outgoing) != 1 {
		t.Fatal("in-flight Enter changed the draft or sent again")
	}
	a.privateSendAnswered(a.accountGen, a.dm.epoch, "90002", chat.outgoing[0].key, errors.New("offline"))
	a.redraw()
	tt.Frame()
	if chat.draft != "继续输入" || !chat.outgoing[0].failed {
		t.Fatal("failure lost new input or the local failed message")
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-f.sent:
		if call.text != "继续输入" {
			t.Fatalf("button sent %q", call.text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("button did not send")
	}
	a.privateSendAnswered(a.accountGen, a.dm.epoch, "90002", chat.outgoing[1].key, nil)
	a.redraw()
	tt.Type("  ")
	tt.Key(0, ui.KeyEnter)
	if chat.draft != "  " || chat.sending || len(chat.outgoing) != 2 || !tt.Focused("私信内容") {
		t.Fatal("blank Enter sent, inserted a newline or lost focus")
	}
	a.closePrivateMessages()
	a.redraw()
	tt.Frame()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.pl.Playing() {
		t.Fatal("Space did not return to playback after closing DM")
	}
}

// Switching contacts preserves per-chat drafts and sends only once until acknowledged.
func TestPrivateMessagesSwitchAndSend(t *testing.T) {
	a, f := privateTestApp(t)
	a.openPrivateMessages(nil)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("会话：演示联系人甲")
	click("私信内容")
	tt.Type("保留的草稿")
	tt.Frame()
	click("会话：演示联系人乙")
	click("私信内容")
	tt.Type("另一份草稿")
	tt.Frame()
	click("会话：演示联系人甲")
	click("发送")
	a.sendPrivateMessage(testerNow(tt))
	select {
	case call := <-f.sent:
		if call.id != 90002 || call.text != "保留的草稿" {
			t.Fatalf("wrong send %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no send")
	}
	select {
	case <-f.sent:
		t.Fatal("duplicate submission")
	default:
	}
	chat := a.dm.chats["90002"]
	a.privateSendAnswered(a.accountGen, a.dm.epoch, "90002", chat.outgoing[0].key, errors.New("offline"))
	if chat.draft != "" || chat.sending || !chat.outgoing[0].failed {
		t.Fatal("failed send lost its local text or stayed busy")
	}
	a.privateSendAnswered(a.accountGen, a.dm.epoch, "90002", chat.outgoing[0].key, nil)
	if chat.draft != "" || a.dm.chats["90003"].draft != "另一份草稿" {
		t.Fatal("acknowledgement cleared the wrong draft")
	}
}

// A 250 rejection retains the local message without claiming success or starting a retry.
func TestPrivateMessagesRejected250KeepsMessage(t *testing.T) {
	a, f := privateTestApp(t)
	a.openPrivateMessages(nil)
	a.dm.selected = "90002"
	chat := a.dm.chats["90002"]
	out := chat.addOutgoing("synthetic draft", time.UnixMilli(100), "90001")
	chat.sending, chat.activeOutgoing = true, out
	a.privateSendAnswered(a.accountGen, a.dm.epoch, "90002", out.key, music.Fail(music.ErrSendRejected, "服务器拒绝（250）"))
	if out.confirmed != nil || chat.sending || !chat.loaded || !out.failed || !strings.Contains(out.detail, "250") || !strings.Contains(out.detail, "服务器拒绝") {
		t.Fatal("250 lost draft, acknowledged delivery or misclassified failure")
	}
	select {
	case <-f.sent:
		t.Fatal("250 started an automatic retry")
	default:
	}
}

// Responses are scoped to a chat, request generation, panel lifetime and account.
func TestPrivateMessagesStaleAndPagination(t *testing.T) {
	a, _ := privateTestApp(t)
	a.openPrivateMessages(nil)
	a.dm.selected = "90003"
	account, epoch := a.accountGen, a.dm.epoch
	m1 := music.PrivateMessage{ID: "1", To: music.User{System: true}, Key: "1", Time: 100, From: music.User{System: true}, Text: "虚构旧消息", EchoText: "虚构旧消息"}
	m2 := music.PrivateMessage{ID: "2", To: music.User{System: true}, Key: "2", Time: 200, From: music.User{System: true}, Text: "虚构新消息", EchoText: "虚构新消息"}
	page := music.HistoryPage{Items: []music.PrivateMessage{m2, m1}, More: true, Before: 100}
	a.dm.chats["90002"].gen = 3
	a.privateHistoryAnswered(account, epoch, "90002", 2, 0, page, nil)
	if len(a.dm.chats["90002"].messages) != 0 {
		t.Fatal("superseded request applied")
	}
	a.privateHistoryAnswered(account, epoch, "90002", 3, 0, page, nil)
	chat := a.dm.chats["90002"]
	if len(chat.messages) != 2 || chat.messages[0].ID != "1" || !chat.more || len(a.dm.chats["90003"].messages) != 0 {
		t.Fatal("history wrote into wrong chat or failed ordering")
	}
	a.privateHistoryAnswered(account, epoch, "90002", 3, 100, music.HistoryPage{Items: []music.PrivateMessage{m1}, More: true, Before: 100}, nil)
	if len(chat.messages) != 2 || chat.more {
		t.Fatal("duplicate/non-advancing page admitted")
	}
	chat.draft = "待确认"
	out := chat.addOutgoing("取消中的消息", time.UnixMilli(100), "90001")
	chat.sending, chat.activeOutgoing = true, out
	a.closePrivateMessages()
	a.openPrivateMessages(nil)
	a.privateSendAnswered(account, epoch, "90002", out.key, nil)
	if chat.draft != "待确认" || !out.failed || out.confirmed != nil {
		t.Fatal("closed request cleared pending input")
	}
	a.accountGen++
	a.resetPrivateMessages()
	a.privateContactsAnswered(account, epoch, 0, music.ConversationsPage{Items: []music.Conversation{{User: music.User{ID: "90004"}}}}, nil)
	if len(a.dm.contacts) != 0 || len(a.dm.chats) != 0 || a.dm.open {
		t.Fatal("account change retained private data")
	}
}

// A user page can start a new chat without sending, even without a recent conversation.
func TestPrivateMessagesUserEntry(t *testing.T) {
	a, _ := privateTestApp(t)
	a.route = route{page: pageUser, ref: neteaseRef(90004)}
	a.users[neteaseRef(90004)] = &userData{user: &music.User{ID: "90004", Name: "演示新联系人"}}
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("发私信"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.dm.open || a.dm.selected != "90004" || a.dm.chats["90004"].sending {
		t.Fatal("user entry did not start a blank chat")
	}
}

// With NM_FRAMES set, renders synthetic data only for visual review.
func TestPrivateMessagesFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, size := range []struct {
		w, h int
		name string
	}{{1180, 780, "private-messages.png"}, {880, 580, "private-messages-compact.png"}} {
		a, _ := privateTestApp(t)
		a.openPrivateMessages(nil)
		a.selectPrivateChat(a.dm.contacts[0].User)
		a.dm.loaded, a.dm.loading = true, false // the synthetic contact request has completed
		chat := a.dm.chats["90002"]
		chat.draft = "这是一份未发送的演示草稿。"
		chat.messages = []music.PrivateMessage{{ID: "1", To: music.User{System: true}, Key: "1", Time: 1794801600000, From: chat.user, Text: "你好，这里是私信界面的离线演示。", EchoText: "你好，这里是私信界面的离线演示。"}, {ID: "2", To: music.User{System: true}, Key: "2", Time: 1794801660000, From: music.User{ID: "90001"}, Text: "会话、草稿和消息仅保存在本次运行中。", EchoText: "会话、草稿和消息仅保存在本次运行中。"}}
		tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
		tt.SetDark(true)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, size.name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Only the original message text can confirm a send, never a display fallback.
func TestPrivateSendMatchesOriginalText(t *testing.T) {
	msg := music.PrivateMessage{ID: "1", To: music.User{System: true}, Key: "1", From: music.User{ID: "7", System: true}, Text: "one\ntwo", EchoText: "one\r\ntwo"}
	match := func(text string) bool {
		r := newPrivateSendReveal(&privateChat{loaded: true}, text)
		return r.confirmed([]music.PrivateMessage{msg}, "7", nil) != nil
	}
	if !match("one\r\ntwo") || match("one\ntwo") {
		t.Fatal("confirmation used normalized line breaks")
	}
	msg.Text, msg.EchoText = "暂不支持的消息类型", ""
	if match(msg.Text) {
		t.Fatal("fallback text confirmed a send")
	}
}

// Lost replies trigger a history read for either send kind, never a second send.
func TestPrivateUncertainSendRefresh(t *testing.T) {
	for _, err := range []error{context.DeadlineExceeded, errors.New("VM stopped"), music.ErrRateLimited, music.ErrSendRejected} {
		for _, sticker := range []bool{false, true} {
			a, client := privateTestApp(t)
			a.dm.open, a.dm.selected, a.dm.ctx = true, "90002", t.Context()
			chat := a.dm.chats[a.dm.selected]
			chat.sending = true
			if sticker {
				a.privateStickerAnswered(a.accountGen, a.dm.epoch, a.dm.selected, err)
			} else {
				out := chat.addOutgoing("text", time.UnixMilli(1), a.profile.ID)
				chat.activeOutgoing = out
				a.privateSendAnswered(a.accountGen, a.dm.epoch, a.dm.selected, out.key, err)
			}
			want := err != music.ErrRateLimited && err != music.ErrSendRejected
			if chat.refreshingSent != want || chat.loading != want || len(client.sent) != 0 {
				t.Fatalf("sticker=%v err=%v refresh=%v", sticker, err, chat.refreshingSent)
			}
		}
	}
}

// Only the source's plain echo can confirm a local send, even with identical display text.
func TestPrivateEchoFromPlugin(t *testing.T) {
	chat := privateChat{loaded: true}
	out := chat.addOutgoing("hello", time.UnixMilli(1), "me")
	const history = `[{"id":"1","from":{"id":"me"},"text":"hello"},{"id":"2","from":{"id":"me"},"text":"hello","echoText":"hello"}]`
	if err := json.Unmarshal([]byte(history), &chat.messages); err != nil {
		t.Fatal(err)
	}
	if !chat.reconcileOutgoing("me") || out.confirmed == nil || out.confirmed.id != "2" {
		t.Fatal("plain echo did not uniquely confirm the send")
	}
}

// A send that surely failed says why in Chinese, never the bare error.
func TestPrivateSendFailureWords(t *testing.T) {
	for err, want := range map[error]string{
		music.ErrRateLimited:  "发送太频繁",
		music.ErrSignIn:       "登录已失效",
		music.ErrSendRejected: "拒绝",
		music.Fail(music.ErrSendRejected, "对方设置了隐私"): "对方设置了隐私",
	} {
		if got := privateSendFailure(err); !strings.Contains(got, want) {
			t.Fatalf("%v: %q", err, got)
		}
	}
}

// A plugin's Messages extension is itself the inbox for the pane and invitations.
func TestPluginInbox(t *testing.T) {
	src := newDemoSource(accountSource())
	withSources(t, src)
	client := &struct{ music.Messages }{}
	src.ext.Messages = client
	if newPrivateMessageBackend() != client {
		t.Fatal("lost the plugin inbox")
	}
}

type sessionInbox struct{ music.Messages }

func (m sessionInbox) ForSession() music.Messages { return m.Messages }

// The host takes a session snapshot before handing the inbox to a worker.
func TestInboxBindsBeforeUse(t *testing.T) {
	src := newDemoSource(accountSource())
	withSources(t, src)
	bound := &struct{ music.Messages }{}
	src.ext.Messages = sessionInbox{bound}
	if newPrivateMessageBackend() != bound {
		t.Fatal("using live credentials")
	}
}
