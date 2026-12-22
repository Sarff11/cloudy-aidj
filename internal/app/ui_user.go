package app

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// userDetail and userPlaylists load a user and their playlists from their
// source, and followedArtists and subscribedPodcasts what the listener
// follows at the account's; tests replace them.
var (
	userDetail         = sourceUser
	userPlaylists      = sourceUserPlaylists
	followedArtists    = accountFollowedArtists
	subscribedPodcasts = accountShows
)

// sourceUser is who the user ref is, at their source's Social.
func sourceUser(ref music.Ref) (*music.User, error) {
	social := sourceExtensions(ref).Social
	if social == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	u, err := social.User(ctx, ref.ID)
	if err == nil && u == nil {
		err = music.ErrUnavailable
	}
	return u, err
}

// sourceUserPlaylists are those the user ref made and saved, at their
// source's Library.
func sourceUserPlaylists(ref music.Ref) (made, saved []music.Playlist, err error) {
	lib := sourceExtensions(ref).Library
	if lib == nil {
		return nil, nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return lib.UserPlaylists(ctx, ref.ID)
}

// accountFollowedArtists are the artists the listener follows.
func accountFollowedArtists() ([]music.Artist, error) {
	lib := accountExtensions().Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return lib.FollowedArtists(ctx)
}

// accountShows are the podcasts the listener subscribes to, the latest
// subscribed first.
func accountShows() ([]music.Show, error) {
	var shows []music.Show
	err := sourceCall(accountRef(""), func(ctx context.Context, src music.Source) (err error) {
		shows, err = src.Shows(ctx)
		return err
	})
	return shows, err
}

// userData is what the app has of a user: who they are, and the playlists
// they made that anyone may see. Of the listener's own page, it has the
// artists they follow and the podcasts they subscribe to too, which
// NetEase shows no one else.
type userData struct {
	user      *music.User
	playlists []music.Playlist
	loading   int // how many of the two are on their way
	err       string

	artists       []music.Artist // at the account's source
	podcasts      []music.Show
	artistsShown  bool // whether artists has loaded once
	podcastsShown bool
	subsLoading   int
}

// ownRef names the listener signed in, as a user of the account's source;
// zero signed out.
func (a *app) ownRef() music.Ref {
	if a.profile == nil {
		return music.Ref{}
	}
	return accountRef(a.profile.ID)
}

// ownPage reports whether the user ref is the listener signed in.
func (a *app) ownPage(ref music.Ref) bool {
	return a.profile != nil && ref == a.ownRef()
}

func (a *app) loadUser(ref music.Ref) {
	if ref.IsZero() {
		return
	}
	d := a.users[ref]
	if d == nil {
		d = &userData{}
		a.users[ref] = d
	}
	own := a.ownPage(ref)
	if own {
		a.loadSubscriptions(d)
	}
	if d.user != nil || d.loading > 0 {
		return
	}
	d.loading, d.err = 2, ""
	go func() {
		u, err := userDetail(ref)
		a.post(func() {
			d.loading--
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
	go func() {
		made, saved, err := userPlaylists(ref)
		a.post(func() {
			d.loading--
			if err == nil {
				d.playlists = publicPlaylists(made, ref.ID)
				// The listener's own, where the sidebar's did not come.
				if own && a.ownPage(ref) && a.mine == nil && a.saved == nil {
					a.mine, a.saved = made, saved
				}
			}
		})
	}()
}

// loadSubscriptions loads the artists the listener follows and the
// podcasts they subscribe to, each time their page shows: they follow and
// subscribe on other pages, and these keep up. What they had shows while
// the lists are on their way.
func (a *app) loadSubscriptions(d *userData) {
	if d.subsLoading > 0 {
		return
	}
	d.subsLoading = 2
	go func() {
		ars, err := followedArtists()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.artists, d.artistsShown = ars, true
			}
		})
	}()
	go func() {
		pods, err := subscribedPodcasts()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.podcasts, d.podcastsShown = pods, true
			}
		})
	}()
}

// publicPlaylists are the playlists of lists a user made that anyone may
// see: their own, as made lists those they saved too, but not their
// private ones.
func publicPlaylists(lists []music.Playlist, uid string) []music.Playlist {
	var out []music.Playlist
	for _, pl := range lists {
		if pl.OwnerID == uid && !pl.Private {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) userPage(c *ui.Context) {
	p := a.pal
	r := a.route
	d := a.users[r.ref]
	if d == nil {
		return
	}
	if d.user == nil {
		if d.loading == 0 {
			a.centered(c, d.err, func() { a.load(r) })
			return
		}
		s := a.pageShimmer(c)
		a.scrollPage(c, func() {
			a.playlistHeaderSkeleton(c, s)
			a.playlistCardsSkeleton(c, s, a.columns(c, 168), 168, false)
		})
		return
	}
	u := d.user
	own := a.ownPage(r.ref)
	a.scrollPage(c, func() {
		ui.Row(c).Gap(28).AlignItems(ui.End).Children(func() {
			ui.Box(c).Size(artistPhotoSize, artistPhotoSize).Radius(artistPhotoSize/2).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
				a.coverFill(c, u.ImageURL, 600, artistPhotoSize/2)
			})
			info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
			a.loadedIn(info, 0)
			info.Children(func() {
				ui.Text(c, "用户").FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, u.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
				ui.Text(c, fmt.Sprintf("%s 关注 · %s 粉丝", count(u.Follows), count(u.Followers))).FontSize(13).TextColor(p.muted)
				if a.profile != nil && !own && r.ref.Source == accountSource() && accountExtensions().Messages != nil {
					if b := pillButton(c.Key("private-message"), iconComment, "发私信", p.hover, p.text); b.Clicked() {
						a.growFrom("private-messages", b, 14)
						a.messageUser(*u)
					}
				}
				if u.Signature != "" {
					ui.Text(c, u.Signature).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
				}
			})
		})
		if own {
			a.minePage(c, d)
			return
		}
		a.section(c, "创建的歌单")
		switch {
		case d.loading > 0:
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 168), 168, false)
		case len(d.playlists) == 0:
			a.empty(c, "暂无公开歌单")
		default:
			ui.Grid(c).Columns(a.columns(c, 168)).GapX(20).GapY(28).Children(func() {
				for i := range d.playlists {
					a.listCard(c.Key(d.playlists[i].ID), music.Ref{Source: r.ref.Source, ID: d.playlists[i].ID}, &d.playlists[i])
				}
			})
		}
	})
}

func (a *app) userTile(c *ui.Context, ref music.Ref, name, image, signature string) {
	p := a.pal
	row := ui.ButtonBase(c).Padding(10, 12).Gap(14).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(name)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		a.cover(c, image, 120, 48, 24)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, name).FontSize(14).FontWeight(600).SingleLine()
			if signature != "" {
				ui.Text(c, signature).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
	})
	if row.Clicked() {
		a.open(route{page: pageUser, ref: ref})
	}
}
