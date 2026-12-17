package views

import (
	"os"
	"testing"
	"time"

	"lilt/internal/speecher"
)

// TestLiveReadingPronCheck records a short take from the real microphone,
// stops it and waits for the speecher check. It is opt-in because it needs a
// microphone and the network.
func TestLiveReadingPronCheck(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to run a live microphone check")
	}
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea. Behind the block there is a yard.",
	})
	tt.Frame()
	if err := tt.Click("检查发音"); err != nil {
		t.Fatalf("click check: %v", err)
	}
	step := func() {
		tt.Advance(100 * time.Millisecond)
		time.Sleep(100 * time.Millisecond)
		tt.Frame()
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && a.readPron.phase < pronPhaseRecording {
		step()
	}
	if a.readPron.phase < pronPhaseRecording {
		t.Fatalf("recording did not start: phase=%d err=%q", a.readPron.phase, a.readPron.err)
	}
	if a.readPron.phase == pronPhaseFailed {
		t.Fatalf("recording failed: %s", a.readPron.err)
	}
	// Let a little audio land, then stop.
	for i := 0; i < 15; i++ {
		step()
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatalf("click stop: %v", err)
	}
	deadline = time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) && a.readPron.phase != pronPhaseDone && a.readPron.phase != pronPhaseFailed {
		step()
	}
	t.Logf("phase=%d err=%q res=%+v marks=%d takes=%d takeSec=%.2f",
		a.readPron.phase, a.readPron.err, a.readPron.res, len(a.readPron.marks),
		len(a.readPron.takes), a.readPron.takeSec)
	if a.readPron.phase == pronPhaseFailed {
		t.Fatalf("check failed: %s", a.readPron.err)
	}
	if a.readPron.phase != pronPhaseDone {
		t.Fatalf("check did not finish, phase=%d", a.readPron.phase)
	}
	tt.Frame()
	a.readPronDiscard()
}
