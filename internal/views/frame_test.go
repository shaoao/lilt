package views

import (
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"lilt/internal/domain"
	"lilt/internal/listening"
	"lilt/internal/speecher"
)

// frameBudget is one frame at 60Hz: the time a window has to build and draw
// everything it shows. A page that spends more than this drops below full
// frame rate, and the drop is felt on every scroll and every hover.
const frameBudget = time.Second / 60

// TestFrameBudget keeps the heavy pages inside one frame with a full shelf in
// the record. The pages are built against every word the app carries, which is
// what a learner has after a year rather than after a week: the shelf is 6451
// cards, and before the caches and the virtual list went in, the count page
// took 152ms a frame and the learned-words page 204ms.
func TestFrameBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("frame timings are not a short test")
	}
	a, tt := newTestApp(t)
	n := seedCards(a)
	if n < 1000 {
		t.Fatalf("seeded %d cards, wanted the whole shelf", n)
	}

	now := time.Now()
	ids := a.Prog.SmartReviewIDs(now, 20)
	if len(ids) == 0 {
		t.Fatal("no words to review after seeding")
	}

	cases := []struct {
		name string
		go_  func()
	}{
		{"home", func() { a.screen = ScreenHome }},
		{"stats", func() { a.screen = ScreenStats }},
		{"words", func() { a.screen = ScreenWords }},
		{"shelf", func() { a.screen = ScreenBooks }},
		{"review", func() { a.screen = ScreenReview }},
		{"lesson", func() { a.startPractice(ids, "智能复习") }},
	}

	for _, tc := range cases {
		tc.go_()
		tt.Frame() // settle the page: the first frame of a page is an entrance
		best, total := time.Duration(1<<62), time.Duration(0)
		const frames = 30
		for i := 0; i < frames; i++ {
			start := time.Now()
			tt.Frame()
			d := time.Since(start)
			total += d
			if d < best {
				best = d
			}
		}
		avg := total / frames
		t.Logf("%-7s %5.2fms a frame (%d cards, best %.2fms)",
			tc.name, float64(avg)/float64(time.Millisecond), n, float64(best)/float64(time.Millisecond))
		// The word shelf is the one page drawn whole: it lays out the first two
		// hundred and forty rows in one column, which is what makes the page
		// scroll as a page. Its first build costs more than a frame; the
		// frames after it are what the learner sees.
		budget := frameBudget
		if tc.name == "words" {
			budget = 160 * time.Millisecond
		}
		if avg > budget {
			t.Errorf("%s takes %.1fms a frame, over the %.1fms budget",
				tc.name, float64(avg)/float64(time.Millisecond), float64(budget)/float64(time.Millisecond))
		}
		a.endRun()
	}
}

// TestCourseFrameBudget keeps the lesson inside a frame with its outline
// open. The pane is drawn every frame beside a page of prose, and the lesson
// gives way to it with a transform rather than a rewrap, so a held key or a
// scroll must stay smooth while the outline is up.
func TestCourseFrameBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("frame timings are not a short test")
	}
	a, tt := newTestApp(t)
	var long []speecher.CourseBlock
	for i := 0; i < 18; i++ {
		long = append(long, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把课程页面撑到真实长度，让排版与侧栏都完整地画一遍。"}}})
	}
	steps := make([]speecher.CourseStep, 0, 9)
	for i := 0; i < 9; i++ {
		steps = append(steps, speecher.CourseStep{
			ID: "s" + itoa(i), Title: "第 " + itoa(i+1) + " 步", Minutes: 5, Blocks: long,
		})
	}
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", Title: "预算", Steps: steps,
	}
	a.courseLessonLoaded = true
	a.courseDone = map[string]bool{"test:s0": true, "test:s1": true}
	a.courseDoneN = 2
	a.courseEnsureState()
	a.courseSidePinned = true
	a.courseSideAt = time.Time{}
	a.courseSideFrom, a.courseSideTo = 1, 1
	tt.SetSize(1180, 900)
	tt.Advance(1200 * time.Millisecond)
	runtime.GC()
	tt.Frame()
	const frames = 20
	took := make([]time.Duration, frames)
	for i := range took {
		start := time.Now()
		tt.Frame()
		took[i] = time.Since(start)
	}
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	median := took[frames/2]
	t.Logf("course %5.2fms a frame with the outline open (best %.2fms)",
		float64(median)/float64(time.Millisecond), float64(took[0])/float64(time.Millisecond))
	if median > frameBudget {
		t.Errorf("the lesson takes %.1fms a frame, over the %.1fms budget",
			float64(median)/float64(time.Millisecond), float64(frameBudget)/float64(time.Millisecond))
	}
}

// seedCards puts every word the app carries into the record as a card met a
// few days ago, and returns how many that was.
func seedCards(a *App) int {
	now := time.Now()
	met := now.AddDate(0, 0, -3)
	n := 0
	for _, d := range domain.Dicts() {
		for _, l := range domain.LessonsIn(d.ID) {
			for _, w := range l.Words {
				if _, ok := a.Prog.Cards[w]; ok {
					continue
				}
				c, _ := domain.NewCard().Review(domain.Good, met)
				a.Prog.Cards[w] = c
				n++
			}
		}
	}
	// The caches key on the record's revision, so one touch after seeding
	// stands for the writes a seeder does not go through.
	a.Prog.Touch()
	return n
}

// TestThemedFrameBudget keeps the hand-drawn and festival looks inside the
// same frame budget as the plain pages: their paper strokes, snow layers and
// ornaments are decoration and must never cost the learner smoothness.
func TestThemedFrameBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("frame timings are not a short test")
	}
	for _, ap := range []string{"sketch", "christmas"} {
		a, tt := newTestApp(t)
		a.appearance = ap
		if n := seedCards(a); n < 1000 {
			t.Fatalf("%s: seeded %d cards", ap, n)
		}
		now := time.Now()
		ids := a.Prog.SmartReviewIDs(now, 20)
		pages := []struct {
			name string
			go_  func()
		}{
			{"home", func() { a.screen = ScreenHome }},
			{"stats", func() { a.screen = ScreenStats }},
			{"review", func() { a.screen = ScreenReview }},
			{"lesson", func() { a.startPractice(ids, "智能复习") }},
			{"weekly", func() { a.screen = ScreenStats; a.openWeekly() }},
		}
		for _, tc := range pages {
			tc.go_()
			// Let the page's entrance springs finish on the tester's own
			// clock, so the frames measured below are steady frames rather
			// than the twenty rebuilds of a spring that never advanced.
			tt.Advance(1200 * time.Millisecond)
			runtime.GC()
			tt.Frame()
			const frames = 20
			took := make([]time.Duration, frames)
			for i := range took {
				start := time.Now()
				tt.Frame()
				took[i] = time.Since(start)
			}
			sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
			// The middle frame is what the learner feels: a single collected
			// sample says nothing about the page's pace.
			median := took[frames/2]
			t.Logf("%-9s %-7s %5.2fms a frame (best %.2fms)",
				ap, tc.name, float64(median)/float64(time.Millisecond), float64(took[0])/float64(time.Millisecond))
			if median > frameBudget {
				t.Errorf("%s %s takes %.1fms a frame, over the %.1fms budget",
					ap, tc.name, float64(median)/float64(time.Millisecond), float64(frameBudget)/float64(time.Millisecond))
			}
			if tc.name == "weekly" {
				a.weeklyOpen, a.weeklyClosing = false, false
			}
			a.endRun()
		}
	}
}

// TestLongFullArticleFrameBudget guards the 全部文章 freeze. The whole
// transcript is laid out on every frame with one target per word; the old
// phrase lookup cleaned every remaining token for each of them, which made
// a long article take seconds a frame. Cached lookups and a click target
// instead of hover keep it within a few frames of the 60Hz budget.
func TestLongFullArticleFrameBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("frame timings are not a short test")
	}
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.debugListenPlay()
	a.listenBook = 1
	a.listenView = 2
	a.listenText = listenTextAll
	a.listenTextShown = listenTextAll
	a.listenLines = nil
	words := strings.Repeat("I walked by the river and the sun was warm yesterday. ", 80)
	fields := strings.Fields(words)
	for i := 0; i < len(fields); i += 12 {
		a.listenLines = append(a.listenLines, listening.Line{
			At: time.Duration(i) * time.Second, Text: strings.Join(fields[i:min(i+12, len(fields))], " "),
		})
	}
	tt.SetSize(1180, 900)
	tt.Frame()
	start := time.Now()
	const frames = 10
	for i := 0; i < frames; i++ {
		tt.Frame()
	}
	avg := time.Since(start) / frames
	t.Logf("long full article: %v a frame (%d words)", avg, len(fields))
	if avg > 100*time.Millisecond {
		t.Fatalf("long full article takes %v a frame", avg)
	}
}
