package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procGetDisplayConfigBufferSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig          = user32.NewProc("QueryDisplayConfig")
	procDisplayConfigGetDeviceInfo  = user32.NewProc("DisplayConfigGetDeviceInfo")
)

// flatMaterialOf tells whether Mica is one flat color in the window hwnd:
// with transparency effects off, or over a desktop of plain black, which it
// keeps the lightness of its own over. Any other desktop tints it. Windows
// before 11 22H2 have no Mica here: the page lies over a background of the
// app's.
func flatMaterialOf(hwnd uintptr) flatMaterial {
	if windows.RtlGetVersion().BuildNumber < 22621 {
		return flatMaterial{}
	}
	m := flatMaterial{known: regDWORD(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "EnableTransparency", 1) == 0}
	const solid = 1 // BackgroundType: a picture is 0, a slideshow 2, Spotlight 3
	if !m.known && regDWORD(`Software\Microsoft\Windows\CurrentVersion\Explorer\Wallpapers`, "BackgroundType", 0) == solid {
		if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Colors`, registry.QUERY_VALUE); err == nil {
			c, _, err := k.GetStringValue("Background")
			k.Close()
			m.known = err == nil && c == "0 0 0"
		}
	}
	if m.known {
		on, ok := advancedColor(hwnd)
		m = flatMaterial{known: ok, linear: ok && on}
	}
	return m
}

// displayOf is the display most of the window hwnd is on.
func displayOf(hwnd uintptr) uintptr {
	mon, _, _ := procMonitorFromWindowDesk.Call(hwnd, 2 /* nearest */)
	return mon
}

func regDWORD(path, name string, missing uint64) uint64 {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return missing
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return missing
	}
	return v
}

// displayPath is a DISPLAYCONFIG_PATH_INFO, of which only where the picture
// comes from and goes to is read, and displayInfo a
// DISPLAYCONFIG_DEVICE_INFO_HEADER.
type (
	displayPath struct {
		srcAdapter  [2]uint32
		srcID, _, _ uint32
		dstAdapter  [2]uint32
		dstID       uint32
		_           [10]uint32
	}
	displayInfo struct {
		kind, size uint32
		adapter    [2]uint32
		id         uint32
	}
)

// advancedColor reports whether the display the window hwnd is on shows HDR,
// or manages colors itself, for which Windows blends windows in linear light;
// ok is false where it cannot tell.
func advancedColor(hwnd uintptr) (on, ok bool) {
	var mi struct {
		size          uint32
		monitor, work [4]int32
		flags         uint32
		device        [32]uint16
	}
	mi.size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(displayOf(hwnd), uintptr(unsafe.Pointer(&mi))); r == 0 {
		return false, false
	}
	const active = 2 // QDC_ONLY_ACTIVE_PATHS
	var np, nm uint32
	if r, _, _ := procGetDisplayConfigBufferSizes.Call(active, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&nm))); r != 0 || np == 0 || nm == 0 {
		return false, false
	}
	paths, modes := make([]displayPath, np), make([][64]byte, nm)
	if r, _, _ := procQueryDisplayConfig.Call(active, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&paths[0])),
		uintptr(unsafe.Pointer(&nm)), uintptr(unsafe.Pointer(&modes[0])), 0); r != 0 {
		return false, false
	}
	for _, p := range paths[:np] {
		src := struct {
			displayInfo
			name [32]uint16
		}{displayInfo: displayInfo{kind: 1 /* GET_SOURCE_NAME */, adapter: p.srcAdapter, id: p.srcID}}
		src.size = uint32(unsafe.Sizeof(src))
		if r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&src))); r != 0 ||
			windows.UTF16ToString(src.name[:]) != windows.UTF16ToString(mi.device[:]) {
			continue
		}
		color := struct {
			displayInfo
			value, encoding, bits uint32
		}{displayInfo: displayInfo{kind: 9 /* GET_ADVANCED_COLOR_INFO */, adapter: p.dstAdapter, id: p.dstID}}
		color.size = uint32(unsafe.Sizeof(color))
		if r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&color))); r != 0 {
			return false, false
		}
		const enabled = 1 << 1
		return color.value&enabled != 0, true
	}
	return false, false
}
