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
				text(c, "复习", design.SizeTitle, 700, tk.Text)
				text(c, "按记忆曲线到期，越久没见越先出现。", design.SizeCallout, 400, tk.Muted)
			})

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
						// A sitting is capped at twenty: a wall of a
						// hundred due words is a reason to close the
						// window, and twenty is a reason to sit down.
						// The page says which it is, so the button and
						// the count agree.
						batch := min(total, reviewBatch)
						line := "这一次先复习 " + itoa(batch) + " 个，大约 " + itoa(max(1, batch*2/3)) + " 分钟"
						if total > batch {
							line += "；剩下的留在后面"
						}
						text(c, line, design.SizeCallout, 400, tk.Muted)
					})
					btn, clicked := primary(c, tk, "开始复习", true)
					btn.Width(150)
					if clicked {
						a.startReview()
					}
				})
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
				a.bigStat(c, tk, itoa(a.Prog.Streak), "连续天数")
				a.bigStat(c, tk, itoa(a.Prog.KnownCount()), "学过的词")
				a.bigStat(c, tk, itoa(a.Prog.TotalReviews()), "复习次数")
				// No answers yet is not zero percent right: leave the
				// slot empty until there is something to measure.
				acc := "—"
				if reviews := a.Prog.TotalReviews(); reviews > 0 {
					acc = itoa(int(math.Round(float64(a.Prog.Accuracy()*100)))) + "%"
				}
				a.bigStat(c, tk, acc, "正确率")
			})

			a.heatmap(c, tk, now)
			a.mastery(c, tk, now)
		})
	})
}

func (a *App) bigStat(c *ui.Context, tk design.Palette, value, label string) {
	ui.Column(c).Grow(1).Basis(0).Padding(16).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Gap(2).Children(func() {
		text(c, value, 26, 700, tk.Text)
		text(c, label, design.SizeCaption, 400, tk.Faint)
	})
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
	buckets := [4]int{}
	for _, c := range a.Prog.Cards {
		if c.State == domain.StateNew {
			continue
		}
		switch {
		case c.RetrievabilityAt(now) < 0.6:
			buckets[0]++
		case c.Reps < 3:
			buckets[1]++
		case c.Stability < 14:
			buckets[2]++
		default:
			buckets[3]++
		}
	}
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
			text(c, "共 "+itoa(total)+" 个", design.SizeMicro, 400, tk.Faint)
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
				// The ramp runs from ghost to solid as the memory
				// settles, so the strongest quarter of the vocabulary is
				// the one the eye lands on. The weakest is the lightest
				// because it is the least held, not the least important.
				switch i {
				case 0:
					seg.Background(tk.Text).Opacity(0.16)
				case 1:
					seg.Background(tk.Text).Opacity(0.38)
				case 2:
					seg.Background(tk.Text).Opacity(0.62)
				default:
					seg.Background(tk.Text)
				}
			}
		})
		ui.Row(c).FillWidth().Gap(16).Children(func() {
			labels := []string{"待加固", "初识", "熟练", "稳固"}
			for i, name := range labels {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					dot := ui.Box(c).Size(8, 8).Radius(4).Background(tk.Text)
					switch i {
					case 0:
						dot.Opacity(0.16)
					case 1:
						dot.Opacity(0.38)
					case 2:
						dot.Opacity(0.62)
					}
					text(c, name+" "+itoa(buckets[i]), design.SizeMicro, 500, tk.Faint)
				})
			}
		})
	})
}
