package views

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// words is every word the learner has met, as a shelf to walk along: search
// it, filter it by how well it is held, open a word to see its whole record,
// and start a second sitting from any row.

func (a *App) wordsPage(c *ui.Context, tk design.Palette) {
	now := time.Now()
	all := a.Prog.Learned(now)

	// The page scrolls as one sheet, with the scrollbar at the window's
	// edge: a list that scrolls inside a card puts the bar in the middle
	// of the page, and a header that never moves shrinks the part that
	// does.
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.wordsScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(820).PaddingX(24).
			PaddingTop(20).PaddingBottom(64).Gap(16).AlignSelf(ui.Center).Children(func() {
			hold := 0
			if n := len(all); n > 0 {
				hold = int(math.Round(float64(a.Prog.AverageRetrievability(now)) * 100))
			}

			ui.Column(c).Gap(4).Children(func() {
				sketchPageTitle(c, tk, "学过的词", sketchLeaf, 30, 30, 6)
				if len(all) == 0 {
					text(c, "学完第一课，这里会慢慢长成你的词库。", design.SizeCallout, 400, tk.Muted)
				} else {
					text(c, itoa(len(all))+" 个词 · 平均记忆保持 "+itoa(hold)+"%",
						design.SizeCallout, 400, tk.Muted)
				}
			})

			if len(all) == 0 {
				a.wordsEmpty(c, tk)
				return
			}

			// Search and the one action of the page. The action reviews what
			// the filters are showing, so the button and the list agree about
			// how many words "these" are.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				// The field carries its own clear button and a spring caret.
				a.searchField(c, tk, &a.wordsQuery, "搜索单词或中文", "搜索学过的词", 36, 11, false, false)
			})

			a.wordsFilters(c, tk, now, all)

			filtered := a.wordsFiltered(now, all)
			if len(filtered) == 0 {
				ui.Box(c).FillWidth().Padding(28).Center().Children(func() {
					text(c, "这一组里还没有词", design.SizeCallout, 400, tk.Faint)
				})
				return
			}

			// How many one sitting takes on is a choice, not a number the
			// button decides alone: it is shown here, beside the button it
			// changes, so the two never disagree.
			a.reviewBatchRow(c, tk, filtered)

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				text(c, itoa(len(filtered))+" 个", design.SizeCaption, 600, tk.Muted)
				ui.Spacer(c).Grow(1)
				batch := min(len(filtered), a.reviewBatchSize())
				if _, clicked := primaryAt(c, tk, "复习这 "+itoa(batch)+" 个", true, 36); clicked {
					// Weakest first, which is the order the list is in.
					a.startPractice(filtered[:batch], "复习单词")
				}
			})

			// The whole shelf on the page, so the page is what scrolls.
			// A very long shelf is cut with a note rather than drawn in
			// full: thousands of rows a frame is a page that stutters, and
			// the filters are the way to reach the rest.
			const shown = 240
			lrad := float32(design.RadiusCard)
			if tk.Sketch {
				lrad = 15
			}
			list := ui.Column(c).FillWidth().
				Radius(lrad).Background(tk.Surface).Border(1, tk.Border)
			if tk.Sketch {
				list.ClipInset(0, 0, 0, 0, lrad)
			} else {
				list.ClipInset(1, 1, 1, 1, lrad)
			}
			list = skFrameOver(list, tk, 15)
			list.Children(func() {
				for i, id := range filtered {
					if i >= shown {
						text(c, "还有 "+itoa(len(filtered)-shown)+" 个词，用搜索或上面的筛选缩小范围",
							design.SizeCaption, 400, tk.Faint).Padding(14)
						break
					}
					a.wordRow(c, tk, id, now, i > 0)
				}
			})
		})
	})
}

// openWords is the one way into the shelf from elsewhere: it clears the last
// search and filter so the destination always matches the door that was
// pressed, then opens the page.
func (a *App) openWords(filter int) {
	a.wordsFilter = filter
	a.wordsQuery = ""
	a.wordsOpen = ""
	a.wordsAt = ui.ListState{}
	a.goTo(ScreenWords)
}

// wordsFiltered applies the query and the bucket to the learned list. It is
// the single definition of "these words", shared by the list, the count and
// the button.
func (a *App) wordsFiltered(now time.Time, all []string) []string {
	q := strings.ToLower(strings.TrimSpace(a.wordsQuery))
	out := make([]string, 0, len(all))
	for _, id := range all {
		cw := a.Prog.Card(id)
		if a.wordsFilter >= 1 && a.wordsFilter <= 4 && cw.Stage(now) != a.wordsFilter-1 {
			continue
		}
		if a.wordsFilter == 5 {
			if over, _ := cw.Overdue(now); !over {
				continue
			}
		}
		if q != "" {
			w := domain.MustWord(id)
			if !strings.Contains(w.EN, q) && !strings.Contains(strings.ToLower(w.ZH), q) {
				continue
			}
		}
		out = append(out, id)
	}
	return out
}

// wordsFilters is the row of buckets, each carrying its count so the row is
// also a summary of the shelf.
func (a *App) wordsFilters(c *ui.Context, tk design.Palette, now time.Time, all []string) {
	stages := a.Prog.StageCounts(now)
	late := 0
	for _, id := range all {
		if over, _ := a.Prog.Card(id).Overdue(now); over {
			late++
		}
	}

	type bucket struct {
		name  string
		count int
	}
	buckets := []bucket{
		{"全部", len(all)},
		{domain.StageNames[0], stages[0]},
		{domain.StageNames[1], stages[1]},
		{domain.StageNames[2], stages[2]},
		{domain.StageNames[3], stages[3]},
		{"到期", late},
	}

	// One row, not two: the buckets are a set, and a set read in a single
	// scan is a summary. The four stage buckets carry their fixed colours
	// everywhere, so the row matches the bar and the list.
	ui.Row(c).FillWidth().Gap(6).Children(func() {
		for i, b := range buckets {
			active := a.wordsFilter == i
			ch := tap(c).Height(30).PaddingX(11).Radius(9).Row().AlignItems(ui.Center).Gap(6)
			bg := tk.Well
			if active {
				bg = tk.Ink
			} else if ch.Hovered() {
				bg = tk.Raised
			}
			if !active && i >= 1 && i <= 4 {
				// A weak tint of the stage colour, so the row reads as
				// four states before any label is read.
				bg = design.StageTint(tk.Dark, i-1)
			}
			ch.Background(ch.AnimateColor("bg", bg, design.Cross))
			if tk.Sketch {
				if active {
					ch.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
					skOutline(ch, 8, withAlpha(tk.Ink, 0.82), 1.55, skSeed(b.name)+3.1)
				} else {
					col := withAlpha(tk.Ink, 0.32)
					if i >= 1 && i <= 4 {
						col = withAlpha(design.StageColor(tk.Dark, i-1), 0.55)
					}
					skOutline(ch, 8, col, 1.3, skSeed(b.name)+3.1)
				}
			}
			ch.Children(func() {
				stage := i - 1
				if i >= 1 && i <= 4 {
					ui.Box(c).Size(7, 7).Radius(4).Background(design.StageColor(tk.Dark, stage))
				}
				nameCol := tk.Text
				numCol := tk.Muted
				if i == 5 {
					numCol = tk.Warm
				}
				if active {
					nameCol, numCol = tk.InkText, tk.InkText
				}
				text(c, b.name, design.SizeCaption, 500, ch.AnimateColor("fg", nameCol, design.Cross))
				// A zero is a fact worth showing: it says this stage is
				// empty, which an absent number does not.
				if b.count > 0 || (i >= 1 && i <= 4) {
					text(c, itoa(b.count), design.SizeMicro, 700,
						ch.AnimateColor("n", numCol, design.Cross))
				}
			})
			if ch.Clicked() {
				a.wordsFilter = i
				a.wordsAt = ui.ListState{}
				a.wordsOpen = ""
			}
		}
	})
}

// wordRow is one word on the shelf. The summary is the question a learner
// asks while scanning — how well is this held, and when is it back — and
// opening it answers the rest.
func (a *App) wordRow(c *ui.Context, tk design.Palette, id string, now time.Time, divider bool) {
	w := domain.MustWord(id)
	cw := a.Prog.Card(id)
	open := a.wordsOpen == id

	// The row keeps its word as its name, so a shelf that is rebuilt on every
	// frame keeps the measurements it already made instead of laying out two
	// hundred rows again to show the same twelve.
	row := ui.Column(c).Key(id).FillWidth()
	if divider {
		if tk.Sketch {
			// Drawn over the rows rather than as a border under them, so a
			// hovered row's fill never paints the separator away.
			row.DrawOver(func(p *ui.Painter, r ui.Rect) {
				skLineStroke(p, r.X+2, r.Y+0.5, r.X+r.W-2, r.Y+0.5, 0.7, skSeed(id)+9.3, 1.1,
					skOpaque(tk.Surface, tk.Ink, 0.20))
			})
		} else {
			row.BorderWidth(1, 0, 0, 0).BorderColor(tk.Border)
		}
	}

	row.Children(func() {
		summary := tap(c).FillWidth().Padding(12, 14).Row().AlignItems(ui.Center).Gap(14)
		bg := ui.Transparent
		if summary.Hovered() {
			bg = tk.Raised
		}
		summary.Background(summary.AnimateColor("bg", bg, design.Cross))
		summary.Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, w.EN, design.SizeBody, 600, tk.Text)
					if w.IPA != "" {
						text(c, w.IPA, design.SizeMicro, 400, tk.Faint)
					}
					if w.POS != "" {
						text(c, w.POS, design.SizeMicro, 400, tk.Faint)
					}
				})
				text(c, w.Gloss(), design.SizeCaption, 400, tk.Muted).SingleLine().Ellipsis("…")
			})

			stage := cw.Stage(now)
			chip(c, tk, domain.StageNames[stage], nil,
				design.StageColor(tk.Dark, stage), design.StageTint(tk.Dark, stage))

			due := "今天到期"
			if over, by := cw.Overdue(now); over {
				if by > 24*time.Hour {
					due = itoa(int(by.Hours()/24)) + " 天前"
				} else {
					due = "已到期"
				}
			} else if cw.Due > 0 {
				due = time.Unix(cw.Due, 0).Format("1月2日")
			}
			ui.Box(c).Width(56).Children(func() {
				text(c, due, design.SizeMicro, 500, tk.Faint).SingleLine().NoWrap()
			})

			s := cw.Strength()
			th := float32(4)
			if tk.Sketch {
				th = 6
			}
			track := ui.Box(c).Width(48).Height(th).Radius(th / 2).Background(tk.Well)
			if tk.Sketch {
				track = skBarTrack(track, tk, 3, skSeed(id)+5.7)
			}
			track.Children(func() {
				fill := ui.Box(c).Height(th).Radius(th / 2).Width(max(2, 48*s)).
					Background(design.StageColor(tk.Dark, stage))
				if tk.Sketch {
					fill = skBarFill(fill, tk, 3, 3.9)
				}
				_ = fill
			})

			if open {
				ui.Icon(c, lucide.ChevronDown()).FontSize(13).TextColor(tk.Faint)
			} else {
				ui.Icon(c, lucide.ChevronRight()).FontSize(13).TextColor(tk.Faint)
			}
		})
		if summary.Clicked() {
			if open {
				a.wordsOpen = ""
			} else {
				a.wordsOpen = id
			}
		}

		if open {
			a.wordDetails(c, tk, w, cw, now)
		}
	})
}

// wordDetails is the whole record of one word: the sentence it lives in, the
// schedule, and the two things a learner wants from here — hear it, or study
// it again now.
func (a *App) wordDetails(c *ui.Context, tk design.Palette, w domain.Word, cw domain.Card, now time.Time) {
	ui.Column(c).FillWidth().Padding(4, 14, 14, 14).Gap(10).Children(func() {
		if w.Example != "" {
			box := ui.Column(c).Gap(3).Padding(10, 12).Radius(10).Background(tk.Well)
			box = skBox(box, tk, 10, skSeed("wbox:"+w.EN))
			box.Children(func() {
				a.englishLine(c, tk, w.Example, design.SizeCallout, 400, tk.Text, "words:"+w.EN)
				if w.ExampleZH != "" {
					text(c, w.ExampleZH, design.SizeCaption, 400, tk.Muted)
				}
			})
		}

		// The schedule in the words a learner thinks in, not the numbers
		// the model stores.
		next := "还没安排"
		if cw.Due > 0 {
			next = time.Unix(cw.Due, 0).Format("1 月 2 日 15:04")
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			chip(c, tk, "复习 "+itoa(cw.Reps)+" 次", nil, tk.Muted, tk.Well)
			chip(c, tk, "稳定 "+itoa(int(math.Round(cw.Stability)))+" 天", nil, tk.Muted, tk.Well)
			chip(c, tk, "保持 "+itoa(int(math.Round(float64(cw.RetrievabilityAt(now))*100)))+"%",
				nil, tk.Muted, tk.Well)
			chip(c, tk, "下次 "+next, nil, tk.Faint, tk.Well)
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if _, clicked := tagButton(c, tk, "say-"+w.EN, "朗读", lucide.Volume2()); clicked {
				a.say(w.EN)
			}
			if _, clicked := tagButton(c, tk, "known-"+w.EN, "我已认识", lucide.Check()); clicked {
				a.Prog.KnowWord(w.EN, now)
				a.save()
				a.noteNow("已认识 · 三个月后再见")
			}
			ui.Spacer(c).Grow(1)
			if _, clicked := tagButton(c, tk, "again-"+w.EN, "再学一次", lucide.ChevronRight()); clicked {
				a.startPractice([]string{w.EN}, "复习单词")
			}
		})
		if a.note != "" && time.Since(a.noteAt) < 2200*time.Millisecond {
			line := ui.Row(c).Gap(6).AlignItems(ui.Center)
			design.RiseIn(c, line)
			line.Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Success)
				text(c, a.note, design.SizeMicro, 500, tk.Success)
			})
		}
	})
}

// wordsEmpty is the shelf before it has anything on it. It points at the
// first lesson rather than at a blank list.
func (a *App) wordsEmpty(c *ui.Context, tk design.Palette) {
	box := card(c, tk).Padding(28).Gap(10).AlignItems(ui.Center)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Icon(c, lucide.Sparkles()).FontSize(26).TextColor(tk.Faint)
		text(c, "还没有学过的词", design.SizeHeadline, 700, tk.Text)
		text(c, "先从第一课开始，学过的词会在这里按记忆状态排好。",
			design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
		if _, clicked := primary(c, tk, "去学习", true); clicked {
			a.goHome()
		}
	})
}
