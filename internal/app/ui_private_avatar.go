package app

import (
	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

type privateAvatarKey struct {
	account int
	userID  string
}

func (a *app) privateAvatar(c *ui.Context, user music.User, size float32, empty ui.Color, visible bool) {
	key := privateAvatarKey{account: a.accountGen, userID: user.ID}
	box := ui.Box(c.Key(key)).Size(size, size).Radius(size / 2).Shrink(0)
	held := ui.Local(box, "artwork", func() *artwork { return nil })
	if !visible || user.ImageURL == "" {
		*held = nil
		box.Background(empty)
		return
	}
	// The chat header shares the 38px contact row's artwork.
	art := a.art.get(sizedImage(user.ImageURL, max(114, int(size*3))), false)
	bmp := bitmap(art)
	// Keep the last displayed image alive through cache eviction and while
	// a replacement for the same contact loads.
	if bmp != nil {
		*held = art
	} else {
		bmp = bitmap(*held)
	}
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(empty)
	}
	box.Children(func() { artImage(c, bmp, size/2, in) })
}
