package player

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// silentWAV is a WAV of seconds of silence.
func silentWAV(t *testing.T, seconds int) string {
	t.Helper()
	const rate = 8000
	var b bytes.Buffer
	n := uint32(rate * seconds * 4)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+n)
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(2), uint32(rate), uint32(rate * 4), uint16(4), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, n)
	b.Write(make([]byte, n))
	path := filepath.Join(t.TempDir(), "episode.wav")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// An episode's speed changed as it plays leaves it where it is, all of it
// still there to go to, and its end where its audio ends: the length stayed
// that at the speed it was loaded at.
func TestPodcastSpeedChangesLength(t *testing.T) {
	cover := fetchCover
	fetchCover = func(music.Track) ([]byte, error) { return nil, nil }
	posts := make(chan func(), 64)
	p := &Player{Media: testMedia{}, post: func(fn func()) { posts <- fn }, at: -1, gain: 1, PodcastSpeed: 2}
	path := silentWAV(t, 100)
	t.Cleanup(func() {
		p.stop()
		fetchCover = cover
		// The song closes its file a moment later.
		for i := 0; os.Remove(path) != nil && i < 200; i++ {
			time.Sleep(10 * time.Millisecond)
		}
	})
	p.Cue([]music.Track{{Source: "netease", ID: "1", EpisodeID: "1", Name: "节目", Duration: 100000, LocalPath: path}})
	p.loadSkipping(0, 0, false, 0, 1)
	for p.out == nil {
		select {
		case fn := <-posts:
			fn()
		case <-time.After(10 * time.Second):
			t.Fatalf("not loaded: %q", p.err)
		}
	}
	near := func(what string, got, want time.Duration) {
		t.Helper()
		if d := got - want; d < -50*time.Millisecond || d > 50*time.Millisecond {
			t.Errorf("%s %v, want %v", what, got, want)
		}
	}
	p.Seek(70 * time.Second)
	near("at 2x", p.Position(), 70*time.Second)
	near("length at 2x", p.out.Duration(), 50*time.Second)
	p.SetPodcastSpeed(1)
	near("then at 1x", p.Position(), 70*time.Second)
	near("length at 1x", p.out.Duration(), 100*time.Second)
	p.Seek(90 * time.Second)
	near("sought", p.Position(), 90*time.Second)
	p.SetPodcastSpeed(1.5)
	near("then at 1.5x", p.Position(), 90*time.Second)
	near("length at 1.5x", p.out.Duration(), 100*time.Second*2/3)
}
