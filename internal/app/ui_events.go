package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// artistEvents lists what an artist posted, a page at a time.
func (a *app) artistEvents(ref music.Ref, d *artistData) {
	if d.page.Artist.UserID == "" {
		a.empty("这位歌手还没有自己的账号，没有动态")
		return
	}
	ui.Column().Children(func() {
		ui.For(now(func() []music.Event { return d.events }), func(e music.Event) string { return e.ID }, func(e music.Event) {
			a.event(ref.Source, &e)
		})
		a.pageFoot(func() *paged { return &d.eventsPage }, func() { a.loadEvents(ref) })
		when(func() bool { return d.eventsPage.loaded && len(d.events) == 0 }, func() { a.empty("暂无动态") })
	})
}

// event is a post: who posted it, when, what it says, its pictures and
// what it shares, which opens its page at source.
func (a *app) event(source string, e *music.Event) {
	at := func(id string) music.Ref {
		if id == "" {
			return music.Ref{}
		}
		return music.Ref{Source: source, ID: id}
	}
	ui.Column().Style(s.Gap(12), s.Padding(20, 0)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			a.cover(e.User.ImageURL, 120, 40, 20)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(e.User.Name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
				ui.Text(time.UnixMilli(e.Time).Format("2006-01-02 15:04")).Style(s.FontSize(12), s.TextColor(pal.muted))
			})
		})
		if msg := strings.TrimSpace(e.Text); msg != "" {
			ui.Text(msg).Style(s.FontSize(14), s.LineHeight(1.6))
		}
		if e.Forwarded != "" {
			ui.Text(e.Forwarded).Style(s.FontSize(13), s.LineHeight(1.5), s.TextColor(pal.muted), s.Padding(10, 12), s.Radius(8), s.Background(pal.hover))
		}
		if len(e.Pictures) > 0 {
			grid(just(3)).Style(s.Gap(8), s.MaxWidth(480)).Children(func() {
				for i, pic := range e.Pictures {
					ui.Box().Key(i).Style(s.AspectRatio(1)).Children(func() { a.coverFill(just(pic), 400, 8) })
				}
			})
		}
		switch {
		case e.Track != nil:
			// A song has no page: its album's shows it.
			t := e.Track
			a.shared(t.Name, "单曲 · "+t.ArtistNames(), t.Album.ImageURL, route{page: pageAlbum, ref: at(t.Album.ID)})
		case e.Album != nil:
			al := e.Album
			a.shared(al.Name, "专辑 · "+music.Track{Artists: al.Artists}.ArtistNames(), al.ImageURL, route{page: pageAlbum, ref: at(al.ID)})
		case e.Playlist != nil:
			a.shared(e.Playlist.Name, "歌单 · "+e.Playlist.Owner, a.playlistCover(at(e.Playlist.ID), e.Playlist), route{page: pagePlaylist, ref: at(e.Playlist.ID)})
		case e.Artist != nil:
			a.shared(e.Artist.Name, "歌手", e.Artist.ImageURL, route{page: pageArtist, ref: at(e.Artist.ID)})
		case e.Video:
			ui.Text("分享了视频，暂不支持在应用内观看").Style(s.FontSize(12.5), s.TextColor(pal.muted))
		}
		ui.Text(fmt.Sprintf("%s 赞 · %s 评论 · %s 转发", count(e.Likes), count(e.Comments), count(e.Shares))).
			Style(s.FontSize(12), s.TextColor(pal.muted))
	})
}

// shared is what an event shares, as a card that opens its page, if it
// has one.
func (a *app) shared(name, sub, pic string, r route) {
	card := ui.ButtonBase().Style(s.Gap(12), s.Padding(8), s.Radius(14), s.Align(s.Center), s.Background(pal.hover), s.Hover(s.Background(pal.press)), s.MaxWidth(480)).
		FocusRing(false).Label(name).Disabled(r.ref.IsZero())
	card.Children(func() {
		a.cover(pic, 120, 44, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
			ui.Text(sub).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true))
		})
	})
	card.OnClick(func() { a.open(r) })
}
