package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Hiding an entry must not remake the whole sidebar: the row after it
// starts where it was and closes the gap a little at a time (#779).
func TestSidebarHideClosesTheGapInPlace(t *testing.T) {
	a := mineApp(t, 12)
	a.settings.Motion = ""
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	hidden, _ := tt.Find("排行榜")
	below, _ := tt.Find("播客")
	step := below.Y - hidden.Y
	if step <= 0 {
		t.Fatalf("the rows are not in order: 排行榜 at %v, 播客 at %v", hidden.Y, below.Y)
	}
	a.setSideShown("charts", false)
	tt.Frame()
	first, ok := tt.Find("播客")
	if !ok || first.Y < below.Y-step*0.3 || first.Y > below.Y+2 {
		t.Fatalf("the row after the hidden one did not start where it was: %v -> %v", below.Y, first.Y)
	}
	tt.Advance(24 * time.Millisecond)
	tt.Frame()
	mid, _ := tt.Find("播客")
	if mid.Y >= first.Y || mid.Y <= below.Y-step {
		t.Fatalf("the gap closed without gliding: %v from %v to %v", mid.Y, first.Y, below.Y-step)
	}
	for tt.Animating() {
		tt.Frame()
	}
	end, _ := tt.Find("播客")
	if end.Y != below.Y-step {
		t.Errorf("the gap closed at %v, want %v", end.Y, below.Y-step)
	}
	if _, ok := tt.Find("排行榜"); ok || a.settings.sideOn("charts") {
		t.Error("排行榜 is still shown")
	}
	// Showing it again puts the rows back where they were, making room a
	// little at a time.
	a.setSideShown("charts", true)
	tt.Frame()
	first, _ = tt.Find("播客")
	if first.Y <= end.Y || first.Y >= end.Y+step {
		t.Errorf("showing moved the rows from %v to %v without making room bit by bit", end.Y, first.Y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	back, ok := tt.Find("播客")
	if !ok || back.Y != below.Y {
		t.Errorf("the rows did not make room again: %v, want %v", back.Y, below.Y)
	}
	if again, ok := tt.Find("排行榜"); !ok || again.Y != hidden.Y {
		t.Errorf("the entry came back at %v, want %v", again.Y, hidden.Y)
	}
}

// A group title keeps the same gap to its first row as it had before the
// keyed rows were introduced (#779).
func TestSidebarGroupTitleKeepsItsGap(t *testing.T) {
	a := mineApp(t, 12)
	a.settings.Motion = ""
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	title, ok := tt.Find("我的歌单")
	if !ok {
		t.Fatal("no 我的歌单")
	}
	first, ok := tt.Find("我喜欢的音乐")
	if !ok {
		t.Fatal("no 我喜欢的音乐")
	}
	if gap := first.Y - (title.Y + title.H); gap != 10 {
		t.Fatalf("the group title's gap is %v, want 10", gap)
	}
}

// Hiding and showing an entry over and over leaves one of it, in its place,
// the groups below where they were.
func TestSidebarHideShowsRepeatedly(t *testing.T) {
	a := mineApp(t, 12)
	a.settings.Motion = ""
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	before, _ := tt.Find("收藏的歌单")
	for i := 0; i < 5; i++ {
		a.setSideShown("charts", false)
		tt.Frame()
		a.setSideShown("charts", true)
		tt.Frame()
	}
	for tt.Animating() {
		tt.Frame()
	}
	tt.Frame()
	if _, ok := tt.Find("排行榜"); !ok {
		t.Error("the entry did not come back")
	}
	after, _ := tt.Find("收藏的歌单")
	if after.Y != before.Y {
		t.Errorf("the groups below drifted: %v -> %v", before.Y, after.Y)
	}
	if tt.FrameRequested() {
		t.Error("still asking for frames")
	}
}

// Hiding a group closes its whole section, and showing it makes as much
// room again.
func TestSidebarGroupHidesAndReturns(t *testing.T) {
	a := mineApp(t, 12)
	a.settings.Motion = ""
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	below, ok := tt.Find("我的专辑")
	if !ok {
		t.Fatal("no 我的专辑")
	}
	a.setSideShown("saved", false)
	tt.Frame()
	first, ok := tt.Find("我的专辑")
	if !ok || first.Y < below.Y-20 || first.Y > below.Y+2 {
		t.Fatalf("the group after 收藏的歌单 jumped from %v to %v", below.Y, first.Y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	closed, _ := tt.Find("我的专辑")
	if closed.Y >= below.Y {
		t.Errorf("收藏的歌单 took no room: 我的专辑 at %v, was %v", closed.Y, below.Y)
	}
	a.setSideShown("saved", true)
	for tt.Animating() {
		tt.Frame()
	}
	back, ok := tt.Find("我的专辑")
	if !ok || back.Y != below.Y {
		t.Errorf("收藏的歌单 did not make its room again: %v, want %v", back.Y, below.Y)
	}
}

// The search results keep their place in the sidebar as the list is kept by
// id: before the first group, or after the entries when no group shows.
func TestSidebarSearchRowPlace(t *testing.T) {
	a := mineApp(t, 12)
	a.searched = route{page: pageSearch, query: "晴天"}
	ids := a.sideShownIDs()
	at, firstGroup := slices.Index(ids, sideSearchID), slices.Index(ids, "mine")
	if at < 0 || firstGroup < 0 || at != firstGroup-1 {
		t.Errorf("search row at %d, first group at %d, in %v", at, firstGroup, ids)
	}
	a.settings.SideHidden = []string{"mine", "saved", "albums"}
	ids = a.sideShownIDs()
	if at := slices.Index(ids, sideSearchID); at != len(ids)-1 {
		t.Errorf("with no group shown the search row is at %d of %d: %v", at, len(ids), ids)
	}
}

// With motion off an entry takes its room at once, showing and hiding.
func TestSidebarHideNoMotion(t *testing.T) {
	a := mineApp(t, 12)
	a.settings.Motion = "off"
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	hidden, _ := tt.Find("排行榜")
	below, _ := tt.Find("播客")
	step := below.Y - hidden.Y
	a.setSideShown("charts", false)
	tt.Frame()
	first, _ := tt.Find("播客")
	if first.Y != below.Y-step {
		t.Errorf("with motion off the rows took %v to close, want %v", first.Y, below.Y-step)
	}
	if tt.Animating() {
		t.Error("with motion off the sidebar still animates")
	}
	a.setSideShown("charts", true)
	tt.Frame()
	back, ok := tt.Find("排行榜")
	if !ok || back.Y != hidden.Y {
		t.Errorf("the entry came back at %v, want %v", back.Y, hidden.Y)
	}
}
