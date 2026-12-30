package gpuuse

import "testing"

// A process that draws nothing keeps no GPU busy, and Windows says so or
// tells nothing; neither may fail.
func TestRead(t *testing.T) {
	m, err := Open()
	if err != nil {
		t.Skip(err) // a server without the counters
	}
	defer m.Close()
	for range 3 {
		if v, ok := m.Read(); ok && (v < 0 || v > 100) {
			t.Errorf("%v%% busy", v)
		}
	}
}

func TestName(t *testing.T) { t.Logf("%q", Name()) }
