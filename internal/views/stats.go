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
		ui.Column(c).FillWidth().MaxWidth(980).PaddingX(24).PaddingTop(20).PaddingBottom(64).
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
			a.reviewLoad(c, tk, now)

			if total == 0 {
				a.reviewEmpty(c, tk, now)
				return
			}

			// The top of the page is two things side by side: the sitting
			// itself on the left, the deck on the right. A learner can see
			// what is coming and start, or browse the pile first.
			deckIDs := a.Prog.SmartReviewIDs(now, 12)
			ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Stretch).Children(func() {
				left := card(c, tk).Padding(20).Gap(12).Grow(1).Basis(0)
				design.RiseIn(c, left)
				left.Children(func() {
					text(c, itoa(total)+" 个词到期", design.SizeHeadline, 700, tk.Text)
					// How many this sitting takes on is the learner's
					// choice. The smart queue also brings a few weak words
					// forward, so the count is the queue's real length
					// rather than only what is due.
					batch := len(a.Prog.SmartReviewIDs(now, a.reviewBatchSize()))
					line := "这一次复习 " + itoa(batch) + " 个，大约 " + itoa(max(1, batch*2/3)) + " 分钟"
					if batch > total {
						line += "（其中 " + itoa(batch-total) + " 个提前带上）"
					} else if total > batch {
						line += "；剩下的留在后面"
					}
					text(c, line, design.SizeCallout, 400, tk.Muted)
					late, today, later := a.Prog.DueBuckets(now)
					ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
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
					a.reviewBatchRow(c, tk, nil)
					ui.Spacer(c).Grow(1)
					btn, clicked := primary(c, tk, "开始复习", true)
					btn.FillWidth().Height(46)
					if clicked {
						a.startReview()
					}
				})

				right := ui.Column(c).Width(430).Shrink(0)
				design.RiseIn(c, right)
				right.Children(func() {
					a.deck(c, tk, deckIDs)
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

// resetDeck puts the review deck back at its first card. It is called on
// every page change, so coming back to the review page starts the little
// carousel from the beginning rather than from an old timer.
func (a *App) resetDeck() {
	a.deckIdx = 0
	a.deckLen = 0
	a.deckIDs = nil
	a.deckAt = time.Time{}
	a.deckPhase = 0
	a.deckPrevStage = 0
	a.deckPrevAt = time.Time{}
	a.deckPress, a.deckDrag = false, false
	a.deckDX, a.deckVX = 0, 0
}

// The deck is a quiet way to look at what is coming before a sitting: three
// cards in a stack, the top one readable, the two behind it giving the shape
// of a pile. It browses; it does not grade. The review itself is still the
// button.
const (
	deckCardH  = float32(288)
	deckAuto   = 3200 * time.Millisecond
	deckFly    = 380 * time.Millisecond
	deckBack   = 340 * time.Millisecond
	deckSpring = 480 * time.Millisecond
)

// deck draws the stack and runs its small loop. All motion is a pose the
// compositor runs; the page itself is built only when something changes.
func (a *App) deck(c *ui.Context, tk design.Palette, ids []string) {
	if len(ids) == 0 {
		return
	}
	// The pile is fixed for the visit. Rebuilding the list from the clock
	// on every frame could quietly change the card under the learner's
	// eyes as one more word came due.
	if a.deckIDs == nil {
		a.deckIDs = ids
		a.deckIdx = 0
	}
	ids = a.deckIDs
	if a.deckLen != len(ids) {
		a.deckIdx = min(a.deckIdx, len(ids)-1)
		a.deckLen = len(ids)
	}
	if a.deckIdx < 0 || a.deckIdx >= len(ids) {
		a.deckIdx = 0
	}
	now := time.Now()
	if a.deckAt.IsZero() {
		a.deckAt = now
	}
	// A press whose release was lost — the pointer left the window mid-drag
	// — must not leave the pile frozen half out of its place.
	if a.deckPress && now.Sub(a.deckPressAt) > 8*time.Second {
		a.deckPress, a.deckDrag = false, false
		a.deckDX, a.deckVX = 0, 0
		a.deckAt = now
		c.Invalidate()
	}

	// One card is a card, not a carousel: turning it would only pull the
	// pile apart and leave an empty frame behind it.
	if len(ids) == 1 {
		ui.Box(c).FillWidth().Height(deckCardH + 30).Children(func() {
			a.deckCard(c, tk, ids[0], 0)
		})
		return
	}

	ui.Box(c).FillWidth().Height(deckCardH + 30).Children(func() {
		if a.deckPhase == 1 {
			// The card behind has already come up to the top while the old
			// one leaves, so no frame shows an empty place in the pile.
			back := min(3, len(ids)-1)
			for d := back - 1; d >= 0; d-- {
				id := ids[(a.deckIdx+1+d)%len(ids)]
				a.deckCard(c, tk, id, d)
			}
			a.deckCard(c, tk, ids[a.deckIdx], -1)
		} else {
			depths := min(3, len(ids))
			// Back to front, so the top card is painted last.
			for d := depths - 1; d >= 0; d-- {
				id := ids[(a.deckIdx+d)%len(ids)]
				a.deckCard(c, tk, id, d)
			}
		}

		// One catcher over the pile for drag, hover and keys. It does not
		// move, so the pointer's coordinates are always the window's own.
		catcher := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Cursor(ui.CursorGrab).OnClick(func() {})
		catcher.Label("复习卡片")
		catcher.HandleInput(func(ev ui.InputEvent) bool { return a.deckInput(ev) })
		hovered := catcher.Hovered()
		if hovered || a.deckDrag || a.deckPress {
			a.deckAt = now
		}
		if hovered && !a.deckDrag {
			if c.KeyDown(ui.KeyRight) {
				a.deckNext()
			}
			if c.KeyDown(ui.KeyLeft) {
				a.deckPrev()
			}
		}
		if a.deckPrevStage >= 2 && now.Sub(a.deckPrevAt) >= deckBack {
			a.deckPrevStage = 0
		}
		if a.deckPhase == 1 {
			if now.Sub(a.deckFlyAt) >= deckFly {
				a.deckIdx = (a.deckIdx + 1) % len(ids)
				a.deckPhase = 0
				a.deckPress, a.deckDrag = false, false
				a.deckDX, a.deckVX = 0, 0
				a.deckAt = now
				// The cards in this frame still show the card that left;
				// the next frame is the one that draws the new top.
				c.Invalidate()
			} else {
				c.After(deckFly - now.Sub(a.deckFlyAt) + time.Millisecond)
			}
		}
		if a.Prog.Settings.DeckAutoOn() && a.deckPhase == 0 &&
			!hovered && !a.deckDrag && !a.deckPress && a.deckPrevStage == 0 {
			if now.Sub(a.deckAt) >= deckAuto {
				a.deckNext()
				c.Invalidate()
			} else {
				c.After(deckAuto - now.Sub(a.deckAt) + time.Millisecond)
			}
		}
	})
}

// deckCard is one card of the pile at a depth: 0 is the readable one, 1
// and 2 are the cards behind it.
// deckCard is one card of the pile at a depth: 0 is the readable one, 1
// and 2 are the cards behind it, and -1 is the card that is leaving.
func (a *App) deckCard(c *ui.Context, tk design.Palette, id string, depth int) {
	w := domain.MustWord(id)
	cardState := a.Prog.Card(id)
	top := depth == 0
	flying := depth < 0
	d := float32(max(depth, 0))
	now := time.Now()

	bg := tk.Surface
	if depth > 0 {
		// The cards behind are a shade apart from the top so the pile has
		// an edge; an alpha-only difference disappeared into the page.
		bg = tk.Raised
	}
	el := ui.Column(c).Key("deck:"+id).Absolute().Left(0).Top(0).Right(0).
		Height(deckCardH).Padding(20).Gap(2).Radius(20).Background(bg).
		Border(1, tk.Border)
	if top || flying {
		el.Shadow(0, 22, 48, -24, ui.RGBA(0, 0, 0, 0.35))
	} else {
		el.Shadow(0, 12, 30, -20, ui.RGBA(0, 0, 0, 0.22))
	}

	// A dragged card is held inside a sane distance: the pile can be pulled
	// aside to peek, but never far enough to leave an empty frame behind.
	dx := a.deckDX
	if dx > 180 {
		dx = 180
	} else if dx < -180 {
		dx = -180
	}
	base := ui.Pose{Y: d * 22, Scale: 1 - 0.05*d, Fade: 0.05 * d}
	if flying {
		el.AnimatePose(ui.Pose{XPercent: 130, Y: -14, Rotate: 14, Fade: 1},
			ui.Animation{Duration: deckFly, Ease: ui.EaseIn})
	} else if top {
		switch {
		case a.deckDrag:
			el.AnimatePose(ui.Pose{X: dx, Rotate: dx / 18}, design.Instant)
		case a.deckPrevStage == 1:
			el.AnimatePose(ui.Pose{XPercent: -130, Fade: 1}, design.Instant)
			a.deckPrevStage = 2
			// One more frame to send it home: the first pose only placed
			// the card off to the left.
			c.Invalidate()
		case a.deckPrevStage == 2:
			el.AnimatePose(ui.Pose{}, ui.Animation{Duration: deckBack, Ease: ui.EaseOut})
			a.deckPrevStage = 3
			// The carousel was paused for the card; the frame at the end of
			// the slide is what starts it again.
			c.After(deckBack + 10*time.Millisecond)
		default:
			el.AnimatePose(ui.Pose{},
				ui.Animation{Spring: ui.SpringOptions{Duration: deckSpring, Bounce: 0.22}})
		}
	} else {
		if a.deckDrag {
			base.X = dx * (0.34 - 0.10*d)
			el.AnimatePose(base, design.Instant)
		} else {
			el.AnimatePose(base, design.Settle)
		}
	}

	el.Children(func() {
		// The top line says what kind of word it is and why it is in the
		// pile. A card that only showed a word would leave the learner to
		// guess which of the due words this is.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			pos := w.POS
			if pos == "" {
				pos = "单词"
			}
			tag := ui.Row(c).Height(22).PaddingX(9).Radius(11).AlignItems(ui.Center).
				Background(tk.Well)
			tag.Children(func() {
				text(c, pos, design.SizeMicro, 600, tk.Muted)
			})
			ui.Spacer(c).Grow(1)
			text(c, deckStatus(cardState, now), design.SizeMicro, 500, tk.Faint).
				SingleLine().NoWrap()
		})

		ui.Spacer(c).Grow(1)
		text(c, w.EN, 36, 700, tk.Text).LineHeight(1.06)
		if w.IPA != "" {
			text(c, w.IPA, design.SizeCallout, 400, tk.Faint)
		}
		text(c, w.ZH, design.SizeHeadline, 500, tk.Muted).LineHeight(1.32)
		ui.Spacer(c).Grow(1)

		ui.Box(c).FillWidth().Height(1).Background(tk.Border)
		if w.Example != "" {
			ui.Column(c).Gap(2).PaddingTop(10).Children(func() {
				text(c, w.Example, design.SizeCaption, 400, tk.Muted).
					LineHeight(1.4).SingleLine().Ellipsis("…")
				if w.ExampleZH != "" {
					text(c, w.ExampleZH, design.SizeMicro, 400, tk.Faint).
						SingleLine().Ellipsis("…")
				}
			})
		}

		// Mastery as one quiet line rather than five stars: the card says
		// how well the word is held without turning into a scoreboard.
		strength := cardState.Strength()
		filled := max(float32(3), strength*100)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).PaddingTop(10).
			Children(func() {
				text(c, "掌握", design.SizeMicro, 500, tk.Faint)
				track := ui.Box(c).Grow(1).Basis(0).Height(4).Radius(2).
					Background(tk.Well)
				track.Children(func() {
					ui.Box(c).Height(4).Radius(2).WidthPercent(filled).
						Background(tk.Accent)
				})
				text(c, itoa(int(math.Round(float64(strength*100))))+"%",
					design.SizeMicro, 500, tk.Faint)
			})
	})
}

// deckStatus is the one line that says why a word is in the pile: due
// today, overdue by a few days, or brought forward from a later day.
func deckStatus(card domain.Card, now time.Time) string {
	if card.State == domain.StateNew {
		return "新词"
	}
	if card.Due == 0 {
		return "待复习"
	}
	at := time.Unix(card.Due, 0)
	if at.After(now) {
		days := int(math.Ceil(at.Sub(now).Hours() / 24))
		if days <= 1 {
			return "明天复习"
		}
		return itoa(days) + " 天后复习"
	}
	days := int(now.Sub(at).Hours() / 24)
	if days < 1 {
		return "今天到期"
	}
	return itoa(days) + " 天前到期"
}

// deckNext sends the top card away and brings the next one up.
func (a *App) deckNext() {
	if a.deckPhase != 0 || a.deckPrevStage != 0 {
		return
	}
	a.deckPhase = 1
	a.deckFlyAt = time.Now()
	a.deckAt = a.deckFlyAt
}

// deckPrev steps back: the card before the top flies in from the left.
func (a *App) deckPrev() {
	if a.deckLen <= 0 || a.deckPhase != 0 {
		return
	}
	a.deckIdx = (a.deckIdx - 1 + a.deckLen) % a.deckLen
	a.deckPrevStage = 1
	a.deckPrevAt = time.Now()
	a.deckAt = a.deckPrevAt
}

// deckInput reads the pointer on the card pile. A short move is not a drag;
// a real one follows the hand and is decided by distance or speed.
func (a *App) deckInput(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if a.deckPhase != 0 || a.deckPrevStage != 0 {
			return false
		}
		a.deckPress = true
		a.deckPressX = ev.X
		a.deckDX, a.deckVX = 0, 0
		a.deckLastAt = time.Now()
		a.deckPressAt = a.deckLastAt
		return true
	case ui.InputPointerMove:
		if !a.deckPress || a.deckPhase != 0 {
			return false
		}
		dx := ev.X - a.deckPressX
		if !a.deckDrag && abs32(dx) > 4 {
			a.deckDrag = true
		}
		if a.deckDrag {
			now := time.Now()
			if dt := float32(now.Sub(a.deckLastAt).Milliseconds()); dt > 0 {
				a.deckVX = (dx - a.deckDX) / dt
			}
			a.deckDX = dx
			a.deckLastAt = now
		}
		return true
	case ui.InputPointerUp:
		if !a.deckPress {
			return false
		}
		a.deckPress = false
		if !a.deckDrag {
			return true
		}
		dx, vx := a.deckDX, a.deckVX
		a.deckDrag = false
		a.deckDX = 0
		switch {
		case dx > 80 || vx > 0.6:
			a.deckNext()
		case dx < -80 || vx < -0.6:
			a.deckPrev()
		default:
			// The spring back is the top card's resting pose next frame.
			a.deckAt = time.Now()
		}
		return true
	}
	return false
}

// reviewBatchRow is the size of a sitting, chosen rather than fixed. It
// sits under the start button because it changes what that button will do.
// A sitting is a set of words, not just a number of them: preview is the
// list the button would take, and the row under it names the first few so
// "50" is fifty words the learner can picture rather than a bigger integer.
func (a *App) reviewBatchRow(c *ui.Context, tk design.Palette, preview []string) {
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
		ui.Spacer(c).Grow(1)
		text(c, "按遗忘风险挑", design.SizeMicro, 400, tk.Faint)
	})

	if len(preview) == 0 {
		return
	}
	// The first few words of the sitting, and how many are behind them.
	n := min(len(preview), a.reviewBatchSize())
	show := min(n, 7)
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
		for _, id := range preview[:show] {
			w := domain.MustWord(id)
			chip(c, tk, w.EN, nil, tk.Muted, tk.Well)
		}
		if n > show {
			text(c, "还有 "+itoa(n-show)+" 个", design.SizeMicro, 500, tk.Faint)
		}
	})
}

// reviewLoad is the next two weeks of reviews, drawn as the days they land
// on rather than as a curve.
//
// The curve this replaced was pretty and unreadable: no numbers, no axis, and
// a shape that answered "is this a wave or a mountain?" only for someone who
// already knew what the line meant. A word list is a schedule, so it is drawn
// as one: a column a day, the tallest day named in a sentence above it, and a
// tooltip on every column for the exact count.
func (a *App) reviewLoad(c *ui.Context, tk design.Palette, now time.Time) {
	const days = 14
	counts := a.Prog.Forecast(now, days)
	peak, total, peakAt := 0, 0, 0
	for i, n := range counts {
		total += n
		if n > peak {
			peak, peakAt = n, i
		}
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	box := card(c, tk).Padding(18).Gap(12)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "复习安排", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "未来两周 · 共 "+itoa(total)+" 个", design.SizeMicro, 400, tk.Faint)
		})

		text(c, loadLine(counts, total, peak, peakAt), design.SizeCallout, 500, tk.Text)

		chart := ui.Box(c).FillWidth().Height(104)
		chart.Draw(func(p *ui.Painter, r ui.Rect) {
			drawLoad(p, r, counts, peak, peakAt, tk)
		})
		chart.Children(func() {
			// One strip a day over the columns: the pointer finds a day,
			// and the tooltip names it with the count.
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
					} else if i == 1 {
						when = "明天"
					}
					smallTip(c, tk, col, when+" · "+itoa(n)+" 个词")
				}
			})
		})

		ui.Row(c).FillWidth().Children(func() {
			text(c, "今天", design.SizeMicro, 500, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "7 天后", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
			text(c, today.AddDate(0, 0, days-1).Format("1月2日"), design.SizeMicro, 400, tk.Faint)
		})
	})
}

// loadLine says in words what the columns say in shape, because a learner
// should not have to read a chart to learn when the work lands.
func loadLine(counts []int, total, peak, peakAt int) string {
	if total == 0 || peak == 0 {
		return "接下来两周没有复习安排。学几课，这里就会长出你的复习量。"
	}
	avg := (total + len(counts) - 1) / len(counts)
	switch {
	case peakAt == 0:
		return "今天有 " + itoa(peak) + " 个词到期，往后会慢慢变少。"
	case peakAt == 1:
		return "明天最忙，" + itoa(peak) + " 个词；这两周平均每天 " + itoa(avg) + " 个。"
	default:
		return itoa(peakAt) + " 天后最忙，" + itoa(peak) + " 个词；这两周平均每天 " + itoa(avg) + " 个。"
	}
}

// drawLoad paints one column a day. Today is the only day that can still be
// acted on, so it is the only one at full strength.
func drawLoad(p *ui.Painter, r ui.Rect, counts []int, peak, peakAt int, tk design.Palette) {
	if r.W <= 0 || r.H <= 0 || len(counts) == 0 || peak <= 0 {
		return
	}
	const padTop, padBottom, padX = 14.0, 4.0, 2.0
	w := r.W - padX*2
	h := r.H - padTop - padBottom
	n := len(counts)
	// One slot a day, the column centred in it. The slots fill the card, so
	// the date row under the chart lines up with the day it names, and the
	// columns stay narrow enough to read as days rather than as blocks.
	slot := w / float32(n)
	bw := min(22, slot*0.52)
	base := r.Y + r.H - padBottom

	// A floor and a single quiet rule at the peak: enough scale to read a
	// column against, not enough to look like a spreadsheet.
	p.Line(r.X+padX, base, r.X+padX+w, base, 1, tk.Border)
	p.Line(r.X+padX, r.Y+padTop, r.X+padX+w, r.Y+padTop, 1, tk.Border)

	for i, v := range counts {
		x := r.X + padX + float32(i)*slot + (slot-bw)/2
		if v == 0 {
			// An empty day still keeps its place on the floor, so the row
			// does not close over the gap, but it is only a breath of ink.
			p.FillPath(roundRect(x, base-3, bw, 3, 1.5), withAlpha(tk.Ink, 0.08))
			continue
		}
		bh := h * float32(v) / float32(peak)
		if bh < 3 {
			bh = 3
		}
		col := withAlpha(tk.Ink, 0.22)
		switch {
		case i == 0:
			col = tk.Ink
		case i == peakAt:
			col = withAlpha(tk.Ink, 0.45)
		}
		p.FillPath(roundRect(x, base-bh, bw, bh, min(6, bw/2)), col)
	}
}

// roundRect is a rounded rectangle as a path, for the bars. The corners are
// quadratic arcs, which at six points of radius is a corner.
func roundRect(x, y, w, h, r float32) *ui.Path {
	r = min(r, min(w/2, h/2))
	path := &ui.Path{}
	if r < 0.6 {
		path.MoveTo(x, y)
		path.LineTo(x+w, y)
		path.LineTo(x+w, y+h)
		path.LineTo(x, y+h)
		path.Close()
		return path
	}
	k := r * 0.55
	path.MoveTo(x+r, y)
	path.LineTo(x+w-r, y)
	path.QuadTo(x+w-k, y, x+w, y+r)
	path.LineTo(x+w, y+h-r)
	path.QuadTo(x+w, y+h-k, x+w-r, y+h)
	path.LineTo(x+r, y+h)
	path.QuadTo(x+k, y+h, x, y+h-r)
	path.LineTo(x, y+r)
	path.QuadTo(x, y+k, x+r, y)
	path.Close()
	return path
}

// withAlpha keeps a palette colour and sets how much of it to paint.
func withAlpha(c ui.Color, a float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, a)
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
				a.bigStat(c, tk, itoa(a.Prog.TotalReviews()), "答题次数", nil)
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
