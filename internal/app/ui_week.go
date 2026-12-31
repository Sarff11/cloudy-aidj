package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// 听歌周报: the listener's weeks, Sunday to Saturday by NetEase's (Beijing's)
// clock, from the ledger Cloudy keeps (listen_log.go) and NetEase's figures
// of how long (listen_netease.go): this week, the weeks before it, and all
// of it. The calendar has a page of the week, which opens it.

// weekState is what the page shows: which of its tabs, and in 往期 which
// week.
type weekState struct {
	tab  int
	pick int64 // the week 往期 shows, by its start; 0 for last week
}

const (
	weekTabNow = iota
	weekTabPast
	weekTabAll
)

// weekLength says seconds heard as "2 小时 47 分" or "35 分钟".
func weekLength(secs int) string {
	m := secs / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", m/60, m%60)
}

// weekRange names the week starting at start, as "11.23 – 11.29".
func weekRange(start time.Time) string {
	s := start.In(beijing)
	e := s.AddDate(0, 0, 6)
	return fmt.Sprintf("%d.%02d – %d.%02d", s.Month(), s.Day(), e.Month(), e.Day())
}

// weekNumber is the ISO week of the year the week from start is mostly in:
// that of its Monday, the week starting the Sunday before.
func weekNumber(start time.Time) int {
	_, n := start.In(beijing).AddDate(0, 0, 1).ISOWeek()
	return n
}

var weekdays = [7]string{"日", "一", "二", "三", "四", "五", "六"}

// weekdayOf is t's day of the week, 0 for Sunday, by Beijing's clock.
func weekdayOf(t time.Time) int {
	return int(t.In(beijing).Weekday())
}

// topArtists names the singers of r, the most played first, n of them at
// most.
func topArtists(r *weekReport, n int) string {
	var names []string
	for i := range r.artists[:min(n, len(r.artists))] {
		names = append(names, r.artists[i].Name)
	}
	return strings.Join(names, "、")
}

// deckWeekReport is the week the calendar's page shows: this one, or last
// week while this one has nothing yet.
func (a *app) deckWeekReport(now time.Time) (*weekReport, bool) {
	start := weekStartOf(now)
	if r := a.report(start); len(r.songs) > 0 {
		return r, true
	}
	return a.report(start.AddDate(0, 0, -7)), false
}

// percentChange says how secs compares with before, as "+18%", or "" when
// there is nothing to compare with.
func percentChange(secs, before int) string {
	if before <= 0 {
		return ""
	}
	p := (secs - before) * 100 / before
	if p >= 0 {
		return fmt.Sprintf("+%d%%", p)
	}
	return fmt.Sprintf("%d%%", p)
}

// devicesLine says how a week's plays split between phones and computers.
func devicesLine(r *weekReport) string {
	n := r.phone + r.computer
	switch {
	case n == 0:
		return ""
	case r.phone == 0:
		return "全在电脑上听"
	case r.computer == 0:
		return "全在手机上听"
	}
	p := (r.phone*100 + n/2) / n
	return fmt.Sprintf("手机 %d%% · 电脑 %d%%", p, 100-p)
}

// The calendar's page.

// weekSheet is 听歌周报's page of the calendar: how long the listener
// listened this week, how many songs and whose most, how they split
// between phones and computers, a button that plays the week's songs; the
// first three, their covers numbered; and each day, as bars. It opens the
// 听歌周报 page.
func (a *app) weekSheet(back func() bool) {
	type key struct {
		r       *weekReport
		current bool
		today   int
	}
	by(func() key {
		now := time.Now()
		r, current := a.deckWeekReport(now)
		return key{r, current, weekdayOf(now)}
	}, func(k key) {
		r, current := k.r, k.current
		if len(r.songs) == 0 {
			return
		}
		tracks := a.ledgerTracks(a.weekTracks(r))
		ours := func() bool { return a.queueIs(tracks) }
		label := "听歌周报 · " + weekRange(r.start)
		if !current {
			label = "上周听歌 · " + weekRange(r.start)
		}
		cover := r.songs[0].Track.Album.ImageURL
		a.deckSheet(deckWeek, back, func() string { return cover }, func() {
			a.week = weekState{tab: weekTabNow}
			if !current {
				a.week = weekState{tab: weekTabPast, pick: r.start.Unix()}
			}
			a.open(route{page: pageWeek})
		}, func() {
			deckLabel(iconHistory, label)
			deckTitle(now(func() string {
				secs, _, _ := a.weekHeard(r)
				return weekLength(secs)
			}))
			line := fmt.Sprintf("听了 %d 首", len(r.songs))
			if who := topArtists(r, 2); who != "" {
				line += " · 最常听 " + who
			}
			ui.Text(line).Style(s.FontSize(13), s.TextColor(white.Alpha(0.8)), s.MaxLines(1))
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Margin(12, 0, 0, 0)).Children(func() {
				a.dailyPlayButton(func() []music.Track { return tracks }, ours, func() bool { return ours() && a.pl.Playing() })
				if d := devicesLine(r); d != "" {
					ui.Row().Style(s.Gap(5), s.Align(s.Center), s.TextColor(white.Alpha(0.72))).Children(func() {
						ui.Icon(iconMiniWin).Style(square(13))
						ui.Text(d).Style(s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"), s.SingleLine(true))
					})
				}
			})
		}, func(hovered func() bool) {
			when(func() bool { return a.deckInner() >= 860 }, func() { a.weekTop(r, tracks, ours) })
			when(func() bool { return a.deckInner() >= 620 }, func() {
				today := -1
				if current {
					today = k.today
				}
				by(func() [7]int {
					_, days, _ := a.weekHeard(r)
					return days
				}, func(days [7]int) { weekBars(days, today) })
			}, func() {
				when(func() bool { return a.deckInner() >= deckSmallMin }, func() {
					a.weekMosaic(tracks, hovered, deckSmallCover)
				})
			})
		})
	})
}

// weekTop is the week's first three songs, their covers numbered, each
// playing the week's songs from it.
func (a *app) weekTop(r *weekReport, tracks []music.Track, ours func() bool) {
	ui.Row().Key("top").Style(s.Gap(14), s.NoShrink(true), s.Align(s.Start)).Children(func() {
		for i := range min(3, len(r.songs)) {
			song := &r.songs[i]
			current := func() bool {
				cur := a.pl.Current()
				return ours() && cur != nil && cur.Ref() == tracks[i].Ref()
			}
			playing := func() bool { return current() && a.pl.Playing() }
			b := ui.ButtonBase().Key(playKey(&song.Track)).Style(s.Direction(s.Vertical), s.Width(84), s.Gap(6)).FocusRing(false).
				Label(now(func() string {
					if playing() {
						return "暂停 " + song.Track.Name
					}
					return "播放 " + song.Track.Name
				}))
			over := hovering(b)
			up := easedOn(over.Get, ui.Snappy)
			b.OnClick(func() {
				if current() {
					a.pl.TogglePlay()
				} else {
					a.playPicked(tracks, i)
				}
			})
			b.Children(func() {
				ui.Box().Style(square(84), s.Radius(14), s.Shadow(s.BoxShadow{Y: 8, Blur: 18, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}),
					ui.LivePose(func() s.Transform { return s.Transform{Y: -3 * up.Get()} })).Children(func() {
					a.coverFill(func() string { return song.Track.Album.ImageURL }, 200, 14)
					ui.Box().Style(s.Position(s.Absolute), s.Top(6), s.Left(6), square(22), s.Radius(999), centered, s.Background(s.RGBA(0, 0, 0, 0.55))).Children(func() {
						ui.Text(fmt.Sprint(i+1)).Style(s.FontSize(11.5), s.FontWeight(800), s.TextColor(white))
					})
					weekPlayMark(over.Get, current, playing)
				})
				ui.Text(song.Track.Name).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
				ui.Textf("%d 次", song.Plays).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.6)), s.SingleLine(true))
			})
		}
	})
}

// weekBars is how long each day of the week was listened to, as bars, the
// day now is in (today, or -1) lit and the days after it flat.
func weekBars(days [7]int, today int) {
	most := 1
	for _, n := range days {
		most = max(most, n)
	}
	ui.Column().Key("bars").Style(s.Gap(6), s.NoShrink(true), s.Margin(0, 6, 0, 0)).Children(func() {
		ui.Text("每天听了多久").Style(s.FontSize(11), s.FontWeight(600), s.TextColor(white.Alpha(0.6)))
		ui.Row().Style(s.Height(96), s.Gap(8), s.Align(s.End)).Children(func() {
			for i, n := range days {
				share := float32(n) / float32(most)
				ui.Column().Style(s.Width(16), s.Height(96), s.Justify(s.End)).Tooltip("周" + weekdays[i] + " · " + weekLength(n)).Children(func() {
					if today >= 0 && i > today {
						ui.Box().Style(s.Height(3), s.Radius(4), s.Background(white.Alpha(0.2)))
						return
					}
					fill := white.Alpha(0.5)
					if i == today {
						fill = white.Alpha(0.95)
					}
					ui.Box().Style(s.Height(max(3, 96*share)), s.Radius(4), s.Background(fill))
				})
			}
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			for i := range 7 {
				ui.Text(weekdays[i]).Style(s.Width(16), s.FontSize(10.5), s.TextColor(white.Alpha(0.6)), s.TextAlign(s.Center))
			}
		})
	})
}

// weekMosaic is the week's first four covers, two by two, where the page
// is narrow.
func (a *app) weekMosaic(tracks []music.Track, hovered func() bool, size float32) {
	box := ui.Box().Key("mosaic").Style(square(size), s.NoShrink(true), s.Radius(14), s.Overflow(s.ClipY),
		s.Shadow(s.BoxShadow{Y: 10, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}), s.Margin(0, 12, 0, 0))
	k := easedOn(hovered, ui.Snappy)
	box.Style(ui.LivePose(func() s.Transform { return s.Transform{Y: -3 * k.Get(), Scale: 1 + 0.03*k.Get()} }))
	box.Children(func() {
		for i := range min(4, len(tracks)) {
			ui.Box().Style(s.Position(s.Absolute), s.Left(float32(i%2)*size/2), s.Top(float32(i/2)*size/2), square(size/2)).Children(func() {
				a.coverFill(func() string { return tracks[i].Album.ImageURL }, 200, 0)
			})
		}
	})
}

// weekPlayMark is the small round button at the foot of one of the week's
// first covers, its tile's click being its own: play, under the pointer;
// on the song playing, pause, or play while it is paused.
func weekPlayMark(hovered, current, playing func() bool) {
	const size = 26
	mark := ui.Box().Key("mark").Style(s.Position(s.Absolute), s.Right(6), s.Bottom(6), square(size), s.Radius(999), centered,
		s.Background(white), s.Shadow(s.BoxShadow{Y: 4, Blur: 10, Spread: -2, Color: s.RGBA(0, 0, 0, 0.35)}), s.TextColor(s.Hex("#1d1d1f"))).
		PassThrough(true)
	on := easedOn(func() bool { return hovered() || current() }, ui.Snappy)
	mark.Style(ui.LiveOpacity(on.Get), ui.LivePose(func() s.Transform { return s.Transform{Scale: 0.7 + 0.3*on.Get()} }))
	mark.Children(func() {
		when(playing, func() { ui.Icon(iconPause).Style(square(11)) }, func() {
			// A play icon sits a little right of its middle, as it looks.
			ui.Icon(iconPlay).Style(square(11), s.Margin(0, 0, 0, 1))
		})
	})
}

// The page.

// weekPage is 听歌周报: this week, the weeks before, or all of it, each
// over its songs.
func (a *app) weekPage() {
	when(func() bool { return a.profile == nil }, func() {
		a.centered(just("登录后才能查看听歌报告"), nil)
	}, func() {
		by(func() int { return a.week.tab }, func(tab int) {
			switch tab {
			case weekTabPast:
				a.pastWeekPage()
			case weekTabAll:
				a.allListenPage()
			default:
				a.thisWeekPage()
			}
		})
	})
}

// weekInner is how wide the page's content is.
func (a *app) weekInner() float32 { return a.pageWidth() - 2*pagePad }

// weekHead is the page's title, the line over it, and the tabs at its
// right.
func (a *app) weekHead(title string, sub func() string) {
	ui.Row().Key("head").Style(s.Gap(20), s.Align(s.End), s.Justify(s.SpaceBetween), s.Margin(0, 0, 18, 0)).Children(func() {
		ui.Column().Style(s.Gap(4), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Text(now(sub)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.muted), s.LetterSpacing(0.4), s.MaxLines(1))
			ui.Text(title).Style(s.FontSize(30), s.FontWeight(700), s.LetterSpacing(-0.6), s.MaxLines(1))
		})
		a.segmented(func() int { return a.week.tab }, func(tab int) {
			a.week.tab = tab
			if tab == weekTabAll {
				a.loadAllListening()
			}
		}, "本周", "往期", "全部").Key("tabs")
	})
}

// weekCard is a panel of the page.
func (a *app) weekCard() ui.Element {
	return ui.Column().Style(s.Padding(18, 20), s.Radius(20), s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(255, 255, 255, 0.05))),
		s.BorderWidth(1), s.BorderColor(pal.hairline), s.Gap(12), s.MinWidth(0))
}

// weekCardTitle is a panel's title, with words at its right if any.
func (a *app) weekCardTitle(title, aside string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(700), s.MaxLines(1))
		if aside != "" {
			ui.Text(aside).Style(s.FontSize(12), s.TextColor(pal.muted), s.MaxLines(1))
		}
	})
}

// weekTile is a figure of the page: what it is, the figure, and a line
// under it, with more under that if any.
func (a *app) weekTile(key, label, value, note string, more func()) {
	a.weekCard().Key(key).Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.muted), s.MaxLines(1))
		ui.Text(value).Style(s.FontSize(26), s.FontWeight(700), s.LetterSpacing(-0.5), s.FontFeatures("tnum"), s.MaxLines(1))
		if more != nil {
			more()
		}
		if note != "" {
			ui.Text(note).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.MaxLines(2))
		}
	})
}

// weekGrid lays out cells in as many columns as fit cells minW wide, most
// at most.
func (a *app) weekGrid(key string, minW float32, most int, cells func()) {
	grid(func() int { return max(1, min(most, int((a.weekInner()+14)/(minW+14)))) }).Key(key).
		Style(s.GapX(14), s.GapY(14), s.Margin(0, 0, 14, 0)).Children(cells)
}

// weekSection is a title over part of the page.
func (a *app) weekSection(title, aside string) {
	ui.Row().Style(s.Gap(10), s.Align(s.End), s.Justify(s.SpaceBetween), s.Margin(16, 0, 12, 0)).Children(func() {
		ui.Text(title).Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
		if aside != "" {
			ui.Text(aside).Style(s.FontSize(12), s.TextColor(pal.muted))
		}
	})
}

// weekNote is a line saying where the page's figures come from.
func (a *app) weekNote(text string) {
	ui.Row().Key("note").Style(s.Gap(8), s.Align(s.Start), s.Padding(12, 16), s.Radius(14), s.Background(pal.hover), s.Margin(4, 0, 22, 0)).Children(func() {
		ui.Icon(iconInfo).Style(square(14), s.NoShrink(true), s.AlignSelf(s.Start), s.TextColor(pal.muted), s.Margin(2, 0, 0, 0))
		ui.Text(text).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(pal.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0))
	})
}

// weekPlayButtons are the buttons that play the week's songs, in order or
// shuffled.
func (a *app) weekPlayButtons(tracks []music.Track) {
	ui.Row().Key("buttons").Style(s.Gap(10), s.Wrap(true), s.Margin(0, 0, 18, 0)).Children(func() {
		pillButton(iconPlay, "播放全部", pal.accent, pal.onAccent).Key("play").OnClick(func() {
			a.playList(tracks, false)
		})
		softPill(iconShuffle, "随机播放", pal.text).Key("shuffle").OnClick(func() {
			a.playList(tracks, true)
		})
	})
}

// thisWeekPage is the week now is in.
func (a *app) thisWeekPage() {
	type day struct {
		start time.Time
		today int
	}
	by(func() day {
		now := time.Now()
		return day{weekStartOf(now), weekdayOf(now)}
	}, func(d day) {
		start, today := d.start, d.today
		tracks := func() []music.Track { return a.ledgerTracks(a.weekTracks(a.report(start))) }
		type data struct {
			r, last        *weekReport
			secs, liked    int
			days, lastDays [7]int
			ne, lastNE     bool
			change         string
		}
		header := func() {
			sub := fmt.Sprintf("%s · 第 %d 周", weekRange(start), weekNumber(start))
			if left := 6 - today; left > 0 {
				sub += fmt.Sprintf(" · 还剩 %d 天", left)
			} else {
				sub += " · 今天是最后一天"
			}
			a.weekHead("本周听歌", just(sub))
			by(func() data {
				k := data{r: a.report(start), last: a.report(start.AddDate(0, 0, -7)), liked: a.likeRevision}
				if len(k.r.songs) > 0 {
					k.secs, k.days, k.ne = a.weekHeard(k.r)
					_, k.lastDays, k.lastNE = a.weekHeard(k.last)
					k.change = sameSpanChange(k.r, k.last, k.days, k.lastDays, k.ne, k.lastNE, today, time.Now())
				}
				return k
			}, func(k data) {
				r := k.r
				if len(r.songs) == 0 {
					a.empty("这周还没有听歌记录")
					return
				}
				list := a.ledgerTracks(a.weekTracks(r))
				a.weekPlayButtons(list)
				a.weekFigures(r, k.secs, k.ne, k.change)
				a.weekTime(r, &k.days, &k.lastDays, today)
				a.weekRanks(r, list)
				a.weekFacts(r, time.Now())
				a.weekNote("按北京时间算一周（周日到周六）。这周在 Cloudy 听的歌都计入了" + accountSourceName() + "时，时长和每天的分钟数用" + accountSourceName() + "「听歌足迹」的数字，几分钟后更新；否则按 Cloudy 记下的算。歌曲、歌手、专辑按逐次播放记录，手机等其他设备从" + accountSourceName() + "补记，满 30 秒才算。")
				a.weekSection("这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
			})
		}
		a.toolRows(tracks, true, header)
	})
}

// pastWeeks is the weeks before this one that the ledger has, the earliest
// first, and which of them 往期 shows.
func (a *app) pastWeeks() (weeks []time.Time, pick time.Time) {
	weeks = listenWeeks(a.ledger().plays, time.Now())
	weeks = weeks[:len(weeks)-1] // not this one
	if len(weeks) == 0 {
		return weeks, pick
	}
	pick = weeks[len(weeks)-1]
	for _, w := range weeks {
		if w.Unix() == a.week.pick {
			pick = w
		}
	}
	return weeks, pick
}

// pastWeekPage is one of the weeks before this one, chosen from a strip of
// them.
func (a *app) pastWeekPage() {
	sub := func() string {
		weeks, _ := a.pastWeeks()
		if len(weeks) == 0 {
			return "还没有往期记录"
		}
		return fmt.Sprintf("记录了 %d 周 · 从 %s 开始", len(weeks), weeks[0].Format("2006.01.02"))
	}
	when(func() bool {
		weeks, _ := a.pastWeeks()
		return len(weeks) == 0
	}, func() {
		a.toolRows(func() []music.Track { return nil }, true, func() {
			a.weekHead("往期", sub)
			a.empty("上周及以前还没有听歌记录，过完这周就有了")
		})
	}, func() {
		tracks := func() []music.Track {
			_, pick := a.pastWeeks()
			return a.ledgerTracks(a.weekTracks(a.report(pick)))
		}
		type data struct {
			n                int
			pick             int64
			r, before        *weekReport
			secs, beforeSecs int
			days, beforeDays [7]int
			ne, beforeNE     bool
			// shown is the strip's weeks' seconds added up: it changes as
			// NetEase's figures of them come.
			shown, liked int
		}
		a.toolRows(tracks, true, func() {
			a.weekHead("往期", sub)
			by(func() data {
				weeks, pick := a.pastWeeks()
				if len(weeks) == 0 {
					return data{}
				}
				k := data{n: len(weeks), pick: pick.Unix(), r: a.report(pick), before: a.report(pick.AddDate(0, 0, -7)), liked: a.likeRevision}
				for _, w := range weeks[max(0, len(weeks)-12):] {
					secs, _, _ := a.weekHeard(a.report(w))
					k.shown += secs
				}
				if len(k.r.songs) > 0 {
					k.secs, k.days, k.ne = a.weekHeard(k.r)
					k.beforeSecs, k.beforeDays, k.beforeNE = a.weekHeard(k.before)
				}
				return k
			}, func(k data) {
				weeks, pick := a.pastWeeks()
				if k.r == nil || len(weeks) == 0 {
					return
				}
				r := k.r
				list := a.ledgerTracks(a.weekTracks(r))
				a.weekStrip(weeks, pick)
				a.weekPicker(weeks, pick, r, list)
				if len(r.songs) == 0 {
					a.empty("这一周没有听歌记录")
					return
				}
				change := ""
				if d := percentChange(k.secs, k.beforeSecs); d != "" && k.ne == k.beforeNE {
					change = "比前一周 " + d
				}
				a.weekFigures(r, k.secs, k.ne, change)
				a.weekTime(r, &k.days, &k.beforeDays, -1)
				a.weekRanks(r, list)
				a.weekFacts(r, time.Now())
				a.weekSection("这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
			})
		})
	})
}

// weekStrip is the last weeks, each a bar as long as it was listened to:
// one clicked shows it.
func (a *app) weekStrip(weeks []time.Time, pick time.Time) {
	shown := weeks[max(0, len(weeks)-12):]
	most := 1
	for _, w := range shown {
		secs, _, _ := a.weekHeard(a.report(w))
		most = max(most, secs)
	}
	a.weekCard().Key("strip").Style(s.Margin(0, 0, 16, 0)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.End), s.Height(118)).Children(func() {
			for _, w := range shown {
				r := a.report(w)
				secs, _, _ := a.weekHeard(r)
				on := w.Equal(pick)
				b := ui.ButtonBase().Key(w.Unix()).Style(s.Direction(s.Vertical), s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(64), s.Height(118),
					s.Justify(s.End), s.Align(s.Stretch), s.Gap(5)).Label(weekRange(w) + " · " + weekLength(secs))
				over := hovering(b)
				b.OnClick(func() { a.week.pick = w.Unix() })
				b.Children(func() {
					ui.Text(fmt.Sprintf("%.1f", float32(secs)/3600)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(pal.muted), s.TextAlign(s.Center), s.SingleLine(true))
					fill := now(func() s.Color {
						switch {
						case on:
							return pal.accent
						case over.Get():
							return pal.accent.Alpha(0.65)
						}
						return pal.accent.Alpha(0.45)
					})
					bar := ui.Box().Style(s.Width(s.Percent(100)), s.Height(max(4, 80*float32(secs)/float32(most))), s.Radius(8))
					if r.partial {
						bar.Style(s.Background(func() s.Color { return fill().Alpha(0.25) }), s.BorderWidth(1), s.BorderColor(fill), s.BorderStyle(s.Dashed))
					} else {
						bar.Style(s.Background(fill))
					}
					label := ui.Text(fmt.Sprintf("%d.%02d", w.Month(), w.Day())).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextAlign(s.Center), s.SingleLine(true))
					if on {
						label.Style(s.FontWeight(700))
					} else {
						label.Style(s.TextColor(pal.muted))
					}
				})
			}
		})
		ui.Text("柱子显示每周的收听时长。虚线表示该周的播放记录可能不完整。").Style(s.FontSize(12), s.TextColor(pal.muted))
	})
}

// weekPicker is the week shown, the buttons to the ones beside it, and
// what can be done with it.
func (a *app) weekPicker(weeks []time.Time, pick time.Time, r *weekReport, tracks []music.Track) {
	at := 0
	for i, w := range weeks {
		if w.Equal(pick) {
			at = i
		}
	}
	ui.Row().Key("picker").Style(s.Gap(12), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Margin(0, 0, 16, 0)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			iconButton(iconBack, 16, pal.text, "上一周").Key("prev").Disabled(at == 0).OnClick(func() {
				if at > 0 {
					a.week.pick = weeks[at-1].Unix()
				}
			})
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(weekRange(pick)).Style(s.FontSize(22), s.FontWeight(700), s.FontFeatures("tnum"))
				ui.Textf("第 %d 周", weekNumber(pick)).Style(s.FontSize(12), s.TextColor(pal.muted))
			})
			iconButton(iconForward, 16, pal.text, "下一周").Key("next").Disabled(at == len(weeks)-1).OnClick(func() {
				if at < len(weeks)-1 {
					a.week.pick = weeks[at+1].Unix()
				}
			})
			chip := "已结束"
			if r.partial {
				chip = "记录可能不完整"
			}
			ui.Text(chip).Style(s.FontSize(12), s.FontWeight(600), s.Padding(5, 10), s.Radius(999), s.Background(pal.accent.Alpha(0.14)))
		})
		if len(tracks) == 0 {
			return
		}
		ui.Row().Style(s.Gap(10)).Children(func() {
			pillButton(iconPlay, "播放这一周", pal.accent, pal.onAccent).Key("play").OnClick(func() {
				a.playList(tracks, false)
			})
			softPill(iconListPlus, "存为歌单", pal.text).Key("save").OnClick(func() {
				a.newPlaylistOf(tracks)
				if a.naming.open {
					a.naming.name = "听歌周报 " + weekRange(pick)
				}
			})
		})
	})
}

// sameSpanChange says how this week compares with the same part of the one
// before, or "" when it cannot: nothing to compare with, or one week's
// figures NetEase's and the other's the ledger's. NetEase gives whole days,
// so with its figures the same part is the days up to yesterday.
func sameSpanChange(r, last *weekReport, days, lastDays [7]int, ne, lastNE bool, today int, now time.Time) string {
	if ne != lastNE {
		return ""
	}
	cur, before, label := r.secs, last.secsUntil(now.AddDate(0, 0, -7)), "比上周同期 "
	if ne {
		cur, before = 0, 0
		for i := range today {
			cur += days[i]
			before += lastDays[i]
		}
	}
	if d := percentChange(cur, before); d != "" {
		return label + d
	}
	return ""
}

// weekFigures is the week's four figures: how long, how many songs, how
// many new and where they were played. secs is how long, ne whether that is
// NetEase's figure, and change how it compares, if it can.
func (a *app) weekFigures(r *weekReport, secs int, ne bool, change string) {
	a.weekGrid("figures", 200, 4, func() {
		note := "按实际听的秒数"
		if ne {
			note = accountSourceName()
		}
		if change != "" {
			note += " · " + change
		}
		a.weekTile("time", "听歌时长", weekLength(secs), note, nil)
		a.weekTile("songs", "听过的歌", fmt.Sprintf("%d 首", len(r.songs)), fmt.Sprintf("%d 位歌手 · 共播放 %d 次", len(r.artists), r.count), nil)
		if r.freshKnown {
			a.weekTile("fresh", "新发现", fmt.Sprintf("%d 首", r.fresh), "这周第一次听到的歌", nil)
		} else {
			liked := 0
			for i := range r.songs {
				if a.isLiked(&r.songs[i].Track) {
					liked++
				}
			}
			a.weekTile("liked", "红心的歌", fmt.Sprintf("%d 首", liked), fmt.Sprintf("占这周听过的 %d%%", liked*100/max(1, len(r.songs))), nil)
		}
		n := r.phone + r.computer
		value, note := "—", ""
		if n > 0 {
			pc := (r.computer*100 + n/2) / n
			value, note = fmt.Sprintf("电脑 %d%%", pc), fmt.Sprintf("手机 %d%%", 100-pc)
		}
		a.weekTile("devices", "在哪听", value, note, func() {
			if n == 0 {
				return
			}
			ui.Row().Style(s.Height(8), s.Radius(999), s.Overflow(s.ClipY), s.Background(pal.hover)).Children(func() {
				if r.computer > 0 {
					ui.Box().Style(s.Grow(float32(r.computer)), s.Basis(0), s.Height(8), s.Background(pal.accent))
				}
				if r.phone > 0 {
					ui.Box().Style(s.Grow(float32(r.phone)), s.Basis(0), s.Height(8), s.Background(pal.accent.Alpha(0.35)))
				}
			})
		})
	})
}

// weekTime is how long each day was listened to, beside the week before's
// and, today being in the week (not -1), with the days to come flat; and
// the hours of the day the plays started at.
func (a *app) weekTime(r *weekReport, days, last *[7]int, today int) {
	a.weekGrid("when", 380, 2, func() {
		a.weekCard().Key("days").Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("每天听了多久").Style(s.FontSize(16), s.FontWeight(700))
				ui.Row().Style(s.Gap(12)).Children(func() {
					weekLegend(pal.accent, "这周", pal.muted)
					weekLegend(pal.text.Alpha(0.14), "前一周", pal.muted)
				})
			})
			most := 1
			for i := range 7 {
				most = max(most, days[i], last[i])
			}
			const tall = 120
			ui.Row().Style(s.Height(tall+18), s.Gap(6), s.Align(s.End)).Children(func() {
				for i := range 7 {
					ui.Column().Key(i).Style(s.Grow(1), s.Basis(0), s.Height(tall+18), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).
						Tooltip(fmt.Sprintf("周%s · %s", weekdays[i], weekLength(days[i]))).Children(func() {
						if days[i] > 0 {
							ui.Text(fmt.Sprint(days[i]/60)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(pal.muted))
						}
						ui.Row().Style(s.Gap(3), s.Align(s.End), s.Height(tall)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(max(2, tall*float32(last[i])/float32(most))), s.Radius(3), s.Background(pal.text.Alpha(0.14)))
							if today >= 0 && i > today {
								ui.Box().Style(s.Width(14), s.Height(8), s.Radius(4), s.BorderWidth(1), s.BorderColor(pal.faint), s.BorderStyle(s.Dashed))
								return
							}
							fill := pal.accent.Alpha(0.6)
							if i == today {
								fill = pal.accent
							}
							ui.Box().Style(s.Width(14), s.Height(max(2, tall*float32(days[i])/float32(most))), s.Radius(4), s.Background(fill))
						})
					})
				}
			})
			ui.Row().Style(s.Gap(6)).Children(func() {
				for i := range 7 {
					t := ui.Text(weekdays[i]).Style(s.Grow(1), s.Basis(0), s.FontSize(12), s.TextAlign(s.Center))
					if i == today {
						t.Style(s.FontWeight(700))
					} else {
						t.Style(s.TextColor(pal.muted))
					}
				}
			})
			ui.Text("柱子上的数字是分钟").Style(s.FontSize(11.5), s.TextColor(pal.muted))
		})
		a.weekCard().Key("hours").Children(func() {
			ui.Text("一天里什么时候听").Style(s.FontSize(16), s.FontWeight(700))
			most := 1
			for _, n := range r.hours {
				most = max(most, n)
			}
			ui.Row().Style(s.Height(64), s.Gap(3)).Children(func() {
				for h, n := range r.hours {
					fill := pal.hover
					if n > 0 {
						fill = pal.accent.Alpha(0.15 + 0.85*float32(n)/float32(most))
					}
					ui.Box().Key(h).Style(s.Grow(1), s.Basis(0), s.Height(64), s.Radius(4), s.Background(fill)).Tooltip(fmt.Sprintf("%d 点 · %d 首", h, n))
				}
			})
			ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
				for _, h := range []int{0, 6, 12, 18, 24} {
					ui.Textf("%d 点", h).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(pal.muted))
				}
			})
			peak, night := 0, 0
			for h, n := range r.hours {
				if n > r.hours[peak] {
					peak = h
				}
				if h >= 22 || h < 5 {
					night += n
				}
			}
			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				weekChip(fmt.Sprintf("最常在 %d 点前后听", peak))
				if r.count > 0 {
					weekChip(fmt.Sprintf("夜里（22 点到 5 点）听的占 %d%%", night*100/r.count))
				}
			})
			ui.Text("按这台电脑的时间").Style(s.FontSize(11.5), s.TextColor(pal.muted))
		})
	})
}

func weekLegend(fill s.Color, label string, color s.Color) {
	ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
		ui.Box().Style(square(10), s.Radius(3), s.Background(fill))
		ui.Text(label).Style(s.FontSize(12), s.TextColor(color))
	})
}

func weekChip(text string) {
	ui.Text(text).Style(s.FontSize(12.5), s.Padding(5, 11), s.Radius(999), s.Background(pal.accent.Alpha(0.12)))
}

// weekRanks is the week's first ten songs as bars as long as they were
// played, each playing the week from it; its singers and its albums.
func (a *app) weekRanks(r *weekReport, tracks []music.Track) {
	a.weekSection("最常听的歌", "次数 · 听了多久")
	top := max(1, r.songs[0].Plays)
	grid(func() int {
		if a.weekInner() >= 760 {
			return 2
		}
		return 1
	}).Key("top-ten").Style(s.GapX(32), s.GapY(6), s.Margin(0, 0, 18, 0)).Children(func() {
		for i := range min(10, len(r.songs)) {
			song := &r.songs[i]
			b := ui.ButtonBase().Key(playKey(&song.Track)).Style(s.Gap(12), s.Align(s.Center), s.Padding(4), s.Radius(8), s.MinWidth(0),
				s.Hover(s.Background(pal.hover))).Label("播放 " + song.Track.Name)
			b.OnClick(func() { a.playPicked(tracks, i) })
			b.Children(func() {
				ui.Text(fmt.Sprint(i+1)).Style(s.Width(20), s.FontSize(13), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(pal.muted))
				ui.Box().Style(square(40), s.Radius(8), s.NoShrink(true), s.Overflow(s.ClipY)).Children(func() {
					a.coverFill(func() string { return song.Track.Album.ImageURL }, 100, 8)
				})
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(song.Track.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
						ui.Textf("%d 次 · %s", song.Plays, weekLength(song.Secs)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.muted), s.SingleLine(true), s.NoShrink(true))
					})
					weekShare(float32(song.Plays) / float32(top))
				})
			})
		}
	})
	a.weekGrid("people", 380, 2, func() {
		a.weekCard().Key("artists").Children(func() {
			a.weekCardTitle("最常听的歌手", "")
			for i := range min(5, len(r.artists)) {
				ar := r.artists[i]
				a.weekNameRow(&ar, func() {
					if !ar.Ref.IsZero() {
						a.open(route{page: pageArtist, ref: ar.Ref})
					}
				})
			}
		})
		a.weekCard().Key("albums").Children(func() {
			a.weekCardTitle("最常听的专辑", "")
			grid(just(4)).Style(s.GapX(12), s.GapY(12)).Children(func() {
				for i := range min(4, len(r.albums)) {
					al := r.albums[i]
					b := ui.ButtonBase().Key(i).Style(s.Direction(s.Vertical), s.Gap(6), s.MinWidth(0)).Label(al.Name)
					up := easedOn(hovering(b).Get, ui.Snappy)
					b.OnClick(func() {
						if !al.Ref.IsZero() {
							a.open(route{page: pageAlbum, ref: al.Ref})
						}
					})
					b.Children(func() {
						ui.Box().Style(s.Width(s.Percent(100)), s.AspectRatio(1), s.Radius(14), s.Overflow(s.ClipY),
							s.Shadow(s.BoxShadow{Y: 6, Blur: 14, Spread: -6, Color: pal.cardShade}),
							ui.LivePose(func() s.Transform { return s.Transform{Y: -2 * up.Get()} })).Children(func() {
							a.coverFill(func() string { return al.Cover }, 200, 12)
						})
						ui.Text(al.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
						ui.Textf("%d 次 · %d 首", al.Plays, al.Songs).Style(s.FontSize(11.5), s.TextColor(pal.muted), s.SingleLine(true))
					})
				}
			})
		})
	})
}

// weekShare is a thin bar filled as far as share of it.
func weekShare(share float32) {
	ui.Box().Style(s.Height(4), s.Radius(999), s.Background(pal.hover)).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Width(s.Percent(100*share)), s.Radius(999), s.Background(pal.accent))
	})
}

// nameStatKey keys a row of nameStat.
type nameStatKey struct {
	ref  music.Ref
	name string
}

// weekNameRow is a singer: a cover of theirs, round, their name, their
// songs, and their plays; clicked, open.
func (a *app) weekNameRow(n *nameStat, open func()) {
	// By ID and name: two singers may share a name, or have no ID.
	b := ui.ButtonBase().Key(nameStatKey{n.Ref, n.Name}).Style(s.Gap(12), s.Align(s.Center), s.Padding(3), s.Radius(8),
		s.Hover(s.Background(pal.hover))).Label(n.Name)
	b.OnClick(open)
	b.Children(func() {
		ui.Box().Style(square(36), s.Radius(999), s.NoShrink(true), s.Overflow(s.ClipY)).Children(func() {
			a.coverFill(func() string { return n.Cover }, 100, 18)
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(n.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
			ui.Textf("%d 首", n.Songs).Style(s.FontSize(12), s.TextColor(pal.muted))
		})
		ui.Textf("%d 次", n.Plays).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(pal.muted))
	})
}

// weekFacts are the small things of the week: the latest play at night,
// the song played most in one day, where Cloudy's plays came from, and the
// days in a row.
func (a *app) weekFacts(r *weekReport, now time.Time) {
	days := listenDays(a.ledger().plays)
	streak, from := streakTo(days, now)
	if r.late == nil && r.loop.Plays < 2 && len(r.sources) == 0 && streak < 2 {
		return
	}
	a.weekSection("这周的小事", "")
	a.weekGrid("facts", 220, 4, func() {
		if r.late != nil {
			t := r.late.at().In(time.Local)
			a.weekFact("late", iconMoonStar, "最晚的一次", fmt.Sprintf("周%s %02d:%02d", weekdays[t.Weekday()], t.Hour(), t.Minute()), "还在听《"+r.late.Track.Name+"》")
		}
		if r.loop.Plays >= 2 {
			a.weekFact("loop", iconRepeat, "一天里循环最多", r.loop.Track.Name, fmt.Sprintf("周%s听了 %d 次", weekdays[weekdayOf(r.loopDay)], r.loop.Plays))
		}
		if len(r.sources) > 0 {
			a.weekCard().Key("sources").Style(s.Gap(10)).Children(func() {
				ui.Text("从哪儿点开的").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.muted))
				total := 0
				for _, src := range r.sources {
					total += src.Plays
				}
				shown := r.sources[:min(4, len(r.sources))]
				rest := total
				for _, src := range shown {
					rest -= src.Plays
				}
				alphas := []float32{1, 0.66, 0.4, 0.22}
				ui.Row().Style(s.Height(10), s.Radius(999), s.Overflow(s.ClipY), s.Gap(2)).Children(func() {
					for i, src := range shown {
						ui.Box().Style(s.Grow(float32(src.Plays)), s.Basis(0), s.Height(10), s.Background(pal.accent.Alpha(alphas[i])))
					}
					if rest > 0 {
						ui.Box().Style(s.Grow(float32(rest)), s.Basis(0), s.Height(10), s.Background(pal.text.Alpha(0.12)))
					}
				})
				grid(just(2)).Style(s.GapX(10), s.GapY(6)).Children(func() {
					for i, src := range shown {
						weekLegend(pal.accent.Alpha(alphas[i]), fmt.Sprintf("%s %d%%", src.Name, src.Plays*100/total), pal.text)
					}
					if rest > 0 {
						weekLegend(pal.text.Alpha(0.12), fmt.Sprintf("其他 %d%%", rest*100/total), pal.text)
					}
				})
				ui.Text("只算在 Cloudy 里听的").Style(s.FontSize(11.5), s.TextColor(pal.muted))
			})
		}
		if streak >= 2 {
			a.weekFact("streak", iconFlame, "连续听歌", fmt.Sprintf("%d 天", streak), fmt.Sprintf("从 %d.%02d 起每天都听", from.Month(), from.Day()))
		}
	})
}

// weekFact is one of the week's small things.
func (a *app) weekFact(key string, icon *ui.SVG, label, value, note string) {
	a.weekCard().Key(key).Style(s.Gap(6)).Children(func() {
		// An icon centers itself across what holds it unless told where to go.
		ui.Icon(icon).Style(square(18), s.AlignSelf(s.Start), s.TextColor(pal.accent))
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.muted))
		ui.Text(value).Style(s.FontSize(20), s.FontWeight(700), s.MaxLines(1))
		ui.Text(note).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.MaxLines(2))
	})
}

// allListenPage is all of the listener's listening: NetEase's total and
// all-time ranking, and what Cloudy kept.
func (a *app) allListenPage() {
	tracks := func() []music.Track { return a.ledgerTracks(a.allTracks()) }
	type data struct {
		gen, songs, days, ranked int
		first                    string
		loading, failed          bool
		today                    time.Time
	}
	a.toolRows(tracks, true, func() {
		a.weekHead("全部听歌记录", func() string { return accountSourceName() + "账号的数据 + Cloudy 自己记下的" })
		by(func() data {
			a.loadAllListening()
			l := a.ledger()
			k := data{gen: l.gen, songs: l.total.Songs, days: l.total.Days, ranked: len(l.all), loading: l.allLoading, failed: l.allFailed, today: dayStartOf(time.Now())}
			if len(l.all) > 0 {
				k.first = l.all[0].Track.ID
			}
			return k
		}, func(data) {
			now, l := time.Now(), a.ledger()
			days := listenDays(l.plays)
			list := tracks()
			a.allFigures(l, days, now)
			a.allCalendar(days, l.since, now)
			a.allRanks(l, list)
			a.weekNote("「累计听过」和「历史最常听」来自" + accountSourceName() + "账号，含手机上听的；在 Cloudy 里听的，打开「计入" + accountSourceName() + "听歌记录」后才算进去。时长、天数和日历是 Cloudy 自己记下的。")
			if len(list) > 0 {
				a.weekSection("历史最常听的歌", fmt.Sprintf(accountSourceName()+"「所有时间」排行 · %d 首", len(list)))
			}
		})
	})
}

// allFigures is NetEase's total, with the next round number, and the
// ledger's figures.
func (a *app) allFigures(l *listenState, days map[int64]int, now time.Time) {
	secs, songs, weeks := 0, map[string]bool{}, map[int64]int{}
	for i := range l.plays {
		secs += l.plays[i].Secs
		weeks[weekStartOf(l.plays[i].at()).Unix()] += l.plays[i].Secs
		songs[playKey(&l.plays[i].Track.Track)] = true
	}
	var best time.Time
	bestSecs := 0
	for _, w := range listenWeeks(l.plays, now) {
		if n := weeks[w.Unix()]; n > bestSecs {
			best, bestSecs = w, n
		}
	}
	first := now
	if len(l.plays) > 0 {
		first = l.plays[0].at()
	}
	span := int(dayStartOf(now).Sub(dayStartOf(first))/(24*time.Hour)) + 1
	a.weekGrid("all", 300, 2, func() {
		ui.Column().Key("hero").Style(s.Padding(22, 24), s.Radius(20), s.Gap(10), s.Background(pal.accent), s.TextColor(pal.onAccent), s.Justify(s.Center)).Children(func() {
			ui.Text("这个账号在"+accountSourceName()+"累计听过").Style(s.FontSize(13), s.Opacity(0.85))
			total := l.total.Songs
			if total == 0 && (l.allLoading || l.allFailed) {
				word := "正在读取…"
				if !l.allLoading {
					word = "没有读到"
				}
				ui.Text(word).Style(s.FontSize(28), s.FontWeight(700))
				return
			}
			ui.Row().Style(s.Gap(6), s.Align(s.End)).Children(func() {
				ui.Text(groupDigits(total)).Style(s.FontSize(48), s.FontWeight(800), s.LetterSpacing(-1), s.FontFeatures("tnum"))
				ui.Text("首").Style(s.FontSize(18), s.Margin(0, 0, 8, 0))
			})
			next := (total/1000 + 1) * 1000
			ui.Box().Style(s.Height(8), s.Radius(999), s.Background(pal.onAccent.Alpha(0.22))).Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Width(s.Percent(float32(total%1000)/10)), s.Radius(999), s.Background(pal.onAccent))
			})
			line := fmt.Sprintf("再听 %d 首就到 %s 首", next-total, groupDigits(next))
			if l.total.Days > 0 {
				line += fmt.Sprintf(" · 注册第 %s 天", groupDigits(l.total.Days))
			}
			ui.Text(line).Style(s.FontSize(13), s.Opacity(0.9))
		})
		grid(just(2)).Key("mine").Style(s.GapX(14), s.GapY(14)).Children(func() {
			since := time.UnixMilli(l.since).In(beijing)
			a.weekTile("secs", "Cloudy 记下的时长", weekLength(secs), fmt.Sprintf("逐次记录起算日 %d.%02d.%02d", since.Year(), since.Month(), since.Day()), nil)
			a.weekTile("count", "播放次数", groupDigits(len(l.plays))+" 次", groupDigits(len(songs))+" 首不同的歌", nil)
			a.weekTile("days", "听歌的天数", fmt.Sprintf("%d / %d 天", len(days), span), fmt.Sprintf("最长连续 %d 天", longestStreak(days)), nil)
			if bestSecs > 0 {
				a.weekTile("best", "听得最多的一周", fmt.Sprintf("%d.%02d 那周", best.Month(), best.Day()), weekLength(bestSecs), nil)
			} else {
				a.weekTile("best", "听得最多的一周", "—", "", nil)
			}
		})
	})
}

// groupDigits writes n with commas, as 10,016.
func groupDigits(n int) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// allCalendar is the last 26 weeks, a column each, a square a day as dark
// as it was listened to; the days before the ledger began are outlined.
func (a *app) allCalendar(days map[int64]int, since int64, now time.Time) {
	const weeks = 26
	first := weekStartOf(now).AddDate(0, 0, -7*(weeks-1))
	today := dayStartOf(now)
	sinceDay := dayStartOf(time.UnixMilli(since))
	most := 1
	for _, n := range days {
		most = max(most, n)
	}
	a.weekCard().Key("calendar").Style(s.Margin(0, 0, 14, 0)).Children(func() {
		ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("每天听了多少").Style(s.FontSize(16), s.FontWeight(700))
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Text("少").Style(s.FontSize(11.5), s.TextColor(pal.muted))
				for _, k := range []float32{0, 0.25, 0.5, 0.75, 1} {
					fill := pal.hover
					if k > 0 {
						fill = pal.accent.Alpha(0.15 + 0.85*k)
					}
					ui.Box().Style(square(11), s.Radius(3), s.Background(fill))
				}
				ui.Text("多").Style(s.FontSize(11.5), s.TextColor(pal.muted))
			})
		})
		ui.Row().Style(s.Gap(4)).Children(func() {
			for w := range weeks {
				ui.Column().Key(w).Style(s.Grow(1), s.Basis(0), s.Gap(4), s.MaxWidth(20)).Children(func() {
					for d := range 7 {
						day := first.AddDate(0, 0, 7*w+d)
						cell := ui.Box().Key(d).Style(s.Width(s.Percent(100)), s.AspectRatio(1), s.Radius(3))
						n := days[day.Unix()]
						tip := fmt.Sprintf("%d.%02d · %s", day.Month(), day.Day(), weekLength(n))
						switch {
						case day.After(today):
						case day.Before(sinceDay) && n == 0:
							cell.Style(s.BorderWidth(1), s.BorderColor(pal.hairline))
							tip = fmt.Sprintf("%d.%02d · 还没开始记录", day.Month(), day.Day())
						case n == 0:
							cell.Style(s.Background(pal.hover))
						default:
							cell.Style(s.Background(pal.accent.Alpha(0.15 + 0.85*float32(n)/float32(most))))
						}
						cell.Tooltip(tip)
					}
				})
			}
		})
		ui.Text("最近 26 周，一列一周，从上到下是周日到周六（北京时间）。").Style(s.FontSize(11.5), s.TextColor(pal.muted))
	})
}

// allRanks is NetEase's all-time first eight as bars, and the singers its
// hundred add up to.
func (a *app) allRanks(l *listenState, tracks []music.Track) {
	if len(l.all) == 0 {
		if l.allLoading {
			a.empty("正在读取" + accountSourceName() + "的历史排行…")
		}
		return
	}
	a.weekGrid("ranks", 380, 2, func() {
		a.weekCard().Key("all-top").Children(func() {
			a.weekCardTitle("历史最常听", accountSourceName()+"「所有时间」排行")
			top := max(1, l.all[0].Plays)
			for i := range min(8, len(l.all)) {
				song := &l.all[i]
				b := ui.ButtonBase().Key(song.Track.ID).Style(s.Gap(12), s.Align(s.Center), s.Padding(3), s.Radius(8),
					s.Hover(s.Background(pal.hover))).Label("播放 " + song.Track.Name)
				b.OnClick(func() { a.playPicked(tracks, i) })
				b.Children(func() {
					ui.Text(fmt.Sprint(i+1)).Style(s.Width(18), s.FontSize(13), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(pal.muted))
					ui.Box().Style(square(36), s.Radius(8), s.NoShrink(true), s.Overflow(s.ClipY)).Children(func() {
						a.coverFill(func() string { return song.Track.Album.ImageURL }, 100, 8)
					})
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(5)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(song.Track.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
							ui.Textf("%d 次", song.Plays).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.muted), s.NoShrink(true))
						})
						weekShare(float32(song.Plays) / float32(top))
					})
				})
			}
		})
		a.weekCard().Key("all-artists").Children(func() {
			a.weekCardTitle("一直在听的歌手", "按历史排行加起来")
			artists := rankedArtists(l.all)
			for i := range min(8, len(artists)) {
				ar := artists[i]
				a.weekNameRow(&ar, func() {
					if !ar.Ref.IsZero() {
						a.open(route{page: pageArtist, ref: ar.Ref})
					}
				})
			}
		})
	})
}

// weekdayShort names t's day of the week in one character, 一 to 日.
func weekdayShort(t time.Time) string {
	return [...]string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
}
