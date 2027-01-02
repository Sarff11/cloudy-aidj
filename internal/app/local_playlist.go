package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/nya-owo/cloudy/internal/music"
)

// A playlist of the account holds its source's songs alone, so a file of the
// listener's own music goes into one as the song it is there (#133), or, as
// one the source has not, as the song of their cloud drive it becomes once
// uploaded.

// ownFile reports whether tr is a file of the computer that no source knows.
func ownFile(tr *music.Track) bool {
	return tr.Source == music.Local && tr.LocalPath != "" && !tr.IsEpisode()
}

// Tests answer the question, and take what is posted to the view, which
// needs a window, themselves.
var (
	askUpload func(a *app, q question) bool
	postFiles func(a *app, f func())
)

// mayUpload asks whether to upload the files found nowhere, away from the
// main thread.
func (a *app) mayUpload(q question) bool {
	if askUpload != nil {
		return askUpload(a, q)
	}
	return a.confirm(q, nil)
}

// postUpload hands what became of the files, here and in the upload queue,
// back to the view.
func (a *app) postUpload(f func()) {
	if postFiles != nil {
		postFiles(a, f)
		return
	}
	a.post(f)
}

// hasDrive reports whether the account's source keeps songs of the
// listener's; tests replace it.
var hasDrive = func() bool { return accountExtensions().Cloud != nil }

// addFilesTo adds songs, of the account's source, and files, each as the song
// it is there, to the listener's playlist list. Those it has not it offers to
// upload. A toast says how it went.
func (a *app) addFilesTo(list music.Ref, songs, files []music.Track) {
	gen := a.accountGen
	post := func(f func()) {
		a.postUpload(func() {
			if gen == a.accountGen {
				f()
			}
		})
	}
	a.say("add-files", findingFile(files, 0))
	add, drive := addToPlaylist, hasDrive()
	go func() {
		all := slices.Clone(songs)
		var missing []music.Track
		left := 0 // those not looked for, the search having failed
		for i, f := range files {
			if i > 0 {
				post(func() { a.say("add-files", findingFile(files, i)) })
			}
			m, ok, err := matchSong(f, true)
			if err != nil {
				// Nothing is known of it, least of all that it must go up.
				left = len(files) - i
				break
			}
			if ok {
				all = append(all, m)
			} else {
				missing = append(missing, f)
			}
		}
		if left == len(files) && len(songs) == 0 {
			post(func() { a.say("add-files", "添加失败，请稍后再试") })
			return
		}
		all = addableSongs(list, all)
		if len(all) > 0 {
			err := add(list, all)
			post(func() {
				a.say("add-files", addedFiles(all, err))
				if err == nil {
					a.playlistChanged(list)
				}
			})
			if err != nil && !errors.Is(err, music.ErrInPlaylist) {
				return
			}
		}
		if left > 0 {
			post(func() { a.say("add-files-left", fmt.Sprintf("还有 %d 首没查到，请稍后再试", left)) })
		}
		if len(missing) == 0 {
			return
		}
		var up []music.Track
		for _, f := range missing {
			if drive && uploadable(f.LocalPath) {
				up = append(up, f)
			}
		}
		if len(up) == 0 {
			post(func() { a.say("add-files-missing", missingFiles(missing)) })
			return
		}
		if !a.mayUpload(uploadQuestion(up)) {
			return
		}
		var items []cloudUpload
		skipped := len(missing) - len(up)
		for _, f := range up {
			u, err := readUpload(f.LocalPath)
			if err != nil {
				skipped++
				continue
			}
			u.Lists = []music.Ref{list}
			items = append(items, u)
		}
		post(func() { a.queueUploads(items, skipped) })
	}()
}

func findingFile(files []music.Track, i int) string {
	if len(files) == 1 {
		return "正在曲库里找《" + files[0].Name + "》…"
	}
	return fmt.Sprintf("正在曲库里找第 %d/%d 首…", i+1, len(files))
}

// addedFiles says how adding songs went. One is named with its artists, for
// the listener to see which song their file was taken for.
func addedFiles(songs []music.Track, err error) string {
	switch {
	case errors.Is(err, music.ErrInPlaylist) && len(songs) == 1:
		return "歌曲已在歌单中"
	case errors.Is(err, music.ErrInPlaylist):
		return "这些歌曲已在歌单中"
	case err != nil:
		return "添加失败，请稍后再试"
	case len(songs) == 1:
		return "已添加到歌单：" + songs[0].Name + " - " + songs[0].ArtistNames()
	}
	return fmt.Sprintf("已添加 %d 首到歌单", len(songs))
}

// missingFiles says that files can go into no playlist.
func missingFiles(files []music.Track) string {
	if len(files) == 1 {
		return "曲库里没有这首歌，云盘也不支持它的格式"
	}
	return fmt.Sprintf("%d 首曲库里没有，云盘也不支持它们的格式", len(files))
}

// uploadListed is how many lines the question lists files in.
const uploadListed = 5

// uploadQuestion asks whether to upload files, and says what comes of it: a
// song of the listener's drive shows to nobody else in their playlist.
func uploadQuestion(files []music.Track) question {
	q := question{action: "上传并加入", icon: iconNote}
	if len(files) == 1 {
		q.title = "上传到云盘后加入歌单？"
		q.detail = "曲库里没有《" + files[0].Name + "》，或者已经下架。上传到你的云盘后才能加入歌单，歌单里的这首歌只有你自己能看到和播放。"
		return q
	}
	q.title = fmt.Sprintf("上传 %d 首到云盘后加入歌单？", len(files))
	q.detail = "曲库里没有这些歌，或者已经下架。上传到你的云盘后才能加入歌单，歌单里的这些歌只有你自己能看到和播放。"
	for i, f := range files {
		if i == uploadListed-1 && len(files) > uploadListed {
			q.more = fmt.Sprintf("还有 %d 首", len(files)-i)
			break
		}
		q.files = append(q.files, filepath.Base(f.LocalPath))
	}
	return q
}

// errNotListed says that a song went up and its playlist did not take it.
var errNotListed = errors.New("not added to the playlist")

// listUploaded adds the song id, just uploaded, to the playlists it went up
// for. One that has it already is as good.
func listUploaded(ctx context.Context, id string, lists []music.Ref) error {
	for _, list := range lists {
		// The listener cancelled it, or signed in as someone else.
		if err := ctx.Err(); err != nil {
			return err
		}
		err := addToPlaylist(list, []music.Track{{Source: list.Source, ID: id}})
		if err != nil && !errors.Is(err, music.ErrInPlaylist) {
			return fmt.Errorf("%w: %w", errNotListed, err)
		}
	}
	return nil
}

// withLists is lists and those of more not in it, in a slice of its own: a
// job's goroutine may be reading the old one.
func withLists(lists, more []music.Ref) []music.Ref {
	out := slices.Clone(lists)
	for _, r := range more {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}
