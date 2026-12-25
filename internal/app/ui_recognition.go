package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/recognition"
)

var iconRecognition = strokeIcon(`<path d="M3 10v4m4-8v12m5-15v18m5-15v12m4-8v4"/>`)

type recognitionView struct {
	open    bool
	request context.Context
	cancel  context.CancelFunc

	// status is why nothing was found, note what to know of what was.
	status, note string
	results      []recognition.Result

	// How the listening under way goes: seconds heard and asks missed, as
	// they change, and the level, which the meter reads as it draws.
	heard, missed int
	level         *atomic.Uint32 // float32 bits
	meter         levelMeter
}

// recognizeSong listens and asks what plays; tests replace it.
var recognizeSong = func(ctx context.Context, source recognition.Source, report func(recognition.Progress)) ([]recognition.Result, error) {
	matcher := accountExtensions().Recognize
	if matcher == nil {
		return nil, music.ErrUnsupported
	}
	return recognition.Recognize(ctx, source, matcher.Match, report)
}

// recognitionLimit bounds a recognition: 15 seconds heard, the silence
// before them and the asks.
const recognitionLimit = 45 * time.Second

func (a *app) songRecognitionButton(field ui.Element) {
	// Signed out too, as in 1.x.
	when(func() bool { return recognition.Available && accountExtensions().Recognize != nil }, func() {
		// Its tip goes after the field, whose popup opens below it.
		iconButton(iconRecognition, 15, pal.muted, "听歌识曲").Style(s.Width(24), s.Height(28)).
			Tooltip("听歌识曲").TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).OnClick(func() {
			a.openSongRecognition()
			a.startSongRecognition()
		})
	})
}

// openSongRecognition opens the dialog to listen, whatever it last showed:
// Escape closes it from its records too.
func (a *app) openSongRecognition() {
	a.recognized.open, a.recognized.sure = false, false
	a.songRecognition.open = true
}

func (a *app) closeSongRecognition() {
	a.songRecognition.open = false
	a.cancelSongRecognition()
}

func (a *app) cancelSongRecognition() {
	s := &a.songRecognition
	if s.cancel != nil {
		s.cancel()
		s.request, s.cancel = nil, nil
		s.status = ""
	}
}

// recognitionSource is what the listener has songs heard from.
func (a *app) recognitionSource() recognition.Source {
	if a.settings.RecognizeMic {
		return recognition.Microphone
	}
	return recognition.System
}

// setRecognitionSource hears songs from another source, at once.
func (a *app) setRecognitionSource(mic bool) {
	if a.settings.RecognizeMic == mic {
		return
	}
	a.settings.RecognizeMic = mic
	a.settings.save()
	a.cancelSongRecognition()
	a.startSongRecognition()
}

func (a *app) startSongRecognition() {
	s := &a.songRecognition
	if !s.open || s.cancel != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), recognitionLimit)
	s.request, s.cancel = ctx, cancel
	s.status, s.note, s.results = "", "", nil
	s.heard, s.missed = 0, 0
	level := &atomic.Uint32{}
	s.level = level
	source := a.recognitionSource()
	go func() {
		heard, missed := 0, 0
		results, err := recognizeSong(ctx, source, func(p recognition.Progress) {
			level.Store(math.Float32bits(p.Level))
			h, m := int(p.Heard/time.Second), p.Missed
			if h == heard && m == missed {
				return
			}
			heard, missed = h, m
			a.post(func() {
				if s := &a.songRecognition; s.request == ctx {
					s.heard, s.missed = h, m
				}
			})
		})
		// The match is asked without the account, which says nothing of what
		// this listener may play: every VIP song came greyed, and stayed so
		// for a member (1.4.1). Ask again as them.
		tracks := recognizedTracks(ctx, results)
		for i := range results {
			results[i].Track = tracks[i]
		}
		timedOut := ctx.Err() == context.DeadlineExceeded
		a.post(func() {
			if a.songRecognition.request == ctx {
				a.songRecognized(source, results, err, timedOut)
			}
		})
	}()
}

// songRecognized shows what a recognition from source came to.
func (a *app) songRecognized(source recognition.Source, results []recognition.Result, err error, timedOut bool) {
	s := &a.songRecognition
	a.cancelSongRecognition()
	s.results, s.status = results, recognitionStatus(source, len(results), err, timedOut)
	if len(results) > 0 {
		// The likeliest: the others are candidates for the same sound.
		a.rememberRecognized(results[0].Track, time.Now())
	}
	// What was heard may be Cloudy's own.
	t := a.pl.Current()
	if source == recognition.System && t != nil && a.pl.Playing() {
		for _, r := range results {
			if r.Track.Ref() == t.Ref() {
				s.note = "这就是 Cloudy 正在播放的歌。"
			}
		}
	}
}

// recognitionStatus is why a recognition found nothing, none if it did.
func recognitionStatus(source recognition.Source, found int, err error, timedOut bool) string {
	mic := source == recognition.Microphone
	switch {
	case found > 0:
		return ""
	case timedOut:
		return "识别超时，请重试。"
	case errors.Is(err, recognition.ErrNoAudio) && mic:
		return "麦克风没有收到声音，靠近一些再试。"
	case errors.Is(err, recognition.ErrNoAudio):
		return "没听到声音。请在 Windows 默认输出设备上播放音乐，再试一次。"
	case errors.Is(err, recognition.ErrDenied) && mic:
		return "无法使用麦克风。请在 Windows 设置的“隐私和安全性 → 麦克风”里允许桌面应用访问。"
	case errors.Is(err, recognition.ErrNoDevice) && mic:
		return "没有找到麦克风。"
	case errors.Is(err, recognition.ErrNoDevice):
		return "没有找到 Windows 的默认输出设备。"
	case errors.Is(err, recognition.ErrMatch):
		return "暂时无法匹配歌曲，请检查网络后重试。"
	case err != nil && mic:
		return "无法使用麦克风，请检查 Windows 的默认录音设备。"
	case err != nil:
		return "无法采集系统音频，请检查 Windows 的默认输出设备。"
	}
	return "没找到匹配的歌，可以换一段再试。"
}

// recognitionDetailWait bounds how long results wait for their details.
const recognitionDetailWait = 4 * time.Second

// recognizedTracks is the songs of results as the listener has them, with
// their privileges, or as the match gave them where NetEase does not answer
// in time.
func recognizedTracks(ctx context.Context, results []recognition.Result) []music.Track {
	tracks := make([]music.Track, len(results))
	var ids []string
	for i, r := range results {
		tracks[i] = r.Track
		if r.Track.Source == music.NetEase {
			ids = append(ids, r.Track.ID)
		}
	}
	lib := accountExtensions().Library
	if len(ids) == 0 || lib == nil {
		return tracks
	}
	ctx, cancel := context.WithTimeout(ctx, recognitionDetailWait)
	defer cancel()
	got := make(chan []music.Track, 1)
	go func() {
		songs, _ := lib.Details(ctx, ids)
		got <- songs
	}()
	select {
	case songs := <-got:
		music.FromSource(music.NetEase, songs)
		for _, song := range songs {
			for i := range tracks {
				if tracks[i].Ref() == song.Ref() {
					tracks[i] = song
				}
			}
		}
	case <-ctx.Done():
	}
	return tracks
}

// recognizedRow is a song found: its cover and name go to its album, its
// artists to theirs. when is when it was, for a record.
func (a *app) recognizedRow(order int, result recognition.Result, when string, ink paneInk) {
	track := result.Track
	playable := !track.Unavailable
	row := ui.Row().Style(s.Align(s.Center), s.Gap(10))
	anim := motionLand
	anim.Delay = time.Duration(min(order, 6)) * 40 * time.Millisecond
	a.enters(row, came{y: 4, fade: true}, anim)
	row.Children(func() {
		albumAt := albumRef(&track)
		album := !albumAt.IsZero()
		openAlbum := func() { a.openPage(route{page: pageAlbum, ref: albumAt}) }
		cover := ui.ButtonBase().Label("查看专辑 "+track.Album.Name).Disabled(!album).FocusRing(false).Style(square(40), s.Radius(8), s.Shrink(0))
		cover.Children(func() { a.coverBox(coverOf{url: just(track.Album.ImageURL), px: just(96)}, 40, 8) })
		if album {
			cover.Tooltip("查看专辑：" + track.Album.Name).Style(a.pressTo(0.97)).OnClick(openAlbum)
		}
		words := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2))
		if !playable {
			cover.Style(s.Opacity(0.42))
			words.Style(s.Opacity(0.42))
		}
		words.Children(func() {
			// In a row, the link is as wide as its words.
			ui.Row().Style(s.MinWidth(0)).Children(func() {
				ui.RichText(func() {
					if album {
						a.link(track.Name, ink.text, pal.accent, route{page: pageAlbum, ref: albumAt})
					} else {
						ui.Text(track.Name)
					}
				}).Style(s.SingleLine(true), s.FontSize(14), s.FontWeight(600), s.Shrink(1), s.MinWidth(0))
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				if track.Explicit {
					explicitBadge(ink.muted, pal.bg, 13)
				}
				if !playable {
					ui.Text("VIP").Style(s.FontSize(9), s.FontWeight(800), s.TextColor(pal.accent), s.Padding(0, 4), s.Radius(3), s.BorderWidth(1), s.BorderColor(pal.accent.Alpha(0.6)))
				}
				a.artistLinks(func() *music.Track { return &track }, ink.muted, ink.text).Style(s.FontSize(12), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		})
		if when != "" {
			ui.Text(when).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(ink.muted))
		}
		label := just("播放 " + track.Name)
		if _, ok := result.Position(time.Now()); ok {
			// Where the song has got to since it was heard, counting on.
			tick := ticking(func() time.Duration { return time.Second }, func() bool { return !result.HeardAt.IsZero() })
			at := now(func() string {
				tick()
				pos, _ := result.Position(time.Now())
				return clock(pos)
			})
			ui.Text(at).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(ink.muted))
			label = func() string { return "从 " + at() + " 播放 " + track.Name }
		}
		color := ink.text
		if !playable {
			color = ink.muted
		}
		iconButton(iconPlay, 16, color, label).Tooltip(label).OnClick(func() { a.playRecognized(result) })
		more := iconButton(iconMore, 16, ink.muted, "更多操作 "+track.Name).Tooltip("更多")
		more.OnClick(func() {
			a.menuBelow(more, false, a.songActions(&track, music.Ref{}), a.songHead(&track))
		})
	})
}

// playRecognized plays a song found, from where it was heard: one that looks
// unplayable is asked about again first, as a greyed song of a list is.
func (a *app) playRecognized(result recognition.Result) {
	play := func(t music.Track) {
		a.closeSongRecognition()
		if at, ok := result.Position(time.Now()); ok {
			a.pl.PlayNowAt(t, at)
		} else {
			a.pl.PlayNow(t)
		}
	}
	if !result.Track.Unavailable {
		play(result.Track)
		return
	}
	a.playGrey([]music.Track{result.Track}, 0, play)
}

// easedHeight builds a part of a dialog that grows and shrinks to what build
// puts in it, rather than jumping.
func (a *app) easedHeight(build func()) {
	box := ui.Column().Style(s.Shrink(0), s.Overflow(s.Clip))
	box.Children(func() {
		inner := ui.Column().Style(s.Shrink(0)).Children(build)
		if a.motion <= motionOff {
			return
		}
		height, had := ui.NewAnimated(0, motionPane), false
		ui.Watch(func() float32 { return inner.Size().Get().Height }, func(h, _ float32) {
			switch {
			case h <= 0:
			case !had:
				height.Jump(h)
				had = true
			default:
				height.Set(h)
			}
		})
		box.Style(s.Height(func() s.Length {
			if h := height.Get(); h > 0 {
				return s.Px(h)
			}
			return s.Auto
		}))
	})
}

// recognitionWords is the line under the meter, or over what was found.
func (a *app) recognitionWords() string {
	s := &a.songRecognition
	switch {
	case s.cancel != nil && s.heard == 0:
		return "正在等待声音…"
	case s.cancel != nil && s.missed > 0:
		return fmt.Sprintf("还没认出来，再听一会儿… 已听 %d 秒", s.heard)
	case s.cancel != nil:
		return fmt.Sprintf("正在听… 已听 %d 秒", s.heard)
	case s.status != "":
		return s.status
	case s.note != "":
		return s.note
	case len(s.results) == 0 && a.settings.RecognizeMic:
		return "让麦克风听到要找的歌，再点击开始识曲。"
	case len(s.results) == 0:
		return "先在电脑上播放要找的歌，再点击开始识曲。"
	}
	return ""
}

// meterBars is how many levels the meter shows, and meterStep how often it
// takes one.
const (
	meterBars = 48
	meterStep = 60 * time.Millisecond
)

// levelMeter is the last levels heard, the newest at the end.
type levelMeter struct {
	levels [meterBars]float32
	at     time.Time
}

// step takes level at now, as often as meterStep.
func (m *levelMeter) step(now time.Time, level float32) {
	if now.Sub(m.at) > time.Second {
		*m = levelMeter{at: now}
	}
	for now.Sub(m.at) >= meterStep {
		m.at = m.at.Add(meterStep)
		copy(m.levels[:], m.levels[1:])
		// Loudness is heard by its ratios: quiet music moves the bars too.
		m.levels[meterBars-1] = float32(math.Sqrt(float64(clamp01(level))))
	}
}

// recognitionMeter shows what is being heard moving past, for the listener
// to see that something is. With motion off the words alone say it.
func (a *app) recognitionMeter() {
	if a.motion == motionOff {
		return
	}
	st := &a.songRecognition
	ui.Box().Style(s.Height(36)).Draw(func(p *ui.Painter, r ui.Rect) {
		if st.level == nil {
			return
		}
		color := a.pal.accent
		st.meter.step(p.Now(), math.Float32frombits(st.level.Load()))
		w := r.W / float32(meterBars*2-3)
		// On its way to the next level, for the bars to move rather than
		// step: the oldest fades out on the left, the newest grows.
		on := clamp01(float32(p.Now().Sub(st.meter.at)) / float32(meterStep))
		for i, v := range st.meter.levels {
			h := max(w, r.H*v)
			if i == meterBars-1 {
				h *= on
			}
			at := float32(i) - on
			if at < 0 {
				continue
			}
			p.Fill(ui.Rect{X: r.X + (at-0.5)*2*w + w, Y: r.Y + (r.H-h)/2, W: w, H: h}, color.Alpha(min(1, at/8)), w/2)
		}
		p.AnimationFrame()
	})
}

func (a *app) songRecognitionDialog() {
	if !recognition.Available {
		return
	}
	st := &a.songRecognition
	follow(func() bool { return st.open }, func(open, _ bool) {
		if !open && st.cancel != nil {
			a.cancelSongRecognition()
		}
	})
	win := ui.Current().Size()
	a.dialog("recognition", 0.25, &st.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Label("听歌识曲").Style(s.Width(func() float32 { return min(460, win.Get().Width-32) }), s.Overflow(s.Clip), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		records := func() bool { return a.recognized.open }
		panel.Children(func() {
			by(records, func(records bool) {
				if records {
					dialogHeader(ink, "识曲记录", "只保存在这台电脑上，最多 50 首。", a.closeSongRecognition)
					return
				}
				dialogHeader(ink, "听歌识曲", "边听边认，最多 15 秒。只发送音频指纹给"+accountSourceName()+"。", a.closeSongRecognition)
			})
			// One height for both, easing from the one to the other.
			a.easedHeight(func() {
				by(records, func(records bool) {
					if records {
						a.recognizedList(ink)
						return
					}
					a.recognitionBody(ink)
				})
			})
			by(records, func(records bool) {
				if records {
					dialogFooter(func() { a.recognizedFooter(ink) })
					return
				}
				dialogFooter(func() {
					a.footText(just("识曲记录"), just(ink.muted), ink).OnClick(func() {
						a.cancelSongRecognition()
						a.recognized.open = true
					})
					ui.Spacer()
					shut := now(func() bool { return !st.open })
					type at struct{ listening, again bool }
					by(func() at { return at{st.cancel != nil, st.status != "" || len(st.results) != 0} }, func(is at) {
						if is.listening {
							fillButton("取消识别", nil, ink.hover, ink.text).Disabled(shut).OnClick(a.cancelSongRecognition)
							return
						}
						label := "开始识曲"
						if is.again {
							label = "再识别一次"
						}
						primaryButton(label, iconRecognition).Disabled(shut).OnClick(a.startSongRecognition)
					})
				})
			})
		})
	})
}

// recognitionBody is the dialog as it listens: where from, what it hears
// and what it found.
func (a *app) recognitionBody(ink paneInk) {
	st := &a.songRecognition
	ui.Row().Style(s.Padding(0, 28, 12, 28)).Children(func() {
		a.segmented(func() int {
			if a.settings.RecognizeMic {
				return 1
			}
			return 0
		}, func(i int) { a.setRecognitionSource(i == 1) }, "系统声音", "麦克风")
	})
	ui.Column().Style(s.Padding(4, 28, 4, 28), s.Gap(8), s.MinHeight(72), s.Justify(s.Center)).Children(func() {
		when(func() bool { return st.cancel != nil }, a.recognitionMeter)
		words := now(a.recognitionWords)
		ui.Show(func() bool { return words() != "" }, func() {
			ui.Text(words).Style(s.FontSize(13), s.TextColor(ink.muted), s.LineHeight(1.5))
		})
		each(func() []recognition.Result { return st.results }, func(i int, result *recognition.Result) {
			a.recognizedRow(i, *result, "", ink)
		})
	})
}
