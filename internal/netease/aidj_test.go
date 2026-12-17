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
