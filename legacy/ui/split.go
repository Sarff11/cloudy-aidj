package ui

// Split lays out first and second side by side, with a divider between
// them that the user drags to resize them, or moves with the arrows once
// it has the keyboard focus: *size is the width of first, which the
// divider keeps 40 DIPs from either edge. With less room than that, first
// gives way, keeping *size for when there is room again. Changed reports a
// move. Right to left (Direction), first is on the right.
//
//	ui.Split(c, &app.sidebar, app.files, app.editor).Fill()
func coreSplit(c *context, size *float32, first, second func()) *node {
	return split(c, size, first, second, false)
}

// SplitVertical is Split with first above second, *size its height.
func coreSplitVertical(c *context, size *float32, first, second func()) *node {
	return split(c, size, first, second, true)
}

// split shares the room between first and second: *size is first's size
// in DIPs.
func split(c *context, size *float32, first, second func(), vertical bool) *node {
	t := c.theme
	minPane, grip := t.Space(10), t.Space(1.5)
	stack := func() *node {
		// One element or the other: creating one adds it to the parent.
		if vertical {
			return coreColumn(c)
		}
		return coreRow(c)
	}
	length := func(n *node, v float32) {
		if vertical {
			n.Height(v)
		} else {
			n.Width(v)
		}
	}
	minLength := func(n *node, v float32) {
		if vertical {
			n.MinHeight(v)
		} else {
			n.MinWidth(v)
		}
	}
	e := stack().AlignItems(Stretch)
	e.widget = "Split"
	e.Children(func() {
		// The panes meet at a line one DIP thick, with nothing between them
		// and it. The handle the pointer drags spans a few DIPs over either
		// pane, above them: it is placed in this box, which has no padding,
		// whatever the split's.
		in := stack().Grow(1).AlignItems(Stretch)
		minLength(in, 0)
		// The room to share, as the last frame laid it out.
		total := in.st.w
		if vertical {
			total = in.st.h
		}
		// shown is first's size as the last frame laid it out. Drags and
		// keys move the divider from there, not from *size, which a split
		// too small for it does not show.
		shown := *size
		if total > 0 && *size > minPane {
			shown = fitSplit(*size, total, minPane)
		}
		set := func(v float32) {
			v = fitSplit(v, total, minPane)
			if v != *size {
				*size = v
				e.st.markChanged()
				c.rt.consumed = true
			}
		}
		in.Children(func() {
			// The layout sizes the panes, not shown: shown uses the last
			// frame's room, and the layout uses this frame's.
			a := coreBox(c).Shrink(1).Clip()
			length(a, *size)
			minLength(a, min(*size, minPane))
			a.Children(first)

			// The line takes the focus between the panes, in their order.
			div := coreBox(c).Shrink(0).Focusable().Role(RoleSplitter).Label(c.texts().Divider())
			div.widget = "Divider"
			div.flags |= flagOwnRing
			length(div, 1)
			// The arrows move the line the way they point.
			back, forth := div.arrows()
			if vertical {
				back, forth = KeyUp, KeyDown
			}
			div.afterInput(func() {
				if div.Shortcut(0, back) {
					set(shown - t.Space(2.5))
				}
				if div.Shortcut(0, forth) {
					set(shown + t.Space(2.5))
				}
			})
			div.hasRange, div.accRange = true, [3]float64{float64(minPane), float64(max(total-1-minPane, minPane)), float64(shown)}
			div.accStep = float64(t.Space(2.5))

			b := coreBox(c).Grow(1).Shrink(1).Clip()
			minLength(b, minPane)
			b.Children(second)

			// placeOn keeps the handle on the divider where this frame lays
			// it out, also when the first pane gives way.
			handle := coreBox(c).Absolute()
			handle.placeOn = div
			handle.flags |= flagDraggable | flagHover
			if vertical {
				handle.Left(0).Right(0).Top(-(grip - 1) / 2).Height(grip).Cursor(CursorResizeNS)
			} else {
				handle.Top(0).Bottom(0).Start(-(grip - 1) / 2).Width(grip).Cursor(CursorResizeEW)
			}
			// A press there focuses the line, as a press on it would. Only a
			// move changes the size, so a press keeps *size for when there is
			// room again.
			dx, dy, held := handle.Dragged()
			handle.afterInput(func() {
				if !held {
					return
				}
				div.Focus()
				if dx == 0 && dy == 0 {
					return
				}
				switch {
				case vertical:
					set(shown + dy)
				case handle.rtl():
					set(shown - dx)
				default:
					set(shown + dx)
				}
			})
			div.Draw(func(p *Painter, r Rect) {
				line := t.Border
				if held || handle.Hovered() {
					line = t.Accent
				}
				p.Fill(r, line, 0)
			})
			handle.Draw(func(p *Painter, r Rect) {
				if div.FocusVisible() {
					p.FocusRing(r, [4]float32{})
				}
			})
		})
	})
	return e
}

// fitSplit clamps v, the first pane's size, to leave minPane on either side
// of the divider in total, the room as last laid out (0 before the first
// layout).
func fitSplit(v, total, minPane float32) float32 {
	if total > 0 {
		v = min(v, total-1-minPane)
	}
	return max(v, minPane)
}
