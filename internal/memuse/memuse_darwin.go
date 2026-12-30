package memuse

import (
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

var pidRusage = sync.OnceValue(func() (fn func(pid, flavor int32, info unsafe.Pointer) int32) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	if _, err := purego.Dlsym(lib, "proc_pid_rusage"); err != nil {
		return nil
	}
	purego.RegisterLibFunc(&fn, lib, "proc_pid_rusage")
	return fn
})

func process() (private, commit uint64, shared bool) {
	read := pidRusage()
	if read == nil {
		return 0, 0, false
	}
	// rusage_info_v0: a uuid of 16 bytes, then ten numbers of 64 bits, the
	// eighth of which is ri_phys_footprint.
	var info [12]uint64
	if read(int32(os.Getpid()), 0, unsafe.Pointer(&info)) != 0 {
		return 0, 0, false
	}
	return info[9], 0, false
}
