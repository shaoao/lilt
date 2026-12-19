package views

import (
	"sort"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

// A course lesson is long: nine steps of grammar, dialogue and exercises.
// The app keeps the reader's place in the record as a step key, an offset
// inside that step and the steps already finished, so opening the lesson
// again can put them back where they were instead of at the top.

// courseLoadSpot reads a lesson's record into the page's own state. It is
// called when a lesson opens, before the body arrives.
func (a *App) courseLoadSpot() {
	rec := a.Prog.CourseRecordOf(a.courseSlug)
	a.courseDone = map[string]bool{}
	for _, key := range rec.Done {
		a.courseDone[key] = true
	}
	a.courseComplete = rec.Complete
	a.courseResumeStep = rec.Step
	a.courseResumeIndex = rec.Index
	a.courseResumeOffset = rec.Offset
	a.courseResumeTry = 0
	a.courseResumeDone = rec.Step == "" && rec.Offset < 1
	a.courseStepEnter = time.Now()
	a.courseStepEnterIdx = a.courseCurrent
	a.courseSaveAt = time.Now().Add(900 * time.Millisecond)
	a.courseSavedY = -1
}

// courseStoreSpot writes the reader's place and the lesson's finished steps
// to the record. It returns whether anything meaningful changed, so a still
// page does not write the file.
func (a *App) courseStoreSpot(now time.Time) bool {
	if !a.courseLessonLoaded || a.courseSlug == "" || len(a.courseLesson.Steps) == 0 {
		return false
	}
	idx := a.courseCurrent
	if idx < 0 || idx >= len(a.courseLesson.Steps) {
		idx = 0
	}
	step := a.courseLesson.Steps[idx]
	key := courseStepKey(a.courseSlug, step, idx)
	offset := max(0, a.courseDetailScroll.Y)
	rec := a.Prog.CourseRecordOf(a.courseSlug)
	if rec.Step == key && rec.Index == idx && !rec.Complete && a.courseComplete == rec.Complete &&
		absf(rec.Offset-offset) < 24 && sameDone(rec.Done, a.courseDone) {
		return false
	}
	done := make([]string, 0, len(a.courseDone))
	for k, on := range a.courseDone {
		if on {
			done = append(done, k)
		}
	}
	sort.Strings(done)
	a.Prog.PutCourseRecord(a.courseSlug, domain.CourseRecord{
		Step:     key,
		Index:    idx,
		Title:    step.Title,
		Offset:   offset,
		Total:    len(a.courseLesson.Steps),
		Done:     done,
		Complete: a.courseComplete,
	}, now)
	return true
}

// courseNoteProgress is called after the lesson has laid out. It marks a
// step finished once the reader has stayed on it and moved on, marks a task
// step finished when every exercise in it has been checked, watches for the
// whole lesson being done, and saves the place now and then.
func (a *App) courseNoteProgress(c *ui.Context) {
	if !a.courseLessonLoaded || len(a.courseLesson.Steps) == 0 {
		return
	}
	now := time.Now()
	idx := a.courseCurrent
	if idx >= 0 && idx != a.courseStepEnterIdx {
		if a.courseStepEnterIdx >= 0 && a.courseStepEnterIdx < len(a.courseLesson.Steps) &&
			now.Sub(a.courseStepEnter) >= 2*time.Second {
			a.courseMarkDone(a.courseStepEnterIdx)
		}
		a.courseStepEnterIdx = idx
		a.courseStepEnter = now
	}
	// The last step cannot be walked past, so reaching the foot of the page
	// is how it finishes.
	if idx == len(a.courseLesson.Steps)-1 && a.courseDetailScroll.MaxY > 0 &&
		a.courseDetailScroll.Y >= a.courseDetailScroll.MaxY-24 &&
		now.Sub(a.courseStepEnter) >= 2*time.Second {
		a.courseMarkDone(idx)
	}
	a.courseRefreshTaskDone()
	if !a.courseComplete && a.courseAllDone() {
		a.courseComplete = true
		a.noteNow("这一课学完了")
	}
	if a.courseSaveAt.IsZero() || now.After(a.courseSaveAt) {
		if a.courseStoreSpot(now) {
			a.saveSoon(c)
		}
		a.courseSaveAt = now.Add(1500 * time.Millisecond)
	}
}

// courseMarkDone marks one step of the open lesson finished.
func (a *App) courseMarkDone(i int) {
	if i < 0 || i >= len(a.courseLesson.Steps) {
		return
	}
	if a.courseDone == nil {
		a.courseDone = map[string]bool{}
	}
	key := courseStepKey(a.courseSlug, a.courseLesson.Steps[i], i)
	if !a.courseDone[key] {
		a.courseDone[key] = true
	}
}

// courseRefreshTaskDone marks exercise steps whose every task has been
// checked. Scrolling past a task step is not the same as doing it, so this
// is the only way an exercise step finishes.
func (a *App) courseRefreshTaskDone() {
	for i, step := range a.courseLesson.Steps {
		n := 0
		all := true
		for bi, b := range step.Blocks {
			if b.Kind != "task" || b.Task == nil {
				continue
			}
			n++
			no := b.Task.No
			if no <= 0 {
				no = bi + 1
			}
			if !a.courseChecked[taskBase(a.courseSlug, no)] {
				all = false
				break
			}
		}
		if n > 0 && all {
			a.courseMarkDone(i)
		}
	}
}

// courseAllDone reports whether every step that is not optional has been
// finished. Optional steps are welcome but not required.
func (a *App) courseAllDone() bool {
	if len(a.courseLesson.Steps) == 0 {
		return false
	}
	for i, step := range a.courseLesson.Steps {
		if step.Optional {
			continue
		}
		key := courseStepKey(a.courseSlug, step, i)
		if !a.courseDone[key] {
			return false
		}
	}
	return true
}

// courseDoneCount is how many steps are finished, optional ones included.
func (a *App) courseDoneCount() int {
	n := 0
	for i, step := range a.courseLesson.Steps {
		if a.courseDone[courseStepKey(a.courseSlug, step, i)] {
			n++
		}
	}
	return n
}

// courseRemainMinutes is the reading time still ahead: the minutes of the
// steps not finished yet. A lesson whose steps carry no time falls back to
// its own estimate, scaled by the share of steps left.
func (a *App) courseRemainMinutes(l speecher.CourseLesson) int {
	left := 0
	for i, step := range l.Steps {
		if a.courseDone[courseStepKey(l.Slug, step, i)] {
			continue
		}
		left += step.Minutes
	}
	if left > 0 {
		return left
	}
	if l.Minutes > 0 && len(l.Steps) > 0 {
		share := float32(len(l.Steps)-a.courseDoneCount()) / float32(len(l.Steps))
		return int(float32(l.Minutes)*share + 0.5)
	}
	return 0
}

// courseApplyResume scrolls to the recorded spot once the step positions
// are known. It runs for a few frames, because the first frame that draws a
// lesson does not yet know where its sections sat.
func (a *App) courseApplyResume(c *ui.Context) {
	if a.courseResumeDone {
		return
	}
	if a.courseResumeStep == "" {
		a.courseResumeDone = true
		return
	}
	idx := a.courseResumeIndex
	if idx < 0 || idx >= len(a.courseLesson.Steps) {
		a.courseResumeDone = true
		return
	}
	useOffset := a.courseResumeOffset > 1
	if !useOffset && idx == 0 {
		a.courseResumeDone = true
		return
	}
	var target float32
	if useOffset {
		if a.courseDetailScroll.MaxY <= 0 {
			a.courseResumeTry++
			if a.courseResumeTry < 40 {
				c.After(60 * time.Millisecond)
			}
			return
		}
		target = min(a.courseResumeOffset, a.courseDetailScroll.MaxY)
	} else {
		y, ok := a.courseStepAbs[a.courseResumeStep]
		rel := y - a.courseContentTop
		if !ok || rel <= 0 || a.courseDetailScroll.MaxY <= 0 {
			a.courseResumeTry++
			if a.courseResumeTry < 40 {
				c.After(60 * time.Millisecond)
			}
			return
		}
		target = max(0, rel-8)
	}
	a.courseDetailScroll.ScrollTo(0, target, design.Settle)
	a.courseCurrent = idx
	a.courseStepEnterIdx = idx
	a.courseStepEnter = time.Now()
	// Hold the step while the spring settles, then let the scroll take over.
	a.courseJump = a.courseResumeStep
	a.courseJumpTry = 0
	a.courseResumeTry++
	if a.courseResumeTry >= 2 {
		a.courseResumeDone = true
	}
	c.After(60 * time.Millisecond)
}

// sameDone compares a stored done list with the page's set.
func sameDone(list []string, set map[string]bool) bool {
	seen := 0
	for _, key := range list {
		if !set[key] {
			return false
		}
		seen++
	}
	for _, on := range set {
		if on {
			seen--
		}
	}
	return seen == 0
}
