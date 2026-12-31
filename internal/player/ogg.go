package player

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"

	"github.com/jfreymuth/vorbis"
)

// oggStream decodes an Ogg Vorbis download for package audio. The library
// decodes the packets alone: its own reader of Ogg wants the end of the file
// as it opens, and seeks by walking every page from the start, for both of
// which a song still coming in would wait until it is all in.
//
// A page says at which sample the last packet it completes ends (its
// granule), so a seek lands on the very sample from a page or two before.
type oggStream struct {
	dl       *download
	dec      vorbis.Decoder
	rate     int
	channels int
	serial   uint32 // of the pages that are the song's
	seq      uint32 // the number of the page decoded last
	start    int64  // the first audio page's byte, after the headers
	begin    int64  // the granule the first sample is at
	frames   int64  // the length: told by the last page, or by the duration
	pages    oggPages
	packet   []byte    // begun on the pages before, and not yet whole
	raw      []float32 // what the decoder decodes a packet into
	buf      []float32 // the page decoded last, in stereo
	pend     []float32 // what of it is not yet read
	pos      int64     // the frame Read returns next
	want     int64     // frames before it are dropped, after a seek
	fresh    bool      // after a seek or a gap: a page is to tell pos
	ended    bool      // the last page was decoded
	spec     *spectrum
	drop     func() // lets the download go, as the stream closes
	once     sync.Once
}

// errVorbis is a stream whose headers the decoder does not take.
var errVorbis = errors.New("vorbis: not a stream that plays")

const (
	oggHeader  = 27
	oggMaxPage = oggHeader + 255 + 255*255
)

// oggPage is a page of an Ogg file. Its bytes are good until the next is
// read.
type oggPage struct {
	flags   byte
	granule int64 // -1 when no packet ends on it
	serial  uint32
	seq     uint32
	segs    []byte // the lengths of what is in body: 255 goes on, less ends a packet
	body    []byte
}

func (p *oggPage) continued() bool { return p.flags&1 != 0 }
func (p *oggPage) first() bool     { return p.flags&2 != 0 }
func (p *oggPage) last() bool      { return p.flags&4 != 0 }

// oggPageSize returns the size of the page whose header starts b, or 0 when
// none does. b holds the header and the lengths after it, or is too short.
func oggPageSize(b []byte) int {
	if len(b) < oggHeader || string(b[:4]) != "OggS" || b[4] != 0 || len(b) < oggHeader+int(b[26]) {
		return 0
	}
	n := oggHeader + int(b[26])
	for _, s := range b[oggHeader:n] {
		n += int(s)
	}
	return n
}

// parseOggPage returns the page b is, if its checksum holds.
func parseOggPage(b []byte) (oggPage, bool) {
	if oggCRC(b) != binary.LittleEndian.Uint32(b[22:]) {
		return oggPage{}, false
	}
	n := oggHeader + int(b[26])
	return oggPage{
		flags:   b[5],
		granule: int64(binary.LittleEndian.Uint64(b[6:])),
		serial:  binary.LittleEndian.Uint32(b[14:]),
		seq:     binary.LittleEndian.Uint32(b[18:]),
		segs:    b[oggHeader:n],
		body:    b[n:],
	}, true
}

var oggCRCTable = sync.OnceValue(func() *[256]uint32 {
	var t [256]uint32
	for i := range t {
		c := uint32(i) << 24
		for range 8 {
			c = c<<1 ^ c>>31*0x04c11db7
		}
		t[i] = c
	}
	return &t
})

// oggCRC is the checksum of the page b, whose own field counts as zeros.
func oggCRC(b []byte) uint32 {
	t := oggCRCTable()
	var c uint32
	for i, x := range b {
		if i >= 22 && i < 26 {
			x = 0
		}
		c = c<<8 ^ t[byte(c>>24)^x]
	}
	return c
}

// oggPages reads the pages of a download one after another.
type oggPages struct {
	r   *bufio.Reader
	off int64 // where the next page starts
}

func readOggPages(dl *download, off int64) oggPages {
	return oggPages{r: bufio.NewReaderSize(&downloadReader{d: dl, pos: off, rebuffer: dl.parent == nil}, oggMaxPage), off: off}
}

// next returns the next whole page, passing over what is none.
func (o *oggPages) next() (oggPage, error) {
	for {
		head, err := o.r.Peek(oggHeader)
		if err != nil {
			return oggPage{}, err
		}
		if string(head[:4]) == "OggS" {
			if head, err = o.r.Peek(oggHeader + int(head[26])); err != nil {
				return oggPage{}, err
			}
			if n := oggPageSize(head); n > 0 {
				b, err := o.r.Peek(n)
				if err != nil {
					return oggPage{}, err
				}
				if p, ok := parseOggPage(b); ok {
					o.skip(n)
					return p, nil
				}
			}
		}
		// Not a page: on to what may be the next.
		b, _ := o.r.Peek(o.r.Buffered())
		n := bytes.Index(b[1:], []byte("OggS")) + 1
		if n == 0 {
			n = len(b) - 3
		}
		o.skip(n)
	}
}

func (o *oggPages) skip(n int) {
	o.r.Discard(n)
	o.off += int64(n)
}

// openOggStream opens the Ogg file at off when it holds Vorbis. Opus and the
// others Ogg may carry, and what the decoder can't take (5.1 with an LFE,
// among others), are an UnsupportedError, so that the song is skipped rather
// than fetched again and again.
func openOggStream(dl *download, off, durationMs int64) (*oggStream, error) {
	s := &oggStream{dl: dl, drop: dl.Close, pages: readOggPages(dl, off)}
	err := s.readHeaders()
	if err == nil {
		s.start = s.pages.off
		s.raw = make([]float32, s.dec.BufferSize())
		err = s.restart()
	}
	if err != nil {
		if errors.Is(err, errVorbis) {
			return nil, &UnsupportedError{Format: "OGG"}
		}
		if errors.Is(err, io.EOF) && dl.whole() {
			return nil, &UnsupportedError{Format: "OGG", CutShort: true}
		}
		return nil, err
	}
	s.frames = -1
	if end, ok := s.lastFrame(); ok {
		s.frames = end
	} else if durationMs > 0 {
		s.frames = durationMs * int64(s.rate) / 1000
	}
	s.spec = dl.spectrum(s.rate, s.frames)
	return s, nil
}

// readHeaders reads the pages before the audio: the first of each stream in
// the file, among which the Vorbis one is found, then its other two headers.
func (s *oggStream) readHeaders() error {
	format, found := "OGG", false
	for headers := 0; headers < 3; {
		p, err := s.pages.next()
		if err != nil {
			return err
		}
		if !p.first() && !found {
			return &UnsupportedError{Format: format}
		}
		if p.first() {
			if bytes.HasPrefix(p.body, []byte("OpusHead")) {
				format = "Opus"
			}
			if found || !vorbis.IsHeader(p.body) {
				continue
			}
			found, s.serial = true, p.serial
			if err := s.identify(p.body); err != nil {
				return err
			}
		} else if p.serial != s.serial {
			continue
		}
		var bad error
		s.packets(&p, func(b []byte) {
			// The comments between the two may be of any size, with a
			// cover in them, and playing takes nothing from them.
			if headers != 1 && headers < 3 && bad == nil {
				bad = s.header(b)
			}
			headers++
		})
		if bad != nil {
			return bad
		}
	}
	if !s.dec.HeadersRead() {
		return errVorbis
	}
	return nil
}

// identify takes the rate and channels of the identification header b, and
// refuses sizes that the decoder would index out of its tables with.
func (s *oggStream) identify(b []byte) error {
	if len(b) < 30 {
		return errVorbis
	}
	s.channels, s.rate = int(b[11]), int(binary.LittleEndian.Uint32(b[12:]))
	short, long := b[28]&15, b[28]>>4
	if !pcmShapeOK(s.channels, s.rate) || short < 6 || short > long || long > 13 {
		return errVorbis
	}
	return nil
}

// header has the decoder read a header, which may panic on a bad one.
func (s *oggStream) header(b []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errVorbis
		}
	}()
	if s.dec.ReadHeader(b) != nil {
		return errVorbis
	}
	return nil
}

// packets calls do with each packet that ends on p. The start of one that
// goes on is kept for the next page; the end of one whose start was not read,
// as after a seek, is dropped.
func (s *oggStream) packets(p *oggPage, do func([]byte)) {
	if !p.continued() {
		s.packet = s.packet[:0]
	}
	lost := p.continued() && len(s.packet) == 0
	body, n := p.body, 0
	for _, seg := range p.segs {
		n += int(seg)
		if seg == 255 {
			continue
		}
		b := body[:n]
		body, n = body[n:], 0
		if lost {
			lost = false
			continue
		}
		if len(s.packet) > 0 {
			s.packet = append(s.packet, b...)
			b = s.packet
		}
		do(b)
		s.packet = s.packet[:0]
	}
	if n > 0 && !lost {
		s.packet = append(s.packet, body...)
	}
}

// decode adds the samples of the song's packet b to buf, in stereo. A packet
// that is not sound is passed over.
func (s *oggStream) decode(b []byte) {
	if len(b) == 0 {
		return
	}
	defer func() {
		if recover() != nil {
			s.dec.Clear()
		}
	}()
	out, err := s.dec.DecodeInto(b, s.raw)
	if err != nil {
		return
	}
	for ; len(out) >= s.channels; out = out[s.channels:] {
		l, r := out[0], out[0]
		switch s.channels {
		case 1:
		case 2, 4:
			r = out[1]
		default:
			// Vorbis has the center between left and right: the voice.
			const center, scale = math.Sqrt2 / 2, 1 / (1 + math.Sqrt2/2)
			l, r = (out[0]+center*out[1])*scale, (out[2]+center*out[1])*scale
		}
		s.buf = append(s.buf, max(-1, min(l, 1)), max(-1, min(r, 1)))
	}
}

// page decodes the song's next page into buf, and returns it.
func (s *oggStream) page() (oggPage, error) {
	for {
		p, err := s.pages.next()
		if err != nil {
			return p, err
		}
		if p.serial != s.serial {
			continue
		}
		if p.seq != s.seq+1 {
			// A page between is lost, or this is the first after a seek.
			s.dec.Clear()
			s.packet, s.fresh = s.packet[:0], true
		}
		s.seq = p.seq
		s.packets(&p, s.decode)
		s.ended = p.last()
		return p, nil
	}
}

// from has decoding go on from the page at off, as after a seek.
func (s *oggStream) from(off int64) {
	s.pages = readOggPages(s.dl, off)
	s.dec.Clear()
	s.packet, s.buf, s.pend = s.packet[:0], s.buf[:0], nil
	s.ended, s.want, s.fresh = false, 0, true
}

// restart goes to the first sample. The song may begin before its first
// granule, by samples to be dropped, or well after zero, cut from a longer
// one; only a page that is also the last is short at its end instead.
func (s *oggStream) restart() error {
	s.from(s.start)
	for {
		p, err := s.page()
		if err != nil {
			return err
		}
		if p.granule < 0 && !p.last() {
			continue
		}
		n := int64(len(s.buf) / 2)
		switch {
		case p.last():
			s.begin = 0
			s.pend = s.buf[:2*max(0, min(n, p.granule))]
		case p.granule < n:
			s.begin = 0
			s.pend = s.buf[2*(n-p.granule):]
		default:
			s.begin = p.granule - n
			s.pend = s.buf
		}
		s.pos, s.fresh = 0, false
		return nil
	}
}

// fill decodes the next page into pend.
func (s *oggStream) fill() error {
	s.buf = s.buf[:0]
	for {
		p, err := s.page()
		if err != nil {
			return err
		}
		n := int64(len(s.buf) / 2)
		if p.granule >= 0 {
			end := p.granule - s.begin
			if s.fresh {
				s.pos, s.fresh = end-n, false
			} else if p.last() && end >= s.pos {
				// The last packet is whole, and the song ends within it.
				n = min(n, end-s.pos)
			}
		} else if s.fresh && !s.ended {
			continue // whose place the next page tells
		}
		drop := max(0, min(s.want-s.pos, n))
		s.pend = s.buf[2*drop : 2*n]
		s.pos += drop
		return nil
	}
}

func (s *oggStream) SampleRate() int { return s.rate }
func (s *oggStream) Channels() int   { return 2 }
func (s *oggStream) Len() int64      { return s.frames }

func (s *oggStream) Read(dst []float32) (int, error) {
	for {
		if drop := min(2*max(0, s.want-s.pos), int64(len(s.pend))); drop > 0 {
			s.pend = s.pend[drop:]
			s.pos += drop / 2
		}
		if len(s.pend) > 0 {
			break
		}
		if s.ended {
			return 0, io.EOF
		}
		if err := s.fill(); err != nil {
			return 0, err
		}
	}
	n := copy(dst[:len(dst)/2*2], s.pend)
	s.pend = s.pend[n:]
	s.spec.feed(s.pos, dst[:n])
	s.pos += int64(n / 2)
	return n, nil
}

// SetPosition goes to frame target: to a page that ends less than seekNear
// before it, and drops what comes before the target from there. It guesses
// where that page is from the pages found on either side.
//
// In a song still coming in, a guess before the last one takes a connection
// of its own, and one a little after it doesn't. So the first aims early, by
// more than the two pages it may be off (a page is often a second), and each
// that is still too late has the next aim twice as early.
func (s *oggStream) SetPosition(target int64) error {
	target = max(0, target)
	size := s.dl.totalSize()
	if size <= 0 {
		size = s.dl.waitFor(math.MaxInt64)
	}
	const seekNear, guesses = 4, 8 // seconds, and tries before it halves
	early := int64(s.rate) * 5 / 2
	// The page at loOff ends at frame lo, and the one after it starts at
	// next. No page from hiOff on ends by the target.
	loOff, lo, next := s.start, int64(0), s.start
	hiOff, hi := size, max(s.frames, target+1)
	for tries := 0; tries < 32 && target-lo > seekNear*int64(s.rate) && next < hiOff; tries++ {
		guess := next + (hiOff-next)/2
		if tries < guesses {
			aim := max(lo, target-early)
			guess = next + int64(float64(hiOff-next)*float64(aim-lo)/float64(hi-lo))
		}
		off, n, at, ok := s.pageAfter(guess, hiOff)
		switch {
		case !ok:
			hiOff = guess
			early *= 2
		case at > target:
			hiOff, hi = guess, at
			early *= 2
		default:
			loOff, lo, next = off, at, off+n
		}
	}
	if loOff == s.start {
		if err := s.restart(); err != nil {
			return err
		}
	} else {
		s.from(loOff)
	}
	s.want = target
	return nil
}

// pageAfter returns where the first page of the song's at or after off and
// before end starts on which a packet ends, its size, and the frame that
// packet ends at.
func (s *oggStream) pageAfter(off, end int64) (at, size, frame int64, ok bool) {
	w := window{dl: s.dl}
	for off < end {
		if !s.dl.waitAt(off, 4) {
			return 0, 0, 0, false
		}
		if string(w.at(off, 4)) != "OggS" {
			off++
			continue
		}
		if !s.dl.waitAt(off, oggHeader) {
			return 0, 0, 0, false
		}
		segs := int64(s.dl.peek(off, oggHeader)[26])
		s.dl.waitAt(off, oggHeader+segs)
		n := oggPageSize(s.dl.peek(off, int(oggHeader+segs)))
		if n == 0 || !s.dl.waitAt(off, int64(n)) {
			off++
			continue
		}
		p, whole := parseOggPage(s.dl.peek(off, n))
		if !whole {
			off++
			continue
		}
		if p.serial == s.serial && p.granule >= 0 {
			return off, int64(n), p.granule - s.begin, true
		}
		off += int64(n)
	}
	return 0, 0, 0, false
}

// lastFrame returns the frame the song's last page ends at, once all of it
// is in.
func (s *oggStream) lastFrame() (int64, bool) {
	if !s.dl.whole() {
		return 0, false
	}
	size := s.dl.waitFor(math.MaxInt64)
	for back := int64(2 * oggMaxPage); ; back *= 4 {
		off := max(s.start, size-back)
		last, found := int64(0), false
		for {
			at, n, frame, ok := s.pageAfter(off, size)
			if !ok {
				break
			}
			off, last, found = at+n, frame, true
		}
		if found || size-back <= s.start {
			return last, found
		}
	}
}

func (s *oggStream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *oggStream) Close() error {
	s.once.Do(s.drop)
	return nil
}
