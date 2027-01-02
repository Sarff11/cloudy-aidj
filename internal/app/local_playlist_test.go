package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// filesApp is a signed-in app with a file of the listener's own, with what
// its source finds and takes in the test's hands. What is posted to the view
// waits for the test to run it.
type filesApp struct {
	*app
	t     *testing.T
	posts chan func()
	file  music.Track

	found     []music.Track // by a search
	searchErr error
	yes       bool // to the question
	uploaded  string
	uploadErr error
	takeErr   error // the playlist's

	asked chan question
	added chan string // "playlist:song"
}

func newFilesApp(t *testing.T) *filesApp {
	t.Helper()
	path := filepath.Join(t.TempDir(), "小样.mp3")
	if err := os.WriteFile(path, []byte("not really music"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &filesApp{app: uploadTestApp(t), t: t, yes: true, uploaded: "99",
		posts: make(chan func(), 100), asked: make(chan question, 10), added: make(chan string, 10)}
	f.mine = []music.Playlist{{ID: "11", Name: "睡前"}, {ID: "12", Name: "通勤"}}
	f.file = fixtureTrack(0, music.Track{Name: "小样", Artists: []music.Artist{{Name: "朋友"}}, Duration: 200000, LocalPath: path})
	oldPost, oldAsk, oldDrive, oldSearch, oldAdd, oldMine := postFiles, askUpload, hasDrive, searchSongs, addToPlaylist, fetchPersonalPlaylists
	t.Cleanup(func() {
		postFiles, askUpload, hasDrive, searchSongs, addToPlaylist, fetchPersonalPlaylists = oldPost, oldAsk, oldDrive, oldSearch, oldAdd, oldMine
	})
	postFiles = func(_ *app, fn func()) { f.posts <- fn }
	askUpload = func(_ *app, q question) bool { f.asked <- q; return f.yes }
	hasDrive = func() bool { return true }
	searchSongs = func(string, int) ([]music.Track, error) { return f.found, f.searchErr }
	uploadToCloud = func(context.Context, string, music.UploadMeta, func(sent, total int64)) (string, error) {
		return f.uploaded, f.uploadErr
	}
	addToPlaylist = func(list music.Ref, songs []music.Track) error {
		if f.takeErr != nil {
			return f.takeErr
		}
		for _, tr := range songs {
			f.added <- list.ID + ":" + tr.Source + "/" + tr.ID
		}
		return nil
	}
	fetchPersonalPlaylists = func(int64) ([]music.Playlist, []music.Playlist, error) { return nil, nil, errors.New("offline") }
	return f
}

// until runs what is posted until the toast says so.
func (f *filesApp) until(toast string) {
	f.t.Helper()
	late := time.After(5 * time.Second)
	for f.toast != toast {
		select {
		case fn := <-f.posts:
			fn()
		case <-late:
			f.t.Fatalf("says %q, want %q", f.toast, toast)
		}
	}
}

func (f *filesApp) wantAdded(want ...string) {
	f.t.Helper()
	var got []string
	for len(f.added) > 0 {
		got = append(got, <-f.added)
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("added %q, want %q", got, want)
	}
}

// A file of the listener's own goes into a playlist as the song it is in the
// catalogue, which the toast names, and nothing is uploaded (#133).
func TestAddFileAsItsSong(t *testing.T) {
	f := newFilesApp(t)
	f.found = []music.Track{fixtureTrack(5, music.Track{Name: "小样", Artists: []music.Artist{{Name: "朋友"}}, Duration: 201000})}
	acts := f.songActions(&f.file, music.Ref{})
	i := slices.IndexFunc(acts, func(g []menuAction) bool { return g[0].label == "添加到歌单" })
	if i < 0 {
		t.Fatal("its menu adds it to no playlist")
	}
	lists := acts[i][0].sub
	lists[len(lists)-1][0].do()
	f.until("已添加到歌单：小样 - 朋友")
	f.wantAdded("11:netease/5")
	if len(f.asked) > 0 || f.up.queue.count() > 0 {
		t.Error("asked to upload a song of the catalogue")
	}
}

// A file the catalogue has not, or has no more, goes up to the drive, once
// the listener says so, and then into the playlist.
func TestAddFileThroughDrive(t *testing.T) {
	f := newFilesApp(t)
	f.found = []music.Track{fixtureTrack(5, music.Track{Name: "小样", Artists: []music.Artist{{Name: "朋友"}}, Duration: 200000, TakenDown: true})}
	f.addTo(neteaseRef(11), &f.file)
	f.until("已上传并加入歌单：小样")
	f.wantAdded("11:netease/99")
	if len(f.asked) != 1 {
		t.Errorf("asked %d times", len(f.asked))
	}
}

// Said no, nothing goes up; nor is anything asked when the search itself
// failed, which says nothing of the song.
func TestAddFileUploadsNothingUnasked(t *testing.T) {
	f := newFilesApp(t)
	f.yes = false
	f.addTo(neteaseRef(11), &f.file)
	<-f.asked
	f.searchErr = errors.New("fetch failed")
	f.addTo(neteaseRef(11), &f.file)
	f.until("添加失败，请稍后再试")
	if len(f.asked) > 0 || f.up.queue.count() > 0 {
		t.Error("offered to upload a song it could not look for")
	}
	f.wantAdded()
}

// Of several songs, those of the source and the files found go in together,
// and the question is about the rest.
func TestAddSongsAndFiles(t *testing.T) {
	f := newFilesApp(t)
	f.yes = false
	other := f.file
	other.Name = "现场"
	other.LocalPath += ".flac"
	f.found = []music.Track{fixtureTrack(5, music.Track{Name: "小样", Artists: []music.Artist{{Name: "朋友"}}, Duration: 200000})}
	f.addAllTo(neteaseRef(11), []music.Track{fixtureSong(1), f.file, other, f.file})
	f.until("已添加 2 首到歌单")
	f.wantAdded("11:netease/1", "11:netease/5")
	if q := <-f.asked; q.detail != uploadQuestion([]music.Track{other}).detail {
		t.Errorf("asked %q", q.detail)
	}
}

// The search failing halfway, the songs found before it go in all the same.
func TestAddFilesKeepsThoseFound(t *testing.T) {
	f := newFilesApp(t)
	other := f.file
	other.LocalPath += ".flac"
	n := 0
	searchSongs = func(string, int) ([]music.Track, error) {
		if n++; n > 1 {
			return nil, errors.New("fetch failed")
		}
		return []music.Track{fixtureTrack(5, music.Track{Name: "小样", Artists: []music.Artist{{Name: "朋友"}}, Duration: 200000})}, nil
	}
	f.addAllTo(neteaseRef(11), []music.Track{f.file, other})
	f.until("还有 1 首没查到，请稍后再试")
	f.wantAdded("11:netease/5")
}

// Asked into a second playlist while it goes up, a file goes into both.
func TestUploadIntoTwoPlaylists(t *testing.T) {
	f := newFilesApp(t)
	going, goOn := make(chan bool, 2), make(chan bool, 2)
	uploadToCloud = func(context.Context, string, music.UploadMeta, func(sent, total int64)) (string, error) {
		going <- true
		<-goOn
		return "99", nil
	}
	f.addTo(neteaseRef(11), &f.file)
	f.until("已加入上传：小样")
	<-going
	f.addTo(neteaseRef(12), &f.file)
	f.until("上传完成后会加入歌单")
	goOn <- true
	goOn <- true
	f.until("已加入上传：小样") // again, for the second
	f.until("已上传并加入歌单：小样")
	f.wantAdded("11:netease/99", "12:netease/99")
}

// A song that went up and did not get into its playlist is kept as failed,
// across launches too, and trying again puts it there.
func TestUploadNotListedIsKept(t *testing.T) {
	f := newFilesApp(t)
	f.takeErr = errors.New("netease: 歌单不存在")
	f.up.queue.restored = true
	f.addTo(neteaseRef(11), &f.file)
	f.until("已上传到云盘，没能加入歌单：小样")

	g := newFilesApp(t)
	g.settings.path = f.settings.path
	g.restoreUploadQueue()
	if len(g.up.queue.failed) != 1 {
		t.Fatalf("kept %+v", g.up.queue.failed)
	}
	g.retryUploads()
	g.until("已上传并加入歌单：小样")
	g.wantAdded("11:netease/99")
}

// An upload stopped as it ended, as when the account changes, puts nothing
// into a playlist.
func TestStoppedUploadListsNothing(t *testing.T) {
	f := newFilesApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := listUploaded(ctx, "99", []music.Ref{neteaseRef(11)}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	f.wantAdded()
}
