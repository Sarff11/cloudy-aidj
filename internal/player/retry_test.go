package player

import (
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

func settleRetries(ch chan func()) {
	for {
		synctest.Wait()
		if len(ch) == 0 {
			return
		}
		for len(ch) > 0 {
			(<-ch)()
		}
	}
}

// A longer outage must keep retrying the same song with a capped delay, without pausing it.
func TestRetryOutageKeepsLoading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		quietNavigation(t)
		calls := 0
		songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
			calls++
			return nil, context.DeadlineExceeded
		}
		p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}, {Source: "netease", ID: "2"}, {Source: "netease", ID: "3"}})
		p.Next()
		settleRetries(ch)
		for i, delay := range []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second} {
			time.Sleep(delay - time.Millisecond)
			settleRetries(ch)
			if calls != i+1 {
				t.Fatalf("retried too early: calls=%d, want %d", calls, i+1)
			}
			time.Sleep(time.Millisecond)
			settleRetries(ch)
			if calls != i+2 || p.Current().ID != "2" || !p.Loading() || !p.Playing() {
				t.Fatalf("outage stopped or skipped: calls=%v id=%v loading=%v playing=%v", calls, p.Current().ID, p.Loading(), p.Playing())
			}
		}
	})
}

// Pausing must cancel a retry, including one whose timer has already posted to the UI.
func TestRetryPauseCancels(t *testing.T) {
	for _, posted := range []bool{false, true} {
		t.Run(map[bool]string{false: "waiting", true: "posted"}[posted], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				quietNavigation(t)
				calls := 0
				songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
					calls++
					return nil, context.DeadlineExceeded
				}
				p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}, {Source: "netease", ID: "2"}})
				p.Next()
				settleRetries(ch)
				if posted {
					time.Sleep(500 * time.Millisecond)
					synctest.Wait()
				}
				p.TogglePlay()
				settleRetries(ch)
				time.Sleep(20 * time.Second)
				settleRetries(ch)
				if calls != 1 || p.Playing() || p.Loading() {
					t.Fatalf("retry ignored pause: calls=%d loading=%v playing=%v", calls, p.Loading(), p.Playing())
				}
				p.TogglePlay()
				settleRetries(ch)
				if calls != 2 || !p.Playing() || !p.Loading() {
					t.Fatal("Play did not resume loading the selected song")
				}
			})
		})
	}
}

// Next, Previous and a direct choice must supersede even an already queued retry.
func TestRetryNavigationCancels(t *testing.T) {
	for _, action := range []string{"next", "previous", "jump"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				quietNavigation(t)
				var asked []int64
				songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
					asked = append(asked, id)
					if id == 2 {
						return nil, context.DeadlineExceeded
					}
					return nil, errors.New("获取播放地址失败（301）")
				}
				p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}, {Source: "netease", ID: "2"}, {Source: "netease", ID: "3"}, {Source: "netease", ID: "4"}})
				p.Jump(1)
				settleRetries(ch)
				time.Sleep(500 * time.Millisecond)
				synctest.Wait()
				want := int64(3)
				switch action {
				case "next":
					p.Next()
				case "previous":
					p.Prev()
					want = 1
				case "jump":
					p.Jump(3)
					want = 4
				}
				settleRetries(ch)
				time.Sleep(20 * time.Second)
				settleRetries(ch)
				if len(asked) < 2 || num(*p.Current()) != want {
					t.Fatalf("old retry replaced %s: asked=%v current=%d", action, asked, num(*p.Current()))
				}
				for _, id := range asked[1:] {
					if id != want {
						t.Fatalf("old retry asked for %d after choosing %d", id, want)
					}
				}
			})
		})
	}
}

// A reconnect after interrupted playback must resume its position and honor a seek made while loading.
func TestRetryInterruptedAudioResumes(t *testing.T) {
	for _, seek := range []bool{false, true} {
		t.Run(map[bool]string{false: "resume", true: "seek"}[seek], func(t *testing.T) {
			quietNavigation(t)
			st := retryAudio(t)
			calls := 0
			songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
				calls++
				return st, nil
			}
			p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1", Duration: 5000}, {Source: "netease", ID: "2"}})
			dl := downloaded(nil)
			dl.err = io.ErrUnexpectedEOF
			s := &checkedStream{stream: &mp3Stream{dl: dl, drop: dl.Close}}
			p.stream, p.out, p.playing = s, audio.NewPlayer(silence{}), true
			want := 2 * time.Second
			p.out.Seek(want)
			p.finish(s)
			if seek {
				want = 3 * time.Second
				p.Seek(want)
			}
			finishNavigation(t, p, ch)
			if calls != 1 || !p.Ready() || !p.Playing() || p.Current().ID != "1" || p.Position() < want {
				t.Fatalf("reconnect lost playback: calls=%v ready=%v playing=%v id=%v position=%v", calls, p.Ready(), p.Playing(), p.Current().ID, p.Position())
			}
		})
	}
}

// fromSource is err as the player has it from a source.
func fromSource(err error) error { return sourceErr(context.Background(), err) }

// Only explicit unavailability or cancellation stops an address retry, regardless of its code.
func TestRetryErrorPolicy(t *testing.T) {
	for _, c := range []struct {
		name    string
		err     error
		attempt int
		want    bool
	}{
		{"cancelled", context.Canceled, 0, false},
		{"unavailable", fromSource(music.ErrUnavailable), 0, false},
		{"no_copyright", fromSource(music.Fail(music.ErrNoCopyright, "这首歌暂无版权")), 0, false},
		{"refused", fromSource(errors.New("获取播放地址失败（400）")), 20, true},
		{"parse_failure", fromSource(errors.New("invalid response")), 20, true},
		{"no_address", fromSource(music.ErrNoStream), songRetries - 1, true},
		{"no_address_again", fromSource(music.ErrNoStream), songRetries, false},
		{"no_source", music.ErrNoSource, 0, false},
		{"plugin_restarts", music.ErrRestarting, 0, true},
		{"plugin_restarts_again", music.ErrRestarting, 3, false},
		{"timeout", context.DeadlineExceeded, 20, true},
		{"truncated", io.ErrUnexpectedEOF, 20, true},
		{"cdn", &streamHTTPError{code: 503}, 20, true},
		{"missing", &streamHTTPError{code: 404}, 0, false},
		{"expired_url", &streamHTTPError{code: 403}, 0, true},
		{"persistent_decode", errors.New("bad frame"), 3, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if delay, ok := retryWait(c.err, c.attempt); ok != c.want || (ok && delay > 8*time.Second) {
				t.Fatalf("retry=%v delay=%v, want retry=%v", ok, delay, c.want)
			}
		})
	}
}

func retryAudio(t *testing.T) *Stream {
	t.Helper()
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	transport := http.DefaultTransport
	http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "audio.test" {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
		}
		return transport.RoundTrip(r)
	})
	t.Cleanup(func() { http.DefaultTransport = transport })
	return &Stream{URL: "https://audio.test/song", Size: int64(len(b)), Type: "mp3", Level: "exhigh"}
}

// A brief failed request must reload the same song and play without another click.
func TestRetryNetworkRecoversWithoutInput(t *testing.T) {
	quietNavigation(t)
	st := retryAudio(t)
	calls := 0
	songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
		calls++
		if id != 2 {
			t.Errorf("retry asked for song %d", id)
		}
		if calls == 1 {
			return nil, context.DeadlineExceeded
		}
		return st, nil
	}
	p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}, {Source: "netease", ID: "2", Duration: 5000}, {Source: "netease", ID: "3"}})
	p.Next()
	finishNavigation(t, p, ch)
	if calls != 2 || !p.Ready() || p.Loading() || !p.Playing() || p.Current().ID != "2" {
		t.Fatalf("did not recover automatically: calls=%d ready=%v loading=%v playing=%v", calls, p.Ready(), p.Loading(), p.Playing())
	}
}

type retryBody struct {
	ctx    context.Context
	chunks chan []byte
}

func (b *retryBody) Read(dst []byte) (int, error) {
	select {
	case chunk := <-b.chunks:
		return copy(dst, chunk), nil
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	}
}

func (*retryBody) Close() error { return nil }

// Download activity extends its deadline; twenty seconds without bytes must unblock a reconnect.
func TestRetryStalledDownloadTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		quietNavigation(t)
		chunks := make(chan []byte, 2)
		chunks <- []byte("first")
		transport := http.DefaultTransport
		http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
			// Only its own download may read what belongs to its bubble.
			if r.URL.Host != "stall.test" {
				return transport.RoundTrip(r)
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: &retryBody{ctx: r.Context(), chunks: chunks}, Request: r}, nil
		})
		dl := startDownload("https://stall.test/song", nil, 0, nil, nil, nil)
		defer dl.Close()
		dl.waitFor(5)
		time.Sleep(15 * time.Second)
		chunks <- []byte("second")
		dl.waitFor(11)
		time.Sleep(19 * time.Second)
		synctest.Wait()
		dl.mu.Lock()
		done := dl.done
		dl.mu.Unlock()
		if done {
			t.Fatal("active download timed out")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		dl.mu.Lock()
		err, done := dl.err, dl.done
		dl.mu.Unlock()
		if !done || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("stalled download did not time out: done=%v error=%v", done, err)
		}
	})
}

// A failed CDN response must preserve its status so the same song can reconnect automatically.
func TestRetryDownloadServiceErrorRecovers(t *testing.T) {
	quietNavigation(t)
	st := retryAudio(t)
	transport := http.DefaultTransport
	requests := 0
	http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "audio.test" {
			requests++
			if requests == 1 {
				return &http.Response{StatusCode: 503, Status: "503 Service Unavailable", Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
			}
		}
		return transport.RoundTrip(r)
	})
	t.Cleanup(func() { http.DefaultTransport = transport })
	songURL = func(ctx context.Context, id int64, level string) (*Stream, error) { return st, nil }
	p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}, {Source: "netease", ID: "2", Duration: 5000}, {Source: "netease", ID: "3"}})
	p.Next()
	finishNavigation(t, p, ch)
	if requests != 2 || !p.Ready() || !p.Playing() || p.Current().ID != "2" {
		t.Fatalf("CDN failure did not reconnect: requests=%v ready=%v playing=%v id=%v", requests, p.Ready(), p.Playing(), p.Current().ID)
	}
}

// Same-length corrupt copies must never reach the cache or loop past two replacements.
func TestRetryCorruptMirrors(t *testing.T) {
	good, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	for _, recoverable := range []bool{true, false} {
		t.Run(fmt.Sprint(recoverable), func(t *testing.T) {
			quietNavigation(t)
			p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}})
			p.Cache = NewCache(t.TempDir(), 1<<30)
			hosts := []string{"bad.test", "second.test", "last.test"}
			calls := 0
			songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
				if calls >= len(hosts) {
					t.Error("too many attempts")
					return nil, music.ErrUnavailable
				}
				if !slices.Equal(music.StreamAvoid(ctx), hosts[:calls]) || p.Cache.Size() != 0 {
					t.Errorf("attempt %d: avoid=%v cache=%d", calls, music.StreamAvoid(ctx), p.Cache.Size())
				}
				addr := "https://" + hosts[calls] + "/song"
				calls++
				return &Stream{URL: addr, Level: "exhigh", Type: "mp3", Size: int64(len(good)), MD5: fmt.Sprintf("%x", md5.Sum(good))}, nil
			}
			old := http.DefaultTransport
			defer func() { http.DefaultTransport = old }()
			http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Range") != "" {
					t.Error("resumed corrupt copy")
				}
				b := make([]byte, len(good))
				if recoverable && r.URL.Hostname() == hosts[2] {
					b = good
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Request: r}, nil
			})
			p.Jump(0)
			finishNavigation(t, p, ch)
			if calls != 3 {
				t.Fatalf("attempts=%d, err=%s", calls, p.err)
			}
			if !recoverable {
				if p.err != "音频文件已损坏，请稍后再试" || p.Cache.Size() != 0 {
					t.Fatalf("err=%s cache=%d", p.err, p.Cache.Size())
				}
				return
			}
			if !p.Ready() {
				t.Fatal(p.err)
			}
			dl, _ := p.stream.source()
			dl.waitFor(1 << 40)
			p.stream.Close()
			path := filepath.Join(p.Cache.Dir(), "1-exhigh.mp3")
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, good) {
				t.Fatalf("cache mismatch: %v", err)
			}
			hit, st, ok := p.Cache.lookup("1", "exhigh")
			if !ok || st.MD5 == "" {
				t.Fatal("missing cached checksum")
			}
			hit.Close()
		})
	}
}

// A FLAC decoder can reach a zeroed frame before the full download is available.
func TestCorruptBeforeDownloadEnds(t *testing.T) {
	dl := &download{url: "https://m701.music.126.net/song", checksum: "fe37cccd207d9c8803af6e5b823b02ca"}
	s := &checkedStream{stream: &flacStream{dl: dl}, err: errors.New("frame.Subframe.parseHeader: non-zero padding")}
	if bad, ok := s.Err().(*corruptStream); !ok || bad.host != "m701.music.126.net" {
		t.Fatal(s.Err())
	}
	dl.done, dl.corrupt = true, "m801.music.126.net"
	if bad, ok := s.Err().(*corruptStream); !ok || bad.host != "m801.music.126.net" {
		t.Fatal("decoder masked checksum failure", s.Err())
	}
	dl.corrupt = ""
	if _, ok := s.Err().(*corruptStream); ok {
		t.Fatal("a copy that matched, the decoder's own error, avoided its host")
	}
}

// A copy that plays but does not match its checksum plays on, and is not
// kept: a checksum wrong itself must not cut songs off (review).
func TestMismatchedCopyPlaysOnUnkept(t *testing.T) {
	good, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	quietNavigation(t)
	p, ch := navigationPlayer(t, []music.Track{{Source: "netease", ID: "1"}})
	p.Cache = NewCache(t.TempDir(), 1<<30)
	calls := 0
	songURL = func(ctx context.Context, id int64, level string) (*Stream, error) {
		calls++
		return &Stream{URL: "https://m701.test/song", Level: "exhigh", Type: "mp3", Size: int64(len(good)), MD5: fmt.Sprintf("%x", md5.Sum([]byte("another file")))}, nil
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = navigationTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(good)), ContentLength: int64(len(good)), Request: r}, nil
	})
	p.Jump(0)
	finishNavigation(t, p, ch)
	if !p.Ready() || calls != 1 {
		t.Fatalf("ready %v after %d asks: %s", p.Ready(), calls, p.err)
	}
	dl, _ := p.stream.source()
	dl.waitFor(1 << 40)
	if bad := dl.errSnapshot(); bad != nil || p.err != "" {
		t.Fatalf("a copy that plays stopped: %v %s", bad, p.err)
	}
	p.stream.Close()
	if p.Cache.Size() != 0 {
		t.Fatalf("a mismatched copy was kept: %d bytes", p.Cache.Size())
	}
}

// A format the system cannot play stays that, checksum or not: skipped,
// not fetched again from other hosts (review).
func TestUnsupportedFormatIsNotCorrupt(t *testing.T) {
	dl := &download{url: "https://m701.music.126.net/song", checksum: "fe37cccd207d9c8803af6e5b823b02ca", done: true}
	var unsupported *UnsupportedError
	err := openFailure(dl, &UnsupportedError{Format: "m4a"})
	if !errors.As(err, &unsupported) {
		t.Fatalf("an unsupported format became %v", err)
	}
	for _, err := range []error{errors.New("no frames"), &UnsupportedError{Format: "FLAC", CutShort: true}} {
		if _, ok := openFailure(dl, err).(*corruptStream); !ok {
			t.Errorf("a checksummed copy that will not open (%v) did not count as bad", err)
		}
	}
}
