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
						sketchPageTitle(c, tk, "复习", sketchBulb, 30, 36, 4)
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

			// The top of the page is two things side by side: the sitting
			// itself on the left, the deck on the right. A learner can see
			// what is coming and start, or browse the pile first.
			deckIDs := a.Prog.SmartReviewIDs(now, 12)
			ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Stretch).Children(func() {
				left := card(c, tk).Padding(20).Gap(12).Grow(1).Basis(0)
				design.RiseIn(c, left)
				left.Children(func() {
					text(c, itoa(total)+" 个词到期", design.SizeHeadline, 700, tk.Text)
					// The plan is counted before the sitting: how many
					// words, how many rounds, roughly how long. It is the
					// learner's batch, filled with due words first and a few
					// of the weakest brought forward only when there is room.
					plan := a.Prog.PlanReview(now)
					line := "这一次复习 " + itoa(plan.Total) + " 个 · 约 " +
						itoa(plan.Minutes) + " 分钟"
					if plan.Rounds > 1 {
						line += " · 建议分 " + itoa(plan.Rounds) + " 轮"
					}
					if plan.Weak > 0 {
						line += "（含 " + itoa(plan.Weak) + " 个提前巩固）"
					}
					if plan.Total < total {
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
					// The same words, at keyboard speed: a warmer way in
					// for a learner who is not ready to be tested yet.
					if _, clicked := tagButton(c, tk, "typewarm",
						"打字热身 · 用键盘过一遍到期词", lucide.Keyboard()); clicked {
						a.openTypingDue()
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
	a.deckFlyX, a.deckFlyDir, a.deckFlyLift = 0, 0, 0
	a.deckFlyStage, a.deckSettleStage = 0, 0
	a.deckSettleAt, a.deckSettleDX, a.deckSettleLift = time.Time{}, 0, 0
}

// The deck is a quiet way to look at what is coming before a sitting: three
// cards in a stack, the top one readable, the two behind it giving the shape
// of a pile. It browses; it does not grade. The review itself is still the
// button.
const (
	deckCardH  = float32(344)
	deckAuto   = 3400 * time.Millisecond
	deckFly    = 380 * time.Millisecond
	deckBack   = 420 * time.Millisecond
	deckSpring = 520 * time.Millisecond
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
		a.deckSettleAt = time.Time{}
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
				c.Invalidate()
			}
			if c.KeyDown(ui.KeyLeft) {
				a.deckPrev()
				c.Invalidate()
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
				a.deckFlyX, a.deckFlyDir, a.deckFlyLift = 0, 0, 0
				a.deckFlyStage = 0
				a.deckAt = now
				// The cards in this frame still show the card that left;
				// the next frame is the one that draws the new top.
				c.Invalidate()
			} else {
				// First frame places every card where the throw began,
				// the next hands the whole flight to the compositor so
				// the page is not rebuilt frame by frame.
				if a.deckFlyStage == 0 {
					a.deckFlyStage = 1
					c.Invalidate()
				}
				c.After(deckFly - now.Sub(a.deckFlyAt) + time.Millisecond)
			}
		}
		if a.deckPhase == 0 && !a.deckDrag && !a.deckSettleAt.IsZero() {
			if design.SettledSpring(a.deckSettleAt, 0.40, 0.64) {
				a.deckSettleAt = time.Time{}
				a.deckSettleStage = 0
				a.deckSettleDX, a.deckSettleLift = 0, 0
				c.Invalidate()
			} else {
				if a.deckSettleStage == 0 {
					a.deckSettleStage = 1
					c.Invalidate()
				}
				c.After(time.Until(a.deckSettleAt.Add(1200*time.Millisecond)) + time.Millisecond)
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
// and 2 are the cards behind it, and -1 is the card that is leaving.
//
// A held card follows the hand directly through ordinary transforms rather
// than a pose channel: the pointer and the paper move on the same frame,
// with no easing tail between them. Letting go either throws the card on
// the heading it was already travelling, or springs it back from the exact
// spot it was released.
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
	if tk.Sketch {
		el = skFrame(el, tk, 16)
	} else if top || flying {
		el.Shadow(0, 22, 48, -24, ui.RGBA(0, 0, 0, 0.35))
	} else {
		el.Shadow(0, 12, 30, -20, ui.RGBA(0, 0, 0, 0.22))
	}

	// basePose is where the card rests at its depth; dragPose is where a
	// card sits while the top one is carried dx with the hand. The two are
	// lerped for the spring back and for the cards rising under a throw.
	basePose := func(d float32) (x, y, rot, sc, op float32) {
		return 0, d * 22, 0, 1 - 0.05*d, 1 - 0.05*d
	}
	dragPose := func(d, dx, lift float32) (x, y, rot, sc, op float32) {
		if d == 0 {
			return dx, -4 * lift, dx / 16, 1 + 0.022*lift, 1
		}
		return dx * (0.34 - 0.10*d), d*22 + 1.5*lift,
			dx * (0.028 - 0.008*d), 1 - 0.05*d + 0.006*lift, 1 - 0.05*d
	}
	// Every pose goes through the compositor, including the rest pose a
	// card sits at between turns: a pose is kept on the element until it
	// is replaced, so mixing poses and plain transforms would draw the
	// transform twice. Fade is loss of opacity (1 hidden), the reverse of
	// the opacity the pile thinks in.
	poseOf := func(x, y, rot, sc, op float32) ui.Pose {
		return ui.Pose{X: x, Y: y, Rotate: rot, Scale: sc, Fade: 1 - clamp01(op)}
	}
	flyAnim := ui.Animation{Duration: deckFly, Ease: ui.EaseOut}
	settleAnim := ui.Animation{Spring: ui.SpringOptions{
		Duration: 400 * time.Millisecond, Bounce: 0.08}}

	// A carried card is held inside a generous reach: the pile can be pulled
	// aside far enough to make a throw obvious, without leaving the page.
	var target ui.Pose
	anim := design.Instant
	posed := true
	switch {
	case flying:
		// Thrown out from the point it was released, in the direction the
		// hand sent it, easing off as it goes.
		dir := a.deckFlyDir
		if dir == 0 {
			dir = 1
		}
		fromX, fromY, fromRot, fromSc, fromOp := dragPose(0, a.deckFlyX, a.deckFlyLift)
		if a.deckFlyStage == 0 {
			target = poseOf(fromX, fromY, fromRot, fromSc, fromOp)
		} else {
			target = poseOf(dir*580, fromY-16, fromRot+dir*18, fromSc+0.02, 0)
			anim = flyAnim
		}
	case a.deckPhase == 1:
		// The card behind has already come up to the top while the old one
		// leaves, so no frame shows an empty place in the pile. It starts
		// where the dragged pile had it and settles into its new depth.
		fromX, fromY, fromRot, fromSc, fromOp := dragPose(d+1, a.deckFlyX, a.deckFlyLift)
		toX, toY, toRot, toSc, toOp := basePose(d)
		if a.deckFlyStage == 0 {
			target = poseOf(fromX, fromY, fromRot, fromSc, fromOp)
		} else {
			target = poseOf(toX, toY, toRot, toSc, toOp)
			anim = flyAnim
		}
	case a.deckDrag:
		lift := min(1, abs32(a.deckDX)/90)
		target = poseOf(dragPose(d, a.deckDX, lift))
	case !a.deckSettleAt.IsZero():
		fromX, fromY, fromRot, fromSc, fromOp := dragPose(d, a.deckSettleDX, a.deckSettleLift)
		toX, toY, toRot, toSc, toOp := basePose(d)
		if a.deckSettleStage == 0 {
			target = poseOf(fromX, fromY, fromRot, fromSc, fromOp)
		} else {
			target = poseOf(toX, toY, toRot, toSc, toOp)
			anim = settleAnim
		}
	default:
		posed = false
	}
	if posed {
		el.AnimatePose(target, anim)
	} else if top && a.deckPrevStage != 0 {
		// A previous card stepped back in from the left: the one spring
		// left on the pile, because the keyboard walks it.
		switch a.deckPrevStage {
		case 1:
			el.AnimatePose(ui.Pose{XPercent: -130, Fade: 1}, design.Instant)
			a.deckPrevStage = 2
			// One more frame to send it home: the first pose only placed
			// the card off to the left.
			c.Invalidate()
		default:
			el.AnimatePose(ui.Pose{}, ui.Animation{Spring: ui.SpringOptions{
				Duration: deckBack - 80*time.Millisecond, Bounce: 0.16}})
			if a.deckPrevStage == 2 {
				a.deckPrevStage = 3
				// The carousel was paused for the card; the frame at the
				// end of the slide is what starts it again.
				c.After(deckBack + 10*time.Millisecond)
			}
		}
	} else {
		x, y, rot, sc, op := basePose(d)
		el.AnimatePose(poseOf(x, y, rot, sc, op), design.Instant)
	}

	el.Children(func() {
		// The top line says what kind of word it is, how far it has been
		// learned and why it is in the pile. A card that only showed a
		// word would leave the learner to guess which of the due words
		// this is and what the schedule already knows about it.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			pos := w.POS
			if pos == "" {
				pos = "单词"
			}
			tag := ui.Row(c).Height(22).PaddingX(9).Radius(11).AlignItems(ui.Center).
				Background(tk.Well)
			tag.Children(func() {
				text(c, pos, design.SizeMicro, 600, tk.Muted)
			})
			if cardState.State != domain.StateNew {
				stage := cardState.Stage(now)
				chip(c, tk, domain.StageNames[stage], nil,
					design.StageColor(tk.Dark, stage), design.StageTint(tk.Dark, stage))
			}
			ui.Spacer(c).Grow(1)
			text(c, deckStatus(cardState, now), design.SizeMicro, 500, tk.Faint).
				SingleLine().NoWrap()
		})

		ui.Spacer(c).Grow(1)
		text(c, w.EN, 34, 700, tk.Text).LineHeight(1.08).MaxLines(2).Ellipsis("…")
		if w.IPA != "" {
			text(c, w.IPA, design.SizeCallout, 400, tk.Faint)
		}
		text(c, w.ZH, design.SizeHeadline, 500, tk.Muted).LineHeight(1.3).
			MaxLines(2).Ellipsis("…")
		ui.Spacer(c).Grow(1)

		hairline(c, tk)
		if w.Example != "" {
			ui.Column(c).Gap(2).PaddingTop(8).Children(func() {
				text(c, w.Example, design.SizeCaption, 400, tk.Muted).
					LineHeight(1.4).SingleLine().Ellipsis("…")
				if w.ExampleZH != "" {
					text(c, w.ExampleZH, design.SizeMicro, 400, tk.Faint).
						SingleLine().Ellipsis("…")
				}
			})
		}

		// The memory's own notes, in the words a learner thinks in:
		// how often it has come back, how long it is expected to stay,
		// and how hard the model finds it. They sit above the mastery
		// bar because they are what the bar is made from.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(6).PaddingTop(8).
			Children(func() {
				meta := func(label string) {
					ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
						ui.Box(c).Size(3, 3).Radius(2).Background(tk.Faint)
						text(c, label, design.SizeMicro, 450, tk.Faint).SingleLine().NoWrap()
					})
				}
				meta("已复习 " + itoa(cardState.Reps) + " 次")
				if cardState.Stability > 0 {
					meta("稳定 " + deckDays(cardState.Stability))
				}
				if cardState.Difficulty > 0 {
					meta("难度 " + itoa(int(math.Round(cardState.Difficulty))) + "/10")
				}
			})

		// Mastery as one quiet line rather than five stars: the card says
		// how well the word is held without turning into a scoreboard.
		strength := cardState.Strength()
		filled := max(float32(3), strength*100)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).PaddingTop(8).
			Children(func() {
				text(c, "掌握", design.SizeMicro, 500, tk.Faint)
				track := ui.Box(c).Grow(1).Basis(0).Height(4).Radius(2).
					Background(tk.Well)
				if tk.Sketch {
					track.Height(7).Radius(3.5)
				}
				track.Children(func() {
					fill := ui.Box(c).Height(4).Radius(2).WidthPercent(filled).
						Background(tk.Accent)
					if tk.Sketch {
						fill.Height(7).Radius(3.5)
						fill.Draw(func(p *ui.Painter, r ui.Rect) {
							skHatch(p, r, 3.5, 4.6, ui.RGBA(252, 247, 238, 0.24), 3.3)
						})
					}
				})
				if tk.Sketch {
					seed := 4.1 + float32(int(strength*90))
					track.DrawOver(func(p *ui.Painter, r ui.Rect) {
						skTrackLine(p, r, 3.2, seed, tk)
					})
				}
				text(c, itoa(int(math.Round(float64(strength*100))))+"%",
					design.SizeMicro, 500, tk.Faint)
			})
	})
}

// deckDays writes a stability as a length of time a learner reads without
// having to convert a float: a fraction of a day stays "不到 1 天".
func deckDays(stability float64) string {
	if stability < 1 {
		return "不到 1 天"
	}
	if stability >= 365 {
		return "1 年以上"
	}
	return itoa(int(math.Round(stability))) + " 天"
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

// deckNext sends the top card away and brings the next one up. A card
// that was not being dragged starts its flight from rest.
func (a *App) deckNext() {
	if a.deckPhase != 0 || a.deckPrevStage != 0 {
		return
	}
	a.deckFlyX, a.deckFlyLift, a.deckFlyDir = 0, 0, 1
	a.deckSettleAt = time.Time{}
	a.deckFlyStage, a.deckSettleStage = 0, 0
	a.deckDX, a.deckVX = 0, 0
	a.deckPhase = 1
	a.deckFlyAt = time.Now()
	a.deckAt = a.deckFlyAt
}

// deckNextFrom starts the same turn after a drag: dir is the way the hand
// was carrying the top card, and the flying card continues from the offset
// recorded in deckFlyX.
func (a *App) deckNextFrom(dir float32) {
	if a.deckPhase != 0 || a.deckPrevStage != 0 {
		return
	}
	a.deckFlyDir = dir
	a.deckSettleAt = time.Time{}
	a.deckFlyStage, a.deckSettleStage = 0, 0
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
	a.deckSettleAt = time.Time{}
	a.deckSettleStage = 0
}

// deckInput reads the pointer on the card pile. A short move is not a
// drag; a real one follows the hand directly and is thrown or sprung back
// on release by distance or speed. Both directions throw the card the way
// the hand went and bring the next one up, the way a card is flicked off a
// pile; the arrow keys still step back through the words.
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
		a.deckSettleAt = time.Time{}
		a.deckSettleStage = 0
		return true
	case ui.InputPointerMove:
		if !a.deckPress || a.deckPhase != 0 {
			return false
		}
		dx := ev.X - a.deckPressX
		if !a.deckDrag && abs32(dx) > 3 {
			a.deckDrag = true
		}
		if a.deckDrag {
			now := time.Now()
			// Measure over the time since the last sample, in milliseconds:
			// a fast flick of 0.6 px/ms is the hand asking for the next card.
			if dt := float32(now.Sub(a.deckLastAt).Microseconds()) / 1000; dt > 0.05 {
				inst := (dx - a.deckDX) / dt
				a.deckVX = 0.72*inst + 0.28*a.deckVX
				a.deckLastAt = now
			}
			a.deckDX = dx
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
		a.deckVX = 0
		now := time.Now()
		dir := float32(0)
		switch {
		case dx > 80 || vx > 0.55:
			dir = 1
		case dx < -80 || vx < -0.55:
			dir = -1
		}
		if dir != 0 {
			a.deckFlyX = dx
			a.deckFlyLift = min(1, abs32(dx)/90)
			a.deckDX = 0
			a.deckNextFrom(dir)
			return true
		}
		// Short of the threshold: spring back from the hand's offset.
		a.deckSettleAt = now
		a.deckSettleDX = dx
		a.deckSettleLift = min(1, abs32(dx)/90)
		a.deckSettleStage = 0
		a.deckDX = 0
		a.deckAt = now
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

// forecast is the memory and load card: how much of the vocabulary is held
// now, how it would fade over the next thirty days without review, and what
// each of those days asks for. Two quiet charts in one card — the retention
// curve above, the load bars below — share a palette of ink, accent and one
// warm mark for today. The card is the answer to two questions a learner
// actually has: "am I holding what I learned?" and "is the coming month a
// wave I can sit through?"
func (a *App) forecast(c *ui.Context, tk design.Palette, now time.Time) {
	const days = 30
	counts := a.Prog.Forecast(now, days)
	total, peak, peakDay := 0, 0, 0
	for i, n := range counts {
		total += n
		if n > peak {
			peak, peakDay = n, i
		}
	}
	avg := float32(total) / float32(days)
	curve := a.Prog.RetentionCurve(now, days)
	buckets := a.Prog.RetentionBuckets(now)
	learned := buckets[0] + buckets[1] + buckets[2]
	hold := a.Prog.AverageRetrievability(now)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	// An empty record gets one compact line rather than two blank charts;
	// the page's empty state stays above the fold.
	if learned == 0 && total == 0 {
		box := card(c, tk).Padding(16).Gap(4)
		design.RiseIn(c, box)
		box.Children(func() {
			text(c, "记忆与负载", design.SizeCaption, 600, tk.Muted)
			text(c, "学几课之后，这里会画出保持率的走势与未来 30 天的复习负载。",
				design.SizeCaption, 400, tk.Faint)
		})
		return
	}

	box := card(c, tk).Padding(16, 18, 16, 18).Gap(10)
	design.RiseIn(c, box)
	box.Children(func() {
		// ---- Memory retention -----------------------------------------
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "记忆保持率", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			target := int(design.TargetRetentionPct())
			col, bg := tk.Success, tk.SuccessTint
			if learned > 0 && hold < design.TargetRetention {
				col, bg = tk.Warm, tk.WarmTint
			}
			chip(c, tk, "目标 "+itoa(target)+"%", nil, col, bg)
		})
		if learned == 0 {
			text(c, "学过词之后，这里会画出保持率的走势与未来负载。",
				design.SizeCaption, 400, tk.Faint)
		} else {
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(12).Children(func() {
				ui.Column(c).Gap(1).Children(func() {
					ui.Row(c).AlignItems(ui.End).Gap(4).Children(func() {
						text(c, itoa(int(math.Round(float64(hold)*100))), 26, 700, tk.Text)
						text(c, "%", design.SizeCallout, 600, tk.Muted).PaddingBottom(4)
					})
					text(c, "现在 · 未来 30 天若不复习", design.SizeMicro, 400, tk.Faint)
				})
				ui.Spacer(c).Grow(1)
				ui.Row(c).AlignItems(ui.Center).Gap(12).PaddingBottom(2).Children(func() {
					legend := func(label string, n int, col ui.Color) {
						ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
							ui.Box(c).Size(7, 7).Radius(4).Background(col)
							text(c, label+" "+itoa(n), design.SizeMicro, 500, tk.Muted)
						})
					}
					legend("稳固", buckets[0], tk.Success)
					legend("松动", buckets[1], tk.Warm)
					legend("危险", buckets[2], tk.Error)
				})
			})

			// The curve and its own hover strips share one box: the strips
			// pick the day, the draw callback paints the guide and the dot,
			// and a floating readout follows the pointer with a spring.
			curveHover := 0
			chart := ui.Box(c).FillWidth().Height(106)
			chart.Draw(func(p *ui.Painter, r ui.Rect) {
				drawRetention(p, r, curve, tk, curveHover-1)
			})
			chart.Children(func() {
				strips := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
					AlignItems(ui.Stretch)
				strips.Children(func() {
					hot := false
					for i := 0; i < days; i++ {
						i := i
						col := ui.Row(c).Grow(1).Basis(0).OnClick(func() {})
						isHot := col.Hovered()
						wash := ui.Transparent
						if isHot {
							hot = true
							curveHover = i + 1
							if a.forecastCurveHover != i+1 {
								a.forecastCurveHover = i + 1
								a.forecastHoverAt = time.Now()
							}
							wash = withAlpha(tk.Ink, 0.045)
						}
						col.Background(col.AnimateColor("bg", wash, design.Cross)).Radius(6)
						if isHot {
							k := design.SpringIn(a.forecastHoverAt, 0.22, 0.72)
							if !design.SettledSpring(a.forecastHoverAt, 0.22, 0.72) {
								c.AnimationFrame()
							}
							v := float32(0)
							if i < len(curve) {
								v = curve[i]
							}
							pct := int(math.Round(float64(v) * 100))
							tone, toneBg := tk.Success, tk.SuccessTint
							switch {
							case v < 0.75:
								tone, toneBg = tk.Error, tk.ErrorTint
							case v < design.TargetRetention:
								tone, toneBg = tk.Warm, tk.WarmTint
							}
							day := today.AddDate(0, 0, i)
							col.Children(func() {
								a.forecastTip(c, tk, tipLeft(i, days), k, forecastTip{
									when:  forecastDayLabel(day, i),
									value: "保持率 " + itoa(pct) + "%",
									tag:   map[bool]string{true: "达标", false: "低于目标"}[v >= design.TargetRetention],
									tone:  tone, toneBg: toneBg,
								})
							})
						}
					}
					if !hot && a.forecastCurveHover != 0 {
						a.forecastCurveHover = 0
					}
				})
			})

			ui.Row(c).FillWidth().Children(func() {
				text(c, "今天", design.SizeMicro, 500, tk.Muted)
				ui.Spacer(c).Grow(1)
				text(c, "虚线为目标 90% · 悬浮看每天", design.SizeMicro, 400, tk.Faint)
				ui.Spacer(c).Grow(1)
				text(c, "30 天后", design.SizeMicro, 400, tk.Faint)
			})
		}

		hairline(c, tk)

		// ---- Coming load ----------------------------------------------
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "未来 30 天负载", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			if total > 0 {
				text(c, "共 "+itoa(total)+" 次 · 日均 "+oneDecimal(avg)+" 个",
					design.SizeMicro, 400, tk.Faint)
			}
		})

		loadHover := 0
		load := ui.Box(c).FillWidth().Height(100)
		load.Draw(func(p *ui.Painter, r ui.Rect) {
			drawLoad(p, r, counts, avg, peakDay, tk, loadHover-1)
		})
		load.Children(func() {
			// One strip a day, laid over the bars. The strip is what the
			// pointer can find; hovering one lights the column, draws the
			// guide in the callback above and floats the day's exact count.
			strips := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				AlignItems(ui.Stretch)
			strips.Children(func() {
				hot := false
				for i := 0; i < days; i++ {
					i := i
					col := ui.Row(c).Grow(1).Basis(0).OnClick(func() {})
					isHot := col.Hovered()
					wash := ui.Transparent
					if isHot {
						hot = true
						loadHover = i + 1
						if a.forecastLoadHover != i+1 {
							a.forecastLoadHover = i + 1
							a.forecastHoverAt = time.Now()
						}
						wash = withAlpha(tk.Ink, 0.04)
					}
					col.Background(col.AnimateColor("bg", wash, design.Cross)).Radius(6)
					if isHot {
						k := design.SpringIn(a.forecastHoverAt, 0.22, 0.72)
						if !design.SettledSpring(a.forecastHoverAt, 0.22, 0.72) {
							c.AnimationFrame()
						}
						n := 0
						if i < len(counts) {
							n = counts[i]
						}
						day := today.AddDate(0, 0, i)
						value := itoa(n) + " 个词到期"
						if n == 0 {
							value = "没有词到期"
						}
						tag := ""
						tone, toneBg := tk.Muted, tk.Well
						switch {
						case i == 0 && n > 0:
							tag, tone, toneBg = "今天", tk.Warm, tk.WarmTint
						case i == peakDay && peak > 0 && i != 0:
							tag, tone, toneBg = "本月峰值", tk.Accent, withAlpha(tk.Accent, 0.12)
						case n > 0 && float32(n) >= avg*1.6:
							tag, tone, toneBg = "高于日均", tk.Warm, tk.WarmTint
						}
						col.Children(func() {
							a.forecastTip(c, tk, tipLeft(i, days), k, forecastTip{
								when: forecastDayLabel(day, i), value: value,
								tag: tag, tone: tone, toneBg: toneBg,
							})
						})
					}
				}
				if !hot && a.forecastLoadHover != 0 {
					a.forecastLoadHover = 0
				}
			})
		})

		ui.Row(c).FillWidth().Children(func() {
			text(c, "今天", design.SizeMicro, 500, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "第 15 天", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
			text(c, today.AddDate(0, 0, days-1).Format("1月2日"), design.SizeMicro, 400, tk.Faint)
		})

		// One quiet sentence of advice, chosen by what the card actually
		// shows: a spike worth splitting, a slope worth catching, or the
		// ordinary rhythm of a schedule being followed.
		switch {
		case learned == 0:
			text(c, "学几课之后，这里会告诉你复习的节奏。", design.SizeCaption, 400, tk.Faint)
		case peakDay > 0 && counts[peakDay] >= 10 && float32(counts[peakDay]) >= avg*2.2:
			text(c, today.AddDate(0, 0, peakDay).Format("1月2日")+"有 "+
				itoa(counts[peakDay])+" 个词到期，可以提前巩固或分两天复习。",
				design.SizeCaption, 400, tk.Muted)
		case hold < 0.78:
			text(c, "平均保持率偏低：先复习「危险」里的词，再安排新词。",
				design.SizeCaption, 400, tk.Muted)
		case total == 0:
			text(c, "三十天内没有到期安排。学几课，这条负载就会长出来。",
				design.SizeCaption, 400, tk.Faint)
		default:
			text(c, "按计划复习，到期时保持率会回到 90% 附近；曲线下探越快，词忘得越快。",
				design.SizeCaption, 400, tk.Faint)
		}
	})
}

// forecastTip is the small floating readout the two memory charts show
// under the pointer: the day, the figure, and one tinted tag when there is
// something worth calling out.
type forecastTip struct {
	when   string
	value  string
	tag    string
	tone   ui.Color
	toneBg ui.Color
}

// forecastDayLabel names a day of the projection: today reads as today,
// every other day as its date and weekday.
func forecastDayLabel(day time.Time, i int) string {
	names := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	if i == 0 {
		return "今天 · " + names[int(day.Weekday())]
	}
	return day.Format("1月2日") + " " + names[int(day.Weekday())]
}

// forecastTipW is the width of the floating readout over the two memory
// charts. It is wide enough for a date and a short tag on the same line
// without either wrapping out of its box.
const forecastTipW = 168

// tipLeft keeps the floating readout inside the card: centred over the
// middle columns, pulled inward at either edge.
func tipLeft(i, days int) float32 {
	switch {
	case i < 6:
		return -2
	case i > days-7:
		return -(forecastTipW - 26)
	default:
		return -(forecastTipW/2 - 11)
	}
}

// oneDecimal writes a small average with at most one decimal place, so a
// light week reads 0.9 rather than being rounded away to zero.
func oneDecimal(v float32) string {
	whole := int(v)
	frac := int(math.Round(float64(v-float32(whole)) * 10))
	if frac >= 10 {
		whole++
		frac = 0
	}
	if frac == 0 {
		return itoa(whole)
	}
	return itoa(whole) + "." + itoa(frac)
}

// forecastTip draws one floating readout at the spring's current value k.
// It never takes the pointer, so the column under it keeps its hover.
func (a *App) forecastTip(c *ui.Context, tk design.Palette, left, k float32, tip forecastTip) {
	v := clamp01(k)
	box := ui.Column(c).Absolute().Left(left).Top(3).Width(forecastTipW).Padding(7, 9).
		Radius(10).Background(tk.Surface).Border(1, tk.Border).Gap(2).IgnoreInput(true)
	if !tk.Dark && !tk.Sketch {
		box.Shadow(0, 4, 12, -3, ui.RGBA(0, 0, 0, 0.16))
	}
	if tk.Sketch {
		box.Shadow(2, 2.5, 0, 0, ui.RGBA(43, 43, 43, 0.18))
		skOutline(box, 10, withAlpha(tk.Ink, 0.55), 1.2, skSeed(tip.when)+1.7)
	}
	box.Opacity(v).Translate(0, 3*(1-v))
	box.Children(func() {
		// The date and the tinted tag share the first line; the figure gets
		// a line of its own, so neither can squeeze the other into a wrap.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
			text(c, tip.when, design.SizeMicro, 500, tk.Faint).Grow(1).Basis(0).
				SingleLine().NoWrap()
			if tip.tag != "" {
				tag := ui.Row(c).Height(19).PaddingX(7).Radius(9.5).Shrink(0).
					AlignItems(ui.Center).Background(tip.toneBg)
				if tk.Sketch {
					skOutline(tag, 9, withAlpha(tip.tone, 0.55), 1.15, skSeed(tip.tag+tip.when)+4.1)
				}
				tag.Children(func() {
					text(c, tip.tag, 10, 650, tip.tone).SingleLine().NoWrap()
				})
			}
		})
		text(c, tip.value, design.SizeMicro, 650, tk.Text).SingleLine().NoWrap()
	})
}

// drawRetention paints the projected forgetting curve: three quiet rules,
// the 90% target line dashed, and the curve with a soft wash beneath it.
// The vertical scale is fixed at 0–100% so the slope reads at a glance, not
// rescaled to whatever the data happens to span. hover is the day under
// the pointer, or -1: it draws a guide line and a marked point on the curve.
func drawRetention(p *ui.Painter, r ui.Rect, curve []float32, tk design.Palette, hover int) {
	if r.W <= 0 || r.H <= 0 || len(curve) < 2 {
		return
	}
	const padTop, padBottom, padX = 8.0, 6.0, 6.0
	w := r.W - padX*2
	h := r.H - padTop - padBottom
	if w <= 0 || h <= 0 {
		return
	}
	yOf := func(v float32) float32 {
		return r.Y + padTop + h*(1-min(max(v, 0), 1))
	}
	xOf := func(i int) float32 {
		return r.X + padX + w*float32(i)/float32(len(curve)-1)
	}
	if tk.Sketch {
		// Ruled in pencil rather than printed: each guide is a slightly
		// uneven line and the target is a hand-dashed pencil rule.
		for _, frac := range []float32{0, 0.5, 1} {
			y := r.Y + padTop + h*frac
			p.StrokePath(skWobbleLine(r.X+padX, y, r.X+padX+w, y, 0.8, 3.1+frac*9.7), 1.1, withAlpha(tk.Ink, 0.14))
		}
		target := skWobbleLine(r.X+padX, yOf(0.90), r.X+padX+w, yOf(0.90), 0.7, 14.2).Dash(0, 5, 5)
		p.StrokePath(target, 1.2, withAlpha(tk.Muted, 0.5))
	} else {
		for _, frac := range []float32{0, 0.5, 1} {
			y := r.Y + padTop + h*frac
			p.Line(r.X+padX, y, r.X+padX+w, y, 1, tk.Border)
		}
		// The 90% target: one dashed line, quiet enough to sit behind the curve.
		target := (&ui.Path{}).MoveTo(r.X+padX, yOf(0.90)).LineTo(r.X+padX+w, yOf(0.90))
		target.Dash(0, 4, 5)
		p.StrokePath(target, 1, withAlpha(tk.Muted, 0.55))
	}

	if hover >= 0 && hover < len(curve) {
		x := xOf(hover)
		guide := (&ui.Path{}).MoveTo(x, r.Y+padTop).LineTo(x, r.Y+padTop+h)
		guide.Dash(0, 3, 4)
		if tk.Sketch {
			guide = skWobbleLine(x, r.Y+padTop, x, r.Y+padTop+h, 0.7, 8.4+float32(hover)*0.7).Dash(0, 4, 4)
		}
		p.StrokePath(guide, 1, withAlpha(tk.Muted, 0.5))
	}

	pts := make([][2]float32, len(curve))
	for i, v := range curve {
		pts[i] = [2]float32{xOf(i), yOf(v)}
	}
	sampled := sampledCurve(pts)
	area := (&ui.Path{}).MoveTo(pts[0][0], r.Y+padTop+h)
	for _, q := range sampled {
		area.LineTo(q[0], q[1])
	}
	area.LineTo(pts[len(pts)-1][0], r.Y+padTop+h).Close()
	accent := tk.Ink
	p.FillPathGradient(area, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: ui.RGBA(accent.R, accent.G, accent.B, 0.18), At: 0},
			{Color: ui.RGBA(accent.R, accent.G, accent.B, 0.01), At: 1},
		},
	})
	line := (&ui.Path{}).MoveTo(sampled[0][0], sampled[0][1])
	for _, q := range sampled[1:] {
		line.LineTo(q[0], q[1])
	}
	p.StrokePath(line, 2.2, tk.Ink)
	if tk.Sketch {
		// A second, lighter pass just below the first: the line reads as
		// gone over in pencil rather than plotted.
		ghost := (&ui.Path{}).MoveTo(sampled[0][0]+1.2, sampled[0][1]+1.7)
		for _, q := range sampled[1:] {
			ghost.LineTo(q[0]+1.2, q[1]+1.7)
		}
		p.StrokePath(ghost, 1.0, withAlpha(tk.Ink, 0.32))
	}

	// Today's point is warm; the last point is a quiet dot marking where
	// the projection ends.
	p.FillPath(circlePath(pts[0][0], pts[0][1], 3.6), tk.Warm)
	p.StrokePath(circlePath(pts[0][0], pts[0][1], 3.6), 1.6, tk.Surface)
	last := pts[len(pts)-1]
	p.FillPath(circlePath(last[0], last[1], 2.8), tk.Surface)
	p.StrokePath(circlePath(last[0], last[1], 2.8), 1.5, tk.Ink)
	if hover >= 0 && hover < len(pts) {
		// The hovered day on the curve: a marked point with a ring, the
		// brightest thing on the chart while the pointer is on it.
		hq := pts[hover]
		p.FillPath(circlePath(hq[0], hq[1], 6.2), withAlpha(tk.Accent, 0.18))
		p.FillPath(circlePath(hq[0], hq[1], 3.8), tk.Accent)
		p.StrokePath(circlePath(hq[0], hq[1], 3.8), 1.6, tk.Surface)
	}
}

// drawLoad paints one thin bar per day for the coming month, with a dashed
// line for the daily average. Today is warm, the busiest day takes the
// accent, and the rest are ink: the shape of the month is read before any
// single bar is counted. hover is the day under the pointer, or -1: its
// column is washed and its bar outlined so the readout has something to
// point at.
func drawLoad(p *ui.Painter, r ui.Rect, counts []int, avg float32, peakDay int, tk design.Palette, hover int) {
	if r.W <= 0 || r.H <= 0 || len(counts) == 0 {
		return
	}
	const padTop, padBottom = 8.0, 6.0
	w := r.W
	h := r.H - padTop - padBottom
	if w <= 0 || h <= 0 {
		return
	}
	peak := 1
	for _, n := range counts {
		if n > peak {
			peak = n
		}
	}
	base := r.Y + padTop + h
	if tk.Sketch {
		for _, frac := range []float32{0, 0.5, 1} {
			y := r.Y + padTop + h*frac
			p.StrokePath(skWobbleLine(r.X, y, r.X+w, y, 0.8, 5.3+frac*8.1), 1.1, withAlpha(tk.Ink, 0.14))
		}
	} else {
		for _, frac := range []float32{0, 0.5, 1} {
			y := r.Y + padTop + h*frac
			p.Line(r.X, y, r.X+w, y, 1, tk.Border)
		}
	}
	slot := w / float32(len(counts))
	barW := min(float32(9), max(float32(3), slot*0.46))
	if tk.Sketch {
		barW = min(float32(11), max(float32(4), slot*0.52))
	}
	if hover >= 0 && hover < len(counts) {
		// A warm wash under the hovered column, behind the bars: the eye
		// finds the day before it reads the number.
		cx := r.X + slot*(float32(hover)+0.5)
		band := ui.Rect{X: cx - slot/2 + 1, Y: r.Y + padTop - 3, W: max(2, slot-2), H: h + 6}
		p.Fill(band, withAlpha(tk.Ink, 0.055), min(6, slot/2))
	}
	for i, n := range counts {
		if n <= 0 {
			continue
		}
		cx := r.X + slot*(float32(i)+0.5)
		bh := h * float32(n) / float32(peak)
		if bh < 2 {
			bh = 2
		}
		col := withAlpha(tk.Ink, 0.78)
		switch {
		case i == 0:
			col = tk.Warm
		case i == peakDay:
			col = tk.Accent
		}
		rect := ui.Rect{X: cx - barW/2, Y: base - bh, W: barW, H: bh}
		if tk.Sketch {
			// Coloured-pencil columns: a translucent wash, hatching over it
			// and a wobbly outline, so the busiest day reads as shaded in.
			rad := min(barW/2, 3)
			p.Fill(rect, withAlpha(col, 0.26), rad)
			skHatch(p, rect, rad, 3.9, withAlpha(col, 0.62), float32(i)*1.7+1.3)
			if rect.H > 3 && rect.W > 2 {
				p.StrokePath(skWobbleRect(ui.Rect{X: rect.X + 0.7, Y: rect.Y + 0.7, W: rect.W - 1.4, H: rect.H - 1.4}, rad, 0.7, float32(i)*2.3+1.1), 1.25, col)
			}
		} else {
			p.Fill(rect, col, min(barW/2, 3))
		}
		if i == hover {
			// The bar under the pointer gets a quiet ring so a short bar
			// still reads as chosen.
			ring := ui.Rect{X: rect.X - 1.5, Y: rect.Y - 1.5, W: rect.W + 3, H: rect.H + 3}
			p.Fill(ring, withAlpha(col, 0.16), min(barW/2+1, 4))
			if tk.Sketch {
				p.StrokePath(skWobbleRect(ring, min(barW/2+1, 4), 0.7, 4.4+float32(i)), 1.4, col)
			} else {
				p.StrokePath((&ui.Path{}).MoveTo(ring.X+2, ring.Y).LineTo(ring.X+ring.W-2, ring.Y).LineTo(ring.X+ring.W, ring.Y+2).LineTo(ring.X+ring.W, ring.Y+ring.H-2).LineTo(ring.X+ring.W-2, ring.Y+ring.H).LineTo(ring.X+2, ring.Y+ring.H).LineTo(ring.X, ring.Y+ring.H-2).LineTo(ring.X, ring.Y+2).Close(), 1.2, col)
			}
		}
	}
	if avg > 0.05 {
		y := base - h*avg/float32(peak)
		if y < r.Y+padTop {
			y = r.Y + padTop
		}
		if tk.Sketch {
			p.StrokePath(skWobbleLine(r.X, y, r.X+w, y, 0.8, 21.4).Dash(0, 5, 5), 1.2, withAlpha(tk.Muted, 0.7))
		} else {
			line := (&ui.Path{}).MoveTo(r.X, y).LineTo(r.X+w, y)
			line.Dash(0, 4, 5)
			p.StrokePath(line, 1, withAlpha(tk.Muted, 0.65))
		}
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
		th := float32(4)
		if tk.Sketch {
			th = 6
		}
		track := ui.Box(c).Width(56).Height(th).Radius(th / 2).Background(tk.Well)
		if tk.Sketch {
			track = skBarTrack(track, tk, 3, skSeed(id)+4.2)
		}
		track.Children(func() {
			fill := ui.Box(c).Height(th).Radius(th / 2).Width(max(2, 56*s)).Background(tk.Ink)
			if tk.Sketch {
				fill = skBarFill(fill, tk, 3, 5.5)
			}
			_ = fill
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
		if _, clicked := tagButton(c, tk, "typeempty", "或者去打字", lucide.Keyboard()); clicked {
			a.openTypingDue()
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
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					sketchPageTitle(c, tk, "统计", sketchSun, 30, 30, 6)
					text(c, "学习的形状，不是分数。", design.SizeCallout, 400, tk.Muted)
				})
				if _, clicked := tagButton(c, tk, "weekopen", "本周周报", lucide.CalendarDays()); clicked {
					a.openWeekly()
				}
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
			// The memory projection and the coming month belong on the
			// record as well as on the review page: the shape of what is
			// held is part of the stats, not only a preview of work.
			a.forecast(c, tk, now)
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
		box.Background(box.AnimateColor("bg", hoverFill(tk), design.Cross))
		box.BorderColor(tk.BorderStrong)
	}
	box = skFrame(box, tk, 15)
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
							future := day.After(today)
							if tk.Sketch {
								// A little hand-ruled square per day: the wash is
								// mixed into the paper and a pencil edge wobbles
								// around it, the way the rest of the sheet does.
								cell := ui.Box(c).Size(18, 18)
								seed := skSeed(day.Format("2006-01-02")) + 1.3
								cell.Draw(func(p *ui.Painter, r ui.Rect) {
									if future {
										return
									}
									rr := ui.Rect{X: r.X + 0.7, Y: r.Y + 0.7, W: r.W - 1.4, H: r.H - 1.4}
									fill, edge := tk.Well, float32(0.26)
									switch {
									case n >= 20:
										fill, edge = mixColor(tk.Well, tk.Ink, 0.88), 0.30
									case n >= 8:
										fill, edge = mixColor(tk.Well, tk.Ink, 0.62), 0.28
									case n >= 3:
										fill, edge = mixColor(tk.Well, tk.Ink, 0.34), 0.26
									case n >= 1:
										fill, edge = mixColor(tk.Well, tk.Ink, 0.16), 0.24
									}
									p.Fill(rr, fill, 4.6)
									skWobbleStroke(p, rr, 4.4, 0.55, seed, 1.05,
										skOpaque(tk.Surface, tk.Ink, edge))
								})
								continue
							}
							cell := ui.Box(c).Size(18, 18).Radius(5).Background(tk.Well)
							switch {
							case future:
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
		// One bar, four segments: the proportions are the message. In the
		// sketch theme it is pencil-outlined and hatched like every other bar.
		barH, barRad := float32(12), float32(6)
		if tk.Sketch {
			barH, barRad = 15, 7.5
		}
		row := ui.Row(c).FillWidth().Height(barH).Radius(barRad).Clip()
		if tk.Sketch {
			row.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if r.W < 12 || r.H < 6 {
					return
				}
				rr := ui.Rect{X: r.X + 0.8, Y: r.Y + 0.9, W: r.W - 1.6, H: r.H - 1.8}
				skHatch(p, rr, 7, 5.4, withAlpha(tk.Ink, 0.17), 8.3)
				p.StrokePath(skWobbleRect(rr, 6.5, 0.8, 4.9), 1.5, withAlpha(tk.Ink, 0.62))
				p.StrokePath(skWobbleRect(rr, 7, 1.1, 11.2), 0.8, withAlpha(tk.Ink, 0.28))
			})
		}
		row.Children(func() {
			for i, n := range buckets {
				if n == 0 {
					continue
				}
				seg := ui.Box(c).Height(barH).WidthPercent(float32(n) / float32(total) * 100)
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
