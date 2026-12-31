// Package store keeps Cloudy's v2 data and migrates its 1.5 files.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Dir returns the v2 directory under the app data directory.
func Dir(appDataDir string) string { return filepath.Join(appDataDir, "v2") }

// ErrCorrupt identifies a file that could not be decoded as the requested data.
var ErrCorrupt = errors.New("corrupt JSON data")

// ErrUnread says a file was not written: it is there, and what it holds could
// not be read, so that what would be written lacks it.
var ErrUnread = errors.New("not read, so not written over")

// failed are the files there whose last read made nothing of them, and why:
// the app goes on without what they hold, and would save as much over it.
var failed struct {
	sync.Mutex
	files map[string]error
}

func noteRead(path string, err error) {
	path = filepath.Clean(path)
	failed.Lock()
	defer failed.Unlock()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		delete(failed.files, path)
		return
	}
	log.Println("reading:", err)
	if failed.files == nil {
		failed.files = map[string]error{}
	}
	failed.files[path] = err
}

// ReadJSON reads path into dst. A missing file satisfies errors.Is(err, os.ErrNotExist).
// One in use by another program is tried again for half a second. A file
// that is there and was not read is not lost to the next write (Keep).
func ReadJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	for wait := time.Millisecond; err != nil && heldOpen(err) && wait < 512*time.Millisecond; wait *= 2 {
		time.Sleep(wait)
		data, err = os.ReadFile(path)
	}
	if err == nil {
		if err = decode(data, dst); err != nil {
			err = fmt.Errorf("%s: %w", path, err)
		}
	}
	noteRead(path, err)
	return err
}

// Keep is called before the file at path is written over. One that did not
// parse is copied to path.bad first; one that could not be read at all, as it
// may well be whole, is not to be written: that is ErrUnread.
func Keep(path string) error {
	path = filepath.Clean(path)
	failed.Lock()
	defer failed.Unlock()
	err := failed.files[path]
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrCorrupt) {
		return fmt.Errorf("%s: %w", path, ErrUnread)
	}
	data, err := os.ReadFile(path)
	if err == nil {
		err = os.WriteFile(path+".bad", data, 0o600)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(failed.files, path)
	return nil
}

func decode(data []byte, dst any) error {
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return nil
}

// WriteJSON commits a JSON file and verifies the bytes at its final path.
func WriteJSON(path string, value any) error {
	if err := Keep(path); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(part)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := RenameRetrying(f.Name(), path); err != nil {
		return err
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(saved, data) {
		return fmt.Errorf("%s: read-back differs after write", path)
	}
	return nil
}
