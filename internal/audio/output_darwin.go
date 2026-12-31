package audio

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// macOS plays through an Audio Queue on the default output, which follows
// it when it changes. Exclusive (output_exclusive_darwin.go), the queue
// plays on the device the output has to itself, at the rate it was set to,
// and the output opens again when the device goes.

type audioStreamBasicDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

type audioQueueBuffer struct {
	audioDataBytesCapacity uint32
	audioData              unsafe.Pointer
	audioDataByteSize      uint32
	userData               uintptr
	packetDescCapacity     uint32
	packetDescs            uintptr
	packetDescCount        uint32
}

const (
	kAudioFormatLinearPCM             = 0x6C70636D // 'lpcm'
	kAudioFormatFlagIsFloat           = 1
	kAudioQueueProperty_CurrentDevice = 0x61716364 // 'aqcd'
	aqFrames                          = 512        // per buffer at 48 kHz: 10.7 ms, as many as hold ahead
)

var (
	aqLoad sync.Once
	aqErr  error

	audioQueueNewOutput      func(format *audioStreamBasicDescription, callback uintptr, user uintptr, runLoop, runLoopMode uintptr, flags uint32, out *uintptr) int32
	audioQueueAllocateBuffer func(q uintptr, size uint32, out **audioQueueBuffer) int32
	audioQueueEnqueueBuffer  func(q uintptr, b *audioQueueBuffer, n uint32, descs uintptr) int32
	audioQueueStart          func(q uintptr, at uintptr) int32
	audioQueueStop           func(q uintptr, immediate bool) int32
	audioQueueDispose        func(q uintptr, immediate bool) int32
	audioQueueSetProperty    func(q uintptr, id uint32, data unsafe.Pointer, size uint32) int32

	// aqCallback is created once; queues route buffers back to the device
	// open, through aqCurrent.
	aqCallback uintptr
	aqCurrent  atomic.Pointer[aqDevice]
)

func loadAudioToolbox() error {
	aqLoad.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			aqErr = err
			return
		}
		purego.RegisterLibFunc(&audioQueueNewOutput, lib, "AudioQueueNewOutput")
		purego.RegisterLibFunc(&audioQueueAllocateBuffer, lib, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&audioQueueEnqueueBuffer, lib, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&audioQueueStart, lib, "AudioQueueStart")
		purego.RegisterLibFunc(&audioQueueStop, lib, "AudioQueueStop")
		purego.RegisterLibFunc(&audioQueueDispose, lib, "AudioQueueDispose")
		purego.RegisterLibFunc(&audioQueueSetProperty, lib, "AudioQueueSetProperty")
		// The queue's own thread calls it when it is done with a buffer.
		aqCallback = purego.NewCallback(func(user, q uintptr, b *audioQueueBuffer) {
			if d := aqCurrent.Load(); d != nil && d.q == q {
				select {
				case d.free <- b:
				default:
				}
			}
		})
	})
	return aqErr
}

type aqDevice struct {
	q       uintptr
	free    chan *audioQueueBuffer
	buffers int
	frames  int // a buffer's
	queued  int // buffers enqueued before the queue started
	started bool

	rate    int    // frames a second the queue plays at
	format  Format // what the device plays in
	hog     *hog   // the device to itself, or nil
	dev     uint32 // the device it opened on
	checked time.Time
}

var errNoOutput = errors.New("audio: no output device")

// hogFault is why a queue on a device the output had to itself failed:
// the output plays shared until exclusive is asked for again, not to take
// the device and fail on it over and over. The output's goroutine alone
// uses it.
var hogFault error

func openDevice(ahead time.Duration) (device, int, error) {
	if err := loadAudioToolbox(); err != nil {
		return nil, 0, err
	}
	moved.Store(false)
	dev := defaultOutput()
	rate := sampleRate
	var h *hog
	var f Format
	var shared error
	ex, want := wanted()
	if !ex {
		hogFault = nil
	}
	if ex && hogFault != nil {
		shared = hogFault
	} else if ex {
		// A device kept, as between tracks at two rates, is no longer the
		// default: no device the process has to itself is.
		if k := keptDevice(); k != 0 {
			dev = k
		}
		if h, f, shared = takeDevice(dev, want); h != nil {
			rate = f.Rate
		}
	}
	if h == nil {
		takeKept(0) // gives back one kept
		if dev = defaultOutput(); dev == 0 {
			// A queue for none is made, and fails only as it starts.
			return nil, 0, errNoOutput
		}
		f = sharedFormat(dev)
		f.Shared = shared
	}
	d, err := newQueue(ahead, rate)
	if err == nil && h != nil {
		// Not the default's: it moved to another device as this one was
		// taken.
		err = d.playOn(h.dev)
	}
	if err != nil {
		if d != nil {
			audioQueueDispose(d.q, true)
		}
		if h != nil {
			h.giveBack()
		}
		return nil, 0, err
	}
	d.format, d.hog, d.dev, d.checked = f, h, dev, time.Now()
	aqCurrent.Store(d)
	return d, d.frames, nil
}

// newQueue opens an audio queue of stereo floats at rate, holding about
// ahead.
func newQueue(ahead time.Duration, rate int) (*aqDevice, error) {
	desc := audioStreamBasicDescription{
		sampleRate:       float64(rate),
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kAudioFormatFlagIsFloat,
		bytesPerPacket:   channels * 4,
		framesPerPacket:  1,
		bytesPerFrame:    channels * 4,
		channelsPerFrame: channels,
		bitsPerChannel:   32,
	}
	// As long a buffer at any rate as at 48 kHz.
	per := max(aqFrames, aqFrames*rate/sampleRate)
	n := max(2, int((int64(ahead)*int64(rate)/int64(time.Second)+int64(per)-1)/int64(per)))
	d := &aqDevice{free: make(chan *audioQueueBuffer, n), buffers: n, frames: per, rate: rate}
	if st := audioQueueNewOutput(&desc, aqCallback, 0, 0, 0, 0, &d.q); st != 0 {
		return nil, fmt.Errorf("audio: AudioQueueNewOutput failed (OSStatus %d)", st)
	}
	for range n {
		var b *audioQueueBuffer
		if st := audioQueueAllocateBuffer(d.q, uint32(per*channels*4), &b); st != 0 {
			audioQueueDispose(d.q, true)
			return nil, fmt.Errorf("audio: AudioQueueAllocateBuffer failed (OSStatus %d)", st)
		}
		d.free <- b
	}
	return d, nil
}

// playOn has the queue play on dev, not the default output.
func (d *aqDevice) playOn(dev uint32) error {
	uid := deviceUID(dev)
	if uid == 0 {
		return fmt.Errorf("audio: the output device has no UID")
	}
	defer cfRelease(uid)
	if st := audioQueueSetProperty(d.q, kAudioQueueProperty_CurrentDevice, unsafe.Pointer(&uid), uint32(unsafe.Sizeof(uid))); st != 0 {
		return fmt.Errorf("audio: setting the audio queue's device failed (OSStatus %d)", st)
	}
	return nil
}

func (d *aqDevice) outputFormat() (Format, int, int64) {
	return d.format, d.rate, int64(d.buffers * d.frames)
}

func (d *aqDevice) write(samples []float32) error {
	var b *audioQueueBuffer
	select {
	case b = <-d.free:
	case <-time.After(time.Second):
		// The queue stopped taking buffers, as when its device went.
		return d.fail(fmt.Errorf("audio: the audio queue stopped"))
	}
	copy(unsafe.Slice((*float32)(b.audioData), len(samples)), samples)
	b.audioDataByteSize = uint32(len(samples) * 4)
	if st := audioQueueEnqueueBuffer(d.q, b, 0, 0); st != 0 {
		return d.fail(fmt.Errorf("audio: AudioQueueEnqueueBuffer failed (OSStatus %d)", st))
	}
	if !d.started {
		// Start once every buffer holds something, not to begin with an
		// underrun.
		if d.queued++; d.queued == d.buffers {
			if st := audioQueueStart(d.q, 0); st != 0 {
				return d.fail(fmt.Errorf("audio: AudioQueueStart failed (OSStatus %d)", st))
			}
			d.started = true
		}
	}
	// SetExclusive or SetRate asked for the device otherwise.
	if moved.Load() {
		return errMoved
	}
	// The default output changing moves a shared queue with it. The device
	// the output has to itself is never the default: it plays on until
	// it goes, as unplugged.
	if d.hog != nil && time.Since(d.checked) > 500*time.Millisecond {
		d.checked = time.Now()
		if !deviceAlive(d.dev) {
			return errMoved
		}
		if d.hog.away == 0 {
			// Where the system moved the default, to move it back from
			// there when the output gives the device up.
			if def := defaultOutput(); def != d.dev {
				d.hog.away = def
			}
		}
	}
	return nil
}

// fail returns err, which closes d, keeping it as hogFault where d had its
// device to itself and the device is still there.
func (d *aqDevice) fail(err error) error {
	if d.hog != nil && deviceAlive(d.dev) {
		hogFault = err
	}
	return err
}

func (d *aqDevice) close() {
	aqCurrent.CompareAndSwap(d, nil)
	audioQueueStop(d.q, true)
	audioQueueDispose(d.q, true)
	if d.hog != nil {
		if moved.Load() {
			// Opening again at once, as at another rate: without a
			// moment in which other apps take it.
			keep(d.hog)
		} else {
			d.hog.giveBack()
		}
		d.hog = nil
	}
}
