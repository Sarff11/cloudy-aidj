package app

import (
	"testing"
)

// The pitch classes of a key's scale, its tonic triad the loudest, are
// heard in that key, major or minor; silence has none.
func TestKeyOfScales(t *testing.T) {
	scale := func(tonic int, steps []int) (ch [12]float32) {
		for i, s := range steps {
			ch[(tonic+s)%12] = 0.5
			if i%2 == 0 && i < 6 {
				ch[(tonic+s)%12] = 1 // the triad: the first, third and fifth
			}
		}
		return ch
	}
	if name, sure := keyOf(scale(7, []int{0, 2, 4, 5, 7, 9, 11})); name != "G 大调" || sure <= 0 {
		t.Errorf("G major's scale: %q, sure %.2f", name, sure)
	}
	if name, _ := keyOf(scale(9, []int{0, 2, 3, 5, 7, 8, 11})); name != "A 小调" {
		t.Errorf("A minor's scale: %q", name)
	}
	if name, _ := keyOf([12]float32{}); name != "" {
		t.Errorf("silence: %q", name)
	}
}
