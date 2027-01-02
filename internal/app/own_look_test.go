package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func rest(tt *ui.Tester) {
	for range 3 {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
}

// A question is answered once, however its window closes: only its own
// button says yes.
func TestConfirmAnswers(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(tt *ui.Tester) error
		want bool
	}{
		{"the button", func(tt *ui.Tester) error { return tt.Click("覆盖") }, true},
		{"取消", func(tt *ui.Tester) error { return tt.Click("取消") }, false},
		{"Escape", func(tt *ui.Tester) error { tt.Key(0, ui.KeyEscape); return nil }, false},
	} {
		a := editTestApp()
		tt := ui.NewTester(a.view, 1200, 800)
		rest(tt)
		var got []bool
		a.askNow(overwriteQuestion("歌词", []string{"一.lrc"}), func(yes bool) { got = append(got, yes) })
		rest(tt)
		if !tt.HasText("一.lrc") {
			t.Fatal("the file is not named")
		}
		if err := c.do(tt); err != nil {
			t.Fatal(err)
		}
		rest(tt)
		if len(got) != 1 || got[0] != c.want || a.asking.open {
			t.Errorf("%s: answered %v, still open %v", c.name, got, a.asking.open)
		}
	}
}

// A question asked while the last one still fades shows its own words.
func TestConfirmNextQuestion(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	rest(tt)
	a.askNow(webSignInQuestion("one", "甲", "a.example", "a.example"), func(bool) {})
	rest(tt)
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	yes := false
	a.askNow(webSignInQuestion("two", "乙", "b.example", "b.example"), func(is bool) { yes = is })
	rest(tt)
	if !tt.HasText("允许“乙”读取 b.example 的 Cookie？") || tt.HasText("允许“甲”读取 a.example 的 Cookie？") {
		t.Error("the window still shows the question before")
	}
	if err := tt.Click("允许"); err != nil || !yes {
		t.Errorf("允许: %v, answered %v", err, yes)
	}
}

// A playlist named in the sidebar can be pasted: the field's menu shows
// rather than the sidebar's, and choosing in it leaves the row there.
func TestTextMenuInSidebar(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	rest(tt)
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	rest(tt)
	if !a.nameInput.Valid() {
		t.Fatal("no field")
	}
	tt.Type("夜") // for there to be something to select
	rest(tt)
	r := a.nameInput.Bounds()
	tt.RightClickAt(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
	rest(tt)
	if !a.menu.open || !tt.HasText("粘贴") {
		t.Fatalf("menu open %v, without 粘贴", a.menu.open)
	}
	for _, down := range []bool{false, true} { // from the field, and from in the menu
		if !a.menu.open {
			a.menu.closedAt = time.Time{}
			tt.RightClickAt(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
			rest(tt)
		}
		if down {
			tt.Key(0, ui.KeyDown)
			rest(tt)
			if a.nameInput.Focused() {
				t.Error("Down does not go into the menu")
			}
		}
		tt.Key(0, ui.KeyEscape)
		rest(tt)
		if a.menu.open || !a.nameInput.Focused() {
			t.Fatalf("after Escape: menu %v, the field with the keyboard %v", a.menu.open, a.nameInput.Focused())
		}
	}
	a.menu.closedAt = time.Time{}
	tt.RightClickAt(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
	rest(tt)
	tt.Key(0, ui.KeyEnd)
	tt.Type("曲")
	rest(tt)
	if a.menu.open || a.naming.name != "夜曲" {
		t.Errorf("typing on: menu %v, named %q", a.menu.open, a.naming.name)
	}
}

// A right click on a field opens the app's own menu over the dialog the
// field is in, and its commands act on the field, which keeps the keyboard.
// The menu key's starts on its first row, and gives the keyboard back.
func TestTextMenu(t *testing.T) {
	a := editTestApp()
	a.pluginUI.adding, a.pluginUI.repo = true, "nya-owo/cloudy"
	tt := ui.NewTester(a.view, 1200, 800)
	rest(tt)
	open := func() {
		t.Helper()
		a.menu.closedAt = time.Time{} // long since: a Tester's clock is not this one
		if err := tt.RightClick("GitHub 仓库"); err != nil {
			t.Fatal(err)
		}
		rest(tt)
		if !a.menu.open || !a.pluginUI.adding || tt.SystemMenu() != nil {
			t.Fatalf("menu %v, dialog %v, the system's %v", a.menu.open, a.pluginUI.adding, tt.SystemMenu() != nil)
		}
	}
	choose := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		rest(tt)
		if a.menu.open || !a.pluginUI.adding {
			t.Fatalf("%s left the menu open %v, the dialog %v", label, a.menu.open, a.pluginUI.adding)
		}
	}
	open()
	choose("全选")
	open()
	choose("剪切")
	if a.pluginUI.repo != "" {
		t.Errorf("剪切 left %q", a.pluginUI.repo)
	}
	open()
	choose("粘贴")
	tt.Type("!")
	rest(tt)
	if a.pluginUI.repo != "nya-owo/cloudy!" {
		t.Errorf("粘贴, then typing on, made %q", a.pluginUI.repo)
	}

	a.menu.closedAt = time.Time{}
	tt.Key(ui.Shift, ui.KeyF10)
	rest(tt)
	if !a.menu.open {
		t.Fatal("the menu key opened no menu")
	}
	tt.Key(0, ui.KeyEscape)
	rest(tt)
	tt.Type("?")
	rest(tt)
	if a.menu.open || !a.pluginUI.adding || a.pluginUI.repo != "nya-owo/cloudy!?" {
		t.Errorf("after Escape: menu %v, dialog %v, %q", a.menu.open, a.pluginUI.adding, a.pluginUI.repo)
	}
}

// The accent's picker takes a color under the pointer, and one typed.
func TestAccentPicker(t *testing.T) {
	a := editTestApp()
	a.settingsView.accentDraft = accentPick{open: true, color: s.Hex("#3D7BD9")}
	tt := ui.NewTester(a.view, 1200, 800)
	rest(tt)
	hex, ok := tt.Find("HEX")
	if !ok {
		t.Fatal("no field for the hex")
	}
	field := ui.Point{X: hex.X + hex.W/2, Y: hex.Y + hex.H + 18} // under its name
	at := ui.Point{X: field.X, Y: hex.Y - 130}                   // in the square
	tt.Press(at, 0)
	tt.Release(at)
	rest(tt)
	if got := a.settings.Accent; got == "" || got == "#3D7BD9" {
		t.Errorf("a press on the square chose %q", got)
	}
	was := a.settings.Accent
	tt.Key(0, ui.KeyLeft)
	rest(tt)
	if a.settings.Accent == was {
		t.Error("the arrows do not move the square's color")
	}
	tt.ClickAt(field)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("22AA66")
	rest(tt)
	if got := a.settings.Accent; got != "#22AA66" {
		t.Errorf("typing 22AA66 chose %q", got)
	}
}
