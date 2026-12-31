package audio

import (
	"testing"
	"time"
)

// An output another program has to itself is there and does not open: it is
// tried apart, less and less often, and gone back to once that worked. What
// plays stopped twice a second for it.
func TestRefusedOutputTriedApart(t *testing.T) {
	var r refusal
	at := time.Unix(1000, 0)
	free, tries := false, 0
	try := func(id string) <-chan bool {
		if id != "DAC" {
			t.Fatalf("tried %q", id)
		}
		tries++
		done := make(chan bool, 1)
		done <- free
		return done
	}
	// for d goes by looks twice a second, and says when it would go back.
	after := func(d time.Duration, there bool) time.Duration {
		for past := time.Duration(0); past < d; past += 500 * time.Millisecond {
			at = at.Add(500 * time.Millisecond)
			if r.over("DAC", there, at, try) {
				return past + 500*time.Millisecond
			}
		}
		return -1
	}
	r.note("DAC", true, at)
	if d := after(2*time.Minute, true); d >= 0 {
		t.Fatalf("back to it after %v, refused still", d)
	}
	if tries < 4 || tries > 8 {
		t.Errorf("tried %d times in two minutes", tries)
	}
	free = true
	if d := after(time.Minute, true); d < 0 || d > 31*time.Second {
		t.Errorf("let go, back to it after %v", d)
	}
	r = refusal{}

	// One that is gone is not tried, and opens as soon as it is back.
	r.note("DAC", true, at)
	tries = 0
	if d := after(time.Minute, false); d >= 0 || tries > 0 {
		t.Fatalf("gone: back to it after %v, tried %d times", d, tries)
	}
	if d := after(time.Minute, true); d != 500*time.Millisecond {
		t.Errorf("plugged in again, back to it after %v", d)
	}
}
