package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

type fallbackStubMedia struct {
	stream func(ctx context.Context, ref music.Ref, quality string) (*music.Stream, error)
}

func (m fallbackStubMedia) Stream(ctx context.Context, ref music.Ref, quality string) (*music.Stream, error) {
	return m.stream(ctx, ref, quality)
}

func (fallbackStubMedia) Lyrics(context.Context, music.Ref) (*music.Lyrics, error) {
	return nil, music.ErrUnavailable
}

func tinyWAVBytes(samples int) []byte {
	const (
		channels = 1
		rate     = 8000
		bps      = 16
	)
	dataSize := samples * channels * (bps / 8)
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+dataSize))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate*channels*(bps/8)))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels*(bps/8)))
	_ = binary.Write(&b, binary.LittleEndian, uint16(bps))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(dataSize))
	b.Write(make([]byte, dataSize))
	return b.Bytes()
}

func TestPlayerFallbackStreamOnUnavailable(t *testing.T) {
	wav := tinyWAVBytes(800)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(wav)
	}))
	defer srv.Close()

	var nativeCalls, fallbackCalls atomic.Int32
	p := &Player{
		Cache: NewCache(t.TempDir(), 16<<20),
		Media: fallbackStubMedia{
			stream: func(context.Context, music.Ref, string) (*music.Stream, error) {
				nativeCalls.Add(1)
				return nil, music.ErrUnavailable
			},
		},
		FallbackStream: func(context.Context, music.Track) (*music.Stream, string, string, error) {
			fallbackCalls.Add(1)
			return &music.Stream{
				URL:     srv.URL + "/huahai.wav",
				Type:    "wav",
				Quality: "lossless",
				Size:    int64(len(wav)),
			}, "qq", "003cI52o4daJJL", nil
		},
	}

	song := music.Track{Source: music.NetEase, ID: "185668", Name: "花海", Duration: 264000}
	info, st, err := p.openContext(t.Context(), song, "exhigh")
	if err != nil {
		t.Fatalf("openContext fallback: %v", err)
	}
	if info.FallbackSource != "qq" || info.FallbackTrackID != "003cI52o4daJJL" {
		t.Fatalf("fallback metadata = %+v", info)
	}
	if nativeCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatalf("calls native=%d fallback=%d", nativeCalls.Load(), fallbackCalls.Load())
	}
	// Drain and close so the cache commits the downloaded fallback file.
	buf := make([]float32, 4096)
	for {
		if _, err := st.Read(buf); err != nil {
			break
		}
	}
	st.Close()

	// Cached under fallback track identity, never under NetEase's native cache slot.
	if dl, _, ok := p.Cache.lookupTrack(song, "exhigh"); ok {
		dl.Close()
		t.Fatal("fallback audio polluted native NetEase cache key")
	}
	// Second open hits the fallback track's disk cache with zero extra HTTP fetches.
	info2, st2, err := p.openContext(t.Context(), song, "exhigh")
	if err != nil {
		t.Fatalf("second openContext: %v", err)
	}
	st2.Close()
	if info2.FallbackSource != "qq" || info2.FallbackTrackID != "003cI52o4daJJL" {
		t.Fatalf("cached fallback metadata lost: %+v", info2)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP fetch with cache reuse, got %d", hits.Load())
	}
}

func TestPlayerFallbackTakenDownAndErrorGuards(t *testing.T) {
	var nativeCalls, fallbackCalls atomic.Int32
	p := &Player{
		Media: fallbackStubMedia{
			stream: func(context.Context, music.Ref, string) (*music.Stream, error) {
				nativeCalls.Add(1)
				return nil, music.ErrNoSource
			},
		},
		FallbackStream: func(context.Context, music.Track) (*music.Stream, string, string, error) {
			fallbackCalls.Add(1)
			return &music.Stream{URL: "https://audio.test/ok.mp3", Type: "mp3", Quality: "exhigh"}, "qq", "q1", nil
		},
	}

	// ErrNoSource must NOT fall back when track is not taken down.
	_, err := p.streamOf(t.Context(), music.Track{Source: music.NetEase, ID: "1", Name: "A"}, "exhigh")
	if !errors.Is(err, music.ErrNoSource) {
		t.Fatalf("err = %v, want ErrNoSource", err)
	}
	if fallbackCalls.Load() != 0 {
		t.Fatalf("fallback called %d times on ErrNoSource", fallbackCalls.Load())
	}

	// Taken-down track tries fallback first and skips unnecessary native call.
	nativeCalls.Store(0)
	st, err := p.streamOf(t.Context(), music.Track{Source: music.NetEase, ID: "2", Name: "花海", Unavailable: true, TakenDown: true}, "exhigh")
	if err != nil {
		t.Fatalf("takenDown fallback err: %v", err)
	}
	if st.FallbackSource != "qq" || st.FallbackTrackID != "q1" {
		t.Fatalf("fallback stream = %+v", st)
	}
	if nativeCalls.Load() != 0 || fallbackCalls.Load() != 1 {
		t.Fatalf("calls native=%d fallback=%d, want 0/1", nativeCalls.Load(), fallbackCalls.Load())
	}
}
