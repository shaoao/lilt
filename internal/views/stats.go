package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// review is where the schedule shows its work: what is due, why, and how
// well it is held.

func (a *App) review(c *ui.Context, tk design.Palette) {
	now := time.Now()
	// The page counts every item that is due, and lists the most overdue
	// sixty. Counting the listed ones would make the page and the badge in
	// the top bar disagree about the same fact.
	total := a.Prog.DueCount(now)
	due := a.Prog.DueIDs(now, 60)

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.reviewScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						text(c, "复习", design.SizeTitle, 700, tk.Text)
						text(c, "按记忆曲线到期，越久没见越先出现。", design.SizeCallout, 400, tk.Muted)
					})
					if _, clicked := tagButton(c, tk, "reviewwords", "学过的词", lucide.ChevronRight()); clicked {
						a.openWords(0)
					}
				})
			})

			// The shape of the coming two weeks, before the queue: a
			// learner who sees the wave coming can plan around it.
			a.forecast(c, tk, now)

			if total == 0 {
				a.reviewEmpty(c, tk, now)
				return
			}

			head := card(c, tk).Padding(20).Gap(16)
			design.RiseIn(c, head)
			head.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						text(c, itoa(total)+" 个词到期", design.SizeHeadline, 700, tk.Text)
						// How many this sitting takes on is the learner's
						// choice. The smart queue also brings a few weak
						// words forward, so the count is the queue's real
						// length rather than only what is due.
						batch := len(a.Prog.SmartReviewIDs(now, a.reviewBatchSize()))
						line := "这一次复习 " + itoa(batch) + " 个，大约 " + itoa(max(1, batch*2/3)) + " 分钟"
						if batch > total {
							line += "（其中 " + itoa(batch-total) + " 个提前带上）"
						} else if total > batch {
							line += "；剩下的留在后面"
						}
						text(c, line, design.SizeCallout, 400, tk.Muted)
						late, today, later := a.Prog.DueBuckets(now)
						ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingTop(4).Children(func() {
							if late > 0 {
								chip(c, tk, "逾期 "+itoa(late), nil, tk.Warm, tk.Well)
							}
							if today > 0 {
								chip(c, tk, "今天 "+itoa(today), nil, tk.Muted, tk.Well)
							}
							if later > 0 {
								chip(c, tk, "未到期 "+itoa(later), nil, tk.Muted, tk.Well)
							}
							hold := int(math.Round(float64(a.Prog.AverageRetrievability(now)) * 100))
							chip(c, tk, "平均保持 "+itoa(hold)+"%", nil, tk.Muted, tk.Well)
						})
					})
					btn, clicked := primaryAt(c, tk, "开始复习", true, 44)
					btn.Width(150)
					if clicked {
						a.startReview()
					}
				})
				a.reviewBatchRow(c, tk)
			})

			list := card(c, tk).Padding(8)
			design.RiseIn(c, list)
			list.Children(func() {
				for i, id := range due {
					if i >= 12 {
						text(c, "其余 "+itoa(len(due)-12)+" 个词在开始后依次出现",
							design.SizeCaption, 400, tk.Faint).Padding(12)
						break
					}
					a.dueRow(c, tk, id, now, i > 0)
				}
			})
		})
	})
}

// reviewBatchRow is the size of a sitting, chosen rather than fixed. It
// sits under the start button because it changes what that button will do.
func (a *App) reviewBatchRow(c *ui.Context, tk design.Palette) {
	options := []int{10, 20, 30, 50, 1000}
	labels := []string{"10", "20", "30", "50", "全部"}
	cur := 1
	for i, n := range options {
		if n == a.Prog.Settings.ReviewBatch {
			cur = i
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		text(c, "一次复习", design.SizeCaption, 500, tk.Faint)
		chosen, picked := choiceRow(c, tk, "rbatch", labels, cur)
		if picked {
			a.Prog.Settings.ReviewBatch = options[chosen]
			a.save()
		}
	})
	text(c, "按遗忘风险挑选：越久没见、越不牢的词越先出现。",
		design.SizeMicro, 400, tk.Faint)
}

// forecast is the memory curve made visible: how many words come back on
// each of the next fourteen days. It is not a chart for its own sake; it is
// the answer to "is this a wave I can sit through, or a mountain?"
//
// It is drawn as a curve rather than a row of bars because the thing being
// shown is a shape: the load rises and falls. Bars turn that shape into a
// barcode, and a learner reads a barcode one day at a time.
func (a *App) forecast(c *ui.Context, tk design.Palette, now time.Time) {
	const days = 14
	counts := a.Prog.Forecast(now, days)
	peak := 1
	total := 0
	for _, n := range counts {
		peak = max(peak, n)
		total += n
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	box := card(c, tk).Padding(18).Gap(10)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "记忆曲线", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "未来两周 · 共 "+itoa(total)+" 次复习", design.SizeMicro, 400, tk.Faint)
		})

		chart := ui.Box(c).FillWidth().Height(128)
		chart.Draw(func(p *ui.Painter, r ui.Rect) {
			drawForecast(p, r, counts, peak, tk)
		})
		chart.Children(func() {
			// One strip a day, laid over the curve. The strip is what the
			// pointer can find, and what names the day it is standing on.
			strips := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
			strips.Children(func() {
				for i, n := range counts {
					col := ui.Row(c).Grow(1).Basis(0).OnClick(func() {}).Cursor(ui.CursorPointer)
					if col.Hovered() {
						col.Background(ui.RGBA(120, 120, 128, 0.10)).Radius(6)
					}
					day := today.AddDate(0, 0, i)
					when := day.Format("1月2日")
					if i == 0 {
						when = "今天"
					}
					smallTip(c, tk, col, when+" · "+itoa(n)+" 个词")
				}
			})
		})

		ui.Row(c).FillWidth().Children(func() {
			text(c, "今天", design.SizeMicro, 500, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "+7 天", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
			text(c, today.AddDate(0, 0, days-1).Format("1月2日"), design.SizeMicro, 400, tk.Faint)
		})
		if total == 0 {
			text(c, "两周内没有安排。学几课，这条曲线就会长出来。",
				design.SizeCaption, 400, tk.Faint)
		}
	})
}

// drawForecast paints the curve, its area and its points. Everything is
// placed in the painter's box, so the chart resizes with the card.
func drawForecast(p *ui.Painter, r ui.Rect, counts []int, peak int, tk design.Palette) {
	if r.W <= 0 || r.H <= 0 || len(counts) < 2 {
		return
	}
	const padTop, padBottom, padX = 10.0, 8.0, 6.0
	w := r.W - padX*2
	h := r.H - padTop - padBottom
	if w <= 0 || h <= 0 {
		return
	}

	// Three quiet rules: enough to read height, not enough to look like a
	// spreadsheet.
	for i := 0; i <= 3; i++ {
		y := r.Y + padTop + h*float32(i)/3
		p.Line(r.X+padX, y, r.X+padX+w, y, 1, tk.Border)
	}

	pts := make([][2]float32, len(counts))
	for i, n := range counts {
		x := r.X + padX + w*float32(i)/float32(len(counts)-1)
		y := r.Y + padTop + h*(1-float32(n)/float32(peak))
		pts[i] = [2]float32{x, y}
	}

	curve := smoothLine(pts)
	area := (&ui.Path{}).MoveTo(pts[0][0], r.Y+padTop+h)
	for _, q := range sampledCurve(pts) {
		area.LineTo(q[0], q[1])
	}
	area.LineTo(pts[len(pts)-1][0], r.Y+padTop+h).Close()
	accent := tk.Ink
	p.FillPathGradient(area, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.RGBA(accent.R, accent.G, accent.B, 0.20), At: 0},
			{Color: ui.RGBA(accent.R, accent.G, accent.B, 0.01), At: 1},
		},
	})
	p.StrokePath(curve, 2.2, tk.Ink)

	// The points are what a learner rests the pointer on; today's is warm,
	// because it is the one day that can still be acted on.
	for i, q := range pts {
		dot := circlePath(q[0], q[1], 3.4)
		col := tk.Surface
		if i == 0 {
			col = tk.Warm
		}
		p.FillPath(dot, col)
		p.StrokePath(circlePath(q[0], q[1], 3.4), 1.6, tk.Ink)
	}
}

// sampledCurve is the smooth line as points, for filling the area under it.
func sampledCurve(pts [][2]float32) [][2]float32 {
	if len(pts) < 2 {
		return pts
	}
	out := make([][2]float32, 0, len(pts)*12)
	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[max(i-1, 0)]
		p1, p2 := pts[i], pts[i+1]
		p3 := pts[min(i+2, len(pts)-1)]
		for step := 0; step < 12; step++ {
			t := float32(step) / 12
			t2, t3 := t*t, t*t*t
			x := 0.5 * (2*p1[0] + (-p0[0]+p2[0])*t + (2*p0[0]-5*p1[0]+4*p2[0]-p3[0])*t2 + (-p0[0]+3*p1[0]-3*p2[0]+p3[0])*t3)
			y := 0.5 * (2*p1[1] + (-p0[1]+p2[1])*t + (2*p0[1]-5*p1[1]+4*p2[1]-p3[1])*t2 + (-p0[1]+3*p1[1]-3*p2[1]+p3[1])*t3)
			out = append(out, [2]float32{x, y})
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}

// smoothLine turns the sampled points into a path.
func smoothLine(pts [][2]float32) *ui.Path {
	sampled := sampledCurve(pts)
	if len(sampled) == 0 {
		return &ui.Path{}
	}
	path := (&ui.Path{}).MoveTo(sampled[0][0], sampled[0][1])
	for _, q := range sampled[1:] {
		path.LineTo(q[0], q[1])
	}
	return path
}

// circlePath is a dot for a chart point.
func circlePath(cx, cy, r float32) *ui.Path {
	path := &ui.Path{}
	const steps = 16
	for i := 0; i <= steps; i++ {
		a := float32(i) / steps * 2 * math.Pi
		x, y := cx+r*float32(math.Cos(float64(a))), cy+r*float32(math.Sin(float64(a)))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path.Close()
}

// dueRow is one word waiting for review, with how well it is held and how
// long it has been.
func (a *App) dueRow(c *ui.Context, tk design.Palette, id string, now time.Time, divider bool) {
	w := domain.MustWord(id)
	card := a.Prog.Card(id)
	over, by := card.Overdue(now)

	row := ui.Row(c).FillWidth().Padding(12).Gap(12).AlignItems(ui.Center)
	if divider {
		row.BorderWidth(1, 0, 0, 0).BorderColor(tk.Border)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				text(c, w.EN, design.SizeBody, 600, tk.Text)
				text(c, w.IPA, design.SizeCaption, 400, tk.Faint)
			})
			text(c, w.ZH, design.SizeCaption, 400, tk.Muted)
		})

		// How overdue, in the unit a learner thinks in.
		label := "今天"
		if by > 24*time.Hour {
			label = itoa(int(by.Hours()/24)) + " 天前"
		}
		if !over {
			label = "未到期"
		}
		text(c, label, design.SizeCaption, 500, tk.Faint)

		// And how well it is held, as a bar from nothing to settled.
		s := card.Strength()
		track := ui.Box(c).Width(56).Height(4).Radius(2).Background(tk.Well)
		track.Children(func() {
			ui.Box(c).Height(4).Radius(2).Width(max(2, 56*s)).Background(tk.Ink)
		})
	})
}

// reviewEmpty is what a learner sees when nothing is due, which is a good
// thing and should read as one.
func (a *App) reviewEmpty(c *ui.Context, tk design.Palette, now time.Time) {
	fresh := a.Prog.KnownCount() == 0
	box := card(c, tk).Padding(28).Gap(10).AlignItems(ui.Center)
	design.RiseIn(c, box)
	box.Children(func() {
		if fresh {
			// Nothing has been learned yet: the quiet tick would be a
			// lie about a queue that has never had a word in it.
			ui.Icon(c, lucide.Sparkles()).FontSize(26).TextColor(tk.Faint)
			text(c, "还没有要复习的词", design.SizeHeadline, 700, tk.Text)
			text(c, "学完第一课，这个词会按记忆曲线自己回来找你。",
				design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
		} else {
			ui.Icon(c, lucide.Check()).FontSize(26).TextColor(tk.Success)
			text(c, "今天没有到期的词", design.SizeHeadline, 700, tk.Text)
			text(c, "记忆还在，让它们再睡一会儿。新学几课，或者明天再来。",
				design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
		}
		if b, ok := primary(c, tk, "去学习", true); ok {
			_ = b
			a.goHome()
		}
		// The next one back, so the page is not a dead end.
		if at, word, ok := a.nextDue(now); ok {
			text(c, "下一个："+word+" · "+at.Format("1 月 2 日 15:04"),
				design.SizeCaption, 400, tk.Faint)
		}
	})
}

// nextDue finds the soonest item that is not yet due.
func (a *App) nextDue(now time.Time) (time.Time, string, bool) {
	var best time.Time
	var word string
	for id, c := range a.Prog.Cards {
		if c.State == domain.StateNew || c.Due == 0 {
			continue
		}
		at := time.Unix(c.Due, 0)
		if !at.After(now) {
			continue
		}
		if best.IsZero() || at.Before(best) {
			best, word = at, id
		}
	}
	return best, word, !best.IsZero()
}

// stats is the record: a year of days, and what the words have become.

func (a *App) stats(c *ui.Context, tk design.Palette) {
	now := time.Now()
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.statsScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(820).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "统计", design.SizeTitle, 700, tk.Text)
				text(c, "学习的形状，不是分数。", design.SizeCallout, 400, tk.Muted)
			})

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.bigStat(c, tk, itoa(a.Prog.Streak), "连续天数", nil)
				// The count and the page it opens must agree, so both come
				// from the same learned list rather than from two tallies.
				a.bigStat(c, tk, itoa(len(a.Prog.Learned(now))), "学过的词", func() {
					a.openWords(0)
				})
				a.bigStat(c, tk, itoa(a.Prog.TotalReviews()), "复习次数", nil)
				// No answers yet is not zero percent right: leave the
				// slot empty until there is something to measure.
				acc := "—"
				if reviews := a.Prog.TotalReviews(); reviews > 0 {
					acc = itoa(int(math.Round(float64(a.Prog.Accuracy()*100)))) + "%"
				}
				a.bigStat(c, tk, acc, "正确率", nil)
			})

			a.heatmap(c, tk, now)
			// Overview first, then the one thing on this page that is a
			// to-do: what the vocabulary looks like, then what to shore up.
			a.mastery(c, tk, now)
		})
	})
}

// bigStat is one number on the record. With a door, it is a tap: the
// number is not the point, the words behind it are.
func (a *App) bigStat(c *ui.Context, tk design.Palette, value, label string, open func()) {
	// A column, not a tap row: the label belongs under the number, and a
	// row would put it beside the chevron and break it across lines.
	box := ui.Column(c)
	if open != nil {
		box.OnClick(func() {})
		box.Cursor(ui.CursorPointer)
	}
	box.Grow(1).Basis(0).Padding(16).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Gap(2)
	if open != nil && box.Hovered() {
		box.Background(box.AnimateColor("bg", tk.Raised, design.Cross))
		box.BorderColor(tk.BorderStrong)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, value, 26, 700, tk.Text)
			if open != nil {
				ui.Spacer(c).Grow(1)
				ui.Icon(c, lucide.ChevronRight()).FontSize(14).TextColor(tk.Faint)
			}
		})
		text(c, label, design.SizeCaption, 400, tk.Faint).SingleLine().NoWrap()
	})
	if open != nil && box.Clicked() {
		open()
	}
}

// heatmap is a quarter of days, one square a day, darker for more work. It
// is the only place in the app that shows a month at once.
func (a *App) heatmap(c *ui.Context, tk design.Palette, now time.Time) {
	const weeks = 18
	box := card(c, tk).Padding(18).Gap(12)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "最近 18 周", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "颜色越深，那天答得越多", design.SizeMicro, 400, tk.Faint)
		})

		// Align the first column to the start of its week, so the grid is
		// read as weeks down a column, as a calendar is.
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		start := today.AddDate(0, 0, -((weeks - 1) * 7))
		start = start.AddDate(0, 0, -int(start.Weekday()))

		ui.Column(c).AlignSelf(ui.Center).Children(func() {
			// The month names sit above the columns they open, sparse
			// enough to stay quiet: only a column that starts a month is
			// named.
			ui.Row(c).Gap(4).Children(func() {
				for w := 0; w < weeks; w++ {
					day := start.AddDate(0, 0, w*7)
					label := ""
					if day.Day() <= 7 {
						label = monthName(day.Month())
					}
					ui.Box(c).Width(18).Children(func() {
						text(c, label, 10, 500, tk.Faint).SingleLine().NoWrap()
					})
				}
			})
			ui.Row(c).Gap(4).Children(func() {
				for w := 0; w < weeks; w++ {
					ui.Column(c).Gap(4).Children(func() {
						for d := 0; d < 7; d++ {
							day := start.AddDate(0, 0, w*7+d)
							n := a.Prog.Day(domain.DayKey(day)).Reviews
							cell := ui.Box(c).Size(18, 18).Radius(5).Background(tk.Well)
							switch {
							case day.After(today):
								cell.Background(ui.Transparent)
							case n >= 20:
								cell.Background(tk.Text)
							case n >= 8:
								cell.Background(tk.Text).Opacity(0.62)
							case n >= 3:
								cell.Background(tk.Text).Opacity(0.34)
							case n >= 1:
								cell.Background(tk.Text).Opacity(0.16)
							}
						}
					})
				}
			})
		})
	})
}

func monthName(m time.Month) string {
	return [...]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}[m-1]
}

// mastery shows the vocabulary as four buckets, because the shape of what
// is known matters more than the count.
func (a *App) mastery(c *ui.Context, tk design.Palette, now time.Time) {
	buckets := a.Prog.StageCounts(now)
	total := 0
	for _, n := range buckets {
		total += n
	}

	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "词汇状态", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			if _, clicked := tagButton(c, tk, "masteryall", "查看全部", lucide.ChevronRight()); clicked {
				a.openWords(0)
			}
		})
		if total == 0 {
			text(c, "还没有学过任何词。", design.SizeCallout, 400, tk.Faint)
			return
		}
		// One bar, four segments: the proportions are the message.
		row := ui.Row(c).FillWidth().Height(12).Radius(6).Clip()
		row.Children(func() {
			for i, n := range buckets {
				if n == 0 {
					continue
				}
				seg := ui.Box(c).Height(12).WidthPercent(float32(n) / float32(total) * 100)
				// The four fixed stage colours, in order. They mean the
				// same thing on every page that shows a word's state.
				seg.Background(design.StageColor(tk.Dark, i)).Opacity(0.9)
			}
		})
		// Each name is a door to those words: the bucket is only useful
		// if a learner can step into it and work.
		ui.Row(c).FillWidth().Gap(16).Children(func() {
			for i, name := range domain.StageNames {
				d := tap(c).Row().AlignItems(ui.Center).Gap(6).Padding(4, 6).Radius(6)
				if d.Hovered() {
					d.Background(d.AnimateColor("bg", tk.Well, design.Cross))
				}
				d.Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(design.StageColor(tk.Dark, i))
					text(c, name+" "+itoa(buckets[i]), design.SizeMicro, 500, design.StageColor(tk.Dark, i))
				})
				if d.Clicked() {
					a.openWords(i + 1)
				}
			}
		})
	})
}
