//go:build windows

package player

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// A song Windows decodes says that it waits for its bytes as it plays, as
// the player's own decoders do, and plays on once they come.
func TestStalledAACIsLoading(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "sine.aac"))
	if err != nil {
		t.Fatal(err)
	}
	// Long enough that Windows does not read all of it ahead.
	song := b
	for len(song) < 1<<20 {
		song = append(song, b...)
	}
	goOn := make(chan bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(song)))
		w.Write(song[:len(song)/2])
		w.(http.Flusher).Flush()
		<-goOn
		w.Write(song[len(song)/2:])
	}))
	defer srv.Close()
	dl := startDownload(srv.URL, nil, int64(len(song)), nil, nil, nil)
	s, err := openStream(dl, 0)
	if err != nil {
		close(goOn)
		t.Fatal(err)
	}
	defer s.Close()
	if dl.dry(0) {
		t.Error("loading as it is opened")
	}
	ended := make(chan error)
	go func() {
		buf := make([]float32, 8192)
		for {
			if _, err := s.Read(buf); err != nil {
				ended <- err
				return
			}
		}
	}()
	for end := time.Now().Add(20 * time.Second); !dl.dry(20 * time.Millisecond); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Error("it waits for bytes, and does not say so")
			break
		}
	}
	close(goOn)
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("it does not play on")
	}
	if dl.dry(0) {
		t.Error("still loading at its end")
	}
}
