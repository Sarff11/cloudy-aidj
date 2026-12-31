package store

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"
)

// RenameRetrying renames from over to. On Windows a file open elsewhere,
// being read, cannot be replaced until it is let go, so for half a second
// it tries again, waiting longer each time (#320).
func RenameRetrying(from, to string) error {
	err := os.Rename(from, to)
	for wait := time.Millisecond; err != nil && heldOpen(err) && wait < 512*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// heldOpen is whether a rename or a read failed only for another handle on the
// file: access denied, a sharing violation or a lock on it, on Windows.
func heldOpen(err error) bool {
	const (
		sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
		lockViolation    = syscall.Errno(33) // ERROR_LOCK_VIOLATION
	)
	return runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, sharingViolation) || errors.Is(err, lockViolation))
}
