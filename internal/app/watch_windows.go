package app

import (
	"sync"

	"golang.org/x/sys/windows"
)

// watchFolder calls changed, on a goroutine of its own, each time something
// in dir or the folders below it is added, removed, renamed or written, and
// lost once, instead, if dir goes away and is watched no more. It returns
// what stops it, or nil when dir cannot be watched.
func watchFolder(dir string, changed, lost func()) (stop func()) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil
	}
	h, err := windows.CreateFile(path, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil
	}
	got, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil
	}
	quit, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(got)
		windows.CloseHandle(h)
		return nil
	}
	const mask = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
	// What changed is not read: the folders are read again. Windows writes
	// here while the goroutine waits, so neither may be on its stack, which
	// moves: they are made out here for that.
	buf, ov := make([]byte, 16<<10), new(windows.Overlapped)
	watch := func() error {
		*ov = windows.Overlapped{HEvent: got}
		return windows.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), true, mask, nil, ov, 0)
	}
	// Changes count from the first call, so it comes before the return: the
	// caller reads the folder next.
	if watch() != nil {
		// Its drive cannot say what changes in it.
		windows.CloseHandle(got)
		windows.CloseHandle(quit)
		windows.CloseHandle(h)
		return nil
	}
	var mu sync.Mutex // quit is open until ended
	ended := false
	go func() {
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			ended = true
			windows.CloseHandle(got)
			windows.CloseHandle(quit)
			windows.CloseHandle(h)
		}()
		for {
			ev, err := windows.WaitForMultipleObjects([]windows.Handle{got, quit}, false, windows.INFINITE)
			if err != nil || ev != windows.WAIT_OBJECT_0 {
				// Stopped: the read is cancelled, and waited for, before
				// its buffer and handle go.
				windows.CancelIoEx(h, ov)
				var n uint32
				windows.GetOverlappedResult(h, ov, &n, true)
				return
			}
			changed()
			if watch() != nil {
				lost()
				return
			}
		}
	}()
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if !ended {
			windows.SetEvent(quit)
		}
	}
}
