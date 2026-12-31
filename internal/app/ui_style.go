package app

import (
	"context"
	"errors"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Roaming a style plays on through songs of one kind, as the app's radios do,
// as "style:<label>". The account's source gives the songs, by the tags it has
// for them; for a style it has none for, or a source that does no such thing,
// they come out of the playlists its search finds.

// A roamStyle is a style to roam: what it is called, what the source knows it
// as (docs/plugins.md), what shows on its tile, its verified NetEase
// SCENE_RCMD subMode (when available for signed-in personalized roaming), and
// what finds its fallback playlists.
type roamStyle struct {
	label   string
	id      string
	icon    *ui.SVG
	glyph   string // in place of an icon, for a language
	words   string
	subMode string // official NetEase /api/v1/radio/get SCENE_RCMD subMode
}

var roamGroups = []struct {
	title  string
	styles []roamStyle
}{
	// Languages lead: they are the one group that pairs with every other,
	// so the style chosen below can be read against them at once.
	{"语种", []roamStyle{
		{label: "华语", id: "chinese", glyph: "中", words: "华语", subMode: "CHINESE"},
		{label: "欧美", id: "western", glyph: "En", words: "欧美", subMode: "ENGLISH"},
		{label: "粤语", id: "cantonese", glyph: "粤", words: "粤语", subMode: "YUEYU"},
		{label: "日语", id: "japanese", glyph: "あ", words: "日语", subMode: "JAPANESE"},
		{label: "K-Pop", id: "kpop", glyph: "한", words: "K-Pop", subMode: "K_POP"},
		{label: "法语", id: "french", glyph: "Fr", words: "法语"},
		{label: "全球", id: "world", icon: iconGlobe, words: "世界音乐", subMode: "GLOBAL"},
	}},
	{"心情", []roamStyle{
		{label: "伤感", id: "sad", icon: iconHeartCrack, words: "伤感", subMode: "NIGHT_EMO"},
		{label: "放松", id: "relax", icon: iconFlower, words: "放松", subMode: "RELAX"},
		{label: "欢快", id: "happy", icon: iconParty, words: "欢快", subMode: "CHEERFUL"},
		{label: "抒情", id: "lyrical", icon: iconFeather2, words: "抒情", subMode: "LYRICAL"},
		{label: "治愈", id: "healing", icon: iconSprout, words: "治愈", subMode: "CURE"},
		{label: "情歌", id: "love", icon: iconHeart2, words: "情歌", subMode: "ROMANTIC"},
		{label: "励志", id: "uplifting", icon: iconFlame, words: "励志", subMode: "INSPIRATIONAL"},
		{label: "经典", id: "classic", icon: iconTape, words: "经典 老歌", subMode: "JINGDIAN"},
	}},
	{"场景", []roamStyle{
		{label: "运动", id: "sport", icon: iconDumbbell, words: "运动 跑步", subMode: "EXERCISE"},
		{label: "助眠", id: "sleep", icon: iconMoonStar, words: "助眠", subMode: "SLEEP_HELP"},
		{label: "专注", id: "focus", icon: iconBook, words: "专注 学习", subMode: "FOCUS"},
		{label: "下雨天", id: "rainy", icon: iconUmbrella, words: "下雨天", subMode: "RAINY"},
		{label: "打游戏", id: "gaming", icon: iconGamepad, words: "打游戏", subMode: "GAMES"},
		{label: "出行", id: "travel", icon: iconCar, words: "出行 自驾", subMode: "COMMUTE"},
		{label: "洗澡", id: "shower", icon: iconBath, words: "洗澡"},
		{label: "咖啡馆", id: "cafe", icon: iconCoffee, words: "咖啡馆", subMode: "COFFEE_SHOP"},
		{label: "舞蹈", id: "dance", icon: iconSteps, words: "舞蹈", subMode: "DANCE"},
		{label: "影视", id: "screen", icon: iconClapper, words: "影视金曲", subMode: "YINGSHI"},
	}},
	{"曲风", []roamStyle{
		{label: "R&B", id: "rnb", icon: iconMicVocal, words: "R&B", subMode: "RHYTHM_BLUES"},
		{label: "说唱", id: "rap", icon: iconMic, words: "说唱", subMode: "RAP"},
		{label: "电音", id: "electronic", icon: iconWave, words: "电音", subMode: "ELECTRONIC"},
		{label: "摇滚", id: "rock", icon: iconZap, words: "摇滚", subMode: "ROCK"},
		{label: "民谣", id: "folk", icon: iconGuitar, words: "民谣", subMode: "FOLK"},
		{label: "国风", id: "guofeng", icon: iconFan, words: "国风", subMode: "GUOFENG"},
		{label: "轻音乐", id: "light", icon: iconLeaf, words: "轻音乐", subMode: "LIGHT"},
		{label: "古典", id: "classical", icon: iconPiano, words: "古典"},
		{label: "爵士", id: "jazz", icon: iconWine, words: "爵士", subMode: "JAZZ"},
		{label: "蓝调", id: "blues", icon: iconCloudMoon, words: "蓝调", subMode: "BLUE"},
		{label: "慢摇 DJ", id: "dj", icon: iconDisc, words: "慢摇 DJ"},
		{label: "二次元", id: "anime", icon: iconWand, words: "二次元", subMode: "ACG"},
		{label: "拉丁", id: "latin", icon: iconSun, words: "拉丁", subMode: "LATIN"},
		{label: "放克", id: "funk", icon: iconRadioOld, words: "放克 Funk"},
		{label: "乡村乐", id: "country", icon: iconWheat, words: "乡村", subMode: "COUNTRY"},
		{label: "音乐剧", id: "musical", icon: iconDrama, words: "音乐剧", subMode: "MUSICAL"},
		{label: "宝藏原创", id: "original", icon: iconGem, words: "宝藏 原创"},
	}},
}

const stylePrefix = "style:"

func styleRadio(label string) string { return stylePrefix + label }

// isRoam reports whether a radio plays a style, not the FM.
func isRoam(name string) bool { return strings.HasPrefix(name, stylePrefix) }

// styleSceneSubMode returns NetEase's official SCENE_RCMD subMode code when
// label selects a single supported scene/mood/genre/language tile, or "" for
// combined or playlist-only styles.
func styleSceneSubMode(label string) string {
	if strings.Contains(label, "|") {
		return ""
	}
	for _, g := range roamGroups {
		for _, s := range g.styles {
			if s.label == label {
				return s.subMode
			}
		}
	}
	return ""
}

// styleWords returns what finds the playlists of the style of a radio.
func styleWords(label string) string {
	if parts := strings.Split(label, "|"); len(parts) > 1 {
		words := make([]string, len(parts))
		for i, part := range parts {
			words[i] = styleWords(part)
		}
		return strings.Join(words, " ")
	}
	for _, g := range roamGroups {
		for _, s := range g.styles {
			if s.label == label {
				return s.words
			}
		}
	}
	return label
}

// How a style goes on: a few songs at a time, out of what the source gave, or
// out of a few playlists at once, some songs of each.
const (
	roamPlaylists = 30
	roamBatch     = 8
	roamMix       = 3
)

// roamer deals the songs of styles out of their playlists, on the goroutines
// radios load on.
type roamer struct {
	mu      sync.Mutex
	turns   map[string]*sync.Mutex      // held while a style is dealt from
	pools   map[string][]music.Playlist // the playlists found for a style
	dealing map[string][]music.Track    // what is left of the songs it has
	played  map[music.Ref]bool          // songs dealt, none twice
	listed  map[string]bool             // styles the source can't tell, by source and label
}

// turn is what is held while label is dealt from, network and all: mu is
// not, for a style chosen next not to wait for one already left.
func (r *roamer) turn(label string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pools == nil {
		r.pools, r.dealing, r.played = map[string][]music.Playlist{}, map[string][]music.Track{}, map[music.Ref]bool{}
	}
	if r.turns == nil {
		r.turns = map[string]*sync.Mutex{}
	}
	if r.turns[label] == nil {
		r.turns[label] = &sync.Mutex{}
	}
	return r.turns[label]
}

// deal takes a few songs of label out of those it has.
func (r *roamer) deal(label string) []music.Track {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []music.Track
	left := r.dealing[label]
	for len(left) > 0 && len(out) < roamBatch {
		tr := left[0]
		left = left[1:]
		if !r.played[tr.Ref()] && !tr.Unavailable {
			r.played[tr.Ref()] = true
			out = append(out, tr)
		}
	}
	r.dealing[label] = left
	return out
}

// next returns a few songs of a style that haven't played.
func (r *roamer) next(label string) ([]music.Track, error) {
	turn := r.turn(label)
	turn.Lock()
	defer turn.Unlock()
	for tries := 0; tries < 4; tries++ {
		if out := r.deal(label); len(out) > 0 {
			return out, nil
		}
		if err := r.refill(label); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("style: no songs left")
}

// refill gets more songs of a style: from the source, or from playlists when
// it finds none that haven't played. It is asked again the next time, unless
// it can't tell the style at all.
func (r *roamer) refill(label string) error {
	from := accountSource() + ":" + label
	r.mu.Lock()
	listed := r.listed[from]
	r.mu.Unlock()
	if !listed {
		songs, err := styleSongs(styleIDs(label))
		r.mu.Lock()
		songs = slices.DeleteFunc(songs, func(t music.Track) bool { return r.played[t.Ref()] || t.Unavailable })
		if len(songs) > 0 {
			r.dealing[label] = songs
		} else if errors.Is(err, music.ErrUnsupported) {
			if r.listed == nil {
				r.listed = map[string]bool{}
			}
			r.listed[from] = true
		}
		r.mu.Unlock()
		if len(songs) > 0 {
			return nil
		}
	}
	return r.refillFromPlaylists(label)
}

// refillFromPlaylists opens a few of the style's playlists, more often of the
// best played, and mixes some songs of each: one playlist that isn't of the
// style, whatever its name says, is then a few songs and not hours of them.
func (r *roamer) refillFromPlaylists(label string) error {
	r.mu.Lock()
	pool := r.pools[label]
	r.mu.Unlock()
	remixes := roamsRemixes(label)
	if len(pool) == 0 {
		res, err := searchStylePlaylists(styleWords(label))
		if err != nil {
			return err
		}
		pool = slices.DeleteFunc(slices.Clone(res.Playlists), func(p music.Playlist) bool { return offStyle(p.Name, remixes) })
		if len(pool) == 0 {
			return errors.New("style: no playlists")
		}
	}
	var picked []music.Playlist
	for len(pool) > 0 && len(picked) < roamMix {
		at := min(rand.IntN(len(pool)), rand.IntN(len(pool)))
		picked = append(picked, pool[at])
		pool = append(pool[:at:at], pool[at+1:]...)
	}
	r.mu.Lock()
	r.pools[label] = pool
	r.mu.Unlock()
	mixed, errs := make([][]music.Track, len(picked)), make([]error, len(picked))
	var wg sync.WaitGroup
	for i := range picked {
		wg.Go(func() {
			detail, err := fetchPlaylist(listRef(&picked[i]))
			if err != nil {
				errs[i] = err
				return
			}
			mixed[i] = r.some(detail.Tracks, remixes)
		})
	}
	wg.Wait()
	// Playlists of a kind share songs, one singer's or another's.
	names := map[string]bool{}
	songs := slices.DeleteFunc(slices.Concat(mixed...), func(t music.Track) bool {
		had := names[t.Name]
		names[t.Name] = true
		return had
	})
	if len(songs) == 0 {
		return errors.Join(errs...)
	}
	rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
	r.mu.Lock()
	r.dealing[label] = songs
	r.mu.Unlock()
	return nil
}

// some is a few songs of a playlist that haven't played, at random, or none
// when many of its songs are remixes and the style isn't: the rest are then
// likely to be too, without saying so.
func (r *roamer) some(tracks []music.Track, remixes bool) []music.Track {
	r.mu.Lock()
	defer r.mu.Unlock()
	var songs []music.Track
	off := 0
	for _, t := range tracks {
		if offStyle(t.Name, remixes) {
			off++
		} else if !r.played[t.Ref()] && !t.Unavailable {
			songs = append(songs, t)
		}
	}
	if off*5 > len(tracks) {
		return nil
	}
	rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
	return songs[:min(len(songs), roamBatch)]
}

var (
	remixName   = regexp.MustCompile(`(?i)\bdj\b|dj版|\p{Han}dj|dj\p{Han}|remix|慢摇|车载|重低音|弹鼓|鼓版|phonk|hardstyle|加速版|降调|0\.\d+x|slowed|sped up|nightcore`)
	backingName = regexp.MustCompile(`(?i)伴奏|\bbeats?\b|儿歌|宝宝|铃声|asmr`)
)

// offStyle reports whether the name of a song or a playlist says that it
// isn't what a style is roamed for: a remix, but for the styles of them, or
// something that only goes with singing, or with children.
func offStyle(name string, remixes bool) bool {
	return backingName.MatchString(name) || !remixes && remixName.MatchString(name)
}

// roamsRemixes reports whether remixes are of the style.
func roamsRemixes(label string) bool {
	style, _ := styleIDs(label)
	return slices.Contains([]string{"dj", "electronic", "dance"}, style)
}

// styleIDs is what the source knows the style and the language of a radio as.
func styleIDs(label string) (style, language string) {
	for _, part := range strings.Split(label, "|") {
		for _, g := range roamGroups {
			for _, s := range g.styles {
				if s.label != part {
					continue
				}
				if isRoamLanguage(part) {
					language = s.id
				} else {
					style = s.id
				}
			}
		}
	}
	return
}

// styleSongs asks the account's source for songs of a style and a language;
// tests replace it.
var styleSongs = func(style, language string) (ts []music.Track, err error) {
	err = accountRadio(func(ctx context.Context, r music.Radio) (err error) {
		ts, err = r.Style(ctx, style, language, roamBatch)
		return err
	})
	return ts, err
}

// searchStylePlaylists finds the playlists of a style's words, at the
// account's source.
func searchStylePlaylists(words string) (*music.SearchResult, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	ctx, cancel := sourceContext()
	defer cancel()
	res, err := src.Search(ctx, words, music.SearchPlaylists, roamPlaylists, 0)
	if err == nil && res == nil {
		err = music.ErrUnavailable
	}
	return res, err
}

// roamChoice returns the selected style and language, including one loading.
func (a *app) roamChoice() (style, language string) {
	name := a.radioStarting
	if name == "" {
		name = a.pl.Radio()
	}
	if !isRoam(name) {
		return
	}
	for _, label := range strings.Split(strings.TrimPrefix(name, stylePrefix), "|") {
		if isRoamLanguage(label) {
			language = label
		} else {
			style = label
		}
	}
	return
}

func isRoamLanguage(label string) bool {
	for _, g := range roamGroups {
		if g.title != "语种" {
			continue
		}
		for _, s := range g.styles {
			if s.label == label {
				return true
			}
		}
	}
	return false
}

// playStyle toggles one style or one language; the two combine in a search.
func (a *app) playStyle(label string) {
	style, language := a.roamChoice()
	chosen := &style
	if isRoamLanguage(label) {
		chosen = &language
	}
	if *chosen == label {
		*chosen = ""
	} else {
		*chosen = label
	}
	label = strings.Trim(strings.Join([]string{style, language}, "|"), "|")
	name := styleRadio(label)
	if label == "" {
		a.exitRadio()
		return
	}
	a.startRadio(name, "这个风格暂时无法播放，请稍后再试")
}

// How the styles lay out: every card shares one grid of columns, so a column
// runs straight down from one card to the next.
const (
	roamPad     = 14 // inside a card
	roamGap     = 10 // between tiles
	roamTileMin = 76 // the narrowest a tile gets
	roamWide    = 9  // columns when mood and scene sit side by side
)

// roamSection lists the styles, each a tile that starts it: the languages as
// a row of capsules on top, as they go with any style, and the styles below
// in cards. Wide enough, mood and scene share a card of nine columns, four
// and five, and the genres fill two rows of the same nine under it.
func (a *app) roamSection() {
	ui.Row().Style(s.Align(s.End), s.Gap(16)).Children(func() {
		ui.Box().Style(s.Grow(1)).Children(func() { a.sectionLarge("风格漫游") })
		ui.Text(now(func() string {
			style, language := a.roamChoice()
			if picked := strings.Trim(strings.Join([]string{language, style}, " · "), " · "); picked != "" {
				return "当前：" + picked
			}
			if a.profile != nil && accountExtensions().Radio != nil {
				return "网易云官方场景漫游 · 开启私人DJ即可实时解读"
			}
			return "选一个风格开始，无需登录"
		})).Style(s.FontSize(13), s.TextColor(pal.muted), s.SingleLine(true), s.Margin(0, 0, 20, 0))
	})
	var languages, moods, scenes, genres []roamStyle
	for _, g := range roamGroups {
		switch g.title {
		case "语种":
			languages = g.styles
		case "心情":
			moods = g.styles
		case "场景":
			scenes = g.styles
		case "曲风":
			genres = g.styles
		}
	}
	ui.Row().Style(s.Wrap(true), s.GapX(8), s.GapY(8), s.Align(s.Center), s.Margin(0, 0, 16, 0)).Children(func() {
		ui.Text("语种").Style(s.FontSize(13), s.FontWeight(600), s.TextColor(pal.muted), s.Margin(0, 6, 0, 2))
		for i := range languages {
			a.languagePill(&languages[i])
		}
	})
	inner := func() float32 { return a.pageWidth() - 2*pagePad }
	ui.Column().Style(s.Gap(12)).Children(func() {
		by(func() int {
			cols := int((inner() - 2*roamPad + roamGap) / (roamTileMin + roamGap))
			if cols >= roamWide {
				return roamWide
			}
			return min(max(cols, 3), 8)
		}, func(cols int) {
			if cols == roamWide {
				a.roamPairCard(now(inner), "心情", moods, "场景", scenes)
				a.roamCard("曲风", genres, roamWide)
				return
			}
			a.roamCard("心情", moods, cols)
			a.roamCard("场景", scenes, cols)
			a.roamCard("曲风", genres, cols)
		})
	})
}

// roamCardBox is the card a group of styles sits in. Light, over the cover's
// colors, the settings' milky white would cover them: a thin pane of glass
// lets them through. The settings' cards keep theirs, over their own window.
func (a *app) roamCardBox() ui.Element {
	colors := func() (fill, edge s.Color) {
		if !a.pal.dark && a.settings.mainGlass() {
			return white.Alpha(0.25), white.Alpha(0.5)
		}
		return a.cardColors()
	}
	return ui.Column().Style(s.Padding(roamPad-2, roamPad, roamPad, roamPad), s.Radius(20), s.BorderWidth(0.5),
		s.Background(now(func() s.Color { fill, _ := colors(); return fill })),
		s.BorderColor(now(func() s.Color { _, edge := colors(); return edge })))
}

// roamTitle heads a group: its name and how many styles it holds.
func (a *app) roamTitle(title string, n int) ui.Element {
	return ui.Row().Style(s.Gap(6), s.Align(s.Baseline), s.Padding(0, 2)).Children(func() {
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(pal.text))
		ui.Text(strconv.Itoa(n)).Style(s.FontSize(12.5), s.TextColor(pal.faint))
	})
}

// roamCard is one group in a card, in cols columns. The genres end on a tile
// that roams a style picked at random, which fills the last cell of nine.
func (a *app) roamCard(title string, styles []roamStyle, cols int) {
	a.roamCardBox().Style(s.Gap(10)).Children(func() {
		a.roamTitle(title, len(styles))
		grid(just(cols)).Style(s.GapX(roamGap), s.GapY(roamGap)).Children(func() {
			for i := range styles {
				a.styleTile(&styles[i])
			}
			if title == "曲风" {
				a.shuffleTile()
			}
		})
	})
}

// roamPairCard puts two groups side by side in one card of nine columns, four
// for the first and five for the second, with a hairline between. inner is
// the width the card spans, which places the hairline in the gap.
func (a *app) roamPairCard(inner func() float32, leftTitle string, left []roamStyle, rightTitle string, right []roamStyle) {
	const split = 4
	a.roamCardBox().Children(func() {
		grid(just(roamWide)).Style(s.GapX(roamGap), s.GapY(roamGap)).Children(func() {
			a.roamTitle(leftTitle, len(left)).Style(s.ColumnStart(1), s.RowStart(1), s.ColumnSpan(int16(split)))
			a.roamTitle(rightTitle, len(right)).Style(s.ColumnStart(int16(split+1)), s.RowStart(1), s.ColumnSpan(int16(roamWide-split)))
			for i := range left {
				a.styleTile(&left[i]).Style(s.ColumnStart(int16(1+i%split)), s.RowStart(int16(2+i/split)))
			}
			for i := range right {
				a.styleTile(&right[i]).Style(s.ColumnStart(int16(split+1+i%(roamWide-split))), s.RowStart(int16(2+i/(roamWide-split))))
			}
		})
		x := func() float32 {
			tile := (inner() - 2*roamPad - (roamWide-1)*roamGap) / roamWide
			return roamPad + split*(tile+roamGap) - roamGap/2 - 0.5
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(x), s.Top(roamPad+28), s.Bottom(roamPad), s.Width(1), s.Background(pal.hairline))
	})
}

// languagePill is a language: a capsule that lit stays lit under any style
// chosen below, and goes out on a second click.
func (a *app) languagePill(st *roamStyle) {
	on := now(func() bool {
		_, language := a.roamChoice()
		return language == st.label
	})
	pill := ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Height(34), s.Padding(0, 14), s.Gap(7), s.Radius(999), s.Align(s.Center), s.BorderWidth(1)).
		FocusRing(false).Label(st.label)
	over, held := hovering(pill), pressing(pill)
	bg := inkTo(func() s.Color {
		switch {
		case on():
			return a.pal.accent.Alpha(0.16)
		case over.Get():
			return a.pal.press
		}
		return a.pal.hover
	}, motionHover)
	edge := inkTo(func() s.Color {
		if on() {
			return a.pal.accent
		}
		return a.pal.hairline
	}, motionHover)
	ink := now(func() s.Color {
		if on() {
			return a.pal.accent
		}
		return a.pal.text
	})
	down := easedOn(held.Get, ui.Snappy)
	pill.Style(s.Background(bg.Get), s.BorderColor(edge.Get), ui.LivePose(func() s.Transform { return s.Transform{Scale: 1 - 0.04*down.Get()} }))
	pill.OnClick(func() { a.playStyle(st.label) })
	pill.Children(func() {
		if st.icon != nil {
			ui.Icon(st.icon).Style(square(16), s.TextColor(ink))
		} else {
			ui.Text(st.glyph).Style(s.FontSize(15), s.FontWeight(800), s.TextColor(ink))
		}
		ui.Text(now(func() string {
			if on() && isRoam(a.radioStarting) {
				return "正在调频…"
			}
			return st.label
		})).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(pal.text), s.SingleLine(true))
	})
}

// shuffleTile roams a style picked at random, other than the one playing,
// keeping the language chosen.
func (a *app) shuffleTile() {
	tile := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Height(72), s.Gap(6), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1)).
		FocusRing(false).Label("随机漫游")
	over, held := hovering(tile), pressing(tile)
	bg := inkTo(func() s.Color {
		if over.Get() {
			return a.pal.hover
		}
		return s.Transparent
	}, motionHover)
	edge := inkTo(func() s.Color {
		if over.Get() {
			return a.pal.muted
		}
		return a.pal.faint
	}, motionHover)
	down := easedOn(held.Get, ui.Snappy)
	tile.Style(s.Background(bg.Get), s.BorderColor(edge.Get), ui.LivePose(func() s.Transform { return s.Transform{Scale: 1 - 0.03*down.Get()} }))
	tile.OnClick(func() {
		style, _ := a.roamChoice()
		var pick []string
		for _, g := range roamGroups {
			if g.title == "语种" {
				continue
			}
			for _, r := range g.styles {
				if r.label != style {
					pick = append(pick, r.label)
				}
			}
		}
		if len(pick) > 0 {
			a.playStyle(pick[rand.IntN(len(pick))])
		}
	})
	tile.Children(func() {
		ui.Icon(iconShuffle).Style(square(22), s.TextColor(pal.muted))
		ui.Text("随机漫游").Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(pal.muted), s.SingleLine(true))
	})
}

// styleTile is a style: lit while it plays, and framed in the accent under
// the pointer. The colors follow the cover playing when the settings say so,
// through the palette's accent.
func (a *app) styleTile(st *roamStyle) ui.Element {
	on := now(func() bool {
		style, language := a.roamChoice()
		return style == st.label || language == st.label
	})
	tile := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Height(72), s.Gap(6), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1.5)).
		FocusRing(false).Label(st.label)
	over, held := hovering(tile), pressing(tile)
	bg := inkTo(func() s.Color {
		switch {
		case on():
			return a.pal.accent.Alpha(0.16)
		case over.Get():
			return a.pal.press
		}
		return a.pal.hover
	}, motionHover)
	edge := inkTo(func() s.Color {
		if on() {
			return a.pal.accent
		}
		return s.Transparent
	}, motionHover)
	ink := now(func() s.Color {
		if on() {
			return a.pal.accent
		}
		return a.pal.text
	})
	up, down := easedOn(over.Get, ui.Snappy), easedOn(held.Get, ui.Snappy)
	tile.Style(s.Background(bg.Get), s.BorderColor(edge.Get), ui.LivePose(func() s.Transform {
		return s.Transform{Y: -2 * up.Get() * (1 - down.Get()), Scale: 1 - 0.03*down.Get()}
	}))
	tile.OnClick(func() { a.playStyle(st.label) })
	// The icon, or the glyph of a language, colored as color says.
	mark := func(color func() s.Color) {
		if st.icon != nil {
			ui.Icon(st.icon).Style(square(22), s.TextColor(color))
		} else {
			ui.Text(st.glyph).Style(s.FontSize(21), s.FontWeight(800), s.TextColor(color), s.LineHeight(1.15))
		}
	}
	return tile.Children(func() {
		// Under the pointer the icon lights up: a blurred copy of it in the
		// accent shows through behind the sharp one. The copy is a normal
		// child and the sharp one absolute, as absolute children paint last.
		ui.Box().Style(square(22)).Children(func() {
			ui.Show(over.Get, func() {
				ui.Box().Style(square(22), s.Opacity(0.8), s.Align(s.Center), s.Justify(s.Center)).Blur(6).Children(func() {
					mark(now(func() s.Color { return a.pal.accent }))
				})
			})
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), square(22), s.Align(s.Center), s.Justify(s.Center)).Children(func() { mark(ink) })
		})
		// The label stays in the text color: the icon alone takes the
		// accent, so a row of chosen tiles still reads as words.
		ui.Text(now(func() string {
			if on() && isRoam(a.radioStarting) {
				return "正在调频…"
			}
			return st.label
		})).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(pal.text), s.SingleLine(true))
		when(on, func() {
			ui.Icon(iconCheck).Style(s.Position(s.Absolute), s.Top(8), s.Right(9), square(11), s.TextColor(pal.accent))
		})
	})
}
