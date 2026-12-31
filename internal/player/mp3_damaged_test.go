package player

import (
	"io"
	"os"
	"testing"
)

// mixedBlock is an MPEG-2 frame, at 22.05 kHz, of short blocks mixed with a
// long one: go-mp3 reads past a table on it. Damaged bytes come to the same
// in a song of any rate.
func mixedBlock() []byte {
	frame := make([]byte, 208)
	copy(frame, []byte{0xff, 0xf3, 0x80, 0xc0})
	at := 32
	put := func(v, bits int) {
		for i := bits - 1; i >= 0; i-- {
			frame[at/8] |= byte(v>>i&1) << (7 - at%8)
			at++
		}
	}
	for _, f := range [][2]int{{0, 8}, {0, 1}, {0, 12}, {0, 9}, {100, 8}, {0, 9}, {1, 1}, {2, 2}, {1, 1}} {
		put(f[0], f[1])
	}
	return frame
}

// A frame that cannot be decoded is silence for a moment, and the song goes
// on after it, as long as it was. Cloudy quit on it, and again each time it
// opened with that song.
func TestDamagedMP3PlaysOn(t *testing.T) {
	whole, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	read := func(b []byte, from int64) (sound []float32) {
		t.Helper()
		s, err := openStream(downloaded(b), 5000)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if from > 0 {
			if err := s.SetPosition(from); err != nil {
				t.Fatal(err)
			}
		}
		buf := make([]float32, 4096)
		for {
			n, err := s.Read(buf)
			sound = append(sound, buf[:n]...)
			if err == io.EOF {
				return sound
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	good := read(whole, 0)
	s, err := openMP3Stream(downloaded(whole), 5000)
	if err != nil {
		t.Fatal(err)
	}
	s.frameOf(1 << 40) // reads where every frame starts
	middle := s.index[len(s.index)/2]
	s.Close()
	damaged := append([]byte(nil), whole...)
	copy(damaged[middle:], mixedBlock())
	got := read(damaged, 0)
	if d := len(got) - len(good); d < -4*2*1152 || d > 4*2*1152 {
		t.Errorf("%d samples, of %d", len(got), len(good))
	}
	if peak(got[len(got)*3/4:]) < 0.01 {
		t.Error("silent after the damage")
	}
	if from := int64(len(good) / 2 * 3 / 4); peak(read(damaged, from)) < 0.01 {
		t.Error("silent from after the damage on")
	}

	// Nothing but such frames is an error, or an end.
	var bad []byte
	for range 50 {
		bad = append(bad, mixedBlock()...)
	}
	if s, err := openStream(downloaded(bad), 5000); err == nil {
		buf := make([]float32, 4096)
		for i := 0; err == nil; i++ {
			if _, err = s.Read(buf); i > 1000 {
				t.Fatal("it never ends")
			}
		}
		s.Close()
	}
}

func peak(sound []float32) (p float32) {
	for _, v := range sound {
		p = max(p, v, -v)
	}
	return p
}
