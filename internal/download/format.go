package download

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// errNotAudio is what arrived being no audio at all, as a page is.
var errNotAudio = fmt.Errorf("下载的内容不是有效的音频")

// formatOf is the format of the audio in r, by its first bytes, as the
// extension its file takes: mp3, flac, ogg, wav or m4a. Any other is an
// error, which names the format where it is known.
func formatOf(r io.ReaderAt) (string, error) {
	at := func(off, n int64) []byte {
		b := make([]byte, n)
		got, _ := r.ReadAt(b, off)
		return b[:got]
	}
	head := at(0, 16)
	if len(head) >= 10 && string(head[:3]) == "ID3" {
		// A tag may stand before a FLAC too.
		if string(at(id3Size(head), 4)) == "fLaC" {
			return "flac", nil
		}
		return "mp3", nil
	}
	is := func(off int, mark string) bool { return len(head) >= off && bytes.HasPrefix(head[off:], []byte(mark)) }
	other := ""
	switch {
	case is(0, "fLaC"):
		return "flac", nil
	case is(4, "ftyp"):
		return "m4a", nil
	case (is(0, "RIFF") || is(0, "RF64") || is(0, "BW64")) && is(8, "WAVE"):
		return "wav", nil
	case is(0, "OggS"):
		// The first page is the first header of what is in it, after a
		// table of its segments.
		page := at(0, 27+255+8)
		if len(page) > 27 {
			page = page[min(27+int(page[26]), len(page)):]
		}
		if bytes.HasPrefix(page, []byte("\x01vorbis")) {
			return "ogg", nil
		}
		other = "OGG"
		if bytes.HasPrefix(page, []byte("OpusHead")) {
			other = "Opus"
		}
	case len(head) >= 2 && head[0] == 0xff && head[1]&0xf6 == 0xf0:
		// ADTS: the sync word with its layer bits zero, which MP3's never are.
		other = "AAC"
	case len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		return "mp3", nil
	case is(0, "MAC "):
		other = "APE"
	case is(0, "\x30\x26\xb2\x75"):
		other = "WMA"
	}
	if other == "" {
		return "", errNotAudio
	}
	return "", fmt.Errorf("不支持的下载格式：%s", other)
}

// id3Size is how long the ID3 tag is that h, ten bytes or more, begins.
func id3Size(h []byte) int64 {
	n := 10 + (int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f))
	if h[5]&0x10 != 0 {
		n += 10 // a footer
	}
	return n
}

// Taggable reports whether WriteTags can write into the file at path.
func Taggable(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp3" || ext == ".flac"
}

// place moves the song at from to rel in dir, or beside it if there is one
// of that name.
func place(from, dir, rel, ext string) (string, error) {
	dir = filepath.Join(dir, filepath.Dir(rel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path, err := uniquePath(dir, filepath.Base(rel), ext)
	if err != nil {
		return "", err
	}
	return path, moveFile(from, path)
}
