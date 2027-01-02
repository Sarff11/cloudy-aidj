package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener's past daily recommendations: the days NetEase still keeps,
// and the songs of the day picked among them.

// historyDaily is what the page has of them: the days, the one picked, and
// the songs of the days fetched while the page was open.
type historyDaily struct {
	forUser int64     // the account the days are of
	asked   bool      // the days were asked for
	at      time.Time // when they were

	days    []string // newest first, YYYY-MM-DD
	note    string   // NetEase's words: how many it keeps, or why there are none
	daysErr string

	date    string // the day picked
	songs   []music.Track
	cache   map[string][]music.Track // the days answered this time
	err     string
	loading bool
	gen     int             // bumped as another day is picked, to drop that day's answer
	scroll  *ui.ScrollState // the row of days
}

// The account's source's, through variables so tests answer without it.
var (
	historyDates = func() (*music.HistoryDays, error) {
		d := accountExtensions().Discover
		if d == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return d.HistoryDates(ctx)
	}
	historySongs = func(date string) ([]music.Track, error) {
		d := accountExtensions().Discover
		if d == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		songs, err := d.HistoryDaily(ctx, date)
		music.FromSource(accountSource(), songs)
		return songs, err
	}
)

// loadHistoryDays asks for the days NetEase keeps of the listener's daily
// recommendations, and then for the newest of them: once per account, and
// again as another day's are out, with Cloudy open overnight.
func (a *app) loadHistoryDays() {
	if a.profile == nil {
		a.hist = historyDaily{}
		return
	}
	h, now := &a.hist, time.Now()
	same := h.asked && h.forUser == a.uid()
	if same && !dailyRenewed(h.at, now) {
		return
	}
	if !same {
		*h = historyDaily{}
	}
	h.forUser, h.asked, h.at = a.uid(), true, now
	gen := a.accountGen
	go func() {
		days, err := historyDates()
		a.post(func() {
			if gen != a.accountGen || h.forUser == 0 {
				return
			}
			if err != nil {
				if len(h.days) == 0 {
					h.daysErr = "历史日推加载失败"
				} else {
					h.at = time.Time{} // these stay, and are asked for again
				}
				return
			}
			newest := h.date == "" || len(h.days) > 0 && h.date == h.days[0]
			h.days = days.Dates
			h.note = days.Note
			if newest && len(h.days) > 0 && h.date != h.days[0] {
				a.pickHistoryDay(h.days[0])
			}
		})
	}()
}

// pickHistoryDay shows the songs NetEase recommended on date, from the cache
// if the page has them, or asks for them. The songs of the day before stay
// until these come.
func (a *app) pickHistoryDay(date string) {
	h := &a.hist
	h.date, h.err = date, ""
	h.gen++
	gen := h.gen
	if songs, ok := h.cache[date]; ok {
		h.songs, h.loading = songs, false
		return
	}
	h.loading = true
	accountGen := a.accountGen
	go func() {
		songs, err := historySongs(date)
		a.post(func() {
			if gen != h.gen || accountGen != a.accountGen {
				return
			}
			h.loading = false
			if err != nil {
				h.err = "历史日推加载失败"
				return
			}
			h.cacheOf(date, withPrivileges(songs, a.privKnown))
		})
	}()
}

// cacheOf shows the songs of day, keeping them for the page.
func (h *historyDaily) cacheOf(day string, songs []music.Track) {
	if h.cache == nil {
		h.cache = make(map[string][]music.Track, len(h.days))
	}
	h.cache[day] = songs
	h.songs, h.loading = songs, false
}

// playHistory plays the songs of the day that can play, saying how many it
// left out.
func (a *app) playHistory(songs []music.Track, shuffled bool) {
	playable := make([]music.Track, 0, len(songs))
	for _, t := range songs {
		if !t.Unavailable {
			playable = append(playable, t)
		}
	}
	if len(playable) == 0 {
		a.say("history", "这些歌暂时都不能播放")
		return
	}
	if left := len(songs) - len(playable); left > 0 {
		a.say("history", fmt.Sprintf("有 %d 首暂时不能播放，已跳过", left))
	}
	a.playList(playable, shuffled)
}

// historyPage shows the days NetEase keeps of the past daily
// recommendations, and the songs of the one picked.
func (a *app) historyPage() {
	const (
		signedOut = iota
		daysFailed
		unasked
		noDays
		fetching
		songsFailed
		noSongs
		listed
	)
	h := &a.hist
	state := func() int {
		switch {
		case a.profile == nil:
			return signedOut
		case h.daysErr != "" && len(h.days) == 0:
			return daysFailed
		case len(h.days) == 0 && !h.asked:
			return unasked
		case len(h.days) == 0:
			return noDays
		case len(h.songs) > 0:
			return listed
		case h.loading:
			return fetching
		case h.err != "":
			return songsFailed
		}
		return noSongs
	}
	again := func() {
		h.asked = false
		a.loadHistoryDays()
	}
	songs := func() []music.Track { return h.songs }
	by(state, func(state int) {
		switch state {
		case signedOut:
			a.centered(func() string { return "登录后才能查看历史日推" }, nil)
			return
		case daysFailed:
			a.centered(func() string { return h.daysErr }, again)
			return
		case unasked:
			a.centered(func() string { return "" }, nil)
			return
		case noDays:
			a.centered(func() string {
				if h.note != "" {
					return h.note
				}
				return "还没有可以回看的每日推荐"
			}, again)
			return
		}
		sh := a.pageShimmer()
		header := func() {
			ui.Column().Style(s.Gap(10), s.Padding(0, 0, 24, 0)).Children(func() {
				ui.Text("每日推荐").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
				ui.Text("历史日推").Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6))
				ui.Text(now(func() string { return fmt.Sprintf("%s · %s · %d 首", h.date, dayWord(h.date), len(h.songs)) })).Style(s.FontSize(13), s.TextColor(pal.muted))
				ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0)).Children(func() {
					pillButton(iconPlay, "播放全部", pal.accent, pal.onAccent).OnClick(func() { a.playHistory(h.songs, false) })
					softPill(iconShuffle, "随机播放", pal.text).OnClick(func() { a.playHistory(h.songs, true) })
					a.batchEntry()
				})
				if h.scroll == nil {
					h.scroll = ui.NewScrollState()
				}
				ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(36+barLane), s.Gap(8)).TrackScroll(h.scroll).Children(func() {
					each(func() []string { return h.days }, func(_ int, day *string) {
						by(func() bool { return *day == h.date }, func(on bool) {
							pick := func() { a.pickHistoryDay(*day) }
							if on {
								pillButton(nil, dayWord(*day), pal.accent, pal.onAccent).OnClick(pick)
							} else {
								softPill(nil, dayWord(*day), pal.text).OnClick(pick)
							}
						})
					})
				})
				when(func() bool { return h.note != "" }, func() {
					ui.Text(now(func() string { return h.note })).Style(s.FontSize(12), s.TextColor(pal.faint))
				})
			})
		}
		// The day picked, asked for again.
		retry := func() { a.pickHistoryDay(h.date) }
		switch state {
		case fetching:
			a.trackSkeleton(sh, true, header)
		case songsFailed:
			a.trackRows(songs, true, header, func() { a.historyNothing(h.err, retry) })
		case noSongs:
			a.trackRows(songs, true, header, func() { a.historyNothing("这一天没有记录", retry) })
		default:
			a.trackRows(songs, true, header)
		}
	})
}

// historyNothing says why the day picked shows no songs, with a retry if it
// can be asked for again.
func (a *app) historyNothing(msg string, retry func()) {
	ui.Column().Style(s.Padding(0, 0, 40, 0), s.Gap(10)).Children(func() {
		width := now(func() float32 { return a.wc.Size().Get().Width - 2*pagePad })
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(pal.muted), s.TextAlign(s.Center), s.Width(width))
		if retry != nil {
			a.retryButton("重试", retry).Style(s.AlignSelf(s.Center))
		}
	})
}

// dayWord names a day as the page shows it: 11/18, and its weekday.
func dayWord(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return fmt.Sprintf("%d/%d %s", int(t.Month()), t.Day(), weekdayShort(t))
}
