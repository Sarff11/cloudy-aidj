package netease

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// verifyDouhuaTimbre accepts only the exact 豆花 voice pinned to F793-C2 and
// rejects M791-C2, renamed voices, ambiguous duplicates, and missing entries.
func TestVerifyDouhuaTimbre(t *testing.T) {
	okRaw := `{"code":200,"data":{"timbreOptionsInfos":[{"name":"默认男声","timbreKey":"M791-C2","defaultAudio":true},{"name":"豆花","timbreKey":"F793-C2","defaultAudio":false}]}}`
	key, err := verifyDouhuaTimbre([]byte(okRaw))
	if err != nil || key != DouhuaTimbreKey {
		t.Fatalf("valid timbre list = (%q, %v), want (%q, nil)", key, err, DouhuaTimbreKey)
	}

	cases := []struct {
		name string
		raw  string
	}{
		{"wrong key M791-C2", `{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"M791-C2","defaultAudio":true}]}}`},
		{"missing douhua", `{"code":200,"data":{"timbreOptionsInfos":[{"name":"默认","timbreKey":"F793-C2","defaultAudio":true}]}}`},
		{"duplicate douhua", `{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2"},{"name":"豆花","timbreKey":"F793-C2"}]}}`},
		{"auth failure", `{"code":301}`},
	}
	for _, tc := range cases {
		if k, err := verifyDouhuaTimbre([]byte(tc.raw)); err == nil {
			t.Errorf("%s: unexpectedly accepted key %q", tc.name, k)
		}
	}
}

// ValidAudioURL accepts only HTTPS URLs on music.126.net and music.163.com.
func TestValidAudioURL(t *testing.T) {
	good := []string{
		"https://aidj.music.126.net/seg/1.mp3?token=abc",
		"https://m801.music.126.net:443/a.mp3",
		"https://music.163.com/clip.mp3",
	}
	for _, u := range good {
		if !ValidAudioURL(u) {
			t.Errorf("ValidAudioURL(%q) = false, want true", u)
		}
	}
	bad := []string{
		"http://aidj.music.126.net/a.mp3",
		"https://music.126.net.evil.com/a.mp3",
		"https://127.0.0.1/a.mp3",
		"https://music.126.net:8080/a.mp3",
		"https://user@music.126.net/a.mp3",
		"file:///C:/a.mp3",
		"",
	}
	for _, u := range bad {
		if ValidAudioURL(u) {
			t.Errorf("ValidAudioURL(%q) = true, want false", u)
		}
	}
}

// PrivateDJ verifies 豆花 via Android config, keeps official mixed order, pairs
// covers, omits unplayable/duplicate songs with their intro clips, and never
// serializes signed audio URLs to JSON.
func TestPrivateDJOrderingFilteringAndPrivacy(t *testing.T) {
	origSend, origDetails, origCookies := aidjSend, aidjDetails, aidjCookies
	defer func() { aidjSend, aidjDetails, aidjCookies = origSend, origDetails, origCookies }()

	// Signed out returns ErrNotSignedIn without sending requests.
	aidjCookies = func() []*http.Cookie { return nil }
	called := false
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		called = true
		return nil
	}
	if _, err := PrivateDJ(context.Background(), nil); !errors.Is(err, ErrNotSignedIn) || called {
		t.Fatalf("signed out = (%v, called=%v), want ErrNotSignedIn without request", err, called)
	}

	// Signed in: verify timbre request uses Android client and rcmd pins F793-C2.
	aidjCookies = func() []*http.Cookie {
		return []*http.Cookie{{Name: "MUSIC_U", Value: "tok"}}
	}
	var gotAndroidOS string
	var gotTimbreArg any
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		switch path {
		case "/api/aidj/audio/timbre/get":
			if as.client != nil {
				gotAndroidOS = as.client["os"]
			}
			raw := json.RawMessage(`{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2"}]}}`)
			*out.(*json.RawMessage) = raw
		case "/api/aidj/content/rcmd/info":
			gotTimbreArg = data["timbreKey"]
			raw := json.RawMessage(`{"code":200,"data":{"aiDjResources":[
				{"type":"audio","value":{"audioList":[{"audioUrl":"http://aidj.music.126.net/intro1.mp3?sign=s1","detailCategory":"开场推荐","timbreKey":"F793-C2","duration":12.4}]}},
				{"type":"song","value":{"songId":101,"songData":{"id":101,"name":"VIP歌","dt":200000}}},
				{"type":"audio","value":{"audioList":[{"audioUrl":"https://aidj.music.126.net/intro2.mp3?sign=s2","detailCategory":"歌曲解读","timbreKey":"F793-C2","duration":9.8}]}},
				{"type":"song","value":{"songId":102,"songData":{"id":102,"name":"重复歌","dt":210000}}},
				{"type":"audio","value":{"audioList":[{"audioUrl":"https://aidj.music.126.net/intro3.mp3?sign=s3","detailCategory":"","timbreKey":"F793-C2","duration":11.0}]}},
				{"type":"song","value":{"songId":103,"songData":{"id":103,"name":"可播歌","dt":220000}}}
			]}}`)
			*out.(*json.RawMessage) = raw
		default:
			t.Fatalf("unexpected path %q", path)
		}
		return nil
	}
	aidjDetails = func(ids []int64) ([]Track, error) {
		return []Track{
			{ID: 101, Name: "VIP歌", Fee: 1, Privilege: &Privilege{ID: 101, St: 0, Pl: 0}},
			{ID: 102, Name: "重复歌", Privilege: &Privilege{ID: 102, St: 0, Pl: 320000}},
			{ID: 103, Name: "可播歌", Album: Album{ID: 5, Name: "专辑", PicURL: "https://p1.music.126.net/cover103.jpg"}, Privilege: &Privilege{ID: 103, St: 0, Pl: 320000}},
		}, nil
	}

	tracks, err := PrivateDJ(context.Background(), map[int64]bool{102: true})
	if err != nil {
		t.Fatalf("PrivateDJ returned error: %v", err)
	}
	if gotAndroidOS != "android" || gotTimbreArg != DouhuaTimbreKey {
		t.Fatalf("headers/args = (%q, %v), want (android, %q)", gotAndroidOS, gotTimbreArg, DouhuaTimbreKey)
	}
	if len(tracks) != 2 {
		t.Fatalf("got %d tracks (%+v), want 2 [audio3, song103]", len(tracks), tracks)
	}
	audioTr, songTr := tracks[0], tracks[1]
	if !audioTr.IsDJAudio() || audioTr.ID >= 0 || !audioTr.Playable() {
		t.Fatalf("unexpected audio track: %+v", audioTr)
	}
	if audioTr.Name != "豆花解读" || audioTr.Album.PicURL != "https://p1.music.126.net/cover103.jpg" {
		t.Fatalf("audio metadata = (%q, %q)", audioTr.Name, audioTr.Album.PicURL)
	}
	if songTr.ID != 103 || songTr.IsDJAudio() {
		t.Fatalf("unexpected song track: %+v", songTr)
	}
	// Signed AudioURL must never be marshaled to JSON (session/history privacy).
	b, err := json.Marshal(audioTr)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "intro3.mp3") || strings.Contains(string(b), "sign=s3") {
		t.Fatalf("signed audio URL leaked into JSON: %s", b)
	}
}

// PrivateDJ rejects a batch if any audio clip carries a voice other than F793-C2.
func TestPrivateDJRejectsWrongVoiceClip(t *testing.T) {
	origSend, origDetails, origCookies := aidjSend, aidjDetails, aidjCookies
	defer func() { aidjSend, aidjDetails, aidjCookies = origSend, origDetails, origCookies }()

	aidjCookies = func() []*http.Cookie { return []*http.Cookie{{Name: "MUSIC_U", Value: "tok"}} }
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		if path == "/api/aidj/audio/timbre/get" {
			*out.(*json.RawMessage) = json.RawMessage(`{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2"}]}}`)
			return nil
		}
		*out.(*json.RawMessage) = json.RawMessage(`{"code":200,"data":{"aiDjResources":[
			{"type":"audio","value":{"audioList":[{"audioUrl":"https://aidj.music.126.net/male.mp3","timbreKey":"M791-C2","duration":10}]}},
			{"type":"song","value":{"songId":103,"songData":{"id":103,"name":"歌","dt":220000}}}
		]}}`)
		return nil
	}
	aidjDetails = func(ids []int64) ([]Track, error) {
		t.Fatal("SongDetails should not be called when voice verification fails")
		return nil, nil
	}
	if _, err := PrivateDJ(context.Background(), nil); err == nil {
		t.Fatal("expected error for M791-C2 clip, got nil")
	}
}

// PrivateDJ attaches fadeInOut commentary targeting the next song as Track.DJIntro
// so it plays over the song's intro, keeps non-fadeInOut greetings standalone,
// and never serializes DJIntro URLs into JSON.
func TestPrivateDJFadeInOutAttachesDJIntro(t *testing.T) {
	origSend, origDetails, origCookies := aidjSend, aidjDetails, aidjCookies
	defer func() { aidjSend, aidjDetails, aidjCookies = origSend, origDetails, origCookies }()

	aidjCookies = func() []*http.Cookie { return []*http.Cookie{{Name: "MUSIC_U", Value: "tok"}} }
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		if path == "/api/aidj/audio/timbre/get" {
			*out.(*json.RawMessage) = json.RawMessage(`{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2"}]}}`)
			return nil
		}
		*out.(*json.RawMessage) = json.RawMessage(`{"code":200,"data":{"aiDjResources":[
			{"type":"audio","value":{"audioList":[{"audioUrl":"https://aidj.music.126.net/greet.mp3","detailCategory":"问候","timbreKey":"F793-C2","duration":4.2,"fadeInOut":false}]}},
			{"type":"audio","value":{"audioList":[{"audioUrl":"http://aidj.music.126.net/intro1.mp3?sign=secret","detailCategory":"乐评","timbreKey":"F793-C2","duration":15.5,"fadeInOut":true,"gain":-3.62,"introductionRelatedSongIds":[454828893]}]}},
			{"type":"song","value":{"songId":454828893,"songData":{"id":454828893,"name":"无底洞","dt":238000}}},
			{"type":"song","value":{"songId":3420766948,"songData":{"id":3420766948,"name":"消炎药","dt":210000}}}
		]}}`)
		return nil
	}
	aidjDetails = func(ids []int64) ([]Track, error) {
		return []Track{
			{ID: 454828893, Name: "无底洞", Album: Album{PicURL: "https://p1.music.126.net/c1.jpg"}, Privilege: &Privilege{ID: 454828893, Pl: 320000}},
			{ID: 3420766948, Name: "消炎药", Album: Album{PicURL: "https://p1.music.126.net/c2.jpg"}, Privilege: &Privilege{ID: 3420766948, Pl: 320000}},
		}, nil
	}

	tracks, err := PrivateDJ(context.Background(), nil)
	if err != nil {
		t.Fatalf("PrivateDJ failed: %v", err)
	}
	if len(tracks) != 3 {
		t.Fatalf("got %d tracks (%+v), want 3 [greeting, song1-with-intro, song2]", len(tracks), tracks)
	}
	if !tracks[0].IsDJAudio() || tracks[0].HasDJIntro() {
		t.Fatalf("tracks[0] should be standalone greeting: %+v", tracks[0])
	}
	if tracks[1].ID != 454828893 || tracks[1].IsDJAudio() || !tracks[1].HasDJIntro() {
		t.Fatalf("tracks[1] should be real song with DJIntro: %+v", tracks[1])
	}
	if tracks[1].DJIntro.Voice != DouhuaTimbreKey || tracks[1].DJIntro.GainDB != -3.62 || tracks[1].DJIntro.AudioURL != "https://aidj.music.126.net/intro1.mp3?sign=secret" {
		t.Fatalf("unexpected DJIntro: %+v", tracks[1].DJIntro)
	}
	if tracks[2].ID != 3420766948 || tracks[2].HasDJIntro() {
		t.Fatalf("tracks[2] should be plain song: %+v", tracks[2])
	}
	b, err := json.Marshal(tracks[1])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "intro1.mp3") || strings.Contains(string(b), "sign=secret") {
		t.Fatalf("DJIntro leaked into JSON: %s", b)
	}
}

func TestPrivateDJIntrosParsesMultiClipAndRejectsWrongVoice(t *testing.T) {
	origSend, origCookies := aidjSend, aidjCookies
	resetDouhuaTimbreCache()
	t.Cleanup(func() {
		aidjSend, aidjCookies = origSend, origCookies
		resetDouhuaTimbreCache()
	})

	aidjCookies = func() []*http.Cookie {
		return []*http.Cookie{{Name: "MUSIC_U", Value: "test-session-intros"}}
	}

	var gotCSV string
	var gotAppVer string
	timbreCalls := 0
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		switch path {
		case "/api/aidj/audio/timbre/get":
			timbreCalls++
			return json.Unmarshal([]byte(`{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2","defaultAudio":true}]}}`), out)
		case "/api/aidj/audio/rcmd/info":
			gotCSV, _ = data["songIds"].(string)
			gotAppVer = as.client["appver"]
			return json.Unmarshal([]byte(`{
				"code": 200,
				"data": {
					"audioMapping": {
						"108478": {
							"type": "audio",
							"value": {
								"audioList": [
									{"audioUrl":"http://aidj.music.126.net/p1.mp3?sign=a","timbreKey":"F793-C2","duration":3.76,"fadeInOut":true,"gain":-3.35},
									{"audioUrl":"https://aidj.music.126.net/p2.mp3?sign=b","timbreKey":"F793-C2","duration":5.59,"fadeInOut":true,"gain":-2.32}
								]
							}
						},
						"185811": {
							"type": "audio",
							"value": {
								"audioList": [
									{"audioUrl":"https://aidj.music.126.net/wrong.mp3","timbreKey":"M791-C2","duration":12.0,"fadeInOut":true,"gain":-2.0}
								]
							}
						},
						"186016": {
							"type": "audio",
							"value": {
								"audioList": [
									{"audioUrl":"https://evil.example/a.mp3","timbreKey":"F793-C2","duration":10.0,"fadeInOut":true,"gain":-2.0}
								]
							}
						}
					}
				}
			}`), out)
		default:
			t.Fatalf("unexpected path: %s", path)
			return nil
		}
	}

	got, err := PrivateDJIntros(context.Background(), []int64{108478, 185811, 186016, 108478, -5})
	if err != nil {
		t.Fatalf("PrivateDJIntros failed: %v", err)
	}
	if gotCSV != "108478,185811,186016" {
		t.Fatalf("songIds CSV = %q, want 108478,185811,186016", gotCSV)
	}
	if gotAppVer != "9.3.50" {
		t.Fatalf("appver = %q, want 9.3.50", gotAppVer)
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries (%+v), want only verified Douhua song 108478", len(got), got)
	}
	intro := got[108478]
	if intro == nil || intro.Voice != DouhuaTimbreKey || len(intro.AllClips()) != 2 {
		t.Fatalf("unexpected multi-clip intro: %+v", intro)
	}
	if intro.AllClips()[0].AudioURL != "https://aidj.music.126.net/p1.mp3?sign=a" || intro.AllClips()[1].AudioURL != "https://aidj.music.126.net/p2.mp3?sign=b" {
		t.Fatalf("unexpected clip URLs: %+v", intro.AllClips())
	}
	if intro.DurationMS != 3760+5590 {
		t.Fatalf("total DurationMS = %d, want %d", intro.DurationMS, 3760+5590)
	}
	// Second call reuses cached Douhua verification for the same MUSIC_U.
	if _, err := PrivateDJIntros(context.Background(), []int64{108478}); err != nil {
		t.Fatalf("second PrivateDJIntros failed: %v", err)
	}
	if timbreCalls != 1 {
		t.Fatalf("timbreCalls = %d, want 1 (cached)", timbreCalls)
	}
	// VerifyDouhua forces a fresh check.
	if err := VerifyDouhua(context.Background()); err != nil {
		t.Fatalf("VerifyDouhua failed: %v", err)
	}
	if timbreCalls != 2 {
		t.Fatalf("timbreCalls after VerifyDouhua = %d, want 2", timbreCalls)
	}
}

func TestPrivateDJIntrosChunksLargeBatches(t *testing.T) {
	origSend, origCookies := aidjSend, aidjCookies
	resetDouhuaTimbreCache()
	t.Cleanup(func() {
		aidjSend, aidjCookies = origSend, origCookies
		resetDouhuaTimbreCache()
	})

	aidjCookies = func() []*http.Cookie {
		return []*http.Cookie{{Name: "MUSIC_U", Value: "test-session-chunks"}}
	}

	var chunkSizes []int
	aidjSend = func(ctx context.Context, as eapiAs, path string, data map[string]any, out any) error {
		switch path {
		case "/api/aidj/audio/timbre/get":
			return json.Unmarshal([]byte(`{"code":200,"data":{"timbreOptionsInfos":[{"name":"豆花","timbreKey":"F793-C2"}]}}`), out)
		case "/api/aidj/audio/rcmd/info":
			csv, _ := data["songIds"].(string)
			ids := strings.Split(csv, ",")
			chunkSizes = append(chunkSizes, len(ids))
			mapping := map[string]any{}
			for _, id := range ids {
				mapping[id] = map[string]any{
					"type": "audio",
					"value": map[string]any{
						"audioList": []map[string]any{{
							"audioUrl":  "https://aidj.music.126.net/" + id + ".mp3",
							"timbreKey": DouhuaTimbreKey,
							"duration":  8.0,
							"fadeInOut": true,
							"gain":      -3.0,
						}},
					},
				}
			}
			b, _ := json.Marshal(map[string]any{
				"code": 200,
				"data": map[string]any{"audioMapping": mapping},
			})
			return json.Unmarshal(b, out)
		default:
			t.Fatalf("unexpected path: %s", path)
			return nil
		}
	}

	ids := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	got, err := PrivateDJIntros(context.Background(), ids)
	if err != nil {
		t.Fatalf("PrivateDJIntros failed: %v", err)
	}
	if len(chunkSizes) != 2 || chunkSizes[0] != 8 || chunkSizes[1] != 4 {
		t.Fatalf("chunkSizes = %v, want [8 4]", chunkSizes)
	}
	if len(got) != 12 {
		t.Fatalf("got %d intros, want 12", len(got))
	}
	for _, id := range ids {
		if got[id] == nil {
			t.Errorf("missing intro for song %d", id)
		}
	}
}
