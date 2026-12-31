package download

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A connection that brings nothing for idleLimit is given up. One that broke
// off is made again for what is missing, after retryWait and longer each time,
// up to maxTries in a row that brought nothing. Tests shorten the waits.
var (
	idleLimit = 30 * time.Second
	retryWait = time.Second
)

const (
	maxTries = 3
	// maxOver is how often a song is begun again from its first byte, where
	// the server does not go on from the middle or what came is damaged.
	maxOver = 2
)

var errStalled net.Error = stalled{}

// stalled is the network's error, as a connection that timed out is.
type stalled struct{}

func (stalled) Error() string   { return "网络没有响应" }
func (stalled) Timeout() bool   { return true }
func (stalled) Temporary() bool { return true }

// lasting is an error another try would only meet again.
type lasting struct{ error }

func (e lasting) Unwrap() error { return e.error }

// receiver brings the song of a stream into a file, over as many connections
// as it takes.
type receiver struct {
	st       *music.Stream
	to       *os.File
	progress Progress

	done, total int64
	etag        string
	joined      bool // over more than one connection
	over        int  // how often it began again
	told        time.Time
}

// receive writes the song of st to file to, and returns its length.
func receive(ctx context.Context, st *music.Stream, to *os.File, progress Progress) (int64, error) {
	r := &receiver{st: st, to: to, progress: progress, told: time.Now()}
	for tries := 0; ; {
		had := r.done
		err := r.connect(ctx)
		if err == nil && r.joined && st.MD5 != "" && !r.matches(st.MD5) {
			err = r.restart(errors.New("下载的文件已损坏"))
		}
		var last lasting
		switch {
		case err == nil:
			r.tell(true)
			return r.done, nil
		case ctx.Err() != nil:
			return 0, ctx.Err()
		case errors.As(err, &last):
			return 0, last.error
		case r.done > had:
			tries = 0
		}
		if tries++; tries > maxTries {
			return 0, err
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(retryWait << (tries - 1)):
		}
	}
}

// restart drops what came, for the song to begin again, err saying why.
func (r *receiver) restart(err error) error {
	r.done, r.total, r.etag, r.joined = 0, 0, "", false
	if r.over++; r.over > maxOver {
		return lasting{err}
	}
	if err := r.to.Truncate(0); err != nil {
		return lasting{err}
	}
	return err
}

// connect makes one connection, and writes what it brings until the song
// ends or the connection does.
func (r *receiver) connect(parent context.Context) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	idle := time.AfterFunc(idleLimit, func() { cancel(errStalled) })
	defer idle.Stop()
	failed := func(err error) error {
		if context.Cause(ctx) == errStalled {
			return errStalled
		}
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.st.URL, nil)
	if err != nil {
		return lasting{err}
	}
	for k, v := range r.st.Headers {
		req.Header.Set(k, v)
	}
	// The progress is of the file, not of a compressed stream of it.
	req.Header.Set("Accept-Encoding", "identity")
	if r.done > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", r.done))
		if r.etag != "" {
			req.Header.Set("If-Range", r.etag)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return failed(err)
	}
	defer resp.Body.Close()
	switch {
	case r.done > 0 && resp.StatusCode == http.StatusPartialContent:
		var from, to, total int64
		if _, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &total); err != nil || from != r.done || r.total > 0 && total != r.total {
			return r.restart(errors.New("下载不完整"))
		}
		r.total, r.joined = total, true
	case r.done > 0 && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return r.restart(errors.New("下载不完整"))
	case resp.StatusCode >= 500:
		return fmt.Errorf("下载请求失败（%d）", resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return lasting{fmt.Errorf("下载请求失败（%d）", resp.StatusCode)}
	default:
		if r.done > 0 { // all of it again
			if err := r.restart(errors.New("下载不完整")); errors.As(err, new(lasting)) {
				return err
			}
		}
		if r.total = resp.ContentLength; r.total <= 0 {
			r.total = r.st.Size
		}
		// A weak one does not say that the bytes are the same.
		if tag := resp.Header.Get("ETag"); !strings.HasPrefix(tag, "W/") {
			r.etag = tag
		}
	}
	buf := make([]byte, 64<<10)
	for {
		var n int
		var readErr error
		if r.done == 0 {
			// Enough to tell that it is no song Cloudy keeps, before all
			// of it is fetched. A tag may say too little yet.
			n, readErr = io.ReadAtLeast(resp.Body, buf, 512)
			if readErr == io.ErrUnexpectedEOF && (resp.ContentLength < 0 || int64(n) == resp.ContentLength) {
				readErr = io.EOF
			}
			if _, err := formatOf(bytes.NewReader(buf[:n])); err != nil && (readErr == nil || readErr == io.EOF) {
				return lasting{err}
			}
		} else {
			n, readErr = resp.Body.Read(buf)
		}
		if n > 0 {
			idle.Reset(idleLimit)
			if _, err := r.to.WriteAt(buf[:n], r.done); err != nil {
				return lasting{err}
			}
			r.done += int64(n)
			r.tell(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return failed(readErr)
		}
	}
	if resp.StatusCode == http.StatusOK && resp.ContentLength < 0 && (len(resp.TransferEncoding) > 0 || resp.ProtoMajor >= 2) {
		// The server says this is the end. The source's size can be that of
		// the file the server made this from as it went.
		r.total = r.done
	}
	if r.total > 0 && r.done != r.total {
		return lasting{errors.New("下载不完整")}
	}
	return nil
}

// tell passes on how far the song is, now and then, or as it is all there.
func (r *receiver) tell(all bool) {
	if r.progress != nil && (all || time.Since(r.told) >= 100*time.Millisecond) {
		r.progress(r.done, r.total)
		r.told = time.Now()
	}
}

// matches reports whether what came has the MD5 sum the source says.
func (r *receiver) matches(sum string) bool {
	h := md5.New()
	if _, err := io.Copy(h, io.NewSectionReader(r.to, 0, r.done)); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sum)
}
