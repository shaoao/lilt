package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The weekly report is the one page that stands back and looks at a whole
// week: every app folded into the same seven days — lessons and reviews,
// typing, listening, lookups — with last week beside it so the page can say
// what changed rather than only what happened. Sunday closes the week, and
// an entry in the top bar and on the record opens it on any day as a draft
// of the same page.

// openWeekly shows the report on the week containing today.
func (a *App) openWeekly() {
	a.weeklyOpen = true
	a.weeklyClosing = false
	a.weeklyAt = time.Now()
	a.weeklyOffset = 0
	a.weeklyScroll = ui.ScrollState{}
}

// closeWeekly puts the report away along the same retreat every sheet in
// the app leaves on.
func (a *App) closeWeekly(c *ui.Context) {
	if a.weeklyClosing {
		return
	}
	a.weeklyOpen = false
	a.weeklyClosing = true
	a.weeklyCloseAt = time.Now()
	a.weeklyScroll.Y = 0
	c.Invalidate()
}

// DebugWeekly opens the weekly report, for the screenshot harness.
func (a *App) DebugWeekly() {
	a.openWeekly()
}

// weeklyPanel is the report sheet: the page behind is frosted, the sheet
// arrives on the standard spring, and its body scrolls inside itself.
func (a *App) weeklyPanel(c *ui.Context, tk design.Palette) {
	if !a.weeklyOpen && !a.weeklyClosing {
		return
	}
	if a.weeklyClosing {
		if time.Since(a.weeklyCloseAt) >= design.SheetExit {
			a.weeklyClosing = false
			a.weeklyOffset = 0
			return
		}
		c.After(time.Until(a.weeklyCloseAt.Add(design.SheetExit)))
	}
	close := func() { a.closeWeekly(c) }
	if c.KeyDown(ui.KeyEscape) && !a.weeklyClosing {
		close()
		return
	}

	sheetScrim(c, tk, a.weeklyClosing, true, close)
	ui.Overlay(c, func() {
		winW, winH := c.Size()
		w := min(800, winW-32)
		h := min(800, winH-72)
		x := (winW - w) / 2
		y := max(36, (winH-h)/2-10)
		k := windowIn(a.weeklyAt, a.weeklyCloseAt, a.weeklyClosing)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, a.weeklyClosing)
		panel.Children(func() {
			a.weeklyBody(c, tk)
		})
		if !a.weeklyClosing {
			if c.KeyDown(ui.KeyLeft) {
				a.weeklyOffset--
				a.weeklyScroll = ui.ScrollState{}
				c.Invalidate()
			}
		}
	})
}

// weekOpen is the report for the selected week.
func (a *App) weekOpen(tk design.Palette) domain.WeekReport {
	now := time.Now()
	start := domain.WeekMonday(now).AddDate(0, 0, 7*a.weeklyOffset)
	return a.Prog.WeekReportFor(now, start)
}

// weeklyBody is the sheet's inside: the header with the week's range and
// arrows, the scrolling report, and the quiet footer that says when it is
// settled.
func (a *App) weeklyBody(c *ui.Context, tk design.Palette) {
	now := time.Now()
	r := a.weekOpen(tk)
	plan := a.Prog.PlanReview(now)

	ui.Column(c).FillWidth().FillHeight().Cache().Children(func() {
		// Header
		ui.Column(c).Shrink(0).FillWidth().Padding(16, 20, 12, 20).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(34, 34).Radius(11).Center().Shrink(0).Background(tk.Well).Children(func() {
					ui.Icon(c, lucide.CalendarDays()).FontSize(17).TextColor(tk.Accent)
				})
				ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						text(c, "周报", design.SizeHeadline, 700, tk.Text)
						chip(c, tk, weekRangeLabel(r), nil, tk.Muted, tk.Well)
						if a.weeklyOffset == 0 {
							if r.IsSunday {
								chip(c, tk, "周日 · 本周", nil, tk.Success, tk.SuccessTint)
							} else {
								chip(c, tk, "进行中", nil, tk.Warm, tk.WarmTint)
							}
						} else {
							chip(c, tk, "已归档", nil, tk.Faint, tk.Well)
						}
					})
					text(c, weekSubtitle(a.Prog, r, a.weeklyOffset), design.SizeCaption, 400, tk.Muted)
				})
				// Week navigation
				if _, clicked := iconButton(c, tk, lucide.ChevronLeft(), 15, 30, tk.Muted); clicked {
					a.weeklyOffset--
					a.weeklyScroll = ui.ScrollState{}
				}
				if a.weeklyOffset != 0 {
					if _, clicked := tagButton(c, tk, "weeknow", "本周", nil); clicked {
						a.weeklyOffset = 0
						a.weeklyScroll = ui.ScrollState{}
					}
				}
				if a.weeklyOffset < 0 {
					if _, clicked := iconButton(c, tk, lucide.ChevronRight(), 15, 30, tk.Muted); clicked {
						a.weeklyOffset++
						a.weeklyScroll = ui.ScrollState{}
					}
				}
				if _, clicked := iconButton(c, tk, lucide.X(), 15, 30, tk.Muted); clicked {
					a.closeWeekly(c)
				}
			})
		})
		hairline(c, tk)

		// Report body
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.weeklyScroll).
			Children(func() {
				ui.Column(c).FillWidth().Padding(16, 20, 18, 20).Gap(12).Children(func() {
					a.weekHero(c, tk, r)
					a.weekRhythm(c, tk, r)
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
						a.weekLearnCard(c, tk, r)
						a.weekTypingCard(c, tk, r)
					})
					a.weekMemoryCard(c, tk, r)
					a.weekHighlights(c, tk, r)
					a.weekPlanCard(c, tk, r, plan)
				})
			})

		// Footer
		hairline(c, tk)
		ui.Row(c).FillWidth().Shrink(0).Padding(9, 20, 12, 20).AlignItems(ui.Center).Gap(8).
			Children(func() {
				text(c, "每周日 24:00 结算 · 周日之前看到的是本周草稿", design.SizeMicro, 400, tk.Faint)
				ui.Spacer(c).Grow(1)
				if r.IsSunday && a.weeklyOffset == 0 {
					text(c, "本周已到周日", design.SizeMicro, 500, tk.Success)
				} else {
					text(c, "数据保存在本机", design.SizeMicro, 400, tk.Faint)
				}
			})
	})
}

// weekRangeLabel writes the week's calendar range.
func weekRangeLabel(r domain.WeekReport) string {
	if r.Start.Year() == r.End.Year() {
		return r.Start.Format("1月2日") + " – " + r.End.Format("1月2日")
	}
	return r.Start.Format("2006年1月2日") + " – " + r.End.Format("2006年1月2日")
}

// weekSubtitle personalizes the sheet: whose week it is and which week of
// the learner's record it is.
func weekSubtitle(p *domain.Progress, r domain.WeekReport, offset int) string {
	who := p.Settings.Name
	if who == "" {
		who = "学习者"
	}
	cls := "本周草稿"
	if offset < 0 {
		cls = "历史周报"
	}
	if cr := p.Created; cr > 0 {
		first := domain.WeekMonday(time.Unix(cr, 0))
		// A week that closed before the record began has nothing to count
		// from; this week is always week one for someone who just arrived.
		if r.End.Before(first) {
			return who + " · " + cls + " · 这段日子还没有开始记录"
		}
		weeks := int(r.Start.Sub(first).Hours()/(24*7)) + 1
		if weeks < 1 {
			weeks = 1
		}
		return who + " · 第 " + itoa(weeks) + " 周 · " + cls
	}
	return who + " · " + cls
}

// weekHero is the first card: one sentence about the week, the four
// numbers that matter most, and each one set beside last week.
func (a *App) weekHero(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	box := card(c, tk).Padding(18).Gap(14)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				text(c, weekVerdict(r), design.SizeHeadline, 700, tk.Text).LineHeight(1.3)
				text(c, weekFeeling(r), design.SizeCallout, 400, tk.Muted).LineHeight(1.45)
			})
			// A stamp of the week's direction: earned XP over last week.
			dir := weekDirection(r.XP, r.PrevXP)
			if dir != "" {
				ui.Column(c).Shrink(0).AlignItems(ui.End).Gap(2).Children(func() {
					text(c, dir, design.SizeHeadline, 700, pick(tk.Success, tk.Warm, weekImproved(r.XP, r.PrevXP))).
						SingleLine().NoWrap()
					text(c, "较上周", design.SizeMicro, 400, tk.Faint)
				})
			}
		})

		ui.Row(c).FillWidth().Gap(10).Children(func() {
			weekMetric(c, tk, "经验", itoa(r.XP), weekDeltaInt(r.XP, r.PrevXP, ""))
			weekMetric(c, tk, "答题", itoa(r.Reviews), weekDeltaInt(r.Reviews, r.PrevReviews, ""))
			weekMetric(c, tk, "新学词", itoa(r.New), weekDeltaInt(r.New, r.PrevNew, ""))
			acc := "—"
			if r.Reviews > 0 {
				acc = itoa(int(math.Round(float64(r.Accuracy)*100))) + "%"
			}
			weekMetric(c, tk, "正确率", acc, weekDeltaPct(r.Accuracy, r.PrevAccuracy, r.Reviews, r.PrevReviews))
		})
	})
}

// weekMetric is one figure in the hero row: the number, its name, and the
// change since last week under it.
func weekMetric(c *ui.Context, tk design.Palette, label, value string, delta weekDelta) {
	ui.Column(c).Grow(1).Basis(0).Padding(12, 12).Radius(12).Background(tk.Well).Gap(2).
		Children(func() {
			text(c, label, design.SizeMicro, 500, tk.Faint).SingleLine().NoWrap()
			text(c, value, 24, 700, tk.Text).SingleLine().NoWrap()
			text(c, delta.text, design.SizeMicro, 500, delta.col).SingleLine().NoWrap()
		})
}

// weekDelta is one comparison line under a metric.
type weekDelta struct {
	text string
	col  ui.Color
}

func weekDeltaInt(cur, prev int, unit string) weekDelta {
	if cur == prev {
		if cur == 0 {
			return weekDelta{"—", ui.Color{}}
		}
		return weekDelta{"与上周持平", ui.Color{}}
	}
	if prev == 0 && cur > 0 {
		return weekDelta{"本周新增", tkColorSuccess}
	}
	d := cur - prev
	if d > 0 {
		return weekDelta{"+" + itoa(d) + unit, tkColorSuccess}
	}
	return weekDelta{itoa(d) + unit, tkColorMuted}
}

func weekDeltaPct(cur, prev float32, n, pn int) weekDelta {
	if n == 0 && pn == 0 {
		return weekDelta{"—", ui.Color{}}
	}
	if n > 0 && pn == 0 {
		return weekDelta{"本周首次", tkColorSuccess}
	}
	d := int(math.Round(float64(cur-prev) * 100))
	if d == 0 {
		return weekDelta{"与上周持平", ui.Color{}}
	}
	if d > 0 {
		return weekDelta{"+" + itoa(d) + " 个百分点", tkColorSuccess}
	}
	return weekDelta{itoa(d) + " 个百分点", tkColorMuted}
}

// weekDirection writes the hero's stamp: the signed XP change.
func weekDirection(cur, prev int) string {
	if cur == 0 && prev == 0 {
		return ""
	}
	d := cur - prev
	if d == 0 {
		return "持平"
	}
	if d > 0 {
		return "+" + itoa(d)
	}
	return itoa(d)
}

func weekImproved(cur, prev int) bool { return cur >= prev }

// weekVerdict is the one line that says what kind of week it was. It reads
// the week's own shape — days present, XP, the change — so two good weeks
// can still be told apart.
func weekVerdict(r domain.WeekReport) string {
	if r.ActiveDays == 0 && r.Reviews == 0 && r.New == 0 && r.TypingRuns == 0 && r.Lookups == 0 {
		if r.Days[0].Future || r.Start.After(r.Today) {
			return "这一周还没到"
		}
		return "这一周还空着，等你写下第一笔"
	}
	switch {
	case r.ActiveDays >= 7 && r.XP >= r.PrevXP:
		return "七天全勤，节奏稳得像钟摆"
	case r.XP >= r.PrevXP+100:
		return "比上周多走了 " + itoa(r.XP-r.PrevXP) + " 经验的一大步"
	case r.Reviews >= 40 && r.Accuracy >= 0.85:
		return "答得多，也答得准"
	case r.ActiveDays >= 5:
		return "来了 " + itoa(r.ActiveDays) + " 天，习惯正在长出来"
	case r.New >= 10:
		return "这周装进了 " + itoa(r.New) + " 个新词"
	case r.TypingRuns >= 5:
		return "键盘上的手越来越熟了"
	case r.XP < r.PrevXP:
		return "这周慢了一点，下周一格一格追回来"
	default:
		return "这周认真走了几步"
	}
}

// weekFeeling is the softer line under the verdict: the concrete shape of
// the week in words, positive by default and honest when it was quieter.
func weekFeeling(r domain.WeekReport) string {
	if r.ActiveDays == 0 {
		return "打开一课或打一组字，这页就会长出你的颜色。"
	}
	s := "来了 " + itoa(r.ActiveDays) + " 天，累计 " + itoa(r.XP) + " 经验"
	if r.Reviews > 0 {
		s += "，答了 " + itoa(r.Reviews) + " 道题"
	}
	if r.Streak > 0 {
		s += "，连续学习 " + itoa(r.Streak) + " 天"
	}
	s += "。"
	return s
}

// weekRhythm is the seven-day bar chart: XP per day, the best day in ink,
// today in the accent, and a small line under each day naming the app that
// carried it. It is the week's shape before any table.
func (a *App) weekRhythm(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	peak := 0
	for _, d := range r.Days {
		if d.XP > peak {
			peak = d.XP
		}
	}
	labels := []string{"一", "二", "三", "四", "五", "六", "日"}
	todayIdx := -1
	for i, d := range r.Days {
		if d.Day.Equal(r.Today) {
			todayIdx = i
		}
	}

	box := card(c, tk).Padding(16).Gap(10)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "这一周的节奏", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			if r.BestDayXP > 0 {
				names := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
				text(c, "最投入："+names[int(r.BestDay.Weekday())]+" · "+itoa(r.BestDayXP)+" 经验",
					design.SizeMicro, 400, tk.Faint)
			} else {
				text(c, "柱高为当日经验", design.SizeMicro, 400, tk.Faint)
			}
		})

		ui.Row(c).FillWidth().Height(140).AlignItems(ui.End).Gap(8).Children(func() {
			for i, d := range r.Days {
				i, d := i, d
				strong := i == todayIdx || (peak > 0 && d.XP == peak)
				ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.End).Gap(4).
					Children(func() {
						val := "0"
						if d.Future {
							val = ""
						} else if d.XP > 0 {
							val = itoa(d.XP)
						}
						text(c, val, design.SizeMicro, pickWeight(strong),
							pick(tk.Text, tk.Faint, strong)).SingleLine().NoWrap()
						ui.Column(c).Height(76).Justify(ui.End).AlignItems(ui.Center).
							Children(func() {
								h := float32(6)
								if !d.Future && d.XP > 0 {
									h = 10 + 66*float32(d.XP)/float32(max(1, peak))
								}
								b := ui.Box(c).Width(28).Radius(8)
								switch {
								case d.Future:
									b.Background(tk.Well).Opacity(0.5)
								case i == todayIdx && d.XP > 0:
									b.Background(tk.Accent)
								case peak > 0 && d.XP == peak:
									b.Background(tk.Ink)
								case d.XP > 0:
									b.Background(withAlpha(tk.Ink, 0.26))
								default:
									b.Background(withAlpha(tk.Ink, 0.10))
								}
								if tk.Sketch && !d.Future {
									b = skFrame(b, tk, 8)
								}
								// The bar arrives at its height with the sheet:
								// animating each column's height rebuilt the
								// whole page every frame for half a second,
								// which is exactly what made opening lag.
								b.Height(h)
							})
						text(c, labels[i], design.SizeMicro, pickWeight(i == todayIdx),
							pick(tk.Text, tk.Faint, i == todayIdx || d.XP > 0)).
							TextAlign(ui.Center).FillWidth().SingleLine().NoWrap()
						// The day's second story, in one tiny line: what
						// kind of work carried it.
						sub := "·"
						switch {
						case d.Future:
							sub = ""
						case d.Reviews > 0:
							sub = "答 " + itoa(d.Reviews)
						case d.TypingRuns > 0:
							sub = "打 " + itoa(d.TypingRuns) + " 组"
						case d.Lessons > 0:
							sub = "课 " + itoa(d.Lessons)
						case d.StudySeconds > 0:
							sub = "学 " + itoa(int(d.StudySeconds/60)) + " 分"
						case d.Lookups > 0:
							sub = "查 " + itoa(d.Lookups)
						case d.Active:
							sub = "来过"
						}
						text(c, sub, 10, 400, tk.Faint).TextAlign(ui.Center).FillWidth().
							SingleLine().NoWrap()
					})
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			chip(c, tk, "活跃 "+itoa(r.ActiveDays)+"/7 天", nil, tk.Muted, tk.Well)
			chip(c, tk, "最长连续 "+itoa(r.BestStreak)+" 天", lucide.Flame(), tk.Warm, tk.WarmTint)
			ui.Spacer(c).Grow(1)
			text(c, "今天高亮 · 最深色为本周峰值", design.SizeMicro, 400, tk.Faint)
		})
	})
}

// weekLearnCard is the learning half of the week: lessons, answers, new
// words, accuracy and time at the desk, each beside last week.
func (a *App) weekLearnCard(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	box := card(c, tk).Padding(16).Grow(1).Basis(0).Gap(9)
	box.Children(func() {
		weekCardTitle(c, tk, "学习", lucide.BookOpen())
		mins := int((r.StudySeconds + r.ListenSeconds + int64(r.TypingSeconds) +
			r.ReadingSeconds + r.CourseSeconds) / 60)
		pmins := int((r.PrevStudySeconds + r.PrevListenSeconds + int64(r.PrevTypingSeconds) +
			r.PrevReadingSeconds + r.PrevCourseSeconds) / 60)
		acc := "—"
		if r.Reviews > 0 {
			acc = itoa(int(math.Round(float64(r.Accuracy)*100))) + "%"
		}
		weekRow(c, tk, "完成课时", itoa(r.Lessons)+" 节", weekDeltaInt(r.Lessons, r.PrevLessons, ""))
		weekRow(c, tk, "答题", itoa(r.Reviews)+" 道", weekDeltaInt(r.Reviews, r.PrevReviews, ""))
		weekRow(c, tk, "新学词", itoa(r.New)+" 个", weekDeltaInt(r.New, r.PrevNew, ""))
		weekRow(c, tk, "正确率", acc, weekDeltaPct(r.Accuracy, r.PrevAccuracy, r.Reviews, r.PrevReviews))
		weekRow(c, tk, "学习时长", itoa(mins)+" 分钟", weekDeltaInt(mins, pmins, ""))
		listen := int(r.ListenSeconds / 60)
		if listen > 0 || r.PrevListenSeconds > 0 {
			weekRow(c, tk, "其中听力", itoa(listen)+" 分钟",
				weekDeltaInt(listen, int(r.PrevListenSeconds/60), ""))
		}
		if read := int(r.ReadingSeconds / 60); read > 0 || r.PrevReadingSeconds > 0 {
			weekRow(c, tk, "其中阅读", itoa(read)+" 分钟",
				weekDeltaInt(read, int(r.PrevReadingSeconds/60), ""))
		}
		if course := int(r.CourseSeconds / 60); course > 0 || r.PrevCourseSeconds > 0 {
			weekRow(c, tk, "其中课程", itoa(course)+" 分钟",
				weekDeltaInt(course, int(r.PrevCourseSeconds/60), ""))
		}
	})
}

// weekTypingCard is the keyboard half: rounds, characters, speed, accuracy
// and the lookups made while reading.
func (a *App) weekTypingCard(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	box := card(c, tk).Padding(16).Grow(1).Basis(0).Gap(9)
	box.Children(func() {
		weekCardTitle(c, tk, "打字与查词", lucide.Keyboard())
		wpm, pwpm := "—", "—"
		if r.BestWPM > 0 {
			wpm = itoa(int(math.Round(r.BestWPM))) + " WPM"
		}
		if r.PrevBestWPM > 0 {
			pwpm = itoa(int(math.Round(r.PrevBestWPM)))
		}
		_ = pwpm
		var wd weekDelta
		if r.BestWPM <= 0 && r.PrevBestWPM <= 0 {
			wd = weekDelta{"—", ui.Color{}}
		} else if r.BestWPM <= 0 {
			wd = weekDelta{"本周未打", ui.Color{}}
		} else if r.PrevBestWPM <= 0 {
			wd = weekDelta{"本周首次", ui.Color{}}
		} else {
			d := int(math.Round(r.BestWPM - r.PrevBestWPM))
			switch {
			case d > 0:
				wd = weekDelta{"+" + itoa(d) + " WPM", tkColorSuccess}
			case d < 0:
				wd = weekDelta{itoa(d) + " WPM", ui.Color{}}
			default:
				wd = weekDelta{"与上周持平", ui.Color{}}
			}
		}
		speedCol := tk.Faint
		if r.PrevBestWPM > 0 && r.BestWPM > r.PrevBestWPM {
			speedCol = tk.Success
		}
		wd.col = speedCol
		weekRow(c, tk, "打字组数", itoa(r.TypingRuns)+" 组", weekDeltaInt(r.TypingRuns, r.PrevTypingRuns, ""))
		weekRow(c, tk, "打出字符", itoa(r.TypingChars), weekDeltaInt(r.TypingChars, r.PrevTypingChars, ""))
		weekRow(c, tk, "最快速度", wpm, wd)
		tacc := "—"
		if r.TypingAccuracy > 0 {
			tacc = itoa(int(math.Round(r.TypingAccuracy*100))) + "%"
		}
		weekRow(c, tk, "打字正确率", tacc,
			weekDeltaPct(float32(r.TypingAccuracy), float32(r.PrevTypingAccuracy), r.TypingRuns, r.PrevTypingRuns))
		weekRow(c, tk, "查词", itoa(r.Lookups)+" 次", weekDeltaInt(r.Lookups, r.PrevLookups, ""))
	})
}

// weekCardTitle is a card's quiet heading with its icon.
func weekCardTitle(c *ui.Context, tk design.Palette, title string, icon *ui.SVG) {
	ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
		ui.Icon(c, icon).FontSize(13).TextColor(tk.Muted)
		text(c, title, design.SizeCaption, 600, tk.Muted).SingleLine().NoWrap()
	})
}

// weekRow is one labelled figure inside a weekly card: the name on the
// left, the value and its change on the right.
func weekRow(c *ui.Context, tk design.Palette, label, value string, delta weekDelta) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		text(c, label, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
		ui.Spacer(c).Grow(1)
		text(c, value, design.SizeCaption, 600, tk.Text).SingleLine().NoWrap()
		col := delta.col
		switch col {
		case (ui.Color{}):
			col = tk.Faint
		case tkColorSuccess:
			col = tk.Success
		case tkColorWarm:
			col = tk.Warm
		case tkColorAccent:
			col = tk.Accent
		case tkColorMuted:
			col = tk.Faint
		}
		text(c, delta.text, design.SizeMicro, 500, col).SingleLine().NoWrap()
	})
}

// weekMemoryCard is the memory side of the week: where retention stands,
// which words are at risk, and the words worth touching first.
func (a *App) weekMemoryCard(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	box := card(c, tk).Padding(16).Gap(10)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			weekCardTitle(c, tk, "记忆与复习", lucide.Sparkles())
			ui.Spacer(c).Grow(1)
			text(c, "今天到期 "+itoa(r.Due)+" 个 · 已认识 "+itoa(r.Known)+" 个",
				design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap().Shrink(0)
		})

		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(14).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				ui.Row(c).AlignItems(ui.End).Gap(4).Children(func() {
					text(c, itoa(int(math.Round(float64(r.Retention)*100))), 30, 700, tk.Text)
					text(c, "%", design.SizeCallout, 600, tk.Muted).PaddingBottom(4)
				})
				text(c, "平均保持率 · 目标 90%", design.SizeMicro, 400, tk.Faint)
			})
			ui.Spacer(c).Grow(1)
			ui.Column(c).AlignItems(ui.End).Gap(5).Children(func() {
				status, col := "保持良好", tk.Success
				switch {
				case r.Retention < 0.75:
					status, col = "需要加固", tk.Error
				case r.Retention < design.TargetRetention:
					status, col = "略低于目标", tk.Warm
				}
				if r.Known == 0 {
					status, col = "还没有词", tk.Faint
				}
				chip(c, tk, status, nil, col, withAlpha(col, 0.12))
				ui.Row(c).Gap(6).Children(func() {
					chip(c, tk, "稳固 "+itoa(r.Solid), nil, tk.Success, tk.SuccessTint)
					chip(c, tk, "松动 "+itoa(r.Slipping), nil, tk.Warm, tk.WarmTint)
					chip(c, tk, "危险 "+itoa(r.AtRisk), nil, tk.Error, tk.ErrorTint)
				})
			})
		})

		if len(r.Weakest) > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				text(c, "先复习", design.SizeMicro, 500, tk.Faint).PaddingTop(5).Shrink(0)
				ui.Row(c).Grow(1).Basis(0).Wrap().Gap(6).Children(func() {
					for _, id := range r.Weakest {
						if len(r.Weakest) > 4 && id == r.Weakest[4] {
							break
						}
						w := domain.MustWord(id)
						label := w.EN
						if g := firstGloss(w.ZH); g != "" {
							label += " " + g
						}
						chip(c, tk, label, nil, tk.Muted, tk.Well)
					}
				})
			})
		}
		if len(r.WeakWords) > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				text(c, "打字常错", design.SizeMicro, 500, tk.Faint).PaddingTop(5).Shrink(0)
				ui.Row(c).Grow(1).Basis(0).Wrap().Gap(6).Children(func() {
					for _, w := range r.WeakWords {
						chip(c, tk, w.Word+" ×"+itoa(w.Errors), nil, tk.Warm, tk.WarmTint)
					}
				})
			})
		}
		note := "按记忆曲线稳定复习，保持率会回到 90% 附近。"
		if r.AtRisk > 0 {
			note = "有 " + itoa(r.AtRisk) + " 个词已经松动到危险区：先复习它们，再学新词。"
		} else if r.Known > 0 && r.Retention >= design.TargetRetention {
			note = "记忆整体在目标线上方，可以放心安排新词，也别忘了按时回收旧词。"
		}
		text(c, note, design.SizeCaption, 400, tk.Muted)
	})
}

// weekMark is one line of the week's highlights.
type weekMark struct {
	text string
	col  ui.Color
}

// weekHighlights picks the week's differences worth naming: records and
// jumps over last week first, then the ordinary facts that only exist
// because every app shares one record.
func weekHighlights(r domain.WeekReport) []weekMark {
	var out []weekMark
	names := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	if r.BestDayXP > 0 {
		out = append(out, weekMark{
			names[int(r.BestDay.Weekday())] + "是这周最投入的一天：" + itoa(r.BestDayXP) + " 经验",
			tkColorWarm,
		})
	}
	if r.Reviews > 0 && r.Reviews > r.PrevReviews {
		d := r.Reviews - r.PrevReviews
		txt := "比上周多答了 " + itoa(d) + " 道题"
		if r.PrevReviews == 0 {
			txt = "这周一共答了 " + itoa(r.Reviews) + " 道题"
		}
		out = append(out, weekMark{txt, tkColorSuccess})
	}
	if r.New > r.PrevNew {
		txt := "新学 " + itoa(r.New) + " 个词"
		if r.PrevNew > 0 {
			txt += "，比上周多 " + itoa(r.New-r.PrevNew) + " 个"
		}
		out = append(out, weekMark{txt, tkColorSuccess})
	}
	if r.Reviews > 0 && r.PrevReviews > 0 && r.Accuracy > r.PrevAccuracy+0.015 {
		out = append(out, weekMark{
			"正确率 " + itoa(int(math.Round(float64(r.Accuracy)*100))) + "%，比上周高 " +
				itoa(int(math.Round(float64(r.Accuracy-r.PrevAccuracy)*100))) + " 个百分点",
			tkColorSuccess,
		})
	}
	if r.TypingRuns > 0 {
		txt := "打了 " + itoa(r.TypingRuns) + " 组字，共 " + itoa(r.TypingChars) + " 个字符"
		if r.BestWPM > 0 {
			txt += "，最快 " + itoa(int(math.Round(r.BestWPM))) + " WPM"
			if r.PrevBestWPM > 0 && r.BestWPM > r.PrevBestWPM {
				txt += "（比上周快 " + itoa(int(math.Round(r.BestWPM-r.PrevBestWPM))) + "）"
			}
		}
		out = append(out, weekMark{txt, tkColorAccent})
	}
	if r.Lessons > 0 {
		out = append(out, weekMark{"学完了 " + itoa(r.Lessons) + " 课，记忆曲线又多了几个新词", tkColorSuccess})
	}
	if r.Lookups > 0 {
		out = append(out, weekMark{"查词 " + itoa(r.Lookups) + " 次，生词当场就弄懂了", tkColorAccent})
	}
	if r.Streak > 0 {
		txt := "连续学习 " + itoa(r.Streak) + " 天"
		if r.Streak >= r.BestStreak && r.BestStreak > 1 {
			txt += "，正在刷新自己的最长纪录"
		}
		out = append(out, weekMark{txt, tkColorWarm})
	}
	if r.Achievements > 0 {
		out = append(out, weekMark{"已点亮 " + itoa(r.Achievements) + "/" + itoa(r.AchievementsAll) + " 个成就", tkColorWarm})
	}
	if len(out) == 0 {
		out = append(out, weekMark{"这一周还很安静。从一课或一组打字开始，下周这里会有你的故事。", tkColorMuted})
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

// Colors for the highlight lines are resolved from the palette at draw
// time; these sentinels are only indices into that small set.
var (
	tkColorWarm    = ui.RGB(1, 0, 0)
	tkColorSuccess = ui.RGB(2, 0, 0)
	tkColorAccent  = ui.RGB(3, 0, 0)
	tkColorMuted   = ui.RGB(4, 0, 0)
)

func resolveMarkColor(c ui.Color, tk design.Palette) ui.Color {
	switch c {
	case tkColorWarm:
		return tk.Warm
	case tkColorSuccess:
		return tk.Success
	case tkColorAccent:
		return tk.Accent
	default:
		return tk.Muted
	}
}

// weekHighlightsCard is the week's story in a handful of lines.
func (a *App) weekHighlights(c *ui.Context, tk design.Palette, r domain.WeekReport) {
	box := card(c, tk).Padding(16).Gap(9)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			weekCardTitle(c, tk, "本周高光", lucide.Sparkles())
			ui.Spacer(c).Grow(1)
			text(c, "相比上周的变化", design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap().Shrink(0)
		})
		for _, m := range weekHighlights(r) {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Box(c).Size(5, 5).Radius(3).Background(resolveMarkColor(m.col, tk)).Top(6).Shrink(0)
				text(c, m.text, design.SizeCallout, 450, tk.Text).Grow(1).LineHeight(1.4)
			})
		}
	})
}

// weekPlanCard turns the week's gaps into a short, concrete plan for the
// next one: the due queue first, then the risky words, then one habit to
// nudge. It never shames; every line names something to do.
func (a *App) weekPlanCard(c *ui.Context, tk design.Palette, r domain.WeekReport, plan domain.ReviewPlan) {
	box := card(c, tk).Padding(16).Gap(9)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			weekCardTitle(c, tk, "下周这样走", lucide.Target())
			ui.Spacer(c).Grow(1)
			text(c, "按这周的数据为你排的", design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap().Shrink(0)
		})
		for i, line := range weekPlanLines(r, plan) {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				text(c, itoa(i+1), design.SizeCaption, 700, tk.Accent).Width(14).Shrink(0)
				text(c, line, design.SizeCallout, 450, tk.Text).Grow(1).LineHeight(1.4)
			})
		}
	})
}

// weekPlanLines builds the next week's plan from the record.
func weekPlanLines(r domain.WeekReport, plan domain.ReviewPlan) []string {
	var out []string
	if r.Due > 0 {
		line := "先清掉到期的 " + itoa(r.Due) + " 个词"
		if plan.Total > 0 {
			line += "：今天的一次复习约 " + itoa(plan.Total) + " 个词、" + itoa(plan.Minutes) + " 分钟"
			if plan.Rounds > 1 {
				line += "，可分成 " + itoa(plan.Rounds) + " 轮"
			}
		}
		out = append(out, line)
	}
	if r.AtRisk > 0 {
		out = append(out, "危险区还有 "+itoa(r.AtRisk)+" 个词：复习时先看它们，把保持率拉回 90% 以上")
	}
	if r.TypingRuns == 0 {
		out = append(out, "这周没碰键盘：下周打一组字，哪怕只打 5 分钟，速度也会回来")
	} else if r.BestWPM > 0 && r.PrevBestWPM > 0 && r.BestWPM < r.PrevBestWPM {
		out = append(out, "打字速度比上周慢了 "+itoa(int(math.Round(r.PrevBestWPM-r.BestWPM)))+" WPM：先放慢求准，再追速度")
	}
	if len(r.WeakWords) > 0 {
		out = append(out, "打字常错词「"+r.WeakWords[0].Word+"」：开打前先默读一遍拼写")
	}
	if r.New == 0 && r.ActiveDays > 0 {
		out = append(out, "这周只复习没学新词：下周挑一课，给词库添几个新朋友")
	} else if r.ActiveDays > 0 && r.ActiveDays < 4 {
		out = append(out, "这周来了 "+itoa(r.ActiveDays)+" 天：下周争取来 3–4 天，"+
			"连续天数会替你记住每一次坚持")
	}
	if r.Lookups == 0 && r.ActiveDays > 0 {
		out = append(out, "读到生词别跳过：顶栏放大镜可以中英互查、整句翻译")
	}
	if len(out) == 0 {
		if r.ActiveDays == 0 {
			out = append(out, "从今天开始：先学一课，再打一组字，晚上回来看这页长出的第一根柱子")
		} else {
			out = append(out, "节奏已经很稳：按记忆曲线复习到期词，再按计划学新课，保持住就好")
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}
