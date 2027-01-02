package app

import (
	"fmt"
	"maps"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The windows over the download queue and the upload list are one window,
// with each queue's own words: what runs, what waits, what failed, and which
// of those the listener chose.

// queueWindow is the state of one queue's window.
type queueWindow struct {
	open     bool
	selected map[string]bool // by the queue's key
}

// queueEntry is one row of a queue's window.
type queueEntry struct {
	key    string
	title  string
	sub    string // the artist, or what stands for one
	cover  string // the cover's address, none for a note
	active bool
	done   int64
	size   int64
	pos    int    // 1 for the first waiting song
	failed string // why it failed, for a song that did
}

// queueSpec is what tells the two windows apart.
type queueSpec struct {
	id           string // the dialog's key
	title        string // 下载队列, 上传列表
	verb         string // 下载, 上传
	noun         string // 队列, 列表
	icon         *ui.SVG
	cancelChosen string
	preparing    bool // a job that sent nothing yet is shown as being prepared

	add      func()      // the button to queue more, if the window has one
	addable  func() bool // whether it shows now
	retry    func(key string)
	retryAll func()
	remove   func(key string)
	cancel   func() // the chosen ones
	clear    func()
}

func (w *queueWindow) reset() {
	*w = queueWindow{open: true, selected: map[string]bool{}}
}

func (w *queueWindow) chosen(entries []queueEntry) int {
	n := 0
	for _, e := range entries {
		if w.selected[e.key] {
			n++
		}
	}
	return n
}

func (w *queueWindow) all(entries []queueEntry) bool {
	return len(entries) > 0 && w.chosen(entries) == len(entries)
}

func (w *queueWindow) toggle(key string) {
	if w.selected[key] {
		delete(w.selected, key)
	} else {
		w.selected[key] = true
	}
}

func (w *queueWindow) selectAll(entries []queueEntry) {
	all := w.all(entries)
	w.selected = make(map[string]bool, len(entries))
	if !all {
		for _, e := range entries {
			w.selected[e.key] = true
		}
	}
}

// queueEntries lists q as its window shows it: the job running, those
// waiting, then those that failed.
func queueEntries[T any, K jobKey[T]](q *jobQueue[T, K], show func(T) queueEntry) []queueEntry {
	var out []queueEntry
	entry := func(it T) queueEntry {
		e := show(it)
		e.key = q.key(it)
		return e
	}
	if it, ok := q.current(); ok {
		e := entry(it)
		e.active, e.done, e.size = true, q.done, q.size
		out = append(out, e)
	}
	for i, it := range q.waiting {
		e := entry(it)
		e.pos = i + 1
		out = append(out, e)
	}
	for _, f := range q.failed {
		e := entry(f.item)
		e.failed = f.reason
		out = append(out, e)
	}
	return out
}

// dropChosen takes the songs chosen in w out of q, stops the running one if
// it was chosen, and says how many went.
func dropChosen[T any, K jobKey[T]](q *jobQueue[T, K], w *queueWindow, stop func()) int {
	n, running := q.drop(w.selected)
	if running {
		n++
		stop()
	}
	w.selected = map[string]bool{}
	return n
}

// The download queue.

func (a *app) downloadQueueCount() int { return a.dl.queue.count() }

func (a *app) openDownloadQueue() {
	a.dl.view.reset()
	a.redraw()
}

func (a *app) downloadQueueEntries() []queueEntry {
	return queueEntries(&a.dl.queue, func(tr music.Track) queueEntry {
		return queueEntry{title: tr.Name, sub: tr.ArtistNames(), cover: tr.Album.ImageURL}
	})
}

// cancelSelectedDownloads takes the chosen songs out of the queue, cancels
// the one downloading if it was chosen, and forgets the chosen ones that
// failed.
func (a *app) cancelSelectedDownloads() {
	if len(a.dl.view.selected) == 0 {
		return
	}
	if n := dropChosen(&a.dl.queue, &a.dl.view, a.cancelDownload); n > 0 {
		a.toast = fmt.Sprintf("已取消 %d 项下载", n)
	}
	a.saveDownloadQueue()
	a.redraw()
}

func (a *app) clearDownloadQueue() {
	a.dl.view.selected = map[string]bool{}
	if a.dl.queue.clear() {
		a.cancelDownload()
	}
	a.toast = "已清空下载队列"
	a.saveDownloadQueue()
	a.redraw()
}

// removeDownload takes one song, by its songKey, out of the queue,
// cancels it while it is the one downloading, or forgets it once it failed.
func (a *app) removeDownload(key string) {
	delete(a.dl.view.selected, key)
	tr, how := a.dl.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelDownload()
		return
	case wasWaiting:
		a.toast = "已从下载队列移除：" + tr.Name
	}
	a.saveDownloadQueue()
	a.redraw()
}

// downloadQueueDialog is the queue's own window.
func (a *app) downloadQueueDialog() {
	a.queueDialog(&a.dl.view, a.downloadQueueEntries, queueSpec{
		id: "download-queue", title: "下载队列", verb: "下载", noun: "队列",
		icon: iconDownload, cancelChosen: "取消所选下载",
		retry:    func(key string) { a.retryDownloads(key) },
		retryAll: func() { a.retryDownloads() },
		remove:   a.removeDownload,
		cancel:   a.cancelSelectedDownloads,
		clear:    a.clearDownloadQueue,
	})
}

// The upload list.

// uploadQueueCount is the songs going up, waiting, and failed.
func (a *app) uploadQueueCount() int {
	return a.up.queue.count() + len(a.up.queue.failed)
}

func (a *app) openUploadQueue() {
	a.up.view.reset()
	a.redraw()
}

func (a *app) uploadQueueEntries() []queueEntry {
	return queueEntries(&a.up.queue, func(u cloudUpload) queueEntry {
		sub := u.Artist
		if sub == "" {
			sub = sizeText(u.Size)
		}
		return queueEntry{title: u.name(), sub: sub}
	})
}

// cancelSelectedUploads takes the chosen songs out of the queue, cancels the
// one going up if it was chosen, and forgets the chosen ones that failed.
func (a *app) cancelSelectedUploads() {
	if len(a.up.view.selected) == 0 {
		return
	}
	if n := dropChosen(&a.up.queue, &a.up.view, a.cancelUpload); n > 0 {
		a.toast = fmt.Sprintf("已取消 %d 项上传", n)
	}
	a.saveUploadQueue()
	a.redraw()
}

func (a *app) clearUploadQueue() {
	a.up.view.selected = map[string]bool{}
	if a.up.queue.clear() {
		a.cancelUpload()
	}
	a.toast = "已清空上传列表"
	a.saveUploadQueue()
	a.redraw()
}

// removeUpload takes the song of key, its uploadKey, out of the queue,
// cancels it while it goes up, or forgets it once it failed.
func (a *app) removeUpload(key string) {
	delete(a.up.view.selected, key)
	u, how := a.up.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelUpload()
		return
	case wasWaiting:
		a.toast = "已从上传列表移除：" + u.name()
	}
	a.saveUploadQueue()
	a.redraw()
}

// uploadQueueDialog is the upload list's own window.
func (a *app) uploadQueueDialog() {
	a.queueDialog(&a.up.view, a.uploadQueueEntries, queueSpec{
		id: "upload-queue", title: "上传列表", verb: "上传", noun: "列表",
		icon: iconUpload, cancelChosen: "取消所选", preparing: true,
		add:      a.pickUploads,
		addable:  func() bool { return a.profile != nil && accountExtensions().Cloud != nil },
		retry:    func(key string) { a.retryUploads(key) },
		retryAll: func() { a.retryUploads() },
		remove:   a.removeUpload,
		cancel:   a.cancelSelectedUploads,
		clear:    a.clearUploadQueue,
	})
}

// queueDialog is a queue's window.
func (a *app) queueDialog(q *queueWindow, entries func() []queueEntry, spec queueSpec) {
	win := ui.Current().Size()
	a.dialog(spec.id, 0.35, &q.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		items := ui.NewMemoFunc(now(entries), slices.Equal[[]queueEntry])
		byKey := ui.NewMemoFunc(func() map[string]queueEntry {
			m := map[string]queueEntry{}
			for _, e := range items.Get() {
				m[e.key] = e
			}
			return m
		}, maps.Equal[map[string]queueEntry, map[string]queueEntry])
		counts := func() (waiting, failed int) {
			for _, e := range items.Get() {
				if e.pos > 0 {
					waiting++
				}
				if e.failed != "" {
					failed++
				}
			}
			return waiting, failed
		}
		sub := now(func() string {
			list := items.Get()
			if len(list) == 0 {
				return "当前没有" + spec.verb + "任务"
			}
			waiting, failed := counts()
			sub := fmt.Sprintf("等待%s %d 首", spec.verb, waiting)
			if list[0].active {
				sub = fmt.Sprintf("正在%s 1 首 · 等待 %d 首", spec.verb, waiting)
			}
			if failed > 0 {
				sub += fmt.Sprintf(" · 失败 %d 首", failed)
			}
			return sub
		})
		// As tall as what it lists, up to what the window has room for:
		// three songs are not lost in a tall empty pane.
		panel.Style(s.Width(func() float32 { return min(680, win.Get().Width-80) }),
			s.Height(func() float32 {
				tall := min(560, win.Get().Height-80)
				return min(tall, max(300, 170+float32(len(items.Get()))*66))
			}), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)

		// A song taken off the list, or done, leaves where it was, those
		// after it closing up (list_leave.go).
		rows := newLeaving[string](a, 10)
		was := map[string]queueEntry{}
		ui.Watch(func() listID { return sliceID(items.Get()) }, func(_, _ listID) {
			list := items.Peek()
			keys := make([]string, len(list))
			for i, e := range list {
				keys[i] = e.key
			}
			rows.set(keys, true, func(key string) (float32, func()) {
				e, ok := was[key]
				if !ok {
					return 0, nil
				}
				return 62, func() { a.queueRow(q, &spec, just(e)) }
			})
			clear(was)
			for _, e := range list {
				was[e.key] = e
			}
		})

		panel.Children(func() {
			dialogHeader(ink, spec.title, sub, func() { q.open = false })
			fill := now(func() s.Color { fill, _ := a.cardColors(); return fill })
			edge := now(func() s.Color { _, edge := a.cardColors(); return edge })
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Margin(0, 28), s.Radius(20), s.Background(fill),
				s.BorderWidth(0.5), s.BorderColor(edge), s.Overflow(s.Clip)).Children(func() {
				ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
					ui.Column().Style(s.Grow(1), centered, s.Gap(8)).Children(func() {
						ui.Icon(spec.icon).Style(square(26), s.TextColor(ink.faint))
						ui.Text(spec.title+"是空的").Style(s.FontSize(13), s.TextColor(ink.muted))
					})
				}, func() {
					list := ui.List(rows.rows, func(r leaveRow[string]) leaveRow[string] { return r }, func(r leaveRow[string], _ ui.ListRow) {
						if rows.ghost(r) {
							return
						}
						held := byKey.Peek()[r.key]
						a.queueRow(q, &spec, func() queueEntry {
							if e, ok := byKey.Get()[r.key]; ok {
								held = e
							}
							return held
						})
					})
					list.Style(s.Grow(1), s.MinHeight(0), s.Padding(6))
					slimBar(list.Element, 0, 12, 12)
					rows.moving(func(anim ui.Animation) { list.MoveAnimation(anim) })
				})
			})
			dialogFooter(func() {
				chosen := now(func() int { return q.chosen(items.Get()) })
				ui.Text(func() string { return fmt.Sprintf("共 %d 项，已选 %d 项", len(items.Get()), chosen()) }).
					Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1))
				type at struct{ add, failed, all, none, empty bool }
				by(func() at {
					list := items.Get()
					_, failed := counts()
					return at{spec.add != nil && spec.addable(), failed > 0, q.all(list), q.chosen(list) == 0, len(list) == 0}
				}, func(is at) {
					if is.add {
						settingButton(ink, "添加音乐", spec.icon, false, false).OnClick(spec.add)
					}
					if is.failed {
						settingButton(ink, "全部重试", iconReload, false, false).OnClick(spec.retryAll)
					}
					label := "全选"
					if is.all {
						label = "取消全选"
					}
					settingButton(ink, label, nil, is.empty, false).OnClick(func() {
						q.selectAll(items.Get())
						a.redraw()
					})
					settingButton(ink, spec.cancelChosen, nil, is.none, true).OnClick(spec.cancel)
					settingButton(ink, "全部取消", nil, is.empty, true).OnClick(spec.clear)
				})
			})
		})
	})
}

func (a *app) queueRow(q *queueWindow, spec *queueSpec, entry func() queueEntry) {
	ink := a.inkOn(false)
	e, key := entry(), entry().key
	entry = now(entry)
	selected := now(func() bool { return q.selected[key] })
	checked := ui.NewSignal(q.selected[key])
	ui.Watch(selected, func(is, _ bool) { checked.Set(is) })
	ui.Watch(checked.Get, func(is, _ bool) {
		if q.selected[key] != is {
			q.toggle(key)
			a.redraw()
		}
	})
	ui.CheckboxBase(checked).Label(e.title).FocusRing(false).Style(s.Height(62), s.PaddingX(12), s.Gap(12), s.Radius(14), s.Align(s.Center),
		s.Hover(s.Background(pal.hover)), s.When(selected, s.Background(pal.accent.Alpha(0.12)), s.Hover(s.Background(pal.accent.Alpha(0.12)))), turnColors).Children(func() {
		a.batchCheck(selected)
		if e.cover != "" {
			a.coverBox(coverOf{url: just(e.cover), px: just(96)}, 36, 8)
		} else {
			ui.Row().Style(square(36), s.Shrink(0), s.Radius(8), s.Background(pal.press), centered).Children(func() {
				ui.Icon(iconNote).Style(square(16), s.TextColor(ink.faint))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(e.title).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(e.sub).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				ui.Text(func() string {
					e := entry()
					switch {
					case e.failed != "":
						return spec.verb + "失败 · " + e.failed
					case e.active && spec.preparing && e.done == 0:
						return "正在准备…"
					case e.active:
						status := "正在" + spec.verb + " · " + sizeText(e.done)
						if e.size > 0 {
							status += " / " + sizeText(e.size)
						}
						return status
					}
					return fmt.Sprintf("等待中 · 第 %d 位", e.pos)
				}).Style(s.FontSize(10.5), s.TextColor(func() s.Color {
					if entry().failed != "" {
						return pal.accent
					}
					return ink.faint
				}), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.MaxWidth(260))
			})
			ui.Show(func() bool { return entry().active }, func() {
				bar := ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(4), s.Radius(4), s.Background(pal.press)).Draw(func(p *ui.Painter, r ui.Rect) {
					if e := entry(); e.size > 0 && e.done > 0 {
						share := min(float32(e.done)/float32(e.size), 1)
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, a.pal.accent, 4)
					}
				})
				redrawn(bar, func() { entry() })
			})
		})
		ui.Show(func() bool { return entry().failed != "" }, func() {
			iconButton(iconReload, 13, ink.muted, "重新"+spec.verb).OnClick(func() { spec.retry(key) })
		})
		iconButton(iconX, 13, ink.muted, func() string {
			switch e := entry(); {
			case e.active:
				return "取消" + spec.verb
			case e.failed != "":
				return "不再" + spec.verb
			}
			return "移出" + spec.noun
		}).OnClick(func() { spec.remove(key) })
	})
}
