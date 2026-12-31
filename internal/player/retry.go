package player

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// retryLoad keeps the listener's selection loading until a temporary outage
// clears. A new selection or Pause invalidates even an already posted timer.
func (p *Player) retryLoad(skipped, direction int, err error) bool {
	if !p.playing {
		return false
	}
	wait, ok := retryWait(err, p.retries)
	var bad *corruptStream
	if errors.As(err, &bad) {
		if len(p.avoid) >= 2 {
			return false
		}
		p.avoid = append(p.avoid, bad.host)
		wait, ok = 0, true
	}
	if !ok {
		return false
	}
	gen := p.gen
	p.loading, p.err = true, ""
	p.retryTimer = time.AfterFunc(wait, func() {
		p.post(func() {
			if gen != p.gen || !p.playing {
				return
			}
			p.retryTimer = nil
			p.loadAttempt(p.at, skipped, true, p.pending, direction, p.retries+1)
		})
	})
	p.sync()
	return true
}

// songRetries is how many times a song the service answers for without an
// address is asked for again before it is skipped.
const songRetries = 3

// unplayable reports whether err means this song cannot be played, so the
// player goes on to the next, rather than an outage stopping it.
func unplayable(err error) bool {
	var format *UnsupportedError
	return errors.Is(err, music.ErrUnavailable) || errors.Is(err, music.ErrNoStream) || errors.As(err, &format)
}

// noSource reports whether err says that no source gives the song, rather
// than that its plugin starts again.
func noSource(err error) bool {
	return errors.Is(err, music.ErrNoSource) && !errors.Is(err, music.ErrRestarting)
}

func retryWait(err error, retries int) (time.Duration, bool) {
	var format *UnsupportedError
	if errors.Is(err, context.Canceled) || errors.Is(err, music.ErrUnavailable) || noSource(err) || errors.As(err, &format) {
		return 0, false
	}
	var network net.Error
	temporary := errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
	var source *sourceError
	if errors.As(err, &source) || errors.Is(err, music.ErrNoStream) {
		// A response code or a missing address alone cannot establish a
		// permanent failure: the next request can return a playable URL.
		temporary = true
		// But a song answered for again and again without an address is
		// one the account cannot play: give up and move on.
		if errors.Is(err, music.ErrNoStream) && retries >= songRetries {
			return 0, false
		}
	}
	var status *streamHTTPError
	if errors.As(err, &status) {
		temporary = status.code == 408 || status.code == 429 || status.code >= 500
		// A signed CDN URL can expire; reopening asks for a fresh one.
		if !temporary && status.code != 403 {
			return 0, false
		}
	}
	// Unknown decode failures get a few fresh copies, rather than keeping
	// a permanently broken audio file in a tight reconnect loop.
	if !temporary && retries >= 3 {
		return 0, false
	}
	return 500 * time.Millisecond * time.Duration(1<<min(retries, 4)), true
}
