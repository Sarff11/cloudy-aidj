package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

var errAIDJUnsupported = errors.New("当前主平台插件不支持私人DJ，请安装或切换支持伴听扩展的音源插件")

// Test hooks so unit tests stay off the network.
var (
	verifyCompanion = func(ctx context.Context) error {
		c := accountExtensions().Companion
		if c == nil {
			return errAIDJUnsupported
		}
		return c.Verify(ctx)
	}
	fetchCompanionIntros = func(ctx context.Context, tracks []music.Track) (map[music.Ref]*music.DJIntro, error) {
		bySource := map[string][]music.Track{}
		var order []string
		for _, t := range tracks {
			ref := t.Ref()
			if ref.IsZero() || t.LocalPath != "" || t.IsEpisode() {
				continue
			}
			if _, ok := bySource[ref.Source]; !ok {
				order = append(order, ref.Source)
			}
			bySource[ref.Source] = append(bySource[ref.Source], t)
		}
		out := map[music.Ref]*music.DJIntro{}
		for _, src := range order {
			comp := sourceExtensions(music.Ref{Source: src}).Companion
			if comp == nil {
				continue
			}
			group := bySource[src]
			ids := make([]string, len(group))
			for i, t := range group {
				ids[i] = t.ID
			}
			got, err := comp.Intros(music.WithTracks(ctx, group...), ids)
			if err != nil {
				if errors.Is(err, music.ErrUnsupported) {
					continue
				}
				return nil, err
			}
			for id, intro := range got {
				if intro != nil {
					out[music.Ref{Source: src, ID: id}] = intro
				}
			}
		}
		return out, nil
	}
)

const (
	aidjHitTTL       = 15 * time.Minute
	aidjMissTTL      = 5 * time.Minute
	aidjHighMissTTL  = 90 * time.Second
	aidjCacheMax     = 64
	aidjBatchMax     = 8
	aidjFetchTimeout = 10 * time.Second

	aidjFreqLow    = "low"
	aidjFreqNormal = "normal"
	aidjFreqHigh   = "high"
)

const (
	aidjFreqCodeNormal int32 = iota
	aidjFreqCodeLow
	aidjFreqCodeHigh
)

func aidjFreqCode(freq string) int32 {
	switch freq {
	case aidjFreqLow:
		return aidjFreqCodeLow
	case aidjFreqHigh:
		return aidjFreqCodeHigh
	default:
		return aidjFreqCodeNormal
	}
}

type aidjStatusKind int

const (
	aidjStatusUnknown aidjStatusKind = iota
	aidjStatusReady
	aidjStatusDegraded
)

var (
	aidjFreqValues = []string{aidjFreqLow, aidjFreqNormal, aidjFreqHigh}
	aidjFreqLabels = []string{"偶尔", "标准", "高频"}
	aidjFreqTips   = []string{
		"每 3 首最多解读 1 次，轻松不打扰",
		"按默认节奏批量获取，命中即播",
		"逐首独立请求以减少官方频控，尽量每首都解读",
	}
)

type djIntroSlot struct {
	done  chan struct{}
	intro *music.DJIntro
	at    time.Time
}

type djIntroOrderItem struct {
	ref  music.Ref
	slot *djIntroSlot
}

type aidjIntroCache struct {
	enabled atomic.Bool
	freq    atomic.Int32
	mu      sync.Mutex
	gen     uint64
	entries map[music.Ref]*djIntroSlot
	order   []djIntroOrderItem

	status           aidjStatusKind
	lastOK           time.Time
	lastErr          string
	lastErrAt        time.Time
	consecutiveFails int
	cooldownUntil    time.Time
}

// aidjState keeps the in-memory Douhua companion cache pointer and verification
// state. Using a pointer keeps struct app copyable in tests (go vet copylocks).
// Signed commentary URLs stay strictly in memory and are cleared on sign-out.
type aidjState struct {
	verifying bool
	verifyGen int
	cache     *aidjIntroCache
}

// aidjDuckGain maps the settings slider (0..1) into the player's music-bed
// multiplier (0.60..0.10). Default 0.72 maps to the classic 0.24 duck level.
func aidjDuckGain(strength float64) float64 {
	if math.IsNaN(strength) || math.IsInf(strength, 0) {
		strength = 0.72
	}
	strength = min(max(strength, 0), 1)
	return 0.60 - 0.50*strength
}

func (a *app) aidjFreqMode() string {
	switch a.settings.AIDJFrequency {
	case aidjFreqLow:
		return aidjFreqLow
	case aidjFreqHigh:
		return aidjFreqHigh
	default:
		return aidjFreqNormal
	}
}

func (a *app) aidjFreqIndex() int {
	switch a.aidjFreqMode() {
	case aidjFreqLow:
		return 0
	case aidjFreqHigh:
		return 2
	default:
		return 1
	}
}

func (a *app) aidjBatchSize() int {
	if a.aidjFreqAtomic() == aidjFreqCodeHigh {
		return 1
	}
	return aidjBatchMax
}

func (a *app) aidjMissTTLDuration() time.Duration {
	if a.aidjFreqAtomic() == aidjFreqCodeHigh {
		return aidjHighMissTTL
	}
	return aidjMissTTL
}

func (a *app) aidjIntroGap() int {
	if a.aidjFreqMode() == aidjFreqLow {
		return 2
	}
	return 0
}

func (a *app) setAIDJFrequency(freq string) {
	if freq != aidjFreqLow && freq != aidjFreqHigh {
		freq = aidjFreqNormal
	}
	if a.aidjFreqMode() == freq && a.settings.AIDJFrequency == freq {
		return
	}
	a.settings.AIDJFrequency = freq
	if a.aidj.cache == nil {
		a.aidj.cache = &aidjIntroCache{}
	}
	a.aidj.cache.freq.Store(aidjFreqCode(freq))
	a.changed()
	if a.pl != nil {
		a.pl.ResetDJSkip()
		a.pl.DropPreload()
		if a.aidjEnabled() {
			a.pl.PrefetchDJIntros()
		}
	}
}

func sanitizeAIDJErr(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, music.ErrSignIn):
		return "登录状态已失效，请重新登录账号"
	case errors.Is(err, errAIDJUnsupported):
		return "当前主平台插件不支持伴听扩展"
	case errors.Is(err, context.DeadlineExceeded):
		return "接口响应超时，已静默降级"
	}
	msg := refusal(err)
	if msg == "" {
		msg = err.Error()
	}
	msg = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(msg))
	if r := []rune(msg); len(r) > 80 {
		msg = string(r[:80]) + "…"
	}
	return msg
}

func aidjBackoff(consecutive int, authErr bool) time.Duration {
	if authErr {
		return 2 * time.Minute
	}
	switch {
	case consecutive <= 1:
		return 0
	case consecutive == 2:
		return 30 * time.Second
	case consecutive == 3:
		return 2 * time.Minute
	case consecutive == 4:
		return 5 * time.Minute
	default:
		return 10 * time.Minute
	}
}

func (c *aidjIntroCache) recordOK(now time.Time) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	changed := c.status != aidjStatusReady || c.lastErr != "" || !c.cooldownUntil.IsZero()
	c.status = aidjStatusReady
	c.lastOK = now
	c.lastErr = ""
	c.lastErrAt = time.Time{}
	c.consecutiveFails = 0
	c.cooldownUntil = time.Time{}
	c.mu.Unlock()
	return changed
}

func (c *aidjIntroCache) recordFailure(err error, now time.Time, backoff bool) (changed bool, cooled bool) {
	if c == nil || err == nil {
		return false, false
	}
	msg := sanitizeAIDJErr(err)
	authErr := errors.Is(err, music.ErrSignIn)
	c.mu.Lock()
	prevStatus, prevErr := c.status, c.lastErr
	c.status = aidjStatusDegraded
	c.lastErr = msg
	c.lastErrAt = now
	if backoff {
		c.consecutiveFails++
		if d := aidjBackoff(c.consecutiveFails, authErr); d > 0 {
			c.cooldownUntil = now.Add(d)
			cooled = true
		}
	}
	changed = prevStatus != c.status || prevErr != c.lastErr
	c.mu.Unlock()
	return changed, cooled
}

func (c *aidjIntroCache) clearCooldown() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.consecutiveFails = 0
	c.cooldownUntil = time.Time{}
	c.mu.Unlock()
}

func (c *aidjIntroCache) snapshot() (status aidjStatusKind, lastErr string, lastErrAt, cooldownUntil time.Time) {
	if c == nil {
		return aidjStatusUnknown, "", time.Time{}, time.Time{}
	}
	c.mu.Lock()
	status, lastErr, lastErrAt, cooldownUntil = c.status, c.lastErr, c.lastErrAt, c.cooldownUntil
	c.mu.Unlock()
	return status, lastErr, lastErrAt, cooldownUntil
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
	a.pl.DJDuckGain = func() float64 { return aidjDuckGain(a.settings.AIDJDuck) }
	a.pl.DJIntroGap = a.aidjIntroGap
}

// syncAIDJEnabled mirrors the main-thread companion state into atomic flags
// so background player/fetch goroutines never race on UI fields.
func (a *app) syncAIDJEnabled() bool {
	on := a.settings.AIDJ && a.profile != nil && !a.inTogether()
	if a.aidj.cache == nil {
		a.aidj.cache = &aidjIntroCache{}
	}
	a.aidj.cache.enabled.Store(on)
	a.aidj.cache.freq.Store(aidjFreqCode(a.settings.AIDJFrequency))
	return on
}

// aidjFreqAtomic reports the last synced frequency code safely from any goroutine.
func (a *app) aidjFreqAtomic() int32 {
	if a.aidj.cache == nil {
		return aidjFreqCodeNormal
	}
	return a.aidj.cache.freq.Load()
}

// aidjCacheGen returns the current cache generation to discard stale in-flight lookups.
func (a *app) aidjCacheGen() uint64 {
	c := a.aidj.cache
	if c == nil {
		return 0
	}
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()
	return gen
}

func stripTrackDJIntros(tracks []music.Track) {
	for i := range tracks {
		tracks[i].DJIntro = nil
	}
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
	return a.aidjEnabled() || a.aidj.verifying
}

// aidjOverlayActive reports whether an intro commentary voiceover is playing.
func (a *app) aidjOverlayActive() bool {
	return a.pl != nil && a.pl.DJOverlayActive()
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
		c.status = aidjStatusUnknown
		c.lastOK = time.Time{}
		c.lastErr = ""
		c.lastErrAt = time.Time{}
		c.consecutiveFails = 0
		c.cooldownUntil = time.Time{}
		c.mu.Unlock()
	}
	if a.pl != nil {
		a.pl.CancelDJOverlay()
		a.pl.ResetDJSkip()
		a.pl.DropPreload()
		a.pl.ClearDJCache()
	}
}

// pauseAIDJForTogether suspends AI companion while a Together room is active
// without discarding the user's persisted AIDJ preference.
func (a *app) pauseAIDJForTogether() {
	a.aidj.verifyGen++
	a.aidj.verifying = false
	a.syncAIDJEnabled()
	if a.pl != nil {
		a.pl.CancelDJOverlay()
		a.pl.DropPreload()
	}
}

// resumeAIDJAfterTogether restores companion state when leaving a Together room
// and refreshes preloaded tracks so intros resume cleanly.
func (a *app) resumeAIDJAfterTogether() {
	a.syncAIDJEnabled()
	if a.aidjEnabled() && a.pl != nil {
		a.pl.DropPreload()
		a.pl.PrefetchDJIntros()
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
		a.redraw()
		return
	}
	if a.aidjEnabled() {
		a.disableAIDJ()
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		a.say("aidj", "请先登录主平台账号，再开启私人DJ")
		a.redraw()
		return
	}
	if a.inTogether() {
		a.say("aidj", "一起听进行中，请先退出一起听再开启私人DJ")
		a.redraw()
		return
	}
	a.startAIDJVerify(true)
}

// recheckAIDJ manually re-verifies companion availability from Settings without
// toggling the listener's on/off preference, clearing any silent backoff cooldown.
func (a *app) recheckAIDJ() {
	if a.aidj.verifying || a.profile == nil {
		return
	}
	a.startAIDJVerify(false)
}

func (a *app) startAIDJVerify(enable bool) {
	if a.aidj.cache == nil {
		a.aidj.cache = &aidjIntroCache{}
	}
	a.aidj.cache.clearCooldown()
	a.aidj.verifyGen++
	gen := a.aidj.verifyGen
	a.aidj.verifying = true
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := verifyCompanion(ctx)
		a.post(func() {
			a.finishAIDJVerifyMode(gen, enable, err)
		})
	}()
}

func (a *app) finishAIDJVerify(gen int, err error) {
	a.finishAIDJVerifyMode(gen, true, err)
}

func (a *app) finishAIDJVerifyMode(gen int, enable bool, err error) {
	if gen != a.aidj.verifyGen {
		return
	}
	a.aidj.verifying = false
	nowTime := time.Now()
	if err != nil {
		if a.aidj.cache != nil {
			a.aidj.cache.recordFailure(err, nowTime, false)
		}
		if enable {
			msg := refusal(err)
			if msg == "" {
				msg = err.Error()
			}
			a.say("aidj", msg)
		}
		a.redraw()
		return
	}
	if a.aidj.cache != nil {
		a.aidj.cache.recordOK(nowTime)
	}
	if !enable {
		if a.aidjEnabled() && a.pl != nil {
			a.pl.DropPreload()
			a.pl.PrefetchDJIntros()
		}
		a.redraw()
		return
	}
	if a.profile == nil || a.inTogether() {
		a.redraw()
		return
	}
	a.settings.AIDJ = true
	a.syncAIDJEnabled()
	a.settings.save()
	if a.pl == nil {
		a.say("aidj", "已开启私人DJ · 下一首起生效（切歌可立即体验）")
		a.redraw()
		return
	}
	a.pl.ResetDJSkip()
	a.pl.DropPreload()
	if a.pl.Current() == nil {
		a.say("aidj", "已开启私人DJ · 正在为你调频")
		a.playFM()
		a.redraw()
		return
	}
	a.pl.PrefetchDJIntros()
	a.say("aidj", "已开启私人DJ · 下一首起生效（切歌可立即体验）")
	a.redraw()
}

func (a *app) disableAIDJ() {
	a.aidj.verifyGen++
	a.aidj.verifying = false
	a.settings.AIDJ = false
	a.syncAIDJEnabled()
	a.settings.save()
	if a.pl != nil {
		a.pl.CancelDJOverlay()
		a.pl.ResetDJSkip()
		a.pl.DropPreload()
	}
	a.say("aidj", "已关闭私人DJ")
	a.redraw()
}

func (a *app) aidjSlotFresh(slot *djIntroSlot, now time.Time) bool {
	if slot == nil {
		return false
	}
	select {
	case <-slot.done:
		ttl := a.aidjMissTTLDuration()
		if slot.intro != nil {
			ttl = aidjHitTTL
		}
		return now.Sub(slot.at) < ttl
	default:
		// In-flight request.
		return true
	}
}

// aidjFetchBatch resolves Douhua intro commentary for any uncached tracks in
// chunks of at most aidjBatchMax (matching NetEase's /api/aidj/audio/rcmd/info
// batch size) and warms their MP3 bytes in RAM.
func (a *app) aidjFetchBatch(tracks []music.Track) map[music.Ref]*djIntroSlot {
	c := a.aidj.cache
	if c == nil {
		return nil
	}
	nowTime := time.Now()
	slots := make(map[music.Ref]*djIntroSlot, len(tracks))
	var missing []music.Track
	newSlots := map[music.Ref]*djIntroSlot{}

	c.mu.Lock()
	if nowTime.Before(c.cooldownUntil) {
		// Silent degradation during backoff: serve fresh hits from cache if any,
		// and return immediately without blocking playback on a failing endpoint.
		for _, tr := range tracks {
			ref := tr.Ref()
			if existing, ok := c.entries[ref]; ok && a.aidjSlotFresh(existing, nowTime) {
				slots[ref] = existing
			}
		}
		c.mu.Unlock()
		return slots
	}
	batchGen := c.gen
	if c.entries == nil {
		c.entries = map[music.Ref]*djIntroSlot{}
	}
	for _, tr := range tracks {
		ref := tr.Ref()
		if ref.IsZero() || tr.LocalPath != "" || tr.IsEpisode() {
			continue
		}
		if _, dup := slots[ref]; dup {
			continue
		}
		if existing, ok := c.entries[ref]; ok && a.aidjSlotFresh(existing, nowTime) {
			slots[ref] = existing
			continue
		}
		slot := &djIntroSlot{done: make(chan struct{})}
		c.entries[ref] = slot
		c.order = append(c.order, djIntroOrderItem{ref: ref, slot: slot})
		slots[ref] = slot
		newSlots[ref] = slot
		missing = append(missing, tr)
	}
	evicted := 0
	for len(c.order) > aidjCacheMax {
		evict := c.order[0]
		c.order[0] = djIntroOrderItem{}
		c.order = c.order[1:]
		evicted++
		if newSlots[evict.ref] != evict.slot && c.entries[evict.ref] == evict.slot {
			delete(c.entries, evict.ref)
		}
	}
	if evicted >= aidjCacheMax || cap(c.order) > aidjCacheMax*2 {
		c.order = append([]djIntroOrderItem(nil), c.order...)
	}
	c.mu.Unlock()

	if len(missing) > 0 {
		pl := a.pl
		batchSize := a.aidjBatchSize()
		go func() {
			cooled := false
			for start := 0; start < len(missing); start += batchSize {
				end := min(start+batchSize, len(missing))
				chunk := missing[start:end]

				c.mu.Lock()
				stale := c.gen != batchGen
				c.mu.Unlock()
				if stale || cooled {
					doneAt := time.Now()
					for _, tr := range chunk {
						ref := tr.Ref()
						slot := newSlots[ref]
						slot.at = doneAt
						close(slot.done)
						c.mu.Lock()
						if c.gen == batchGen && c.entries[ref] == slot {
							delete(c.entries, ref)
						}
						c.mu.Unlock()
					}
					continue
				}

				reqCtx, cancel := context.WithTimeout(context.Background(), aidjFetchTimeout)
				intros, err := fetchCompanionIntros(reqCtx, chunk)
				cancel()
				doneAt := time.Now()

				c.mu.Lock()
				stale = c.gen != batchGen
				c.mu.Unlock()

				if !stale {
					if err != nil {
						var changed bool
						changed, cooled = c.recordFailure(err, doneAt, true)
						if changed {
							a.post(a.redraw)
						}
					} else if c.recordOK(doneAt) {
						a.post(a.redraw)
					}
				}

				for _, tr := range chunk {
					ref := tr.Ref()
					slot := newSlots[ref]
					if err == nil && !stale {
						slot.intro = intros[ref]
					}
					slot.at = doneAt
					close(slot.done)
					if err != nil {
						// Don't pin transient network errors in the miss cache.
						c.mu.Lock()
						if c.gen == batchGen && c.entries[ref] == slot {
							delete(c.entries, ref)
						}
						c.mu.Unlock()
					} else if !stale && c.enabled.Load() && slot.intro != nil && pl != nil {
						pl.WarmDJIntro(slot.intro)
					}
				}
			}
		}()
	}
	return slots
}

// aidjPrefetch warms Douhua commentary metadata + MP3 audio for upcoming tracks.
func (a *app) aidjPrefetch(tracks []music.Track) {
	if !a.aidjEnabled() || len(tracks) == 0 {
		return
	}
	a.aidjFetchBatch(tracks)
}

// aidjIntroFor returns a verified Douhua intro for tr, reusing any cached or
// in-flight batch lookup. Safe to call from background player goroutines.
func (a *app) aidjIntroFor(ctx context.Context, tr music.Track) *music.DJIntro {
	if tr.Ref().IsZero() || tr.LocalPath != "" || tr.IsEpisode() || !a.aidjEnabledAtomic() {
		return nil
	}
	slots := a.aidjFetchBatch([]music.Track{tr})
	slot := slots[tr.Ref()]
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
func (a *app) enrichAIDJTracks(ctx context.Context, tracks []music.Track) []music.Track {
	if len(tracks) == 0 || !a.aidjEnabledAtomic() {
		return tracks
	}
	need := make([]music.Track, 0, len(tracks))
	for _, t := range tracks {
		if !t.Ref().IsZero() && !t.IsEpisode() && t.LocalPath == "" && !t.HasDJIntro() {
			need = append(need, t)
		}
	}
	if len(need) == 0 {
		return tracks
	}
	slots := a.aidjFetchBatch(need)
	for i := range tracks {
		if tracks[i].HasDJIntro() {
			continue
		}
		slot := slots[tracks[i].Ref()]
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

// djIcon draws the NetEase mobile-style private DJ glyph: five curved soundwave
// bars with a vivid green dot when on, or "DJ" when off.
func djIcon(on func() bool, size float32, ink func() s.Color) {
	when(on, func() {
		ui.Image(iconAIDJOn).Style(square(size), s.TextColor(ink))
	}, func() {
		ui.Icon(iconAIDJOff).Style(square(size), s.TextColor(ink))
	})
}

func (a *app) aidjTooltip() string {
	switch {
	case a.aidj.verifying:
		return "正在核验豆花音色…（点击取消）"
	case a.aidjOverlayActive():
		return "私人DJ 前奏解读中 · 拖动进度条可跳过，点击关闭"
	case a.aidjEnabled():
		return "私人DJ已开启（覆盖私人 FM、全部场景漫游与歌单）· 点击关闭"
	default:
		return "开启私人DJ（伴听前奏解读，全模式可用）"
	}
}

func (a *app) aidjSettingsKey() string {
	status, lastErr, lastErrAt, cooldownUntil := a.aidj.cache.snapshot()
	return fmt.Sprint(
		a.profile != nil,
		a.settings.AIDJ,
		a.aidj.verifying,
		accountExtensions().Companion != nil,
		status,
		lastErr,
		lastErrAt.Unix(),
		cooldownUntil.Unix(),
	)
}

func (a *app) aidjStatusDesc() string {
	if accountExtensions().Companion == nil {
		if !a.showsPlugins() {
			return "当前暂不支持伴听解读"
		}
		return "当前主平台插件不支持伴听扩展（可安装 Sarff11/cloudy-netease-aidj）"
	}
	if a.profile == nil {
		return "未登录账号，登录后可检测并开启私人DJ"
	}
	if a.aidj.verifying {
		return "正在核验豆花音色可用性…"
	}
	status, lastErr, lastErrAt, _ := a.aidj.cache.snapshot()
	switch status {
	case aidjStatusDegraded:
		detail := lastErr
		if detail == "" {
			detail = "接口暂时异常"
		}
		if !lastErrAt.IsZero() {
			detail += "（" + lastErrAt.Format("15:04") + "）"
		}
		return "接口暂时不可用，已静默降级不影响听歌 · 最近失败：" + detail
	case aidjStatusReady:
		if a.settings.AIDJ {
			return "已开启 · 接口可用（已锁定豆花原声）"
		}
		return "已关闭 · 接口可用（豆花原声）"
	default:
		if a.settings.AIDJ {
			return "已开启 · 待核验（正常切歌或点右侧按钮检测）"
		}
		return "已关闭 · 点击右侧可随时检测接口可用性"
	}
}

// aidjSettingsGroup renders the Private DJ diagnostics and tuning rows inside
// Settings -> Playback. Kept in aidj.go so ui_settings_sound.go stays a 1-line hook.
func (a *app) aidjSettingsGroup(k *settingsKit) {
	k.group("私人DJ", func() {
		settingsBy(k, a.aidjSettingsKey, func(k *settingsKit) {
			k.stateRow("可用性状态", a.aidjStatusDesc(), func() {
				label := "重新检测"
				if a.aidj.verifying {
					label = "检测中…"
				}
				k.button("aidj-recheck", label, nil, a.aidj.verifying || a.profile == nil, false).OnClick(a.recheckAIDJ)
			})
		})
		k.row("解读频率", "调节私人DJ 前奏解读的触发节奏；高频逐首独立请求以减少官方频控，偶尔模式每 3 首最多解读 1 次", func() {
			k.pickWithTips("aidj-frequency", a.aidjFreqIndex, aidjFreqTips, func(i int) {
				a.setAIDJFrequency(aidjFreqValues[i])
			}, aidjFreqLabels...)
		})
		k.row("人声压低力度", "私人DJ 开口时压低背景音乐的程度，越高人声越突出（默认 72%，对下一首解读生效）", func() {
			a.settingSlider("人声压低力度", &a.settings.AIDJDuck, true, k.ink)
		})
	})
}

// djToggleButton is the quick Douhua companion toggle shown in the player bar,
// Now Playing, FM card, and Home FM deck.
func (a *app) djToggleButton(muted, active func() s.Color, glyph, size float32) ui.Element {
	on := now(a.aidjActive)
	ink := now(func() s.Color {
		if on() {
			return active()
		}
		return muted()
	})
	return roundButton(glyph, ink, "私人DJ").Key("aidj-toggle").
		Style(square(size)).
		Tooltip(now(a.aidjTooltip)).
		OnClick(a.toggleAIDJ).
		Children(func() {
			djIcon(on, glyph, ink)
		})
}

// fmAIDJPill is the labeled Douhua companion switch shown beside the personal
// FM mode picker so listeners can toggle AI commentary across every FM mode.
func (a *app) fmAIDJPill() ui.Element {
	on := now(a.aidjActive)
	pill := ui.ButtonBase().Key("fm-aidj-pill").
		Style(s.Direction(s.Horizontal), s.Height(34), s.Padding(0, 14, 0, 12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.BorderWidth(1)).
		FocusRing(false).Label("私人DJ").Tooltip(now(a.aidjTooltip)).
		OnClick(a.toggleAIDJ)
	over, held := hovering(pill), pressing(pill)
	bg := inkTo(func() s.Color {
		switch {
		case on():
			return a.pal.accent.Alpha(0.14)
		case over.Get():
			return a.pal.press
		}
		return a.pal.hover
	}, motionHover)
	edge := inkTo(func() s.Color {
		if on() {
			return a.pal.accent.Alpha(0.65)
		}
		return a.pal.hairline
	}, motionHover)
	ink := now(func() s.Color {
		if on() || over.Get() {
			return a.pal.text
		}
		return a.pal.muted
	})
	down := easedOn(held.Get, ui.Snappy)
	pill.Style(
		s.Background(bg.Get),
		s.BorderColor(edge.Get),
		ui.LivePose(func() s.Transform { return s.Transform{Scale: 1 - 0.04*down.Get()} }),
	)
	label := now(func() string {
		switch {
		case a.aidj.verifying:
			return "正在开启…"
		case a.aidjOverlayActive():
			return "私人DJ 解读中"
		default:
			return "私人DJ"
		}
	})
	pill.Children(func() {
		djIcon(on, 17, ink)
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(ink), s.SingleLine(true))
	})
	return pill
}

// djVoiceBadge labels an active Douhua intro voiceover in Now Playing, the FM
// card, and the Home FM deck. Clicking it smoothly skips only the current
// song's commentary without turning AI DJ off.
func (a *app) djVoiceBadge() {
	ink := s.Hex("#54D236")
	btn := ui.ButtonBase().Key("dj-voice-badge").
		Style(s.Height(16), s.PaddingX(6), s.Radius(4), centered, s.BorderWidth(1), s.BorderColor(ink.Alpha(0.65))).
		FocusRing(false).Label("跳过本首私人DJ解读").Tooltip("点击跳过本首解读（不关闭私人DJ）").
		OnClick(func() {
			if a.pl != nil {
				a.pl.CancelDJOverlay()
			}
			a.redraw()
		})
	over := hovering(btn)
	bg := inkTo(func() s.Color {
		if over.Get() {
			return ink.Alpha(0.16)
		}
		return s.Transparent
	}, motionHover)
	btn.Style(s.Background(bg.Get)).Children(func() {
		ui.Text("私人DJ 前奏解读中").Style(s.FontSize(9.5), s.FontWeight(800), s.LetterSpacing(0.4), s.TextColor(ink), s.SingleLine(true))
	})
}
