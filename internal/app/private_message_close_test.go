package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// slowPrivateMessages sends until its context ends, or it is let go on.
type slowPrivateMessages struct {
	*fakePrivateMessages
	begun, goOn chan struct{}
	ended       chan error
}

func (f *slowPrivateMessages) Send(ctx context.Context, _ string, _ music.Outgoing) error {
	f.begun <- struct{}{}
	var err error
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case <-f.goOn:
	}
	f.ended <- err
	return err
}

// A message on its way as the panel closes still goes; one under an account
// left does not. What came of it is said without the panel.
func TestPrivateSendOutlivesPanel(t *testing.T) {
	a, fake := privateTestApp(t)
	slow := &slowPrivateMessages{fake, make(chan struct{}), make(chan struct{}), make(chan error)}
	a.dm.client = slow
	open := func() *privateChat {
		a.openPrivateMessages(nil)
		a.selectPrivateChat(a.dm.contacts[0].User)
		return a.dm.chats["90002"]
	}
	sendText := func(chat *privateChat) *privateOutgoing {
		t.Helper()
		chat.draft = "在吗"
		a.sendPrivateMessage(time.UnixMilli(1000))
		wait(t, slow.begun, "the message")
		return chat.activeOutgoing
	}

	chat := open()
	out := sendText(chat)
	account, epoch := a.accountGen, a.dm.epoch
	a.closePrivateMessages()
	slow.goOn <- struct{}{}
	if err := wait(t, slow.ended, "the message going"); err != nil {
		t.Fatalf("closing the panel ended the message: %v", err)
	}
	a.toast = ""
	a.privateSendAnswered(account, epoch, "90002", out.key, nil)
	if a.toast != "" || !chat.refreshSent {
		t.Fatalf("sent: said %q, to be looked up %v", a.toast, chat.refreshSent)
	}
	a.privateSendAnswered(account, epoch, "90002", out.key, music.ErrSendRejected)
	if !strings.Contains(a.toast, "没有发出") || out.uncertain || strings.Contains(out.detail, "待确认") {
		t.Fatalf("refused: said %q, the bubble %q", a.toast, out.detail)
	}
	a.privateSendAnswered(account, epoch, "90002", out.key, context.DeadlineExceeded)
	if !strings.Contains(a.toast, "可能没有发出") {
		t.Fatalf("unanswered: said %q", a.toast)
	}

	chat = open()
	a.sendPrivateSticker(chat, music.Sticker{ID: "1"}, time.UnixMilli(2000))
	wait(t, slow.begun, "the sticker")
	account, epoch = a.accountGen, a.dm.epoch
	a.closePrivateMessages()
	slow.goOn <- struct{}{}
	if err := wait(t, slow.ended, "the sticker going"); err != nil {
		t.Fatalf("closing the panel ended the sticker: %v", err)
	}
	a.privateStickerAnswered(account, epoch, "90002", nil)

	sendText(open())
	a.accountGen++
	a.resetPrivateMessages()
	if err := wait(t, slow.ended, "the message ending"); err == nil {
		t.Fatal("sent under an account left")
	}
	a.toast = ""
	a.privateSendAnswered(account, epoch, "90002", out.key, music.ErrSendRejected)
	if a.toast != "" {
		t.Fatalf("said of an account left: %q", a.toast)
	}
}
