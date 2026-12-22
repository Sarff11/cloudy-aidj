package ui

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// Selected shows the element as chosen among its siblings, in the accent
// color, as a row of a list, and tells assistive technology it is.
func (e *node) Selected(on bool) *node {
	if !on {
		e.checked = 1
		return e
	}
	t := e.c.theme
	e.checked = 2
	e.Background(t.Accent).TextColor(t.AccentText)
	return e
}
