package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type privateFailureVisual struct {
	icon, text, scale, rise, textRise, space float32
}

func privateFailureEntering(elapsed time.Duration, mode int) privateFailureVisual {
	icon := privateRowProgress(elapsed, 200*time.Millisecond)
	text := privateRowProgress(elapsed-40*time.Millisecond, 180*time.Millisecond)
	v := privateFailureVisual{icon: icon, text: text, scale: 1, space: max(icon, text)}
	if mode == motionFull {
		v.rise, v.textRise = 4*(1-icon), 3*(1-text)
		if elapsed < 140*time.Millisecond {
			v.scale = 0.75 + 0.33*privateRowProgress(elapsed, 140*time.Millisecond)
		} else {
			v.scale = 1.08 - 0.08*privateRowProgress(elapsed-140*time.Millisecond, 60*time.Millisecond)
		}
	}
	return v
}

func (out *privateOutgoing) failureVisual(mode int) privateFailureVisual {
	c := ui.Current()
	if out.failedAt.IsZero() {
		if !out.failed {
			return privateFailureVisual{scale: 1}
		}
		out.failedAt = c.Now() // once per failure transition, never per reconstruction
	}
	elapsed := c.Now().Sub(out.failedAt)
	if mode == motionOff {
		if out.failed {
			return privateFailureVisual{icon: 1, text: 1, scale: 1, space: 1}
		}
		out.clearedAt, out.clearIcon, out.clearText = c.Now(), 0, 0
		return privateFailureVisual{scale: 1}
	}
	if out.failed {

		return privateFailureEntering(elapsed, mode)
	}
	if out.clearedAt.IsZero() {
		out.clearedAt = c.Now()
		v := privateFailureEntering(elapsed, mode)
		out.clearIcon, out.clearText = v.icon, v.text
	}
	elapsed = c.Now().Sub(out.clearedAt)

	fade := 1 - privateRowProgress(elapsed, 140*time.Millisecond)
	return privateFailureVisual{icon: out.clearIcon * fade, text: out.clearText * fade, scale: 1, space: max(out.clearIcon, out.clearText) * fade}
}

func (a *app) privateOutgoingRow(out *privateOutgoing, history *privateHistoryList) {
	row := ui.Row().Key("local-outgoing").Style(s.Align(s.Start))
	if out.entrance.done {
		a.privateEntranceStyle(row, a.dm.messagesIn.progress(privateMessageIdentity{local: out.key}, a.motion), 8)
	} else {
		a.privateBubbleMotion(row, &out.entrance, history)
	}
	v := ui.NewSignal(privateFailureVisual{scale: 1})
	var loop *ui.FrameLoop
	follow(func() bool { return out.failed }, func(failed, _ bool) {
		if loop != nil {
			loop.Stop()
		}
		v.Set(out.failureVisual(a.motion))
		if a.motion == motionOff || out.failedAt.IsZero() {
			return
		}
		until := out.failedAt.Add(220 * time.Millisecond)
		if !failed {
			until = out.clearedAt.Add(140 * time.Millisecond)
		}
		if ui.Current().Now().Before(until) {
			loop = ui.OnFrame(func(f ui.Frame) bool { v.Set(out.failureVisual(a.motion)); return f.Now.Before(until) })
		}
	})
	ui.OnCleanup(func() {
		if loop != nil {
			loop.Stop()
		}
	})
	has := func() bool { return v.Get().space > 0 }
	space := func() float32 { return 28 * v.Get().space }
	row.Children(func() {
		ui.Box().Style(s.Grow(1))
		ui.Column().Key("outgoing-bubble").Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(448), s.Align(s.End)).Children(func() {
			ui.Row().Style(s.MinWidth(0), s.Align(s.Center)).Children(func() {
				a.privateMessageBubble(out.message, true)
				ui.Show(has, func() {
					ui.Box().Key("failure-gutter").Style(s.Width(space), s.Shrink(0), s.Height(24), s.PaddingLeft(func() float32 { return 6 * v.Get().space })).Children(func() {
						ui.ButtonBase().Key("failure").Style(s.Position(s.Absolute), s.Right(2), s.Top(1), square(22), s.Radius(999), s.BorderWidth(1.5), s.BorderColor(dangerColor), centered, ui.LiveOpacity(func() float32 { return v.Get().icon }), ui.LivePose(func() s.Transform { return s.Transform{Y: v.Get().rise, Scale: v.Get().scale} })).Label("发送失败说明").Tooltip(now(func() string { return out.detail })).OnClick(func() { a.toast = out.detail }).Children(func() { ui.Text("!").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(dangerColor)) })
					})
				})
			})
			ui.Show(has, func() {
				ui.Box().Key("failure-caption").Style(s.Height(func() float32 { return 20 * v.Get().space }), s.PaddingTop(3), s.PaddingRight(space), s.AlignSelf(s.Stretch)).Children(func() {
					ui.Text(now(func() string {
						if out.uncertain {
							return "发送结果待确认"
						}
						return "尚未送达"
					})).Style(s.FontSize(11), s.TextColor(dangerColor), s.TextAlign(s.End), ui.LiveOpacity(func() float32 { return v.Get().text }), s.Y(func() float32 { return v.Get().textRise }))
				})
			})
		})
	})
}
