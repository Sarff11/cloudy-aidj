package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

type lyricDownloadState struct {
	open, saving bool
	song         music.Track
	timestamps   bool
	translations bool
	separate     bool
	format       string
}

func (a *app) openLyricDownload(song music.Track) {
	if a.lyricDownload.saving {
		a.toast = "正在保存歌词，请稍候"
		return
	}
	a.lyricDownload = lyricDownloadState{open: true, song: song, timestamps: true, translations: true, format: "LRC"}
	a.redraw()
}

func (a *app) lyricDownloadDialog() {
	st := &a.lyricDownload
	a.dialog("download-lyrics", 0.25, &st.open, func(panel ui.Element) {
		ink := a.inkOn(a.nowPlaying)
		panel.Label("下载歌词").Style(s.Width(480), s.Overflow(s.Clip), s.TextColor(ink.text))
		a.dialogPane(panel, 26, a.nowPlaying)
		option := func(on *bool, label string) { settingSwitch(on, a.redraw).Label(label) }
		row := func(label string, control func(), attrs ...s.Attr) ui.Element {
			return ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Of(attrs...)).Children(func() {
				ui.Text(label).Style(s.FontSize(14))
				control()
			})
		}
		// The height itself grows and shrinks, the dialog with it.
		reveal := func(shown func() bool, height float32, build func() ui.Element) {
			shown = now(shown)
			k := func() float32 { return b2f(shown()) }
			if a.motion > motionOff {
				eased := easedOn(shown, motionPane)
				k = func() float32 { return clamp01(eased.Get()) }
			}
			ui.Show(func() bool { return shown() || k() > 0 }, func() {
				group := ui.Column().Disabled(func() bool { return !shown() })
				group.Children(func() {
					content := build().Style(s.Margin(18, 0, 0, 0), s.Shrink(0))
					group.Style(s.Shrink(0), s.Overflow(s.Clip), ui.LiveOpacity(k), s.Height(func() float32 {
						if measured := content.Size().Get().Height; measured > 0 {
							height = measured
						}
						return (height + 18) * k()
					}))
				})
			})
		}
		panel.Children(func() {
			close := func() { st.open = false }
			dialogHeader(ink, "下载歌词", st.song.Name, close)
			ui.Column().Style(s.PaddingX(28)).Children(func() {
				row("包含时间戳", func() { option(&st.timestamps, "切换歌词时间戳") })
				reveal(func() bool { return st.timestamps }, 32, func() ui.Element {
					return row("时间戳格式", func() {
						formats := []string{"LRC", "SRT"}
						a.segmented(func() int {
							if st.format == formats[1] {
								return 1
							}
							return 0
						}, func(i int) { st.format = formats[i] }, formats...).Label("歌词文件格式")
					})
				})
				ui.Text(now(func() string {
					switch {
					case !st.timestamps:
						return "保存为 TXT 纯文本，不包含时间戳。"
					case st.format == "SRT":
						return "SRT 包含字幕起止时间，适合导入 PR、达芬奇等剪辑软件。"
					}
					return "LRC 保留歌词时间轴，适合音乐播放器。"
				})).Style(s.Margin(18, 0, 0, 0), s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(ink.muted))
				row("包含翻译", func() { option(&st.translations, "切换歌词翻译") }, s.Margin(18, 0, 0, 0))
				reveal(func() bool { return st.translations }, 20, func() ui.Element {
					return row("分离翻译", func() { option(&st.separate, "切换分离翻译") })
				})
				reveal(func() bool { return st.translations && st.separate }, 20, func() ui.Element {
					return ui.Text("在所选文件夹中保存为“歌曲名-原词”和“歌曲名-翻译”两个文件。").Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(ink.muted))
				})
			})
			dialogFooter(func() {
				settingButton(ink, "取消", nil, false, false).OnClick(close)
				primaryButton("选择保存位置", iconDownload).Disabled(now(func() bool { return st.saving })).OnClick(func() {
					if st.saving {
						return
					}
					format := "txt"
					if st.timestamps {
						format = strings.ToLower(st.format)
					}
					r := a.lyricDownloadRequest(st.song, format, st.translations)
					st.open, st.saving = false, true
					go func() {
						path, err := r.save()
						a.post(func() {
							st.saving = false
							if err != nil {
								a.toast = "下载歌词失败：" + err.Error()
							} else if path != "" {
								a.toast = "歌词已保存：" + path
							}
						})
					}()
				})
			})
		})
	})
}

// A request keeps the song, options and cached lyrics from the UI thread.
// Changing tracks while a file dialog or network request is open cannot change it.
type lyricDownloadRequest struct {
	song         music.Track
	lines        []lyrics.Line
	loaded       bool
	format       string
	translations bool
	separate     bool
	folder       string
	parent       *mygo.Window
	// overwrite asks whether the files called names, in the folder, may be
	// written over.
	overwrite func(folder string, names []string) bool
}

func (a *app) lyricDownloadRequest(song music.Track, format string, translations bool) lyricDownloadRequest {
	r := lyricDownloadRequest{song: song, format: format, translations: translations, separate: translations && a.lyricDownload.separate, folder: a.downloadFolder(), parent: a.win, overwrite: a.askOverwrite}
	if current := a.pl.Current(); current != nil && current.Ref() == song.Ref() && current.LocalPath == song.LocalPath {
		lines, loaded := a.pl.Lyrics()
		r.lines, r.loaded = append([]lyrics.Line(nil), lines...), loaded
	}
	return r
}

// Tests replace the network and native save dialog; file writes remain real.
var downloadLyricsOf = sourceLyrics
var chooseLyricPath = mygo.Dialog.Save
var chooseLyricFolder = mygo.Dialog.Open

// askOverwrite asks before files in folder are written over.
func (a *app) askOverwrite(folder string, names []string) bool {
	return a.confirm(overwriteQuestion(folder, names), nil)
}

func overwriteQuestion(folder string, names []string) question {
	return question{title: "覆盖已有的歌词？", detail: "“" + shortPath(folder) + "”里已经有同名的文件，覆盖后原来的内容找不回来。",
		files: names, action: "覆盖", danger: true}
}

// load is the lyrics the song plays with, whether it plays now or not.
func (r lyricDownloadRequest) load() ([]lyrics.Line, error) {
	if r.loaded {
		return r.lines, nil
	}
	return player.FetchLyrics(r.song, downloadLyricsOf)
}

func (r lyricDownloadRequest) save() (string, error) {
	lines, err := r.load()
	if err != nil {
		return "", err
	}
	if r.translations && r.separate {
		return r.saveSeparate(lines)
	}
	text, err := lyricsFileText(lines, r.format, r.translations, time.Duration(r.song.Duration)*time.Millisecond)
	if err != nil {
		return "", err
	}
	path, err := chooseLyricPath(mygo.SaveDialogOptions{
		Parent: r.parent, Title: "下载歌词", ButtonLabel: "保存",
		DefaultPath:       filepath.Join(r.folder, download.FileName(r.song, r.format)),
		Filters:           []mygo.FileFilter{{Name: strings.ToUpper(r.format) + " 文件", Extensions: []string{r.format}}},
		CreateDirectories: true,
	})
	if err != nil || path == "" {
		return "", err
	}
	ext := "." + r.format
	if filepath.Ext(path) == "" {
		path += ext
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return "", fmt.Errorf("请在保存窗口中选择 %s 以确认覆盖", filepath.Base(path))
		}
	} else if !strings.EqualFold(filepath.Ext(path), ext) {
		return "", fmt.Errorf("文件扩展名应为 %s", ext)
	}
	if err := writeFileAtomic(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func (r lyricDownloadRequest) saveSeparate(lines []lyrics.Line) (string, error) {
	duration := time.Duration(r.song.Duration) * time.Millisecond
	original, err := lyricsFileText(lines, r.format, false, duration)
	if err != nil {
		return "", err
	}
	translated := make([]lyrics.Line, len(lines))
	for i, line := range lines {
		// Retain even untranslated lines' boundaries so SRT cues end at the
		// same time in both files, rather than lingering across a missing line.
		translated[i] = lyrics.Line{At: line.At, End: line.End, Text: line.Translation}
	}
	translation, err := lyricsFileText(translated, r.format, false, duration)
	if err != nil {
		return "", errors.New("这首歌暂无翻译，请关闭分离翻译或包含翻译后重试")
	}
	folders, err := chooseLyricFolder(mygo.OpenDialogOptions{
		Parent: r.parent, Title: "选择歌词保存文件夹", ButtonLabel: "保存到此文件夹",
		DefaultPath: r.folder, Directory: true, CreateDirectories: true,
	})
	if err != nil || len(folders) == 0 {
		return "", err
	}
	names := []string{download.LyricFileName(r.song, "原词", r.format), download.LyricFileName(r.song, "翻译", r.format)}
	paths := []string{filepath.Join(folders[0], names[0]), filepath.Join(folders[0], names[1])}
	var existing []string
	for i, path := range paths {
		info, err := os.Lstat(path)
		if err == nil {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("无法覆盖 %s：目标不是普通文件", names[i])
			}
			existing = append(existing, names[i])
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	if len(existing) > 0 && !r.overwrite(folders[0], existing) {
		return "", nil
	}
	if err := writeFileAtomic(paths[0], []byte(original), 0o644); err != nil {
		return "", err
	}
	if err := writeFileAtomic(paths[1], []byte(translation), 0o644); err != nil {
		return "", fmt.Errorf("原词已保存至 %s，翻译保存失败：%w", paths[0], err)
	}
	return strings.Join(paths, "；"), nil
}

func lyricsFileText(lines []lyrics.Line, format string, translations bool, duration time.Duration) (string, error) {
	if format != "txt" && format != "lrc" && format != "srt" {
		return "", errors.New("不支持的歌词格式")
	}
	if format != "txt" && lyrics.IsPlain(lines) {
		return "", errors.New("这首歌没有时间轴，请关闭时间戳后保存为 TXT")
	}
	var out strings.Builder
	cue := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		text := strings.TrimSpace(line.Text)
		if text == "" && format != "srt" {
			continue
		}
		trans := ""
		if translations {
			trans = strings.TrimSpace(line.Translation)
		}
		switch format {
		case "txt":
			out.WriteString(text + "\r\n")
			if trans != "" {
				out.WriteString(trans + "\r\n")
			}
		case "lrc":
			ms := max(0, line.At.Milliseconds())
			stamp := fmt.Sprintf("[%02d:%02d.%03d]", ms/60000, ms/1000%60, ms%1000)
			out.WriteString(stamp + text + "\r\n")
			if trans != "" {
				out.WriteString(stamp + trans + "\r\n")
			}
		case "srt":
			start, end := max(0, line.At), line.End
			if trans != "" {
				if text != "" {
					text += "\r\n"
				}
				text += trans
			}
			// Lines sharing a timestamp form one bilingual or multiline cue.
			for i+1 < len(lines) && lines[i+1].At == line.At {
				i++
				other := lines[i]
				for j, extra := range []string{other.Text, other.Translation} {
					if j == 1 && !translations {
						continue
					}
					if extra = strings.TrimSpace(extra); extra != "" {
						if text != "" {
							text += "\r\n"
						}
						text += extra
					}
				}
				end = max(end, other.End)
			}
			if text == "" {
				continue
			}
			if end <= start {
				end = start + 5*time.Second
			}
			if i+1 < len(lines) && lines[i+1].At > start {
				end = min(end, lines[i+1].At)
			}
			if duration > start {
				end = min(end, duration)
			}
			if end.Milliseconds() <= start.Milliseconds() {
				end = start + time.Millisecond
			}
			cue++
			fmt.Fprintf(&out, "%d\r\n%s --> %s\r\n%s\r\n\r\n", cue, subtitleTime(start), subtitleTime(end), text)
		}
	}
	if out.Len() == 0 {
		return "", errors.New("这首歌暂无歌词")
	}
	return out.String(), nil
}

func subtitleTime(at time.Duration) string {
	ms := at.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}
