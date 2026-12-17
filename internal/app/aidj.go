package app

import (
	"context"
	"maps"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

const aidjRadio = "fm:" + netease.FMAIDJ

// privateDJ fetches one verified 豆花 private DJ batch; tests replace it.
var privateDJ = netease.PrivateDJ

// iconAIDJ is a broadcast microphone with sound waves for the Douhua toggle.
var iconAIDJ = strokeIcon(`<rect x="9" y="3" width="6" height="10" rx="3"/><path d="M12 16v4"/><path d="M9 20h6"/><path d="M6.5 10.5a5.5 5.5 0 0 0 11 0"/><path d="M3.5 8a8.5 8.5 0 0 0 0 5"/><path d="M20.5 8a8.5 8.5 0 0 1 0 5"/>`)

// aidjSnapshot holds what was playing before the listener switched into Douhua
// companion mode, so toggling it off restores their queue and position.
type aidjSnapshot struct {
	session  player.Session
	playing  bool
	playlist *resumeSource
}

type aidjState struct {
	saved *aidjSnapshot
	gen   int // pl.RadioGeneration() when Douhua took over
}

func (a *app) aidjActive() bool {
	return a.pl.Radio() == aidjRadio || a.radioStarting == aidjRadio
}

func (a *app) hasAIDJSnapshot() bool {
	return a.aidj.saved != nil && a.aidj.gen == a.pl.RadioGeneration()
}

func (a *app) takeAIDJSnapshot() *aidjSnapshot {
	if !a.hasAIDJSnapshot() {
		a.aidj = aidjState{}
		return nil
	}
	snap := a.aidj.saved
	a.aidj = aidjState{}
	return snap
}

func (a *app) snapshotBeforeAIDJ() *aidjSnapshot {
	if a.pl.Radio() == aidjRadio {
		return nil
	}
	s, ok := a.pl.Session()
	if !ok {
		return nil
	}
	s, ok = stripEphemeralSession(s)
	if !ok {
		return nil
	}
	snap := &aidjSnapshot{
		session: s,
		playing: a.pl.Playing(),
	}
	if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
		snap.playlist = &resumeSource{ID: r.from, Songs: maps.Clone(r.songs)}
	}
	return snap
}

// toggleAIDJ turns Douhua private DJ on from any regular playback view, saving
// the current queue, or exits Douhua and restores what was playing before.
func (a *app) toggleAIDJ() {
	if a.radioStarting == aidjRadio {
		a.cancelRadioStart()
		a.say("aidj", "已取消开启豆花伴听")
		return
	}
	if a.pl.Radio() == aidjRadio {
		a.stopAIDJ()
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		a.say("aidj", "请先登录网易云账号，再开启豆花伴听")
		return
	}
	if a.inTogether() {
		a.say("aidj", "一起听进行中，请先退出一起听再开启豆花伴听")
		return
	}
	a.startAIDJ(a.snapshotBeforeAIDJ())
}

// startAIDJ fetches the first verified Douhua batch and starts playing it as a
// native radio, keeping snap to restore when the listener exits Douhua.
func (a *app) startAIDJ(snap *aidjSnapshot) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		a.say("aidj", "请先登录网易云账号，再开启豆花伴听")
		return
	}
	if a.inTogether() {
		a.say("aidj", "一起听进行中，请先退出一起听再开启豆花伴听")
		return
	}
	req := a.requestRadio(aidjRadio)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		var tracks []netease.Track
		var err error
		for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
			tracks, err = privateDJ(ctx, nil)
			if err != nil {
				break
			}
		}
		a.post(func() {
			a.finishAIDJStart(req, snap, tracks, err)
		})
	}()
}

func (a *app) finishAIDJStart(req playRequest, snap *aidjSnapshot, tracks []netease.Track, err error) {
	if !a.acceptRadio(req) {
		return
	}
	if err != nil {
		a.say("aidj", err.Error())
		return
	}
	if len(tracks) == 0 {
		a.say("aidj", "暂时没有可播放的豆花推荐，请稍后再试")
		return
	}
	a.pl.PlayRadio(aidjRadio, tracks, a.aidjFeed())
	if snap != nil {
		a.aidj = aidjState{saved: snap, gen: a.pl.RadioGeneration()}
		a.say("aidj", "已开启豆花伴听，再次点击可恢复原列表")
	} else {
		a.aidj = aidjState{}
		a.say("aidj", "已开启豆花伴听")
	}
}

// stopAIDJ leaves Douhua private DJ and restores the previous playlist and
// position when Douhua was toggled on from regular playback.
func (a *app) stopAIDJ() {
	a.cancelRadioStart()
	if a.pl.Radio() != aidjRadio {
		return
	}
	snap := a.takeAIDJSnapshot()
	if snap != nil && a.pl.RestorePlaying(snap.session, snap.playing) {
		a.resume.from, a.resume.songs, a.resume.gen = 0, nil, a.pl.RadioGeneration()
		if snap.session.Radio != "" {
			a.pl.AttachRadio(snap.session.Radio, a.radioFeed(snap.session.Radio))
		} else if snap.playlist != nil && snap.playlist.ID > 0 && len(snap.playlist.Songs) > 0 {
			a.resume.from, a.resume.songs = snap.playlist.ID, snap.playlist.Songs
		}
		a.say("aidj", "已退出豆花伴听，已恢复原播放列表")
		return
	}
	a.pl.EndRadio()
	a.say("aidj", "已退出豆花伴听")
}

// aidjFeed refills the native radio queue with fresh verified Douhua batches,
// avoiding songs already present in the current queue.
func (a *app) aidjFeed() func(got func([]netease.Track)) {
	return func(got func([]netease.Track)) {
		skip := map[int64]bool{}
		for _, t := range a.pl.Queue() {
			if t.ID > 0 {
				skip[t.ID] = true
			}
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			var tracks []netease.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := privateDJ(ctx, skip)
				if err != nil {
					break
				}
				tracks = more
			}
			a.post(func() { got(tracks) })
		}()
	}
}

// djToggleButton is the quick Douhua companion toggle shown in the player bar
// and Now Playing so listeners can switch in and back out during regular play.
func (a *app) djToggleButton(c *ui.Context, muted, active ui.Color, glyph, size float32) ui.Element {
	on := a.aidjActive()
	ink := muted
	if on {
		ink = active
	}
	tip := "豆花伴听（网易云私人 DJ 原声）"
	switch {
	case a.radioStarting == aidjRadio:
		tip = "正在开启豆花伴听…（点击取消）"
	case a.pl.DJOverlayActive():
		tip = "豆花前奏解读中 · 拖动进度条可跳过，点击退出"
	case a.pl.Radio() == aidjRadio && a.hasAIDJSnapshot():
		tip = "豆花伴听中 · 点击关闭并恢复原列表"
	case a.pl.Radio() == aidjRadio:
		tip = "豆花伴听中 · 点击退出"
	}
	btn := iconButton(c.Key("aidj-toggle"), crisp(iconAIDJ), glyph, ink, "豆花伴听").Size(size, size).Tooltip(tip)
	if btn.Clicked() {
		a.toggleAIDJ()
	}
	return btn
}

// djVoiceBadge labels a playing Douhua commentary clip (or active intro
// voiceover) in Now Playing where a song shows its quality badge.
func (a *app) djVoiceBadge(c *ui.Context) {
	ink := a.pal.accent
	label := "豆花 · 私人 DJ"
	if a.pl.DJOverlayActive() {
		label = "豆花前奏解读中"
	}
	ui.Box(c.Key("dj-voice-badge")).Height(16).Padding(0, 6).Radius(4).Center().Border(1, ink.Alpha(0.65)).
		Label(label).Children(func() {
		ui.Text(c, label).FontSize(9.5).FontWeight(800).LetterSpacing(0.4).TextColor(ink).SingleLine()
	})
}

// stripEphemeralSession removes ephemeral DJ commentary clips (whose signed
// AudioURLs are never persisted) from s while preserving the remaining queue,
// order, and radio name so restarts resume cleanly.
func stripEphemeralSession(s player.Session) (player.Session, bool) {
	hasEphemeral := false
	for i := range s.Queue {
		if s.Queue[i].IsDJAudio() || (s.Queue[i].ID < 0 && s.Queue[i].LocalPath == "") {
			hasEphemeral = true
			break
		}
	}
	if !hasEphemeral {
		return s, len(s.Queue) > 0
	}
	newQueue := make([]netease.Track, 0, len(s.Queue))
	oldToNew := make(map[int]int, len(s.Queue))
	for i, t := range s.Queue {
		if t.IsDJAudio() || (t.ID < 0 && t.LocalPath == "") {
			continue
		}
		oldToNew[i] = len(newQueue)
		newQueue = append(newQueue, t)
	}
	if len(newQueue) == 0 {
		return player.Session{}, false
	}
	newOrder := make([]int, 0, len(newQueue))
	newAt := -1
	pos := s.Position
	for k, oldIdx := range s.Order {
		newIdx, ok := oldToNew[oldIdx]
		if !ok {
			continue
		}
		if k == s.At {
			newAt = len(newOrder)
		} else if k > s.At && newAt < 0 {
			newAt = len(newOrder)
			pos = 0
		}
		newOrder = append(newOrder, newIdx)
	}
	if len(newOrder) == 0 {
		return player.Session{}, false
	}
	if newAt < 0 {
		newAt = len(newOrder) - 1
		pos = 0
	}
	out := s
	out.Queue = newQueue
	out.Order = newOrder
	out.At = newAt
	out.Position = pos
	return out, true
}

// trimRestoredAIDJSession drops stale upcoming songs after s.At when restoring
// a Douhua radio session from disk (whose JSON never persists ephemeral DJIntro
// URLs), so AttachRadio immediately refills fresh tracks with live commentary.
func trimRestoredAIDJSession(s player.Session) player.Session {
	if s.Radio != aidjRadio || s.At < 0 || s.At >= len(s.Order)-1 {
		return s
	}
	keptOrder := s.Order[:s.At+1]
	newQueue := make([]netease.Track, 0, len(keptOrder))
	oldToNew := make(map[int]int, len(keptOrder))
	newOrder := make([]int, 0, len(keptOrder))
	for _, oldIdx := range keptOrder {
		if oldIdx < 0 || oldIdx >= len(s.Queue) {
			return s
		}
		ni, ok := oldToNew[oldIdx]
		if !ok {
			ni = len(newQueue)
			oldToNew[oldIdx] = ni
			newQueue = append(newQueue, s.Queue[oldIdx])
		}
		newOrder = append(newOrder, ni)
	}
	out := s
	out.Queue = newQueue
	out.Order = newOrder
	return out
}
