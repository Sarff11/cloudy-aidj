package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// deleteCloud deletes files, by their IDs, from the drive of the account's
// source; tests replace it.
var deleteCloud = func(ids []string) ([]string, error) {
	cloud := accountExtensions().Cloud
	if cloud == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return cloud.Delete(ctx, ids)
}

// cloudDelete is the dialog that asks before songs leave the cloud drive
// for good (#75): from a song's menu on the drive's page, or its batch.
type cloudDelete struct {
	open   bool
	tracks []music.Track
	size   int64 // the bytes of their files
	busy   bool  // the source is deleting them
}

// confirmCloudDelete asks before the files of tracks, those of them in the
// drive, are deleted from it.
func (a *app) confirmCloudDelete(tracks []music.Track) {
	d := cloudDelete{open: true}
	for _, tr := range tracks {
		if f, ok := a.cloud.drive.File(tr); ok {
			d.tracks = append(d.tracks, tr)
			d.size += f.Size
		}
	}
	if len(d.tracks) == 0 {
		a.toast = "选中的歌曲不在音乐云盘里"
		a.redraw()
		return
	}
	a.cloud.deletion = d
	a.redraw()
}

// cloudDeleteConfirmed deletes the songs the dialog names. The dialog
// stays, its button busy, until NetEase answers.
func (a *app) cloudDeleteConfirmed() {
	d := &a.cloud.deletion
	if d.busy || len(d.tracks) == 0 {
		return
	}
	drive := a.cloud.drive
	ids := make([]string, 0, len(d.tracks))
	for _, tr := range d.tracks {
		if f, ok := drive.File(tr); ok {
			ids = append(ids, f.ID)
		}
	}
	d.busy = true
	gen := a.accountGen
	go func() {
		done, err := deleteCloud(ids)
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			d.busy = false
			if err != nil {
				a.toast = "删除失败，请稍后再试"
				a.redraw()
				return
			}
			d.open = false
			if a.cloud.drive == drive {
				drive.Remove(done)
			}
			a.batch = batchSelection{}
			switch n := len(done); {
			case n == 0:
				a.toast = "云盘没有删除这些歌曲，请稍后再试"
			case n < len(ids):
				a.toast = fmt.Sprintf("已从云盘删除 %d 首，%d 首未删除", n, len(ids)-n)
			default:
				a.toast = fmt.Sprintf("已从云盘删除 %d 首", n)
			}
			// What the drive holds now, its space too, as NetEase counts it.
			a.loadCloud(true)
			a.redraw()
		})
	}()
	a.redraw()
}

func (a *app) cloudDeleteDialog() {
	d := &a.cloud.deletion
	a.dialog("cloud-delete", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(420), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			body := fmt.Sprintf("确定从音乐云盘删除选中的 %d 首吗？", len(d.tracks))
			if len(d.tracks) == 1 {
				body = fmt.Sprintf("确定从音乐云盘删除“%s”吗？", d.tracks[0].Name)
			}
			body += "云盘里的文件会被永久删除，无法恢复"
			if d.size > 0 {
				body += "，共 " + cloudBytes(d.size)
			}
			body += "。"
			shut := func() {
				if !d.busy {
					d.open = false
				}
			}
			dialogHeader(ink, "从云盘删除", body, shut)
			dialogFooter(func() {
				by(func() bool { return d.busy }, func(busy bool) {
					settingButton(ink, "取消", nil, busy, false).OnClick(shut)
					label := "删除"
					if busy {
						label = "正在删除…"
					}
					dangerButton(label, iconTrash).Disabled(busy).OnClick(a.cloudDeleteConfirmed)
				})
			})
		})
	})
}

// cloudBytes says a size as the drive's usage does.
func cloudBytes(n int64) string {
	if n < 1<<30 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}
