package views

import (
	"strings"
	"testing"

	"lilt/internal/domain"
)

// TestTypingLessonRoundFinishesCourse is the learner's rule: only a round
// drawn from 本课 finishes a lesson, so the path (NextLessonIn) advances to
// the next one. The whole-book and retry sources must never do this.
func TestTypingLessonRoundFinishesCourse(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.Prog.Settings.Book
	first := a.Prog.NextLessonIn(book)
	if first == "" {
		t.Fatal("no next lesson to test")
	}
	before := a.Prog.DoneCount()

	// A 本课 round pins the lesson and finishes it on settling.
	a.typingView = 1
	a.typingAttempts = 5
	a.typingCorrect = 5
	a.typingRoundLesson, a.typingRoundGroup = first, -1
	a.typingFinish()
	if !a.Prog.LessonDone(first) {
		t.Fatal("本课 round did not finish the lesson")
	}
	if a.Prog.DoneCount() != before+1 {
		t.Fatal("本课 round did not advance the course")
	}
	if next := a.Prog.NextLessonIn(book); next == first || next == "" {
		t.Fatalf("course did not move past %q (next=%q)", first, next)
	}
}

// TestTypingBookRoundDoesNotTouchCourse checks the second half of the rule:
// whole-book group rounds record groups only, never lessons.
func TestTypingBookRoundDoesNotTouchCourse(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.typingBook()
	first := a.Prog.NextLessonIn(a.Prog.Settings.Book)
	before := a.Prog.DoneCount()

	a.typingView = 1
	a.typingAttempts = 20
	a.typingCorrect = 20
	a.typingRoundLesson, a.typingRoundGroup = "", 0
	a.typingFinish()

	if a.Prog.DoneCount() != before {
		t.Fatal("整本书 round wrote a lesson completion")
	}
	if got := a.Prog.NextLessonIn(a.Prog.Settings.Book); got != first {
		t.Fatal("整本书 round moved the course pointer")
	}
	if !a.Prog.TypingGroupDone(book, 0) {
		t.Fatal("整本书 round did not record its group")
	}
	if a.Prog.TypingNextGroup(book) != 1 {
		t.Fatal("整本书 round did not advance to the next group")
	}
}

// TestTypingRetryFinishesNothing checks a missed-word retry owns no lesson
// and no group, even when the live source still points somewhere else.
func TestTypingRetryFinishesNothing(t *testing.T) {
	a, _ := newTestApp(t)
	a.typingStartWords([]string{"hello"}, 0)
	if a.typingRoundLesson != "" || a.typingRoundGroup != -1 {
		t.Fatalf("retry pinned lesson=%q group=%d", a.typingRoundLesson, a.typingRoundGroup)
	}
}

// TestTypingBookRoundUsesGroupWords checks the whole-book round draws the
// current group's words and no more than one group fits in the queue.
func TestTypingBookRoundUsesGroupWords(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.typingBook()
	group := a.Prog.TypingNextGroup(book)
	want := domain.TypingGroupWords(book, group)
	if len(want) == 0 {
		t.Fatal("first group is empty")
	}
	a.typingSource = 1
	a.typingRoundLesson, a.typingRoundGroup = "", group
	a.typingCount = 10 // smaller than a group on purpose
	a.typingBegin(a.typingItems())
	if len(a.typingQueue) == 0 || len(a.typingQueue) > domain.TypingGroupSize {
		t.Fatalf("group round has %d items, want 1..%d", len(a.typingQueue), domain.TypingGroupSize)
	}
	// Without a sentence mode filter the whole group should be present.
	a.typingMode = 0
	a.typingBegin(a.typingItems())
	if len(a.typingQueue) != len(want) {
		t.Fatalf("group round has %d items, want %d", len(a.typingQueue), len(want))
	}
	seen := map[string]bool{}
	for _, it := range a.typingQueue {
		seen[it.Word] = true
	}
	for _, id := range want {
		if !seen[domain.MustWord(id).EN] {
			t.Fatalf("group word %q missing from round", id)
		}
	}
}

// TestTypingGroupRoundBanksPinnedBook checks that a group is written to the
// book the round actually came from, even if the chosen book changes later.
func TestTypingGroupRoundBanksPinnedBook(t *testing.T) {
	a, _ := newTestApp(t)
	var other string
	for _, d := range domain.Dicts() {
		if d.ID != a.typingBook() && domain.TypingGroupCount(d.ID) > 1 {
			other = d.ID
			break
		}
	}
	if other == "" {
		t.Skip("no second grouped book is loaded")
	}
	before := a.Prog.DoneCount()
	a.typingView = 1
	a.typingAttempts, a.typingCorrect = 20, 20
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook = "", 0, other
	// The shelf has moved on; the round must still belong to its own book.
	a.Prog.Settings.TypingBook = domain.BookIntro
	a.typingFinish()
	if !a.Prog.TypingGroupDone(other, 0) {
		t.Fatal("group not banked against the round's book")
	}
	if a.Prog.TypingGroupDone(domain.BookIntro, 0) {
		t.Fatal("group was banked against the newly chosen book")
	}
	if a.Prog.DoneCount() != before {
		t.Fatal("whole-book round wrote a lesson completion")
	}
}

// TestTypingSheetFollowsChosenGroup checks the sheet reads the group chosen
// inside it, rather than staying locked to the words of the live round.
func TestTypingSheetFollowsChosenGroup(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.typingBook()
	if domain.TypingGroupCount(book) < 2 {
		t.Skip("book has only one group")
	}
	a.typingSource = 1
	a.typingRoundBook, a.typingRoundGroup = book, 0
	a.Prog.SelectTypingGroup(book, 1)
	gotBook, gotGroup := a.typingSheetGroup()
	if gotBook != book || gotGroup != 1 {
		t.Fatalf("sheet group = %q/%d, want %q/1", gotBook, gotGroup, book)
	}
	want := map[string]bool{}
	for _, id := range domain.TypingGroupWords(book, 1) {
		if w := domain.MustWord(id); w.EN != "" {
			want[w.EN] = true
		}
	}
	items := a.typingSheetItems()
	if len(items) != len(want) || len(items) == 0 {
		t.Fatalf("sheet has %d words, want %d", len(items), len(want))
	}
	for _, it := range items {
		if !want[it.Word] {
			t.Fatalf("sheet word %q is not in the chosen group", it.Word)
		}
	}
}

// TestTypingGroupTextIsQuiet checks the two places that must show progress
// without showing the old row of group buttons.
func TestTypingGroupTextIsQuiet(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.typingBook()
	a.typingSource = 1
	a.Prog.SelectTypingGroup(book, 2)
	if got := a.typingGroupProgressLine(); !strings.Contains(got, "第 3 / ") {
		t.Fatalf("shelf progress = %q, want the third group", got)
	}
	d, ok := domain.DictByID(book)
	if !ok {
		t.Fatal("typing book not found")
	}
	if got := a.typingBookMeta(d); !strings.Contains(got, "第 3/") {
		t.Fatalf("book shelf meta = %q, want the third group", got)
	}
}
