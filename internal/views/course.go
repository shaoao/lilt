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
	if a.courseDone == nil {
		a.courseDone = map[string]bool{}
	}
}

// coursePage is the app's root: it drains whatever is in flight, then draws
// the shelf or the lesson with the app's own page entrance.
func (a *App) coursePage(c *ui.Context, tk design.Palette) {
	a.pollCourse(c)
	a.ensureCourseCatalog()
	a.courseEnsureState()
	a.courseRecoverLesson()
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

// courseRecoverLesson puts a lesson back on screen when the app is returned
// to from another page. Leaving the course frees its parsed body; coming
// back must not leave an empty page, so the last lesson is opened again from
// the cache or the network.
func (a *App) courseRecoverLesson() {
	if a.courseView != 1 || a.courseLessonLoaded || a.courseLessonBusy || a.courseSlug != "" {
		return
	}
	slug := a.Prog.LastCourse
	if slug == "" {
		a.courseView = 0
		return
	}
	a.openCourseLesson(slug)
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
	if a.courseDone == nil {
		a.courseLoadSpot()
	}
	a.courseChecked = map[string]bool{}
	a.courseScores = map[string][2]int{}
	a.courseReveal = map[string]bool{}
	a.courseInputs = map[string]*string{}
	a.coursePicks = map[string]int{}
	a.courseSel = map[string]*string{}
	a.courseOrder = map[string][]int{}
	a.courseStepAbs = map[string]float32{}
	a.courseProseCache = nil
	a.courseStepH = nil
	a.courseStepW = 0
	a.courseStepKey = l.Slug
	a.courseMarksResetUI()
	a.courseCurrent = 0
	a.courseStepEnterIdx = 0
	a.courseStepEnter = time.Now()
	a.courseRun++
}

// courseBack walks the course stack back one page.
func (a *App) courseBack() {
	if a.courseLessonLoaded {
		a.courseStoreSpot(time.Now())
	}
	a.endLiveClock()
	a.courseStopAudio()
	a.courseView = 0
	a.courseDir = -1
	a.coursePageKey++
	a.courseFilterOpen = false
	a.courseDetailScroll.Y = 0
	a.courseUnloadLesson()
	a.lookupOn = false
	a.hoverKey, a.hoverSaid = "", ""
	a.save()
}

// leaveCourse stops the course's recording when the app is left, banks the
// lesson's place and time, and lets go of the parsed body: coming back reads
// it from the cache rather than keeping a whole lesson alive for a page
// nobody is looking at.
func (a *App) leaveCourse(next Screen) {
	if a.screen == ScreenCourse && next != ScreenCourse {
		if a.courseLessonLoaded {
			a.courseStoreSpot(time.Now())
		}
		a.endLiveClock()
		a.courseStopAudio()
		a.courseUnloadLesson()
		a.save()
	}
}

// courseUnloadLesson drops the open lesson's parsed blocks and per-task
// state. The record keeps the place, so the next open resumes it.
func (a *App) courseUnloadLesson() {
	a.courseLesson = speecher.CourseLesson{}
	a.courseLessonLoaded = false
	a.courseLessonBusy = false
	a.courseLessonErr = ""
	a.courseSlug = ""
	a.courseDone = nil
	a.courseDoneN = 0
	a.courseMarksResetUI()
	a.courseComplete = false
	a.courseResumeAsk = false
	a.courseResumeOut = time.Time{}
	a.courseResumeH = 0
	a.courseTaskStamp = 0
	a.courseTaskSeen = 0
	a.courseJump = ""
	a.courseJumpUseY = false
	a.courseJumpTry = 0
	a.courseSidePinned = false
	a.courseSideAt = time.Time{}
	a.courseSideFrom, a.courseSideTo = 0, 0
	a.courseSideScroll.Y = 0
	a.courseChecked = nil
	a.courseScores = nil
	a.courseReveal = nil
	a.courseInputs = nil
	a.coursePicks = nil
	a.courseSel = nil
	a.courseOrder = nil
	a.courseStepAbs = nil
	a.courseProseCache = nil
	a.courseStepH = nil
	a.courseStepW = 0
	a.courseStepKey = ""
	a.courseCurrent = 0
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
	if a.courseLessonLoaded {
		a.courseStoreSpot(time.Now())
	}
	a.courseSlug = slug
	a.courseView = 1
	a.courseDir = 1
	a.coursePageKey++
	a.courseFilterOpen = false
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
	a.courseScrollTop = 0
	a.courseCurrent = 0
	a.courseDetailScroll.Y = 0
	a.courseJump = ""
	a.courseJumpUseY = false
	a.courseJumpTry = 0
	a.courseSidePinned = false
	a.courseSideAt = time.Time{}
	a.courseSideFrom, a.courseSideTo = 0, 0
	a.courseSideScroll.Y = 0
	a.courseResumeOut = time.Time{}
	a.courseResumeH = 0
	a.lookupOn = false
	a.courseLesson = speecher.CourseLesson{Slug: slug}
	if e := a.courseEntry(slug); e != nil {
		a.courseLesson.Level = e.Level
		a.courseLesson.No = e.No
		a.courseLesson.Title = e.Title
	}
	// The record says where this lesson was left, and names it as the one
	// the course shelf offers to continue. The page itself still opens at
	// the top; a prompt offers to go back to the saved place.
	a.courseLoadSpot()
	rec := a.Prog.CourseRecordOf(slug)
	if rec.Title == "" {
		rec.Title = a.courseLesson.Title
	}
	a.Prog.PutCourseRecord(slug, rec, time.Now())
	a.beginLiveClock(liveCourse)
	a.save()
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
	a.touchLiveClock()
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
					sketchPageTitle(c, tk, "课程", sketchBook, 46, 38, -4)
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
						if tk.Sketch {
							col := withAlpha(tk.Ink, 0.45)
							if on {
								col = withAlpha(lvInk.bright, 0.62)
							}
							skOutline(b, 8, col, 1.25, skSeed("courselvl"+itoa(i)))
						}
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
					a.courseFilterButton(c, tk, ink)
				})
			})

			a.courseResumeHero(c, tk, ink)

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
	a.courseFilterSheet(c, tk, ink)
	if a.courseFilterOpen {
		c.AnimationFrame()
	}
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
				if !a.courseLevelFiltered(lv) {
					a.courseFilterEmpty(c, tk, ink)
					return
				}
				a.courseLevelSection(c, tk, lv, true)
				return
			}
		}
		return
	}
	drawn := 0
	for _, lv := range a.courseCatalog.Levels {
		if !a.courseLevelFiltered(lv) {
			continue
		}
		a.courseLevelSection(c, tk, lv, false)
		drawn++
	}
	if drawn == 0 {
		a.courseFilterEmpty(c, tk, ink)
	}
}

// courseFilterOn reports whether either course filter narrows the shelf.
func (a *App) courseFilterOn() bool { return a.courseHideDone || a.courseOnlyReview }

// coursePasses is one lesson against the filter. A finished lesson is
// hidden by 未完成; 复习与测试 keeps only review and level-test lessons.
func (a *App) coursePasses(e speecher.CourseEntry) bool {
	if a.courseHideDone && a.Prog.CourseRecordOf(e.Slug).Complete {
		return false
	}
	if a.courseOnlyReview && e.Kind != "review" && e.Kind != "control" {
		return false
	}
	return true
}

// courseFilterList applies the shelf filter to a run of lessons.
func (a *App) courseFilterList(list []speecher.CourseEntry) []speecher.CourseEntry {
	if !a.courseFilterOn() {
		return list
	}
	out := make([]speecher.CourseEntry, 0, len(list))
	for _, e := range list {
		if a.coursePasses(e) {
			out = append(out, e)
		}
	}
	return out
}

// courseUnitsOf filters a level's units for the shelf, dropping lessons and
// units the filter hides. A level with nothing left is not drawn.
func (a *App) courseUnitsOf(lv speecher.CourseLevel) []speecher.CourseUnit {
	if !a.courseFilterOn() {
		return lv.Units
	}
	out := make([]speecher.CourseUnit, 0, len(lv.Units))
	for _, u := range lv.Units {
		filtered := a.courseFilterList(u.Lessons)
		if len(filtered) == 0 {
			continue
		}
		u.Lessons = filtered
		out = append(out, u)
	}
	return out
}

func (a *App) courseLevelFiltered(lv speecher.CourseLevel) bool {
	if !a.courseFilterOn() {
		return true
	}
	for _, u := range lv.Units {
		for _, e := range u.Lessons {
			if a.coursePasses(e) {
				return true
			}
		}
	}
	return false
}

// courseFilterEmpty is the shelf with nothing left to show.
func (a *App) courseFilterEmpty(c *ui.Context, tk design.Palette, ink listenInk) {
	box := card(c, tk).FillWidth().Padding(28).Center().Gap(8)
	box.Children(func() {
		ui.Box(c).Size(46, 46).Radius(13).Center().Background(ink.tint).Children(func() {
			ui.Icon(c, lucide.Filter()).FontSize(21).TextColor(ink.text(tk))
		})
		text(c, "筛选后没有课程了", design.SizeHeadline, 600, tk.Text)
		text(c, "换一个筛选条件，或清除筛选看看全部 180 课。", design.SizeCaption, 400, tk.Faint)
		if btn, clicked := tagButton(c, tk, "course-filter-clear", "清除筛选", lucide.RotateCcw()); clicked {
			_ = btn
			a.courseHideDone = false
			a.courseOnlyReview = false
			c.Invalidate()
		}
	})
}

// courseLevelSection is one level: its badge, name and purpose, then its
// units. The shelf keeps the first two units visible and offers the rest,
// so five levels do not paint 180 rows the moment the app opens.
func (a *App) courseLevelSection(c *ui.Context, tk design.Palette,
	lv speecher.CourseLevel, only bool) {
	lvInk := levelInk(tk, lv.Code)
	units := a.courseUnitsOf(lv)
	count := 0
	for _, u := range units {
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
		for i, u := range units {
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
		if !expanded && len(units) > 2 {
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
			if a.courseFilterOn() {
				text(c, "搜索和筛选一起用可能太窄了，清除筛选再试试。", design.SizeCaption, 400, tk.Faint)
				if btn, clicked := tagButton(c, tk, "course-filter-clear", "清除筛选", lucide.RotateCcw()); clicked {
					_ = btn
					a.courseHideDone = false
					a.courseOnlyReview = false
					c.Invalidate()
				}
			} else {
				text(c, "换一个关键词，或清除搜索看看全部课程。", design.SizeCaption, 400, tk.Faint)
				btn, clicked := tagButton(c, tk, "course-clear-query", "清除搜索", lucide.RotateCcw())
				_ = btn
				if clicked {
					a.courseQuery = ""
					c.Invalidate()
				}
			}
		})
		return
	}
	hits = a.courseFilterList(hits)
	if len(hits) == 0 {
		a.courseFilterEmpty(c, tk, ink)
		return
	}
	text(c, "找到 "+itoa(len(hits))+" 课", design.SizeCaption, 500, tk.Faint)
	a.courseRows(c, tk, hits, uint64(len(q))*53, "")
}

// courseRows is one card of lesson rows. Both the shelf's unit groups and
// the search results use it, so a lesson looks the same wherever it appears.
func (a *App) courseRows(c *ui.Context, tk design.Palette, list []speecher.CourseEntry, run uint64, lv string) {
	ink := courseColors(tk)
	listBox := card(c, tk).FillWidth().Padding(6).Gap(1)
	listBox.Children(func() {
		for n, e := range list {
			e := e
			rec := a.Prog.CourseRecordOf(e.Slug)
			last := rec.At > 0 && a.Prog.LastCourse == e.Slug
			row := tap(c).Key("course:" + e.Slug).FillWidth().Height(78).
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
					if rec.Total > 0 && rec.Index > 0 && !rec.Complete {
						bar(c, tk, float32(len(rec.Done))/float32(rec.Total), "course-row:"+e.Slug)
					}
				})
				if last && !rec.Complete {
					chip(c, tk, "继续", lucide.Play(), ink.text(tk), ink.tint)
				}
				if rec.Complete {
					chip(c, tk, "已完成", lucide.Check(), tk.Success, tk.SuccessTint)
				}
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

// courseResumeHero is the shelf's first card when a lesson is in progress:
// the lesson, the step it stopped on, how much of it is done, and one press
// to go back. It is the answer to "where was I" before the list is read.
func (a *App) courseResumeHero(c *ui.Context, tk design.Palette, ink listenInk) {
	if !a.courseCatalogLoaded {
		return
	}
	slug := a.Prog.LastCourse
	if slug == "" {
		return
	}
	e := a.courseEntry(slug)
	if e == nil {
		return
	}
	if a.courseFilterOn() && !a.coursePasses(*e) {
		return
	}
	rec := a.Prog.CourseRecordOf(slug)
	if rec.Step == "" || (rec.Index == 0 && rec.Offset <= 1 && len(rec.Done) == 0) {
		return
	}
	lvInk := levelInk(tk, e.Level)
	total := rec.Total
	if total <= 0 {
		total = 1
	}
	frac := float32(len(rec.Done)) / float32(total)
	box := card(c, tk).FillWidth().Padding(14).Gap(12).Row().AlignItems(ui.Center)
	if !tk.Sketch {
		box.Background(ink.tint)
	}
	box.Children(func() {
		ui.Box(c).Width(38).Height(38).Radius(11).Center().Shrink(0).
			Background(pick(tk.Surface, lvInk.tint, !tk.Sketch)).Children(func() {
			if rec.Complete {
				ui.Icon(c, lucide.Check()).FontSize(17).TextColor(tk.Success)
			} else {
				text(c, itoa(e.No), 14, 700, lvInk.text(tk))
			}
		})
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, "继续上次学习", design.SizeMicro, 650, ink.text(tk)).
					LetterSpacing(0.3)
				if rec.Complete {
					chip(c, tk, "已完成", lucide.Check(), tk.Success, tk.SuccessTint)
				}
			})
			text(c, e.Title, design.SizeBody, 650, tk.Text).MaxLines(1).Ellipsis("…")
			meta := "第 " + itoa(rec.Index+1) + " / " + itoa(total) + " 步"
			if rec.Title != "" {
				meta += " · " + rec.Title
			}
			meta += " · 已完成 " + itoa(len(rec.Done)) + " 步"
			text(c, meta, design.SizeMicro, 400, tk.Muted).MaxLines(1).Ellipsis("…")
			bar(c, tk, frac, "course-hero:"+slug)
		})
		open := tap(c).Key("course-resume-learn:" + slug).Height(34).PaddingX(16).Radius(10).
			Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
			Background(ink.text(tk))
		pressPose(open)
		open.Label("继续学习")
		open.Children(func() {
			fg := ui.RGB(255, 255, 255)
			if tk.Dark {
				fg = ink.deep
			}
			text(c, pickTernary("继续学习", "再看一遍", rec.Complete), design.SizeCaption, 650, fg)
			ui.Icon(c, lucide.ArrowRight()).FontSize(12).TextColor(fg)
		})
		if open.Clicked() {
			a.openCourseLesson(slug)
			c.Invalidate()
		}
	})
}

// courseFilterButton is the 筛选 control beside the level chips. It says how
// many filters are on, so the shelf says why it is narrowed.
func (a *App) courseFilterButton(c *ui.Context, tk design.Palette, ink listenInk) {
	label := "筛选"
	n := 0
	if a.courseHideDone {
		n++
	}
	if a.courseOnlyReview {
		n++
	}
	if n > 0 {
		label = "筛选 · " + itoa(n)
	}
	b := tap(c).Key("course-filter").Height(30).PaddingX(11).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg, fg := tk.Well, tk.Muted
	if a.courseFilterOpen || n > 0 {
		bg, fg = ink.tint, ink.text(tk)
	} else if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		col := withAlpha(tk.Ink, 0.45)
		if a.courseFilterOpen || n > 0 {
			col = withAlpha(ink.text(tk), 0.62)
		}
		skOutline(b, 8, col, 1.25, skSeed("course-filter"))
	}
	b.Label(label)
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.SlidersHorizontal()).FontSize(12).TextColor(fg)
		text(c, label, design.SizeCaption, 600, fg)
	})
	if b.Clicked() {
		if a.courseFilterOpen {
			a.courseFilterOpen = false
		} else {
			a.courseFilterOpen = true
			a.courseFilterAt = time.Now()
			a.courseFilterAnchor = b.Bounds()
		}
		c.Invalidate()
	}
}

// courseFilterSheet is the two filters the shelf offers: hide what is
// finished, and show only review and level-test lessons. Both apply at once
// and the list behind the sheet updates as they change.
func (a *App) courseFilterSheet(c *ui.Context, tk design.Palette, ink listenInk) {
	if !a.courseFilterOpen {
		return
	}
	close := func() { a.courseFilterOpen = false }
	if c.KeyDown(ui.KeyEscape) && !c.FocusTakesText() {
		close()
		return
	}
	winW, winH := c.Size()
	w := min(float32(352), winW-32)
	h := min(float32(222), winH-72)
	x, y := popoverAt(a.courseFilterAnchor, 0, 0, winW, winH, w, h)
	sheetScrim(c, tk, false, false, close)
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(14).Background(tk.Surface).Border(1, tk.Border).
			Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
		if tk.Sketch {
			panel = skFrame(panel, tk, 13)
		}
		panel.OnClick(func() {})
		design.Enter(c, panel, "course-filter", ui.Pose{Y: 6, Scale: 0.98, Fade: 1}, design.Cross)
		panel.Children(func() {
			ui.Column(c).FillWidth().FillHeight().Children(func() {
				ui.Row(c).FillWidth().Shrink(0).Padding(13, 14, 6, 14).AlignItems(ui.Center).Children(func() {
					text(c, "筛选课程", design.SizeBody, 700, tk.Text)
					ui.Spacer(c).Grow(1)
					closeBtn := tap(c).Key("course-filter-x").Size(24, 24).Radius(7).Center().
						Cursor(ui.CursorPointer)
					if closeBtn.Hovered() {
						closeBtn.Background(hoverWash(tk))
					}
					closeBtn.Label("关闭")
					closeBtn.Children(func() {
						ui.Icon(c, lucide.X()).FontSize(13).TextColor(tk.Faint)
					})
					if closeBtn.Clicked() {
						close()
					}
				})
				hairline(c, tk)
				ui.Column(c).FillWidth().Padding(10, 14, 14, 14).Gap(12).Children(func() {
					text(c, "选择要显示的课程", design.SizeCaption, 500, tk.Faint)
					ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						choice := func(key, title string, on bool, set func(bool)) {
							b := tap(c).Key("cf:" + key).Height(36).PaddingX(14).Radius(10).
								Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
							bg, fg := tk.Well, tk.Muted
							if on {
								bg, fg = ink.tint, ink.text(tk)
							} else if b.Hovered() {
								bg = hoverWash(tk)
							}
							b.Background(b.AnimateColor("bg", bg, design.Cross))
							if tk.Sketch {
								col := withAlpha(tk.Ink, 0.45)
								if on {
									col = withAlpha(ink.text(tk), 0.62)
								}
								skOutline(b, 9, col, 1.25, skSeed("cf"+key))
							}
							b.Label(title)
							b.Children(func() {
								if on {
									ui.Icon(c, lucide.Check()).FontSize(12).TextColor(fg)
								}
								text(c, title, design.SizeCaption, 600, fg)
							})
							if b.Clicked() {
								set(!on)
								c.Invalidate()
							}
						}
						choice("done", "未完成", a.courseHideDone, func(v bool) {
							a.courseHideDone = v
							if v {
								a.courseOnlyReview = false
							}
						})
						choice("review", "复习与测试", a.courseOnlyReview, func(v bool) {
							a.courseOnlyReview = v
							if v {
								a.courseHideDone = false
							}
						})
					})
					hairline(c, tk)
					shown, total := a.courseFilterCount()
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						text(c, "显示 "+itoa(shown)+" / "+itoa(total)+" 课",
							design.SizeCaption, 500, tk.Muted)
						ui.Spacer(c).Grow(1)
						if a.courseFilterOn() {
							if btn, clicked := tagButton(c, tk, "course-filter-reset", "清除筛选",
								lucide.RotateCcw()); clicked {
								_ = btn
								a.courseHideDone = false
								a.courseOnlyReview = false
								c.Invalidate()
							}
						}
					})
				})
			})
		})
	})
	c.AnimationFrame()
}

// courseFilterCount is how many lessons the current filter shows, over the
// whole catalogue.
func (a *App) courseFilterCount() (shown, total int) {
	if a.courseCatalog == nil {
		return 0, 0
	}
	for _, lv := range a.courseCatalog.Levels {
		for _, u := range lv.Units {
			for _, e := range u.Lessons {
				total++
				if a.coursePasses(e) {
					shown++
				}
			}
		}
	}
	return shown, total
}
