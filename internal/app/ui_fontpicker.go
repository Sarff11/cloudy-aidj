package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fontPicker is the dialog of the fonts beyond those on offer: every
// family of the system's, and the files the listener imports.
type fontPicker struct {
	open  bool
	query string
	names []string // the system's families, read as the dialog opens
	// lyric says the font chosen is the lyrics' (settings.LyricFont),
	// not the app's.
	lyric bool
	// lang is the language it is chosen for (fontLangs).
	lang int
}

// moreFonts is the last choice of the font select, which opens the picker.
const moreFonts = "更多字体…"

// fontPickerLimit is how many families the list shows at once: each is
// drawn in its own font, which DirectWrite loads the first time.
const fontPickerLimit = 200

func (a *app) openFontPicker(lyric bool, lang int) {
	p := &a.settingsView.fontPick
	p.open, p.query, p.lyric, p.lang = true, "", lyric, lang
	p.names = systemFontNames()
	a.redraw()
}

// setFont makes id the app's font, or the lyrics' when the picker was
// opened for them.
func (a *app) setFont(id string) {
	p := &a.settingsView.fontPick
	*a.fontSetting(p.lyric, p.lang) = id
	a.loadFont()
	a.changed()
	a.redraw()
}

// fontPickerDialog lists the system's fonts, each in itself, to search and
// choose from, and imports a font file.
func (a *app) fontPickerDialog() {
	p := &a.settingsView.fontPick
	ink := a.inkOn(false)
	win := ui.Current().Size()
	a.dialog("font-picker", 0.35, &p.open, func(panel ui.Element) {
		panel.Style(s.Width(func() float32 { return min(560, win.Get().Width-80) }),
			s.Height(func() float32 { return min(640, win.Get().Height-56) }), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			lang := fontLangs[min(max(p.lang, 0), len(fontLangs)-1)]
			title := "选择界面字体"
			if p.lyric {
				title = "选择歌词字体"
			}
			if p.lang != langChinese {
				title = "选择" + lang.label + title[len("选择"):]
			}
			close := func() { p.open = false }
			dialogHeader(ink, title, "本机已安装的字体；缺少的汉字会用默认字体显示", close)
			query := a.typed(func() *string { return &p.query })
			field := ui.Row().Style(s.Height(34), s.PaddingX(12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.Margin(0, 28, 10, 28), s.BorderWidth(1))
			var input *ui.TextInputElement
			field.Children(func() {
				ui.Icon(iconSearch).Style(square(13), s.TextColor(ink.muted))
				input = ui.TextInputBase(query).Placeholder("搜索字体名称")
				input.AutoFocus()
				input.Label("搜索字体名称").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
				when(func() bool { return p.query != "" }, func() {
					iconButton(iconX, 11, ink.muted, "清除搜索").Style(square(20)).OnClick(func() { p.query = "" })
				})
			})
			field.Style(
				s.Dynamic(func() s.Attr {
					if input.Focused() {
						return s.Of(s.Background(pal.bg), s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6)))
					}
					return s.Of(s.Background(ink.hover), s.BorderColor(ink.line))
				}))
			// The families that match, and how many more there are.
			matching := func() (shown []string, more int) {
				q := strings.ToLower(strings.TrimSpace(p.query))
				for _, name := range p.names {
					if q != "" && !strings.Contains(strings.ToLower(name), q) {
						continue
					}
					if len(shown) == fontPickerLimit {
						more++
						continue
					}
					shown = append(shown, name)
				}
				return shown, more
			}
			ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Padding(0, 20, 4, 20)).Children(func() {
				when(func() bool { shown, _ := matching(); return len(shown) == 0 }, func() {
					ui.Text("没有找到匹配的字体").Style(s.FontSize(13), s.TextColor(ink.faint), s.Margin(24, 0, 0, 10))
				})
				ui.For(now(func() []string { shown, _ := matching(); return shown }), func(name string) string { return name }, func(name string) {
					id := systemFontPrefix + name
					chosen := now(func() bool { return *a.fontSetting(p.lyric, p.lang) == id })
					ui.ButtonBase().Label(name).FocusRing(false).Style(s.Height(52), s.Shrink(0), s.PaddingX(12), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
						s.When(now(func() bool { return !chosen() }), s.Hover(s.Background(ink.hover))), s.When(chosen, s.Background(pal.accent.Alpha(0.12)))).Children(func() {
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(name).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
							ui.Text(lang.sample).Style(s.Font(name), s.FontSize(16), s.SingleLine(true))
						})
						ui.Show(chosen, func() {
							ui.Icon(iconCheck).Style(square(14), s.Shrink(0), s.TextColor(pal.accent))
						})
					}).OnClick(func() { a.setFont(id) })
				})
				when(func() bool { _, more := matching(); return more > 0 }, func() {
					ui.Text(now(func() string {
						_, more := matching()
						return fmt.Sprintf("还有 %d 个字体，输入名称缩小范围", more)
					})).Style(s.FontSize(12), s.TextColor(ink.faint), s.Margin(10, 0, 6, 12))
				})
			})
			dialogFooter(func() {
				settingButton(ink, "导入字体文件…", iconPlus, false, false).OnClick(a.importFont)
				settingButton(ink, "恢复默认", iconReload, false, false).OnClick(func() { a.setFont("") })
				ui.Spacer()
				primaryButton("完成", iconCheck).OnClick(close)
			})
		})
	})
}

// chooseFontFile asks for a font file; tests replace it.
var chooseFontFile = func(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "选择字体文件",
		Filters: []mygo.FileFilter{{Name: "字体", Extensions: []string{"ttf", "otf", "ttc", "otc"}}}})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// importFont copies a font file the listener picks into the app's data,
// where it is registered at every start, and makes it the app's font. The
// dialog waits for the main thread, which shows it.
func (a *app) importFont() {
	win := a.win
	go func() {
		path, err := chooseFontFile(win)
		if err != nil || path == "" {
			return
		}
		file, err := copyFontFile(path)
		a.post(func() {
			if err == nil {
				err = registerImportedFont(file)
			}
			if err != nil {
				log.Printf("import font %s: %v", path, err)
				a.toast = "无法导入这个字体文件"
				a.redraw()
				return
			}
			id := importedFontPrefix + file
			if a.fontsLoaded == nil {
				a.fontsLoaded = map[string]bool{}
			}
			a.fontsLoaded[id] = true
			a.setFont(id)
			a.toast = "已导入并使用「" + fontOf(id).label + "」"
		})
	}()
}

// copyFontFile copies a font into the imported fonts' directory, under its
// own name, and returns that name.
func copyFontFile(path string) (string, error) {
	dir, err := importedFontsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Base(path)
	dst := filepath.Join(dir, name)
	if filepath.Clean(path) == filepath.Clean(dst) {
		return name, nil
	}
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return name, out.Close()
}
