package store

import (
	"encoding/json"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// StoredTrack includes the host's local path in the on-disk track.
type StoredTrack struct{ music.Track }

type trackJSON struct {
	music.Track
	LocalPath string `json:"localPath,omitempty"`
}

func (t StoredTrack) MarshalJSON() ([]byte, error) {
	return json.Marshal(trackJSON{t.Track, t.LocalPath})
}

func (t *StoredTrack) UnmarshalJSON(b []byte) error {
	var v trackJSON
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	v.Track.LocalPath = v.LocalPath
	t.Track = v.Track
	return nil
}

type Session struct {
	Queue    []StoredTrack   `json:"queue"`
	Order    []int           `json:"order"`
	At       int             `json:"at"`
	Shuffle  bool            `json:"shuffle"`
	Repeat   int             `json:"repeat"`
	Position int64           `json:"position"` // milliseconds
	Radio    *music.Ref      `json:"radio,omitempty"`
	Playlist *PlaylistSource `json:"playlist,omitempty"`
}

type PlaylistSource struct {
	ID    music.Ref          `json:"id"`
	Songs map[music.Ref]bool `json:"songs"`
}

type HistoryEntry struct {
	Track StoredTrack `json:"track"`
	At    int64       `json:"at"` // Unix milliseconds
}

type ResumeSpot struct {
	Song music.Ref `json:"song"`
	At   int64     `json:"at"`   // milliseconds
	When int64     `json:"when"` // Unix seconds
}

type Resume struct {
	// From is historical data. Only Session.Playlist identifies the restored queue.
	From  *music.Ref               `json:"from,omitempty"`
	Spots map[music.Ref]ResumeSpot `json:"spots"`
}

type Heart struct {
	User music.Ref `json:"user"`
	Song music.Ref `json:"song"`
	At   int64     `json:"at"` // Unix seconds
}

type IndexItem struct {
	Track    StoredTrack `json:"track"`
	Path     string      `json:"path"`
	Level    string      `json:"level,omitempty"`
	Size     int64       `json:"size,omitempty"`
	At       time.Time   `json:"at"`
	Tagged   bool        `json:"tagged,omitempty"`
	Matched  bool        `json:"matched,omitempty"`
	Numbered bool        `json:"numbered,omitempty"`
	Keyed    bool        `json:"keyed,omitempty"`
	Grouped  bool        `json:"grouped,omitempty"`
	ModTime  time.Time   `json:"modTime,omitzero"`
}

// LocalItem keeps the file identity separate from any online match.
// Track carries the metadata saved by 1.5, including its online identity if matched.
type LocalItem struct {
	IndexItem
	File  music.Ref  `json:"file"`
	Match *music.Ref `json:"match,omitempty"`
}

type DownloadQueue struct {
	Queue  []StoredTrack    `json:"queue"`
	Failed []FailedDownload `json:"failed"`
	// Imported says the jobs came over from 1.5 and wait, paused, until
	// the app saves the queue again.
	Imported bool `json:"imported,omitempty"`
}

type FailedDownload struct {
	Track  StoredTrack `json:"track"`
	Reason string      `json:"reason"`
}

type UploadJob struct {
	Path   string `json:"path"`
	Title  string `json:"title,omitempty"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Lists are the playlists it goes into once it is up.
	Lists []music.Ref `json:"lists,omitempty"`
}

type UploadQueue struct {
	Queue   []UploadJob `json:"queue"`
	Failed  []UploadJob `json:"failed"`
	Account *music.Ref  `json:"account,omitempty"`
	// Imported: as DownloadQueue's.
	Imported bool `json:"imported,omitempty"`
}

type ListeningMeta struct {
	Since int64 `json:"since"` // Unix milliseconds
}

type ListenEntry struct {
	Track StoredTrack `json:"t"`
	At    int64       `json:"at"` // Unix milliseconds
	Secs  int         `json:"s"`
	Dev   string      `json:"d,omitempty"`
	DevID string      `json:"di,omitempty"`
	Src   string      `json:"src,omitempty"` // Where playback started in the app.
	Told  bool        `json:"n,omitempty"`
}

type NetWeek struct {
	Days [7]int `json:"days"` // Minutes, Sunday first.
	OK   bool   `json:"ok"`
}

type NetWeeks map[int64]NetWeek // Unix seconds at the start of each week.

type OwnCover struct {
	Path string `json:"path"`
	Orig string `json:"orig,omitempty"`
}

type OwnCovers map[string]OwnCover
type Loudness map[string][2]float64 // Gain and peak.
type LoudCurve map[string][]byte

// Settings retains all settings as JSON. SettingIDs describes the fields
// whose representation this package changes.
type Settings map[string]json.RawMessage

type SettingIDs struct {
	LyricShift           map[music.Ref]int         `json:"lyricShift"`
	SceneSong            map[music.Ref]int         `json:"sceneSong"`
	SceneArtist          map[music.Ref]int         `json:"sceneArtist"`
	SidebarPlaylistOrder map[music.Ref][]music.Ref `json:"sidebarPlaylistOrder"`
}
