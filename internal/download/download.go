// Package download keeps the songs the listener saves on disk: where each
// one is, and how to fetch another.
package download

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
	"github.com/nya-owo/cloudy/internal/store/legacy"
)

// Item is a song saved on disk, and what the app knew of it when it was.
// The index keeps its track in NetEase's form, as it has since 1.0
// (legacy.Saved).
type Item struct {
	Track music.Track `json:"-"`
	Path  string      `json:"path"`
	Level string      `json:"level,omitempty"`
	Size  int64       `json:"size,omitempty"`
	At    time.Time   `json:"at"`
	// Tagged says its file carries its title, cover, lyrics and NetEase ID,
	// which Cloudy wrote into it.
	Tagged bool `json:"tagged,omitempty"`
	// Matched says a file the listener put in the folder was found on
	// NetEase: the index knows its song, and the file is left as it is.
	Matched bool `json:"matched,omitempty"`
	// Numbered says the file's track and disc numbers were read into
	// Track (No, Cd), which indexes before 1.2.13 lack: such a file is
	// read once more.
	Numbered bool `json:"numbered,omitempty"`
	// Keyed says the file was read for the song NetEase's own app wrote
	// into its comment ("163 key"), which indexes before 1.4.1 did not:
	// such a file is read once more (#84).
	Keyed bool `json:"keyed,omitempty"`
	// Grouped says the file was read for its album artist (Album.TagArtist),
	// which indexes before 1.5.0 did not: such a file is read once more
	// (#347).
	Grouped bool `json:"grouped,omitempty"`
	// ModTime is when the file was last changed as it was last read: changed
	// since, as by another app writing its tags, it is read again.
	ModTime time.Time `json:"modTime,omitempty"`
}

// itemFields are Item's fields but its track, which is written apart.
type itemFields Item

func (it Item) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Track legacy.Saved `json:"track"`
		*itemFields
	}{legacy.Saved{Track: it.Track}, (*itemFields)(&it)})
}

func (it *Item) UnmarshalJSON(b []byte) error {
	v := struct {
		Track legacy.Saved `json:"track"`
		*itemFields
	}{itemFields: (*itemFields)(it)}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	it.Track = v.Track.Track
	return nil
}

// Store is where the index of the saved songs is kept.
type Store struct {
	Path string
}

// Load returns the songs the index lists; a missing index is no songs.
func (s Store) Load() ([]Item, error) {
	var b json.RawMessage
	err := store.ReadJSON(store.Path(s.Path), &b)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []Item
	if store.Path(s.Path) != s.Path {
		var records []store.IndexItem
		if err := json.Unmarshal(b, &records); err != nil {
			return nil, err
		}
		for _, v := range records {
			items = append(items, Item{v.Track.Track, v.Path, v.Level, v.Size, v.At, v.Tagged, v.Matched, v.Numbered, v.Keyed, v.Grouped, v.ModTime})
		}
	} else if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	out := items[:0]
	for _, it := range items {
		if strings.TrimSpace(it.Path) != "" && it.Track.Name != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

// Save writes the index, replacing the one there atomically enough that a
// crash does not leave half of it.
func (s Store) Save(items []Item) error {
	if store.Path(s.Path) != s.Path {
		var old []Item
		var index []store.IndexItem
		var files []store.LocalItem
		local := filepath.Base(s.Path) == "local-music.json"
		for _, it := range items {
			if legacy.Storable(it.Track) {
				old = append(old, it)
			}
			v := store.IndexItem{Track: store.StoredTrack{Track: it.Track}, Path: it.Path, Level: it.Level, Size: it.Size, At: it.At,
				Tagged: it.Tagged, Matched: it.Matched, Numbered: it.Numbered, Keyed: it.Keyed, Grouped: it.Grouped, ModTime: it.ModTime}
			if local {
				file := store.LocalItem{IndexItem: v, File: legacy.FileRef(it.Path)}
				ref := it.Track.Ref()
				if ref.Source == music.Local {
					file.File = ref
				} else if !ref.IsZero() {
					file.Match = &ref
				}
				files = append(files, file)
			} else {
				index = append(index, v)
			}
		}
		if local {
			return store.Save(s.Path, files, old)
		}
		return store.Save(s.Path, index, old)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".downloads-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return moveFile(name, s.Path)
}

// Progress reports how much of a download has arrived, and how much is
// expected when that is known.
type Progress func(done, total int64)

// client lets tests keep a download off the network.
var client = &http.Client{Timeout: 2 * time.Hour, CheckRedirect: music.CheckRedirect}

// File is a song just saved: where, at what quality, and how big.
type File struct {
	Path  string
	Level string
	Size  int64
}

// Fetch downloads tr at level into dir, as src gives it, and returns what
// was saved: an MP3, FLAC, Ogg Vorbis, WAV or M4A, whichever its bytes say
// it is. Anything else is thrown away rather than kept.
func Fetch(ctx context.Context, src music.Download, tr music.Track, level, dir string, progress Progress) (File, error) {
	return fetch(ctx, src, tr, level, dir, Layout{}, progress)
}

func fetch(ctx context.Context, src music.Download, tr music.Track, level, dir string, l Layout, progress Progress) (File, error) {
	if tr.Source == music.Local || tr.LocalPath != "" {
		return File{}, fmt.Errorf("这首歌已经是本地文件")
	}
	if tr.IsEpisode() {
		return File{}, fmt.Errorf("播客节目不能作为歌曲下载")
	}
	if src == nil {
		return File{}, fmt.Errorf("这首歌不允许下载")
	}
	st, err := src.Stream(music.WithTracks(ctx, tr), tr.ID, level)
	if err != nil {
		return File{}, err
	}
	u, err := url.Parse(st.URL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return File{}, fmt.Errorf("下载地址不可用")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return File{}, err
	}
	tmp, err := os.CreateTemp(dir, partName)
	if err != nil {
		return File{}, err
	}
	tmpName := tmp.Name()
	kept := false
	defer func() {
		tmp.Close()
		if !kept {
			os.Remove(tmpName)
		}
	}()
	// CreateTemp's file is its owner's alone. A song is a file like any in
	// the folder, which others and a media server read too. A drive that
	// keeps no permissions refuses, and needs none.
	tmp.Chmod(0o644)

	done, err := receive(ctx, st, tmp, progress)
	if err != nil {
		return File{}, err
	}
	// Named for what it is, which a source may have told wrong.
	ext, err := formatOf(tmp)
	if err != nil {
		return File{}, err
	}
	if err := tmp.Close(); err != nil {
		return File{}, err
	}
	// Laid out as the listener chose, in folders of its artist or album
	// perhaps (#83); as always, without a choice.
	rel := FileName(tr, ext)
	if l != (Layout{}) {
		rel = l.RelPath(tr, ext)
	}
	path, err := place(tmpName, dir, rel, ext)
	if err != nil {
		return File{}, err
	}
	kept = true
	return File{Path: path, Level: cmp.Or(st.Quality, level), Size: done}, nil
}

// FileName is what a song is called on disk: its artist, then its title, with
// what a file system cannot hold taken out.
func FileName(tr music.Track, ext string) string {
	artist := strings.TrimSpace(tr.ArtistNames())
	if artist == "" {
		artist = "未知歌手"
	}
	title := strings.TrimSpace(tr.Name)
	if title == "" {
		title = "未知歌曲"
	}
	name := clean(artist) + " - " + clean(title)
	name = strings.Trim(name, " ._")
	if name == "" || name == " - " {
		name = "未知歌曲"
	}
	return truncate(name, 120) + "." + strings.TrimPrefix(strings.ToLower(ext), ".")
}

// LyricFileName names one half of a split lyric export using the song's title.
func LyricFileName(tr music.Track, part, ext string) string {
	title := strings.Trim(clean(strings.TrimSpace(tr.Name)), " ._")
	if title == "" {
		title = "未知歌曲"
	}
	return truncate(title, 100) + "-" + part + "." + ext
}

// clean takes out the characters Windows, macOS and Linux refuse in a name,
// and the control characters none of them want.
func clean(name string) string {
	return strings.Map(cleanRune, name)
}

// cleanRune is r in a file's name: '-' for what Windows refuses there, a
// colon above all, which it takes for a stream hidden behind the file.
func cleanRune(r rune) rune {
	switch r {
	case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
		return '-'
	}
	if r < 0x20 || r == 0x7f {
		return -1
	}
	return r
}

// partName is the name, for os.CreateTemp, of a song's file in the download
// folder while it is fetched.
const partName = ".Cloudy-*.part"

// DropParts deletes from dir, and the folders in it, where a song gets its
// tags, what downloads cut short, as by a power cut, left there: files of
// theirs nothing was written to since before.
func DropParts(dir string, before time.Time) {
	filepath.WalkDir(dir, func(path string, f fs.DirEntry, err error) error {
		if err != nil || !f.Type().IsRegular() {
			return nil // a folder that cannot be read holds none of ours
		}
		if ok, _ := filepath.Match(partName, f.Name()); !ok {
			return nil
		}
		if info, err := f.Info(); err == nil && info.ModTime().Before(before) {
			os.Remove(path)
		}
		return nil
	})
}

// nameBytes is how long a name may be in UTF-8, of which a Chinese letter
// takes three: Linux refuses more than 255 bytes, and the format, and the
// " (2)" of a second song by that name, come after it. Windows counts
// letters.
var nameBytes = func() int {
	if runtime.GOOS == "windows" {
		return math.MaxInt
	}
	return 240
}()

// truncate keeps at most n runes, so a long title does not pass what a file
// system takes.
func truncate(name string, n int) string {
	kept := []rune(name)
	kept = kept[:min(n, len(kept))]
	for len(string(kept)) > nameBytes {
		kept = kept[:len(kept)-1]
	}
	if len(string(kept)) == len(name) {
		return name
	}
	return strings.TrimRight(string(kept), " .")
}

// uniquePath keeps a second song of the same name from writing over the
// first: it takes the next free " (2)", " (3)".
func uniquePath(dir, name, ext string) (string, error) {
	base := strings.TrimSuffix(name, "."+ext)
	path := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", err
		}
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).%s", base, i, ext))
	}
}

// moveFile puts a finished file where it belongs. Rename is the way; where
// the file system or a sandbox refuses it, the bytes are copied instead, so
// a download still lands.
func moveFile(from, to string) error {
	// A virus scanner may hold a file just written for a moment.
	if store.RenameRetrying(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	inErr := in.Close()
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(to)
		return copyErr
	}
	if inErr != nil {
		os.Remove(to)
		return inErr
	}
	if closeErr != nil {
		os.Remove(to)
		return closeErr
	}
	os.Remove(from) // or DropParts does, later: the song is there
	return nil
}
