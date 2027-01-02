package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The analysis pane of Now Playing takes the whole view, laid out as the
// user asked, after a desktop wallpaper they liked: the cover with a
// record half out from behind it on a card of what plays; under it a card
// of what the music is doing, its two channels' spectrum, a spectrogram
// running by, its loudness over the last half minute, the tempo, the
// channels' levels, balance and width, and the readings; and under both,
// the line being sung. The player measures it (player.Analysis) only
// while the pane shows.
//
// It is laid out at a size of its own, anW across, and scaled to the
// window as one, as the wallpaper is to its screen. All that changes as
// the music plays is painted, never built: building Now Playing again
// takes long enough to drop a frame, as building it every second for the
// clock did (the user, 1.3.7-test.3).

const (
	anW      = 1280 // the composition's least width, at scale 1
	anWMost  = 1560 // and its widest, in a wide window
	anH      = 1036 // and height, the lyrics included
	anCover  = 396  // the cover's side
	anInfoY  = 18   // the top card's top, under the cover's
	anInfoH  = 360
	anCardY  = 421 // the analysis card's top
	anCardH  = 420 // taller for a third row of readings (1.3.7-test.6)
	anLyricY = 898 // the lyrics' top
	anTextX  = 615 // where the top card's text starts
	anLX     = 43  // where the analysis card's left column starts
	// anLoudY and anLoudH are where the loudness row sits in the card, and
	// how tall it is: the momentary meter and the graph beside it.
	anLoudY = 324
	anLoudH = 76
)

// anCols are where the composition, W wide, has its parts: how wide the
// top card's text is, where the analysis card's right column starts, and
// how wide its left column is. The right column keeps its width; the
// rest grows with W.
func anCols(W float32) (textW, rc, lw float32) {
	rc = W - 361
	return W - anTextX - 56, rc, rc - 48 - anLX
}

// anView is what the pane shows, eased and kept from frame to frame.
type anView struct {
	stepped time.Time

	l, r, pkL, pkR [player.AnBands]float32 // the bands, eased, and their peaks
	lvL, lvR       float32                 // the channels' levels, 0 to 1
	holdL, holdR   float32                 // their peaks, held
	holdLAt        time.Time
	holdRAt        time.Time
	bal, wid       float32
	low, mid, high float32
	bright         float32
	corr           float32
	peakBand       int
	peakHz         float32
	live           bool      // measured lately
	liveAt         time.Time // when last

	// The loudness, ten times a second for 30 s: as shown, and linear,
	// for the dynamic range.
	loud, loudLin [300]float32
	loudN, loudI  int
	loudAt        time.Time
	// The momentary meter: the reading to follow, the bar that follows it on
	// every frame, and where it peaked.
	lufsAt     time.Time
	loudNow    float64
	loudNowOK  bool
	loudTarget float32
	loudShown  float32
	loudPeak   float32
	dr         float32

	// What the player measures besides, read five times a second, for the
	// numbers to be read: the loudness, momentary and short-term, in LUFS,
	// and the short-term's last 30 s; the peak of the last moment and of
	// the song so far, and how often it reached full scale; the song's
	// loudness as a whole and how evening it out changes it; and the key,
	// how sure, over how much of the song. of is the song these are of.
	readAt             time.Time
	lufsM, lufsS       float64
	lufsOK             bool
	peak, peakSong     float32
	clips              int
	clipAt             time.Time
	songLUFS, songGain float64
	songOK             bool
	key                string
	keySure            float32
	of                 music.TrackKey
	// paused is 0 playing to 1 paused, eased: paused, all holds as it was,
	// greyed.
	paused float32

	// The tempo the beat follower hears, how clearly, and the beat the dot
	// lights on, fading.
	bpm     float32
	bpmConf float32
	beat    float32
	beatAt  time.Time
	flux    float32 // the low end's rises, on average
	lastLow float32

	// The spectrogram: two canvases, each the last drawn moved a column
	// on, and when it last moved.
	gram   [2]*ui.Canvas
	front  int
	gramAt time.Time

	// The record: its turn, in degrees, how fast it turns, 0 still to 1 at
	// speed, coming up to speed and running down as a turntable's platter
	// does, and when it last turned. It turns in its own drawing, which
	// asks for its frames: turned only in the card's, it moved only when
	// the whole window was painted, a few times a second (the user,
	// 1.3.7-test.5).
	turn  float64
	spin  float32
	recAt time.Time
	// labels are the record's labels, each a cover cut round, drawn once:
	// turning, a label is an image under a turn, with no clip, which the
	// GPU draws; a clip under a turn falls to the CPU, which dropped frames
	// as the record turned (the user, 1.3.7-test.4). Two, for the sleeve
	// going as another song comes keeps its own.
	labels [2]anLabel

	// The sleeve, the cover with its record: the song it holds, where it
	// is in the play order, and where it goes as another comes, as the
	// cover in the lyrics' view does; outAt is when the new song's record
	// began to come out of its sleeve, zero when out.
	sleeveTrack music.TrackKey
	sleeveAt    int
	outAt       time.Time
}

// anLabel is a record's label: the cover of, cut round in canvas, and
// when it was last drawn.
type anLabel struct {
	canvas *ui.Canvas
	of     *ui.Bitmap
	used   time.Time
}

// anGramW is how many columns the spectrogram keeps.
const anGramW = 220

// drop lets go of the canvases the card drew with: hidden, it holds them for
// nothing, and each is drawn again for what it shows then.
func (v *anView) drop() {
	v.labels = [2]anLabel{}
	v.gram, v.front, v.gramAt = [2]*ui.Canvas{}, 0, time.Time{}
}

// A new song's record comes out of its sleeve: it waits anOutWait, the
// sleeve coming in, then slides out in anOut, from anTuck further left,
// where the cover hides it whole.
const (
	anOutWait = 220 * time.Millisecond
	anOut     = 620 * time.Millisecond
	anTuck    = 165
)

// anSleeveKey and anWhatKey are the keys of the sleeve and of what plays,
// each a song's own, for another song's to come in as it goes.
type (
	anSleeveKey struct{ track music.TrackKey }
	anWhatKey   struct{ track music.TrackKey }
)

// anTextSwap is how what plays fades over to another song's.
var anTextSwap = ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.EaseOut}

// The sleeve, the cover and its record, in the composition: from the
// cover's left to the record's right, the record anRecX into it.
const (
	anSleeveX = 32
	anRecX    = 187
	anRecY    = 22
	anRecD    = 352
)

// step brings v to what plays at now, once a frame.
func (v *anView) step(now time.Time, pl *player.Player) {
	if now == v.stepped {
		return
	}
	dt := float32(now.Sub(v.stepped).Seconds())
	if v.stepped.IsZero() || dt > 0.25 {
		dt = 1.0 / 60
	}
	v.stepped = now
	playing := pl.Playing()
	pk := 1 - expf(-dt*8)
	if playing {
		v.paused -= v.paused * pk
	} else {
		v.paused += (1 - v.paused) * pk
	}
	v.beat = max(0, v.beat-dt*4)
	if cur := pl.Current(); cur != nil && cur.Key() != v.of {
		// Another song: what was of the last one goes.
		v.of = cur.Key()
		v.peakSong, v.clips, v.key, v.keySure, v.songOK = 0, 0, "", 0, false
		v.bpm, v.bpmConf, v.beat = 0, 0, 0
		v.readAt = time.Time{}
	}
	if !playing {
		// Paused, all stays as it was, rather than falling away: still,
		// and greyed, it says so.
		return
	}
	an, ok := pl.Analysis()
	if ok {
		v.live, v.liveAt = true, now
	} else if now.Sub(v.liveAt) > 400*time.Millisecond {
		v.live = false
	}
	up, down := 1-expf(-dt*24), 1-expf(-dt*7)
	ease := func(x *float32, to float32) {
		k := down
		if to > *x {
			k = up
		}
		*x += (to - *x) * k
	}
	var sumL, sumR, diff, wsum, top float32
	var low, mid, high float32
	topI := -1
	for i := range player.AnBands {
		var a, b float32
		if ok {
			a, b = an.L[i], an.R[i]
		}
		ease(&v.l[i], a)
		ease(&v.r[i], b)
		v.pkL[i] = max(v.l[i], v.pkL[i]-dt*0.35)
		v.pkR[i] = max(v.r[i], v.pkR[i]-dt*0.35)
		sumL += v.l[i]
		sumR += v.r[i]
		diff += abs32(v.l[i] - v.r[i])
		mono := (v.l[i] + v.r[i]) / 2
		if mono > top {
			top, topI = mono, i
		}
		wsum += mono * float32(i)
		switch {
		case i < 12:
			low += mono
		case i < 36:
			mid += mono
		default:
			high += mono
		}
	}
	level := func(rms float32) float32 {
		if rms <= 0 {
			return 0
		}
		return clamp01((20*float32(math.Log10(float64(rms))) + 54) / 60)
	}
	var tl, tr float32
	if ok {
		tl, tr = level(an.RmsL), level(an.RmsR)
	}
	ease(&v.lvL, tl)
	ease(&v.lvR, tr)
	hold := func(lv float32, h *float32, at *time.Time) {
		if lv >= *h {
			*h, *at = lv, now
		} else if now.Sub(*at) > 900*time.Millisecond {
			*h = max(lv, *h-dt*0.5)
		}
	}
	hold(v.lvL, &v.holdL, &v.holdLAt)
	hold(v.lvR, &v.holdR, &v.holdRAt)
	s := 1 - expf(-dt*6)
	tot := sumL + sumR
	bal, wid, bright := float32(0), float32(0), float32(0)
	if tot > 0.05 {
		bal = (sumR - sumL) / tot
		wid = clamp01(diff / tot * 2.5)
		bright = clamp01(wsum / (tot / 2) / 40)
	}
	v.bal += (bal - v.bal) * s
	v.wid += (wid - v.wid) * s
	v.bright += (bright - v.bright) * s
	v.low += (clamp01(low/12*1.25) - v.low) * s
	v.mid += (clamp01(mid/24*1.4) - v.mid) * s
	v.high += (clamp01(high/28*1.7) - v.high) * s
	corr := float32(0)
	if ok {
		corr = an.Corr
	}
	v.corr += (corr - v.corr) * s
	v.peakBand = -1
	if top > 0.04 {
		v.peakBand = topI
		v.peakHz = pl.AnalysisBandHz(topI)
	}
	// A beat where no tempo is heard: the low end rising well beyond how it
	// has been rising.
	if ok && v.bpm == 0 {
		rise := max(0, an.Low-v.lastLow)
		v.lastLow = an.Low
		v.flux += (rise - v.flux) * 0.05
		if rise > v.flux*1.8+0.03 && now.Sub(v.beatAt) > 220*time.Millisecond {
			v.beat, v.beatAt = 1, now
		}
	}
	if now.Sub(v.readAt) >= 200*time.Millisecond {
		v.readAt = now
		v.lufsM, v.lufsS, v.lufsOK = pl.AnalysisLoudness()
		v.peak = pl.AnalysisPeak(0.3)
		v.peakSong = max(v.peakSong, v.peak)
		if v.peak >= anFull && now.Sub(v.clipAt) > 500*time.Millisecond {
			v.clips++
			v.clipAt = now
		}
		v.songLUFS, v.songGain, v.songOK = pl.TrackLoudness()
		if ch, secs := pl.AnalysisChroma(); secs >= 8 {
			v.key, v.keySure = keyOf(ch)
		}
	}
	// The momentary loudness, thirty times a second: more often than the
	// graph's tenth of a second, so that the meter up its left has something
	// to follow on every frame. The numbers keep their five a second above, so
	// that they can be read.
	if now.Sub(v.lufsAt) >= 33*time.Millisecond {
		v.lufsAt = now
		if m, _, ok := pl.AnalysisLoudness(); ok {
			v.loudNow, v.loudNowOK = m, true
			v.loudTarget = lufsShown(m)
		} else {
			v.loudNowOK = false
		}
	}
	// Its bar rises at once and falls slowly, on every frame.
	k := 1 - float32(math.Exp(-float64(dt)*45))
	if v.loudShown > v.loudTarget {
		k = 1 - float32(math.Exp(-float64(dt)*9))
	}
	v.loudShown += (v.loudTarget - v.loudShown) * k
	if v.loudShown > v.loudPeak {
		v.loudPeak = v.loudShown
	} else {
		v.loudPeak = max(v.loudPeak-dt*0.12, v.loudShown)
	}
	if now.Sub(v.loudAt) >= 100*time.Millisecond {
		v.loudAt = now
		rms := float32(0)
		if ok {
			rms = (an.RmsL + an.RmsR) / 2
		}
		shown := (v.lvL + v.lvR) / 2
		if v.loudNowOK {
			shown = lufsShown(v.loudNow)
		}
		v.loud[v.loudI], v.loudLin[v.loudI] = shown, rms
		v.loudI = (v.loudI + 1) % len(v.loud)
		v.loudN = min(v.loudN+1, len(v.loud))
		v.dr = dynamicRange(v.loudLin[:], v.loudI, v.loudN)
	}
	// The tempo the beat follower hears, held as its vote holds it.
	if bpm, conf, ok := pl.AnalysisBPM(); ok {
		v.bpm, v.bpmConf = float32(bpm), float32(conf)
	} else if !v.live && now.Sub(v.liveAt) > 20*time.Second {
		v.bpm, v.bpmConf = 0, 0
	}
	// The dot lights on the beats the follower heard, as they are heard: they
	// are found where the sound is decoded, about a second ahead.
	if since, ok := pl.AnalysisSinceBeat(); ok && v.bpm > 0 {
		v.beat = max(v.beat, 1-float32(since.Seconds())*4)
	}
}

// moving reports whether anything in the pane still moves.
func (v *anView) moving(playing bool) bool {
	// Paused, all holds: it moves only while greying.
	return playing || v.beat > 0 || v.paused < 0.995
}

func expf(x float32) float32 { return float32(math.Exp(float64(x))) }

// dynamicRange is how far, in dB, the loudest of the last 10 s of ring
// (of n, the next at i) stands above their mean; 0 while there is too
// little to tell.
// anFull is a peak at full scale, 0 dBFS, as decoded: over it, what was
// mastered clips.
const anFull = 0.999

// lufsShown places a loudness on the graph of the last 30 s: -30 LUFS at
// its foot, -4 at its top, where music is.
func lufsShown(lufs float64) float32 { return clamp01(float32((lufs + 30) / 26)) }

// The tonics as a key's name spells them.
var (
	majorNames = [12]string{"C", "D♭", "D", "E♭", "E", "F", "F♯", "G", "A♭", "A", "B♭", "B"}
	minorNames = [12]string{"C", "C♯", "D", "E♭", "E", "F", "F♯", "G", "G♯", "A", "B♭", "B"}
)

// keyOf names the key the pitch classes chroma, C first, are likeliest
// in, as player.KeyOf finds it, and how sure: by how much it beat the next
// likeliest.
func keyOf(chroma [12]float32) (name string, sure float32) {
	var ch [12]float64
	for c, v := range chroma {
		ch[c] = float64(v)
	}
	tonic, major, best, next := player.KeyOf(ch)
	if tonic < 0 || best < 0.3 {
		return "", 0
	}
	if major {
		return majorNames[tonic] + " 大调", float32(best - next)
	}
	return minorNames[tonic] + " 小调", float32(best - next)
}

func dynamicRange(ring []float32, i, n int) float32 {
	k := min(n, 100)
	var peak, sum float32
	for j := 1; j <= k; j++ {
		x := ring[(i-j+len(ring))%len(ring)]
		peak = max(peak, x)
		sum += x
	}
	mean := sum / float32(max(k, 1))
	if k < 30 || mean < 0.003 {
		return 0
	}
	return 20 * float32(math.Log10(float64(peak/mean)))
}

// anTightH is how tall the composition is without the line being sung
// under its cards (anLyricY on).
const anTightH = anCardY + anCardH + 16

// analysisScale is how large the composition is set in a view w×h with
// top taken: as large as fits, a little larger than its own size at most;
// and how tall it is. Short of room, under anTight, it leaves the line
// being sung out (the lyrics' view has it) and grows into the room that
// leaves (#98: the smallest window, 880×580, set it at 0.43).
func analysisScale(w, h, top float32) (s, tall float32) {
	fit := func(tall float32) float32 { return max(0.4, min(1.1, (w-72)/anW, (h-top-24)/tall)) }
	if s = fit(anH); s >= anTight {
		return s, anH
	}
	return fit(anTightH), anTightH
}

// anTight is the scale under which the composition leaves the lyrics out.
const anTight = 0.62

// anFloor is how small, as a share of its own size, type and buttons go at
// scale s, set larger than the rest so as to be read and pressed: 0.85 of
// it in a window of some size, less in the smallest, as what they stand in
// has shrunk with s. At 0.85 still, the readings' names and the meters'
// ran into each other at 0.43 (#98).
func anFloor(s float32) float32 { return min(0.85, 1.4*s) }

// analysisPane fills Now Playing with the analysis of tr playing; calm,
// its buttons fade.
func (a *app) analysisPane(tr func() *music.Track, accent func() style.Color, w, h func() float32, calm func() float32) {
	top := topBar() + npTabsHeight + 16
	// What the composition is built for: it is made anew as this changes,
	// and only then.
	type layout struct {
		s, tall, W   float32
		glass, frost bool
	}
	by(func() layout {
		s, tall := analysisScale(w(), h(), top)
		// Set by the height, it takes the width the window has to spare.
		return layout{s, tall, max(anW, min(anWMost, (w()-96)/s)),
			a.settings.glassIn(sceneAnalysis), a.settings.frosted(sceneAnalysis)}
	}, func(l layout) {
		a.analysisView(tr, accent, calm, l.s, l.tall, l.W,
			func() float32 { return (w() - l.W*l.s) / 2 },
			func() float32 { return top + max(0, (h()-top-l.tall*l.s)/2) })
	})
}

// analysisView is the composition of analysisPane at scale s, tall high and
// W wide, its corner at x0, y0.
func (a *app) analysisView(tr func() *music.Track, accent func() style.Color, calm func() float32, s, tall, W float32, x0, y0 func() float32) {
	pl := a.pl
	fl := anFloor(s)
	textW, _, _ := anCols(W)
	st := &a.an
	S := func(v float32) float32 { return v * s }
	at := func(x, y, w, h float32) style.Attr {
		return style.Of(style.Position(style.Absolute), style.Left(S(x)), style.Top(S(y)), style.Width(S(w)), style.Height(S(h)))
	}
	// The progress's row: the buttons, the time, the bar, the time. The
	// buttons' rings and the times' type go no smaller than they are read
	// and pressed at, so in a small window they take more than their share,
	// and the bar what is left: the next button lay over the time (#998).
	icon := max(25*fl, S(25))
	prevW, playW := icon*0.85+16, icon*1.15+16 // as roundButton has them
	rowEnd := S(anTextX + textW)
	timeX := S(anTextX) + max(S(150), 2*prevW+playW+2*S(2)-8)
	timeW := 58 * max(fl, s)
	ui.Box().Key("an").Style(style.Position(style.Absolute), style.Left(x0), style.Top(y0), style.Width(S(W)), style.Height(S(tall))).Children(func() {
		// The top card, the record half out of its sleeve over it, the cover.
		info := ui.Box().Key("an-info").Style(at(0, anInfoY, W, anInfoH))
		glazed := a.anSurface(info, s, S(anInfoH))
		info.Draw(func(p *ui.Painter, r ui.Rect) {
			st.step(p.Now(), pl)
			if !glazed {
				anCard(p, r, s)
			}
			// The times either side of the progress, and the little
			// spectrum under it.
			clockAt := func(x float32, d time.Duration, right bool) {
				t := spanOf(clock(d), max(13*fl, S(13)), white.Alpha(0.6), style.FontWeight(500), style.FontFeatures("tnum"))
				tw, th := winPainter{p}.MeasureText(timeW, t)
				if right {
					x -= tw
				}
				// On the buttons' middle, however tall the font's lines are.
				p.RichText(x, r.Y+S(262)-th/2, timeW, t)
			}
			clockAt(r.X+timeX, pl.Position(), false)
			clockAt(r.X+rowEnd, pl.Duration(), true)
			anMiniSpectrum(p, ui.Rect{X: r.X + S(anTextX), Y: r.Y + S(298), W: S(textW), H: S(40)}, st, s)
			if pl.Playing() {
				// The clock again when its second turns.
				p.RepaintAfter(time.Second - pl.Position()%time.Second)
			}
		})
		redrawn(info, func() { pl.Playing(); accent() })

		// Another song: the sleeve before goes off the way the play order
		// went, the new one comes in from the other side, as the cover in
		// the lyrics' view, and its record comes out of it; what plays
		// fades over.
		id := func() music.TrackKey { return tr().Key() }
		var dir float32
		var sleeve ui.Element
		follow(id, func(key, _ music.TrackKey) {
			order, at := pl.PlayOrder()
			dir = 0
			if st.sleeveTrack != key && st.sleeveTrack != (music.TrackKey{}) && sleeve.Valid() {
				dir = float32(stepDir(st.sleeveAt, at, len(order)))
				// The one going leaves this way.
				sleeve.Style(style.Exit(style.Opacity(0), style.X(-dir*S(anCover)*0.5), style.Scale(0.92)))
				if !ui.Untrack(ui.Current().Preferences).ReduceMotion {
					st.outAt = ui.Current().Now()
				}
			}
			st.sleeveTrack, st.sleeveAt = key, at
		})
		// The sleeves have a parent of their own, and what plays too: the
		// one going goes under its siblings, which would be the card's
		// glass, blurring it as it went.
		ui.Box().Key("an-sleeves").Style(at(anSleeveX, 0, anRecX+anRecD, anCover)).Children(func() {
			by(id, func(key music.TrackKey) {
				// Its own song's cover, from the moment it comes until it is
				// gone: the one the backdrop shows is the last song's until this
				// one's has loaded. The sleeve going draws its record as it was,
				// still.
				own := staying(tr)
				pic := a.picture(coverOf{
					url:   func() string { return own().Album.ImageURL },
					px:    just(600),
					same:  func() any { return a.trackCoverKey(own()) },
					small: 120,
				})
				going := func() bool { return key != st.sleeveTrack }
				sleeve = ui.Box().Style(at(0, 0, anRecX+anRecD, anCover),
					ui.Animate(&ui.Transition{Animation: coverSlide, Opacity: true, Pose: true, Colors: true}),
					style.Exit(style.Opacity(0), style.Scale(0.92)))
				if dir != 0 {
					sleeve.Style(style.Enter(style.Opacity(0), style.X(dir*S(anCover)*0.5), style.Scale(0.92)))
				}
				sleeve.Children(func() {
					record := ui.Box().Key("an-record").Style(at(anRecX, anRecY, anRecD, anRecD))
					record.Draw(func(p *ui.Painter, r ui.Rect) {
						st.record(p, r, ui.Untrack(pic.Get), pl.Playing(), going(), s)
					})
					cover := ui.Box().Key("an-cover").Style(at(0, 0, anCover, anCover)).Label("专辑封面")
					cover.Draw(func(p *ui.Painter, r ui.Rect) {
						bmp := ui.Untrack(pic.Get)
						p.Shadow(r, S(22), 0, S(16), S(40), 0, style.RGBA(0, 0, 0, 0.42))
						if bmp == nil {
							p.Fill(r, white.Alpha(0.08), S(22))
							return
						}
						p.Clip(r, S(22), func() { p.Image(bmp, r, ui.Cover) })
					})
					reads := func() { pic.Get(); pl.Playing() }
					redrawn(record, reads)
					redrawn(cover, reads)
				})
			})
		})
		// What plays.
		ui.Box().Key("an-whats").Style(style.Position(style.Absolute), style.Left(S(anTextX)), style.Top(S(anInfoY+46)), style.Width(S(textW))).Children(func() {
			by(id, func(music.TrackKey) {
				t := ui.Untrack(tr)
				enter := style.Enter(style.Opacity(0))
				if dir != 0 {
					enter = style.Enter(style.Opacity(0), style.Y(S(12)))
				}
				ui.Column().Style(style.Width(S(textW)), style.Gap(S(6)), ui.Animate(&ui.Transition{Animation: anTextSwap, Opacity: true, Pose: true}),
					enter, style.Exit(style.Opacity(0))).Children(func() {
					ui.Row().Style(style.Gap(S(8)), style.Align(style.Center)).Children(func() {
						bars := ui.Box().Style(style.Width(S(12)), style.Height(S(12)))
						bars.Draw(func(p *ui.Painter, r ui.Rect) {
							// Three bars, the mark of something playing.
							for i, hh := range [3]float32{0.55, 1, 0.75} {
								bw := r.W / 5
								p.Fill(ui.Rect{X: r.X + float32(i)*bw*2, Y: r.Y + r.H*(1-hh), W: bw, H: r.H * hh}, accent(), 0)
							}
						})
						redrawn(bars, func() { accent() })
						ui.Text("正在播放").Style(style.FontSize(max(13*fl, S(13))), style.FontWeight(700), style.LetterSpacing(S(2)), style.TextColor(white.Alpha(0.6)))
						// Where it plays from, at the row's right: its format,
						// level, rate and bits, its bit rate, and how loud it is
						// as a whole.
						source := ui.Box().Key("an-source").Style(style.Grow(1), style.Height(S(24))).Label("音源信息")
						source.Draw(func(p *ui.Painter, r ui.Rect) { a.anSource(p, r, s) })
						redrawn(source, func() { a.anSourceChips() })
					})
					ui.Text(t.Name).Style(style.FontSize(S(40)), style.FontWeight(800), style.SingleLine(true), style.Margin(S(14), 0, S(4), 0))
					a.artistLinks(tr, white.Alpha(0.85), white).Style(style.FontSize(S(22)), style.SingleLine(true))
					if t.Album.Name != "" {
						ui.Text(t.Album.Name).Style(style.FontSize(S(16)), style.TextColor(white.Alpha(0.5)), style.SingleLine(true))
					}
				})
			})
		})
		// The buttons: the song before, play, the next. Calm, they fade, as
		// Now Playing's controls do; the progress stays.
		transport := ui.Row().Key("an-transport").Style(style.Position(style.Absolute), style.Left(S(anTextX)-8), style.Top(S(anInfoY+262)-icon), style.Height(2*icon),
			style.Gap(S(2)), style.Align(style.Center), ui.LiveOpacity(func() float32 { return 1 - npCalmFade(calm()) }))
		transport.Children(func() {
			iconButton(iconPrev, icon*0.85, white.Alpha(0.85), "上一首").Key("an-prev").OnClick(pl.Prev)
			playButton(pl.Playing, icon*1.15, white).Key("an-play").OnClick(pl.TogglePlay)
			iconButton(iconNext, icon*0.85, white.Alpha(0.85), "下一首").Key("an-next").OnClick(pl.Next)
		})
		calmed := now(calm)
		ui.Effect(func() { transport.PassThrough(npCalmFade(calmed()) > 0.5) })
		// Where it is: a bar to seek on, between the times painted on the
		// card, in the middle of its box, as the buttons are of theirs.
		ui.Box().Key("an-progress").Style(style.Position(style.Absolute), style.Left(timeX+timeW), style.Top(S(anInfoY+262-8)), style.Width(rowEnd-timeX-2*timeW), style.Height(S(16)), style.Justify(style.Center)).Children(func() {
			a.scrubber(&a.anScrub, just(white.Alpha(0.2)), accent, just(style.Transparent), S(3)).Key("an-scrub")
		})
		// The analysis.
		card := ui.Box().Key("an-card").Style(at(0, anCardY, W, anCardH))
		cardGlazed := a.anSurface(card, s, S(anCardH))
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			st.step(now, pl)
			if !cardGlazed {
				anCard(p, r, s)
			}
			a.anDraw(p, r, s, W, accent(), now)
			if st.moving(pl.Playing()) {
				p.AnimationFrameRate(60)
			}
		})
		redrawn(card, func() { pl.Playing(); accent() })
		card.Children(func() { anHints(s, W) })
		// The line being sung, where there is room for it.
		if tall < anH {
			return
		}
		ui.Box().Key("an-lyrics").Style(at(48, anLyricY, W-96, anH-anLyricY)).PassThrough(true).Children(func() {
			a.anLyrics(s)
		})
	})
}

// anSurface glazes e, a card of the composition at scale s whose shorter
// side is basis, as the listener chose (settings.AnalysisFrost): in the
// liquid glass of the panes, as clear and bending as theirs, or in frosted;
// and reports whether it did. With no glass (界面玻璃 off, saving power,
// the desktop asking for opaque), the card paints its own (anCard).
func (a *app) anSurface(e ui.Element, s, basis float32) bool {
	if !a.settings.glassIn(sceneAnalysis) {
		return false
	}
	e.Style(style.Radius(34*s), style.Shadow(style.BoxShadow{Y: 18 * s, Blur: 48 * s, Color: style.RGBA(0, 0, 0, 0.22)}))
	if a.settings.frosted(sceneAnalysis) {
		e.Material(glass.Glass{Tint: style.RGBA(255, 255, 255, 0.07), Basis: basis}).Style(style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)))
	} else {
		e.MaterialFunc(func() ui.Material { return a.paneGlass(true, basis, sceneAnalysis) })
	}
	return true
}

// anCard paints a card of the composition at scale s: frosted glass, lit
// along its top.
func anCard(p *ui.Painter, r ui.Rect, s float32) {
	rad := 34 * s
	p.Shadow(r, rad, 0, 18*s, 48*s, 0, style.RGBA(0, 0, 0, 0.22))
	p.Fill(r, white.Alpha(0.085), rad)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: white.Alpha(0.07), At: 0}, {Color: white.Alpha(0), At: 0.5},
	}}, rad)
	p.Border(r, white.Alpha(0.14), 1, rad)
}

// record paints the record in r, its label the cover, bmp, at scale s,
// turning while playing, coming out of its sleeve as v has it. going, it
// is the record of the sleeve going as another comes, still as it was.
func (v *anView) record(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, playing, going bool, s float32) {
	now := p.Now()
	moving := false
	if !going {
		if now != v.recAt {
			dt := float32(now.Sub(v.recAt).Seconds())
			if v.recAt.IsZero() || dt > 0.25 {
				dt = 1.0 / 60
			}
			v.recAt = now
			to := float32(0)
			if playing {
				to = 1
			}
			// Up to speed in about half a second, run down in a little
			// more, as a platter's weight has it.
			k := 1 - expf(-dt*6)
			if to < v.spin {
				k = 1 - expf(-dt*3.5)
			}
			v.spin += (to - v.spin) * k
			if abs32(to-v.spin) < 0.002 {
				v.spin = to
			}
			// A turn every 1.8 s at speed, as a record at 33⅓.
			v.turn = math.Mod(v.turn+float64(dt*200*v.spin), 360)
		}
		moving = v.spin > 0
		if !v.outAt.IsZero() {
			k := clamp01(float32(now.Sub(v.outAt)-anOutWait) / float32(anOut))
			if k >= 1 {
				v.outAt = time.Time{}
			} else {
				r.X -= (1 - easeOutCubic(k)) * anTuck * s
				moving = true
			}
		}
	}
	if moving {
		// Its own frames: nothing else here paints it again.
		p.AnimationFrameRate(60)
	}
	R := r.W / 2
	cx, cy := r.X+R, r.Y+R
	p.Shadow(r, R, 0, R*0.04, R*0.12, 0, style.RGBA(0, 0, 0, 0.45))
	p.Fill(r, style.RGB(16, 16, 18), R)
	// The grooves.
	for i := range 14 {
		rr := R * (0.42 + 0.56*float32(i)/14)
		g := ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}
		p.Border(g, white.Alpha(0.035+0.02*float32(i%3)), 1, rr)
	}
	// Its sheen, which stays as the record turns under it.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 30, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.08), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.06), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, R)
	lr := R * 0.36
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	if bmp == nil {
		p.Fill(label, white.Alpha(0.3), lr)
	} else {
		lb := v.labelFor(p, bmp, now)
		p.Transform(ui.Rotation(float32(v.turn)).Around(cx, cy), func() {
			p.ImageRegion(lb.Bitmap(), ui.Rect{}, label, ui.ImageOptions{})
		})
	}
	hole := R * 0.035
	p.Fill(ui.Rect{X: cx - hole, Y: cy - hole, W: 2 * hole, H: 2 * hole}, style.RGB(12, 12, 14), hole)
}

// labelFor returns the label of bmp, cut round once, where nothing turns,
// in the label drawn least lately if none is bmp's yet.
func (v *anView) labelFor(p *ui.Painter, bmp *ui.Bitmap, now time.Time) *ui.Canvas {
	i := -1
	for j := range v.labels {
		if v.labels[j].canvas != nil && v.labels[j].of == bmp {
			i = j
		}
	}
	if i < 0 {
		i = 0
		if v.labels[1].used.Before(v.labels[0].used) {
			i = 1
		}
		lb := &v.labels[i]
		if lb.canvas == nil {
			lb.canvas = ui.NewCanvas(anLabelPx, anLabelPx)
		}
		lb.of = bmp
		lb.canvas.Draw(p, func(cp *ui.Painter) {
			box := ui.Rect{W: anLabelPx, H: anLabelPx}
			cp.Clip(box, anLabelPx/2, func() { cp.Image(bmp, box, ui.Cover) })
		})
	}
	v.labels[i].used = now
	return v.labels[i].canvas
}

// anLabelPx is how many pixels across the record's label is drawn at.
const anLabelPx = 320

// anMiniSpectrum paints the little spectrum under the progress: a dot
// where a band is quiet, a bar as tall as it is loud.
func anMiniSpectrum(p *ui.Painter, r ui.Rect, v *anView, s float32) {
	const n = 56
	slot := r.W / n
	dot := 2.4 * s
	for i := range n {
		b := i * player.AnBands / n
		lv := (v.l[b] + v.r[b]) / 2
		lv = clamp01(lv * lv * 1.6)
		x := r.X + float32(i)*slot + (slot-dot)/2
		h := max(dot, r.H*lv)
		p.Fill(ui.Rect{X: x, Y: r.Y + r.H - h, W: dot, H: h}, white.Alpha(0.45+0.45*lv), dot/2)
	}
}

// anDraw paints the analysis card's insides in r, the card, at scale s.
func (a *app) anDraw(p *ui.Painter, r ui.Rect, s, W float32, accent style.Color, now time.Time) {
	v := &a.an
	_, anRC, anLW := anCols(W)
	S := func(x float32) float32 { return x * s }
	// Small type keeps a size it can be read at, however small the rest.
	small := func(size float32) float32 { return max(size*anFloor(s), S(size)) }
	label := func(x, y float32, t string) {
		p.RichText(r.X+S(x), r.Y+S(y), S(400), spanOf(t, small(12.5), white.Alpha(0.6), style.FontWeight(700), style.LetterSpacing(S(1.5))))
	}
	right := func(x, y float32, t string, size float32, weight int, color style.Color, spacing float32) {
		sp := spanOf(t, size, color, style.FontWeight(weight), style.LetterSpacing(spacing), style.FontFeatures("tnum"))
		w, _ := winPainter{p}.MeasureText(S(600), sp)
		p.RichText(r.X+S(x)-w, r.Y+S(y), S(600), sp)
	}
	note := func(x, y float32, t string) { right(x, y, t, small(11.5), 600, white.Alpha(0.5), S(1)) }
	tiny := func(x, y float32, t string, align float32) {
		sp := spanOf(t, small(10), white.Alpha(0.42), style.FontWeight(600), style.FontFeatures("tnum"))
		w, _ := winPainter{p}.MeasureText(S(200), sp)
		p.RichText(x-w*align, y, S(200), sp)
	}
	lr := anLX + anLW // the left column's right edge

	// The stereo spectrum: the left up, the right down, each band's peak
	// held over it, and the loudest band marked along the top; under it,
	// where the frequencies are.
	label(anLX, 32, "立体声频谱")
	note(lr, 34, "左 ▲ · 右 ▼")
	sp := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(62), W: S(anLW), H: S(112)}
	mid := sp.Y + sp.H/2
	slot := sp.W / player.AnBands
	bw := max(1, slot*0.56)
	cap := max(1, S(2))
	maxH := sp.H/2 - cap - 1
	p.Fill(ui.Rect{X: sp.X, Y: mid, W: sp.W, H: 1}, white.Alpha(0.2), 0)
	shape := func(x float32) float32 { return float32(math.Pow(float64(clamp01(x)), 1.3)) }
	for i := range player.AnBands {
		x := sp.X + float32(i)*slot + (slot-bw)/2
		l, rr := shape(v.l[i]), shape(v.r[i])
		hl, hr := max(1, l*maxH), max(1, rr*maxH)
		p.Fill(ui.Rect{X: x, Y: mid - hl, W: bw, H: hl}, white.Alpha(0.3+0.6*l), 0)
		p.Fill(ui.Rect{X: x, Y: mid + 1, W: bw, H: hr}, white.Alpha(0.2+0.5*rr), 0)
		if pl := shape(v.pkL[i]) * maxH; pl > 2 {
			p.Fill(ui.Rect{X: x, Y: mid - pl - cap - 1, W: bw, H: cap}, accent, 0)
		}
		if pr := shape(v.pkR[i]) * maxH; pr > 2 {
			p.Fill(ui.Rect{X: x, Y: mid + 2 + pr, W: bw, H: cap}, accent.Alpha(0.75), 0)
		}
	}
	if v.peakBand >= 0 {
		p.Fill(ui.Rect{X: sp.X + float32(v.peakBand)*slot, Y: sp.Y - S(6), W: max(2, slot), H: max(2, S(2))}, accent, 0)
	}
	for _, f := range anTicks {
		x := sp.X + sp.W*anPitch(f.hz)
		p.Fill(ui.Rect{X: x, Y: sp.Y + sp.H + S(2), W: 1, H: S(4)}, white.Alpha(0.3), 0)
		tiny(x, sp.Y+sp.H+S(7), f.name, 0.5)
	}

	// The spectrogram, running by: the low bands at its foot, where they
	// are along its right.
	label(anLX, 210, "频谱瀑布")
	note(lr, 212, "近 6 秒")
	gr := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(234), W: S(anLW), H: S(50)}
	a.anGram(p, now, accent)
	p.Fill(gr, white.Alpha(0.04), S(8))
	if g := v.gram[v.front]; g != nil {
		p.Clip(gr, S(8), func() { p.ImageRegion(g.Bitmap(), ui.Rect{}, gr, ui.ImageOptions{}) })
	}
	for _, f := range anTicks {
		if f.hz != 100 && f.hz != 1000 && f.hz != 10000 {
			continue
		}
		y := gr.Y + gr.H*(1-anPitch(f.hz))
		p.Fill(ui.Rect{X: gr.X + gr.W - S(4), Y: y, W: S(4), H: 1}, white.Alpha(0.35), 0)
		tiny(gr.X+gr.W-S(7), y-small(10)*0.65, f.name, 1)
	}

	// The loudness of the last 30 s, short-term, in LUFS, and the song's
	// as a whole, dashed; faint lines every 10 LU.
	label(anLX, 300, "响度")
	loudNote := "瞬时 LUFS · 近 30 秒"
	if v.songOK {
		loudNote += fmt.Sprintf(" · 整首 %.1f", v.songLUFS)
	}
	note(lr, 302, loudNote)
	// The momentary loudness as a meter up the graph's left, as tall as it: the
	// bar follows what plays, and a line holds where it peaked.
	const meterW = 8
	mg := ui.Rect{X: r.X + S(anLX), Y: r.Y + S(anLoudY), W: S(meterW), H: S(anLoudH)}
	p.Fill(mg, white.Alpha(0.07), S(3))
	if up := mg.H * v.loudShown; up > 0 {
		p.Fill(ui.Rect{X: mg.X, Y: mg.Y + mg.H - up, W: mg.W, H: up}, accent.Alpha(0.9), S(3))
	}
	if v.loudPeak > 0 {
		py := mg.Y + mg.H*(1-v.loudPeak)
		p.Fill(ui.Rect{X: mg.X - S(2), Y: py, W: mg.W + S(4), H: max(1, S(2))}, accent, 0)
	}
	lg := ui.Rect{X: r.X + S(anLX+meterW+8), Y: r.Y + S(anLoudY), W: S(anLW - meterW - 8), H: S(anLoudH)}
	p.Fill(lg, white.Alpha(0.04), S(8))
	pad := lg.H * 0.08
	yOf := func(lv float32) float32 { return lg.Y + pad + (1-lv)*(lg.H-2*pad) }
	for _, l := range []float64{-10, -20} {
		y := yOf(lufsShown(l))
		p.Fill(ui.Rect{X: lg.X + S(26), Y: y, W: lg.W - S(26), H: 1}, white.Alpha(0.07), 0)
		tiny(lg.X+S(6), y-small(10)*0.65, fmt.Sprint(l), 0)
	}
	if v.loudN >= 2 {
		n := len(v.loud)
		step := lg.W / float32(n-1)
		var line, area ui.Path
		x0 := lg.X + float32(n-v.loudN)*step
		var sum float32
		for i := range v.loudN {
			lv := v.loud[(v.loudI-v.loudN+i+2*n)%n]
			sum += lv
			x, y := x0+float32(i)*step, yOf(lv)
			if i == 0 {
				line.MoveTo(x, y)
				area.MoveTo(x, lg.Y+lg.H)
			}
			line.LineTo(x, y)
			area.LineTo(x, y)
		}
		area.LineTo(lg.X+lg.W, lg.Y+lg.H).Close()
		p.Clip(lg, S(8), func() {
			p.FillPath(&area, white.Alpha(0.12))
			p.StrokePath(&line, max(1, S(1.4)), white.Alpha(0.85))
		})
		mean := sum / float32(v.loudN)
		if v.songOK {
			mean = lufsShown(v.songLUFS)
		}
		ay := yOf(mean)
		for dx := float32(0); dx < lg.W; dx += S(8) {
			p.Fill(ui.Rect{X: lg.X + dx, Y: ay, W: S(4), H: 1}, accent, 0)
		}
	}

	// The tempo, a beat lighting as it comes; the key beside it.
	label(anRC, 32, "速度")
	dot := S(8)
	p.Fill(ui.Rect{X: r.X + S(anRC+44), Y: r.Y + S(36), W: dot, H: dot}, accent.Alpha(0.2+0.8*v.beat), dot/2)
	measuring := spanOf("测量中", small(16), white.Alpha(0.5), style.FontWeight(500))
	if v.bpm > 0 {
		bp := spanOf(fmt.Sprint(int(v.bpm+0.5)), S(40), white, style.FontWeight(300), style.FontFeatures("tnum"))
		bw, _ := winPainter{p}.MeasureText(S(300), bp)
		p.RichText(r.X+S(anRC), r.Y+S(52), S(300), bp)
		p.RichText(r.X+S(anRC)+bw+S(6), r.Y+S(76), S(80), spanOf("BPM", small(11.5), white.Alpha(0.5), style.FontWeight(600), style.LetterSpacing(S(1))))
		// How sure, as the key says it: at the top of its column.
		sure := "把握低"
		switch {
		case v.bpmConf > 0.5:
			sure = "把握高"
		case v.bpmConf > 0.25:
			sure = "把握中"
		}
		note(anRC+165-24, 34, sure)
	} else {
		p.RichText(r.X+S(anRC), r.Y+S(66), S(300), measuring)
	}
	kx := anRC + 165
	label(kx, 32, "调性")
	if v.key != "" {
		p.RichText(r.X+S(kx), r.Y+S(56), S(200), spanOf(v.key, S(30), white, style.FontWeight(400)))
		sure := "把握低"
		switch {
		case v.keySure > 0.12:
			sure = "把握高"
		case v.keySure > 0.05:
			sure = "把握中"
		}
		note(W-41, 34, sure)
	} else {
		p.RichText(r.X+S(kx), r.Y+S(66), S(200), measuring)
	}

	// The channels' levels, their peaks held; the balance; the width.
	meter := func(y float32, name string, fill, at float32, hold float32) {
		label(anRC, y-10, name)
		bar := ui.Rect{X: r.X + S(anRC+65), Y: r.Y + S(y), W: S(W - 41 - anRC - 65), H: max(2, S(4))}
		p.Fill(bar, white.Alpha(0.14), bar.H/2)
		if fill >= 0 {
			p.Fill(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W * clamp01(fill), H: bar.H}, white.Alpha(0.85), bar.H/2)
		}
		if hold > 0.01 {
			p.Fill(ui.Rect{X: bar.X + bar.W*clamp01(hold)*0.99, Y: bar.Y - S(3), W: max(1, S(2)), H: bar.H + S(6)}, accent, 0)
		}
		if at >= 0 {
			d := S(10)
			p.Fill(ui.Rect{X: bar.X + bar.W*at - d/2, Y: bar.Y + bar.H/2 - d/2, W: d, H: d}, accent, d/2)
		}
		if name == "平衡" {
			p.Fill(ui.Rect{X: bar.X + bar.W/2, Y: bar.Y - S(3), W: 1, H: bar.H + S(6)}, white.Alpha(0.35), 0)
		}
	}
	for i, m := range anMeters {
		y := float32(anMeterY + anMeterGap*i)
		switch i {
		case 0:
			meter(y, m.name, v.lvL, -1, v.holdL)
		case 1:
			meter(y, m.name, v.lvR, -1, v.holdR)
		case 2:
			meter(y, m.name, -1, 0.5+max(-1, min(1, v.bal*2.5))*0.46, 0)
		case 3:
			meter(y, m.name, v.wid, -1, 0)
		}
	}

	// The readings, three rows of four: the loudness and the peaks; the
	// bands and how bright; the dynamics, how alike the channels are, the
	// loudest band and the time left.
	vals := a.anReadings()
	for i, rd := range anReads {
		col, row := i%4, i/4
		x := anRC + anReadX[col]
		y := float32(anReadY + anReadGap*row)
		val := vals[i]
		p.RichText(r.X+S(x), r.Y+S(y), S(120), spanOf(val, S(22), white, style.FontWeight(500), style.FontFeatures("tnum")))
		if i == anReadPeak && v.peak >= anFull && now.Sub(v.clipAt) < 2*time.Second {
			// It reached full scale just now: a red light by it.
			vw, _ := winPainter{p}.MeasureText(S(120), spanOf(val, S(22), white, style.FontWeight(500), style.FontFeatures("tnum")))
			d := S(7)
			p.Fill(ui.Rect{X: r.X + S(x) + vw + S(4), Y: r.Y + S(y+4), W: d, H: d}, style.Hex("#ff453a"), d/2)
		}
		p.RichText(r.X+S(x), r.Y+S(y+28), S(120), spanOf(rd.name, small(11.5), white.Alpha(0.55), style.FontWeight(600)))
	}

	// Paused, it all holds, greyed, and says so.
	if k := v.paused; k > 0.01 {
		p.Fill(r, style.RGBA(18, 18, 22, 0.42*k), S(34))
		pill := spanOf("已暂停", small(12.5), white.Alpha(0.9*k), style.FontWeight(700), style.LetterSpacing(S(1)))
		pw, ph := winPainter{p}.MeasureText(S(200), pill)
		b := ui.Rect{X: r.X + r.W/2 - pw/2 - S(12), Y: r.Y + S(14), W: pw + S(24), H: ph + S(8)}
		p.Fill(b, white.Alpha(0.14*k), b.H/2)
		p.RichText(b.X+S(12), b.Y+S(4), S(200), pill)
	}
}

// anTick is a frequency marked on the spectra.
type anTick struct {
	hz   float64
	name string
}

var anTicks = []anTick{{50, "50"}, {100, "100"}, {200, "200"}, {500, "500"}, {1000, "1k"}, {2000, "2k"}, {5000, "5k"}, {10000, "10k"}}

// anPitch is where hz is along the analysis's bands, 0 at 30 Hz to 1 at
// 16 kHz, evenly in pitch, as player.Analysis spaces them.
func anPitch(hz float64) float32 {
	return float32(math.Log(hz/30) / math.Log(16000.0/30))
}

// anHint is something the analysis shows, and what it is, said when the
// pointer rests on it, for a listener who does not know the word.
type anHint struct{ name, hint string }

// The meters of the right column, from anMeterY a gap apart.
const (
	anMeterY   = 128
	anMeterGap = 26
)

var anMeters = []anHint{
	{"左", "左声道此刻的电平，竖线是刚才的峰值"},
	{"右", "右声道此刻的电平，竖线是刚才的峰值"},
	{"平衡", "左右哪边更响：圆点偏左是左声道更响，在中线上是一样响"},
	{"宽度", "立体声有多宽：0 是单声道，越大左右两边差得越多"},
}

// The readings, in rows from anReadY, at anReadX across the right column;
// anReadPeak is the peak's.
const (
	anReadY    = 236
	anReadGap  = 60
	anReadPeak = 2
)

var anReadX = [4]float32{0, 82, 165, 247}

var anReads = []anHint{
	{"短期响度", "最近 3 秒的响度，按 EBU R128 标准测量；流媒体上的歌大多在 -14 左右"},
	{"瞬时响度", "最近 0.4 秒的响度（LUFS），跟着每一拍起伏"},
	{"峰值 dB", "最近 0.3 秒里最大的采样值；0 是满幅，到了 0 就可能削波失真，旁边会亮红点"},
	{"削波", "这首歌到现在有几次达到满幅（0 dBFS），次数越多越可能听到失真"},
	{"低频", "约 100 Hz 以下（鼓、贝斯）的能量"},
	{"中频", "约 100 Hz 到 1 kHz（人声、大部分乐器）的能量"},
	{"高频", "约 1 kHz 以上（镲片、齿音、空气感）的能量"},
	{"亮度", "声音的重心偏高还是偏低，越大听起来越明亮"},
	{"动态 dB", "近 30 秒里响的地方和轻的地方差多少 dB，越大起伏越大，压缩得越狠越小"},
	{"相关", "左右声道有多像：1 是完全一样（单声道），0 是毫不相关，负数说明相位相反"},
	{"主频 Hz", "此刻最响的频率"},
	{"剩余", "这首歌还剩多久"},
}

// anReadings are the readings' values, as anReads names them, "--" for
// what is not measured.
func (a *app) anReadings() [12]string {
	v := &a.an
	var out [12]string
	for i := range out {
		out[i] = "--"
	}
	if v.lufsOK {
		out[0], out[1] = fmt.Sprintf("%.1f", v.lufsS), fmt.Sprintf("%.1f", v.lufsM)
	}
	if v.peak > 0 {
		out[2] = fmt.Sprintf("%.1f", min(0, 20*math.Log10(float64(v.peak))))
	}
	if v.live || v.peakSong > 0 {
		out[3] = fmt.Sprint(v.clips)
	}
	pct := func(x float32) string { return fmt.Sprint(int(x*100 + 0.5)) }
	out[4], out[5], out[6], out[7] = pct(v.low), pct(v.mid), pct(v.high), pct(v.bright)
	if v.dr > 0 {
		out[8] = fmt.Sprintf("%.1f", v.dr)
	}
	if v.live {
		out[9] = fmt.Sprintf("%.2f", v.corr)
	}
	if v.peakBand >= 0 && v.peakHz > 0 {
		if v.peakHz >= 1000 {
			out[10] = fmt.Sprintf("%.1fk", v.peakHz/1000)
		} else {
			out[10] = fmt.Sprint(int(v.peakHz + 0.5))
		}
	}
	if d := a.pl.Duration(); d > 0 {
		out[11] = "-" + clock(d-a.pl.Position())
	}
	return out
}

// anHints puts boxes over what the analysis card paints, in the card r
// wide at scale s, W the composition's width, each saying what it is when
// the pointer rests on it.
func anHints(s, W float32) {
	_, rc, lw := anCols(W)
	box := func(key string, x, y, w, h float32, hint string) {
		ui.Box().Key(key).Style(style.Position(style.Absolute), style.Left(x*s), style.Top(y*s), style.Width(w*s), style.Height(h*s)).Tooltip(hint)
	}
	box("an-h-spec", anLX, 26, lw, 168, "立体声频谱：每根柱子是一段频率，向上是左声道、向下是右声道，横线是刚才的峰值，左边低音、右边高音")
	box("an-h-gram", anLX, 204, lw, 84, "频谱瀑布：最近 6 秒的频谱从右往左流过，越亮越响，下面低音、上面高音")
	box("an-h-loud", anLX, 294, lw, 100, "响度：最近 30 秒的瞬时响度（LUFS），左边一条是当下的响度，虚线是整首歌的响度")
	box("an-h-bpm", rc, 26, 150, 80, "速度：每分钟多少拍，从各个频段的节奏里听出来，圆点随拍子闪")
	box("an-h-key", rc+165, 26, 150, 80, "调性：从各个音出现得多少推测的调；转调、无调性或鼓为主的音乐会不准")
	for i, m := range anMeters {
		box("an-h-m"+m.name, rc, float32(anMeterY+anMeterGap*i)-14, W-41-rc, 24, m.hint)
	}
	for i, rd := range anReads {
		box("an-h-r"+rd.name, rc+anReadX[i%4], float32(anReadY+anReadGap*(i/4)), 78, 46, rd.hint)
	}
}

// anGram moves the spectrogram on a column when the music has moved on,
// the new column the bands as they are, colored from accent, faint where
// quiet, to white where loud.
func (a *app) anGram(p *ui.Painter, now time.Time, accent style.Color) {
	v := &a.an
	if v.gram[0] == nil {
		v.gram[0], v.gram[1] = ui.NewCanvas(anGramW, player.AnBands), ui.NewCanvas(anGramW, player.AnBands)
	}
	// Paused, it stands still, as all of the card does.
	if now.Sub(v.gramAt) < 28*time.Millisecond || !v.live && v.lvL+v.lvR < 0.01 || !a.pl.Playing() {
		return
	}
	v.gramAt = now
	back, front := v.gram[1-v.front], v.gram[v.front]
	back.Draw(p, func(cp *ui.Painter) {
		cp.ImageRegion(front.Bitmap(), ui.Rect{X: 1, W: anGramW - 1, H: player.AnBands}, ui.Rect{W: anGramW - 1, H: player.AnBands}, ui.ImageOptions{})
		for y := range player.AnBands {
			b := player.AnBands - 1 - y
			lv := float32(math.Pow(float64(clamp01((v.l[b]+v.r[b])/2)), 1.8))
			if lv < 0.02 {
				continue
			}
			cp.Fill(ui.Rect{X: anGramW - 1, Y: float32(y), W: 1, H: 1}, accent.Mix(white, lv).Alpha(min(1, lv*1.2)), 0)
		}
	})
	v.front = 1 - v.front
}

// anLyrics shows, under the cards, at scale s, the line sung and under it
// what 原文下方 asks for or the next line, as the mini window does: the new
// line rises into place as the one before rises away.
func (a *app) anLyrics(s float32) {
	l := here()
	lines := func() (main, next string, cur int, all []lyrics.Line) {
		all, loaded := a.shownLyrics()
		cur = -1
		switch {
		case len(all) == 0:
			if loaded {
				main = a.noLyricsText()
			}
		case !lyrics.IsPlain(all):
			main, next, cur = a.lyricPair(all)
		}
		return
	}
	// Read again when the next line comes.
	due := func() (time.Duration, bool) {
		_, _, cur, all := lines()
		if all == nil || lyrics.IsPlain(all) || cur+1 >= len(all) || !a.pl.Playing() {
			return 0, false
		}
		return all[cur+1].At - a.lyricPos(), true
	}
	tick := ticking(func() time.Duration { d, _ := due(); return d }, func() bool { _, on := due(); return on })
	main := now(func() string { tick(); m, _, _, _ := lines(); return m })
	next := now(func() string { tick(); _, n, _, _ := lines(); return n })
	a.nLyricLines(l, main, next, just(36*s), 4*s, 8*s, true)
}

// anLevels name NetEase's levels as its app does.
var anLevels = map[string]string{
	"standard": "标准", "higher": "较高", "exhigh": "极高", "lossless": "无损", "hires": "Hi-Res",
	"jyeffect": "高清环绕声", "sky": "沉浸环绕声", "dolby": "杜比全景声", "jymaster": "超清母带",
}

// anSourceChips are what is known of where tr plays from, a chip each, and
// whether more is to come (the stream loading, the loudness measured).
func (a *app) anSourceChips() (chips []string, more bool) {
	pl := a.pl
	st := pl.Stream()
	if st == nil {
		return nil, true
	}
	kind := strings.ToUpper(st.Type)
	if kind == "" && st.Path != "" {
		kind = strings.ToUpper(strings.TrimPrefix(filepath.Ext(st.Path), "."))
	}
	if kind != "" {
		chips = append(chips, kind)
	}
	rate, bits := pl.SourceFormat()
	// What the badge under the progress says, where it says anything.
	if l := qualityTier(st, rate, bits); l != "" {
		chips = append(chips, l)
	} else if l := anLevels[st.Level]; l != "" && (!music.Lossless(st.Level) || st.Path == "") {
		chips = append(chips, l)
	} else if st.Path != "" {
		chips = append(chips, "本地文件")
	}
	switch {
	case bits == 1 && rate > 0:
		chips = append(chips, fmt.Sprintf("DSD%d", int(math.Round(float64(rate)/44100))))
	case rate > 0:
		hz := strconv.FormatFloat(float64(rate)/1000, 'f', -1, 64) + " kHz"
		if bits > 0 {
			hz += fmt.Sprintf(" · %d bit", bits)
		}
		chips = append(chips, hz)
	default:
		more = true
	}
	if d := pl.Duration().Seconds(); st.Size > 0 && d > 1 {
		chips = append(chips, fmt.Sprintf("%d kbps", int(float64(st.Size)*8/d/1000+0.5)))
	}
	if lufs, gain, ok := pl.TrackLoudness(); ok {
		t := fmt.Sprintf("整首 %.1f LUFS", lufs)
		if math.Abs(gain) >= 0.05 {
			t += fmt.Sprintf(" · 均衡 %+.1f dB", gain)
		}
		chips = append(chips, t)
	} else {
		more = true
	}
	return chips, more
}

// anSource paints where what plays comes from, as chips at the right of
// r, at scale s, as many as fit.
func (a *app) anSource(p *ui.Painter, r ui.Rect, s float32) {
	chips, more := a.anSourceChips()
	if more {
		// Asked again until all is known.
		p.RepaintAfter(time.Second)
	}
	gap := 6 * s
	spans := make([]ui.Span, 0, len(chips))
	var ws []float32
	total := -gap
	th := float32(0)
	for _, t := range chips {
		sp := spanOf(t, max(12.5*anFloor(s), 12.5*s), white.Alpha(0.78), style.FontWeight(600), style.FontFeatures("tnum"))
		tw, h := winPainter{p}.MeasureText(r.W, sp)
		if total+gap+tw+16*s > r.W {
			break
		}
		total += gap + tw + 16*s
		spans, ws, th = append(spans, sp), append(ws, tw+16*s), h
	}
	x := r.X + r.W - total
	for i, sp := range spans {
		b := ui.Rect{X: x, Y: r.Y + (r.H-th-8*s)/2, W: ws[i], H: th + 8*s}
		p.Fill(b, white.Alpha(0.1), 6*s)
		p.RichText(b.X+8*s, b.Y+4*s, r.W, sp)
		x += b.W + gap
	}
}
