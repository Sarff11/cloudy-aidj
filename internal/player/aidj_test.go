package player

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"

	"netease-music-mygo/internal/netease"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// openDJAudio enforces Douhua voice identity, NetEase HTTPS allowlist (including
// redirects), treats expired 403/404 links as ErrUnavailable, and decodes valid
// MP3 bytes directly in memory with exact duration.
func TestOpenDJAudioValidationAndDecode(t *testing.T) {
	orig := djHTTPTransport
	defer func() { djHTTPTransport = orig }()

	sampleMP3, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}

	// Reject non-Douhua voice before hitting the network.
	called := false
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	badVoice := netease.Track{ID: -1, AudioURL: "https://aidj.music.126.net/a.mp3", DJVoice: "M791-C2"}
	if _, _, err := openDJAudio(context.Background(), badVoice); !errors.Is(err, netease.ErrUnavailable) || called {
		t.Fatalf("wrong voice = (%v, called=%v), want ErrUnavailable without HTTP", err, called)
	}

	// Reject non-NetEase audio URL.
	badHost := netease.Track{ID: -2, AudioURL: "https://evil.example/a.mp3", DJVoice: netease.DouhuaTimbreKey}
	if _, _, err := openDJAudio(context.Background(), badHost); !errors.Is(err, netease.ErrUnavailable) || called {
		t.Fatalf("evil host = (%v, called=%v), want ErrUnavailable without HTTP", err, called)
	}

	// Reject redirect to non-NetEase host.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Location", "https://evil.example/hijack.mp3")
		return &http.Response{StatusCode: http.StatusFound, Header: h, Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
	})
	good := netease.Track{ID: -3, AudioURL: "https://aidj.music.126.net/clip.mp3", DJVoice: netease.DouhuaTimbreKey}
	if _, _, err := openDJAudio(context.Background(), good); !errors.Is(err, netease.ErrUnavailable) {
		t.Fatalf("evil redirect = %v, want ErrUnavailable", err)
	}

	// Expired signed link (403) returns ErrUnavailable so the player skips cleanly.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
	})
	if _, _, err := openDJAudio(context.Background(), good); !errors.Is(err, netease.ErrUnavailable) {
		t.Fatalf("403 = %v, want ErrUnavailable", err)
	}

	// Valid Douhua clip decodes cleanly without URL leaking onto Stream.
	djHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(sampleMP3)), Request: r}, nil
	})
	st, s, err := openDJAudio(context.Background(), good)
	if err != nil {
		t.Fatalf("valid clip failed: %v", err)
	}
	defer s.Close()
	if st.URL != "" || st.Type != "mp3" || st.Size != int64(len(sampleMP3)) {
		t.Fatalf("unexpected stream info: %+v", st)
	}
	if s.SampleRate() != 44100 || s.Len() <= 0 {
		t.Fatalf("unexpected decoded mp3 stream: rate=%d len=%d", s.SampleRate(), s.Len())
	}
}

// RestorePlaying restores a saved session with play=true or play=false and keeps
// the saved track index, position, and play mode.
func TestRestorePlayingState(t *testing.T) {
	p := New(func(func()) {})
	origURL := songURL
	defer func() { songURL = origURL }()
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		return nil, netease.ErrUnavailable
	}

	s := Session{
		Queue:    []netease.Track{{ID: 10, Name: "甲"}, {ID: 20, Name: "乙"}},
		Order:    []int{0, 1},
		At:       1,
		Repeat:   RepeatAll,
		Position: 12345,
	}
	if !p.RestorePlaying(s, true) {
		t.Fatal("RestorePlaying returned false")
	}
	if !p.Playing() || p.Current() == nil || p.Current().ID != 20 || p.Repeat() != RepeatAll {
		t.Fatalf("restored state = (playing=%v cur=%+v repeat=%v)", p.Playing(), p.Current(), p.Repeat())
	}
	if p.Position().Milliseconds() != 12345 {
		t.Fatalf("restored position = %dms, want 12345ms", p.Position().Milliseconds())
	}
}
