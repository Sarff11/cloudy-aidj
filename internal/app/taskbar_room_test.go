package app

import (
	"slices"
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

// tbFound is what find finds of a taskbar at 150%.
func tbFound(parts []tbPart, others ...tbRect) tbLayout {
	l := tbLayout{bar: tbBar1440, dpi: 144}
	l.find(tbRect{2128, 1368, 2560, 1440}, parts, others)
	return l
}

func TestTaskbarRoomsCentered(t *testing.T) {
	l := tbFound(tbCentered)
	if !l.ok {
		t.Fatal("no room found on Windows 11's taskbar")
	}
	left, right := tbRect{249, 1368, 739, 1440}, tbRect{1821, 1368, 2115, 1440}
	if l.left != left {
		t.Errorf("left room = %v, want %v: between the widgets and Start", l.left, left)
	}
	if l.right != right {
		t.Errorf("right room = %v, want %v: between the apps and the tray", l.right, right)
	}
	if room, isLeft := l.roomFor(""); !isLeft || room != left {
		t.Errorf("auto picked %v (left %v), want the left room of a centered taskbar", room, isLeft)
	}
	if room, isLeft := l.roomFor("right"); isLeft || room != right {
		t.Errorf("right picked %v (left %v)", room, isLeft)
	}
}

// With Start kept in the corner and the apps centered, as Windhawk does, the
// left room is the one between them: the lyrics were gone from the left (#776).
func TestTaskbarRoomsStartInTheCorner(t *testing.T) {
	parts := []tbPart{
		{id: "StartButton", class: "ToggleButton", r: tbRect{9, 1368, 77, 1440}},
		{id: "TaskViewButton", class: "ToggleButton", r: tbRect{77, 1368, 143, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1050, 1368, 1710, 1440}},
		{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2560, 1440}},
	}
	l := tbFound(parts)
	want := []tbRect{{155, 1368, 1038, 1440}, {1722, 1368, 2115, 1440}}
	if !slices.Equal(l.gaps, want) || l.left != want[0] || l.right != want[1] {
		t.Errorf("found %v, left %v, right %v, want %v", l.gaps, l.left, l.right, want)
	}
}

// Along the left, the taskbar has room by the tray alone, wherever it was
// asked for: the lyrics go there rather than nowhere.
func TestTaskbarRoomsAlignedLeft(t *testing.T) {
	parts := []tbPart{
		{id: "StartButton", class: "ToggleButton", r: tbRect{0, 1368, 68, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{68, 1368, 1200, 1440}},
		{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2560, 1440}},
	}
	l := tbFound(parts)
	for _, side := range []string{"", "left", "right"} {
		if room, left := l.roomFor(side); left || room != (tbRect{1212, 1368, 2115, 1440}) {
			t.Errorf("%q picked %v (left %v), want the room by the tray", side, room, left)
		}
	}
}

// What another app has put in the taskbar takes room, though its name says
// nothing of a button; one over all of the taskbar is its backdrop.
func TestTaskbarRoomsLeaveOtherAppsAlone(t *testing.T) {
	l := tbFound(tbCentered, tbBar1440, tbRect{249, 1368, 400, 1440})
	if want := (tbRect{412, 1368, 739, 1440}); l.left != want {
		t.Errorf("left room = %v by another app's window, want %v", l.left, want)
	}
	if l.right.w() == 0 {
		t.Error("a backdrop over the taskbar took all its room")
	}
}

// The lyrics' own window, and its buttons, are in the taskbar's tree too:
// they take no room, or the lyrics would push themselves away. An app's
// button that comes in under them does.
func TestTaskbarRoomsLeaveOwnOut(t *testing.T) {
	own := tbRect{249, 1368, 739, 1440}
	parts := append(append([]tbPart{}, tbCentered...), tbPart{class: "MyGoWindow", r: own, own: true}, tbPart{class: "Button", r: tbRect{690, 1376, 732, 1418}, own: true})
	if l, want := tbFound(parts), (tbRect{249, 1368, 739, 1440}); l.left != want {
		t.Errorf("left room = %v with the lyrics' buttons in it, want %v", l.left, want)
	}
	parts = append(parts, tbPart{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{673, 1368, 739, 1440}})
	if l, want := tbFound(parts), (tbRect{249, 1368, 661, 1440}); l.left != want {
		t.Errorf("left room = %v with an app's button come under the lyrics, want %v", l.left, want)
	}
}

// A taskbar without Windows 11's names, as Windows 10's: by the tray,
// after the apps' buttons.
func TestTaskbarRoomsByTray(t *testing.T) {
	parts := []tbPart{
		{class: "MSTaskListWClass", r: tbRect{48, 1040, 1700, 1080}},
		{class: "Start", r: tbRect{0, 1040, 48, 1080}},
		{r: tbRect{48, 1040, 108, 1080}},
		{r: tbRect{108, 1040, 168, 1080}},
	}
	l := tbLayout{bar: tbRect{0, 1040, 1920, 1080}, dpi: 96}
	l.find(tbRect{1700, 1040, 1920, 1080}, parts, nil)
	if !l.ok || l.left != (tbRect{}) {
		t.Fatalf("ok %v, left %v: want the tray's side alone", l.ok, l.left)
	}
	if want := (tbRect{176, 1040, 1692, 1080}); l.right != want {
		t.Errorf("right room = %v, want %v", l.right, want)
	}
	other := tbLayout{bar: l.bar, dpi: 96}
	other.find(tbRect{1700, 1040, 1920, 1080}, parts, []tbRect{{1500, 1040, 1700, 1080}})
	if want := (tbRect{176, 1040, 1492, 1080}); other.right != want {
		t.Errorf("right room = %v by another app's window, want %v", other.right, want)
	}
}

// On Windows 10 too the lyrics take none of their own room, though UI
// Automation puts them a pixel left of where they are: they hid and came back
// every 10 s. The sizes are the listener's, at 150% (#865). An app's button
// that comes in under them does take some.
func TestTaskbarRoomsByTrayLeaveOwnOut(t *testing.T) {
	parts := []tbPart{
		{class: "Start", r: tbRect{0, 1540, 72, 1600}},
		{r: tbRect{1051, 1540, 1123, 1600}},
		{class: "MyGoWindow", r: tbRect{1661, 1540, 2121, 1600}, own: true},
		{r: tbRect{1661, 1540, 2121, 1600}, own: true},
	}
	for _, c := range []struct {
		parts []tbPart
		want  tbRect
	}{
		{parts, tbRect{1135, 1540, 2122, 1600}},
		{append(parts, tbPart{r: tbRect{1680, 1540, 1752, 1600}}), tbRect{1764, 1540, 2122, 1600}},
	} {
		l := tbLayout{bar: tbRect{0, 1540, 2560, 1600}, dpi: 144}
		l.find(tbRect{2134, 1540, 2560, 1600}, c.parts, nil)
		if l.right != c.want {
			t.Errorf("right room = %v, want %v", l.right, c.want)
		}
	}
}

// Dragged, the lyrics follow the pointer in a gap, stick to its ends, get
// narrower against its end, and go over the apps' buttons to the next one.
func TestTaskbarDragged(t *testing.T) {
	apps := tbPart{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1017, 1368, 1743, 1440}}
	l := tbFound(append([]tbPart{apps}, tbCentered...)) // gaps 249..739 and 1821..2115
	for _, c := range []struct {
		name          string
		pointer, w    int32 // held 20 from their left end
		stick         string
		roomL, roomR  int32
		keepsLeftHand bool
	}{
		{"in the gap", 370, 300, "", 350, 739, true},
		{"near its start", 275, 300, "left", 249, 739, true},
		{"past the taskbar's start", -50, 300, "left", 249, 739, true},
		{"its end near the gap's", 465, 300, "right", 249, 739, false},
		{"longer than what is left", 450, 480, "", 430, 739, true},
		{"pushed on with no room left", 560, 480, "", 469, 739, true},
		{"over the apps, nearer to Start", 1200, 300, "", 469, 739, true},
		{"over the apps, nearer to the tray", 1500, 300, "left", 1821, 2115, true},
		{"over the tray", 2400, 290, "", 1845, 2115, true},
	} {
		at := l.dragged(c.pointer, 20, c.w)
		room, left := l.roomAt(at)
		if at.Stick != c.stick || room.L != c.roomL || room.R != c.roomR || left != c.keepsLeftHand {
			t.Errorf("%s: %+v, room %d..%d (left %v), want %q, %d..%d (left %v)", c.name, at, room.L, room.R, left, c.stick, c.roomL, c.roomR, c.keepsLeftHand)
		}
	}
}

// Lyrics pushed aside by the apps' buttons are back where they were put once
// there is room, and those stuck to Start keep to it as it moves.
func TestTaskbarSpotKeeps(t *testing.T) {
	bar := tbLayout{ok: true, dpi: 144, bar: tbBar1440}
	wide, narrow := bar, bar
	wide.gaps = []tbRect{{249, 1368, 1000, 1440}, {1500, 1368, 2115, 1440}}
	narrow.gaps = []tbRect{{249, 1368, 700, 1440}, {1800, 1368, 2115, 1440}}
	free, stuck := wide.spotAt(600, ""), wide.spotAt(1000, "right")
	for _, c := range []struct {
		l     tbLayout
		at    tbSpot
		x     int32
		right bool
	}{{wide, free, 600, false}, {narrow, free, 430, false}, {wide, stuck, 1000, true}, {narrow, stuck, 700, true}} {
		room, left := c.l.roomAt(c.at)
		if x := map[bool]int32{false: room.L, true: room.R}[c.right]; x != c.x || left == c.right {
			t.Errorf("%+v in %v: room %v (left %v), want its end at %d", c.at, c.l.gaps, room, left, c.x)
		}
	}
	if room, _ := bar.roomAt(free); room.w() != 0 {
		t.Errorf("a taskbar with no gap has room %v", room)
	}
}

// On Windows 11, an incomplete UI Automation scan that misses StartButton must
// not fall into the Windows 10 branch (which clears l.left and flips left-side
// lyrics to the right beside the tray).
func TestTaskbarWin11IncompleteScanDoesNotFlipRight(t *testing.T) {
	tray := tbRect{2218, 1392, 2560, 1440}
	bar := tbRect{0, 1392, 2560, 1440}
	// Mirrors Win11's Shell_TrayWnd Win32 children + XAML InputSite without StartButton.
	partial := []tbPart{
		{id: "303", class: "TrayNotifyWnd", r: tray},
		{id: "40965", class: "ReBarWindow32", r: tbRect{1148, 1392, 1324, 1440}},
		{class: "Windows.UI.Input.InputSite.WindowClass", r: bar},
	}
	l := tbLayout{bar: bar, dpi: 96}
	l.find(tray, partial, nil)
	if l.ok || !l.xaml {
		t.Errorf("partial Win11 XAML scan: ok=%v xaml=%v, want ok=false xaml=true", l.ok, l.xaml)
	}
	// Even if UIA omits InputSite too, a host-detected Win11 XAML taskbar stays invalid.
	win32Only := partial[:2]
	l2 := tbLayout{bar: bar, dpi: 96, xaml: true}
	l2.find(tray, win32Only, nil)
	if l2.ok {
		t.Errorf("Win11 XAML host missing StartButton: ok=%v, want false (left=%v right=%v)", l2.ok, l2.left, l2.right)
	}
	// An empty parts list on any taskbar must also stay invalid.
	l3 := tbLayout{bar: bar, dpi: 96}
	l3.find(tray, nil, nil)
	if l3.ok {
		t.Errorf("empty parts list: ok=%v, want false", l3.ok)
	}
}

// A stray animating TaskListButton reported at x=0, or an off-bar popup element
// above the taskbar, must not pull apps to 0 and wipe out the left room.
func TestTaskbarStrayTaskListButtonKeepsLeftRoom(t *testing.T) {
	tray := tbRect{2218, 1392, 2560, 1440}
	bar := tbRect{0, 1392, 2560, 1440}
	parts := []tbPart{
		{id: "TaskbarFrame", class: "Taskbar.TaskbarFrameAutomationPeer", r: bar},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{0, 1392, 44, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{0, 0, 44, 48}}, // off-bar Y
		{id: "StartButton", class: "ToggleButton", r: tbRect{1104, 1392, 1149, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1149, 1392, 1193, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1413, 1392, 1457, 1440}},
		{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2218, 1392, 2560, 1440}},
	}
	l := tbLayout{bar: bar, dpi: 96}
	l.find(tray, parts, nil)
	if !l.ok {
		t.Fatal("layout not ok")
	}
	room, isLeft := l.roomFor("left")
	want := tbRect{52, 1392, 1096, 1440}
	if !isLeft || room != want {
		t.Errorf("roomFor(left) = %v (left=%v), want %v (left=true)", room, isLeft, want)
	}
}

// tbReachSpan keeps width glides within the current room unclipped while never
// spanning across the middle taskbar buttons when jumping rooms or shrinking.
func TestTaskbarReachSpanNeverBridgesAcrossIcons(t *testing.T) {
	leftRoom := tbSpan{8, 1096}
	rightRoom := tbSpan{1465, 2210}
	if got := tbReachSpan(tbSpan{8, 425}, tbSpan{8, 240}, leftRoom, false, 2560); got != (tbSpan{8, 425}) {
		t.Errorf("same-room shrink glide = %v, want {8 425}", got)
	}
	if got := tbReachSpan(tbSpan{8, 425}, tbSpan{1790, 2210}, rightRoom, false, 2560); got != (tbSpan{1790, 2210}) {
		t.Errorf("cross-side jump = %v, want {1790 2210} (must not bridge middle icons)", got)
	}
	if got := tbReachSpan(tbSpan{8, 425}, tbSpan{8, 380}, tbSpan{8, 380}, false, 2560); got != (tbSpan{8, 380}) {
		t.Errorf("narrowed room = %v, want {8 380}", got)
	}
	if got := tbReachSpan(tbSpan{8, 425}, tbSpan{8, 425}, leftRoom, true, 2560); got != (tbSpan{0, 2560}) {
		t.Errorf("dragging = %v, want {0 2560}", got)
	}
}

func TestTaskbarBarOnScreen(t *testing.T) {
	mon := tbRect{0, 0, 2560, 1440}
	if !tbBarOnScreen(tbRect{0, 1392, 2560, 1440}, mon) {
		t.Error("visible bottom taskbar should be on screen")
	}
	if tbBarOnScreen(tbRect{0, 1438, 2560, 1486}, mon) {
		t.Error("auto-hidden collapsed taskbar should not be on screen")
	}
	if tbBarOnScreen(tbRect{0, 1440, 2560, 1488}, mon) {
		t.Error("off-screen taskbar should not be on screen")
	}
}
