package app

import (
	"context"
	"errors"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	loading   int  // how many of the two are on their way
	noLists   bool // the playlists could not be loaded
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
	if d.loading > 0 {
		return
	}
	if d.user != nil {
		if d.noLists {
			d.loading = 1
			a.loadUserLists(ref, d, own)
		}
		return
	}
	d.loading, d.err = 2, ""
	a.loadUserLists(ref, d, own)
	go func() {
		u, err := userDetail(ref)
		a.post(func() {
			d.loading--
			if errors.Is(err, music.ErrUnsupported) && a.ownPage(ref) {
				// A source without Social still says who signed in.
				u, err = &music.User{ID: a.profile.ID, Name: a.profile.Name, ImageURL: a.profile.ImageURL}, nil
			}
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
}

// loadUserLists loads the playlists of the user ref, own the listener's.
func (a *app) loadUserLists(ref music.Ref, d *userData, own bool) {
	go func() {
		made, saved, err := userPlaylists(ref)
		a.post(func() {
			d.loading--
			d.noLists = err != nil && !errors.Is(err, music.ErrUnsupported)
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

func (a *app) userPage() {
	r := a.route
	by(func() int {
		switch d := a.users[r.ref]; {
		case d == nil:
			return 0
		case d.user != nil:
			return 3
		case d.loading > 0:
			return 2
		}
		return 1
	}, func(kind int) {
		d := a.users[r.ref]
		switch kind {
		case 1:
			a.centered(func() string { return d.err }, func() { a.load(r) })
		case 2:
			m := a.pageShimmer()
			a.scrollPage(func() {
				a.playlistHeaderSkeleton(m)
				a.playlistCardsSkeleton(m, 1, 168, false)
			})
		case 3:
			a.userProfile(r.ref, d)
		}
	})
}

// userProfile is who a user is over their playlists, or, of the listener,
// over what they keep.
func (a *app) userProfile(ref music.Ref, d *userData) {
	u := d.user
	own := a.ownPage(ref)
	a.scrollPage(func() {
		ui.Row().Style(s.Gap(28), s.Align(s.End)).Children(func() {
			ui.Box().Style(square(artistPhotoSize), s.Shrink(0), s.Radius(artistPhotoSize/2), s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Spread: -10, Color: pal.cardShade})).Children(func() {
				a.coverFill(func() string { return u.ImageURL }, 600, artistPhotoSize/2)
			})
			info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
			a.loadedIn(info, 0)
			info.Children(func() {
				ui.Text("用户").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
				ui.Text(now(func() string { return u.Name })).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
				when(func() bool { return sourceExtensions(ref).Social != nil }, func() {
					ui.Text(now(func() string { return fmt.Sprintf("%s 关注 · %s 粉丝", count(u.Follows), count(u.Followers)) })).Style(s.FontSize(13), s.TextColor(pal.muted))
				})
				when(func() bool {
					return a.profile != nil && !own && ref.Source == accountSource() && accountExtensions().Messages != nil
				}, func() {
					b := pillButton(iconComment, "发私信", pal.hover, pal.text).Style(s.AlignSelf(s.Start))
					b.OnClick(func() {
						a.growFrom("private-messages", b, 14)
						a.messageUser(*u)
					})
				})
				if u.Signature != "" {
					ui.Text(u.Signature).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.MaxLines(2), s.LineHeight(1.45), s.Margin(2, 0, 0, 0))
				}
			})
		})
		if own {
			a.minePage(d)
			return
		}
		a.section("创建的歌单")
		by(func() int {
			switch {
			case d.loading > 0:
				return 0
			case len(d.playlists) == 0:
				return 1
			}
			return 2
		}, func(kind int) {
			switch kind {
			case 0:
				a.playlistCardsSkeleton(a.pageShimmer(), 1, 168, false)
			case 1:
				if d.noLists {
					a.empty("歌单加载失败，重新打开这一页再试")
				} else {
					a.empty("暂无公开歌单")
				}
			default:
				grid(a.columns(168)).Style(s.GapX(20), s.GapY(28)).Children(func() {
					ui.For(now(func() []music.Playlist { return d.playlists }), func(pl music.Playlist) string { return pl.ID }, func(pl music.Playlist) {
						a.listCard(music.Ref{Source: ref.Source, ID: pl.ID}, &pl)
					})
				})
			}
		})
	})
}

func (a *app) userTile(ref music.Ref, name, image, signature string) {
	row := ui.ButtonBase().Style(s.Padding(10, 12), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Hover(s.Background(pal.hover))).FocusRing(false).Label(name)
	row.Children(func() {
		a.cover(image, 120, 48, 24)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
			if signature != "" {
				ui.Text(signature).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.SingleLine(true))
			}
		})
	})
	row.OnClick(func() { a.open(route{page: pageUser, ref: ref}) })
}
