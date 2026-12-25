package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The introduction of an artist, an album, a playlist or a podcast shows
// two lines in its page's header; a click on them shows all of it in a
// dialog, its paragraphs as they were written. An artist's has more than
// its page says, which the dialog asks their source for, where it has
// SongInfo.

var fetchArtistIntro = sourceArtistIntro

// introView is the dialog of an introduction.
type introView struct {
	open     bool
	title    string
	text     string
	artist   music.Ref // whose whole introduction to ask for, if an artist's
	loading  bool
	sections []music.IntroSection
	err      string
}

// introLine is the two lines of an introduction in a page's header, which
// open the whole of it. artist is the artist, for theirs.
func (a *app) introLine(title string, text func() string, artist music.Ref) {
	text = now(text)
	line := func() string { return strings.Join(strings.Fields(text()), " ") }
	ui.Show(func() bool { return line() != "" }, func() {
		b := ui.ButtonBase().FocusRing(false).Label(title).Tooltip("查看全部").Style(s.Gap(8), s.Align(s.End), s.Justify(s.Start), s.Margin(2, 0, 0, 0))
		b.OnClick(func() { a.openIntro(title, strings.TrimSpace(ui.Untrack(text)), artist) })
		b.Children(func() {
			ui.Text(line).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.MaxLines(2), s.LineHeight(1.45), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Shrink(0), s.TextColor(pal.muted), s.When(hovering(b), s.TextColor(pal.text))).Children(func() {
				ui.Text("全部").Style(s.FontSize(12), s.FontWeight(600))
				ui.Icon(iconForward).Style(square(12))
			})
		})
	})
}

func (a *app) openIntro(title, text string, artist music.Ref) {
	v := &a.more.intro
	*v = introView{open: true, title: title, text: text, artist: artist}
	if artist.IsZero() || sourceExtensions(artist).SongInfo == nil {
		return
	}
	if got, ok := a.more.introCache[artist]; ok {
		v.useArtistIntro(got)
		return
	}
	v.loading = true
	go func() {
		var got artistIntro
		intro, err := fetchArtistIntro(artist)
		if err == nil {
			got.brief, got.sections = intro.Brief, intro.Sections
		}
		a.post(func() {
			if v.artist != artist {
				return
			}
			v.loading = false
			if err != nil {
				v.err = "完整介绍加载失败"
				return
			}
			if a.more.introCache == nil {
				a.more.introCache = map[music.Ref]artistIntro{}
			}
			a.more.introCache[artist] = got
			v.useArtistIntro(got)
		})
	}()
}

// artistIntro is an artist's whole introduction, as their source gave it.
type artistIntro struct {
	brief    string
	sections []music.IntroSection
}

func (v *introView) useArtistIntro(got artistIntro) {
	if len([]rune(got.brief)) > len([]rune(v.text)) {
		v.text = got.brief
	}
	v.sections = got.sections
}

// introDialog shows a whole introduction.
func (a *app) introDialog() {
	v := &a.more.intro
	win := ui.Current().Size()
	a.dialog("intro", 0.35, &v.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(560), s.MaxHeight(func() float32 { return max(240, win.Get().Height-120) }), s.TextColor(ink.text))
		panel.Children(func() {
			dialogHeader(ink, v.title, "", func() { v.open = false; a.redraw() })
			ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Padding(0, 28, 26, 28)).Children(func() {
				ui.Column().Style(s.Gap(18)).Children(func() {
					by(func() string { return v.text }, func(text string) { introText(text, ink) })
					each(func() []music.IntroSection { return v.sections }, func(_ int, sec *music.IntroSection) {
						ui.Column().Style(s.Gap(8)).Children(func() {
							if sec.Title != "" {
								ui.Text(sec.Title).Style(s.FontSize(15), s.FontWeight(700))
							}
							introText(sec.Text, ink)
						})
					})
					when(func() bool { return v.loading || v.err != "" }, func() {
						ui.Text(now(func() string {
							if v.loading {
								return "正在加载完整介绍…"
							}
							return v.err
						})).Style(s.FontSize(13), s.TextColor(ink.muted))
					})
				})
			})
		})
	})
}

// introText is paragraphs, as they were written.
func introText(text string, ink paneInk) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		for para := range strings.SplitSeq(text, "\n") {
			if para = strings.TrimSpace(para); para != "" {
				ui.Text(para).Selectable().Style(s.FontSize(14), s.LineHeight(1.65), s.TextColor(ink.text.Alpha(0.86)))
			}
		}
	})
}
