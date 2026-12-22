package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// dislikeKind is what not liking tr tells NetEase, if anything: the
// personal FM playing it, or the day's recommendation it is one of.
func (a *app) dislikeKind(tr *music.Track) (label string, do func()) {
	if a.profile == nil || tr == nil || tr.IsEpisode() || tr.Source != music.NetEase {
		return "", nil
	}
	if cur := a.pl.Current(); cur != nil && cur.Ref() == tr.Ref() && strings.HasPrefix(a.pl.Radio(), "fm:") {
		return "不喜欢", a.trashFM
	}
	if slices.ContainsFunc(a.daily, func(d music.Track) bool { return d.Ref() == tr.Ref() }) {
		song := *tr
		return "不感兴趣", func() { a.dislikeDaily(song) }
	}
	return "", nil
}

// npAddButton is, by the heart in Now Playing, 添加到歌单 for the song
// playing (#403): where 不感兴趣 stood for the FM and the day's songs, which
// the song's menu keeps.
func (a *app) npAddButton(tr *music.Track, size float32, color s.Color) {
	if tr == nil || tr.IsEpisode() || tr.Source != music.NetEase {
		return
	}
	// In a slot as wide as the heart's and the comments', which it stands
	// by, at the same steps.
	ui.Box().Key("add-slot").Style(s.Width(countSlot(size, true)), s.NoShrink(true)).Children(func() {
		b := iconButton(iconBarAdd, size, color, "添加到歌单").Style(s.Width(size+16), s.Height(size+16))
		b.OnClick(func() {
			a.addToPlaylistMenu(b, tr)
		})
	})
}

// dislikeDaily takes song out of the day's songs, and puts in its place
// the one NetEase gives for it. Playing, it goes on to the next.
func (a *app) dislikeDaily(song music.Track) {
	at := slices.IndexFunc(a.daily, func(d music.Track) bool { return d.Ref() == song.Ref() })
	if at < 0 {
		return
	}
	if cur := a.pl.Current(); cur != nil && cur.Ref() == song.Ref() {
		a.pl.Next()
	}
	a.daily = slices.Delete(slices.Clone(a.daily), at, at+1)
	a.toast = "已减少推荐：" + song.Name
	a.redraw()
	go func() {
		next, err := dailyDislike(song.ID)
		a.post(func() { a.dailyReplaced(at, next, err) })
	}()
}

// dailyReplaced puts next where the song not liked was, at, as NetEase
// answered; nil for none.
func (a *app) dailyReplaced(at int, next *music.Track, err error) {
	switch {
	case err != nil:
		a.toast = "没能告诉" + accountSourceName() + "：" + err.Error()
	case next != nil && !slices.ContainsFunc(a.daily, func(d music.Track) bool { return d.Ref() == next.Ref() }):
		a.daily = slices.Insert(slices.Clone(a.daily), min(at, len(a.daily)), *next)
	}
	a.redraw()
}

// dailyDislike tells the account's source the listener does not care for
// its pick id, and returns the one it picks instead; tests replace it.
var dailyDislike = func(id string) (*music.Track, error) {
	d := accountExtensions().Discover
	if d == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	t, err := d.Dislike(ctx, id)
	if t == nil {
		return nil, err
	}
	picked := []music.Track{*t}
	music.FromSource(accountSource(), picked)
	return &picked[0], err
}
