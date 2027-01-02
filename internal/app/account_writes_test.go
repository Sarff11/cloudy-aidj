package app

import (
	"os"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// What is left of a batch of hearts is not sent as another account (#120).
func TestBatchLikesEndWithLogin(t *testing.T) {
	for _, pause := range []time.Duration{0, 50 * time.Millisecond} {
		a := newTestApp()
		a.profile = &music.Account{ID: "1"}
		a.liked = map[music.Ref]bool{}
		oldPause, oldLike := batchLikePause, likeSong
		started, gate := make(chan int64, 9), make(chan bool)
		batchLikePause = pause
		likeSong = func(ref music.Track, _ bool) error { id := neteaseNum(ref.ID); started <- id; <-gate; return nil }
		a.likeAll([]music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(3)})
		<-started
		a.nextLogin()
		gate <- true
		select {
		case id := <-started:
			t.Errorf("pause %v: song %d went to the next account", pause, id)
			gate <- true
		case <-time.After(300 * time.Millisecond):
		}
		batchLikePause, likeSong = oldPause, oldLike
	}
}

// A batch goes through while the login stays.
func TestBatchLikesSendAll(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.liked = map[music.Ref]bool{}
	oldPause, oldLike := batchLikePause, likeSong
	defer func() { batchLikePause, likeSong = oldPause, oldLike }()
	started := make(chan int64, 9)
	batchLikePause = time.Millisecond
	likeSong = func(ref music.Track, _ bool) error { id := neteaseNum(ref.ID); started <- id; return nil }
	a.likeAll([]music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(3)})
	for want := int64(1); want <= 3; want++ {
		select {
		case id := <-started:
			if id != want {
				t.Fatalf("sent %d, not %d", id, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("song %d was not sent", want)
		}
	}
}

// A playlist made as the account changes is not shown to the next, nor are
// songs added to it as that account.
func TestPlaylistCreatedForEarlierLogin(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	old := addToPlaylist
	defer func() { addToPlaylist = old }()
	added := make(chan int64, 1)
	addToPlaylist = numEdit(func(pid int64, _ ...int64) error { added <- pid; return nil })
	a.naming.open, a.naming.busy = true, true
	gen := a.accountGen
	a.nextLogin()
	a.playlistCreated(gen, 0, new(fixtureList(music.Playlist{ID: "9"})), nil, &music.Track{Source: music.NetEase, ID: "1"}, nil)
	if len(a.mine) != 0 || a.playlists[neteaseRef(9)] != nil || a.naming.open || a.naming.busy {
		t.Fatal("the next account has the earlier one's playlist")
	}
	select {
	case <-added:
		t.Fatal("a song was added as the next account")
	case <-time.After(100 * time.Millisecond):
	}

	a.naming.open, a.naming.busy = true, true
	a.playlistCreated(a.accountGen, 0, new(fixtureList(music.Playlist{ID: "9"})), nil, &music.Track{Source: music.NetEase, ID: "1"}, nil)
	select {
	case pid := <-added:
		if pid != 9 || len(a.mine) != 1 || a.route.neteaseID() != 9 {
			t.Fatalf("added to %d, mine %d, route %+v", pid, len(a.mine), a.route)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the song was not added to the playlist made for it")
	}
}

// A heart the listener changes while a batch is on its way ends as they left
// it: one the batch has not come to is not sent, one it is sending is sent
// again after its answer, and a second batch takes over those of the first.
func TestBatchLikesYieldToTheListener(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.liked = map[music.Ref]bool{}
	oldPause, oldLike := batchLikePause, likeSong
	defer func() { batchLikePause, likeSong = oldPause, oldLike }()
	type heart struct {
		id   int64
		like bool
	}
	sent, gate := make(chan heart, 9), make(chan bool)
	batchLikePause = time.Millisecond
	likeSong = func(tr music.Track, like bool) error { sent <- heart{neteaseNum(tr.ID), like}; <-gate; return nil }
	songs := []music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(3), fixtureSong(4)}
	a.likeAll(songs)
	if h := wait(t, sent, "the first"); h != (heart{1, true}) {
		t.Fatal(h)
	}
	batch, first := a.likeBatches[0], &likeEdit{track: songs[0]}

	// The third is not sent yet, the first is.
	a.toggleLike(&songs[2])
	a.toggleLike(&songs[0])
	if a.liked[neteaseRef(3)] || a.liked[neteaseRef(1)] || a.likeEdits[neteaseRef(3)] != nil {
		t.Fatalf("hearts %v, edits %v", a.liked, a.likeEdits)
	}
	if e := a.likeEdits[neteaseRef(1)]; e == nil || !e.busy || e.confirmed {
		t.Fatalf("the first does not wait for its answer: %+v", e)
	}
	gate <- true
	a.batchLiked(batch, first, nil)
	if e := a.likeEdits[neteaseRef(1)]; e == nil || e.busy || !e.confirmed || e.desired {
		t.Fatalf("the first is not told again: %+v", e)
	}
	if h := wait(t, sent, "the second"); h != (heart{2, true}) {
		t.Fatal(h)
	}
	// Unliked as a batch: the fourth is not sent at all.
	a.unlikeAll(songs[2:])
	gate <- true
	flushTestLike(a, 1)
	if h := wait(t, sent, "the first again"); h != (heart{1, false}) {
		t.Fatal(h)
	}
	gate <- true
	select {
	case h := <-sent:
		t.Fatalf("sent %v too", h)
	case <-time.After(100 * time.Millisecond):
	}
	if a.liked[neteaseRef(1)] || !a.liked[neteaseRef(2)] || a.liked[neteaseRef(3)] || a.liked[neteaseRef(4)] {
		t.Fatalf("hearts %v", a.liked)
	}
}

// One of a batch the source refuses goes back, also as it was changed since.
func TestBatchLikeRefused(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.liked = map[music.Ref]bool{neteaseRef(1): true, neteaseRef(2): true}
	b := &likeBatch{like: true, left: map[music.Ref]bool{neteaseRef(1): true, neteaseRef(2): true}}
	a.likeBatches = []*likeBatch{b}
	one, two := fixtureSong(1), fixtureSong(2)
	a.batchLiked(b, &likeEdit{track: one}, os.ErrInvalid)
	a.toggleLike(&two)
	a.batchLiked(b, &likeEdit{track: two}, os.ErrInvalid)
	if a.liked[neteaseRef(1)] || a.liked[neteaseRef(2)] || len(a.likeEdits) != 0 || a.inLikeBatch(neteaseRef(1)) {
		t.Fatalf("hearts %v, edits %v", a.liked, a.likeEdits)
	}
}
