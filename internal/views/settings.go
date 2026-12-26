package views

import (
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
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
				sketchPageTitle(c, tk, "设置", sketchPencil, 50, 19, -4)
				text(c, "只放真正会影响学习体验的选项。", design.SizeCallout, 400, tk.Muted)
			})

			a.setAppearance(c, tk)
			a.setAccent(c, tk)
			a.setVoice(c, tk)
			a.setStudy(c, tk)
			a.setListening(c, tk)
			a.setBook(c, tk)
			a.setData(c, tk)
			a.setAbout(c, tk)
		})
	})
	a.accentPicker(c, tk)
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
		case "christmas":
			idx = 3
		case "sketch":
			idx = 4
		}
		if chosen, picked := choiceRow(c, tk, "appearance",
			[]string{"跟随系统", "浅色", "深色", "圣诞", "手绘"}, idx); picked {
			switch chosen {
			case 0:
				a.appearance = "system"
			case 1:
				a.appearance = "light"
			case 2:
				a.appearance = "dark"
			case 3:
				a.appearance = "christmas"
				// The festival palette is fixed, so a colour picker left
				// open behind the switch has nothing left to choose.
				a.accentPop = false
			case 4:
				a.appearance = "sketch"
				a.accentPop = false
			}
			a.Prog.Settings.Appearance = a.appearance
			a.save()
		}
		if a.appearance == "christmas" {
			text(c, "圣诞主题按本地时间切换昼夜：白天是松绿与暖纸，夜里是常青与金色；配色固定，顶栏的明暗按钮会暂时收起。",
				design.SizeMicro, 400, tk.Faint)
			return
		}
		if a.appearance == "sketch" {
			text(c, "手绘主题是奶油纸、墨线、手写字与铅笔涂鸦：卡片带手抖描边，顶栏的明暗按钮暂时收起；强调色固定为陶土橙。",
				design.SizeMicro, 400, tk.Faint)
			return
		}
		text(c, "深色用的是纯黑，不是深灰；浅色用的是浅灰纸面，不是纯白。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// setAccent chooses the colour the primary controls take. The fixed ones
// sit inline; anything else opens in a small picker under the button, so
// the settings page never becomes a wall of circles.
func (a *App) setAccent(c *ui.Context, tk design.Palette) {
	group(c, tk, "主题强调色", func() {
		if tk.Festive {
			fixed := []struct {
				name string
				col  ui.Color
			}{{"松绿", tk.Pine}, {"莓红", tk.Berry}, {"金色", tk.Gold}}
			ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
				for i := range fixed {
					ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(14, 14).Radius(7).Background(fixed[i].col)
						text(c, fixed[i].name, design.SizeCaption, 500, tk.Muted)
					})
				}
			})
			text(c, "圣诞主题的三色是固定的；切回其他外观后可以自选强调色。",
				design.SizeMicro, 400, tk.Faint)
			return
		}
		if tk.Sketch {
			ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(14, 14).Radius(7).Background(tk.Accent)
					text(c, "陶土橙", design.SizeCaption, 500, tk.Muted)
				})
			})
			text(c, "手绘主题的强调色固定为陶土橙；切回其他外观后可以自选强调色。",
				design.SizeMicro, 400, tk.Faint)
			return
		}
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(9).Children(func() {
			for _, acc := range design.Accents {
				a.accentDot(c, tk, acc.Key, acc.Name)
			}
			more, clicked := tagButton(c, tk, "accentmore", "调色板", nil)
			if clicked {
				a.accentPop = !a.accentPop
				a.accentPopAt = more.Bounds()
				a.accentShownAt = time.Now()
			}
		})
		text(c, "强调色用在主按钮、进度条和头像上；对错与阶段颜色不跟着变。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// accentPicker is the small colour box: three groups of hues, plus the last
// few colours the learner picked. It opens with a short drop and leaves on
// a copy, so it feels like a drawer rather than a page.
func (a *App) accentPicker(c *ui.Context, tk design.Palette) {
	if tk.Festive || tk.Sketch || a.accentPopAt.W <= 0 {
		return
	}
	winW, winH := c.Size()
	const pw, ph = float32(238), float32(232)
	x := min(max(a.accentPopAt.X, 12), max(12, winW-pw-12))
	y := a.accentPopAt.Y + a.accentPopAt.H + 8
	if y+ph > winH-12 {
		y = max(12, a.accentPopAt.Y-ph-8)
	}

	if !a.accentPop {
		return
	}
	sheetScrim(c, tk, false, false, func() { a.accentPop = false })
	ui.Overlay(c, func() {
		if !a.accentPop {
			return
		}
		k := windowIn(a.accentShownAt, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).
			Radius(16).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			inner := ui.Column(c).FillWidth()
			inner.Padding(14).Gap(10)
			inner.Children(func() {
				text(c, "选择一个颜色", design.SizeMicro, 600, tk.Faint)
				groups := []struct {
					name string
					from int
				}{
					{"明亮", 0}, {"柔和", 6}, {"深色", 12},
				}
				for _, g := range groups {
					text(c, g.name, design.SizeMicro, 500, tk.Faint)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						for i := g.from; i < g.from+6; i++ {
							a.paletteSwatch(c, tk, design.PaletteChoices[i])
						}
					})
				}
				if recent := a.Prog.Settings.AccentRecent; len(recent) > 0 {
					hairline(c, tk)
					text(c, "最近用过", design.SizeMicro, 500, tk.Faint)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						for _, hex := range recent {
							a.paletteSwatch(c, tk, hex)
						}
					})
				}
			})
		})
	})
}

// paletteSwatch is one colour in the picker. The chosen one carries a tick
// on the colour itself, which reads at a glance without a second row of
// labels.
func (a *App) paletteSwatch(c *ui.Context, tk design.Palette, hex string) {
	col, ok := design.AccentColor(tk.Dark, hex)
	if !ok {
		return
	}
	selected := a.Prog.Settings.Accent == hex
	b := ui.ButtonBase(c).Key("pal"+hex).Size(24, 24).Radius(12).Center().
		Cursor(ui.CursorPointer).Background(col)
	b.Label(hex)
	if selected {
		b.Border(2, tk.Text)
	}
	pressPose(b)
	b.Children(func() {
		if selected {
			ink := ui.RGB(20, 20, 22)
			lum := (0.299*float64(col.R) + 0.587*float64(col.G) + 0.114*float64(col.B)) / 255
			if lum <= 0.62 {
				ink = ui.RGB(255, 255, 255)
			}
			ui.Icon(c, lucide.Check()).FontSize(13).TextColor(ink)
		}
	})
	if b.Clicked() {
		a.Prog.Settings.Accent = hex
		a.rememberAccent(hex)
		a.save()
		a.accentPop = false
	}
}

// rememberAccent keeps the last three picked colours, newest first.
func (a *App) rememberAccent(hex string) {
	out := make([]string, 0, 3)
	out = append(out, hex)
	for _, old := range a.Prog.Settings.AccentRecent {
		if old == hex || len(out) >= 3 {
			continue
		}
		out = append(out, old)
	}
	a.Prog.Settings.AccentRecent = out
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
			if tk.Sketch {
				chosen, _ = sketchSelect(c, tk, "voicesel", current, labels, 320, a.sketchSelScroll("voicesel"))
			} else {
				ui.Select(c, &chosen, labels).Width(320)
			}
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
			if tk.Sketch {
				sketchSlider(c, tk, "voice-rate", &rate, 90, 240).Grow(1)
			} else {
				ui.Slider(c, &rate, 90, 240).Grow(1)
			}
			if int(rate) != a.Prog.Settings.Rate {
				a.Prog.Settings.Rate = int(rate)
				a.Voice.SetRate(int(rate))
				// A drag changes the value on every frame, and every write
				// marshals the whole record: the pace is kept in memory at
				// once and written when the hand has stopped moving.
				a.saveSoon(c)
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

		hairline(c, tk)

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
		hairline(c, tk)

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

		hairline(c, tk)

		// The extra learning card on a first meeting: syllables, word
		// parts, root family, look-alikes and phrases. On by default,
		// because it is what turns a card into a small lesson; off for a
		// learner who wants the plain card and nothing else.
		notes := a.Prog.Settings.StudyNotesOn()
		a.switchRow(c, tk, &notes, "学习卡",
			"首见词展示音节、词缀拆解、同根词、形近词与短语，判定后补一行拓展。")
		if notes != a.Prog.Settings.StudyNotesOn() {
			a.Prog.Settings.StudyNotes = &notes
			a.save()
		}

		hairline(c, tk)

		// The grammar breakdown under a looked-up sentence: subject, verb,
		// object and the phrases around them. On by default, because a
		// sentence read in the lookup window is where grammar is met.
		grammar := a.Prog.Settings.GrammarOn()
		a.switchRow(c, tk, &grammar, "句子语法分析",
			"查词遇到整句时，标出主谓宾、表语与状语，并给出句型拆解。")
		if grammar != a.Prog.Settings.GrammarOn() {
			a.Prog.Settings.Grammar = &grammar
			a.save()
		}

		hairline(c, tk)

		sound := a.Prog.Settings.Sound
		a.switchRow(c, tk, &sound, "音效",
			"只在答对、答错和完成课时发声，平时操作保持安静。")
		if sound != a.Prog.Settings.Sound {
			a.Prog.Settings.Sound = sound
			sfx.SetEnabled(sound)
			a.save()
		}

		hairline(c, tk)

		// The deck on the review page is a small carousel. Turning it off
		// leaves it a pile to browse, which is the quieter way to look at
		// what is coming.
		auto := a.Prog.Settings.DeckAutoOn()
		a.switchRow(c, tk, &auto, "卡片自动轮播",
			"复习页的卡片堆自己翻页；指针停在上面时暂停。")
		if auto != a.Prog.Settings.DeckAutoOn() {
			a.Prog.Settings.DeckAuto = &auto
			a.save()
		}

		hairline(c, tk)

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

// setListening holds the preferences of the 听力 app. They live here rather
// than on the player so the page a learner is listening to stays only the
// lesson: a preference is set once, not adjusted mid-sentence.
func (a *App) setListening(c *ui.Context, tk design.Palette) {
	group(c, tk, "听力", func() {
		lookup := a.Prog.Settings.ListenLookup
		a.switchRow(c, tk, &lookup, "字幕查词",
			"打开后，字幕里的英文单词可以悬停查词；默认关闭，让字幕保持安静。")
		if lookup != a.Prog.Settings.ListenLookup {
			a.Prog.Settings.ListenLookup = lookup
			if !lookup {
				a.lookupOn = false
				a.hoverKey, a.hoverSaid = "", ""
			}
			a.save()
		}
		levels := a.Prog.Settings.ListenLevels
		a.switchRow(c, tk, &levels, "词库分级",
			"打开后，字幕里正在听的一句按所属词书加背景色，右侧列出这一句的全部单词，并按级别筛选。")
		if levels != a.Prog.Settings.ListenLevels {
			a.Prog.Settings.ListenLevels = levels
			a.listenWordsReset()
			// Turning it on shows the panel at once; turning it off puts the
			// panel away and forgets that it had been opened.
			a.listenWordsOpen = levels
			a.listenWordsInit = levels
			a.save()
		}
	})
}

// switchRow is a labelled choice with one line of explanation under it.
//
// The control is a two-piece segmented switch, "关闭 | 开启", the way the
// system draws a setting that has only two states: the chosen half lifts
// out of the track, the other stays quiet. It reads as a choice rather than
// as a tiny machine, and it is the same control wherever a bool is set.
func (a *App) switchRow(c *ui.Context, tk design.Palette, v *bool, title, note string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, title, design.SizeBody, 500, tk.Text)
			text(c, note, design.SizeCaption, 400, tk.Faint)
		})
		track := ui.Row(c).Shrink(0).Height(30).Padding(3).Gap(2).Radius(9).
			Background(tk.Well)
		if tk.Sketch {
			track.Draw(func(p *ui.Painter, r ui.Rect) {
				rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
				p.StrokePath(skWobbleRect(rr, 8, 0.75, 7.3), 1.3, withAlpha(tk.Ink, 0.42))
				p.StrokePath(skWobbleRect(rr, 9, 1.1, 15.1), 0.75, withAlpha(tk.Ink, 0.2))
			})
		}
		track.Children(func() {
			a.segment(c, tk, title, "关闭", !*v, func() { *v = false })
			a.segment(c, tk, title, "开启", *v, func() { *v = true })
		})
	})
}

// segment is one half of a switchRow. The selected half takes the surface
// colour and a hairline of shadow, so it sits above the track in either
// appearance; the other half is the track itself.
func (a *App) segment(c *ui.Context, tk design.Palette, group, label string, on bool, set func()) {
	b := ui.ButtonBase(c).Key("seg:" + group + ":" + label).Height(24).
		PaddingX(11).Radius(7).Center().Cursor(ui.CursorPointer)
	b.Label(label)
	bg := tk.Well
	if on {
		bg = tk.Surface
		if !tk.Sketch {
			b.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.18))
		}
	}
	b.Background(b.AnimateColor("seg", bg, design.Cross))
	if on && tk.Sketch {
		b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.18))
		skOutline(b, 7, withAlpha(tk.Ink, 0.78), 1.5, skSeed(group+label))
	}
	pressPose(b)
	b.Children(func() {
		weight, col := 500, tk.Faint
		if on {
			weight, col = 600, tk.Text
		}
		text(c, label, design.SizeCaption, weight, col)
	})
	if b.Clicked() {
		set()
	}
}

// DebugAccentPop opens the colour picker for the screenshot harness: the
// picker otherwise needs a click under its button.
func (a *App) DebugAccentPop() {
	a.accentPop = true
	a.accentShownAt = time.Now()
	a.accentPopAt = ui.Rect{X: 444, Y: 381, W: 64, H: 32}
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

// setData shows where the record lives and lets it be carried elsewhere.
// There is no reset here: a record that can be cleared in two presses is a
// record a learner can lose by accident, and the history is the one thing in
// the app that cannot be rebuilt. Every save keeps the previous file as a
// backup, and importing keeps that backup too.
func (a *App) setData(c *ui.Context, tk design.Palette) {
	a.pollData(c)
	group(c, tk, "数据", func() {
		ui.Column(c).Gap(2).Children(func() {
			text(c, "学习记录", design.SizeBody, 500, tk.Text)
			text(c, a.SavePath, design.SizeMicro, 400, tk.Faint)
		})
		text(c, "记录只增不减，每次保存都会留一份 .bak 备份。",
			design.SizeMicro, 400, tk.Faint)
		if a.SavePath != "" {
			ui.Row(c).Gap(8).Children(func() {
				if _, ok := tagButton(c, tk, "opendata", "打开数据文件夹", lucide.FolderOpen()); ok {
					c.OpenURL("file://" + filepath.Dir(a.SavePath))
				}
				if _, ok := tagButton(c, tk, "exportdata", "导出数据", lucide.Upload()); ok {
					a.startExport()
				}
				if _, ok := tagButton(c, tk, "importdata", "导入数据", lucide.Download()); ok {
					a.startImport()
				}
			})
			if a.dataKind != dataNone {
				text(c, "正在等待系统窗口…", design.SizeMicro, 400, tk.Faint)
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

// The three states of the data panel: idle, choosing where a copy goes, and
// choosing the file to take in.
const (
	dataNone = iota
	dataExport
	dataImport
)

type dataResult struct {
	kind int
	path string
	err  error
}

// startExport copies the record to a place the learner chooses. The panel
// runs on its own goroutine; the settings page picks the answer up next
// frame, so a draw never waits on a modal.
func (a *App) startExport() {
	if a.dataKind != dataNone || a.SavePath == "" {
		return
	}
	a.save()
	ch := make(chan dataResult, 1)
	a.dataKind, a.dataCh = dataExport, ch
	go func() {
		path, err := mygo.Dialog.SaveCopy(a.SavePath, "Lilt 数据 "+time.Now().Format("2006-01-02")+".json")
		ch <- dataResult{kind: dataExport, path: path, err: err}
	}()
}

// startImport asks for a record file to replace the one in use. The current
// file is left as its own .bak by the save that follows, so an import is one
// step from being undone.
func (a *App) startImport() {
	if a.dataKind != dataNone {
		return
	}
	ch := make(chan dataResult, 1)
	a.dataKind, a.dataCh = dataImport, ch
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "导入 Lilt 数据",
			Message:     "选择一份 Lilt 记录文件（.json）",
			DefaultPath: filepath.Dir(a.SavePath),
			ButtonLabel: "导入",
			Filters:     []mygo.FileFilter{{Name: "Lilt 记录", Extensions: []string{"json"}}},
		})
		var path string
		if len(paths) > 0 {
			path = paths[0]
		}
		ch <- dataResult{kind: dataImport, path: path, err: err}
	}()
}

// pollData takes the panel's answer when it has one and keeps the page awake
// while it waits.
func (a *App) pollData(c *ui.Context) {
	if a.dataKind == dataNone || a.dataCh == nil {
		return
	}
	select {
	case r := <-a.dataCh:
		a.dataKind, a.dataCh = dataNone, nil
		a.takeData(r)
	default:
		c.After(70 * time.Millisecond)
	}
}

func (a *App) takeData(r dataResult) {
	if r.err != nil {
		a.noteNow("没有完成：" + r.err.Error())
		return
	}
	if r.path == "" {
		return // the panel was dismissed
	}
	if r.kind == dataExport {
		a.noteNow("已导出到 " + filepath.Base(r.path))
		return
	}
	if st, err := os.Stat(r.path); err != nil || st.IsDir() {
		a.noteNow("这份记录不存在或读不出来")
		return
	}
	prog, err := domain.Load(r.path, time.Now())
	if err != nil {
		a.noteNow("这份记录读不出来：" + err.Error())
		return
	}
	a.Prog = prog
	a.resetDeck()
	a.save()
	a.noteNow("已导入 " + filepath.Base(r.path))
}

// setAbout is the one place the app talks about itself: what it does, what it
// is built on, and the way to the record. The record itself lives in its own
// sheet — this is a card to read in a few seconds, not a changelog to scroll.
func (a *App) setAbout(c *ui.Context, tk design.Palette) {
	group(c, tk, "关于", func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "Lilt", design.SizeBody, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			text(c, domain.Version, design.SizeMicro, 500, tk.Faint)
		})
		text(c, "纯 Go 与 MyGo 的本地英语学习应用：课程、词书、复习和听力在同一扇窗里。",
			design.SizeCaption, 400, tk.Muted)
		aboutLine(c, tk, "功能", "课程与词书 · 间隔复习 · 听力精听 · 生词分级 · 学习统计")
		aboutLine(c, tk, "算法", "FSRS 记忆调度 · 难度平衡 · 词形还原分级 · 熟悉度跟随")
		aboutLine(c, tk, "技术", "Go + MyGo GPU 渲染 · 本地 JSON 数据 · 音频与字幕离线缓存")
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "内置 "+itoa(len(domain.Dicts()))+" 本词书，也可以放入自己的 JSON 词书。",
				design.SizeMicro, 400, tk.Faint).Grow(1)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "更新记录", design.SizeCaption, 500, tk.Muted)
			ui.Spacer(c).Grow(1)
			if _, clicked := tagButton(c, tk, "releases", "查看全部", lucide.ChevronRight()); clicked {
				a.relOpen = true
				a.relShownAt = time.Now()
				a.relClosing = false
				a.relQuery = ""
				a.relFilter = 0
			}
		})
	})
}

// aboutLine is one labelled fact: a quiet key on the left, one readable line
// on the right. It lets the card say three things without three headings.
func aboutLine(c *ui.Context, tk design.Palette, label, body string) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
		ui.Box(c).Width(32).Shrink(0).PaddingTop(1).Children(func() {
			text(c, label, design.SizeMicro, 600, tk.Faint)
		})
		text(c, body, design.SizeCaption, 400, tk.Muted).Grow(1)
	})
}
