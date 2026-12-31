package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// allOf waits for the end of dl and returns what came in.
func allOf(dl *download) ([]byte, error) {
	n := dl.waitFor(1 << 40)
	return dl.peek(0, int(n)), dl.errSnapshot()
}

// A server that takes no ranges sends the song whole again after a dropped
// connection: what is in already is passed over.
func TestResumeFromServerWithoutRanges(t *testing.T) {
	song := make([]byte, 300<<10)
	for i := range song {
		song[i] = byte(i * 7 / 5)
	}
	for _, tc := range []struct {
		name    string
		chunked bool
		drops   int
		size    int64 // as the source says
		again   []byte
		ok      bool
	}{
		{"with its length", false, 1, int64(len(song)), song, true},
		{"dropped twice", false, 2, int64(len(song)), song, true},
		{"without its length", true, 1, int64(len(song)), song, true},
		{"another song", false, 1, int64(len(song)), song[:len(song)-100], false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				body := song
				if calls > 1 {
					body = tc.again
				}
				if !tc.chunked {
					w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				}
				if calls <= tc.drops {
					w.Write(body[:calls*100<<10])
					w.(http.Flusher).Flush()
					panic(http.ErrAbortHandler)
				}
				w.Write(body)
			}))
			defer srv.Close()
			dl := startDownload(srv.URL, nil, tc.size, nil, nil, nil)
			defer dl.Close()
			got, err := allOf(dl)
			if tc.ok != (err == nil && bytes.Equal(got, song)) {
				t.Errorf("%d bytes of %d, %v, after %d requests", len(got), len(song), err, calls)
			}
			var status *streamHTTPError
			if !tc.ok && !errors.As(err, &status) {
				t.Errorf("another song came of it: %v", err)
			}
		})
	}
}

// A source may say a song is longer than it is: where the server's answer
// says it ends is its end. The cache does not keep it, for it may be cut.
func TestSongShorterThanItsSourceSays(t *testing.T) {
	song := bytes.Repeat([]byte("song"), 5000)
	for _, chunked := range []bool{true, false} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if chunked {
				w.(http.Flusher).Flush()
				w.Write(song)
				return
			}
			// As a server of HTTP/1.0: the closed connection is the end.
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			fmt.Fprintf(c, "HTTP/1.0 200 OK\r\n\r\n%s", song)
			c.Close()
		}))
		kept := false
		keep := func(part string, n int64) (string, bool) { kept = true; return part, true }
		dl := startDownload(srv.URL, nil, int64(len(song))+500, nil, keep, nil)
		got, err := allOf(dl)
		// While the download is busy, Progress says what it said last.
		share := dl.Progress()
		for i := 0; share != 1 && i < 2000; i++ {
			time.Sleep(time.Millisecond)
			share = dl.Progress()
		}
		if err != nil || !bytes.Equal(got, song) || share != 1 {
			t.Errorf("chunked %v: %d bytes of %d, %v, share %v, after %d requests", chunked, len(got), len(song), err, share, calls)
		}
		if kept {
			t.Errorf("chunked %v: the cache kept it", chunked)
		}
		dl.Close()
		srv.Close()
	}
}

// A FLAC cut short before its sound is skipped, rather than loaded for ever.
func TestFLACCutBeforeItsSound(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "seek.flac"))
	if err != nil {
		t.Fatal(err)
	}
	start, err := flacDataStart(downloaded(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int64{4, 20, 41, 60, start - 1, start} {
		path := filepath.Join(t.TempDir(), "cut.flac")
		if err := os.WriteFile(path, b[:n], 0o644); err != nil {
			t.Fatal(err)
		}
		_, s, err := openLocal(path, 5000)
		if s != nil {
			s.Close()
		}
		if _, again := retryWait(err, 0); err == nil || again || !unplayable(err) {
			t.Errorf("cut to %d of %d bytes: %v, tried again %v", n, len(b), err, again)
		}
	}
}

// The session's song, whose address does not come as the player starts, stays
// with its place, and is asked for again as it is played.
func TestRestoredSongWithoutAddressStays(t *testing.T) {
	quietNavigation(t)
	retryAudio(t)
	calls := map[int64]int{}
	songURL = func(_ context.Context, id int64, _ string) (*Stream, error) {
		calls[id]++
		if id == 5 && calls[id] > 1 {
			return &Stream{URL: "https://audio.test/song", Type: "mp3", Level: "exhigh"}, nil
		}
		return nil, music.ErrNoStream
	}
	var queue []music.Track
	for i := 1; i <= 8; i++ {
		queue = append(queue, music.Track{Source: "netease", ID: strconv.Itoa(i), Duration: 5000})
	}
	p, ch := navigationPlayer(t, queue)
	order := make([]int, len(queue))
	for i := range order {
		order[i] = i
	}
	if !p.Restore(Session{Queue: queue, Order: order, At: 4, Position: 3000}) {
		t.Fatal("not restored")
	}
	finishNavigation(t, p, ch)
	if p.Current().ID != "5" || p.Playing() || p.Position() != 3*time.Second || p.Err() == "" || calls[6] != 0 {
		t.Fatalf("at %s, playing %v, %v in, %q; asked for %v", p.Current().ID, p.Playing(), p.Position(), p.Err(), calls)
	}
	p.TogglePlay()
	finishNavigation(t, p, ch)
	if p.Current().ID != "5" || !p.Playing() || calls[5] != 2 {
		t.Fatalf("played: at %s, playing %v, %q; asked for %v", p.Current().ID, p.Playing(), p.Err(), calls)
	}
}

// The window is told how far a song has come without waiting for the disk.
func TestProgressDoesNotWaitForTheDisk(t *testing.T) {
	dl := downloaded(make([]byte, 1000))
	dl.Progress()
	dl.mu.Lock()
	defer dl.mu.Unlock()
	said := make(chan bool)
	go func() {
		if dl.Progress() != 1 || dl.dry(0) {
			t.Error("told wrong")
		}
		close(said)
	}()
	select {
	case <-said:
	case <-time.After(5 * time.Second):
		t.Fatal("waited")
	}
}
