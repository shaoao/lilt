package domain

import (
	"math/rand"
	"testing"
	"time"
)

// TestTypingGroupsSplitsBookByChosenSize checks a book is divided by the
// chosen length and the tail group keeps whatever words remain.
func TestTypingGroupsSplitsBookByChosenSize(t *testing.T) {
	book := BookIntro
	ids := BookWordIDs(book)
	if len(ids) == 0 {
		t.Fatalf("book %q has no words", book)
	}
	for _, size := range []int{TypingGroupDefaultSize, 7} {
		want := (len(ids) + size - 1) / size
		if got := TypingGroupCount(book, size); got != want {
			t.Fatalf("size %d: group count = %d, want %d", size, got, want)
		}
		seen := map[string]bool{}
		for g := 0; g < want; g++ {
			words := TypingGroupWords(book, g, size)
			if len(words) == 0 || len(words) > size {
				t.Fatalf("size %d group %d has %d words", size, g, len(words))
			}
			for _, id := range words {
				if seen[id] {
					t.Fatalf("word %q appears in two groups", id)
				}
				seen[id] = true
			}
		}
		if len(seen) != len(ids) {
			t.Fatalf("size %d groups cover %d words, book has %d", size, len(seen), len(ids))
		}
		if TypingGroupWords(book, -1, size) != nil || TypingGroupWords(book, want, size) != nil {
			t.Fatal("out-of-range group should be empty")
		}
	}
}

// TestTypingGroupsProgress checks finishing a group records it and advances
// the continue pointer to the next unfinished group, skipping redone ones.
func TestTypingGroupsProgress(t *testing.T) {
	p := NewProgress(time.Now())
	book, size := BookIntro, TypingGroupDefaultSize
	if p.TypingGroupDoneCount(book, size) != 0 || p.TypingNextGroup(book, size) != 0 {
		t.Fatal("a fresh book should have no progress and start at group 0")
	}
	p.FinishTypingGroup(book, 0, size)
	if !p.TypingGroupDone(book, 0, size) {
		t.Fatal("group 0 not recorded as done")
	}
	if p.TypingNextGroup(book, size) != 1 {
		t.Fatalf("next group = %d, want 1", p.TypingNextGroup(book, size))
	}
	// Redoing a finished group must not double-count it or move the pointer.
	p.FinishTypingGroup(book, 0, size)
	if p.TypingGroupDoneCount(book, size) != 1 || p.TypingNextGroup(book, size) != 1 {
		t.Fatal("finishing the same group twice changed the record")
	}
	// Selecting a group jumps the continue pointer there.
	last := TypingGroupCount(book, size) - 1
	p.SelectTypingGroup(book, last, size)
	if p.TypingNextGroup(book, size) != last {
		t.Fatalf("select group %d, next = %d", last, p.TypingNextGroup(book, size))
	}
	p.SelectTypingGroup(book, -5, size)
	if p.TypingNextGroup(book, size) != 0 {
		t.Fatal("negative group should clamp to 0")
	}
	p.SelectTypingGroup(book, last+10, size)
	if p.TypingNextGroup(book, size) != last {
		t.Fatal("group past the end should clamp to the last")
	}
}

// TestTypingGroupsKeepProgressPerSize means changing the group length does
// not silently move the old progress into a new set of boundaries.
func TestTypingGroupsKeepProgressPerSize(t *testing.T) {
	p := NewProgress(time.Now())
	book := BookIntro
	p.FinishTypingGroup(book, 0, 20)
	if p.TypingNextGroup(book, 20) != 1 {
		t.Fatal("20-word progress did not advance")
	}
	if p.TypingGroupDone(book, 0, 10) || p.TypingNextGroup(book, 10) != 0 {
		t.Fatal("10-word progress should start fresh")
	}
	p.FinishTypingGroup(book, 0, 10)
	if !p.TypingGroupDone(book, 0, 10) || p.TypingNextGroup(book, 10) != 1 {
		t.Fatal("10-word progress did not record its own group")
	}
	if p.TypingNextGroup(book, 20) != 1 {
		t.Fatal("10-word progress moved the 20-word pointer")
	}
}

// TestTypingGroupOrderIsShuffledAndFixed checks a group is shuffled once and
// then keeps that order for resuming and for the word sheet.
func TestTypingGroupOrderIsShuffledAndFixed(t *testing.T) {
	p := NewProgress(time.Now())
	book, group, size := BookIntro, 0, 20
	ids := TypingGroupWords(book, group, size)
	order := p.TypingGroupOrder(book, group, size, rand.New(rand.NewSource(1)))
	if len(order) != len(ids) {
		t.Fatalf("order has %d words, group has %d", len(order), len(ids))
	}
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, id := range order {
		if !set[id] {
			t.Fatalf("order word %q is not in the group", id)
		}
	}
	again := p.TypingGroupOrder(book, group, size, rand.New(rand.NewSource(999)))
	if len(again) != len(order) {
		t.Fatal("stored order changed length")
	}
	for i := range order {
		if again[i] != order[i] {
			t.Fatalf("stored order changed at %d", i)
		}
	}
}

// TestTypingGroupsFollowDifficultyNotAlphabet pins the grouping algorithm:
// a group is a slice of the difficulty-classified study order, and it holds
// words from different starting letters instead of a run of "a" words.
func TestTypingGroupsFollowDifficultyNotAlphabet(t *testing.T) {
	book, size := BookIntro, TypingGroupDefaultSize
	ids := BookWordIDs(book)
	if len(ids) < size*2 {
		t.Skip("book too small to compare two groups")
	}
	base := StudyOrder(ids, "typing:"+book)
	for g := 0; g < 2; g++ {
		words := TypingGroupWords(book, g, size)
		for i, id := range words {
			if want := base[g*size+i]; id != want {
				t.Fatalf("group %d word %d = %q, want difficulty-order %q", g, i, id, want)
			}
		}
		initials := map[byte]bool{}
		for _, id := range words {
			if id != "" {
				initials[id[0]] = true
			}
		}
		if len(initials) < 3 {
			t.Fatalf("group %d still clusters on %d starting letter(s)", g, len(initials))
		}
	}
}

// TestTypingGroupOrderRebuildsStaleCache covers the upgrade from the old
// alphabetical grouping: a saved order whose words are not this group's is
// discarded and shuffled again rather than shown as if it were correct.
func TestTypingGroupOrderRebuildsStaleCache(t *testing.T) {
	p := NewProgress(time.Now())
	book, group, size := BookIntro, 1, TypingGroupDefaultSize
	ids := TypingGroupWords(book, group, size)
	stale := TypingGroupWords(book, 0, size)
	if len(ids) < 2 || len(stale) < 2 {
		t.Skip("book too small")
	}
	p.ensureTypingGroups()
	key := typingGroupKey(book, size)
	g := p.Typing.Groups[key]
	if g.Orders == nil {
		g.Orders = map[int][]string{}
	}
	g.Orders[group] = stale
	p.Typing.Groups[key] = g

	got := p.TypingGroupOrder(book, group, size, rand.New(rand.NewSource(7)))
	if !sameWordSet(got, ids) {
		t.Fatal("stale order was not replaced with this group's words")
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("rebuilt order kept foreign word %q", id)
		}
	}
}

// TestTypingGroupOrderIsActuallyShuffled checks the order really differs
// from the difficulty-classified base, rather than being the base in disguise.
func TestTypingGroupOrderIsActuallyShuffled(t *testing.T) {
	p := NewProgress(time.Now())
	book, group, size := BookIntro, 0, TypingGroupDefaultSize
	base := TypingGroupWords(book, group, size)
	if len(base) < 6 {
		t.Skip("book too small")
	}
	got := p.TypingGroupOrder(book, group, size, rand.New(rand.NewSource(42)))
	same := true
	for i := range base {
		if base[i] != got[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("group order equals base order; shuffle did not happen")
	}
}

// TestTypingGroupsNeverTouchLessons is the contract the learner asked for:
// whole-book typing progress is a separate shelf from the lesson path.
func TestTypingGroupsNeverTouchLessons(t *testing.T) {
	p := NewProgress(time.Now())
	book, size := BookIntro, TypingGroupDefaultSize
	before := p.DoneCount()
	p.FinishTypingGroup(book, 0, size)
	p.FinishTypingGroup(book, 1, size)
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
	size := TypingGroupDefaultSize
	p.FinishTypingGroup(BookIntro, 0, size)
	p.SelectTypingGroup(other, 2, size)
	if got := p.TypingNextGroup(BookIntro, size); got != 1 {
		t.Fatalf("first book next = %d, want 1", got)
	}
	if got := p.TypingNextGroup(other, size); got != 2 {
		t.Fatalf("other book next = %d, want 2", got)
	}
	if p.TypingGroupDone(other, 0, size) {
		t.Fatal("finishing one book marked a group in another")
	}
}
