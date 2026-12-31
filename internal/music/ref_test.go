package music

import (
	"encoding/json"
	"testing"
)

// A Ref is one string and back, whatever its ID holds, and keys a JSON
// object by that string.
func TestRefKey(t *testing.T) {
	for _, r := range []Ref{
		{"netease", "186016"},
		{"local", `D:\Music\a:b.flac`},
		{"x", "100%/real?#"},
		{"bili", "BV1xx411c7mD"},
		{"big", "9007199254740993"}, // past what a JS number holds
	} {
		got, err := ParseKey(r.Key())
		if err != nil || got != r {
			t.Errorf("%+v -> %q -> %+v, %v", r, r.Key(), got, err)
		}
	}
	if k := (Ref{"netease", "186016"}).Key(); k != "netease:186016" {
		t.Errorf("key = %q", k)
	}
	if (Ref{}).Key() != "" || !(Ref{}).IsZero() {
		t.Error("the zero Ref should be nothing")
	}
	for _, bad := range []string{"", "186016", "Netease:1", "netease:", ":1"} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}

	m := map[Ref]int{{"netease", "1"}: 1, {"other", "1"}: 2}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back map[Ref]int
	if err := json.Unmarshal(b, &back); err != nil || len(back) != 2 || back[Ref{"other", "1"}] != 2 {
		t.Errorf("%s -> %v, %v", b, back, err)
	}
}

// Two episodes of the same audio are two tracks; a song is its Ref.
func TestTrackKey(t *testing.T) {
	a := Track{Source: "netease", ID: "5", EpisodeID: "7"}
	b := Track{Source: "netease", ID: "5", EpisodeID: "8"}
	if a.Key() == b.Key() || a.Ref() != b.Ref() || a.Key().Key() != "netease:5/7" {
		t.Errorf("keys %q %q", a.Key().Key(), b.Key().Key())
	}
	song := Track{Source: "netease", ID: "5"}
	if song.Key().Key() != "netease:5" || song.IsEpisode() || !song.EpisodeRef().IsZero() {
		t.Errorf("song key %q", song.Key().Key())
	}
}

// A source's tracks are its own, whatever they say, and come with no path.
func TestFromSource(t *testing.T) {
	ts := []Track{{ID: "1", Source: "other", LocalPath: `C:\x`, CoverOf: &Ref{"other", "2"}}}
	FromSource("netease", ts)
	if ts[0].Source != "netease" || ts[0].LocalPath != "" || ts[0].CoverOf.Source != "netease" {
		t.Errorf("track = %+v", ts[0])
	}
}

// A picture's size goes where its URL says, as written or escaped.
func TestSizedImage(t *testing.T) {
	for _, c := range []struct {
		in   string
		px   int
		want string
	}{
		{"https://p1.music.126.net/a.jpg?param={size}y{size}", 96, "https://p1.music.126.net/a.jpg?param=96y96"},
		{"https://p1.music.126.net/a.jpg?param=%7Bsize%7Dy%7bsize%7d", 40, "https://p1.music.126.net/a.jpg?param=40y40"},
		{"https://x/a.jpg?w={size}", 0, "https://x/a.jpg?w=600"},
		{"https://x/a.jpg", 96, "https://x/a.jpg"},
	} {
		if got := SizedImage(c.in, c.px); got != c.want {
			t.Errorf("SizedImage(%q, %d) = %q", c.in, c.px, got)
		}
	}
}

func TestFullImage(t *testing.T) {
	for in, want := range map[string]string{
		"":                                      "",
		"https://a.b/c.jpg":                     "https://a.b/c.jpg",
		"https://a.b/c.jpg?param={size}y{size}": "https://a.b/c.jpg",
		"https://a.b/c.jpg?v=1&param={size}y{size}&k=x#f": "https://a.b/c.jpg?v=1&k=x#f",
		"https://a.b/c.jpg?param=%7Bsize%7Dy%7bsize%7d":   "https://a.b/c.jpg",
		"https://a.b/{size}/c.jpg?v=1":                    "https://a.b/2000/c.jpg?v=1",
	} {
		if got := FullImage(in); got != want {
			t.Errorf("FullImage(%q) = %q, want %q", in, got, want)
		}
	}
}
