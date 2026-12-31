package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The badge under the progress names what plays as the file is, not only
// as NetEase's level says: its "lossless" 24-bit or 96 kHz is Hi-Res.
func TestQualityTier(t *testing.T) {
	for _, tc := range []struct {
		level      string
		rate, bits int
		want       string
	}{
		{"exhigh", 44100, 0, ""},
		{"lossless", 0, 0, ""}, // not decoded yet
		{"lossless", 44100, 16, "无损"},
		{"lossless", 48000, 16, "无损"},
		{"lossless", 44100, 24, "Hi-Res"},
		{"lossless", 96000, 24, "Hi-Res"},
		{"hires", 0, 0, "Hi-Res"},
		{"hires", 44100, 16, "Hi-Res"},
		{"jymaster", 44100, 16, "超清母带"},
		{"hires", 2822400, 1, "Hi-Res"}, // DSD
	} {
		got := qualityTier(&player.Stream{Level: tc.level}, tc.rate, tc.bits)
		if got != tc.want {
			t.Errorf("%s %d Hz %d bit: %q, want %q", tc.level, tc.rate, tc.bits, got, tc.want)
		}
	}
	if got := qualityTier(nil, 44100, 16); got != "" {
		t.Errorf("no stream: %q", got)
	}
}

// In the smallest window the analysis leaves the lyrics out and its type
// never runs into the next: the readings' names fit their columns, the
// meters' names their rows (#98).
func TestAnalysisFitsSmallestWindow(t *testing.T) {
	top := float32(110)
	s, tall := analysisScale(880, 580, top)
	if tall != anTightH {
		t.Errorf("smallest window: tall %v, want %v (no lyrics)", tall, float32(anTightH))
	}
	if s < 0.5 {
		t.Errorf("smallest window: scale %v", s)
	}
	if s2, tall2 := analysisScale(1180, 780, top); tall2 != anH || s2 < anTight {
		t.Errorf("default window: scale %v tall %v, want the lyrics", s2, tall2)
	}
	for _, sc := range []float32{0.4, 0.45, 0.52, 0.6, 0.7, 0.9} {
		small := func(size float32) float32 { return max(size*anFloor(sc), size*sc) }
		// Four CJK characters, about a size each, bold.
		if w, col := 4.1*small(11.5), (anReadX[1]-anReadX[0])*sc; w > col {
			t.Errorf("scale %v: a reading's name %v wide, its column %v", sc, w, col)
		}
		if h, row := 1.25*small(12.5), float32(anMeterGap)*sc; h > row {
			t.Errorf("scale %v: a meter's name %v tall, its row %v", sc, h, row)
		}
	}
}

// Back to a playlist searched, it is as left: its search, its sort and
// where it was scrolled; a page not to be gone back to keeps nothing
// (#100).
func TestBackKeepsPlaylistSearch(t *testing.T) {
	a := newTestApp()
	pl := route{page: pagePlaylist, ref: neteaseRef(1)}
	ar := route{page: pageArtist, ref: neteaseRef(42)}
	a.route = pl
	a.plView = plView{route: pl, query: "周杰伦", sort: 2}
	kept := a.pageScroll
	a.pushHistory(a.route)
	a.keepPage()
	a.route = ar
	a.plView = plView{route: ar}
	a.pageScroll = ui.NewScrollState()
	a.restorePage(pl)
	if a.plView.route != pl || a.plView.query != "周杰伦" || a.plView.sort != 2 {
		t.Fatalf("back: %+v, want the search kept", a.plView)
	}
	if a.pageScroll != kept {
		t.Error("back: the page is not scrolled where it was left")
	}
	// Gone from the history, its keep goes too.
	a.history = nil
	a.route = ar
	a.keepPage()
	if len(a.keeps) != 1 || a.keeps[0].route != ar {
		t.Errorf("keeps %+v, want only the page open", a.keeps)
	}
	a.plView = plView{}
	a.restorePage(pl)
	if a.plView.query != "" {
		t.Errorf("a page not to go back to kept its search %q", a.plView.query)
	}
}

// A song plays from the listener's file of it: one that says it is the
// song, or, asked, one of the same title, artist and length (#84).
func TestLocalFileFor(t *testing.T) {
	a := newTestApp()
	song := fixtureTrack(7, music.Track{Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}}, Duration: 269000})
	other := fixtureTrack(8, music.Track{Name: "稻香", Artists: []music.Artist{{Name: "周杰伦"}}, Duration: 223000})
	file := func(name, artist string, ms int64, path string) download.Item {
		return download.Item{Track: fixtureTrack(downloadFileID(path), music.Track{Name: name, Artists: []music.Artist{{Name: artist}}, Duration: ms}), Path: path}
	}
	a.lib.items = []download.Item{
		{Track: namedSong(8, "稻香"), Path: `D:\Music\稻香.flac`},
		file("晴天", "周杰伦", 270500, `D:\Music\晴天.flac`),
		file("晴天", "周杰伦", 300000, `D:\Music\晴天 (Live).flac`),
	}
	a.noteLocalFiles()
	if got := a.localFileFor(other); got != `D:\Music\稻香.flac` {
		t.Errorf("by ID: %q", got)
	}
	if got := a.localFileFor(song); got != "" {
		t.Errorf("by name, not asked: %q", got)
	}
	a.settings.PreferLocal = true
	a.noteLocalFiles()
	if got := a.localFileFor(song); got != `D:\Music\晴天.flac` {
		t.Errorf("by name: %q", got)
	}
	song.Name = "ＷＯＮＤＥＲ"
	a.lib.items = append(a.lib.items, file("wonder", "周杰伦", 269000, `D:\Music\wonder.mp3`))
	a.noteLocalFiles()
	if got := a.localFileFor(song); got != `D:\Music\wonder.mp3` {
		t.Errorf("full-width title: %q", got)
	}
	song.Duration = 200000
	if got := a.localFileFor(song); got != "" {
		t.Errorf("another length: %q", got)
	}
}

// A download moved to the music folders, or deleted while the song is there
// in another format, plays from the file that is there.
func TestLocalFileMoved(t *testing.T) {
	dir := t.TempDir()
	song := qsong(5, "moved")
	at := func(name string, there bool) download.Item {
		path := filepath.Join(dir, name)
		if there {
			if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return download.Item{Track: song, Path: path}
	}
	gone, flac, moved := at("a.mp3", false), at("a.flac", true), at("b.mp3", true)
	for _, c := range []struct {
		downloads, library []download.Item
		want               string
	}{
		{[]download.Item{gone, flac}, nil, flac.Path},
		{[]download.Item{gone}, []download.Item{moved}, moved.Path},
		{[]download.Item{flac}, []download.Item{moved}, flac.Path},
		{[]download.Item{gone}, nil, gone.Path},
	} {
		a := testDownloadApp(t)
		a.dl.items, a.lib.items = c.downloads, c.library
		a.noteDownloads()
		a.noteLocalFiles()
		if got := a.localFileFor(song); got != c.want {
			t.Errorf("plays %s, want %s", got, c.want)
		}
	}
}
