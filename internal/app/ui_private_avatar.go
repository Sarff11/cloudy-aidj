package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

type privateAvatarKey struct {
	account int
	userID  string
}

func (a *app) privateAvatar(user func() music.User, size float32, empty s.Color, visible func() bool) {
	box := ui.Box().Style(square(size), s.Radius(size/2), s.Shrink(0), s.When(func() bool { return !visible() }, s.Background(empty)))
	box.Children(func() {
		// Made as it comes into sight, so that cached artwork shows at once
		// rather than fade in.
		ui.Show(visible, func() {
			pic := a.picture(coverOf{url: func() string { return user().ImageURL }, px: just(max(114, int(size*3))), same: func() any { return privateAvatarKey{account: a.accountGen, userID: user().ID} }})
			in := nArtIn(func() bool { return pic.Get() != nil })
			ui.Show(func() bool { return in.Get() < 1 }, func() { ui.Box().Style(fills, s.Radius(size/2), s.Background(empty)) })
			artImage(pic.Get, size/2, in)
		})
	})
}
