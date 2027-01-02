package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/speech"
)

// captionsPane shows the episode playing's captions as lyrics show, in
// Now Playing: written down on the device as it plays. Without the model,
// it offers to download it.
func (a *app) captionsPane(v *npView) {
	tr := v.tr()
	pl := a.pl
	cs := &a.captions
	// Until the player says the episode changed, what the app has is the
	// last one's: none of it shows.
	written := func() []lyrics.Line {
		if cs.program == tr.EpisodeRef() {
			return cs.lines
		}
		return nil
	}
	type at struct {
		ready, on, some, mine, failed, done bool
	}
	by(func() at {
		return at{ready: a.modelReady(), on: a.settings.Captions, some: len(written()) > 0, mine: cs.program == tr.EpisodeRef(),
			failed: cs.failed == cs.program, done: a.captionsWritten()}
	}, func(k at) {
		switch {
		case !k.ready:
			a.modelCard()
		case !k.on:
			a.captionsNote("字幕已关闭", "开启字幕", func() {
				a.settings.Captions = true
				a.settings.save()
				a.syncCaptions()
			})
		case k.some:
			a.timedLines(timedLines{
				lines: written,
				pos:   pl.Position,
				cur: func(lines []lyrics.Line, pos time.Duration) int {
					cur := lyrics.Index(lines, pos)
					// A line stays lit through a pause, but not where nothing is written
					// down yet: after a seek ahead, until the words there are.
					if cur >= 0 && pos >= lines[cur].End && a.captionsWriting(pos) {
						return -1
					}
					return cur
				},
				seek: func(to time.Duration) { pl.Seek(to) },
				style: func(ui.Rect) linesStyle {
					return linesStyle{size: 24, weight: 700, lineHeight: 1.4, right: barLane, foot: v.h() * 0.5}
				},
				foot: func() {
					when(func() bool { return cs.work != nil }, func() {
						ui.Text("正在识别…").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.35)), s.Padding(16, 12))
					})
				},
				calm: v.calm,
			})
		case !k.mine:
			a.captionsNote("正在识别…", "", nil)
		case k.failed:
			a.captionsNote("字幕生成失败", "", nil)
		case k.done:
			a.captionsNote("这期节目没有识别到语音", "", nil)
		default:
			a.captionsNote("正在识别…", "", nil)
		}
	})
}

// captionsNote says how the captions are, in the middle of the pane, with
// a button if there is something to do.
func (a *app) captionsNote(text, button string, act func()) {
	ui.Column().Style(s.Grow(1), centered, s.Gap(18)).Children(func() {
		ui.Text(text).Style(s.FontSize(22), s.FontWeight(700), s.TextColor(white.Alpha(0.4)))
		if button != "" {
			pillButton(nil, button, white.Alpha(0.14), white).OnClick(act)
		}
	})
}

// modelCard offers to download the model that writes captions, and shows
// how far its download is.
func (a *app) modelCard() {
	m := &a.captions.model
	ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Gap(14), s.Padding(0, 12, 48, 12), s.MaxWidth(440)).Children(func() {
		ui.Text("为播客生成字幕").Style(s.FontSize(24), s.FontWeight(800), s.LetterSpacing(-0.3))
		ui.Textf("下载语音识别模型（约 %s）后，节目会在本机边播边转写成字幕，像歌词一样随播放滚动，点一句即可跳到那里。音频不会上传。", megabytes(speech.ModelSize())).
			Style(s.FontSize(14), s.LineHeight(1.6), s.TextColor(white.Alpha(0.6)))
		type at struct {
			downloading bool
			err         string
		}
		by(func() at { return at{m.downloading, m.err} }, func(k at) {
			if k.downloading {
				share := now(func() float32 {
					if m.total <= 0 {
						return 0
					}
					return float32(m.done) / float32(m.total)
				})
				ui.Box().Style(s.Height(6), s.Radius(3), s.Background(white.Alpha(0.14)), s.Margin(6, 0, 0, 0)).Children(func() {
					ui.Box().Style(s.Height(6), s.Radius(3), s.Width(func() s.Length { return s.Percent(share() * 100) }), s.Background(white.Alpha(0.85)))
				})
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text(now(func() string { return fmt.Sprintf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total)) })).
						Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
					ui.Spacer()
					pillButton(nil, "取消", white.Alpha(0.14), white).OnClick(a.cancelModelDownload)
				})
				return
			}
			label := "下载模型"
			if k.err != "" {
				ui.Text(k.err).Style(s.FontSize(13), s.TextColor(s.Hex("#ff8a80")))
				label = "重试"
			}
			ui.Row().Style(s.Margin(6, 0, 0, 0)).Children(func() {
				pillButton(nil, label, white, s.Hex("#141416")).OnClick(a.startModelDownload)
			})
		})
	})
}

// megabytes says n bytes in megabytes, or gigabytes once there are many.
func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// captionSettings are the settings' rows for captions.
func (a *app) captionSettings(k *settingsKit) {
	row := k.row
	m := &a.captions.model
	s := &a.settings
	row("播客字幕", "播放节目时在本机转写语音，生成可滚动的字幕；转写时会多用一些电量", func() {
		k.toggle("captions", "播客字幕", &s.Captions, !a.modelReady(), a.syncCaptions)
	})
	var desc string
	switch {
	case m.downloading:
		desc = fmt.Sprintf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total))
	case a.modelReady():
		desc = "已下载，占用 " + megabytes(speech.ModelSize())
	default:
		desc = "未下载，约 " + megabytes(speech.ModelSize())
	}
	// What the model is and where its download stands: the row's value.
	k.rowOf(settingRow{label: "语音识别模型", desc: desc, keep: true, tip: "Qwen3-ASR，下载后才能生成字幕"}, func() {
		switch {
		case m.downloading:
			k.button("model", "取消", nil, false, false).OnClick(func() {
				a.cancelModelDownload()
			})
		case a.modelReady():
			k.confirm("model", "删除", false, a.deleteModel)
		default:
			k.button("model", "下载", nil, false, false).OnClick(func() {
				a.startModelDownload()
			})
		}
	})
}
