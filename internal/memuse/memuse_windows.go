package memuse

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// counters is PROCESS_MEMORY_COUNTERS_EX2.
type counters struct {
	size, faults                    uint32
	peakWorkingSet, workingSet      uintptr
	peakPaged, paged                uintptr
	peakNonPaged, nonPaged          uintptr
	pagefile, peakPagefile, private uintptr
	privateWorkingSet               uintptr
	sharedCommit                    uint64
}

func process() (private, commit uint64, shared bool) {
	var c counters
	read := func(size uintptr) bool {
		c.size = uint32(size)
		ok, _, _ := procMemoryInfo.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)), size)
		return ok != 0
	}
	if read(unsafe.Sizeof(c)) {
		return uint64(c.privateWorkingSet), uint64(c.private), false
	}
	// Before the updates of September 2023 Windows doesn't know the last
	// two: the working set, with what it shares, is the nearest.
	if read(unsafe.Offsetof(c.privateWorkingSet)) {
		return uint64(c.workingSet), uint64(c.private), true
	}
	return 0, 0, false
}
