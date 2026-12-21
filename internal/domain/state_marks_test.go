package domain

import (
	"path/filepath"
	"testing"
	"time"
)

// TestCourseMarksStoreAndRoundTrip checks the mark lifecycle: a colour and a
// note each survive updates to the other, emptying a mark deletes it, and
// the whole record round-trips through disk.
func TestCourseMarksStoreAndRoundTrip(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	p := NewProgress(now)
	id := "a1-01:s0:p0:l0"

	m := CourseMark{Slug: "a1-01", Step: "a1-01:s0", Quote: "今天天气很好。", Color: 2}
	p.PutCourseMark(id, m, now)
	got, ok := p.CourseMarkOf(id)
	if !ok || got.Color != 2 || got.Note != "" || got.Slug != "a1-01" || got.At != now.Unix() || got.UpAt != now.Unix() {
		t.Fatalf("stored mark = %+v ok=%v", got, ok)
	}

	// Adding a note keeps the colour and the original creation time.
	later := now.Add(time.Hour)
	got.Note = "开场白"
	p.PutCourseMark(id, got, later)
	got2, _ := p.CourseMarkOf(id)
	if got2.Color != 2 || got2.Note != "开场白" || got2.At != now.Unix() || got2.UpAt != later.Unix() {
		t.Fatalf("updated mark = %+v", got2)
	}

	// Another lesson's mark is not listed with this one.
	other := CourseMark{Slug: "a1-02", Step: "a1-02:s0", Quote: "Hello.", Color: 1}
	p.PutCourseMark("a1-02:s0:p0:l0", other, later)
	marks := p.CourseMarksOf("a1-01")
	if len(marks) != 1 || marks[id].Note != "开场白" {
		t.Fatalf("marks of a1-01 = %+v", marks)
	}

	// An empty mark removes the row instead of storing a blank.
	p.PutCourseMark(id, CourseMark{Slug: "a1-01", Quote: "今天天气很好。"}, later)
	if _, ok := p.CourseMarkOf(id); ok {
		t.Fatalf("blank mark was kept")
	}
	p.DeleteCourseMark("a1-02:s0:p0:l0")
	if len(p.CourseMarksOf("a1-02")) != 0 {
		t.Fatalf("delete left a mark")
	}

	// Round trip through the progress file.
	id = "a1-03:s0:p1:l2"
	p.PutCourseMark(id, CourseMark{Slug: "a1-03", Step: "a1-03:s0", Quote: "I am Anna.", Note: "be 动词", Color: 3}, now)
	path := filepath.Join(t.TempDir(), "progress.json")
	if err := p.Save(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := Load(path, now)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	m, ok = loaded.CourseMarkOf(id)
	if !ok || m.Slug != "a1-03" || m.Step != "a1-03:s0" || m.Quote != "I am Anna." || m.Note != "be 动词" || m.Color != 3 {
		t.Fatalf("loaded mark = %+v ok=%v", m, ok)
	}
	if len(loaded.CourseMarksOf("a1-03")) != 1 {
		t.Fatalf("loaded marks of a1-03 = %+v", loaded.CourseMarksOf("a1-03"))
	}
}
