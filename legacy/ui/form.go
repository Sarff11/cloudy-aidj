package ui

import "github.com/egoist/mygo/internal/text"

// nameOf returns the name an element gives another (nameFrom): its Label,
// or the text it is.
func (e *node) nameOf() string {
	if e.label == "" && e.kind == kindText {
		return e.text
	}
	return e.label
}

// inputBorder is the border of the box of a text input: the theme's
// Accent while it has the focus,
// darker while the pointer is over the box.
func inputBorder(t *Theme, box, in *node) {
	switch {
	case in.Focused():
		box.borderC = t.Accent
	case box.Hovered():
		box.borderC = t.Border.Mix(t.Text, 0.25)
	}
}

// alignBaselines lines up the first lines of text of a row's children,
// moving down
// those whose first line is higher. A child without text, as a switch,
// takes the baseline a line of the others' text centered on its first
// control would have.
func alignBaselines(e *node) {
	var ascent, descent float32
	for ch := e.first; ch != nil && ascent == 0; ch = ch.next {
		if l := firstLine(ch); l != nil && ch.flags&flagAbsolute == 0 {
			ascent, descent = l.Ascent, l.Descent
		}
	}
	if ascent == 0 {
		return
	}
	at := func(ch *node) (float32, bool) {
		b, _, ok := anchor(ch, ascent, descent)
		return b, ok
	}
	var top float32
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&flagAbsolute == 0 {
			if b, ok := at(ch); ok {
				top = max(top, ch.y+b)
			}
		}
	}
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&flagAbsolute == 0 {
			if b, ok := at(ch); ok {
				ch.y = top - b
			}
		}
	}
}

// anchor returns how far below e's top the baseline its row lines up on
// is: that of its first line of text, or, where a control comes first, a
// line of the row's text centered on it, so that a control without text,
// as a row of swatches, lines up with its label rather than with a
// description under it. In a row, whose children sit side by side, text
// comes before what is drawn beside it, as a status dot or an icon. text
// reports whether the baseline is that of a text.
func anchor(e *node, ascent, descent float32) (b float32, text, ok bool) {
	if e.flags&flagInvisible != 0 || e.hidden {
		return 0, false, false
	}
	switch {
	case e.kind == kindText || e.kind == kindInput:
		b, ok := firstBaseline(e)
		return b, ok, ok
	case e.flags&(flagFocusable|flagEditable|flagClickable) != 0 || e.first == nil:
		if b, ok := firstBaseline(e); ok {
			return b, true, true
		}
		if e.h > 0 {
			return e.h/2 + (ascent-descent)/2, false, true
		}
		return 0, false, false
	}
	var first float32
	found := false
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&(flagAbsolute|flagInvisible) != 0 {
			continue
		}
		b, text, ok := anchor(ch, ascent, descent)
		if !ok {
			continue
		}
		if text || !e.row {
			return ch.y + b, text, true
		}
		if !found {
			first, found = ch.y+b, true
		}
	}
	return first, false, found
}

// firstLine returns the first line of text in the element, as last laid
// out, or nil.
func firstLine(e *node) *text.Line {
	if e.flags&flagInvisible != 0 || e.hidden {
		return nil
	}
	switch e.kind {
	case kindText:
		if e.tl != nil && len(e.tl.Lines) > 0 {
			return &e.tl.Lines[0]
		}
		return nil
	case kindInput:
		if ed := e.st.editor; ed != nil {
			return ed.firstLine()
		}
		return nil
	}
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&flagAbsolute == 0 {
			if l := firstLine(ch); l != nil {
				return l
			}
		}
	}
	return nil
}

// firstBaseline returns how far below the element's top the baseline of
// its first line of text is, as last laid out, and false for an element
// without text.
func firstBaseline(e *node) (float32, bool) {
	if e.flags&flagInvisible != 0 || e.hidden {
		return 0, false
	}
	switch e.kind {
	case kindText:
		if e.tl != nil && len(e.tl.Lines) > 0 {
			return e.contentY() + e.tl.Lines[0].Baseline, true
		}
		return 0, false
	case kindInput:
		if ed := e.st.editor; ed != nil {
			if l := ed.firstLine(); l != nil {
				return ed.originY + l.Baseline, true
			}
		}
		return 0, false
	}
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&(flagAbsolute|flagInvisible) != 0 {
			continue
		}
		if b, ok := firstBaseline(ch); ok {
			return ch.y + b, true
		}
	}
	return 0, false
}
