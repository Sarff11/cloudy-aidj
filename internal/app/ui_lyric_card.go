package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// lyricCardState holds the state for the lyric share card modal dialog.
// Add `lyricCard lyricCardState` on `app` in app.go.
type lyricCardState struct {
	open            bool
	song            music.Track
	lines           []lyrics.Line
	selected        []bool
	showTranslation bool
	hasTranslation  bool
	theme           lyricCardTheme
	themeChosen     bool
	cover           image.Image
	coverURL        string
	coverLoading    bool
	previewBmp      *ui.Bitmap
	previewKey      string
	previewErr      string
	previewBusy     bool
	busy            bool
	gen             int
}

func (a *app) canOpenLyricCard() bool {
	if a.pl == nil || a.pl.Current() == nil {
		return false
	}
	lines, _ := a.shownLyrics()
	return len(filterLyricCardLines(lines)) > 0
}

func (a *app) openLyricCard() {
	if a.pl == nil || a.pl.Current() == nil {
		a.say("lyric-card", "当前没有正在播放的歌曲")
		return
	}
	cur := *a.pl.Current()
	rawLines, _ := a.shownLyrics()
	lines := filterLyricCardLines(rawLines)
	if len(lines) == 0 {
		a.say("lyric-card", "当前歌曲暂无歌词")
		return
	}

	curIdx := 0
	if !lyrics.IsPlain(lines) {
		curIdx = lyrics.Index(lines, a.pl.Position()+a.lyricShift(cur.Ref()))
		if curIdx < 0 {
			curIdx = 0
		}
	}

	st := &a.lyricCard
	theme := st.theme
	if !st.themeChosen {
		if cur.Album.ImageURL != "" {
			theme = lyricCardCover
		} else {
			theme = lyricCardLight
		}
	}

	st.gen++
	gen := st.gen
	hasTrans := hasLyricCardTranslation(lines)
	*st = lyricCardState{
		open:            true,
		song:            cur,
		lines:           lines,
		selected:        defaultLyricCardSelection(lines, curIdx),
		showTranslation: hasTrans,
		hasTranslation:  hasTrans,
		theme:           theme,
		themeChosen:     true,
		coverURL:        cur.Album.ImageURL,
		coverLoading:    cur.Album.ImageURL != "",
		gen:             gen,
	}

	if url := cur.Album.ImageURL; url != "" {
		fetchURL := sizedImage(url, 600)
		go func() {
			img, err := fetchImage(fetchURL)
			if err != nil {
				img = nil
			}
			a.post(func() {
				if st.gen != gen || !st.open {
					return
				}
				st.cover = img
				st.coverLoading = false
				st.previewKey = ""
				a.scheduleLyricCardPreview()
			})
		}()
	}

	a.scheduleLyricCardPreview()
	a.redraw()
}

func (st *lyricCardState) selectedCount() int {
	n := 0
	for _, on := range st.selected {
		if on {
			n++
		}
	}
	return n
}

func (st *lyricCardState) input(width int) lyricCardInput {
	var picked []lyricCardLine
	for i, l := range st.lines {
		if i < len(st.selected) && st.selected[i] {
			picked = append(picked, lyricCardLine{
				Text:        l.Text,
				Translation: l.Translation,
			})
		}
	}
	return lyricCardInput{
		Title:           st.song.Name,
		Artist:          st.song.ArtistNames(),
		Album:           st.song.Album.Name,
		Cover:           st.cover,
		Lines:           picked,
		ShowTranslation: st.showTranslation && st.hasTranslation,
		Theme:           st.theme,
		Width:           width,
	}
}

func (st *lyricCardState) key() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(st.gen))
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(int(st.theme)))
	b.WriteByte('|')
	if st.showTranslation {
		b.WriteByte('1')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('|')
	if st.cover != nil {
		b.WriteByte('C')
	} else {
		b.WriteByte('0')
	}
	b.WriteByte('|')
	for _, on := range st.selected {
		if on {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func (a *app) scheduleLyricCardPreview() {
	st := &a.lyricCard
	if !st.open {
		return
	}
	if st.selectedCount() == 0 {
		st.previewBmp = nil
		st.previewErr = ""
		st.previewKey = st.key()
		st.previewBusy = false
		return
	}
	key := st.key()
	if key == st.previewKey && st.previewBmp != nil {
		return
	}
	gen := st.gen
	in := st.input(540)
	st.previewKey = key
	st.previewBusy = true
	st.previewErr = ""
	go func() {
		data, err := renderLyricCardPNG(in)
		var img image.Image
		if err == nil {
			img, err = png.Decode(bytes.NewReader(data))
		}
		a.post(func() {
			if st.gen != gen || !st.open || st.previewKey != key {
				return
			}
			st.previewBusy = false
			if err != nil {
				st.previewErr = err.Error()
				st.previewBmp = nil
				return
			}
			st.previewBmp = ui.NewBitmap(img)
			st.previewErr = ""
		})
	}()
}

func (a *app) exportLyricCard(copyOnly bool) {
	st := &a.lyricCard
	if st.busy {
		return
	}
	if st.selectedCount() == 0 {
		a.say("lyric-card", "请先选择至少一行歌词")
		return
	}
	in := st.input(lyricCardDefaultWidth)
	title := st.song.Name
	st.busy = true
	a.redraw()

	go func() {
		data, err := renderLyricCardPNG(in)
		if err != nil {
			a.post(func() {
				st.busy = false
				a.say("lyric-card", "生成歌词卡片失败："+err.Error())
			})
			return
		}
		if copyOnly {
			err = copyLyricCardPNG(data)
			a.post(func() {
				st.busy = false
				if err != nil {
					a.say("lyric-card", "复制图片失败："+err.Error())
					return
				}
				a.say("lyric-card", "歌词卡片已复制到剪贴板")
			})
			return
		}
		path, err := saveLyricCardPNG("", title, data, time.Now())
		a.post(func() {
			st.busy = false
			if err != nil {
				a.say("lyric-card", "保存图片失败："+err.Error())
				return
			}
			a.say("lyric-card", "歌词卡片已保存："+path)
		})
	}()
}

func (a *app) lyricCardDialog() {
	st := &a.lyricCard
	a.dialog("lyric-card", 0.35, &st.open, func(panel ui.Element) {
		ink := a.inkOn(a.nowPlaying)
		panel.Label("分享歌词卡片").Style(s.Width(760), s.Overflow(s.Clip), s.TextColor(ink.text))
		a.dialogPane(panel, 26, a.nowPlaying)
		close := func() { st.open = false }
		panel.Children(func() {
			by(func() int { return st.gen }, func(int) {
				sub := st.song.Name
				if artists := st.song.ArtistNames(); artists != "" {
					sub += " - " + artists
				}
				dialogHeader(ink, "分享歌词卡片", sub, close)

				ui.Row().Style(s.PaddingX(28), s.Gap(22), s.Align(s.Stretch)).Children(func() {
					// Left column: selectable lyric lines.
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(10)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
							ui.Text(now(func() string {
								return fmt.Sprintf("已选 %d / %d 行（最多 %d 行）", st.selectedCount(), len(st.lines), lyricCardMaxSelect)
							})).Style(s.FontSize(12.5), s.TextColor(ink.muted))
							settingButton(ink, "清空", nil, now(func() bool { return st.selectedCount() == 0 }), false).OnClick(func() {
								for i := range st.selected {
									st.selected[i] = false
								}
								a.scheduleLyricCardPreview()
								a.redraw()
							})
						})

						ui.ScrollView().Style(s.Height(350), s.Radius(14), s.Padding(8), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								for i, line := range st.lines {
									idx := i
									l := line
									picked := now(func() bool { return idx < len(st.selected) && st.selected[idx] })
									ui.ButtonBase().FocusRing(false).Label(l.Text).Style(
										s.Padding(8, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
										s.When(picked, s.Background(pal.accent.Alpha(0.14))),
										s.When(now(func() bool { return !picked() }), s.Hover(s.Background(ink.hover))),
									).OnClick(func() {
										if idx >= len(st.selected) {
											return
										}
										if !st.selected[idx] && st.selectedCount() >= lyricCardMaxSelect {
											a.say("lyric-card", fmt.Sprintf("最多选择 %d 行歌词", lyricCardMaxSelect))
											return
										}
										st.selected[idx] = !st.selected[idx]
										a.scheduleLyricCardPreview()
										a.redraw()
									}).Children(func() {
										ui.Box().Style(
											square(18), s.Radius(999), s.Shrink(0), centered,
											s.BorderWidth(1.5),
											s.When(picked, s.Background(pal.accent), s.BorderColor(pal.accent)),
											s.When(now(func() bool { return !picked() }), s.BorderColor(ink.faint)),
										).Children(func() {
											ui.Show(picked, func() {
												ui.Icon(iconCheck).Style(square(11), s.TextColor(pal.onAccent))
											})
										})
										ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(l.Text).Style(s.FontSize(13.5), s.FontWeight(500), s.LineHeight(1.35), s.TextAlign(s.Start))
											if strings.TrimSpace(l.Translation) != "" {
												ui.Show(now(func() bool { return st.showTranslation }), func() {
													ui.Text(l.Translation).Style(s.FontSize(12), s.TextColor(ink.muted), s.LineHeight(1.3), s.TextAlign(s.Start))
												})
											}
										})
									})
								}
							})
						})
					})

					// Right column: live styled preview and theme/translation controls.
					ui.Column().Style(s.Width(296), s.Shrink(0), s.Gap(12)).Children(func() {
						ui.Box().Style(
							s.Height(300), s.Radius(14), centered, s.Overflow(s.Clip),
							s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line), s.Padding(8),
						).Children(func() {
							type previewView struct {
								bmp  *ui.Bitmap
								busy bool
								err  string
							}
							by(func() previewView {
								return previewView{bmp: st.previewBmp, busy: st.previewBusy, err: st.previewErr}
							}, func(pv previewView) {
								if pv.bmp != nil {
									ui.Image(pv.bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
									return
								}
								msg := "请先选择至少一行歌词"
								switch {
								case pv.busy:
									msg = "正在生成预览…"
								case pv.err != "":
									msg = "预览生成失败"
								}
								ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center))
							})
						})

						ui.Row().Style(s.Justify(s.Center)).Children(func() {
							a.segmented(
								func() int { return int(st.theme) },
								func(i int) {
									st.theme = lyricCardTheme(i)
									st.themeChosen = true
									a.scheduleLyricCardPreview()
									a.redraw()
								},
								lyricCardThemeLabels...,
							).Label("卡片主题")
						})

						if st.hasTranslation {
							ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.PaddingX(4)).Children(func() {
								ui.Text("显示翻译").Style(s.FontSize(13.5))
								settingSwitch(&st.showTranslation, func() {
									a.scheduleLyricCardPreview()
									a.redraw()
								}).Label("切换卡片翻译")
							})
						}
					})
				})
			})

			dialogFooter(func() {
				disabled := now(func() bool { return st.busy || st.selectedCount() == 0 })
				settingButton(ink, "取消", nil, false, false).OnClick(close)
				settingButton(ink, "保存图片", iconDownload, disabled, false).OnClick(func() {
					a.exportLyricCard(false)
				})
				primaryButton("复制图片", iconCopy).Disabled(disabled).OnClick(func() {
					a.exportLyricCard(true)
				})
			})
		})
	})
}
