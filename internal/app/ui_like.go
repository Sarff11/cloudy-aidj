package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled.

// These like or unlike a song or an episode (by its episode's Ref) with its
// source, and ask which episodes the listener likes; tests replace them.
var (
	likeSong      = sourceLike
	likeProgram   = sourceLikeEpisode
	programsLiked = accountEpisodesLiked
)

// accountEpisodesLiked says which of the episodes refs the listener likes,
// at the account's source, whose they are.
func accountEpisodesLiked(refs []music.Ref) (map[music.Ref]bool, error) {
	pods := accountExtensions().Podcasts
	if pods == nil {
		return nil, music.ErrUnsupported
	}
	ask := make([]string, len(refs))
	for i, ref := range refs {
		ask[i] = ref.ID
	}
	ctx, cancel := sourceContext()
	defer cancel()
	liked, err := pods.Liked(ctx, ask)
	if err != nil {
		return nil, err
	}
	out := make(map[music.Ref]bool, len(liked))
	for id, on := range liked {
		out[music.Ref{Source: accountSource(), ID: id}] = on
	}
	return out, nil
}

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with NetEase, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *music.Track) {
	if heartless(tr) {
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if tr.IsEpisode() {
		a.toggleProgramLike(tr.EpisodeRef())
		return
	}
	if a.liked == nil {
		a.liked = map[music.Ref]bool{}
	}
	a.editLike(tr)
}

func (a *app) toggleProgramLike(id music.Ref) {
	like := !a.likedPrograms[id]
	gen := a.accountGen
	a.setProgramLiked(id, like)
	go func() {
		err := likeProgram(id, like)
		a.post(func() {
			a.programLikeAnswered(gen, id, like, err)
		})
	}()
}

// heartless reports whether tr has no heart: a file NetEase knows no song
// of, one put in a folder by hand, or a song of another source than the
// account's, whose likes the app does not keep. A song downloaded, or a
// file found on NetEase, is NetEase's song still, and can be liked, as in
// NetEase's own apps (1.3.9 gave no heart to any file).
func heartless(tr *music.Track) bool {
	return tr.Source != accountSource() || !installedSource(tr.Source)
}

func (a *app) isLiked(tr *music.Track) bool {
	if heartless(tr) {
		return false
	}
	if tr.IsEpisode() {
		return a.likedPrograms[tr.EpisodeRef()]
	}
	return a.liked[tr.Ref()]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil || heartless(tr) {
		return
	}
	a.toggleLike(tr)
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.say("like", "已取消喜欢")
	case tr.IsEpisode():
		a.say("like", "已喜欢这期节目")
	default:
		a.say("like", "已添加到我喜欢的音乐")
	}
}

func (a *app) setLiked(id music.Ref, like bool) {
	if like {
		if a.liked == nil {
			a.liked = map[music.Ref]bool{}
		}
		a.liked[id] = true
	} else {
		delete(a.liked, id)
	}
}

// setProgramLiked says the listener likes an episode, or doesn't, over
// what NetEase may still answer of it.
func (a *app) setProgramLiked(id music.Ref, like bool) {
	if a.likedPrograms == nil {
		a.likedPrograms = map[music.Ref]bool{}
	}
	a.likedPrograms[id] = like
	delete(a.askedPrograms, id)
}

// askProgramLikes asks NetEase whether the listener likes the episodes
// ids, those not asked about yet: NetEase lists no episodes they like.
// An episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askProgramLikes(ids []music.Ref) {
	if a.profile == nil {
		return
	}
	var ask []music.Ref
	for _, id := range ids {
		if _, known := a.likedPrograms[id]; !known && !a.askedPrograms[id] {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if a.askedPrograms == nil {
		a.askedPrograms = map[music.Ref]bool{}
	}
	for _, id := range ask {
		a.askedPrograms[id] = true
	}
	uid := a.uid()
	gen := a.accountGen
	go func() {
		liked, _ := programsLiked(ask)
		a.post(func() {
			if gen == a.accountGen {
				a.programLikesAnswered(uid, ask, liked)
			}
		})
	}()
}

// programLikesAnswered takes NetEase's answer of whether uid likes the
// episodes asked about.
func (a *app) programLikesAnswered(uid int64, asked []music.Ref, liked map[music.Ref]bool) {
	if a.profile == nil || a.uid() != uid {
		return
	}
	for _, id := range asked {
		// A heart clicked meanwhile knows better.
		if a.askedPrograms[id] {
			a.setProgramLiked(id, liked[id])
		}
	}
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (a *app) likeButton(tr func() *music.Track, size float32, color s.Color) ui.Element {
	return a.nLikeButton(here(), tr, just(size), just(color), just(pal.accent))
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []s.Color{
	s.Hex("#ff4d6d"), s.Hex("#ff9f1c"), s.Hex("#ffd166"),
	s.Hex("#c77dff"), s.Hex("#4cc9f0"), s.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}

// likeAnswered applies a reply only to the login that requested it.
func (a *app) likeAnswered(gen int, id music.Ref, like bool, err error) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	e := a.likeEdits[id]
	if e == nil {
		if err != nil {
			a.setLiked(id, !like)
			a.toast = likeFailed(err, "操作失败，请稍后再试")
		}
		return
	}
	e.busy = false
	if err == nil {
		e.confirmed = like
		a.heartMade(id, like, time.Now())
		a.redCountChanged(id)
	} else if e.desired == like {
		e.desired = e.confirmed
		a.applyLike(e, e.confirmed)
		a.say("like", likeFailed(err, "操作失败，已恢复原状态，请稍后重试"))
	}
	if err != nil {
		a.likeNext = time.Now().Add(2 * time.Second)
	}
	a.sendLike(id, e)
	if len(a.likeEdits) == 0 && a.route.page == pagePlaylist && a.playlists[a.route.ref] == nil {
		a.loadPlaylist(a.route.ref, false)
	}
}

// likeFailed is what a heart NetEase refused says: its reason when it gives
// one, as the liked songs being full (#234), which "try again later" would
// only mislead about; otherwise fallback.
func likeFailed(err error, fallback string) string {
	if r := refusal(err); r != "" {
		return "操作失败：" + r
	}
	return fallback
}

// programLikeAnswered applies a reply only to the login that requested it.
func (a *app) programLikeAnswered(gen int, id music.Ref, like bool, err error) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	if err != nil {
		a.setProgramLiked(id, !like)
		a.toast = "操作失败，请稍后再试"
	}
}
