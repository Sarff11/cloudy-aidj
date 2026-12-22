package app

import (
	"fmt"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// cloudState is the listener's music cloud drive, as the 我的音乐云盘 page
// lists it.
type cloudState struct {
	drive   *music.CloudDrive // its songs at the account's source
	loading bool
	err     string
	gen     int  // the account the drive is loading for (accountGen)
	stale   bool // read again once the reading under way is done
	// deletion asks before songs leave the drive (#75).
	deletion cloudDelete
}

// fetchCloud reads the drive of the account's source; tests replace it.
var fetchCloud = func() (*music.CloudDrive, error) {
	cloud := accountExtensions().Cloud
	if cloud == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	d, err := cloud.List(ctx)
	if err == nil {
		music.FromSource(accountSource(), d.Tracks)
	}
	return d, err
}

// loadCloud reads the drive once, or again with again.
func (a *app) loadCloud(again bool) {
	s := &a.cloud
	if s.loading && again {
		s.stale = true
	}
	if a.profile == nil || s.loading || (s.drive != nil && !again) {
		return
	}
	s.loading, s.err = true, ""
	gen := a.accountGen
	s.gen = gen
	go func() {
		drive, err := fetchCloud()
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			s.loading = false
			if s.stale {
				s.stale = false
				defer a.loadCloud(true)
			}
			if err != nil {
				s.err = "无法读取音乐云盘，请检查网络后重试"
				return
			}
			s.drive = drive
		})
	}()
}

// cloudUsage says how much of the drive the songs take: how many, how long
// they play, and the room they take of the drive's.
func cloudUsage(d *music.CloudDrive) string {
	var total time.Duration
	for i := range d.Tracks {
		total += d.Tracks[i].Length()
	}
	songs := fmt.Sprintf("%d 首 · %s", len(d.Tracks), longTime(total))
	gb := func(n int64) string {
		if n < 1<<30 {
			return fmt.Sprintf("%d MB", n>>20)
		}
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	if d.Max <= 0 {
		return songs
	}
	return fmt.Sprintf("%s · 已用 %s / %s", songs, gb(d.Used), gb(d.Max))
}

// cloudPage lists the songs the listener uploaded to their cloud drive,
// which play whole whatever their rights: those taken down, or for VIPs.
func (a *app) cloudPage() {
	d := &a.cloud
	// Read as the page shows, and again for another account.
	follow(func() int {
		if a.profile == nil {
			return -1
		}
		return a.accountGen
	}, func(int, int) { a.loadCloud(false) })
	const (
		signedOut = iota
		failed
		reading
		empty
		listed
	)
	by(func() int {
		switch {
		case a.profile == nil:
			return signedOut
		case d.err != "":
			return failed
		case d.drive == nil:
			return reading
		case len(d.drive.Tracks) == 0:
			return empty
		}
		return listed
	}, func(kind int) {
		tracks := func() []music.Track {
			if d.drive == nil {
				return nil
			}
			return d.drive.Tracks
		}
		switch kind {
		case signedOut:
			a.centered(func() string { return "登录后可以播放上传到" + accountSourceName() + "云盘的歌曲" }, nil)
		case failed:
			a.centered(func() string { return d.err }, func() { a.loadCloud(true) })
		case reading:
			a.centered(just("正在读取音乐云盘…"), nil)
		case empty:
			a.trackRows(tracks, true, a.cloudHeader, func() {
				a.empty("云盘里还没有歌曲，点「上传音乐」把电脑里的歌传上来")
			})
		default:
			a.toolRows(tracks, true, a.cloudHeader)
		}
	})
}

// cloudHeader is the drive's page as a playlist is (listHeader): the cover
// of its newest song, what it holds, and what plays or uploads.
func (a *app) cloudHeader() {
	d := &a.cloud
	tracks := func() []music.Track {
		if d.drive == nil {
			return nil
		}
		return d.drive.Tracks
	}
	covers := func() []string { return listCovers(tracks()) }
	a.listHeader(listHead{
		kind: "云盘", title: just("我的音乐云盘"), meta: func() string {
			if d.drive == nil {
				return ""
			}
			return cloudUsage(d.drive)
		},
		cover: func() string {
			if c := covers(); len(c) > 0 {
				return c[0]
			}
			return ""
		}, covers: covers, tracks: tracks,
		buttons: func(words func() bool) {
			if accountExtensions().Cloud != nil {
				a.wordPill(iconUpload, just("上传音乐"), words).OnClick(a.pickUploads)
			}
			// How far the song going up has come stays in the words.
			label := func() string {
				if q := &a.up.queue; q.running != nil && q.size > 0 && q.done > 0 {
					return fmt.Sprintf("上传中 %d%%", q.done*100/q.size)
				}
				return "上传列表"
			}
			a.countPill(iconQueue, label, a.uploadQueueCount, words).OnClick(a.openUploadQueue)
		},
		more: func() [][]menuAction {
			label := "刷新"
			if d.loading {
				label = "正在刷新…"
			}
			return [][]menuAction{{{label: label, icon: iconReload, do: func() { a.loadCloud(true) }}}}
		},
	})
}
