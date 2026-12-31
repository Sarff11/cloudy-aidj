// Package together keeps a player in step with a 一起听 room of a source's
// Together group: what the listener does here goes to the room, and what
// the other member does comes back as what to play. It knows nothing of the
// player itself: the app tells it what plays (Local) and does what it
// answers (Follow).
//
// The room pushes nothing to a third party (NetEase's does not). The app
// calls Poll every Delay, which asks for the room's state, now and then for
// its members, and keeps it alive with heartbeats at the pace the room
// asks for.
package together

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Local is what plays here, of what can be shared: the room's source's
// songs, not local files or podcasts. IDs are the source's.
type Local struct {
	Song     string // "" when what plays cannot be shared, or nothing does
	Playing  bool
	Position time.Duration
	Queue    []string // the songs to share, in listed order
	Shuffled []string // in the order they play, when Mode is random
	Mode     string   // music.RoomOrderLoop, RoomSingleLoop or RoomRandom
}

// Follow is what the room asks of the player here.
type Follow struct {
	// Queue, when not nil, is the room's list to play from now on, with
	// Shuffled its order when Mode is random.
	Queue    []string
	Shuffled []string
	Mode     string
	// With Command set: play Song from Position, playing or paused.
	Command  bool
	Song     string
	Playing  bool
	Position time.Duration
}

// Room is the room the listener is in.
type Room struct {
	ID        string
	Creator   string
	Members   []music.User
	Connected bool // somebody else has come in
}

// ErrEnded is the room being gone: ended by the other member, lapsed, or
// left from another device. The session is then in no room.
var ErrEnded = errors.New("together: the room has ended")

// ErrInRoom is the account being in another room already.
var ErrInRoom = errors.New("together: already in a room")

const (
	pollEvery   = time.Second
	statusEvery = 5 * time.Second
	beatEvery   = 30 * time.Second // until the room says otherwise
	echoWait    = 10 * time.Second // how long our own command may take to show
	maxDelay    = 30 * time.Second
	// apart is how far from each other the room and the player here may be
	// before the room is told where it is, and maxTries how often it is told
	// something it refuses.
	apart    = 2500 * time.Millisecond
	maxTries = 5
)

// Session is the listener's part in one room at a time. Its methods may be
// called from any goroutine; they wait for each other.
type Session struct {
	api music.Together
	me  string
	now func() time.Time

	mu       sync.Mutex
	room     Room
	full     bool  // the next Poll hands over the whole room
	seq      int64 // the last clientSeq sent
	sentMax  int64 // the highest clientSeq sent this session
	newest   int64 // the newest serverSeq taken
	awaiting *echo
	owed     *owed
	missed   bool // the room was not told all the listener did
	listKey  string
	versions []music.RoomVersion
	last     struct {
		song    string
		playing bool
		pos     time.Duration // at, by this machine's clock
		at      time.Time
	}
	skew       time.Duration // the room's clock less this machine's
	beat       time.Duration
	nextBeat   time.Time
	nextStatus time.Time
	failures   int
}

// echo is a command sent and not yet seen back in the room.
type echo struct {
	seq int64
	at  time.Time
}

// owed is what the listener did last where telling the room failed. The next
// Poll tells it, unless the other member did something meanwhile.
type owed struct {
	l    Local
	seek bool
	at   time.Time
	seq  int64 // the clientSeq it was sent with, 0 when it did not get to that
	// tries is how often it was told again, in vain.
	tries int
}

// New starts a session for the account me of api's source, in no room.
// now is the clock, time.Now outside tests.
func New(api music.Together, me string, now func() time.Time) *Session {
	return &Session{api: api, me: me, now: now}
}

// Room is the room the listener is in, and whether there is one.
func (s *Session) Room() (Room, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.room
	r.Members = slices.Clone(r.Members)
	return r, r.ID != ""
}

// Leader reports whether the player here moves on when a song ends by
// itself: the creator's does, or, the creator gone, the lowest id's. The
// other waits for the room, so the two do not each skip a song.
func (s *Session) Leader() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return true
	}
	return Leads(s.room, s.me)
}

// Leads reports whether me moves r on when a song ends by itself: the
// creator, or, the creator gone, the member of the lowest id.
func Leads(r Room, me string) bool {
	lowest := me
	for _, m := range r.Members {
		if m.ID == r.Creator {
			return r.Creator == me
		}
		if lower(m.ID, lowest) {
			lowest = m.ID
		}
	}
	return lowest == me
}

// lower reports whether id a is below b, as numbers when both are.
func lower(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// Delay is how long to wait before the next Poll: a second, longer after
// failures.
func (s *Session) Delay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := pollEvery
	for i := 0; i < s.failures && d < maxDelay; i++ {
		d *= 2
	}
	return min(d, maxDelay)
}

// Restore finds the room the account is in already, as after a restart,
// and reports whether there is one. The next Poll hands it over whole.
func (s *Session) Restore() (Room, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.api.Status(context.Background())
	if err != nil || st.Room == nil || st.Room.ID == "" {
		return Room{}, false, err
	}
	s.attach(*st.Room, st.Status)
	s.full = true
	return s.room, true, nil
}

// Create opens a room with the listener in it, sharing l. A room the
// account is in already is taken up instead.
func (s *Session) Create(l Local) (Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.room, ErrInRoom
	}
	st, err := s.api.Status(context.Background())
	if err != nil {
		return Room{}, err
	}
	if st.Room != nil && st.Room.ID != "" {
		s.attach(*st.Room, st.Status)
		s.full = true
		return s.room, nil
	}
	r, err := s.api.Create(context.Background())
	if err != nil {
		return Room{}, err
	}
	s.attach(r, "")
	// A heartbeat at once: a room nobody beats for is not one others join.
	if l.Song != "" {
		s.heartbeat(l.Song, l.Playing, l.Position)
		if err := s.share(l); err != nil {
			return s.room, err
		}
		if err := s.send(music.RoomGoto, l); err != nil {
			return s.room, err
		}
	}
	return s.room, nil
}

// Join comes into the room a shared link asks the listener to. The next
// Poll hands the room over whole.
func (s *Session) Join(link string) (Room, error) {
	inv, err := s.api.Parse(context.Background(), link)
	if err != nil {
		return Room{}, err
	}
	id := inv.Room
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID != "" {
		return s.room, ErrInRoom
	}
	st, err := s.api.Status(context.Background())
	if err != nil {
		return Room{}, err
	}
	if st.Room != nil && st.Room.ID != "" && st.Room.ID != id {
		return Room{}, ErrInRoom
	}
	var r music.Room
	status := st.Status
	if st.Room != nil {
		r = *st.Room
	} else {
		if r, err = s.api.Accept(context.Background(), id, inv.Inviter); err != nil {
			return Room{}, err
		}
		if r.ID == "" {
			r.ID = id
		}
		status = "CONNECTED" // the inviter is in it
	}
	s.attach(r, status)
	s.full = true
	return s.room, nil
}

// Leave leaves the room, which may end it, and returns what the room counted
// of it. The session is in no room after, whatever the room answers.
func (s *Session) Leave(ctx context.Context) (music.RoomTotals, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return music.RoomTotals{}, nil
	}
	id := s.room.ID
	s.reset()
	return s.api.End(ctx, id)
}

// Forget drops the room here without telling the room, as when the account
// signs out.
func (s *Session) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reset()
}

// Changed tells the room what the listener just did here, l being what
// plays after: another song, play or pause, a seek (seek true), or a change
// to what is queued. Changes the room asked for (Follow) are not to be
// told back.
func (s *Session) Changed(l Local, seek bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed(l, seek)
}

// Missed says that the listener did something before what Changed is told
// next, which the room is not told: with the two undoing each other, as
// pausing and playing on, it would seem that nothing changed.
func (s *Session) Missed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.missed = s.room.ID != ""
}

func (s *Session) changed(l Local, seek bool) error {
	if s.room.ID == "" {
		return nil
	}
	s.missed = s.missed || s.owed != nil
	s.owed = nil
	before := s.seq
	err := s.tell(l, seek)
	if err == nil {
		s.missed = false
	} else if s.room.ID != "" {
		s.owed = &owed{l: l, seek: seek, at: s.now()}
		if s.seq != before {
			s.owed.seq = s.seq
		}
	}
	return err
}

// tell sends what changed with l.
func (s *Session) tell(l Local, seek bool) error {
	if l.Song == "" {
		// Something that cannot be shared: the room pauses on the last song.
		if s.last.song != "" && s.last.playing {
			return s.fail(s.send(music.RoomPause, Local{Song: s.last.song, Position: s.lastPos()}))
		}
		return nil
	}
	if err := s.share(l); err != nil {
		return s.fail(err)
	}
	kind := ""
	switch {
	case l.Song != s.last.song:
		kind = music.RoomGoto
	case seek:
		kind = music.RoomProgress
	case l.Playing != s.last.playing:
		kind = music.RoomPause
		if l.Playing {
			kind = music.RoomPlay
		}
	case s.missed:
		if d := l.Position - s.lastPos(); d > apart || d < -apart {
			kind = music.RoomProgress
		}
	}
	if kind == "" {
		return nil
	}
	if err := s.send(kind, l); err != nil {
		return s.fail(err)
	}
	s.heartbeat(l.Song, l.Playing, l.Position)
	return nil
}

// Poll asks for the room and returns what the player here is to do, nil
// for nothing. l is what plays here, for the heartbeat. ErrEnded is the
// room gone; other errors are passing, and lengthen Delay.
func (s *Session) Poll(l Local) (*Follow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.room.ID == "" {
		return nil, nil
	}
	now := s.now()
	if !now.Before(s.nextStatus) {
		st, err := s.api.Status(context.Background())
		if err != nil {
			return nil, s.fail(err)
		}
		if st.Room == nil || st.Room.ID != s.room.ID {
			s.reset()
			return nil, ErrEnded
		}
		s.attach(*st.Room, st.Status)
		s.nextStatus = now.Add(statusEvery)
	}
	snap, err := s.api.Sync(context.Background(), s.room.ID)
	if err != nil {
		return nil, s.fail(err)
	}
	f, c := s.take(snap, now)
	var untold error
	if s.owed != nil {
		if untold = s.repay(f, snap.Command, now); errors.Is(untold, ErrEnded) {
			return nil, untold
		}
	}
	if !now.Before(s.nextBeat) {
		song, playing, pos := l.Song, l.Playing, l.Position
		if song == "" || s.owed != nil {
			// Not what plays here, which the room knows nothing of.
			song, playing, pos = s.last.song, false, s.lastPos()
		}
		if c != nil {
			song, playing, pos = f.Song, f.Playing, position(*c, now.Add(s.skew))
		}
		if song != "" {
			// Before the position is worked out: it learns the room's clock.
			s.heartbeat(song, playing, pos)
		}
	}
	if c != nil {
		f.Position = position(*c, s.now().Add(s.skew))
		s.remember(f.Song, f.Playing, f.Position)
	}
	s.failures = 0
	if untold != nil {
		s.failures = 1 // the room answers: it is only what was done here it refuses
	}
	if f != nil {
		return f, nil // handed over once: not lost with what went untold
	}
	return nil, untold
}

// repay tells the room what it was not told, once f, what is new in it, is
// known. A command of the other member's goes before; a list of theirs is
// what the listener's song then plays in, here as well. What the room goes
// on refusing is let go.
func (s *Session) repay(f *Follow, c *music.RoomCommand, now time.Time) error {
	o := *s.owed
	switch {
	case f != nil && f.Command:
		s.owed = nil
		return nil
	case o.seq != 0 && c != nil && c.User == s.me && c.ClientSeq == o.seq:
		// It had arrived, and only the answer was lost.
		s.owed = nil
		s.remember(c.Song, c.Playing, position(*c, now.Add(s.skew)))
		return nil
	}
	theirs := f != nil && f.Queue != nil
	if theirs {
		o.l.Queue, o.l.Shuffled, o.l.Mode = f.Queue, f.Shuffled, f.Mode
		if song := o.l.Song; song != "" && !slices.Contains(f.Queue, song) {
			o.l.Queue = append(slices.Clone(f.Queue), song)
			if f.Shuffled != nil {
				o.l.Shuffled = append(slices.Clone(f.Shuffled), song)
			}
		}
	}
	if o.l.Playing {
		o.l.Position += now.Sub(o.at)
	}
	err := s.changed(o.l, o.seek)
	switch {
	case err == nil && theirs:
		f.Queue, f.Shuffled = o.l.Queue, o.l.Shuffled
	case err != nil && s.owed != nil:
		if s.owed.tries = o.tries + 1; s.owed.tries >= maxTries {
			s.owed, s.missed = nil, true
		}
	}
	return err
}

// Again has the next Poll hand over the whole room, as the first does: the
// player here could not do what the last asked.
func (s *Session) Again() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.full = s.room.ID != ""
}

// take reads the room's state and returns what is new in it for the
// player here, with the command to follow, if any, for its position.
func (s *Session) take(snap music.RoomSnapshot, now time.Time) (*Follow, *music.RoomCommand) {
	var f Follow
	full := s.full
	s.full = false
	if l := snap.List; l != nil {
		s.versions = l.Versions
		display, random := l.Display, l.Random
		key := listKey(display, random, l.Mode)
		if o := s.owed; o != nil && !full && key == listKey(o.l.list()) {
			s.listKey = key // it had arrived, and only the answer was lost
		}
		if key != s.listKey || full {
			s.listKey = key
			f.Queue, f.Mode = display, l.Mode
			if f.Queue == nil {
				f.Queue = []string{}
			}
			if l.Mode == music.RoomRandom {
				f.Shuffled = random
			}
		}
	}
	var cmd *music.RoomCommand
	if c := snap.Command; c != nil && c.Song != "" {
		if s.follows(*c, now, full) {
			f.Command = true
			f.Song = c.Song
			f.Playing = c.Playing
			cmd = c
		}
	}
	if f.Queue == nil && !f.Command {
		return nil, nil
	}
	return &f, cmd
}

// follows reports whether the player here is to do what c says.
func (s *Session) follows(c music.RoomCommand, now time.Time, full bool) bool {
	mine := c.User == s.me && c.ClientSeq <= s.sentMax && s.sentMax > 0
	if c.User == s.me {
		s.seq = max(s.seq, c.ClientSeq)
	}
	if s.awaiting != nil {
		switch {
		case mine && c.ClientSeq >= s.awaiting.seq:
			// Our own, back: what plays here is it already.
			s.awaiting = nil
			s.newest = max(s.newest, c.ServerSeq)
			return false
		case !mine && c.ServerSeq > s.newest:
			// The other member did something after.
			s.awaiting = nil
		case now.Sub(s.awaiting.at) < echoWait:
			// A state from before ours took: it would undo ours here.
			return false
		default:
			s.awaiting = nil
		}
	}
	if full {
		s.newest = max(s.newest, c.ServerSeq)
		return true
	}
	if c.ServerSeq == 0 || c.ServerSeq <= s.newest {
		// The command a room starts with, or one taken already.
		return false
	}
	s.newest = c.ServerSeq
	return !mine
}

// list is l's queue as the room has it.
func (l Local) list() (queue, random []string, mode string) {
	queue = l.Queue
	if !slices.Contains(queue, l.Song) {
		queue = append(slices.Clone(queue), l.Song)
	}
	random = l.Shuffled
	if l.Mode != music.RoomRandom || random == nil {
		random = queue
	}
	return queue, random, cmp.Or(l.Mode, music.RoomOrderLoop)
}

// share puts l's queue in the room when it is not what the room has.
func (s *Session) share(l Local) error {
	queue, random, mode := l.list()
	key := listKey(queue, random, mode)
	if key == s.listKey {
		return nil
	}
	versions := make([]music.RoomVersion, 0, len(s.versions)+1)
	own := int64(0)
	for _, v := range s.versions {
		if v.User == s.me {
			own = v.Version
		} else {
			versions = append(versions, v)
		}
	}
	versions = append(versions, music.RoomVersion{User: s.me, Version: own + 1})
	list := music.RoomList{Display: queue, Random: random, Mode: mode, Versions: versions}
	if err := s.api.Replace(context.Background(), s.room.ID, list); err != nil {
		return err
	}
	s.versions, s.listKey = versions, key
	return nil
}

// send sends one command of l, and waits for it to come back.
func (s *Session) send(kind string, l Local) error {
	s.seq++
	r := music.RoomReport{Type: kind, Former: s.last.song, Song: l.Song,
		Playing: l.Playing, Progress: l.Position.Milliseconds(), Seq: s.seq}
	// Also where the answer is lost: the room may have it, and seen there
	// it is the listener's own, not to be followed.
	s.sentMax = max(s.sentMax, s.seq)
	if err := s.api.Send(context.Background(), s.room.ID, r); err != nil {
		return err
	}
	s.awaiting = &echo{seq: s.seq, at: s.now()}
	s.remember(l.Song, l.Playing, l.Position)
	return nil
}

// remember takes song at pos, playing or not, as what plays in the room.
func (s *Session) remember(song string, playing bool, pos time.Duration) {
	s.last.song, s.last.playing, s.last.pos, s.last.at = song, playing, pos, s.now()
}

// lastPos is where the room's song is now, as far as the session knows.
func (s *Session) lastPos() time.Duration {
	if !s.last.playing {
		return s.last.pos
	}
	return s.last.pos + s.now().Sub(s.last.at)
}

// heartbeat tells the room what plays here, and learns the room's pace and
// clock from its answer. A failed one is tried again at the next Poll.
func (s *Session) heartbeat(song string, playing bool, pos time.Duration) {
	sent := s.now()
	b, err := s.api.Heartbeat(context.Background(), s.room.ID, song, playing, pos.Milliseconds())
	if err != nil {
		return
	}
	got := s.now()
	if b.Next > 0 {
		s.beat = min(max(time.Duration(b.Next)*time.Millisecond, 5*time.Second), time.Minute)
	}
	if b.Server != 0 {
		s.skew = time.UnixMilli(b.Server).Sub(sent.Add(got.Sub(sent) / 2))
	}
	s.nextBeat = got.Add(s.beat)
}

// attach takes r as the room the listener is in.
func (s *Session) attach(r music.Room, status string) {
	if r.ID != s.room.ID {
		s.reset()
		s.room.ID = r.ID
	}
	s.room.Creator = r.Creator
	if r.Users != nil {
		s.room.Members = r.Users
	}
	if status != "" {
		s.room.Connected = status == "CONNECTED"
	}
	if s.beat == 0 {
		s.beat = beatEvery
	}
}

// reset puts the session in no room.
func (s *Session) reset() {
	s.room, s.full = Room{}, false
	s.seq, s.sentMax, s.newest, s.awaiting, s.owed, s.missed = 0, 0, 0, nil, nil, false
	s.listKey, s.versions = "", nil
	s.last.song, s.last.playing, s.last.pos, s.last.at = "", false, 0, time.Time{}
	s.skew, s.beat, s.nextBeat, s.nextStatus, s.failures = 0, 0, time.Time{}, time.Time{}, 0
}

// fail counts err as a failed call; a room the source says is gone ends
// here.
func (s *Session) fail(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, music.ErrRoomEnded) {
		s.reset()
		return ErrEnded
	}
	s.failures++
	return err
}

// position is where c's song is at serverNow, by the room's clock: its
// serverSeq is when the room took it, and a playing song has run on since.
func position(c music.RoomCommand, serverNow time.Time) time.Duration {
	pos := time.Duration(max(c.Progress, 0)) * time.Millisecond
	if c.Playing && c.ServerSeq > 0 {
		if since := serverNow.Sub(time.UnixMilli(c.ServerSeq)); since > 0 && since < 10*time.Minute {
			pos += since
		}
	}
	return pos
}

// listKey is what tells one room list from another. Out of random play the
// shuffled order means nothing, and the room sends none back.
func listKey(display, random []string, mode string) string {
	var b strings.Builder
	b.WriteString(mode)
	write := func(list []string) {
		b.WriteByte('|')
		for _, id := range list {
			b.WriteString(id)
			b.WriteByte(',')
		}
	}
	write(display)
	if mode == music.RoomRandom {
		write(random)
	}
	return b.String()
}

// String shows the room for logs.
func (r Room) String() string {
	return fmt.Sprintf("room %s creator %s members %d connected %v", r.ID, r.Creator, len(r.Members), r.Connected)
}
