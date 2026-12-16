package domain

import (
	"testing"
	"time"
)

// TestTypingGroupsSplitsBook checks a book is divided into fixed 20-word
// groups and the tail group keeps whatever words remain.
func TestTypingGroupsSplitsBook(t *testing.T) {
	book := BookIntro
	ids := BookWordIDs(book)
	if len(ids) == 0 {
		t.Fatalf("book %q has no words", book)
	}
	want := (len(ids) + TypingGroupSize - 1) / TypingGroupSize
	if got := TypingGroupCount(book); got != want {
		t.Fatalf("group count = %d, want %d", got, want)
	}
	seen := map[string]bool{}
	for g := 0; g < want; g++ {
		words := TypingGroupWords(book, g)
		if len(words) == 0 || len(words) > TypingGroupSize {
			t.Fatalf("group %d has %d words", g, len(words))
		}
		for _, id := range words {
			if seen[id] {
				t.Fatalf("word %q appears in two groups", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != len(ids) {
		t.Fatalf("groups cover %d words, book has %d", len(seen), len(ids))
	}
	if TypingGroupWords(book, -1) != nil || TypingGroupWords(book, want) != nil {
		t.Fatal("out-of-range group should be empty")
	}
}

// TestTypingGroupsProgress checks finishing a group records it and advances
// the continue pointer to the next unfinished group, skipping redone ones.
func TestTypingGroupsProgress(t *testing.T) {
	p := NewProgress(time.Now())
	book := BookIntro
	if p.TypingGroupDoneCount(book) != 0 || p.TypingNextGroup(book) != 0 {
		t.Fatal("a fresh book should have no progress and start at group 0")
	}
	p.FinishTypingGroup(book, 0)
	if !p.TypingGroupDone(book, 0) {
		t.Fatal("group 0 not recorded as done")
	}
	if p.TypingNextGroup(book) != 1 {
		t.Fatalf("next group = %d, want 1", p.TypingNextGroup(book))
	}
	// Redoing a finished group must not double-count it or move the pointer.
	p.FinishTypingGroup(book, 0)
	if p.TypingGroupDoneCount(book) != 1 || p.TypingNextGroup(book) != 1 {
		t.Fatal("finishing the same group twice changed the record")
	}
	// Selecting a group jumps the continue pointer there.
	last := TypingGroupCount(book) - 1
	p.SelectTypingGroup(book, last)
	if p.TypingNextGroup(book) != last {
		t.Fatalf("select group %d, next = %d", last, p.TypingNextGroup(book))
	}
	p.SelectTypingGroup(book, -5)
	if p.TypingNextGroup(book) != 0 {
		t.Fatal("negative group should clamp to 0")
	}
	p.SelectTypingGroup(book, last+10)
	if p.TypingNextGroup(book) != last {
		t.Fatal("group past the end should clamp to the last")
	}
}

// TestTypingGroupsNeverTouchLessons is the contract the learner asked for:
// whole-book typing progress is a separate shelf from the lesson path.
func TestTypingGroupsNeverTouchLessons(t *testing.T) {
	p := NewProgress(time.Now())
	book := BookIntro
	before := p.DoneCount()
	p.FinishTypingGroup(book, 0)
	p.FinishTypingGroup(book, 1)
	if p.DoneCount() != before {
		t.Fatal("whole-book typing wrote a lesson completion")
	}
}

// TestTypingGroupsArePerBook checks the learner's boundary: finishing one
// book never moves the continue point of another.
func TestTypingGroupsArePerBook(t *testing.T) {
	var other string
	for _, d := range Dicts() {
		if d.ID != BookIntro {
			other = d.ID
			break
		}
	}
	if other == "" {
		t.Skip("only one book is loaded")
	}
	p := NewProgress(time.Now())
	p.FinishTypingGroup(BookIntro, 0)
	p.SelectTypingGroup(other, 2)
	if got := p.TypingNextGroup(BookIntro); got != 1 {
		t.Fatalf("first book next = %d, want 1", got)
	}
	if got := p.TypingNextGroup(other); got != 2 {
		t.Fatalf("other book next = %d, want 2", got)
	}
	if p.TypingGroupDone(other, 0) {
		t.Fatal("finishing one book marked a group in another")
	}
}
