package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The wall is searched from a field beside Now Playing's tabs, which grows
// out of its icon. What matches glows a little, each cover in its own color,
// and the rest dim where they are: the wall keeps its layout and the queue
// its songs. The wall goes to the first that matches, the arrows to the
// others, and Enter plays the one it is at (#214).

// wallFind is the search of the wall.
type wallFind struct {
	open  bool
	used  bool // opened since the wall showed: the covers have their glow
	query string
	focus bool // the field is to take the focus as it is built
	at    int  // which of found the wall is at
	shown int  // the song the wall last went to, or -1
	// found are the songs of the queue that match, worked out again as what
	// they were found from changes.
	found []int
	hit   map[int]bool
	asked string
	first *music.Track
	n     int
}

const (
	wallFindWidth = 248
	wallDim       = 0.24 // how much of a cover that doesn't match shows
)

// finding reports whether covers are told apart by a search.
func (f *wallFind) finding() bool { return f.open && strings.TrimSpace(f.query) != "" }

// search works out which songs of queue match. A song the wall is at stays
// so as the query changes, while it matches.
func (f *wallFind) search(queue []music.Track) {
	q := strings.ToLower(strings.TrimSpace(f.query))
	var first *music.Track
	if len(queue) > 0 {
		first = &queue[0]
	}
	if q == f.asked && first == f.first && len(queue) == f.n {
		return
	}
	was := f.current()
	f.asked, f.first, f.n = q, first, len(queue)
	f.found, f.hit, f.at = nil, map[int]bool{}, 0
	if q == "" {
		return
	}
	for i := range queue {
		if strings.Contains(trackWords(&queue[i]), q) {
			if i == was {
				f.at = len(f.found)
			}
			f.found = append(f.found, i)
			f.hit[i] = true
		}
	}
}

// current is the song of the queue the wall is at, or -1.
func (f *wallFind) current() int {
	if f.at >= len(f.found) {
		return -1
	}
	return f.found[f.at]
}

// step goes to the next song that matches, or the one before, around.
func (f *wallFind) step(by int) {
	if n := len(f.found); n > 0 {
		f.at = (f.at + by + n) % n
	}
}

// openWallFind opens the search of the wall, or goes back to its field.
func (a *app) openWallFind() {
	f := &a.wallState.find
	if !f.open {
		*f = wallFind{}
	}
	f.open, f.used, f.focus, f.shown = true, true, true, -1
	a.redraw()
}

// closeWallFind ends the search: the covers show as ever, where they are.
// What was searched for fades with the field as it goes.
func (a *app) closeWallFind() {
	f := &a.wallState.find
	f.open, f.focus, f.shown = false, false, -1
	a.redraw()
}

// playWallFound plays the song the wall is at, which ends the search.
func (a *app) playWallFound() {
	f := &a.wallState.find
	queue := a.pl.Queue()
	i := f.current()
	if i < 0 || i >= len(queue) {
		return
	}
	id := queue[i].Key()
	play := func(music.Track) {
		if q := a.pl.Queue(); i < len(q) && q[i].Key() == id {
			a.closeWallFind()
			a.pl.Jump(i)
		}
	}
	if queue[i].Unavailable {
		a.playGrey(queue, i, play)
		return
	}
	play(queue[i])
}

// wallFindField is the search of the wall, beside the tabs: an icon, out of
// which its field grows to the right.
func (a *app) wallFindField() {
	f := &a.wallState.find
	open := func() bool { return f.open }
	anim := motionPane
	if a.motion == motionOff {
		anim = ui.Animation{Duration: time.Nanosecond}
	}
	k := easedOn(open, anim)
	field := ui.Row().Key("wall-find")
	over := hovering(field)
	field.Style(s.Height(npTabsHeight), s.Radius(999), s.Align(s.Center), s.Overflow(s.Clip), s.Shrink(0),
		s.Width(func() float32 { return lerp(npTabsHeight, wallFindWidth, clamp01(k.Get())) }),
		s.Dynamic(now(func() s.Attr {
			switch {
			case f.open:
				return s.Background(white.Alpha(0.14))
			case over.Get():
				return s.Background(white.Alpha(0.06))
			}
			return s.Background(white.Alpha(0))
		})), turnColors)
	fg := now(func() s.Color {
		if f.open || over.Get() {
			return white.Alpha(0.8)
		}
		return white.Alpha(0.55)
	})
	field.Children(func() {
		// What the field shows keeps its place as the field grows over it.
		ui.Row().Style(s.Width(wallFindWidth), s.Shrink(0), s.Height(npTabsHeight), s.Padding(0, 6, 0, 0), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().FocusRing(false).Label("搜索队列").Tooltip("搜索队列 (Ctrl+F)").OnClick(a.openWallFind).
				Style(square(npTabsHeight), s.Shrink(0), centered).
				Children(func() { ui.Icon(iconSearch).Style(square(14), s.TextColor(fg)) })
			ui.Show(now(func() bool { return f.open || k.Get() >= 0.01 }), a.wallFindRest(k))
		})
	})
}

// wallFindRest is what the field of the wall's search has beside its icon,
// k of the way out.
func (a *app) wallFindRest(k *ui.Animated) func() {
	return func() {
		f := &a.wallState.find
		rest := ui.Row().Key("rest").Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center),
			s.Opacity(func() float32 { return easeRange(clamp01(k.Get()), 0.3, 1) })).
			PassThrough(now(func() bool { return !f.open }))
		rest.OnShortcut(0, ui.KeyDown, func() { f.step(1) })
		rest.OnShortcut(0, ui.KeyUp, func() { f.step(-1) })
		rest.Children(func() {
			ui.Row().Key("input").Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
				// Going, it has no field, which would keep the keyboard.
				when(func() bool { return f.open }, a.wallFindInput, func() {
					ui.Text(now(func() string { return f.query })).Style(s.FontSize(13), s.SingleLine(true))
				})
			})
			// The count follows the query at once, ahead of the wall.
			count := func() string {
				f.search(a.pl.Queue())
				if n := len(f.found); n > 0 {
					return fmt.Sprintf("%d / %d", f.at+1, n)
				}
				return "没有找到"
			}
			when(func() bool { return strings.TrimSpace(f.query) != "" }, func() {
				ui.Text(now(count)).Tooltip("↑ ↓ 换一首，回车播放").
					Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)), s.SingleLine(true), s.Shrink(0))
			})
			iconButton(iconX, 11, white.Alpha(0.6), "关闭搜索").OnClick(func() {
				if f.open {
					a.closeWallFind()
				}
			}).Style(square(20), s.Shrink(0))
		})
	}
}

// wallFindInput is the field the wall is searched in.
func (a *app) wallFindInput() {
	f := &a.wallState.find
	in := ui.TextInputBase(a.typed(func() *string { return &f.query }))
	in.OnSubmit(a.playWallFound).Label("搜索这里的歌").Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(white))
	follow(func() bool { return f.focus }, func(is, _ bool) {
		if is {
			in.Focus()
			f.focus = false
			a.redraw()
		}
	})
	// Not a placeholder of its own, which takes the theme's ink, dark over
	// a dark view in a light theme.
	empty := now(func() bool { return f.query == "" })
	ui.Show(func() bool { return empty() && !in.Composing() }, func() {
		ui.Text("搜索歌名、歌手、专辑").PassThrough(true).
			Style(s.Position(s.Absolute), s.Left(0), s.FontSize(13), s.TextColor(white.Alpha(0.42)), s.SingleLine(true))
	})
}

// wallGlow is the light behind the cover of tr, in its own color: there
// while the cover matches the search, brighter for the one the wall is at.
// It only fades, in frames that only paint.
func (a *app) wallGlow(tr *music.Track, look func() wallLook) {
	fade := ui.Animate(&ui.Transition{Opacity: true, Animation: a.wallFade()})
	glow := func(blur, spread, alpha float32, on func() bool) {
		ui.Box().PassThrough(true).Style(fills, s.Radius(14),
			s.Dynamic(now(func() s.Attr {
				tint := white
				if art := a.art.peek(sizedImage(tr.Album.ImageURL, 240)); art != nil && !art.failed {
					tint = art.tint.Mix(white, 0.45)
				}
				return s.Shadow(s.BoxShadow{Blur: blur, Spread: spread, Color: tint.Alpha(alpha)})
			})),
			s.Dynamic(now(func() s.Attr {
				if on() {
					return s.Of(s.Opacity(1), fade)
				}
				return s.Of(s.Opacity(0), fade)
			})))
	}
	glow(18, 0, 0.5, func() bool { return look().match })
	glow(34, 3, 0.65, func() bool { return look().at })
}

// wallFade is how covers dim, and light up.
func (a *app) wallFade() ui.Animation {
	if a.motion == motionOff {
		return ui.Animation{}
	}
	return ui.Animation{Duration: 280 * time.Millisecond, Ease: motionEase}
}
