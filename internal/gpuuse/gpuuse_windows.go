// Package gpuuse reads how busy the app keeps the GPU, as Task Manager
// counts it, and names the GPU.
package gpuuse

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pdh            = windows.NewLazySystemDLL("pdh.dll")
	pdhOpenQuery   = pdh.NewProc("PdhOpenQueryW")
	pdhAddCounter  = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollect     = pdh.NewProc("PdhCollectQueryData")
	pdhArray       = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhCloseQuery  = pdh.NewProc("PdhCloseQuery")
	enumDisplayDev = windows.NewLazySystemDLL("user32.dll").NewProc("EnumDisplayDevicesW")
)

const (
	pdhDouble   = 0x200
	pdhMoreData = 0x800007D2
)

// A Meter reads how busy the app keeps the GPU.
type Meter struct {
	query, counter uintptr
	buf            []uint64 // aligned for what PDH puts in it
}

// Open starts a meter. The first of a process takes about a second: never
// on the main thread.
func Open() (*Meter, error) {
	if pdh.Load() != nil {
		return nil, errors.New("gpuuse: no pdh.dll")
	}
	m := &Meter{}
	if r, _, _ := pdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&m.query))); r != 0 {
		return nil, fmt.Errorf("gpuuse: no query: %#x", r)
	}
	path, _ := windows.UTF16PtrFromString(fmt.Sprintf(`\GPU Engine(pid_%d_*)\Utilization Percentage`, os.Getpid()))
	if r, _, _ := pdhAddCounter.Call(m.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&m.counter))); r != 0 {
		m.Close()
		return nil, fmt.Errorf("gpuuse: no counter: %#x", r)
	}
	pdhCollect.Call(m.query)
	return m, nil
}

// Read returns how busy the app kept the engine of the GPU it used most
// since the last Read, in percent, and whether Windows tells.
func (m *Meter) Read() (float64, bool) {
	if r, _, _ := pdhCollect.Call(m.query); r != 0 {
		return 0, false
	}
	// PDH_FMT_COUNTERVALUE_ITEM_W, with a double.
	type item struct {
		name   *uint16
		status uint32
		_      uint32
		value  float64
	}
	for range 3 {
		size, n := uint32(len(m.buf)*8), uint32(0)
		var at unsafe.Pointer
		if size > 0 {
			at = unsafe.Pointer(&m.buf[0])
		}
		r, _, _ := pdhArray.Call(m.counter, pdhDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(at))
		if uint32(r) == pdhMoreData {
			m.buf = make([]uint64, size/8+64)
			continue
		}
		if r != 0 || at == nil {
			return 0, false
		}
		busiest := 0.0
		for _, it := range unsafe.Slice((*item)(at), n) {
			if it.status <= 1 { // PDH_CSTATUS_VALID_DATA, or NEW_DATA
				busiest = max(busiest, it.value)
			}
		}
		return min(busiest, 100), true
	}
	return 0, false
}

// Close ends the meter.
func (m *Meter) Close() { pdhCloseQuery.Call(m.query) }

// Name is the GPU the main display is on, "" if the system doesn't say.
func Name() string {
	// DISPLAY_DEVICEW
	var d struct {
		size    uint32
		name    [32]uint16
		text    [128]uint16
		flags   uint32
		id, key [128]uint16
	}
	const primary = 4
	for i := uintptr(0); ; i++ {
		d.size = uint32(unsafe.Sizeof(d))
		if r, _, _ := enumDisplayDev.Call(0, i, uintptr(unsafe.Pointer(&d)), 0); r == 0 {
			return ""
		}
		if d.flags&primary != 0 {
			return windows.UTF16ToString(d.text[:])
		}
	}
}
