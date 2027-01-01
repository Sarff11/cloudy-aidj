package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/recognition"
)

// automationActionInfo is one of the app commands automationAction (and
// the socket's play_files) carries out, as the MCP server reads them from
// hello: a command added here works through an MCP server built before
// it, so the server is not rebuilt for each new command.
type automationActionInfo struct {
	Name  string `json:"name"`
	About string `json:"about"`
	// Sources are the sources the command works with, for one only some
	// do (automationNeeds); left out for the others.
	Sources []string `json:"sources,omitempty"`
}

// automationActions lists every command, with what it takes and what it
// does outside the window. TestAutomationActionsListed keeps it in step
// with automationAction. hello offers those of automationNeeds only with
// the sources that can carry them out, and leaves out one none can.
var automationActions = []automationActionInfo{
	{Name: "navigate", About: "Open a page: page (one of app.pages). A page of app.sources[].pages takes that source; playlist, album, artist, user and podcast also id, a string copied as it is; search also query and optional args.kind (tracks, albums, artists, playlists, shows or users). home, downloads, local and week take neither"},
	{Name: "back", About: "Go back a page"},
	{Name: "forward", About: "Go forward a page"},
	{Name: "open_settings", About: "Open Settings"},
	{Name: "close_settings", About: "Close Settings"},
	{Name: "open_now_playing", About: "Open Now Playing (needs a loaded track)"},
	{Name: "close_now_playing", About: "Close Now Playing"},
	{Name: "open_queue", About: "Open Now Playing on its queue (needs a loaded track)"},
	{Name: "open_song_recognition", About: "Open the 听歌识曲 dialog of source (Windows only). Its 开始识曲 button records the system audio (or the microphone, as its segments say) for up to 15 s and sends fingerprints to the source: press it only when the user asked"},
	{Name: "close_song_recognition", About: "Close the 听歌识曲 dialog of source, cancelling a recognition under way"},
	{Name: "open_mini", About: "Switch to the mini player: puts a window on the desktop"},
	{Name: "close_mini", About: "Leave the mini player for the main window"},
	{Name: "set_desktop_lyrics", About: "Turn the desktop lyrics on or off (enabled); on puts a window on the desktop"},
	{Name: "play_files", About: "Play local audio files (paths, absolute): makes sound, and on the user's Cloudy replaces its queue"},
	{Name: "play_queue_item", About: "Play the queue entry at index (of app_state.queue): makes sound"},
	{Name: "search", About: "Search the songs of source by query (with optional args.limit, 1-30) and return matches, with their source and string id, in app_state.search_results without changing the UI"},
	{Name: "play_song", About: "Play a song by source and id (a string, as app_state and search_results give it): makes sound and, on the user's Cloudy, counts in their listening history"},
	{Name: "play_playlist", About: "Play a playlist of source by id, or by a query naming exactly one of the user's own or saved playlists there, with optional args.shuffle: makes sound, and on the user's Cloudy replaces its queue and counts in their listening history. A query naming none or several plays nothing and fails with ambiguous_playlist: and the playlists to pass back by id"},
	{Name: "pause", About: "Pause"},
	{Name: "resume", About: "Resume: makes sound"},
	{Name: "next", About: "Next track: makes sound and, on the user's Cloudy, counts in their listening history"},
	{Name: "previous", About: "Previous track: makes sound"},
	{Name: "get_lyrics", About: "Read the current track's loaded lyrics in lyrics.lines, with absolute line and word times in milliseconds. Copy source and id from app_state.track and, for an episode, its episode_id into args.episode_id. Check lyrics_info for status and revision. Does not fetch lyrics or change playback"},
	{Name: "set_liked", About: "When app_state.can_like, like or unlike the current song or episode on the signed-in account of its source. Pass source and id of app_state.track (with args.episode_id, its episode_id, for an episode) and enabled (true to like, false to unlike). app_state.liked updates immediately and reverts if the source refuses"},
	{Name: "set_play_mode", About: "Set app_state.play_mode to args.mode: order, loop (repeat all), one (repeat current) or shuffle"},
	{Name: "together_open", About: "Open the 一起听 panel on the current song, as the song menu's 一起听… row does: source and id of app_state.track (args.episode_id for an episode), signed in"},
	{Name: "together_create", About: "Open a 一起听 room of source on the current song (source and id of app_state.track) and copy its invitation link: acts on the account and writes the clipboard"},
	{Name: "together_join", About: "Join the 一起听 room of args.link at source (for NetEase a st.music.163.com link or its short one): acts on the account and replaces the queue with the room's"},
	{Name: "together_leave", About: "Leave the 一起听 room (source and id of app_state.together.room), which ends it for the other member too: acts on the account"},
	{Name: "seek", About: "Seek the current track to position_ms"},
	{Name: "set_volume", About: "Set the volume (volume, 0 to 1)"},
	{Name: "show", About: "Show a window (window: main, mini or lyrics), behind what the user works in unless focus"},
	{Name: "hide", About: "Hide a window to the tray"},
	{Name: "minimize", About: "Minimize a window"},
	{Name: "restore", About: "Restore a window, without focus unless focus"},
	{Name: "resize", About: "Resize a window's content to width × height DIPs"},
}

// automationSrc is a source as automation weighs it: the listener's own
// files (src nil), which Cloudy keeps itself, or one of sources.
type automationSrc struct {
	id  string
	src music.Source
	ext music.Ext
}

func (s automationSrc) can(what string) bool { return s.src != nil && s.src.Can(what) }

// account reports whether s is the source the listener signs in to: the
// pages of their own, hearts, 一起听 and 听歌识曲 are its alone for now.
func (s automationSrc) account() bool { return s.src != nil && s.id == accountSource() }

func (s automationSrc) name() string {
	if s.src == nil {
		return "本地"
	}
	return cmp.Or(s.src.Info().Name, s.id)
}

// automationCapabilities are the source functions (Source.Can) automation
// goes by, in order.
var automationCapabilities = []string{"album", "artist", "like", "likeEpisode", "playlist", "playlists", "search", "show", "shows", "stream"}

// extensions are the groups of Cloudy's extensions s has, at the version
// Cloudy takes of each, 1.
func (s automationSrc) extensions() map[string]int {
	e := s.ext
	out := map[string]int{}
	for name, has := range map[string]bool{
		music.ExtMembership: e.Membership != nil, music.ExtDiscover: e.Discover != nil, music.ExtRadio: e.Radio != nil,
		music.ExtLibrary: e.Library != nil, music.ExtThreads: e.Threads != nil, music.ExtSongInfo: e.SongInfo != nil,
		music.ExtPodcasts: e.Podcasts != nil, music.ExtSocial: e.Social != nil, music.ExtCloud: e.Cloud != nil,
		music.ExtScrobble: e.Scrobble != nil, music.ExtListening: e.Listening != nil, music.ExtDownload: e.Download != nil,
		music.ExtRecognize: e.Recognize != nil, music.ExtMessages: e.Messages != nil, music.ExtTogether: e.Together != nil,
	} {
		if has {
			out[name] = 1
		}
	}
	return out
}

// automationNeeds says what a source needs for a command, or a page
// ("page:album"), that only some sources have. hello offers it with the
// sources that have what it needs, and a request asks again before acting,
// for a source gone or changed since. What isn't here needs no source.
var automationNeeds = func() map[string]func(automationSrc) bool {
	can := func(what string) func(automationSrc) bool { return func(s automationSrc) bool { return s.can(what) } }
	recognizes := func(s automationSrc) bool { return recognition.Available && s.account() && s.ext.Recognize != nil }
	together := func(s automationSrc) bool { return s.account() && s.ext.Together != nil }
	discovers := func(s automationSrc) bool { return s.account() && s.ext.Discover != nil }
	return map[string]func(automationSrc) bool{
		"search":        can("search"),
		"play_song":     func(s automationSrc) bool { return s.can("stream") && s.ext.Library != nil },
		"play_playlist": func(s automationSrc) bool { return s.can("playlist") && s.can("stream") },
		// The app keeps the hearts of the account's songs alone (heartless).
		"set_liked": func(s automationSrc) bool { return s.account() && (s.can("like") || s.can("likeEpisode")) },

		"open_song_recognition": recognizes, "close_song_recognition": recognizes,
		"together_open": together, "together_create": together, "together_join": together, "together_leave": together,

		"page:playlist": can("playlist"), "page:album": can("album"), "page:artist": can("artist"),
		"page:search": can("search"),
		// load opens a user's or a show's page of the account's source alone.
		"page:user":    func(s automationSrc) bool { return s.account() && s.ext.Social != nil },
		"page:podcast": func(s automationSrc) bool { return s.account() && s.can("show") },
		// These pages show the account's source's, whichever was asked.
		"page:daily": discovers, "page:charts": discovers, "page:style": discovers, "page:history_daily": discovers,
		"page:fm":       func(s automationSrc) bool { return s.account() && s.ext.Radio != nil },
		"page:cloud":    func(s automationSrc) bool { return s.account() && s.ext.Cloud != nil },
		"page:podcasts": func(s automationSrc) bool { return s.account() && (s.can("shows") || s.ext.Podcasts != nil) },
		// What was played on this computer, which Cloudy keeps.
		"page:recent": func(s automationSrc) bool { return s.src == nil },
	}
}()

// automationSources are those automation offers, ordered by ID: the
// listener's files, and the sources enabled.
func automationSources() []automationSrc {
	out := []automationSrc{{id: music.Local}}
	for _, src := range sources.All() {
		s := automationSrc{id: src.Info().ID, src: src}
		if s.id == music.Local {
			continue
		}
		if ext := src.Ext(); ext != nil {
			s.ext = *ext
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(x, y automationSrc) int { return strings.Compare(x.id, y.id) })
	return out
}

// automationLookup is the source of a request, by its ID.
func automationLookup(id string) (automationSrc, error) {
	switch {
	case id == "":
		return automationSrc{}, fmt.Errorf("invalid_ref: source is required")
	case !music.ValidSource(id):
		return automationSrc{}, fmt.Errorf("invalid_ref: %q is not a source ID", id)
	case id == music.Local:
		return automationSrc{id: music.Local}, nil
	}
	src, err := sources.Of(music.Ref{Source: id})
	if err != nil {
		return automationSrc{}, fmt.Errorf("no_source: %s", id)
	}
	s := automationSrc{id: id, src: src}
	if ext := src.Ext(); ext != nil {
		s.ext = *ext
	}
	return s, nil
}

// automationTarget is the source of a request for what (a command, or
// "page:" and a page), once it has what what needs.
func automationTarget(id, what string) (automationSrc, error) {
	s, err := automationLookup(id)
	if err != nil {
		return s, err
	}
	if need := automationNeeds[what]; need != nil && !need(s) {
		return s, fmt.Errorf("unsupported: %s does not offer %s", id, what)
	}
	return s, nil
}

// automationSourceInfo is a source as hello lists it.
type automationSourceInfo struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Capabilities []string       `json:"capabilities"`
	Extensions   map[string]int `json:"extensions"`
	Pages        []string       `json:"pages"`
}

// automationCatalog is what hello offers: the commands, each with the
// sources it works with where only some do, the pages navigate opens, and
// the sources. It asks the sources nothing that takes a while.
func automationCatalog() (actions []automationActionInfo, pages []string, srcs []automationSourceInfo) {
	all := automationSources()
	offered := map[string]bool{}
	for _, s := range all {
		info := automationSourceInfo{ID: s.id, Name: s.name(), Capabilities: []string{}, Extensions: s.extensions(), Pages: []string{}}
		for _, c := range automationCapabilities {
			if s.can(c) {
				info.Capabilities = append(info.Capabilities, c)
			}
		}
		for _, p := range automationPageNames() {
			if need := automationNeeds["page:"+p]; need != nil && need(s) {
				info.Pages = append(info.Pages, p)
				offered[p] = true
			}
		}
		srcs = append(srcs, info)
	}
	for _, p := range automationPageNames() {
		if automationNeeds["page:"+p] == nil || offered[p] {
			pages = append(pages, p)
		}
	}
	for _, act := range automationActions {
		need := automationNeeds[act.Name]
		if need == nil {
			actions = append(actions, act)
			continue
		}
		var ids []string
		for _, s := range all {
			if need(s) {
				ids = append(ids, s.id)
			}
		}
		if ids != nil {
			act.Sources = ids
			actions = append(actions, act)
		}
	}
	return actions, pages, srcs
}

// automationActionNames is the names of the commands offered, for an
// error naming them.
func automationActionNames() string {
	actions, _, _ := automationCatalog()
	names := make([]string, len(actions))
	for i, a := range actions {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// automationPageNames is the pages navigate opens, without the gaps.
func automationPageNames() []string {
	var names []string
	for _, p := range automationPages {
		if p != "" {
			names = append(names, p)
		}
	}
	return names
}
