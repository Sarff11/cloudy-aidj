package app

import (
	"context"
	"errors"
	"hash/fnv"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/together"
)

// togetherState is the listener's part in a 一起听 room of the account's
// source (its Together group): the room itself, kept by a together.Session
// that goroutines drive, and what the views show of it. Everything here is read and changed on the main thread;
// the session, whose calls wait on the room, only from goroutines.
type togetherState struct {
	invite *roomInvite
	s      *together.Session
	gen    int // counts rooms and accounts: what an older one answers is dropped

	in   bool
	room together.Room
	busy string // "create", "join", "invite" or "leave" while on its way
	stop chan struct{}
	sent chan togetherReport // what the listener did here, to tell the room

	// unstable is whether the room stopped answering for a while.
	unstable bool
	// told is the local playback state already accounted for. Changes
	// the listener makes from there are told to the room.
	told togetherTold
	// toldTrack is the selection behind told. Reopening the same song
	// creates a new selection, so an earlier load cannot hide a later one.
	toldTrack *music.Track
	applying  bool // synchronous player changes are coming from the room
	opening   bool // toldTrack is still opening for the room or after a skip
	localOnly bool // local playback diverged without the listener asking
	// them is where the other member was last known to be, for the two
	// drops on the progress bar.
	them togetherTold
	// fresh is whether the next room state is the first, which is taken
	// as it is, without telling the listener what changed.
	fresh bool
	// behind is whether the room's list is still to load here, follows
	// counts what the room asked for, so that a load it went past is
	// dropped, and missed how often in a row one failed.
	behind  bool
	follows int
	missed  int
	// ahead is the list on its way, nil for none, and loads counts the
	// loads begun: only the last one's end counts, or two under way would
	// have each other done again for ever.
	ahead *together.Follow
	loads int
	// waited is whether a list came without the song to play in it, and the
	// room was asked again.
	waited bool
	// natural is whether the song before ended by itself: only the
	// leader tells the room to go on, the other waits for it.
	natural bool
	since   time.Time // when the two came to listen together
	songs   int       // the songs they heard, here

	// The panel.
	open    bool
	song    *music.Track // the song its menu opened it on, to start from
	pasting bool
	linkBox ui.Element
	link    string // what was typed or pasted in it
	clip    string // an invitation found on the clipboard as it opened
	friends []music.User
	asked   bool            // whether friends were asked for, this account
	invited map[string]bool // by user ID

	// The dialog that says the room ended.
	endOpen bool
	end     togetherEnd
}

type togetherTold struct {
	song    string // the room's song ID, "" for none
	playing bool
	pos     time.Duration
	at      time.Time
	list    uint64
}

// at is where t's song is at now.
func (t togetherTold) posAt(now time.Time) time.Duration {
	if !t.playing || t.at.IsZero() {
		return t.pos
	}
	return t.pos + now.Sub(t.at)
}

type togetherReport struct {
	l    together.Local
	seek bool
	// merged is whether something the listener did before it is not told.
	merged bool
}

// togetherEnd is what the dialog says of a room that ended.
type togetherEnd struct {
	partner string
	left    bool // the other member left, rather than the listener
	songs   int64
	length  time.Duration
	total   time.Duration // all they listened to together, as the room counts
}

// newTogetherSession is the session of an account, in its source's rooms.
var newTogetherSession = func(me string) *together.Session {
	return together.New(accountExtensions().Together, me, time.Now)
}

// togetherSignedIn leaves the room of the account before, here only, and
// finds the room the new one is in already, as after a restart.
func (a *app) togetherSignedIn(prof *music.Account) {
	t := &a.together
	a.togetherStop()
	t.gen++
	*t = togetherState{gen: t.gen}
	if prof == nil || isolatedProfile || accountExtensions().Together == nil {
		return
	}
	t.s = newTogetherSession(prof.ID)
	gen, s := t.gen, t.s
	go func() {
		room, ok, _ := s.Restore()
		if !ok {
			return
		}
		a.post(func() {
			if gen == a.together.gen && !a.together.in {
				a.togetherEnter(room, true)
			}
		})
	}()
}

// togetherStop stops talking to the room, without leaving it.
func (a *app) togetherStop() {
	t := &a.together
	t.sent, t.invite = nil, nil
	if t.stop != nil {
		close(t.stop)
		t.stop = nil
	}
}

// inTogether reports whether the listener is in a room.
func (a *app) inTogether() bool { return a.together.in }

// togetherPartner is the other member, if one has come in.
func (a *app) togetherPartner() (music.User, bool) {
	t := &a.together
	if !t.in || !t.room.Connected {
		return music.User{}, false
	}
	for _, m := range t.room.Members {
		if a.profile == nil || m.ID != a.profile.ID {
			return m, true
		}
	}
	return music.User{}, false
}

// togetherPartnerName is what the other member is called, for what is said.
func (a *app) togetherPartnerName() string {
	if m, ok := a.togetherPartner(); ok && m.Name != "" {
		return m.Name
	}
	return "对方"
}

// shareable reports whether tr can be played in a room: a song of the
// account's source, the room's, not a file of the listener's own or a
// podcast's episode.
func shareable(tr *music.Track) bool {
	return tr != nil && tr.Source == accountSource() && tr.ID != "" && !tr.IsEpisode()
}

// roomSong is tr's ID in the room, "" when it cannot be shared.
func roomSong(tr *music.Track) string {
	if !shareable(tr) {
		return ""
	}
	return tr.ID
}

// togetherMode is the room's play mode for the player's.
func togetherMode(m player.PlayMode) string {
	switch m {
	case player.ModeOne:
		return music.RoomSingleLoop
	case player.ModeShuffle:
		return music.RoomRandom
	}
	return music.RoomOrderLoop
}

// playerMode is the player's mode for the room's.
func playerMode(m string) player.PlayMode {
	switch m {
	case music.RoomSingleLoop:
		return player.ModeOne
	case music.RoomRandom:
		return player.ModeShuffle
	}
	return player.ModeLoop
}

// togetherLocal is what plays here, of what can be shared.
func (a *app) togetherLocal() together.Local {
	var l together.Local
	if tr := a.pl.Current(); shareable(tr) {
		l.Song = tr.ID
		l.Playing = a.pl.Playing()
		l.Position = a.pl.Position()
	}
	queue := a.pl.Queue()
	for i := range queue {
		if shareable(&queue[i]) {
			l.Queue = append(l.Queue, queue[i].ID)
		}
	}
	l.Mode = togetherMode(a.pl.Mode())
	if l.Mode == music.RoomRandom {
		order, _ := a.pl.PlayOrder()
		for _, i := range order {
			if i >= 0 && i < len(queue) && shareable(&queue[i]) {
				l.Shuffled = append(l.Shuffled, queue[i].ID)
			}
		}
	}
	return l
}

// localKey tells the lists of l apart, to share them only when changed.
func localKey(l together.Local) uint64 {
	h := fnv.New64a()
	put := func(id string) {
		h.Write([]byte(id))
		h.Write([]byte{0})
	}
	for _, id := range l.Queue {
		put(id)
	}
	h.Write([]byte(l.Mode))
	for _, id := range l.Shuffled {
		put(id)
	}
	return h.Sum64()
}

// togetherCreate opens a room that plays tr, or what plays when tr is nil,
// and copies its link to send. invite, if not "", is asked in at once.
func (a *app) togetherCreate(tr *music.Track, invite string) {
	t := &a.together
	if t.s == nil || t.busy != "" || t.in {
		return
	}
	if tr != nil && shareable(tr) {
		if cur := a.pl.Current(); cur == nil || cur.Ref() != tr.Ref() {
			a.pl.PlayNow(*tr)
		}
	}
	l := a.togetherLocal()
	if l.Song == "" {
		a.say("together", "这首歌不能一起听，换一首"+accountSourceName()+"上的歌试试")
		return
	}
	t.busy = "create"
	gen, s := t.gen, t.s
	go func() {
		room, err := s.Create(l)
		if err == nil && invite != "" {
			err = inviteToRoom(room.ID, invite)
		}
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if room.ID == "" {
				a.say("together", "没能建好房间，稍后再试")
				return
			}
			a.togetherEnter(room, false)
			if invite != "" {
				if err != nil {
					a.say("together", "邀请没发出去，可以复制链接发给对方")
					return
				}
				a.together.invited[invite] = true
				a.say("together", "已邀请，对方会在私信里收到")
				return
			}
			a.togetherCopyLink()
		})
	}()
	a.redraw()
}

func inviteToRoom(room, user string) error {
	group := accountExtensions().Together
	if group == nil {
		return music.ErrUnsupported
	}
	return group.Invite(context.Background(), room, user)
}

type roomInvite struct {
	gen              int
	room, user, song string
	link             string
	copy, done       bool
}

func (a *app) currentInvite(r *roomInvite) bool {
	t := &a.together
	return r != nil && t.in && t.invite == r && t.gen == r.gen && t.room.ID == r.room &&
		a.profile != nil && a.profile.ID == r.user && t.told.song == r.song
}

// A click while the link is loading shares the pending request.
func (a *app) togetherLink(copyNow bool) string {
	t := &a.together
	if !t.in || a.profile == nil || t.busy == "leave" {
		return ""
	}
	if r := t.invite; a.currentInvite(r) && !(copyNow && r.done && r.link == "") {
		if copyNow {
			if r.done {
				a.copyInvite(r.link)
			} else {
				r.copy = true
			}
		}
		return r.link
	}
	group := accountExtensions().Together
	if group == nil {
		return ""
	}
	r := &roomInvite{gen: t.gen, room: t.room.ID, user: a.profile.ID, song: t.told.song, copy: copyNow}
	t.invite = r
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		link, err := group.Link(ctx, r.room, r.user, r.song)
		a.post(func() { a.togetherLinkReady(r, link, err) })
	}()
	return ""
}

func (a *app) togetherLinkReady(r *roomInvite, link string, err error) {
	if !a.currentInvite(r) {
		if a.together.invite == r {
			a.together.invite = nil
		}
		return
	}
	r.done = true
	if err == nil {
		r.link = link
	}
	if r.copy {
		a.copyInvite(r.link)
	}
}

func (a *app) copyInvite(link string) {
	if link != "" && copyText(link) == nil {
		a.say("together", "邀请链接已复制，发给对方就能一起听")
	} else {
		a.say("together", "邀请链接复制失败，请稍后再试")
	}
}

func (a *app) togetherCopyLink() { a.togetherLink(true) }

// togetherInvite asks user in, by a private message from the source: into
// the room, opened for it when there is none.
func (a *app) togetherInvite(user string) {
	t := &a.together
	if t.invited[user] || t.busy != "" {
		return
	}
	if !t.in {
		a.togetherCreate(t.song, user)
		return
	}
	t.busy = "invite"
	gen, room := t.gen, t.room.ID
	go func() {
		err := inviteToRoom(room, user)
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			if err != nil {
				a.say("together", "邀请没发出去，可以复制链接发给对方")
				return
			}
			a.together.invited[user] = true
			a.say("together", "已邀请，对方会在私信里收到")
		})
	}()
}

// togetherJoin comes into the room a shared link asks the listener to.
func (a *app) togetherJoin(text string) {
	t := &a.together
	if t.s == nil || t.busy != "" || t.in {
		return
	}
	link := togetherCandidate(text)
	if link == "" {
		a.say("together", "请粘贴有效的一起听邀请链接")
		return
	}
	t.busy = "join"
	gen, s := t.gen, t.s
	go func() {
		room, err := s.Join(link)
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			a.together.busy = ""
			switch {
			case errors.Is(err, music.ErrMultiRoom):
				a.say("together", "这是多人房间的链接，Cloudy 只能加入两个人的一起听")
			case err != nil && room.ID == "":
				a.say("together", "加入失败：链接可能已经过期，请对方重新发一次")
			default:
				a.together.pasting, a.together.link, a.together.clip = false, "", ""
				a.togetherEnter(room, false)
				a.say("together", "已加入一起听，列表换成了房间里的")
			}
		})
	}()
	a.redraw()
}

var togetherURLs = regexp.MustCompile(`https?://[^\s"'<>，。]+`)
var togetherRoomID = regexp.MustCompile(`^[\w-]+$`)
var togetherInviterID = regexp.MustCompile(`^[1-9][0-9]*$`)
var togetherShortPath = regexp.MustCompile(`^/[\w-]+/?$`)

// Only an invitation may cross the clipboard boundary, never the surrounding text.
func togetherCandidate(text string) string {
	for _, raw := range togetherURLs.FindAllString(text, -1) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.User != nil {
			continue
		}
		u.Fragment = ""
		switch strings.ToLower(u.Host) {
		case "163cn.tv":
			if togetherShortPath.MatchString(u.Path) {
				u.RawQuery = ""
				return u.String()
			}
		case "st.music.163.com":
			path := strings.TrimSuffix(u.Path, "/")
			if path != "/listen-together/share" && path != "/listen-together/multishare" {
				continue
			}
			q := u.Query()
			if togetherRoomID.MatchString(q.Get("roomId")) && togetherInviterID.MatchString(q.Get("inviterId")) {
				u.RawQuery = url.Values{"roomId": {q.Get("roomId")}, "inviterId": {q.Get("inviterId")}}.Encode()
				return u.String()
			}
		}
	}
	return ""
}

// togetherLeave leaves the room, which ends it, and says how long the two
// listened.
func (a *app) togetherLeave() {
	t := &a.together
	if !t.in || t.busy == "leave" {
		return
	}
	t.busy = "leave"
	a.togetherStop()
	t.gen++
	gen, s := t.gen, t.s
	end := a.togetherTally(false)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		done := make(chan music.RoomTotals, 1)
		go func() {
			totals, _ := s.Leave(ctx)
			done <- totals
		}()
		var totals music.RoomTotals
		select {
		case totals = <-done:
		case <-ctx.Done():
		}
		expired := ctx.Err() != nil
		a.post(func() {
			if gen != a.together.gen {
				return
			}
			if expired {
				a.together.s = newTogetherSession(a.profile.ID)
			}
			a.together.busy = ""
			if totals.Seconds > 0 {
				end.songs = totals.Songs
				end.length = time.Duration(totals.Seconds) * time.Second
			}
			end.total = time.Duration(totals.AllSeconds) * time.Second
			a.togetherLeft(end)
		})
	}()
	a.redraw()
}

// togetherTally is what was heard together here, for when NetEase says
// nothing of it.
func (a *app) togetherTally(left bool) togetherEnd {
	t := &a.together
	e := togetherEnd{partner: a.togetherPartnerName(), left: left, songs: int64(t.songs)}
	if !t.since.IsZero() {
		e.length = time.Since(t.since)
	}
	return e
}

// togetherLeft is the room gone: the player here plays on by itself.
func (a *app) togetherLeft(end togetherEnd) {
	t := &a.together
	a.togetherStop()
	t.in, t.room, t.open, t.unstable = false, together.Room{}, false, false
	a.resumeAIDJAfterTogether()
	t.told, t.them = togetherTold{}, togetherTold{}
	t.toldTrack, t.opening, t.localOnly = nil, false, false
	t.invited = nil
	t.gen++
	if end.songs > 0 || end.length >= time.Minute {
		t.end, t.endOpen = end, true
	} else if end.left {
		a.say("together", end.partner+" 离开了，一起听已结束")
	} else {
		a.say("together", "已退出一起听")
	}
	a.redraw()
}

// togetherEnter takes the listener into room and starts keeping in step
// with it. quiet is for a room found again, as after a restart.
func (a *app) togetherEnter(room together.Room, quiet bool) {
	t := &a.together
	a.togetherStop()
	t.in, t.room, t.fresh, t.natural = true, room, true, false
	a.pauseAIDJForTogether()
	if t.invited == nil {
		t.invited = map[string]bool{}
	}
	if room.Connected {
		t.since, t.songs = time.Now(), 1
	}
	l := a.togetherLocal()
	now := time.Now()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: localKey(l)}
	t.toldTrack, t.opening, t.localOnly = a.pl.Current(), false, false
	t.them = t.told
	t.stop = make(chan struct{})
	t.behind, t.missed, t.waited = false, 0, false
	t.sent = make(chan togetherReport, 1)
	go a.togetherLoop(t.gen, t.s, t.stop, t.sent)
	if quiet {
		a.say("together", "一起听还在继续")
	}
	a.redraw()
}

// togetherLoop keeps the room alive and in step: it asks for its state
// every Delay, and tells it what the listener does here, in order.
func (a *app) togetherLoop(gen int, s *together.Session, stop <-chan struct{}, sent <-chan togetherReport) {
	for {
		select {
		case <-stop:
			return
		case r := <-sent:
			select {
			case <-stop:
				return
			default:
			}
			if r.merged {
				s.Missed()
			}
			s.Changed(r.l, r.seek)
			continue
		case <-time.After(s.Delay()):
		}
		local := make(chan together.Local, 1)
		// Every second: on the main thread, without redrawing the windows
		// for nothing (togetherPolled redraws what changed).
		a.onMain(func() {
			if gen == a.together.gen {
				local <- a.togetherForPoll()
			} else {
				local <- together.Local{}
			}
		})
		var l together.Local
		select {
		case <-stop:
			return
		case l = <-local:
		case <-time.After(5 * time.Second):
			continue
		}
		select {
		case <-stop:
			return
		default:
		}
		f, err := s.Poll(l)
		room, ok := s.Room()
		slow := s.Delay() > 2*time.Second
		a.onMain(func() { a.togetherPolled(gen, f, err, room, ok, slow) })
	}
}

// togetherForPoll keeps a local fallback out of the room's heartbeats,
// even if the player has not announced that it has opened yet.
func (a *app) togetherForPoll() together.Local {
	t := &a.together
	if t.localOnly || t.behind || (a.pl.SkippedUnplayable() && a.pl.Current() != t.toldTrack) {
		return together.Local{Song: t.them.song, Playing: t.them.playing, Position: t.them.posAt(time.Now())}
	}
	return a.togetherLocal()
}

// togetherPolled takes what the room said.
func (a *app) togetherPolled(gen int, f *together.Follow, err error, room together.Room, ok, slow bool) {
	t := &a.together
	if gen != t.gen || !t.in {
		return
	}
	if errors.Is(err, together.ErrEnded) || !ok {
		// Not ok: telling it something, the session found the room gone.
		a.togetherLeft(a.togetherTally(true))
		return
	}
	changed := t.unstable != slow || ok && !sameRoom(t.room, room)
	t.unstable = slow
	if ok {
		was := t.room.Connected
		name := a.togetherPartnerName()
		t.room = room
		switch {
		case room.Connected && !was:
			t.since, t.songs = time.Now(), 1
			a.say("together", a.togetherPartnerName()+" 加入了，现在一起听")
		case !room.Connected && was:
			a.say("together", name+" 离开了，等对方回来")
		}
	}
	if f != nil {
		a.togetherFollow(gen, f, t.fresh)
		t.fresh = false
	}
	if changed {
		a.redraw()
	}
}

// onMain runs fn on the main thread, redrawing nothing: without a window,
// as in tests, it drops fn.
func (a *app) onMain(fn func()) {
	if a.win != nil {
		mygo.RunOnMain(fn)
	}
}

// sameRoom reports whether a and b show the same: the members and whether
// the other has come in.
func sameRoom(a, b together.Room) bool {
	if a.ID != b.ID || a.Connected != b.Connected || len(a.Members) != len(b.Members) {
		return false
	}
	for i := range a.Members {
		if a.Members[i] != b.Members[i] {
			return false
		}
	}
	return true
}

// togetherFollow does what the room asks of the player here: plays its
// list, and its song where the other member is. The tracks of the list
// not in the queue are asked of the room's source first.
func (a *app) togetherFollow(gen int, f *together.Follow, fresh bool) {
	t := &a.together
	t.follows++
	if f.Queue != nil {
		known := map[string]music.Track{}
		for _, tr := range a.pl.Queue() {
			if shareable(&tr) {
				known[tr.ID] = tr
			}
		}
		var missing []string
		for _, id := range append(append([]string(nil), f.Queue...), f.Song) {
			if _, ok := known[id]; !ok && id != "" {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			t.behind, t.ahead = true, f
			if f.Command {
				t.them = togetherTold{song: f.Song, playing: f.Playing, pos: f.Position, at: time.Now()}
			}
			t.loads++
			follow, load, asked := t.follows, t.loads, time.Now()
			go func() {
				tracks, err := roomDetails(accountSource(), missing)
				a.post(func() { a.togetherLoaded(gen, load, follow, f, known, tracks, err, fresh, asked) })
			}()
			return
		}
		a.togetherPlay(f, known, fresh)
		return
	}
	a.togetherPlay(f, nil, fresh)
}

// roomDetails is sourceDetails; tests replace it.
var roomDetails = sourceDetails

// togetherLoaded plays the room's list, tracks of it now loaded. Where that
// failed, or the room asked for more meanwhile, the whole room is asked for
// again; where the listener picked a song meanwhile, theirs stays.
func (a *app) togetherLoaded(gen, load, follow int, f *together.Follow, known map[string]music.Track, tracks []music.Track, err error, fresh bool, asked time.Time) {
	t := &a.together
	if gen != t.gen || !t.behind {
		return
	}
	if load != t.loads {
		t.fresh = t.fresh || fresh
		return // a later one is on its way
	}
	if err != nil && len(tracks) == 0 {
		if t.missed++; t.missed == 1 {
			a.say("together", "房间里的歌没能载入，稍后会再试")
		}
		t.fresh = t.fresh || fresh
		wait := min(5*time.Second<<min(t.missed-1, 4), time.Minute)
		time.AfterFunc(wait, func() {
			a.post(func() {
				if gen == t.gen && t.behind {
					a.togetherAgain()
				}
			})
		})
		return
	}
	t.missed = 0
	if follow != t.follows {
		t.fresh = t.fresh || fresh
		a.togetherAgain()
		return
	}
	for _, tr := range tracks {
		known[tr.ID] = tr
	}
	if f.Command && f.Playing {
		f.Position += time.Since(asked)
	}
	a.togetherPlay(f, known, fresh)
}

// togetherAgain has the room handed over whole at the next poll. A poll
// under way holds the session, so it is not waited for here.
func (a *app) togetherAgain() {
	if s := a.together.s; s != nil {
		go s.Again()
	}
}

// togetherWaits reports whether the room's list is to wait for the song to
// play in it: it has not the one playing here, and comes with no other. The
// other member going to a song of another list tells the room of the list
// first, and of the song a moment after; the room is asked again, once.
func (a *app) togetherWaits(f *together.Follow, known map[string]music.Track, playing *music.Track) bool {
	t := &a.together
	id := roomSong(playing)
	_, theirs := known[f.Song]
	if t.waited || id == "" || f.Command && theirs || slices.Contains(f.Queue, id) {
		t.waited = false
		return false
	}
	t.waited, t.behind, t.ahead = true, true, nil
	if f.Command {
		t.them = togetherTold{song: f.Song, playing: f.Playing, pos: f.Position, at: time.Now()}
	}
	a.togetherAgain()
	return true
}

// togetherPlay does f, with the tracks of its list known.
func (a *app) togetherPlay(f *together.Follow, known map[string]music.Track, fresh bool) {
	t := &a.together
	prev := a.pl.Current()
	if f.Queue != nil {
		if a.togetherWaits(f, known, prev) {
			t.fresh = t.fresh || fresh
			return
		}
		t.behind = false
	}
	t.applying = true
	defer func() { t.applying = false }()
	now := time.Now()
	wasOpening := t.opening && prev == t.toldTrack
	prevSongID := roomSong(prev)
	name := a.togetherPartnerName()
	said := ""
	shared, sharedCommand := false, false
	if f.Queue != nil {
		tracks := make([]music.Track, 0, len(f.Queue))
		index := map[string]int{}
		for _, id := range f.Queue {
			if tr, ok := known[id]; ok {
				if _, dup := index[id]; !dup {
					index[id] = len(tracks)
					tracks = append(tracks, tr)
				}
			}
		}
		listed := len(tracks)
		if f.Command {
			if _, ok := index[f.Song]; !ok {
				if tr, ok := known[f.Song]; ok {
					index[f.Song] = len(tracks)
					tracks = append(tracks, tr)
				}
			}
		}
		if len(tracks) > 0 {
			start, from, play := 0, a.pl.Position(), a.pl.Playing()
			if f.Command {
				start, sharedCommand = index[f.Song]
			}
			if sharedCommand {
				from, play = f.Position, f.Playing
			} else if i, ok := index[prevSongID]; ok {
				// The list is the room's even when the song asked for is
				// not known here: the song playing goes on in it.
				start = i
			} else if prevSongID != "" {
				start = len(tracks) // or after it, as none of it was asked for
				tracks = append(tracks, *prev)
			} else {
				from = 0 // of something else
			}
			var order []int
			if f.Mode == music.RoomRandom {
				for _, id := range f.Shuffled {
					if i, ok := index[id]; ok {
						order = append(order, i)
					}
				}
				for i := listed; i < len(tracks); i++ {
					order = append(order, i)
				}
			}
			a.pl.Share(tracks, order, playerMode(f.Mode), start, from, play)
			shared = true
		}
	}
	if f.Command {
		cur := a.pl.Current()
		if !sharedCommand && roomSong(cur) != f.Song {
			for i, tr := range a.pl.Queue() {
				if roomSong(&tr) == f.Song {
					a.pl.Go(i, f.Position, f.Playing)
					break
				}
			}
			cur = a.pl.Current()
		}
		t.them = togetherTold{song: f.Song, playing: f.Playing, pos: f.Position, at: now}
		t.localOnly = roomSong(cur) != f.Song
		if t.localOnly && cur == prev && !shared {
			// The command named a song missing from the local queue.
			// Keep told where the player was, and show the room's song in them.
			a.redraw()
			return
		}
		t.natural = false
		switch {
		case t.localOnly:
			// The requested song was selected but immediately skipped.
		case prevSongID != f.Song:
			said = name + " 切到了《" + cur.Name + "》"
			t.songs++
		default:
			if a.pl.Playing() != f.Playing {
				a.pl.SetPlaying(f.Playing)
				said = name + " 暂停了"
				if f.Playing {
					said = name + " 继续播放"
				}
			}
			if d := a.pl.Position() - f.Position; !a.pl.Loading() && (d > 2*time.Second || d < -2*time.Second) {
				a.pl.Seek(f.Position)
				if said == "" {
					said = name + " 跳到了 " + clock(f.Position)
				}
			}
		}
	}
	l := a.togetherLocal()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: localKey(l)}
	t.toldTrack = a.pl.Current()
	if t.toldTrack != prev && a.pl.SkippedUnplayable() {
		t.localOnly = true
	}
	t.opening = a.pl.Loading() && (f.Command || wasOpening || t.toldTrack != prev)
	if said != "" && !fresh {
		a.say("together", said)
	}
	a.redraw()
}

// togetherNoteLocal tells the room what the listener just did here, as the
// player says something changed: another song, play or pause, a seek, or
// another list. What the room asked for is what it was told already.
func (a *app) togetherNoteLocal() {
	t := &a.together
	if !t.in || t.sent == nil || t.applying {
		return
	}
	l := a.togetherLocal()
	now := time.Now()
	key := localKey(l)
	cur := a.pl.Current()
	state := togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: now, list: key}
	if cur != t.toldTrack {
		t.opening = false
	}
	if (cur != t.toldTrack && a.pl.SkippedUnplayable()) || (t.localOnly && t.natural) {
		// Keep the room where it is while local playback moves on by itself.
		t.told, t.toldTrack = state, cur
		t.natural, t.opening, t.localOnly = false, a.pl.Loading(), true
		return
	}
	if t.opening && !a.pl.Loading() {
		t.opening = false
		if key == t.told.list && (l.Playing == t.told.playing || a.pl.Err() != "") {
			// Opening can clamp the seek, spend time buffering, or fail
			// and pause. Adopt that local state without telling the room:
			// a load that failed here is not the listener pausing, so
			// until they act, the heartbeats keep giving the room its own
			// state (togetherForPoll) rather than pause it for both.
			t.localOnly = t.localOnly || l.Playing != t.told.playing
			t.told = state
			return
		}
	}
	seek := false
	switch {
	case l.Song != t.told.song, l.Playing != t.told.playing, key != t.told.list:
	case l.Song != "" && !a.pl.Loading():
		d := l.Position - t.told.posAt(now)
		if d > 2500*time.Millisecond || d < -2500*time.Millisecond {
			seek = true
			break
		}
		return
	default:
		return
	}
	if l.Song != t.told.song && l.Song != "" {
		if t.room.Connected {
			t.songs++
		}
		if t.natural && a.profile != nil && !together.Leads(t.room, a.profile.ID) {
			// The song before ended by itself: the leader tells the
			// room to go on, and this follows it.
			t.natural = false
			t.told, t.toldTrack = state, cur
			return
		}
	}
	if f := t.ahead; t.behind && f != nil && cur == t.toldTrack && l.Song != "" && l.Song == t.them.song && slices.Contains(f.Queue, l.Song) && !t.natural && !t.localOnly {
		// The room plays this song too, and only its list is on its way:
		// what is done to the song is told, in that list, and stays as the
		// list comes.
		l.Queue, l.Shuffled, l.Mode = f.Queue, f.Shuffled, f.Mode
		f.Command = false
	} else if t.behind {
		if cur == t.toldTrack || l.Song == "" || t.natural {
			// What plays here is not the room's yet: pausing it, or its
			// going on, is nothing to the room.
			t.told, t.toldTrack, t.natural = state, cur, false
			return
		}
		// Another song picked: it is the room's from here on.
		t.behind = false
		t.follows++
	}
	t.natural, t.localOnly = false, false
	t.told, t.toldTrack = state, cur
	if l.Song != "" {
		t.them = t.told
	}
	// Only the latest is waited to be told, all there is to know: a list of
	// them, full while the room was slow, dropped the last.
	r := togetherReport{l: l, seek: seek}
	select {
	case old := <-t.sent:
		r.seek, r.merged = r.seek || old.seek, true
	default:
	}
	t.sent <- r
}

// togetherCrossfade is how long songs fade into each other: not at all in a
// room, where the two would change songs at different times.
func (a *app) togetherCrossfade() time.Duration {
	if a.together.in {
		return 0
	}
	return a.crossfade()
}

// openTogether opens the panel of 一起听, to start from tr if not in a room.
func (a *app) openTogether(tr *music.Track) {
	t := &a.together
	if a.profile == nil {
		a.toast = "登录后才能一起听"
		a.openLogin()
		return
	}
	if t.s == nil {
		return
	}
	t.open, t.song, t.pasting, t.link = true, tr, false, ""
	t.clip = ""
	if !t.in {
		if d, err := mygo.Clipboard.ReadFormat(transfer.Text); err == nil {
			t.clip = togetherCandidate(string(d))
		}
	}
	a.loadTogetherFriends()
	a.redraw()
}

// loadTogetherFriends asks for those the listener has private messages
// with, to invite: NetEase has no list of friends to ask for.
func (a *app) loadTogetherFriends() {
	t := &a.together
	if t.asked || a.profile == nil {
		return
	}
	t.asked = true
	if len(a.dm.contacts) > 0 {
		t.friends = friendsOf(a.dm.contacts)
		return
	}
	if accountExtensions().Messages == nil {
		return
	}
	gen, client := t.gen, newPrivateMessageBackend()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		page, err := client.Conversations(ctx, 0)
		if err != nil {
			return
		}
		a.post(func() {
			if gen == a.together.gen {
				a.together.friends = friendsOf(page.Items)
			}
		})
	}()
}

// friendsOf is the people of conversations, the latest first, up to four,
// without system accounts.
func friendsOf(convs []music.Conversation) []music.User {
	var out []music.User
	for _, c := range convs {
		u := c.User
		if u.Name == "" || u.ID == "" || u.System {
			continue
		}
		out = append(out, u)
		if len(out) == 4 {
			break
		}
	}
	return out
}

// togetherSmart reports whether songs go into each other by how they end
// and begin: not in a room, where skipping a song's silence would put the
// two out of step.
func (a *app) togetherSmart() bool { return !a.together.in && a.smartTransition() }
