package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

const aidjRadio = "fm:" + netease.FMAIDJ

// Test hooks so unit tests stay off the network.
var (
	privateDJ       = netease.PrivateDJ
	privateDJIntros = netease.PrivateDJIntros
	verifyDouhua    = netease.VerifyDouhua
)

// NetEase mobile-style private DJ icons: five gently left-curving soundwave
// arcs, with "DJ" in the bottom-right when off and a vivid green indicator dot
// (#54D236) in the bottom-right when active.
const aidjWavePaths = `<path d="M2.8 9.0Q2.2 11.8 2.8 14.6"/><path d="M7.2 6.0Q6.1 11.6 7.2 17.2"/><path d="M11.8 3.5Q10.1 11.8 11.8 20.1"/><path d="M16.2 5.9Q15.4 9.3 15.7 12.6"/><path d="M20.4 8.8Q20.1 10.7 20.3 12.6"/>`

const aidjDJLetters = `<g stroke-width="1.45"><path d="M14.7 15.3L14.0 20.1H15.3C16.9 20.1 17.8 19.0 17.9 17.6C18.0 16.2 17.2 15.3 15.8 15.3Z"/><path d="M22.2 15.3L21.6 18.7C21.4 19.6 20.8 20.1 20.0 20.1C19.6 20.1 19.3 19.9 19.1 19.6"/></g>`

var (
	// iconAIDJOff is the inactive state (five curved waveform bars + "DJ").
	iconAIDJOff = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round">` + aidjWavePaths + aidjDJLetters + `</svg>`))
	// iconAIDJOn is the active state (five curved waveform bars + vivid green
	// dot), drawn with ui.Image so currentColor follows TextColor while the
	// dot keeps its #54D236 green in light, dark, and Now Playing surfaces.
	iconAIDJOn = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round">` + aidjWavePaths + `<circle cx="18.3" cy="17.7" r="2.95" fill="#54D236" stroke="none"/></svg>`))
	// iconAIDJ is the monochrome fallback used inside menus and chips.
	iconAIDJ = iconAIDJOff
)

const (
	aidjHitTTL       = 15 * time.Minute
	aidjMissTTL      = 5 * time.Minute
	aidjCacheMax     = 64
	aidjBatchMax     = 8
	aidjFetchTimeout = 10 * time.Second
)

type djIntroSlot struct {
	done  chan struct{}
	intro *netease.DJIntro
	at    time.Time
}

type djIntroOrderItem struct {
	id   int64
	slot *djIntroSlot
}

type aidjIntroCache struct {
	enabled atomic.Bool
	mu      sync.Mutex
	gen     uint64
	entries map[int64]*djIntroSlot
	order   []djIntroOrderItem
}

// aidjState keeps the in-memory Douhua companion cache pointer and verification
// state. Using a pointer keeps struct app copyable in tests (go vet copylocks).
// Signed commentary URLs stay strictly in memory and are cleared on sign-out.
type aidjState struct {
	verifying bool
	verifyGen int
	cache     *aidjIntroCache
}

// useAIDJ connects the player's Douhua companion callbacks to this app.
func (a *app) useAIDJ() {
	if a.aidj.cache == nil {
		a.aidj.cache = &aidjIntroCache{}
	}
	a.syncAIDJEnabled()
	if a.pl == nil {
		return
	}
	a.pl.DJCompanion = a.aidjEnabled
	a.pl.DJIntroFor = a.aidjIntroFor
	a.pl.DJPrefetch = a.aidjPrefetch
}

// syncAIDJEnabled mirrors the main-thread companion state into an atomic flag
// so background player/fetch goroutines never race on UI fields.
func (a *app) syncAIDJEnabled() bool {
	on := a.settings.AIDJ && a.profile != nil && !a.inTogether()
	if a.aidj.cache == nil {
		a.aidj.cache = &aidjIntroCache{}
	}
	a.aidj.cache.enabled.Store(on)
	return on
}

// aidjEnabled reports whether Douhua AI companion is currently active for the
// signed-in listener. Must only be called on the UI main goroutine.
func (a *app) aidjEnabled() bool {
	return a.syncAIDJEnabled()
}

// aidjEnabledAtomic reports the last synced companion state safely from any goroutine.
func (a *app) aidjEnabledAtomic() bool {
	return a.aidj.cache != nil && a.aidj.cache.enabled.Load()
}

// aidjActive reports whether Douhua companion is active or verifying.
func (a *app) aidjActive() bool {
	return a.aidjEnabled() || a.aidj.verifying || (a.pl != nil && a.pl.Radio() == aidjRadio) || a.radioStarting == aidjRadio
}

// resetAIDJ clears cached ephemeral Douhua URLs/MP3s, stops any active voiceover,
// and cancels pending checks on sign-out or account change.
func (a *app) resetAIDJ() {
	a.aidj.verifyGen++
	a.aidj.verifying = false
	if c := a.aidj.cache; c != nil {
		c.enabled.Store(false)
		c.mu.Lock()
		c.gen++
		c.entries = nil
		c.order = nil
		c.mu.Unlock()
	}
	if a.pl != nil {
		a.pl.CancelDJOverlay()
		a.pl.DropPreload()
		a.pl.ClearDJCache()
	}
}

// toggleAIDJ switches Douhua AI companion on or off across all playback modes
// (personal FM, official scene roaming, heart mode, and regular playlists)
// without disrupting the listener's current queue.
func (a *app) toggleAIDJ() {
	if a.aidj.verifying {
		a.aidj.verifyGen++
		a.aidj.verifying = false
		a.say("aidj", "已取消开启私人DJ")
		return
	}
	if a.aidjEnabled() || (a.pl != nil && a.pl.Radio() == aidjRadio) || a.radioStarting == aidjRadio {
		a.disableAIDJ()
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		a.say("aidj", "请先登录网易云账号，再开启私人DJ")
		return
	}
	if a.inTogether() {
		a.say("aidj", "一起听进行中，请先退出一起听再开启私人DJ")
		return
	}
	a.aidj.verifyGen++
	gen := a.aidj.verifyGen
	a.aidj.verifying = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := verifyDouhua(ctx)
		a.post(func() {
			a.finishAIDJVerify(gen, err)
		})
	}()
}

func (a *app) finishAIDJVerify(gen int, err error) {
	if gen != a.aidj.verifyGen {
		return
	}
	a.aidj.verifying = false
	if err != nil {
		a.say("aidj", err.Error())
		return
	}
	if a.profile == nil || a.inTogether() {
		return
	}
	a.settings.AIDJ = true
	a.syncAIDJEnabled()
	a.settings.save()
	if a.pl == nil {
		a.say("aidj", "已开启私人DJ · 下一首起生效（切歌可立即体验）")
		return
	}
	a.pl.DropPreload()
	if a.pl.Current() == nil {
		a.say("aidj", "已开启私人DJ · 正在为你调频")
		a.playFM()
		return
	}
	a.pl.PrefetchDJIntros()
	a.say("aidj", "已开启私人DJ · 下一首起生效（切歌可立即体验）")
}

func (a *app) disableAIDJ() {
	a.aidj.verifyGen++
	a.aidj.verifying = false
	a.settings.AIDJ = false
	a.syncAIDJEnabled()
	a.settings.save()
	if a.radioStarting == aidjRadio {
		a.cancelRadioStart()
	}
	if a.pl != nil {
		if a.pl.Radio() == aidjRadio {
			a.pl.EndRadio()
		}
		a.pl.CancelDJOverlay()
		a.pl.DropPreload()
	}
	a.say("aidj", "已关闭私人DJ")
}

func (a *app) aidjSlotFresh(slot *djIntroSlot, now time.Time) bool {
	if slot == nil {
		return false
	}
	select {
	case <-slot.done:
		ttl := aidjMissTTL
		if slot.intro != nil {
			ttl = aidjHitTTL
		}
		return now.Sub(slot.at) < ttl
	default:
		// In-flight request.
		return true
	}
}

// aidjFetchBatch resolves Douhua intro commentary for any uncached song IDs in
// chunks of at most aidjBatchMax (matching NetEase's /api/aidj/audio/rcmd/info
// batch size) and warms their MP3 bytes in RAM.
func (a *app) aidjFetchBatch(songIDs []int64) map[int64]*djIntroSlot {
	c := a.aidj.cache
	if c == nil {
		return nil
	}
	now := time.Now()
	slots := make(map[int64]*djIntroSlot, len(songIDs))
	var missing []int64
	newSlots := map[int64]*djIntroSlot{}

	c.mu.Lock()
	batchGen := c.gen
	if c.entries == nil {
		c.entries = map[int64]*djIntroSlot{}
	}
	for _, id := range songIDs {
		if id <= 0 {
			continue
		}
		if _, dup := slots[id]; dup {
			continue
		}
		if existing, ok := c.entries[id]; ok && a.aidjSlotFresh(existing, now) {
			slots[id] = existing
			continue
		}
		slot := &djIntroSlot{done: make(chan struct{})}
		c.entries[id] = slot
		c.order = append(c.order, djIntroOrderItem{id: id, slot: slot})
		slots[id] = slot
		newSlots[id] = slot
		missing = append(missing, id)
	}
	evicted := 0
	for len(c.order) > aidjCacheMax {
		evict := c.order[0]
		c.order[0] = djIntroOrderItem{}
		c.order = c.order[1:]
		evicted++
		if newSlots[evict.id] != evict.slot && c.entries[evict.id] == evict.slot {
			delete(c.entries, evict.id)
		}
	}
	if evicted >= aidjCacheMax || cap(c.order) > aidjCacheMax*2 {
		c.order = append([]djIntroOrderItem(nil), c.order...)
	}
	c.mu.Unlock()

	if len(missing) > 0 {
		pl := a.pl
		go func() {
			for start := 0; start < len(missing); start += aidjBatchMax {
				end := min(start+aidjBatchMax, len(missing))
				chunk := missing[start:end]

				c.mu.Lock()
				stale := c.gen != batchGen
				c.mu.Unlock()
				if stale {
					doneAt := time.Now()
					for _, id := range chunk {
						slot := newSlots[id]
						slot.at = doneAt
						close(slot.done)
					}
					continue
				}

				reqCtx, cancel := context.WithTimeout(context.Background(), aidjFetchTimeout)
				intros, err := privateDJIntros(reqCtx, chunk)
				cancel()
				doneAt := time.Now()

				c.mu.Lock()
				stale = c.gen != batchGen
				c.mu.Unlock()

				for _, id := range chunk {
					slot := newSlots[id]
					if err == nil && !stale {
						slot.intro = intros[id]
					}
					slot.at = doneAt
					close(slot.done)
					if err != nil {
						// Don't pin transient network errors in the miss cache.
						c.mu.Lock()
						if c.gen == batchGen && c.entries[id] == slot {
							delete(c.entries, id)
						}
						c.mu.Unlock()
					} else if !stale && slot.intro != nil && pl != nil {
						pl.WarmDJIntro(slot.intro)
					}
				}
			}
		}()
	}
	return slots
}

// aidjPrefetch warms Douhua commentary metadata + MP3 audio for upcoming tracks.
func (a *app) aidjPrefetch(songIDs []int64) {
	if !a.aidjEnabled() || len(songIDs) == 0 {
		return
	}
	a.aidjFetchBatch(songIDs)
}

// aidjIntroFor returns a verified Douhua intro for songID, reusing any cached
// or in-flight batch lookup. Safe to call from background player goroutines.
func (a *app) aidjIntroFor(ctx context.Context, songID int64) *netease.DJIntro {
	if songID <= 0 || !a.aidjEnabledAtomic() {
		return nil
	}
	slots := a.aidjFetchBatch([]int64{songID})
	slot := slots[songID]
	if slot == nil {
		return nil
	}
	select {
	case <-slot.done:
		return slot.intro
	case <-ctx.Done():
		return nil
	}
}

// enrichAIDJTracks attaches verified Douhua intro commentary to a batch of
// radio tracks (personal FM, official scene roaming, or heart mode) in one
// fast batched API request when Douhua companion is enabled.
func (a *app) enrichAIDJTracks(ctx context.Context, tracks []netease.Track) []netease.Track {
	if len(tracks) == 0 {
		return tracks
	}
	ids := make([]int64, 0, len(tracks))
	for _, t := range tracks {
		if t.ID > 0 && t.ProgramID == 0 && t.LocalPath == "" && !t.IsDJAudio() && !t.HasDJIntro() {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		return tracks
	}
	slots := a.aidjFetchBatch(ids)
	for i := range tracks {
		if tracks[i].HasDJIntro() {
			continue
		}
		slot := slots[tracks[i].ID]
		if slot == nil {
			continue
		}
		select {
		case <-slot.done:
			if slot.intro != nil {
				tracks[i].DJIntro = slot.intro
			}
		case <-ctx.Done():
			return tracks
		}
	}
	return tracks
}

// aidjFeed keeps legacy restored "fm:aidj" sessions working smoothly.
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

// djIcon draws the NetEase mobile-style private DJ glyph: five curved soundwave
// bars with a vivid green dot when on, or "DJ" when off.
func djIcon(c *ui.Context, on bool, size float32, ink ui.Color) ui.Element {
	if on {
		return ui.Image(c, iconAIDJOn).Size(size, size).TextColor(ink)
	}
	return ui.Icon(c, iconAIDJOff).Size(size, size).TextColor(ink)
}

func (a *app) aidjTooltip() string {
	switch {
	case a.aidj.verifying:
		return "正在核验豆花音色…（点击取消）"
	case a.pl.DJOverlayActive():
		return "私人DJ 前奏解读中 · 拖动进度条可跳过，点击关闭"
	case a.aidjEnabled():
		return "私人DJ已开启（覆盖私人 FM、全部场景漫游与歌单）· 点击关闭"
	default:
		return "开启私人DJ（网易云官方豆花原声，全模式可用）"
	}
}

// djToggleButton is the quick Douhua companion toggle shown in the player bar,
// Now Playing, FM card, and Home FM deck.
func (a *app) djToggleButton(c *ui.Context, muted, active ui.Color, glyph, size float32) ui.Element {
	on := a.aidjActive()
	ink := muted
	if on {
		ink = active
	}
	btn := roundButton(c.Key("aidj-toggle"), glyph, ink, "私人DJ").Size(size, size).Tooltip(a.aidjTooltip())
	btn.Children(func() {
		djIcon(c, on, glyph, ink)
	})
	if btn.Clicked() {
		a.toggleAIDJ()
	}
	return btn
}

// fmAIDJPill is the labeled Douhua companion switch shown beside the personal
// FM mode picker so listeners can toggle AI commentary across every FM mode.
func (a *app) fmAIDJPill(c *ui.Context) ui.Element {
	p := a.pal
	on := a.aidjActive()
	pill := ui.ButtonBase(c.Key("fm-aidj-pill")).Row().Height(34).Padding(0, 14, 0, 12).Gap(7).Radius(999).
		AlignItems(ui.Center).FocusRing(false).Label("私人DJ").Tooltip(a.aidjTooltip())
	bg, edge, ink := p.hover, p.hairline, p.muted
	switch {
	case on:
		bg, edge, ink = p.accent.Alpha(0.14), p.accent.Alpha(0.65), p.text
	case pill.Hovered():
		bg, ink = p.press, p.text
	}
	pill.Background(pill.AnimateColor("bg", bg, motionHover))
	pill.Border(1, pill.AnimateColor("edge", edge, motionHover))
	if pill.Pressed() {
		pill.AnimatePose(ui.Pose{Scale: 0.96}, ui.Snappy)
	} else {
		pill.AnimatePose(ui.Pose{}, ui.Snappy)
	}
	label := "私人DJ"
	if a.aidj.verifying {
		label = "正在开启…"
	} else if a.pl.DJOverlayActive() {
		label = "私人DJ 解读中"
	}
	pill.Children(func() {
		djIcon(c, on, 17, ink)
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(ink).SingleLine()
	})
	if pill.Clicked() {
		a.toggleAIDJ()
	}
	return pill
}

// djVoiceBadge labels a playing Douhua commentary clip (or active intro
// voiceover) in Now Playing and the FM card. Clicking the active intro badge
// smoothly skips only the current song's commentary without turning AI DJ off.
func (a *app) djVoiceBadge(c *ui.Context) {
	ink := ui.Hex("#54D236")
	if a.pl.DJOverlayActive() {
		const label = "私人DJ 前奏解读中"
		btn := ui.ButtonBase(c.Key("dj-voice-badge")).Height(16).Padding(0, 6).Radius(4).Center().FocusRing(false).
			Label("跳过本首私人DJ解读").Tooltip("点击跳过本首解读（不关闭私人DJ）")
		bg := ui.Transparent
		if btn.Hovered() {
			bg = ink.Alpha(0.16)
		}
		btn.Background(btn.AnimateColor("bg", bg, motionHover)).Border(1, ink.Alpha(0.65))
		btn.Children(func() {
			ui.Text(c, label).FontSize(9.5).FontWeight(800).LetterSpacing(0.4).TextColor(ink).SingleLine()
		})
		if btn.Clicked() {
			a.pl.CancelDJOverlay()
		}
		return
	}
	const label = "私人DJ · 豆花"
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
// a legacy fm:aidj session from disk (whose JSON never persists ephemeral
// DJIntro URLs), so AttachRadio immediately refills fresh tracks.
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
