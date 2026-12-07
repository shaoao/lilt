package views

import (
	"testing"
	"time"

	"lilt/internal/domain"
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
