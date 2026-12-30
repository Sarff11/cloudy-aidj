package app

import (
	"cmp"
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// fetchRedCount asks the song's source how many like it; tests replace it.
var fetchRedCount = func(ref music.Ref) (music.RedCount, error) {
	info := sourceExtensions(ref).SongInfo
	if info == nil {
		return music.RedCount{}, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	n, err := info.RedCount(ctx, ref.ID)
	if err != nil || n == nil {
		return music.RedCount{}, cmp.Or(err, music.ErrUnavailable)
	}
	return *n, nil
}

type redCountState struct {
	value       music.RedCount
	known, busy bool
	failed      bool
	at          time.Time
}

// Refresh a count without removing its last successful value from the UI.
func (a *app) redCountChanged(ref music.Ref) {
	if s := a.redCounts[ref]; s != nil {
		s.at = time.Time{}
	}
}

// askRedCount shares the current song's count between the bar and playback
// page. Ordinary list rows do not fetch counts.
func (a *app) askRedCount(ref music.Ref) *redCountState {
	if a.redCounts == nil {
		a.redCounts = map[music.Ref]*redCountState{}
	}
	s := a.redCounts[ref]
	if s == nil {
		if len(a.redCounts) >= 128 {
			clear(a.redCounts)
		}
		s = &redCountState{}
		a.redCounts[ref] = s
	}
	gap := time.Minute
	if s.known && !s.failed {
		gap = 10 * time.Minute
	}
	if a.win == nil || s.busy || time.Since(s.at) < gap {
		return s
	}
	s.busy, s.at = true, time.Now()
	gen := a.accountGen
	go func() {
		value, err := fetchRedCount(ref)
		a.post(func() {
			if gen != a.accountGen || a.redCounts[ref] != s {
				return
			}
			a.redCountAnswered(ref, s, value, err)
		})
	}()
	return s
}

func (a *app) redCountAnswered(ref music.Ref, s *redCountState, value music.RedCount, err error) {
	if a.redCounts[ref] != s {
		return
	}
	s.busy = false
	s.failed = err != nil
	if err == nil {
		s.value, s.known = value, true
	}
}

func (a *app) likeCountButton(tr func() *music.Track, size float32, color func() style.Color) ui.Element {
	return a.countedHeart(tr, size, color, just(true))
}

// countedHeart can put the count in its tooltip only, without reserving
// empty space for it in a narrow player bar.
func (a *app) countedHeart(tr func() *music.Track, size float32, color func() style.Color, showCount func() bool) ui.Element {
	l := here()
	// A downloaded song, or a file found on NetEase, counts as NetEase's
	// song does: its count is the song's.
	counts := func() bool { t := tr(); return t != nil && !heartless(t) && !t.IsEpisode() }
	known := from(l, func() (st redCountState) {
		if counts() {
			st = *a.askRedCount(tr().Ref())
		}
		return st
	})
	notched := func() bool { return showCount() && known().known }
	red := from(l, func() style.Color {
		if counts() {
			return a.heartRed()
		}
		return a.pal.accent
	})
	liked := func() string {
		if st := known(); st.known {
			return fmt.Sprintf("%d 人喜欢", st.value.Count)
		}
		return ""
	}
	wrap := ui.Box().Style(style.Height(size+16), style.Align(style.Start), style.Width(from(l, func() float32 {
		return countSlot(size, showCount() && counts())
	})))
	return wrap.Children(func() {
		// Counted, the count sits in a notch of the heart's upper right,
		// as NetEase's apps have it.
		a.heartOf(l, tr, just(size), color, red, func() *ui.SVG {
			if notched() {
				return iconHeartNotch
			}
			return iconHeart
		}, func() *ui.SVG {
			if notched() {
				return iconHeartNotchFill
			}
			return iconHeartFill
		}).Tooltip(liked)
		ui.Show(notched, func() {
			notchCount(func() string {
				return heartBadge(known().value)
			}, size, func() style.Color {
				if a.isLiked(tr()) {
					return red()
				}
				return color()
			}).Label(liked)
		})
	})
}

// countSlot is the width the heart, the comments and the buttons beside
// them each take, so that they stand at even steps: an icon button's, and
// with counts, room for one of four characters out of its notch.
func countSlot(size float32, counted bool) float32 {
	if !counted {
		return size + 16
	}
	return 8 + size*countNotchX + 2.5*countFont(size) + 2
}

// heartBadge is a like count in the heart's notch, as its source words it.
// NetEase words 1000 to 9999 as 999+, though the number fits: it is shown.
func heartBadge(v music.RedCount) string {
	if v.Description != "" && (v.Count < 1000 || v.Count >= 10000) {
		return v.Description
	}
	return count(v.Count)
}

// countNotchX is where a count starts in its icon's notch, of its size.
const countNotchX = 0.76

func countFont(size float32) float32 { return max(9, size*0.44) }

// notchCount is a count set in the notch of an icon button of size, at
// the left of the slot it is in.
func notchCount[L ui.StringValue, C style.ColorValue](label L, size float32, color C) ui.Element {
	fs := countFont(size)
	return ui.Text(label).PassThrough(true).Style(style.FontSize(fs), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(color), style.LineHeight(1),
		style.Position(style.Absolute), style.Top(8-size*0.06-fs/2), style.Left(8+size*countNotchX), style.SingleLine(true))
}

// heartRed is the red of a liked song's heart, brighter on the dark.
func (a *app) heartRed() style.Color {
	if a.pal.dark || a.nowPlaying {
		return style.Hex("#ff3b43")
	}
	return style.Hex("#d92d43")
}
