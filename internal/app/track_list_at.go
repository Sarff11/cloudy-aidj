package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// trackListAt is the list of songs, or of cards, the page open shows, for
// what is outside it: which of its rows show, and to have it show one. The
// zero value is of a page without one.
type trackListAt struct {
	visible  func() (first, last int)
	scrollTo func(row int, align s.Alignment, anim ...ui.Animation)
}

// Visible is the rows showing, none (0, -1) where there is no list.
func (l trackListAt) Visible() (first, last int) {
	if l.visible == nil {
		return 0, -1
	}
	return l.visible()
}

// ScrollTo has the list show row.
func (l trackListAt) ScrollTo(row int, align s.Alignment, anim ...ui.Animation) {
	if l.scrollTo != nil {
		l.scrollTo(row, align, anim...)
	}
}

// listsTracks has a.trackList be list, one the page made.
func listsTracks[T any, K comparable](a *app, list *ui.ListElement[T, K]) {
	a.trackList = trackListAt{visible: list.Visible, scrollTo: list.ScrollTo}
}
