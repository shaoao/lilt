package views

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 阅读 and 课程 count their own time, apart from lessons, listening and
// typing. The clock runs only while the app is the one in front, the window
// is on screen and the learner is still moving through the page: a shelf
// left open, or a lesson behind another window, is not study. A single
// checkpoint is capped so a sleeping Mac cannot bank an afternoon, and a
// sitting is capped at three hours, the same as a lesson.

const (
	liveNone = iota
	liveReading
	liveCourse
)

// beginLiveClock starts timing an app's page, or moves the clock to another
// app when the learner switches without closing the last page.
func (a *App) beginLiveClock(kind int) {
	now := time.Now()
	if a.liveKind != kind {
		a.liveSpent = 0
	}
	a.liveKind = kind
	a.liveMark = now
	a.liveTouch = now
	a.liveY = -1
}

// endLiveClock banks what the page earned and stops the clock.
func (a *App) endLiveClock() {
	a.bankLiveClock()
	a.liveKind = liveNone
	a.liveMark = time.Time{}
	a.liveSpent = 0
	a.liveTouch = time.Time{}
	a.liveY = -1
}

// touchLiveClock says the learner did something on the timed page. It moves
// the checkpoint as well, so the quiet minutes before a return are never
// counted as reading.
func (a *App) touchLiveClock() {
	if a.liveKind == liveNone {
		return
	}
	a.liveTouch = time.Now()
	a.liveMark = a.liveTouch
}

// bankLiveClock folds the time since the last checkpoint into the profile.
func (a *App) bankLiveClock() {
	if a.liveKind == liveNone || a.liveMark.IsZero() {
		return
	}
	d := time.Since(a.liveMark)
	a.liveMark = time.Now()
	if d <= 0 {
		return
	}
	// A gap longer than five minutes is a break, not reading, and a page
	// that has not been touched for a minute and a half is a page left
	// open. Either way the clock starts again from now.
	if d > 5*time.Minute || time.Since(a.liveTouch) > 90*time.Second {
		return
	}
	if left := 3*time.Hour - a.liveSpent; left > 0 {
		d = min(d, left)
		switch a.liveKind {
		case liveReading:
			a.Prog.AddReadingStudy(d)
		case liveCourse:
			a.Prog.AddCourseStudy(d)
		}
		a.liveSpent += d
	}
}

// liveClock is called once per frame by the reading and course pages. It
// keeps the heartbeat going while the page is in front and touches the
// clock when the page moved by itself (a recording playing).
func (a *App) liveClock(c *ui.Context, kind int, moving bool) {
	if a.liveKind != kind {
		return
	}
	if moving {
		a.liveTouch = time.Now()
		a.liveMark = a.liveTouch
	}
	now := time.Now()
	if !c.WindowActive() || c.WindowHidden() || now.Sub(a.liveTouch) > 90*time.Second {
		a.liveMark = now
		return
	}
	a.bankLiveClock()
	c.After(4 * time.Second)
}

// scrollMoved reports whether a scroll position changed since the last
// frame, and keeps the last value. It is how a still page is told from a
// page being read.
func (a *App) scrollMoved(y float32) bool {
	moved := a.liveY >= 0 && y != a.liveY
	a.liveY = y
	return moved
}
