package app

import (
	"context"
	"errors"
	"hash/fnv"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// The main source is the one whose account is Cloudy's (#614), after
// Folia's main platform: its library, hearts and picks fill the sidebar and
// the home page, and search starts there. It is NetEase's unless the
// listener chose another that may be (canBeMain); one chosen that is gone,
// or not on, leaves NetEase's until it is back. The other sources keep
// their own accounts, in the login window.

// mainSource is the main source's ID, nil for NetEase's.
var mainSource atomic.Pointer[string]

// mainAccountID is the listener's ID at the main source, for accountUID.
var mainAccountID atomic.Pointer[string]

var errNotMain = errors.New("这个插件不能当主平台：它要能登录，并提供歌单和喜欢的歌")

// canBeMain says whether p may be the main source: it signs in, says who
// is, and has the listener's playlists and liked songs.
func canBeMain(p *plugin.Plugin) bool {
	if p.Info().ID == music.NetEase {
		return true
	}
	library := p.Ext().Library != nil || p.Can("playlists") && p.Can("liked")
	return p.Can("signIn") && p.Can("account") && library
}

// settleMainSource makes the main source the one chosen, where it can be,
// and says whether that changed it.
func (a *app) settleMainSource() bool {
	id := music.NetEase
	if want := a.settings.MainSource; want != "" {
		if p := a.plugins.installed[want]; p != nil && sourceStateOf(want) == stateOn && pluginActive(p) && canBeMain(p) {
			id = want
		}
	}
	if id == accountSource() {
		return false
	}
	if id == music.NetEase {
		mainSource.Store(nil)
	} else {
		mainSource.Store(&id)
	}
	return true
}

// setMainSource makes the source of id the main one, signing in to it as
// Cloudy's account with what it already has.
func (a *app) setMainSource(id string) error {
	if id != music.NetEase {
		p := a.plugins.installed[id]
		if p == nil {
			return music.ErrNoSource
		}
		if !canBeMain(p) {
			return errNotMain
		}
	}
	if id == music.NetEase {
		id = ""
	}
	if id == a.settings.MainSource {
		return nil
	}
	a.settings.MainSource = id
	a.changed()
	if old := accountSource(); a.settleMainSource() {
		a.mainSourceChanged(old)
	}
	return nil
}

// mainSourceChanged shows the new main source's account, after old's: as
// another plugin's, old's is in the login window.
func (a *app) mainSourceChanged(old string) {
	for _, id := range []string{old, accountSource()} {
		if p := a.plugins.installed[id]; p != nil {
			a.forgetPluginAccount(p)
		}
	}
	a.featured, a.charts, a.homeAt = nil, nil, time.Time{} // old's, which open nothing here
	a.signedIn(nil)
	a.plugins.mainSwitching = true
	a.boot()
}

// mainAccountIs takes prof as Cloudy's account, as p says who is signed in
// and p is the main source, signing in as plugins do.
func (a *app) mainAccountIs(p *plugin.Plugin, prof *music.Account) {
	if p.Info().ID != accountSource() || p.Info().ID == music.NetEase || a.plugins.mainSwitching {
		return
	}
	if accountID(prof) != accountID(a.profile) {
		a.signedIn(prof)
	}
}

// accountKey is a number for the account id at source, where it has none
// of NetEase's: Cloudy's own files key accounts by number.
func accountKey(source, id string) int64 {
	h := fnv.New64a()
	h.Write([]byte(source + "\x00" + id))
	return int64(h.Sum64()>>1) | 1
}

// accountUser is the listener's ID at the main source, for uid.
func accountUser(uid int64) string {
	if id := mainAccountID.Load(); id != nil && accountUID.Load() == uid {
		return *id
	}
	return strconv.FormatInt(uid, 10)
}

// basePlaylists are the listener's playlists at a main source without
// Cloudy's library: its own playlists, as mygo-music's plugins have them.
func basePlaylists(ctx context.Context) ([]music.Playlist, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	if !src.Can("playlists") {
		return nil, music.ErrUnsupported
	}
	return src.Playlists(ctx)
}

// baseLikedIDs are the songs liked at a main source without Cloudy's
// library, page by page, up to likedKept.
func baseLikedIDs(ctx context.Context) ([]string, error) {
	const likedKept = 5000
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	if !src.Can("liked") {
		return nil, music.ErrUnsupported
	}
	var ids []string
	for len(ids) < likedKept {
		page, err := src.Liked(ctx, len(ids))
		if err != nil {
			return nil, err
		}
		if page == nil || len(page.Tracks) == 0 {
			break
		}
		for _, t := range page.Tracks {
			ids = append(ids, t.ID)
		}
		if !page.More {
			break
		}
	}
	return ids, nil
}
