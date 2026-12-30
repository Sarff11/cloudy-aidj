package memuse

import (
	"os"
	"strconv"
	"strings"
)

func process() (private, commit uint64, shared bool) {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, 0, false
	}
	private, commit = parseStatus(string(b))
	return private, commit, false
}

// parseStatus reads the app's own memory out of /proc/self/status, and that
// with what was swapped out.
func parseStatus(s string) (private, commit uint64) {
	kb := map[string]uint64{}
	for line := range strings.Lines(s) {
		name, rest, _ := strings.Cut(line, ":")
		if f := strings.Fields(rest); len(f) == 2 && f[1] == "kB" {
			kb[name], _ = strconv.ParseUint(f[0], 10, 64)
		}
	}
	return kb["RssAnon"] << 10, (kb["RssAnon"] + kb["VmSwap"]) << 10
}
