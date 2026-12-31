package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// What the download and upload queues hold, read the same way before and
// after the queues share their code.

type runningDownload struct{ ID int64 }

func dlRunning(a *app) (runningDownload, bool) {
	tr, ok := a.dl.queue.current()
	return runningDownload{trackNum(tr)}, ok
}

func dlWaiting(a *app) []int64 {
	var ids []int64
	for _, tr := range a.dl.queue.waiting {
		ids = append(ids, trackNum(tr))
	}
	return ids
}

func dlFailed(a *app) map[int64]string {
	out := map[int64]string{}
	for _, f := range a.dl.queue.failed {
		out[trackNum(f.item)] = f.reason
	}
	return out
}

func upRunning(a *app) (cloudUpload, bool) { return a.up.queue.current() }

func upWaiting(a *app) []string {
	var out []string
	for _, u := range a.up.queue.waiting {
		out = append(out, u.Title)
	}
	return out
}

func upFailed(a *app) map[string]string {
	out := map[string]string{}
	for _, f := range a.up.queue.failed {
		out[f.item.Title] = f.reason
	}
	return out
}

// queueDownloadApp is an app whose downloads wait until cancelled, with its
// queue kept in a file.
func queueDownloadApp(t *testing.T) *app {
	t.Helper()
	a := testDownloadApp(t)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	old := fetchDownload
	fetchDownload = func(ctx context.Context, tr music.Track, level, dir string, _ download.Layout, progress download.Progress) (download.Item, error) {
		<-ctx.Done()
		return download.Item{}, ctx.Err()
	}
	t.Cleanup(func() { fetchDownload = old })
	return a
}

func qsong(id int64, name string) music.Track {
	return fixtureTrack(id, music.Track{Name: name, Duration: 200000})
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Songs download one at a time in order; one that fails is kept with why,
// the next starts, and trying again queues it at the end.
func TestDownloadQueueFailAndRetry(t *testing.T) {
	a := queueDownloadApp(t)
	for _, tr := range []music.Track{qsong(1, "一"), qsong(2, "二"), qsong(3, "三")} {
		a.startDownload(tr)
	}
	if tr, ok := dlRunning(a); !ok || tr.ID != 1 || !sameIDs(dlWaiting(a), []int64{2, 3}) {
		t.Fatalf("running %v %v, waiting %v", tr.ID, ok, dlWaiting(a))
	}
	a.finishDownload(download.Item{}, errors.New("断网了"))
	if dlFailed(a)[1] != "断网了" || a.toast != "下载失败：断网了" {
		t.Fatalf("failed %v, toast %q", dlFailed(a), a.toast)
	}
	if tr, _ := dlRunning(a); tr.ID != 2 || !sameIDs(dlWaiting(a), []int64{3}) {
		t.Fatalf("next not started: running %d waiting %v", tr.ID, dlWaiting(a))
	}
	a.finishDownload(download.Item{}, music.Fail(music.ErrUnavailable, "这首歌需要 VIP 才能播放"))
	if dlFailed(a)[2] != "没有下载权限" {
		t.Fatalf("failed %v", dlFailed(a))
	}

	a.retryDownloads(neteaseRef(1).Key())
	if len(dlFailed(a)) != 1 || !sameIDs(dlWaiting(a), []int64{1}) || a.toast != "重新下载 1 首" {
		t.Fatalf("retry one: failed %v waiting %v toast %q", dlFailed(a), dlWaiting(a), a.toast)
	}
	a.retryDownloads()
	if len(dlFailed(a)) != 0 || !sameIDs(dlWaiting(a), []int64{1, 2}) {
		t.Fatalf("retry all: failed %v waiting %v", dlFailed(a), dlWaiting(a))
	}

	// Asked for again, a song that failed is queued, not listed twice.
	a.finishDownload(download.Item{}, errors.New("x")) // 3 fails, 1 starts
	a.startDownload(qsong(3, "三"))
	if _, failed := dlFailed(a)[3]; failed || !sameIDs(dlWaiting(a), []int64{2, 3}) {
		t.Fatalf("asked again: failed %v waiting %v", dlFailed(a), dlWaiting(a))
	}
	a.clearDownloadQueue()
}

// One song taken out: the one downloading is cancelled and the next
// starts, one waiting leaves the queue, one that failed is forgotten.
func TestDownloadQueueRemove(t *testing.T) {
	a := queueDownloadApp(t)
	for _, tr := range []music.Track{qsong(1, "一"), qsong(2, "二"), qsong(3, "三"), qsong(4, "四")} {
		a.startDownload(tr)
	}
	a.finishDownload(download.Item{}, errors.New("x")) // 1 fails, 2 starts
	a.removeDownload(neteaseRef(3).Key())
	if !sameIDs(dlWaiting(a), []int64{4}) || a.toast != "已从下载队列移除：三" {
		t.Fatalf("waiting %v toast %q", dlWaiting(a), a.toast)
	}
	a.removeDownload(neteaseRef(2).Key())
	if tr, _ := dlRunning(a); tr.ID != 4 || a.toast != "已取消下载" {
		t.Fatalf("running %d toast %q", tr.ID, a.toast)
	}
	a.removeDownload(neteaseRef(1).Key())
	if len(dlFailed(a)) != 0 {
		t.Fatalf("failed %v", dlFailed(a))
	}
	a.clearDownloadQueue()
	if _, ok := dlRunning(a); ok || len(dlWaiting(a)) != 0 || a.toast != "已清空下载队列" {
		t.Fatalf("not cleared: waiting %v toast %q", dlWaiting(a), a.toast)
	}
}

// The queue kept across launches is a file the earlier versions wrote too:
// the song downloading first, then those waiting, and those that failed
// with why. The next launch reads it and starts again.
func TestDownloadQueueFile(t *testing.T) {
	a := queueDownloadApp(t)
	a.startDownload(qsong(1, "一"))
	a.startDownload(qsong(2, "二"))
	a.startDownload(qsong(3, "三"))
	a.finishDownload(download.Item{}, errors.New("坏了")) // 1 fails, 2 starts

	b, err := os.ReadFile(a.downloadQueuePath())
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Queue  []struct{ ID int64 } `json:"queue"`
		Failed []struct {
			Track  struct{ ID int64 } `json:"track"`
			Reason string             `json:"reason"`
		} `json:"failed"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Queue) != 2 || file.Queue[0].ID != 2 || file.Queue[1].ID != 3 ||
		len(file.Failed) != 1 || file.Failed[0].Track.ID != 1 || file.Failed[0].Reason != "坏了" {
		t.Fatalf("kept %s", b)
	}
	a.clearDownloadQueue()

	old := `{"queue":[{"id":7,"name":"七"},{"id":8,"name":"八"}],"failed":[{"track":{"id":9,"name":"九"},"reason":"没有下载权限"}]}`
	c := queueDownloadApp(t)
	if err := os.WriteFile(c.downloadQueuePath(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c.restoreDownloadQueue()
	if tr, ok := dlRunning(c); !ok || tr.ID != 7 || !sameIDs(dlWaiting(c), []int64{8}) || dlFailed(c)[9] != "没有下载权限" {
		t.Fatalf("restored running %d waiting %v failed %v", tr.ID, dlWaiting(c), dlFailed(c))
	}
	if c.toast != "继续下载上次没完成的歌曲" {
		t.Fatalf("toast %q", c.toast)
	}
	c.restoreDownloadQueue()
	if !sameIDs(dlWaiting(c), []int64{8}) {
		t.Fatalf("restored twice: %v", dlWaiting(c))
	}
	c.clearDownloadQueue()
}

// The upload queue's file keeps the failed songs with their reason inline,
// as the earlier versions wrote it, and reads back so.
func TestUploadQueueFile(t *testing.T) {
	a := uploadTestApp(t)
	a.queueUploads([]cloudUpload{
		{Path: `C:\Music\a.mp3`, Title: "甲", Size: 1},
		{Path: `C:\Music\b.mp3`, Title: "乙", Size: 2},
	}, 0)
	a.finishUpload(errors.New("netease: 太大了"))
	b, err := os.ReadFile(a.uploadQueuePath())
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Queue  []cloudUpload `json:"queue"`
		Failed []cloudUpload `json:"failed"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Queue) != 1 || file.Queue[0].Title != "乙" || len(file.Failed) != 1 || file.Failed[0].Reason != "太大了" {
		t.Fatalf("kept %s", b)
	}
	a.clearUploadQueue()

	old := `{"queue":[{"path":"C:\\Music\\c.mp3","title":"丙","size":3}],"failed":[{"path":"C:\\Music\\d.mp3","title":"丁","reason":"云盘空间不足"}]}`
	c := uploadTestApp(t)
	if err := os.WriteFile(c.uploadQueuePath(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c.restoreUploadQueue()
	if u, ok := upRunning(c); !ok || u.Title != "丙" || upFailed(c)["丁"] != "云盘空间不足" {
		t.Fatalf("restored running %+v failed %v", u, upFailed(c))
	}
	c.clearUploadQueue()
}

// One upload taken out, as one download: cancelled while it goes up, out
// of the queue while it waits, forgotten once it failed; and the chosen
// ones go together.
func TestUploadQueueRemove(t *testing.T) {
	a := uploadTestApp(t)
	a.queueUploads([]cloudUpload{
		{Path: `C:\Music\a.mp3`, Title: "甲"}, {Path: `C:\Music\b.mp3`, Title: "乙"},
		{Path: `C:\Music\c.mp3`, Title: "丙"}, {Path: `C:\Music\d.mp3`, Title: "丁"},
	}, 0)
	a.finishUpload(errors.New("x")) // 甲 fails, 乙 starts
	a.removeUpload(uploadKey(sameFile(`C:\Music\c.mp3`)))
	if w := upWaiting(a); len(w) != 1 || w[0] != "丁" || a.toast != "已从上传列表移除：丙" {
		t.Fatalf("waiting %v toast %q", w, a.toast)
	}
	a.removeUpload(uploadKey(`C:\Music\b.mp3`))
	if u, _ := upRunning(a); u.Title != "丁" || a.toast != "已取消上传" {
		t.Fatalf("running %+v toast %q", u, a.toast)
	}
	a.openUploadQueue()
	a.up.view.selected[uploadKey(`C:\Music\a.mp3`)] = true
	a.up.view.selected[uploadKey(`C:\Music\d.mp3`)] = true
	a.cancelSelectedUploads()
	if _, ok := upRunning(a); ok || len(upFailed(a)) != 0 || a.toast != "已取消 2 项上传" {
		t.Fatalf("failed %v toast %q", upFailed(a), a.toast)
	}
}

// The failed queue distinguishes a missing license from an account restriction.
func TestDownloadNoCopyright(t *testing.T) {
	a := queueDownloadApp(t)
	for i, err := range []error{music.Fail(music.ErrNoCopyright, "plugin")} {
		id := int64(i + 1)
		a.startDownload(qsong(id, "song"))
		a.finishDownload(download.Item{}, err)
		if dlFailed(a)[id] != "暂无版权" {
			t.Fatal(dlFailed(a))
		}
	}
}

// Cancelled while its tags are written, a song leaves nothing in the folder;
// quitting waits for that, and the song is downloaded again next time.
func TestDownloadLeftWhileTagged(t *testing.T) {
	a := queueDownloadApp(t)
	path := filepath.Join(a.settings.DownloadFolder, "x.mp3")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	fetchDownload = func(context.Context, music.Track, string, string, download.Layout, download.Progress) (download.Item, error) {
		return download.Item{Track: qsong(1, "x"), Path: path}, os.WriteFile(path, []byte("ID3"), 0o644)
	}
	tagging, leaving := make(chan bool), make(chan bool)
	old := tagDownload
	defer func() { tagDownload = old }()
	tagDownload = func(context.Context, download.Item) bool {
		close(tagging)
		<-leaving
		return true
	}
	a.startDownload(qsong(1, "x"))
	<-tagging
	time.AfterFunc(20*time.Millisecond, func() { close(leaving) })
	a.dl.queue.leave()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the song is left in the folder: %v", err)
	}
	next := queueDownloadApp(t)
	next.settings.path = a.settings.path
	next.restoreDownloadQueue()
	if tr, ok := dlRunning(next); !ok || tr.ID != 1 {
		t.Errorf("downloading %v, %v", tr, ok)
	}
	next.dl.queue.reset()
}

// Quitting does not wait for the cover and the lyrics of the song just
// downloaded: a picture may take half a minute, and the quit has a second.
func TestDownloadLeftWhileItsCoverComes(t *testing.T) {
	a := queueDownloadApp(t)
	path := filepath.Join(a.settings.DownloadFolder, "x.mp3")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	song := qsong(1, "x")
	song.Album.ImageURL = "https://example.com/cover.jpg"
	fetchDownload = func(context.Context, music.Track, string, string, download.Layout, download.Progress) (download.Item, error) {
		return download.Item{Track: song, Path: path}, os.WriteFile(path, []byte("ID3"), 0o644)
	}
	fetching, never := make(chan bool), make(chan bool)
	defer close(never)
	oldTag, oldPicture := tagDownload, fetchPicture
	defer func() { tagDownload, fetchPicture = oldTag, oldPicture }()
	tagDownload = realTagDownload
	fetchPicture = func(string) ([]byte, error) {
		close(fetching)
		<-never
		return nil, nil
	}
	a.startDownload(song)
	<-fetching
	start := time.Now()
	a.dl.queue.leave()
	if took := time.Since(start); took >= time.Second {
		t.Errorf("the quit waited %v", took)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the song is left in the folder: %v", err)
	}
}

// Songs downloaded before the sign-in brings back the queue left at the last
// quit do not take its place: both are kept, also over another launch, and
// each song is downloaded once.
func TestDownloadQueueLeftIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, records := range []bool{false, true} {
		t.Run(map[bool]string{false: "the file of 1.5", true: "records"}[records], func(t *testing.T) {
			if records {
				useRecords(t, filepath.Dir(path))
			}
			open := func() *app {
				a := queueDownloadApp(t)
				a.settings.path = path
				return a
			}
			last := open()
			last.dl.queue.restored = true
			for i := int64(1); i <= 5; i++ {
				last.dl.queue.add(qsong(i, "x"))
			}
			last.dl.queue.fail(qsong(6, "x"), "坏了")
			last.saveDownloadQueue()

			// Closed before the sign-in: nothing of it is lost.
			early := open()
			early.startDownload(qsong(9, "九"))
			early.finishDownload(download.Item{}, errors.New("断网"))
			early.startDownload(qsong(8, "八"))
			early.startDownload(qsong(3, "x"))
			if n := early.dl.queue.count(); n != 2 {
				t.Fatalf("%d songs queued before the sign-in", n)
			}
			early.dl.queue.stop()

			next := open()
			next.startDownload(qsong(7, "七"))
			next.finishDownload(download.Item{}, errors.New("断网"))
			next.restoreDownloadQueue()
			tr, _ := dlRunning(next)
			if got := append([]int64{tr.ID}, dlWaiting(next)...); !sameIDs(got, []int64{8, 3, 1, 2, 4, 5}) {
				t.Errorf("queued %v", got)
			}
			if failed := dlFailed(next); len(failed) != 3 || failed[6] != "坏了" || failed[7] != "断网" || failed[9] != "断网" {
				t.Errorf("failed %v", failed)
			}
			next.clearDownloadQueue()
			if left := open(); len(left.downloadsLeft().queue)+len(left.downloadsLeft().failed) != 0 {
				t.Errorf("cleared, there is still %+v", left.dl.left)
			}
		})
	}
}

// What pending says stays right through all that is done to a queue.
func TestJobQueuePending(t *testing.T) {
	var q jobQueue[music.Track, songKey]
	song := func(i int) music.Track { return qsong(int64(i), "x") }
	check := func(what string, want ...int) {
		t.Helper()
		for i := 1; i <= 6; i++ {
			if got := q.pending(q.key(song(i))); got != slices.Contains(want, i) {
				t.Errorf("%s: pending(%d) = %v", what, i, got)
			}
		}
	}
	post := func(func()) {}
	work := func(context.Context, func(int64, int64)) func() { return func() {} }
	check("empty")
	for i := 1; i <= 4; i++ {
		q.add(song(i))
	}
	check("added", 1, 2, 3, 4)
	tr, _ := q.next()
	q.run(tr, post, post, work)
	check("running", 1, 2, 3, 4)
	q.finish()
	check("finished", 2, 3, 4)
	q.unqueue(q.key(song(3)))
	check("unqueued", 2, 4)
	q.failAll("坏了")
	check("failed")
	q.retry(q.key(song(4)))
	check("tried again", 4)
	q.retry()
	check("all tried again", 2, 4)
	q.drop(map[string]bool{q.key(song(2)): true})
	check("dropped", 4)
	tr, _ = q.next()
	q.run(tr, post, post, work)
	q.stop()
	check("stopped")
	q.restore([]music.Track{song(5), song(6), song(5)}, nil)
	check("restored", 5, 6)
	if len(q.waiting) != 2 {
		t.Errorf("%d waiting", len(q.waiting))
	}
	q.clear()
	check("cleared")
}

// Without a network the songs waiting do not fail one after another, all of
// them within a moment: they wait, longer each time, and go on by themselves
// once it is back. One that fails for a reason of its own fails at once.
func TestQueueWithoutNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var q jobQueue[music.Track, songKey]
		online := false
		var began []time.Duration
		start := time.Now()
		done := 0
		var pump func()
		pump = func() {
			tr, ok := q.next()
			if !ok {
				return
			}
			began = append(began, time.Since(start))
			q.run(tr, func(f func()) { f() }, func(f func()) { f() }, func(context.Context, func(done, size int64)) func() {
				return func() {
					q.finish()
					if online {
						q.went(tr)
						done++
						pump()
					} else if !q.hold(tr, pump) {
						q.fail(tr, "offline")
						pump()
					}
				}
			})
		}
		for id := range int64(50) {
			q.add(qsong(id+1, "x"))
		}
		pump()
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(began) != 3 || began[1] != 10*time.Second || began[2] != 30*time.Second || len(q.failed) != 0 {
			t.Fatalf("in a minute offline began %v, %d failed", began, len(q.failed))
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if n := len(began); n > 14 || len(q.failed) != 0 || q.count() != 50 {
			t.Errorf("in an hour offline began %d, %d failed, %d wait", n, len(q.failed), q.count())
		}
		online = true
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if done != 50 || q.count() != 0 {
			t.Errorf("back online: %d done, %d wait", done, q.count())
		}

		// One alone, which nothing reaches, fails in the end.
		online, began, start = false, nil, time.Now()
		q.add(qsong(99, "gone"))
		pump()
		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if len(began) != holdTries || len(q.failed) != 1 || q.count() != 0 {
			t.Errorf("alone it began %v, %d failed, %d wait", began, len(q.failed), q.count())
		}
	})
}

// What the network, or a plugin on its way back, failed is put off; what the
// song itself did is not.
func TestQueuePutsOffNetworkFailures(t *testing.T) {
	for _, c := range []struct {
		err  error
		wait bool
	}{
		{&net.DNSError{Err: "no such host"}, true},
		{&url.Error{Op: "Get", Err: errors.New("EOF")}, true},
		{context.DeadlineExceeded, true},
		{errors.New("TypeError: fetch failed"), true},
		{music.ErrRestarting, true},
		{music.ErrRateLimited, true},
		{music.ErrNoSource, false},
		{music.ErrUnavailable, false},
		{errors.New("下载不完整"), false},
	} {
		a := queueDownloadApp(t)
		a.startDownload(qsong(1, "a"))
		a.startDownload(qsong(2, "b"))
		a.dl.queue.stop() // it ends as follows
		it := qsong(1, "a")
		a.dl.queue.running = &it
		a.finishDownload(download.Item{}, c.err)
		held := len(a.dl.queue.failed) == 0
		if held != c.wait || held && (a.dl.queue.running != nil || a.dl.queue.count() != 2) {
			t.Errorf("%v: put off %v, want %v; %d queued", c.err, held, c.wait, a.dl.queue.count())
		}
		if held {
			a.startDownload(qsong(3, "c")) // asked for now, it begins now
			if tr, ok := dlRunning(a); !ok || tr.ID != 2 {
				t.Errorf("%v: running %v, %v", c.err, tr, ok)
			}
		}
		a.dl.queue.reset()
	}
}

// The song left in the queue at the last quit can be done before the page of
// downloads, or the scan a while after the start, read the index: the songs
// downloaded before stay in it.
func TestQueueResumedKeepsIndex(t *testing.T) {
	last := queueDownloadApp(t)
	dir := last.settings.DownloadFolder
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(id int64) download.Item {
		path := filepath.Join(dir, fmt.Sprint(id, ".m4a"))
		if err := os.WriteFile(path, make([]byte, 64), 0o644); err != nil {
			t.Fatal(err)
		}
		return download.Item{Track: qsong(id, fmt.Sprint("song ", id)), Path: path, Level: "lossless", Size: 64, At: time.Now()}
	}
	if err := last.downloadStore().Save([]download.Item{put(1), put(2), put(3)}); err != nil {
		t.Fatal(err)
	}
	last.startDownload(qsong(9, "left"))
	last.dl.queue.leave()

	a := queueDownloadApp(t)
	a.settings.path, a.settings.DownloadFolder, a.dl.index = last.settings.path, dir, last.dl.index
	a.dl.loaded = false
	a.restoreDownloadQueue()
	if tr, ok := dlRunning(a); !ok || tr.ID != 9 {
		t.Fatalf("running %v, %v", tr, ok)
	}
	a.finishDownload(put(9), nil)
	kept, err := a.downloadStore().Load()
	if err != nil || len(kept) != 4 {
		t.Errorf("%d songs in the index, want 4 (%v)", len(kept), err)
	}
	for _, id := range []int64{1, 2, 3, 9} {
		if !a.downloaded(neteaseRef(id)) {
			t.Errorf("song %d is not known as downloaded", id)
		}
	}
}

// A song that arrives while the folder is read was there without its tags as
// it was read: it stays the song it is.
func TestScanKeepsArrivedSong(t *testing.T) {
	dir := t.TempDir()
	at := time.Now()
	item := func(name string, tr music.Track, at time.Time) download.Item {
		return download.Item{Track: tr, Path: filepath.Join(dir, name), At: at}
	}
	file := music.Track{Source: music.Local, ID: "-5", Name: "new"}
	old, again := item("old.mp3", qsong(1, "old"), at), item("again.mp3", qsong(2, "again"), at)
	read := []download.Item{old, item("new.m4a", file, at), item("again.mp3", file, at)}
	now := []download.Item{old, item("gone.mp3", qsong(3, "gone"), at), item("new.m4a", qsong(9, "new"), at.Add(time.Second)),
		item("again.mp3", qsong(2, "again"), at.Add(time.Second)), item("more.mp3", qsong(8, "more"), at.Add(time.Second))}
	was := map[string]time.Time{}
	for _, it := range []download.Item{old, again, now[1]} {
		was[downloadPathKey(it.Path)] = it.At
	}
	var got []string
	for _, it := range withArrived(dir, read, now, was) {
		got = append(got, it.Track.ID)
	}
	if want := []string{"1", "9", "2", "8"}; !slices.Equal(got, want) {
		t.Errorf("songs %v, want %v", got, want)
	}
}

// Quitting while a download tells how far it is: the main thread waits for
// the download, which must not wait for it.
func TestLeaveWhileProgressIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var q jobQueue[music.Track, songKey]
		told, quit := make(chan struct{}), make(chan struct{})
		busy := func(func()) { close(told); <-quit } // the main thread, in leave
		q.run(qsong(1, "a"), func(func()) {}, busy, func(ctx context.Context, progress func(done, size int64)) func() {
			progress(1, 2)
			<-ctx.Done()
			return nil
		})
		<-told
		start := time.Now()
		q.leave()
		if took := time.Since(start); took != 0 {
			t.Errorf("quitting waited %v", took)
		}
		close(quit)
	})
}
