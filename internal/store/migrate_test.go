package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

var fixtures = filepath.Join("..", "app", "testdata", "legacy")

func fixtureDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(fixtures)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func read[T any](t *testing.T, path string) T {
	t.Helper()
	var v T
	if err := ReadJSON(path, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func write(t *testing.T, path string, v any) {
	t.Helper()
	if err := WriteJSON(path, v); err != nil {
		t.Fatal(err)
	}
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func jsonValue(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func jsonObject(t *testing.T, data string) map[string]any {
	t.Helper()
	return jsonValue(t, []byte(data)).(map[string]any)
}

func adaptFixtureTracks(t *testing.T, v any, check func([]byte, legacy.Track)) any {
	t.Helper()
	switch v := v.(type) {
	case []any:
		for i := range v {
			v[i] = adaptFixtureTracks(t, v[i], check)
		}
	case map[string]any:
		if _, ok := v["dt"]; ok {
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var standalone legacy.Track

			if err := json.Unmarshal(raw, &standalone); err != nil {
				t.Fatal(err)
			}
			if check != nil {
				check(raw, standalone)
			}
			want := standalone.Music()
			raw, err = json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			obj := jsonValue(t, raw).(map[string]any)
			if want.LocalPath != "" {
				obj["localPath"] = want.LocalPath
			}
			return obj
		}
		for k := range v {
			v[k] = adaptFixtureTracks(t, v[k], check)
		}
	}
	return v
}

// All 1.5 fixtures keep their JSON values except for the intended identity
// and track format changes, including the second, radio form of session.json.
func TestFixtures(t *testing.T) {
	for _, radio := range []bool{false, true} {
		name := "playlist"
		if radio {
			name = "radio"
		}
		t.Run(name, func(t *testing.T) {
			dir := fixtureDir(t)
			v2 := Dir(dir)
			if radio {
				data := readBytes(t, filepath.Join(dir, "session-radio.json"))
				if err := os.WriteFile(filepath.Join(dir, "session.json"), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			report := Migrate(dir, v2)
			if report.Err != nil {
				t.Fatal(report.Err)
			}
			err := fs.WalkDir(os.DirFS(dir), ".", func(name string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if name == "v2" {
					return fs.SkipDir
				}
				if entry.IsDir() || filepath.Ext(name) != ".json" || name == "session-radio.json" {
					return nil
				}
				t.Run(name, func(t *testing.T) {
					if m := report.Files[name]; !m.Migrated || m.Reason != "" {
						t.Fatalf("migration: %+v", m)
					}
					want := adaptFixtureTracks(t, jsonValue(t, readBytes(t, filepath.Join(dir, name))), nil)
					want = fixtureV2(t, name, want)
					got := jsonValue(t, readBytes(t, filepath.Join(v2, name)))
					equal(t, got, want)
				})
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			s := read[Session](t, filepath.Join(v2, "session.json"))
			if !radio {
				equal(t, s.Queue[3].LocalPath, "D:\\Music\\Someone - 自己的歌.flac")
				equal(t, s.Queue[3].Ref().Key(), "local:-3405806906806632598")
				equal(t, s.Queue[2].Key().Key(), "netease:2087654321/2534567890")
			}
		})
	}
}

func fixtureV2(t *testing.T, name string, value any) any {
	switch name {
	case "session.json":
		v := value.(map[string]any)
		if v["radio"] != nil {
			v["radio"] = "netease:fm%3ADEFAULT"
		} else {
			v["playlist"] = jsonObject(t, `{"id":"netease:581200111","songs":{"netease:681200111":true,"netease:2681200111":true}}`)
		}
	case "resume.json":
		return jsonObject(t, `{"from":"netease:581200111","spots":{"netease:581200111":{"song":"netease:681204","at":72430,"when":1797360119},"netease:3136952023":{"song":"netease:186016","at":1000,"when":1797000000}}}`)
	case "hearts-made.json":
		for _, entry := range value.([]any) {
			v := entry.(map[string]any)
			v["user"], v["song"] = "netease:1000001", "netease:"+v["song"].(json.Number).String()
		}
	case "local-music.json":
		items := value.([]any)
		items[0].(map[string]any)["file"] = "local:-3405806906806632598"
		matched := items[1].(map[string]any)
		matched["match"] = "netease:186016"
		matched["file"] = legacy.FileRef(matched["path"].(string)).Key()
	case "upload-queue-1000001.json":
		value.(map[string]any)["account"] = "netease:1000001"
		value.(map[string]any)["imported"] = true
	case "download-queue.json":
		value.(map[string]any)["imported"] = true
	case "own-covers.json":
		v := value.(map[string]any)
		v["playlist:netease:581200111"] = v["playlist:581200111"]
		delete(v, "playlist:581200111")
	case "loudness.json":
		v := value.(map[string]any)
		v["netease:186016"], v["episode:netease:2534567890"] = v["n186016"], v["p2534567890"]
		delete(v, "n186016")
		delete(v, "p2534567890")
	case "settings.json":
		return jsonObject(t, `{"quality":"lossless","downloadQuality":"exhigh","lyricShift":{"netease:186016":-300,"local:-3405806906806632598":500},"sceneSong":{"netease:68120011":2},"sceneArtist":{"netease:73102":1},"sidebarPlaylistOrder":{"netease:1000001":["netease:3136952023","netease:581200111","netease:7000000001"]}}`)
	}
	return value
}

// A legacy file that cannot be read is recorded on its own, and is retried
// when it can be read again. A second successful pass writes nothing.
func TestMigrateFailureAndRetry(t *testing.T) {
	dir := fixtureDir(t)
	v2 := Dir(dir)
	name := "recognized.json"
	path := filepath.Join(dir, name)
	original := readBytes(t, path)
	broken := []byte("[")
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	r := Migrate(dir, v2)
	m := r.Files[name]
	if r.Err != nil || m.Migrated || m.Reason == "" || !m.MTime.IsZero() ||
		!r.Files["session.json"].Migrated || r.Files["session.json"].Reason != "" {
		t.Fatalf("report: %+v, %v", r.Files, r.Err)
	}
	equal(t, readBytes(t, path), broken)
	equal(t, read[Report](t, filepath.Join(v2, markerName)).Files, r.Files)
	if err := ReadJSON(filepath.Join(v2, name), new([]HistoryEntry)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	if err := ReadJSON(path, new([]HistoryEntry)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt: %v", err)
	}
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	r = Migrate(dir, v2)
	if r.Err != nil || !r.Files[name].Migrated || r.Files[name].Reason != "" {
		t.Fatal(r)
	}
	before := snapshot(t, v2)
	equal(t, Migrate(dir, v2), r)
	equal(t, snapshot(t, v2), before)
}

// Saving the rollback copy must not trigger a merge on the next startup.
func TestSaveUpdatesMigrationMarker(t *testing.T) {
	dir := t.TempDir()
	v2 := Dir(dir)
	const name = "history.json"
	path := filepath.Join(dir, name)
	write(t, path, []legacy.HistoryEntry{})
	setMTime(t, path, time.Unix(1000, 0))
	first := Migrate(dir, v2)
	if first.Err != nil {
		t.Fatal(first.Err)
	}
	when := first.Files[name].When
	Use(dir, first)
	t.Cleanup(func() { Use("", Report{}) })
	songs := []legacy.HistoryEntry{{Track: legacy.Track{ID: 7}, At: 2000000}}
	if err := Save(path, historyV2(songs), songs); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(v2, markerName)
	saved := read[Report](t, marker)
	entry := saved.Files[name]
	equal(t, entry.Size, info.Size())
	equal(t, entry.MTime, info.ModTime().UTC())
	equal(t, entry.When, when)

	// A rewrite must be visible even on filesystems with coarse timestamps.
	setMTime(t, marker, time.Unix(2000, 0))
	setMTime(t, filepath.Join(v2, name), time.Unix(2000, 0))
	before := snapshot(t, v2)
	equal(t, Migrate(dir, v2), saved)
	equal(t, snapshot(t, v2), before)
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		out[name] = info.ModTime().String() + string(readBytes(t, filepath.Join(dir, name)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A crash before rename leaves the temp file ignored, and a retry after
// rename but before the marker does not append the history twice.
func TestMigrateInterrupted(t *testing.T) {
	dir := fixtureDir(t)
	v2 := Dir(dir)
	tmp := filepath.Join(v2, "history.json.part")
	if err := os.MkdirAll(v2, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte("["), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Migrate(dir, v2)
	if r.Err != nil || !r.Files["history.json"].Migrated || r.Files["history.json"].Reason != "" {
		t.Fatal(r)
	}
	path := filepath.Join(v2, "history.json")
	before := readBytes(t, path)
	if err := os.Remove(filepath.Join(v2, markerName)); err != nil {
		t.Fatal(err)
	}
	r = Migrate(dir, v2)
	if r.Err != nil || !r.Files["history.json"].Migrated || r.Files["history.json"].Reason != "" {
		t.Fatal(r)
	}
	equal(t, readBytes(t, path), before)
	if _, err := os.Stat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("part file: %v", err)
	}
}

// Rollback changes merge by identity (with Told sticky), while a v2 queue
// and settings keep their state even if 1.5 wrote them after the rollback.
func TestReupgrade(t *testing.T) {
	dir := fixtureDir(t)
	v2 := Dir(dir)
	const history = "history.json"
	const week = "listening/1000001/week-2026-12-13.json"
	setMTime(t, filepath.Join(dir, history), time.UnixMilli(1797360039010))
	setMTime(t, filepath.Join(dir, week), time.UnixMilli(1797092253000))
	first := Migrate(dir, v2)
	if first.Err != nil {
		t.Fatal(first.Err)
	}
	const huge = int64(9007199254740993)

	historyPath := filepath.Join(dir, history)
	old := read[[]legacy.HistoryEntry](t, historyPath)
	old[1].At = old[0].At + 1
	old = append(old, legacy.HistoryEntry{Track: legacy.Track{ID: huge, Name: "large ID"}, At: old[1].At + 1})
	write(t, historyPath, old)
	// Add a v2-only source to verify that rollback cannot erase it.
	v2History := filepath.Join(v2, history)
	current := read[[]HistoryEntry](t, v2History)
	current = append(current, HistoryEntry{Track: StoredTrack{music.Track{Source: "other", ID: strconv.FormatInt(huge, 10)}}, At: 1})
	write(t, v2History, current)

	weekPath := filepath.Join(dir, week)
	plays := read[[]legacy.ListenEntry](t, weekPath)
	plays[0].Told, plays[1].Told = true, false
	newPlay := plays[0]
	newPlay.Dev = "android"
	newPlay.At++
	plays = append(plays, newPlay)
	write(t, weekPath, plays)

	kept := map[string][]byte{}
	for _, name := range []string{"settings.json", "session.json", "download-queue.json", "upload-queue-1000001.json"} {
		kept[name] = readBytes(t, filepath.Join(v2, name))
		write(t, filepath.Join(dir, name), map[string]any{})
	}
	cleared := filepath.Join(v2, "upload-queue-1000001.json")
	if err := os.Remove(cleared); err != nil {
		t.Fatal(err)
	}
	delete(kept, "upload-queue-1000001.json")
	r := Migrate(dir, v2)
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	for name, before := range kept {
		if m := r.Files[name]; !m.Migrated || m.Reason != "" || m.Size != 2 {
			t.Fatalf("%s: %+v", name, m)
		}
		equal(t, readBytes(t, filepath.Join(v2, name)), before)
	}
	if _, err := os.Stat(cleared); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleared upload queue was restored: %v", err)
	}
	merged := read[[]HistoryEntry](t, v2History)
	equal(t, len(merged), 8)
	equal(t, merged[0].Track.Ref().Key(), "netease:9007199254740993")
	equal(t, merged[1].Track.EpisodeID, "2534567890")
	equal(t, merged[1].At, old[1].At)
	equal(t, merged[len(merged)-1].Track.Ref().Key(), "other:9007199254740993")
	log := read[[]ListenEntry](t, filepath.Join(v2, week))
	equal(t, len(log), 4)
	equal(t, log[0].Told && log[2].Told, true)
	equal(t, log[1].Dev, "android")
	before := snapshot(t, v2)
	equal(t, Migrate(dir, v2), r)
	equal(t, snapshot(t, v2), before)
	t.Run("cleared records", testClearedRecords)
}

// Cache names identify the audio or episode without opening a cache file.
func TestLegacyCacheKey(t *testing.T) {
	for path, want := range map[string]string{

		"songs/9007199254740993-lossless.flac":         "netease:9007199254740993",
		"songs/186016-hires.json":                      "netease:186016",
		"songs/186016-hires.part":                      "",
		"transcripts/2534567890.json":                  "episode:netease:2534567890",
		"automix-stems/-3405806906806632598-end.stems": "local:-3405806906806632598",
		"automix-stems/186016-start.stems":             "netease:186016",
	} {
		t.Run(path, func(t *testing.T) {
			key, ok := LegacyCacheKey(path)
			equal(t, ok, want != "")
			if ok {
				equal(t, LoudnessKey(key, ""), want)
			}
		})
	}
}

// The old unscoped upload queue carries an account only when its owner
// record actually claims the same payload.
func TestUnscopedUploadOwner(t *testing.T) {
	for _, claimed := range []bool{false, true} {
		t.Run(strconv.FormatBool(claimed), func(t *testing.T) {
			dir := t.TempDir()
			v2 := Dir(dir)
			const name = "upload-queue.json"
			path := filepath.Join(dir, name)
			write(t, path, legacy.UploadQueue{Queue: []legacy.UploadJob{{Path: "track.flac"}}})
			payload := readBytes(t, path)
			fingerprint := sha256.Sum256([]byte("another queue"))
			if claimed {
				fingerprint = sha256.Sum256(payload)
			}
			owner := []byte(fmt.Sprintf("%x 9007199254740993", fingerprint))
			if err := os.WriteFile(path+".owner", owner, 0o600); err != nil {
				t.Fatal(err)
			}
			r := Migrate(dir, v2)
			if r.Err != nil || !r.Files[name].Migrated || r.Files[name].Reason != "" {
				t.Fatal(r)
			}
			q := read[UploadQueue](t, filepath.Join(v2, name))
			equal(t, q.Queue, []UploadJob{{Path: "track.flac"}})
			if claimed {
				equal(t, q.Account, &music.Ref{Source: "netease", ID: "9007199254740993"})
			} else if q.Account != nil {
				t.Fatal(q.Account)
			}
			equal(t, readBytes(t, path), payload)
			equal(t, readBytes(t, path+".owner"), owner)
		})
	}
}

func setMTime(t *testing.T, path string, mtime time.Time) {
	t.Helper()
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func testClearedRecords(t *testing.T) {
	dir := t.TempDir()
	v2 := Dir(dir)
	since := time.Unix(1000, 0).UTC()
	before := legacy.HistoryEntry{Track: legacy.Track{ID: 1}, At: since.UnixMilli()}
	after := legacy.HistoryEntry{Track: legacy.Track{ID: 2}, At: before.At + 1}
	user := int64(42)
	names := []string{"history.json", "recognized.json", "hearts-made.json"}
	for _, name := range names[:2] {
		write(t, filepath.Join(dir, name), []legacy.HistoryEntry{before})
	}
	write(t, filepath.Join(dir, names[2]), []legacy.Heart{{User: user, Song: 1, At: since.Unix()}})
	for _, name := range names {
		setMTime(t, filepath.Join(dir, name), since)
	}
	first := Migrate(dir, v2)
	if first.Err != nil {
		t.Fatal(first.Err)
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(v2, name)); err != nil {
			t.Fatal(err)
		}
		// A failed import must not advance the cutoff past a subsequent valid entry.
		src := filepath.Join(dir, name)
		if err := os.WriteFile(src, []byte("["), 0o600); err != nil {
			t.Fatal(err)
		}
		setMTime(t, src, since.Add(10*time.Second))
	}
	failed := Migrate(dir, v2)
	if failed.Err != nil {
		t.Fatal(failed.Err)
	}
	for _, name := range names {
		record := failed.Files[name]
		if !record.Migrated || record.Reason == "" || !record.MTime.Equal(since) {
			t.Fatal(name, record)
		}
	}
	for _, name := range names[:2] {
		write(t, filepath.Join(dir, name), []legacy.HistoryEntry{after, before})
	}
	write(t, filepath.Join(dir, names[2]), []legacy.Heart{{User: user, Song: 1, At: since.Unix()}, {User: user, Song: 2, At: since.Unix() + 1}})
	for _, name := range names {
		setMTime(t, filepath.Join(dir, name), since.Add(20*time.Second))
	}
	last := Migrate(dir, v2)
	if last.Err != nil {
		t.Fatal(last.Err)
	}
	for _, name := range names[:2] {
		equal(t, read[[]HistoryEntry](t, filepath.Join(v2, name)), []HistoryEntry{{Track: StoredTrack{after.Track.Music()}, At: after.At}})
	}
	equal(t, read[[]Heart](t, filepath.Join(v2, names[2])), []Heart{{User: legacy.Ref(user), Song: legacy.Ref(2), At: since.Unix() + 1}})
}

func TestReupgradeIndexes(t *testing.T) {
	dir := t.TempDir()
	v2 := Dir(dir)
	const covers = "own-covers.json"
	const downloads = "downloads.json"
	image := filepath.Join(dir, "image.jpg")
	if err := os.WriteFile(image, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "deleted.jpg")
	write(t, filepath.Join(dir, covers), legacy.OwnCovers{"playlist:1": {Path: missing}, "playlist:2": {Path: image, Orig: "v2"}, "playlist:3": {Path: missing}})
	write(t, filepath.Join(dir, downloads), []legacy.IndexItem{{Path: "one", Level: "v2"}})
	if r := Migrate(dir, v2); r.Err != nil {
		t.Fatal(r.Err)
	}
	write(t, filepath.Join(dir, covers), legacy.OwnCovers{"playlist:1": {Path: image}, "playlist:2": {Path: image, Orig: "old"}, "playlist:4": {Path: image}})
	write(t, filepath.Join(dir, downloads), []legacy.IndexItem{{Path: "one", Level: "old"}, {Path: "two", Level: "new"}})
	if r := Migrate(dir, v2); r.Err != nil {
		t.Fatal(r.Err)
	}
	equal(t, read[OwnCovers](t, filepath.Join(v2, covers)), OwnCovers{
		"playlist:netease:1": {Path: image},
		"playlist:netease:2": {Path: image, Orig: "v2"},
		"playlist:netease:4": {Path: image},
	})
	items := read[[]IndexItem](t, filepath.Join(v2, downloads))
	equal(t, len(items), 2)
	equal(t, items[0].Level, "v2")
	equal(t, items[1].Path, "two")
}

// Migrated queues say so in their v2 file, so the app can pause them on
// whichever launch it first restores them.
func TestMigratedQueuesImported(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"download-queue.json": `{"queue":[],"failed":[]}`,
		"upload-queue-7.json": `{"queue":[],"failed":[]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r := Migrate(dir, Dir(dir)); r.Err != nil {
		t.Fatal(r.Err)
	}
	var down DownloadQueue
	var up UploadQueue
	if err := ReadJSON(filepath.Join(Dir(dir), "download-queue.json"), &down); err != nil || !down.Imported {
		t.Fatalf("download queue %+v, %v", down, err)
	}
	if err := ReadJSON(filepath.Join(Dir(dir), "upload-queue-7.json"), &up); err != nil || !up.Imported || up.Account == nil {
		t.Fatalf("upload queue %+v, %v", up, err)
	}
}

// While a record is saved for the first time, one of its two files is there
// and not marked yet: what is prepared then for the save after it goes by
// Path, and must be told v2 all along.
func TestPathDuringTheFirstSave(t *testing.T) {
	dir := t.TempDir()
	Use(dir, Migrate(dir, Dir(dir)))
	t.Cleanup(func() { Use("", Report{}) })
	path := filepath.Join(dir, "session.json")
	dest := filepath.Join(Dir(dir), "session.json")
	var during []string
	seen := marshals(func() { during = append(during, Path(path)) })
	if err := Save(path, seen, seen); err != nil {
		t.Fatal(err)
	}
	if want := []string{dest, dest}; !slices.Equal(during, want) || Path(path) != dest {
		t.Errorf("told %q while saving, %q after, want %q", during, Path(path), dest)
	}
	// One that cannot be saved there stays 1.5's.
	path = filepath.Join(dir, "history.json")
	dest = filepath.Join(Dir(dir), "history.json")
	if err := os.MkdirAll(filepath.Join(dest+".part", "held"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, 1, 2); err == nil {
		t.Fatal("saved where a folder is in the way")
	}
	if got := Path(path); got != path {
		t.Errorf("kept at %q after its first save failed, want %q", got, path)
	}
}

type marshals func()

func (m marshals) MarshalJSON() ([]byte, error) { m(); return []byte("{}"), nil }
