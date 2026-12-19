package views

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/speecher"
)

// 课程 is the grammar course app: a shelf of 180 lessons from A1 to C1 and
// one lesson at a time, with its explanations, pronunciation, dialogue and
// exercises. It is a fourth app inside the window, beside 听力, 打字 and 阅读,
// and it uses the same palette, springs and page entrances.

// courseColors is the course's ink: a quiet teal, the one hue not already
// used by the other three apps.
func courseColors(tk design.Palette) listenInk {
	if tk.Dark {
		return listenInk{ui.RGB(16, 48, 50), ui.RGB(112, 214, 205), ui.RGBA(112, 214, 205, 0.13)}
	}
	return listenInk{ui.RGB(14, 74, 76), ui.RGB(12, 111, 112), ui.RGBA(12, 111, 112, 0.09)}
}

// ensureCourseCatalog puts the shelf on screen at once from the snapshot,
// then refreshes it quietly. A refresh that fails or meets the picture check
// is ignored: the shelf already shown is the last good catalogue.
func (a *App) ensureCourseCatalog() {
	if a.courseCatalogLoaded || a.courseCatalogBusy {
		return
	}
	a.courseCatalogBusy = true
	a.courseCatalogErr = ""
	go func() {
		cat, err := speecher.CourseLibrary(context.Background())
		a.courseCatalogCh <- courseCatalogResult{cat: cat, err: err}
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if fresh, rerr := speecher.RefreshCourseCatalog(ctx); rerr == nil && fresh != nil {
			a.courseCatalogCh <- courseCatalogResult{cat: fresh, refresh: true}
		}
	}()
}

// courseEnsureState gives every course map a body before the page reads it.
// The lesson opener fills them, but a screenshot or a test can set a lesson
// directly, and a nil map should not be the difference between a page and a
// panic.
func (a *App) courseEnsureState() {
	if a.courseChecked == nil {
		a.courseChecked = map[string]bool{}
	}
	if a.courseScores == nil {
		a.courseScores = map[string][2]int{}
	}
	if a.courseReveal == nil {
		a.courseReveal = map[string]bool{}
	}
	if a.courseInputs == nil {
		a.courseInputs = map[string]*string{}
	}
	if a.coursePicks == nil {
		a.coursePicks = map[string]int{}
	}
	if a.courseSel == nil {
		a.courseSel = map[string]*string{}
	}
	if a.courseOrder == nil {
		a.courseOrder = map[string][]int{}
	}
	if a.courseStepAbs == nil {
		a.courseStepAbs = map[string]float32{}
	}
}

// coursePage is the app's root: it drains whatever is in flight, then draws
// the shelf or the lesson with the app's own page entrance.
func (a *App) coursePage(c *ui.Context, tk design.Palette) {
	a.pollCourse(c)
	a.ensureCourseCatalog()
	a.courseEnsureState()
	page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key("course-page:" + itoa(a.courseView))
	design.PageIn(c, page, a.courseDir, 700+a.coursePageKey)
	page.Children(func() {
		if a.courseView == 1 {
			a.courseLessonPage(c, tk)
		} else {
			a.courseShelfPage(c, tk)
		}
	})
}

// pollCourse takes results from the workers and keeps the audio's clock
// moving while a recording is on.
func (a *App) pollCourse(c *ui.Context) {
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.courseCatalogCh:
			a.courseCatalogBusy = false
			if r.err != nil {
				if r.refresh {
					continue
				}
				a.courseCatalogErr = a.speecherError(r.err)
				a.addCheckRetry(r.err, func() {
					a.courseCatalogBusy = false
					a.courseCatalogErr = ""
					a.ensureCourseCatalog()
				})
				continue
			}
			if r.cat != nil && len(r.cat.Levels) > 0 {
				a.courseCatalog = r.cat
				a.courseCatalogLoaded = true
				a.courseCatalogErr = ""
			}
		default:
			n = 4
		}
	}
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.courseLessonCh:
			if r.gen != a.courseGen {
				continue
			}
			a.courseLessonBusy = false
			if r.err != nil {
				a.courseLessonErr = a.speecherError(r.err)
				slug := a.courseSlug
				a.addCheckRetry(r.err, func() {
					if slug == "" || a.courseSlug != slug || a.screen != ScreenCourse || a.courseView != 1 {
						return
					}
					a.openCourseLesson(slug)
				})
				continue
			}
			a.applyCourseLesson(r.lesson)
		default:
			n = 4
		}
	}
	select {
	case r := <-a.courseAudioCh:
		if r.gen != a.courseAudioGen {
			if r.player != nil {
				r.player.Close()
			}
			break
		}
		a.courseAudioBusy = false
		if r.err != nil {
			a.courseAudioErr = a.speecherError(r.err)
			break
		}
		if a.courseAudioPlayer != nil {
			a.courseAudioPlayer.Close()
		}
		a.courseAudioPlayer = r.player
		a.courseAudioErr = ""
		r.player.SetPreservesPitch(true)
		r.player.SetSpeed(1)
		r.player.Play()
	default:
	}
	if a.courseAudioPlayer != nil {
		if a.courseAudioPlayer.Playing() {
			c.After(90 * time.Millisecond)
		}
	}
	if a.courseCatalogBusy || a.courseLessonBusy || a.courseAudioBusy {
		c.After(80 * time.Millisecond)
	}
}

// applyCourseLesson settles a lesson's page: its scroll, its verdicts and
// the step rail all start fresh.
func (a *App) applyCourseLesson(l speecher.CourseLesson) {
	a.courseLesson = l
	a.courseLessonLoaded = true
	a.courseLessonErr = ""
	a.courseChecked = map[string]bool{}
	a.courseScores = map[string][2]int{}
	a.courseReveal = map[string]bool{}
	a.courseInputs = map[string]*string{}
	a.coursePicks = map[string]int{}
	a.courseSel = map[string]*string{}
	a.courseOrder = map[string][]int{}
	a.courseStepAbs = map[string]float32{}
	a.courseCurrent = 0
	a.courseRun++
}

// courseBack walks the course stack back one page.
func (a *App) courseBack() {
	a.courseStopAudio()
	a.courseView = 0
	a.courseDir = -1
	a.coursePageKey++
	a.courseDetailScroll.Y = 0
	a.lookupOn = false
	a.hoverKey, a.hoverSaid = "", ""
}

// leaveCourse stops the course's recording when the app is left.
func (a *App) leaveCourse(next Screen) {
	if a.screen == ScreenCourse && next != ScreenCourse {
		a.courseStopAudio()
	}
}

// openCourseLesson opens one lesson: the catalogue gives the title at once,
// the parsed body follows on the channel.
func (a *App) openCourseLesson(slug string) {
	if slug == "" {
		return
	}
	if a.courseSlug == slug && a.courseLessonLoaded && a.courseView == 1 {
		return
	}
	a.courseSlug = slug
	a.courseView = 1
	a.courseDir = 1
	a.coursePageKey++
	a.courseLessonLoaded = false
	a.courseLessonBusy = true
	a.courseLessonErr = ""
	a.courseStopAudio()
	a.courseChecked = map[string]bool{}
	a.courseScores = map[string][2]int{}
	a.courseReveal = map[string]bool{}
	a.courseInputs = map[string]*string{}
	a.coursePicks = map[string]int{}
	a.courseSel = map[string]*string{}
	a.courseOrder = map[string][]int{}
	a.courseStepAbs = map[string]float32{}
	a.courseCurrent = 0
	a.courseDetailScroll.Y = 0
	a.lookupOn = false
	a.courseLesson = speecher.CourseLesson{Slug: slug}
	if e := a.courseEntry(slug); e != nil {
		a.courseLesson.Level = e.Level
		a.courseLesson.No = e.No
		a.courseLesson.Title = e.Title
	}
	a.courseGen++
	gen := a.courseGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		lesson, err := speecher.FetchCourseLesson(ctx, slug)
		a.courseLessonCh <- courseLessonResult{gen: gen, lesson: lesson, err: err}
	}()
}

// debugOpenCourse opens a lesson for a screenshot without waiting for a tap.
func (a *App) debugOpenCourse(slug string) {
	a.openCourseLesson(slug)
}

func (a *App) courseEntry(slug string) *speecher.CourseEntry {
	if a.courseCatalog == nil {
		return nil
	}
	for _, lv := range a.courseCatalog.Levels {
		for _, u := range lv.Units {
			for i := range u.Lessons {
				if u.Lessons[i].Slug == slug {
					e := u.Lessons[i]
					return &e
				}
			}
		}
	}
	return nil
}

// ---- audio ---------------------------------------------------------------

// courseStopAudio drops the recording, and counts the stop so a clip still
// downloading cannot start playing after the learner moved on.
func (a *App) courseStopAudio() {
	if a.courseAudioPlayer != nil {
		a.courseAudioPlayer.Close()
		a.courseAudioPlayer = nil
	}
	a.courseAudioGen++
	a.courseAudioBusy = false
	a.courseAudioErr = ""
	a.courseAudioKey = ""
	a.courseAudioText = ""
}

// courseToggleAudio plays a line, the whole dialogue, or a word: the same
// key pressed again pauses and resumes rather than starting over.
func (a *App) courseToggleAudio(key, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if a.courseAudioKey == key && (a.courseAudioBusy || a.courseAudioPlayer != nil) {
		if a.courseAudioBusy {
			return
		}
		if p := a.courseAudioPlayer; p != nil {
			if p.Playing() {
				p.Pause()
			} else {
				if d := p.Duration(); d > 0 && p.Position() >= d-80*time.Millisecond {
					p.Seek(0)
				}
				p.Play()
			}
		}
		return
	}
	a.courseStopAudio()
	a.courseAudioKey = key
	a.courseAudioText = text
	a.courseAudioBusy = true
	gen := a.courseAudioGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		data, err := speecher.TTSAudioData(ctx, text, "en-us")
		if err != nil {
			a.courseAudioCh <- courseAudioLoaded{gen: gen, err: err}
			return
		}
		p, err := openListenAudioBytes(data)
		if err != nil {
			a.courseAudioCh <- courseAudioLoaded{gen: gen, err: err}
			return
		}
		a.courseAudioCh <- courseAudioLoaded{gen: gen, player: p}
	}()
}

// courseAudioState reads a clip's state for a button: playing, paused,
// loading, or not started.
func (a *App) courseAudioState(key string) (current, busy, playing bool) {
	current = a.courseAudioKey == key
	if !current {
		return
	}
	if a.courseAudioBusy {
		return current, true, false
	}
	if p := a.courseAudioPlayer; p != nil {
		return current, false, p.Playing()
	}
	return
}

// ---- shelf ---------------------------------------------------------------

var courseLevelOrder = []string{"a1", "a2", "b1", "b2", "c1"}

func (a *App) courseShelfPage(c *ui.Context, tk design.Palette) {
	ink := courseColors(tk)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.courseScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(880).PaddingX(28).PaddingTop(22).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
					text(c, "课程", design.SizeTitle, 700, tk.Text)
					text(c, "系统语法课 · A1 到 C1 · 语法、发音、课文与练习",
						design.SizeCallout, 400, tk.Muted)
				})
				if a.courseCatalogLoaded {
					ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
						text(c, itoa(len(a.courseCatalog.Lessons()))+" 课", design.SizeHeadline, 700, ink.text(tk))
						text(c, "来自 speecher.org", design.SizeMicro, 400, tk.Faint)
					})
				}
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Width(250).Shrink(0).Children(func() {
					a.searchField(c, tk, &a.courseQuery, "搜索课程标题…", "搜索课程", 38, 10, false, true)
				})
				ui.Spacer(c).Grow(1)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					for i, lv := range courseLevelOrder {
						i, lv := i, lv
						on := a.courseLevel == lv
						lvInk := levelInk(tk, lv)
						b := tap(c).Key("courselvl:" + itoa(i)).Height(30).PaddingX(12).Radius(9).
							Center().Cursor(ui.CursorPointer)
						if on {
							b.Background(lvInk.tint).Border(1, lvInk.text(tk))
						} else {
							b.Background(tk.Well).Border(1, tk.Border)
							if b.Hovered() {
								b.Background(hoverWash(tk))
							}
						}
						b.Label(strings.ToUpper(lv))
						pressPose(b)
						b.Children(func() {
							fg := tk.Text
							if on {
								fg = lvInk.text(tk)
							}
							text(c, strings.ToUpper(lv), design.SizeCaption, pickN(500, 700, on), fg)
						})
						if b.Clicked() {
							if on {
								a.courseLevel = ""
							} else {
								a.courseLevel = lv
							}
							c.Invalidate()
						}
					}
					if a.courseLevel != "" {
						clear, clicked := tagButton(c, tk, "course-clear", "全部", nil)
						_ = clear
						if clicked {
							a.courseLevel = ""
							c.Invalidate()
						}
					}
				})
			})

			switch {
			case a.courseCatalogBusy && a.courseCatalog == nil:
				a.loadingPanel(c, tk, ink, "正在获取课程目录…",
					"从 speecher.org 读取 180 课的目录；打开过的课程会缓存在本地。")
				c.After(90 * time.Millisecond)
			case a.courseCatalogErr != "" && a.courseCatalog == nil:
				box := card(c, tk).FillWidth().Padding(24).Gap(10)
				box.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
						text(c, "课程目录没有拿到", design.SizeCallout, 600, tk.Text)
					})
					text(c, a.courseCatalogErr, design.SizeCaption, 400, tk.Muted)
					btn, clicked := tagButton(c, tk, "course-retry", "再试一次", lucide.RotateCw())
					btn.AlignSelf(ui.Start)
					if clicked {
						a.courseCatalogBusy = false
						a.courseCatalogErr = ""
						a.ensureCourseCatalog()
					}
				})
			case a.courseCatalogLoaded:
				a.courseShelfList(c, tk, ink)
			}

			ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
				text(c, "课程、课文与练习来自 speecher.org；打开过的课程会缓存在本地，总量不超过 48 MB，长期不用的会自动清理。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "每课都可以逐段阅读、点词查义、听发音，并在页面里完成练习。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
}

func (a *App) courseShelfList(c *ui.Context, tk design.Palette, ink listenInk) {
	q := strings.ToLower(strings.TrimSpace(a.courseQuery))
	if q != "" {
		a.courseSearchRows(c, tk, ink, q)
		return
	}
	if a.courseLevel != "" {
		for _, lv := range a.courseCatalog.Levels {
			if strings.ToLower(lv.Code) == a.courseLevel {
				a.courseLevelSection(c, tk, lv, true)
				return
			}
		}
		return
	}
	for _, lv := range a.courseCatalog.Levels {
		a.courseLevelSection(c, tk, lv, false)
	}
}

// courseLevelSection is one level: its badge, name and purpose, then its
// units. The shelf keeps the first two units visible and offers the rest,
// so five levels do not paint 180 rows the moment the app opens.
func (a *App) courseLevelSection(c *ui.Context, tk design.Palette,
	lv speecher.CourseLevel, only bool) {
	lvInk := levelInk(tk, lv.Code)
	count := 0
	for _, u := range lv.Units {
		count += len(u.Lessons)
	}
	expandKey := strings.ToLower(lv.Code)
	expanded := only || a.courseExpanded[expandKey]
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Height(30).PaddingX(11).Radius(9).Center().Shrink(0).
				Background(lvInk.tint).Children(func() {
				text(c, strings.ToUpper(lv.Code), 12, 700, lvInk.text(tk))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				text(c, lv.Name, design.SizeHeadline, 650, tk.Text)
				if lv.Blurb != "" {
					text(c, lv.Blurb, design.SizeMicro, 400, tk.Faint).
						MaxLines(1).Ellipsis("…")
				}
			})
			text(c, itoa(count)+" 课", design.SizeCaption, 500, tk.Faint)
		})
		for i, u := range lv.Units {
			i, u := i, u
			if !expanded && i >= 2 {
				break
			}
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, "第 "+itoa(u.No)+" 单元", design.SizeMicro, 600, tk.Muted).
						LetterSpacing(0.4)
					ui.Box(c).Grow(1).Basis(0).Height(1).Background(tk.Border)
					text(c, "第 "+itoa(u.From)+"–"+itoa(u.To)+" 课", design.SizeMicro, 400, tk.Muted)
				})
				a.courseRows(c, tk, u.Lessons, uint64(len(lv.Code))*131+uint64(u.No)*17, strings.ToLower(lv.Code))
			})
		}
		if !expanded && len(lv.Units) > 2 {
			ui.Row(c).FillWidth().Center().PaddingTop(2).Children(func() {
				btn, clicked := tagButton(c, tk, "coursemore:"+lv.Code,
					"展开 "+lv.Name+"全部 "+itoa(count)+" 课", lucide.ChevronDown())
				_ = btn
				if clicked {
					if a.courseExpanded == nil {
						a.courseExpanded = map[string]bool{}
					}
					a.courseExpanded[expandKey] = true
					a.moreAt = time.Now()
					c.Invalidate()
				}
			})
		}
	})
}

func (a *App) courseSearchRows(c *ui.Context, tk design.Palette, ink listenInk, q string) {
	var hits []speecher.CourseEntry
	for _, lv := range a.courseCatalog.Levels {
		if a.courseLevel != "" && strings.ToLower(lv.Code) != a.courseLevel {
			continue
		}
		for _, u := range lv.Units {
			for _, e := range u.Lessons {
				if strings.Contains(strings.ToLower(e.Title+" "+e.Goal), q) {
					hits = append(hits, e)
				}
			}
		}
	}
	if len(hits) == 0 {
		box := card(c, tk).FillWidth().Padding(28).Center().Gap(8)
		box.Children(func() {
			ui.Box(c).Size(46, 46).Radius(13).Center().Background(ink.tint).Children(func() {
				ui.Icon(c, lucide.Search()).FontSize(21).TextColor(ink.text(tk))
			})
			text(c, "没有找到匹配的课程", design.SizeHeadline, 600, tk.Text)
			text(c, "换一个关键词，或清除搜索看看全部课程。", design.SizeCaption, 400, tk.Faint)
			btn, clicked := tagButton(c, tk, "course-clear-query", "清除搜索", lucide.RotateCcw())
			_ = btn
			if clicked {
				a.courseQuery = ""
				c.Invalidate()
			}
		})
		return
	}
	text(c, "找到 "+itoa(len(hits))+" 课", design.SizeCaption, 500, tk.Faint)
	a.courseRows(c, tk, hits, uint64(len(q))*53, "")
}

// courseRows is one card of lesson rows. Both the shelf's unit groups and
// the search results use it, so a lesson looks the same wherever it appears.
func (a *App) courseRows(c *ui.Context, tk design.Palette, list []speecher.CourseEntry, run uint64, lv string) {
	listBox := card(c, tk).FillWidth().Padding(6).Gap(1)
	listBox.Children(func() {
		for n, e := range list {
			e := e
			row := tap(c).Key("course:" + e.Slug).FillWidth().Height(72).
				PaddingX(11).Radius(10).Row().AlignItems(ui.Center).Gap(11).
				Cursor(ui.CursorPointer)
			cur := a.courseSlug != "" && a.courseSlug == e.Slug
			bg := ui.Transparent
			if cur {
				bg = tk.Well
			} else if row.Hovered() {
				bg = tk.Well
			}
			row.Background(row.AnimateColor("bg", bg, design.Cross))
			pressPose(row)
			row.Children(func() {
				lvInk := levelInk(tk, e.Level)
				badge := ui.Box(c).Width(36).Height(36).Radius(10).Center().Shrink(0).
					Background(lvInk.tint)
				badge.Children(func() {
					if tag := courseKindTag(e.Kind); tag != "" {
						ui.Icon(c, pickIcon(lucide.RotateCcw(), lucide.ListChecks(), e.Kind == "control")).
							FontSize(15).TextColor(lvInk.text(tk))
					} else {
						text(c, itoa(e.No), 13, 700, lvInk.text(tk))
					}
				})
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					if lv == "" || courseKindTag(e.Kind) != "" {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							if lv == "" {
								ui.Box(c).Height(18).PaddingX(6).Radius(5).Center().Background(lvInk.tint).
									Children(func() {
										text(c, strings.ToUpper(e.Level), 9, 700, lvInk.text(tk))
									})
							}
							if tag := courseKindTag(e.Kind); tag != "" {
								chip(c, tk, tag, nil, tk.Muted, tk.Well)
							}
						})
					}
					text(c, e.Title, 16, 620, tk.Text).MaxLines(1).Ellipsis("…")
					if e.Goal != "" {
						text(c, e.Goal, design.SizeCaption, 400, tk.Muted).
							MaxLines(1).Ellipsis("…")
					}
				})
				ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
			})
			if n < 10 {
				stagger(row, run, n)
			} else {
				a.moreReveal(c, row, n, 10)
			}
			if row.Clicked() {
				a.openCourseLesson(e.Slug)
				c.Invalidate()
			}
		}
	})
}

func courseKindTag(kind string) string {
	switch kind {
	case "review":
		return "复习"
	case "control":
		return "级别测试"
	}
	return ""
}
