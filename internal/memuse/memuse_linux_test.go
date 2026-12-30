package memuse

import "testing"

func TestParseStatus(t *testing.T) {
	private, commit := parseStatus("Name:\tcloudy\nVmRSS:\t  300 kB\nRssAnon:\t  200 kB\nVmSwap:\t   50 kB\nThreads:\t12\n")
	if private != 200<<10 || commit != 250<<10 {
		t.Errorf("%d private, %d in all", private, commit)
	}
}
