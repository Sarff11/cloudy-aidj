package app

import (
	"net/url"
	"strings"

	"github.com/nya-owo/cloudy/internal/music"
)

// fetchTrackMV asks the track's source for its playable MV link; tests replace it.
var fetchTrackMV = func(ref music.Ref) (*music.TrackMV, error) {
	ex := sourceExtensions(ref).Extras
	if ex == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return ex.MVURL(ctx, ref.ID)
}

// validateMVURL allows only well-formed http/https URLs with a non-empty host
// and no control characters before handing a link to openURL.
func validateMVURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
		return "", false
	}
	return u.String(), true
}

// canOpenTrackMV reports whether tr can query an MV link from its source.
func (a *app) canOpenTrackMV(tr *music.Track) bool {
	return tr != nil && tr.ID != "" && !tr.IsEpisode() && tr.Source != music.Local &&
		sourceExtensions(tr.Ref()).Extras != nil
}

// openTrackMV fetches tr's MV link asynchronously, validates its scheme and
// host, and opens it externally.
func (a *app) openTrackMV(tr music.Track) {
	if !a.canOpenTrackMV(&tr) {
		a.say("mv", "当前音源暂不支持播放 MV")
		a.redraw()
		return
	}
	gen := a.accountGen
	a.say("mv", "正在获取 MV 链接…")
	a.redraw()
	go func() {
		mv, err := fetchTrackMV(tr.Ref())
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			if err != nil {
				a.say("mv", "获取 MV 失败，请稍后再试")
				a.redraw()
				return
			}
			if mv == nil || strings.TrimSpace(mv.URL) == "" {
				a.say("mv", "这首歌暂时没有 MV")
				a.redraw()
				return
			}
			safeURL, ok := validateMVURL(mv.URL)
			if !ok {
				a.say("mv", "MV 链接无效，已阻止打开")
				a.redraw()
				return
			}
			if err := openURL(safeURL); err != nil {
				a.say("mv", "无法打开 MV 链接")
				a.redraw()
				return
			}
			title := tr.Name
			if mv.Title != "" {
				title = mv.Title
			}
			if title != "" {
				a.say("mv", "已在浏览器中打开 MV："+title)
			} else {
				a.say("mv", "已在浏览器中打开 MV")
			}
			a.redraw()
		})
	}()
}
