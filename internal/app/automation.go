package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/drive"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// Automation lets tools on this computer operate Cloudy as the listener
// would: Claude Code or Codex, through the cloudy-dev MCP server. They read
// what the app shows and does (automationState, ui_inspect), and act
// through its commands or its controls, with input the windows take as
// they take the mouse's and the keyboard's, out of sight too. It listens
// on a socket only the listener's account can reach (automation_server.go),
// always: there is no setting for it.

// automationProtocol is the version of the requests and answers: 5 names
// things by source and string ID (automationRef). The MCP server greets
// with it (hello), and a connection that greets with another is refused.
const automationProtocol = 5

// automationDriving counts the AI control requests being carried out:
// what they do happens in the window as it is, out of sight too, and
// brings no window to the front nor takes the keyboard (showMain), as a
// person's same press would (opening Settings shows the main window).
// The show and restore actions are how the AI brings one back.
var automationDriving atomic.Int32

// automationLast is when the last AI control request ended, in Unix
// nanoseconds: what it set going finishes after it (a window posted to
// show, an animation), still the AI's.
var automationLast atomic.Int64

// automationEnd ends a request automationDriving counted.
func automationEnd() {
	automationLast.Store(time.Now().UnixNano())
	automationDriving.Add(-1)
}

// automationQuiet reports whether what the app does now is the AI's, a
// request being carried out or one just ended: windows show behind what
// the listener works in, taking no keyboard, and the main window and
// the Mini window swap with no animation over the desktop.
func automationQuiet() bool {
	return automationDriving.Load() > 0 || time.Since(time.Unix(0, automationLast.Load())) < 2*time.Second
}

// showPanel shows win, a panel that takes the keyboard, opened from a small
// window. The AI's in an isolated profile, a test beside the listener's own
// work, stays hidden: it is driven and captured all the same.
func showPanel(win *mygo.Window) {
	if isolatedProfile && automationQuiet() {
		return
	}
	win.Show()
}

func init() {
	// Input sent here moves no cursor on the screen, yet Now Playing calms
	// while the screen's cursor stands still (np_calm.go): the pointer is
	// where automation left it, until the real cursor moves.
	screen := npCursor
	npCursor = func() mygo.Point {
		real := screen()
		automationCursor.Lock()
		defer automationCursor.Unlock()
		if real != automationCursor.real {
			automationCursor.real, automationCursor.set = real, false
		}
		if automationCursor.set {
			return automationCursor.at
		}
		return real
	}
}

// automationCursor is where automation input last left the pointer, on the
// screen, and where the screen's cursor was then.
var automationCursor struct {
	sync.Mutex
	at, real mygo.Point
	set      bool
}

// movedPointer records where input to w left the pointer.
func movedPointer(w *mygo.Window, p *drive.Point) {
	if p == nil {
		return
	}
	var cb mygo.Rectangle
	mygo.RunOnMain(func() { cb = w.ContentBounds() })
	automationCursor.Lock()
	automationCursor.at = mygo.Point{X: cb.X + int(math.Round(p.X)), Y: cb.Y + int(math.Round(p.Y))}
	automationCursor.set = true
	automationCursor.Unlock()
}

type automationRequest struct {
	Action string `json:"action"`
	// Protocol is the version hello greets with; the requests after it
	// leave it out.
	Protocol int         `json:"protocol,omitempty"`
	Window   string      `json:"window,omitempty"`
	UI       drive.Input `json:"ui,omitzero"`
	Page     string      `json:"page,omitempty"`
	// Source and ID name a thing at a source, as two strings: the ID is
	// the source's own, as it is (leading zeros, separators, digits past
	// what a JSON number keeps). A number in their place is refused.
	Source     string   `json:"source,omitempty"`
	ID         string   `json:"id,omitempty"`
	Query      string   `json:"query,omitempty"`
	Paths      []string `json:"paths,omitempty"`
	PositionMS *int64   `json:"position_ms,omitempty"`
	Volume     *float64 `json:"volume,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
	// Focus brings a window shown or restored to the front, with the
	// keyboard; without it, it shows behind what the listener works in.
	Focus  bool `json:"focus,omitempty"`
	Index  *int `json:"index,omitempty"`
	Width  int  `json:"width,omitempty"`
	Height int  `json:"height,omitempty"`
	// Args holds what a command added after these fields takes, as its
	// entry in automationActions says: the MCP server passes it on as is.
	Args map[string]any `json:"args,omitempty"`
}

type automationResponse struct {
	Protocol int              `json:"protocol,omitempty"`
	Error    string           `json:"error,omitempty"`
	App      *automationApp   `json:"app,omitempty"`
	State    *automationState `json:"state,omitempty"`
	UI       *drive.Result    `json:"ui,omitempty"`
	PNG      []byte           `json:"png,omitempty"`
}

// automationApp tells the MCP server which Cloudy it reached.
type automationApp struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	PID      int    `json:"pid"`
	Exe      string `json:"exe"`
	Isolated bool   `json:"isolated"`
	// Actions, Pages and Sources are the commands, pages and sources this
	// Cloudy offers (automationCatalog), so that a server built before
	// them can still offer them.
	Actions []automationActionInfo `json:"actions"`
	Pages   []string               `json:"pages"`
	Sources []automationSourceInfo `json:"sources"`
}

// automationRef is a music.Ref as the protocol writes it, two strings:
// a music.Ref writes itself as its Key, one string (MarshalText).
type automationRef music.Ref

// refOf is r as the protocol writes it, nil for none.
func refOf(r music.Ref) *automationRef {
	if r.IsZero() {
		return nil
	}
	out := automationRef(r)
	return &out
}

// automationTrack is a track as app_state shows it: source and id are
// what play_song and set_liked take back.
type automationTrack struct {
	Source    string `json:"source"`
	ID        string `json:"id"`
	EpisodeID string `json:"episode_id,omitempty"`
	Name      string `json:"name"`
	Artist    string `json:"artist,omitempty"`
	Duration  int64  `json:"duration_ms"`
	Local     bool   `json:"local"`
}

type automationWindow struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Visible   bool   `json:"visible"`
	Minimized bool   `json:"minimized"`
}

type automationState struct {
	Page string `json:"page"`
	// PageRef is what a page of one thing shows (playlist, album, artist,
	// user, podcast); PageSource the source another page of a source's is
	// of. A page of none's has neither.
	PageRef    *automationRef `json:"page_ref,omitempty"`
	PageSource string         `json:"page_source,omitempty"`
	Search     string         `json:"search,omitempty"`
	SearchKind string         `json:"search_kind,omitempty"`
	NowPlaying bool           `json:"now_playing"`
	// NowPlayingCalm is Now Playing faded to its calm view after the
	// pointer stood still: the first press only wakes it (np_calm.go).
	NowPlayingCalm bool `json:"now_playing_calm,omitempty"`
	Settings       bool `json:"settings"`
	QueueOpen      bool `json:"queue_open"`
	// SongRecognition is the 听歌识曲 dialog (Windows), Recognizing whether
	// it is capturing or matching now, RecognitionSource whose it is.
	SongRecognition   bool   `json:"song_recognition"`
	Recognizing       bool   `json:"recognizing,omitempty"`
	RecognitionSource string `json:"recognition_source,omitempty"`
	SignedIn          bool   `json:"signed_in"`
	User              string `json:"user,omitempty"`
	// UserRef is the account signed in.
	UserRef    *automationRef    `json:"user_ref,omitempty"`
	Playing    bool              `json:"playing"`
	Loading    bool              `json:"loading"`
	Ready      bool              `json:"ready"`
	PositionMS int64             `json:"position_ms"`
	DurationMS int64             `json:"duration_ms"`
	Volume     float64           `json:"volume"`
	PlayMode   string            `json:"play_mode"`
	CanLike    bool              `json:"can_like"`
	Liked      bool              `json:"liked"`
	Track      *automationTrack  `json:"track,omitempty"`
	Queue      []automationTrack `json:"queue"`
	QueueCount int               `json:"queue_count"`
	// LyricsInfo follows Track. Only get_lyrics includes the lines.
	LyricsInfo *automationLyricsInfo `json:"lyrics_info,omitempty"`
	Lyrics     *automationLyrics     `json:"lyrics,omitempty"`
	// SearchResults, Playlist and PlaylistRef answer search and
	// play_playlist alone: a search that found nothing answers [].
	SearchResults []automationTrack  `json:"search_results,omitzero"`
	Playlist      string             `json:"playlist,omitempty"`
	PlaylistRef   *automationRef     `json:"playlist_ref,omitempty"`
	PlaybackError string             `json:"playback_error,omitempty"`
	Windows       []automationWindow `json:"windows"`
	// Output is the format the audio output plays in while it is open.
	Output *automationOutput `json:"output,omitempty"`
	// Together is the 一起听 room the listener is in, if any.
	Together *automationTogether `json:"together,omitempty"`
	// Transition is how the last smart transition was planned, in words.
	Transition string `json:"transition,omitempty"`
}

// automationTogether is a 一起听 room as app_state shows it.
type automationTogether struct {
	Room      automationRef `json:"room"`
	Connected bool          `json:"connected"`
	Partner   string        `json:"partner,omitempty"`
	Unstable  bool          `json:"unstable,omitempty"`
	PanelOpen bool          `json:"panel_open,omitempty"`
	// TheirSong and TheirMS are where the other member was last known
	// to be.
	TheirSong *automationRef `json:"their_song,omitempty"`
	TheirMS   int64          `json:"their_ms,omitempty"`
}

// automationOutput is the audio output's format: exclusive with the
// device to itself, else shared, with why where exclusive was asked for.
type automationOutput struct {
	Rate      int    `json:"rate"`
	Bits      int    `json:"bits"`
	Float     bool   `json:"float,omitempty"`
	Channels  int    `json:"channels"`
	Exclusive bool   `json:"exclusive"`
	Shared    string `json:"shared,omitempty"`
}

var automationPlayModes = [...]string{
	player.ModeOrder: "order", player.ModeLoop: "loop", player.ModeOne: "one", player.ModeShuffle: "shuffle",
}

var automationPages = [...]string{
	pageHome: "home", pageDaily: "daily", pageCharts: "charts", pagePlaylist: "playlist",
	pageSearch: "search", pageFM: "fm", pageArtist: "artist", pageAlbum: "album", pageUser: "user",
	pagePodcast: "podcast", pagePodcasts: "podcasts", pageDownloads: "downloads", pageRecent: "recent",
	pageCloud: "cloud", pageStyle: "style", pageLocal: "local", pageWeek: "week", pageHistoryDaily: "history_daily",
}

// automationEntityPage reports whether a page of kind k shows one thing,
// which navigate names by source and id.
func automationEntityPage(k pageKind) bool {
	switch k {
	case pagePlaylist, pageAlbum, pageArtist, pageUser, pagePodcast:
		return true
	}
	return false
}

// automationFetched is what a command fetched off the main thread, and
// the source it fetched from (src nil for files).
type automationFetched struct {
	target   automationSrc
	tracks   []music.Track
	found    []automationTrack
	playlist string
	listRef  music.Ref
}

// automate answers a request of the MCP server. It runs off the main
// thread: input waits between its presses and releases for frames to draw.
func (a *app) automate(req automationRequest) (resp automationResponse, err error) {
	// Commands that ask a source or the disk do so here, off the main
	// thread, and are carried out on it below.
	var f automationFetched
	var catalog automationApp
	switch req.Action {
	case "hello":
		catalog.Actions, catalog.Pages, catalog.Sources = automationCatalog()
	case "play_files", "search", "play_song", "play_playlist":
		if f, err = a.automationFetch(req); err != nil {
			return resp, err
		}
	}
	var capture, uiWin *mygo.Window
	err = errors.New("Cloudy event loop has stopped")
	mygo.RunOnMain(func() {
		switch req.Action {
		case "hello":
			resp.Protocol = automationProtocol
			exe, _ := os.Executable()
			catalog.Name, catalog.Version, catalog.PID, catalog.Exe, catalog.Isolated = mygo.App.Name(), mygo.App.Version(), os.Getpid(), exe, isolatedProfile
			resp.App = &catalog
			err = nil
		case "state":
			err = nil
		case "get_lyrics":
			// Reading lyrics, like polling state, must not quiet the
			// listener's next window action.
			resp.State, err = a.automationGetLyrics(req)
			return
		case "quit":
			if !isolatedProfile {
				err = errors.New("only an isolated profile quits through automation")
				return
			}
			err = nil
		case "capture":
			// Drawn off the main thread (below), out of sight too.
			capture, err = a.automationWindow(req.Window)
			return
		case "play_files", "search", "play_song", "play_playlist":
			err = a.automationPlay(req, f)
		case "ui":
			// The input itself goes off the main thread (below): it waits
			// between presses, moves and releases for frames to draw.
			uiWin, err = a.automationWindow(req.Window)
			return
		default:
			automationDriving.Add(1)
			err = a.automationAction(req)
			automationEnd()
		}
		if err == nil {
			state := a.automationState()
			state.SearchResults, state.Playlist, state.PlaylistRef = f.found, f.playlist, refOf(f.listRef)
			resp.State = &state
		}
	})
	if uiWin != nil && err == nil {
		var result drive.Result
		automationDriving.Add(1)
		result, err = drive.Do(uiWin, req.UI)
		automationEnd()
		resp.UI = &result
		if err == nil {
			movedPointer(uiWin, result.Pointer)
		}
		if err == nil && req.UI.Action != "inspect" {
			mygo.RunOnMain(func() {
				state := a.automationState()
				resp.State = &state
			})
		}
	}
	if capture != nil && err == nil {
		resp.PNG, err = drive.Capture(capture)
	}
	return
}

// automationFetch fetches what play_files, search, play_song and
// play_playlist take, off the main thread: from the disk, or from the
// source the request names, and that one alone.
func (a *app) automationFetch(req automationRequest) (automationFetched, error) {
	var f automationFetched
	switch req.Action {
	case "play_files":
		if len(req.Paths) == 0 || len(req.Paths) > 32 {
			return f, errors.New("invalid_args: provide 1 to 32 absolute paths to local audio files")
		}
		for _, path := range req.Paths {
			if !filepath.IsAbs(path) {
				return f, errors.New("invalid_args: audio paths must be absolute")
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				return f, fmt.Errorf("not_found: audio file unavailable: %s", filepath.Base(path))
			}
		}
		tracks, skipped := droppedTracks(req.Paths, "")
		if skipped != 0 || len(tracks) != len(req.Paths) {
			return f, errors.New("unsupported: one or more paths are not supported audio files")
		}
		f.tracks = tracks
	case "search":
		s, err := automationTarget(req.Source, req.Action)
		if err != nil {
			return f, err
		}
		f.target = s
		q, limit, err := automationSearchArgs(req.Query, req.Args)
		if err != nil {
			return f, err
		}
		res, err := sourceSearch(route{ref: music.Ref{Source: s.id}, query: q, kind: music.SearchTracks}, limit, 0)
		if err != nil {
			return f, automationFailed("search", err)
		}
		songs := res.Tracks[:min(len(res.Tracks), limit)]
		f.found = make([]automationTrack, 0, len(songs))
		for _, tr := range songs {
			f.found = append(f.found, describeAutomationTrack(tr))
		}
	case "play_song":
		s, err := automationTarget(req.Source, req.Action)
		if err != nil {
			return f, err
		}
		f.target = s
		if req.ID == "" {
			return f, errors.New("invalid_ref: play_song requires source and id")
		}
		songs, err := sourceDetails(s.id, []string{req.ID})
		if err != nil {
			return f, automationFailed("song lookup", err)
		}
		// The song asked for, by its ID as it is: not one the source
		// answered for another (its number without the leading zeros).
		i := slices.IndexFunc(songs, func(t music.Track) bool { return t.ID == req.ID })
		if i < 0 {
			return f, fmt.Errorf("not_found: %s has no song %q", s.id, req.ID)
		}
		f.tracks = songs[i : i+1]
	case "play_playlist":
		return f, a.automationPlaylist(req, &f)
	}
	return f, nil
}

// automationPlay carries out on the main thread what automationFetch
// fetched, unless the source it came from went or changed meanwhile: what
// it answered is dropped then, and nothing plays.
func (a *app) automationPlay(req automationRequest, f automationFetched) error {
	if f.target.src != nil {
		if s, err := automationTarget(f.target.id, req.Action); err != nil || s.src != f.target.src {
			return fmt.Errorf("stale_target: %s changed while %s waited for it", f.target.id, req.Action)
		}
	}
	switch req.Action {
	case "play_files":
		a.playList(f.tracks, false)
	case "play_song":
		a.pl.PlayNow(f.tracks[0])
	case "play_playlist":
		a.playList(f.tracks, automationBoolArg(req.Args, "shuffle"))
	}
	return nil
}

// automationFailed is err of what a source was asked, after the code of
// its kind.
func automationFailed(what string, err error) error {
	for _, k := range []struct {
		err  error
		code string
	}{
		{music.ErrNoSource, "no_source"}, {music.ErrUnsupported, "unsupported"},
		{music.ErrSignIn, "sign_in"}, {music.ErrUnavailable, "not_found"},
	} {
		if errors.Is(err, k.err) {
			return fmt.Errorf("%s: %s failed: %w", k.code, what, err)
		}
	}
	return fmt.Errorf("%s failed: %w", what, err)
}

func (a *app) automationWindow(name string) (*mygo.Window, error) {
	var w *mygo.Window
	switch name {
	case "", "main":
		w = a.win
	case "mini":
		w = a.miniWin
	case "lyrics":
		w = a.deskWin
	case "mini-panel":
		w = a.more.miniMore.win
	case "lyrics-panel":
		w = a.desk.moreWin
	default:
		return nil, fmt.Errorf("unknown window %q", name)
	}
	if w == nil || w.IsDestroyed() {
		return nil, fmt.Errorf("window %q is not open", name)
	}
	return w, nil
}

// automationCanLike reports whether set_liked can set tr's heart, as the
// heart under the listener's pointer would: signed in, tr of a source
// whose hearts the app keeps, that likes a track such as tr.
func (a *app) automationCanLike(tr *music.Track) bool {
	if a.profile == nil || tr == nil || heartless(tr) {
		return false
	}
	what := "like"
	if tr.IsEpisode() {
		what = "likeEpisode"
	}
	s, err := automationTarget(tr.Source, "set_liked")
	return err == nil && s.can(what)
}

// automationCurrent is the track playing, which the request names by
// source and id, and args.episode_id for an episode: one changed since
// the caller read app_state is refused.
func (a *app) automationCurrent(req automationRequest) (*music.Track, error) {
	if !music.ValidSource(req.Source) || req.ID == "" {
		return nil, fmt.Errorf("invalid_ref: %s requires source and id of the current track", req.Action)
	}
	episode, err := automationStringArg(req.Args, "episode_id")
	if err != nil {
		return nil, err
	}
	want := music.TrackKey{Ref: music.Ref{Source: req.Source, ID: req.ID}, EpisodeID: episode}
	if tr := a.pl.Current(); tr != nil && tr.Key() == want {
		return tr, nil
	}
	return nil, fmt.Errorf("stale_target: %s is not the current track", want.Key())
}

func (a *app) automationAction(req automationRequest) error {
	switch req.Action {
	case "navigate":
		r, err := automationRoute(req)
		if err != nil {
			return err
		}
		a.settingsView.open = false
		if r.page == pageSearch {
			a.searchFor(r)
		} else {
			a.open(r)
		}
	case "back":
		a.back()
	case "forward":
		a.goForward()
	case "open_settings":
		a.openSettings()
	case "close_settings":
		a.settingsView.open = false
	case "open_now_playing", "open_queue":
		if a.pl.Current() == nil {
			return errors.New("load a track before opening Now Playing")
		}
		a.settingsView.open = false
		a.nowPlaying = true
		if req.Action == "open_queue" {
			a.npPane = paneQueue
		}
	case "open_song_recognition":
		if _, err := automationTarget(req.Source, req.Action); err != nil {
			return err
		}
		a.settingsView.open = false
		a.openSongRecognition()
	case "close_song_recognition":
		if _, err := automationTarget(req.Source, req.Action); err != nil {
			return err
		}
		a.closeSongRecognition()
	case "close_now_playing":
		a.nowPlaying = false
	case "open_mini":
		if a.miniWin == nil || !a.miniWin.IsVisible() {
			a.showMini()
		}
	case "close_mini":
		if a.miniWin != nil {
			a.closeMini()
		}
	case "set_desktop_lyrics":
		if req.Enabled == nil {
			return errors.New("set_desktop_lyrics requires enabled")
		}
		if a.settings.DeskLyrics != *req.Enabled {
			a.toggleDeskLyrics()
		}
	case "pause", "resume":
		if a.pl.Current() == nil {
			return errors.New("there is no current track")
		}
		if a.pl.Playing() != (req.Action == "resume") {
			a.pl.TogglePlay()
		}
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "set_liked":
		if _, err := automationTarget(req.Source, req.Action); err != nil {
			return err
		}
		if req.Enabled == nil {
			return errors.New("invalid_args: set_liked requires enabled")
		}
		if a.profile == nil {
			return errors.New("sign_in: set_liked needs a signed-in account")
		}
		tr, err := a.automationCurrent(req)
		if err != nil {
			return err
		}
		if !a.automationCanLike(tr) {
			return fmt.Errorf("unsupported: %s does not like this track", req.Source)
		}
		if a.isLiked(tr) != *req.Enabled {
			a.toggleLike(tr)
		}
	case "set_play_mode":
		name, _ := req.Args["mode"].(string)
		mode := slices.Index(automationPlayModes[:], name)
		if mode < 0 {
			return errors.New("set_play_mode requires args.mode: order, loop, one or shuffle")
		}
		a.pl.SetMode(player.PlayMode(mode))
	case "play_queue_item":
		if req.Index == nil || *req.Index < 0 || *req.Index >= len(a.pl.Queue()) {
			return errors.New("queue index is outside the current queue")
		}
		a.pl.Jump(*req.Index)
	case "together_open", "together_create", "together_join", "together_leave":
		if err := a.automationTogether(req); err != nil {
			return err
		}
	case "seek":
		if req.PositionMS == nil || *req.PositionMS < 0 || *req.PositionMS > a.pl.Duration().Milliseconds() || !a.pl.Ready() {
			return errors.New("seek requires a ready track and a position_ms inside it")
		}
		a.pl.Seek(time.Duration(*req.PositionMS) * time.Millisecond)
	case "set_volume":
		if req.Volume == nil || math.IsNaN(*req.Volume) || *req.Volume < 0 || *req.Volume > 1 {
			return errors.New("volume must be from 0 through 1")
		}
		a.nudgeVolume(*req.Volume - a.volume)
	case "show", "hide", "minimize", "restore", "resize":
		w, err := a.automationWindow(req.Window)
		if err != nil {
			return err
		}
		switch req.Action {
		case "show", "restore":
			if req.Focus {
				w.Restore()
				w.Show()
				w.Focus()
			} else {
				// Restored from the tray or the taskbar without taking the
				// listener's keyboard or coming to the front.
				w.ShowInactive()
			}
		case "hide":
			w.Hide()
		case "minimize":
			w.Minimize()
		case "resize":
			if req.Width < 1 || req.Width > 3840 || req.Height < 1 || req.Height > 2160 {
				return errors.New("resize requires width 1–3840 and height 1–2160 in DIPs")
			}
			w.SetContentSize(req.Width, req.Height)
		}
	default:
		return fmt.Errorf("invalid_args: unknown application action %q; this Cloudy has: %s", req.Action, automationActionNames())
	}
	a.syncThumbs()
	a.redraw()
	return nil
}

// automationTogether carries out the 一起听 commands at the source the
// request names (the account's, automationNeeds), signed in, on the
// track or the room the request names, as it still is.
func (a *app) automationTogether(req automationRequest) error {
	if _, err := automationTarget(req.Source, req.Action); err != nil {
		return err
	}
	if a.profile == nil {
		return fmt.Errorf("sign_in: %s needs a signed-in account", req.Action)
	}
	t := &a.together
	switch req.Action {
	case "together_open", "together_create":
		tr, err := a.automationCurrent(req)
		if err != nil {
			return err
		}
		if req.Action == "together_open" {
			a.settingsView.open = false
			a.openTogether(tr)
			return nil
		}
		if t.in {
			return errors.New("stale_target: already in a 一起听 room")
		}
		a.togetherCreate(tr, "")
	case "together_join":
		link, err := automationStringArg(req.Args, "link")
		if err != nil {
			return err
		}
		if link == "" {
			return errors.New("invalid_args: together_join requires args.link")
		}
		if t.in {
			return errors.New("stale_target: already in a 一起听 room")
		}
		a.togetherJoin(link)
	case "together_leave":
		if req.ID == "" {
			return errors.New("invalid_ref: together_leave requires source and id of the room")
		}
		if !t.in || t.room.ID != req.ID {
			return fmt.Errorf("stale_target: not in the 一起听 room %q", req.ID)
		}
		a.togetherLeave()
	}
	return nil
}

// automationRoute is the page navigate asks for: a page of a source's
// takes the source, and a page of one thing its id too, as it is.
func automationRoute(req automationRequest) (route, error) {
	i := slices.Index(automationPages[:], req.Page)
	if req.Page == "" || i < 0 {
		return route{}, fmt.Errorf("invalid_args: unknown Cloudy page %q", req.Page)
	}
	r := route{page: pageKind(i)}
	what := "page:" + req.Page
	if automationNeeds[what] == nil {
		if req.Source != "" || req.ID != "" {
			return route{}, fmt.Errorf("invalid_args: %s takes no source or id", req.Page)
		}
		return r, nil
	}
	s, err := automationTarget(req.Source, what)
	if err != nil {
		return route{}, err
	}
	if automationEntityPage(r.page) {
		if req.ID == "" {
			return route{}, fmt.Errorf("invalid_ref: %s requires source and id", req.Page)
		}
		r.ref = music.Ref{Source: s.id, ID: req.ID}
		return r, nil
	}
	if req.ID != "" {
		return route{}, fmt.Errorf("invalid_args: %s takes no id", req.Page)
	}
	if r.page == pageSearch {
		q := strings.TrimSpace(req.Query)
		if q == "" || len(q) > 512 {
			return route{}, errors.New("invalid_args: search requires a query up to 512 UTF-8 bytes")
		}
		kind, err := automationStringArg(req.Args, "kind")
		if err != nil {
			return route{}, err
		}
		r.ref, r.query, r.kind = music.Ref{Source: s.id}, q, music.SearchKind(cmp.Or(kind, string(music.SearchTracks)))
		known := false
		for _, k := range searchKinds {
			known = known || k.kind == r.kind
		}
		switch {
		case !known:
			return route{}, fmt.Errorf("invalid_args: unknown search kind %q", kind)
		case r.kind == music.SearchUsers && s.ext.Social == nil:
			return route{}, fmt.Errorf("unsupported: %s has no users to search", s.id)
		}
	}
	return r, nil
}

func describeAutomationTrack(tr music.Track) automationTrack {
	var artists []string
	for _, artist := range tr.Artists {
		artists = append(artists, artist.Name)
	}
	return automationTrack{Source: tr.Source, ID: tr.ID, EpisodeID: tr.EpisodeID, Name: tr.Name, Artist: strings.Join(artists, " / "),
		Duration: tr.Duration, Local: tr.LocalPath != ""}
}

func (a *app) automationState() automationState {
	page := "unknown"
	if a.route.page >= 0 && int(a.route.page) < len(automationPages) {
		page = automationPages[a.route.page]
	}
	queue := a.pl.Queue()
	out := automationState{
		Page: page, NowPlaying: a.nowPlaying,
		NowPlayingCalm: a.nowPlaying && a.more.npCalm.calm,
		Settings:       a.settingsView.open, QueueOpen: a.nowPlaying && a.npPane == paneQueue, SignedIn: a.profile != nil,
		SongRecognition: a.songRecognition.open, Recognizing: a.songRecognition.cancel != nil,
		Playing: a.pl.Playing(), Loading: a.pl.Loading(), Ready: a.pl.Ready(),
		PlayMode:   automationPlayModes[a.pl.Mode()],
		PositionMS: a.pl.Position().Milliseconds(), DurationMS: a.pl.Duration().Milliseconds(),
		Volume: a.volume, PlaybackError: a.pl.Err(), Transition: a.pl.LastJoin(), QueueCount: len(queue), Queue: make([]automationTrack, 0, min(len(queue), 100)),
	}
	switch r := a.route; {
	case automationNeeds["page:"+page] == nil:
		// A page of no source's.
	case r.page == pageSearch:
		out.PageSource, out.Search, out.SearchKind = r.searchSource(), r.query, string(cmp.Or(r.kind, music.SearchTracks))
	case r.page == pageRecent:
		out.PageSource = music.Local
	case automationEntityPage(r.page):
		out.PageRef = refOf(r.ref)
	default:
		out.PageSource = accountSource()
	}
	if out.SongRecognition {
		out.RecognitionSource = accountSource()
	}
	if a.profile != nil {
		out.User, out.UserRef = a.profile.Name, refOf(music.Ref{Source: accountSource(), ID: a.profile.ID})
	}
	if f, open := audio.OutputFormat(); open {
		out.Output = &automationOutput{Rate: f.Rate, Bits: f.Bits, Float: f.Float, Channels: f.Channels, Exclusive: f.Exclusive}
		if f.Shared != nil {
			out.Output.Shared = f.Shared.Error()
		}
	}
	if track := a.pl.Current(); track != nil {
		current := describeAutomationTrack(*track)
		out.Track = &current
		out.LyricsInfo = a.automationLyricsInfo(track.Ref())
		out.CanLike = a.automationCanLike(track)
		out.Liked = out.CanLike && a.isLiked(track)
	}
	for _, track := range queue[:min(len(queue), 100)] {
		out.Queue = append(out.Queue, describeAutomationTrack(track))
	}
	if t := &a.together; t.in {
		out.Together = &automationTogether{Room: automationRef{Source: accountSource(), ID: t.room.ID}, Connected: t.room.Connected,
			Unstable: t.unstable, PanelOpen: t.open, TheirSong: refOf(music.Ref{Source: accountSource(), ID: t.them.song}),
			TheirMS: t.them.posAt(time.Now()).Milliseconds()}
		if m, ok := a.togetherPartner(); ok {
			out.Together.Partner = m.Name
		}
	}
	for _, name := range []string{"main", "mini", "lyrics", "mini-panel", "lyrics-panel"} {
		if w, err := a.automationWindow(name); err == nil {
			x, y := drive.Size(w)
			out.Windows = append(out.Windows, automationWindow{Name: name, Title: w.Title(), Width: x, Height: y, Visible: w.IsVisible(), Minimized: w.IsMinimized()})
		}
	}
	return out
}

func automationSearchArgs(query string, args map[string]any) (string, int, error) {
	q := strings.TrimSpace(query)
	if q == "" || len(q) > 512 {
		return "", 0, errors.New("invalid_args: search requires a query up to 512 UTF-8 bytes")
	}
	limit := 10
	if args != nil {
		switch v := args["limit"].(type) {
		case float64:
			if v > 0 {
				limit = int(v)
			}
		case int:
			if v > 0 {
				limit = v
			}
		}
	}
	if limit > 30 {
		limit = 30
	}
	return q, limit, nil
}

func automationBoolArg(args map[string]any, key string) bool {
	if args == nil {
		return false
	}
	v, _ := args[key].(bool)
	return v
}

// automationStringArg is args[key], "" where it isn't given.
func automationStringArg(args map[string]any, key string) (string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("invalid_args: args.%s must be a string", key)
	}
	return s, nil
}

// automationPlaylist fetches the playlist play_playlist names, at the
// source it names: by id, or by a query that names one of the user's own
// or saved playlists there. A query that names none of them, or several,
// plays nothing: the error lists playlists to pass back by id, so a
// stranger's playlist never replaces the queue on a guess.
func (a *app) automationPlaylist(req automationRequest, f *automationFetched) error {
	s, err := automationTarget(req.Source, req.Action)
	if err != nil {
		return err
	}
	f.target = s
	q := strings.TrimSpace(req.Query)
	switch {
	case req.ID != "" && q != "":
		return errors.New("invalid_args: play_playlist takes id or query, not both")
	case req.ID == "" && (q == "" || len(q) > 512):
		return errors.New("invalid_ref: play_playlist requires source and id, or source and a query up to 512 UTF-8 bytes")
	}
	id := req.ID
	if id == "" {
		matches := matchUserPlaylists(a.automationOwnPlaylists(s), q)
		if len(matches) != 1 {
			if len(matches) == 0 && s.can("search") {
				res, err := sourceSearch(route{ref: music.Ref{Source: s.id}, query: q, kind: music.SearchPlaylists}, 5, 0)
				if err != nil {
					return automationFailed("playlist search", err)
				}
				matches = res.Playlists[:min(len(res.Playlists), 5)]
			}
			if len(matches) == 0 {
				return fmt.Errorf("not_found: no playlist of %s matches %q", s.id, q)
			}
			return automationAmbiguous(s.id, matches[:min(len(matches), 8)])
		}
		id = matches[0].ID
	}
	f.listRef = music.Ref{Source: s.id, ID: id}
	pl, err := sourcePlaylist(f.listRef)
	if err != nil {
		return automationFailed("playlist lookup", err)
	}
	if len(pl.Tracks) == 0 {
		return fmt.Errorf("not_found: playlist %q of %s has no tracks", id, s.id)
	}
	f.tracks, f.playlist = pl.Tracks, pl.Name
	return nil
}

// automationAmbiguous is the error of a query naming no single playlist:
// those it may mean, of source, to pass back by id.
func automationAmbiguous(source string, lists []music.Playlist) error {
	type choice struct {
		Source string `json:"source"`
		ID     string `json:"id"`
		Name   string `json:"name"`
	}
	choices := make([]choice, len(lists))
	for i, pl := range lists {
		choices[i] = choice{source, pl.ID, pl.Name}
	}
	b, err := json.Marshal(choices)
	if err != nil {
		return err
	}
	return fmt.Errorf("ambiguous_playlist: %s", b)
}

// automationOwnPlaylists are the playlists the listener made and saved at
// s, by ID and name: none where s lists none.
func (a *app) automationOwnPlaylists(s automationSrc) []music.Playlist {
	var lists []music.Playlist
	if s.account() {
		var uid int64
		mygo.RunOnMain(func() {
			uid = a.uid()
			for _, pl := range slices.Concat(a.mine, a.saved) {
				lists = append(lists, music.Playlist{ID: pl.ID, Name: pl.Name})
			}
		})
		if len(lists) == 0 && uid > 0 {
			if made, saved, err := accountPlaylists(uid); err == nil {
				lists = slices.Concat(made, saved)
			}
		}
		return lists
	}
	if s.can("playlists") {
		ctx, cancel := sourceContext()
		defer cancel()
		lists, _ = s.src.Playlists(ctx)
	}
	return lists
}

// matchUserPlaylists returns the playlists named query, ignoring case, or
// if none is, those whose names hold it.
func matchUserPlaylists(lists []music.Playlist, query string) []music.Playlist {
	var exact, partial []music.Playlist
	ql := strings.ToLower(query)
	for _, pl := range lists {
		switch {
		case strings.EqualFold(pl.Name, query):
			exact = append(exact, pl)
		case strings.Contains(strings.ToLower(pl.Name), ql):
			partial = append(partial, pl)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}
