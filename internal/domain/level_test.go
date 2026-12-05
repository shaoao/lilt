package domain

import (
	"testing"
	"time"
)

// TestLevelThresholds pins the ladder itself. Every rank costs a little more
// than the last, and a rank is only reached on the experience that pays for
// it — off by one here and the app either promotes a learner early or leaves
// them a lesson short of a rank they have earned.
func TestLevelThresholds(t *testing.T) {
	// Cumulative cost of the ranks below each level, worked out by hand
	// from 60 + 40*(level-1).
	cases := []struct {
		xp    int
		level int
		into  int
		need  int
	}{
		{-10, 1, 0, 60},
		{0, 1, 0, 60},
		{59, 1, 59, 60},
		{60, 2, 0, 100},
		{159, 2, 99, 100},
		{160, 3, 0, 140},
		{480, 5, 0, 220},
		{690, 5, 210, 220},
		{699, 5, 219, 220},
		{700, 6, 0, 260},
		{710, 6, 10, 260},
	}
	for _, c := range cases {
		level, into, need := LevelForXP(c.xp)
		if level != c.level || into != c.into || need != c.need {
			t.Errorf("LevelForXP(%d) = %d/%d/%d, want %d/%d/%d",
				c.xp, level, into, need, c.level, c.into, c.need)
		}
	}
}

// TestLevelNeverGoesBackwards walks the first five thousand experience one
// point at a time: the rank must only ever climb, and the progress inside a
// rank must reset exactly when it does.
func TestLevelNeverGoesBackwards(t *testing.T) {
	last, lastInto := 0, 0
	for xp := 0; xp <= 5000; xp++ {
		level, into, need := LevelForXP(xp)
		if level < last {
			t.Fatalf("xp %d fell back to level %d from %d", xp, level, last)
		}
		if need <= 40 {
			t.Fatalf("xp %d: rank %d costs %d, which is not a climb", xp, level, need)
		}
		if into < 0 || into >= need {
			t.Fatalf("xp %d: %d of %d is not inside the rank", xp, into, need)
		}
		if level > last && into != 0 && xp-lastInto != 0 {
			// A promotion always lands on zero, so the ring starts empty.
			t.Fatalf("xp %d: promoted to %d with %d already in it", xp, level, into)
		}
		last, lastInto = level, into
	}
	if last < 10 {
		t.Fatalf("five thousand experience only reached level %d", last)
	}
}

// TestRankNamesAreOrdered checks a name is attached to every reachable rank.
func TestRankNamesAreOrdered(t *testing.T) {
	seen := map[string]bool{}
	for level := 1; level <= 20; level++ {
		if name := LevelName(level); name == "" {
			t.Fatalf("rank %d has no name", level)
		} else {
			seen[name] = true
		}
	}
	if len(seen) < 5 {
		t.Errorf("the ranks share only %d names, which reads as no progress", len(seen))
	}
}

// TestAchievementsFollowTheRecord checks each badge reads the thing it claims
// to read, and that a badge is only earned once its count is reached.
func TestAchievementsFollowTheRecord(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	p := NewProgress(now)
	p.XP = 700
	// Real lessons, because the count of finished lessons is read against
	// the course rather than against whatever keys the record happens to
	// hold.
	all := AllLessons()
	if len(all) < 60 {
		t.Fatalf("the course only has %d lessons", len(all))
	}
	for i := 0; i < 10; i++ {
		p.Lessons[all[i].ID] = LessonRecord{Done: 1, Perfect: i < 5}
	}
	p.BestStreak = 7
	p.Days[DayKey(now)] = DayStat{XP: 120}

	byID := map[string]Achievement{}
	for _, a := range p.Achievements(now) {
		byID[a.ID] = a
	}
	want := []struct {
		id   string
		at   int
		of   int
		have bool
	}{
		{"first", 10, 1, true},
		{"ten", 10, 10, true},
		{"fifty", 10, 50, false},
		{"streak3", 7, 3, true},
		{"streak7", 7, 7, true},
		{"streak30", 7, 30, false},
		{"perfect5", 5, 5, true},
		{"day100", 120, 100, true},
		{"level5", 6, 5, true},
	}
	for _, w := range want {
		a, ok := byID[w.id]
		if !ok {
			t.Errorf("badge %q is missing", w.id)
			continue
		}
		if a.At != w.at || a.Of != w.of || a.Have() != w.have {
			t.Errorf("badge %q = %d/%d have=%v, want %d/%d have=%v",
				w.id, a.At, a.Of, a.Have(), w.at, w.of, w.have)
		}
	}

	// first, ten, streak3, streak7, perfect5, day100 and level5.
	if have, of := p.Earned(now); have != 7 || of != len(byID) {
		t.Errorf("earned %d of %d, want 7 of %d", have, of, len(byID))
	}

	// A badge never reports more progress than it needs, so its bar cannot
	// overshoot the card.
	for _, a := range p.Achievements(now) {
		if f := a.Fraction(); f < 0 || f > 1 {
			t.Errorf("badge %q is at %v of the way", a.ID, f)
		}
	}
}

// TestGoalLineSaysWhatIsLeft checks the one sentence the profile leans on.
func TestGoalLineSaysWhatIsLeft(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	p := NewProgress(now)
	if got := p.GoalLine(now); got != "离今天的目标还差 20 经验 · 0/20" {
		t.Errorf("a fresh day reads %q", got)
	}
	p.Days[DayKey(now)] = DayStat{XP: 20}
	if got := p.GoalLine(now); got != "今天的目标已经完成 · 20/20" {
		t.Errorf("a met goal reads %q", got)
	}
	// An unset goal falls back to the default rather than dividing by zero.
	p.Settings.Goal = 0
	if got := p.GoalXP(); got != DefaultSettings().Goal {
		t.Errorf("an unset goal is %d", got)
	}
}
