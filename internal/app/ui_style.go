package app

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Roaming a style plays on through songs of one kind, as the app's radios do,
// as "style:<label>". NetEase's own scene modes aren't open beyond a few, and
// need the listener signed in: this goes by the public playlists of the style,
// best played first, which works for anyone, though not to their taste.

// A roamStyle is a style to roam: what it is called, what shows on its tile,
// its verified NetEase SCENE_RCMD subMode (when available for signed-in
// personalized roaming), and what finds its fallback playlists.
type roamStyle struct {
	label   string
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
		{label: "华语", glyph: "中", words: "华语", subMode: "CHINESE"},
		{label: "欧美", glyph: "En", words: "欧美", subMode: "ENGLISH"},
		{label: "粤语", glyph: "粤", words: "粤语", subMode: "YUEYU"},
		{label: "日语", glyph: "あ", words: "日语", subMode: "JAPANESE"},
		{label: "K-Pop", glyph: "한", words: "K-Pop", subMode: "K_POP"},
		{label: "法语", glyph: "Fr", words: "法语"},
		{label: "全球", icon: iconGlobe, words: "世界音乐", subMode: "GLOBAL"},
	}},
	{"心情", []roamStyle{
		{label: "伤感", icon: iconHeartCrack, words: "伤感", subMode: "NIGHT_EMO"},
		{label: "放松", icon: iconFlower, words: "放松", subMode: "RELAX"},
		{label: "欢快", icon: iconParty, words: "欢快", subMode: "CHEERFUL"},
		{label: "抒情", icon: iconFeather2, words: "抒情", subMode: "LYRICAL"},
		{label: "治愈", icon: iconSprout, words: "治愈", subMode: "CURE"},
		{label: "情歌", icon: iconHeart2, words: "情歌", subMode: "ROMANTIC"},
		{label: "励志", icon: iconFlame, words: "励志", subMode: "INSPIRATIONAL"},
		{label: "经典", icon: iconTape, words: "经典 老歌", subMode: "JINGDIAN"},
	}},
	{"场景", []roamStyle{
		{label: "运动", icon: iconDumbbell, words: "运动 跑步", subMode: "EXERCISE"},
		{label: "助眠", icon: iconMoonStar, words: "助眠", subMode: "SLEEP_HELP"},
		{label: "专注", icon: iconBook, words: "专注 学习", subMode: "FOCUS"},
		{label: "下雨天", icon: iconUmbrella, words: "下雨天", subMode: "RAINY"},
		{label: "打游戏", icon: iconGamepad, words: "打游戏", subMode: "GAMES"},
		{label: "出行", icon: iconCar, words: "出行 自驾", subMode: "COMMUTE"},
		{label: "洗澡", icon: iconBath, words: "洗澡"},
		{label: "咖啡馆", icon: iconCoffee, words: "咖啡馆", subMode: "COFFEE_SHOP"},
		{label: "舞蹈", icon: iconSteps, words: "舞蹈", subMode: "DANCE"},
		{label: "影视", icon: iconClapper, words: "影视金曲", subMode: "YINGSHI"},
	}},
	{"曲风", []roamStyle{
		{label: "R&B", icon: iconMicVocal, words: "R&B", subMode: "RHYTHM_BLUES"},
		{label: "说唱", icon: iconMic, words: "说唱", subMode: "RAP"},
		{label: "电音", icon: iconWave, words: "电音", subMode: "ELECTRONIC"},
		{label: "摇滚", icon: iconZap, words: "摇滚", subMode: "ROCK"},
		{label: "民谣", icon: iconGuitar, words: "民谣", subMode: "FOLK"},
		{label: "国风", icon: iconFan, words: "国风", subMode: "GUOFENG"},
		{label: "轻音乐", icon: iconLeaf, words: "轻音乐", subMode: "LIGHT"},
		{label: "古典", icon: iconPiano, words: "古典"},
		{label: "爵士", icon: iconWine, words: "爵士", subMode: "JAZZ"},
		{label: "蓝调", icon: iconCloudMoon, words: "蓝调", subMode: "BLUE"},
		{label: "慢摇 DJ", icon: iconDisc, words: "慢摇 DJ"},
		{label: "二次元", icon: iconWand, words: "二次元", subMode: "ACG"},
		{label: "拉丁", icon: iconSun, words: "拉丁", subMode: "LATIN"},
		{label: "放克", icon: iconRadioOld, words: "放克 Funk"},
		{label: "乡村乐", icon: iconWheat, words: "乡村", subMode: "COUNTRY"},
		{label: "音乐剧", icon: iconDrama, words: "音乐剧", subMode: "MUSICAL"},
		{label: "宝藏原创", icon: iconGem, words: "宝藏 原创"},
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

// How a style goes on: from one playlist at a time, a few songs at a time, of
// the best played it finds.
const (
	roamPlaylists = 12
	roamBatch     = 8
)

// roamer deals the songs of styles out of their playlists, on the goroutines
// radios load on.
type roamer struct {
	mu      sync.Mutex
	pools   map[string][]music.Playlist // the playlists found for a style
	dealing map[string][]music.Track    // what is left of the one it is on
	played  map[music.Ref]bool          // songs dealt, none twice
}

// next returns a few songs of a style that haven't played.
func (r *roamer) next(label string) ([]music.Track, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pools == nil {
		r.pools, r.dealing, r.played = map[string][]music.Playlist{}, map[string][]music.Track{}, map[music.Ref]bool{}
	}
	for tries := 0; tries < 4; tries++ {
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
		if len(out) > 0 {
			return out, nil
		}
		if err := r.refill(label); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("style: no songs left")
}

// refill opens another of the style's playlists, shuffled: more often one of
// the best played.
func (r *roamer) refill(label string) error {
	pool := r.pools[label]
	if len(pool) == 0 {
		res, err := searchStylePlaylists(styleWords(label))
		if err != nil {
			return err
		}
		if pool = res.Playlists; len(pool) == 0 {
			return errors.New("style: no playlists")
		}
	}
	at := min(rand.IntN(len(pool)), rand.IntN(len(pool)))
	pl := pool[at]
	r.pools[label] = append(pool[:at:at], pool[at+1:]...)
	detail, err := fetchPlaylist(listRef(&pl))
	if err != nil {
		return err
	}
	songs := slices.Clone(detail.Tracks)
	rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
	r.dealing[label] = songs
	return nil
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
