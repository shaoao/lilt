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
	book, _ := a.dict()
	done, all := a.bookDone(book.ID), len(domain.LessonsIn(book.ID))
	nextID := a.Prog.NextLessonID()
	due := a.Prog.DueCount(now)

	box := card(c, tk).Padding(22).Gap(18)
	design.RiseIn(c, box)

	box.Children(func() {
		if tk.Sketch {
			// A strip of washi tape holds the day's card to the page, with a
			// terracotta spark in the far corner.
			skPin(c, sketchTape, 78, 23, 20, -12, false, tk.Warm, 0.9, -7)
			skPin(c, sketchSpark, 20, 20, 16, 16, true, tk.Accent, 0.62, 10)
		}
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, "继续学习", design.SizeCaption, 600, tk.Faint).LetterSpacing(0.6)
					ui.Spacer(c).Grow(1)
					if _, clicked := tagButton(c, tk, "weekopen", "周报", lucide.CalendarDays()); clicked {
						a.openWeekly()
					}
				})
				if nextID == "" {
					text(c, "这本书学完了", design.SizeHeadline, 700, tk.Text)
					text(c, "复习会按记忆曲线把旧词带回来，或者换一本继续。", design.SizeCallout, 400, tk.Muted)
				} else {
					lesson, _ := domain.LessonByID(nextID)
					unit := unitOf(lesson)
					text(c, lesson.Title, design.SizeHeadline, 700, tk.Text)
					text(c, unit.Title+" · "+unit.Stage+" · "+itoa(len(lesson.Words))+" 个词",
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
// actually waiting. A finished book is not a dead end: the way on is the
// shelf, so that is what the card offers.
func (a *App) todayActions(c *ui.Context, tk design.Palette, nextID string, due int) {
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		if nextID != "" {
			btn, clicked := primary(c, tk, "开始 · "+lessonLength(nextID), true)
			btn.Grow(1)
			if clicked {
				a.startLesson(nextID)
			}
		} else if due > 0 {
			btn, clicked := primary(c, tk, "复习今天的词", true)
			btn.Grow(1)
			if clicked {
				a.startReview()
			}
		} else {
			btn, clicked := primary(c, tk, "去词库挑一本", true)
			btn.Grow(1)
			if clicked {
				a.goTo(ScreenBooks)
			}
		}
		if due > 0 && nextID != "" {
			cnt := "复习 " + itoa(due)
			out := ui.ButtonBase(c).Height(52).PaddingX(20).Radius(16).
				Row().AlignItems(ui.Center).Justify(ui.Center).Gap(8).
				Cursor(ui.CursorPointer)
			out.Border(1, tk.Border).Background(tk.Surface)
			out = skFrame(out, tk, 14)
			pressPose(out)
			out.Children(func() {
				ui.Icon(c, lucide.Repeat()).FontSize(15).TextColor(tk.Text)
				text(c, cnt, design.SizeCallout, 500, tk.Text)
				if tk.Festive {
					festiveBellAt(c, tk, 52, cnt)
				}
			})
			if out.Clicked() {
				a.startReview()
			}
		}
	})
}

// The path is built from rows of fixed heights, so a long course costs the
// same to draw as a short one.
const unitCardH = 92

// path is the course at its first level: one card a unit, each a door into
// its own page. A unit is twelve lessons, which is a week of practice, so
// the top level stays short enough to read at a glance and the lessons live
// one level down where they belong.
func (a *App) path(c *ui.Context, tk design.Palette) {
	book, _ := a.dict()
	nextID := a.Prog.NextLessonID()
	current := 0
	if l, ok := domain.LessonByID(nextID); ok {
		current = l.Unit
	}

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		// The book line: which word list the path is walking, and the way
		// to change it. It is the only control at this level, so it sits
		// above the units rather than inside any one of them.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			if tk.Sketch {
				ui.Image(c, sketchStar).Size(14, 14).TextColor(tk.Accent).Opacity(0.75).
					Rotate(-8).IgnoreInput(true)
			}
			text(c, "学习路径", design.SizeCaption, 600, tk.Faint).LetterSpacing(0.6)
			ui.Spacer(c).Grow(1)
			b := ui.ButtonBase(c).Key("books").Height(30).PaddingX(10).Radius(9).
				Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			if b.Hovered() {
				b.Background(b.AnimateColor("bg", hoverFill(tk), design.Cross))
			}
			smallTip(c, tk, b, "词库")
			b.Label("词库")
			b.Children(func() {
				text(c, book.Title, design.SizeCaption, 600, tk.Muted)
				ui.Icon(c, lucide.ChevronRight()).FontSize(13).TextColor(tk.Faint)
			})
			if b.Clicked() {
				a.goTo(ScreenBooks)
			}
		})

		for _, u := range domain.Units {
			if u.Book != book.ID {
				continue
			}
			done, total := a.unitProgress(u)
			if a.unitCard(c, tk, u, done, total, u.Index == current) {
				a.unitOpen = u.Index
				a.goTo(ScreenUnit)
			}
		}
	})
}

// unitCard is one unit at the top level: what it is, how much of it is done,
// and whether it is where the learner stands.
func (a *App) unitCard(c *ui.Context, tk design.Palette, u domain.Unit, done, total int, current bool) bool {
	row := ui.ButtonBase(c).Key("unit" + itoa(u.Index)).FillWidth().Height(unitCardH).
		Padding(16).Radius(design.RadiusCard).Row().AlignItems(ui.Center).Gap(16).
		Cursor(ui.CursorPointer)
	// The card's name for anything that has to find it without eyes.
	row.Label("第 " + itoa(unitPart(u)) + " 单元")
	row.Border(1, tk.Border)
	bg := tk.Surface
	if current {
		bg = tk.Raised
	}
	row.Background(row.AnimateColor("bg", bg, design.Cross))
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", hoverFill(tk), design.Cross))
	}
	if current {
		row = skFrameStrong(row, tk, 15)
	} else {
		row = skFrame(row, tk, 15)
	}
	pressPose(row)

	row.Children(func() {
		// The number, or a check when the unit is behind the learner.
		badge := ui.Box(c).Size(40, 40).Radius(12).Center().Shrink(0)
		if done == total && total > 0 {
			badge.Background(tk.Well)
			badge.Children(func() {
				check(c, tk, 18, true, tk.Success)
			})
		} else if current {
			badge.Background(tk.Ink)
			badge.Children(func() {
				ui.Icon(c, lucide.Play()).FontSize(14).TextColor(tk.InkText)
			})
		} else {
			badge.Background(tk.Well)
			badge.Children(func() {
				text(c, itoa(unitPart(u)), 15, 600, tk.Muted)
			})
		}

		ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
			text(c, u.Title, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
			sub := u.Subtitle
			if u.Stage != "" {
				sub = u.Stage + " · " + sub
			}
			text(c, sub, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
			if total > 0 {
				bar(c, tk, float32(done)/float32(total), "unit"+itoa(u.Index))
			}
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, itoa(done)+"/"+itoa(total), design.SizeCaption, 500, tk.Faint)
			ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
		})
	})
	return row.Clicked()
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

// stackRing draws a ring with a number in its middle.
func stackRing(c *ui.Context, tk design.Palette, p float32, size, width float32, label string) ui.Element {
	box := ui.Box(c).Size(size, size).Center()
	if tk.Sketch {
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			rad := r.W/2 - width/2 - 1
			skOvalStroke(pt, cx, cy, rad, 0, 376, width*0.8, tk.Well, 2.1)
			skOvalStroke(pt, cx, cy, rad+0.8, 3.2, 370, width*0.42,
				skOpaque(tk.Surface, tk.Ink, 0.18), 5.6)
			v := box.AnimateTo("ring", min(max(p, 0), 1), design.Settle)
			if v > 0.002 {
				skOvalStroke(pt, cx, cy, rad, -90, -90+360*v, width, tk.Accent, 4.4)
				skOvalStroke(pt, cx, cy, rad, -88, -90+360*v, width*0.42,
					skOpaque(tk.Surface, tk.Ink, 0.34), 9.7)
			}
		})
		return stackRingText(box, c, tk, label)
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := r.W/2 - width/2
		pt.StrokePolyline(skArcPts(cx, cy, rad, 0, 359.9), width, tk.Well)
		v := box.AnimateTo("ring", min(max(p, 0), 1), design.Settle)
		if v > 0.002 {
			pt.StrokePolyline(skArcPts(cx, cy, rad, -90, -90+360*v), width, tk.Accent)
		}
	})
	return stackRingText(box, c, tk, label)
}

// stackRingText puts the caption in the middle of a stack ring.
func stackRingText(box ui.Element, c *ui.Context, tk design.Palette, label string) ui.Element {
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

// dict is the word book the path is walking, falling back to the opening if
// the record names one that no longer exists.
func (a *App) dict() (domain.Dict, bool) {
	if d, ok := domain.DictByID(a.Prog.Settings.Book); ok {
		return d, true
	}
	return domain.DictByID(domain.BookIntro)
}

// bookDone is how many lessons of a book are finished.
func (a *App) bookDone(book string) int {
	n := 0
	for _, l := range domain.LessonsIn(book) {
		if a.Prog.LessonDone(l.ID) {
			n++
		}
	}
	return n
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
