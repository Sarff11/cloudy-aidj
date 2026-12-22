package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The songs of a list leave quietly too (list_leave.go), however they go:
// taken out of the listener's playlist, unliked from 我喜欢的音乐, deleted
// from the cloud drive or the downloads, one or a few chosen. The list
// sees them go: a song shown in the frame before is not in this one, the
// list being the same, sorted and filtered the same, the songs left in
// the order they were. Anything else, a list loaded again, sorted or
// searched, shows as it is.

// trackLeaveMost is the most songs that leave a list at once, row by row:
// more, as a list cleared, simply go.
const trackLeaveMost = 20

// trackSeen is what a list of songs showed last: which list, as sorted
// and filtered, the rows' songs (a group's title none), the songs whose
// rows were built, as they were, and the song whose row was held.
type trackSeen struct {
	view   string
	first  *music.Track
	n      int
	rows   []music.TrackKey
	titles []bool
	items  []int
	built  map[music.TrackKey]music.Track
	held   music.TrackKey
}

// trackRowsLeaving notes the songs gone from the list of tracks, shown as
// items, since the frame before, and returns the rows on their way out of
// it. A grid of albums shows no rows.
func (a *app) trackRowsLeaving(c *ui.Context, tracks []music.Track, items []int, grid bool) []*rowLeave {
	s := &a.trackSeen
	view := fmt.Sprint(a.route, "|", a.plView.asked, "|", a.plView.sort, "|", a.plView.album, "|", grid)
	var first *music.Track
	if len(tracks) > 0 {
		first = &tracks[0]
	}
	if s.view == view && s.first == first && s.n == len(items) {
		return a.leavingRows(c, "tracks")
	}
	rows := make([]music.TrackKey, len(items))
	titles := make([]bool, len(items))
	for n, item := range items {
		if item < 0 {
			titles[n] = true
			continue
		}
		rows[n] = tracks[item].Key()
	}
	if s.view != view || grid {
		delete(a.leaves, "tracks")
	} else if gone, ok := trackRowsGone(s.rows, s.titles, rows, titles); ok && len(gone) > 0 && len(gone) <= trackLeaveMost {
		var leave []rowGone
		for _, n := range gone {
			tr, built := s.built[s.rows[n]]
			if !built {
				continue // out of view: nothing to see go
			}
			held := s.held == s.rows[n]
			leave = append(leave, rowGone{index: n + 1, h: songRowH, key: s.rows[n], item: trackGhost{track: tr, held: held, at: s.items[n]}})
		}
		a.rowsLeave("tracks", c.Now(), leave...)
	}
	*s = trackSeen{view: view, first: first, n: len(items), rows: rows, titles: titles, items: slices.Clone(items), built: map[music.TrackKey]music.Track{}, held: s.held}
	return a.leavingRows(c, "tracks")
}

// trackGhost is a song leaving a list as its row was: held, under the
// pointer or its menu open, or not.
type trackGhost struct {
	track music.Track
	held  bool
	at    int // where it was among the songs
}

// trackRowsGone returns the rows of was, a list's rows as keys (titles of
// groups marked), gone from is, the list now: by where they were, if the
// rest are there in their order and nothing came, no title gone.
func trackRowsGone(was []music.TrackKey, wasTitle []bool, is []music.TrackKey, isTitle []bool) ([]int, bool) {
	var gone []int
	j := 0
	for i := range was {
		if j < len(is) && wasTitle[i] == isTitle[j] && was[i] == is[j] {
			j++
			continue
		}
		if wasTitle[i] {
			return nil, false
		}
		gone = append(gone, i)
	}
	return gone, j == len(is)
}

// trackRowBuilt notes the row of tr built, held or not, for it to leave as
// it was.
func (a *app) trackRowBuilt(tr *music.Track, held bool) {
	s := &a.trackSeen
	if s.built == nil {
		s.built = map[music.TrackKey]music.Track{}
	}
	k := tr.Key()
	s.built[k] = *tr
	if held {
		s.held = k
	} else if s.held == k {
		s.held = music.TrackKey{}
	}
}
