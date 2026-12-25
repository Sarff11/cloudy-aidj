package app

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/recognition"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// The songs recognized (听歌识曲) are kept in recognized.json in the user
// data directory, the latest first, each once. What was heard is not.

// recognizedLimit is how many are kept.
const recognizedLimit = 50

// recognizedSongs is the songs recognized, and how the dialog shows them.
type recognizedSongs struct {
	loaded bool
	songs  []playedSong
	// list is the songs as the dialog shows them, with what NetEase said
	// since of those that looked unplayable; made again as either changes.
	list []music.Track
	open bool // shown in the dialog, in place of listening
	// sure is the 清空记录 button asked again, its next click clearing.
	sure bool
}

// recognizedPath is where the songs recognized are kept; tests replace it.
var recognizedPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "recognized.json"), nil
}

// loadRecognized reads the songs recognized, once.
func (a *app) loadRecognized() {
	r := &a.recognized
	if r.loaded {
		return
	}
	r.loaded = true
	path, err := recognizedPath()
	if err != nil {
		return
	}
	r.songs = readPlayed(path)
}

// rememberRecognized adds a song recognized at at, if the file can hold it.
func (a *app) rememberRecognized(t music.Track, at time.Time) {
	if !legacy.Storable(t) && !canSaveTrack(recognizedPath) {
		return
	}
	a.loadRecognized()
	songs := addPlayed(a.recognized.songs, t, at)
	a.recognized.songs = songs[:min(len(songs), recognizedLimit)]
	a.recognized.list = nil
	a.saveRecognized()
}

// clearRecognized forgets the songs recognized.
func (a *app) clearRecognized() {
	a.recognized.songs, a.recognized.loaded = nil, true
	a.recognized.list = nil
	a.saveRecognized()
}

// recognizedWrites keeps the file to the latest list written, as
// historyWrites does.
var (
	recognizedWrites struct {
		sync.Mutex
		last int64
	}
	recognizedGen atomic.Int64
)

// saveRecognized writes the songs recognized, off the main thread.
func (a *app) saveRecognized() {
	current, old := playedRecords(a.recognized.songs)
	path, err := recognizedPath()
	if err != nil {
		return
	}
	gen := recognizedGen.Add(1)
	go func() {
		w := &recognizedWrites
		w.Lock()
		defer w.Unlock()
		if gen <= w.last {
			return
		}
		if store.Save(path, current, old) == nil {
			w.last = gen
		}
	}()
}

// recognizedList is the songs recognized, in the dialog.
func (a *app) recognizedList(ink paneInk) {
	a.loadRecognized()
	// The songs with their privileges, made again once they are dropped.
	tracks := func() []music.Track {
		songs := a.recognized.songs
		if a.recognized.list == nil && len(songs) > 0 {
			list := make([]music.Track, len(songs))
			for i := range songs {
				list[i] = songs[i].Track.Track
			}
			a.recognized.list = withPrivileges(list, a.privKnown)
		}
		return a.recognized.list
	}
	by(func() listID { return sliceID(tracks()) }, func(listID) {
		songs, tracks := a.recognized.songs, tracks()
		if len(songs) == 0 {
			ui.Column().Style(s.Padding(4, 28, 4, 28), s.MinHeight(72), s.Justify(s.Center)).Children(func() {
				ui.Text("还没有识曲记录：认出来的歌会出现在这里").Style(s.FontSize(13), s.TextColor(ink.muted))
			})
			return
		}
		a.recheckPlayable(tracks, true, nil)
		ui.ScrollView().Style(s.MaxHeight(func() float32 { return max(a.winHeight()-300, 150) }), s.Padding(4, 28, 4, 28), s.Gap(8)).Children(func() {
			for i := range tracks {
				when := commentTime(time.UnixMilli(songs[i].At), time.Now())
				a.recognizedRow(i, recognition.Result{Track: tracks[i]}, when, ink)
			}
		})
	})
}

// recognizedFooter is the foot of the dialog as it shows the songs recognized.
func (a *app) recognizedFooter(ink paneInk) {
	r := &a.recognized
	when(func() bool { return len(r.songs) > 0 }, func() {
		b := a.footText(now(func() string {
			if r.sure {
				return "再点一次清空"
			}
			return "清空记录"
		}), now(func() s.Color {
			if r.sure {
				return dangerColor
			}
			return ink.muted
		}), ink)
		b.OnClick(func() {
			if r.sure {
				a.clearRecognized()
			}
			r.sure = !r.sure
		})
		// The pointer gone, it asks again.
		b.OnHover(func(in bool) {
			if !in {
				r.sure = false
			}
		})
	})
	ui.Spacer()
	fillButton("返回", nil, ink.hover, ink.text).OnClick(func() { r.open, r.sure = false, false })
}

// footText is a word in a dialog's foot that is pressed, with no capsule.
func (a *app) footText(label func() string, color func() s.Color, ink paneInk) ui.Element {
	return ui.ButtonBase().Label(label).FocusRing(false).Style(s.Height(32), s.PaddingX(2), s.Align(s.Center), s.TextColor(color),
		s.When(func() bool { return color() == ink.muted }, s.Hover(s.TextColor(ink.text))), turnColors).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(600))
	})
}
