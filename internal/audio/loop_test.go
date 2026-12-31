package audio

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A tune's intro plays once, then its loop again and again, without a gap.
func TestLoopRange(t *testing.T) {
	setup(t)
	samples := ramp(100) // frame i is i/200
	p := NewSound(sampleRate, 1, samples).NewPlayer().
		SetLoopRange(frames(30, sampleRate), frames(60, sampleRate))
	p.Play()
	out := render(200)
	for i := range 200 {
		want := i
		if i >= 60 {
			want = 30 + (i-60)%30
		}
		if !near(out[2*i], samples[want]) {
			t.Fatalf("frame %d = %v, want frame %d's %v", i, out[2*i], want, samples[want])
		}
	}
	// 200 frames in: 60 + 140 = 4 loops of 30 and 20 more.
	if got, want := p.Position(), frames(50, sampleRate); got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
	// Looping no more, it plays on past the loop's end, to the end (after
	// what it read ahead, a few milliseconds).
	p.SetLoop(false)
	out = render(1000)
	last := -1
	for i := range 1000 {
		if out[2*i] != 0 {
			last = i
		}
	}
	if last < 0 || !near(out[2*last], samples[99]) || p.Playing() {
		t.Errorf("after SetLoop(false): last frame %d = %v, playing %v", last, out[2*max(last, 0)], p.Playing())
	}
	if !near(out[2*(last-39)], samples[60]) {
		t.Errorf("frames 60 to 99 do not end it: %v", out[2*(last-39)])
	}
}

func TestStreamLoopRange(t *testing.T) {
	setup(t)
	d := &genDecoder{ch: 1, length: 5000} // frame i is (i%1000)/1000
	p := NewPlayer(d).SetLoopRange(frames(1000, sampleRate), frames(3000, sampleRate))
	waitDecoded(t, p)
	p.Play()
	out := make([]float32, 0, 9000*channels)
	for len(out) < 9000*channels {
		chunk := make([]float32, 64*channels)
		s := p.v.src.(*stream)
		for {
			s.mu.Lock()
			n := s.n
			s.mu.Unlock()
			if n >= 64 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		mix(chunk)
		out = append(out, chunk...)
	}
	for i := range 9000 {
		f := i
		if i >= 3000 {
			f = 1000 + (i-3000)%2000
		}
		if want := float32(f%1000) / 1000; !near(out[2*i], want) {
			t.Fatalf("frame %d = %v, want frame %d's %v", i, out[2*i], f, want)
		}
	}
	p.Close()
}

func TestLoopRangeOutOfRange(t *testing.T) {
	setup(t)
	p := NewSound(sampleRate, 1, ramp(100)).NewPlayer()
	// An end before the start loops it all.
	p.SetLoopRange(frames(60, sampleRate), frames(30, sampleRate))
	if p.v.loopStart != 0 || p.v.loopEnd != 0 || !p.Loop() {
		t.Errorf("loop %d to %d, looping %v", p.v.loopStart, p.v.loopEnd, p.Loop())
	}
	// Past the end, clamped to it.
	p.SetLoopRange(frames(10, sampleRate), time.Hour)
	if p.v.loopStart != 10 || p.v.loopEnd != 100 {
		t.Errorf("loop %d to %d", p.v.loopStart, p.v.loopEnd)
	}
}

// A device that opens and takes no sound, again and again, is given a pause
// as one that does not open is, and the song waits for it on time. One that
// only moved, or failed once, opens again at once.
func TestDeviceFailingAtOnce(t *testing.T) {
	setup(t)
	open := openOutput
	var opens atomic.Int64
	run := func(fails func(n int64) error) (opened int64, played time.Duration, err error) {
		opens.Store(0)
		openOutput = func(time.Duration) (device, int, error) {
			n := opens.Add(1)
			return &briefDevice{nullDevice: *newNullDevice(false), left: 24, err: fails(n)}, 512, nil
		}
		p := NewSound(sampleRate, 1, make([]float32, 60*sampleRate)).NewPlayer()
		mu.Lock()
		testMode = false
		mu.Unlock()
		p.Play()
		time.Sleep(700 * time.Millisecond)
		played, err = p.Position(), Err()
		opened = opens.Load()
		p.Close()
		mu.Lock()
		testMode = true
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		return
	}
	defer func() { openOutput = open }()

	broken := errors.New("start failed")
	if n, at, err := run(func(int64) error { return broken }); n != 2 || at > 5*time.Second || err != broken {
		t.Errorf("always failing: opened %d times, the song at %v, %v", n, at, err)
	}
	time.Sleep(2 * time.Second) // the pause ends
	if n, _, err := run(func(n int64) error {
		if n < 4 {
			return errMoved
		}
		return nil
	}); n != 4 || err != nil {
		t.Errorf("moved three times: opened %d times, %v", n, err)
	}
}

// Quitting while a song plays closes the output, and what exclusive mode set
// of the device is put back before the process ends: one closed only as it
// opens again is kept, and given back too.
func TestReleaseWaitsForTheDevice(t *testing.T) {
	setup(t)
	open, put := openOutput, giveUp
	var closed, back atomic.Bool
	openOutput = func(time.Duration) (device, int, error) {
		return &slowDevice{nullDevice: *newNullDevice(false), closed: &closed}, 512, nil
	}
	giveUp = func() { back.Store(closed.Load()) }
	mu.Lock()
	testMode = false
	mu.Unlock()
	defer func() {
		mu.Lock()
		testMode, released = true, false
		mu.Unlock()
		openOutput, giveUp = open, put
	}()
	p := NewSound(sampleRate, 1, make([]float32, 60*sampleRate)).NewPlayer()
	defer p.Close()
	p.Play()
	for start := time.Now(); p.Position() == 0; time.Sleep(time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("nothing plays")
		}
	}
	Release(10 * time.Second)
	if !closed.Load() || !back.Load() {
		t.Errorf("device closed %v, then given back %v", closed.Load(), back.Load())
	}
	// Nothing opens it again.
	closed.Store(false)
	time.Sleep(50 * time.Millisecond)
	if _, open := OutputFormat(); open || inUse() {
		t.Error("the output opened again")
	}
}

// A slowDevice takes a moment to close.
type slowDevice struct {
	nullDevice
	closed *atomic.Bool
}

func (d *slowDevice) close() {
	time.Sleep(100 * time.Millisecond)
	d.closed.Store(true)
}

// A briefDevice takes left buffers at once, and then fails with err, or
// plays on in time where that is nil.
type briefDevice struct {
	nullDevice
	left int
	err  error
}

func (d *briefDevice) write(samples []float32) error {
	if d.err == nil {
		return d.nullDevice.write(samples)
	}
	if d.left--; d.left < 0 {
		return d.err
	}
	return nil
}
