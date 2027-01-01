package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Actions and placeholders don't end in "…", which the owner finds to say
// nothing there; it is for what is under way, and for text cut short.
func TestActionsEndWithoutDots(t *testing.T) {
	words := regexp.MustCompile(`"[^"]*[\p{Han}》]…"`)
	underWay := regexp.MustCompile(`正在|发送中`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if w := words.FindString(line); w != "" && !underWay.MatchString(line) && !strings.HasPrefix(strings.TrimSpace(line), "//") {
				t.Errorf("%s:%d: %s", f, i+1, w)
			}
		}
	}
}
