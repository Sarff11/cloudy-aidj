package app

import (
	"math"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// Left to itself, Go collects an idle heap only every two minutes, and
// gives the pages it frees back to Windows slowly, keeping a heap's worth
// more than it uses; the renderer frees a canvas's texture only once the
// canvas is collected. So what a page or a view took stays counted
// against the app long after it goes. debug.FreeOSMemory collects at once
// and hands the free pages back: the app calls it when it is quiet.
const (
	// releaseDelay is how long after a heavy view goes (Now Playing
	// closed, the desk lyrics or the mini player shut) that the memory
	// goes back: past the frames that let go of it, and late enough that
	// turning it on and off again in quick turns pays once.
	releaseDelay = 1500 * time.Millisecond
	// hiddenDelay is how long after the window hides or minimizes: past
	// the two seconds after which its renderer frees its frame.
	hiddenDelay = 2500 * time.Millisecond
	// blurDelay is how long after the window loses the focus to another.
	blurDelay = 3 * time.Second
	// pageDelay is how long after the last change of page, browsing having
	// stopped there.
	pageDelay = 5 * time.Second
	// startDelay is how long after the app started: past the first page's
	// covers and the plugins' loading.
	startDelay = 6 * time.Second
	// quietEvery is how often the app looks whether memory it no longer
	// uses has piled up without any of the above: what starting took, some
	// 80 MB, what opening Now Playing did, and what it leaves behind when
	// it plays for hours. A look takes microseconds.
	quietEvery = 2 * time.Second
	// quietGap and eventGap are how long after memory last went back that
	// such a look, or a blur or page change, may send it back again.
	quietGap = 15 * time.Second
	eventGap = 15 * time.Second
	// quietWorth and eventWorth are the least memory that sending back
	// takes, for a look or for a blur or page change to do it. A look's is
	// more than the garbage Go lets pile up between two collections of the
	// heap in use, some 16 MB with SetGCPercent(40).
	quietWorth = 24 << 20
	eventWorth = 16 << 20
)

// memRelease is when memory last went back, and the release on its way.
type memRelease struct {
	t       *time.Timer
	pending bool
	worth   uint64 // the least memory the release on its way needs to get back; 0, any
	last    time.Time
	count   int // how many times memory went back, for the mem scene
}

// releaseSoon gives back the memory of a view just gone, once
// releaseDelay passes with no other release asked for. Call it on the
// main thread, as all of these.
func (a *app) releaseSoon() { a.releaseAfter(releaseDelay, 0) }

// releaseAfter gives back the memory the app no longer uses, once d
// passes with no other release asked for, if at least worth bytes of it
// would go (any for 0) and, unless worth is 0, eventGap passed since it
// last went back.
func (a *app) releaseAfter(d time.Duration, worth uint64) {
	m := &a.mem
	if m.pending {
		m.worth = min(m.worth, worth)
	} else {
		m.pending, m.worth = true, worth
	}
	if a.win == nil {
		// No window, no main thread to run it on: as in tests.
		return
	}
	if m.t == nil {
		m.t = time.AfterFunc(d, func() { mygo.RunOnMain(a.releaseDue) })
	} else {
		m.t.Reset(d)
	}
}

// releaseDue runs the release on its way, when its time comes.
func (a *app) releaseDue() {
	m := &a.mem
	if !m.pending {
		return
	}
	if a.npMoving() {
		// Opening or closing Now Playing allocates as it goes: once it
		// stops.
		if m.t != nil {
			m.t.Reset(time.Second)
		}
		return
	}
	m.pending = false
	if m.worth > 0 && (time.Since(m.last) < eventGap || reclaimable() < m.worth) {
		return
	}
	a.freeOSMemory()
}

// quietCheck gives back the memory piled up, unused, when quietEvery
// finds quietWorth of it quietGap after it last went back.
func (a *app) quietCheck() {
	m := &a.mem
	if m.pending || a.npMoving() || time.Since(m.last) < quietGap || reclaimable() < quietWorth {
		return
	}
	a.freeOSMemory()
}

// watchQuiet has quietCheck look every quietEvery for as long as the app
// runs.
func (a *app) watchQuiet() {
	go func() {
		time.Sleep(startDelay)
		mygo.RunOnMain(func() { a.releaseAfter(0, 0) })
		for range time.Tick(quietEvery) {
			raiseLimit()
			mygo.RunOnMain(a.perf.look)
			if reclaimable() >= quietWorth {
				mygo.RunOnMain(a.quietCheck)
			}
		}
	}()
}

// releaseHidden lets go of what a hidden window has no use for, then gives
// the memory back: hidden to the tray, the covers asked for least recently
// beyond hiddenArtLimit too, and what the window drew (releaseViews), as it
// may stay hidden for hours. Minimized, it keeps them: it is often back
// soon.
func (a *app) releaseHidden(tray bool) {
	if tray {
		a.art.setHidden(true)
		a.releaseViews()
	}
	a.trimPageCaches()
	a.trimAutoCache()
	a.releaseAfter(hiddenDelay, 0)
}

// releaseViews lets go of what the window drew, each of it drawn again for
// what it shows when it is back: the backdrop Now Playing paints, the
// record's label and spectrogram, the window a theme change keeps for its
// reveal, the pictures 换景 and 尺素 made, and the gallery's previews, a
// megabyte each.
func (a *app) releaseViews() {
	a.scene.plan, a.scene.sprites, a.chisu = nil, sceneSprites{}, nil
	a.backdropCache = backdropCache{}
	a.an.drop()
	if r := a.reveal; r != nil && !r.applied.IsZero() {
		// The theme changed already: the reveal of a window out of sight
		// is over. One not yet applied stays, to apply it.
		a.reveal, r.old = nil, nil
	}
	clear(a.pageGallery.thumbs)
	clear(a.pageGallery.thumbSeen)
}

// hiddenArtLimit is how many bytes of covers the cache keeps while the
// window is hidden to the tray.
const hiddenArtLimit = 8 << 20

// setHidden keeps the tray budget in effect even for covers that finish
// loading after the window has gone away.
func (c *artCache) setHidden(hidden bool) {
	c.limit = artLimit
	if hidden {
		c.limit = hiddenArtLimit
		if c.size > c.limit {
			c.trim(c.limit)
		}
	}
}

// npMoving reports whether Now Playing is opening or closing.
func (a *app) npMoving() bool { return a.npAt() > 0.001 && a.npAt() < 0.999 }

func (a *app) freeOSMemory() {
	a.mem.last = time.Now()
	a.mem.count++
	// Off the main thread: collecting takes a few milliseconds that the
	// window's frames need not wait for.
	go func() {
		debug.FreeOSMemory()
		a.perf.event("memory given back")
		if objects, _, free, ok := heapNow(); ok {
			heapKept.Store(objects + free)
			limitGarbage()
		}
	}()
}

// garbageRoom is how far Go's memory grows past what it held after the last
// release before Go collects more often than SetGCPercent has it: pages
// opened one after the other leave a few dozen covers' pixels each, and
// would double it.
const garbageRoom = 48 << 20

// limitGarbage sets Go's memory limit garbageRoom above what it holds now.
func limitGarbage() { debug.SetMemoryLimit(int64(goMemory()) + garbageRoom) }

// raiseLimit sets the limit anew once memory in use, as of the last
// collection, comes within half of garbageRoom of it, as with a playlist
// of thousands: Go would collect all the time to stay below it.
func raiseLimit() {
	limit := debug.SetMemoryLimit(-1)
	if limit == math.MaxInt64 {
		return // not set yet
	}
	objects, live, free, ok := heapNow()
	if !ok {
		return
	}
	inUse := goMemory() - min(free, goMemory())
	if objects > live {
		inUse -= min(objects-live, inUse)
	}
	if int64(inUse)+garbageRoom/2 > limit {
		debug.SetMemoryLimit(int64(inUse) + garbageRoom)
	}
}

// goMemory is how many bytes Go holds of the system, as its memory limit
// counts them.
func goMemory() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 || s[1].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64() - s[1].Value.Uint64()
}

// heapKept is how many bytes the heap held right after memory last went
// back, 0 before it first did.
var heapKept atomic.Uint64

// reclaimable is about how many bytes of the heap a collection would free
// and give back: the garbage made since the last one, and the pages freed
// that Go still holds. What was in use at the last collection and no
// longer is, as when it came amid starting, does not show in those: the
// heap's growth since memory last went back tells, should it be more. One
// that grew for good is found out by the next release, once.
func reclaimable() uint64 {
	objects, live, free, ok := heapNow()
	if !ok {
		return 0
	}
	var garbage, grown uint64
	if objects > live {
		garbage = objects - live
	}
	if kept := heapKept.Load(); objects+free > kept {
		grown = objects + free - kept
	}
	return max(garbage+free, grown)
}

// heapNow is how many bytes the heap's objects take, how many of them were
// in use at the last collection, and how many it holds free.
func heapNow() (objects, live, free uint64, ok bool) {
	s := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(s)
	for _, x := range s {
		if x.Value.Kind() != metrics.KindUint64 {
			return 0, 0, 0, false
		}
	}
	return s[0].Value.Uint64(), s[1].Value.Uint64(), s[2].Value.Uint64(), true
}
