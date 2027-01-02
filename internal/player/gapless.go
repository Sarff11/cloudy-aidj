package player

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/local"
	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// preloadLead is how long before a track's end the next one starts
// loading: its address, the first of its audio, its lyrics and cover, so
// that it plays the moment this one ends.
const preloadLead = 20 * time.Second

// A preload is the next track, loading while this one plays. Each of its
// parts closes its channel once in; whoever takes it from Player.pre owns
// its stream.
type preload struct {
	at     int
	ref    music.Ref
	track  music.Track
	level  string
	cancel context.CancelFunc

	audio   chan struct{}
	info    *Stream
	s       stream
	djIntro *djVoicePCM
	djGen   uint64
	err     error

	words *lyricsLoad

	art      chan struct{}
	cover    []byte
	coverErr error

	// How the song begins, measured for a smart transition into it, known
	// once started closes; starting ends as the preload is taken or
	// dropped.
	started      chan struct{}
	start        songStart
	startOK      bool
	stems        *stemJob
	starting     context.Context
	stopStarting context.CancelFunc
}

// stopMeasure stops measuring how the song begins, if it is.
func (n *preload) stopMeasure() {
	if n.stopStarting != nil {
		n.stopStarting()
	}
}

// ready reports whether the preload's audio is in.
func (n *preload) ready() bool {
	select {
	case <-n.audio:
		return true
	default:
		return false
	}
}

// discard stops the preload, and closes its stream once it opened.
func (n *preload) discard() {
	n.cancel()
	n.words.abandon()
	n.stopMeasure()
	go func() {
		<-n.audio
		if n.s != nil {
			n.s.Close()
		}
	}()
}

// startPreload loads the track at order[at] for what follows.
func (p *Player) startPreload(at int) {
	t := p.queue[p.order[at]]
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	n := &preload{at: at, ref: t.Ref(), track: t, level: p.level(t), cancel: cancel,
		audio: make(chan struct{}), words: p.startLyrics(t), art: make(chan struct{}), started: make(chan struct{})}
	n.starting, n.stopStarting = context.WithCancel(context.Background())
	p.pre = n
	n.djGen = p.djGen
	wantIntro := p.wantIntroFor(t)
	if p.smart() && !wantIntro {
		go n.measureStart(p.Beats, p.Stems)
	} else {
		close(n.started)
	}
	go func() {
		defer close(n.audio)
		defer cancel()
		n.info, n.s, n.djIntro, n.err = p.openWithDJIntro(ctx, t, n.level, wantIntro)
	}()
	go func() {
		defer close(n.art)
		n.cover, n.coverErr = p.fetchCover(t)
	}()
}

// takePreload returns the preload of the track at order[at], as level,
// played from its start, and drops any other (or one whose background
// download already failed).
func (p *Player) takePreload(at int, level string, from time.Duration, retries int) *preload {
	n := p.pre
	p.pre = nil
	if n == nil {
		return nil
	}
	if n.at == at && at >= 0 && at < len(p.order) && p.queue[p.order[at]].Ref() == n.ref &&
		n.level == level && from == 0 && retries == 0 {
		if n.ready() && n.err == nil && n.s != nil {
			if dl, _ := n.s.source(); dl != nil && dl.errSnapshot() != nil {
				n.discard()
				return nil
			}
		}
		n.stopMeasure()
		return n
	}
	n.discard()
	return nil
}

func (p *Player) level(t music.Track) string {
	if p.Quality != nil {
		return p.Quality(t.Source)
	}
	return "exhigh"
}

// A lyricsLoad is a track's lyrics on their way, in lines once done closes.
type lyricsLoad struct {
	done   chan struct{}
	lines  []lyrics.Line
	failed bool // none, as the source could not be reached: not none it has

	stop     chan struct{} // closed once no one waits for them
	stopOnce sync.Once
}

// abandon stops asking again for lyrics no one waits for any more: of a
// song skipped, or of a preload dropped. Offline, skipping through songs
// left each one's retries going for 22 s.
func (l *lyricsLoad) abandon() {
	if l != nil && l.stop != nil {
		l.stopOnce.Do(func() { close(l.stop) })
	}
}

// abandoned reports whether no one waits for the lyrics any more.
func (l *lyricsLoad) abandoned() bool {
	select {
	case <-l.stop:
		return true
	default:
		return false
	}
}

func (p *Player) startLyrics(t music.Track) *lyricsLoad {
	l := &lyricsLoad{done: make(chan struct{}), stop: make(chan struct{})}
	go func() {
		defer close(l.done)
		// A failed fetch is asked again a few times before it is given up
		// on, and then it says so: never 纯音乐 for a song that has words
		// (#545).
		var err error
	tries:
		for i := 0; ; i++ {
			l.lines, err = p.fetchLyrics(t)
			if !lyricsRetryable(err) || len(l.lines) > 0 || i == len(lyricsRetry) {
				break
			}
			select {
			case <-time.After(lyricsRetry[i]):
			case <-l.stop:
				break tries
			}
		}
		l.failed = lyricsRetryable(err) && len(l.lines) == 0
	}()
	return l
}

// lyricsRetryable reports whether lyrics that failed with err may come if
// asked again: not from a source that has none to give, isn't installed,
// or wants a sign-in, whose songs show as having no words, as before.
func lyricsRetryable(err error) bool {
	return err != nil && !errors.Is(err, music.ErrUnsupported) && !noSource(err) &&
		!errors.Is(err, music.ErrUnavailable) && !errors.Is(err, music.ErrSignIn)
}

// lyricsRetry are the waits before a failed lyrics fetch is tried again.
var lyricsRetry = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

// setLyrics publishes a result on the main thread. Reloading identical
// lines keeps their revision. Only words timed by the source count.
func (p *Player) setLyrics(lines []lyrics.Line, failed bool) {
	sameLine := func(a, b lyrics.Line) bool {
		return a.At == b.At && a.End == b.End && a.Text == b.Text && a.Translation == b.Translation &&
			a.Roman == b.Roman && a.Timed == b.Timed && (!a.Timed || slices.Equal(a.Words, b.Words))
	}
	if !p.lyricsLoaded || p.lyricsFailed != failed || !slices.EqualFunc(p.lyrics, lines, sameLine) {
		p.lyricsRevision++
	}
	p.lyrics, p.lyricsLoaded, p.lyricsFailed = lines, true, failed
}

// showLyrics shows the lyrics of t, what plays, as from has them, then ones
// sung word by word in their place if another source has them: unless t
// plays no more, or its lyrics are asked for again meanwhile.
func (p *Player) showLyrics(t music.Track, from *lyricsLoad) {
	if p.lyricsWait != from {
		p.lyricsWait.abandon()
		p.lyricsWait = from
	}
	p.lyricsGen++
	gen, load := p.gen, p.lyricsGen
	show := func(lines []lyrics.Line, failed, tell bool) {
		p.post(func() {
			if gen != p.gen || load != p.lyricsGen {
				return
			}
			p.setLyrics(lines, failed)
			if tell && p.Changed != nil {
				p.Changed()
			}
		})
	}
	again := p.lyricsLoaded
	shown := false
	select {
	case <-from.done:
		// What a preload has in already shows at once.
		p.setLyrics(from.lines, from.failed)
		shown = true
	default:
	}
	go func() {
		<-from.done
		lines := from.lines
		if !shown {
			show(lines, from.failed, again)
		}
		if from.abandoned() {
			return // skipped meanwhile: no words to look for elsewhere
		}
		if wantsMoreWords(t, lines) || wantsFoundLyrics(t, lines) {
			// Lyrics found of another song or version are left out:
			// their words and NetEase's translations would not agree (#221).
			if more := MoreWords(t); len(more) > 0 && lyrics.Agrees(more, lines) {
				show(lyrics.KeepTranslations(more, lines), false, true)
			}
		}
	}()
}

// ReloadLyrics fetches again the lyrics of what plays, and of what is loaded
// to play next, if changed says so of them: the listener chose lyrics of
// their own for it or put them away.
func (p *Player) ReloadLyrics(changed func(music.Track) bool) {
	if n := p.pre; n != nil && changed(n.track) {
		n.words.abandon()
		n.words = p.startLyrics(n.track)
	}
	if p.track != nil && changed(*p.track) {
		p.showLyrics(*p.track, p.startLyrics(*p.track))
	}
}

// fetchLyrics fetches a track's lyrics, or none, with the error of the
// source when it could not say.
func (p *Player) fetchLyrics(t music.Track) ([]lyrics.Line, error) {
	if p.Media == nil {
		return FetchLyrics(t, nil)
	}
	return FetchLyrics(t, func(t music.Track) (*music.Lyrics, error) {
		ctx, cancel := context.WithTimeout(context.Background(), lyricsTimeout)
		defer cancel()
		return p.Media.Lyrics(music.WithTracks(ctx, t), t.Ref())
	})
}

// lyricsTimeout is how long a source has to give a track's lyrics.
const lyricsTimeout = 5 * time.Second

// FetchLyrics fetches a track's lyrics, as they play and as they are saved:
// those the listener chose for it, before any other. A downloaded song is
// still NetEase's, whose lyrics of gives; a file put in the folder by hand
// has only the .lrc beside it, if any, or those written into it, which is
// also what a downloaded song falls back to offline, or when NetEase has
// none. The error is of's, where nothing else has any.
func FetchLyrics(t music.Track, of func(music.Track) (*music.Lyrics, error)) ([]lyrics.Line, error) {
	if lines := ownLyrics(t); len(lines) > 0 {
		return lines, nil
	}
	var err error
	if online(t) && of != nil {
		var got *music.Lyrics
		if got, err = of(t); err == nil {
			if lines := lyrics.FromSource(got); len(lines) > 0 {
				return lines, nil
			}
		}
	}
	if t.LocalPath != "" {
		if b, e := os.ReadFile(strings.TrimSuffix(t.LocalPath, filepath.Ext(t.LocalPath)) + ".lrc"); e == nil {
			if lines := lyrics.FromText(lyrics.Decode(b)); len(lines) > 0 {
				return lines, nil
			}
		}
		// Lyrics a tagging app wrote into the file itself.
		if lines := lyrics.FromText(local.LyricsOf(t.LocalPath)); len(lines) > 0 {
			return lines, nil
		}
	}
	if !online(t) && MatchedLyrics != nil {
		if lines := MatchedLyrics(t); len(lines) > 0 {
			return lines, nil
		}
	}
	return nil, err
}

// MatchedLyrics, if set, finds the words of a song of the listener's own
// that has none at an online source, by its name, artists and length.
var MatchedLyrics func(t music.Track) []lyrics.Line

// OwnLyrics, if set, returns the lyrics the listener chose for t, an .lrc
// file of their own (1.4.0): they go before any other, and are not swapped
// for words found elsewhere. None if none was chosen.
var OwnLyrics func(t music.Track) []lyrics.Line

func ownLyrics(t music.Track) []lyrics.Line {
	if OwnLyrics == nil {
		return nil
	}
	return OwnLyrics(t)
}

// MoreWords, if set, finds word-timed lyrics of t elsewhere, for songs
// NetEase has only line-timed lyrics of; none if it finds none.
var MoreWords func(t music.Track) []lyrics.Line

// wantsMoreWords reports whether lines of t are timed only by line, their
// words running at one pace, and so worth looking for elsewhere.
func wantsMoreWords(t music.Track, lines []lyrics.Line) bool {
	return MoreWords != nil && online(t) && !t.IsEpisode() && len(lines) > 0 && !lyrics.IsPlain(lines) && !anyTimed(lines) && len(ownLyrics(t)) == 0
}

// wantsFoundLyrics reports whether t, a song of the listener's cloud drive
// with no lyrics on NetEase, neither in the catalog nor in the drive, is
// worth looking for elsewhere by its name, artists and length.
func wantsFoundLyrics(t music.Track, lines []lyrics.Line) bool {
	return MoreWords != nil && online(t) && !t.IsEpisode() && len(lines) == 0 && t.HasBadge(music.BadgeCloud)
}

func anyTimed(lines []lyrics.Line) bool {
	for _, l := range lines {
		if l.Timed {
			return true
		}
	}
	return false
}

// CoverSize is how many pixels across the cover the system's media
// controls get is (Windows' SMTC, and the wallpapers and widgets that read
// it): 0 as NetEase keeps it, which may be thousands across.
var CoverSize atomic.Int32

func init() { CoverSize.Store(600) }

// coverURL is where the cover of t for the media controls is, at CoverSize.
func coverURL(t music.Track) string {
	pic := t.Album.ImageURL
	if n := int(CoverSize.Load()); n > 0 {
		return picture.Sized(pic, n)
	}
	return strings.Replace(pic, "http://", "https://", 1)
}

// fetchCover fetches the cover of t for the media controls, no larger than
// CoverSize. Only the image CDN sends that size: a plugin's cover and a
// local file's come whole, as large as they are, and Windows keeps three
// copies of the one it is given beside the app's own: 30 MB and more for a
// PNG of 2048 pixels, shown at a hundred.
func (p *Player) fetchCover(t music.Track) ([]byte, error) {
	b, err := p.fetchWholeCover(t)
	if n := int(CoverSize.Load()); err == nil && n > 0 {
		b, _ = picture.Shrink(b, n)
	}
	return b, err
}

func (p *Player) fetchWholeCover(t music.Track) ([]byte, error) {
	if p.PluginCover != nil {
		if b, err, ok := p.PluginCover(t); ok {
			return b, err
		}
	}
	return fetchCover(t)
}

// coverRetry is how long after a cover would not come it is asked for
// again, each time.
var coverRetry = []time.Duration{2 * time.Second, 5 * time.Second}

// fetchCover fetches a track's cover; tests keep it off the network.
var fetchCover = func(t music.Track) ([]byte, error) {
	return picture.Fetch(coverURL(t))
}

// watchEnd tells nearEnd, while out plays its last stretch, how much of it
// is left, until stop closes done.
func (p *Player) watchEnd(gen int, out *audio.Player, length time.Duration, done chan struct{}) {
	lead := preloadLead + p.crossfade()
	if p.smart() {
		lead = smartLead
		if p.Stems != nil {
			lead += stemLead
		}
		if p.Beats != nil {
			// Its plan wanted before the song ending starts to slide to
			// the next one's tempo, not as the join starts.
			lead += glideLead
		}
	}
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if !out.Playing() {
				continue
			}
			total := out.Duration()
			if total <= 0 {
				total = length
			}
			if total <= 0 {
				continue
			}
			left := total - out.Position()
			if left > lead {
				continue
			}
			p.post(func() {
				if gen == p.gen {
					p.nearEnd(left)
				}
			})
		}
	}()
}

// crossfade is how long songs fade into each other, as the settings say:
// 0 for not at all.
func (p *Player) crossfade() time.Duration {
	if p.Crossfade == nil {
		return 0
	}
	return p.Crossfade()
}

// nearEnd readies what plays next, left before the track playing ends:
// loads it, and as the end comes, fades one into the other.
func (p *Player) nearEnd(left time.Duration) {
	if !p.playing || p.out == nil || p.seeking || p.track == nil {
		return
	}
	at := p.nextPosition()
	if at < 0 || p.StopAfterSong || p.Again() {
		return
	}
	// Pressing Next can wrap to the first song. In order, let the last
	// song finish even if a fade was set up in loop mode.
	if at == 0 && p.repeat == RepeatOff {
		if p.isArmed() {
			p.disarm()
			p.endFade, p.fadeInNext = 0, 0
		}
		if n := p.pre; n != nil {
			p.pre = nil
			n.discard()
		}
		return
	}
	smart := p.smart() && !p.track.IsEpisode() && p.Duration() >= smartLeast
	if p.repeat == RepeatOne {
		if smart {
			p.smartEnd(at)
		}
		return
	}
	next := p.queue[p.order[at]]
	if n := p.pre; n == nil || n.at != at || n.ref != next.Ref() || n.level != p.level(next) {
		if n != nil {
			n.discard()
		}
		p.startPreload(at)
	}
	d := p.crossfade()
	if p.smart() {
		if smart && !next.IsEpisode() && !p.wantIntroFor(next) && next.Length() >= smartLeast && p.smartEnd(at) {
			return
		}
		// Not measured: a plain fade, but within an album.
		d = plainFade
		if nextOnAlbum(p.track, &next) {
			d = 0
		}
	}
	// Episodes and private DJ intro overlays play on as they are. A fade takes
	// at most a quarter of either song, so a short interlude is not half fading;
	// one cut that short is no fade at all, and the songs change as they would.
	if p.track.IsEpisode() || next.IsEpisode() || p.wantIntroFor(next) {
		return
	}
	if d = fadeRoom(d, p.Duration(), next.Length()); d <= 0 {
		return
	}
	if left > d+armLead || p.endFade == p.gen {
		return
	}
	// Its end set to fade out, well before the frames are decoded; the
	// next comes in under it a moment before, lined up on the frame.
	if !p.isArmed() {
		p.arm(p.out.Duration()-d, d, nil)
	}
	if left > d+crossLead {
		return
	}
	p.endFade = p.gen
	if n := p.pre; n.ready() && n.err == nil {
		p.crossTo(at, d, d)
		return
	}
	// The next is not in yet: this one fades out as it ends, as its end
	// is set to, the next in as it starts.
	p.fadeInNext = d
	p.crossNext = nil
}

// How long before a crossing the end of the track playing is set to fade
// out: more than the second the audio player decodes ahead. And how long
// before it the next is loaded to come in: enough to open what was
// preloaded and decode its first frames, which PlayWith then starts on
// the frame planned.
const (
	armLead   = 2500 * time.Millisecond
	crossLead = 500 * time.Millisecond
)

// An armed end is the track playing set to fade out from at, over d, of
// its load gen, shaped as a smart transition's join says, if one is.
type armed struct {
	gen   int
	at, d time.Duration
	join  *shape
	in    *stemPlan // how the next one's stems come in, nil for none
	// A smart join's plan as armed, and the next song it is for: the
	// crossing keeps to it, the next song changed it is let go.
	plan  *transition
	pre   *preload
	known bool // the plan knew where the next song starts
}

// A crossing is a track coming in under another: from the moment that
// one reaches frame of its deck, shaped as join says, if anything does.
type crossing struct {
	with  *audio.Player
	frame int64
	join  *shape
	stems *stemPlan
}

// isArmed reports whether the end of the track playing is set to fade.
func (p *Player) isArmed() bool { return p.armed != nil && p.armed.gen == p.gen }

// arm sets the track playing to go out from at, over d: in power, or as
// the join of a smart transition shapes it, if one does.
func (p *Player) arm(at, d time.Duration, join *shape) {
	dk := p.deck
	if dk == nil {
		return
	}
	m := deckMix{from: dk.frame(at), n: dk.frames(d), gain: powerOut, speed: 1}
	if join != nil {
		// Slid to its speed by the join's start, at heard.
		m.speed, m.glide = join.stretch, dk.frames(join.slid())
	}
	if join != nil && join.stems {
		// The stems hand over; the deck plays whole to the join's end.
		m.gain = stemsOut
	} else if join != nil {
		m.gain = joinOut(join.together)
		m.tones, _ = joinTones(*join)
		if join.echo {
			m.repeat = throwRepeat(bentBeat(join))
		}
	}
	dk.join(m)
	p.armed = &armed{gen: p.gen, at: at, d: d, join: join}
}

// bentBeat is how long a beat of the song ending is as it plays, bent.
func bentBeat(j *shape) time.Duration {
	if j.stretch <= 0 {
		return j.beat
	}
	return time.Duration(float64(j.beat) / j.stretch)
}

// comeIn shapes the deck of a track coming in from frame from, over n, as
// the join of the crossing says, or in power.
func (dk *deck) comeIn(from, n int64, join *shape) {
	m := deckMix{from: from, n: n, gain: powerIn, speed: 1}
	if join != nil && join.stems {
		m.gain = stemsIn
	} else if join != nil {
		m.gain = joinIn(join.together)
		_, m.tones = joinTones(*join)
	}
	dk.join(m)
}

// disarm lets the track playing play on as it is: no end set to fade, no
// beginning fading in.
func (p *Player) disarm() {
	p.armed = nil
	if p.deck != nil {
		p.deck.unshape()
	}
	if p.layer != nil {
		p.layer.use(nil)
	}
}

// A tail is a track faded out on its own, under the next fading in.
type tail struct {
	fade   fader
	out    *audio.Player
	s      stream
	gain   float64 // the track's own, beside the listener's volume
	closed bool
}

// close stops the tail's player and its download, once.
func (t *tail) close() {
	if t.closed {
		return
	}
	t.closed = true
	// Alone again, the track playing cannot pass full scale on its own.
	audio.SetSoftClip(false)
	t.out.Pause()
	s, out := t.s, t.out
	time.AfterFunc(100*time.Millisecond, func() {
		if s != nil {
			dl, _ := s.source()
			dl.Close()
		}
		out.Close()
	})
}

// crossTo plays the track at order[at], loaded, fading in over in, while
// the one playing fades out under it over d.
func (p *Player) crossTo(at int, d, in time.Duration) {
	p.tellListened(true)
	if !p.isArmed() {
		// Late: it fades from the next frame decoded.
		p.arm(p.out.Position(), d, nil)
	}
	a, dk := p.armed, p.deck
	out, s := p.out, p.stream
	level, gain := p.fade.detach()
	own := p.trackGain()
	p.out, p.stream, p.deck, p.armed = nil, nil, nil, nil
	p.fadeInNext = in
	p.crossNext = &crossing{with: out, frame: dk.frame(a.at), join: a.join, stems: a.in}
	p.loadAttempt(at, 0, true, 0, 1, 0)
	// Two songs together may pass full scale where neither does alone.
	audio.SetSoftClip(true)
	t := &tail{out: out, s: s, gain: own}
	t.fade.gain = gain
	t.fade.attach(out, level)
	p.tail = t
	// Its deck takes it down; it goes once that is done, and its echo,
	// if it is thrown into one, has rung out.
	left := a.at + a.d - out.Position() + 200*time.Millisecond
	if j := a.join; j != nil && j.echo {
		left += throwShut + throwRepeats*throwRepeat(bentBeat(j))
	}
	time.AfterFunc(max(left, 0), func() {
		p.post(func() {
			if p.tail == t {
				p.tail = nil
				t.close()
			}
		})
	})
}

// skipFade is how long a song moved on from by hand fades out, and the one
// moved to fades in, where songs go into each other: a moment, not a
// transition, which a press asks to be over.
const skipFade = 800 * time.Millisecond

// skipFades reports whether moving by hand to the track at order[at] fades
// the song playing out under it: both songs, one playing, songs set to go
// into each other.
func (p *Player) skipFades(at int) bool {
	if p.out == nil || !p.playing || !p.out.Playing() || p.track == nil || p.track.IsEpisode() {
		return false
	}
	if p.DJOverlayActive() {
		return false
	}
	if p.crossfade() <= 0 && !p.smart() {
		return false
	}
	if at < 0 || at >= len(p.order) {
		return false
	}
	next := p.queue[p.order[at]]
	if p.wantIntroFor(next) {
		return false
	}
	return !next.IsEpisode() && next.Ref() != p.track.Ref()
}

// leave takes the track playing from the player as a tail, playing on as
// it is, for stop to leave alone.
func (p *Player) leave() *tail {
	p.cutTail()
	if p.djOverlay != nil {
		p.djOverlay.cancel()
		p.djOverlay = nil
	}
	level, gain := p.fade.detach()
	t := &tail{out: p.out, s: p.stream, gain: p.trackGain()}
	t.fade.gain = gain
	t.fade.attach(t.out, level)
	p.out, p.stream, p.deck, p.armed = nil, nil, nil, nil
	return t
}

// fadeAway fades the tail t out over d under what plays next, and closes it.
func (p *Player) fadeAway(t *tail, d time.Duration) {
	p.tail = t
	audio.SetSoftClip(true)
	t.fade.fade(0, d, func() {
		p.post(func() {
			if p.tail == t {
				p.tail = nil
			}
			t.close()
		})
	})
}

// cutTail fades out quickly what still fades out under the track playing.
func (p *Player) cutTail() {
	t := p.tail
	if t == nil {
		return
	}
	p.tail = nil
	t.fade.fade(0, fadeOut, func() { p.post(t.close) })
}

// leastFade is the shortest fade worth one: under it two songs just change.
const leastFade = 800 * time.Millisecond

// fadeRoom is how long songs of lengths out and in fade into each other,
// asked to for d: no more than a quarter of either, so a short song is not
// half fading, and 0 where that leaves less than leastFade.
func fadeRoom(d, out, in time.Duration) time.Duration {
	if out > 0 {
		d = min(d, out/4)
	}
	if in > 0 {
		d = min(d, in/4)
	}
	if d < leastFade {
		return 0
	}
	return d
}
