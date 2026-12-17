package player

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	gomp3 "github.com/hajimehoshi/go-mp3"

	"netease-music-mygo/internal/netease"
)

const (
	maxDJAudioBytes   = 12 << 20
	minDJAudioMS      = 300
	maxDJAudioMS      = 180_000
	maxDJAudioRedirs  = 4
	djAudioReqTimeout = 18 * time.Second
)

// djHTTPTransport is swapped by tests to keep DJ audio downloads off the network.
var djHTTPTransport http.RoundTripper

func djHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   djAudioReqTimeout,
		Transport: djHTTPTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxDJAudioRedirs || !netease.ValidAudioURL(req.URL.String()) {
				return netease.ErrUnavailable
			}
			return nil
		},
	}
}

// openDJAudio downloads and validates an ephemeral 豆花 private DJ MP3 clip
// into memory (never touching the song cache) and opens it as an mp3Stream
// with exact decoded duration.
func openDJAudio(ctx context.Context, t netease.Track) (*netease.Stream, stream, error) {
	if t.DJVoice != netease.DouhuaTimbreKey || !netease.ValidAudioURL(t.AudioURL) {
		return nil, nil, netease.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.AudioURL, nil)
	if err != nil {
		return nil, nil, netease.ErrUnavailable
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	resp, err := djHTTPClient().Do(req)
	if err != nil {
		if errors.Is(err, netease.ErrUnavailable) {
			return nil, nil, netease.ErrUnavailable
		}
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
			// An expired signed voice link skips cleanly to the next track.
			return nil, nil, netease.ErrUnavailable
		default:
			return nil, nil, &streamHTTPError{code: resp.StatusCode, status: resp.Status}
		}
	}
	if resp.ContentLength > maxDJAudioBytes {
		return nil, nil, netease.ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDJAudioBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) == 0 || len(data) > maxDJAudioBytes {
		return nil, nil, netease.ErrUnavailable
	}

	durMS, err := inspectDJMP3(data, t.Duration)
	if err != nil {
		return nil, nil, err
	}
	s, err := openMP3Stream(downloaded(data), durMS)
	if err != nil {
		return nil, nil, err
	}
	info := &netease.Stream{
		Size:  int64(len(data)),
		Type:  "mp3",
		Level: "standard",
	}
	return info, s, nil
}

func inspectDJMP3(data []byte, declaredMS int64) (int64, error) {
	dec, err := gomp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return 0, netease.ErrUnavailable
	}
	rate := dec.SampleRate()
	if rate < 8000 || rate > 48000 {
		return 0, netease.ErrUnavailable
	}
	durMS := declaredMS
	if n := dec.Length(); n > 0 {
		durMS = (n / 4) * 1000 / int64(rate)
	}
	if durMS < minDJAudioMS || durMS > maxDJAudioMS {
		return 0, netease.ErrUnavailable
	}
	return durMS, nil
}

// RestorePlaying picks up a saved Session at its exact position, either
// resuming playback immediately or staying paused.
func (p *Player) RestorePlaying(s Session, play bool) bool {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return false
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return false
		}
		seen[i] = true
	}
	p.endRadio()
	p.queue = append([]netease.Track(nil), s.Queue...)
	p.order = append([]int(nil), s.Order...)
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.normalizeMode()
	p.loadSkipping(s.At, 0, play, time.Duration(s.Position)*time.Millisecond, 1)
	return true
}
