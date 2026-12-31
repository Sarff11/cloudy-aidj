package local

import (
	"encoding/binary"
	"io"
	"slices"
	"testing"
	"time"
)

// Lengths a broken file gives, longer than what holds them, past what an
// int64 counts or below zero, end the reading there: they neither end the
// app nor keep it reading.
func TestBrokenLengths(t *testing.T) {
	le, be := binary.LittleEndian, binary.BigEndian
	cat := func(parts ...[]byte) []byte { return slices.Concat(parts...) }
	chunk := func(id string, b []byte) []byte {
		return cat([]byte(id), be.AppendUint32(nil, uint32(len(b))), b)
	}
	// The tag says it is a thousand bytes longer than it is.
	tag := id3Tag(id3Frame("TIT2", []byte("\x03Rain")))
	n := syncsafe(tag[6:10]) + 1000
	tag[8], tag[9] = byte(n>>7), byte(n&0x7f)

	const most = 1<<63 - 1
	mvhd := cat([]byte("\x00\x00\x00\x01mvhd"), be.AppendUint64(nil, most), make([]byte, 40))
	moov := chunk("moov", cat([]byte("\x00\x00\x00\x08free"), mvhd))
	be.PutUint32(moov[4:], uint32(len(moov)))
	copy(moov, cat(moov[4:8], []byte("moov")))
	wma := cat(asfHeader, le.AppendUint64(nil, 4096), make([]byte, 6), asfContent, le.AppendUint64(nil, most), make([]byte, 5000))
	dff := func(chunks ...[]byte) []byte {
		return cat([]byte("FRM8"), make([]byte, 8), []byte("DSD "), cat(chunks...), make([]byte, 100))
	}
	long := func(id string, n int64, b ...byte) []byte {
		return cat([]byte(id), be.AppendUint64(nil, uint64(n)), b)
	}
	for _, c := range []struct {
		name  string
		read  func(io.ReaderAt, int64, *Song)
		file  []byte
		title string
	}{
		{"wav tag", readWAV, wavOf(wavChunk("id3 ", tag)), "Rain"},
		{"aiff tag", readAIFF, cat([]byte("FORM\x00\x00\x00\x00AIFF"), chunk("ID3 ", tag)), "Rain"},
		{"mp4 box", readMP4, moov, ""},
		{"wma object", readWMA, wma, ""},
		{"dff chunk", readDFF, dff(long("XXXX", -12)), ""},
		{"dff chunk past the end", readDFF, dff(long("XXXX", most)), ""},
		{"dff property", readDFF, dff(long("PROP", 40, 'S', 'N', 'D', ' '), long("XXXX", -12), make([]byte, 24)), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s Song
			done := make(chan any, 1)
			go func() {
				defer func() { done <- recover() }()
				c.read(bytesAt(c.file), int64(len(c.file)), &s)
			}()
			select {
			case e := <-done:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("still reading")
			}
			if s.Title != c.title {
				t.Errorf("title %q, want %q", s.Title, c.title)
			}
		})
	}
}

type brokenFile struct{}

func (brokenFile) ReadAt([]byte, int64) (int, error) { panic("broken") }

// What a reader does not see coming keeps the song, by its name.
func TestBrokenFileKeepsSong(t *testing.T) {
	s := &Song{Path: "Singer - Rain.wav"}
	readTags(brokenFile{}, 100, s)
	infer(s)
	if s.Title != "Rain" || s.Artist != "Singer" {
		t.Errorf("%+v", s)
	}
}
