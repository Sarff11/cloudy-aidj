package wordlyrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

func TestPick(t *testing.T) {
	s := Song{Name: "晴天 (Live)", Artists: []string{"周杰伦"}, Length: 269 * time.Second}
	cs := []kugouCandidate{
		{ID: "1", AccessKey: "k", Song: "晴天", Singer: "别人", Duration: 269000},
		{ID: "2", AccessKey: "k", Song: "晴天", Singer: "周杰伦", Duration: 280000},
		{ID: "3", AccessKey: "k", Song: "晴 天", Singer: "周杰伦、杨瑞代", Duration: 270500},
	}
	if c := pick(cs, s); c == nil || c.ID != "3" {
		t.Fatalf("picked %+v, want 3", c)
	}
	if pick(cs[:2], s) != nil {
		t.Fatal("picked one of another artist or length")
	}
}

// TestKugouFeaturedArtist checks that a featured artist can match a Kugou candidate.
func TestKugouFeaturedArtist(t *testing.T) {
	const title = "クリームソーダとシャンデリア"
	for _, tt := range []struct {
		name   string
		suffix string
		singer string
		match  bool
	}{
		{"feat", " (feat. ねんね)", "ねんね", true},
		{"ft", "（FT. A、B / C & ねんね, D，E; F）", "ねんね", true},
		{"featuring", " featuring A; ねんね", "ねんね", true},
		{"unrelated", " (feat. ねんね)", "別人", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Song{Name: title + tt.suffix, Artists: []string{"mei"}, Length: 222 * time.Second}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch r.URL.Path {
				case "/search":
					if got, want := q.Get("keyword"), "mei - "+s.Name; got != want {
						t.Errorf("keyword = %q, want %q", got, want)
					}
					json.NewEncoder(w).Encode(map[string][]kugouCandidate{
						"candidates": {{ID: "1", AccessKey: "k", Song: s.Name, Singer: tt.singer, Duration: 222040}},
					})
				case "/download":
					if !tt.match || q.Get("id") != "1" || q.Get("accesskey") != "k" {
						t.Errorf("unexpected download: %v", q)
					}
					// One KRC line with three words of different lengths.
					w.Write([]byte(`{"content":"a3JjMTjb6kFqAkSX4AYEonvjvlhydbBG7kmo848w9R/45GiY2hC478Son19KLrFUtWpuC1ZJrA=="}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base := kugouBase
			kugouBase = server.URL
			defer func() { kugouBase = base }()

			lines, err := kugou(context.Background(), s)
			if !tt.match {
				if err != errNone || len(lines) != 0 {
					t.Fatalf("kugou = %v, %v, want no match", lines, err)
				}
				return
			}
			if err != nil || len(lines) != 1 || lines[0].Text != "クリー" || !lyrics.Uneven(lines) {
				t.Fatalf("kugou = %v, %v, want word-timed lyrics", lines, err)
			}
		})
	}
}

func TestTrimKugou(t *testing.T) {
	s := Song{Name: "晴天"}
	lines := trimKugou(lyricsOf("周杰伦 - 晴天", "故事的小黄花"), s)
	if len(lines) != 1 || lines[0].Text != "故事的小黄花" {
		t.Fatalf("lines = %+v", lines)
	}
}

func lyricsOf(texts ...string) []lyrics.Line {
	var out []lyrics.Line
	for _, t := range texts {
		out = append(out, lyrics.Line{Text: t})
	}
	return out
}

// Where the first address hangs, a mirror's answer comes soon, and is asked
// first for the next song; where they all do, Kugou is still asked in time.
func TestAMLLBlocked(t *testing.T) {
	hang := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer hang.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`<tt><p begin="1" end="2"><span begin="1" end="2">字</span></p></tt>`))
	}))
	defer mirror.Close()
	var asked atomic.Bool
	kugou := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Store(true)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer kugou.Close()
	bases, base, wait := amllBases, kugouBase, amllWait
	defer func() { amllBases, kugouBase, amllWait = bases, base, wait; amllFirst.Store(0) }()
	amllWait, kugouBase = 200*time.Millisecond, kugou.URL

	amllBases = []string{hang.URL + "/", mirror.URL + "/", hang.URL + "/"}
	song := Song{ID: 7, Name: "歌", Length: time.Minute}
	for i, most := range []time.Duration{time.Second, 150 * time.Millisecond} {
		start := time.Now()
		lines, from := Find(context.Background(), song)
		if took := time.Since(start); len(lines) != 1 || from != "AMLL" || took > most {
			t.Errorf("song %d: %d lines from %q in %v", i+1, len(lines), from, took)
		}
	}

	amllBases = []string{hang.URL + "/", hang.URL + "/", hang.URL + "/"}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // 10 s for 2.5 s each, to scale
	defer cancel()
	if Find(ctx, song); !asked.Load() {
		t.Error("Kugou was not asked")
	}
}
