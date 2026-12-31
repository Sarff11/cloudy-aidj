package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

func useRecords(t *testing.T, dir string) {
	t.Helper()
	report := store.Migrate(dir, store.Dir(dir))
	if report.Err != nil {
		t.Fatal(report.Err)
	}
	store.Use(dir, report)
	t.Cleanup(func() { store.Use("", store.Report{}) })
}

// A mixed session survives another upgrade, including the current song.
// The rollback queue has its own valid order after the plugin song drops out.
func TestMixedSessionRecords(t *testing.T) {
	path := isolateSessionPath(t)
	isolateResumePath(t)
	dir := filepath.Dir(path)
	if err := store.WriteJSON(path, legacy.Session{}); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	other := music.Track{Source: "demo", ID: "a:007/b", Name: "other"}
	song := music.Track{Source: "netease", ID: "7", Name: "song"}
	a := newTestApp()
	if !a.pl.Restore(player.Session{Queue: []music.Track{other, song}, Order: []int{1, 0}, At: 1, Shuffle: true}) {
		t.Fatal("invalid session")
	}
	a.saveSession()
	var old legacy.Session
	if err := store.ReadJSON(path, &old); err != nil || len(old.Queue) != 1 || old.Queue[0].ID != 7 || len(old.Order) != 1 || old.Order[0] != 0 || old.At != 0 {
		t.Fatalf("rollback queue %+v, %v", old, err)
	}
	useRecords(t, dir)
	b := newTestApp()
	b.restoreSession()
	if cur := b.pl.Current(); cur == nil || cur.Ref() != other.Ref() || len(b.pl.Queue()) != 2 {
		t.Fatalf("restored %v, queue %v", cur, b.pl.Queue())
	}
}

// A failed migration leaves that file on the numeric format until retry.
func TestUnmigratedSessionPath(t *testing.T) {
	path := isolateSessionPath(t)
	isolateResumePath(t)
	dir := filepath.Dir(path)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	a := newTestApp()
	a.pl.Cue([]music.Track{{Source: "netease", ID: "7"}})
	a.saveSession()
	var old legacy.Session
	if err := store.ReadJSON(path, &old); err != nil || len(old.Queue) != 1 || old.Queue[0].ID != 7 {
		t.Fatalf("old queue %+v, %v", old, err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir(dir), "session.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected v2 session: %v", err)
	}
}

// A migrated upload waits for an explicit retry before it can run.
func TestMigratedUploadWaits(t *testing.T) {
	a := uploadTestApp(t)
	dir := filepath.Dir(a.settings.path)
	job := legacy.UploadJob{Path: filepath.Join(dir, "track.flac")}
	if err := store.WriteJSON(a.uploadQueuePath(), legacy.UploadQueue{Queue: []legacy.UploadJob{job}}); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	a.restoreUploadQueue()
	q := &a.up.queue
	defer q.stop()
	if q.count() != 0 || len(q.failed) != 1 || q.failed[0].item.Path != job.Path {
		t.Fatalf("restored upload %+v", q)
	}
	a.retryUploads()
	if u, ok := upRunning(a); !ok || u.Path != job.Path {
		t.Fatalf("retried upload %+v", q)
	}
}

// Ordinary restarts resume both v2 queues and leave earlier failures alone.
func TestV2QueuesResume(t *testing.T) {
	up, dl := uploadTestApp(t), queueDownloadApp(t)
	dl.settings.path = up.settings.path
	dir := filepath.Dir(up.settings.path)
	job := legacy.UploadJob{Path: filepath.Join(dir, "track.flac"), Title: "upload"}
	uploads := legacy.UploadQueue{Queue: []legacy.UploadJob{job}}
	downloads := legacy.DownloadQueue{
		Queue:  []legacy.Track{{ID: 7, Name: "first"}, {ID: 8, Name: "second"}},
		Failed: []legacy.FailedDownload{{Track: legacy.Track{ID: 9, Name: "failed"}, Reason: "offline"}},
	}
	if err := store.WriteJSON(up.uploadQueuePath(), uploads); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(dl.downloadQueuePath(), downloads); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	defer dl.dl.queue.stop()
	defer up.up.queue.stop()
	dl.restoreDownloadQueue()
	up.restoreUploadQueue()
	if dl.dl.queue.count() != 0 || len(dl.dl.queue.failed) != 3 {
		t.Fatalf("imported downloads %+v", dl.dl.queue)
	}
	if up.up.queue.count() != 0 || len(up.up.queue.failed) != 1 {
		t.Fatalf("imported uploads %+v", up.up.queue)
	}
	// The listener resumes the imported jobs; the app keeps the queues so.
	var paused []string
	for _, f := range dl.dl.queue.failed {
		if f.reason == "已暂停" {
			paused = append(paused, dl.dl.queue.key(f.item))
		}
	}
	dl.retryDownloads(paused...)
	up.retryUploads()

	useRecords(t, dir)
	next, nextUp := queueDownloadApp(t), uploadTestApp(t)
	next.settings.path, nextUp.settings.path = up.settings.path, up.settings.path
	defer next.dl.queue.stop()
	defer nextUp.up.queue.stop()
	next.restoreDownloadQueue()
	nextUp.restoreUploadQueue()
	if tr, ok := dlRunning(next); !ok || tr.ID != 7 || !sameIDs(dlWaiting(next), []int64{8}) || dlFailed(next)[9] != "offline" {
		t.Fatalf("restarted downloads %+v", next.dl.queue)
	}
	if u, ok := upRunning(nextUp); !ok || u.Path != job.Path {
		t.Fatalf("restarted uploads %+v", nextUp.up.queue)
	}
}

// Imported jobs nobody resumed stay paused on the next launch too.
func TestImportedQueuesStayPaused(t *testing.T) {
	dl := queueDownloadApp(t)
	dl.settings.path = filepath.Join(t.TempDir(), "settings.json")
	dir := filepath.Dir(dl.settings.path)
	if err := store.WriteJSON(dl.downloadQueuePath(), legacy.DownloadQueue{Queue: []legacy.Track{{ID: 7, Name: "first"}}}); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	defer dl.dl.queue.stop()
	dl.restoreDownloadQueue()
	useRecords(t, dir)
	next := queueDownloadApp(t)
	next.settings.path = dl.settings.path
	defer next.dl.queue.stop()
	next.restoreDownloadQueue()
	if _, ok := dlRunning(next); ok || dlFailed(next)[7] != "已暂停" {
		t.Fatalf("restarted imported downloads %+v", next.dl.queue)
	}
}

// A new week keeps both sources across restart and imports Told on rollback.
func TestNewWeekRecords(t *testing.T) {
	dir := t.TempDir()
	useRecords(t, dir)
	defer swapPath(&listenDir, filepath.Join(dir, "listening"))()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, beijing)
	plays := []listenEntry{
		{Track: keptTrack(music.Track{Source: "netease", ID: "7"}), At: now.UnixMilli(), Secs: 50},
		{Track: keptTrack(music.Track{Source: "demo", ID: "7"}), At: now.UnixMilli(), Secs: 60},
	}
	writeLedgerWeeks(42, plays, weeksOf(plays))
	path := filepath.Join(dir, "listening", "42", weekFile(weekStartOf(now)))
	var old []legacy.ListenEntry
	if err := store.ReadJSON(path, &old); err != nil || len(old) != 1 || old[0].Track.ID != 7 {
		t.Fatalf("rollback week %+v, %v", old, err)
	}
	old[0].Told = true
	if err := store.WriteJSON(path, old); err != nil {
		t.Fatal(err)
	}
	useRecords(t, dir)
	got, _ := readLedger(42)
	if len(got) != 2 || !got[0].Told || got[1].Track.Source != "demo" {
		t.Fatalf("restored week %+v", got)
	}
}
