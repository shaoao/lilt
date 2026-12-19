package domain

import (
	"testing"
	"time"
)

// TestStudyAppTimesCountsFiveApps pins the profile's split: each app keeps
// its own total and its own share of the week, and the total is the sum of
// all five. It is what the profile card and a weekly report read.
func TestStudyAppTimesCountsFiveApps(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	p := NewProgress(now)
	p.StudySeconds = 600
	p.ListenSeconds = 300
	p.TypingSeconds = 120
	p.ReadingSeconds = 240
	p.CourseSeconds = 180
	mon := WeekMonday(now)
	p.Days[DayKey(mon)] = DayStat{
		StudySeconds: 60, ListenSeconds: 30, TypingSeconds: 20,
		ReadingSeconds: 40, CourseSeconds: 10,
	}
	p.Days[DayKey(mon.AddDate(0, 0, 1))] = DayStat{ReadingSeconds: 60, CourseSeconds: 20}

	if got, want := p.TotalStudySeconds(), int64(1440); got != want {
		t.Fatalf("total = %d, want %d", got, want)
	}
	if got := p.StudyMinutes(); got != 24 {
		t.Fatalf("minutes = %d, want 24", got)
	}
	apps := p.StudyAppTimes(now)
	if len(apps) != 5 {
		t.Fatalf("apps = %d, want 5", len(apps))
	}
	want := map[string]struct{ total, week int64 }{
		StudyLearn:  {600, 60},
		StudyListen: {300, 30},
		StudyTyping: {120, 20},
		StudyRead:   {240, 100},
		StudyCourse: {180, 30},
	}
	for _, app := range apps {
		w := want[app.Key]
		if app.Total != w.total || app.Week != w.week {
			t.Errorf("%s total=%d week=%d, want %d and %d", app.Key, app.Total, app.Week, w.total, w.week)
		}
	}
}

// TestReadingAndCourseStudyLandOnTheDay checks that the two new clocks add
// to both the whole record and the day being counted.
func TestReadingAndCourseStudyLandOnTheDay(t *testing.T) {
	p := NewProgress(time.Now())
	p.AddReadingStudy(90 * time.Second)
	p.AddCourseStudy(45 * time.Second)
	if p.ReadingSeconds != 90 || p.CourseSeconds != 45 {
		t.Fatalf("reading=%d course=%d", p.ReadingSeconds, p.CourseSeconds)
	}
	day := p.Days[DayKey(time.Now())]
	if day.ReadingSeconds != 90 || day.CourseSeconds != 45 {
		t.Fatalf("day reading=%d course=%d", day.ReadingSeconds, day.CourseSeconds)
	}
}

// TestCourseRecordKeepsPlaceAndDone pins the lesson record: a place is
// stored per lesson, the finished step keys survive, and the last lesson is
// the one the shelf offers to continue.
func TestCourseRecordKeepsPlaceAndDone(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	p.PutCourseRecord("a1-01", CourseRecord{
		Step: "a1-01:s3", Index: 3, Title: "课文", Offset: 124,
		Total: 9, Done: []string{"a1-01:s0", "a1-01:s1"},
	}, now)
	rec := p.CourseRecordOf("a1-01")
	if rec.Step != "a1-01:s3" || rec.Index != 3 || rec.Offset != 124 {
		t.Fatalf("record = %+v", rec)
	}
	if len(rec.Done) != 2 || rec.Done[1] != "a1-01:s1" {
		t.Fatalf("done = %v", rec.Done)
	}
	if p.LastCourse != "a1-01" {
		t.Fatalf("last course = %q", p.LastCourse)
	}
	if got := p.CourseRecordOf("a1-02"); got.At != 0 || got.Step != "" {
		t.Fatalf("unknown lesson = %+v", got)
	}
}

// TestReadingRecordClampsAndNamesTheLast checks the reading place: the
// fraction is kept between zero and one and the passage becomes the one the
// shelf offers to continue.
func TestReadingRecordClampsAndNamesTheLast(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	p.PutReadingRecord("the-cat", ReadingRecord{Ratio: 1.4}, now)
	if rec := p.ReadingRecordOf("the-cat"); rec.Ratio != 1 {
		t.Fatalf("ratio = %v, want 1", rec.Ratio)
	}
	p.PutReadingRecord("the-dog", ReadingRecord{Ratio: -0.2}, now)
	if rec := p.ReadingRecordOf("the-dog"); rec.Ratio != 0 {
		t.Fatalf("ratio = %v, want 0", rec.Ratio)
	}
	if p.LastReading != "the-dog" {
		t.Fatalf("last reading = %q", p.LastReading)
	}
}
