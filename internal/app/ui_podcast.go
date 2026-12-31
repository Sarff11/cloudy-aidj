package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// These ask the account's source for the podcasts the tab picks and the
// most popular, and those a listener made; tests replace them.
var (
	recommendedPodcasts = func() ([]music.Show, error) {
		return accountPodcasts(func(ctx context.Context, p music.Podcasts) ([]music.Show, error) { return p.Recommended(ctx) })
	}
	hotPodcasts = func(limit, offset int) (shows []music.Show, more bool, err error) {
		_, err = accountPodcasts(func(ctx context.Context, p music.Podcasts) ([]music.Show, error) {
			shows, more, err = p.Hot(ctx, limit, offset)
			return shows, err
		})
		return shows, more, err
	}
	createdPodcasts = func(uid int64) ([]music.Show, error) {
		return accountPodcasts(func(ctx context.Context, p music.Podcasts) ([]music.Show, error) {
			return p.Created(ctx, accountUser(uid))
		})
	}
)

// accountPodcasts asks the account's source's Podcasts with ask.
func accountPodcasts(ask func(context.Context, music.Podcasts) ([]music.Show, error)) ([]music.Show, error) {
	p := sourceExtensions(music.Ref{Source: publicSource("podcasts")}).Podcasts
	if p == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return ask(ctx, p)
}

// programsPage is how many episodes to ask for at a time.
const programsPage = 30

// podcastData is what the app has of a podcast: what it is, and its
// episodes, the newest first, as far as they have loaded.
type podcastData struct {
	show        *music.Show
	loading     bool
	err         string
	episodes    []music.Track
	page        paged
	counting    bool         // its numbers are on their way, anew
	countedAt   time.Time    // when they last came
	subscribing bool         // a subscription or its end is on its way
	play        *playRequest // its card's play button waits for it to load
}

// Some sources can load a show independently of its episodes.
type podcastDetails interface {
	Detail(context.Context, string) (*music.Show, error)
}

// sourceShow loads a podcast, with the first page only for combined sources.
func sourceShow(ref music.Ref) (*music.ShowPage, error) {
	if details, ok := sourceExtensions(ref).Podcasts.(podcastDetails); ok {
		ctx, cancel := sourceContext()
		defer cancel()
		show, err := details.Detail(ctx, ref.ID)
		if err != nil {
			return nil, err
		}
		if show == nil || show.ID != ref.ID {
			return nil, music.ErrUnavailable
		}
		return &music.ShowPage{Show: *show}, nil
	}
	var page *music.ShowPage
	err := sourceCall(ref, func(ctx context.Context, src music.Source) (err error) {
		page, err = src.Show(ctx, ref.ID, 0)
		return err
	})
	if err != nil {
		return nil, err
	}
	if page == nil || page.Show.ID != ref.ID {
		return nil, music.ErrUnavailable
	}
	music.FromSource(ref.Source, page.Episodes)
	return page, nil
}

// sourceEpisodes are a page of a podcast's episodes from offset, from its
// source's Podcasts, or its show pages where it has none.
func sourceEpisodes(ref music.Ref, offset int) (episodes []music.Track, more bool, err error) {
	if pods := sourceExtensions(ref).Podcasts; pods != nil {
		ctx, cancel := sourceContext()
		defer cancel()
		page, err := pods.Episodes(ctx, ref.ID, programsPage, offset)
		if err != nil {
			return nil, false, err
		}
		episodes, more = page.Tracks, page.More
	} else {
		err = sourceCall(ref, func(ctx context.Context, src music.Source) error {
			page, err := src.Show(ctx, ref.ID, offset)
			if err == nil {
				episodes, more = page.Episodes, page.More
			}
			return err
		})
		if err != nil {
			return nil, false, err
		}
	}
	music.FromSource(ref.Source, episodes)
	return episodes, more, nil
}

func (a *app) loadPodcast(ref music.Ref) {
	if ref.IsZero() {
		return
	}
	d := a.podcasts[ref]
	if d == nil {
		d = &podcastData{}
		a.podcasts[ref] = d
	}
	_, separate := sourceExtensions(ref).Podcasts.(podcastDetails)
	if !d.page.loaded && (separate || d.show != nil) {
		a.loadPrograms(ref)
	}
	if d.show != nil {
		a.refreshPodcastCounts(d, ref)
		return
	}
	if d.loading {
		return
	}
	d.loading, d.err = true, ""
	if !separate {
		d.page.loading, d.page.err = true, ""
	}
	go func() {
		page, err := sourceShow(ref)
		a.post(func() {
			d.loading = false
			if !separate {
				d.page.loading = false
			}
			if err != nil {
				d.err, d.play = "播客加载失败", nil
				return
			}
			d.show, d.countedAt = &page.Show, time.Now()
			if separate {
				d.fillEpisodes(d.episodes)
				a.playLoaded(d)
				return
			}
			a.episodesLoaded(d, page.Episodes, page.More)
		})
	}()
}

// loadPrograms loads the next page of a podcast's episodes.
func (a *app) loadPrograms(ref music.Ref) {
	d := a.podcasts[ref]
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := len(d.episodes)
	go func() {
		episodes, more, err := sourceEpisodes(ref, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err, d.play = "节目加载失败", nil
				return
			}
			if _, ok := sourceExtensions(ref).Podcasts.(podcastDetails); ok {
				d.fillEpisodes(episodes)
			}
			a.episodesLoaded(d, episodes, more)
		})
	}()
}

// fillEpisodes supplies the show's defaults whichever request finished first.
func (d *podcastData) fillEpisodes(tracks []music.Track) {
	if d.show == nil {
		return
	}
	for i := range tracks {
		t := &tracks[i]
		t.Album.Name = cmp.Or(t.Album.Name, d.show.Name)
		t.Album.ImageURL = cmp.Or(t.Album.ImageURL, d.show.ImageURL)
		if len(t.Artists) == 0 && d.show.Publisher != "" {
			t.Artists = []music.Artist{{Name: d.show.Publisher}}
		}
	}
}

// episodesLoaded lists a page of a podcast's episodes after those loaded.
func (a *app) episodesLoaded(d *podcastData, episodes []music.Track, more bool) {
	d.episodes = append(d.episodes, episodes...)
	d.page.loaded, d.page.more = true, more && len(episodes) > 0
	// Which the listener likes, for their hearts.
	var ids []music.Ref
	for i := range episodes {
		if !heartless(&episodes[i]) {
			ids = append(ids, episodes[i].EpisodeRef())
		}
	}
	a.askProgramLikes(ids)
	a.playLoaded(d)
}

// playProgram plays the episodes loaded, from the one at i: those with
// audio to play.
func (a *app) playProgram(d *podcastData, i int) {
	var queue []music.Track
	at := 0
	for j := range d.episodes {
		if d.episodes[j].ID == "" {
			continue
		}
		if j <= i {
			at = len(queue)
		}
		queue = append(queue, d.episodes[j])
	}
	if len(queue) > 0 {
		a.pl.PlayQueue(queue, at)
	}
}

// playPodcast plays a podcast's episodes from the newest, from its card,
// once it and they have loaded.
func (a *app) playPodcast(ref music.Ref) {
	a.loadPodcast(ref)
	d := a.podcasts[ref]
	if d == nil {
		return
	}
	req := a.requestPlay()
	d.play = &req
	a.playLoaded(d)
}

// playLoaded plays a podcast its card asked to play, once it can, unless
// the listener chose something else meanwhile.
func (a *app) playLoaded(d *podcastData) {
	if d.play == nil || d.show == nil || !d.page.loaded {
		return
	}
	req := *d.play
	d.play = nil
	if a.acceptPlay(req) {
		a.playProgram(d, 0)
	}
}

// toggleSubscribe subscribes the listener to a podcast, or unsubscribes
// them, at once, going back if its source refuses. Signed out, it asks the
// listener to sign in.
func (a *app) toggleSubscribe(ref music.Ref, d *podcastData) {
	if d.show == nil || d.subscribing {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	show := d.show
	tab := a.podcastTab
	sub := !show.Subscribed
	show.Subscribed, d.subscribing = sub, true
	if sub {
		show.Subscribers++
	} else {
		show.Subscribers--
	}
	go func() {
		err := subscribeShow(ref, sub)
		a.post(func() {
			d.subscribing = false
			switch {
			case err != nil:
				show.Subscribed = !sub
				if sub {
					show.Subscribers--
				} else {
					show.Subscribers++
				}
				a.toast = "操作失败，请稍后再试"
				return
			case sub:
				a.say("subscribe", "已订阅")
			default:
				a.say("subscribe", "已取消订阅")
			}
			// The tab lists the account's podcasts.
			if ref.Source != accountSource() {
				return
			}
			if sub {
				tab.subscribed(*show)
			} else {
				tab.unsubscribed(show.ID)
			}
		})
	}()
}

// subscribeShow subscribes to the podcast ref at its source, or ends it;
// tests replace it.
var subscribeShow = func(ref music.Ref, on bool) error {
	return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.SubscribeShow(ctx, ref.ID, on) })
}

func (a *app) podcastPage() {
	r := a.route
	by(func() int {
		switch d := a.podcasts[r.ref]; {
		case d == nil:
			return 0
		case d.show != nil:
			return 3
		case d.loading:
			return 2
		}
		return 1
	}, func(kind int) {
		d := a.podcasts[r.ref]
		switch kind {
		case 1:
			a.centered(func() string { return d.err }, func() { a.load(r) })
		case 2:
			m := a.pageShimmer()
			a.trackSkeleton(m, true, func() { a.playlistHeaderSkeleton(m) })
		case 3:
			a.scrollPage(func() {
				a.podcastHeader(r.ref, d)
				a.section("节目")
				each(func() []music.Track { return d.episodes }, func(i int, _ *music.Track) {
					a.programRow(d, i)
				})
				a.pageFoot(func() *paged { return &d.page }, func() { a.loadPrograms(r.ref) })
				when(func() bool { return d.page.loaded && len(d.episodes) == 0 }, func() { a.empty("暂无节目") })
			})
		}
	})
}

// podcastHeader is a podcast's cover beside who makes it and what to do
// with it.
func (a *app) podcastHeader(ref music.Ref, d *podcastData) {
	show := func() *music.Show { return d.show }
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 8, 0)).Children(func() {
		a.headCover(func() string { return show().ImageURL })
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(now(func() string {
				if c := show().Category; c != "" {
					return "播客 · " + c
				}
				return "播客"
			})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
			ui.Text(now(func() string { return show().Name })).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			by(func() [2]string { return [2]string{show().PublisherID, show().Publisher} }, func(dj [2]string) {
				ui.RichText(func() {
					if dj[0] != "" {
						a.link(dj[1], pal.muted, pal.text, route{page: pageUser, ref: music.Ref{Source: ref.Source, ID: dj[0]}})
						ui.Text(" · ")
					}
					ui.Text(now(func() string {
						return fmt.Sprintf("%d 期 · %s 人订阅", show().EpisodeCount, count(int(show().Subscribers)))
					}))
				}).Style(s.FontSize(13), s.TextColor(pal.muted))
			})
			a.introLine("播客简介", func() string { return show().Description }, music.Ref{})
			w := now(a.pageWidth)
			buttons, fit := a.headRow(func() bool { return w() < socialWide })
			buttons.Children(func() {
				pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playProgram(d, 0) })
				by(func() bool { return show().Subscribed }, func(subscribed bool) {
					icon, label := iconPlus, "订阅"
					if subscribed {
						icon, label = iconCheck, "已订阅"
					}
					softPill(icon, label, pal.text).OnClick(func() { a.toggleSubscribe(ref, d) })
				})
				a.commentPill(func() int { return show().Comments }, fit)
				a.sharePill("播客", func() (string, string) { return show().Name, show().URL }, func() int { return show().Shares }, fit)
			})
		})
	})
}

// programRow is an episode in its podcast's list, which a click plays.
func (a *app) programRow(d *podcastData, i int) {
	// The episode as it is in the list, which a new count replaces.
	ep := func() *music.Track { return &d.episodes[min(i, len(d.episodes)-1)] }
	first := ep()
	playing := now(func() bool {
		cur := a.pl.Current()
		return cur != nil && cur.IsEpisode() && cur.EpisodeRef() == ep().EpisodeRef()
	})
	row := ui.ButtonBase().Key(first.EpisodeID).Style(s.Height(60), s.PaddingX(12), s.Gap(14), s.Radius(8), s.Align(s.Center)).
		FocusRing(false).Label(first.Name).Disabled(first.ID == "")
	hovered := hovering(row)
	row.Style(s.When(hovered.Get, s.Background(pal.hover)), s.When(playing, s.Background(pal.accent.Alpha(0.08))))
	row.Children(func() {
		a.cover(first.Album.ImageURL, 96, 40, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(first.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true), s.When(playing, s.TextColor(pal.accent)))
			ui.Text(time.UnixMilli(first.PublishedAt).Format("2006-01-02")).Style(s.FontSize(12), s.TextColor(pal.muted))
		})
		when(playing, a.nowPlayingBars)
		// A liked episode's heart shows; the others' as the pointer is on them.
		ui.Box().Style(square(32), centered).Children(func() {
			when(func() bool { return hovered.Get() || a.isLiked(ep()) }, func() {
				a.likeButton(ep, 15, pal.muted)
			})
		})
		ui.Text(clock(first.Length())).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(pal.muted))
	})
	row.OnClick(func() { a.playProgram(d, i) })
}

// podcastRow is a podcast of the account's source in a list, opening its
// page.
func (a *app) podcastRow(pod *music.Show) {
	a.showTile(accountRef(pod.ID), pod.Name, pod.ImageURL, pod.Publisher, pod.Description, pod.EpisodeCount)
}

func (a *app) showTile(ref music.Ref, name, image, publisher, description string, count int) {
	row := ui.ButtonBase().Style(s.Padding(10, 12), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Hover(s.Background(pal.hover))).FocusRing(false).Label(name)
	row.Children(func() {
		a.cover(image, 160, 64, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
			meta := []string{fmt.Sprintf("%d 期", count)}
			if publisher != "" {
				meta = append([]string{publisher}, meta...)
			}
			ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.SingleLine(true))
			if description != "" {
				ui.Text(description).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.SingleLine(true))
			}
		})
	})
	row.OnClick(func() { a.open(route{page: pagePodcast, ref: ref}) })
}

// programPane is what the episode playing is about, in Now Playing, in
// place of a song's lyrics.
func (a *app) programPane(tr *music.Track) {
	ui.ScrollView().Key(tr.Key()).Style(s.Grow(1), s.Padding(4, 12, 48, 0)).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = "这期节目没有简介"
		}
		ui.Text(desc).Style(s.FontSize(15), s.LineHeight(1.7), s.TextColor(white.Alpha(0.75)))
	})
}

// podcastTab is what the podcasts tab lists: the podcasts the listener
// subscribes to, NetEase's picks, and the most popular, as far as they have
// loaded.
type podcastTab struct {
	mine    []music.Show // those the listener made
	subs    []music.Show // the latest subscribed first
	picks   []music.Show
	hot     []music.Show
	hotPage paged
	hotAt   int // how far into NetEase's list the next page starts
	loading bool
	err     string
	// missing says the rest loaded and mine or subs did not: they are asked
	// for again as the tab next opens.
	missing bool
}

// ownPodcasts are the podcasts the listener made and subscribes to, and
// whether the source answered for each.
type ownPodcasts struct {
	mine, subs       []music.Show
	hasMine, hasSubs bool
}

// ask asks for those there is no answer for yet.
func (o *ownPodcasts) ask(uid int64) {
	answered := func(err error) bool { return err == nil || errors.Is(err, music.ErrUnsupported) }
	var err error
	if !o.hasSubs {
		o.subs, err = subscribedPodcasts()
		o.hasSubs = answered(err)
	}
	if !o.hasMine {
		o.mine, err = createdPodcasts(uid)
		o.hasMine = answered(err)
	}
}

// own lists o, keeping what was listed where there is no answer.
func (t *podcastTab) own(o ownPodcasts) {
	if o.hasSubs {
		t.subs = o.subs
	}
	if o.hasMine {
		t.mine = o.mine
	}
	t.missing = !o.hasSubs || !o.hasMine
}

func (a *app) loadPodcastTab() {
	t := a.podcastTab
	if t.hotPage.loaded && !t.missing || t.loading {
		return
	}
	t.loading, t.err = true, ""
	signedIn := a.profile != nil && publicSource("podcasts") == accountSource()
	var uid int64
	if signedIn {
		uid = a.uid()
	}
	own := ownPodcasts{hasMine: !signedIn, hasSubs: !signedIn}
	if t.hotPage.loaded {
		go func() {
			own.ask(uid)
			a.post(func() {
				t.loading = false
				t.own(own)
			})
		}()
		return
	}
	go func() {
		own.ask(uid)
		picks, err1 := recommendedPodcasts()
		hot, more, err2 := hotPodcasts(programsPage, 0)
		if err1 == nil || err2 == nil {
			// The source answers by now: they were asked first, maybe as
			// the network came back.
			own.ask(uid)
		}
		a.post(func() {
			t.loading = false
			if err1 != nil && err2 != nil {
				t.err = "无法连接" + accountSourceName() + "，请检查网络"
				return
			}
			t.own(own)
			t.picks = picks
			t.addHot(hot)
			t.hotPage = paged{loaded: true, more: more && len(hot) > 0}
			if err2 != nil {
				t.hotPage.err = "热门播客加载失败"
			}
		})
	}()
}

// loadHotPodcasts loads the next page of the most popular podcasts.
func (a *app) loadHotPodcasts() {
	t := a.podcastTab
	if t.hotPage.loading {
		return
	}
	t.hotPage.loading, t.hotPage.err = true, ""
	offset := t.hotAt
	go func() {
		hot, more, err := hotPodcasts(programsPage, offset)
		a.post(func() {
			t.hotPage.loading = false
			if err != nil {
				t.hotPage.err = "热门播客加载失败"
				return
			}
			t.addHot(hot)
			t.hotPage.more = more && len(hot) > 0
		})
	}()
}

// addHot lists a page of the most popular podcasts after those listed,
// but those already listed: NetEase's pages overlap, a podcast often
// coming again a page or two later.
func (t *podcastTab) addHot(page []music.Show) {
	t.hotAt += len(page)
	for _, pod := range page {
		if !slices.ContainsFunc(t.hot, func(p music.Show) bool { return p.ID == pod.ID }) {
			t.hot = append(t.hot, pod)
		}
	}
}

// subscribed lists a podcast the listener just subscribed to first, once
// the tab has loaded what they subscribe to.
func (t *podcastTab) subscribed(pod music.Show) {
	if !t.hotPage.loaded {
		return
	}
	t.unsubscribed(pod.ID)
	t.subs = append([]music.Show{pod}, t.subs...)
}

// unsubscribed takes a podcast out of the listener's subscriptions.
func (t *podcastTab) unsubscribed(id string) {
	t.subs = slices.DeleteFunc(t.subs, func(p music.Show) bool { return p.ID == id })
}

func (a *app) podcastsPage() {
	t := a.podcastTab
	by(func() int {
		switch {
		case t.hotPage.loaded:
			return 2
		case t.loading:
			return 1
		}
		return 0
	}, func(kind int) {
		if kind == 0 {
			a.centered(func() string { return t.err }, a.loadPodcastTab)
			return
		}
		a.pageScroller(pagePad, 48, func() {
			a.heading(just("播客"), just(""))
			if kind == 1 {
				m := a.pageShimmer()
				a.section("精选播客").Style(s.Margin(0, 0, 14, 0))
				a.playlistCardsSkeleton(m, 1, 150, true)
				a.section("热门播客")
				a.playlistCardsSkeleton(m, 2, 150, true)
				return
			}
			lists := []struct {
				title string
				pods  func() []music.Show
			}{
				{"我创建的", func() []music.Show { return t.mine }},
				{"我的订阅", func() []music.Show { return t.subs }},
				{"精选播客", func() []music.Show { return t.picks }},
				{"热门播客", func() []music.Show { return t.hot }},
			}
			by(func() (has [4]bool) {
				for i, l := range lists {
					has[i] = len(l.pods()) > 0
				}
				return has
			}, func(has [4]bool) {
				// The first list starts right under the heading.
				first := true
				for i, l := range lists {
					if !has[i] {
						continue
					}
					if h := a.section(l.title); first {
						h.Style(s.Margin(0, 0, 14, 0))
					}
					first = false
					grid(a.columns(150)).Key(l.title).Style(s.GapX(20), s.GapY(28)).Children(func() {
						ui.For(now(l.pods), func(pod music.Show) string { return pod.ID }, func(pod music.Show) {
							a.podcastCard(&pod)
						})
					})
				}
			})
			a.pageFoot(func() *paged { return &t.hotPage }, a.loadHotPodcasts)
		})
	})
}

// podcastCard is a podcast's cover over its name and, for those the
// listener subscribes to, its newest episode; for the others, why to
// listen.
func (a *app) podcastCard(pod *music.Show) {
	ref := music.Ref{Source: publicSource("podcasts"), ID: pod.ID}
	a.coverCard(coverCard{
		name: pod.Name, cover: func() string { return pod.ImageURL }, plays: pod.PlayCount,
		sub:  just(cmp.Or(pod.LastEpisode, pod.Note, pod.Publisher)),
		play: func() { a.playPodcast(ref) },
		open: func() { a.open(route{page: pagePodcast, ref: ref}) },
	})
}
