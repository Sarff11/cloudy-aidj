package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// downloadConfirm is the dialog a batch's 下载 opens (#86), and an album's: how many of the
// chosen songs are on the disk already and how many are not, and the ones
// that will be queued, those already downloaded left out.
type downloadConfirm struct {
	open bool
	// album is the name of the album it downloads, "" for a batch.
	album string
	// fresh is what 下载 queues: the chosen songs not downloaded, not
	// waiting in the queue and allowed to download.
	fresh []music.Track
	// chosen counts the songs chosen; have those downloaded; pending those
	// in the queue already; locked those NetEase lets no one download.
	chosen, have, pending, locked int
}

// confirmBatchDownload sorts the chosen songs and asks before queueing the
// ones not downloaded. The choice stays until the listener confirms, so a
// cancel leaves the batch as it was.
func (a *app) confirmBatchDownload(chosen []music.Track) {
	a.confirmDownload(chosen, "")
}

// confirmDownload asks before queueing chosen, the songs of a batch, or
// those of album.
func (a *app) confirmDownload(chosen []music.Track, album string) {
	if len(chosen) == 0 {
		return
	}
	a.loadDownloads(false)
	d := downloadConfirm{open: true, chosen: len(chosen), album: album}
	for _, tr := range chosen {
		switch {
		case tr.LocalPath != "" || a.downloaded(tr.Ref()):
			d.have++
		case a.downloadPending(tr.Ref()):
			d.pending++
		case tr.IsEpisode() || tr.Unavailable:
			d.locked++
		default:
			d.fresh = append(d.fresh, tr)
		}
	}
	a.dl.confirm = d
	a.redraw()
}

// downloadConfirmed queues the songs the dialog named and ends the batch.
func (a *app) downloadConfirmed() {
	d := &a.dl.confirm
	// What it says stays as it fades out: the next open sorts anew.
	d.open = false
	if d.album == "" {
		a.batch = batchSelection{}
	}
	a.downloadAll(d.fresh)
}

// downloadConfirmNote says what of the songs not downloaded is skipped
// all the same: those queued already, and those without the right.
func downloadConfirmNote(d *downloadConfirm) string {
	switch {
	case d.pending > 0 && d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，%d 首暂时没有下载权限，也会跳过。", d.pending, d.locked)
	case d.pending > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，不会重复加入。", d.pending)
	case d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首暂时没有下载权限，会跳过。", d.locked)
	}
	return ""
}

func (a *app) downloadConfirmDialog() {
	d := &a.dl.confirm
	a.dialog("download-confirm", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(420), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			n := len(d.fresh)
			title, sub := "下载选中的歌曲", fmt.Sprintf("选中了 %d 首歌", d.chosen)
			if d.album != "" {
				title, sub = "下载整张专辑", fmt.Sprintf("《%s》共 %d 首歌", d.album, d.chosen)
			}
			switch {
			case n == 0 && d.have == d.chosen:
				sub += "，都已经下载过了。"
			case n == 0:
				sub += "，没有需要下载的歌曲。"
			case d.have > 0:
				sub += "，已下载的会自动剔除，只下载未下载的。"
			default:
				sub += "，都还没有下载。"
			}
			close := func() { d.open = false }
			dialogHeader(ink, title, sub, close)
			ui.Row().Style(s.Gap(10), s.Padding(0, 28, 0, 28)).Children(func() {
				downloadConfirmStat(ink, "已下载", d.have, ink.muted)
				downloadConfirmStat(ink, "未下载", d.chosen-d.have, pal.accent)
			})
			if note := downloadConfirmNote(d); note != "" {
				ui.Text(note).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4), s.Padding(12, 28, 0, 28))
			}
			dialogFooter(func() {
				if n == 0 {
					primaryButton("知道了", nil).OnClick(close)
					return
				}
				settingButton(ink, "取消", nil, false, false).OnClick(close)
				primaryButton(fmt.Sprintf("下载 %d 首", n), iconDownload).OnClick(a.downloadConfirmed)
			})
		})
	})
}

// downloadConfirmStat is one count of the dialog: the number large, what
// it counts under it.
func downloadConfirmStat(ink paneInk, label string, n int, tone s.Color) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2), s.Padding(12, 16, 12, 16), s.Radius(14), s.Background(ink.hover)).Children(func() {
		ui.Textf("%d", n).Style(s.FontSize(24), s.FontWeight(700), s.TextColor(tone))
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(ink.muted))
	})
}
