package domain

import (
	"math"
	"path/filepath"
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

// TestAccentAndReviewBatchPersist checks the two new settings survive a
// round trip, which is what makes a chosen accent a choice and not a mood.
func TestAccentAndReviewBatchPersist(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.json")
	p := NewProgress(now)
	p.Settings.Accent = "#123456"
	p.Settings.ReviewBatch = 30
	if err := p.Save(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := Load(path, now)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Settings.Accent != "#123456" {
		t.Errorf("accent = %q", got.Settings.Accent)
	}
	if got.Settings.ReviewBatch != 30 {
		t.Errorf("review batch = %d", got.Settings.ReviewBatch)
	}
}

// TestSkipToMarksEarlierUnits is the placement promise: passing the test for
// a later unit marks everything before it as learned and leaves the first
// lesson of that unit as the next one.
func TestSkipToMarksEarlierUnits(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	book := BookIntro
	units := []Unit{}
	for _, u := range Units {
		if u.Book == book {
			units = append(units, u)
		}
	}
	if len(units) < 2 {
		t.Skip("book has only one unit")
	}
	target := units[1]
	n := p.SkipTo(book, target.Index, 0.9, now)
	if n == 0 {
		t.Fatal("skip marked no lessons")
	}
	for _, l := range LessonsIn(book) {
		if l.Unit >= target.Index {
			break
		}
		if !p.LessonDone(l.ID) {
			t.Errorf("lesson %s before the unit is not done", l.ID)
		}
	}
	nextID := p.NextLessonIn(book)
	next, ok := LessonByID(nextID)
	if !ok || next.Unit != target.Index {
		t.Errorf("next lesson %q is in unit %d, want %d", nextID, next.Unit, target.Index)
	}
}

// TestTestSessionCoversEveryKind asks the bench for all kinds and checks the
// two newest shapes are really in the queue.
func TestTestSessionCoversEveryKind(t *testing.T) {
	now := time.Now()
	l := LessonsIn(BookIntro)[0]
	s := NewTestSession(nil, l.Words, now, 3)
	if !s.Test {
		t.Fatal("a bench run is not marked as a test")
	}
	seen := map[Kind]bool{}
	for _, ex := range s.Queue {
		seen[ex.Kind] = true
	}
	for _, k := range []Kind{KindTypeEN, KindMatch, KindBuild, KindSentenceZH} {
		if !seen[k] {
			t.Errorf("the bench does not generate kind %v", k)
		}
	}
	if len(s.Queue) < 8 {
		t.Errorf("the bench generated %d questions, too few for every kind", len(s.Queue))
	}
}

// TestJumpSessionIsMarked checks a placement run is built and labelled as
// one, so finishing it is a skip rather than a lesson.
func TestJumpSessionIsMarked(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	words := p.PriorWords(BookIntro, Units[1].Index)
	if len(words) == 0 {
		t.Skip("no words before the second unit")
	}
	s := NewJumpSession(words, p, now, 5)
	if !s.Jump || s.LessonID != "jump" {
		t.Fatalf("jump session = %+v", s)
	}
	if len(s.Queue) == 0 {
		t.Fatal("the placement test has no questions")
	}
}

// TestPerfectRunFinishes plays a lesson through with right answers only and
// checks the session ends where it said it would.
func TestPerfectRunFinishes(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l := firstLesson()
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
	l := firstLesson()
	s := NewLessonSession(l, prog, now, 3)
	// Skip the introduction card: it has no options to get wrong.
	for {
		ex, ok := s.Current()
		if !ok {
			t.Fatal("no question in the lesson")
		}
		if ex.Kind != KindIntro {
			if len(ex.Options) == 0 {
				s.Skip(now)
				continue
			}
			s.Pick((ex.Answer + 1) % len(ex.Options))
			break
		}
		s.Submit(now)
		s.Advance(now)
	}
	ex, _ := s.Current()
	before := s.Total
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

// TestDroppingAKnownWordClearsTheRest checks the other way out of a new
// word: the intro is left behind, and the questions still queued about it
// are removed rather than asked anyway.
func TestDroppingAKnownWordClearsTheRest(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l := AllLessons()[0]
	s := NewLessonSession(l, prog, now, 3)
	ex, ok := s.Current()
	if !ok || ex.WordID == "" {
		t.Fatal("the first lesson did not start with a word")
	}
	id := ex.WordID
	s.Skip(now)
	removed := 0
	for i := s.At; i < len(s.Queue); i++ {
		if s.Queue[i].WordID == id {
			removed++
		}
	}
	if removed == 0 {
		t.Skip("the first word has no follow-up questions")
	}
	before := s.Total
	s.DropWord(id)
	if s.Total != before-removed {
		t.Errorf("total %d after dropping, want %d", s.Total, before-removed)
	}
	for i := s.At; i < len(s.Queue); i++ {
		if s.Queue[i].WordID == id {
			t.Fatalf("%s is still queued after the drop", id)
		}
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

// TestKnowWordSettlesWithoutAnAnswer pins the learner's own call. A word
// marked known gains the state a well-reviewed word would have earned, but
// nothing about the day changes: it is a decision, not an answer.
func TestKnowWordSettlesWithoutAnAnswer(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	prog.KnowWord("water", now)
	if n := prog.DueCount(now); n != 0 {
		t.Errorf("%d due after marking known, want 0", n)
	}
	if n := prog.DueCount(now.AddDate(0, 0, KnownDays-1)); n != 0 {
		t.Errorf("%d due before the far date, want 0", n)
	}
	if n := prog.DueCount(now.AddDate(0, 0, KnownDays+1)); n != 1 {
		t.Errorf("%d due after the far date, want 1", n)
	}
	if tier := prog.Tier("water", now); tier != 3 {
		t.Errorf("tier %d after marking known, want 3", tier)
	}
	if d := prog.Days[DayKey(now)]; d.Reviews != 0 || d.New != 0 || d.XP != 0 {
		t.Errorf("marking known counted as study: %+v", d)
	}
}

// TestDueOrderIsStable pins the order of words that come due together.
// They arrive in one sitting and share an overdue time; without a second
// key the order followed the map and changed on every redraw, which made a
// list of due words visibly jump while it was being read.
func TestDueOrderIsStable(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	for _, id := range []string{"water", "book", "time", "house", "day", "word"} {
		prog.RecordAnswer(Answer{WordID: id, Rating: Good, Correct: true, FirstTry: true, At: now}, now)
	}
	later := now.Add(48 * time.Hour)
	want := prog.DueIDs(later, 50)
	if len(want) < 3 {
		t.Fatalf("only %d due words, wanted several", len(want))
	}
	for i := 0; i < 30; i++ {
		got := prog.DueIDs(later, 50)
		if len(got) != len(want) {
			t.Fatalf("order length changed: %v then %v", want, got)
		}
		for j := range got {
			if got[j] != want[j] {
				t.Fatalf("due order changed at %d: %v then %v", j, want, got)
			}
		}
	}
}

// TestStreakCountsDaysInARow checks the streak survives a day boundary and
// resets after a gap. Only a full sitting counts, so the test completes a day
// rather than answering one question.
func TestStreakCountsDaysInARow(t *testing.T) {
	day := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local)
	prog := NewProgress(day)

	for i := 0; i < 3; i++ {
		prog.CompleteDay(day)
		day = day.AddDate(0, 0, 1)
	}
	if prog.Streak != 3 {
		t.Errorf("streak %d after three days, want 3", prog.Streak)
	}
	prog.CompleteDay(day.AddDate(0, 0, 3))
	if prog.Streak != 1 {
		t.Errorf("streak %d after a gap, want 1", prog.Streak)
	}
}

// TestBrokenStreakCanBeRestored checks the way back: a missed day puts the
// flame out, and three full sittings put it back.
func TestBrokenStreakCanBeRestored(t *testing.T) {
	day := time.Date(2026, 12, 6, 9, 0, 0, 0, time.Local)
	prog := NewProgress(day)
	prog.CompleteDay(day)
	prog.CompleteDay(day.AddDate(0, 0, 1))
	if prog.Streak != 2 {
		t.Fatalf("streak %d before the miss, want 2", prog.Streak)
	}
	if lost := prog.CheckStreak(day.AddDate(0, 0, 4)); lost != 2 {
		t.Fatalf("lost %d, want 2", lost)
	}
	if prog.Streak != 0 || prog.LostStreak != 2 {
		t.Fatalf("after the miss streak=%d lost=%d, want 0 and 2", prog.Streak, prog.LostStreak)
	}
	back := day.AddDate(0, 0, 4)
	for i := 0; i < RestoreSessions; i++ {
		prog.CompleteDay(back)
	}
	if prog.Streak != 2 || prog.LostStreak != 0 || prog.RestoreCount != 0 {
		t.Errorf("after restoring streak=%d lost=%d count=%d, want 2, 0, 0",
			prog.Streak, prog.LostStreak, prog.RestoreCount)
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
	l := firstLesson()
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
	l := firstLesson()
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

// TestAMissedPairStillPassesTheBoard pins the reported bug: a learner who
// mis-paired once and then cleared the board saw "再试一次". Pairing has one
// solution and they found it; a stumble on the way is not a wrong answer.
func TestAMissedPairStillPassesTheBoard(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l := firstLesson()
	s := NewLessonSession(l, prog, now, 3)
	ex := board(t, s)

	// Pair the first word with a meaning that belongs to another word.
	bad := -1
	for k := range ex.Shuffle {
		if PairAt(ex, 1, k) != 0 {
			bad = k
			break
		}
	}
	if bad < 0 {
		t.Fatal("the board has nowhere to put a wrong pairing")
	}
	s.MatchPick(0, 0)
	s.MatchPick(1, bad)
	if s.MatchMiss == 0 {
		t.Fatal("a wrong pairing was not recorded as a miss")
	}

	s.SolveMatch()
	if !s.MatchComplete() {
		t.Fatalf("%d of %d pairs found after solving", s.MatchFound, len(ex.Pairs))
	}
	if !s.CorrectNow() {
		t.Error("a finished board is still judged wrong")
	}

	s.Submit(now)
	a := s.Answers[len(s.Answers)-1]
	if !a.Correct {
		t.Error("the finished board was recorded as a wrong answer")
	}
	// The stumble is not free: the words come back sooner than they would
	// have after a clean board.
	if a.Rating > Hard {
		t.Errorf("a board cleared after a miss graded %v, want Hard or worse", a.Rating)
	}
}

// TestACleanBoardStillEarnsAGoodGrade keeps the downgrade above from being
// applied to everybody: a board cleared without a stumble is recalled work.
func TestACleanBoardStillEarnsAGoodGrade(t *testing.T) {
	now := time.Now()
	prog := NewProgress(now)
	l := firstLesson()
	s := NewLessonSession(l, prog, now, 3)
	board(t, s)
	s.SolveMatch()
	if !s.CorrectNow() {
		t.Fatal("a solved board is not judged right")
	}
	s.Submit(now)
	if a := s.Answers[len(s.Answers)-1]; a.Rating < Good {
		t.Errorf("a clean board graded %v, want Good or better", a.Rating)
	}
}

// TestEveryBookHasItsOwnLessons checks the shelf is real: thirteen books, each
// with lessons of its own, and no book sharing a lesson id with another.
func TestEveryBookHasItsOwnLessons(t *testing.T) {
	seen := map[string]string{}
	for _, d := range Dicts() {
		lessons := LessonsIn(d.ID)
		if len(lessons) == 0 {
			t.Errorf("%s has no lessons", d.ID)
		}
		if len(lessons) != d.Lessons {
			t.Errorf("%s counts %d lessons but lists %d", d.ID, d.Lessons, len(lessons))
		}
		for _, l := range lessons {
			if other, ok := seen[l.ID]; ok {
				t.Fatalf("lesson %q appears in both %s and %s", l.ID, other, d.ID)
			}
			seen[l.ID] = d.ID
			// A lesson is a handful of words: the sizes vary a little
			// and a short tail is folded into the lesson before it, so
			// ten is the ceiling rather than the rule.
			if len(l.Words) == 0 || len(l.Words) > 10 {
				t.Fatalf("%s lesson %q holds %d words", d.ID, l.ID, len(l.Words))
			}
		}
	}
	if len(Dicts()) < 13 {
		t.Errorf("the shelf holds %d books", len(Dicts()))
	}
}

// TestSwitchingBooksKeepsItsPlace checks the memory a book is supposed to
// have: learn one lesson of a book, switch away, switch back, and the next
// lesson is still the one after it.
func TestSwitchingBooksKeepsItsPlace(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	first := LessonsIn("zhongkaohexin")[0]
	if p.NextLessonIn("zhongkaohexin") != first.ID {
		t.Fatalf("a fresh book starts at %q", p.NextLessonIn("zhongkaohexin"))
	}
	p.FinishLesson(first.ID, 1, true, now)

	// Away to another book, which starts from its own first lesson.
	p.Settings.Book = "cet4"
	if got, want := p.NextLessonID(), LessonsIn("cet4")[0].ID; got != want {
		t.Errorf("after switching, the path offers %q, want %q", got, want)
	}
	if p.NextLessonIn("zhongkaohexin") == first.ID {
		t.Error("the finished lesson is offered again")
	}

	// And back, where the bookmark still is.
	p.Settings.Book = "zhongkaohexin"
	if got, want := p.NextLessonID(), LessonsIn("zhongkaohexin")[1].ID; got != want {
		t.Errorf("the book resumes at %q, want the lesson after the one finished", got)
	}
	if got, want := p.NextLessonIn("cet4"), LessonsIn("cet4")[0].ID; got != want {
		t.Errorf("the other book lost its place: %q, want %q", got, want)
	}
}

// firstLesson is the lesson a fresh learner would open: the first of the
// opening book. It is looked up rather than written down so a change to the
// shelf's order or naming cannot silently point these tests at nothing.
func firstLesson() Lesson {
	ls := LessonsIn(BookIntro)
	if len(ls) == 0 {
		panic("the opening book has no lessons")
	}
	return ls[0]
}

// TestSkippingKnownLessons checks the switch in settings is a real rule: a
// lesson made entirely of words the learner already holds is stepped over,
// and every other lesson is still offered in order.
func TestSkippingKnownLessons(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	const book = "cet4"
	lessons := LessonsIn(book)
	if len(lessons) < 3 {
		t.Fatalf("the book has %d lessons", len(lessons))
	}
	p.Settings.Book = book

	// The first lesson is known: every word reviewed well past the point
	// where it counts as held.
	for _, id := range lessons[0].Words {
		c := NewCard()
		for i := 0; i < 5; i++ {
			c, _ = c.Review(Good, now.Add(time.Duration(i)*24*time.Hour))
		}
		p.Cards[id] = c
	}
	if !p.LessonKnown(lessons[0], now) {
		t.Fatal("a lesson of held words does not count as known")
	}

	// By default the path still offers it: a lesson can be worth walking
	// even when its words are known, and skipping is opt-in.
	if got := p.NextLessonID(); got != lessons[0].ID {
		t.Errorf("with skipping off the path offers %q, want %q", got, lessons[0].ID)
	}

	p.Settings.SkipKnown = true
	if got, want := p.NextLessonID(), lessons[1].ID; got != want {
		t.Errorf("with skipping on the path offers %q, want %q", got, want)
	}
	// The book's own bookmark still points at the same lesson: skipping is
	// about what to offer, not about having finished anything.
	if got := p.NextLessonIn(book); got != lessons[1].ID {
		t.Errorf("NextLessonIn offers %q", got)
	}
}

// TestGlossKeepsTheFirstSense pins the meaning a verdict shows: the first
// sense of the entry, without the parenthetical field notes and without the
// senses after it. A verdict needs the one meaning a learner should have had
// in mind, not a dictionary.
func TestInflectedFormsFindTheirWord(t *testing.T) {
	cases := map[string]string{
		"going":   "go",
		"went":    "go",
		"studies": "study",
		"stopped": "stop",
		"happier": "happy",
		"was":     "be",
		"looked":  "look",
	}
	for form, base := range cases {
		hit, ok := Resolve(form)
		if !ok {
			t.Errorf("%s was not found at all", form)
			continue
		}
		if hit.Base != base {
			t.Errorf("%s resolved to base %q, want %q", form, hit.Base, base)
		}
		if hit.Display != form {
			t.Errorf("%s displayed as %q, want the form in the sentence", form, hit.Display)
		}
	}
}

func TestPhraseIsOneLookup(t *testing.T) {
	n, hit, ok := ResolvePhrase([]string{"look", "after", "the", "boy"})
	if !ok || n != 2 {
		t.Fatalf("look after: n=%d ok=%v", n, ok)
	}
	if hit.Word.EN != "look after" || !hit.Phrase {
		t.Fatalf("look after resolved to %q (phrase=%v)", hit.Word.EN, hit.Phrase)
	}
	// An inflected first word still names the phrase.
	n, hit, ok = ResolvePhrase([]string{"looked", "after", "him"})
	if !ok || n != 2 || hit.Word.EN != "look after" {
		t.Fatalf("looked after: n=%d ok=%v entry=%q", n, ok, hit.Word.EN)
	}
}

func TestGlossKeepsTheFirstSense(t *testing.T) {
	cases := map[string]string{
		"cancel":    "取消",
		"explosive": "易爆的",
		"govern":    "统治",
	}
	for term, want := range cases {
		w, ok := Lookup(term)
		if !ok {
			t.Fatalf("%s is not in the shelf", term)
		}
		if got := w.Gloss(); got != want {
			t.Errorf("%s: Gloss() = %q, want %q", term, got, want)
		}
	}
}

// TestHoverSpeakDefaultsOn pins the switch's default: a record written before
// the switch existed reads as on, because a missing field must not turn a
// feature off without anyone choosing it.
func TestHoverSpeakDefaultsOn(t *testing.T) {
	s := DefaultSettings()
	if !s.SpeakOnHover() {
		t.Error("hover reading is off by default")
	}
	s.HoverSpeak = nil
	if !s.SpeakOnHover() {
		t.Error("a record without the field reads as off")
	}
	off := false
	s.HoverSpeak = &off
	if s.SpeakOnHover() {
		t.Error("the switch cannot turn hover reading off")
	}
}

// TestForecastStartsToday pins the shape of the memory-curve forecast: an
// overdue word is due today, not in the past, and every learned card lands in
// exactly one bucket of the forecast.
func TestForecastStartsToday(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	p := NewProgress(now)
	p.Cards["hello"] = Card{State: StateReview, Due: now.Add(-48 * time.Hour).Unix(), Stability: 1}
	p.Cards["bye"] = Card{State: StateReview, Due: now.Add(24 * time.Hour).Unix(), Stability: 1}
	p.Cards["hi"] = Card{State: StateReview, Due: now.Add(72 * time.Hour).Unix(), Stability: 1}
	f := p.Forecast(now, 7)
	if f[0] != 1 || f[1] != 1 || f[3] != 1 {
		t.Errorf("forecast = %v, want one each on days 0, 1 and 3", f)
	}
	total := 0
	for _, n := range f {
		total += n
	}
	if total != 3 {
		t.Errorf("forecast counts %d cards, want 3", total)
	}
}

// TestPinsAndTheDailyPlan checks the two small preferences the shelf leans
// on: a pin is a toggle that leads the list, and a record written before
// the daily plan existed still reads as twenty words.
func TestPinsAndTheDailyPlan(t *testing.T) {
	p := NewProgress(time.Now())
	if got := p.Settings.DailyWordCount(); got != 20 {
		t.Errorf("a new record plans %d words a day, want 20", got)
	}
	if !p.TogglePin("a") || !p.Settings.BookPinned("a") {
		t.Fatal("pinning a book did not take")
	}
	p.TogglePin("b")
	if got := p.Settings.Pinned; len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("pins are %v, want the newest first", got)
	}
	if p.TogglePin("a") {
		t.Error("toggling off reported a pin")
	}
	if p.Settings.BookPinned("a") {
		t.Error("a book stayed pinned after being toggled off")
	}
}

// TestBooksRememberWhereTheyCameFrom checks the shelf can tell the books
// that shipped with the app from the ones fetched online.
func TestBooksRememberWhereTheyCameFrom(t *testing.T) {
	if got := BookOrigin(BookIntro); got != OriginBuiltin {
		t.Errorf("the opening book's origin is %q, want %q", got, OriginBuiltin)
	}
	if got := BookOrigin("no-such-book"); got != "" {
		t.Errorf("an unknown book has origin %q, want empty", got)
	}
}

// TestExampleFitsRejectsAnIdiom pins the sentence gate. "That's cheating in my
// book." is a real English sentence, but its Chinese says nothing about 书, so
// asking a learner to translate it as an example of "book" teaches the wrong
// thing. An example has to contain the word and its translation has to mention
// one of that word's own senses.
func TestExampleFitsRejectsAnIdiom(t *testing.T) {
	idiom := Word{EN: "book", POS: "n.", ZH: "书，书籍；vt. 预订",
		Example: "That's cheating in my book.", ExampleZH: "依我看那是欺骗。"}
	if ExampleFits(idiom) {
		t.Error("an idiom whose translation never says 书 was accepted")
	}
	plain := Word{EN: "book", POS: "n.", ZH: "书，书籍；vt. 预订",
		Example: "This book is on the desk.", ExampleZH: "这本书在书桌上。"}
	if !ExampleFits(plain) {
		t.Error("a plain sentence about a book was rejected")
	}
	// A function word has no sense to find in the translation; it is judged
	// by containing the word alone.
	of := Word{EN: "of", POS: "prep.", ZH: "……的",
		Example: "A cup of tea, please.", ExampleZH: "请来一杯茶。"}
	if !ExampleFits(of) {
		t.Error("a preposition's example was rejected for lacking its sense")
	}
	// Letters inside a longer word must not count as the headword.
	mis := Word{EN: "book", POS: "n.", ZH: "书",
		Example: "He booked a table.", ExampleZH: "他订了一张桌子。"}
	if ExampleFits(mis) {
		t.Error("a sentence that only contains 'book' inside 'booked' was accepted")
	}
}

// TestLookupFoldsPossessivesAndCurlyApostrophes pins the two forms a book's
// sentence is full of but a lookup used to miss.
func TestLookupFoldsPossessivesAndCurlyApostrophes(t *testing.T) {
	for _, tok := range []string{"women’s", "women's"} {
		hit, ok := Resolve(tok)
		if !ok || hit.Word.EN != "woman" {
			t.Errorf("%q resolved to %q, want woman", tok, hit.Word.EN)
		}
	}
	if hit, ok := Resolve("don’t"); !ok || hit.Base != "do" {
		t.Errorf("don’t resolved to %q, want do", hit.Base)
	}
	if hit, ok := Resolve("torn"); !ok || hit.Word.EN != "tear" {
		t.Errorf("torn resolved to %q, want tear", hit.Word.EN)
	}
}

// TestTokensDropSentencePunctuation pins the piece rule: a piece of a
// sentence is a word, and a full stop on one piece gives the ending away.
func TestTokensDropSentencePunctuation(t *testing.T) {
	got := Tokens("It's similar to a tomato.")
	want := []string{"It's", "similar", "to", "a", "tomato"}
	if len(got) != len(want) {
		t.Fatalf("tokens %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tokens %v, want %v", got, want)
		}
	}
}

// TestFindSearchesBothSides checks the lookup window's two directions: a
// spelling finds its entry, and a Chinese meaning finds the words carrying
// it.
func TestFindSearchesBothSides(t *testing.T) {
	if hits := Find("fragile", 5); len(hits) == 0 || hits[0].EN != "fragile" {
		t.Fatalf("English search did not put fragile first: %v", hits)
	}
	found := false
	for _, w := range Find("易碎", 12) {
		if w.EN == "fragile" {
			found = true
		}
	}
	if !found {
		t.Error("Chinese search did not find fragile")
	}
}

// TestAnAnswerDoesNotLightTheFlame pins the rule: one answer is not a day,
// and only a finished sitting moves the streak.
func TestAnAnswerDoesNotLightTheFlame(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)
	p := NewProgress(now)
	p.RecordAnswer(Answer{WordID: "water", Rating: Good, Correct: true, FirstTry: true, At: now}, now)
	if p.Streak != 0 {
		t.Errorf("one answer lit the flame: streak %d, want 0", p.Streak)
	}
	p.CompleteDay(now)
	if p.Streak != 1 {
		t.Errorf("a finished sitting left streak %d, want 1", p.Streak)
	}
}
