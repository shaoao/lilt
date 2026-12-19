package views

import (
	"sort"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/domain"
)

// A course lesson is long: nine steps of grammar, dialogue and exercises.
// The app keeps the reader's place in the record as a step key, an offset
// inside that step and the steps already finished, so opening the lesson
// again can put them back where they were instead of at the top.

// courseLoadSpot reads a lesson's record into the page's own state. It is
// called when a lesson opens, before the body arrives. The page still
// starts at the top; the record only decides whether the resume prompt is
// offered.
func (a *App) courseLoadSpot() {
	rec := a.Prog.CourseRecordOf(a.courseSlug)
	a.courseDone = map[string]bool{}
	a.courseDoneN = 0
	for _, key := range rec.Done {
		a.courseDone[key] = true
		a.courseDoneN++
	}
	a.courseComplete = rec.Complete
	a.courseResumeAsk = rec.Step != "" &&
		!(rec.Index == 0 && rec.Offset <= 1 && len(rec.Done) == 0)
	a.courseStepEnter = time.Now()
	a.courseStepEnterIdx = a.courseCurrent
	a.courseSaveAt = time.Now().Add(900 * time.Millisecond)
	a.courseTaskStamp = 0
	a.courseTaskSeen = 0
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
	// A page still showing the resume prompt has not been read yet: quitting
	// at its top must not overwrite the place it is offering to go back to.
	if a.courseResumeAsk && offset < 24 && rec.Offset >= 24 {
		return false
	}
	if rec.Step == key && rec.Index == idx && a.courseComplete == rec.Complete &&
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
// step finished once the reader has stayed on it and moved on, watches for
// the whole lesson being done, and saves the place now and then. Task
// completion is scanned only when a verdict changed, so a quiet frame costs
// almost nothing and the page can hold a fast refresh rate.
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
	if a.courseTaskStamp != a.courseTaskSeen {
		a.courseTaskSeen = a.courseTaskStamp
		a.courseRefreshTaskDone()
	}
	if a.courseSaveAt.IsZero() || now.After(a.courseSaveAt) {
		if a.courseStoreSpot(now) {
			if a.courseSaveDiskAt.IsZero() || now.After(a.courseSaveDiskAt) {
				a.saveSoon(c)
				a.courseSaveDiskAt = now.Add(10 * time.Second)
			}
		}
		a.courseSaveAt = now.Add(time.Second)
	}
}

// courseMarkDone marks one step of the open lesson finished. The count and
// the lesson's completion move with it, locally and at once.
func (a *App) courseMarkDone(i int) {
	if i < 0 || i >= len(a.courseLesson.Steps) {
		return
	}
	if a.courseDone == nil {
		a.courseDone = map[string]bool{}
	}
	key := courseStepKey(a.courseSlug, a.courseLesson.Steps[i], i)
	if a.courseDone[key] {
		return
	}
	a.courseDone[key] = true
	a.courseDoneN++
	if !a.courseComplete && a.courseAllDone() {
		a.courseComplete = true
		a.noteNow("这一课学完了")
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
// It is maintained as steps are marked rather than counted per frame.
func (a *App) courseDoneCount() int {
	return a.courseDoneN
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
