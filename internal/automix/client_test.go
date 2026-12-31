package automix

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This test binary, started as Cloudy starts itself, is a helper that takes
// a minute over stems and notes in the file helperLog each time it starts.
const helperLog = "CLOUDY_TEST_AUTOMIX_LOG"

func init() {
	path := os.Getenv(helperLog)
	if path == "" || len(os.Args) < 2 || os.Args[1] != HelperFlag {
		return
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintln(f, "started")
		f.Close()
	}
	r, w := bufio.NewReader(os.Stdin), bufio.NewWriter(os.Stdout)
	for {
		q, _, err := readMessage(r)
		if err != nil {
			os.Exit(0)
		}
		res := response{Grid: &Grid{}}
		if q.Op == "stems" {
			time.Sleep(time.Minute)
		}
		if writeMessage(w, res, nil) != nil {
			os.Exit(1)
		}
	}
}

func testAnalyzer(t *testing.T) (a *Analyzer, starts func() int) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv(helperLog, log)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a = NewAnalyzer(exe, "lib", t.TempDir())
	t.Cleanup(a.Close)
	return a, func() int {
		b, _ := os.ReadFile(log)
		return strings.Count(string(b), "started")
	}
}

// Closed as it parts a song into its stems, which takes half a minute, with
// another waiting, it lets go of both at once and starts no helper again: the
// window waits for Close.
func TestCloseDoesNotWait(t *testing.T) {
	a, starts := testAnalyzer(t)
	answers := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := a.Stems(context.Background(), make([]float32, 100), 44100, "x")
			answers <- err
		}()
	}
	for i := 0; starts() == 0; i++ {
		if i == 1000 {
			t.Fatal("the helper did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	from := time.Now()
	a.Close()
	if d := time.Since(from); d > 5*time.Second {
		t.Errorf("closing took %v", d)
	}
	for range 2 {
		select {
		case err := <-answers:
			if !errors.Is(err, errClosed) {
				t.Errorf("answered %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("still waiting")
		}
	}
	if _, err := a.Beats(context.Background(), nil); !errors.Is(err, errClosed) {
		t.Errorf("asked after: %v", err)
	}
	if n := starts(); n != 1 {
		t.Errorf("the helper started %d times", n)
	}
}

// A request whose time ran out as it waited its turn leaves the helper alone,
// for the next.
func TestLateRequestKeepsHelper(t *testing.T) {
	a, starts := testAnalyzer(t)
	if _, err := a.Beats(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	late, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Beats(late, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("late: %v", err)
	}
	if _, err := a.Beats(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n := starts(); n != 1 {
		t.Errorf("the helper started %d times", n)
	}
}
