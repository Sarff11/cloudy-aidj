package netease

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// FMAIDJ is the personal FM mode key for official NetEase private DJ (豆花).
	FMAIDJ = "aidj"
	// DouhuaTimbreKey is the verified official private DJ voice identifier for 豆花.
	// Pinned so another voice (such as M791-C2) is never mistaken for 豆花.
	DouhuaTimbreKey = "F793-C2"
	// DouhuaName is the exact display name expected from NetEase's timbre list.
	DouhuaName = "豆花"

	aidjDomain = "https://interface3.music.163.com"
)

// AIDJError is a display-ready error returned by PrivateDJ without exposing
// raw upstream payloads, cookies, or signed audio URLs.
type AIDJError struct {
	Message string
	Cause   error
}

func (e *AIDJError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *AIDJError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

var (
	aidjAndroidAs = eapiAs{
		domain: aidjDomain,
		client: map[string]string{
			"os":      "android",
			"appver":  "9.6.45",
			"osver":   "14",
			"channel": "netease",
		},
		ua: "NeteaseMusic/9.6.45(Android 14)",
	}

	// aidjAudioAs targets /api/aidj/audio/rcmd/info, which returns per-song
	// audioMapping clips for Android <= 9.3.50 (newer appver 9.4.0+ gates it).
	aidjAudioAs = eapiAs{
		domain: aidjDomain,
		client: map[string]string{
			"os":      "android",
			"appver":  "9.3.50",
			"osver":   "14",
			"channel": "netease",
		},
		ua: "NeteaseMusic/9.3.50(Android 14)",
	}

	// Test hooks so unit tests stay off the network.
	aidjSend    = eapiSend
	aidjDetails = SongDetails
	aidjCookies = func() []*http.Cookie { return httpClient.Jar.Cookies(siteURL) }

	djAudioSeq atomic.Int64

	douhuaTimbreMu    sync.Mutex
	douhuaTimbreHash  [32]byte
	douhuaTimbreUntil time.Time
)

const (
	douhuaTimbreCacheTTL = 15 * time.Minute
	aidjIntroBatchSize   = 8
)

func nextDJAudioID() int64 {
	return -djAudioSeq.Add(1)
}

type aidjItem struct {
	Kind           string
	Title          string
	Artist         string
	SongID         int64
	AudioURL       string
	TimbreKey      string
	DurationMS     int64
	FadeInOut      bool
	GainDB         float64
	RelatedSongIDs []int64
}

var (
	errAIDJFieldAbsent  = errors.New("aidj: field absent")
	errAIDJFieldInvalid = errors.New("aidj: field invalid")
	allowedAudioHosts   = []string{"music.126.net", "music.163.com"}
)

const (
	msgAIDJAuth          = "请先登录网易云账号，再开启私人 DJ"
	msgAIDJEmpty         = "暂时没有获取到私人 DJ 内容，请稍后重试"
	msgAIDJUnavailable   = "网易云暂时未能返回私人 DJ 内容，请检查网络或稍后重试"
	msgAIDJBadResponse   = "私人 DJ 返回的数据格式异常，请稍后重试"
	msgAIDJUnknownKind   = "私人 DJ 返回了暂不支持的内容类型，请稍后重试"
	msgAIDJBadAudioURL   = "私人 DJ 返回的音频地址无效或不受信任，本次不会播放"
	msgAIDJBadAudioData  = "私人 DJ 音频数据不完整或格式异常，请稍后重试"
	msgAIDJBadSongData   = "私人 DJ 歌曲数据不完整或格式异常，请稍后重试"
	msgAIDJNoTimbre      = "当前未提供豆花音色，不会用其他音色替代"
	msgAIDJTimbreChanged = "网易云的豆花音色标识已变化，本次不会播放其他声音"
	msgAIDJWrongVoice    = "返回的解读不是豆花音色，本次不会播放"
)

// PrivateDJ fetches one ordered batch of official NetEase private DJ items
// locked to the verified 豆花 (F793-C2) voice. Commentary clips are returned as
// ephemeral Tracks with negative IDs and AudioURL set in memory only; songs are
// enriched via SongDetails and unplayable or already-queued songs (along with
// commentary directly introducing them) are omitted.
func PrivateDJ(ctx context.Context, skipSongIDs map[int64]bool) ([]Track, error) {
	cookies := cloneCookies(aidjCookies())
	if !hasSessionCookie(cookies) {
		return nil, &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	}

	androidReq := aidjAndroidAs
	androidReq.cookies = cookies
	var optionsRaw json.RawMessage
	if err := aidjSend(ctx, androidReq, "/api/aidj/audio/timbre/get", map[string]any{}, &optionsRaw); err != nil {
		return nil, &AIDJError{Message: msgAIDJUnavailable, Cause: err}
	}
	key, err := verifyDouhuaTimbre(optionsRaw)
	if err != nil {
		return nil, err
	}

	// Use the Android client with listenedTs=true and a non-immediate
	// lastRequestTimestamp so NetEase does not dampen commentary frequency as a
	// rapid-fire repeat request (measured ~94% fadeInOut commentary rate).
	ext, _ := json.Marshal(map[string]any{
		"noAidjToAidj":         false,
		"lastRequestTimestamp": time.Now().Add(-10 * time.Minute).UnixMilli(),
		"listenedTs":           true,
	})
	var contentRaw json.RawMessage
	if err := aidjSend(ctx, androidReq, "/api/aidj/content/rcmd/info", map[string]any{
		"extInfo":   string(ext),
		"timbreKey": key,
	}, &contentRaw); err != nil {
		return nil, &AIDJError{Message: msgAIDJUnavailable, Cause: err}
	}

	items, err := parseAIDJResponse(contentRaw)
	if err != nil {
		return nil, err
	}
	if err := verifyDouhuaItems(items); err != nil {
		return nil, err
	}

	var songIDs []int64
	seenReq := map[int64]bool{}
	for _, it := range items {
		if it.Kind == "song" && !seenReq[it.SongID] {
			seenReq[it.SongID] = true
			songIDs = append(songIDs, it.SongID)
		}
	}
	detailed := map[int64]Track{}
	if len(songIDs) > 0 {
		songs, err := aidjDetails(songIDs)
		if err != nil {
			return nil, &AIDJError{Message: msgAIDJUnavailable, Cause: err}
		}
		for _, s := range songs {
			detailed[s.ID] = s
		}
	}

	return assembleAIDJTracks(items, detailed, skipSongIDs), nil
}

// VerifyDouhua checks that the listener is signed in and NetEase currently
// offers the authentic 豆花 (F793-C2) private DJ voice. Results are cached in
// memory briefly per session token so toggling or prefetching does not hammer
// the timbre endpoint.
func VerifyDouhua(ctx context.Context) error {
	cookies := cloneCookies(aidjCookies())
	if !hasSessionCookie(cookies) {
		return &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	}
	_, err := ensureDouhuaTimbre(ctx, cookies, true)
	return err
}

// PrivateDJIntros fetches verified official 豆花 (F793-C2) intro commentary
// clips for the given songIDs via /api/aidj/audio/rcmd/info. It works for
// songs from any source (personal FM DEFAULT/FAMILIAR/EXPLORE, official
// SCENE_RCMD modes, heart mode, or regular playlists). Songs without a
// verified Douhua clip are omitted from the returned map rather than failing
// playback or falling back to another voice.
func PrivateDJIntros(ctx context.Context, songIDs []int64) (map[int64]*DJIntro, error) {
	cookies := cloneCookies(aidjCookies())
	if !hasSessionCookie(cookies) {
		return nil, &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	}
	seen := make(map[int64]bool, len(songIDs))
	parts := make([]string, 0, len(songIDs))
	for _, id := range songIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	if len(parts) == 0 {
		return map[int64]*DJIntro{}, nil
	}

	key, err := ensureDouhuaTimbre(ctx, cookies, false)
	if err != nil {
		return nil, err
	}

	req := aidjAudioAs
	req.cookies = cookies
	merged := map[int64]*DJIntro{}
	for start := 0; start < len(parts); start += aidjIntroBatchSize {
		end := min(start+aidjIntroBatchSize, len(parts))
		ext, _ := json.Marshal(map[string]any{
			"noAidjToAidj":         false,
			"lastRequestTimestamp": time.Now().Add(-10 * time.Minute).UnixMilli(),
			"listenedTs":           true,
			"fmMode":               FMDefault,
		})
		var raw json.RawMessage
		if err := aidjSend(ctx, req, "/api/aidj/audio/rcmd/info", map[string]any{
			"songIds":   strings.Join(parts[start:end], ","),
			"timbreKey": key,
			"extInfo":   string(ext),
		}, &raw); err != nil {
			return nil, &AIDJError{Message: msgAIDJUnavailable, Cause: err}
		}
		chunk, err := parseAIDJAudioMapping(raw)
		if err != nil {
			return nil, err
		}
		for id, intro := range chunk {
			merged[id] = intro
		}
	}
	return merged, nil
}

func sessionCookieHash(cookies []*http.Cookie) ([32]byte, bool) {
	for _, c := range cookies {
		if c.Name == "MUSIC_U" {
			if v := strings.TrimSpace(c.Value); v != "" {
				return sha256.Sum256([]byte(v)), true
			}
		}
	}
	return [32]byte{}, false
}

func resetDouhuaTimbreCache() {
	douhuaTimbreMu.Lock()
	douhuaTimbreHash = [32]byte{}
	douhuaTimbreUntil = time.Time{}
	douhuaTimbreMu.Unlock()
}

func ensureDouhuaTimbre(ctx context.Context, cookies []*http.Cookie, force bool) (string, error) {
	h, ok := sessionCookieHash(cookies)
	if !ok {
		return "", &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	}
	now := time.Now()
	if !force {
		douhuaTimbreMu.Lock()
		valid := douhuaTimbreHash == h && now.Before(douhuaTimbreUntil)
		douhuaTimbreMu.Unlock()
		if valid {
			return DouhuaTimbreKey, nil
		}
	}
	req := aidjAudioAs
	req.cookies = cookies
	var optionsRaw json.RawMessage
	if err := aidjSend(ctx, req, "/api/aidj/audio/timbre/get", map[string]any{}, &optionsRaw); err != nil {
		return "", &AIDJError{Message: msgAIDJUnavailable, Cause: err}
	}
	key, err := verifyDouhuaTimbre(optionsRaw)
	if err != nil {
		resetDouhuaTimbreCache()
		return "", err
	}
	douhuaTimbreMu.Lock()
	douhuaTimbreHash = h
	douhuaTimbreUntil = now.Add(douhuaTimbreCacheTTL)
	douhuaTimbreMu.Unlock()
	return key, nil
}

func parseAIDJAudioMapping(raw []byte) (map[int64]*DJIntro, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	var envelope struct {
		Code json.RawMessage `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	code, ok := parseStatusCode(envelope.Code)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	switch code {
	case 200:
	case 301, 302, 401, 403:
		return nil, &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	default:
		return nil, &AIDJError{Message: fmt.Sprintf("网易云服务暂时不可用（状态码 %d），请稍后重试", code)}
	}
	out := map[int64]*DJIntro{}
	if isNullRaw(envelope.Data) {
		return out, nil
	}
	data, ok := asObject(envelope.Data)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	mappingRaw := data["audioMapping"]
	if isNullRaw(mappingRaw) {
		return out, nil
	}
	mapping, ok := asObject(mappingRaw)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	for idStr, entryRaw := range mapping {
		songID, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
		if err != nil || songID <= 0 {
			continue
		}
		entry, ok := asObject(entryRaw)
		if !ok {
			continue
		}
		kind, err := optionalString(entry["type"])
		if err != nil || kind != "audio" {
			continue
		}
		value, ok := asObject(entry["value"])
		if !ok {
			continue
		}
		segs, err := parseAIDJAudio(value)
		if err != nil || len(segs) == 0 {
			continue
		}
		clips := make([]DJIntroClip, 0, len(segs))
		var totalMS int64
		validVoice := true
		for _, seg := range segs {
			if strings.TrimSpace(seg.TimbreKey) != DouhuaTimbreKey {
				validVoice = false
				break
			}
			clips = append(clips, DJIntroClip{
				AudioURL:   seg.AudioURL,
				DurationMS: seg.DurationMS,
				GainDB:     seg.GainDB,
			})
			totalMS += seg.DurationMS
		}
		if !validVoice || len(clips) == 0 {
			continue
		}
		out[songID] = &DJIntro{
			AudioURL:   clips[0].AudioURL,
			Voice:      DouhuaTimbreKey,
			DurationMS: totalMS,
			GainDB:     clips[0].GainDB,
			Clips:      clips,
		}
	}
	return out, nil
}

func cloneCookies(in []*http.Cookie) []*http.Cookie {
	if len(in) == 0 {
		return nil
	}
	out := make([]*http.Cookie, len(in))
	for i, c := range in {
		cp := *c
		out[i] = &cp
	}
	return out
}

func hasSessionCookie(cookies []*http.Cookie) bool {
	for _, c := range cookies {
		if c.Name == "MUSIC_U" && strings.TrimSpace(c.Value) != "" {
			return true
		}
	}
	return false
}

func verifyDouhuaTimbre(raw []byte) (string, error) {
	var result struct {
		Code int `json:"code"`
		Data struct {
			Options []struct {
				Name    string `json:"name"`
				Key     string `json:"timbreKey"`
				Default bool   `json:"defaultAudio"`
			} `json:"timbreOptionsInfos"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", &AIDJError{Message: "无法读取网易云音色列表，请稍后重试"}
	}
	switch result.Code {
	case 200:
	case 301, 302, 401, 403:
		return "", &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	default:
		return "", &AIDJError{Message: "网易云暂时未能提供音色列表，请稍后重试"}
	}
	match, found := "", false
	for _, option := range result.Data.Options {
		if strings.TrimSpace(option.Name) != DouhuaName {
			continue
		}
		key := strings.TrimSpace(option.Key)
		if found || key == "" {
			return "", &AIDJError{Message: "网易云返回的豆花音色不明确，本次不会播放"}
		}
		match, found = key, true
	}
	if !found {
		return "", &AIDJError{Message: msgAIDJNoTimbre}
	}
	if match != DouhuaTimbreKey {
		return "", &AIDJError{Message: msgAIDJTimbreChanged}
	}
	return match, nil
}

func verifyDouhuaItems(items []aidjItem) error {
	audios, songs := 0, 0
	for _, v := range items {
		if v.Kind == "song" {
			songs++
			continue
		}
		audios++
		k := strings.TrimSpace(v.TimbreKey)
		if k == "" {
			return &AIDJError{Message: "缺少音色标识，无法核对豆花，本次不会播放"}
		}
		if k != DouhuaTimbreKey {
			return &AIDJError{Message: msgAIDJWrongVoice}
		}
	}
	if audios == 0 {
		return &AIDJError{Message: "这批只有歌曲，没有可播放的豆花解读，请稍后重试"}
	}
	if songs == 0 {
		return &AIDJError{Message: "这批没有推荐歌曲，请稍后重试"}
	}
	return nil
}

// assembleAIDJTracks pairs commentary clips with their following song. When a
// clip has fadeInOut enabled for that song (matching NetEase's official mobile
// client), it is attached as tr.DJIntro to play over the song's intro with
// music ducking; standalone clips stay as ephemeral tracks before the song.
// Commentary directly introducing an unplayable or already-queued song is
// dropped together with that song.
func assembleAIDJTracks(items []aidjItem, detailed map[int64]Track, skipSongIDs map[int64]bool) []Track {
	out := make([]Track, 0, len(items))
	var pending []aidjItem
	seen := make(map[int64]bool, len(skipSongIDs))
	for id := range skipSongIDs {
		seen[id] = true
	}
	lastCover := ""
	keptSongs := 0

	for _, it := range items {
		if it.Kind == "audio" {
			pending = append(pending, it)
			continue
		}
		tr, ok := detailed[it.SongID]
		if !ok {
			tr = fallbackAIDJSong(it)
		}
		if !tr.Playable() || seen[tr.ID] {
			// Skip commentary directly introducing an unplayable/duplicate song.
			pending = nil
			continue
		}
		seen[tr.ID] = true
		cover := tr.Album.PicURL
		if cover != "" {
			lastCover = cover
		}
		if n := len(pending); n > 0 && canOverlayOnSong(pending[n-1], tr.ID) {
			intro := pending[n-1]
			pending = pending[:n-1]
			tr.DJIntro = &DJIntro{
				AudioURL:   intro.AudioURL,
				Voice:      DouhuaTimbreKey,
				DurationMS: intro.DurationMS,
				GainDB:     intro.GainDB,
			}
		}
		for _, a := range pending {
			out = append(out, makeDJAudioTrack(a, cover))
		}
		pending = nil
		out = append(out, tr)
		keptSongs++
	}
	if keptSongs == 0 {
		return nil
	}
	for _, a := range pending {
		out = append(out, makeDJAudioTrack(a, lastCover))
	}
	return out
}

func canOverlayOnSong(clip aidjItem, songID int64) bool {
	if !clip.FadeInOut || songID <= 0 {
		return false
	}
	if len(clip.RelatedSongIDs) > 0 && !slices.Contains(clip.RelatedSongIDs, songID) {
		return false
	}
	return true
}

func fallbackAIDJSong(it aidjItem) Track {
	var artists []Artist
	if it.Artist != "" {
		for _, part := range strings.Split(it.Artist, " / ") {
			if name := strings.TrimSpace(part); name != "" {
				artists = append(artists, Artist{Name: name})
			}
		}
	}
	return Track{
		ID:       it.SongID,
		Name:     it.Title,
		Artists:  artists,
		Duration: it.DurationMS,
	}
}

func makeDJAudioTrack(it aidjItem, cover string) Track {
	title := strings.TrimSpace(it.Title)
	if title == "" {
		title = "豆花解读"
	}
	return Track{
		ID:       nextDJAudioID(),
		Name:     title,
		Artists:  []Artist{{Name: "豆花 · 私人 DJ"}},
		Album:    Album{Name: "私人 DJ · 豆花", PicURL: cover},
		Duration: it.DurationMS,
		AudioURL: it.AudioURL,
		DJVoice:  DouhuaTimbreKey,
	}
}

// --- Response parsing (strictly ordered, tolerant of numeric/string IDs) ---

func isNullRaw(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}

func asObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil || object == nil {
		return nil, false
	}
	return object, true
}

func optionalString(raw json.RawMessage) (string, error) {
	if isNullRaw(raw) {
		return "", errAIDJFieldAbsent
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", errAIDJFieldInvalid
	}
	return value, nil
}

func parseStatusCode(raw json.RawMessage) (int64, bool) {
	if isNullRaw(raw) {
		return 0, false
	}
	trimmed := bytes.TrimSpace(raw)
	text := string(trimmed)
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil || value == "" {
			return 0, false
		}
		text = value
	}
	code, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, false
	}
	return code, true
}

func parseAIDJResponse(raw []byte) ([]aidjItem, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	var envelope struct {
		Code json.RawMessage `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	code, ok := parseStatusCode(envelope.Code)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	switch code {
	case 200:
	case 301, 302, 401, 403:
		return nil, &AIDJError{Message: msgAIDJAuth, Cause: ErrNotSignedIn}
	default:
		return nil, &AIDJError{Message: fmt.Sprintf("网易云服务暂时不可用（状态码 %d），请稍后重试", code)}
	}
	if isNullRaw(envelope.Data) {
		return nil, &AIDJError{Message: msgAIDJEmpty}
	}
	data, ok := asObject(envelope.Data)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	resourcesRaw := data["aiDjResources"]
	if isNullRaw(resourcesRaw) {
		return nil, &AIDJError{Message: msgAIDJEmpty}
	}
	resourcesTrimmed := bytes.TrimSpace(resourcesRaw)
	if resourcesTrimmed[0] != '[' {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	var resources []json.RawMessage
	if err := json.Unmarshal(resourcesTrimmed, &resources); err != nil {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	if len(resources) == 0 {
		return nil, &AIDJError{Message: msgAIDJEmpty}
	}

	items := make([]aidjItem, 0, len(resources))
	for _, resourceRaw := range resources {
		parsed, err := parseAIDJResource(resourceRaw)
		if err != nil {
			return nil, err
		}
		items = append(items, parsed...)
	}
	return items, nil
}

func parseAIDJResource(raw json.RawMessage) ([]aidjItem, error) {
	resource, ok := asObject(raw)
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	kind, err := optionalString(resource["type"])
	if err != nil {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	value, ok := asObject(resource["value"])
	if !ok {
		return nil, &AIDJError{Message: msgAIDJBadResponse}
	}
	switch kind {
	case "audio":
		return parseAIDJAudio(value)
	case "song":
		item, err := parseAIDJSong(value)
		if err != nil {
			return nil, err
		}
		return []aidjItem{item}, nil
	default:
		if strings.TrimSpace(kind) == "" {
			return nil, &AIDJError{Message: msgAIDJBadResponse}
		}
		return nil, &AIDJError{Message: msgAIDJUnknownKind}
	}
}

func parseAIDJAudio(value map[string]json.RawMessage) ([]aidjItem, error) {
	listRaw := value["audioList"]
	if isNullRaw(listRaw) {
		return nil, &AIDJError{Message: msgAIDJBadAudioData}
	}
	listTrimmed := bytes.TrimSpace(listRaw)
	if listTrimmed[0] != '[' {
		return nil, &AIDJError{Message: msgAIDJBadAudioData}
	}
	var segments []json.RawMessage
	if err := json.Unmarshal(listTrimmed, &segments); err != nil || len(segments) == 0 {
		return nil, &AIDJError{Message: msgAIDJBadAudioData}
	}
	items := make([]aidjItem, 0, len(segments))
	for _, segmentRaw := range segments {
		segment, ok := asObject(segmentRaw)
		if !ok {
			return nil, &AIDJError{Message: msgAIDJBadAudioData}
		}
		rawURL, urlErr := optionalString(segment["audioUrl"])
		if urlErr != nil {
			return nil, &AIDJError{Message: msgAIDJBadAudioURL}
		}
		audioURL, ok := normalizeAudioURL(rawURL)
		if !ok {
			return nil, &AIDJError{Message: msgAIDJBadAudioURL}
		}
		detailCategory, err := optionalString(segment["detailCategory"])
		if err != nil && err != errAIDJFieldAbsent {
			return nil, &AIDJError{Message: msgAIDJBadAudioData}
		}
		textType, err := optionalString(segment["textType"])
		if err != nil && err != errAIDJFieldAbsent {
			return nil, &AIDJError{Message: msgAIDJBadAudioData}
		}
		title := strings.TrimSpace(detailCategory)
		if title == "" {
			title = strings.TrimSpace(textType)
		}
		timbreKey, err := optionalString(segment["timbreKey"])
		if err != nil && err != errAIDJFieldAbsent {
			return nil, &AIDJError{Message: msgAIDJBadAudioData}
		}
		durationMS, err := parseAIDJDurationMS(segment["duration"], true)
		if err == errAIDJFieldAbsent {
			durationMS = 0
		} else if err != nil {
			return nil, &AIDJError{Message: msgAIDJBadAudioData}
		}
		fadeInOut := parseOptionalBool(segment["fadeInOut"])
		gainDB := parseOptionalFloat(segment["gain"])
		relatedIDs := parseOptionalIDList(segment["introductionRelatedSongIds"])
		items = append(items, aidjItem{
			Kind:           "audio",
			Title:          title,
			AudioURL:       audioURL,
			TimbreKey:      timbreKey,
			DurationMS:     durationMS,
			FadeInOut:      fadeInOut,
			GainDB:         gainDB,
			RelatedSongIDs: relatedIDs,
		})
	}
	return items, nil
}

func parseOptionalBool(raw json.RawMessage) bool {
	if isNullRaw(raw) {
		return false
	}
	var v bool
	if err := json.Unmarshal(bytes.TrimSpace(raw), &v); err == nil {
		return v
	}
	return false
}

func parseOptionalFloat(raw json.RawMessage) float64 {
	if isNullRaw(raw) {
		return 0
	}
	var v float64
	if err := json.Unmarshal(bytes.TrimSpace(raw), &v); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return v
	}
	return 0
}

func parseOptionalIDList(raw json.RawMessage) []int64 {
	if isNullRaw(raw) {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(trimmed, &elems); err != nil {
		return nil
	}
	var ids []int64
	for _, el := range elems {
		if id, err := parsePositiveID(el); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func parseAIDJSong(value map[string]json.RawMessage) (aidjItem, error) {
	badSong := &AIDJError{Message: msgAIDJBadSongData}
	var songData map[string]json.RawMessage
	if raw, exists := value["songData"]; exists && !isNullRaw(raw) {
		object, ok := asObject(raw)
		if !ok {
			return aidjItem{}, badSong
		}
		songData = object
	}
	songID, idErr := parsePositiveID(value["songId"])
	if idErr == errAIDJFieldInvalid {
		return aidjItem{}, badSong
	}
	if idErr == errAIDJFieldAbsent {
		if songData == nil {
			return aidjItem{}, badSong
		}
		songID, idErr = parsePositiveID(songData["id"])
		if idErr != nil {
			return aidjItem{}, badSong
		}
	}
	title, err := optionalString(songData["name"])
	if err != nil && err != errAIDJFieldAbsent {
		return aidjItem{}, badSong
	}
	artist, err := parseAIDJArtists(songData)
	if err != nil {
		return aidjItem{}, badSong
	}
	durationMS, err := parseAIDJSongDuration(songData)
	if err != nil {
		return aidjItem{}, badSong
	}
	return aidjItem{
		Kind:       "song",
		Title:      strings.TrimSpace(title),
		Artist:     artist,
		SongID:     songID,
		DurationMS: durationMS,
	}, nil
}

func parsePositiveID(raw json.RawMessage) (int64, error) {
	if isNullRaw(raw) {
		return 0, errAIDJFieldAbsent
	}
	trimmed := bytes.TrimSpace(raw)
	digits := string(trimmed)
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return 0, errAIDJFieldInvalid
		}
		digits = value
	}
	if len(digits) == 0 {
		return 0, errAIDJFieldInvalid
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, errAIDJFieldInvalid
		}
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || id <= 0 {
		return 0, errAIDJFieldInvalid
	}
	return id, nil
}

func parseAIDJArtists(songData map[string]json.RawMessage) (string, error) {
	artists, err := parseAIDJArtistList(songData["ar"])
	if err != nil && err != errAIDJFieldAbsent {
		return "", err
	}
	if artists != "" {
		return artists, nil
	}
	artists, err = parseAIDJArtistList(songData["artists"])
	if err != nil && err != errAIDJFieldAbsent {
		return "", err
	}
	return artists, nil
}

func parseAIDJArtistList(raw json.RawMessage) (string, error) {
	if isNullRaw(raw) {
		return "", errAIDJFieldAbsent
	}
	trimmed := bytes.TrimSpace(raw)
	if trimmed[0] != '[' {
		return "", errAIDJFieldInvalid
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return "", errAIDJFieldInvalid
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if isNullRaw(entry) {
			continue
		}
		nameRaw := entry
		if object, ok := asObject(entry); ok {
			nameRaw = object["name"]
		}
		name, err := optionalString(nameRaw)
		if err == errAIDJFieldInvalid {
			return "", errAIDJFieldInvalid
		}
		if err != nil {
			continue
		}
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, " / "), nil
}

func parseAIDJSongDuration(songData map[string]json.RawMessage) (int64, error) {
	dt, dtErr := parseAIDJDurationMS(songData["dt"], false)
	if dtErr == nil && dt > 0 {
		return dt, nil
	}
	if dtErr != nil && dtErr != errAIDJFieldAbsent {
		return 0, dtErr
	}
	duration, durationErr := parseAIDJDurationMS(songData["duration"], false)
	if durationErr == nil {
		return duration, nil
	}
	if durationErr != errAIDJFieldAbsent {
		return 0, durationErr
	}
	if dtErr == nil {
		return dt, nil
	}
	return 0, nil
}

func parseAIDJDurationMS(raw json.RawMessage, seconds bool) (int64, error) {
	if isNullRaw(raw) {
		return 0, errAIDJFieldAbsent
	}
	trimmed := bytes.TrimSpace(raw)
	text := string(trimmed)
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return 0, errAIDJFieldInvalid
		}
		text = value
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0, errAIDJFieldInvalid
	}
	if seconds {
		if value > float64(math.MaxInt64)/1000 {
			return 0, errAIDJFieldInvalid
		}
		value = math.Round(value * 1000)
	} else {
		value = math.Round(value)
	}
	if value >= float64(math.MaxInt64) {
		return 0, errAIDJFieldInvalid
	}
	return int64(value), nil
}

func normalizeAudioURL(raw string) (string, bool) {
	if ValidAudioURL(raw) {
		return raw, true
	}
	if len(raw) >= 7 && strings.EqualFold(raw[:4], "http") && raw[4:7] == "://" {
		candidate := "https" + raw[4:]
		if ValidAudioURL(candidate) {
			return candidate, true
		}
	}
	return "", false
}

// ValidAudioURL reports whether raw is an HTTPS URL on an allowed NetEase audio host.
func ValidAudioURL(raw string) bool {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return false
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch <= 0x20 || ch == 0x7f || ch == '\\' {
			return false
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Opaque != "" || parsed.User != nil {
		return false
	}
	if parsed.Host == "" || strings.Contains(parsed.Host, "%") {
		return false
	}
	host := parsed.Host
	if strings.HasSuffix(host, ":443") {
		host = strings.TrimSuffix(host, ":443")
	} else if strings.Contains(host, ":") {
		return false
	}
	if host == "" {
		return false
	}
	host = strings.ToLower(host)
	if !validAudioDNSName(host) {
		return false
	}
	for _, base := range allowedAudioHosts {
		if host == base || (len(host) > len(base)+1 && strings.HasSuffix(host, "."+base)) {
			return true
		}
	}
	return false
}

func validAudioDNSName(host string) bool {
	if host == "" || len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for i := 0; i < len(label); i++ {
			ch := label[i]
			isLetter := ch >= 'a' && ch <= 'z'
			isDigit := ch >= '0' && ch <= '9'
			if !isLetter && !isDigit && ch != '-' {
				return false
			}
			if ch == '-' && (i == 0 || i == len(label)-1) {
				return false
			}
		}
	}
	return true
}
