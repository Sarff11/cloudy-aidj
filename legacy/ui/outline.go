package ui

// rotate returns a function turning points around (cx, cy) by deg degrees
// clockwise.
func rotate(cx, cy, deg float32) func(x, y float32) (float32, float32) {
	sin, cos := sincos(deg)
	return func(x, y float32) (float32, float32) { return cx + x*cos - y*sin, cy + x*sin + y*cos }
}
