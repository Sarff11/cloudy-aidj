package player

import (
	"bufio"
	"cmp"
	"context"
	"crypto/md5"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"math/cmplx"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gomp3 "github.com/hajimehoshi/go-mp3"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/beat"
	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/music"
)

// A download fetches a song as it plays: readers wait for the bytes they
// need, so playback starts with the first ones. The song comes into a file
// of the cache, which keeps it once it has all come in, and is read from
// there: the system holds what of it was read lately, rather than the
// app's memory, as much again as the song. Uncached songs use temporary
// files; only a failure to create or write one falls back to bounded memory.
type download struct {
	checksum string
	// corrupt is the host whose copy did not match checksum once all of it
	// was in: not kept, and avoided should the decoder stumble on it.
	corrupt string
	// A shared decoder has its own cancellable view of the same bytes.
	// Cancelling it wakes only that reader, leaving playback's download alive.
	parent   *download
	ctx      context.Context
	dropView func()
	mu       sync.Mutex
	cond     sync.Cond
	file     *os.File // where the song is, or nil: then data
	data     []byte
	n        int64 // the bytes in so far
	size     int64 // expected, or 0 if unknown
	done     bool
	err      error
	cancel   context.CancelFunc
	// part is the file's path until the cache keeps it, which keep does
	// once the song has all come in: the path it is at then.
	part   string
	keep   func(part string, n int64) (string, bool)
	settle func(string)
	// users counts what reads or writes the song: the stream decoding it,
	// until it closes, and the goroutine fetching it. The last to go
	// closes the file, and removes it unless the cache kept it.
	// writing counts active file.WriteAt calls outside mu so hand/toMemory
	// never close or rename the file mid-write.
	users   int
	writing int
	closed  bool
	// base is what stops every connection of the download, and url
	// where the song is: a reader that wants bytes far past what is in
	// has a connection of its own fetch them from there (jump), into
	// the file where they belong: ahead, which has brought in the bytes
	// from a0 up to a1. The head, on its way, takes them as it meets
	// them. noJump is set once the server would send no part of the
	// song, and jumpFails counts the connections ahead that failed.
	base      context.Context
	url       string
	headers   map[string]string // the source asks the song to be fetched with
	ahead     *fetcher
	a0, a1    int64
	noJump    bool
	jumpFails int
	// head is the connection bringing in the head. durationMs is how long
	// the song plays, if known, and so how fast its bytes are wanted: a
	// connection that brings in less while the stream that plays keeps
	// running dry (starves) is asked again from where it got, at most
	// slowMax times (#79).
	head        *fetcher
	durationMs  int64
	starves     []starve
	slowCuts    int
	lastCut     time.Time
	slowGivenUp bool
	// pace is where the connection the stream last ran dry on had got, to
	// measure it by; cushion is how much of the song is wanted in before
	// the stream plays on, grown while its connection is slower than the
	// song. hurried counts the jumps that end a wait for one, and waiting
	// is since when the stream that plays waits for bytes, or zero.
	pace    pace
	cushion time.Duration
	hurried int
	waiting atomic.Int64 // in Unix nanoseconds
	// shown is what Progress said last.
	shown atomic.Uint64
}

// A pace is where a connection had got, and when.
type pace struct {
	f  *fetcher
	at time.Time
	n  int64
}

// A starve is when the stream that plays ran dry: and how far the
// connection it waited on had got by then.
type starve struct {
	at time.Time
	n  int64
}

// errSlowConnection cuts a connection slower than the song plays: the
// download asks for the rest again, on a connection of its own.
var errSlowConnection = errors.New("player: connection slower than the song")

// A connection is slow when the stream ran dry slowStarves times within
// slowWindow, and brought in less than the song plays at meanwhile. It is
// cut at most slowMax times a song, slowGap apart.
const (
	slowStarves = 3
	slowWindow  = 40 * time.Second
	slowGap     = 6 * time.Second
	slowMax     = 4
)

// startDownload fetches url, with headers, of size bytes if known, into
// part, a file that keep keeps once it has all come in: or into memory,
// without one.
func startDownload(url string, headers map[string]string, size int64, part *os.File,
	keep func(string, int64) (string, bool), settle func(string)) *download {
	return startDownloadMD5(url, headers, size, part, keep, settle, "")
}

type corruptStream struct{ host string }

func (*corruptStream) Error() string { return "音频文件已损坏，请稍后再试" }

// Hash in file order, including bytes delivered by a Range request.
func matchesMD5(file *os.File, data []byte, n int64, want string) bool {
	h := md5.New()
	if file != nil {
		if got, err := io.Copy(h, io.NewSectionReader(file, 0, n)); err != nil || got != n {
			return false
		}
	} else {
		h.Write(data)
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want)
}

func startDownloadMD5(url string, headers map[string]string, size int64, part *os.File,
	keep func(string, int64) (string, bool), settle func(string), sum string) *download {
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{checksum: sum, size: size, cancel: cancel, users: 2, base: ctx, url: url, headers: headers}
	d.cond.L = &d.mu
	switch {
	case part != nil:
		d.file, d.part, d.keep, d.settle = part, part.Name(), keep, settle
	case size > 0:
		d.data = make([]byte, 0, prealloc(size))
	}
	head := &fetcher{head: true}
	hctx, stop := context.WithCancelCause(ctx)
	head.cancel = stop
	d.head = head
	go d.fetch(hctx, head, 0)
	return d
}

// maxPrealloc is the most memory set aside for a song before its bytes
// come in: the size it is said to be is the API's word, which a song that
// turns out longer only outgrows.
const maxPrealloc = 32 << 20

// maxMemoryDownload bounds playback's fallback when no file can be written.
// Failing the download is preferable to retaining an unbounded long episode.
const maxMemoryDownload = 32 << 20

var errDownloadMemory = errors.New("player: audio buffer is full; no writable temporary file")

func prealloc(size int64) int64 { return min(size, maxPrealloc) }

// downloaded returns a download that has all of b in already.
func downloaded(b []byte) *download {
	d := &download{data: b, n: int64(len(b)), size: int64(len(b)), done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

// opened returns a download that has all of the file f in already, of
// size bytes, as a song from the cache.
func opened(f *os.File, size int64) *download {
	d := &download{file: f, n: size, size: size, done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

type streamHTTPError struct {
	code   int
	status string
}

func (e *streamHTTPError) Error() string { return e.status }

// A fetcher is a connection fetching a download: its head, from the
// start, which brings in all of the song; or the one ahead
// (download.ahead), from where a reader jumped to, past what the head
// had brought in.
type fetcher struct {
	cancel context.CancelCauseFunc
	head   bool // it brings in the head: only the head ends the download
	ended  bool // ahead, it reached the song's end
	// req cancels the request under way alone, which the head then asks
	// again from where it got (slow connections, #79). The download's lock
	// guards it.
	req context.CancelCauseFunc
}

// jumpGap is how far past what is in a reader must want bytes for a
// connection of its own to fetch them: nearer, the one that is coming
// gets there sooner than a new one would.
const jumpGap = 256 << 10

// jumpTries is how many connections ahead may fail before a download
// gives them up, and its readers wait for the head as they did.
const jumpTries = 3

// What put says of the bytes it took: more are wanted, the fetcher is
// to stop, or the song is whole.
const (
	putOn = iota
	putStop
	putWhole
)

// maxHeadResumes is how many consecutive Range resumes a head fetcher attempts
// after mid-stream socket drops before failing the download; maxTotalResumes
// bounds total resumes across a single song so a flapping server cannot loop.
const (
	maxHeadResumes  = 3
	maxTotalResumes = 6
)

// streamClient fetches songs.
var streamClient = &http.Client{CheckRedirect: music.CheckRedirect}

// isTLSError reports whether err is a TLS handshake or certificate failure
// where retrying an HTTP-only CDN node over plain HTTP can recover playback.
func isTLSError(err error) bool {
	var hostErr x509.HostnameError
	var unknownAuth x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var recErr tls.RecordHeaderError
	return errors.As(err, &hostErr) || errors.As(err, &unknownAuth) ||
		errors.As(err, &certInvalid) || errors.As(err, &recErr)
}

// fetch fetches the song from byte from on, for f.
func (d *download) fetch(ctx context.Context, f *fetcher, from int64) {
	defer d.release()
	defer f.cancel(nil)
	// A stalled connection gets reopened by the player. Resetting on bytes
	// leaves long songs unlimited, while a dead socket cannot wait forever.
	idle := time.AfterFunc(20*time.Second, func() { f.cancel(context.DeadlineExceeded) })
	defer idle.Stop()
	// finish ends the download, if f is its head. One ahead that failed
	// only goes, with what it brought in: its readers wait for the head.
	finish := func(err error) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if f.head {
			d.done, d.err = true, err
		} else if d.ahead == f {
			d.ahead, d.a0, d.a1 = nil, 0, 0
			d.jumpFails++
		}
		d.cond.Broadcast()
	}
	// whole ends the download with all of the song in: the cache's, if
	// it is as long as promised, and not unsure, ended elsewhere than the
	// source said.
	unsure := false
	whole := func() {
		d.mu.Lock()
		d.waitWriters()
		file, data, n, addr := d.file, d.data, d.n, d.url
		keepable := d.keep != nil && d.part != "" && (d.size <= 0 || n == d.size)
		d.mu.Unlock()
		// A copy that does not match is not kept, but plays on: only a
		// frame the decoder cannot read stops it (checkedStream.Err). A
		// checksum that is wrong itself, for one quality or another, must
		// not cut off every song as its download ends.
		if d.checksum != "" && !matchesMD5(file, data, n, d.checksum) {
			host := ""
			if u, err := url.Parse(addr); err == nil {
				host = u.Hostname()
			}
			d.mu.Lock()
			d.corrupt = host
			d.mu.Unlock()
			keepable = false
		}
		if keepable && !unsure {
			d.hand()
		}
		finish(nil)
	}
	canResumeHead := func(at int64, resumes, total int) bool {
		d.mu.Lock()
		ok := f.head && at > 0 && ctx.Err() == nil && resumes < maxHeadResumes && total < maxTotalResumes
		d.mu.Unlock()
		return ok
	}
	resumeWait := func(attempt int) bool {
		if attempt == 0 {
			return true
		}
		timer := time.NewTimer(time.Duration(attempt) * 150 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return true
		case <-ctx.Done():
			return false
		}
	}

	buf := make([]byte, 64<<10)
	at := from
	resumes, totalResumes := 0, 0
	endedAt := int64(-1) // where a body of unsaid length ended, short of what the source said
	httpFallback := false
	// Each request has a context of its own, which starved cuts when the
	// connection is slower than the song (#79): the head then asks again
	// from where it got, as for a dropped socket, without counting it as
	// one; one ahead goes, and the reader that waits on it jumps anew.
	var endReq context.CancelCauseFunc
	defer func() { endReq(nil) }()
	isHead := func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return f.head
	}
	for {
		if endReq != nil {
			endReq(nil)
		}
		reqCtx, cancelReq := context.WithCancelCause(ctx)
		endReq = cancelReq
		slowCut := func() bool { return ctx.Err() == nil && context.Cause(reqCtx) == errSlowConnection }
		d.mu.Lock()
		reqURL := d.url
		f.req = cancelReq
		d.mu.Unlock()
		req, err := http.NewRequestWithContext(reqCtx, "GET", reqURL, nil)
		if err != nil {
			finish(err)
			return
		}
		for k, v := range d.headers {
			req.Header.Set(k, v)
		}
		want := http.StatusOK
		if at > 0 {
			req.Header.Set("Range", "bytes="+strconv.FormatInt(at, 10)+"-")
			want = http.StatusPartialContent
		}
		res, err := streamClient.Do(req)
		if err != nil {
			// Not with what may say who the listener is.
			if !httpFallback && at == 0 && strings.HasPrefix(reqURL, "https://") && ctx.Err() == nil && isTLSError(err) && !music.Private(d.headers) {
				httpFallback = true
				d.mu.Lock()
				d.url = strings.Replace(d.url, "https://", "http://", 1)
				d.mu.Unlock()
				idle.Reset(20 * time.Second)
				continue
			}
			if slowCut() {
				if isHead() {
					idle.Reset(20 * time.Second)
					continue
				}
				finish(errSlowConnection)
				return
			}
			if canResumeHead(at, resumes, totalResumes) && resumeWait(resumes) {
				resumes++
				totalResumes++
				idle.Reset(20 * time.Second)
				continue
			}
			finish(cmp.Or(context.Cause(ctx), err))
			return
		}
		skip := int64(0) // what of this body is in already
		if res.StatusCode != want {
			again := false
			if at > 0 && res.StatusCode == http.StatusOK {
				// The server sends the song only whole: no part of it is
				// asked for by a connection ahead again. The head passes
				// over what is in, if it is the same song still.
				d.mu.Lock()
				d.noJump = true
				again = f.head && (res.ContentLength <= 0 || d.size <= 0 || res.ContentLength == d.size)
				d.mu.Unlock()
			}
			if !again {
				res.Body.Close()
				finish(&streamHTTPError{code: res.StatusCode, status: res.Status})
				return
			}
			skip = at
		}
		if at == 0 && res.ContentLength > 0 {
			// Trust the actual HTTP response length over API metadata, which
			// can differ slightly and otherwise cause false unexpected-EOF
			// loops or cache truncated files when API size is 0.
			d.mu.Lock()
			d.size = res.ContentLength
			d.mu.Unlock()
		}
		respStart, respLen := at-skip, res.ContentLength
		// Whether the end of the body is the song's, though the source said
		// it is longer: the server says so, or it ended there before.
		songEnds := func() bool {
			sure := res.StatusCode == http.StatusOK && respLen < 0 && skip == 0 &&
				(len(res.TransferEncoding) > 0 || res.ProtoMajor >= 2 || at == endedAt)
			endedAt = at
			return sure
		}
		retryHead := false
		for {
			n, err := res.Body.Read(buf)
			if n > 0 {
				idle.Reset(20 * time.Second)
			}
			in := min(skip, int64(n))
			skip -= in
			if b := buf[in:n]; len(b) > 0 {
				resumes = 0
				state, werr := d.put(f, b, at)
				at += int64(len(b))
				switch {
				case werr != nil:
					res.Body.Close()
					finish(werr)
					return
				case state == putStop:
					res.Body.Close()
					return
				case state == putWhole:
					res.Body.Close()
					whole()
					return
				}
			}
			if err == io.EOF {
				res.Body.Close()
				d.mu.Lock()
				if !f.head {
					truncated := (respLen > 0 && at-respStart < respLen) || (d.size > 0 && at < d.size)
					if truncated {
						d.mu.Unlock()
						finish(io.ErrUnexpectedEOF)
						return
					}
					// Ahead, at the song's end: the head, when it meets
					// what this brought in, has it all.
					if d.ahead == f {
						f.ended = true
					}
					d.cond.Broadcast()
					d.mu.Unlock()
					return
				}
				short := skip > 0 || (respLen > 0 && at-respStart < respLen) || (d.size > 0 && d.n < d.size)
				if short && songEnds() {
					d.size, short, unsure = at, false, true
				}
				d.mu.Unlock()
				if short {
					if canResumeHead(at, resumes, totalResumes) && resumeWait(resumes) {
						resumes++
						totalResumes++
						idle.Reset(20 * time.Second)
						retryHead = true
						break
					}
					finish(io.ErrUnexpectedEOF)
					return
				}
				whole()
				return
			}
			if err != nil {
				res.Body.Close()
				if slowCut() {
					if isHead() {
						idle.Reset(20 * time.Second)
						retryHead = true
						break
					}
					finish(errSlowConnection)
					return
				}
				if canResumeHead(at, resumes, totalResumes) && resumeWait(resumes) {
					resumes++
					totalResumes++
					idle.Reset(20 * time.Second)
					retryHead = true
					break
				}
				finish(cmp.Or(context.Cause(ctx), err))
				return
			}
		}
		if !retryHead {
			return
		}
	}
}

// put adds b, the song's bytes from at on, which f fetched: to what is
// in, for the head, or to what is ahead. The head that meets what was
// fetched ahead takes it: and stops, leaving the connection ahead, if
// it still fetches, to bring in the rest as the head.
func (d *download) put(f *fetcher, b []byte, at int64) (int, error) {
	d.mu.Lock()
	file, head := d.file, f.head
	if file != nil {
		d.writing++
	}
	d.mu.Unlock()
	if file != nil {
		_, werr := file.WriteAt(b, at)
		d.mu.Lock()
		d.writing--
		if d.writing == 0 {
			d.cond.Broadcast()
		}
		d.mu.Unlock()
		if werr != nil {
			if !head {
				return putStop, werr
			}
			if err := d.toMemory(); err != nil {
				return putStop, err
			}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !f.head {
		if d.ahead != f {
			// Another jump took its place.
			return putStop, nil
		}
		d.a1 = max(d.a1, at+int64(len(b)))
		d.cond.Broadcast()
		return putOn, nil
	}
	end := at + int64(len(b))
	if d.file == nil {
		if end > maxMemoryDownload {
			return putStop, errDownloadMemory
		}
		if end > d.n {
			skip := d.n - at
			if skip < 0 {
				return putStop, io.ErrUnexpectedEOF
			}
			add := b[skip:]
			if need := len(d.data) + len(add); need > cap(d.data) {
				next := make([]byte, len(d.data), min(maxMemoryDownload, max(need, 2*cap(d.data))))
				copy(next, d.data)
				d.data = next
			}
			d.data = append(d.data, add...)
			d.n = end
		}
	} else {
		d.n = max(d.n, end)
	}
	state := putOn
	if a := d.ahead; a != nil && d.n >= d.a0 {
		d.n = max(d.n, d.a1)
		d.ahead, d.a0, d.a1 = nil, 0, 0
		if a.ended {
			state = putWhole
		} else {
			a.head, f.head = true, false
			d.head = a
			state = putStop
		}
	}
	d.cond.Broadcast()
	return state, nil
}

// avail returns how many bytes are in from off on, without a gap. Its
// caller holds the lock.
func (d *download) avail(off int64) int64 {
	switch {
	case off < 0:
		return 0
	case off < d.n:
		return d.n - off
	case d.ahead != nil && off >= d.a0 && off < d.a1:
		return d.a1 - off
	}
	return 0
}

// pastEnd reports whether off is at or past the song's end, as the
// connection ahead found it: a reader there has all it will get, without
// waiting for the head to bring in what lies before (#123). Its caller
// holds the lock.
func (d *download) pastEnd(off int64) bool {
	return d.ahead != nil && d.ahead.ended && off >= d.a1
}

// jump has a connection of its own fetch the song from off on, if that
// is far past what is in and no connection ahead is about to get there:
// the listener jumped ahead in a song still coming in, and hears it from
// there without waiting for all that lies before. Its caller holds the
// lock.
func (d *download) jump(off int64) {
	if d.file == nil || d.size <= 0 || d.base == nil || d.done || d.noJump || d.jumpFails >= jumpTries || d.users <= 0 {
		return
	}
	if off < d.n+jumpGap || off >= d.size {
		return
	}
	if d.ahead != nil {
		if off >= d.a0 && off <= d.a1+jumpGap {
			return
		}
		d.ahead.cancel(context.Canceled)
	}
	f := &fetcher{}
	ctx, stop := context.WithCancelCause(d.base)
	f.cancel = stop
	d.ahead, d.a0, d.a1 = f, off, off
	d.users++
	go d.fetch(ctx, f, off)
}

// waitAt waits until the n bytes from off on are in, or the download
// ended, and reports whether they are. The stream that plays, waiting
// far past what is in, has them fetched from there (jump).
func (d *download) waitAt(off, n int64) bool {
	view := d
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.avail(off) < n && !d.done && !d.pastEnd(off+d.avail(off)) && view.errContext() == nil {
		if view.parent == nil {
			d.jump(off)
		}
		d.cond.Wait()
	}
	return view.errContext() == nil && d.avail(off) >= n
}

// waitWriters waits until no fetcher is mid-WriteAt on d.file. Its caller
// holds d.mu.
func (d *download) waitWriters() {
	for d.writing > 0 {
		d.cond.Wait()
	}
}

// totalSize returns d.size under lock, or 0 if unknown.
func (d *download) totalSize() int64 {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.size
}

// errSnapshot returns d.err under lock.
func (d *download) errSnapshot() error {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// toMemory moves the song into memory from a file that takes no more, as
// on a full disk: it plays on, but is not kept.
func (d *download) toMemory() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	// What was fetched ahead was in the file only: stop it before closing.
	if d.ahead != nil {
		d.ahead.cancel(context.Canceled)
		d.ahead, d.a0, d.a1 = nil, 0, 0
	}
	d.waitWriters()
	if d.file == nil {
		return nil
	}
	if d.n > maxMemoryDownload {
		return errDownloadMemory
	}
	d.data = make([]byte, d.n, max(prealloc(d.size), d.n))
	got, _ := d.file.ReadAt(d.data, 0)
	d.data = d.data[:got]
	d.n = int64(got)
	d.file.Close()
	os.Remove(d.part)
	d.file, d.part = nil, ""
	return nil
}

// hand gives the song, all in, to the cache, and reads it from where it
// is kept. Windows moves no file that is open: it closes the file first,
// and opens it again where it went, while no one reads it.
func (d *download) hand() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.waitWriters()
	if d.file == nil {
		return
	}
	d.file.Close()
	path, ok := d.keep(d.part, d.n)
	f, err := os.Open(path)
	if ok && d.settle != nil {
		d.settle(path)
	}
	if err != nil {
		d.file, d.n, d.done, d.err = nil, 0, true, err
		return
	}
	d.file = f
	if ok {
		d.part = ""
	}
}

// Close stops the download and wakes its readers: the stream lets the
// song go.
func (d *download) Close() {
	if d.dropView != nil {
		d.dropView()
		return
	}
	d.cancel()
	d.mu.Lock()
	if !d.done {
		d.done, d.err = true, context.Canceled
	}
	d.cond.Broadcast()
	closed := d.closed
	d.closed = true
	d.mu.Unlock()
	if !closed {
		d.release()
	}
}

// share counts one more user of the song, as a second stream decoding
// it, unless it is gone already.
func (d *download) share() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users <= 0 {
		return false
	}
	d.users++
	return true
}

// release lets the song go for one of its users. With none left, nothing
// reads it any more: its file closes, and goes unless the cache kept it.
func (d *download) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users--; d.users > 0 {
		return
	}
	if d.file != nil {
		d.file.Close()
	}
	if d.part != "" {
		os.Remove(d.part)
	}
	d.file, d.data, d.n, d.part = nil, nil, 0, ""
	d.ahead, d.a0, d.a1 = nil, 0, 0
}

// Progress returns the share of the song downloaded so far.
func (d *download) Progress() float64 {
	// The window asks each frame: it does not wait for the disk, which the
	// lock is held for as the song is read, or given to the cache.
	if !d.mu.TryLock() {
		return math.Float64frombits(d.shown.Load())
	}
	defer d.mu.Unlock()
	share := 0.0
	if d.done && d.err == nil {
		share = 1
	} else if d.size > 0 {
		share = float64(d.n) / float64(d.size)
	}
	d.shown.Store(math.Float64bits(share))
	return share
}

// waitFor waits until n bytes are in, or the download ended, and returns
// how many there are.
func (d *download) waitFor(n int64) int64 {
	view := d
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.n < n && !d.done && view.errContext() == nil {
		d.cond.Wait()
	}
	if view.errContext() != nil {
		return 0
	}
	return d.n
}

func (d *download) root() *download {
	if d.parent != nil {
		return d.parent
	}
	return d
}

func (d *download) errContext() error {
	if d.ctx != nil {
		return d.ctx.Err()
	}
	return nil
}

// readAt reads into b what is in from off, as much as fits. Its caller
// holds the lock.
func (d *download) readAt(b []byte, off int64) (int, error) {
	n := min(int64(len(b)), d.avail(off))
	if n <= 0 {
		return 0, nil
	}
	if d.file == nil {
		return copy(b, d.data[off:off+n]), nil
	}
	return d.file.ReadAt(b[:n], off)
}

// peek returns up to n bytes from off, as far as they are in.
func (d *download) peek(off int64, n int) []byte {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	b := make([]byte, n)
	got, _ := d.readAt(b, off)
	return b[:got]
}

// A window reads a download a piece at a time, for scanning it byte by
// byte without reading the file for each.
type window struct {
	dl  *download
	off int64
	b   []byte
}

// at returns up to n bytes from off, as far as they are in.
func (w *window) at(off int64, n int) []byte {
	if off < w.off || off+int64(n) > w.off+int64(len(w.b)) {
		w.off, w.b = off, w.dl.peek(off, max(n, 32<<10))
	}
	return w.b[off-w.off : min(int64(len(w.b)), off-w.off+int64(n))]
}

// rebufferBytes is the small cushion a starved playback reader accumulates
// after running dry so slow or bursty streams resume cleanly instead of
// stuttering frame by frame, capped by rebufferMaxWait.
const (
	rebufferBytes   = 64 << 10
	rebufferMaxWait = 500 * time.Millisecond
)

// A song coming in slower than it plays cannot play through: rather than
// stuttering on a fraction of a second at a time, it waits for more of
// itself each time it runs dry, from cushionMin up to cushionMax of its
// playing time, and for at most cushionMaxWait. Short of that, how fast its
// connection is takes paceSpan to tell.
const (
	cushionMin     = 2 * time.Second
	cushionMax     = 12 * time.Second
	cushionMaxWait = 15 * time.Second
	paceSpan       = time.Second
)

// A downloadReader reads a download from an offset, waiting for its bytes.
// It is no io.Seeker, so go-mp3 does not read the whole file up front to
// find where each frame starts.
type downloadReader struct {
	d        *download
	pos      int64
	rebuffer bool
	// read is set once the reader had bytes: running dry after that, not
	// at its start, is a stream starving.
	read bool
}

func (r *downloadReader) Read(p []byte) (int, error) {
	d := r.d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	starved := false
	playing := r.rebuffer && r.d.parent == nil
	hurried := d.hurried
	for d.avail(r.pos) <= 0 && !d.done && !d.pastEnd(r.pos) && r.d.errContext() == nil {
		if !starved && playing {
			d.waiting.Store(time.Now().UnixNano())
			defer d.waiting.Store(0)
			if r.read {
				d.starved(r.pos)
			}
		}
		starved = true
		if r.d.parent == nil {
			d.jump(r.pos)
		}
		d.cond.Wait()
	}
	if starved && playing && !d.done && !d.pastEnd(r.pos+d.avail(r.pos)) && r.d.errContext() == nil {
		want, longest := int64(rebufferBytes), rebufferMaxWait
		if d.cushion > 0 {
			want = max(want, int64(d.need()*d.cushion.Seconds()))
			longest = cushionMaxWait
			if d.file == nil {
				want = min(want, max(rebufferBytes, maxMemoryDownload-r.pos))
			}
		}
		if d.size > r.pos {
			want = min(want, d.size-r.pos)
		}
		if d.avail(r.pos) < want {
			timedOut, doneWait := false, false
			timer := time.AfterFunc(longest, func() {
				d.mu.Lock()
				if !doneWait {
					timedOut = true
					d.cond.Broadcast()
				}
				d.mu.Unlock()
			})
			for d.avail(r.pos) < want && !d.done && !d.pastEnd(r.pos+d.avail(r.pos)) && r.d.errContext() == nil && !timedOut && hurried == d.hurried {
				d.cond.Wait()
			}
			doneWait = true
			timer.Stop()
		}
	}
	if err := r.d.errContext(); err != nil {
		return 0, err
	}
	if d.avail(r.pos) <= 0 {
		if d.err != nil {
			return 0, d.err
		}
		return 0, io.EOF
	}
	n, err := d.readAt(p, r.pos)
	if n == 0 {
		return 0, cmp.Or(err, io.ErrUnexpectedEOF)
	}
	r.pos += int64(n)
	r.read = true
	return n, nil
}

// need is how many bytes a second the song plays at, or 0 if unknown. Its
// caller holds the lock.
func (d *download) need() float64 {
	if d.size <= 0 || d.durationMs <= 0 {
		return 0
	}
	return float64(d.size) * 1000 / float64(d.durationMs)
}

// grow has the stream, run dry on f, which got to n, wait for more of the
// song when f brings it in slower than it plays, and for no more than usual
// when it keeps up: decoding is ahead of what is heard, so a stream that
// runs dry then is not heard to. Its caller holds the lock.
func (d *download) grow(f *fetcher, n int64, now time.Time) {
	need := d.need()
	if need <= 0 || f == nil {
		return
	}
	if d.pace.f != f || n < d.pace.n {
		d.pace = pace{f, now, n}
		return
	}
	took := now.Sub(d.pace.at)
	if took < paceSpan {
		return
	}
	rate := float64(n-d.pace.n) / took.Seconds()
	d.pace = pace{f, now, n}
	if rate >= need {
		d.cushion = 0
		return
	}
	d.cushion = min(max(2*d.cushion, cushionMin), cushionMax)
}

// hurry ends a wait for more of the song than the next bytes: the listener
// jumped elsewhere in it.
func (d *download) hurry() {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hurried++
	d.cond.Broadcast()
}

// dry reports whether the stream that plays has waited for bytes for at
// least t. The window asks: as Progress, it takes no lock.
func (d *download) dry(t time.Duration) bool {
	since := d.root().waiting.Load()
	return since != 0 && time.Now().UnixNano()-since >= int64(t)
}

// starved notes that the stream that plays ran dry at pos, and cuts the
// connection it waits on when it is slower than the song (#79): bytes
// trickling in never let the idle timer go off, and the song stuttered on
// until the listener dragged it on, onto a connection of its own. Its
// caller holds the lock.
func (d *download) starved(pos int64) {
	if d.done || d.users <= 0 {
		return
	}
	f, n := d.head, d.n
	if a := d.ahead; a != nil && pos >= d.a0 && pos <= d.a1 {
		f, n = a, d.a1
	}
	now := time.Now()
	d.grow(f, n, now)
	keep := d.starves[:0]
	for _, s := range d.starves {
		if now.Sub(s.at) < slowWindow {
			keep = append(keep, s)
		}
	}
	d.starves = append(keep, starve{at: now, n: n})
	if len(d.starves) < slowStarves || f == nil || f.req == nil {
		return
	}
	first := d.starves[0]
	took := now.Sub(first.at).Seconds()
	rate := 0.0
	if took > 0 {
		rate = float64(n-first.n) / took
	}
	// A stream that ran ahead of a connection as fast as the song only
	// waits for it: no new connection would come sooner.
	need := d.need()
	if need > 0 && rate >= need {
		return
	}
	if d.slowCuts >= slowMax || (f == d.head && n > 0 && d.noJump) {
		if !d.slowGivenUp {
			d.slowGivenUp = true
			diag.Note("STREAM slow: %.0f KB/s for a song of %.0f KB/s at %d/%d bytes, host=%s; not reconnecting again", rate/1024, need/1024, pos, d.size, urlHost(d.url))
		}
		return
	}
	if now.Sub(d.lastCut) < slowGap {
		return
	}
	d.slowCuts++
	d.lastCut = now
	d.starves = d.starves[:0]
	which := "head"
	if f != d.head {
		which = "ahead"
	}
	diag.Note("STREAM slow: %.0f KB/s for a song of %.0f KB/s, %d starves in %.1fs at %d/%d bytes, host=%s; reconnecting %s (%d/%d)",
		rate/1024, need/1024, slowStarves, took, pos, d.size, urlHost(d.url), which, d.slowCuts, slowMax)
	f.req(errSlowConnection)
}

// urlHost is the host of u, for the log: no path, which may hold a token.
func urlHost(u string) string {
	if i := strings.Index(u, "//"); i >= 0 {
		u = u[i+2:]
	}
	if i := strings.IndexAny(u, "/?"); i >= 0 {
		u = u[:i]
	}
	return u
}

// A stream decodes a download for package audio, and measures the
// spectrum of what it decodes, for the visualizers: an MP3's or a FLAC's.
type stream interface {
	audio.Decoder
	Close() error
	// source returns the download decoded, and its spectrum.
	source() (*download, *spectrum)
}

// checkedStream preserves decode errors which audio.OnEnd otherwise reports
// in the same way as the natural end of a song.
type checkedStream struct {
	stream
	mu  sync.Mutex
	err error
}

func (s *checkedStream) Read(dst []float32) (int, error) {
	n, err := s.stream.Read(dst)
	if err != nil && err != io.EOF {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
	return n, err
}

func (s *checkedStream) SetPosition(frame int64) error {
	err := s.stream.SetPosition(frame)
	if err != nil && err != io.EOF {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
	return err
}

// whole reports whether all of the song's bytes came in, without error.
func (s *checkedStream) whole() bool {
	dl, _ := s.source()
	return dl != nil && dl.whole()
}

// whole reports whether all of the song's bytes came in, without error.
func (d *download) whole() bool {
	d = d.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done && d.err == nil && (d.size <= 0 || d.n >= d.size)
}

// endFetched reports whether a connection ahead brought in the song up to
// its end, so that a stream which reached it there played to the end,
// though the head is still on its way (#123).
func (s *checkedStream) endFetched() bool {
	dl, _ := s.source()
	if dl == nil {
		return false
	}
	d := dl.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ahead != nil && d.ahead.ended
}

// hasBytes reports whether the underlying download received any audio bytes.
func (s *checkedStream) hasBytes() bool {
	dl, _ := s.source()
	if dl == nil {
		return false
	}
	d := dl.root()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.n > 0
}

func (s *checkedStream) Err() error {
	s.mu.Lock()
	err := s.err
	s.mu.Unlock()
	dl, _ := s.source()
	if dl == nil {
		return err
	}
	if err == nil {
		dl.mu.Lock()
		defer dl.mu.Unlock()
		return dl.err
	}
	// The decoder stumbled on a copy that did not match its checksum: the
	// load is tried again from another host. A slow download can reach
	// the damaged FLAC frame before the hash is known.
	r := dl.root()
	r.mu.Lock()
	host, sum, done, addr := r.corrupt, r.checksum, r.done, r.url
	r.mu.Unlock()
	if sum != "" && host == "" && !done && strings.Contains(err.Error(), "non-zero padding") {
		if u, e := url.Parse(addr); e == nil {
			host = u.Hostname()
		}
	}
	if sum != "" && host != "" {
		return &corruptStream{host: host}
	}
	return err
}

// openStream opens the song dl fetches, MP3, FLAC, Vorbis or another, as its
// first bytes say. An MP3 says nothing of its length: durationMs is it.
func openStream(dl *download, durationMs int64) (stream, error) {
	// How fast the song plays, in bytes, for the slow-connection watch.
	if root := dl.root(); durationMs > 0 && dl.parent == nil {
		root.mu.Lock()
		root.durationMs = durationMs
		root.mu.Unlock()
	}
	off := id3Size(dl)
	if dl.waitAt(off, 4) && string(dl.peek(off, 4)) == "fLaC" {
		return openFLACStream(dl)
	}
	dl.waitFor(off + 12)
	if format := otherFormat(dl.peek(off, 12)); format == "WAV" {
		if s, err := openWAVStream(dl); err == nil {
			return s, nil
		}
		return nil, &UnsupportedError{Format: format}
	} else if format == "AIFF" {
		if s, err := openAIFFStream(dl); err == nil {
			return s, nil
		}
		return nil, &UnsupportedError{Format: format}
	} else if format == "DSD" {
		if s, err := openDSDStream(dl); err == nil {
			return s, nil
		}
		return nil, &UnsupportedError{Format: format}
	} else if format == "OGG" {
		return openOggStream(dl, off, durationMs)
	} else if format != "" {
		if s, err := openOther(dl, durationMs, format); err == nil {
			return s, nil
		}
		return nil, &UnsupportedError{Format: format}
	}
	return openMP3Stream(dl, durationMs)
}

// UnsupportedError is audio in a format the player cannot decode. The MP3
// decoder, given it, read the whole file looking for a frame and failed,
// and the song was fetched again and again: it stayed "loading" (AAC from
// a viewer's cloud drive, 1.3.2). Such a song is skipped.
type UnsupportedError struct {
	Format string
	// CutShort says the player knows the format, but the file ends before
	// its sound.
	CutShort bool
}

func (e *UnsupportedError) Error() string {
	if e.CutShort {
		return "这个 " + e.Format + " 文件不完整，无法播放"
	}
	return "暂不支持播放 " + e.Format + " 格式的音频"
}

// otherFormat names the format of audio starting with head when it is
// neither MP3 nor FLAC, or is "".
func otherFormat(head []byte) string {
	switch {
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		return "AAC (M4A)"
	case len(head) >= 2 && head[0] == 0xff && head[1]&0xf6 == 0xf0:
		// ADTS: the sync word with its layer bits zero, which MP3's never are.
		return "AAC"
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return "OGG"
	case len(head) >= 4 && (string(head[:4]) == "RIFF" || string(head[:4]) == "RF64" || string(head[:4]) == "BW64"):
		return "WAV"
	case len(head) >= 4 && (string(head[:4]) == "wvpk" || string(head[:4]) == "MAC "):
		return "无损压缩（APE/WV）"
	case len(head) >= 4 && string(head[:4]) == "DSD ":
		return "DSD"
	case len(head) >= 12 && string(head[:4]) == "FORM" && (string(head[8:12]) == "AIFF" || string(head[8:12]) == "AIFC"):
		return "AIFF"
	case len(head) >= 4 && string(head[:4]) == "FRM8":
		return "DSD"
	case len(head) >= 4 && head[0] == 0x30 && head[1] == 0x26 && head[2] == 0xb2 && head[3] == 0x75:
		return "WMA"
	}
	return ""
}

// openShared opens a second stream of what dl fetches, for decoding apart
// from what plays: it measures no spectrum, and closing it lets the song
// go for it alone, leaving the download to the stream that plays.
func openShared(dl *download, durationMs int64) (stream, error) {
	return openSharedContext(context.Background(), dl, durationMs)
}

func openSharedContext(ctx context.Context, dl *download, durationMs int64) (stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !dl.share() {
		return nil, errors.New("player: the song is gone")
	}
	view := &download{parent: dl, ctx: ctx, size: dl.totalSize()}
	stop := context.AfterFunc(ctx, func() {
		dl.mu.Lock()
		dl.cond.Broadcast()
		dl.mu.Unlock()
	})
	view.dropView = sync.OnceFunc(func() { stop(); dl.release() })
	s, err := openStream(view, durationMs)
	if err != nil {
		view.Close()
		return nil, err
	}
	return s, nil
}

// spectrum belongs to the stream playing, not another decoder of its bytes.
func (d *download) spectrum(rate int, frames int64) *spectrum {
	if d.parent != nil {
		return nil
	}
	return newSpectrum(rate, frames)
}

// mp3Stream decodes a download for package audio, seeking to the frame its
// sound is in, as far as the bytes before it are in: their frame headers
// say where each frame starts, and a seek there lands on the sample that
// decoding from the start would (#584). Past them, it seeks by bytes: at a
// constant bit rate time and bytes are in proportion, and a variable bit
// rate file carries a table of contents (Xing or VBRI) that maps one to the
// other, to within a frame or two. It also measures the spectrum of what
// it decodes, for the visualizers.
type mp3Stream struct {
	dl      *download
	dec     *gomp3.Decoder
	rate    int
	frames  int64       // the song's length in frames, from its duration
	start   int64       // the first audio frame's byte, after the ID3 tag
	toc     []seekPoint // a VBR file's table of contents, or nil
	index   []int64     // the bytes MP3 frames start at, from start on, as far as read
	scan    int64       // where the frame after them starts, or -1 past the last
	spf     int64       // the frames of sound in each
	pos     int64       // the frame decoded next
	skip    int         // bytes of decoded audio to drop after a seek
	mute    int64       // frames of silence before what is decoded next: damaged sound
	buf     []byte
	spec    *spectrum
	drop    func() // lets the download go, as the stream closes
	closeMu sync.Once
}

func openMP3Stream(dl *download, durationMs int64) (*mp3Stream, error) {
	start := id3Size(dl)
	dr := &downloadReader{d: dl, pos: start}
	dec, err := newMP3Decoder(dr)
	if err != nil {
		return nil, err
	}
	dr.rebuffer = dl.parent == nil
	s := &mp3Stream{dl: dl, dec: dec, rate: dec.SampleRate(), start: start, scan: start, drop: dl.Close}
	s.frames = durationMs * int64(s.rate) / 1000
	s.toc = vbrTOC(dl, start)
	s.spec = dl.spectrum(s.rate, s.frames)
	return s, nil
}

// errMP3Damaged is a frame go-mp3 cannot decode and panics on, reading past
// one of its tables: one of damaged bytes, or of short blocks mixed with long
// ones at a low rate.
var errMP3Damaged = errors.New("player: damaged MP3 frame")

func newMP3Decoder(r io.Reader) (dec *gomp3.Decoder, err error) {
	defer func() {
		if recover() != nil {
			dec, err = nil, errMP3Damaged
		}
	}()
	return gomp3.NewDecoder(bufio.NewReaderSize(r, 64<<10))
}

// decode fills b with sound. After errMP3Damaged, the decoder is of no use.
func (s *mp3Stream) decode(b []byte) (n int, err error) {
	defer func() {
		if recover() != nil {
			n, err = 0, errMP3Damaged
		}
	}()
	return io.ReadFull(s.dec, b)
}

// passDamage goes on past a frame that cannot be decoded, with silence in
// its place, so that what comes after is heard when it should be. A seek
// starts decoding preroll before where it goes, which is past the frame too.
func (s *mp3Stream) passDamage() error {
	from := s.pos
	to := from + 2*preroll
	if s.frames > 0 && to >= s.frames {
		return io.EOF
	}
	if err := s.SetPosition(to); err != nil {
		return err
	}
	s.pos, s.mute = from, to-from
	return nil
}

// id3Size returns the byte offset past any ID3v2 tags at the start of the
// file, using waitAt so a large embedded cover can Range-jump cleanly.
func id3Size(dl *download) int64 {
	var off int64
	for range 4 {
		if !dl.waitAt(off, 10) {
			return off
		}
		b := dl.peek(off, 10)
		if len(b) < 10 || string(b[:3]) != "ID3" {
			return off
		}
		if b[3] == 0xff || b[4] == 0xff || (b[6]|b[7]|b[8]|b[9])&0x80 != 0 {
			return off
		}
		size := int64(b[6])<<21 | int64(b[7])<<14 | int64(b[8])<<7 | int64(b[9])
		footer := int64(0)
		if b[5]&0x10 != 0 {
			footer = 10
		}
		next := off + 10 + size + footer
		if total := dl.totalSize(); total > 0 && next >= total {
			return off
		}
		off = next
	}
	return off
}

func (s *mp3Stream) SampleRate() int { return s.rate }
func (s *mp3Stream) Channels() int   { return 2 }
func (s *mp3Stream) Len() int64      { return s.frames }

func (s *mp3Stream) Read(dst []float32) (int, error) {
	for {
		if s.mute > 0 {
			n := int(min(s.mute, int64(len(dst)/2)))
			clear(dst[:2*n])
			s.spec.feed(s.pos, dst[:2*n])
			s.mute -= int64(n)
			s.pos += int64(n)
			return 2 * n, nil
		}
		n, err := s.read(dst)
		if err != errMP3Damaged {
			return n, err
		}
		if err := s.passDamage(); err != nil {
			return 0, err
		}
	}
}

func (s *mp3Stream) read(dst []float32) (int, error) {
	n := len(dst) / 2 * 4
	if cap(s.buf) < n {
		s.buf = make([]byte, n)
	}
	b := s.buf[:n]
	for s.skip > 0 {
		got, err := s.decode(b[:min(n, s.skip)])
		s.skip -= got
		if err != nil {
			s.skip = 0
			if err == io.ErrUnexpectedEOF {
				err = io.EOF
			}
			return 0, err
		}
	}
	got, err := s.decode(b)
	if err == errMP3Damaged {
		return 0, err
	}
	got -= got % 4
	samples := got / 2
	for i := range samples {
		dst[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / (1 << 15)
	}
	frames := int64(samples / 2)
	s.spec.feed(s.pos, dst[:samples])
	s.pos += frames
	if samples > 0 {
		return samples, nil
	}
	if err == io.ErrUnexpectedEOF || err == nil {
		err = io.EOF
	}
	return 0, err
}

// preroll is how many frames of sound a seek decodes before the one asked
// for, and drops. An MP3 frame borrows bits from the frames before it, up
// to 511 bytes back, which at 128 kbps is two frames, and its sound
// overlaps theirs: the first few decoded from the middle of a file are
// noise, as loud as the loudest sound.
const preroll = 4 * 1152

func (s *mp3Stream) SetPosition(frame int64) error {
	off := s.start
	skip := min(frame, preroll)
	if k, ok := s.frameOf(frame); frame > preroll && ok {
		// Exact: from a frame early enough that the two before frame's,
		// whose sound overlaps it, have all the bits they borrow.
		j := max(0, k-2)
		for j > 0 && s.index[max(0, k-2)]-s.index[j] < reservoir {
			j--
		}
		off, skip = s.index[j], frame-j*s.spf
	} else if from := frame - preroll; from > 0 && s.frames > 0 {
		size := s.dl.totalSize()
		if size <= 0 {
			size = s.dl.waitFor(math.MaxInt64)
		}
		if size > s.start {
			frac := float64(from) / float64(s.frames)
			if s.toc != nil {
				off = tocOffset(s.toc, frac)
			} else {
				off = s.start + int64(float64(size-s.start)*frac)
			}
			off = min(max(off, s.start), size-1)
			off = findFrame(s.dl, off)
		}
	}
	dr := &downloadReader{d: s.dl, pos: off}
	dec, err := newMP3Decoder(dr)
	if err != nil {
		return err
	}
	dr.rebuffer = s.dl.parent == nil
	s.dec, s.pos, s.mute = dec, frame, 0
	// Drop what comes before frame: the preroll, or near the start, all
	// of it from there.
	s.skip = int(skip) * 4
	return nil
}

// reservoir is how far back from its own an MP3 frame's bits may start,
// with room for the headers between: 511 bytes, as many frames as that is.
const reservoir = 640

// frameOf is the MP3 frame the sound's frame f is in, counted from the
// first, its byte in index: false where the bytes up to it are not all in
// yet, or are not frame after frame. It reads the headers on from where it
// last stopped, without waiting for any.
func (s *mp3Stream) frameOf(f int64) (k int64, ok bool) {
	if f < 0 {
		return 0, false
	}
	w := window{dl: s.dl}
	for s.scan >= 0 && (s.spf == 0 || int64(len(s.index)) <= f/s.spf) {
		h := w.at(s.scan, 4)
		if len(h) < 4 {
			break // not in yet
		}
		size := frameSize(h)
		if size <= 0 {
			// A tag at the end, or bytes no frame: no further.
			s.scan = -1
			break
		}
		if s.spf == 0 {
			s.spf = 1152
			if (h[1]>>3)&3 != 3 {
				s.spf = 576 // MPEG 2 and 2.5
			}
		}
		s.index = append(s.index, s.scan)
		s.scan += int64(size)
	}
	if s.spf == 0 {
		return 0, false
	}
	k = f / s.spf
	return k, k < int64(len(s.index))
}

func (s *mp3Stream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *mp3Stream) Close() error {
	s.closeMu.Do(s.drop)
	return nil
}

// findFrame returns the start of the first MP3 frame at or after off whose
// header the next frame's confirms, so that bytes that only look like one
// within the audio do not count.
func findFrame(dl *download, off int64) int64 {
	w := window{dl: dl}
	for tries := 0; tries < 64<<10; tries++ {
		if !dl.waitAt(off, 4) {
			return off
		}
		size := frameSize(w.at(off, 4))
		if size > 0 {
			dl.waitAt(off+int64(size), 4)
			next := w.at(off+int64(size), 4)
			if len(next) < 4 || frameSize(next) > 0 {
				return off
			}
		}
		off++
	}
	return off
}

var (
	bitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	rates      = [4]int{44100, 48000, 32000, 0}
)

// frameSize returns the length of the MPEG layer III frame whose header b
// starts with, or 0 if it starts with none.
func frameSize(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	version := (b[1] >> 3) & 3 // 3: MPEG 1, 2: MPEG 2, 0: MPEG 2.5 (rejected by go-mp3)
	layer := (b[1] >> 1) & 3   // 1: layer III
	if version < 2 || layer != 1 {
		return 0
	}
	bi, ri := b[2]>>4, (b[2]>>2)&3
	if bi == 0 || bi == 15 || ri == 3 {
		return 0
	}
	pad := int(b[2]>>1) & 1
	rate := rates[ri]
	switch version {
	case 3:
		return 144*bitratesV1[bi]*1000/rate + pad
	case 2:
		return 72*bitratesV2[bi]*1000/(rate/2) + pad
	default:
		return 72*bitratesV2[bi]*1000/(rate/4) + pad
	}
}

// The spectrum of a song, measured in chunks of fftSize frames as it
// decodes, a second ahead of what plays: the visualizers look up the
// chunk playing.

const (
	fftSize       = 1024
	Bands         = 24
	spectrumSlots = 512 // ~5.5 s at 96 kHz, ~11.9 s at 44.1 kHz (~56 KB fixed)
)

type spectrumSlot struct {
	chunk int64 // chunk index stored in this slot, or -1 if empty
	bands [Bands]float32
}

type spectrum struct {
	mu     sync.RWMutex
	rate   int
	slots  [spectrumSlots]spectrumSlot
	window [fftSize]float32
	acc    []float32 // mono samples of the chunk being filled
	accAt  int64     // its first frame
	edges  [Bands + 1]int
	fft    []complex128
	// The analysis (analysis.go): each channel's samples of the chunk
	// being filled, while it is measured, and its ring, made the first
	// time it is.
	accL, accR []float32
	an         atomic.Pointer[analyzer]
	// The tempo (bpm.go): what the beat follower hears, from which frame
	// and up to which, and the vote that holds it. beatMu guards them; the
	// pane reads the tempo shown and the beats, which keep their own lock,
	// without it.
	beatMu             sync.Mutex
	live               *beat.Live
	liveFrom, liveNext int64
	vote               tempoVote
	bpmVal, bpmConf    atomic.Uint64
	beats              beatRing
}

// analyzer returns the analysis's ring, or nil if none was measured.
func (s *spectrum) analyzer() *analyzer { return s.an.Load() }

func newSpectrum(rate int, _ int64) *spectrum {
	s := &spectrum{rate: rate, accAt: -1}
	for i := range s.slots {
		s.slots[i].chunk = -1
	}
	for i := range s.window {
		s.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	// Bands spaced evenly in pitch, from 40 Hz to 14 kHz.
	lo, hi := math.Log(40), math.Log(14000)
	for i := range s.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/Bands)
		s.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(s.edges); i++ {
		s.edges[i] = max(s.edges[i], s.edges[i-1]+1)
	}
	s.fft = make([]complex128, fftSize)
	return s
}

// feed takes stereo samples decoded from frame at, unless the stream
// measures no spectrum.
func (s *spectrum) feed(at int64, stereo []float32) {
	if s == nil {
		return
	}
	if s.accAt < 0 || at != s.accAt+int64(len(s.acc)) {
		// The start, or a seek: begin a chunk at a chunk's boundary, and
		// what the tempo was heard from is of another place.
		s.forget()
		s.acc = s.acc[:0]
		s.accL, s.accR = s.accL[:0], s.accR[:0]
		if an := s.an.Load(); an != nil {
			an.cut()
		}
		skip := (fftSize - at%fftSize) % fftSize
		if int(skip)*2 >= len(stereo) {
			s.accAt = -1
			return
		}
		stereo = stereo[skip*2:]
		at += skip
		s.accAt = at
	}
	on := analyzing.Load()
	if on && s.an.Load() == nil {
		s.an.Store(newAnalyzer(s.rate))
	}
	if on {
		// The tempo follows the sound as it is decoded.
		s.follow(stereo, at)
	}
	for i := 0; i+1 < len(stereo); i += 2 {
		s.acc = append(s.acc, (stereo[i]+stereo[i+1])/2)
		if on {
			s.accL = append(s.accL, stereo[i])
			s.accR = append(s.accR, stereo[i+1])
		}
		if len(s.acc) == fftSize {
			chunk := s.accAt / fftSize
			s.analyze(chunk)
			// Begun part way into the chunk, it waits for the next.
			if on && len(s.accL) == fftSize {
				s.an.Load().analyze(chunk, s.accL, s.accR, &s.window)
			}
			s.accAt += fftSize
			s.acc = s.acc[:0]
			s.accL, s.accR = s.accL[:0], s.accR[:0]
		}
	}
}

func (s *spectrum) analyze(chunk int64) {
	if chunk < 0 {
		return
	}
	for i, v := range s.acc {
		s.fft[i] = complex(float64(v*s.window[i]), 0)
	}
	fft(s.fft)
	var bands [Bands]float32
	for b := range Bands {
		var sum float64
		for k := s.edges[b]; k < s.edges[b+1]; k++ {
			sum += cmplx.Abs(s.fft[k])
		}
		mag := sum / float64(s.edges[b+1]-s.edges[b]) / (fftSize / 4)
		// Higher bands carry less energy: tilt them up, as the ear hears.
		mag *= 1 + float64(b)/6
		db := 20 * math.Log10(mag+1e-9)
		bands[b] = float32(math.Max(0, math.Min(1, (db+60)/52)))
	}
	s.mu.Lock()
	slot := &s.slots[chunk%spectrumSlots]
	slot.chunk = chunk
	slot.bands = bands
	s.mu.Unlock()
}

// at returns the bands of frame, or false if not measured.
func (s *spectrum) at(frame int64) ([Bands]float32, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := frame / fftSize
	if c < 0 {
		return [Bands]float32{}, false
	}
	slot := &s.slots[c%spectrumSlots]
	if slot.chunk != c {
		return [Bands]float32{}, false
	}
	return slot.bands, true
}

// fft transforms x in place; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}

// write adds b after what is in, as the head does.
func (d *download) write(b []byte) error {
	d.mu.Lock()
	at := d.n
	d.mu.Unlock()
	_, err := d.put(&fetcher{head: true}, b, at)
	return err
}
