package app

import (
	"github.com/nya-owo/cloudy/internal/music"
)

// playRequest is what the listener asked to play before its songs had
// loaded: a radio, a playlist, a podcast, a song shared or looked up. It
// belongs to one login and to the last choice: whatever is asked for or
// chosen since, even the same thing again, takes its place.
type playRequest struct{ gen, choice, account int }

// requestPlay asks to play something still to load, instead of anything
// asked for before.
func (a *app) requestPlay() playRequest {
	a.playGen++
	a.radioStarting = ""
	return playRequest{a.playGen, a.pl.Choice(), a.accountGen}
}

// acceptPlay reports whether what req asked for, loaded now, is still what
// the listener wants to hear.
func (a *app) acceptPlay(req playRequest) bool {
	return req.gen == a.playGen && req.choice == a.pl.Choice() && req.account == a.accountGen
}

// playlistPlay is a playlist to play once it has loaded.
type playlistPlay struct {
	ref music.Ref
	req playRequest
}

// wantsPlaylist reports whether playlist ref is to play once it has loaded.
func (a *app) wantsPlaylist(ref music.Ref) bool {
	return a.playlistPlay != nil && a.playlistPlay.ref == ref
}

// playWanted plays playlist ref, loaded now, if the listener asked to and
// chose nothing else since.
func (a *app) playWanted(ref music.Ref) {
	if !a.wantsPlaylist(ref) {
		return
	}
	req := a.playlistPlay.req
	a.playlistPlay = nil
	if pl := a.playlists[ref]; pl != nil && a.acceptPlay(req) {
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	}
}
