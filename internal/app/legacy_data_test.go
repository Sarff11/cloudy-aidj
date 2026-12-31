package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/local"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// The files in testdata/legacy are the listener's data as Cloudy 1.5 keeps
// it. These tests read them the way the app does, so that moving the songs'
// IDs to sources can't quietly stop reading what listeners already have.

func legacyFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("testdata", "legacy", name)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func readLegacy(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(legacyFile(t, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// The playback session keeps a NetEase song, a cover, an episode with its
// program, a file of the listener's and a download, with the playlist the
// queue came from.
func TestLegacySession(t *testing.T) {
	var s playbackSession
	readLegacy(t, "session.json", &s)
	if len(s.Queue) != 5 || len(s.Order) != 5 || s.At != 1 || s.Position != 72430 || s.Repeat != 1 {
		t.Fatalf("session = %d songs, order %v, at %d, position %d, repeat %d", len(s.Queue), s.Order, s.At, s.Position, s.Repeat)
	}
	q := s.Queue
	var online legacy.Track
	if err := json.Unmarshal(q[0].Extra, &online); err != nil {
		t.Fatal(err)
	}
	if q[0].Ref() != neteaseRef(681200111) || online.Privilege == nil || online.Privilege.Pl != 999000 || online.Fee != 1 || len(q[0].Artists) != 2 {
		t.Errorf("online song = %+v", q[0])
	}
	if q[1].CoverOf == nil || *q[1].CoverOf != neteaseRef(1681200112) {
		t.Errorf("cover's origin = %+v", q[1].CoverOf)
	}
	if ep := q[2]; ep.Ref() != neteaseRef(2087654321) || ep.EpisodeID != "2534567890" || ep.ShowID != "794012345" || ep.Description == "" {
		t.Errorf("episode = %+v", ep)
	}
	if f := q[3]; f.Ref() != legacy.SongRef(-3405806906806632598) || f.LocalPath == "" || f.Album.TagArtist != "Someone" || f.No != 3 {
		t.Errorf("file = %+v", f)
	}
	if d := q[4]; d.Ref() != neteaseRef(1681200111) || d.LocalPath == "" {
		t.Errorf("download = %+v", d)
	}
	if p := s.Playlist; p == nil || p.ID != 581200111 || !p.Songs[neteaseRef(681200111)] || !p.Songs[neteaseRef(2681200111)] || len(p.Songs) != 2 {
		t.Errorf("playlist source = %+v", s.Playlist)
	}
	if b, err := json.Marshal(s.Playlist.Songs); err != nil || string(b) != `{"2681200111":true,"681200111":true}` {
		t.Errorf("playlist songs written as %s, %v", b, err)
	}

	var radio playbackSession
	readLegacy(t, "session-radio.json", &radio)
	if radio.Radio != "fm:DEFAULT" || radio.Playlist != nil || len(radio.Queue) != 1 {
		t.Errorf("radio session = %+v", radio)
	}
}

// History tells songs apart by song and program, and a file by its path: two
// episodes of the same audio are two entries.
func TestLegacyHistory(t *testing.T) {
	a := newTestApp()
	defer swapPath(&historyPath, legacyFile(t, "history.json"))()
	a.recent.loaded = false
	a.loadHistory()
	played := a.recent.played
	if len(played) != 6 {
		t.Fatalf("played %d songs, want 6", len(played))
	}
	keys := map[music.TrackKey]bool{}
	for _, p := range played {
		keys[p.Track.Key()] = true
	}
	song := func(id, episode string) music.TrackKey {
		return music.TrackKey{Ref: music.Ref{Source: music.NetEase, ID: id}, EpisodeID: episode}
	}
	file := music.TrackKey{Ref: music.Ref{Source: music.Local, ID: fmt.Sprint(local.FileID(`D:\Music\无名文件.mp3`))}}
	for _, want := range []music.TrackKey{song("2681200111", ""), song("2087654321", "2534567890"), song("2087654321", "2534567999"), file, song("1407551413", ""), song("68120011", "")} {
		if !keys[want] {
			t.Errorf("no history key %v in %v", want, keys)
		}
	}
	if p := played[0]; p.At != 1797360039010 {
		t.Errorf("first played at %d", p.At)
	}
	var cloud legacy.Track
	if err := json.Unmarshal(played[4].Track.Extra, &cloud); err != nil {
		t.Fatal(err)
	}
	if cloud.Privilege == nil || !cloud.Privilege.Cs || played[4].Track.Unavailable {
		t.Errorf("a cloud drive song should play whatever its rights: %+v", cloud.Privilege)
	}
	vip := played[5].Track
	if !vip.Unavailable || !vip.Explicit || !vip.Album.Explicit || vip.Reason == "" || len(vip.Aliases) != 1 {
		t.Errorf("VIP song = %+v", vip)
	}
	if played[1].Track.Unavailable {
		t.Error("an episode should be left to its stream")
	}
}

// The songs recognized are kept as the history is.
func TestLegacyRecognized(t *testing.T) {
	a := newTestApp()
	defer swapPath(&recognizedPath, legacyFile(t, "recognized.json"))()
	a.recognized.loaded = false
	a.loadRecognized()
	if s := a.recognized.songs; len(s) != 1 || s[0].Track.ID != "68120011" || s[0].At != 1796990000000 {
		t.Fatalf("recognized = %+v", s)
	}
}

// The index of downloads and of the local library keep what each file was
// found to be, and the flags that spare reading it again.
func TestLegacyDownloadIndexes(t *testing.T) {
	items, err := download.Store{Path: legacyFile(t, "downloads.json")}.Load()
	if err != nil || len(items) != 2 {
		t.Fatalf("downloads = %d, %v", len(items), err)
	}
	if it := items[0]; it.Track.ID != "1681200111" || it.Level != "lossless" || it.Size != 31234567 || !it.Tagged || it.Matched || !it.Numbered || !it.Keyed || !it.Grouped || it.ModTime.IsZero() || it.At.IsZero() {
		t.Errorf("tagged download = %+v", it)
	}
	if it := items[1]; it.Track.ID != "186016" || !it.Matched || it.Tagged {
		t.Errorf("matched download = %+v", it)
	}

	local, err := download.Store{Path: legacyFile(t, "local-music.json")}.Load()
	if err != nil || len(local) != 2 {
		t.Fatalf("local music = %d, %v", len(local), err)
	}
	if it := local[0]; trackNum(it.Track) >= 0 || it.Track.LocalPath != it.Path || it.Matched {
		t.Errorf("a file of the listener's keeps its path's ID: %+v", it)
	}
	if it := local[1]; it.Track.ID != "186016" || !it.Matched || it.Path != `D:\Music\晴天 (live).flac` {
		t.Errorf("a file found on NetEase = %+v", it)
	}
	// The same song saved twice, downloaded and the listener's own, is two
	// files of one song.
	if items[1].Track.ID != local[1].Track.ID || items[1].Path == local[1].Path {
		t.Error("the two copies of 晴天 should be one song in two files")
	}
}

// The download queue keeps the songs waiting and those that failed, with why.
func TestLegacyDownloadQueue(t *testing.T) {
	q, ok := readQueueFile[legacy.Track, failedDownload](legacyFile(t, "download-queue.json"))
	if !ok || len(q.Queue) != 1 || len(q.Failed) != 1 {
		t.Fatalf("queue = %+v, %v", q, ok)
	}
	if q.Queue[0].ID != 186016 || q.Failed[0].Track.ID != "681200111" || q.Failed[0].Reason != "需要 VIP" {
		t.Errorf("queue = %+v", q)
	}

	up, ok := readQueueFile[cloudUpload, cloudUpload](legacyFile(t, "upload-queue-1000001.json"))
	if !ok || len(up.Queue) != 1 || len(up.Failed) != 1 || up.Queue[0].Title != "自己的歌" || up.Failed[0].Reason == "" {
		t.Errorf("upload queue = %+v, %v", up, ok)
	}
}

// Where playlists were left is read from spots alone: the From an older
// Cloudy wrote is not the queue restored.
func TestLegacyResume(t *testing.T) {
	defer swapPath(&resumePath, legacyFile(t, "resume.json"))()
	a := newTestApp()
	a.loadResume()
	r := &a.resume
	if len(r.spots) != 2 || !r.from.IsZero() {
		t.Fatalf("resume = %d spots, from %v", len(r.spots), r.from)
	}
	if s := r.spots[neteaseRef(581200111)]; s.Song != neteaseRef(681204) || s.At != 72430 || s.When != 1797360119 {
		t.Errorf("spot = %+v", s)
	}
}

// The hearts made on this computer name the account and the song.
func TestLegacyHearts(t *testing.T) {
	var hearts []madeHeart
	readLegacy(t, "hearts-made.json", &hearts)
	if len(hearts) != 2 || hearts[0] != (madeHeart{User: 1000001, Song: 3681200111, At: 1796115038}) {
		t.Errorf("hearts = %+v", hearts)
	}
}

// The settings keyed by song, artist and account, including a file's
// negative ID, and the qualities NetEase names.
func TestLegacySettings(t *testing.T) {
	var s settings
	readLegacy(t, "settings.json", &s)
	if s.Quality != "lossless" || s.DownloadQuality != "exhigh" {
		t.Errorf("qualities = %q, %q", s.Quality, s.DownloadQuality)
	}
	file := music.Ref{Source: music.Local, ID: "-3405806906806632598"}
	if s.LyricShift[neteaseRef(186016)] != -300 || s.LyricShift[file] != 500 {
		t.Errorf("lyric shift = %v", s.LyricShift)
	}
	if s.SceneSong[neteaseRef(68120011)] != 2 || s.SceneArtist[neteaseRef(73102)] != 1 {
		t.Errorf("scenes = %v, %v", s.SceneSong, s.SceneArtist)
	}
	if o := s.SidebarPlaylistOrder[1000001]; len(o) != 3 || o[0] != 3136952023 {
		t.Errorf("sidebar order = %v", s.SidebarPlaylistOrder)
	}
	// Written again, they are as they were; another source's are not kept.
	s.LyricShift[music.Ref{Source: "other", ID: "186016"}] = 100
	b, err := json.Marshal(struct {
		LyricShift  savedMap[int] `json:"lyricShift"`
		SceneSong   savedMap[int] `json:"sceneSong"`
		SceneArtist savedMap[int] `json:"sceneArtist"`
	}{s.LyricShift, s.SceneSong, s.SceneArtist})
	want := `{"lyricShift":{"-3405806906806632598":500,"186016":-300},"sceneSong":{"68120011":2},"sceneArtist":{"73102":1}}`
	if err != nil || string(b) != want {
		t.Errorf("written as %s, %v", b, err)
	}
}

// Covers the listener chose are keyed by playlist and by file; loudness by
// song, program and file.
func TestLegacyKeyedFiles(t *testing.T) {
	var covers map[string]ownCover
	readLegacy(t, "own-covers.json", &covers)
	if c, ok := covers[ownPlaylistKey(neteaseRef(581200111))]; !ok || c.Path == "" {
		t.Errorf("playlist cover missing from %v", covers)
	}
	// Kept on Windows: elsewhere its paths are not such as a file has.
	if c, ok := covers[ownSongKey(`D:\Music\Someone - 自己的歌.flac`)]; runtime.GOOS == "windows" && (!ok || c.Orig == "") {
		t.Errorf("file cover missing from %v", covers)
	}

	var loud map[string][2]float64
	readLegacy(t, "loudness.json", &loud)
	for _, k := range []string{"n186016", "p2534567890"} {
		if _, ok := loud[k]; !ok {
			t.Errorf("loudness has no %q", k)
		}
	}
}

// An account's ledger keeps Cloudy's plays, told or not, others' devices'
// and files', and NetEase's figures of the weeks by their start in seconds.
func TestLegacyLedger(t *testing.T) {
	defer swapPath(&listenDir, filepath.Join("testdata", "legacy", "listening"))()
	plays, since := readLedger(1000001)
	if since != 1795684207537 || len(plays) != 3 {
		t.Fatalf("ledger = %d plays since %d", len(plays), since)
	}
	if p := plays[0]; p.Dev != "pc" || p.DevID == "" || p.Secs != 180 {
		t.Errorf("another device's play = %+v", p)
	}
	if p := plays[1]; p.Track.ID != "186016" || !p.Told || p.Src != "playlist" {
		t.Errorf("a play told = %+v", p)
	}
	if p := plays[2]; p.Track.Source != music.Local || p.Track.LocalPath == "" || p.Told {
		t.Errorf("a file's play = %+v", p)
	}
	weeks := readNetWeeks(1000001)
	if w, ok := weeks[1797091200]; !ok || !w.OK || w.Days[6] != 60 {
		t.Errorf("NetEase's weeks = %+v", weeks)
	}
}

// swapPath points one of the files' path functions at path, and gives back
// a function that restores it.
func swapPath(fn *func() (string, error), path string) func() {
	old := *fn
	*fn = func() (string, error) { return path, nil }
	return func() { *fn = old }
}

// A file of the listener's is a hash of its path below zero, the same on
// every read and whatever the path's case; one Cloudy downloaded is its
// NetEase song. The indexes, the history and the lyric shifts keep these
// IDs, so the hash can't change.
func TestLegacyFileIdentity(t *testing.T) {
	path := `D:\Music\Someone - 自己的歌.flac`
	id := downloadFileID(path)
	if id >= 0 || id != downloadFileID(`d:\music\SOMEONE - 自己的歌.flac`) {
		t.Fatalf("file id = %d", id)
	}
	if id != -3405806906806632598 {
		t.Errorf("file id = %d: the hash changed, and with it every file's ID kept", id)
	}
	own := downloadFileTrack(local.Song{Path: path, Title: "自己的歌"}, "")
	if trackNum(own) != id || own.LocalPath != path || own.Artists[0].Name != "未知歌手" || own.Album.Name != "未知专辑" {
		t.Errorf("own file = %+v", own)
	}
	saved := downloadFileTrack(local.Song{Path: path, Title: "晴天", Ref: music.Ref{Source: "netease", ID: "186016"}}, "")
	if saved.ID != "186016" || saved.LocalPath != path {
		t.Errorf("downloaded file = %+v", saved)
	}
	// A song's own lyrics go by its song, a file's by its path, and an
	// episode has none.
	if k := ownLyricsKey(saved); k != "song:186016" {
		t.Errorf("song lyrics key = %q", k)
	}
	if k := ownLyricsKey(own); k != ownSongKey(path) {
		t.Errorf("file lyrics key = %q", k)
	}
	if k := ownLyricsKey(fixtureTrack(2087654321, music.Track{EpisodeID: "2534567890"})); k != "" {
		t.Errorf("episode lyrics key = %q", k)
	}
}
