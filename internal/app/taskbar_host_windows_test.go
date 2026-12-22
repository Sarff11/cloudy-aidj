package app

import (
	"testing"
)

// The taskbar of a Windows 11 screen 2560 pixels wide at 150%, centered,
// as UI Automation told of it (26300): the widgets at its left, Start and
// the apps' buttons in the middle, the tray at its right, and what holds
// them, which takes no room.
var tbCentered = []tbPart{
	{id: "TaskbarFrame", class: "Taskbar.TaskbarFrameAutomationPeer", r: tbRect{0, 1368, 2560, 1440}},
	{id: "WidgetsButton", class: "ToggleButton", r: tbRect{9, 1368, 237, 1440}},
	{id: "StartButton", class: "ToggleButton", r: tbRect{751, 1368, 819, 1440}},
	{id: "SearchButton", class: "ToggleButton", r: tbRect{819, 1368, 885, 1440}},
	{id: "TaskViewButton", class: "ToggleButton", r: tbRect{885, 1368, 951, 1440}},
	{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{951, 1368, 1017, 1440}},
	{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1743, 1368, 1809, 1440}},
	{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2193, 1440}},
	{class: "Windows.UI.Input.InputSite.WindowClass", r: tbRect{0, 1368, 1706, 1440}},
}

var tbBar1440 = tbRect{0, 1368, 2560, 1440}

func TestTaskbarRoomsCentered(t *testing.T) {
	left, right, ok := tbRooms(tbBar1440, tbRect{}, tbRect{2128, 1368, 2560, 1440}, tbCentered, 12)
	if !ok {
		t.Fatal("no room found on Windows 11's taskbar")
	}
	if want := (tbRect{249, 1368, 739, 1440}); left != want {
		t.Errorf("left room = %v, want %v: between the widgets and Start", left, want)
	}
	if want := (tbRect{1821, 1368, 2115, 1440}); right != want {
		t.Errorf("right room = %v, want %v: between the apps and the tray", right, want)
	}
	l := tbLayout{ok: true, dpi: 144, left: left, right: right}
	if room, isLeft := l.roomFor(""); !isLeft || room != left {
		t.Errorf("auto picked %v (left %v), want the left room of a centered taskbar", room, isLeft)
	}
	if room, isLeft := l.roomFor("right"); isLeft || room != right {
		t.Errorf("right picked %v (left %v)", room, isLeft)
	}
}

// The lyrics' own window, and its buttons, are in the taskbar's tree too:
// they take no room, or the lyrics would push themselves away.
func TestTaskbarRoomsLeaveOwnOut(t *testing.T) {
	own := tbRect{249, 1368, 739, 1440}
	parts := append(append([]tbPart{}, tbCentered...), tbPart{class: "Button", r: tbRect{690, 1376, 732, 1418}})
	left, _, _ := tbRooms(tbBar1440, own, tbRect{2128, 1368, 2560, 1440}, parts, 12)
	if want := (tbRect{249, 1368, 739, 1440}); left != want {
		t.Errorf("left room = %v with the lyrics' buttons in it, want %v", left, want)
	}
}

// A taskbar without Windows 11's names, as Windows 10's: by the tray,
// after the apps' buttons.
func TestTaskbarRoomsByTray(t *testing.T) {
	bar := tbRect{0, 1040, 1920, 1080}
	parts := []tbPart{
		{class: "MSTaskListWClass", r: tbRect{48, 1040, 1700, 1080}},
		{class: "Start", r: tbRect{0, 1040, 48, 1080}},
		{r: tbRect{48, 1040, 108, 1080}},
		{r: tbRect{108, 1040, 168, 1080}},
	}
	left, right, ok := tbRooms(bar, tbRect{}, tbRect{1700, 1040, 1920, 1080}, parts, 8)
	if !ok || left != (tbRect{}) {
		t.Fatalf("ok %v, left %v: want the tray's side alone", ok, left)
	}
	if want := (tbRect{176, 1040, 1692, 1080}); right != want {
		t.Errorf("right room = %v, want %v", right, want)
	}
}
