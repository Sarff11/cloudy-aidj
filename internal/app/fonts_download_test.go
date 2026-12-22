package app

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/nya-owo/cloudy/internal/speech"
)

// A font that no system has downloads as it is chosen, once however often
// it is, and text stays in the default font until it is in; a download that
// failed says so and starts again when the font is chosen again.
func TestChosenFontDownloads(t *testing.T) {
	fetch, main := fetchFontFile, onMain
	defer func() { fetchFontFile, onMain = fetch, main }()
	var mu sync.Mutex
	var fetched []string
	ran := make(chan func(), 1000)
	onMain = func(fn func()) { ran <- fn }
	fetchFontFile = func(_ context.Context, _ string, f speech.GzipFile, got func(int64)) error {
		mu.Lock()
		fetched = append(fetched, f.Name)
		mu.Unlock()
		got(f.GzSize / 2)
		return errors.New("no network")
	}
	a := newTestApp()
	f := fontOf("wenkai")
	a.settings.Font = f.id
	a.fontsAway = map[string]bool{f.id: true}
	if got := a.fontNote(f); got != "需下载 25 MB" {
		t.Fatalf("before: %q", got)
	}
	a.downloadFont(t.TempDir(), f)
	a.downloadFont(t.TempDir(), f)
	if got := a.fontFamily(); got != defaultFontFamily() {
		t.Fatalf("family %q while downloading", got)
	}
	(<-ran)()
	if got := a.fontNote(f); got != "下载中 24%" {
		t.Fatalf("half of the first file in: %q", got)
	}
	(<-ran)()
	if got := a.fontNote(f); got != "下载失败" {
		t.Fatalf("failed: %q", got)
	}
	a.downloadFont(t.TempDir(), f)
	(<-ran)()
	(<-ran)()
	mu.Lock()
	defer mu.Unlock()
	if len(fetched) != 2 {
		t.Fatalf("fetched %v, want the first file twice", fetched)
	}
}
