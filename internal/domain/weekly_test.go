package domain

import (
	"math"
	"testing"
	"time"
)

// TestWeekReportGathersEveryApp pins the weekly aggregation: lessons,
// reviews, typing runs, listening and lookups are summed per day and set
// beside the week before, typing accuracy is the mean of the week's runs,
// and lookups count without touching the streak or memory schedule.
func TestWeekReportGathersEveryApp(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local) // Wednesday
	p := NewProgress(now.AddDate(0, 0, -20))
	mon := WeekMonday(now)
	if mon.Weekday() != time.Monday || mon.Hour() != 0 {
		t.Fatalf("WeekMonday = %v, want Monday midnight", mon)
	}

	// This week: Monday one lesson, Tuesday answers and typing, Wednesday a
	// lookup and another typing run.
	p.Days[DayKey(mon)] = DayStat{Lessons: 1, XP: 20, StudySeconds: 300}
	p.Days[DayKey(mon.AddDate(0, 0, 1))] = DayStat{
		Reviews: 10, Correct: 8, New: 3, XP: 45, StudySeconds: 600, ListenSeconds: 120,
	}
	// Last week: one full day with more XP and reviews, so every delta has
	// a direction.
	p.Days[DayKey(mon.AddDate(0, 0, -7))] = DayStat{
		Reviews: 20, Correct: 10, New: 1, XP: 70, Lessons: 2, StudySeconds: 900,
	}

	p.AddTypingRun(TypingRun{At: mon.AddDate(0, 0, 1).Add(9 * time.Hour).Unix(), Chars: 120, Seconds: 60, WPM: 48, Accuracy: 0.96}, nil, nil, 60)
	p.AddTypingRun(TypingRun{At: mon.AddDate(0, 0, 2).Add(9 * time.Hour).Unix(), Chars: 200, Seconds: 90, WPM: 55, Accuracy: 0.90}, nil, nil, 90)
	streak := p.Streak
	p.RecordLookup(mon.AddDate(0, 0, 2).Add(10 * time.Hour))
	p.RecordLookup(mon.AddDate(0, 0, 2).Add(11 * time.Hour))

	r := p.WeekReport(now)
	if r.Start != mon || r.End != mon.AddDate(0, 0, 6) || !r.Today.Equal(mon.AddDate(0, 0, 2)) {
		t.Fatalf("bounds start=%v end=%v today=%v", r.Start, r.End, r.Today)
	}
	if r.XP != 65 || r.Reviews != 10 || r.Correct != 8 || r.New != 3 || r.Lessons != 1 {
		t.Errorf("week totals xp=%d reviews=%d correct=%d new=%d lessons=%d", r.XP, r.Reviews, r.Correct, r.New, r.Lessons)
	}
	if r.StudySeconds != 900 || r.ListenSeconds != 120 {
		t.Errorf("time totals study=%d listen=%d", r.StudySeconds, r.ListenSeconds)
	}
	if r.Lookups != 2 || r.ActiveDays != 3 {
		t.Errorf("lookups=%d activeDays=%d, want 2 and 3", r.Lookups, r.ActiveDays)
	}
	if r.TypingRuns != 2 || r.TypingChars != 320 || r.TypingSeconds != 150 {
		t.Errorf("typing totals runs=%d chars=%d seconds=%v", r.TypingRuns, r.TypingChars, r.TypingSeconds)
	}
	if r.BestWPM != 55 {
		t.Errorf("best WPM = %v, want 55", r.BestWPM)
	}
	if math.Abs(r.TypingAccuracy-0.93) > 1e-6 {
		t.Errorf("typing accuracy = %v, want mean 0.93", r.TypingAccuracy)
	}
	if r.Accuracy != 0.8 {
		t.Errorf("answer accuracy = %v, want 0.8", r.Accuracy)
	}
	if r.PrevXP != 70 || r.PrevReviews != 20 || r.PrevNew != 1 || r.PrevLessons != 2 {
		t.Errorf("previous week xp=%d reviews=%d new=%d lessons=%d", r.PrevXP, r.PrevReviews, r.PrevNew, r.PrevLessons)
	}
	if r.BestDayXP != 45 || !r.BestDay.Equal(mon.AddDate(0, 0, 1)) {
		t.Errorf("best day = %v (%d xp), want Tuesday 45", r.BestDay, r.BestDayXP)
	}
	if !r.Days[3].Future || r.Days[3].Active {
		t.Errorf("Thursday should be future and inactive: %+v", r.Days[3])
	}
	if r.Streak != streak {
		t.Errorf("lookup changed streak from %d to %d", streak, r.Streak)
	}

	// A past week is archived and has no future days; a future week is empty.
	prev := p.WeekReportFor(now, mon.AddDate(0, 0, -7))
	if prev.XP != 70 || prev.PrevXP != 0 || prev.IsSunday {
		t.Errorf("previous week report xp=%d prev=%d", prev.XP, prev.PrevXP)
	}
	future := p.WeekReportFor(now, mon.AddDate(0, 0, 7))
	if future.XP != 0 || future.ActiveDays != 0 || !future.Days[0].Future {
		t.Errorf("future week should be empty: xp=%d active=%d", future.XP, future.ActiveDays)
	}
}
