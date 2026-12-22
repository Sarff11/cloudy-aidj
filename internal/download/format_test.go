package download

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// serve answers a song of these bytes, said to be of type kind, and says how
// many of them were taken.
func serve(t *testing.T, kind string, song []byte) (music.Download, *atomic.Int64) {
	sent := new(atomic.Int64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for b := song; len(b) > 0; {
			n, err := w.Write(b[:min(len(b), 64<<10)])
			sent.Add(int64(n))
			if err != nil {
				return
			}
			w.(http.Flusher).Flush()
			b = b[n:]
		}
	}))
	t.Cleanup(srv.Close)
	return stream(func(id, level string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/song", Type: kind}, nil
	}), sent
}

func testdata(t *testing.T, name string) []byte {
	b, err := os.ReadFile(filepath.Join("..", "player", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A song is kept as what its bytes say it is, whatever its source called it,
// at the level asked for where the source names none.
func TestFetchNamesWhatArrives(t *testing.T) {
	wav := append([]byte("RIFF\x24\x10\x00\x00WAVEfmt "), make([]byte, 4096)...)
	flac := testdata(t, "seek.flac")
	tagged := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x05hello"), flac...)
	for _, tc := range []struct {
		name, kind string
		song       []byte
		ext        string
	}{
		{"mp3", "mp3", testdata(t, "seek.mp3"), "mp3"},
		{"flac", "flac", flac, "flac"},
		{"a FLAC after a tag", "flac", tagged, "flac"},
		{"ogg", "ogg", testdata(t, "seek.ogg"), "ogg"},
		{"m4a", "m4a", testdata(t, "sine.m4a"), "m4a"},
		{"wav", "wav", wav, "wav"},
		{"a FLAC called mp3", "mp3", flac, "flac"},
		{"of no type", "", testdata(t, "seek.ogg"), "ogg"},
		{"of a type there is none of", "vorbis", testdata(t, "seek.ogg"), "ogg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, _ := serve(t, tc.kind, tc.song)
			dir := t.TempDir()
			f, err := FetchAs(context.Background(), src, testTrack(), "best", dir, Layout{Folder: "{artist}"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Ext(f.Path) != "."+tc.ext || f.Level != "best" || filepath.Dir(f.Path) == dir {
				t.Errorf("saved %+v", f)
			}
			if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, tc.song) {
				t.Error("the file is not what was served")
			}
		})
	}
}

// What Cloudy can't play is refused by name, before all of it is fetched, and
// leaves nothing behind.
func TestFetchRefusesOtherFormats(t *testing.T) {
	long := make([]byte, 32<<20)
	for name, tc := range map[string]struct {
		head []byte
		want string
	}{
		"Opus": {testdata(t, "sine.opus"), "Opus"},
		"AAC":  {testdata(t, "sine.aac"), "AAC"},
		"APE":  {[]byte("MAC \x96\x0f\x00\x00"), "APE"},
		"WMA":  {[]byte("\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa"), "WMA"},
		"page": {[]byte("<!doctype html><title>no</title>"), "不是有效的音频"},
	} {
		t.Run(name, func(t *testing.T) {
			src, sent := serve(t, "mp3", append(bytes.Clone(tc.head), long...))
			dir := t.TempDir()
			_, err := FetchAs(context.Background(), src, testTrack(), "best", dir, Layout{Folder: "{artist}"}, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v", err)
			}
			if left, _ := os.ReadDir(dir); len(left) > 0 {
				t.Errorf("left %v", left)
			}
			if sent.Load() > int64(len(long)/2) {
				t.Errorf("%d bytes of it were fetched", sent.Load())
			}
		})
	}
}
