package app

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
)

// NetEase has taken back hearts given here hours after it took them, with
// nothing said (#81). The hearts of the last days are kept in
// hearts-made.json in the user data directory, and one no longer among the
// liked songs goes into the log, with how long it lasted. One taken away on
// another device looks the same.

const (
	heartsKept  = 7 * 24 * time.Hour
	heartSettle = time.Minute // the liked songs may answer from before
)

type madeHeart struct {
	User int64 `json:"user"`
	Song int64 `json:"song"`
	At   int64 `json:"at"` // seconds
}

var heartsPath = func() (string, error) {
	if !mygo.App.IsReady() {
		return "", errors.New("the app is not running")
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hearts-made.json"), nil
}

func (a *app) loadHearts() []store.Heart {
	if a.hearts == nil {
		a.hearts = []store.Heart{}
		if path, err := heartsPath(); err == nil {
			if store.Path(path) != path {
				if store.ReadJSON(store.Path(path), &a.hearts) != nil || a.hearts == nil {
					a.hearts = []store.Heart{}
				}
			} else {
				var old []madeHeart
				if store.ReadJSON(path, &old) == nil {
					for _, h := range old {
						a.hearts = append(a.hearts, store.Heart{User: neteaseRef(h.User), Song: neteaseRef(h.Song), At: h.At})
					}
				}
			}
		}
	}
	return a.hearts
}

func (a *app) saveHearts(hearts []store.Heart) {
	a.hearts = hearts
	path, err := heartsPath()
	if err != nil {
		return
	}
	var old []madeHeart
	for _, h := range hearts {
		if h.User.Source == music.NetEase && keepsSetting(h.Song) {
			old = append(old, madeHeart{neteaseNum(h.User.ID), neteaseNum(h.Song.ID), h.At})
		}
	}
	recordWrites.save(path, func() { store.Save(path, hearts, old) })
}

// heartMade notes the heart given or taken away here.
func (a *app) heartMade(ref music.Ref, like bool, now time.Time) {
	if a.profile == nil || ref.Source != music.NetEase && !canSaveTrack(heartsPath) {
		return
	}
	user, song := neteaseRef(a.uid()), ref
	kept := []store.Heart{}
	for _, h := range a.loadHearts() {
		if (h.User != user || h.Song != song) && now.Sub(time.Unix(h.At, 0)) < heartsKept {
			kept = append(kept, h)
		}
	}
	if like {
		kept = append(kept, store.Heart{User: user, Song: song, At: now.Unix()})
	}
	a.saveHearts(kept)
}

// heartsGone looks for the hearts made here among the liked songs NetEase
// answered with, and returns those that are gone, which it says once.
func (a *app) heartsGone(liked map[music.Ref]bool, now time.Time) []madeHeart {
	if a.profile == nil {
		return nil
	}
	var gone []madeHeart
	kept := []store.Heart{}
	for _, h := range a.loadHearts() {
		age := now.Sub(time.Unix(h.At, 0))
		if h.User == neteaseRef(a.uid()) && h.Song.Source == music.NetEase && !liked[h.Song] && age >= heartSettle {
			gone = append(gone, madeHeart{a.uid(), neteaseNum(h.Song.ID), h.At})
			diag.Note("LIKE gone: song %s, liked here %s ago", h.Song.ID, age.Round(time.Minute))
			continue
		}
		kept = append(kept, h)
	}
	if len(gone) > 0 {
		a.saveHearts(kept)
	}
	return gone
}
