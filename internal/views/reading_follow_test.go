package views

import (
	"testing"
	"time"

	"lilt/internal/speecher"
)

func TestReadingFollowToggleAndPassage(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea. Behind the block there is a yard.",
	})
	a.readAudioDur = 10 * time.Second
	a.readAudioPos = 4 * time.Second
	tt.Frame()
	if !tt.HasText("朗读跟随") {
		t.Fatal("reading page is missing the 朗读跟随 toggle")
	}
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随: %v", err)
	}
	tt.Frame()
	if !a.Prog.Settings.ListenFollow {
		t.Fatal("clicking 朗读跟随 did not switch it on")
	}
	// With follow on, every word of the passage is still drawn and clickable.
	for _, want := range []string{"Swansea.", "yard."} {
		if !tt.HasText(want) {
			t.Fatalf("follow passage missing %q", want)
		}
	}
	if f := a.readFollowFrac(); f < 0.39 || f > 0.41 {
		t.Fatalf("follow fraction = %v, want 0.4", f)
	}
}

func TestReadFollowFracBounds(t *testing.T) {
	var a App
	a.readAudioDur = time.Second
	a.readAudioPos = 2 * time.Second
	if f := a.readFollowFrac(); f != 1 {
		t.Fatalf("fraction past the end = %v, want 1", f)
	}
	a.readAudioPos = -time.Second
	if f := a.readFollowFrac(); f != 0 {
		t.Fatalf("fraction before the start = %v, want 0", f)
	}
	a.readAudioDur = 0
	if f := a.readFollowFrac(); f != 0 {
		t.Fatalf("fraction without a recording = %v, want 0", f)
	}
}
