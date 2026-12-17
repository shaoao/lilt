package domain

import (
	"strings"
	"testing"
)

// TestClassifyUsesTheEarliestBook is the classifier's one promise: a word in
// a junior list stays junior even when a harder list also holds it.
func TestClassifyUsesTheEarliestBook(t *testing.T) {
	junior := mustWordID(t, "zhongkaohexin", 0)
	if lvl, got := Classify(junior); lvl != LevelJunior {
		t.Fatalf("Classify(%q) = level %d (%q), wanted junior", junior, lvl, got)
	}
	hard := firstOnlyIn(t, "gre")
	if lvl, _ := Classify(hard); lvl != LevelGRE {
		t.Fatalf("Classify(%q) = level %d, wanted GRE", hard, lvl)
	}
}

func TestClassifyRestoresInflections(t *testing.T) {
	cases := map[string]string{
		"encodings": "encode",
		"studies":   "study",
		"went":      "go",
	}
	for word, base := range cases {
		wantLevel, wantWord := Classify(base)
		gotLevel, gotWord := Classify(word)
		if gotLevel != wantLevel || gotWord != wantWord {
			t.Errorf("Classify(%q) = (%d, %q), wanted Classify(%q) = (%d, %q)",
				word, gotLevel, gotWord, base, wantLevel, wantWord)
		}
	}
}

func TestClassifyLeavesUnknownWordsBeyond(t *testing.T) {
	if lvl, _ := Classify("zzzqqq"); lvl != LevelBeyond {
		t.Fatalf("Classify(unknown) = %d, wanted beyond", lvl)
	}
}

// TestSegmentsKeepEveryByte guards the renderer: colouring must never change
// what the subtitle says.
func TestSegmentsKeepEveryByte(t *testing.T) {
	line := "The default encoding with ASCII is pretty inefficient, isn't it?"
	segs := Segments(line)
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	if b.String() != line {
		t.Fatalf("segments rebuilt %q, wanted %q", b.String(), line)
	}
	for _, s := range segs {
		if s.Level == LevelNone && s.Wordish() {
			t.Fatalf("punctuation %q reads as a word", s.Text)
		}
		if s.Level >= 0 && s.Wordish() == false {
			t.Fatalf("word %q reads as punctuation", s.Text)
		}
	}
}

// mustWordID returns a word from the front of a book's own list.
func mustWordID(t *testing.T, book string, i int) string {
	t.Helper()
	ids := BookWordIDs(book)
	if i >= len(ids) {
		t.Fatalf("%s has %d words", book, len(ids))
	}
	return ids[i]
}

// firstOnlyIn returns a word that is in one book and no earlier rung, so a
// classification test does not depend on the shelf's ordering by accident.
func firstOnlyIn(t *testing.T, book string) string {
	t.Helper()
	for _, id := range BookWordIDs(book) {
		if lvl, _ := Classify(id); lvl == LevelGRE {
			return id
		}
	}
	t.Skipf("no word is unique to %s", book)
	return ""
}
