package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type qualitySource struct{ testmusic.Source }

func (s *qualitySource) Info() music.Info {
	return music.Info{ID: "other", Name: "别的音源", Qualities: []music.Quality{{ID: "lo", Label: "低"}, {ID: "mid", Label: "中"}, {ID: "hi", Label: "高"}}}
}

// neteaseStandIn is NetEase's source whatever the main one is.
type neteaseStandIn struct{ testmusic.Source }

func (s *neteaseStandIn) Info() music.Info {
	return music.Info{ID: music.NetEase, Name: "网易云音乐"}
}

func (s *neteaseStandIn) Ext() *music.Ext { return new(testmusic.Ext()) }

func (s *neteaseStandIn) Can(what string) bool { return what == "stream" }

func (s *qualitySource) Can(what string) bool { return what == "stream" }

// Each source streams at its own level, named as its plugin names them:
// NetEase's level is never sent to another source.
func TestQualityPerSource(t *testing.T) {
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}}, &qualitySource{Source: testmusic.Source{ID: "other"}})
	a := newTestApp()
	a.settings.Quality = "exhigh"
	if a.qualityFor(accountSource()) != "exhigh" || a.qualityFor("other") != "mid" || a.qualityFor(music.Local) != "exhigh" {
		t.Fatalf("defaults: %q %q", a.qualityFor(accountSource()), a.qualityFor("other"))
	}
	a.settings.SourceQuality = map[string]string{"other": "hi"}
	if a.qualityFor("other") != "hi" || a.qualityFor(accountSource()) != "exhigh" {
		t.Fatal("one source's level changed the other's")
	}
	if a.qualityFor("gone") != "" {
		t.Fatal("a source not installed has a level")
	}
}

// The 音质 menu of what plays has its own source's levels, and picks for that
// source: it had NetEase's for every song, and set NetEase's level, which
// changed nothing of what played (cloudy-netease#14).
func TestQualityMenuOfTheSongsSource(t *testing.T) {
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}}, &qualitySource{Source: testmusic.Source{ID: "other"}})
	a := newTestApp()
	a.settings.Quality = "exhigh"
	act := a.qualityAction(&music.Track{Source: "other", ID: "1"})
	var labels []string
	for _, l := range act.sub[0] {
		labels = append(labels, l.label)
		if l.needs != nil || l.locked != "" {
			t.Errorf("%s asks for a membership: %v %q", l.label, l.needs, l.locked)
		}
	}
	if !slices.Equal(labels, []string{"低", "中", "高"}) || act.note != "中" || !act.sub[0][1].checked {
		t.Fatalf("the menu has %v, %q chosen", labels, act.note)
	}
	act.sub[0][2].do()
	if a.qualityFor("other") != "hi" || a.settings.Quality != "exhigh" {
		t.Errorf("picked 高: other's level is %q, NetEase's %q", a.qualityFor("other"), a.settings.Quality)
	}
	if n := len(a.qualityAction(&music.Track{Source: music.NetEase, ID: "1"}).sub[0]); n != len(qualityLevels) {
		t.Errorf("NetEase's song has %d levels", n)
	}
	if n := len(a.qualityAction(&music.Track{Source: "gone", ID: "1"}).sub[0]); n != 0 {
		t.Errorf("a song of a source not installed has %d levels", n)
	}
}

// Picking a level loads what plays again only if it is of that source.
func TestQualityReloadsItsOwnSource(t *testing.T) {
	asked := make(chan string, 8)
	other := &qualitySource{Source: testmusic.Source{ID: "other", Streams: func(id, quality string) (*music.Stream, error) {
		asked <- quality
		return nil, music.ErrUnavailable
	}}}
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}}, other)
	a := newTestApp()
	a.settings.Quality = "exhigh"
	a.pl.Media, a.pl.Quality = sources, a.qualityFor
	a.pl.PlayQueue([]music.Track{{Source: "other", ID: "1", Name: "歌", Duration: 1000}}, 0)
	next := func(want string) {
		t.Helper()
		select {
		case q := <-asked:
			if q != want {
				t.Errorf("streamed at %q, want %q", q, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("never streamed at %q", want)
		}
	}
	next("mid")
	a.setQuality(music.NetEase, "standard")
	a.setQuality("other", "hi")
	next("hi")
	if len(asked) != 0 {
		t.Errorf("loaded again for NetEase's level, at %q", <-asked)
	}
}

// 下载音质 names NetEase's levels, which another source was sent as they are.
func TestDownloadLevelOfTheSongsSource(t *testing.T) {
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource()}}, &qualitySource{Source: testmusic.Source{ID: "other"}})
	a := newTestApp()
	a.settings.Quality, a.settings.DownloadQuality = "exhigh", "jymaster"
	if got := a.downloadLevel(music.NetEase); got != "jymaster" {
		t.Errorf("NetEase's songs download at %q", got)
	}
	if got := a.downloadLevel("other"); got != "mid" {
		t.Errorf("another source's songs download at %q", got)
	}
}

// 播放音质 opens on the main source's levels, with no word of 黑胶 for a
// plugin's, and has NetEase's beside them then: it opened on NetEase's, by the
// plugin's name, and had the plugin's a second time.
func TestPlaybackQualityOfTheMainSource(t *testing.T) {
	freshMain(t)
	withSources(t, &neteaseStandIn{}, &qualitySource{Source: testmusic.Source{ID: "other"}})
	a := newTestApp()
	a.settings = defaultSettings()
	a.openSettingsAt(settingsPlayback)
	names := func() (names []string) {
		for _, q := range a.qualitySources() {
			names = append(names, q.name)
		}
		return names
	}
	vip := func() bool {
		tt := ui.NewTester(func() {
			a.liveHere()
			a.settingsBody()
		}, 760, 1600)
		settle(tt)
		if _, ok := tt.Find("播放音质"); !ok {
			t.Error("no 播放音质")
		}
		_, ok := tt.Find("黑胶 VIP")
		return ok
	}
	if got := names(); !slices.Equal(got, []string{"网易云音乐", "别的音源"}) || !vip() {
		t.Errorf("NetEase main: %v", got)
	}
	lossless := levelsOf(music.NetEase)[3]
	if a.levelLocked(music.NetEase, lossless) == "" {
		t.Error("signed out of NetEase, 无损 is open")
	}
	id := "other"
	mainSource.Store(&id)
	if got := names(); !slices.Equal(got, []string{"别的音源", "网易云音乐"}) || vip() {
		t.Errorf("a plugin main: %v", got)
	}
	a.qualitySources()[0].pick(0)
	if q := a.settings.SourceQuality["other"]; q == "" || a.settings.Quality != defaultSettings().Quality {
		t.Errorf("picked %q for the plugin, %q for NetEase", q, a.settings.Quality)
	}
	if why := a.levelLocked(music.NetEase, lossless); why != "" {
		t.Errorf("another account is asked for a membership: %s", why)
	}
}
