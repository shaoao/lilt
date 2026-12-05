package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// home is the path: today at the top, then the course as a walk down the
// page.
func (a *App) home(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.homeScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(28).AlignSelf(ui.Center).Children(func() {
			a.today(c, tk)
			a.path(c, tk)
		})
	})
}

// today is the one card a learner sees first: what to do next, and what
// they have already done.
func (a *App) today(c *ui.Context, tk design.Palette) {
	now := time.Now()
	done := a.Prog.DoneCount()
	all := len(domain.AllLessons())
	nextID := a.Prog.NextLessonID()
	due := a.Prog.DueCount(now)

	box := card(c, tk).Padding(22).Gap(18)
	design.RiseIn(c, box)

	box.Children(func() {
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				text(c, "继续学习", design.SizeCaption, 600, tk.Faint).LetterSpacing(0.6)
				if nextID == "" {
					text(c, "整个课程已学完", design.SizeHeadline, 700, tk.Text)
					text(c, "复习会按记忆曲线把旧词带回来。", design.SizeCallout, 400, tk.Muted)
				} else {
					lesson, _ := domain.LessonByID(nextID)
					unit := unitOf(lesson)
					text(c, lesson.Title, design.SizeHeadline, 700, tk.Text)
					text(c, "第 "+itoa(unit.Index)+" 单元 · "+unit.Title+" · "+itoa(len(lesson.Words))+" 个词",
						design.SizeCallout, 400, tk.Muted)
				}
				// The row only exists once there is something to say. A
				// first run is met with a lesson to start, not with two
				// zeros to feel behind on.
				if a.Prog.Streak > 0 || a.Prog.KnownCount() > 0 {
					ui.Row(c).Gap(8).Height(28).Children(func() {
						if a.Prog.Streak > 0 {
							pill(c, tk, "连续 "+itoa(a.Prog.Streak)+" 天", lucide.Flame(), tk.Warm, tk.WarmTint)
						}
						if n := a.Prog.KnownCount(); n > 0 {
							pill(c, tk, itoa(n)+" 个词", nil, tk.Muted, tk.Well)
						}
					})
				}
			})

			// The ring is the course, not the lesson: a lesson's progress
			// is already a bar inside it, and two bars at once is one too
			// many.
			ui.Column(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
				stackRing(c, tk, float32(done)/float32(all), 76, 6, itoa(done)+"/"+itoa(all))
			})
		})

		a.todayActions(c, tk, nextID, due)
	})
}

// todayActions is the row of things to start, which changes with what is
// actually waiting.
func (a *App) todayActions(c *ui.Context, tk design.Palette, nextID string, due int) {
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		if nextID != "" {
			btn, clicked := primary(c, tk, "开始 · "+lessonLength(nextID), true)
			btn.Grow(1)
			if clicked {
				a.startLesson(nextID)
			}
		} else {
			btn, clicked := primary(c, tk, "复习今天的词", due > 0)
			btn.Grow(1)
			if clicked {
				a.startReview()
			}
		}
		if due > 0 {
			cnt := "复习 " + itoa(due)
			out := ui.ButtonBase(c).Height(52).PaddingX(20).Radius(16).
				Row().AlignItems(ui.Center).Justify(ui.Center).Gap(8).
				Cursor(ui.CursorPointer)
			out.Border(1, tk.Border).Background(tk.Surface)
			pressPose(out)
			out.Children(func() {
				ui.Icon(c, lucide.Repeat()).FontSize(15).TextColor(tk.Text)
				text(c, cnt, design.SizeCallout, 500, tk.Text)
			})
			if out.Clicked() {
				a.startReview()
			}
		}
	})
}

// The path is built from rows of two fixed heights, so a long course costs
// the same to draw as a short one: only the unit that is open shows rows.
const (
	unitHeaderH = 96
	lessonRowH  = 62
	unitGapH    = 1.5
)

// path is the course, drawn as a timeline: one spine, one station a unit.
//
// The course is long — near a hundred units — so a unit shows its lessons
// only while it is open, and the one the learner is working through is open
// by default. That keeps the whole road visible without drawing every stone
// of it on every frame, and it makes the path something to walk rather than
// something to scroll past.
func (a *App) path(c *ui.Context, tk design.Palette) {
	nextID := a.Prog.NextLessonID()
	reached := false

	current := 0
	if l, ok := domain.LessonByID(nextID); ok {
		current = l.Unit
	}
	open := a.openUnit
	if open == 0 {
		open = current
	}

	spine := ui.Column(c).FillWidth().Gap(0).PaddingLeft(4)
	design.RiseIn(c, spine)

	spine.Draw(func(p *ui.Painter, r ui.Rect) {
		// The spine is dashed, so it reads as a direction rather than a
		// border: something to walk, not something to cross.
		x := r.X + 26
		for y := r.Y + 34; y < r.Y+r.H-24; y += 14 {
			p.Line(x, y, x, min(y+7, r.Y+r.H-24), 2, tk.Border)
		}
	})

	spine.Children(func() {
		// The path opens where the learner stands, not where the course
		// began: a hundred units of history above the next lesson is a
		// hundred units of scrolling to reach it. What is behind folds
		// into one line that opens it back up.
		if !a.showHistory && current > 1 {
			a.historyRow(c, tk, current-1)
		}
		for _, u := range domain.Units {
			if !a.showHistory && u.Index < current {
				continue
			}
			done, total := a.unitProgress(u)
			if unitHeader(c, tk, u, done, total, u.Index == open) {
				if u.Index == open {
					a.openUnit = -1
				} else {
					a.openUnit = u.Index
				}
			}
			if u.Index == open {
				for _, l := range u.Lessons {
					if l.ID == nextID {
						reached = true
					}
					unlocked := reached || a.Prog.LessonDone(l.ID)
					a.lessonRow(c, tk, l, a.Prog.LessonDone(l.ID), l.ID == nextID, unlocked)
				}
			} else if u.Index == current {
				// A closed unit still has to say where the next lesson
				// is, or the path hides the one thing worth finding.
				reached = true
			}
			gap(c, unitGapH)
		}
	})
}

// historyRow is everything behind the learner, folded into one line.
func (a *App) historyRow(c *ui.Context, tk design.Palette, units int) {
	row := ui.ButtonBase(c).Key("history").FillWidth().Height(44).PaddingX(12).
		Radius(12).Row().AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", tk.Surface, design.Cross))
	}
	row.Children(func() {
		ui.Icon(c, lucide.ChevronUp()).FontSize(14).TextColor(tk.Faint)
		text(c, "前面还有 "+itoa(units)+" 个单元", design.SizeCaption, 500, tk.Faint)
		ui.Spacer(c).Grow(1)
		text(c, "展开", design.SizeCaption, 500, tk.Muted)
	})
	if row.Clicked() {
		a.showHistory = true
	}
}

// unitProgress counts the lessons of a unit the learner has finished.
func (a *App) unitProgress(u domain.Unit) (done, total int) {
	for _, l := range u.Lessons {
		if a.Prog.LessonDone(l.ID) {
			done++
		}
	}
	return done, len(u.Lessons)
}

// lessonRow is one lesson on the path.
func (a *App) lessonRow(c *ui.Context, tk design.Palette, l domain.Lesson, done, current, unlocked bool) {
	row := ui.ButtonBase(c).Key(l.ID).FillWidth().Height(lessonRowH).
		PaddingY(9).PaddingX(4).Radius(14).Row().AlignItems(ui.Center).Gap(16)
	if unlocked {
		row.Cursor(ui.CursorPointer)
	}
	if row.Hovered() && unlocked {
		row.Background(row.AnimateColor("bg", tk.Surface, design.Cross))
	}

	row.Children(func() {
		// The node.
		ui.Box(c).Size(44, 44).Shrink(0).Center().Children(func() {
			circle := ui.Box(c).Size(44, 44).Radius(22)
			switch {
			case done:
				circle.Background(tk.Raised)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						check(c, tk, 20, true, tk.Muted)
					})
				})
			case current:
				circle.Background(tk.Ink)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, lucide.Play()).FontSize(15).TextColor(tk.InkText)
					})
				})
			default:
				circle.Background(ui.Transparent).Border(1.5, tk.Border)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, lucide.Lock()).FontSize(13).TextColor(tk.Faint)
					})
				})
			}
		})

		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			title := tk.Text
			weight := 500
			if !unlocked {
				title, weight = tk.Faint, 400
			}
			if current {
				weight = 600
			}
			text(c, l.Title, design.SizeBody, weight, title)
			sub := tk.Faint
			if current {
				sub = tk.Muted
			}
			text(c, l.Sub, design.SizeCaption, 400, sub)
		})

		if current {
			ui.Row(c).Shrink(0).Children(func() {
				pill(c, tk, "继续", nil, tk.InkText, tk.Ink)
			})
		} else if done {
			rec := a.Prog.Lessons[l.ID]
			// A hundred percent is a perfect run said in a longer word,
			// so the check stands for both and the number is only ever
			// the shortfall worth knowing about.
			if rec.Perfect || rec.Best >= 0.999 {
				ui.Icon(c, lucide.Check()).FontSize(14).TextColor(tk.Success)
			} else {
				text(c, itoa(int(rec.Best*100))+"%", design.SizeCaption, 500, tk.Faint)
			}
		}
	})

	if unlocked && row.Clicked() {
		a.startLesson(l.ID)
	}
}

// unitHeader opens a unit on the path.
// unitHeader opens a unit on the path, and is the door into its lessons.
// It reports whether it was clicked.
func unitHeader(c *ui.Context, tk design.Palette, u domain.Unit, done, total int, open bool) bool {
	row := ui.ButtonBase(c).Key("unit" + itoa(u.Index)).FillWidth().Height(unitHeaderH).
		PaddingTop(22).PaddingBottom(10).PaddingX(4).Radius(14).
		AlignItems(ui.Center).Row().Gap(10).Cursor(ui.CursorPointer)
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", tk.Surface, design.Cross))
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			text(c, "第 "+itoa(u.Index)+" 单元", design.SizeMicro, 600, tk.Faint).LetterSpacing(1)
			text(c, u.Title, 20, 700, tk.Text)
			text(c, u.Subtitle, design.SizeCaption, 400, tk.Muted)
		})
		// How much of the unit is behind the learner, so a folded unit
		// still says where it stands.
		text(c, itoa(done)+"/"+itoa(total), design.SizeCaption, 500, tk.Faint).Shrink(0)
		chevron := ui.Icon(c, lucide.ChevronDown()).FontSize(15).TextColor(tk.Faint)
		rotate := float32(0)
		if open {
			rotate = 180
		}
		chevron.Rotate(chevron.AnimateTo("open", rotate, design.Settle))
	})

	if row.Clicked() && !open {
		return true
	}
	return false
}

// stackRing draws a ring with a number in its middle.
func stackRing(c *ui.Context, tk design.Palette, p float32, size, width float32, label string) ui.Element {
	box := ui.Box(c).Size(size, size).Center()
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := r.W/2 - width/2
		pt.StrokePath(arc(cx, cy, rad, 0, 359.9), width, tk.Well)
		v := box.AnimateTo("ring", min(max(p, 0), 1), design.Settle)
		if v > 0.002 {
			pt.StrokePath(arc(cx, cy, rad, -90, -90+360*v), width, tk.Ink)
		}
	})
	box.Children(func() {
		ui.Box(c).Fill().Center().Children(func() {
			text(c, label, design.SizeCaption, 600, tk.Muted)
		})
	})
	return box
}

// lessonLength is how long the next lesson takes, to the nearest minute,
// which is the only unit of time a learner actually plans with.
func lessonLength(id string) string {
	lesson, ok := domain.LessonByID(id)
	if !ok {
		return "开始"
	}
	// Each word gets roughly one and a half questions, and a question
	// takes about fifteen seconds with its feedback.
	minutes := len(lesson.Words) * 3 / 2 * 15 / 60
	if minutes < 1 {
		return "<1 分钟"
	}
	return itoa(minutes) + " 分钟"
}

// unitOf returns the unit a lesson belongs to.
func unitOf(l domain.Lesson) domain.Unit {
	for _, u := range domain.Units {
		for _, x := range u.Lessons {
			if x.ID == l.ID {
				return u
			}
		}
	}
	return domain.Unit{}
}
