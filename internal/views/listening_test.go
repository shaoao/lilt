package views

import (
	"testing"
	"time"

	"lilt/internal/listening"
)

func TestListenBackWalksTheAppStack(t *testing.T) {
	a := &App{screen: ScreenListening, listenView: 2}
	a.listenBack()
	if a.listenView != 1 || a.listenDir != -1 {
		t.Fatalf("from the player back should land on the volume, got view %d dir %d", a.listenView, a.listenDir)
	}
	a.listenBack()
	if a.listenView != 0 {
		t.Fatalf("from the volume back should land on the shelf, got view %d", a.listenView)
	}
	a.listenBack()
	if a.listenView != 0 {
		t.Errorf("the shelf has nowhere to go back to, got view %d", a.listenView)
	}
}

func TestFollowStopsBeforeTheNextSentence(t *testing.T) {
	lines := []listening.Line{
		{At: 0},
		{At: 2 * time.Second},
		{At: 5 * time.Second},
	}
	if got, want := listenLineStop(lines, 0, 10*time.Second), 2*time.Second-70*time.Millisecond; got != want {
		t.Errorf("sentence 0 stops at %v, want %v", got, want)
	}
	// A line shorter than the guard is not cut at all.
	short := []listening.Line{{At: 0}, {At: 300 * time.Millisecond}}
	if got, want := listenLineStop(short, 0, time.Second), 300*time.Millisecond; got != want {
		t.Errorf("a short sentence stops at %v, want %v", got, want)
	}
	// The last line runs to the end of the audio.
	if got, want := listenLineStop(lines, 2, 9*time.Second), 9*time.Second; got != want {
		t.Errorf("the last sentence stops at %v, want %v", got, want)
	}
}

func TestSubtitleLandsWhileThePlayerIsPaused(t *testing.T) {
	a := &App{listenGen: 3}
	a.applyListenLoad(listenLoaded{
		gen:      3,
		textDone: true,
		lines:    []listening.Line{{At: 0, Text: "Hi"}},
	}, time.Now())
	if len(a.listenLines) != 1 || a.listenWaitText {
		t.Fatalf("the subtitle did not land: %d lines, waiting %v", len(a.listenLines), a.listenWaitText)
	}
}

func TestStaleSubtitleIsDropped(t *testing.T) {
	a := &App{listenGen: 4}
	a.applyListenLoad(listenLoaded{
		gen:      3,
		textDone: true,
		lines:    []listening.Line{{At: 0, Text: "old"}},
	}, time.Now())
	if len(a.listenLines) != 0 {
		t.Errorf("a subtitle from the previous lesson was drawn: %+v", a.listenLines)
	}
}

// TestListenBackReturnsToThePageTheLessonCameFrom: a lesson opened from the
// offline library goes back there, not to the volume page — and stepping
// through several lessons does not change where 返回 lands.
func TestListenBackReturnsToThePageTheLessonCameFrom(t *testing.T) {
	a := &App{screen: ScreenListening, listenView: 3, listenBook: 1, listenLesson: 3}
	// Opening a lesson from the offline library records the library.
	a.listenPlayerFrom = 3
	a.listenView = 2
	// Next lesson: the origin must stay the library.
	a.listenLesson = 4
	a.listenBack()
	if a.listenView != 3 {
		t.Fatalf("back from a lesson opened offline landed on view %d, want the library", a.listenView)
	}
	if a.listenDir != -1 {
		t.Errorf("back should move backwards, got dir %d", a.listenDir)
	}

	// Opening a lesson from a volume still goes back to that volume.
	b := &App{screen: ScreenListening, listenView: 1, listenBook: 2}
	b.listenPlayerFrom = 1
	b.listenView = 2
	b.listenBack()
	if b.listenView != 1 {
		t.Errorf("back from a lesson opened in a volume landed on view %d, want the volume", b.listenView)
	}

	// A player with no recorded origin still lands on the volume rather
	// than nowhere.
	c := &App{screen: ScreenListening, listenView: 2}
	c.listenBack()
	if c.listenView != 1 {
		t.Errorf("back with no origin landed on view %d, want the volume", c.listenView)
	}
}
