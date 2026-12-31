package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

// A playlist's three dots hold its batch actions and share links.
func TestPlaylistDetailsMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1", Name: "nya"}
	pl := new(fixtureList(music.Playlist{ID: "42", Name: "热歌榜", TrackCount: 2, Tracks: []music.Track{namedSong(1, "一"), namedSong(2, "二")}}))
	pl.OwnerID, pl.Owner = "99", "网易云音乐"
	a.playlists[neteaseRef(42)] = pl
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌单详情"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("批量操作") || !tt.HasText("分享") {
		t.Fatalf("details menu: %q", tt.Texts())
	}
	settle(tt)
	if err := chooseItem(tt, "批量操作"); err != nil {
		t.Fatal(err)
	}
	if !a.batch.on || a.batch.playlist != neteaseRef(42) {
		t.Fatalf("batch did not start: %+v", a.batch)
	}
	a.cancelBatch()
	a.redraw()
	settle(tt)
	// Beside the dots, with how many shared it.
	if err := chooseItem(tt, "分享"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("复制歌单链接") || !tt.HasText("在浏览器中打开") {
		t.Fatalf("share menu: %q", tt.Texts())
	}
}

// Batch selection happens in the playlist's own rows, starts with none
// chosen, and can choose all or none.
func TestPlaylistBatchInPage(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	pl := new(fixtureList(music.Playlist{ID: "42", Name: "热歌榜", TrackCount: 2, Tracks: []music.Track{namedSong(1, "一"), namedSong(2, "二")}}))
	pl.OwnerID, pl.Owner = "99", "网易云音乐"
	a.playlists[neteaseRef(42)] = pl
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌单详情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := chooseItem(tt, "批量操作"); err != nil {
		t.Fatal(err)
	}
	if !a.batch.on || a.batchCount(pl) != 0 {
		t.Fatalf("batch on %v, chosen %d", a.batch.on, a.batchCount(pl))
	}
	if !tt.HasText("全选") || !tt.HasText("下载") {
		t.Fatalf("batch bar texts %q", tt.Texts())
	}
	if err := tt.Click("一"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.batch.selected[neteaseKey(1)] || a.batchCount(pl) != 1 {
		t.Fatalf("row selection: %+v", a.batch.selected)
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.batchAll(pl) || a.batchCount(pl) != 2 {
		t.Fatalf("select all: chosen %d", a.batchCount(pl))
	}
	if err := tt.Click("取消全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.batchCount(pl) != 0 {
		t.Fatalf("clear all: chosen %d", a.batchCount(pl))
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.batch.on {
		t.Fatal("batch stayed on")
	}
}

// The batch removes just the chosen songs after confirmation, and can
// retry the same choice if NetEase refuses.
func TestPlaylistBatchRemove(t *testing.T) {
	a := editTestApp()
	a.settings.SidebarWidth = 280
	pl := a.playlists[neteaseRef(10)]
	pl.Tracks = append(pl.Tracks, namedSong(3, "留下的歌"))
	type call struct {
		pid int64
		ids []int64
	}
	calls := make(chan call, 2)
	replies := make(chan error, 2)
	posted := make(chan func(), 2)
	oldRemove, oldPost, oldFetch := removeFromPlaylist, postPlaylistRemoval, fetchPersonalPlaylists
	removeFromPlaylist = numEdit(func(pid int64, ids ...int64) error {
		calls <- call{pid, ids}
		return <-replies
	})
	postPlaylistRemoval = func(_ *app, fn func()) { posted <- fn }
	fetchPersonalPlaylists = numLists(func(int64) ([]music.Playlist, []music.Playlist, error) {
		return nil, nil, os.ErrNotExist
	})
	defer func() {
		close(replies)
		removeFromPlaylist, postPlaylistRemoval, fetchPersonalPlaylists = oldRemove, oldPost, oldFetch
	}()

	tt := ui.NewTester(a.view, 880, 800)
	tt.Frame()
	a.startBatch(accountRef(pl.ID))
	a.redraw()
	settle(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("一张相片")
	click("宝船")
	click("移除")
	if !a.deleting.open || a.deleting.busy || len(calls) != 0 || len(pl.Tracks) != 3 {
		t.Fatal("the first click must ask before removing anything")
	}
	for _, err := range []error{errors.New("refused"), nil} {
		click("确认移除")
		got := wait(t, calls, "the playlist removal")
		if got.pid != neteaseNum(pl.ID) || !slices.Equal(got.ids, []int64{1, 2}) {
			t.Fatalf("removed %+v, want songs 1 and 2 from playlist %s", got, pl.ID)
		}
		if !a.deleting.busy || !a.batch.on || len(pl.Tracks) != 3 {
			t.Fatal("the choice and songs must stay while NetEase answers")
		}
		replies <- err
		wait(t, posted, "the removal result")()
		a.redraw()
		if err != nil && (!a.batch.on || len(pl.Tracks) != 3 || a.toast != "移除失败，请稍后再试") {
			t.Fatalf("failed removal: batch %v, tracks %v, toast %q", a.batch.on, pl.Tracks, a.toast)
		}
		if err == nil && a.toast != "已从歌单移除 2 首" {
			t.Fatalf("success toast %q", a.toast)
		}
		tt.Frame()
	}
	if a.batch.on || len(pl.Tracks) != 1 || pl.Tracks[0].ID != "3" || len(calls) != 0 {
		t.Fatalf("after removal: batch %v, tracks %v, extra calls %d", a.batch.on, pl.Tracks, len(calls))
	}
	settle(tt)
	if tt.HasText("一张相片") || tt.HasText("宝船") || !tt.HasText("留下的歌") {
		t.Fatalf("after removal the page shows %q", tt.Texts())
	}
}

// A listener can choose songs in someone else's playlist but cannot remove them.
func TestPlaylistBatchRemoveUnavailable(t *testing.T) {
	a := editTestApp()
	pl := a.playlists[neteaseRef(10)]
	a.mine = nil
	pl.OwnerID = "99"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.startBatch(accountRef(pl.ID))
	a.redraw()
	settle(tt)
	if err := tt.Click("一张相片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.batch.selected[neteaseKey(1)] || tt.HasText("移除") {
		t.Fatalf("another listener's playlist batch shows %q", tt.Texts())
	}
}

// A Shift-click chooses every song from the one last clicked to it, either
// way up the list, and takes the state of the first: from a song unchosen it
// unchooses them.
func TestPlaylistBatchShiftRange(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	names := []string{"一", "二", "三", "四", "五", "六"}
	pl := new(fixtureList(music.Playlist{ID: "42", Name: "热歌榜", TrackCount: len(names)}))
	for i, n := range names {
		pl.Tracks = append(pl.Tracks, namedSong(int64(i+1), n))
	}
	pl.OwnerID = "99"
	a.playlists[neteaseRef(42)] = pl
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	a.startBatch(accountRef(pl.ID))
	a.redraw()
	settle(tt)
	click := func(mods ui.Modifiers, name string) {
		t.Helper()
		tt.HoldModifiers(mods)
		err := tt.Click(name)
		tt.HoldModifiers(0)
		if err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	chosen := func() string {
		var s string
		for _, tr := range pl.Tracks {
			if a.batch.selected[tr.Key()] {
				s += tr.Name
			}
		}
		return s
	}
	click(0, "二")
	click(ui.Shift, "五")
	if got := chosen(); got != "二三四五" {
		t.Fatalf("shift down: chosen %q", got)
	}
	// The anchor stays: a second Shift-click above it chooses from it up.
	click(ui.Shift, "一")
	if got := chosen(); got != "一二三四五" {
		t.Fatalf("shift up: chosen %q", got)
	}
	// From a song unchosen, the range is unchosen.
	click(0, "三")
	click(ui.Shift, "四")
	if got := chosen(); got != "一二五" {
		t.Fatalf("shift unchoose: chosen %q", got)
	}
	// Without an anchor, Shift-click chooses the song alone.
	a.cancelBatch()
	a.startBatch(accountRef(pl.ID))
	a.redraw()
	settle(tt)
	click(ui.Shift, "六")
	if got := chosen(); got != "六" {
		t.Fatalf("shift without anchor: chosen %q", got)
	}
}

// Choosing songs in the playlist and then Download downloads just those.
func TestPlaylistBatchInlineDownload(t *testing.T) {
	a := testDownloadApp(t)
	a.profile = &music.Account{ID: "1"}
	pl := new(fixtureList(music.Playlist{ID: "42", Name: "热歌榜", TrackCount: 2, Tracks: []music.Track{namedSong(1, "一"), namedSong(2, "二")}}))
	pl.OwnerID = "99"
	a.playlists[neteaseRef(42)] = pl
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	old := fetchDownload
	fetchDownload = func(ctx context.Context, tr music.Track, level, dir string, _ download.Layout, progress download.Progress) (download.Item, error) {
		<-ctx.Done()
		return download.Item{}, ctx.Err()
	}
	defer func() { fetchDownload = old }()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌单详情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := chooseItem(tt, "批量操作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("一"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下载"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// 下载 asks first (#86): the choice stays until it is confirmed.
	if !a.dl.confirm.open || !a.batch.on {
		t.Fatalf("confirm %v, batch %v", a.dl.confirm.open, a.batch.on)
	}
	if err := tt.Click("下载 1 首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.batch.on {
		t.Fatal("batch stayed on after download")
	}
	if a.dl.queue.running == nil || a.dl.queue.running.ID != "1" {
		t.Fatalf("job %+v", a.dl.queue.running)
	}
	a.cancelDownload()
}

// The batch's download dialog counts the chosen songs already on the disk
// and leaves them out; cancelling it keeps the choice (#86).
func TestBatchDownloadConfirmSkipsDownloaded(t *testing.T) {
	a := testDownloadApp(t)
	have := filepath.Join(t.TempDir(), "二.mp3")
	if err := os.WriteFile(have, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.dl.items = []download.Item{{Track: namedSong(2, "二"), Path: have}}
	gone := filepath.Join(t.TempDir(), "四.mp3") // deleted by hand: not downloaded any more
	a.dl.items = append(a.dl.items, download.Item{Track: namedSong(4, "四"), Path: gone})
	a.noteDownloads()
	a.dl.queue.add(namedSong(3, "三"))
	a.batch = batchSelection{on: true, selected: map[music.TrackKey]bool{neteaseKey(1): true, neteaseKey(2): true, neteaseKey(3): true, neteaseKey(4): true, neteaseKey(5): true}}
	tracks := []music.Track{
		namedSong(1, "一"), namedSong(2, "二"), namedSong(3, "三"), namedSong(4, "四"),
		withRights(namedSong(5, "五"), 0, &fixturePrivilege{St: -200}),
	}
	a.confirmBatchDownload(a.chosenOf(tracks))
	d := a.dl.confirm
	if !d.open || d.chosen != 5 || d.have != 1 || d.pending != 1 || d.locked != 1 {
		t.Fatalf("confirm %+v", d)
	}
	if len(d.fresh) != 2 || d.fresh[0].ID != "1" || d.fresh[1].ID != "4" {
		t.Fatalf("fresh %+v", d.fresh)
	}
	if got := downloadConfirmNote(&d); !strings.Contains(got, "1 首已在下载队列") || !strings.Contains(got, "1 首暂时没有下载权限") {
		t.Fatalf("note %q", got)
	}
	a.dl.confirm.open = false
	if !a.batch.on || len(a.chosenOf(tracks)) != 5 {
		t.Fatal("cancelling the dialog dropped the choice")
	}
}

// A batch like sends one request per unliked song and fills their hearts:
// a downloaded one too, NetEase's song still (1.3.10); a file of the
// listener's own, which NetEase knows nothing of, not.
func TestPlaylistBatchLikes(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.liked = map[music.Ref]bool{neteaseRef(1): true}
	oldPause, oldLike := batchLikePause, likeSong
	batchLikePause = 0
	calls := make(chan int64, 4)
	likeSong = func(ref music.Track, like bool) error { id := neteaseNum(ref.ID); calls <- id; return nil }
	defer func() {
		batchLikePause, likeSong = oldPause, oldLike
	}()
	a.likeAll([]music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(2), fixtureSong(3), fixtureTrack(4, music.Track{LocalPath: `C:\4.mp3`}), fixtureTrack(-5, music.Track{LocalPath: `C:\5.mp3`})})
	got := make([]int64, 0, 3)
	for len(got) < 3 {
		select {
		case id := <-calls:
			got = append(got, id)
		case <-time.After(time.Second):
			t.Fatalf("liked %v, want 2, 3 and 4", got)
		}
	}
	if got[0] != 2 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("liked %v, want 2, 3 and 4", got)
	}
	select {
	case id := <-calls:
		t.Fatalf("liked %d too", id)
	case <-time.After(50 * time.Millisecond):
	}
	if !a.liked[neteaseRef(2)] || !a.liked[neteaseRef(3)] || !a.liked[neteaseRef(4)] || a.liked[neteaseRef(-5)] {
		t.Fatalf("liked map %v", a.liked)
	}
}

// The liked songs page has the details button, and its batch bar can unlike.
func TestLikedPlaylistBatch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	pl := new(fixtureList(music.Playlist{ID: "99", Name: "我喜欢的音乐", TrackCount: 2, Tracks: []music.Track{namedSong(1, "一"), namedSong(2, "二")}, Fixed: true}))
	pl.OwnerID = "1"
	a.playlists[neteaseRef(99)] = pl
	a.liked = map[music.Ref]bool{neteaseRef(1): true, neteaseRef(2): true}
	a.route = route{page: pagePlaylist, ref: neteaseRef(99)}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌单详情"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settle(tt)
	if err := chooseItem(tt, "批量操作"); err != nil {
		t.Fatal(err)
	}
	if !a.batch.on {
		t.Fatal("liked songs did not enter batch")
	}
	if !tt.HasText("取消喜欢") || tt.HasText("移除") {
		t.Fatalf("batch bar %q", tt.Texts())
	}
	a.cancelBatch()
}

// A batch unlike sends one request per liked song and clears their hearts.
func TestPlaylistBatchUnlike(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.liked = map[music.Ref]bool{neteaseRef(1): true, neteaseRef(2): true}
	oldPause, oldLike := batchLikePause, likeSong
	batchLikePause = 0
	calls := make(chan bool, 2)
	likeSong = func(_ music.Track, like bool) error { calls <- like; return nil }
	defer func() { batchLikePause, likeSong = oldPause, oldLike }()
	a.unlikeAll([]music.Track{fixtureSong(1), fixtureSong(2), fixtureSong(3)})
	for i := 0; i < 2; i++ {
		select {
		case like := <-calls:
			if like {
				t.Fatal("unlike sent a like")
			}
		case <-time.After(time.Second):
			t.Fatal("unlike did not run")
		}
	}
	if a.liked[neteaseRef(1)] || a.liked[neteaseRef(2)] || a.liked[neteaseRef(3)] {
		t.Fatalf("liked map %v", a.liked)
	}
}

// A batch download queues the playable songs it does not have yet.
func TestPlaylistBatchDownloads(t *testing.T) {
	a := testDownloadApp(t)
	old := fetchDownload
	fetchDownload = func(ctx context.Context, tr music.Track, level, dir string, _ download.Layout, progress download.Progress) (download.Item, error) {
		<-ctx.Done()
		return download.Item{}, ctx.Err()
	}
	defer func() { fetchDownload = old }()
	a.downloadAll([]music.Track{
		namedSong(1, "一"),
		withRights(namedSong(2, "二"), 0, &fixturePrivilege{St: 0, Pl: 0}),
		namedSong(3, "三"),
	})
	if a.dl.queue.running == nil || a.dl.queue.running.ID != "1" {
		t.Fatalf("job %+v", a.dl.queue.running)
	}
	if len(a.dl.queue.waiting) != 1 || a.dl.queue.waiting[0].ID != "3" {
		t.Fatalf("queue %+v", a.dl.queue.waiting)
	}
	a.cancelDownload()
}

// With NM_FRAMES set, saves a playlist while its songs are being chosen.
func TestPlaylistBatchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	pl := new(fixtureList(music.Playlist{ID: "42", Name: "热歌榜", TrackCount: 3, Tracks: []music.Track{
		fixtureTrack(1, music.Track{Name: "Hong Kong", Artists: []music.Artist{{Name: "The Weeknd"}}, Album: music.Album{Name: "Hong Kong"}, Duration: 217000}),
		fixtureTrack(2, music.Track{Name: "我不难过", Artists: []music.Artist{{Name: "孙燕姿"}}, Album: music.Album{Name: "未完成"}, Duration: 320000}),
		fixtureTrack(3, music.Track{Name: "明知故犯", Artists: []music.Artist{{Name: "Max李玄"}}, Album: music.Album{Name: "失温"}, Duration: 166000}),
	}}))
	pl.OwnerID, pl.Owner = "99", "网易云音乐"
	a.playlists[neteaseRef(42)] = pl
	a.open(route{page: pagePlaylist, ref: neteaseRef(42)})
	a.startBatch(accountRef(pl.ID))
	a.batch.selected[neteaseKey(2)] = true
	for _, dark := range []bool{false, true} {
		for _, width := range []int{1180, 880} {
			tt := ui.NewTester(a.view, float32(width), 780)
			tt.SetDark(dark)
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			appearance := "light"
			if dark {
				appearance = "dark"
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("batch-%s-%d.png", appearance, width)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// A song downloaded again after its file was deleted by hand takes the
// place of its old record, and is listed once (#86).
func TestRedownloadReplacesRecord(t *testing.T) {
	a := testDownloadApp(t)
	dir := a.settings.DownloadFolder
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, "八.mp3")
	if err := os.WriteFile(kept, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "七 (旧).mp3")
	a.dl.items = []download.Item{
		{Track: namedSong(7, "七"), Path: gone},
		{Track: namedSong(8, "八"), Path: kept},
	}
	a.noteDownloads()
	again := filepath.Join(dir, "七.mp3")
	if err := os.WriteFile(again, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.finishDownload(download.Item{Track: namedSong(7, "七"), Path: again}, nil)
	n := 0
	for _, it := range a.dl.items {
		if it.Track.ID == "7" {
			n++
			if it.Path != again {
				t.Errorf("kept the record of the deleted file %s", it.Path)
			}
		}
	}
	if n != 1 || len(a.dl.items) != 2 {
		t.Fatalf("items %+v", a.dl.items)
	}
}

// A mixed selection can queue both copies but must not like just one.
func TestMixedSourceBatch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	songs := []music.Track{{Source: "netease", ID: "42"}, {Source: "other", ID: "42"}}
	a.batch = batchSelection{on: true, selected: map[music.TrackKey]bool{songs[0].Key(): true, songs[1].Key(): true}}
	tt := ui.NewTester(func() {
		a.liveHere()
		a.songsBar(just(songs), false)
	}, 1200, 800)
	tt.Frame()
	if err := tt.Click("喜欢"); err == nil {
		t.Fatal("mixed selection offered a partial like")
	}
	if err := tt.Click("加入队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if q := a.pl.Queue(); len(q) != 2 || q[0].Ref() != songs[0].Ref() || q[1].Ref() != songs[1].Ref() {
		t.Fatalf("queue %+v", q)
	}
}

// A file of the listener's own goes into the queue, and what cannot is said.
func TestQueueLocalSongs(t *testing.T) {
	a := newTestApp()
	file := fixtureTrack(-5, music.Track{LocalPath: `C:\5.mp3`})
	gray := fixtureSong(6)
	gray.Unavailable = true
	for _, step := range []struct {
		song music.Track
		said string
	}{{file, "已加入 1 首到播放队列"}, {file, "这些歌曲已经在播放队列里"}, {gray, "这些歌曲暂时不能播放"}} {
		a.addAllToQueue([]music.Track{step.song})
		if a.toast != step.said || len(a.pl.Queue()) != 1 {
			t.Fatalf("%q, not %q, with %d queued", a.toast, step.said, len(a.pl.Queue()))
		}
	}
}
