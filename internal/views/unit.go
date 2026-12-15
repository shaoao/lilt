package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The unit page: the second level of the course. A unit is twelve lessons,
// which is a week of practice, so it gets a page of its own rather than a
// fold in a list a hundred rows long.

const lessonRowH = 62

func (a *App) unitPage(c *ui.Context, tk design.Palette) {
	u, ok := domain.UnitByIndex(a.unitOpen)
	if !ok {
		// The unit went away (a course rebuilt under a stale index); the
		// path is where a learner can always be put back.
		a.goHome()
		return
	}
	nextID := a.Prog.NextLessonIn(u.Book)
	done, total := a.unitProgress(u)
	ahead := false
	if next, ok := domain.LessonByID(nextID); ok {
		ahead = next.Unit < u.Index
	}

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.unitScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(12).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			head := ui.Column(c).FillWidth().Gap(14).Padding(20).Radius(design.RadiusCard).
				Background(tk.Surface).Border(1, tk.Border)
			head = skFrame(head, tk, 15)
			design.RiseIn(c, head)
			head.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						text(c, "第 "+itoa(unitPart(u))+" 单元", design.SizeMicro, 600, tk.Faint).
							LetterSpacing(1)
						text(c, u.Title, design.SizeTitle, 700, tk.Text)
						text(c, u.Subtitle+" · 约 "+unitHeaderTime(u),
							design.SizeCallout, 400, tk.Muted)
					})
					ui.Column(c).Shrink(0).AlignItems(ui.Center).Children(func() {
						stackRing(c, tk, float32(done)/float32(max(1, total)), 72, 6,
							itoa(done)+"/"+itoa(total))
					})
				})

				// One button, and it is the next unfinished lesson of this
				// unit — or the whole unit's worth of review when there is
				// none left. A unit further along offers its placement test
				// instead of a lesson it cannot open yet.
				if ahead {
					// A tap on a locked lesson does not scold; it points
					// here. The block glows and gives one small nod, which
					// is the whole answer to "why can I not open this?".
					hint := time.Since(a.jumpHintAt) < 1200*time.Millisecond
					block := ui.Column(c).Gap(10).Padding(16).Radius(14)
					bg := tk.Well
					if hint {
						bg = tk.WarmTint
						c.After(time.Until(a.jumpHintAt.Add(1200*time.Millisecond)) + time.Millisecond)
					}
					block.Background(block.AnimateColor("bg", bg, design.Cross)).
						Border(1, tk.Border)
					block = skFrame(block, tk, 12)
					if hint {
						nudge := block.Keyframes("jump-hint", []ui.Keyframe{
							{Value: 0},
							{At: 140 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
							{At: 520 * time.Millisecond, Value: 0, Ease: ui.EaseIn},
						}, ui.KeyframeOptions{Run: uint64(a.jumpHintAt.UnixNano())})
						block.Scale(1+0.02*nudge, 1+0.02*nudge)
					}
					block.Children(func() {
						text(c, "这一段还没解锁", design.SizeBody, 600, tk.Text)
						text(c, "完成上一段，或通过一次跳级测试，就可以直接从这里开始；通过后前面的课时都算学过。",
							design.SizeCaption, 400, tk.Muted)
						btn, clicked := primaryAt(c, tk, "跳级测试 · 上一段", true, 42)
						if clicked {
							a.startJumpTest(u)
						}
						_ = btn
					})
				} else if next, ok := unitNext(u, nextID, a); ok {
					btn, clicked := primary(c, tk, "继续 · "+next.Title, true)
					btn.FillWidth()
					if clicked {
						a.startLesson(next.ID)
					}
				} else if total > 0 {
					text(c, "这个单元已经学完了。复习会把它带回记忆曲线。",
						design.SizeCaption, 400, tk.Faint)
				}

				if a.note != "" && time.Since(a.noteAt) < 2600*time.Millisecond {
					text(c, a.note, design.SizeCaption, 500, tk.Warm)
				}
			})

			// The lessons, newest state first-class: a row says what it
			// is, what it holds, and what the learner made of it.
			list := ui.Column(c).FillWidth().Gap(2)
			design.RiseIn(c, list)
			list.Children(func() {
				for _, l := range u.Lessons {
					isDone := a.Prog.LessonDone(l.ID)
					// Only the lesson in front is open. The old "reached"
					// flag stayed true for every lesson after the next one.
					unlocked := isDone || l.ID == nextID || nextID == ""
					a.lessonRow(c, tk, l, isDone, l.ID == nextID, unlocked)
				}
			})
		})
	})
}

// unitPart is where a unit sits inside its own book, which is the number a
// learner reads. The index along the whole course is an implementation
// detail: nobody counts from the first exam word of a dictionary.
func unitPart(u domain.Unit) int {
	book, ok := domain.DictByID(u.Book)
	if !ok {
		return u.Index
	}
	for i, idx := range book.Units {
		if idx == u.Index {
			return i + 1
		}
	}
	return u.Index
}

// unitNext is the next lesson of the unit the path is on.
func unitNext(u domain.Unit, nextID string, a *App) (domain.Lesson, bool) {
	for _, l := range u.Lessons {
		if l.ID == nextID {
			return l, true
		}
	}
	return domain.Lesson{}, false
}

// lessonRow is one lesson on a unit page.
func (a *App) lessonRow(c *ui.Context, tk design.Palette, l domain.Lesson, done, current, unlocked bool) {
	row := ui.ButtonBase(c).Key(l.ID).FillWidth().Height(lessonRowH).
		PaddingY(9).PaddingX(8).Radius(14).Row().AlignItems(ui.Center).Gap(14)
	if unlocked {
		row.Cursor(ui.CursorPointer)
	}
	bg := ui.Transparent
	if row.Hovered() && unlocked {
		bg = tk.Surface
	}
	if current {
		bg = tk.Raised
	}
	if unlocked || current {
		row.Background(row.AnimateColor("bg", bg, design.Cross))
	}
	if tk.Sketch && (current || unlocked && row.Hovered()) {
		seed := skSeed(l.ID) + 2.2
		w := float32(1.45)
		a := float32(0.58)
		if current {
			row.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.15))
			w, a = 1.6, 0.66
		}
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			skStrokeOutline(p, r, 14, withAlpha(tk.Ink, a), w, seed)
		})
	}

	row.Children(func() {
		// The node.
		ui.Box(c).Size(40, 40).Shrink(0).Center().Children(func() {
			circle := ui.Box(c).Size(34, 34).Radius(17)
			switch {
			case done:
				circle.Background(tk.Raised)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						check(c, tk, 16, true, tk.Success)
					})
				})
			case current:
				circle.Background(tk.Ink)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, lucide.Play()).FontSize(13).TextColor(tk.InkText)
					})
				})
			default:
				circle.Background(ui.Transparent).Border(1.5, tk.Border)
				circle.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, lucide.Lock()).FontSize(12).TextColor(tk.Faint)
					})
				})
			}
		})

		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			title, weight := tk.Text, 500
			if !unlocked {
				title, weight = tk.Faint, 400
			}
			if current {
				weight = 600
			}
			text(c, l.Title, design.SizeBody, weight, title).SingleLine().NoWrap()
			sub := tk.Faint
			if current {
				sub = tk.Muted
			}
			text(c, l.Sub, design.SizeCaption, 400, sub).SingleLine().NoWrap()
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
			// How long the sitting is, which is the one thing a learner
			// plans an evening around.
			text(c, itoa(len(l.Words))+" 词", design.SizeMicro, 500, tk.Faint)
			if current {
				pill(c, tk, "继续", nil, tk.InkText, tk.Ink)
			} else if done {
				rec := a.Prog.Lessons[l.ID]
				// A hundred percent is a perfect run said in a longer
				// word, so the check stands for both.
				if rec.Perfect || rec.Best >= 0.999 {
					ui.Icon(c, lucide.Check()).FontSize(14).TextColor(tk.Success)
				} else {
					text(c, itoa(int(rec.Best*100))+"%", design.SizeCaption, 500, tk.Faint)
				}
			}
		})
	})

	if unlocked && row.Clicked() {
		a.startLesson(l.ID)
	} else if !unlocked && row.Clicked() {
		// Point at the placement test instead of explaining the lock: the
		// block above is the way through, so it is the thing that moves —
		// and the page glides back to it if the row was below the fold.
		a.jumpHintAt = time.Now()
		a.unitScroll.ScrollTo(0, 0, ui.Smooth)
	}
}

// unitHeaderTime is a small helper used by the path when it needs to say how
// long a unit takes, without pretending to know the learner's pace.
func unitHeaderTime(u domain.Unit) string {
	words := 0
	for _, l := range u.Lessons {
		words += len(l.Words)
	}
	// Each word gets roughly one and a half questions, and a question takes
	// about fifteen seconds with its feedback.
	minutes := words * 3 / 2 * 15 / 60
	if minutes < 1 {
		return "<1 分钟"
	}
	return itoa(minutes) + " 分钟"
}
