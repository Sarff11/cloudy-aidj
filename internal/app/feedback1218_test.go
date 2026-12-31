package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
)

// Started at login before the network is up, the session is asked about
// again instead of the listener being shown signed out.
func TestAccountAtBootRetries(t *testing.T) {
	old, oldRetries := accountOf, bootRetries
	defer func() { accountOf, bootRetries = old, oldRetries }()
	bootRetries.every, bootRetries.tries = time.Millisecond, 5
	calls := 0
	accountOf = func() (*music.Account, error) {
		calls++
		if calls < 3 {
			return nil, errors.New("dial tcp: no network")
		}
		return &music.Account{ID: "7"}, nil
	}
	if p, err := accountAtBoot(); p == nil || p.ID != "7" || err != nil || calls != 3 {
		t.Fatalf("profile %+v, %v after %d calls", p, err, calls)
	}
	calls = 0
	accountOf = func() (*music.Account, error) { calls++; return nil, errors.New("offline") }
	if p, err := accountAtBoot(); p != nil || err == nil || calls != 5 {
		t.Fatalf("offline: %+v, %v after %d calls", p, err, calls)
	}
	accountOf = func() (*music.Account, error) { return nil, music.ErrSignIn }
	if p, err := accountAtBoot(); p != nil || err != nil {
		t.Fatalf("signed out: %+v, %v", p, err)
	}
}

// Opened with no network, the app goes on asking who is signed in, until the
// source says or the listener signs in themselves.
func TestAccountAskedLater(t *testing.T) {
	old, oldRetries := accountOf, bootRetries
	defer func() { accountOf, bootRetries = old, oldRetries }()
	bootRetries.later = time.Millisecond
	calls := 0
	accountOf = func() (*music.Account, error) {
		if calls++; calls < 6 {
			return nil, errors.New("dial tcp: no network")
		}
		return &music.Account{ID: "7"}, nil
	}
	signingIn := func() bool { return false }
	if p := accountLater(nil, signingIn); p == nil || p.ID != "7" || calls != 6 {
		t.Fatalf("profile %+v after %d calls", p, calls)
	}
	accountOf = func() (*music.Account, error) { calls++; return nil, nil }
	calls = 0
	if p := accountLater(nil, signingIn); p != nil || calls != 1 {
		t.Fatalf("signed out: %+v after %d calls", p, calls)
	}
	// Nobody while the sign-in is open is no answer: closed again, the
	// account kept is back.
	calls = 0
	accountOf = func() (*music.Account, error) {
		if calls++; calls < 4 {
			return nil, music.ErrSignIn
		}
		return &music.Account{ID: "7"}, nil
	}
	if p := accountLater(nil, func() bool { return calls < 4 }); p == nil || calls != 4 {
		t.Fatalf("signing in meanwhile: %+v after %d calls", p, calls)
	}
	a := newTestApp()
	ends := a.loginEnds()
	a.nextLogin()
	calls, bootRetries.later = 0, time.Hour
	if p := accountLater(ends, signingIn); p != nil || calls != 0 {
		t.Fatalf("after another login: %+v after %d calls", p, calls)
	}
}

func TestAddableSongs(t *testing.T) {
	got := addableSongs(neteaseRef(5), []music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(1), fixtureTrack(-3, music.Track{LocalPath: "a.mp3"}), fixtureTrack(4, music.Track{EpisodeID: "9"})})
	if len(got) != 2 || got[0].Ref() != neteaseRef(1) || got[1].Ref() != neteaseRef(2) {
		t.Fatalf("addable = %v", got)
	}
}

// With no app running, the screen cannot be asked where the pointer is.
func init() { npCursor = func() mygo.Point { return mygo.Point{} } }
