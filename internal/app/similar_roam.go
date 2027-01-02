package app

import (
	"fmt"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

const (
	similarRoamLimit    = 20
	similarAutoCooldown = 8 * time.Second
)

// similarRoamState keeps manual similar-song roam and queue-end auto-continue
// guards on the main thread. It holds no mutexes so struct app remains copyable.
type similarRoamState struct {
	starting     bool
	gen          int
	seed         music.Ref
	autoInFlight bool
	autoGen      int
	autoAt       time.Time
	autoSeed     music.Ref
	autoQueueGen int
}

// Replaceable hooks for tests.
var (
	similarNow        = time.Now
	fetchSimilarSongs = func(ref music.Ref, limit int) ([]music.Track, error) {
		ex := sourceExtensions(ref).Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		tracks, err := ex.SimilarSongs(ctx, ref.ID, limit)
		if err != nil {
			return nil, err
		}
		music.FromSource(ref.Source, tracks)
		return tracks, nil
	}
)

// canSimilarRoam reports whether tr can seed a similar-song roam from its source.
func (a *app) canSimilarRoam(tr *music.Track) bool {
	return tr != nil && tr.ID != "" && !tr.IsEpisode() && tr.Source != music.Local &&
		sourceExtensions(tr.Ref()).Extras != nil
}

// filterSimilarTracks removes empty IDs, duplicates of seed/existing/earlier
// entries, and unavailable songs unless allowUnavailable lets grey-song fallback run.
func filterSimilarTracks(seed music.Track, fetched, existing []music.Track, allowUnavailable bool) []music.Track {
	seen := make(map[music.Ref]bool, len(existing)+len(fetched)+1)
	if !seed.Ref().IsZero() {
		seen[seed.Ref()] = true
	}
	for i := range existing {
		if r := existing[i].Ref(); !r.IsZero() {
			seen[r] = true
		}
	}
	var out []music.Track
	for _, tr := range fetched {
		if tr.ID == "" {
			continue
		}
		if tr.Unavailable && !allowUnavailable {
			continue
		}
		r := tr.Ref()
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, tr)
	}
	return out
}

// startSimilarRoam fetches similar tracks for tr asynchronously and starts a
// queue with tr followed by deduplicated similar songs, keeping Private DJ
// settings and Douhua intro prefetching intact.
func (a *app) startSimilarRoam(tr music.Track) {
	if a.inTogether() {
		a.say("similar-roam", "一起听时暂不支持相似漫游")
		a.redraw()
		return
	}
	if !a.canSimilarRoam(&tr) {
		a.say("similar-roam", "当前音源暂不支持相似漫游")
		a.redraw()
		return
	}
	req := a.requestPlay()
	s := &a.similarRoam
	s.gen++
	myGen := s.gen
	s.starting = true
	s.seed = tr.Ref()
	allowUnavailable := a.canFallback(&tr)
	a.say("similar-roam", "正在开启相似漫游…")
	a.redraw()

	go func() {
		fetched, err := fetchSimilarSongs(tr.Ref(), similarRoamLimit)
		var similar []music.Track
		var queue []music.Track
		if err == nil {
			similar = filterSimilarTracks(tr, fetched, nil, allowUnavailable)
			if len(similar) > 0 {
				queue = make([]music.Track, 0, len(similar)+1)
				queue = append(queue, tr)
				queue = append(queue, similar...)
				if a.aidjEnabledAtomic() {
					a.aidjFetchBatch(queue)
				}
			}
		}
		a.post(func() {
			if s.gen == myGen {
				s.starting = false
			}
			if !a.acceptPlay(req) {
				return
			}
			if a.inTogether() {
				a.say("similar-roam", "一起听时暂不支持相似漫游")
				a.redraw()
				return
			}
			if err != nil {
				a.say("similar-roam", "获取相似歌曲失败，请稍后再试")
				a.redraw()
				return
			}
			if len(similar) == 0 {
				a.say("similar-roam", "暂时没有找到相似歌曲")
				a.redraw()
				return
			}
			a.pl.PlayQueue(queue, 0)
			msg := "已开启相似漫游"
			if tr.Name != "" {
				msg = "已开启相似漫游：" + tr.Name
			}
			a.say("similar-roam", msg)
			a.redraw()
		})
	}()
}

// tryAutoContinueSimilar appends and advances to deduplicated similar songs
// when a normal non-loop, non-radio, non-Together queue reaches its end.
// It returns true when an async fetch has been started.
func (a *app) tryAutoContinueSimilar() bool {
	if !a.settings.AutoSimilarContinue || a.pl == nil {
		return false
	}
	if a.inTogether() || a.pl.Radio() != "" || a.pl.Repeat() != player.RepeatOff {
		return false
	}
	if a.pl.StopAfterSong || a.pl.Again() {
		return false
	}
	order, at := a.pl.PlayOrder()
	if len(order) == 0 || at < 0 || at+1 < len(order) {
		return false
	}
	cur := a.pl.Current()
	if !a.canSimilarRoam(cur) {
		return false
	}
	s := &a.similarRoam
	if s.autoInFlight {
		return false
	}
	seed := *cur
	seedRef := seed.Ref()
	radioGen := a.pl.RadioGeneration()
	now := similarNow()
	if !s.autoAt.IsZero() && now.Sub(s.autoAt) < similarAutoCooldown &&
		s.autoSeed == seedRef && s.autoQueueGen == radioGen {
		return false
	}

	existing := append([]music.Track(nil), a.pl.Queue()...)
	choice := a.pl.Choice()
	accountGen := a.accountGen
	allowUnavailable := a.canFallback(&seed)

	s.autoInFlight = true
	s.autoGen++
	myGen := s.autoGen
	s.autoAt = now
	s.autoSeed = seedRef
	s.autoQueueGen = radioGen

	go func() {
		fetched, err := fetchSimilarSongs(seedRef, similarRoamLimit)
		var more []music.Track
		if err == nil {
			more = filterSimilarTracks(seed, fetched, existing, allowUnavailable)
			if len(more) > 0 && a.aidjEnabledAtomic() {
				a.aidjFetchBatch(more)
			}
		}
		a.post(func() {
			if s.autoGen != myGen {
				return
			}
			s.autoInFlight = false
			if !a.settings.AutoSimilarContinue || a.inTogether() || a.accountGen != accountGen {
				return
			}
			if a.pl.Choice() != choice || a.pl.Radio() != "" || a.pl.RadioGeneration() != radioGen ||
				a.pl.Repeat() != player.RepeatOff || a.pl.StopAfterSong || a.pl.Again() {
				return
			}
			if err != nil || len(more) == 0 {
				return
			}
			curNow := a.pl.Current()
			if curNow == nil || curNow.Ref() != seedRef {
				return
			}
			beforeLen := len(a.pl.Queue())
			added := a.pl.AddToQueue(more)
			if added <= 0 {
				return
			}
			if a.pl.Current() != nil && a.pl.Current().Ref() == seedRef {
				a.pl.Jump(beforeLen)
			}
			a.say("similar-roam", fmt.Sprintf("已自动续播 %d 首相似歌曲", added))
			a.redraw()
		})
	}()
	return true
}
