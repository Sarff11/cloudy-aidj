package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const cloudMatchLimit = 20

// cloudMatchState holds the cloud song-match dialog state on the main thread.
// It contains no mutexes so struct app remains copyable.
type cloudMatchState struct {
	open       bool
	track      music.Track
	fileID     string
	query      string
	searching  bool
	searched   bool
	searchErr  string
	candidates []music.Track
	searchGen  int
	busy       bool
	busyID     string
	gen        int
}

// Replaceable hooks for tests.
var (
	searchCloudMatchCandidates = func(source, query string, limit int) ([]music.Track, error) {
		res, err := sourceSearch(route{ref: music.Ref{Source: source}, query: query, kind: music.SearchTracks}, limit, 0)
		if err != nil {
			return nil, err
		}
		return res.Tracks, nil
	}
	applyCloudMatch = func(source, fileID, targetID string) error {
		ex := sourceExtensions(music.Ref{Source: source}).Extras
		if ex == nil {
			return music.ErrUnsupported
		}
		ctx, cancel := sourceContext()
		defer cancel()
		return ex.CloudMatch(ctx, fileID, targetID)
	}
)

// cloudFileID resolves tr's cloud drive file ID from the loaded drive, or
// falls back to tr.ID when the track carries BadgeCloud.
func (a *app) cloudFileID(tr *music.Track) (string, bool) {
	if tr == nil || tr.ID == "" || tr.IsEpisode() || tr.Source == music.Local {
		return "", false
	}
	if tr.Source == accountSource() {
		if f, ok := a.cloud.drive.File(*tr); ok && f.ID != "" {
			return f.ID, true
		}
	}
	if tr.HasBadge(music.BadgeCloud) {
		return tr.ID, true
	}
	return "", false
}

// canCloudMatch reports whether tr is a cloud-drive track whose source exposes Extras.
func (a *app) canCloudMatch(tr *music.Track) bool {
	if tr == nil || tr.ID == "" || tr.IsEpisode() || tr.Source == music.Local {
		return false
	}
	if sourceExtensions(tr.Ref()).Extras == nil {
		return false
	}
	_, ok := a.cloudFileID(tr)
	return ok
}

func defaultCloudMatchQuery(tr music.Track) string {
	name := strings.TrimSpace(tr.Name)
	if name == "" {
		return ""
	}
	if len(tr.Artists) > 0 {
		if ar := strings.TrimSpace(tr.Artists[0].Name); ar != "" {
			return name + " " + ar
		}
	}
	return name
}

// openCloudMatch opens the cloud-match modal for tr and immediately searches
// for official candidate tracks using tr's source.
func (a *app) openCloudMatch(tr music.Track) {
	fileID, ok := a.cloudFileID(&tr)
	if !ok {
		a.say("cloud-match", "这首歌不在音乐云盘中")
		a.redraw()
		return
	}
	if sourceExtensions(tr.Ref()).Extras == nil {
		a.say("cloud-match", "当前音源暂不支持云盘匹配")
		a.redraw()
		return
	}
	a.cloudMatch = cloudMatchState{
		open:   true,
		track:  tr,
		fileID: fileID,
		query:  defaultCloudMatchQuery(tr),
		gen:    a.accountGen,
	}
	if a.cloudMatch.query != "" {
		a.searchCloudMatch()
	}
	a.redraw()
}

// searchCloudMatch queries official tracks matching a.cloudMatch.query from
// the cloud track's source.
func (a *app) searchCloudMatch() {
	m := &a.cloudMatch
	if !m.open || m.busy {
		return
	}
	q := strings.TrimSpace(m.query)
	if q == "" {
		m.searching, m.searched, m.searchErr, m.candidates = false, false, "", nil
		a.redraw()
		return
	}
	m.searching = true
	m.searched = true
	m.searchErr = ""
	m.searchGen++
	gen := m.searchGen
	accountGen := a.accountGen
	source := m.track.Source
	go func() {
		tracks, err := searchCloudMatchCandidates(source, q, cloudMatchLimit)
		a.post(func() {
			if a.accountGen != accountGen || m.searchGen != gen || !m.open {
				return
			}
			m.searching = false
			if err != nil {
				m.searchErr = "搜索候选歌曲失败，请稍后重试"
				m.candidates = nil
				a.redraw()
				return
			}
			m.candidates = tracks
			a.redraw()
		})
	}()
	a.redraw()
}

// submitCloudMatch applies a match (or unmatches when targetID == "0") via
// Extras.CloudMatch and refreshes the cloud drive on success.
func (a *app) submitCloudMatch(targetID, label string) {
	m := &a.cloudMatch
	if !m.open || m.busy || m.fileID == "" {
		return
	}
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return
	}
	m.busy = true
	m.busyID = targetID
	source := m.track.Source
	fileID := m.fileID
	trackName := m.track.Name
	accountGen := a.accountGen
	go func() {
		err := applyCloudMatch(source, fileID, targetID)
		a.post(func() {
			if a.accountGen != accountGen {
				return
			}
			m.busy = false
			m.busyID = ""
			if err != nil {
				msg := "匹配失败，请稍后重试"
				if targetID == "0" {
					msg = "解除匹配失败，请稍后重试"
				}
				if reason := refusal(err); reason != "" {
					msg = reason
				}
				a.toast = msg
				a.redraw()
				return
			}
			m.open = false
			switch {
			case targetID == "0":
				a.say("cloud-match", "已解除云盘匹配："+trackName)
			case label != "":
				a.say("cloud-match", "已匹配为："+label)
			default:
				a.say("cloud-match", "已更新云盘歌曲匹配")
			}
			a.loadCloud(true)
			a.redraw()
		})
	}()
	a.redraw()
}

// cloudMatchDialog renders the modal for matching or unmatching a cloud track.
func (a *app) cloudMatchDialog() {
	m := &a.cloudMatch
	a.dialog("cloud-match", 0.35, &m.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		win := ui.Current().Size()
		panel.Style(
			s.Width(func() float32 { return min(560, win.Get().Width-80) }),
			s.Height(func() float32 { return min(620, win.Get().Height-64) }),
			s.TextColor(ink.text),
		)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			sub := m.track.Name
			if ar := m.track.ArtistNames(); ar != "" {
				if sub != "" {
					sub += " · " + ar
				} else {
					sub = ar
				}
			}
			shut := func() {
				if !m.busy {
					m.open = false
				}
			}
			dialogHeader(ink, "匹配云盘歌曲", sub, shut)

			query := a.typed(func() *string { return &m.query })
			var input *ui.TextInputElement
			ui.Row().Style(s.Margin(0, 28, 12, 28), s.Gap(8), s.Align(s.Center)).Children(func() {
				field := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(34), s.PaddingX(12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.BorderWidth(1))
				field.Children(func() {
					ui.Icon(iconSearch).Style(square(13), s.TextColor(ink.muted))
					input = ui.TextInputBase(query).Placeholder("输入歌名或歌手搜索官方歌曲")
					input.AutoFocus()
					input.OnSubmit(a.searchCloudMatch)
					input.Label("输入歌名或歌手搜索官方歌曲").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
					when(func() bool { return m.query != "" }, func() {
						iconButton(iconX, 11, ink.muted, "清除搜索").Style(square(20)).OnClick(func() { m.query = "" })
					})
				})
				field.Style(s.Dynamic(func() s.Attr {
					if input.Focused() {
						return s.Of(s.Background(pal.bg), s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6)))
					}
					return s.Of(s.Background(ink.hover), s.BorderColor(ink.line))
				}))
				by(func() bool { return m.busy || m.searching }, func(disabled bool) {
					settingButton(ink, "搜索", iconSearch, disabled, false).OnClick(a.searchCloudMatch)
				})
			})

			ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Padding(0, 20, 4, 20)).Children(func() {
				when(func() bool { return m.searching && len(m.candidates) == 0 }, func() {
					ui.Text("正在搜索官方歌曲…").Style(s.FontSize(13), s.TextColor(ink.faint), s.Margin(24, 0, 0, 10))
				})
				when(func() bool { return !m.searching && m.searchErr != "" }, func() {
					ui.Text(now(func() string { return m.searchErr })).Style(s.FontSize(13), s.TextColor(dangerColor), s.Margin(24, 0, 0, 10))
				})
				when(func() bool { return !m.searching && m.searchErr == "" && m.searched && len(m.candidates) == 0 }, func() {
					ui.Text("没有找到匹配的歌曲").Style(s.FontSize(13), s.TextColor(ink.faint), s.Margin(24, 0, 0, 10))
				})
				when(func() bool { return !m.searching && !m.searched && len(m.candidates) == 0 }, func() {
					ui.Text("输入关键词搜索需要关联的官方歌曲").Style(s.FontSize(13), s.TextColor(ink.faint), s.Margin(24, 0, 0, 10))
				})
				ui.For(now(func() []music.Track { return m.candidates }), func(tr music.Track) music.TrackKey { return tr.Key() }, func(tr music.Track) {
					id, name := tr.ID, tr.Name
					meta := tr.ArtistNames()
					if tr.Album.Name != "" {
						if meta != "" {
							meta += " · " + tr.Album.Name
						} else {
							meta = tr.Album.Name
						}
					}
					if tr.Duration > 0 {
						if meta != "" {
							meta += " · " + clock(tr.Length())
						} else {
							meta = clock(tr.Length())
						}
					}
					row := ui.ButtonBase().Label("匹配 "+name).FocusRing(false).Style(
						s.Height(56), s.Shrink(0), s.PaddingX(10), s.Gap(10), s.Radius(14),
						s.Align(s.Center), s.Justify(s.Start), s.Hover(s.Background(ink.hover)),
					).Children(func() {
						a.cover(tr.Album.ImageURL, 80, 38, 8).Style(s.NoShrink(true))
						ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
							if meta != "" {
								ui.Text(meta).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
							}
						})
						ui.Text(func() string {
							if m.busy && m.busyID == id {
								return "正在匹配…"
							}
							return "匹配"
						}).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(pal.accent), s.Shrink(0), s.PaddingX(6))
					})
					row.OnClick(func() {
						if !m.busy {
							a.submitCloudMatch(id, name)
						}
					})
				})
			})

			dialogFooter(func() {
				by(func() bool { return m.busy }, func(busy bool) {
					unmatch := "解除匹配"
					if busy && m.busyID == "0" {
						unmatch = "正在解除…"
					}
					settingButton(ink, unmatch, nil, busy, true).OnClick(func() {
						a.submitCloudMatch("0", "")
					})
					ui.Spacer()
					settingButton(ink, "取消", nil, busy, false).OnClick(shut)
					primaryButton("搜索", iconSearch).Disabled(busy || m.searching).OnClick(a.searchCloudMatch)
				})
			})
		})
	})
}
