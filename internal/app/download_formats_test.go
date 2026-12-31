package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// realTagDownload is tagDownload as the app has it, before the tests replace it.
var realTagDownload = tagDownload

// oggSource is a source whose songs download as Ogg Vorbis, with lyrics. It
// doesn't say at what level they come.
type oggSource struct {
	testmusic.Source
	url string
}

func (s *oggSource) Info() music.Info {
	return music.Info{ID: "other", Name: "别的音源", Qualities: []music.Quality{{ID: "hi", Label: "高"}}}
}
func (s *oggSource) Can(what string) bool { return what == "stream" || what == "lyrics" }
func (s *oggSource) Ext() *music.Ext      { return &music.Ext{Download: s} }
func (s *oggSource) Stream(context.Context, string, string) (*music.Stream, error) {
	return &music.Stream{URL: s.url, Type: "ogg"}, nil
}
func (s *oggSource) Lyrics(context.Context, string) (*music.Lyrics, error) {
	return &music.Lyrics{LRC: "[00:01.00]一句"}, nil
}

// A song downloaded as OGG has its lyrics beside it and nothing written into
// it; the index knows it as the source's song, still after the folder is read
// again, and no launch tries to tag it once more.
func TestDownloadedOGGStaysTheSourcesSong(t *testing.T) {
	song, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek.ogg"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(song) }))
	defer srv.Close()
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}}, &oggSource{Source: testmusic.Source{ID: "other"}, url: srv.URL + "/s"})
	a := testDownloadApp(t)
	old := tagDownload
	defer func() { tagDownload = old }()
	tagDownload = realTagDownload
	// The records as they are since sources, which can hold its song.
	useRecords(t, filepath.Dir(a.dl.index))
	tr := music.Track{Source: "other", ID: "x1", Name: "歌名", Artists: []music.Artist{{Name: "歌手"}}, Album: music.Album{Name: "专辑", ImageURL: "http://127.0.0.1:1/never"}, Duration: 5000}
	item, err := fetchDownload(t.Context(), tr, a.downloadLevel("other"), a.downloadFolder(), a.downloadLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	item.Tagged = tagDownload(t.Context(), item)
	if filepath.Base(item.Path) != "歌手 - 歌名.ogg" || item.Tagged || item.Level != "hi" {
		t.Fatalf("downloaded %+v", item)
	}
	if b, _ := os.ReadFile(item.Path); string(b) != string(song) {
		t.Error("something was written into the OGG")
	}
	if b, _ := os.ReadFile(download.LyricsPath(item.Path)); string(b) != "[00:01.00]一句" {
		t.Errorf("lyrics beside it: %q", b)
	}
	a.dl.items = []download.Item{item}
	a.saveDownloads(func() { t.Fatal("the index is not kept") })

	tagDownload = func(_ context.Context, it download.Item) bool { t.Errorf("tagged again: %s", it.Path); return false }
	for range 2 {
		a.dl.loaded, a.dl.fixed = false, false
		a.loadDownloads(true)
		if len(a.dl.items) != 1 || a.dl.items[0].Track.Ref() != tr.Ref() || a.dl.items[0].Track.Name != "歌名" {
			t.Fatalf("read again: %+v", a.dl.items)
		}
	}
	if a.downloadedFile(tr.Ref()) != item.Path {
		t.Error("the song does not play from its file")
	}
}

// A source's song has 下载到本机 in its menu where the source gives files to
// keep, and once kept, 从本地删除; one of a source that gives none has neither.
func TestSourceSongsDownloadFromTheirMenu(t *testing.T) {
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}},
		&oggSource{Source: testmusic.Source{ID: "other"}}, &testmusic.Source{ID: "plain"})
	a := testDownloadApp(t)
	has := func(tr music.Track, label string) bool {
		return slices.ContainsFunc(a.songActions(&tr, music.Ref{}), func(g []menuAction) bool {
			return slices.ContainsFunc(g, func(m menuAction) bool { return m.label == label })
		})
	}
	kept, none := testmusic.TrackFrom("other", "7"), testmusic.TrackFrom("plain", "7")
	if !has(kept, "下载到本机") || has(kept, "从本地删除") {
		t.Error("a song its source lets be kept can't be downloaded")
	}
	if has(none, "下载到本机") || has(none, "从本地删除") {
		t.Error("a song its source keeps to itself offers a download")
	}
	path := filepath.Join(a.downloadFolder(), "七.ogg")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.dl.items = []download.Item{{Track: kept, Path: path}}
	a.noteDownloads()
	if has(kept, "下载到本机") || !has(kept, "从本地删除") {
		t.Error("a song downloaded offers to be downloaded again")
	}
	kept.LocalPath = path
	if !has(kept, "从本地删除") || !has(kept, "在文件夹中显示") {
		t.Error("the file's own row does not lead to it")
	}
}

// While the index is still in the old format, which holds NetEase's songs
// alone, another source's is not downloaded: it would keep all of them from
// being saved.
func TestOldIndexTakesNoOtherSourcesSong(t *testing.T) {
	old, started := fetchDownload, make(chan bool)
	defer func() { fetchDownload = old }()
	fetchDownload = func(ctx context.Context, tr music.Track, _, _ string, _ download.Layout, _ download.Progress) (download.Item, error) {
		close(started)
		<-ctx.Done()
		return download.Item{}, ctx.Err()
	}
	a := testDownloadApp(t)
	theirs := testmusic.TrackFrom("other", "7")
	a.startDownload(theirs)
	if _, ok := a.dl.queue.current(); ok || !strings.Contains(a.toast, "旧格式") {
		t.Errorf("another source's song is downloaded; toast %q", a.toast)
	}
	useRecords(t, filepath.Dir(a.dl.index))
	a.startDownload(theirs)
	if cur, ok := a.dl.queue.current(); !ok || cur.Ref() != theirs.Ref() {
		t.Fatalf("not downloaded with the new index; toast %q", a.toast)
	}
	<-started
	a.cancelDownload()
}
