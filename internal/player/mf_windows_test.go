package player

import (
	"math"
	"os"
	"testing"
)

// AAC in an M4A and bare (ADTS), and ALAC in an M4A, play through Media
// Foundation: two seconds of a 440 Hz tone, at its rate, from the start
// and from a second in, also where that is the first thing asked of it. AAC
// of 24 kHz and below, as in audiobooks, played at twice its rate.
func TestMediaFoundationDecodes(t *testing.T) {
	for _, c := range []struct {
		name string
		rate int
	}{
		{"sine.m4a", 44100}, {"sine.aac", 44100}, {"sine-alac.m4a", 44100},
		{"sine-22k.m4a", 22050}, {"sine-24k.aac", 24000},
	} {
		name, second := c.name, c.rate
		t.Run(name, func(t *testing.T) {
			f, err := os.Open("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			info, _ := f.Stat()
			s, err := openStream(opened(f, info.Size()), 2000)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.SampleRate() != second {
				t.Fatalf("rate %d", s.SampleRate())
			}
			if n := int(s.Len()); n < second*19/10 || n > second*22/10 {
				t.Errorf("length %d frames, want about %d", n, 2*second)
			}
			fromOneSecond := func() {
				t.Helper()
				if err := s.SetPosition(int64(second)); err != nil {
					t.Fatal(err)
				}
				rest, _, _ := decodeTone(t, s)
				if rest < second*9/10 || rest > second*12/10 {
					t.Errorf("from a second in, %d frames, want about %d", rest, second)
				}
			}
			fromOneSecond()
			if err := s.SetPosition(0); err != nil {
				t.Fatal(err)
			}
			frames, crossings, power := decodeTone(t, s)
			if frames < second*18/10 || frames > second*22/10 {
				t.Errorf("decoded %d frames", frames)
			}
			if hz := float64(crossings) / 2 / (float64(frames) / float64(second)); math.Abs(hz-440) > 15 {
				t.Errorf("tone at %.0f Hz", hz)
			}
			if power < 0.001 {
				t.Errorf("silent: power %f", power)
			}
			fromOneSecond()
		})
	}
}

func TestSharedMediaFoundationLeavesPlaybackOpen(t *testing.T) {
	for _, name := range []string{"sine.m4a", "sine.aac", "sine-alac.m4a"} {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile("testdata/" + name)
			if err != nil {
				t.Fatal(err)
			}
			checkSharedPlayback(t, b, 2000)
		})
	}
}
