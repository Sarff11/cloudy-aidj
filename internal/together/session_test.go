package together

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

const (
	me    = "100"
	other = "200"
	room  = "abc_1"
)

// fake answers as a room would, and keeps what was sent to it.
type fake struct {
	clock   *clock
	status  music.RoomState
	snap    music.RoomSnapshot
	syncErr error
	// sendErr and replaceErr fail Send and Replace; the room has what was
	// sent all the same with takes.
	sendErr, replaceErr error
	takes               bool
	beat                music.RoomBeat
	sent                []music.RoomReport
	replaced            [][]string
	versions            [][]music.RoomVersion
	modes               []string
	beats               []string
	accepted            []string
	ended               []string
}

func (f *fake) Status(context.Context) (music.RoomState, error) { return f.status, nil }
func (f *fake) Create(context.Context) (music.Room, error) {
	r := music.Room{ID: room, Creator: me, Users: []music.User{{ID: me}}}
	f.status = music.RoomState{Room: &r, Status: "NOT_CONNECTED"}
	return r, nil
}

// Parse reads the links of link.
func (f *fake) Parse(_ context.Context, text string) (music.Invitation, error) {
	_, rest, ok := strings.Cut(text, "room://")
	id, inviter, _ := strings.Cut(rest, "/")
	if !ok || id == "" || inviter == "" {
		return music.Invitation{}, errors.New("no room")
	}
	return music.Invitation{Room: id, Inviter: inviter}, nil
}
func (f *fake) Link(context.Context, string, string, string) (string, error) { return "", nil }
func (f *fake) Check(context.Context, string) (music.RoomCheck, error)       { return music.RoomCheck{}, nil }
func (f *fake) Invite(context.Context, string, string) error                 { return nil }
func (f *fake) Accept(_ context.Context, id, inviter string) (music.Room, error) {
	f.accepted = append(f.accepted, id)
	r := music.Room{ID: id, Creator: inviter, Users: []music.User{{ID: inviter}, {ID: me}}}
	f.status = music.RoomState{Room: &r, Status: "CONNECTED"}
	return r, nil
}
func (f *fake) Sync(context.Context, string) (music.RoomSnapshot, error) { return f.snap, f.syncErr }
func (f *fake) Heartbeat(_ context.Context, _ string, song string, _ bool, _ int64) (music.RoomBeat, error) {
	f.beats = append(f.beats, song)
	b := f.beat
	if b.Server == 0 {
		b.Server = f.clock.server().UnixMilli()
	}
	return b, nil
}
func (f *fake) Send(_ context.Context, _ string, r music.RoomReport) error {
	if f.sendErr != nil && !f.takes {
		return f.sendErr
	}
	f.sent = append(f.sent, r)
	// The room takes it at once, by its clock.
	f.snap.Command = &music.RoomCommand{User: me, Type: r.Type, Progress: r.Progress, Playing: r.Playing,
		Former: r.Former, Song: r.Song, ClientSeq: r.Seq, ServerSeq: f.clock.server().UnixMilli()}
	return f.sendErr
}
func (f *fake) Replace(_ context.Context, _ string, list music.RoomList) error {
	if f.replaceErr != nil {
		return f.replaceErr
	}
	f.replaced = append(f.replaced, list.Display)
	f.versions = append(f.versions, list.Versions)
	f.modes = append(f.modes, list.Mode)
	f.snap.List = &list
	if list.Mode != music.RoomRandom {
		f.snap.List.Random = nil // as NetEase answers
	}
	return nil
}
func (f *fake) End(ctx context.Context, id string) (music.RoomTotals, error) {
	if err := ctx.Err(); err != nil {
		return music.RoomTotals{}, err
	}
	f.ended = append(f.ended, id)
	f.status = music.RoomState{}
	return music.RoomTotals{Songs: 4, Seconds: 438}, nil
}

// clock is this machine's; the room's runs skew ahead of it, as measured.
type clock struct {
	t    time.Time
	skew time.Duration
}

func (c *clock) now() time.Time          { return c.t }
func (c *clock) server() time.Time       { return c.t.Add(c.skew) }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newSession() (*Session, *fake, *clock) {
	c := &clock{t: time.UnixMilli(1796140458000), skew: 3 * time.Second}
	f := &fake{clock: c}
	f.beat = music.RoomBeat{Next: 30000}
	return New(f, me, c.now), f, c
}

// remote is the other member doing kind to song at progress, the room
// taking it now by its clock.
func remote(f *fake, c *clock, kind string, song string, playing bool, progress time.Duration, seq int64) {
	f.snap.Command = &music.RoomCommand{User: other, Type: kind, Progress: progress.Milliseconds(),
		Playing: playing, Song: song, ClientSeq: seq, ServerSeq: c.server().UnixMilli()}
}

func link(id string, inviter string) string {
	return "room://" + id + "/" + inviter
}

// Creating a room beats at once (a room nobody beats for is not one others
// join), shares the queue and goes to what plays.
func TestCreateSharesAndGoes(t *testing.T) {
	s, f, _ := newSession()
	r, err := s.Create(Local{Song: "2", Playing: true, Position: time.Second, Queue: []string{"1", "2", "3"}, Mode: music.RoomOrderLoop})
	if err != nil || r.ID != room || r.Creator != me {
		t.Fatalf("create: %+v %v", r, err)
	}
	if len(f.beats) != 1 || f.beats[0] != "2" {
		t.Fatalf("beats %v", f.beats)
	}
	if len(f.replaced) != 1 || !reflect.DeepEqual(f.replaced[0], []string{"1", "2", "3"}) {
		t.Fatalf("replaced %v", f.replaced)
	}
	if want := []music.RoomVersion{{User: me, Version: 1}}; !reflect.DeepEqual(f.versions[0], want) {
		t.Fatalf("versions %v", f.versions[0])
	}
	if len(f.sent) != 1 || f.sent[0].Type != music.RoomGoto || f.sent[0].Song != "2" || f.sent[0].Seq != 1 {
		t.Fatalf("sent %+v", f.sent)
	}
	// What comes back of it is ours: nothing to follow.
	if got, err := s.Poll(Local{Song: "2", Playing: true}); got != nil || err != nil {
		t.Fatalf("own room back: %+v %v", got, err)
	}
}

// Joining hands the whole room over, with the other member's position run
// on by NetEase's clock, not this machine's.
func TestJoinHandsOverRoom(t *testing.T) {
	s, f, c := newSession()
	f.snap.List = &music.RoomList{Display: []string{"5", "6", "7"}, Mode: music.RoomOrderLoop}
	remote(f, c, music.RoomProgress, "6", true, 10*time.Second, 4)
	c.advance(2 * time.Second) // NetEase took it two seconds ago
	r, err := s.Join("一起听 " + link(room, other))
	if err != nil || r.ID != room || !r.Connected || len(f.accepted) != 1 {
		t.Fatalf("join: %+v %v %v", r, err, f.accepted)
	}
	got, err := s.Poll(Local{Song: "99", Playing: true})
	if err != nil || got == nil {
		t.Fatalf("poll: %+v %v", got, err)
	}
	want := &Follow{Queue: []string{"5", "6", "7"}, Mode: music.RoomOrderLoop, Command: true, Song: "6", Playing: true, Position: 12 * time.Second}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("follow\n got %+v\nwant %+v", got, want)
	}
	if again, _ := s.Poll(Local{Song: "6", Playing: true}); again != nil {
		t.Fatalf("followed twice: %+v", again)
	}
}

// The other member's commands, NEXT among them, are followed once each, a
// paused one where it stopped.
func TestRemoteCommandsFollowedOnce(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1", "2"}})
	s.Poll(Local{Song: "1", Playing: true})
	for i, step := range []struct {
		kind    string
		song    string
		playing bool
		at      time.Duration
	}{
		{music.RoomNext, "2", true, 0},
		{music.RoomPause, "2", false, 7 * time.Second},
		{music.RoomPlay, "2", true, 8 * time.Second},
		{music.RoomProgress, "2", true, 40 * time.Second},
	} {
		c.advance(3 * time.Second)
		remote(f, c, step.kind, step.song, step.playing, step.at, int64(i+3))
		got, err := s.Poll(Local{Song: "1", Playing: true})
		if err != nil || got == nil || !got.Command || got.Song != step.song || got.Playing != step.playing || got.Position != step.at {
			t.Fatalf("%s: %+v %v", step.kind, got, err)
		}
		c.advance(time.Second)
		if again, _ := s.Poll(Local{Song: "2", Playing: step.playing}); again != nil {
			t.Fatalf("%s followed twice: %+v", step.kind, again)
		}
	}
}

// Until our own command shows in the room, a state from before it would
// undo it here, and is not followed.
func TestStaleStateDoesNotUndoOurs(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1", "2"}})
	c.advance(time.Second)
	remote(f, c, music.RoomPlay, "1", true, 0, 1)
	s.Poll(Local{Song: "1", Playing: true})
	old := *f.snap.Command

	c.advance(time.Second)
	if err := s.Changed(Local{Song: "2", Playing: true, Queue: []string{"1", "2"}}, false); err != nil {
		t.Fatal(err)
	}
	f.snap.Command = &old // NetEase has not taken ours yet
	c.advance(time.Second)
	if got, _ := s.Poll(Local{Song: "2", Playing: true}); got != nil {
		t.Fatalf("followed a state from before ours: %+v", got)
	}
	c.advance(echoWait)
	if got, _ := s.Poll(Local{Song: "2", Playing: true}); got != nil {
		t.Fatalf("followed an old command once ours timed out: %+v", got)
	}
	// The other member acting after ours is followed at once.
	s.Changed(Local{Song: "1", Playing: true, Queue: []string{"1", "2"}}, false)
	f.snap.Command = &old
	c.advance(time.Second)
	remote(f, c, music.RoomPause, "1", false, 5*time.Second, 2)
	if got, _ := s.Poll(Local{Song: "1", Playing: true}); got == nil || got.Playing {
		t.Fatalf("other's later pause: %+v", got)
	}
}

// What the listener does here goes to the room as the command it is.
func TestChangedSendsWhatHappened(t *testing.T) {
	s, f, c := newSession()
	q := []string{"1", "2"}
	s.Create(Local{Song: "1", Playing: true, Queue: q})
	s.Poll(Local{Song: "1", Playing: true, Queue: q})
	for _, step := range []struct {
		l    Local
		seek bool
		want string
	}{
		{Local{Song: "1", Playing: false, Position: 5 * time.Second, Queue: q}, false, music.RoomPause},
		{Local{Song: "1", Playing: false, Position: 5 * time.Second, Queue: q}, false, ""},
		{Local{Song: "1", Playing: true, Position: 5 * time.Second, Queue: q}, false, music.RoomPlay},
		{Local{Song: "1", Playing: true, Position: 60 * time.Second, Queue: q}, true, music.RoomProgress},
		{Local{Song: "2", Playing: true, Queue: q}, true, music.RoomGoto},
	} {
		c.advance(time.Second)
		n := len(f.sent)
		if err := s.Changed(step.l, step.seek); err != nil {
			t.Fatal(err)
		}
		if step.want == "" {
			if len(f.sent) != n {
				t.Fatalf("sent %+v for no change", f.sent[n:])
			}
			continue
		}
		if len(f.sent) != n+1 {
			t.Fatalf("%s: sent %d", step.want, len(f.sent)-n)
		}
		r := f.sent[n]
		if r.Type != step.want || r.Song != step.l.Song || r.Playing != step.l.Playing || r.Progress != step.l.Position.Milliseconds() || r.Seq != int64(n+1) {
			t.Fatalf("%s: sent %+v", step.want, r)
		}
		if got, _ := s.Poll(step.l); got != nil {
			t.Fatalf("%s came back as something to follow: %+v", step.want, got)
		}
	}
	if len(f.replaced) != 1 {
		t.Fatalf("list sent again unchanged: %v", f.replaced)
	}
}

// A song the room has not got goes into its list before the room goes to
// it, the other member's version kept and ours one up.
func TestNewSongSharedFirst(t *testing.T) {
	s, f, c := newSession()
	s.Join(link(room, other))
	f.snap.List = &music.RoomList{Display: []string{"5", "6"}, Mode: music.RoomOrderLoop,
		Versions: []music.RoomVersion{{User: other, Version: 3}, {User: me, Version: 1}}}
	remote(f, c, music.RoomPlay, "5", true, 0, 1)
	s.Poll(Local{})
	c.advance(time.Second)
	if err := s.Changed(Local{Song: "9", Playing: true, Queue: []string{"5", "6"}}, false); err != nil {
		t.Fatal(err)
	}
	if len(f.replaced) != 1 || !reflect.DeepEqual(f.replaced[0], []string{"5", "6", "9"}) {
		t.Fatalf("replaced %v", f.replaced)
	}
	want := []music.RoomVersion{{User: other, Version: 3}, {User: me, Version: 2}}
	if !reflect.DeepEqual(f.versions[0], want) {
		t.Fatalf("versions %v", f.versions[0])
	}
	if last := f.sent[len(f.sent)-1]; last.Type != music.RoomGoto || last.Song != "9" || last.Former != "5" {
		t.Fatalf("sent %+v", last)
	}
}

// The other member's new list is followed once; ours coming back is not.
func TestListFollowedOnce(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1", "2"}})
	c.advance(time.Second)
	// The phone joining puts its own list in, with the start command
	// NetEase signs with the creator's id, which is not to be followed.
	f.snap.List = &music.RoomList{Display: []string{"7", "8", "9"}, Mode: music.RoomOrderLoop}
	f.snap.Command = &music.RoomCommand{User: me, Type: music.RoomPlay, Playing: true, Song: "7"}
	got, err := s.Poll(Local{Song: "1", Playing: true})
	if err != nil || got == nil || got.Command || !reflect.DeepEqual(got.Queue, []string{"7", "8", "9"}) {
		t.Fatalf("joiner's list: %+v %v", got, err)
	}
	c.advance(time.Second)
	if again, _ := s.Poll(Local{Song: "1", Playing: true}); again != nil {
		t.Fatalf("list followed twice: %+v", again)
	}
}

// Random play shares its order, and follows the room's.
func TestRandomOrder(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1", "2", "3"}, Shuffled: []string{"3", "1", "2"}, Mode: music.RoomRandom})
	if f.modes[0] != music.RoomRandom || !reflect.DeepEqual(f.snap.List.Random, []string{"3", "1", "2"}) {
		t.Fatalf("shared %v %+v", f.modes, f.snap.List)
	}
	c.advance(time.Second)
	f.snap.List = &music.RoomList{Display: []string{"1", "2", "3"}, Random: []string{"2", "3", "1"}, Mode: music.RoomRandom}
	got, _ := s.Poll(Local{Song: "1", Playing: true})
	if got == nil || !reflect.DeepEqual(got.Shuffled, []string{"2", "3", "1"}) || got.Mode != music.RoomRandom {
		t.Fatalf("follow %+v", got)
	}
}

// Moving to something that cannot be shared pauses the room where its song
// had got to.
func TestUnshareablePausesRoom(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Position: 10 * time.Second, Queue: []string{"1"}})
	c.advance(5 * time.Second)
	if err := s.Changed(Local{}, false); err != nil {
		t.Fatal(err)
	}
	r := f.sent[len(f.sent)-1]
	if r.Type != music.RoomPause || r.Song != "1" || r.Playing || r.Progress != 15000 {
		t.Fatalf("sent %+v", r)
	}
	if err := s.Changed(Local{}, false); err != nil || len(f.sent) != 2 {
		t.Fatalf("paused twice: %v %+v", err, f.sent)
	}
}

// Heartbeats keep NetEase's pace, between 5 s and a minute.
func TestHeartbeatPace(t *testing.T) {
	s, f, c := newSession()
	f.beat.Next = 10000
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1"}})
	for i := 0; i < 25; i++ {
		c.advance(time.Second)
		s.Poll(Local{Song: "1", Playing: true})
	}
	if len(f.beats) != 3 { // at creation, then at 10 s and 20 s
		t.Fatalf("beats %d", len(f.beats))
	}
}

// A room gone, by its status or by NetEase refusing it, ends the session.
func TestRoomEnds(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1"}})
	c.advance(statusEvery)
	f.status = music.RoomState{}
	if _, err := s.Poll(Local{}); !errors.Is(err, ErrEnded) {
		t.Fatalf("status gone: %v", err)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room")
	}

	s, f, _ = newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1"}})
	f.syncErr = music.ErrRoomEnded
	if _, err := s.Poll(Local{}); !errors.Is(err, ErrEnded) {
		t.Fatalf("room ended: %v", err)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room after it ended")
	}
}

// Failing calls wait longer each time, up to 30 s, and a good one goes
// back to a second.
func TestDelayBacksOff(t *testing.T) {
	s, f, c := newSession()
	s.Create(Local{Song: "1", Playing: true, Queue: []string{"1"}})
	f.syncErr = errors.New("offline")
	var got []time.Duration
	for i := 0; i < 7; i++ {
		c.advance(time.Second)
		s.Poll(Local{})
		got = append(got, s.Delay())
	}
	want := []time.Duration{2, 4, 8, 16, 30, 30, 30}
	for i := range want {
		if got[i] != want[i]*time.Second {
			t.Fatalf("delays %v", got)
		}
	}
	f.syncErr = nil
	c.advance(time.Second)
	if _, err := s.Poll(Local{}); err != nil || s.Delay() != time.Second {
		t.Fatalf("after: %v %s", err, s.Delay())
	}
}

// The creator's player moves on at a song's end; with the creator gone,
// the lowest id's.
func TestLeader(t *testing.T) {
	s, _, _ := newSession()
	if !s.Leader() {
		t.Fatal("no room: not leader")
	}
	s.Create(Local{})
	if !s.Leader() {
		t.Fatal("creator: not leader")
	}
	s, _, _ = newSession()
	s.Join(link(room, other))
	if s.Leader() {
		t.Fatal("joiner: leader")
	}
	s.mu.Lock()
	s.room.Members = []music.User{{ID: me}, {ID: other}}
	s.room.Creator = "1"
	s.mu.Unlock()
	if !s.Leader() {
		t.Fatal("lowest id with the creator gone: not leader")
	}
	// IDs are strings, compared as the numbers they are.
	r := Room{ID: room, Creator: "1", Members: []music.User{{ID: "100"}, {ID: "99"}}}
	if Leads(r, "100") || !Leads(r, "99") {
		t.Fatal("99 is the lower id")
	}
}

// After a restart the room the account is in is taken up whole, our own
// last command of before followed too.
func TestRestore(t *testing.T) {
	s, f, c := newSession()
	f.Create(t.Context())
	f.snap.List = &music.RoomList{Display: []string{"1", "2"}, Mode: music.RoomOrderLoop}
	f.snap.Command = &music.RoomCommand{User: me, Type: music.RoomGoto,
		Song: "2", Progress: 3000, ClientSeq: 9, ServerSeq: c.server().UnixMilli()}
	r, in, err := s.Restore()
	if err != nil || !in || r.ID != room {
		t.Fatalf("restore %+v %v %v", r, in, err)
	}
	got, _ := s.Poll(Local{})
	if got == nil || !got.Command || got.Song != "2" || got.Playing || got.Position != 3*time.Second {
		t.Fatalf("follow %+v", got)
	}
	// Numbering goes on above what the account sent before.
	s.Changed(Local{Song: "2", Playing: true, Position: 3 * time.Second, Queue: []string{"1", "2"}}, false)
	if r := f.sent[len(f.sent)-1]; r.Seq != 10 {
		t.Fatalf("seq %d", r.Seq)
	}
}

func TestLeave(t *testing.T) {
	s, f, _ := newSession()
	s.Create(Local{})
	tot, err := s.Leave(t.Context())
	if err != nil || tot.Songs != 4 || len(f.ended) != 1 {
		t.Fatalf("leave %+v %v %v", tot, err, f.ended)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in the room")
	}
	if _, err := s.Join(link(room, other)); err != nil {
		t.Fatalf("join after leaving: %v", err)
	}
	if _, err := s.Join(link("other_2", other)); !errors.Is(err, ErrInRoom) {
		t.Fatalf("second join: %v", err)
	}
}

// An expired End budget still clears the local room.
func TestLeaveExpired(t *testing.T) {
	s, _, _ := newSession()
	s.Create(Local{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Leave(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, in := s.Room(); in {
		t.Fatal("still in room")
	}
}

// What the room could not be told is told at the next poll, as the listener
// left it: unless it had arrived, or the other member did something since.
func TestUntoldChangeIsRepaid(t *testing.T) {
	queue := []string{"1", "2", "3"}
	start := func() (*Session, *fake, *clock) {
		s, f, c := newSession()
		if _, err := s.Create(Local{Song: "1", Playing: true, Queue: queue}); err != nil {
			t.Fatal(err)
		}
		c.advance(time.Second)
		if f, err := s.Poll(Local{Song: "1", Playing: true}); f != nil || err != nil {
			t.Fatal(f, err)
		}
		f.sent, f.replaced = nil, nil
		return s, f, c
	}
	lost := errors.New("timeout")
	next := Local{Song: "2", Playing: true, Position: 5 * time.Second, Queue: queue}

	s, f, c := start()
	f.sendErr = lost
	for _, song := range []string{"3", "2"} { // the last is what counts
		l := next
		l.Song = song
		if s.Changed(l, false) == nil {
			t.Fatal("told")
		}
	}
	f.sendErr = nil
	c.advance(2 * time.Second)
	if got, err := s.Poll(next); got != nil || err != nil {
		t.Fatal(got, err)
	}
	if len(f.sent) != 1 || f.sent[0].Type != music.RoomGoto || f.sent[0].Song != "2" || f.sent[0].Progress != 7000 {
		t.Fatalf("told %+v, want song 2 at 7 s once", f.sent)
	}
	c.advance(time.Second)
	if got, err := s.Poll(next); got != nil || err != nil || len(f.sent) != 1 {
		t.Fatalf("told again: %+v %v %+v", got, err, f.sent)
	}

	// Only the answer was lost: the room has it, and it is not followed here.
	s, f, c = start()
	f.sendErr, f.takes = lost, true
	s.Changed(next, false)
	f.sendErr = nil
	c.advance(time.Second)
	if got, err := s.Poll(next); got != nil || err != nil || len(f.sent) != 1 {
		t.Fatalf("arrived: %+v %v, sent %+v", got, err, f.sent)
	}

	// The other member went to another song: theirs stays.
	s, f, c = start()
	f.sendErr = lost
	s.Changed(next, false)
	f.sendErr = nil
	c.advance(time.Second)
	remote(f, c, music.RoomGoto, "3", true, 0, 9)
	if got, err := s.Poll(next); err != nil || got == nil || got.Song != "3" || len(f.sent) != 0 {
		t.Fatalf("the other's: %+v %v, sent %+v", got, err, f.sent)
	}

	// They only changed the list: the song goes on in theirs.
	s, f, c = start()
	f.sendErr = lost
	s.Changed(next, false)
	f.sendErr = nil
	f.snap.List = &music.RoomList{Display: []string{"3", "2", "1"}, Mode: music.RoomOrderLoop}
	if got, err := s.Poll(next); err != nil || got == nil || got.Command || len(got.Queue) != 3 || len(f.sent) != 1 || len(f.replaced) != 0 {
		t.Fatalf("their list: %+v %v, sent %+v, lists %v", got, err, f.sent, f.replaced)
	}

	// A list that did not go is told too, the song the same.
	s, f, c = start()
	f.replaceErr = lost
	more := Local{Song: "1", Playing: true, Position: time.Second, Queue: append([]string{"9"}, queue...)}
	s.Changed(more, false)
	f.replaceErr = nil
	c.advance(time.Second)
	if got, err := s.Poll(more); got != nil || err != nil || len(f.replaced) != 1 || len(f.replaced[0]) != 4 || len(f.sent) != 0 {
		t.Fatalf("the list: %+v %v, lists %v, sent %+v", got, err, f.replaced, f.sent)
	}

	// The room found gone while telling it leaves the session in none.
	s, f, _ = start()
	f.sendErr = music.ErrRoomEnded
	if err := s.Changed(next, false); !errors.Is(err, ErrEnded) {
		t.Fatal(err)
	}
	if _, ok := s.Room(); ok {
		t.Fatal("still in the room")
	}
}

// started is a session in a room of its own, song 1 of queue playing in it.
func started(t *testing.T, queue []string) (*Session, *fake, *clock) {
	t.Helper()
	s, f, c := newSession()
	if _, err := s.Create(Local{Song: "1", Playing: true, Queue: queue}); err != nil {
		t.Fatal(err)
	}
	c.advance(time.Second)
	if f, err := s.Poll(Local{Song: "1", Playing: true}); f != nil || err != nil {
		t.Fatal(f, err)
	}
	f.sent, f.replaced, f.beats = nil, nil, nil
	return s, f, c
}

// One thing the room was not told, and the next undoing it, leave the player
// here elsewhere in the song than the room is: it is told where.
func TestUndoneUntoldChange(t *testing.T) {
	queue := []string{"1", "2", "3"}
	told := func(f *fake, pos time.Duration) {
		t.Helper()
		if len(f.sent) != 1 || f.sent[0].Type != music.RoomProgress || f.sent[0].Song != "1" || !f.sent[0].Playing || f.sent[0].Progress != pos.Milliseconds() {
			t.Errorf("told %+v, want song 1 at %v", f.sent, pos)
		}
	}
	lost := errors.New("timeout")

	s, f, c := started(t, queue)
	c.advance(19 * time.Second)
	f.sendErr = lost
	s.Changed(Local{Song: "1", Position: 20 * time.Second, Queue: queue}, false)
	f.sendErr = nil
	c.advance(30 * time.Second)
	s.Changed(Local{Song: "1", Playing: true, Position: 20 * time.Second, Queue: queue}, false)
	told(f, 20*time.Second)

	s, f, c = started(t, queue)
	c.advance(90 * time.Second)
	f.sendErr = lost
	s.Changed(Local{Song: "2", Playing: true, Queue: queue}, false)
	f.sendErr = nil
	c.advance(time.Second)
	s.Changed(Local{Song: "1", Playing: true, Queue: queue}, false)
	told(f, 0)

	// The app told only the last of several.
	s, f, c = started(t, queue)
	c.advance(90 * time.Second)
	s.Missed()
	s.Changed(Local{Song: "1", Playing: true, Queue: queue}, false)
	told(f, 0)

	// Another list alone is no reason to move the other member's song.
	s, f, c = started(t, queue)
	c.advance(90 * time.Second)
	s.Changed(Local{Song: "1", Playing: true, Position: 80 * time.Second, Queue: queue[:2]}, false)
	if len(f.sent) != 0 || len(f.replaced) != 1 {
		t.Errorf("a list: told %+v, lists %v", f.sent, f.replaced)
	}
}

// Told in a list the other member changed meanwhile, the listener's song is
// in the list handed over as well.
func TestRepaidIntoTheirList(t *testing.T) {
	for _, mode := range []string{music.RoomOrderLoop, music.RoomRandom} {
		s, f, c := started(t, []string{"1", "2", "3"})
		f.sendErr, f.replaceErr = errors.New("timeout"), errors.New("timeout")
		mine := Local{Song: "50", Playing: true, Queue: []string{"50", "51"}}
		s.Changed(mine, false)
		f.snap.List = &music.RoomList{Display: []string{"1", "7", "2", "3"}, Mode: mode}
		if mode == music.RoomRandom {
			f.snap.List.Random = []string{"3", "1", "2", "7"}
		}
		f.sendErr, f.replaceErr = nil, nil
		c.advance(time.Second)
		got, err := s.Poll(mine)
		want := []string{"1", "7", "2", "3", "50"}
		if err != nil || got == nil || got.Command || !reflect.DeepEqual(got.Queue, want) || !reflect.DeepEqual(f.replaced, [][]string{want}) {
			t.Fatalf("%s: handed over %+v %v, lists %v", mode, got, err, f.replaced)
		}
		if mode == music.RoomRandom && (!reflect.DeepEqual(got.Shuffled, []string{"3", "1", "2", "7", "50"}) || !reflect.DeepEqual(f.snap.List.Random, got.Shuffled)) {
			t.Errorf("shuffled %v, in the room %v", got.Shuffled, f.snap.List.Random)
		}
		c.advance(time.Second)
		if got, err := s.Poll(mine); got != nil || err != nil {
			t.Errorf("%s: then %+v %v", mode, got, err)
		}
	}
}

// What the room refuses each time does not keep it from being kept alive,
// nor is it told for ever.
func TestRefusedChange(t *testing.T) {
	queue := []string{"1", "2", "3"}
	s, f, c := started(t, queue)
	f.sendErr = errors.New("rejected")
	mine := Local{Song: "2", Playing: true, Queue: queue}
	s.Changed(mine, false)
	failed := 0
	for end := c.now().Add(5 * time.Minute); c.now().Before(end); {
		c.advance(s.Delay())
		if _, err := s.Poll(mine); err != nil {
			failed++
		}
		if n := len(f.beats); failed < maxTries && n > 0 && f.beats[n-1] != "1" {
			t.Fatalf("the room is told that %s plays, which it refused", f.beats[n-1])
		}
	}
	if failed != maxTries || s.Delay() != pollEvery || len(f.beats) < 8 {
		t.Errorf("in five minutes told %d times more, polls every %v, %d heartbeats", failed, s.Delay(), len(f.beats))
	}
	// The next thing done gives it where the player here is.
	f.sendErr = nil
	s.Changed(Local{Song: "1", Playing: true, Position: time.Second, Queue: queue}, false)
	if len(f.sent) != 1 || f.sent[0].Type != music.RoomProgress {
		t.Errorf("then told %+v", f.sent)
	}
}

// Asked again, the room is handed over whole once more.
func TestAgain(t *testing.T) {
	s, f, c := newSession()
	remote(f, c, music.RoomGoto, "2", true, 0, 1)
	f.snap.List = &music.RoomList{Display: []string{"1", "2"}, Mode: music.RoomOrderLoop}
	if _, err := s.Join(link(room, other)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		if got, err := s.Poll(Local{}); err != nil || (got != nil) != want {
			t.Fatalf("poll %d: %+v %v", i, got, err)
		}
	}
	s.Again()
	c.advance(4 * time.Second)
	if got, err := s.Poll(Local{}); err != nil || got == nil || len(got.Queue) != 2 || got.Song != "2" || got.Position != 4*time.Second {
		t.Fatalf("again: %+v %v", got, err)
	}
}
