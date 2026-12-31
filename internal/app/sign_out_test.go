package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// signOutApp is signed in to a plugin as the main source, whose signOut is
// the script given.
func signOutApp(t *testing.T, signOut string) (*app, *plugin.Plugin) {
	freshStates(t)
	freshMain(t)
	withSources(t)
	isolateSessionPath(t)
	home := fetchHome
	fetchHome = func(bool) homeReply { return homeReply{err: errors.New("offline")} }
	t.Cleanup(func() { fetchHome = home })
	a := newTestApp()
	a.settings = defaultSettings()
	p := loadPlugin(t, a, mainPlugin, strings.Replace(mainScript, "export const signOut = () => null;", signOut, 1))
	if err := a.setMainSource("main"); err != nil {
		t.Fatal(err)
	}
	a.plugins.mainSwitching = false
	a.mainAccountIs(p, &music.Account{ID: "u1", Name: "小红"})
	return a, p
}

// Signing out asks the source's server, which may take its time or never
// answer: the window goes on, the account there until the source is done.
func TestSignOutDoesNotWait(t *testing.T) {
	a, p := signOutApp(t, `export const signOut = () => new Promise(() => {});`)
	t.Cleanup(p.Close) // ends the call
	done := make(chan struct{})
	go func() {
		a.signOut()
		a.signOut() // pressed again: one is enough
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("signing out waits for the source")
	}
	if a.profile == nil || !a.signOutBusy {
		t.Fatalf("account %+v, signing out %v", a.profile, a.signOutBusy)
	}
	a.login = loginState{open: true, pick: "main"}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if _, ok := tt.Find("正在退出…"); !ok {
		t.Error("the login window does not say it is signing out")
	}
	a.signedOut(a.accountGen)
	if a.profile != nil || a.signOutBusy {
		t.Errorf("then account %+v, signing out %v", a.profile, a.signOutBusy)
	}
}

// Another account that came as the one left was signed out stays.
func TestSignedOutLate(t *testing.T) {
	a, _ := signOutApp(t, `export const signOut = () => null;`)
	gen := a.accountGen
	a.signedIn(&music.Account{ID: "u2", Name: "小蓝"})
	a.signedOut(gen)
	if a.profile == nil || a.profile.ID != "u2" {
		t.Fatalf("signed out %+v", a.profile)
	}
}
