package app

import (
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/discord"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
	"github.com/nya-owo/cloudy/internal/store"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pageDownloads
	pageRecent
	pageCloud
	pageStyle // the day's songs in the styles picked
	pageLocal // the listener's own music, in the folders they chose
	pageWeek  // 本周听歌排行, the songs played most this week
	// pageHistoryDaily shows the past daily recommendations NetEase keeps.
	pageHistoryDaily
)

type route struct {
	page pageKind
	// ref is the playlist, artist, album, user or podcast the page shows.
	ref music.Ref
	// query and kind are what a search page searched for.
	query string
	kind  music.SearchKind
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	plugins  pluginManager
	pluginUI pluginView
	// scrobbleStart is the song whose start NetEase was told, for its end
	// to follow (scrobble.go); zero when none.
	scrobbleStart music.ScrobblePlay

	savingCover bool // a cover fetch or save dialog is already in progress

	// automation is the socket tools on this computer operate the app
	// through, always (automation_server.go).
	automation *automationServer
	lyricInfo  automationLyricsInfo // for state polls, once per loaded revision

	// presence shows on Discord what plays (presence.go), nil without.
	presence *discord.Client

	// together is the 一起听 room the listener is in, if any (together.go).
	together togetherState

	// aidj is the in-memory AI companion state and commentary cache (aidj.go).
	aidj aidjState
	// postHook overrides post in tests that run without a live window.
	postHook func(func())

	win   *mygo.Window
	notch *notch
	tray  *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art   *artCache
	pl    *player.Player
	pal   palette

	trayPopup trayPopupWindow // Windows' independent, short-lived tray menu
	// trayPopupGlass is whether it is glass, over trayBackdrop, the desktop
	// under it; trayPopupDone stops watching for a press outside it, and
	// trayPopupClosed is when a press outside last closed it.
	trayPopupGlass  bool
	trayPopupOrigin ui.Point
	trayBackdrop    *ui.Bitmap
	trayLive        *live
	trayPopupDone   chan struct{}
	trayPopupClosed time.Time

	// thumb is the cover on the taskbar thumbnail (thumbcover_windows.go),
	// thumbsAt what the thumbnail and its buttons show (thumbbar.go),
	// thumbDark whether the taskbar is dark, and altTab whether Alt+Tab is
	// open (thumbswitch_windows.go).
	thumb    coverThumb
	thumbsAt *thumbState
	// thumbButtons tells that the thumbnail was given its buttons.
	thumbButtons bool
	thumbDark    bool
	altTab       bool

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	profile    *music.Account
	accountGen int // rejects results from an earlier login, including the same account
	// loginDone is closed as another login takes the place of the one in
	// accountGen: work sent in steps stops, not to go on as another account.
	loginDone chan struct{}
	// privAsked is when NetEase was last asked what may be played of a
	// song, and queueRechecked when the queue was (playable_recheck.go).
	privAsked map[music.Ref]time.Time
	// privKnown is what NetEase last said may be played of songs, by ID,
	// for lists kept without it (the listening ledger).
	privKnown map[music.Ref]playbackHint
	// fallback caches cross-source matches and settings for grey-song playback.
	fallback *fallbackState
	// vip is the memberships of who is signed in, the highest first
	// (vip_tags.go).
	vip []music.MemberPlan
	// vipKnown is whether vip is what the source said for this sign-in, rather
	// than not asked yet or not answered: only then are levels locked.
	vipKnown bool
	// openWithOn is whether Cloudy is among the apps that open songs, as
	// the settings last asked the system; nil, not asked yet.
	openWithOn     *bool
	queueRechecked time.Time
	mine, saved    []music.Playlist   // the listener's playlists, of their account's source: made, and saved
	savingPl       map[music.Ref]bool // the playlists whose saving or its end is on its way
	recPlaylists   []music.Playlist   // the day's playlists picked for the listener
	recOpen        bool               // 今日为你推荐 shows all of them
	myAlbums       []music.Album      // saved at the account's source
	myAlbumsErr    string
	myAlbumsBusy   bool
	login          loginState
	stopLoginQR    func()      // stops waiting for its QR code to be scanned
	lm             loginMotion // the login window's motion (ui_login_motion.go)
	accountOpen    bool        // the dropdown of the account row shows
	accountMenuH   float32     // the account menu's full height, as last laid out
	accountShut    time.Time   // when a press outside put the account menu away
	dm             privateMessagesState
	naming         nameDialog         // the name of a playlist asked for
	nameInput      ui.Element         // the field of the sidebar it is written in
	deleting       deleteDialog       // whether to delete a playlist, asked
	signingOut     bool               // whether to sign out, asked
	signOutBusy    bool               // the source is signing out
	liked          map[music.Ref]bool // the songs the listener likes
	likeEdits      map[music.Ref]*likeEdit
	likeNext       time.Time                // earliest next individual song request
	hearts         []store.Heart            // given here lately, nil until read
	likeRevision   int                      // local edits newer than a personal-data request
	likeBatches    []*likeBatch             // bulk requests still being sent
	orderEdits     map[music.Ref]*orderEdit // the moves of songs in playlists on their way
	songDrag       songDrag
	orderGlide     int // counts the times the list was asked to glide to its songs, to be ordered
	orderRevision  int // counts the moves of songs
	librarySync    librarySync
	playlistAt     map[music.Ref]time.Time
	redCounts      map[music.Ref]*redCountState
	chorus         chorusState  // where songs' choruses are (chorus.go)
	cadenza        cadenzaState // 心象's layouts and choruses (ui_stage_cadenza.go)
	toast          string       // a message to show once
	toastAs        string       // what the toast says the state of, to take the place of the last
	picked         pickedUp     // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[music.Ref]bool // by the episode's Ref

	daily             []music.Track
	dailySpin         spinState // the record on the daily card
	dailyBars         barState  // the bars on its play button
	pickBars          barState  // the bars by the song playing on it, or on the style card
	featured          []music.Playlist
	playlistFilter    int
	playlistPill      ui.Rect
	filteredPlaylists [len(playlistFilters)]*playlistBrowseData
	charts            []music.Playlist
	homeErr           string
	homeLoading       bool
	homeGen           int       // counts loads of the home page, to drop what an old one gives
	homeAt            time.Time // when what the home page shows was asked for
	// homeShort says some of the home page did not come, and is asked for
	// again at homeNext, homeTries times by now.
	homeShort bool
	homeTries int
	homeNext  time.Time

	playlists  map[music.Ref]*music.Playlist
	loadingPl  map[music.Ref]bool
	plErr      map[music.Ref]string
	artists    map[music.Ref]*artistData
	artistTab  int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums     map[music.Ref]*albumData
	users      map[music.Ref]*userData
	podcasts   map[music.Ref]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  trackListAt // the list of songs or cards showing, if the page has one
	trackRow   []int       // the row of trackList each song shown is at
	groupRow   []int       // the row of trackList each album's title is at, sorted by album
	batch      batchSelection
	// Where the page open and the sidebar are scrolled: a page's is its own,
	// kept with it for going back to (nav_keep.go).
	pageScroll *ui.ScrollState
	navScroll  *ui.ScrollState

	mineCollapsed, savedCollapsed bool
	mineSidebar                   mineSidebar
	albumsCollapsed               bool
	mineView                      mineView              // the search on the listener's page, and the kinds opened on it
	grids                         map[gridKey]*gridSeen // the long grids, as they last showed (gridLines)

	query       string
	searchBox   ui.Element
	filterBox   ui.Element            // the search among a playlist's songs
	searches    map[route]*searchData // the results of each search, by its page
	pageSeen    map[route]time.Time   // when each page kept loaded last showed (trimPageCaches)
	searched    route                 // the search last shown, which the sidebar goes back to
	suggestions suggestState          // what the search field's query may be after

	songRecognition recognitionView
	recognized      recognizedSongs

	nowPlaying bool
	npFull     bool       // Now Playing taking the whole screen
	fullHintAt time.Time  // when the bubble telling of F11 first showed in this run
	sysAccent  string     // the desktop's accent as #RRGGBB, "" where it has none
	sysOpaque  bool       // the desktop asks for opaque surfaces: Windows's transparency effects off
	mem        memRelease // memory given back when the app is quiet (releaseSoon)
	perf       *perfLog   // what perf.log says of it; nil in tests
	npPane     int        // paneLyrics, paneQueue, paneStage, paneAnalysis, paneProgram, paneCaptions, paneWall or paneWiki
	// npComments is whether the comments are out, in their drawer at
	// the right of Now Playing (ui_comment_drawer.go).
	npComments bool
	npDrawer   *ui.Animated // how far out the drawer is, 0 to 1
	pointer    ui.Point     // where the pointer last moved to in the window
	// an is the analysis pane's state (ui_analysis.go), anScrub its
	// progress bar's.
	an           anView
	anScrub      scrubState
	lyricWheel   float32   // the wheel over a lyric value, short of a step
	lyricWheelAt time.Time // when it last turned, its value not kept yet
	// lyricClock follows where the music is as the line sung is lit, and
	// sweepLaid are the lines lit so laid out to be, the latest first:
	// Now Playing's and the desktop lyrics' (lyric_sweep.go); deskClock
	// is lyricClock for the desktop lyrics, whose frames come at times
	// of their own.
	lyricClock lyricClock
	// chisu is the page 尺素 last laid out, and chisuCam its camera.
	chisu    *chisuPage
	chisuCam chisuCam
	// scene is what 换景 keeps between frames.
	scene     sceneState
	sweepLaid [4]*sweepLayout
	deskClock lyricClock
	// deskLit is how many characters of the line sung standing on the
	// desktop have been sung, while it is laid out, or -1 (deskColumn).
	deskLit float32
	// sweepPosFixed is where the music is, for lyricNow, in tests without a player.
	sweepPosFixed time.Duration
	queueAt       int           // the row of the queue pane last scrolled to, -1 while it is hidden
	meter         *perfMeter    // 性能面板 (perf_meter.go); use perfOf
	more          moreState     // what 1.2.13's additions keep (more_state.go)
	loginKnown    *bool         // whether the app starts at login, once asked
	sideDragging  bool          // the sidebar's edge is being dragged
	shownTracks   []music.Track // the songs the page lists now, for choosing among them
	recent        recentState   // the songs played on this computer
	cloud         cloudState    // the listener's music cloud drive
	up            uploadState   // the songs going up to the cloud drive
	outputList    outputList    // the audio outputs, as last listed
	comments      commentState
	tabCount      int // how many comments the last song with a count had

	fmMode        int // the FM mode chosen, in fmModes
	fmCoversState fmCoverStack
	radioStarting string        // the radio asked for its first songs, or ""
	playGen       int           // counts what was asked to play once loaded (play_request.go)
	playlistPlay  *playlistPlay // the playlist to play once it has loaded, if one is

	volume        float64
	volumeOpen    bool        // the volume popover of the player bar shows
	volumeHovered bool        // the pointer passing opened it, rather than a click
	effects       effectsView // the pane of the sound effects
	auto          autoState   // the effects chosen for the song playing
	mutedFrom     float64
	volumeSave    *time.Timer // keeps the volume a moment after it last moved

	rowBars          barState
	barScrub         scrubState
	npScrub          scrubState
	glowColor        s.Color       // the color of Now Playing's glow, from the cover's
	menu             paneMenu      // the menu open, if one is (ui_pane.go)
	asking           asking        // what a job asks before it goes on (ask.go)
	menuPressed      bool          // a right click has its menu already
	barBox           ui.Element    // the player bar, which Now Playing grows from
	barSpot, npSpot  flightSpot    // what stays as it grows, in the bar and in the view
	npK              *ui.Animated  // how far Now Playing has opened (npAt)
	motion           int           // how much the app moves, in this frame
	wc               *ui.Context   // the main window\'s, once its view ran
	live             *live         // what has the main window follow the state
	dressed          dressing      // what its theme was last made of
	mk               motionKit     // what the motion of the app keeps from frame to frame (motion_kit.go)
	reveal           *themeReveal  // light turning dark or back, revealed from the control (theme_reveal.go)
	dialogsUp        int           // how many dialogs show
	pageDir          int           // the way the page last changed: 1 in, -1 back, 0 across
	feedback         feedbackState // the message being written, in the settings
	roam             *roamer       // what deals the songs of styles
	deskWin, miniWin *mygo.Window  // the windows that float, once opened
	tb               tbState       // the lyrics in the taskbar (taskbar_lyrics.go)
	splashed         bool          // the record has come in, as the app started
	splashAt         time.Time     // when it started to
	appIcon          *iconChoice   // the icon last given to the taskbar or Dock (syncAppIcon), nil before the first
	customIconAt     time.Time     // when the listener's own icon was last chosen, to read it again
	miniScrub        scrubState    // the progress of the mini window
	mini             *live
	morph            floatMorph         // the player on its way to or from it
	deskBtn          ui.Element         // the player bar's button of the desktop lyrics, while it shows
	deskFly          deskFlight         // the desktop lyrics on their way out of it or back
	deskLineAt       ui.Rect            // where the desktop lyrics laid out their line last
	deskStood        []deskStood        // where the standing lyrics laid out each character last
	deskSlider       deskSlideState     // how far the desktop lyrics' long line has slid (desk_scroll.go)
	pageImg          pageImageState     // the main window's own background picture, as loaded
	pageImgOut       pageImageState     // the picture that was the background, fading out as none is chosen
	pageGallery      pageGallery        // the pictures kept for it, in a gallery (page_gallery.go)
	desk             deskState          // the desktop lyrics' unlock button, and what they keep out of the way of
	sleep            sleepState         // the timer that pauses the music
	keys             shortcutState      // the global keys and the menu keys
	spin             discState          // how far the bar's cover has turned
	npPointer        bool               // the pointer is over Now Playing
	headAt           ui.Element         // the cover of the page's header
	cameFrom         cardOrigin         // the card this page was opened from
	keeps            []pageKeep         // how the pages back and forward were left (nav_keep.go)
	dlLayout         downloadLayoutView // the settings' rows of how downloads are laid out
	localFiles       atomic.Value       // the listener's files the player plays songs from (local_match.go)
	plView           plView             // how the playlist open is searched and sorted
	flight           coverFlight        // a cover on its way to the page it opens
	flights0         int                // counts the covers sent flying
	heldRoute        route              // the page opened from a card
	heldURL          string             // and the cover the card gave it
	backdropCache    backdropCache      // the backdrop of Now Playing, as last painted
	pageGlass        pageGlass          // the cover the cover backgrounds show, as it changes
	windowMaterial   mygo.Vibrancy
	compatDisplay    bool         // settings.CompatDisplay, as this run started with it
	flat             flatMaterial // the material where it is one color (page_flat.go)
	flatSoon         bool         // the start is over, and flat may be read
	flatRead         int          // counts its readings
	scenes           sceneWarm    // the shaders of the backdrops, as they are made ready (shader_warm.go)
	flatDisplay      uintptr      // the display it was read for
	npArt            *artwork     // the cover whose colors Now Playing shows
	npCoverState     coverState   // the cover of Now Playing, as it is tilted and flicked
	wallState        wallState    // the wall of the queue's covers, as it is dragged
	quiet            quietState   // the quiet parts of the song playing, for its hot comments
	captions         captionState // the episode playing's captions, and the model that writes them
	automix          automixState // the models of smart transitions, and the helper running them
	sig              playerSig
	quitting         bool

	settings     settings
	settingsView settingsView        // the settings panel
	shownLines   shownCache          // the lyrics shown, without credits if hidden
	update       updateState         // the update pane, and the update it found
	whatsNew     whatsNewState       // what the version updated to brought, said once
	support      supportState        // the support page (支持 Cloudy), under 关于
	cacheUsed    int64               // the bytes the song cache takes, -1 until measured
	otherUsed    int64               // and the pictures' (art_disk.go)
	updates      bool                // the update plugin is used (useUpdater)
	fontList     []uiFont            // the fonts on offer here (fontChoices)
	fontsLoaded  map[string]bool     // the fonts of files registered, by id (loadFont)
	fontGets     map[string]*fontGet // the fonts downloading, or that failed to, by id
	fontsAway    map[string]bool     // the fonts on offer that would download first, by id (fontChoices)

	// The songs saved to disk, the ones on their way there, and where both
	// are kept.
	dl  downloadState
	lib localLibrary
	// The covers the listener chose for their playlists and songs.
	ownCovers ownCovers
	opened    *openedFiles // the songs opened with Cloudy, coming in
	openedGen int          // the queue they began (RadioGeneration), nothing playing before

	restored     bool        // playback picked up where it was left
	sessionWaits bool        // it is to be, once the account answers: nothing is saved over it until then
	savedSession string      // the session as last kept
	sessionDue   bool        // a save of the session is due
	resume       resumeState // where playlists were left (#145)

	style         styleState   // the day's songs in the styles picked
	deck          deckState    // the home page's calendar of the daily and style cards
	week          weekState    // what 听歌周报 shows: its tab, and the past week picked
	listen        listenState  // 听歌账本: every play, by week (listen_log.go)
	hist          historyDaily // the past daily recommendations NetEase keeps
	deckDrawer    bool         // the settings' drawer of what the calendar holds is open
	deckSort      deckSort     // a page dragged to a new place in that drawer
	deckSwap      deckSwap     // a page on its way between its lists there
	sideDrawer    bool         // the settings' drawer of what the sidebar shows is open
	sideSort      sideSort     // an item dragged to a new place in it
	homeDrawer    bool         // the settings' drawer of the home page's sections is open
	homePart      homePart     // the part of the home page the settings change
	homeSort      sideSort     // a section dragged to a new place in it
	queueAdding   bool         // the queue's drawer of playlists to add it to is open
	radar         radarState   // NetEase's radars on the home page
	lyricDownload lyricDownloadState
	lyricCard     lyricCardState
	similarRoam   similarRoamState
	cloudMatch    cloudMatchState
	liveCount     liveCountState
	newReleases   newReleasesState
	playlistPlaza playlistPlazaState
	progressAt    progressShown // what the taskbar button last showed of the song
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.postHook != nil {
		a.postHook(fn)
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.syncThumbs()
		a.watchPerf()
		a.redraw()
	})
}

// postQuiet returns a post that runs fn on the main thread but redraws
// only if shown, asked there, says what fn changed is on screen: progress
// every tenth of a second that nothing shows wakes no window.
func (a *app) postQuiet(shown func() bool) func(func()) {
	return func(fn func()) {
		if a.win == nil {
			return
		}
		mygo.RunOnMain(func() {
			fn()
			if shown() {
				a.redraw()
			}
		})
	}
}

func (a *app) redraw() {
	if a.trayPopup != nil {
		a.trayLive.changed()
	}
	a.live.changed()
	if a.win != nil {
		a.settle()
	}
	if a.notch != nil {
		a.notch.live.changed()
	}
	a.desk.live.changed()
	if a.miniWin != nil {
		a.mini.changed()
	}
	if a.tb.win != nil {
		a.tb.live.changed()
	}
	if a.more.miniMore.win != nil {
		// Its queue lights the song playing.
		a.more.miniMore.live.changed()
	}
	if a.desk.moreWin != nil {
		a.desk.more.live.changed()
	}
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if automationQuiet() {
		// The AI's press, which leaves the window where it is.
		return
	}
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// Run runs the app until it quits.
func Run() error {
	if err := prepareIsolatedProfile(); err != nil {
		return err
	}
	// Less than half as much garbage as Go lets pile up by itself: the views
	// stay as they were built, a heap about twice what it was as they were
	// built anew, and twice as much garbage with it.
	debug.SetGCPercent(40)
	a := &app{
		fallback:   &fallbackState{},
		pageScroll: ui.NewScrollState(), navScroll: ui.NewScrollState(),
		playlists:  map[music.Ref]*music.Playlist{},
		loadingPl:  map[music.Ref]bool{},
		plErr:      map[music.Ref]string{},
		artists:    map[music.Ref]*artistData{},
		albums:     map[music.Ref]*albumData{},
		users:      map[music.Ref]*userData{},
		podcasts:   map[music.Ref]*podcastData{},
		podcastTab: &podcastTab{},
		searches:   map[route]*searchData{},
		queueAt:    -1,
		cacheUsed:  -1,
		otherUsed:  -1,
	}
	// One Cloudy at a time: launched again, it shows the window of the one
	// running, from the tray too, and goes. An update starts the new
	// version after the old one let go of the lock.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	go originalGlassShader()
	go barGlassShader() // the first frame draws with it (warmShaders)
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		// Started out of sight (the MCP server, in the background): the
		// window stays where it is.
		if !hasArg(args, "--hidden") {
			a.showMain()
		}
		for _, arg := range args {
			a.pluginLink(arg)
		}
	})
	a.listenForOpenedFiles()
	mygo.App.OnOpenURL(a.pluginLink)
	if !isolatedProfile {
		moveOldData()
		copyFormerData()
	}
	// After the lock, and in the data directory where it stays.
	startCrashLog()
	mygo.App.SetLanguages(appLanguage)
	// An isolated profile too, where only its own copy would update and
	// only when asked (UpdateChecks is off below).
	a.useUpdater()
	ready := make(chan struct{})
	diag.Start(mygo.App.Version())
	a.perf = &perfLog{graphics: func() ui.GraphicsMemory {
		if a.wc == nil {
			return ui.GraphicsMemory{}
		}
		return a.wc.GraphicsMemory()
	}}
	go func() {
		migrateRecords()
		close(ready)
	}()
	mygo.App.WhenReady(func() {
		catchCrashes() // App.Run had them written to the framework's log
		a.settings = loadSettings()
		if a.settings.unread {
			a.toast = "设置文件暂时读不出来，这次改的设置不会保存，重新打开 Cloudy 再试"
		}
		if isolatedProfile {
			a.settings.GlobalKeys = false
			a.settings.UpdateChecks = false
			a.settings.Volume = isolatedVolume()
		}
		a.sideFold()
		a.applyUpdateSource()
		a.applyUpdateChannel()
		a.applyOutput()
		a.settings.applyAppearance()
		a.useCompatDisplay()
		a.loadFont()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		if dir := otherCacheDir(a.settings.CacheFolder); dir != "" {
			a.art.disk = newArtDisk(dir, cacheLimitBytes(a.settings.OtherCacheMB))
		}
		a.pl = player.New(a.post)
		a.pl.Media = sources
		a.pl.ForPlayback = plugin.ForPlayback
		a.pl.PluginCover = pluginCover
		a.pl.PodcastSpeed = a.settings.PodcastSpeed
		a.pl.SetEffects(a.currentEffects(), false)
		a.pl.Quality = a.qualityFor
		a.useMoreWords()
		a.useOwnLyrics()
		a.useMediaCover(false)
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Crossfade = a.togetherCrossfade
		a.pl.Smart = a.togetherSmart
		a.pl.BuildUp = func() bool { return a.settings.BuildUp }
		a.useAutomix()
		a.useAIDJ()
		a.useSourceFallback()
		a.pl.Cache = newSongCache(a.settings.CacheFolder, a.settings.CacheMB)
		a.pl.Loud = openLoudness()
		a.pl.Curves = openCurves()
		// 换景 sets each part of a song by how loud it is.
		a.pl.WantCurve = func() bool { return a.settings.StageStyle == "scene" }
		go player.DropStreamSpools()
		a.pl.LocalFile = a.localFileFor
		a.noteDownloadsAtStart()
		a.pl.Listened = func(m music.Track, played time.Duration, ended bool) {
			told := a.listened(m, played, ended)
			a.keepListened(m, played, ended, told, time.Now())
			a.remember(m, played, ended)
			if ended {
				a.together.natural = true
				a.tryAutoContinueSimilar()
			}
		}
		a.pl.Leaving = a.noteSpot
		a.pl.SongStopped = func() {
			a.sleep.minutes = 0
			a.toast = "定时结束，本首播完后已暂停"
		}
		a.startPresence()
		a.pl.Changed = func() {
			a.keepSession()
			a.noteQueueSource()
			a.followResume()
			a.autoFollow()
			a.syncCaptions()
			a.syncThumbs()
			a.watchPerf()
			a.syncPresence()
			a.togetherNoteLocal()
			a.scrobbleStarted()
			a.placeTaskbarLyrics()
			// 暂停后的桌面歌词已停止定时刷新，恢复播放时需唤醒其他窗口。
			a.redraw()
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		a.windowMaterial = a.settings.mainWindowMaterial()
		startHidden := a.startsHidden()
		a.art.setHidden(startHidden)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             a.windowMaterial,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
			// Started at login, as the listener asked: to the tray.
			Hidden: startHidden,
		})
		a.keepGlass()
		a.setMenu()
		if isolatedProfile {
			quitWithParent()
		}
		a.startPlugins()
		a.syncAutomation()
		a.applyGlobalKeys()
		a.watchAltTab()
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		a.win.OnShow(func() {
			a.art.setHidden(false)
			a.syncDock()
			a.perf.event("window shown")
		})
		a.win.OnHide(func() {
			a.perf.event("window hidden")
			a.endRecording()
			a.syncDock()
			a.privateWindowPaused()
			a.releaseHidden(true)
		})
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.redraw() // for typingKeys
			a.readMaterial()
			a.freshenPersonal()
			a.syncListening(false)
			a.recheckQueue(false)
			a.privateWindowFocused(time.Now())
		})
		a.win.OnBlur(func() {
			a.endRecording()
			a.redraw() // for typingKeys
			a.privateWindowBlur(time.Now())
			a.releaseAfter(blurDelay, eventWorth)
		})
		a.win.OnMinimize(func() {
			a.perf.event("window minimized")
			a.privateWindowPaused()
			a.releaseHidden(false)
		})
		a.win.OnMove(a.materialMoved)
		a.win.OnRestore(func() {
			a.perf.event("window restored")
			a.privateWindowRestored(time.Now())
		})
		a.listenForDrops()
		a.watchQuiet()
		a.warmShaders()
		a.loadLibraryLater()
		a.scanDownloadsSoon()
		a.applyTray()
		a.syncDock()
		a.applyDeskLyrics()
		a.applyTaskbarLyrics()
		mygo.Screen.OnDisplaysChanged(func() {
			a.post(func() {
				a.refitFloats()
				a.readMaterial()
				a.syncTrayIcon() // for the scale it has now
			})
		})
		// The thumbnail's buttons, and their glyphs as the taskbar turns
		// light or dark.
		a.readTaskbarDark()
		a.readSysAccent()
		mygo.Theme.OnUpdated(func() {
			a.post(func() {
				a.readTaskbarDark()
				a.readSysAccent()
				a.readMaterial()
			})
		})
		// A version that came out since the app last ran shows soon after
		// it opens, and one a day after that, if the listener asks for it.
		a.noteVersion(mygo.App.Version())
		// A window restored in full screen (by a run that ended in it) is
		// known to be, so that F11 takes it out.
		a.npFull = a.win.IsFullScreen()
		turned := func() { a.post(func() { a.sawFullScreen(a.win.IsFullScreen()) }) }
		a.win.OnEnterFullScreen(turned)
		a.win.OnLeaveFullScreen(turned)
		go a.autoCheckUpdates()
		if startHidden {
			// The updater takes an update for good once its first start
			// shows a window. In the tray, none may show before the
			// computer is turned off, and the next start went back to the
			// version before.
			time.AfterFunc(startSettles, func() { mygo.RunOnMain(mygo.Updater.ConfirmStart) })
		}
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits, as it does wherever the
		// listener asked for that (settings.CloseQuits).
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.closePrivateMessages()
			if !a.settings.CloseQuits && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.hideMain()
			} else {
				mygo.App.Quit()
			}
		})
	})
	a.followProgress()
	keep := func() {
		a.dl.queue.leave()
		a.settings.Volume = a.volume
		a.settings.save()
		a.saveSession()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
		recordWrites.finish(5 * time.Second)
	}
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.stopAutomation()
		a.closeSongRecognition()
		a.closePrivateMessages()
		// Out of full screen before the window's state is kept, or the
		// next run opens in it.
		a.setNpFull(false)
		a.quitting = true
		keep()
	})
	// Windows ending the session (shutting down, signing out) ends the app
	// without a quit: what was kept would be lost, the volume back at 80%
	// at every start (a viewer, 1.3.2).
	mygo.App.OnQuit(func() {
		if !a.quitting {
			a.closeSongRecognition()
			a.closePrivateMessages()
			a.quitting = true
			keep()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		audio.Release(time.Second)
		a.plugins.close()
		a.tb.scan.stop()
		a.closeTrayPopup()
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	// Finish selecting the record paths before starting the event loop.
	<-ready
	return mygo.App.Run()
}
