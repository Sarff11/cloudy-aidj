package store

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

func track(t legacy.Track) StoredTrack { return StoredTrack{t.Music()} }

func convertSlice[A, B any](in []A, convert func(A) B) []B {
	if in == nil {
		return nil
	}
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

func refMap[A, B any](in map[int64]A, key func(int64) music.Ref, value func(A) B) map[music.Ref]B {
	if in == nil {
		return nil
	}
	out := make(map[music.Ref]B, len(in))
	for k, v := range in {
		out[key(k)] = value(v)
	}
	return out
}

func same[T any](v T) T { return v }

func sessionV2(old legacy.Session) Session {
	out := Session{
		Queue: convertSlice(old.Queue, track), Order: old.Order, At: old.At,
		Shuffle: old.Shuffle, Repeat: old.Repeat, Position: old.Position,
	}
	if old.Radio != "" {
		out.Radio = &music.Ref{Source: legacy.Source, ID: old.Radio}
	}
	if p := old.Playlist; p != nil {
		out.Playlist = &PlaylistSource{ID: legacy.Ref(p.ID), Songs: refMap(p.Songs, legacy.SongRef, same)}
	}
	return out
}

func historyV2(in []legacy.HistoryEntry) []HistoryEntry {
	return convertSlice(in, func(e legacy.HistoryEntry) HistoryEntry {
		return HistoryEntry{track(e.Track), e.At}
	})
}

func resumeV2(old legacy.Resume) Resume {
	out := Resume{Spots: refMap(old.Spots, legacy.Ref, func(s legacy.ResumeSpot) ResumeSpot {
		return ResumeSpot{legacy.SongRef(s.Song), s.At, s.When}
	})}
	if old.From != nil {
		from := legacy.Ref(*old.From)
		out.From = &from
	}
	return out
}

func heartsV2(in []legacy.Heart) []Heart {
	return convertSlice(in, func(h legacy.Heart) Heart {
		return Heart{legacy.Ref(h.User), legacy.SongRef(h.Song), h.At}
	})
}

func indexV2(i legacy.IndexItem) IndexItem {
	return IndexItem{
		Track: track(i.Track), Path: i.Path, Level: i.Level, Size: i.Size, At: i.At,
		Tagged: i.Tagged, Matched: i.Matched, Numbered: i.Numbered, Keyed: i.Keyed,
		Grouped: i.Grouped, ModTime: i.ModTime,
	}
}

func downloadsV2(in []legacy.IndexItem) []IndexItem { return convertSlice(in, indexV2) }

func localV2(in []legacy.IndexItem) []LocalItem {
	return convertSlice(in, func(i legacy.IndexItem) LocalItem {
		out := LocalItem{IndexItem: indexV2(i)}
		if i.Track.ID < 0 {
			out.File = legacy.SongRef(i.Track.ID)
		} else if i.Path != "" {
			out.File = legacy.FileRef(i.Path)
		}
		if i.Track.ID > 0 {
			match := legacy.Ref(i.Track.ID)
			out.Match = &match
		}
		return out
	})
}

func downloadQueueV2(in legacy.DownloadQueue) DownloadQueue {
	return DownloadQueue{
		Imported: true,
		Queue:    convertSlice(in.Queue, track),
		Failed: convertSlice(in.Failed, func(f legacy.FailedDownload) FailedDownload {
			return FailedDownload{track(f.Track), f.Reason}
		}),
	}
}

func uploadMigration(uid int64, oldPath string) migrator {
	return func(data []byte, dest string, previous FileMigration) error {
		var q legacy.UploadQueue
		if err := decode(data, &q); err != nil {
			return err
		}
		accountID := uid
		if accountID == 0 {
			owner, err := os.ReadFile(oldPath + ".owner")
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if text, ok := strings.CutPrefix(string(owner), fmt.Sprintf("%x ", sha256.Sum256(data))); ok {
				accountID, _ = strconv.ParseInt(text, 10, 64)
			}
		}
		out := UploadQueue{Queue: convertSlice(q.Queue, uploadJobV2), Failed: convertSlice(q.Failed, uploadJobV2), Imported: true}
		if accountID > 0 {
			account := legacy.Ref(accountID)
			out.Account = &account
		}
		return keepV2(dest, out, previous)
	}
}

func uploadJobV2(job legacy.UploadJob) UploadJob {
	return UploadJob{Path: job.Path, Title: job.Title, Artist: job.Artist, Album: job.Album, Size: job.Size, Reason: job.Reason}
}

func listeningV2(in []legacy.ListenEntry) []ListenEntry {
	return convertSlice(in, func(e legacy.ListenEntry) ListenEntry {
		return ListenEntry{track(e.Track), e.At, e.Secs, e.Dev, e.DevID, e.Src, e.Told}
	})
}

func coversV2(data []byte, dest string, previous FileMigration) error {
	var old legacy.OwnCovers
	if err := decode(data, &old); err != nil {
		return err
	}
	out := make(OwnCovers, len(old))
	for k, v := range old {
		if id, ok := strings.CutPrefix(k, "playlist:"); ok {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return err
			}
			k = PlaylistCoverKey(legacy.Ref(n))
		}
		out[k] = OwnCover(v)
	}
	return mergeV2(mergeCovers)(dest, out, previous)
}

// PlaylistCoverKey is the key of a playlist in OwnCovers.
func PlaylistCoverKey(ref music.Ref) string { return "playlist:" + ref.Key() }

func settingsV2(data []byte, dest string, previous FileMigration) error {
	var out Settings
	var ids legacy.SettingIDs
	if err := decode(data, &out); err != nil {
		return err
	}
	if err := decode(data, &ids); err != nil {
		return err
	}
	converted := map[string]any{
		"lyricShift":  refMap(ids.LyricShift, legacy.SongRef, same),
		"sceneSong":   refMap(ids.SceneSong, legacy.SongRef, same),
		"sceneArtist": refMap(ids.SceneArtist, legacy.Ref, same),
		"sidebarPlaylistOrder": refMap(ids.SidebarPlaylistOrder, legacy.Ref, func(ids []int64) []music.Ref {
			return convertSlice(ids, legacy.Ref)
		}),
	}
	for key, value := range converted {
		if _, exists := out[key]; exists {
			data, err := json.Marshal(value)
			if err != nil {
				return err
			}
			out[key] = data
		}
	}
	return keepV2(dest, out, previous)
}

func netWeeksV2(old legacy.NetWeeks) NetWeeks {
	if old == nil {
		return nil
	}
	out := make(NetWeeks, len(old))
	for week, v := range old {
		out[week] = NetWeek(v)
	}
	return out
}
