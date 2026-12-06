package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The profile: who is learning, how far along they are, what today asks of
// them, and what they have earned. Nothing here is for sale and nothing here
// counts down; the whole page is a record of work already done.

func (a *App) profile(c *ui.Context, tk design.Palette) {
	now := time.Now()
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.profileScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(660).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "我的", design.SizeTitle, 700, tk.Text)
				text(c, "学习的形状，一天一天长出来。", design.SizeCallout, 400, tk.Muted)
			})

			a.profileCard(c, tk)
			a.goalCard(c, tk, now)
			a.badges(c, tk, now)
		})
	})
}

// profileCard is the name, the rank and the way to the next one.
func (a *App) profileCard(c *ui.Context, tk design.Palette) {
	level, into, need := domain.LevelForXP(a.Prog.XP)
	box := card(c, tk).Padding(20).Gap(16)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
			// The monogram: the first letter of the name, in the ink of
			// the page, so the avatar is the same in both appearances.
			ui.Box(c).Size(56, 56).Radius(28).Background(tk.Ink).Center().Shrink(0).Children(func() {
				text(c, initial(a.Prog.Settings.Name), 22, 700, tk.InkText)
			})

			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				name := a.Prog.Settings.Name
				if name == "" {
					name = "学习者"
				}
				field := ui.Box(c).FillWidth().Height(28)
				field.Children(func() {
					input := ui.TextInput(c, &a.Prog.Settings.Name).
						FillWidth().Height(28).PaddingX(6).Radius(6).FontSize(19).
						Placeholder("你的名字")
					input.Background(ui.Transparent).Border(0, ui.Transparent)
					input.CaretWidth(0)
					if input.Submitted() {
						if a.Prog.Settings.Name == "" {
							a.Prog.Settings.Name = "学习者"
						}
						a.save()
					}
					a.typingCaret(c, tk, input, a.Prog.Settings.Name, 19, 6, 3, 22)
				})
				_ = name
				text(c, itoa(level)+" 级 · "+domain.LevelName(level),
					design.SizeCaption, 500, tk.Muted)
			})

			// The rank as a ring: the way to the next one is the only
			// progress on this page worth a circle.
			ui.Column(c).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
				r := ring(c, tk, float32(into)/float32(max(1, need)), 58, 5)
				r.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						text(c, itoa(level), 17, 700, tk.Text)
					})
				})
			})
		})

		// Four numbers, one line: what a learner checks on a good day.
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			a.miniStat(c, tk, itoa(a.Prog.Streak), "连续天数")
			a.miniStat(c, tk, itoa(a.Prog.KnownCount()), "认识的词")
			a.miniStat(c, tk, itoa(a.Prog.DoneCount()), "学完课")
			minutes := a.Prog.StudyMinutes()
			a.miniStat(c, tk, itoa(minutes)+" 分钟", "累计学习")
		})

		text(c, "再用 "+itoa(max(0, need-into))+" 经验升到 "+
			itoa(level+1)+" 级 · 今日 "+itoa(a.Prog.TodayXP(time.Now()))+" 经验",
			design.SizeCaption, 400, tk.Faint)
	})
}

// miniStat is one of the three numbers under the name.
func (a *App) miniStat(c *ui.Context, tk design.Palette, value, label string) {
	size := float32(20)
	if len([]rune(value)) > 6 {
		size = 15
	}
	ui.Column(c).Grow(1).Basis(0).Gap(1).Padding(12).Radius(12).
		Background(tk.Well).Children(func() {
		text(c, value, size, 700, tk.Text).SingleLine().NoWrap()
		text(c, label, design.SizeMicro, 400, tk.Faint)
	})
}

// goalCard is the day's target: the one number that turns a session into a
// habit rather than an intention.
func (a *App) goalCard(c *ui.Context, tk design.Palette, now time.Time) {
	got, goal := a.Prog.TodayXP(now), a.Prog.GoalXP()
	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "今日目标", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, itoa(got)+" / "+itoa(goal)+" 经验", design.SizeCaption, 500,
				pick(tk.Success, tk.Faint, got >= goal))
		})
		bar(c, tk, float32(got)/float32(max(1, goal)), "goal")
		text(c, a.Prog.GoalLine(now), design.SizeCallout, 400, tk.Muted)

		// The day's size, chosen as an amount rather than as a word: four
		// bars of four heights, the chosen one standing up.
		options := []Amount{
			{"轻松", 10}, {"常规", 20}, {"认真", 30}, {"疯狂", 50},
		}
		if chosen, picked := amountPicker(c, tk, "goal", options, goal); picked {
			a.Prog.Settings.Goal = chosen
			a.save()
		}
	})
}

// badges is what has been earned, and how close the rest is. A locked badge
// with a number on it is a next step; a locked badge without one is a wall.
func (a *App) badges(c *ui.Context, tk design.Palette, now time.Time) {
	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)

	have, of := a.Prog.Earned(now)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "成就", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, itoa(have)+"/"+itoa(of)+" 已获得", design.SizeMicro, 400, tk.Faint)
		})
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for i, b := range a.Prog.Achievements(now) {
				if a.badge(c, tk, b, i) {
					if b.Have() {
						a.noteNow("已获得 · " + b.Title)
					} else {
						a.noteNow(b.Title + "：" + itoa(b.At) + "/" + itoa(b.Of))
					}
				}
			}
		})
	})
}

// badge is one achievement. It reports whether it was tapped.
func (a *App) badge(c *ui.Context, tk design.Palette, b domain.Achievement, i int) bool {
	earned := b.Have()
	cell := ui.ButtonBase(c).Key("badge" + b.ID).
		WidthPercent(31).Shrink(0).Padding(12).Radius(12).Gap(8).
		Cursor(ui.CursorPointer)
	cell.Background(cell.AnimateColor("bg", tk.Well, design.Cross))
	if cell.Hovered() {
		cell.Background(cell.AnimateColor("bg", tk.Raised, design.Cross))
	}

	cell.Column().Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			dot := ui.Box(c).Size(26, 26).Radius(13).Center().Shrink(0)
			earnedHere := earned
			dot.Children(func() {
				if earnedHere {
					ui.Icon(c, lucide.Check()).FontSize(13).TextColor(tk.Success)
				} else {
					ui.Icon(c, lucide.Lock()).FontSize(11).TextColor(tk.Faint)
				}
			})
			if earnedHere {
				dot.Background(tk.SuccessTint)
			} else {
				dot.Background(tk.Surface).Border(1, tk.Border)
			}
			ui.Column(c).Grow(1).Basis(0).Gap(0).Children(func() {
				text(c, b.Title, design.SizeCaption, 600, pick(tk.Text, tk.Faint, earned)).
					SingleLine().NoWrap()
				text(c, itoa(min(b.At, b.Of))+" / "+itoa(b.Of), design.SizeMicro, 400, tk.Faint).
					SingleLine().NoWrap()
			})
		})
		bar(c, tk, b.Fraction(), "badge"+itoa(i))
	})
	return cell.Clicked()
}

// initial is the letter a monogram shows.
func initial(name string) string {
	for _, r := range name {
		if r == ' ' || r == '\t' {
			continue
		}
		return string(r)
	}
	return "L"
}

// pick chooses between two colours by a condition, so a call site reads as
// one line rather than an if.
func pick(t, f ui.Color, ok bool) ui.Color {
	if ok {
		return t
	}
	return f
}
