package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// settings is where the app is made to fit the person using it: the look,
// the voice, and the record.

func (a *App) settingsPage(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.settingsScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(660).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "设置", design.SizeTitle, 700, tk.Text)
				text(c, "只放真正会影响学习体验的选项。", design.SizeCallout, 400, tk.Muted)
			})

			a.setAppearance(c, tk)
			a.setVoice(c, tk)
			a.setStudy(c, tk)
			a.setData(c, tk)
		})
	})
}

// group is one titled panel of settings.
func group(c *ui.Context, tk design.Palette, title string, body func()) {
	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)
	box.Children(func() {
		text(c, title, design.SizeCaption, 600, tk.Muted)
		body()
	})
}

// setAppearance chooses between the system's look and a fixed one.
func (a *App) setAppearance(c *ui.Context, tk design.Palette) {
	group(c, tk, "外观", func() {
		idx := 0
		switch a.appearance {
		case "light":
			idx = 1
		case "dark":
			idx = 2
		}
		before := idx
		ui.Segmented(c, &idx, "跟随系统", "浅色", "深色").Width(300)
		if idx != before {
			switch idx {
			case 0:
				a.appearance = "system"
			case 1:
				a.appearance = "light"
			case 2:
				a.appearance = "dark"
			}
			a.Prog.Settings.Appearance = a.appearance
			a.save()
		}
		text(c, "深色用的是纯黑，不是深灰；浅色用的是浅灰纸面，不是纯白。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// setVoice picks the system voice and how fast it reads. It is the one
// setting that changes how the language sounds rather than how the app
// looks, so it gets a line to try before committing.
func (a *App) setVoice(c *ui.Context, tk design.Palette) {
	group(c, tk, "语音", func() {
		labels := make([]string, 0, len(a.Voices)+1)
		labels = append(labels, "系统默认")
		index := map[string]string{}
		for _, v := range a.Voices {
			labels = append(labels, v.Label())
			index[v.Label()] = v.ID
		}

		current := "系统默认"
		for _, v := range a.Voices {
			if v.ID == a.Prog.Settings.Voice {
				current = v.Label()
			}
		}
		chosen := current
		if len(a.Voices) > 0 {
			ui.Select(c, &chosen, labels).Width(320)
			if chosen != current {
				id := index[chosen]
				a.Prog.Settings.Voice = id
				a.Voice.SetVoice(id)
				a.save()
				a.Voice.Say("Hello. This is how I sound.")
			}
		} else {
			text(c, "这台机器还没有可用的语音。", design.SizeCallout, 400, tk.Faint)
		}

		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			text(c, "语速", design.SizeCallout, 400, tk.Muted).Width(40)
			rate := float64(a.Prog.Settings.Rate)
			ui.Slider(c, &rate, 90, 240).Grow(1)
			if int(rate) != a.Prog.Settings.Rate {
				a.Prog.Settings.Rate = int(rate)
				a.Voice.SetRate(int(rate))
				a.save()
			}
			text(c, itoa(int(rate)), design.SizeCaption, 500, tk.Faint).Width(34)
		})

		ui.Row(c).Gap(10).Children(func() {
			if _, ok := quiet(c, tk, "试听"); ok {
				a.Voice.Say("Hello, how are you? I am learning English.")
			}
			// The slow sample asks the speaker for a slower pace for this
			// one sentence only: the rate is read when the voice starts,
			// so putting it back at once leaves the sample slow and the
			// lesson as it was.
			if _, ok := quiet(c, tk, "慢速示范"); ok {
				a.Voice.SetRate(max(90, a.Prog.Settings.Rate-55))
				a.Voice.Say("Water. I drink water every morning.")
				a.Voice.SetRate(a.Prog.Settings.Rate)
			}
		})
	})
}

// setStudy holds the behaviour switches.
func (a *App) setStudy(c *ui.Context, tk design.Palette) {
	group(c, tk, "学习", func() {
		on := a.Prog.Settings.SpeakOnOpen
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				text(c, "自动朗读", design.SizeBody, 500, tk.Text)
				text(c, "新词出现时自动读一遍；听音题总会读。", design.SizeCaption, 400, tk.Faint)
			})
			ui.Switch(c, &on)
		})
		if on != a.Prog.Settings.SpeakOnOpen {
			a.Prog.Settings.SpeakOnOpen = on
			a.save()
		}
	})
}

// setData shows where the record lives and offers to throw it away, behind
// a second press, because that is the one thing here that cannot be undone.
func (a *App) setData(c *ui.Context, tk design.Palette) {
	group(c, tk, "数据", func() {
		ui.Column(c).Gap(2).Children(func() {
			text(c, "学习记录", design.SizeBody, 500, tk.Text)
			text(c, a.SavePath, design.SizeMicro, 400, tk.Faint)
		})
		ui.Row(c).Gap(10).Children(func() {
			if !a.confirmReset || time.Since(a.confirmAt) > 6*time.Second {
				a.confirmReset = false
				if _, ok := quiet(c, tk, "重置学习记录"); ok {
					a.confirmReset = true
					a.confirmAt = time.Now()
				}
				return
			}
			danger := ui.ButtonBase(c).Height(52).PaddingX(24).Radius(16).
				Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			danger.Border(1, tk.Error).Background(tk.ErrorTint)
			pressPose(danger)
			danger.Children(func() { text(c, "确认清空全部记录", design.SizeCallout, 600, tk.Error) })
			if danger.Clicked() {
				a.Prog = domain.NewProgress(time.Now())
				a.confirmReset = false
				a.save()
				a.noteNow("记录已清空")
			}
			if _, ok := quiet(c, tk, "取消"); ok {
				a.confirmReset = false
			}
		})
		if a.note != "" && time.Since(a.noteAt) < 3*time.Second {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(13).TextColor(tk.Success)
				text(c, a.note, design.SizeCaption, 400, tk.Success)
			})
		}
	})
}
