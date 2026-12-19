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
		ui.Column(c).FillWidth().MaxWidth(680).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				sketchPageTitle(c, tk, "我的", sketchHeart, 30, 30, 5)
				text(c, "学习的形状，一天一天长出来。", design.SizeCallout, 400, tk.Muted)
			})

			a.identityCard(c, tk)
			a.todayCard(c, tk, now)
			a.weekCard(c, tk, now)
			a.studyTimeCard(c, tk, now)
			a.badges(c, tk, now)
		})
	})
}

// identityCard is the name, the rank, and the four numbers behind it. One
// card, no tiles: the page is a record, and a record reads as a row of
// figures under a name.
func (a *App) identityCard(c *ui.Context, tk design.Palette) {
	level, into, need := domain.LevelForXP(a.Prog.XP)
	box := card(c, tk).Padding(22).Gap(20)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
			avatar := tap(c).Key("avatar-me").Size(52, 52).Radius(26).
				Background(tk.Ink).Center().Shrink(0).Cursor(ui.CursorPointer)
			avatar.Label("我的头像")
			if svg := a.avatarFor(); svg != nil {
				avatar.Background(tk.Well)
				avatar.Children(func() {
					avatarImage(c, svg, 52)
				})
			} else {
				avatar.Children(func() {
					text(c, initial(a.Prog.Settings.Name), 21, 700, tk.InkText)
				})
			}
			smallTip(c, tk, avatar, "换头像")
			if avatar.Clicked() {
				a.toggleAvatarPicker(c)
				c.Invalidate()
			}

			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				field := ui.Box(c).FillWidth().Height(30)
				field.Children(func() {
					input := ui.TextInput(c, &a.Prog.Settings.Name).
						FillWidth().Height(30).PaddingX(0).Radius(6).FontSize(21).
						Placeholder("你的名字")
					input.Background(ui.Transparent).Border(0, ui.Transparent)
					input.CaretWidth(0)
					a.wantEnglish(input.Focused())
					if input.Submitted() {
						if a.Prog.Settings.Name == "" {
							a.Prog.Settings.Name = "学习者"
						}
						a.save()
					}
					a.typingCaret(c, tk, input, a.Prog.Settings.Name, 21, 0, 2, 24)
				})
				text(c, itoa(level)+" 级 · "+domain.LevelName(level),
					design.SizeCaption, 500, tk.Muted)
			})

			if a.Prog.Streak > 0 {
				pill(c, tk, itoa(a.Prog.Streak)+" 天", lucide.Flame(), tk.Warm, tk.WarmTint)
			}
		})

		// The rank's progress is a hairline, not a ring: the page has one
		// circle already, and a second one made the card a dashboard. The
		// chooser is now a modal sheet above the page, so these rows keep
		// their place whether it is open or not.
		ui.Column(c).Gap(6).Children(func() {
			bar(c, tk, float32(into)/float32(max(1, need)), "level")
			text(c, "再用 "+itoa(max(0, need-into))+" 经验升到 "+itoa(level+1)+" 级",
				design.SizeCaption, 400, tk.Faint)
		})

		a.figureRow(c, tk, []figure{
			{itoa(a.Prog.KnownCount()), "认识的词"},
			{itoa(a.Prog.Streak), "连续天数"},
			{itoa(a.Prog.DoneCount()), "学完课"},
			{itoa(a.Prog.StudyMinutes()) + " 分钟", "累计学习"},
		})
		if a.Prog.LostStreak > 0 {
			a.restoreRow(c, tk)
		}
	})
}

// studyTimeCard is the profile's one dashboard: five apps, each counted on
// its own so a weekly report can say where the hours went, under a total
// that is the sum of all five. Only time actually spent learning is in it.
func (a *App) studyTimeCard(c *ui.Context, tk design.Palette, now time.Time) {
	apps := a.Prog.StudyAppTimes(now)
	names := map[string]string{
		domain.StudyLearn:  "学习",
		domain.StudyListen: "听力",
		domain.StudyTyping: "打字",
		domain.StudyRead:   "阅读",
		domain.StudyCourse: "课程",
	}
	icons := map[string]*ui.SVG{
		domain.StudyLearn:  lucide.GraduationCap(),
		domain.StudyListen: lucide.Headphones(),
		domain.StudyTyping: lucide.Keyboard(),
		domain.StudyRead:   lucide.BookOpen(),
		domain.StudyCourse: lucide.ListChecks(),
	}
	var weekTotal int64
	var maxWeek int64
	for _, app := range apps {
		weekTotal += app.Week
		maxWeek = max(maxWeek, app.Week)
	}
	box := card(c, tk).Padding(22).Gap(14)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.Timer()).FontSize(14).TextColor(tk.Muted)
			text(c, "学习时长", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, studySpan(a.Prog.TotalStudySeconds()), design.SizeHeadline, 700, tk.Text)
		})
		text(c, "五个应用分开统计 · 本周合计 "+studySpan(weekTotal),
			design.SizeMicro, 400, tk.Faint)

		ui.Column(c).Gap(10).Children(func() {
			for _, app := range apps {
				app := app
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
						ui.Box(c).Size(28, 28).Radius(8).Center().Shrink(0).
							Background(tk.Well).Children(func() {
							ui.Icon(c, icons[app.Key]).FontSize(13).TextColor(tk.Muted)
						})
						ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
							text(c, names[app.Key], design.SizeCallout, 550, tk.Text)
							text(c, "本周 "+studySpan(app.Week), design.SizeMicro, 400, tk.Faint)
						})
						text(c, studySpan(app.Total), design.SizeCallout, 600, tk.Text).
							SingleLine().NoWrap()
					})
					frac := float32(0)
					if maxWeek > 0 {
						frac = float32(app.Week) / float32(maxWeek)
					}
					bar(c, tk, min(1, frac), "study-time:"+app.Key)
				})
			}
		})
	})
}

// studySpan writes a span of seconds the way a learner reads a clock: hours
// and minutes, minutes alone, or a dash when there is nothing yet.
func studySpan(secs int64) string {
	if secs <= 0 {
		return "0 分钟"
	}
	mins := int((secs + 30) / 60)
	if mins <= 0 {
		mins = 1
	}
	if mins < 60 {
		return itoa(mins) + " 分钟"
	}
	h, m := mins/60, mins%60
	if m == 0 {
		return itoa(h) + " 小时"
	}
	return itoa(h) + " 小时 " + itoa(m) + " 分"
}

func (a *App) restoreRow(c *ui.Context, tk design.Palette) {
	row := ui.Row(c).FillWidth().Padding(12, 14).Radius(12).
		Background(tk.WarmTint).AlignItems(ui.Center).Gap(10)
	row.Children(func() {
		ui.Icon(c, lucide.Flame()).FontSize(16).TextColor(tk.Warm)
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			text(c, "恢复连续 "+itoa(a.Prog.LostStreak)+" 天",
				design.SizeCallout, 650, tk.Text)
			text(c, "学完一课或打完一组都算", design.SizeMicro, 400, tk.Faint)
		})
		text(c, itoa(a.Prog.RestoreCount)+"/"+itoa(domain.RestoreSessions),
			design.SizeCallout, 700, tk.Warm)
	})
}

// figure is one number and what it counts.
type figure struct {
	value string
	label string
}

// figureRow is four numbers across the card: the page's first line of data,
// set in the same type as the rest of it rather than in boxes of its own.
func (a *App) figureRow(c *ui.Context, tk design.Palette, figs []figure) {
	ui.Row(c).FillWidth().Children(func() {
		for _, f := range figs {
			size := float32(24)
			if n := len([]rune(f.value)); n > 8 {
				size = 15
			} else if n > 4 {
				size = 18
			}
			ui.Column(c).Grow(1).Basis(0).Shrink(0).Gap(3).Children(func() {
				text(c, f.value, size, 700, tk.Text).SingleLine().NoWrap()
				text(c, f.label, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
			})
		}
	})
}

// todayCard is the day: one large figure, the line that says what is left in
// words a learner can picture, and the size of the day chosen from a
// segmented control. No ring and no little bar chart — the page already has
// numbers, and they read better at full size than inside a dial.
func (a *App) todayCard(c *ui.Context, tk design.Palette, now time.Time) {
	got, goal := a.Prog.TodayXP(now), a.Prog.GoalXP()
	day := a.Prog.Days[domain.DayKey(now)]
	pct := min(1, float32(got)/float32(max(1, goal)))

	box := card(c, tk).Padding(22).Gap(16)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "今日目标", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "每天 "+itoa(goal)+" 经验", design.SizeMicro, 400, tk.Faint)
		})

		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(8).Children(func() {
			text(c, itoa(got), 44, 600, tk.Text).SingleLine().NoWrap()
			ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(0, 0, 6, 0).Children(func() {
				text(c, "/ "+itoa(goal)+" 经验", design.SizeCaption, 500, tk.Faint)
				text(c, "今天", design.SizeMicro, 400, tk.Faint)
			})
			if got >= goal {
				chip(c, tk, "完成", lucide.Check(), tk.Success, tk.SuccessTint)
			}
		})

		bar(c, tk, pct, "goal")

		ui.Column(c).Gap(3).Children(func() {
			text(c, goalLine(got, goal), design.SizeCallout, 500, tk.Text)
			text(c, dayLine(day), design.SizeCaption, 400, tk.Muted)
		})

		// The day's size, chosen as an amount: four segments, the chosen one
		// raised on its own surface.
		options := []Amount{
			{"轻松", 10}, {"常规", 20}, {"认真", 30}, {"疯狂", 50},
		}
		if chosen, picked := segmentedAmount(c, tk, "goal", options, goal); picked {
			a.Prog.Settings.Goal = chosen
			a.save()
		}
		text(c, "按第一遍答对算，大约 "+itoa((goal+9)/10)+" 道题",
			design.SizeMicro, 400, tk.Faint)
	})
}

// goalLine is the day's state in one sentence. The number left is turned into
// questions, at the ten experience a first-try answer is worth.
func goalLine(got, goal int) string {
	left := goal - got
	switch {
	case left <= 0:
		return "今天的目标完成了。"
	case left <= 10:
		return "就差一点 —— 再做 1 道题。"
	default:
		return "还差 " + itoa(left) + " 经验 —— 大约 " + itoa((left+9)/10) + " 道题。"
	}
}

// dayLine says what today already holds, so the card is a record and not only
// a request.
func dayLine(day domain.DayStat) string {
	if day.New == 0 && day.Reviews == 0 {
		return "今天还没开始，第一道题就够。"
	}
	s := "新学 " + itoa(day.New) + " 个 · 复习 " + itoa(day.Reviews) + " 个"
	if day.Reviews > 0 {
		s += " · 答对 " + itoa(day.Correct)
	}
	return s
}

// weekCard is the week as a shape: seven days, the height of each one the work
// that was actually done. A streak number says a habit exists; a week of
// columns says whether it is holding.
func (a *App) weekCard(c *ui.Context, tk design.Palette, now time.Time) {
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7 // Sunday closes the week, as a calendar does
	}
	monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).
		AddDate(0, 0, -(weekday - 1))

	xs := make([]int, 7)
	peak, total, days, best := 0, 0, 0, 0
	for i := 0; i < 7; i++ {
		d := monday.AddDate(0, 0, i)
		if d.After(now) {
			continue
		}
		st := a.Prog.Days[domain.DayKey(d)]
		xs[i] = st.XP
		if st.XP > 0 || st.Reviews+st.New > 0 {
			days++
		}
		if st.XP > 0 {
			best = max(best, st.XP)
		}
		total += st.XP
		peak = max(peak, st.XP)
	}
	today := weekday - 1

	labels := []string{"一", "二", "三", "四", "五", "六", "日"}

	box := card(c, tk).Padding(20).Gap(16)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "这周", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, itoa(total)+" 经验", design.SizeMicro, 400, tk.Faint)
			if _, clicked := tagButton(c, tk, "weekopen", "完整周报", lucide.CalendarDays()); clicked {
				a.openWeekly()
			}
		})
		text(c, weekLine(days, weekday), design.SizeCallout, 500, tk.Text)

		ui.Row(c).FillWidth().Height(74).AlignItems(ui.End).Gap(10).Children(func() {
			for i := 0; i < 7; i++ {
				i := i
				ui.Column(c).Grow(1).Basis(0).Justify(ui.End).Gap(7).Children(func() {
					ui.Column(c).FillWidth().Height(52).Justify(ui.End).Children(func() {
						h := float32(4)
						if xs[i] > 0 {
							h = 8 + 44*float32(xs[i])/float32(max(1, peak))
						}
						b := ui.Box(c).Width(26).AlignSelf(ui.Center).Radius(8)
						switch {
						case i == today && xs[i] > 0:
							b.Background(tk.Ink)
						case xs[i] > 0:
							b.Background(withAlpha(tk.Ink, 0.22))
						default:
							b.Background(withAlpha(tk.Ink, 0.10))
						}
						b.Height(b.AnimateTo("week"+itoa(i), h, design.Settle))
					})
					text(c, labels[i], design.SizeMicro, pickWeight(i == today),
						pick(tk.Text, tk.Faint, i == today || xs[i] > 0)).
						TextAlign(ui.Center).FillWidth()
				})
			}
		})

		foot := "最长连续 " + itoa(a.Prog.BestStreak) + " 天"
		if best > 0 {
			foot += " · 最好的一天 " + itoa(best) + " 经验"
		}
		text(c, foot, design.SizeCaption, 400, tk.Faint)
	})
}

// weekLine is the week in one sentence, and it is allowed one small joke
// because a page about a habit should be a place a learner wants to be.
func weekLine(days, weekday int) string {
	switch {
	case days == 0:
		return "这周还没有记录。今天算第一天。"
	case days >= weekday:
		return "这周每天都来了。"
	case days == 1:
		return "这周来了 1 天，接着来。"
	default:
		return "这周来了 " + itoa(days) + " 天，节奏还在。"
	}
}

// badges is what has been earned, and how close the rest is. A locked badge
// with a number on it is a next step; a locked badge without one is a wall.
func (a *App) badges(c *ui.Context, tk design.Palette, now time.Time) {
	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)

	have, of := a.Prog.Earned(now)
	list := a.Prog.Achievements(now)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "成就", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, itoa(have)+"/"+itoa(of)+" 已获得", design.SizeMicro, 400, tk.Faint)
		})
		// The nearest one, said out loud above the grid: a goal is a
		// number away, not somewhere down a list.
		if next, ok := nextBadge(list); ok {
			text(c, "离「"+next.Title+"」还差 "+itoa(max(0, next.Of-next.At)),
				design.SizeCaption, 500, tk.Text)
		}
		ui.Row(c).FillWidth().Wrap().Gap(2).Children(func() {
			for i, b := range list {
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

// nextBadge is the locked achievement closest to being earned.
func nextBadge(list []domain.Achievement) (domain.Achievement, bool) {
	best, ok := domain.Achievement{}, false
	var at float32 = -1
	for _, b := range list {
		if b.Have() {
			continue
		}
		if f := b.Fraction(); f > at {
			best, at, ok = b, f, true
		}
	}
	return best, ok
}

// badge is one achievement. It reports whether it was tapped. The grid has no
// plates under it: an achievement is a thing done, and a wall of grey tiles
// reads as a dashboard of things not done.
func (a *App) badge(c *ui.Context, tk design.Palette, b domain.Achievement, i int) bool {
	earned := b.Have()
	cell := ui.ButtonBase(c).Key("badge"+b.ID).
		WidthPercent(32).Shrink(0).Padding(10, 8).Radius(12).Gap(0).
		Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if cell.Hovered() {
		bg = withAlpha(tk.Ink, 0.05)
	}
	cell.Background(cell.AnimateColor("bg", bg, design.Cross))

	cell.Row().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(26, 26).Radius(13).Center().Shrink(0).Children(func() {
			if earned {
				ui.Icon(c, lucide.Check()).FontSize(13).TextColor(tk.Success)
			} else {
				ui.Icon(c, lucide.Lock()).FontSize(10).TextColor(withAlpha(tk.Ink, 0.28))
			}
		})
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, b.Title, design.SizeCaption, 600, pick(tk.Text, tk.Muted, earned)).
				SingleLine().NoWrap()
			line := itoa(min(b.At, b.Of)) + " / " + itoa(b.Of)
			if earned {
				line = "已完成"
			}
			text(c, line, design.SizeMicro, 400, pick(tk.Success, tk.Faint, earned)).
				SingleLine().NoWrap()
		})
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
