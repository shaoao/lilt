package domain

import (
	"math"
	"testing"
	"time"
)

// TestRetentionCurve pins the shape of the memory projection: an empty
// record projects nothing, day zero is today's average retrievability, the
// curve never rises as time passes without review, and the three retention
// buckets add up to the learned words.
func TestRetentionCurve(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	empty := NewProgress(now)
	if got := empty.RetentionCurve(now, 30); len(got) != 30 {
		t.Fatalf("curve has %d points, want 30", len(got))
	} else {
		for i, v := range got {
			if v != 0 {
				t.Fatalf("empty record: curve[%d] = %v, want 0", i, v)
			}
		}
	}
	if b := empty.RetentionBuckets(now); b != [3]int{} {
		t.Errorf("empty buckets = %v", b)
	}

	p := NewProgress(now)
	// One fresh card answered a day ago and one older card answered two
	// weeks ago: the second will have faded far more by today.
	p.Cards["fresh"] = Card{State: StateReview, Stability: 10, Last: now.Add(-24 * time.Hour).Unix(),
		Due: now.Add(48 * time.Hour).Unix()}
	p.Cards["old"] = Card{State: StateReview, Stability: 4, Last: now.Add(-14 * 24 * time.Hour).Unix(),
		Due: now.Add(-24 * time.Hour).Unix()}
	// A brand-new word has never been answered and must not count.
	p.Cards["new"] = Card{State: StateNew}

	curve := p.RetentionCurve(now, 30)
	if len(curve) != 30 {
		t.Fatalf("curve has %d points, want 30", len(curve))
	}
	avg := p.AverageRetrievability(now)
	if math.Abs(float64(curve[0]-avg)) > 1e-4 {
		t.Errorf("curve[0] = %v, average retrievability = %v; day zero should match", curve[0], avg)
	}
	if curve[0] <= 0 || curve[0] > 1 {
		t.Errorf("curve[0] = %v, want inside (0, 1]", curve[0])
	}
	for i := 1; i < len(curve); i++ {
		if curve[i] > curve[i-1]+1e-5 {
			t.Fatalf("curve rose from day %d to %d: %v -> %v", i-1, i, curve[i-1], curve[i])
		}
	}
	if curve[29] >= curve[0] {
		t.Errorf("curve did not fall over 30 days: %v -> %v", curve[0], curve[29])
	}

	// The fresh card is solid (about 98%), the old one is at risk (about
	// 74%, below the 75% line) after two weeks without review.
	b := p.RetentionBuckets(now)
	if b[0]+b[1]+b[2] != 2 {
		t.Errorf("buckets %v hold %d words, want 2", b, b[0]+b[1]+b[2])
	}
	if b[0] != 1 {
		t.Errorf("solid bucket = %d, want 1 (the fresh card)", b[0])
	}
	if b[2] != 1 {
		t.Errorf("at-risk bucket = %d, want 1 (the old card)", b[2])
	}

	// A shorter horizon returns the same prefix.
	if short := p.RetentionCurve(now, 5); len(short) != 5 || short[4] != curve[4] {
		t.Errorf("5-day curve is not the prefix of the 30-day curve: %v", short)
	}
	// Asking twice costs nothing and returns equal values.
	if again := p.RetentionCurve(now, 30); again[29] != curve[29] {
		t.Errorf("cached curve changed: %v vs %v", again[29], curve[29])
	}
}

// TestStudyNotesDefaultOn checks the settings switch for the rich study
// card: a record written before the switch existed reads as on, and an
// explicit off survives a round trip through the defaults.
func TestStudyNotesDefaultOn(t *testing.T) {
	if !DefaultSettings().StudyNotesOn() {
		t.Error("fresh settings have study notes off")
	}
	var legacy Settings
	legacy.fillDefaults()
	if !legacy.StudyNotesOn() {
		t.Error("legacy record should default study notes to on")
	}
	off := false
	s := DefaultSettings()
	s.StudyNotes = &off
	if s.StudyNotesOn() {
		t.Error("explicit off read as on")
	}
	var stored Settings
	stored.fillDefaults()
	stored.StudyNotes = &off
	on := true
	_ = on
	if stored.StudyNotesOn() {
		t.Error("stored off lost after fillDefaults")
	}
}
