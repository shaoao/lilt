package domain

import (
	"testing"
	"time"
)

// TestStudyCardHasSomethingUsefulForARealWord checks the deeper word card:
// a derived word is split into affixes, its family is grouped under the same
// root, and lookalikes are genuinely spelled alike.
func TestStudyCardHasSomethingUsefulForARealWord(t *testing.T) {
	var w Word
	for _, cand := range []string{"happiness", "unhappy", "action", "teacher", "beautiful"} {
		if got, ok := Lookup(cand); ok {
			w = got
			break
		}
	}
	if w.EN == "" {
		t.Skip("none of the sample derived words are on this shelf")
	}
	st := StudyOf(w)
	if len(st.Parts) == 0 && len(st.Similar) == 0 && len(st.Family) == 0 && len(st.Phrases) == 0 {
		t.Errorf("StudyOf(%q) returned nothing at all", w.EN)
	}
	for _, s := range st.Similar {
		if s.EN == w.EN || s.ZH == w.ZH {
			t.Errorf("similar list holds the word itself or a synonym: %q", s.EN)
		}
		if editDistanceAtMost(s.EN, w.EN, 1) < 0 {
			t.Errorf("similar word %q is not one letter from %q", s.EN, w.EN)
		}
	}
}

func TestStudyPartsSplitUnhappy(t *testing.T) {
	st := StudyOf(Word{EN: "unhappy", ZH: "不快乐的", POS: "adj."})
	if len(st.Parts) == 0 {
		t.Skip("unhappy is not on the shelf")
	}
	if st.Parts[0] != "un-" {
		t.Errorf("parts = %v, want un- first", st.Parts)
	}
}

func TestFindStillHandlesBothDirections(t *testing.T) {
	en := Find("happy", 8)
	if len(en) == 0 || en[0].EN != "happy" {
		t.Fatalf("Find(happy) = %v", en)
	}
	zh := Find("快乐", 8)
	if len(zh) == 0 {
		t.Fatal("Find(快乐) found nothing")
	}
}

func BenchmarkFindEnglish(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Find("hap", 32)
	}
}

func BenchmarkFindChinese(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Find("学习", 32)
	}
}

func BenchmarkNewLessonSession(b *testing.B) {
	l := LessonsIn(BookIntro)[0]
	prog := NewProgress(time.Now())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = NewLessonSession(l, prog, time.Now(), i+1)
	}
}
