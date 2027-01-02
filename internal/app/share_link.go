package app

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Test hooks so unit tests run without a live plugin host.
var (
	resolveShareLink = func(source, text string) (*music.ResolvedLink, error) {
		ex := sourceExtensions(music.Ref{Source: source}).Extras
		if ex == nil {
			return nil, music.ErrUnsupported
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return ex.ResolveLink(ctx, text)
	}
	shareTrackDetails = sourceDetails
)

// looksLikeShareLink reports whether raw contains a NetEase share link or
// 163cn.tv short link (possibly embedded in share prose).
func looksLikeShareLink(raw string) bool {
	return parseLocalShareLink(raw) != nil || hasNetEaseShortLink(raw)
}

// validNetEaseID reports whether id is a safe positive ASCII digit string.
func validNetEaseID(id string) bool {
	if id == "" || len(id) > 20 || id == "0" {
		return false
	}
	allZero := true
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c < '0' || c > '9' {
			return false
		}
		if c != '0' {
			allZero = false
		}
	}
	return !allZero
}

func validResolvedKind(kind string) bool {
	switch kind {
	case music.LinkTrack,
		music.LinkPlaylist,
		music.LinkAlbum,
		music.LinkArtist,
		music.LinkShow,
		music.LinkEpisode,
		music.LinkUser:
		return true
	}
	return false
}

func isNetEaseSource(source string) bool {
	return source == music.NetEase || strings.HasPrefix(source, "netease-")
}

func validateResolvedLink(source string, link *music.ResolvedLink) *music.ResolvedLink {
	if link == nil || !validResolvedKind(link.Kind) {
		return nil
	}
	id := strings.TrimSpace(link.ID)
	if id == "" {
		return nil
	}
	netease := isNetEaseSource(source)
	if netease && !validNetEaseID(id) {
		return nil
	}
	if !netease && strings.ContainsAny(id, "/\\?#@ \t\r\n") {
		return nil
	}
	out := &music.ResolvedLink{Kind: link.Kind, ID: id}
	if netease {
		out.URL = canonicalNetEaseURL(link.Kind, id)
	} else if safe := safeShareURL(link.URL); safe != "" {
		out.URL = safe
	}
	return out
}

func safeShareURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\x00\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return ""
	}
	return u.String()
}

func canonicalNetEaseURL(kind, id string) string {
	if !validResolvedKind(kind) || !validNetEaseID(id) {
		return ""
	}
	switch kind {
	case music.LinkTrack:
		return "https://music.163.com/#/song?id=" + id
	case music.LinkPlaylist:
		return "https://music.163.com/#/playlist?id=" + id
	case music.LinkAlbum:
		return "https://music.163.com/#/album?id=" + id
	case music.LinkArtist:
		return "https://music.163.com/#/artist?id=" + id
	case music.LinkShow:
		return "https://music.163.com/#/djradio?id=" + id
	case music.LinkEpisode:
		return "https://music.163.com/#/program?id=" + id
	case music.LinkUser:
		return "https://music.163.com/#/user/home?id=" + id
	}
	return ""
}

func isNetEaseShareHost(host string) bool {
	switch strings.ToLower(strings.TrimSuffix(host, ".")) {
	case "music.163.com", "y.music.163.com", "m.music.163.com":
		return true
	}
	return false
}

func isNetEaseShortHost(host string) bool {
	return strings.ToLower(strings.TrimSuffix(host, ".")) == "163cn.tv"
}

func trimShareToken(tok string) string {
	const trail = ".,;!?)]}>，。；！？）】》\"'”’"
	tok = strings.TrimLeft(tok, "([<{（【《\"'“‘")
	return strings.TrimRight(tok, trail)
}

func extractShareURLs(raw string) []string {
	var out []string
	// Split on whitespace first, then locate embedded http(s):// or known bare hosts
	// (share prose sometimes glues CJK text immediately before or after a URL).
	for _, field := range strings.Fields(raw) {
		lower := strings.ToLower(field)
		for _, prefix := range []string{"https://", "http://", "music.163.com/", "y.music.163.com/", "m.music.163.com/", "163cn.tv/"} {
			idx := strings.Index(lower, prefix)
			if idx < 0 {
				continue
			}
			// Reject bare host matches that are actually part of another host, path, query, or non-http scheme.
			if idx > 0 && !strings.HasPrefix(prefix, "http") {
				prev := field[idx-1]
				if (prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') || (prev >= '0' && prev <= '9') ||
					strings.ContainsRune("-._@/:?&=+%#", rune(prev)) {
					continue
				}
			}
			cand := field[idx:]
			// Stop before non-ASCII prose glued directly after a URL.
			cut := len(cand)
			for i := 0; i < len(cand); i++ {
				if cand[i] >= 0x80 || cand[i] <= 0x20 {
					cut = i
					break
				}
			}
			cand = trimShareToken(cand[:cut])
			if cand == "" {
				continue
			}
			if !strings.HasPrefix(strings.ToLower(cand), "http://") && !strings.HasPrefix(strings.ToLower(cand), "https://") {
				cand = "https://" + cand
			}
			out = append(out, cand)
			break
		}
	}
	return out
}

func hasNetEaseShortLink(raw string) bool {
	for _, cand := range extractShareURLs(raw) {
		u, err := url.Parse(cand)
		if err != nil || u.User != nil {
			continue
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "http" && scheme != "https" {
			continue
		}
		if isNetEaseShortHost(u.Hostname()) && strings.Trim(u.Path, "/") != "" {
			return true
		}
	}
	return false
}

// parseLocalShareLink parses music.163.com / y.music.163.com / m.music.163.com
// URLs (including hash routes like /#/song?id=...) embedded in share text.
func parseLocalShareLink(raw string) *music.ResolvedLink {
	for _, cand := range extractShareURLs(raw) {
		if link := parseSingleNetEaseURL(cand); link != nil {
			return link
		}
	}
	return nil
}

func parseSingleNetEaseURL(cand string) *music.ResolvedLink {
	u, err := url.Parse(cand)
	if err != nil || u.User != nil {
		return nil
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil
	}
	if !isNetEaseShareHost(u.Hostname()) {
		return nil
	}
	// Hash routes (e.g. /#/song?id=123) carry the real path and query in Fragment.
	if frag := strings.TrimSpace(u.Fragment); frag != "" {
		if link := parseNetEaseRoute(frag); link != nil {
			return link
		}
	}
	return parseNetEaseRoute(u.RequestURI())
}

func parseNetEaseRoute(rawRoute string) *music.ResolvedLink {
	path, query, _ := strings.Cut(rawRoute, "?")
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	// Strip optional mobile /m prefix (e.g. /m/song?id=123).
	path = strings.TrimPrefix(path, "/m/")
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")
	q, _ := url.ParseQuery(query)
	idFromQuery := strings.TrimSpace(q.Get("id"))

	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		return nil
	}

	var kind, id string
	switch parts[0] {
	case "song":
		kind = music.LinkTrack
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "playlist":
		kind = music.LinkPlaylist
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "discover":
		if len(parts) >= 2 && parts[1] == "toplist" {
			kind = music.LinkPlaylist
			id = idFromQuery
		}
	case "album":
		kind = music.LinkAlbum
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "artist":
		kind = music.LinkArtist
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "djradio", "radio":
		kind = music.LinkShow
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "program":
		kind = music.LinkEpisode
		if len(parts) >= 2 && validNetEaseID(parts[1]) {
			id = parts[1]
		} else {
			id = idFromQuery
		}
	case "user":
		if len(parts) == 1 || parts[1] == "home" {
			kind = music.LinkUser
			id = idFromQuery
		} else if len(parts) >= 2 && validNetEaseID(parts[1]) {
			kind = music.LinkUser
			id = parts[1]
		}
	default:
		return nil
	}

	if !validResolvedKind(kind) || !validNetEaseID(id) {
		return nil
	}
	return &music.ResolvedLink{
		Kind: kind,
		ID:   id,
		URL:  canonicalNetEaseURL(kind, id),
	}
}

func shareLocalSource() string {
	if acct := accountSource(); isNetEaseSource(acct) && installedSource(acct) {
		return acct
	}
	if installedSource(music.NetEase) {
		return music.NetEase
	}
	for _, src := range sources.All() {
		if id := src.Info().ID; isNetEaseSource(id) {
			return id
		}
	}
	return accountSource()
}

func shareResolveSource() string {
	if acct := accountSource(); isNetEaseSource(acct) && accountExtensions().Extras != nil {
		return acct
	}
	if sourceExtensions(music.Ref{Source: music.NetEase}).Extras != nil {
		return music.NetEase
	}
	if accountExtensions().Extras != nil {
		return accountSource()
	}
	for _, src := range sources.All() {
		if ext := src.Ext(); ext != nil && ext.Extras != nil && isNetEaseSource(src.Info().ID) {
			return src.Info().ID
		}
	}
	for _, src := range sources.All() {
		if ext := src.Ext(); ext != nil && ext.Extras != nil {
			return src.Info().ID
		}
	}
	return ""
}

// tryOpenShareLink intercepts NetEase share links (local URLs and 163cn.tv
// short links) from search submission. It returns false cleanly for ordinary
// search queries so normal multi-source search continues untouched.
func (a *app) tryOpenShareLink(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if link := parseLocalShareLink(raw); link != nil {
		a.dismissSuggestions()
		a.openResolvedLink(shareLocalSource(), link)
		return true
	}
	if !hasNetEaseShortLink(raw) {
		return false
	}
	a.dismissSuggestions()
	src := shareResolveSource()
	if src == "" {
		a.say("sharelink", "当前音源不支持解析分享短链接")
		return true
	}
	gen := a.accountGen
	go func() {
		link, err := resolveShareLink(src, raw)
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			if err != nil {
				a.say("sharelink", "分享链接解析失败，请稍后再试")
				return
			}
			safe := validateResolvedLink(src, link)
			if safe == nil {
				a.say("sharelink", "没能识别这个分享链接")
				return
			}
			a.openResolvedLink(src, safe)
		})
	}()
	return true
}

func (a *app) openResolvedLink(source string, link *music.ResolvedLink) {
	safe := validateResolvedLink(source, link)
	if safe == nil {
		a.say("sharelink", "无效的分享链接")
		return
	}
	ref := music.Ref{Source: source, ID: safe.ID}
	switch safe.Kind {
	case music.LinkPlaylist:
		a.open(route{page: pagePlaylist, ref: ref})
	case music.LinkAlbum:
		a.open(route{page: pageAlbum, ref: ref})
	case music.LinkArtist:
		a.open(route{page: pageArtist, ref: ref})
	case music.LinkShow:
		a.open(route{page: pagePodcast, ref: ref})
	case music.LinkUser:
		a.open(route{page: pageUser, ref: ref})
	case music.LinkTrack:
		if a.inTogether() {
			a.say("sharelink", "一起听进行中，请先退出一起听再播放链接歌曲")
			return
		}
		gen := a.accountGen
		go func() {
			tracks, err := shareTrackDetails(source, []string{safe.ID})
			a.post(func() {
				if gen != a.accountGen || a.inTogether() {
					return
				}
				if err != nil || len(tracks) == 0 {
					a.say("sharelink", "没能找到这首歌曲")
					return
				}
				a.pl.PlayNow(tracks[0])
				a.say("sharelink", "正在播放「"+tracks[0].Name+"」")
			})
		}()
	case music.LinkEpisode:
		for showRef, d := range a.podcasts {
			if showRef.Source != source || d == nil {
				continue
			}
			for i := range d.episodes {
				if d.episodes[i].EpisodeID == safe.ID {
					a.open(route{page: pagePodcast, ref: showRef})
					a.playProgram(d, i)
					return
				}
			}
		}
		a.say("sharelink", "暂不支持直接打开播客单集，请在播客页面中查找")
	}
}
