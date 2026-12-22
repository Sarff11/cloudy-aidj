package ui

// RowDoubleClicked reports, while a row of a List builds, that
// the row was double-clicked since the last frame with the pointer over the
// element: a cell sees its row's double click this way and leaves the click
// to the row, which chooses, where DoubleClicked would take it.
func (e *node) RowDoubleClicked() bool {
	if !e.hasState() {
		return false
	}
	row := e.c.row
	return row != nil && row.double && e.Hovered()
}
