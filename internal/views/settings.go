package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/sfx"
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
			a.setAccent(c, tk)
			a.setVoice(c, tk)
			a.setStudy(c, tk)
			a.setBook(c, tk)
			a.setData(c, tk)
			a.setAbout(c, tk)
		})
	})
	a.releasesPanel(c, tk)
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
		if chosen, picked := choiceRow(c, tk, "appearance",
			[]string{"跟随系统", "浅色", "深色"}, idx); picked {
			switch chosen {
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

// setAccent chooses the colour the primary controls take. The fixed six come
// first; the palette opens under them for a colour that is not among them.
func (a *App) setAccent(c *ui.Context, tk design.Palette) {
	group(c, tk, "主题强调色", func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(9).Children(func() {
			for _, acc := range design.Accents {
				a.accentDot(c, tk, acc.Key, acc.Name)
			}
			if _, clicked := tagButton(c, tk, "accentmore", "调色板", nil); clicked {
				a.accentMore = !a.accentMore
			}
		})
		if a.accentMore {
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, hex := range design.PaletteChoices {
					a.accentDot(c, tk, hex, hex)
				}
			})
		}
		text(c, "强调色用在主按钮、进度条和头像上；对错与阶段颜色不跟着变。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// accentDot is one swatch. It carries the colour itself, a ring when chosen,
// and a label a reader can find it by.
func (a *App) accentDot(c *ui.Context, tk design.Palette, key, name string) {
	col, ok := design.AccentColor(tk.Dark, key)
	if !ok {
		col = tk.Text
	}
	selected := a.Prog.Settings.Accent == key
	b := ui.ButtonBase(c).Key("accent"+key).Size(30, 30).Radius(15).Center().
		Cursor(ui.CursorPointer)
	b.Label(name)
	b.Background(col)
	if selected {
		b.Border(2, tk.Text)
	} else {
		b.Border(1, tk.Border)
	}
	smallTip(c, tk, b, name)
	pressPose(b)
	if b.Clicked() && !selected {
		a.Prog.Settings.Accent = key
		a.save()
	}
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
		a.switchRow(c, tk, &on, "自动朗读",
			"新词出现时自动读一遍；听音题总会读。")
		if on != a.Prog.Settings.SpeakOnOpen {
			a.Prog.Settings.SpeakOnOpen = on
			a.save()
		}

		ui.Box(c).FillWidth().Height(1).Background(tk.Border)

		hover := a.Prog.Settings.SpeakOnHover()
		a.switchRow(c, tk, &hover, "悬停朗读",
			"把鼠标停在一个词上，查词小窗出现时读一遍。")
		if hover != a.Prog.Settings.SpeakOnHover() {
			a.Prog.Settings.HoverSpeak = &hover
			a.save()
		}

		// A hairline rather than more space: two switches with a line
		// between them read as two settings, where two switches next to
		// each other read as one setting with a long caption.
		ui.Box(c).FillWidth().Height(1).Background(tk.Border)

		// A book of three thousand words has a thousand the learner
		// already knows. Walking those costs evenings and teaches
		// nothing, so the path can step over them — but only when the
		// learner says so, because a lesson that skips words can also
		// skip the one word they were unsure of.
		skip := a.Prog.Settings.SkipKnown
		a.switchRow(c, tk, &skip, "跳过已会的词",
			"一条课时里全都会了就直接跳过，不占今天的时间。")
		if skip != a.Prog.Settings.SkipKnown {
			a.Prog.Settings.SkipKnown = skip
			a.save()
		}
		text(c, "认识的标准是这个词已经连着答对三次以上。", design.SizeMicro, 400, tk.Faint)

		ui.Box(c).FillWidth().Height(1).Background(tk.Border)

		sound := a.Prog.Settings.Sound
		a.switchRow(c, tk, &sound, "音效",
			"只在答对、答错和完成课时发声，平时操作保持安静。")
		if sound != a.Prog.Settings.Sound {
			a.Prog.Settings.Sound = sound
			sfx.SetEnabled(sound)
			a.save()
		}

		ui.Box(c).FillWidth().Height(1).Background(tk.Border)

		// The kind bench is a workshop, not a lesson, so it sits at the
		// bottom of the study settings rather than in the navigation.
		row := ui.ButtonBase(c).Key("settings-lab").FillWidth().Padding(12).Radius(12).
			Row().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(row.AnimateColor("bg", tk.Well, design.Cross))
		}
		row.Label("题型测试")
		row.Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "题型测试", design.SizeBody, 500, tk.Text)
				text(c, "一次生成全部题型，逐个试玩，不计入学习记录。",
					design.SizeCaption, 400, tk.Faint)
			})
			ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
		})
		if row.Clicked() {
			a.goTo(ScreenLab)
		}
	})
}

// switchRow is a labelled switch with one line of explanation under it.
func (a *App) switchRow(c *ui.Context, tk design.Palette, v *bool, title, note string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, title, design.SizeBody, 500, tk.Text)
			text(c, note, design.SizeCaption, 400, tk.Faint)
		})
		state := "关"
		if *v {
			state = "开"
		}
		text(c, state, design.SizeMicro, 600, pick(tk.Muted, tk.Faint, *v))
		// A switch of the app's own, filled with the learner's accent when
		// on: a white pill on a white card said neither on nor off without
		// reading the knob, which is exactly what a switch is meant to save.
		sw := ui.ButtonBase(c).Key("sw:" + title).Width(46).Height(28).Radius(14).
			Row().AlignItems(ui.Center).Cursor(ui.CursorPointer)
		sw.Label(title)
		on := *v
		track := tk.Well
		if on {
			track = tk.Accent
		}
		sw.Background(sw.AnimateColor("track", track, design.Cross))
		pressPose(sw)
		sw.Children(func() {
			knobCol := tk.Muted
			if on {
				knobCol = tk.AccentText
			}
			x := float32(0)
			if on {
				x = 18
			}
			knob := ui.Box(c).Size(24, 24).Radius(12).Background(knobCol)
			knob.Shadow(0, 2, 5, -1, ui.RGBA(0, 0, 0, 0.28))
			knob.Translate(2+knob.AnimateTo("knob:"+title, x, design.Settle), 0)
		})
		if sw.Clicked() {
			*v = !*v
		}
	})
}

// setBook is the word list the path is walking. Choosing one is a learning
// decision rather than a preference, so it sits here as a door rather than
// as a dropdown: the choice deserves a page of its own.
func (a *App) setBook(c *ui.Context, tk design.Palette) {
	group(c, tk, "词书", func() {
		cur, ok := domain.DictByID(a.Prog.Settings.Book)
		if !ok {
			cur, _ = domain.DictByID(domain.BookIntro)
		}
		done, total, _ := a.Prog.DictProgress(cur)
		row := ui.ButtonBase(c).Key("settings-book").FillWidth().Padding(12).Radius(12).
			Row().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(row.AnimateColor("bg", tk.Well, design.Cross))
		}
		row.Label("词库")
		row.Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, cur.Title, design.SizeBody, 600, tk.Text)
				text(c, itoa(cur.Words)+" 词 · "+itoa(done)+"/"+itoa(total)+" 课已学",
					design.SizeCaption, 400, tk.Muted)
			})
			ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
		})
		if row.Clicked() {
			a.goTo(ScreenBooks)
		}
		// The folder is the shelf. Saying where it is and opening it is
		// the difference between a feature and a manual.
		dir := domain.UserBookDir()
		if dir == "" {
			text(c, "自己的词表可以放成一个 JSON 文件，重启后出现在这里。",
				design.SizeMicro, 400, tk.Faint)
			return
		}
		row2 := ui.ButtonBase(c).Key("settings-folder").FillWidth().Padding(12).Radius(12).
			Row().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
		if row2.Hovered() {
			row2.Background(row2.AnimateColor("bg", tk.Well, design.Cross))
		}
		row2.Label("词书文件夹")
		row2.Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "词书文件夹", design.SizeBody, 600, tk.Text)
				text(c, "放一个 JSON 文件进去，它就是书架上的下一本。", design.SizeCaption, 400, tk.Faint)
			})
			ui.Icon(c, lucide.FolderOpen()).FontSize(15).TextColor(tk.Faint)
		})
		if row2.Clicked() {
			c.OpenURL("file://" + dir)
		}
		text(c, "换一本不会丢进度：每节课都有自己的编号，换回来还在原来的位置。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// setData shows where the record lives. There is no reset here: a record
// that can be cleared in two presses is a record a learner can lose by
// accident, and the history is the one thing in the app that cannot be
// rebuilt. Every save keeps the previous file as a backup.
func (a *App) setData(c *ui.Context, tk design.Palette) {
	group(c, tk, "数据", func() {
		ui.Column(c).Gap(2).Children(func() {
			text(c, "学习记录", design.SizeBody, 500, tk.Text)
			text(c, a.SavePath, design.SizeMicro, 400, tk.Faint)
		})
		text(c, "记录只增不减，每次保存都会留一份 .bak 备份。",
			design.SizeMicro, 400, tk.Faint)
		if a.SavePath != "" {
			if _, ok := tagButton(c, tk, "opendata", "打开数据文件夹", lucide.FolderOpen()); ok {
				dir := a.SavePath
				for i := len(dir) - 1; i >= 0; i-- {
					if dir[i] == '/' {
						dir = dir[:i]
						break
					}
				}
				c.OpenURL("file://" + dir)
			}
		}
		if a.note != "" && time.Since(a.noteAt) < 3*time.Second {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(13).TextColor(tk.Success)
				text(c, a.note, design.SizeCaption, 400, tk.Success)
			})
		}
	})
}

// setAbout is the one place the app talks about itself: what it is built
// from, and what changed in the build the learner is holding. A changelog in
// the app, not only in the repository, because the app is what a learner
// actually opens.
func (a *App) setAbout(c *ui.Context, tk design.Palette) {
	group(c, tk, "关于", func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "Lilt", design.SizeBody, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			text(c, domain.Version, design.SizeCaption, 500, tk.Faint)
		})
		text(c, "纯 Go 写成的英语课程：MyGo 画在 GPU 上，没有网页。",
			design.SizeCaption, 400, tk.Muted)
		text(c, "词书来自 TypeWords（typewords.cc，MIT）：一本书就是一个 JSON 文件，",
			design.SizeMicro, 400, tk.Faint)
		text(c, "内置 "+itoa(len(domain.Dicts()))+" 本，也可以把自己的一本放进文件夹。",
			design.SizeMicro, 400, tk.Faint)

		rel := domain.Latest()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "更新内容 · "+rel.Title, design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			if _, clicked := tagButton(c, tk, "releases", "查看更新", lucide.ChevronRight()); clicked {
				a.relOpen = true
				a.relQuery = ""
				a.relFilter = 0
			}
		})
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for _, ch := range rel.Entries() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
					chip(c, tk, ch.Kind, nil, tk.Muted, tk.Well)
					text(c, ch.Text, design.SizeCaption, 400, tk.Text)
				})
			}
		})
	})
}
