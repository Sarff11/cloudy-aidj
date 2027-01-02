package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/local"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
)

// Songs from the listener's computer go up to their cloud drive one at a
// time, as downloads come down: one uploading, those waiting behind it, and
// those that failed, kept across launches to be tried again.

var cloudUploadExts = []string{"mp3", "flac", "m4a", "ogg", "wav", "ape", "aac", "wma"}

// uploadToCloud sends a file to the cloud drive; tests replace it.
var uploadToCloud = func(ctx context.Context, path string, meta music.UploadMeta, progress func(sent, total int64)) (string, error) {
	cloud := accountExtensions().Cloud
	if cloud == nil {
		return "", music.ErrUnsupported
	}
	return cloud.Upload(ctx, path, meta, progress)
}

// chooseUploadFiles asks for the songs to upload; tests replace it.
var chooseUploadFiles = func(parent *mygo.Window) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      parent,
		Title:       "选择要上传到云盘的音乐",
		ButtonLabel: "上传",
		Multiple:    true,
		Filters:     []mygo.FileFilter{{Name: "音乐", Extensions: cloudUploadExts}},
	})
}

// cloudUpload is a song waiting to go up, or that went up and failed, as its
// file's tags name it.
type cloudUpload struct {
	Path   string `json:"path"`
	Title  string `json:"title,omitempty"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Reason string `json:"reason,omitempty"` // why it failed, in the queue's file
	// Lists are the playlists it goes into once it is up.
	Lists []music.Ref `json:"lists,omitempty"`
}

// name is what the upload is listed as.
func (u cloudUpload) name() string {
	if u.Title != "" {
		return u.Title
	}
	base := filepath.Base(u.Path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// fileKey names an upload by its file.
type fileKey struct{}

func (fileKey) key(u cloudUpload) string { return uploadKey(u.Path) }

// uploadKey compares paths as the system does: without regard to case on
// Windows.
func uploadKey(path string) string {
	path = filepath.Clean(path)
	if filepath.Separator == '\\' {
		return strings.ToLower(path)
	}
	return path
}

// readUpload reads what a file's tags say of it, for the list and for the
// drive.
func readUpload(path string) (cloudUpload, error) {
	info, err := os.Stat(path)
	if err != nil {
		return cloudUpload{}, err
	}
	if info.IsDir() {
		return cloudUpload{}, errors.New("is a folder")
	}
	u := cloudUpload{Path: path, Size: info.Size()}
	if s, err := local.Read(path); err == nil {
		u.Title, u.Artist, u.Album = s.Title, s.Artist, s.Album
	}
	return u, nil
}

// uploadable reports whether the cloud drive takes a file of path's kind.
func uploadable(path string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	return slices.Contains(cloudUploadExts, ext)
}

// pickUploads asks for songs, and queues those chosen. The dialog waits for
// the main thread, which shows it.
func (a *app) pickUploads() {
	if accountExtensions().Cloud == nil {
		return
	}
	if a.profile == nil {
		a.toast = "登录后才能上传到云盘"
		a.redraw()
		return
	}
	win := a.win
	go func() {
		paths, err := chooseUploadFiles(win)
		if err != nil || len(paths) == 0 {
			return
		}
		var items []cloudUpload
		skipped := 0
		for _, p := range paths {
			if !uploadable(p) {
				skipped++
				continue
			}
			u, err := readUpload(p)
			if err != nil {
				skipped++
				continue
			}
			items = append(items, u)
		}
		a.post(func() { a.queueUploads(items, skipped) })
	}()
}

// queueUploads adds songs to what goes up, those queued already once.
func (a *app) queueUploads(items []cloudUpload, skipped int) {
	if a.uploadQueuePath() != "" && !a.up.queue.restored {
		a.restoreUploadQueue()
		if !a.up.queue.restored {
			return
		}
	}
	added, joined := 0, false
	for _, u := range items {
		u.Reason = ""
		// Asked for before, for another playlist, it goes into both.
		if was := a.up.queue.find(uploadKey(u.Path)); was != nil {
			joined = joined || len(u.Lists) > 0
			u.Lists = withLists(was.Lists, u.Lists)
			was.Lists = u.Lists
		}
		if a.up.queue.add(u) {
			added++
		}
	}
	switch {
	case added == 0 && joined:
		a.toast = "上传完成后会加入歌单"
	case added == 1 && skipped == 0:
		a.toast = "已加入上传：" + items[len(items)-1].name()
	case added > 0 && skipped > 0:
		a.toast = "已加入上传 " + strconv.Itoa(added) + " 首，" + strconv.Itoa(skipped) + " 个文件不是云盘支持的音乐"
	case added > 0:
		a.toast = "已加入上传 " + strconv.Itoa(added) + " 首"
	case skipped > 0:
		a.toast = "所选文件不是云盘支持的音乐"
	default:
		a.toast = "这些歌曲已经在上传列表里"
	}
	a.pumpUpload()
	a.saveUploadQueue()
	a.redraw()
}

// pumpUpload starts the next song queued, unless one is going up.
func (a *app) pumpUpload() {
	q := &a.up.queue
	u, ok := q.next()
	if !ok {
		if q.running == nil && a.up.sentSome {
			// The drive changed: read it again once all went up.
			a.up.sentSome = false
			a.loadCloud(true)
		}
		return
	}
	meta := music.UploadMeta{Title: u.Title, Artist: u.Artist, Album: u.Album}
	upload := uploadToCloud
	q.run(u, a.postUpload, a.postQuiet(a.uploadProgressShown), func(ctx context.Context, progress func(done, size int64)) func() {
		id, err := upload(ctx, u.Path, meta, progress)
		if err == nil {
			err = listUploaded(ctx, id, u.Lists)
		}
		return func() {
			// Asked into another playlist as it went up: once more, which
			// takes no time for a file the drive has.
			late := *q.running
			late.Lists = slices.DeleteFunc(slices.Clone(late.Lists), func(r music.Ref) bool { return slices.Contains(u.Lists, r) })
			a.finishUpload(err)
			if err == nil && len(late.Lists) > 0 {
				a.queueUploads([]cloudUpload{late}, 0)
			}
		}
	})
	q.size = u.Size
}

// uploadProgressShown reports whether how far the song going up has come
// is on screen: on the cloud drive's page, or in the queue's window.
func (a *app) uploadProgressShown() bool {
	return a.up.view.open || a.route.page == pageCloud && !a.nowPlaying
}

// finishUpload says how the song went, and starts the next one queued.
func (a *app) finishUpload(err error) {
	q := &a.up.queue
	u := q.finish()
	if err == nil {
		q.went(u)
	}
	switch {
	case err == nil:
		a.toast = "已上传到云盘：" + u.name()
		if len(u.Lists) > 0 {
			a.toast = "已上传并加入歌单：" + u.name()
			for _, list := range u.Lists {
				a.playlistChanged(list)
			}
		}
		a.up.sentSome = true
	case errors.Is(err, context.Canceled):
		a.toast = "已取消上传"
	case errors.Is(err, os.ErrNotExist):
		a.toast = "上传失败：找不到文件"
		q.fail(u, "找不到文件")
	case errors.Is(err, music.ErrPublishPending):
		a.toast = "发布结果待确认，请先查看云盘：" + u.name()
		q.fail(u, "发布结果待确认，请先查看云盘")
	case errors.Is(err, music.ErrCloudFull):
		a.toast = "云盘空间不足"
		q.fail(u, "云盘空间不足")
	case networkFailed(err) && q.hold(u, func() { a.post(a.pumpUpload) }):
		if q.held == 1 {
			a.toast = "网络不通，稍后接着上传"
		}
		a.saveUploadQueue()
		a.redraw()
		return
	case errors.Is(err, errNotListed):
		a.toast = "已上传到云盘，没能加入歌单：" + u.name()
		a.up.sentSome = true
		q.fail(u, "已上传，没能加入歌单")
	default:
		a.toast = "上传失败：" + u.name()
		q.fail(u, uploadReason(err))
	}
	a.pumpUpload()
	a.saveUploadQueue()
	a.redraw()
}

// uploadReason is why an upload failed, short enough for its row: what the
// source said of it, without the kind of error it is.
func uploadReason(err error) string {
	msg := refusal(err)
	if msg == "" {
		msg = err.Error()
	}
	msg = strings.TrimPrefix(msg, "netease: ")
	if r := []rune(msg); len(r) > 60 {
		msg = string(r[:60]) + "…"
	}
	return msg
}

// retryUploads queues again the failed songs of keys, their uploadKey, or
// all of them for none.
func (a *app) retryUploads(keys ...string) {
	if n := a.up.queue.retry(keys...); n > 0 {
		a.toast = "重新上传 " + strconv.Itoa(n) + " 首"
	}
	a.pumpUpload()
	a.saveUploadQueue()
	a.redraw()
}

// cancelUpload stops the song going up and goes on with the queue.
func (a *app) cancelUpload() {
	if !a.up.queue.stop() {
		return
	}
	a.toast = "已取消上传"
	a.pumpUpload()
	a.saveUploadQueue()
	a.redraw()
}

// uploadQueuePath is where the queue of the account signed in is kept,
// beside the settings: none while nobody is signed in, or for settings that
// were never loaded, as in tests. Each account has its own, as the songs
// go up to its drive.
func (a *app) uploadQueuePath() string {
	if a.settings.path == "" || a.up.user == 0 {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settings.path), "upload-queue-"+strconv.FormatInt(a.up.user, 10)+".json")
}

// oldUploadQueuePath is where versions up to 1.2.6 kept the queue, for
// whoever was signed in.
func (a *app) oldUploadQueuePath() string {
	return filepath.Join(filepath.Dir(a.settings.path), "upload-queue.json")
}

// saveUploadQueue keeps the queue, so that what waits, or went up as the app
// quit, goes up once it opens again. The songs that failed are kept with
// why, in their Reason.
func (a *app) saveUploadQueue() {
	if !a.up.queue.restored {
		return
	}
	var failed []cloudUpload
	for _, f := range a.up.queue.failed {
		u := f.item
		u.Reason = f.reason
		failed = append(failed, u)
	}
	path := a.uploadQueuePath()
	queue := a.up.queue.kept()
	if store.Path(path) == path {
		saveQueueFile(path, queue, failed)
		return
	}
	account := neteaseRef(a.up.user)
	current := store.UploadQueue{Account: &account}
	for _, job := range queue {
		current.Queue = append(current.Queue, store.UploadJob(job))
	}
	for _, job := range failed {
		current.Failed = append(current.Failed, store.UploadJob(job))
	}
	store.Save(path, current, queueFile[cloudUpload, cloudUpload]{queue, failed})
}

func legacyUploads(q store.UploadQueue) queueFile[store.UploadJob, store.UploadJob] {
	return queueFile[store.UploadJob, store.UploadJob]{q.Queue, q.Failed}
}

// restoreUploadQueue picks the queue of the account signed in up where the
// app left it, once the listener's session is back: the drive is theirs. A
// queue kept by an earlier version goes to the first sign-in without its own queue.
func (a *app) restoreUploadQueue() {
	q := &a.up.queue
	path := a.uploadQueuePath()
	if q.restored || path == "" {
		return
	}
	old := a.oldUploadQueuePath()
	var queue []cloudUpload
	var failed []failedJob[cloudUpload]
	if store.Path(path) != path {
		var kept store.UploadQueue
		err := store.ReadJSON(store.Path(path), &kept)
		if errors.Is(err, os.ErrNotExist) && store.Path(old) != old {
			err = store.ReadJSON(store.Path(old), &kept)
			if err == nil && (kept.Account == nil || *kept.Account == neteaseRef(a.up.user)) {
				account := neteaseRef(a.up.user)
				kept.Account = &account
				if store.WriteJSON(store.Path(old), kept) != nil || store.Save(path, kept, legacyUploads(kept)) != nil {
					return
				}
				store.Save(old, store.UploadQueue{Account: &account}, legacyUploads(store.UploadQueue{}))
			}
		}
		q.restored = true
		if err != nil || kept.Account == nil || *kept.Account != neteaseRef(a.up.user) {
			return
		}
		for _, job := range kept.Queue {
			if kept.Imported {
				failed = append(failed, failedJob[cloudUpload]{cloudUpload(job), "已暂停"})
			} else {
				queue = append(queue, cloudUpload(job))
			}
		}
		for _, job := range kept.Failed {
			reason := job.Reason
			job.Reason = ""
			failed = append(failed, failedJob[cloudUpload]{cloudUpload(job), reason})
		}
	} else {
		if store.Path(old) == old {
			if err := migrateOldUploadQueue(old, path, a.up.user); err != nil {
				a.toast = "旧上传列表迁移失败，已保留旧列表"
				a.redraw()
				return
			}
		}
		q.restored = true
		kept, ok := readQueueFile[cloudUpload, cloudUpload](path)
		if !ok {
			return
		}
		queue = kept.Queue
		for _, u := range kept.Failed {
			reason := u.Reason
			u.Reason = ""
			failed = append(failed, failedJob[cloudUpload]{u, reason})
		}
	}
	q.restore(queue, failed)
	if len(queue) > 0 {
		a.toast = "继续上传上次没完成的歌曲"
	}
	a.pumpUpload()
	a.redraw()
}

// migrateOldUploadQueue records which account claimed these legacy jobs before
// writing them. A restart between committing and removing the old file can
// then recognize the committed copy and finish for the same account.
func migrateOldUploadQueue(old, path string, user int64) error {
	data, err := os.ReadFile(old)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var legacy queueFile[cloudUpload, cloudUpload]
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil // Keep unreadable legacy contents on disk.
	}

	ownerPath := old + ".owner"
	fingerprint := fmt.Sprintf("%x ", sha256.Sum256(data))
	claim := fingerprint + strconv.FormatInt(user, 10)
	owner, err := os.ReadFile(ownerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	claimed := strings.HasPrefix(string(owner), fingerprint)
	if claimed && string(owner) != claim {
		return nil
	}

	current, err := os.ReadFile(path)
	switch {
	case err == nil:
		if !claimed {
			return nil // A queue already belongs to this account.
		}
		if !bytes.Equal(current, data) {
			return errors.New("saved upload queue differs from the claimed legacy queue")
		}
	case errors.Is(err, os.ErrNotExist):
		if !claimed {
			if err := writeFileAtomic(ownerPath, []byte(claim), 0o600); err != nil {
				return err
			}
		}
		if err := writeFileAtomic(path, data, 0o600); err != nil {
			return err
		}
	default:
		return err
	}
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	os.Remove(ownerPath)
	return nil
}

// uploadsFor gives the queue to the account now signed in, prof, or to
// nobody. The songs of the account that was signed in stop going up, as
// they would land on another's drive: they are kept for it, and go up
// again once it signs back in.
func (a *app) uploadsFor(prof *music.Account) {
	var id int64
	if prof != nil {
		id = neteaseNum(prof.ID)
	}
	if id != a.up.user {
		if a.up.user != 0 {
			a.leaveUploads()
		}
		a.up.user = id
	}
	a.restoreUploadQueue()
}

// leaveUploads stops the upload under way and puts the queue away for the
// account it was for.
func (a *app) leaveUploads() {
	busy := a.up.queue.count() > 0
	a.saveUploadQueue()
	a.up.queue.reset()
	a.up.sentSome = false
	if busy {
		a.toast = "账号已切换，已停止上传"
	}
}
