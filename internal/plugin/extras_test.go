package plugin

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

const extrasScript = `const seen = [];
const note = (name, a) => { seen.push(name + " " + JSON.stringify(a)); };

export const cloudy = {
  extras: {
    similarSongs(a) {
      note("similarSongs", a);
      return [
        {
          id: "sim-1",
          name: "Similar Track",
          source: "forged",
          url: "https://music.163.com/song?id=1",
          album: { id: "a1", name: "Alb", imageUrl: "//p1.music.126.net/a1.jpg" },
          artists: [{ id: "ar1", name: "Art", imageUrl: "file:///etc/passwd" }],
          duration: 180000,
        },
      ];
    },
    cloudMatch(a) {
      note("cloudMatch", a);
      if (a.fileId === "need-login") throw { code: "signIn", message: "login required" };
      if (a.targetId === "fail") return { ok: false };
      return { ok: true };
    },
    resolveLink(a) {
      note("resolveLink", a);
      switch (a.text) {
        case "none":
          return null;
        case "bad-kind":
          return { kind: "evil", id: "1", url: "https://music.163.com/song?id=1" };
        case "empty-id":
          return { kind: "track", id: "   ", url: "https://music.163.com/song?id=1" };
        case "bad-url":
          return { kind: "track", id: "42", url: "javascript:alert(1)" };
        case "file-url":
          return { kind: "album", id: "43", url: "file:///C:/Windows/win.ini" };
        case "empty-host":
          return { kind: "playlist", id: "44", url: "https:///nohost" };
        case "proto-rel":
          return { kind: "artist", id: "45", url: "//music.163.com/artist?id=45" };
        case "show":
          return { kind: "show", id: "46", url: "https://music.163.com/djradio?id=46" };
        case "episode":
          return { kind: "episode", id: "47", url: "https://music.163.com/program?id=47" };
        case "user":
          return { kind: "user", id: "48", url: "https://music.163.com/user/home?id=48" };
        default:
          return { kind: "track", id: "99", url: "https://music.163.com/song?id=99" };
      }
    },
    sortedComments(a) {
      note("sortedComments", a);
      return {
        comments: [
          {
            id: "c1",
            author: "Alice",
            avatarUrl: "javascript:evil()",
            text: "nice song",
            time: 1700000000000,
            likes: 12,
          },
          {
            id: "c2",
            author: "Bob",
            avatarUrl: "https://p1.music.126.net/bob.jpg",
            text: "great",
            time: 1700000001000,
            likes: 3,
          },
        ],
        total: 120,
        more: true,
        cursor: "next-cur",
      };
    },
    listeningCount(a) {
      note("listeningCount", a);
      if (a.id === "none") return null;
      if (a.id === "zero") return { count: 0, text: "" };
      return { count: 1280, text: "1280 人正在听" };
    },
    newSongs(a) {
      note("newSongs", a);
      return [
        {
          id: "ns-1",
          name: "New Song",
          url: "http://music.163.com/song?id=2",
          album: { id: "na1", name: "New Alb", imageUrl: "https://p2.music.126.net/na1.jpg" },
          duration: 210000,
        },
      ];
    },
    newAlbums(a) {
      note("newAlbums", a);
      return {
        albums: [
          {
            id: "alb-1",
            name: "Fresh Album",
            imageUrl: "//p2.music.126.net/alb1.jpg",
            url: "file:///etc/hosts",
            artists: [{ id: "ar2", name: "Singer" }],
          },
        ],
        total: 50,
        more: true,
      };
    },
    playlistTags(a) {
      note("playlistTags", a);
      return {
        categories: [
          { name: "语种", tags: ["华语", "欧美"] },
          { name: "风格", tags: ["流行", "摇滚"] },
        ],
        highQualityTags: ["全部", "华语", "电子"],
      };
    },
    highQualityByTag(a) {
      note("highQualityByTag", a);
      return {
        playlists: [
          {
            id: "pl-1",
            name: "HQ List",
            imageUrl: "https://p2.music.126.net/pl1.jpg",
            url: "ftp://bad.example/pl1",
            trackCount: 30,
          },
        ],
        more: true,
        lastTime: 1712345678901,
      };
    },
    mvUrl(a) {
      note("mvUrl", a);
      switch (a.id) {
        case "none":
          return null;
        case "bad-mv-js":
          return { mvId: "1", title: "Bad", artist: "X", coverUrl: "https://p1.music.126.net/c.jpg", url: "javascript:alert(1)", quality: 1080, duration: 1000 };
        case "bad-mv-file":
          return { mvId: "2", title: "Bad", artist: "X", coverUrl: "https://p1.music.126.net/c.jpg", url: "file:///C:/calc.exe", quality: 1080, duration: 1000 };
        case "bad-mv-ftp":
          return { mvId: "3", title: "Bad", artist: "X", coverUrl: "https://p1.music.126.net/c.jpg", url: "ftp://example.com/a.mp4", quality: 1080, duration: 1000 };
        case "bad-mv-nohost":
          return { mvId: "4", title: "Bad", artist: "X", coverUrl: "https://p1.music.126.net/c.jpg", url: "https:///a.mp4", quality: 1080, duration: 1000 };
        case "bad-mv-slashes":
          return { mvId: "5", title: "Bad", artist: "X", coverUrl: "https://p1.music.126.net/c.jpg", url: "//", quality: 1080, duration: 1000 };
        case "bad-cover":
          return { mvId: "6", title: "Good MV", artist: "Singer", coverUrl: "file:///C:/x.jpg", url: "//vod.music.126.net/mv6.mp4", quality: 720, duration: 245000 };
        default:
          return {
            mvId: "54321",
            title: "Official MV",
            artist: "Singer A",
            coverUrl: "https://p1.music.126.net/mv.jpg",
            url: "https://vod.music.126.net/mv.mp4",
            quality: 1080,
            duration: 240000,
          };
      }
    },
  },
};

export function suggest() { return seen; }
`

func extrasPlugin(t *testing.T) *Plugin {
	t.Helper()
	return loadTest(t, `{"id":"extras-test","cloudy":{"api":1,"extensions":{"extras":1}}}`, extrasScript)
}

func TestExtrasRegistration(t *testing.T) {
	p := extrasPlugin(t)
	if p.Ext().Extras == nil {
		t.Fatalf("expected Ext().Extras non-nil, got extensions=%v", p.Info().Extensions)
	}
	if p.Info().Extensions[music.ExtExtras] != 1 {
		t.Fatalf("expected Info().Extensions[%q] == 1, got %v", music.ExtExtras, p.Info().Extensions)
	}

	none := loadTest(t, `{"id":"no-extras","cloudy":{"api":1,"extensions":{"discover":1}}}`, `export const cloudy = {};`)
	if none.Ext().Extras != nil || none.Info().Extensions[music.ExtExtras] != 0 {
		t.Fatalf("expected nil Extras when undeclared, got ext=%v groups=%v", none.Ext().Extras, none.Info().Extensions)
	}

	v2 := loadTest(t, `{"id":"extras-v2","cloudy":{"api":1,"extensions":{"extras":2}}}`, `export const cloudy = {};`)
	if v2.Ext().Extras != nil || v2.Info().Extensions[music.ExtExtras] != 0 {
		t.Fatalf("expected nil Extras for unsupported version 2, got ext=%v groups=%v", v2.Ext().Extras, v2.Info().Extensions)
	}
}

func TestExtrasAllMethods(t *testing.T) {
	p := extrasPlugin(t)
	ex := p.Ext().Extras
	ctx := t.Context()

	// 1. SimilarSongs (with and without limit)
	sim, err := ex.SimilarSongs(ctx, "100", 15)
	if err != nil || len(sim) != 1 {
		t.Fatalf("SimilarSongs: %+v, %v", sim, err)
	}
	if sim[0].Source != "extras-test" || sim[0].LocalPath != "" {
		t.Fatalf("SimilarSongs track not stamped: %+v", sim[0])
	}
	if sim[0].Album.ImageURL != "https://p1.music.126.net/a1.jpg" || sim[0].Artists[0].ImageURL != "" {
		t.Fatalf("SimilarSongs URL sanitization failed: %+v", sim[0])
	}
	if _, err := ex.SimilarSongs(ctx, "101", 0); err != nil {
		t.Fatalf("SimilarSongs default limit: %v", err)
	}

	// 2. CloudMatch (match, unmatch, ok=false, signIn error)
	if err := ex.CloudMatch(ctx, "file-1", "target-2"); err != nil {
		t.Fatalf("CloudMatch ok: %v", err)
	}
	if err := ex.CloudMatch(ctx, "file-1", "0"); err != nil {
		t.Fatalf("CloudMatch unmatch: %v", err)
	}
	if err := ex.CloudMatch(ctx, "file-1", "fail"); err == nil {
		t.Fatal("CloudMatch ok=false expected error")
	}
	if err := ex.CloudMatch(ctx, "need-login", "target-2"); !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("CloudMatch signIn: got %v, want ErrSignIn", err)
	}

	// 3. ResolveLink (valid kinds, null, invalid kind/id, URL sanitization)
	rl, err := ex.ResolveLink(ctx, "https://music.163.com/song?id=99")
	if err != nil || rl == nil || rl.Kind != music.LinkTrack || rl.ID != "99" || rl.URL != "https://music.163.com/song?id=99" {
		t.Fatalf("ResolveLink track: %+v, %v", rl, err)
	}
	for _, tc := range []struct {
		in   string
		kind string
		id   string
		url  string
	}{
		{"bad-url", music.LinkTrack, "42", ""},
		{"file-url", music.LinkAlbum, "43", ""},
		{"empty-host", music.LinkPlaylist, "44", ""},
		{"proto-rel", music.LinkArtist, "45", "https://music.163.com/artist?id=45"},
		{"show", music.LinkShow, "46", "https://music.163.com/djradio?id=46"},
		{"episode", music.LinkEpisode, "47", "https://music.163.com/program?id=47"},
		{"user", music.LinkUser, "48", "https://music.163.com/user/home?id=48"},
	} {
		got, err := ex.ResolveLink(ctx, tc.in)
		if err != nil || got == nil || got.Kind != tc.kind || got.ID != tc.id || got.URL != tc.url {
			t.Errorf("ResolveLink(%q) = %+v, %v; want {%s %s %q}", tc.in, got, err, tc.kind, tc.id, tc.url)
		}
	}
	for _, nullIn := range []string{"none", "bad-kind", "empty-id"} {
		got, err := ex.ResolveLink(ctx, nullIn)
		if err != nil || got != nil {
			t.Errorf("ResolveLink(%q) = %+v, %v; want nil, nil", nullIn, got, err)
		}
	}

	// 4. SortedComments (with and without cursor)
	cp, err := ex.SortedComments(ctx, "R_SO_4_99", music.CommentSortHot, 1, 20, "")
	if err != nil || cp == nil || len(cp.Comments) != 2 || cp.Total != 120 || !cp.More || cp.Cursor != "next-cur" {
		t.Fatalf("SortedComments page 1: %+v, %v", cp, err)
	}
	if cp.Comments[0].AvatarURL != "" || cp.Comments[1].AvatarURL != "https://p1.music.126.net/bob.jpg" {
		t.Fatalf("SortedComments avatar sanitization: %+v", cp.Comments)
	}
	if _, err := ex.SortedComments(ctx, "R_SO_4_99", music.CommentSortLatest, 2, 20, "next-cur"); err != nil {
		t.Fatalf("SortedComments page 2: %v", err)
	}

	// 5. ListeningCount (normal, zero, null)
	lc, err := ex.ListeningCount(ctx, "99")
	if err != nil || lc == nil || lc.Count != 1280 || lc.Text != "1280 人正在听" {
		t.Fatalf("ListeningCount: %+v, %v", lc, err)
	}
	lcZero, err := ex.ListeningCount(ctx, "zero")
	if err != nil || lcZero == nil || lcZero.Count != 0 || lcZero.Text != "" {
		t.Fatalf("ListeningCount zero: %+v, %v", lcZero, err)
	}
	lcNull, err := ex.ListeningCount(ctx, "none")
	if err != nil || lcNull != nil {
		t.Fatalf("ListeningCount null: %+v, %v", lcNull, err)
	}

	// 6. NewSongs
	ns, err := ex.NewSongs(ctx, 7, 30)
	if err != nil || len(ns) != 1 || ns[0].ID != "ns-1" || ns[0].Source != "extras-test" {
		t.Fatalf("NewSongs: %+v, %v", ns, err)
	}
	if _, err := ex.NewSongs(ctx, 0, 0); err != nil {
		t.Fatalf("NewSongs area=0: %v", err)
	}

	// 7. NewAlbums
	na, err := ex.NewAlbums(ctx, "ZH", 20, 40)
	if err != nil || na == nil || len(na.Albums) != 1 || na.Total != 50 || !na.More {
		t.Fatalf("NewAlbums: %+v, %v", na, err)
	}
	if na.Albums[0].ImageURL != "https://p2.music.126.net/alb1.jpg" || na.Albums[0].URL != "" {
		t.Fatalf("NewAlbums URL sanitization: %+v", na.Albums[0])
	}
	if _, err := ex.NewAlbums(ctx, "", 0, -5); err != nil {
		t.Fatalf("NewAlbums defaults: %v", err)
	}

	// 8. PlaylistTags
	pt, err := ex.PlaylistTags(ctx)
	if err != nil || pt == nil || len(pt.Categories) != 2 || pt.Categories[0].Name != "语种" ||
		!slices.Equal(pt.Categories[0].Tags, []string{"华语", "欧美"}) ||
		!slices.Equal(pt.HighQualityTags, []string{"全部", "华语", "电子"}) {
		t.Fatalf("PlaylistTags: %+v, %v", pt, err)
	}

	// 9. HighQualityByTag
	hq, err := ex.HighQualityByTag(ctx, "华语", 24, 1712345678900)
	if err != nil || hq == nil || len(hq.Playlists) != 1 || !hq.More || hq.LastTime != 1712345678901 {
		t.Fatalf("HighQualityByTag: %+v, %v", hq, err)
	}
	if hq.Playlists[0].ImageURL != "https://p2.music.126.net/pl1.jpg" || hq.Playlists[0].URL != "" {
		t.Fatalf("HighQualityByTag URL sanitization: %+v", hq.Playlists[0])
	}
	if _, err := ex.HighQualityByTag(ctx, "", 0, 0); err != nil {
		t.Fatalf("HighQualityByTag defaults: %v", err)
	}

	// 10. MVURL (valid, null, bad cover only, bad playback URLs rejected)
	mv, err := ex.MVURL(ctx, "99")
	if err != nil || mv == nil || mv.MVID != "54321" || mv.Title != "Official MV" || mv.Artist != "Singer A" ||
		mv.CoverURL != "https://p1.music.126.net/mv.jpg" || mv.URL != "https://vod.music.126.net/mv.mp4" ||
		mv.Quality != 1080 || mv.Duration != 240000 {
		t.Fatalf("MVURL valid: %+v, %v", mv, err)
	}
	mvBadCover, err := ex.MVURL(ctx, "bad-cover")
	if err != nil || mvBadCover == nil || mvBadCover.CoverURL != "" || mvBadCover.URL != "https://vod.music.126.net/mv6.mp4" {
		t.Fatalf("MVURL bad cover: %+v, %v", mvBadCover, err)
	}
	for _, badID := range []string{"none", "bad-mv-js", "bad-mv-file", "bad-mv-ftp", "bad-mv-nohost", "bad-mv-slashes"} {
		got, err := ex.MVURL(ctx, badID)
		if err != nil || got != nil {
			t.Errorf("MVURL(%q) = %+v, %v; want nil, nil", badID, got, err)
		}
	}

	// Verify exact JSON parameter shapes sent to JS (especially optional fields).
	seen, err := p.Suggest(ctx, "")
	if err != nil {
		t.Fatalf("Suggest: %v", err)
	}
	wantSub := []string{
		`similarSongs {"id":"100","limit":15}`,
		`similarSongs {"id":"101"}`,
		`cloudMatch {"fileId":"file-1","targetId":"target-2"}`,
		`cloudMatch {"fileId":"file-1","targetId":"0"}`,
		`sortedComments {"pageNo":1,"pageSize":20,"sort":"hot","thread":"R_SO_4_99"}`,
		`sortedComments {"cursor":"next-cur","pageNo":2,"pageSize":20,"sort":"latest","thread":"R_SO_4_99"}`,
		`newSongs {"area":7,"limit":30}`,
		`newSongs {"area":0}`,
		`newAlbums {"area":"ZH","limit":20,"offset":40}`,
		`newAlbums {"offset":0}`,
		`playlistTags {}`,
		`highQualityByTag {"before":1712345678900,"limit":24,"tag":"华语"}`,
		`highQualityByTag {}`,
	}
	for _, w := range wantSub {
		if !slices.Contains(seen, w) {
			t.Errorf("missing JS call %s in %v", w, seen)
		}
	}
}

func TestExtrasSharePolicy(t *testing.T) {
	readOnly := []string{
		"cloudy.extras.similarSongs",
		"cloudy.extras.resolveLink",
		"cloudy.extras.sortedComments",
		"cloudy.extras.listeningCount",
		"cloudy.extras.newSongs",
		"cloudy.extras.newAlbums",
		"cloudy.extras.playlistTags",
		"cloudy.extras.highQualityByTag",
		"cloudy.extras.mvUrl",
	}
	for _, m := range readOnly {
		if !share(m) {
			t.Errorf("share(%q) = false, want true (read-only)", m)
		}
	}
	if share("cloudy.extras.cloudMatch") {
		t.Error(`share("cloudy.extras.cloudMatch") = true, want false (write must not be shared)`)
	}
}

// Verify runtime coalescing: concurrent identical read calls share a single
// flight, while concurrent identical cloudMatch writes both hit the plugin.
func TestExtrasCoalescingVsWrite(t *testing.T) {
	var readHits, writeHits atomic.Int32
	readStarted := make(chan struct{}, 2)
	readRelease := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/read":
			readHits.Add(1)
			readStarted <- struct{}{}
			<-readRelease
			fmt.Fprint(w, `{"count":7,"text":"7 人正在听"}`)
		case "/write":
			writeHits.Add(1)
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	t.Cleanup(srv.Close)

	script := fmt.Sprintf(`
export const cloudy = {
  extras: {
    async listeningCount() {
      const res = await fetch(%q + "/read");
      return await res.json();
    },
    async cloudMatch() {
      const res = await fetch(%q + "/write");
      return await res.json();
    },
  },
};`, srv.URL, srv.URL)

	p := loadTest(t, `{"id":"share-test","permissions":{"network":["127.0.0.1"]},"cloudy":{"api":1,"extensions":{"extras":1}}}`, script)
	ex := p.Ext().Extras
	ctx := t.Context()

	// Two concurrent identical listeningCount calls must coalesce to 1 HTTP hit.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := ex.ListeningCount(ctx, "same")
			if err != nil || got == nil || got.Count != 7 {
				errs <- fmt.Errorf("got %+v, %v", got, err)
			}
		}()
	}
	take(t, readStarted)
	waitForCalls(t, p, 2)
	close(readRelease)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := readHits.Load(); got != 1 {
		t.Fatalf("readHits = %d, want 1 (shared flight)", got)
	}

	// Two concurrent identical cloudMatch calls must both reach the server.
	var wwg sync.WaitGroup
	werrs := make(chan error, 2)
	for range 2 {
		wwg.Add(1)
		go func() {
			defer wwg.Done()
			if err := ex.CloudMatch(ctx, "f1", "t1"); err != nil {
				werrs <- err
			}
		}()
	}
	wwg.Wait()
	close(werrs)
	for err := range werrs {
		t.Fatal(err)
	}
	if got := writeHits.Load(); got != 2 {
		t.Fatalf("writeHits = %d, want 2 (writes must not be shared)", got)
	}
}

// Optional end-to-end smoke check that a built cloudy-netease-aidj plugin
// bundle loads cleanly in moejs, exposes Extras + Companion + SVIP qualities,
// parses NetEase links locally, and requires sign-in for CloudMatch.
func TestExtrasLoadBuiltBundle(t *testing.T) {
	dir := os.Getenv("CLOUDY_NETEASE_PLUGIN_DIR")
	if dir == "" {
		t.Skip("CLOUDY_NETEASE_PLUGIN_DIR not set")
	}
	p, err := Load(dir, t.TempDir(), Host{Sources: &music.Sources{}})
	if err != nil {
		t.Fatalf("Load(%q): %v", dir, err)
	}
	defer p.Close()

	info := p.Info()
	ext := p.Ext()
	if ext == nil || ext.Extras == nil || ext.Companion == nil {
		t.Fatalf("missing expected extensions: ext=%+v groups=%+v", ext, info.Extensions)
	}
	if info.Extensions[music.ExtExtras] != 1 || info.Extensions[music.ExtCompanion] != 1 {
		t.Fatalf("unexpected extension versions: %+v", info.Extensions)
	}

	qualities := map[string]music.Quality{}
	for _, q := range info.Qualities {
		qualities[q.ID] = q
	}
	for _, id := range []string{"jyeffect", "sky"} {
		q, ok := qualities[id]
		if !ok {
			t.Fatalf("missing SVIP quality %q in %+v", id, info.Qualities)
		}
		if q.Needs == nil || q.Needs.Label != "SVIP" || !slices.Contains(q.Needs.Plans, "svip") {
			t.Fatalf("quality %q missing SVIP needs: %+v", id, q.Needs)
		}
	}

	rl, err := ext.Extras.ResolveLink(t.Context(), "https://music.163.com/#/song?id=123456")
	if err != nil || rl == nil || rl.Kind != music.LinkTrack || rl.ID != "123456" || rl.URL == "" {
		t.Fatalf("ResolveLink = %+v, %v; want track 123456 with valid URL", rl, err)
	}

	if err := ext.Extras.CloudMatch(t.Context(), "1001", "123456"); !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("signed-out CloudMatch err = %v, want ErrSignIn", err)
	}
}
