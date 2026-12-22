package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const mainPlugin = `{"id":"main","name":"另一家","version":"1.0.0"}`

const mainScript = `
export const account = () => ({id: "u1", name: "小红"});
export const signIn = () => ({id: "u1", name: "小红"});
export const signOut = () => null;
export const playlists = () => [{id: "p1", name: "小红的歌单"}];
export const liked = ({offset}) => ({tracks: offset ? [] : [{id: "s1", name: "歌"}]});
export const search = () => ({tracks: []});
export const stream = () => ({url: "https://example.com/s1.mp3"});`

// freshMain leaves NetEase's the main source for the next test.
func freshMain(t *testing.T) {
	t.Cleanup(func() {
		mainSource.Store(nil)
		mainAccountID.Store(nil)
		accountUID.Store(0)
	})
}

// A plugin that signs in and has a library may be the main source: its
// account is then Cloudy's, its playlists and hearts the sidebar's. Turned
// off, NetEase's is the main source again.
func TestMainSource(t *testing.T) {
	freshStates(t)
	freshMain(t)
	withSources(t)
	a := newTestApp()
	a.settings = defaultSettings()
	main := loadPlugin(t, a, mainPlugin, mainScript)
	demo := loadPlugin(t, a, accountPlugin, accountScript)
	if !canBeMain(main) || canBeMain(demo) {
		t.Fatal("who may be the main source is wrong")
	}
	if err := a.setMainSource("demo"); err == nil || accountSource() != music.NetEase {
		t.Error("a plugin with no library became the main source")
	}
	if err := a.setMainSource("main"); err != nil {
		t.Fatal(err)
	}
	if accountSource() != "main" || a.settings.MainSource != "main" {
		t.Fatalf("the main source is %q, kept as %q", accountSource(), a.settings.MainSource)
	}
	a.plugins.mainSwitching = false
	a.mainAccountIs(main, &music.Account{ID: "u1", Name: "小红"})
	if a.profile == nil || a.profile.ID != "u1" {
		t.Fatal("the main plugin's account isn't Cloudy's")
	}
	uid := a.uid()
	if uid == 0 || uid == accountKey("other", "u1") || a.myID() != "u1" {
		t.Errorf("the account's number is %d, its ID %q", uid, a.myID())
	}
	made, _, err := accountPlaylists(uid)
	if err != nil || len(made) != 1 || made[0].Name != "小红的歌单" {
		t.Errorf("playlists %+v, %v", made, err)
	}
	liked, err := accountLikedIDs(uid)
	if err != nil || len(liked) != 1 || liked[0] != (music.Ref{Source: "main", ID: "s1"}) {
		t.Errorf("hearts %+v, %v", liked, err)
	}

	a.plugins.mainSettled = false // not to load the account again
	a.keepSourceState("main", stateOff)
	a.publishSourceStates()
	if accountSource() != music.NetEase || a.settings.MainSource != "main" {
		t.Error("a main source turned off is still the main one, or forgotten")
	}
}

// The login window has the main source first, saying so, and offers to
// make another signed in the main one, where it may be.
func TestLoginWindowMain(t *testing.T) {
	freshStates(t)
	freshMain(t)
	withSources(t)
	a := newTestApp()
	a.settings = defaultSettings()
	main := loadPlugin(t, a, mainPlugin, mainScript)
	demo := loadPlugin(t, a, accountPlugin, accountScript)
	answered(a, main, &music.Account{ID: "u1", Name: "小红"})
	answered(a, demo, &music.Account{ID: "d1", Name: "小明"})
	a.settingsView.open = false
	a.login = loginState{open: true, pick: "main"}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if !tt.HasText("设为主平台") {
		t.Fatal("a plugin that may be the main source isn't offered as one")
	}
	if err := tt.Click("设为主平台"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	if accountSource() != "main" {
		t.Fatal("设为主平台 did nothing")
	}
	if a.login.open {
		t.Error("设为主平台 left the login window open")
	}
	a.login = loginState{open: true, gen: a.login.gen + 1, pick: "main"}
	a.plugins.mainSwitching = false
	a.profile = &music.Account{ID: "u1", Name: "小红"}
	a.redraw()
	settle(tt)
	if !tt.HasText("（主平台）：小红") {
		t.Error("the list doesn't say which is the main source")
	}
	list := a.loginSources()
	if len(list) != 2 || list[0].id != "main" || !list[0].main || list[1].id != "demo" {
		t.Errorf("the sources are %+v", list)
	}
	a.login.pick = "demo"
	a.redraw()
	settle(tt)
	if tt.HasText("设为主平台") {
		t.Error("a plugin with no library is offered as the main source")
	}
}
