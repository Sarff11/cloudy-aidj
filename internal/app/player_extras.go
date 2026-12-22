package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// toggleLyricTrans shows or hides the translations of lyrics, and says
// which, as the player bar's button does.
func (a *app) toggleLyricTrans() {
	a.settings.LyricTrans = !a.settings.LyricTrans
	if a.settings.LyricTrans {
		a.settings.LyricRoman = false // the one or the other under a line
	}
	a.changed()
	if a.settings.LyricTrans {
		a.say("lyric-trans", "已显示歌词翻译")
	} else {
		a.say("lyric-trans", "已隐藏歌词翻译")
	}
	a.redraw()
}

// lyricUnder is what shows under each line of the lyrics on Now Playing
// (lyricUnderLabels): nothing, its translation (意译) or how it reads
// (音译), in the one place (1.4.0, the user's ask).
func (a *app) lyricUnder() int {
	switch s := &a.settings; {
	case s.LyricTrans:
		return 1
	case s.LyricRoman:
		return 2
	}
	return 0
}

var lyricUnderLabels = []string{"原文", "意译", "音译"}

// setLyricUnder shows i of lyricUnderLabels under each line.
func (a *app) setLyricUnder(i int) {
	s := &a.settings
	s.LyricTrans, s.LyricRoman = i == 1, i == 2
	a.changed()
	a.redraw()
}

// addToPlaylistMenu opens, above the player bar's button b, the playlists
// the song tr can be added to; signed out, it asks the listener to sign in.
func (a *app) addToPlaylistMenu(b ui.Element, tr *music.Track) {
	if a.profile == nil {
		a.toast = "登录后才能添加到歌单"
		a.openLogin()
		a.redraw()
		return
	}
	if tr.Source != accountRef("").Source && tr.Source != music.Local {
		return
	}
	acts := a.playlistActions(tr, music.Ref{})
	if len(acts) == 0 || len(acts[0].sub) == 0 {
		return
	}
	// The submenu's groups, as a menu of their own: new, then the lists.
	a.menuBelow(b, false, acts[0].sub, a.songHead(tr))
}

// podcastSpeeds are the speeds episodes play at, their pitch kept.
var podcastSpeeds = []float64{0.75, 1, 1.25, 1.5, 1.75, 2}

// speedLabel says a speed as players do: 1.5×.
func speedLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + "×"
}

// setPodcastSpeed has episodes play at v, the one playing too.
func (a *app) setPodcastSpeed(v float64) {
	if v == 1 {
		v = 0
	}
	a.settings.PodcastSpeed = v
	a.pl.SetPodcastSpeed(v)
	a.changed()
	a.redraw()
}

// speedButton is an episode's speed in Now Playing: a click goes to the
// next of podcastSpeeds, after the last back to the first.
func (a *app) speedButton() {
	speed := func() float64 {
		if v := a.settings.PodcastSpeed; v > 0 {
			return v
		}
		return 1
	}
	ui.ButtonBase().Label("播放速度").FocusRing(false).Style(s.Height(18), s.PaddingX(7), s.Radius(999), s.Align(s.Center),
		s.Background(white.Alpha(0.12)), s.Hover(s.Background(white.Alpha(0.2)))).Children(func() {
		ui.Text(now(func() string { return speedLabel(speed()) })).
			Style(s.FontSize(10.5), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.85)))
	}).OnClick(func() {
		cur, next := speed(), podcastSpeeds[0]
		for i, v := range podcastSpeeds {
			if v == cur && i+1 < len(podcastSpeeds) {
				next = podcastSpeeds[i+1]
			}
		}
		a.setPodcastSpeed(next)
		a.say("speed", "播放速度 "+speedLabel(next))
	})
}

// podcastSpeedRow chooses the speed of episodes in the settings.
func (a *app) podcastSpeedRow(row func(string, string, func())) {
	row("播客播放速度", "加快或放慢节目，声音的音调保持不变；也可以在播放页点速度切换", func() {
		a.valueSelect(choice{
			label: "播客播放速度",
			at:    func() string { return speedLabel(a.settings.PodcastSpeed) },
			options: func() []string {
				labels := make([]string, len(podcastSpeeds))
				for i, v := range podcastSpeeds {
					labels[i] = speedLabel(v)
				}
				return labels
			},
			pick: func(chosen string) {
				for _, v := range podcastSpeeds {
					if speedLabel(v) == chosen {
						a.setPodcastSpeed(v)
					}
				}
			},
		})
	})
}
