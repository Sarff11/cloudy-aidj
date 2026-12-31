package audio

import (
	"testing"
	"time"
)

// slowExclusive has its device to itself at rate, once it has taken a while
// to open.
type slowExclusive struct {
	nullDevice
	rate int
}

func (d *slowExclusive) outputFormat() (Format, int, int64) {
	return Format{Rate: d.rate, Bits: 24, Channels: 2, Exclusive: true}, d.rate, 480
}

func (d *slowExclusive) write(s []float32) error {
	if err := d.nullDevice.write(s); err != nil {
		return err
	}
	if moved.Load() {
		return errMoved
	}
	return nil
}

// Another song's rate asked for while the device opens at one is what it
// plays at in the end; and one it will not open at is asked for once.
func TestRateAskedWhileOpening(t *testing.T) {
	setup(t)
	open := openOutput
	opening := make(chan int, 32)
	taken := func(rate int) int { return rate }
	openOutput = func(time.Duration) (device, int, error) {
		moved.Store(false) // as openDevice does
		_, rate := wanted()
		rate = taken(rate)
		opening <- rate
		time.Sleep(100 * time.Millisecond)
		return &slowExclusive{*newNullDevice(false), rate}, 480, nil
	}
	SetExclusive(true)
	SetRate(44100)
	p := NewSound(sampleRate, 1, make([]float32, 60*sampleRate)).NewPlayer()
	mu.Lock()
	testMode = false
	mu.Unlock()
	defer func() {
		p.Close()
		SetExclusive(false)
		SetRate(0)
		mu.Lock()
		testMode = true
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		openOutput = open
	}()
	next := func(want int) {
		t.Helper()
		select {
		case rate := <-opening:
			if rate != want {
				t.Fatalf("opens at %d, want %d", rate, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("does not open at %d", want)
		}
	}
	p.Play()
	next(44100)
	time.Sleep(200 * time.Millisecond)
	SetRate(96000)
	next(96000)
	SetRate(44100) // the song after, already
	next(44100)
	time.Sleep(300 * time.Millisecond)
	if f, _ := OutputFormat(); f.Rate != 44100 || len(opening) != 0 {
		t.Errorf("plays at %d, opened %d times more", f.Rate, len(opening))
	}
	taken = func(int) int { return 48000 } // all it takes
	SetRate(96000)
	next(48000)
	SetRate(88200)
	next(48000)
	time.Sleep(400 * time.Millisecond)
	if n := len(opening); n != 0 {
		t.Errorf("opened %d times more for a rate it does not take", n)
	}
}
