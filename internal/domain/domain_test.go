package domain

import (
	"math"
	"testing"
	"time"
)

// TestRetrievabilityAtStability pins the property the whole scheduler rests
// on: an item of stability S has a 90% chance of recall exactly S days
// later. If this drifts, every interval the app shows is wrong.
func TestRetrievabilityAtStability(t *testing.T) {
	for _, s := range []float64{0.5, 1, 3.7, 21, 120, 365} {
		c := Card{Stability: s, State: StateReview}
		if got := c.Retrievability(s); math.Abs(got-TargetRetention) > 1e-6 {
			t.Errorf("stability %v: retrievability %v, want %v", s, got, TargetRetention)
		}
	}
}

// TestIntervalsGrow checks that a well-remembered item comes back later
// each time, and that no single answer can schedule an item a year out.
func TestIntervalsGrow(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local)
	c := NewCard()
	var last float64
	for i := 0; i < 6; i++ {
		var ivl float64
		c, ivl = c.Review(Good, now)
		if ivl < last {
			t.Fatalf("review %d: interval %v fell below the previous %v", i, ivl, last)
		}
		if ivl > 365 {
			t.Fatalf("review %d: interval %v past the cap", i, ivl)
		}
		last = ivl
		now = now.Add(time.Duration(ivl * 24 * float64(time.Hour)))
	}
	if last < 3 {
		t.Errorf("six successful reviews only reached %v days", last)
	}
}

// TestBeginnerRamp checks the first skip: a word met once must not wait
// days to be seen again, which is the failure mode a plain FSRS has for a
// learner who does not already know the word.
func TestBeginnerRamp(t *testing.T) {
	now := time.Now()
	c := NewCard()
	c, ivl := c.Review(Good, now)
	if ivl != 1 {
		t.Errorf("first interval %v days, want 1", ivl)
	}
}

// TestLapseKeepsHistory checks that missing a well-known word lowers its
// interval a lot but does not reset it to a beginner's.
func TestLapseKeepsHistory(t *testing.T) {
	now := time.Now()
	c := NewCard()
	for i := 0; i < 4; i++ {
		c, _ = c.Review(Good, now)
		now = now.Add(time.Duration(c.Interval * 24 * float64(time.Hour)))
	}
	known := c.Interval
	c, ivl := c.Review(Again, now)
	if ivl >= known {
		t.Errorf("lapse interval %v not below the known interval %v", ivl, known)
	}
	if c.Lapses != 1 {
		t.Errorf("lapses %d, want 1", c.Lapses)
	}
}

// TestGradeForUsesTime is the auto-grade: fast and right is Easy, slow and
// right is Hard, wrong is Again, and a second attempt never outranks Hard.
func TestGradeForUsesTime(t *testing.T) {
	cases := []struct {
		correct      bool
		elapsed, exp time.Duration
		first        bool
		want         Rating
	}{
		{true, 2 * time.Second, 6 * time.Second, true, Easy},
		{true, 6 * time.Second, 6 * time.Second, true, Good},
		{true, 30 * time.Second, 6 * time.Second, true, Hard},
		{true, 2 * time.Second, 6 * time.Second, false, Hard},
		{false, 2 * time.Second, 6 * time.Second, true, Again},
	}
	for _, c := range cases {
		if got := GradeFor(c.correct, c.elapsed, c.exp, c.first); got != c.want {
			t.Errorf("GradeFor(%v, %v, %v, %v) = %v, want %v",
				c.correct, c.elapsed, c.exp, c.first, got, c.want)
		}
	}
}

// TestLessonPlanIsUsable checks the generator produces a runnable lesson for
// every lesson in the course: nothing empty, no word twice in a row, and
// every exercise answerable.
func TestLessonPlanIsUsable(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	for _, l := range AllLessons() {
		s := NewLessonSession(l, prog, now, 7)
		if len(s.Queue) < 6 {
			t.Fatalf("%s: only %d exercises", l.ID, len(s.Queue))
		}
		for i, ex := range s.Queue {
			if ex.Kind == KindIntro {
				continue
			}
			switch ex.Kind {
			case KindBuild:
				if len(ex.Tokens) == 0 || len(ex.Solution) == 0 {
					t.Errorf("%s ex %d: empty build", l.ID, i)
				}
			case KindTypeEN:
				if ex.AnswerText == "" {
					t.Errorf("%s ex %d: empty answer", l.ID, i)
				}
			case KindMatch:
				if len(ex.Pairs) != 4 {
					t.Errorf("%s ex %d: %d pairs", l.ID, i, len(ex.Pairs))
				}
			default:
				if len(ex.Options) < 3 {
					t.Errorf("%s ex %d: %d options", l.ID, i, len(ex.Options))
				}
				if ex.Answer < 0 || ex.Answer >= len(ex.Options) {
					t.Errorf("%s ex %d: answer %d out of range", l.ID, i, ex.Answer)
				}
				// The right option must be the one the exercise claims.
				if got := ex.Options[ex.Answer].WordID; got != ex.WordID && ex.WordID != "" {
					t.Errorf("%s ex %d: answer points at %q, want %q", l.ID, i, got, ex.WordID)
				}
			}
		}
		for i := 1; i < len(s.Queue); i++ {
			a, b := s.Queue[i-1], s.Queue[i]
			if a.WordID != "" && a.WordID == b.WordID {
				t.Errorf("%s: %q twice in a row at %d", l.ID, a.WordID, i)
			}
		}
	}
}

// TestPerfectRunFinishes plays a lesson through with right answers only and
// checks the session ends where it said it would.
func TestPerfectRunFinishes(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l, _ := LessonByID("u1l1")
	s := NewLessonSession(l, prog, now, 3)

	for guard := 0; s.Phase != PhaseDone && guard < 200; guard++ {
		ex, ok := s.Current()
		if !ok {
			t.Fatalf("no exercise at %d of %d", s.At, len(s.Queue))
		}
		switch ex.Kind {
		case KindIntro:
		case KindTypeEN:
			s.Typed = ex.AnswerText
		case KindBuild:
			s.Built = nil
			for i, want := range ex.Solution {
				for j, tok := range ex.Tokens {
					if tok == want && !s.Appended(j) {
						s.Built = append(s.Built, j)
						_ = i
						break
					}
				}
			}
		case KindMatch:
			s.SolveMatch()
		default:
			s.Pick(ex.Answer)
		}
		if !s.CanSubmit() {
			t.Fatalf("%v at %d: answer not ready", ex.Kind, s.At)
		}
		a, ok := s.Submit(now)
		if !ok {
			t.Fatalf("%v at %d: not counted as correct", ex.Kind, s.At)
		}
		prog.RecordAnswer(a, now)
		s.Advance(now)
	}
	if s.Phase != PhaseDone {
		t.Fatalf("session did not finish: at %d of %d", s.At, len(s.Queue))
	}
	if s.Accuracy() != 1 {
		t.Errorf("accuracy %v on a perfect run", s.Accuracy())
	}
	if prog.KnownCount() == 0 {
		t.Error("no cards recorded")
	}
}

// TestMissRequeues checks that a wrong answer lengthens the lesson instead
// of being forgotten, which is the core promise of a lesson in this shape.
func TestMissRequeues(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l, _ := LessonByID("u1l1")
	s := NewLessonSession(l, prog, now, 3)
	before := s.Total

	// Skip the introduction card: it has no options to get wrong.
	for {
		ex, ok := s.Current()
		if !ok {
			t.Fatal("no question in the lesson")
		}
		if ex.Kind != KindIntro {
			s.Pick((ex.Answer + 1) % len(ex.Options))
			break
		}
		s.Submit(now)
		s.Advance(now)
	}
	ex, _ := s.Current()
	a, ok := s.Submit(now)
	if ok {
		t.Fatal("a wrong answer counted as correct")
	}
	if a.Rating != Again {
		t.Errorf("rating %v, want Again", a.Rating)
	}
	if s.Total != before+1 {
		t.Errorf("total %d after a miss, want %d", s.Total, before+1)
	}
	found := false
	for _, q := range s.Queue {
		if q.Retry && q.WordID == ex.WordID {
			found = true
		}
	}
	if !found {
		t.Error("the missed item was not queued again")
	}
}

// TestDueFollowsTheClock checks an item leaves the due list once it has
// been answered and comes back when its interval runs out.
func TestDueFollowsTheClock(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	a := Answer{WordID: "water", Rating: Good, Correct: true, FirstTry: true, At: now}
	prog.RecordAnswer(a, now)
	if n := prog.DueCount(now); n != 0 {
		t.Errorf("%d due right after the answer, want 0", n)
	}
	if n := prog.DueCount(now.Add(48 * time.Hour)); n != 1 {
		t.Errorf("%d due two days later, want 1", n)
	}
}

// TestStreakCountsDaysInARow checks the streak survives a day boundary and
// resets after a gap.
func TestStreakCountsDaysInARow(t *testing.T) {
	day := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local)
	prog := NewProgress(day)
	a := Answer{WordID: "water", Rating: Good, Correct: true, FirstTry: true}

	for i := 0; i < 3; i++ {
		a.At = day
		prog.RecordAnswer(a, day)
		day = day.AddDate(0, 0, 1)
	}
	if prog.Streak != 3 {
		t.Errorf("streak %d after three days, want 3", prog.Streak)
	}
	a.At = day.AddDate(0, 0, 3)
	prog.RecordAnswer(a, a.At)
	if prog.Streak != 1 {
		t.Errorf("streak %d after a gap, want 1", prog.Streak)
	}
}

// board builds the matching exercise of a lesson, at the point the queue
// holds it, so a test can play it directly.
func board(t *testing.T, s *Session) Exercise {
	t.Helper()
	for {
		ex, ok := s.Current()
		if !ok {
			t.Fatal("the lesson never reached a matching board")
		}
		if ex.Kind == KindMatch {
			return ex
		}
		if ex.Kind == KindIntro {
			s.Skip(time.Now())
			continue
		}
		if len(ex.Options) > 0 {
			s.Pick(ex.Answer)
		} else if ex.Kind == KindTypeEN {
			s.Typed = ex.AnswerText
		}
		s.Submit(time.Now())
		s.Advance(time.Now())
	}
}

// TestMatchIsSolvableRowByRow checks a board can be cleared by pairing each
// word with the meaning that belongs to it, wherever that meaning sits. The
// meanings are dealt in a different order on purpose, so a board that paired
// by row would be unsolvable — which is exactly the bug this covers.
func TestMatchIsSolvableRowByRow(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l, _ := LessonByID("u1l1")
	s := NewLessonSession(l, prog, now, 3)
	ex := board(t, s)

	shuffled := false
	for i := range ex.Pairs {
		if ex.Shuffle[i] != i {
			shuffled = true
		}
	}
	if !shuffled {
		t.Fatal("the board was dealt in order, so this test proves nothing")
	}

	for i := range ex.Pairs {
		// Find the row the partner meaning was dealt to.
		cell := -1
		for k := range ex.Shuffle {
			if PairAt(ex, 1, k) == i {
				cell = k
			}
		}
		if cell < 0 {
			t.Fatalf("pair %d has no meaning on the board", i)
		}
		s.MatchPick(0, i)
		s.MatchPick(1, cell)
		if !s.Matched[i] {
			t.Fatalf("pair %d did not take: %q with %q", i, ex.Pairs[i].Left, ex.Pairs[i].Right)
		}
	}
	if !s.MatchComplete() {
		t.Fatalf("%d of %d pairs found", s.MatchFound, len(ex.Pairs))
	}
	if s.MatchMiss != 0 {
		t.Errorf("%d misses on a correct board", s.MatchMiss)
	}
}

// TestMatchAcceptsEitherOrder lets the meaning be clicked first, which is
// what a learner does half the time.
func TestMatchAcceptsEitherOrder(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l, _ := LessonByID("u1l1")
	s := NewLessonSession(l, prog, now, 3)
	ex := board(t, s)

	// Meaning first, then the word.
	cell := -1
	for k := range ex.Shuffle {
		if PairAt(ex, 1, k) == 0 {
			cell = k
		}
	}
	s.MatchPick(1, cell)
	if s.MatchOther != 0 {
		t.Fatalf("the meaning picked up pair %d", s.MatchOther)
	}
	s.MatchPick(0, 0)
	if !s.Matched[0] {
		t.Error("clicking the meaning first did not pair")
	}

	// A wrong pair keeps the first cell and flashes the second. The row
	// has to hold a pair that is neither the word picked nor already made.
	other := -1
	for k := range ex.Shuffle {
		if pair := PairAt(ex, 1, k); pair != 1 && !s.Matched[pair] {
			other = k
			break
		}
	}
	if other < 0 {
		t.Fatal("no spare meaning on the board")
	}
	s.MatchPick(0, 1)
	before := s.MatchMiss
	s.MatchPick(1, other)
	if s.MatchMiss != before+1 {
		t.Errorf("misses %d after a wrong pair, want %d", s.MatchMiss, before+1)
	}
	if s.MatchOpen != 1 {
		t.Errorf("the first pick was dropped: left is %d", s.MatchOpen)
	}
	if s.MatchBadSide != 1 || s.MatchBad != other {
		t.Errorf("the miss was recorded on side %d cell %d", s.MatchBadSide, s.MatchBad)
	}

	// Tapping the same cell again takes the pick back.
	s.MatchPick(0, 1)
	if s.MatchOpen != -1 {
		t.Errorf("a second tap did not release the pick: %d", s.MatchOpen)
	}
}
