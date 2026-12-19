package views

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/speecher"
)

// courseLessonPage is one lesson: its head, a rail of steps, and the steps
// themselves as prose, tables, a dialogue, word cards and exercises.
//
// The page is built from the blocks the speecher package parsed, not from
// the site's HTML, so every mark a learner can make — looking a word up,
// hearing it, writing an answer, revealing a key — is drawn in Lilt's own
// type and springs.

func (a *App) courseLessonPage(c *ui.Context, tk design.Palette) {
	ink := courseColors(tk)
	l := a.courseLesson
	if a.courseLessonBusy && !a.courseLessonLoaded {
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.courseDetailScroll).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(12).PaddingBottom(64).
				Gap(16).AlignSelf(ui.Center).Children(func() {
				a.courseHead(c, tk, ink, l)
				a.loadingPanel(c, tk, ink, "正在打开课程…",
					"正文、表格、对话与练习正在从 speecher.org 加载；打开过的课程会缓存在本地。")
				c.After(80 * time.Millisecond)
			})
		})
		return
	}
	if a.courseLessonErr != "" && !a.courseLessonLoaded {
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.courseDetailScroll).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(12).PaddingBottom(64).
				Gap(16).AlignSelf(ui.Center).Children(func() {
				a.courseHead(c, tk, ink, l)
				box := card(c, tk).FillWidth().Padding(24).Gap(10)
				box.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
						text(c, "这一课没有打开", design.SizeCallout, 600, tk.Text)
					})
					text(c, a.courseLessonErr, design.SizeCaption, 400, tk.Muted)
					retry, clicked := tagButton(c, tk, "course-again", "再试一次", lucide.RotateCw())
					retry.AlignSelf(ui.Start)
					if clicked {
						slug := a.courseSlug
						if slug != "" {
							a.courseSlug = ""
							a.openCourseLesson(slug)
						}
					}
					back, clickedBack := tagButton(c, tk, "course-list", "返回课程列表", lucide.ChevronLeft())
					back.AlignSelf(ui.Start)
					if clickedBack {
						a.courseBack()
					}
				})
			})
		})
		return
	}
	if !a.courseLessonLoaded {
		return
	}

	winW, _ := c.Size()
	sidebar := a.courseSidebarOn() && winW >= 1000 && len(l.Steps) > 1
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().FillHeight().
		AlignItems(ui.Stretch).Children(func() {
		if sidebar {
			a.courseSidebarPane(c, tk, ink, l)
		}
		scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).AlignSelf(ui.Stretch).
			TrackScroll(&a.courseDetailScroll)
		var originY float32
		scroll.Children(func() {
			ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(10).PaddingBottom(72).
				Gap(18).AlignSelf(ui.Center).Children(func() {
				origin := ui.Box(c).FillWidth().Height(0)
				a.courseHead(c, tk, ink, l)
				a.courseRail(c, tk, ink, l)
				for i, step := range l.Steps {
					a.courseSection(c, tk, ink, l, step, i)
				}
				a.courseFinish(c, tk, ink, l)
				ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
					text(c, "课程内容来自 speecher.org。这一页的排版、查词与发音为 Lilt 重新制作。",
						design.SizeMicro, 400, tk.Faint)
				})
				originY = origin.Bounds().Y
			})
		})
		a.courseContentTop = originY
		a.courseApplyResume(c)
		a.courseTrackSteps(scroll)
		moving := a.scrollMoved(a.courseDetailScroll.Y) || a.courseAudioPlaying()
		a.liveClock(c, liveCourse, moving)
		a.courseNoteProgress(c)

		if a.courseDetailScroll.Scrolling() {
			c.AnimationFrame()
		}
	})
	a.courseFilterSheet(c, tk, ink)
	if a.courseFilterOpen {
		c.AnimationFrame()
	}
}

// courseSidebarOn reports whether the outline pane is shown. It starts on:
// a lesson is nine steps long, and a list of them is the map a reader wants
// beside the page.
func (a *App) courseSidebarOn() bool {
	if !a.courseSidebarInit {
		a.courseSidebarInit = true
		a.courseSidebar = true
	}
	return a.courseSidebar
}

// courseAudioPlaying reports whether a recording is moving on its own, which
// keeps the study clock alive while a learner listens without scrolling.
func (a *App) courseAudioPlaying() bool {
	return a.courseAudioPlayer != nil && a.courseAudioPlayer.Playing()
}

// courseSidebarPane is the lesson outline: every step, its number or its
// check, and the one being read. Pressing a step scrolls the page to it.
// The pane can be folded away with the control in its header.
func (a *App) courseSidebarPane(c *ui.Context, tk design.Palette, ink listenInk,
	l speecher.CourseLesson) {
	ui.Column(c).Width(236).Shrink(0).FillHeight().PaddingRight(14).PaddingTop(10).
		PaddingBottom(60).Children(func() {
		box := card(c, tk).FillWidth().FillHeight().Padding(8).Gap(2)
		box.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Padding(6, 8, 6, 8).Children(func() {
				ui.Icon(c, lucide.ListChecks()).FontSize(13).TextColor(ink.text(tk))
				text(c, "课程目录", design.SizeMicro, 600, ink.text(tk))
				ui.Spacer(c).Grow(1)
				hide := tap(c).Key("courseside-hide").Size(24, 24).Radius(7).Center().
					Cursor(ui.CursorPointer)
				if hide.Hovered() {
					hide.Background(hoverWash(tk))
				}
				hide.Label("隐藏目录")
				smallTip(c, tk, hide, "隐藏目录")
				hide.Children(func() {
					ui.Icon(c, lucide.PanelLeftClose()).FontSize(13).TextColor(tk.Faint)
				})
				if hide.Clicked() {
					a.courseSidebar = false
					c.Invalidate()
				}
			})
			ui.Row(c).FillWidth().Padding(0, 8, 4, 8).Gap(5).Children(func() {
				text(c, "已完成 "+itoa(a.courseDoneCount())+" / "+itoa(len(l.Steps))+" 步",
					design.SizeMicro, 500, tk.Faint)
			})
			ui.Box(c).FillWidth().Height(1).Background(tk.Border).MarginBottom(4)
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.courseSideScroll).
				Children(func() {
					ui.Column(c).FillWidth().Gap(1).Children(func() {
						for i, step := range l.Steps {
							i, step := i, step
							key := courseStepKey(l.Slug, step, i)
							done := a.courseDone[key]
							on := a.courseCurrent == i
							row := tap(c).Key("courseside:" + key).FillWidth().Height(38).
								PaddingX(7).Radius(8).Row().AlignItems(ui.Center).Gap(8).
								Cursor(ui.CursorPointer)
							bg := ui.Transparent
							if on {
								bg = ink.tint
							} else if row.Hovered() {
								bg = tk.Well
							}
							row.Background(row.AnimateColor("bg", bg, design.Cross))
							pressPose(row)
							row.Label("跳到" + step.Title)
							row.Children(func() {
								badge := ui.Box(c).Size(20, 20).Radius(6).Center().Shrink(0)
								if done {
									badge.Background(ink.tint)
								} else {
									badge.Background(tk.Well)
								}
								badge.Children(func() {
									if done {
										ui.Icon(c, lucide.Check()).FontSize(11).TextColor(ink.text(tk))
									} else {
										text(c, itoa(i+1), 10, 700,
											pick(tk.Faint, ink.text(tk), on))
									}
								})
								ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
									text(c, step.Title, design.SizeMicro, pickN(500, 650, on),
										pick(tk.Muted, tk.Text, on)).MaxLines(1).Ellipsis("…")
									if step.Minutes > 0 {
										text(c, itoa(step.Minutes)+" 分钟", 9, 400, tk.Faint)
									}
								})
								if on {
									ui.Box(c).Size(5, 5).Radius(3).Background(ink.bright).Shrink(0)
								}
							})
							if row.Clicked() {
								a.courseJump = key
								a.courseJumpTry = 0
								c.Invalidate()
							}
						}
					})
				})
		})
	})
}

// courseHead is the lesson's title block: which lesson it is, what it
// promises, and what reading it costs.
func (a *App) courseHead(c *ui.Context, tk design.Palette, ink listenInk,
	l speecher.CourseLesson) {
	lvInk := levelInk(tk, l.Level)
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		if len(l.Steps) > 0 {
			a.courseResumeBanner(c, tk, ink, l)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if l.Level != "" {
				ui.Box(c).Height(24).PaddingX(9).Radius(7).Center().Background(lvInk.tint).
					Children(func() {
						text(c, strings.ToUpper(l.Level), 10, 700, lvInk.text(tk))
					})
			}
			if l.No > 0 {
				text(c, "第 "+itoa(l.No)+" 课", design.SizeCaption, 600, tk.Faint)
			}
			if l.Tag != "" {
				chip(c, tk, l.Tag, nil, tk.Muted, tk.Well)
			}
			if l.Minutes > 0 {
				pill(c, tk, "核心约 "+itoa(l.Minutes)+" 分钟", lucide.Clock(), tk.Muted, tk.Well)
			}
			if len(l.Steps) > 0 {
				pill(c, tk, itoa(len(l.Steps))+" 个步骤", lucide.ListChecks(), tk.Muted, tk.Well)
			}
			ui.Spacer(c).Grow(1)
			if winW, _ := c.Size(); winW >= 1000 && len(l.Steps) > 1 {
				label := "隐藏目录"
				if !a.courseSidebarOn() {
					label = "显示目录"
				}
				if _, clicked := tagButton(c, tk, "course-side-toggle", label,
					pickIcon(lucide.PanelLeftClose(), lucide.PanelLeftOpen(), !a.courseSidebarOn())); clicked {
					a.courseSidebar = !a.courseSidebarOn()
					c.Invalidate()
				}
			}
		})
		text(c, l.Title, design.SizeTitle, 700, tk.Text).LineHeight(1.2)
		if len(l.Steps) > 1 {
			a.coursePositionStrip(c, tk, ink, l)
		}
		if l.Goal != "" {
			goal := ui.Column(c).FillWidth().Padding(14, 16).Radius(14).
				Background(ink.tint).Gap(4)
			goal.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, lucide.Target()).FontSize(12).TextColor(ink.text(tk))
					text(c, "完成本课后你将能够", design.SizeMicro, 600, ink.text(tk)).
						LetterSpacing(0.3)
				})
				text(c, l.Goal, design.SizeCallout, 500, tk.Text).LineHeight(1.55)
			})
		}
		if len(l.Intro) > 0 {
			box := card(c, tk).FillWidth().Padding(16).Gap(10)
			box.Children(func() {
				a.courseBlocks(c, tk, ink, l.Intro, l.Slug, "intro")
			})
		}
	})
}

// courseResumeBanner is the lesson's way back: the step the reader stopped
// on, and one press to return to it. It sits at the very top because that
// is where a learner looks when a page opens somewhere other than the top.
func (a *App) courseResumeBanner(c *ui.Context, tk design.Palette, ink listenInk,
	l speecher.CourseLesson) {
	rec := a.Prog.CourseRecordOf(l.Slug)
	if rec.Step == "" || (rec.Index == 0 && rec.Offset <= 1 && len(rec.Done) == 0) {
		return
	}
	idx := rec.Index
	if idx < 0 || idx >= len(l.Steps) {
		idx = 0
	}
	step := l.Steps[idx]
	title := rec.Title
	if step.Title != "" {
		title = step.Title
	}
	atSpot := a.courseResumeDone && a.courseCurrent == idx &&
		a.courseDetailScroll.Y > 4
	box := card(c, tk).FillWidth().Padding(11, 14).Gap(11).Row().
		AlignItems(ui.Center)
	if !tk.Sketch {
		box.Background(ink.tint)
	}
	box.Children(func() {
		ui.Box(c).Size(32, 32).Radius(10).Center().Shrink(0).
			Background(pick(tk.Surface, ink.tint, !tk.Sketch)).Children(func() {
			ui.Icon(c, lucide.Bookmark()).FontSize(15).TextColor(ink.text(tk))
		})
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, "继续上次学习", design.SizeMicro, 650, ink.text(tk)).
					LetterSpacing(0.3)
				if rec.Complete {
					chip(c, tk, "已完成", lucide.Check(), tk.Success, tk.SuccessTint)
				}
			})
			text(c, "第 "+itoa(idx+1)+" 步 · "+title, design.SizeBody, 600, tk.Text).
				MaxLines(1).Ellipsis("…")
			if atSpot {
				text(c, "已经回到上次停下的位置", design.SizeMicro, 400, tk.Muted)
			}
		})
		resume := tap(c).Key("course-resume-go").Height(32).PaddingX(14).Radius(9).
			Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
			Background(ink.text(tk))
		pressPose(resume)
		resume.Label("继续第 " + itoa(idx+1) + " 步")
		resume.Children(func() {
			fg := ui.RGB(255, 255, 255)
			if tk.Dark {
				fg = ink.deep
			}
			text(c, "继续", design.SizeCaption, 650, fg)
			ui.Icon(c, lucide.ArrowRight()).FontSize(12).TextColor(fg)
		})
		if resume.Clicked() {
			a.courseResumeStep = rec.Step
			a.courseResumeIndex = idx
			a.courseResumeOffset = rec.Offset
			a.courseResumeDone = false
			a.courseResumeTry = 0
			c.After(40 * time.Millisecond)
			c.Invalidate()
		}
		if top, clicked := tagButton(c, tk, "course-resume-top", "从头开始", lucide.ArrowUp()); clicked {
			_ = top
			a.courseDetailScroll.ScrollTo(0, 0, design.Settle)
			a.courseCurrent = 0
			a.courseStepEnterIdx = 0
			a.courseStepEnter = time.Now()
			a.courseResumeDone = true
			a.courseJump = ""
			c.Invalidate()
		}
	})
}

// coursePositionStrip is 当前位置: the step being read, one little bar for
// each step (filled when done, tinted when here, quiet ahead), and what is
// left to read. It is the lesson's map at a glance, under its title.
func (a *App) coursePositionStrip(c *ui.Context, tk design.Palette, ink listenInk,
	l speecher.CourseLesson) {
	n := len(l.Steps)
	cur := a.courseCurrent
	if cur < 0 || cur >= n {
		cur = 0
	}
	done := a.courseDoneCount()
	box := card(c, tk).FillWidth().Padding(11, 14).Gap(7)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, lucide.MapPin()).FontSize(12).TextColor(ink.text(tk))
			text(c, "当前位置", design.SizeMicro, 600, ink.text(tk))
			text(c, "第 "+itoa(cur+1)+" / "+itoa(n)+" 步 · "+l.Steps[cur].Title,
				design.SizeCaption, 500, tk.Text).MaxLines(1).Ellipsis("…")
			ui.Spacer(c).Grow(1)
			left := "已完成 " + itoa(done) + " / " + itoa(n)
			if mins := a.courseRemainMinutes(l); mins > 0 {
				left += " · 约剩 " + itoa(mins) + " 分钟"
			}
			text(c, left, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
		})
		ui.Row(c).FillWidth().Gap(3).Children(func() {
			for i := range l.Steps {
				key := courseStepKey(l.Slug, l.Steps[i], i)
				b := ui.Box(c).Grow(1).Basis(0).Height(5).Radius(3)
				switch {
				case a.courseDone[key]:
					b.Background(ink.text(tk))
				case i == cur:
					b.Background(ink.bright)
				default:
					b.Background(withAlpha(tk.Ink, 0.13))
				}
			}
		})
	})
}

func (a *App) courseRail(c *ui.Context, tk design.Palette, ink listenInk, l speecher.CourseLesson) {
	if len(l.Steps) < 2 {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for i, step := range l.Steps {
			i, step := i, step
			key := courseStepKey(l.Slug, step, i)
			on := a.courseCurrent == i && a.courseDetailScroll.Y > 4
			b := tap(c).Key("courserail:" + key).Height(30).PaddingX(10).Radius(9).
				Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
			b.Label("跳到" + step.Title)
			if on {
				b.Background(ink.tint)
			} else {
				b.Background(tk.Well)
			}
			if b.Hovered() && !on {
				b.Background(hoverWash(tk))
			}
			if tk.Sketch {
				col := withAlpha(tk.Ink, 0.45)
				if on {
					col = withAlpha(ink.bright, 0.62)
				}
				skOutline(b, 8, col, 1.25, skSeed("courserail"+key))
			}
			pressPose(b)
			b.Children(func() {
				text(c, itoa(i+1), 9, 700, pick(tk.Faint, ink.text(tk), on))
				text(c, step.Title, design.SizeMicro, pickN(500, 650, on), pick(tk.Muted, tk.Text, on)).
					MaxLines(1)
				if step.Minutes > 0 {
					text(c, itoa(step.Minutes)+"′", 9, 500, tk.Faint)
				}
				if step.Optional {
					text(c, "可选", 9, 500, tk.Faint)
				}
			})
			if b.Clicked() {
				a.courseJump = key
				a.courseJumpTry = 0
				c.Invalidate()
			}
		}
	})
}

// courseSection is one numbered step. Its section is where the rail's jump
// lands, so its last-frame top is kept in courseStepAbs.
func (a *App) courseSection(c *ui.Context, tk design.Palette, ink listenInk,
	l speecher.CourseLesson, step speecher.CourseStep, i int) {
	key := courseStepKey(l.Slug, step, i)
	sec := ui.Column(c).FillWidth().Gap(8).Key("coursestep:" + key)
	sec.Children(func() {
		done := a.courseDone[key]
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Width(24).Height(24).Radius(7).Center().Shrink(0).
				Background(pick(ink.tint, tk.SuccessTint, done)).Children(func() {
				if done {
					ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Success)
				} else {
					text(c, itoa(i+1), 10, 700, ink.text(tk))
				}
			})
			text(c, step.Title, design.SizeHeadline, 650, tk.Text).Grow(1).Basis(0)
			if i == a.courseCurrent {
				chip(c, tk, "当前位置", lucide.MapPin(), ink.text(tk), ink.tint)
			} else if done {
				chip(c, tk, "已完成", lucide.Check(), tk.Success, tk.SuccessTint)
			}
			if step.Minutes > 0 {
				text(c, itoa(step.Minutes)+" 分钟", design.SizeMicro, 500, tk.Faint)
			}
			if step.Optional {
				chip(c, tk, "可选", nil, tk.Faint, tk.Well)
			}
		})
		box := card(c, tk).FillWidth().Padding(20).Gap(14)
		box.Children(func() {
			a.courseBlocks(c, tk, ink, step.Blocks, l.Slug, key)
		})
	})
	if y := sec.Bounds().Y; y > 0 {
		if a.courseStepAbs == nil {
			a.courseStepAbs = map[string]float32{}
		}
		a.courseStepAbs[key] = y
	}
}

// courseTrackSteps follows the scroll: the last section whose top has
// passed the reading line is the one the rail marks. A jump asked for by a
// tap is applied here, once the section's place is known.
func (a *App) courseTrackSteps(scroll ui.Element) {
	if a.courseJump != "" {
		idx := -1
		for i := range a.courseLesson.Steps {
			if courseStepKey(a.courseLesson.Slug, a.courseLesson.Steps[i], i) == a.courseJump {
				idx = i
				break
			}
		}
		if y, ok := a.courseStepAbs[a.courseJump]; ok && idx >= 0 {
			rel := y - a.courseContentTop
			target := max(0, rel-8)
			a.courseDetailScroll.ScrollTo(0, target, design.Settle)
			// Hold the rail on the destination while the page settles, so the
			// highlight does not ripple through every section on the way.
			a.courseCurrent = idx
			a.courseJumpTry++
			near := a.courseDetailScroll.Y-target < 1.5 && target-a.courseDetailScroll.Y < 1.5
			if (near && a.courseJumpTry >= 2) || a.courseJumpTry >= 30 {
				a.courseJump = ""
				a.courseJumpTry = 0
			}
			return
		}
	}
	line := a.courseDetailScroll.Y + 140
	cur := 0
	for i := 0; i < len(a.courseLesson.Steps); i++ {
		key := courseStepKey(a.courseLesson.Slug, a.courseLesson.Steps[i], i)
		if y, ok := a.courseStepAbs[key]; ok && y-a.courseContentTop <= line {
			cur = i
		}
	}
	a.courseCurrent = cur
}

func courseStepKey(slug string, step speecher.CourseStep, i int) string {
	if step.ID != "" {
		return slug + ":" + step.ID
	}
	return slug + ":s" + itoa(i)
}

// ---- blocks --------------------------------------------------------------

func (a *App) courseBlocks(c *ui.Context, tk design.Palette, ink listenInk,
	blocks []speecher.CourseBlock, slug, key string) {
	for bi, b := range blocks {
		bi, b := bi, b
		switch b.Kind {
		case "p":
			a.courseInline(c, tk, ink, b.Spans, 16, 400, key+":p"+itoa(bi), true)
		case "heading":
			a.courseInline(c, tk, ink, b.Spans, 17, 700, key+":h"+itoa(bi), true)
		case "table":
			a.courseTable(c, tk, ink, b, key+":tb"+itoa(bi))
		case "dialogue":
			a.courseDialogue(c, tk, ink, b, slug, key+":dl"+itoa(bi))
		case "fix":
			a.courseFix(c, tk, ink, b.Fix, key+":fx"+itoa(bi))
		case "task":
			a.courseTask(c, tk, ink, b.Task, slug, bi)
		case "words":
			a.courseWords(c, tk, ink, b.Words, key+":wd"+itoa(bi))
		case "note":
			a.courseNote(c, tk, ink, b, key+":nt"+itoa(bi))
		case "sample":
			a.courseSample(c, tk, ink, b, key+":sm"+itoa(bi))
		case "list":
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for ii, item := range b.Items {
					row := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8)
					row.Children(func() {
						ui.Box(c).Size(4, 4).Radius(2).Background(ink.text(tk)).
							MarginTop(9).Shrink(0)
						a.courseInline(c, tk, ink, item, 15.5, 400,
							key+":li"+itoa(bi)+":"+itoa(ii), true)
					})
				}
			})
		case "write":
			a.courseWriteNote(c, tk)
		}
	}
}

// courseInline sets a run of spans as wrapped prose. Chinese text keeps the
// page's ink; English is set in the course's teal, each word a lookup
// target, with one small speaker for the phrase it belongs to.
func (a *App) courseInline(c *ui.Context, tk design.Palette, ink listenInk,
	spans []speecher.Span, size float32, weight int, key string, say bool) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(1.5)
	row.Children(func() {
		a.courseSpans(c, tk, ink, spans, size, weight, key, say)
	})
	return row
}

// courseSpans adds one run of spans to the element being built right now.
// Call it inside a Children closure; it never declares children of its own.
// say is false in tables and dialogue, where a speaker for every letter or
// line would turn the page into a wall of horns.
func (a *App) courseSpans(c *ui.Context, tk design.Palette, ink listenInk,
	spans []speecher.Span, size float32, weight int, key string, say bool) {
	for si, s := range spans {
		si, s := si, s
		if strings.TrimSpace(s.Text) == "" {
			continue
		}
		if s.Arrow {
			text(c, "→", size, 500, tk.Faint)
			continue
		}
		if s.IPA {
			text(c, s.Text, size-1.5, 400, tk.Faint).Italic()
			continue
		}
		if s.EN && hasLatinLetters(s.Text) {
			a.courseEnglishRun(c, tk, ink, s, size, weight, key, si, say)
			continue
		}
		col := tk.Text
		w := weight
		style := func(e ui.Element) ui.Element { return e }
		switch {
		case s.Bad:
			col = tk.Error
			style = func(e ui.Element) ui.Element {
				return e.TextColor(tk.Error).Radius(4).Padding(0, 2).Background(tk.ErrorTint)
			}
		case s.Good:
			col = tk.Success
			style = func(e ui.Element) ui.Element {
				return e.TextColor(tk.Success).Radius(4).Padding(0, 2).Background(tk.SuccessTint)
			}
		}
		if s.Bold {
			w = 650
		}
		e := text(c, s.Text, size, w, col).LineHeight(1.72)
		if s.Italic {
			e = e.Italic()
		}
		e = style(e)
		if w >= 650 && s.Bold && !s.Bad && !s.Good {
			e = e.TextColor(tk.Text)
		}
	}
}

// courseEnglishRun is one English span: a quiet speaker for the phrase and
// every word as its own lookup target.
func (a *App) courseEnglishRun(c *ui.Context, tk design.Palette, ink listenInk,
	s speecher.Span, size float32, weight int, key string, si int, say bool) {
	phrase := strings.TrimSpace(s.Text)
	if phrase == "" {
		return
	}
	if say {
		a.courseSayIcon(c, tk, ink, "say:"+key+":s"+itoa(si), phrase, 12, 0.62)
	}
	fields := strings.Fields(phrase)
	if len(fields) <= 1 {
		w := weight
		if s.Bold {
			w = 650
		}
		e := text(c, phrase, size, w, ink.text(tk)).LineHeight(1.72)
		e = a.clickWord(c, tk, phrase, key+":en"+itoa(si)+":0", e)
		return
	}
	w := weight
	if w < 450 {
		w = 500
	}
	for wi, word := range fields {
		wi, word := wi, word
		label := word
		if wi > 0 {
			// The words are separate elements so each can be looked up; the
			// space the sentence needs belongs to the word that follows it.
			label = " " + word
		}
		e := text(c, label, size, w, ink.text(tk)).LineHeight(1.72)
		if hasLatinLetters(word) {
			e = a.clickWord(c, tk, word, key+":en"+itoa(si)+":"+itoa(wi), e)
		}
	}
}

// courseSayIcon is the small speaker inside prose and beside word cards.
func (a *App) courseSayIcon(c *ui.Context, tk design.Palette, ink listenInk,
	key, say string, size, alpha float32) ui.Element {
	b := tap(c).Key("say:"+key).Size(size+6, size+6).Radius((size + 6) / 2).
		Center().Shrink(0).Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ink.tint
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	_, busy, playing := a.courseAudioState(key)
	b.Children(func() {
		switch {
		case busy:
			spinner(c, tk, ink.text(tk), size-2)
		case playing:
			ui.Icon(c, lucide.Pause()).FontSize(size).TextColor(ink.text(tk))
		default:
			ui.Icon(c, lucide.Volume2()).FontSize(size).TextColor(ink.text(tk)).Opacity(alpha)
		}
	})
	pressPose(b)
	if b.Clicked() {
		a.courseToggleAudio(key, say)
		c.Invalidate()
	}
	return b
}

func (a *App) courseTable(c *ui.Context, tk design.Palette, ink listenInk,
	b speecher.CourseBlock, key string) {
	if len(b.Rows) == 0 {
		return
	}
	widths := 0
	for _, row := range b.Rows {
		widths = max(widths, len(speecher.CellBreaks(row)))
	}
	if widths == 0 {
		return
	}
	box := ui.Column(c).FillWidth().Radius(12).Background(tk.Well).
		Padding(4).Gap(0).Clip()
	box.Children(func() {
		for ri, row := range b.Rows {
			ri, row := ri, row
			cells := speecher.CellBreaks(row)
			head := ri == 0 && b.Header
			r := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Padding(8, 10).Radius(8)
			if head {
				r.Background(withAlpha(ink.text(tk), 0.06))
			} else if r.Hovered() {
				r.Background(withAlpha(tk.Surface, 0.55))
			}
			r.Children(func() {
				for ci := 0; ci < widths; ci++ {
					cell := ui.Column(c).Grow(1).Basis(0).MinWidth(0)
					if ci < len(cells) && len(cells[ci]) > 0 {
						cs := cells[ci]
						cell.Children(func() {
							if head {
								text(c, spansPlain(cs), design.SizeMicro, 650, tk.Faint)
							} else {
								a.courseInline(c, tk, ink, cs, 14, 400, key+":"+itoa(ri)+":"+itoa(ci), false)
							}
						})
					}
					_ = cell
				}
			})
			if !head && ri > 0 {
				// A hairline between rows reads as a table without boxing
				// every cell.
				ui.Box(c).FillWidth().Height(1).Background(tk.Border).Opacity(0.55)
			}
		}
	})
}

func (a *App) courseDialogue(c *ui.Context, tk design.Palette, ink listenInk,
	b speecher.CourseBlock, slug, key string) {
	if len(b.Turns) == 0 {
		return
	}
	var lines []string
	for _, t := range b.Turns {
		lines = append(lines, spansPlain(t.Spans))
	}
	textAll := strings.Join(lines, " ")
	if strings.TrimSpace(textAll) == "" {
		return
	}
	audioKey := "text:" + slug + ":" + key

	if !b.Chat {
		box := card(c, tk).FillWidth().Padding(18).Gap(12)
		box.Children(func() {
			for i, t := range b.Turns {
				i, t := i, t
				courseLineRow(c, tk, ink, a, t.Spans, 16, key+":ln"+itoa(i), lines[i], i)
			}
		})
		a.courseDialogueTools(c, tk, ink, audioKey, textAll)
		return
	}

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		for i, t := range b.Turns {
			i, t := i, t
			right := t.Speaker == "B"
			row := ui.Row(c).FillWidth().AlignItems(ui.End).Gap(8)
			row.Children(func() {
				if !right {
					courseAvatar(c, tk, ink, t.Speaker, false)
				} else {
					ui.Spacer(c).Grow(1)
				}
				bubble := ui.Column(c).MaxWidth(560).Padding(10, 14).Radius(16).Gap(6)
				bg := tk.Well
				if right {
					bg = ink.tint
				}
				bubble.Background(bg).Border(1, tk.Border)
				bubble.Children(func() {
					ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
						ui.Column(c).Shrink(1).Children(func() {
							a.courseInline(c, tk, ink, t.Spans, 15.5, 400, key+":ln"+itoa(i), false)
						})
						a.courseSayIcon(c, tk, ink, "line:"+slug+":"+key+":"+itoa(i),
							lines[i], 13, 0.5)
					})
				})
				if !right {
					ui.Spacer(c).Grow(1)
				} else {
					courseAvatar(c, tk, ink, t.Speaker, true)
				}
			})
		}
		a.courseDialogueTools(c, tk, ink, audioKey, textAll)
	})
}

// courseDialogueTools is the pair below a dialogue: one primary control
// that plays the whole text and pauses it, and a line saying which voice.
func (a *App) courseDialogueTools(c *ui.Context, tk design.Palette, ink listenInk,
	key, content string) {
	_, busy, playing := a.courseAudioState(key)
	label := "听课文"
	ic := lucide.Play()
	switch {
	case busy:
		label = "正在准备…"
	case playing:
		label = "暂停"
		ic = lucide.Pause()
	case a.courseAudioKey == key && a.courseAudioPlayer != nil:
		label = "继续"
		if p := a.courseAudioPlayer; p.Duration() > 0 &&
			p.Position() >= p.Duration()-80*time.Millisecond {
			label = "重听"
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).PaddingTop(2).Children(func() {
		play := tap(c).Key("courseplay:" + key).Height(34).PaddingX(16).Radius(10).
			Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).
			Background(ink.text(tk))
		pressPose(play)
		play.Label(label)
		play.Children(func() {
			fg := ui.RGB(255, 255, 255)
			if tk.Dark {
				fg = ink.deep
			}
			if busy {
				spinner(c, tk, fg, 12)
			} else {
				ui.Icon(c, ic).FontSize(12).TextColor(fg)
			}
			text(c, label, design.SizeCaption, 650, fg)
		})
		if play.Clicked() {
			a.courseToggleAudio(key, content)
			c.Invalidate()
		}
		text(c, "整段朗读可以暂停，也可以逐句点小喇叭。", design.SizeMicro, 400, tk.Faint)
	})
	if a.courseAudioErr != "" {
		text(c, a.courseAudioErr, design.SizeMicro, 400, tk.Error).LineHeight(1.45)
	}
}

func courseAvatar(c *ui.Context, tk design.Palette, ink listenInk, who string, right bool) {
	fg := tk.Muted
	bg := tk.Well
	if right {
		fg = ink.text(tk)
		bg = ink.tint
	}
	ui.Box(c).Size(26, 26).Radius(13).Center().Shrink(0).Background(bg).
		Children(func() {
			text(c, who, 10, 700, fg)
		})
}

// courseLineRow is one monologue line: the English, a speaker, and the
// line's own place in the key.
func courseLineRow(c *ui.Context, tk design.Palette, ink listenInk, a *App,
	spans []speecher.Span, size float32, key, plain string, i int) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(6).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			a.courseInline(c, tk, ink, spans, size, 400, key, false)
		})
		a.courseSayIcon(c, tk, ink, "line:"+key, plain, 13, 0.5)
	})
}

// courseFix is one common mistake: a number, the mistake, and why.
func (a *App) courseFix(c *ui.Context, tk design.Palette, ink listenInk,
	f *speecher.CourseFix, key string) {
	if f == nil {
		return
	}
	box := ui.Column(c).FillWidth().Padding(14, 16).Radius(12).
		Background(tk.Well).Gap(6)
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Start).Gap(9).Children(func() {
			ui.Box(c).Size(20, 20).Radius(10).Center().Shrink(0).
				Background(withAlpha(tk.Error, 0.14)).Children(func() {
				text(c, itoa(f.No), 10, 700, tk.Error)
			})
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				a.courseInline(c, tk, ink, f.Head, 15, 600, key+":h", true)
			})
		})
		ui.Box(c).PaddingLeft(29).Children(func() {
			a.courseInline(c, tk, ink, f.Why, 14, 400, key+":w", true)
		})
	})
}

// courseNote is the "written for Chinese speakers" aside: a tinted card
// with its own small label and a few paragraphs.
func (a *App) courseNote(c *ui.Context, tk design.Palette, ink listenInk,
	b speecher.CourseBlock, key string) {
	box := ui.Column(c).FillWidth().Padding(14, 16).Radius(12).
		Background(ink.tint).Gap(8)
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.PenLine()).FontSize(12).TextColor(ink.text(tk))
			text(c, b.Note, design.SizeMicro, 600, ink.text(tk))
		})
		for i, para := range b.Items {
			a.courseInline(c, tk, ink, para, 14.5, 400, key+":p"+itoa(i), true)
		}
	})
}

// courseSample is the site's 显示答案 block. The answer is open when the
// lesson arrives — a self-check is worth nothing if its answer is hard to
// find — and can be folded away again from the header of the card.
func (a *App) courseSample(c *ui.Context, tk design.Palette, ink listenInk,
	b speecher.CourseBlock, key string) {
	revealKey := "sample:" + key
	hidden := strings.Contains(b.Title, "答案")
	// The map means "folded away" for a sample: an untouched sample shows
	// its answer, and the control puts it back.
	open := !hidden || !a.courseReveal[revealKey]
	label := b.Title
	if label == "" {
		label = "示例"
	}
	if hidden && !open {
		label = "答案"
	}
	box := card(c, tk).FillWidth().Padding(12, 14).Gap(9)
	if hidden && !open {
		box.Background(tk.Well)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Size(24, 24).Radius(7).Center().Shrink(0).
				Background(ink.tint).Children(func() {
				ui.Icon(c, lucide.Lightbulb()).FontSize(12).TextColor(ink.text(tk))
			})
			text(c, label, design.SizeCallout, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			if b2, clicked := tagButton(c, tk, "sampleshow:"+key,
				pickTernary("显示答案", "收起答案", open),
				pickIcon(lucide.Eye(), lucide.EyeOff(), !open)); clicked {
				_ = b2
				a.courseReveal[revealKey] = open
				a.touchLiveClock()
				c.Invalidate()
			}
		})
		if open {
			ui.Box(c).FillWidth().Height(1).Background(tk.Border)
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				a.courseBlocks(c, tk, ink, b.Child, a.courseSlug, key+":in")
			})
			if len(b.Child) == 0 {
				text(c, "这一段在原站上没有可读的答案内容。", design.SizeCaption, 400, tk.Faint)
			}
		} else {
			text(c, "先自己想一想，再展开对照答案。", design.SizeMicro, 400, tk.Faint)
		}
	})
}

func (a *App) courseWriteNote(c *ui.Context, tk design.Palette) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 12).Radius(10).
		Background(tk.Well).Children(func() {
		ui.Icon(c, lucide.PenLine()).FontSize(13).TextColor(tk.Faint)
		text(c, "写作练习：按上面的要求写几句话，可以写在纸上或自己的笔记里。",
			design.SizeCaption, 400, tk.Muted)
	})
}

// courseWords is the lesson's vocabulary: a grid of cards, each with a
// speaker, the word, its pronunciation and its meaning.
func (a *App) courseWords(c *ui.Context, tk design.Palette, ink listenInk,
	words []speecher.CourseWord, key string) {
	if len(words) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.BookOpen()).FontSize(12).TextColor(ink.text(tk))
			text(c, "本课词卡", design.SizeMicro, 600, ink.text(tk)).LetterSpacing(0.3)
			text(c, itoa(len(words))+" 词 · 点单词查义，点喇叭听音", design.SizeMicro, 400, tk.Faint)
		})
		for i := 0; i < len(words); i += 2 {
			i := i
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for j := i; j < min(i+2, len(words)); j++ {
					j := j
					w := words[j]
					cell := ui.Column(c).Grow(1).Basis(0).Padding(10, 12).Radius(10).
						Background(tk.Well).Gap(3)
					cell.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
							a.courseSayIcon(c, tk, ink, "word:"+itoa(j),
								speechWord(w.EN), 13, 0.55)
							e := text(c, w.EN, 15.5, 600, ink.text(tk))
							e = a.clickWord(c, tk, speechWord(w.EN), key+":w"+itoa(j), e)
							ui.Spacer(c).Grow(1)
						})
						row := ui.Row(c).AlignItems(ui.Center).Gap(7).Wrap()
						row.Children(func() {
							if w.IPA != "" {
								text(c, w.IPA, 11.5, 400, tk.Faint).Italic()
							}
							text(c, w.ZH, design.SizeCaption, 400, tk.Muted)
						})
					})
					if j == i {
						stagger(cell, a.courseRun, j/2)
					}
				}
				if min(i+2, len(words)) == i+1 {
					ui.Box(c).Grow(1).Basis(0)
				}
			})
		}
	})
}

// ---- exercises -----------------------------------------------------------

func taskBase(slug string, no int) string {
	return slug + ":t" + itoa(no)
}

func (a *App) courseTask(c *ui.Context, tk design.Palette, ink listenInk,
	t *speecher.CourseTask, slug string, idx int) {
	if t == nil {
		return
	}
	no := t.No
	if no <= 0 {
		no = idx + 1
	}
	base := taskBase(slug, no)
	checked := a.courseChecked[base]
	score := a.courseScores[base]
	box := card(c, tk).FillWidth().Padding(16).Gap(12)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Box(c).Height(20).PaddingX(7).Radius(6).Center().Shrink(0).
				Background(ink.tint).Children(func() {
				text(c, itoa(no), 10, 700, ink.text(tk))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				a.courseInline(c, tk, ink, t.Title, 15, 600, base+":title", false)
				if t.Hint != "" {
					text(c, t.Hint, design.SizeMicro, 400, tk.Faint)
				}
			})
			if checked && score[1] > 0 {
				ok := score[0] == score[1]
				pill(c, tk, "答对 "+itoa(score[0])+" / "+itoa(score[1]),
					pickIcon(lucide.CircleCheck(), lucide.AlertCircle(), !ok),
					pick(tk.Error, tk.Success, ok), pick(tk.ErrorTint, tk.SuccessTint, ok))
			}
		})
		if len(t.Stem) > 0 {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				a.courseBlocks(c, tk, ink, t.Stem, slug, base+":stem")
			})
		}
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			for i, item := range t.Items {
				a.courseItem(c, tk, ink, t, item, base, i, checked)
			}
		})
		a.courseTaskTools(c, tk, ink, t, base, no, checked)
		if a.courseReveal[base] {
			a.courseKeyBox(c, tk, t)
		}
	})
}

func (a *App) courseTaskTools(c *ui.Context, tk design.Palette, ink listenInk,
	t *speecher.CourseTask, base string, no int, checked bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
		if len(t.Items) > 0 && t.Kind != "open" {
			checkBtn := tap(c).Key("coursecheck:" + base).Height(30).PaddingX(14).Radius(9).
				Center().Cursor(ui.CursorPointer).Background(ink.text(tk))
			pressPose(checkBtn)
			checkBtn.Label("检查答案")
			checkBtn.Children(func() {
				fg := ui.RGB(255, 255, 255)
				if tk.Dark {
					fg = ink.deep
				}
				text(c, "检查答案", design.SizeCaption, 650, fg)
			})
			if checkBtn.Clicked() {
				a.courseCheckTask(t, no)
				c.Invalidate()
			}
			if checked {
				retry, clicked := tagButton(c, tk, "courseretry:"+base, "重试", lucide.RotateCcw())
				_ = retry
				if clicked {
					a.courseResetTask(base)
					c.Invalidate()
				}
			}
		}
		if t.Key != "" || len(t.Items) > 0 {
			shown := a.courseReveal[base]
			label := "显示答案"
			if shown {
				label = "收起答案"
			}
			b, clicked := tagButton(c, tk, "coursekey:"+base, label,
				pickIcon(lucide.Eye(), lucide.EyeOff(), shown))
			_ = b
			if clicked {
				a.courseReveal[base] = !shown
				a.touchLiveClock()
				c.Invalidate()
			}
		}
		ui.Spacer(c).Grow(1)
		if t.Kind == "open" {
			text(c, "开放题不计分，写完后可以对照答案。", design.SizeMicro, 400, tk.Faint)
		}
	})
}

func (a *App) courseKeyBox(c *ui.Context, tk design.Palette, t *speecher.CourseTask) {
	lines := courseKeyLines(t)
	if len(lines) == 0 {
		return
	}
	box := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(4)
	if tk.Sketch {
		box = skFrame(box, tk, 10)
	}
	box.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.CircleCheck()).FontSize(11).TextColor(tk.Success)
			text(c, "参考答案", design.SizeMicro, 600, tk.Faint)
		})
		for i, line := range lines {
			text(c, itoa(i+1)+". "+line, design.SizeCaption, 400, tk.Muted).LineHeight(1.55)
		}
	})
}

func courseKeyLines(t *speecher.CourseTask) []string {
	if t == nil {
		return nil
	}
	if strings.TrimSpace(t.Key) != "" {
		parts := strings.Split(t.Key, ";")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	var out []string
	for _, item := range t.Items {
		if len(item.Answers) > 0 {
			out = append(out, strings.Join(item.Answers, " / "))
		}
	}
	return out
}

func (a *App) courseItem(c *ui.Context, tk design.Palette, ink listenInk,
	t *speecher.CourseTask, item speecher.CourseItem, base string, i int, checked bool) {
	ik := base + ":i" + itoa(i)
	ok := checked && a.courseItemOK(t.Kind, item, ik)
	switch t.Kind {
	case "gap":
		a.courseGapItem(c, tk, ink, item, ik, checked, ok)
	case "write":
		a.courseWriteItem(c, tk, ink, item, ik, checked, ok)
	case "choice":
		a.courseChoiceItem(c, tk, ink, item, ik, checked, ok)
	case "match":
		a.courseMatchItem(c, tk, ink, item, ik, checked, ok)
	case "order":
		a.courseOrderItem(c, tk, ink, item, ik, checked, ok)
	case "open":
		a.courseOpenItem(c, tk, ink, item, ik)
	default:
		a.courseWriteItem(c, tk, ink, item, ik, checked, ok)
	}
}

func (a *App) courseGapItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string, checked, ok bool) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(4)
		row.Children(func() {
			for pi, part := range item.Parts {
				pi, part := pi, part
				if part.Input {
					slotOK := false
					if cls := part.Slot; cls >= 0 && cls < len(item.Answers) {
						slotOK = checked && courseAnswerOK(
							a.courseInputValue(ik+":s"+itoa(part.Slot)), item.Answers[part.Slot])
					}
					a.courseInput(c, tk, ik+":s"+itoa(part.Slot), 92, checked, slotOK)
					continue
				}
				a.courseSpans(c, tk, ink, part.Spans, 15, 400, ik+":p"+itoa(pi), false)
			}
		})
		if checked {
			a.courseVerdict(c, tk, ok)
		}
	})
}

func (a *App) courseWriteItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string, checked, ok bool) {
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		if len(item.Prompt) > 0 {
			a.courseInline(c, tk, ink, item.Prompt, 15, 400, ik+":pr", false)
		}
		a.courseInput(c, tk, ik, 0, checked, ok)
		if checked {
			a.courseVerdict(c, tk, ok)
		}
	})
}

func (a *App) courseChoiceItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string, checked, ok bool) {
	picked, has := a.coursePicks[ik]
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for j, opt := range item.Options {
			j, opt := j, opt
			on := has && picked == j
			right := checked && courseAnswerMatches(opt, item.Answers)
			b := tap(c).Key("courseopt:"+ik+":"+itoa(j)).FillWidth().
				Padding(7, 10).Radius(9).Row().AlignItems(ui.Center).Gap(9).
				Cursor(ui.CursorPointer)
			bg := tk.Well
			if right && checked {
				bg = tk.SuccessTint
			} else if checked && on && !right {
				bg = tk.ErrorTint
			} else if on {
				bg = ink.tint
			} else if b.Hovered() {
				bg = hoverWash(tk)
			}
			b.Background(b.AnimateColor("bg", bg, design.Cross))
			if tk.Sketch {
				col := withAlpha(tk.Ink, 0.4)
				if on || (checked && right) {
					col = withAlpha(ink.text(tk), 0.62)
				}
				skOutline(b, 8, col, 1.2, skSeed("courseopt"+ik+itoa(j)))
			}
			pressPose(b)
			b.Children(func() {
				dot := ui.Box(c).Size(15, 15).Radius(8).Shrink(0).
					Border(1, pick(tk.BorderStrong, ink.text(tk), on))
				if on {
					dot.Background(ink.text(tk))
				}
				if right && checked {
					ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Success)
				}
				text(c, opt, 14.5, 400, tk.Text)
				ui.Spacer(c).Grow(1)
			})
			if b.Clicked() {
				if a.coursePicks == nil {
					a.coursePicks = map[string]int{}
				}
				a.coursePicks[ik] = j
				a.touchLiveClock()
				c.Invalidate()
			}
		}
		if checked {
			a.courseVerdict(c, tk, ok)
		}
	})
}

func (a *App) courseMatchItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string, checked, ok bool) {
	sel := a.courseSelectValue(ik, item.Options)
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				a.courseInline(c, tk, ink, item.Prompt, 15, 500, ik+":pr", false)
			})
			ui.Select(c, sel, courseSelectOptions(item.Options)).
				Width(190).Height(32)
		})
		if checked {
			a.courseVerdict(c, tk, ok)
		}
	})
}

func (a *App) courseOrderItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string, checked, ok bool) {
	order := a.courseOrder[ik]
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		zone := ui.Row(c).FillWidth().Padding(7).Radius(9).MinHeight(38).
			Wrap().Gap(5).AlignItems(ui.Center).Background(tk.Well)
		if tk.Sketch {
			zone = skFrame(zone, tk, 9)
		}
		if checked {
			zone.Border(1, pick(tk.Error, tk.Success, ok))
		}
		zone.Children(func() {
			if len(order) == 0 {
				text(c, "按顺序点击下面的词…", design.SizeCaption, 400, tk.Faint)
				return
			}
			for oi, wi := range order {
				oi, wi := oi, wi
				if wi < 0 || wi >= len(item.Bank) {
					continue
				}
				chip := tap(c).Key("courseord:" + ik + ":" + itoa(wi)).
					Height(28).PaddingX(9).Radius(7).Center().Cursor(ui.CursorPointer).
					Background(tk.Surface)
				if tk.Sketch {
					skOutline(chip, 7, withAlpha(tk.Ink, 0.5), 1.2,
						skSeed("courseord"+ik+itoa(wi)))
				}
				chip.Children(func() {
					text(c, item.Bank[wi], 14, 500, tk.Text)
				})
				pressPose(chip)
				if chip.Clicked() {
					a.courseOrder[ik] = append(order[:oi], order[oi+1:]...)
					a.touchLiveClock()
					c.Invalidate()
				}
			}
		})
		used := map[int]bool{}
		for _, wi := range order {
			used[wi] = true
		}
		ui.Row(c).FillWidth().Wrap().Gap(5).Children(func() {
			for wi, word := range item.Bank {
				wi, word := wi, word
				if used[wi] {
					continue
				}
				b := tap(c).Key("coursebank:" + ik + ":" + itoa(wi)).
					Height(28).PaddingX(9).Radius(7).Center().Cursor(ui.CursorPointer).
					Background(ink.tint)
				if tk.Sketch {
					skOutline(b, 7, withAlpha(ink.text(tk), 0.5), 1.2,
						skSeed("coursebank"+ik+itoa(wi)))
				}
				b.Children(func() {
					text(c, word, 14, 500, ink.text(tk))
				})
				pressPose(b)
				if b.Clicked() {
					a.courseOrder[ik] = append(a.courseOrder[ik], wi)
					a.touchLiveClock()
					c.Invalidate()
				}
			}
		})
		if checked {
			a.courseVerdict(c, tk, ok)
		}
	})
}

func (a *App) courseOpenItem(c *ui.Context, tk design.Palette, ink listenInk,
	item speecher.CourseItem, ik string) {
	box := ui.Row(c).FillWidth().Padding(9).Radius(9).Background(tk.Surface).
		Border(1, tk.Border)
	if tk.Sketch {
		box = skFrame(box, tk, 9)
	}
	box.Children(func() {
		in := ui.TextAreaBase(c, a.courseInputField(ik)).FillWidth().
			MinHeight(74).FontSize(14).PaddingX(2).PaddingY(2).Label("你的答案")
		in.Placeholder("写下你的答案…")
		if in.Focused() {
			a.wantEnglish(true)
			a.touchLiveClock()
		}
	})
}

func (a *App) courseInput(c *ui.Context, tk design.Palette, key string, width float32,
	checked, ok bool) {
	box := ui.Row(c).AlignItems(ui.Center).Height(30).PaddingX(8).Radius(8).
		Background(tk.Surface).Cursor(ui.CursorText)
	if tk.Sketch {
		skOutline(box, 8, withAlpha(tk.Ink, 0.5), 1.2, skSeed("courseinput"+key))
	}
	if width > 0 {
		box.Width(width)
	} else {
		box.FillWidth()
	}
	box.OnClick(func() {})
	var in ui.Element
	box.Children(func() {
		in = ui.TextInputBase(c, a.courseInputField(key)).Grow(1).MinWidth(30).
			FontSize(14).PaddingX(0).PaddingY(0).Label("答案")
		in.Placeholder("…")
		if in.Focused() {
			a.wantEnglish(true)
			a.touchLiveClock()
		}
	})
	switch {
	case checked:
		box.Border(1, pick(tk.Error, tk.Success, ok))
	case in.Focused():
		box.Border(1, tk.Accent)
	case box.Hovered():
		box.Border(1, mixColor(tk.Border, tk.Text, 0.22))
	default:
		box.Border(1, tk.Border)
	}
	if box.Clicked() {
		in.Focus()
	}
}

func (a *App) courseVerdict(c *ui.Context, tk design.Palette, ok bool) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		if ok {
			ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Success)
			text(c, "正确", design.SizeMicro, 600, tk.Success)
		} else {
			ui.Icon(c, lucide.X()).FontSize(12).TextColor(tk.Error)
			text(c, "再想想，或看看参考答案", design.SizeMicro, 500, tk.Error)
		}
	})
}

// ---- answers -------------------------------------------------------------

func (a *App) courseInputField(key string) *string {
	if a.courseInputs == nil {
		a.courseInputs = map[string]*string{}
	}
	if p, ok := a.courseInputs[key]; ok {
		if p != nil {
			return p
		}
	}
	v := ""
	p := &v
	a.courseInputs[key] = p
	return p
}

func (a *App) courseInputValue(key string) string {
	if p, ok := a.courseInputs[key]; ok && p != nil {
		return *p
	}
	return ""
}

func (a *App) courseSelectValue(key string, options []string) *string {
	if a.courseSel == nil {
		a.courseSel = map[string]*string{}
	}
	if p, ok := a.courseSel[key]; ok && p != nil {
		return p
	}
	v := "选择…"
	if len(options) == 0 {
		v = ""
	}
	p := &v
	a.courseSel[key] = p
	return p
}

func courseSelectOptions(options []string) []string {
	return append([]string{"选择…"}, options...)
}

func (a *App) courseItemOK(kind string, item speecher.CourseItem, ik string) bool {
	switch kind {
	case "gap":
		for slot, ans := range item.Answers {
			if !courseAnswerOK(a.courseInputValue(ik+":s"+itoa(slot)), ans) {
				return false
			}
		}
		return len(item.Answers) > 0
	case "write":
		return courseAnswerAny(a.courseInputValue(ik), item.Answers)
	case "choice":
		picked, ok := a.coursePicks[ik]
		if !ok || picked < 0 || picked >= len(item.Options) {
			return false
		}
		return courseAnswerMatches(item.Options[picked], item.Answers)
	case "match":
		if p, ok := a.courseSel[ik]; ok && p != nil {
			return courseAnswerMatches(*p, item.Answers)
		}
		return false
	case "order":
		var words []string
		for _, wi := range a.courseOrder[ik] {
			if wi >= 0 && wi < len(item.Bank) {
				words = append(words, item.Bank[wi])
			}
		}
		return courseAnswerAny(strings.Join(words, " "), item.Answers)
	}
	return false
}

func (a *App) courseCheckTask(t *speecher.CourseTask, no int) {
	a.touchLiveClock()
	base := taskBase(a.courseSlug, no)
	right, total := 0, 0
	for i, item := range t.Items {
		ik := base + ":i" + itoa(i)
		switch t.Kind {
		case "gap":
			for slot, ans := range item.Answers {
				total++
				if courseAnswerOK(a.courseInputValue(ik+":s"+itoa(slot)), ans) {
					right++
				}
			}
		case "open":
			continue
		default:
			total++
			if a.courseItemOK(t.Kind, item, ik) {
				right++
			}
		}
	}
	if a.courseScores == nil {
		a.courseScores = map[string][2]int{}
	}
	if a.courseChecked == nil {
		a.courseChecked = map[string]bool{}
	}
	a.courseScores[base] = [2]int{right, total}
	a.courseChecked[base] = true
}

func (a *App) courseResetTask(base string) {
	a.touchLiveClock()
	for k, p := range a.courseInputs {
		if strings.HasPrefix(k, base) && p != nil {
			*p = ""
		}
	}
	for k, p := range a.courseSel {
		if strings.HasPrefix(k, base) && p != nil {
			*p = "选择…"
		}
	}
	for k := range a.coursePicks {
		if strings.HasPrefix(k, base) {
			delete(a.coursePicks, k)
		}
	}
	for k := range a.courseOrder {
		if strings.HasPrefix(k, base) {
			delete(a.courseOrder, k)
		}
	}
	delete(a.courseChecked, base)
	delete(a.courseScores, base)
}

func courseAnswerOK(given, answer string) bool {
	return courseAnswerAny(given, []string{answer})
}

func courseAnswerAny(given string, answers []string) bool {
	g := courseNormalize(given)
	if g == "" {
		return false
	}
	for _, a := range answers {
		for _, alt := range strings.Split(a, " / ") {
			if courseNormalize(alt) == g {
				return true
			}
		}
	}
	return false
}

func courseAnswerMatches(given string, answers []string) bool {
	g := courseNormalize(given)
	if g == "" {
		return false
	}
	for _, a := range answers {
		if courseNormalize(a) == g {
			return true
		}
	}
	return false
}

func courseNormalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(
		"’", "'", "‘", "'", "“", "\"", "”", "\"",
		"—", "-", "–", "-", "…", "...",
	).Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer(" ?", "?", " !", "!", " .", ".", " ,", ",", " :", ":", " ;", ";").Replace(s)
	return strings.TrimRight(s, ".!?。！？")
}

func spansPlain(spans []speecher.Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Text == "\x00" {
			continue
		}
		b.WriteString(s.Text)
		b.WriteByte(' ')
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func speechWord(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, " — "); i > 0 {
		s = s[:i]
	}
	return s
}

func hasLatinLetters(s string) bool {
	for _, r := range s {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			return true
		}
	}
	return false
}

// courseFinish is the foot of a lesson: the next one, or the way back to
// the shelf when this is the last.
func (a *App) courseFinish(c *ui.Context, tk design.Palette, ink listenInk, l speecher.CourseLesson) {
	if l.Next != nil && l.Next.Slug != "" {
		row := tap(c).Key("course-next").FillWidth().Padding(14, 16).
			Radius(14).Row().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer).
			Background(tk.Well)
		pressPose(row)
		row.Children(func() {
			ui.Box(c).Size(34, 34).Radius(10).Center().Shrink(0).
				Background(ink.tint).Children(func() {
				ui.Icon(c, lucide.ChevronRight()).FontSize(16).TextColor(ink.text(tk))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "下一课", design.SizeMicro, 500, tk.Faint)
				text(c, l.Next.Title, design.SizeBody, 600, tk.Text).MaxLines(1).Ellipsis("…")
			})
			if l.Next.Label != "" {
				text(c, l.Next.Label, design.SizeCaption, 500, tk.Muted)
			}
		})
		if row.Clicked() {
			a.openCourseLesson(l.Next.Slug)
			c.Invalidate()
		}
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		b, clicked := tagButton(c, tk, "course-done-back", "回到课程列表", lucide.ChevronLeft())
		_ = b
		if clicked {
			a.courseBack()
		}
		text(c, "这一课是课程的最后一课。", design.SizeCaption, 400, tk.Faint)
	})
}
