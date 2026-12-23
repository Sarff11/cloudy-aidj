package app

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// What the listener may play of a song comes with it, as its privilege,
// from when it was loaded: a membership taken out or renewed since changes
// that, and songs kept from before (the queue of the last run, a list
// opened a while ago) go on saying what was so then. Renewed, VIP songs
// stayed grey and could not be played (1.3.9). These ask NetEase again.

// privilegeDetails returns songs with their privileges now; tests replace it.
var privilegeDetails = sourceDetails

// recheckGap is how soon the same songs may be asked about again.
const recheckGap = 10 * time.Second

// queueRecheckGap is how often the queue is looked over as the window
// comes back to the front.
const queueRecheckGap = 10 * time.Minute

// Recheck only unavailable catalog songs. A ledger keeps its saved tracks
// unchanged across logins and asks only about songs not yet answered.
func (a *app) recheckPlayable(tracks []music.Track, ledger bool, done func()) {
	now := time.Now()
	var ids []string
	if a.profile != nil {
		for i := range tracks {
			tr := &tracks[i]
			if !tr.Unavailable || tr.Source != accountSource() || tr.IsEpisode() || tr.LocalPath != "" {
				continue
			}
			ref := tr.Ref()
			if _, known := a.privKnown[ref]; (ledger && known) || now.Sub(a.privAsked[ref]) < recheckGap {
				continue
			}
			if a.privAsked == nil {
				a.privAsked = map[music.Ref]time.Time{}
			}
			a.privAsked[ref] = now
			ids = append(ids, tr.ID)
		}
	}
	if len(ids) == 0 {
		if done != nil {
			done()
		}
		return
	}
	gen, source := a.accountGen, accountSource()
	ask := privilegeDetails
	go func() {
		songs, _ := ask(source, ids)
		by := playbackHints(songs)
		a.post(func() { a.privilegesCame(gen, by, done) })
	}()
}

// Keep only the access hints, not whole albums and artist lists for the login.
type playbackHint struct {
	unavailable, takenDown bool
	badges                 []string
	downloadable           *bool
	extra                  json.RawMessage
}

func playbackHints(songs []music.Track) map[music.Ref]playbackHint {
	by := make(map[music.Ref]playbackHint, len(songs))
	for _, song := range songs {
		if !song.AvailabilityUnknown {
			by[song.Ref()] = playbackHint{song.Unavailable, song.TakenDown, song.Badges, song.Downloadable, song.Extra}
		}
	}
	return by
}

// Refresh the queue and invalidate saved lists only for the requesting login.
func (a *app) privilegesCame(gen int, by map[music.Ref]playbackHint, done func()) {
	if gen != a.accountGen {
		return
	}
	if len(by) > 0 {
		if a.privKnown == nil {
			a.privKnown = map[music.Ref]playbackHint{}
		}
		for ref, pr := range by {
			a.privKnown[ref] = pr
		}
		for _, r := range a.listen.reports {
			r.list = withPrivileges(r.list, by)
		}
		a.listen.allList = withPrivileges(a.listen.allList, by)
		for _, pl := range a.playlists {
			pl.Tracks = withPrivileges(pl.Tracks, by)
		}
		a.recent.invalidate()
		a.recognized.list = nil
		h := &a.hist
		h.songs = withPrivileges(h.songs, by)
		for day, songs := range h.cache {
			h.cache[day] = withPrivileges(songs, by)
		}
		a.style.songs.Tracks = withPrivileges(a.style.songs.Tracks, by)
		a.pl.Retrack(func(t *music.Track) { applyPrivilege(t, by) })
	}
	if done != nil {
		done()
	}
}

func applyPrivilege(t *music.Track, by map[music.Ref]playbackHint) {
	if t.IsEpisode() || t.LocalPath != "" {
		return
	}
	if r, ok := by[t.Ref()]; ok {
		t.Unavailable, t.TakenDown = r.unavailable, r.takenDown
		t.AvailabilityUnknown = false
		t.Badges, t.Downloadable, t.Extra = r.badges, r.downloadable, r.extra
	}
}

// withPrivileges is tracks with what by says of those that look
// unplayable: tracks itself when it says nothing of them, or else a new
// list, as the player may be playing the old.
func withPrivileges(tracks []music.Track, by map[music.Ref]playbackHint) []music.Track {
	var out []music.Track
	for i := range tracks {
		if !tracks[i].Unavailable {
			continue
		}
		if _, ok := by[tracks[i].Ref()]; !ok {
			continue
		}
		if out == nil {
			out = slices.Clone(tracks)
		}
		applyPrivilege(&out[i], by)
	}
	if out == nil {
		return tracks
	}
	return out
}

// ledgerTracks are songs the ledger keeps, as its pages show them: the
// account's source is asked once of those that look unplayable.
func (a *app) ledgerTracks(tracks []music.Track) []music.Track {
	a.recheckPlayable(tracks, true, nil)
	return tracks
}

// recheckQueue looks over the queue's songs that look unplayable: as the
// last run's comes back, and now and then as the window does.
func (a *app) recheckQueue(force bool) {
	now := time.Now()
	if !force && now.Sub(a.queueRechecked) < queueRecheckGap {
		return
	}
	a.queueRechecked = now
	a.recheckPlayable(a.pl.Queue(), false, nil)
}

// playGrey is a press on a song that looks unplayable, at i of tracks: it
// may have become playable, the membership renewed, so its source is
// asked first, and play runs with the song as it is now if it has; otherwise a
// toast says why it does not.
func (a *app) playGrey(tracks []music.Track, i int, play func(music.Track)) {
	// Something chosen while the source answers takes its place. It takes the
	// place of what still loads only if it plays.
	req := playRequest{a.playGen, a.pl.Choice(), a.accountGen}
	song := tracks[i]
	if song.Source != accountSource() {
		a.say("unplayable", "这首歌暂时无法播放")
		return
	}
	a.recheckPlayable(tracks, false, func() {
		if !a.acceptPlay(req) {
			return
		}
		for j := range tracks {
			if tracks[j].Unavailable {
				applyPrivilege(&tracks[j], a.privKnown)
			}
		}
		song = tracks[i]
		if !song.Unavailable {
			play(song)
			return
		}
		if song.TakenDown {
			a.say("unplayable", "这首歌暂无版权")
			return
		}
		if song.Source != music.NetEase && !song.HasBadge(music.BadgeVIP) {
			// Another source may have other reasons.
			a.say("unplayable", "这首歌暂时无法播放")
			return
		}
		a.say("unplayable", "这首歌需要 VIP 才能播放")
	})
}
