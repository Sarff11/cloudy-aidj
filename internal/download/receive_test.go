package download

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A connection that breaks off, stops or comes back otherwise does not cost
// the song, nor leave a damaged one.
func TestFetchOverBrokenConnections(t *testing.T) {
	oldIdle, oldWait := idleLimit, retryWait
	idleLimit, retryWait = 150*time.Millisecond, time.Millisecond
	defer func() { idleLimit, retryWait = oldIdle, oldWait }()

	song := append([]byte("ID3"), bytes.Repeat([]byte("0123456789abcdef"), 20000)...)
	sum := md5.Sum(song)
	half := len(song) / 2
	// whole and part serve all of the song, or from the byte asked for on.
	whole := func(w http.ResponseWriter, b []byte) {
		w.Header().Set("Content-Length", fmt.Sprint(len(song)))
		w.Write(b)
	}
	part := func(w http.ResponseWriter, r *http.Request, b []byte) {
		var from int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from); err != nil {
			t.Errorf("asked again with range %q", r.Header.Get("Range"))
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(song)-1, len(song)))
		w.Header().Set("Content-Length", fmt.Sprint(len(song)-from))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(b[from:])
	}
	cut := func(w http.ResponseWriter) {
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	for _, c := range []struct {
		name  string
		serve func(w http.ResponseWriter, r *http.Request, n int)
		asked int
		err   string
	}{
		{"breaks off", func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				whole(w, song[:half])
				cut(w)
			}
			part(w, r, song)
		}, 2, ""},
		{"stops bringing", func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				whole(w, song[:half])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			part(w, r, song)
		}, 2, ""},
		{"breaks off, and only serves all", func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				whole(w, song[:half])
				cut(w)
			}
			whole(w, song)
		}, 2, ""},
		{"breaks off, goes on with another song", func(w http.ResponseWriter, r *http.Request, n int) {
			switch n {
			case 1:
				whole(w, song[:half])
				cut(w)
			case 2:
				part(w, r, bytes.Repeat([]byte("x"), len(song)))
			default:
				whole(w, song)
			}
		}, 3, ""},
		{"busy at first", func(w http.ResponseWriter, r *http.Request, n int) {
			if n == 1 {
				http.Error(w, "", http.StatusBadGateway)
				return
			}
			whole(w, song)
		}, 2, ""},
		{"never answers", func(w http.ResponseWriter, r *http.Request, n int) { <-r.Context().Done() }, 4, errStalled.Error()},
		{"always breaks off", func(w http.ResponseWriter, r *http.Request, n int) {
			whole(w, song[:half])
			cut(w)
		}, 4, "下载不完整"}, // begun again twice, then given up
		{"is gone", func(w http.ResponseWriter, r *http.Request, n int) { http.Error(w, "", http.StatusForbidden) }, 1, "403"},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n++
				c.serve(w, r, n)
			}))
			defer srv.Close()
			src := stream(func(id, level string) (*music.Stream, error) {
				return &music.Stream{URL: srv.URL, Size: int64(len(song)), MD5: hex.EncodeToString(sum[:])}, nil
			})
			dir := t.TempDir()
			f, err := Fetch(context.Background(), src, testTrack(), "", dir, nil)
			if n != c.asked {
				t.Errorf("asked %d times, want %d", n, c.asked)
			}
			if c.err != "" {
				if left, _ := os.ReadDir(dir); err == nil || !strings.Contains(err.Error(), c.err) || len(left) > 0 {
					t.Fatalf("error %v, %d files left", err, len(left))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(f.Path); !bytes.Equal(b, song) || f.Size != int64(len(song)) {
				t.Errorf("%d bytes, not the song's %d", len(b), len(song))
			}
		})
	}
}

// Stopped by the listener, a download does not try on.
func TestFetchStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	src := stream(func(id, level string) (*music.Stream, error) { return &music.Stream{URL: srv.URL}, nil })
	if _, err := Fetch(ctx, src, testTrack(), "", t.TempDir(), nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// A server can make a song as it sends it, and says where it ends by the way
// it sends it: whole then, though the source's size is that of the file it is
// made from.
func TestSongMadeAsItIsSent(t *testing.T) {
	song := append([]byte("ID3"), bytes.Repeat([]byte("0123456789abcdef"), 20000)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush() // before its length is known
		w.Write(song)
	}))
	defer srv.Close()
	for _, size := range []int64{0, int64(len(song)), int64(len(song)) * 3} {
		f, err := Fetch(context.Background(), streamSource{music.Stream{URL: srv.URL, Type: "mp3", Size: size}}, music.Track{Source: "navi", ID: "1", Name: "歌"}, "", t.TempDir(), nil)
		if err != nil || f.Size != int64(len(song)) {
			t.Errorf("said to have %d bytes: %d of %d saved, %v", size, f.Size, len(song), err)
		}
	}
}

type streamSource struct{ st music.Stream }

func (s streamSource) Stream(context.Context, string, string) (*music.Stream, error) {
	st := s.st
	return &st, nil
}
