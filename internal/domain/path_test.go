package domain

import (
	"testing"
	"time"
)

// TestStudyOrderKeepsEveryWord is the path's promise to a book: it changes the
// order and nothing else. A word lost here would be a word no sitting ever
// teaches.
func TestStudyOrderKeepsEveryWord(t *testing.T) {
	ids := BookWordIDs("gaokao3500")
	if len(ids) < 40 {
		t.Fatalf("gaokao3500 has %d words, wanted a full book", len(ids))
	}
	got := StudyOrder(ids, "gaokao3500")
	if len(got) != len(ids) {
		t.Fatalf("order holds %d words, wanted %d", len(got), len(ids))
	}
	want := map[string]int{}
	for _, id := range ids {
		want[id]++
	}
	for _, id := range got {
		want[id]--
		if want[id] < 0 {
			t.Fatalf("word %q appears more often than the book holds it", id)
		}
	}
	for id, left := range want {
		if left != 0 {
			t.Fatalf("word %q appears %d fewer times than the book holds it", id, left)
		}
	}
	again := StudyOrder(ids, "gaokao3500")
	for i := range got {
		if got[i] != again[i] {
			t.Fatalf("the path is not stable at %d: %q then %q", i, got[i], again[i])
		}
	}
}

// TestStudyOrderStartsEasy checks the shape of the course: the first lessons
// are made of easier words than the last ones. That is what "from easy to
// hard" has to mean in the record, not just in a comment.
func TestStudyOrderStartsEasy(t *testing.T) {
	lessons := LessonsIn("gaokao3500")
	if len(lessons) < 20 {
		t.Skip("book too short to compare its ends")
	}
	mean := func(ls []Lesson) float64 {
		sum, n := 0.0, 0
		for _, l := range ls {
			for _, id := range l.Words {
				sum += WordDifficulty(MustWord(id))
				n++
			}
		}
		return sum / float64(max(1, n))
	}
	first := mean(lessons[:10])
	last := mean(lessons[len(lessons)-10:])
	if first >= last {
		t.Fatalf("first ten lessons average %.3f, last ten %.3f: the path does not climb", first, last)
	}
}

// TestSentencesClimb checks the sentence ladder on a known set: the shortest
// sentence is placed in the earliest sentence slot, the longest in the last.
func TestSentencesClimb(t *testing.T) {
	q := []Exercise{
		{Kind: KindSentenceZH, WordID: "a", Head: "one two"},
		{Kind: KindBuild, WordID: "b", Solution: []string{"a", "b", "c", "d"}},
		{Kind: KindFill, WordID: "c", Head: "one two three"},
	}
	ladderSentences(q)
	last := 0
	count := 0
	for _, ex := range q {
		w := sentenceWeight(ex)
		if w == 0 {
			continue
		}
		count++
		if w < last {
			t.Fatalf("sentence weight fell from %d to %d", last, w)
		}
		last = w
	}
	if count != 3 {
		t.Fatalf("saw %d sentence exercises, wanted 3", count)
	}
}

// TestReviewPlanCountsTheSitting checks the plan is the batch's size, due
// words first, and is stable enough for a page to draw it every frame.
func TestReviewPlanCountsTheSitting(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	for _, id := range []string{"water", "book", "time", "house"} {
		p.RecordAnswer(Answer{WordID: id, Rating: Good, Correct: true, FirstTry: true, At: now}, now)
	}
	p.Settings.ReviewBatch = 2
	later := now.Add(48 * time.Hour)
	plan := p.PlanReview(later)
	if plan.Due != 4 {
		t.Fatalf("due = %d, wanted 4", plan.Due)
	}
	if plan.Total != 2 {
		t.Fatalf("total = %d, wanted the batch of 2", plan.Total)
	}
	if plan.Weak != 0 {
		t.Fatalf("weak = %d, wanted none while due words fill the batch", plan.Weak)
	}
	if plan.Rounds != 1 || plan.Minutes < 1 {
		t.Fatalf("rounds = %d, minutes = %d", plan.Rounds, plan.Minutes)
	}
	// The queue the button starts must be the sitting the page promised.
	if got := len(p.SmartReviewIDs(later, 2)); got != plan.Total {
		t.Fatalf("started %d words, plan promised %d", got, plan.Total)
	}
}

// TestStudyMinutesKeepTheirSources checks the two clocks add into one total
// while staying distinguishable in the record.
func TestStudyMinutesKeepTheirSources(t *testing.T) {
	p := NewProgress(time.Now())
	p.AddStudy(90 * time.Second)
	p.AddListenStudy(90 * time.Second)
	if got := p.StudyMinutes(); got != 3 {
		t.Fatalf("total study = %d minutes, wanted 3", got)
	}
	if got := p.LearnMinutes(); got != 1 {
		t.Fatalf("learning = %d minutes, wanted 1", got)
	}
	if got := p.ListenMinutes(); got != 1 {
		t.Fatalf("listening = %d minutes, wanted 1", got)
	}
}
