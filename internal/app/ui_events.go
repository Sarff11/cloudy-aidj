package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// artistEvents lists what an artist posted, a page at a time.
func (a *app) artistEvents(c *ui.Context, ref music.Ref, d *artistData) {
	if d.page.Artist.UserID == "" {
		a.empty(c, "这位歌手还没有自己的账号，没有动态")
		return
	}
	ui.Column(c).Children(func() {
		for i := range d.events {
			a.event(c.Key(d.events[i].ID), ref.Source, &d.events[i])
		}
		a.pageFoot(c, &d.eventsPage, func() { a.loadEvents(ref) })
		if d.eventsPage.loaded && len(d.events) == 0 {
			a.empty(c, "暂无动态")
		}
	})
}

// event is a post: who posted it, when, what it says, its pictures and
// what it shares, which opens its page at source.
func (a *app) event(c *ui.Context, source string, e *music.Event) {
	p := a.pal
	at := func(id string) music.Ref {
		if id == "" {
			return music.Ref{}
		}
		return music.Ref{Source: source, ID: id}
	}
	ui.Column(c).Gap(12).Padding(20, 0).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			a.cover(c, e.User.ImageURL, 120, 40, 20)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, e.User.Name).FontSize(14).FontWeight(600).SingleLine()
				ui.Text(c, time.UnixMilli(e.Time).Format("2006-01-02 15:04")).FontSize(12).TextColor(p.muted)
			})
		})
		if msg := strings.TrimSpace(e.Text); msg != "" {
			ui.Text(c, msg).FontSize(14).LineHeight(1.6)
		}
		if e.Forwarded != "" {
			ui.Text(c, e.Forwarded).FontSize(13).LineHeight(1.5).TextColor(p.muted).Padding(10, 12).Radius(8).Background(p.hover)
		}
		if len(e.Pictures) > 0 {
			ui.Grid(c).Columns(3).Gap(8).MaxWidth(480).Children(func() {
				for i, pic := range e.Pictures {
					ui.Box(c.Key(i)).AspectRatio(1).Children(func() { a.coverFill(c, pic, 400, 8) })
				}
			})
		}
		switch {
		case e.Track != nil:
			// A song has no page: its album's shows it.
			s := e.Track
			a.shared(c, s.Name, "单曲 · "+s.ArtistNames(), s.Album.ImageURL, route{page: pageAlbum, ref: at(s.Album.ID)})
		case e.Album != nil:
			al := e.Album
			a.shared(c, al.Name, "专辑 · "+music.Track{Artists: al.Artists}.ArtistNames(), al.ImageURL, route{page: pageAlbum, ref: at(al.ID)})
		case e.Playlist != nil:
			a.shared(c, e.Playlist.Name, "歌单 · "+e.Playlist.Owner, a.playlistCover(at(e.Playlist.ID), e.Playlist), route{page: pagePlaylist, ref: at(e.Playlist.ID)})
		case e.Artist != nil:
			a.shared(c, e.Artist.Name, "歌手", e.Artist.ImageURL, route{page: pageArtist, ref: at(e.Artist.ID)})
		case e.Video:
			ui.Text(c, "分享了视频，暂不支持在应用内观看").FontSize(12.5).TextColor(p.muted)
		}
		ui.Text(c, fmt.Sprintf("%s 赞 · %s 评论 · %s 转发", count(e.Likes), count(e.Comments), count(e.Shares))).
			FontSize(12).TextColor(p.muted)
	})
}

// shared is what an event shares, as a card that opens its page, if it
// has one.
func (a *app) shared(c *ui.Context, name, sub, pic string, r route) {
	p := a.pal
	card := ui.ButtonBase(c.Key("shared")).Gap(12).Padding(8).Radius(14).AlignItems(ui.Center).Background(p.hover).
		FocusRing(false).Label(name).Disabled(r.ref.IsZero()).MaxWidth(480)
	if card.Hovered() {
		card.Background(p.press)
	}
	card.Children(func() {
		a.cover(c, pic, 120, 44, 8)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(13.5).FontWeight(600).SingleLine()
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine()
		})
	})
	if card.Clicked() {
		a.open(r)
	}
}
