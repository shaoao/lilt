package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The end of a run: one number that matters, three that explain it, and the
// way on.

// resultView is the screen a finished session lands on.
func (a *App) resultView(c *ui.Context, tk design.Palette) {
	r := a.result
	ui.Column(c).Fill().Background(tk.Bg).Children(func() {
		// Every finished run earns its paper, practice and the kind bench
		// included: finishing something is the moment worth it, whatever was
		// being finished. It is drawn under the page and passes the pointer
		// through, so nothing about the result moves.
		ink(c, tk, r.At)

		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			col := ui.Column(c).MaxWidth(560).PaddingX(24).Gap(26).AlignItems(ui.Center)
			// The result replaces the run, so it settles from a nearly
			// opaque pose: fading in from nothing made the page look as if
			// the window had reloaded.
			design.Enter(c, col, "resultoh", ui.Pose{Y: 8, Fade: 0.18},
				ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
			col.Children(func() {
				ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
					complete := "课时完成"
					switch {
					case r.LessonID == "review":
						complete = "练习完成"
					case r.LessonID == "test":
						complete = "题型测试"
					case r.Jump:
						complete = "跳级测试"
					}
					text(c, complete, design.SizeCaption, 600, tk.Faint).LetterSpacing(1.2)
					title := text(c, r.Title, design.SizeTitle, 700, tk.Text).TextAlign(ui.Center)
					if tk.Sketch {
						title = title.Font("Bradley Hand")
					}
					if r.Perfect {
						pill(c, tk, "全对", lucide.Check(), tk.Success, tk.SuccessTint)
					}
					if tk.Sketch {
						// A few pencil stars scattered above the score ring.
						ui.Row(c).Gap(10).AlignItems(ui.Center).PaddingTop(2).Children(func() {
							ui.Image(c, sketchStar).Size(20, 20).TextColor(tk.Warm).Rotate(-11).IgnoreInput(true)
							ui.Image(c, sketchSpark).Size(15, 15).TextColor(tk.Accent).Rotate(9).IgnoreInput(true)
							ui.Image(c, sketchStar).Size(13, 13).TextColor(tk.Accent).Rotate(15).IgnoreInput(true)
						})
					}
				})

				if r.Note != "" {
					a.jumpNote(c, tk, r)
				}

				// The one number: how much of it was right.
				stackRing(c, tk, r.Accuracy, 132, 8,
					itoa(int(math.Round(float64(r.Accuracy*100))))+"%")

				// A rank earned is the only thing on this screen worth
				// interrupting the eye for, so it arrives a beat later
				// and from a little lower, as a card rather than a line.
				if r.Level > r.PrevLevel {
					a.levelUp(c, tk, r)
				} else {
					text(c, itoa(r.Level)+" 级 · "+itoa(max(0, r.Need-r.Into))+" 经验到下一级",
						design.SizeCaption, 400, tk.Faint)
				}

				ui.Row(c).FillWidth().Gap(10).Children(func() {
					a.statCell(c, tk, itoa(r.Correct)+"/"+itoa(r.Total), "正确")
					a.statCell(c, tk, "+"+itoa(r.XP), "经验")
					a.statCell(c, tk, clock(r.Spent), "用时")
				})

				// A small goal that outlives this sitting. The run is
				// over; the streak is the reason to come back tomorrow,
				// so it is the last thing on the screen before the way
				// out.
				a.streakCard(c, tk)

				if len(r.NewWords) > 0 {
					wordsBox := ui.Column(c).FillWidth().Gap(8).Padding(16).Radius(design.RadiusCard).
						Background(tk.Surface).Border(1, tk.Border)
					wordsBox = skFrame(wordsBox, tk, 15)
					wordsBox.Children(func() {
						text(c, "今天新学的 "+itoa(len(r.NewWords))+" 个词", design.SizeCaption, 500, tk.Muted)
						ui.Row(c).Wrap().Gap(6).Children(func() {
							for _, id := range r.NewWords {
								w := domain.MustWord(id)
								wc := ui.Row(c).Height(28).PaddingX(10).Radius(8).
									AlignItems(ui.Center).Gap(6).Background(tk.Well)
								if tk.Sketch {
									skOutline(wc, 8, withAlpha(tk.Ink, 0.36), 1.3, skSeed(w.EN)+2.4)
								}
								wc.Children(func() {
									text(c, w.EN, design.SizeCaption, 600, tk.Text)
									text(c, w.ZH, design.SizeCaption, 400, tk.Faint)
								})
							}
						})
					})
				}

				// A practice run's own result: which words are still wet,
				// and the quiet fact that the schedule took the rest.
				if r.LessonID == "review" {
					a.practiceCard(c, tk, r)
				}

				a.resultActions(c, tk)
			})
		})

		// The page keeps the window's handle: with the title bar hidden a
		// result that covers the window must still be movable. It is drawn
		// last so nothing full-width under it takes the press first, and it
		// is only a handle — the result itself sits below its strip.
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(52).DragWindow()

		if tk.Festive {
			festiveSnow(c, tk)
			festiveFrame(c)
		}
	})
}

// jumpNote is the placement test's one sentence: what passing unlocked, or
// how close the try came.
func (a *App) jumpNote(c *ui.Context, tk design.Palette, r *Result) {
	fg, bg, icon := tk.Warm, tk.WarmTint, lucide.AlertTriangle()
	if r.JumpPass {
		fg, bg, icon = tk.Success, tk.SuccessTint, lucide.Check()
	}
	band := ui.Row(c).FillWidth().Padding(14).Radius(14).Gap(10).
		AlignItems(ui.Center).Background(bg)
	if tk.Sketch {
		band = skFrame(band, tk, 13)
	}
	design.Enter(c, band, "jumpnote", ui.Pose{Y: 14, Fade: 1, Scale: 0.97}, design.Thrown)
	band.Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(fg)
		text(c, r.Note, design.SizeCallout, 500, fg).Grow(1)
	})
}

// levelUp announces a new rank: the one moment the game layer is allowed to
// take over the screen.
func (a *App) levelUp(c *ui.Context, tk design.Palette, r *Result) {
	band := ui.Row(c).FillWidth().Padding(14).Radius(14).Gap(10).
		AlignItems(ui.Center).Justify(ui.Center).Background(tk.SuccessTint)
	if tk.Sketch {
		band = skFrame(band, tk, 13)
	}
	design.Enter(c, band, "levelup", ui.Pose{Y: 18, Fade: 1, Scale: 0.96}, design.Thrown)
	band.Children(func() {
		ui.Icon(c, lucide.TrendingUp()).FontSize(17).TextColor(tk.Success)
		text(c, "升到 "+itoa(r.Level)+" 级 · "+domain.LevelName(r.Level),
			design.SizeCallout, 600, tk.Success)
	})
}

// streakCard is the streak ladder at the end of a run: how many days in a
// row, and how far the next rung is. A learner who has just finished a
// lesson has no reason to open the profile page, so the one long goal that
// is not about today is shown here instead.
func (a *App) streakCard(c *ui.Context, tk design.Palette) {
	streak := a.Prog.Streak
	next, left, done := domain.StreakLadder(streak)

	box := ui.Column(c).FillWidth().Padding(16).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Gap(10)
	box = skFrame(box, tk, 15)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, lucide.Flame()).FontSize(15).TextColor(tk.Warm)
			text(c, "连学 "+itoa(streak)+" 天", design.SizeBody, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			switch {
			case next.Days > 0:
				text(c, "再 "+itoa(left)+" 天 · "+next.Name, design.SizeCaption, 500, tk.Muted)
			default:
				text(c, "这一梯已经走完", design.SizeCaption, 500, tk.Success)
			}
		})

		// One track, filled by the days walked towards the next rung.
		// Segments would be prettier and would say less: what matters is
		// how much of the way is behind you.
		th := float32(5)
		if tk.Sketch {
			th = 7
		}
		track := ui.Box(c).FillWidth().Height(th).Radius(th / 2).Background(tk.Well).
			Clip()
		if tk.Sketch {
			track = skBarTrack(track, tk, 3.5, 4.4)
		}
		share := float32(1)
		if next.Days > 0 {
			share = float32(streak) / float32(next.Days)
		}
		share = min(1, max(0, share))
		track.Children(func() {
			fill := ui.Box(c).Height(th).Radius(th / 2).WidthPercent(share * 100).Background(tk.Ink)
			if tk.Sketch {
				fill = skBarFill(fill, tk, 3.5, 6.1)
			}
			_ = fill
		})

		line := "走完 " + itoa(domain.StreakGoals[0].Days) + " 天就有第一个名字。"
		switch {
		case done > 0 && next.Days > 0:
			line = "已经走完 " + itoa(done) + " 梯（" + domain.StreakGoals[done-1].Name +
				"），下一梯是 " + itoa(next.Days) + " 天。"
		case done > 0:
			line = "四梯都走完了，连续 " + itoa(domain.StreakGoals[len(domain.StreakGoals)-1].Days) +
				" 天以上不再加新的名字。"
		}
		text(c, line, design.SizeMicro, 400, tk.Faint)
	})
}

// statCell is one of the three numbers under the ring.
func (a *App) statCell(c *ui.Context, tk design.Palette, value, label string) {
	cell := ui.Column(c).Grow(1).Basis(0).PaddingY(14).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Gap(2).AlignItems(ui.Center)
	cell = skFrame(cell, tk, 15)
	cell.Children(func() {
		text(c, value, 20, 700, tk.Text)
		text(c, label, design.SizeMicro, 500, tk.Faint)
	})
}

// practiceCard is the end of a review run, told in words rather than in a
// score: what is still soft, and that the schedule has already taken the
// rest into account. It is what makes the page useful instead of merely
// final.
func (a *App) practiceCard(c *ui.Context, tk design.Palette, r *Result) {
	now := time.Now()
	box := ui.Column(c).FillWidth().Padding(16).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Gap(8)
	box = skFrame(box, tk, 15)
	design.RiseIn(c, box)
	box.Children(func() {
		if len(r.Wrong) == 0 {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(15).TextColor(tk.Success)
				text(c, "这次全都记住了", design.SizeBody, 600, tk.Text)
			})
			text(c, "它们会按记忆曲线在合适的时候回来，不用现在再管。",
				design.SizeCaption, 400, tk.Muted)
			return
		}
		text(c, "还要再看一眼的 "+itoa(len(r.Wrong))+" 个词", design.SizeBody, 600, tk.Text)
		ui.Row(c).Wrap().Gap(6).Children(func() {
			for i, id := range r.Wrong {
				if i >= 12 {
					break
				}
				w := domain.MustWord(id)
				stage := a.Prog.Card(id).Stage(now)
				wrongChip := ui.Row(c).Height(28).PaddingX(10).Radius(8).
					AlignItems(ui.Center).Gap(6).Background(tk.Well)
				if tk.Sketch {
					skOutline(wrongChip, 8, withAlpha(tk.Ink, 0.36), 1.3, skSeed(w.EN)+3.6)
				}
				wrongChip.Children(func() {
					text(c, w.EN, design.SizeCaption, 600, tk.Text)
					text(c, domain.StageNames[stage], design.SizeMicro, 500, tk.Faint)
				})
			}
		})
		text(c, "已经按这次的答题重新安排了下一次出现的时间。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// resultActions is the way off the result screen. There is exactly one way
// out: a page that offers the same door twice makes a learner stop and
// compare two buttons that do the same thing.
func (a *App) resultActions(c *ui.Context, tk design.Palette) {
	// The row is built from a copy: leaving the screen clears a.result
	// halfway through this function, and reading it afterwards used to
	// take the window down with it.
	r := a.result
	if r == nil {
		return
	}
	practice := r.LessonID == "review"
	next, hasNext := domain.NextLesson(r.LessonID)
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		// Practicing the misses is not an exit; it is the useful thing to
		// do next, offered quietly beside the way out.
		if ids := r.Wrong; len(ids) > 0 && !r.Jump && r.LessonID != "test" {
			label := "重练 " + itoa(len(ids)) + " 个错词"
			if practice {
				label = "再练 " + itoa(len(ids)) + " 个"
			}
			if _, ok := quiet(c, tk, label); ok {
				a.startPractice(ids, "重练错词")
			}
		}

		switch {
		case r.Jump && r.JumpPass:
			// A pass has already marked the earlier lessons done, so the
			// next lesson of that book is the first one of this unit.
			nextID := a.Prog.NextLessonIn(r.Book)
			label := "开始这一段"
			if l, ok := domain.LessonByID(nextID); ok {
				label = "开始 · " + l.Title
			}
			btn, clicked := primary(c, tk, label, nextID != "")
			btn.Grow(1)
			if clicked && nextID != "" {
				a.result = nil
				a.startLesson(nextID)
			}
		case r.Jump:
			btn, clicked := primary(c, tk, "再试一次", true)
			btn.Grow(1)
			if clicked {
				a.result = nil
				if u, ok := domain.UnitByIndex(r.Unit); ok {
					a.startJumpTest(u)
				}
			}
			if _, ok := quiet(c, tk, "回到这一段"); ok {
				a.result = nil
				a.unitOpen = r.Unit
				a.goTo(ScreenUnit)
			}
		case r.LessonID == "test":
			btn, clicked := primary(c, tk, "回到题型测试", true)
			btn.Grow(1)
			if clicked {
				a.result = nil
				a.goTo(ScreenLab)
			}
			if _, ok := quiet(c, tk, "再测一次"); ok {
				a.startKindTest(nil)
			}
		case practice:
			// Back to the page the sitting was started from, not to a page
			// the learner never came from: a review begun on the shelf
			// returns to the shelf, one begun on the review page returns
			// there.
			back := a.returnTo
			if back != ScreenReview && back != ScreenWords {
				back = ScreenReview
			}
			label := "回到复习"
			if back == ScreenWords {
				label = "回到学过的词"
			}
			btn, clicked := primary(c, tk, label, true)
			btn.Grow(1)
			if clicked {
				a.result = nil
				a.goTo(back)
			}
		case hasNext:
			btn, clicked := primary(c, tk, "下一课 · "+next.Title, true)
			btn.Grow(1)
			if clicked {
				a.result = nil
				a.startLesson(next.ID)
			}
		default:
			btn, clicked := primary(c, tk, "回到首页", true)
			btn.Grow(1)
			if clicked {
				a.result = nil
				a.goHome()
			}
		}

		// A lesson that has a next lesson still needs a way home, but it
		// must not be the same words as the big button. It is a quiet
		// arrow back to the path, and only when the primary goes on.
		if !practice && !r.Jump && r.LessonID != "test" && hasNext {
			if _, ok := quiet(c, tk, "回到首页"); ok {
				a.result = nil
				a.goHome()
			}
		}
	})
}

// clock writes a duration as a length of time a person reads at a glance.
func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s < 60 {
		return itoa(s) + "s"
	}
	return itoa(s/60) + ":" + pad(s%60)
}

func pad(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// ink is the celebration: a burst of small paper from the middle of the
// page, in the page's own ink, not in rainbow colours. It reads as the page
// itself breaking into pieces for a moment, which suits a page with no colour
// to spare, and it is drawn on a layer that passes the pointer through, so it
// can never take a click from the result.
//
// Every piece is one keyframe sequence: a launch, gravity, a tumble and a
// fade. Nothing is drawn by a timer and no frame is asked for by the view, so
// the burst costs what the compositor makes of fifty-four small boxes.
func ink(c *ui.Context, tk design.Palette, started time.Time) {
	if design.Still() {
		// The burst is motion; a still frame would show it as paper
		// scattered across the middle of the page.
		return
	}
	elapsed := time.Since(started)
	if elapsed > 1400*time.Millisecond {
		return
	}
	layer := ui.Column(c).Absolute().Fill().PassThrough()
	layer.Children(func() {
		for i := 0; i < 54; i++ {
			piece := ui.Box(c).Key(i).Absolute().Size(pieceW(i), pieceH(i)).Radius(1.5)
			if i%7 == 0 {
				piece.Background(tk.Faint)
			} else {
				piece.Background(tk.Text)
			}
			piece.LeftPercent(50).TopPercent(34)

			prog := piece.Keyframes("burst", []ui.Keyframe{
				{Value: 0},
				{At: 1000 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
			}, ui.KeyframeOptions{})

			angle := (-90 + (float32(i%13)-6)*12.5) * math.Pi / 180
			dist := 190 + float32((i*37)%150)
			dx := float32(math.Cos(float64(angle))) * dist * prog
			dy := float32(math.Sin(float64(angle)))*dist*prog + 260*prog*prog

			piece.Translate(dx, dy).
				Rotate(float32((i*53)%360) + prog*float32(220+(i*71)%260)).
				Opacity(1 - prog*prog)
		}
	})
}

func pieceW(i int) float32 {
	if i%3 == 0 {
		return 5
	}
	return 4
}

func pieceH(i int) float32 {
	if i%5 == 0 {
		return 4
	}
	return 9
}
