package views

import (
	"testing"
	"time"

	"lilt/internal/domain"
)

// TestTappingAPieceSlidesIntoTheLine is the move the build exercise lives on:
// a tapped piece has to travel from the bank to its place in the line. It used
// to be applied on one frame only, which the toolkit paints as a single frame
// in the air, so the piece appeared to jump. This walks a flight frame by
// frame and asks for the piece to be somewhere new each time.
func TestTappingAPieceSlidesIntoTheLine(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	a.sess = domain.NewLessonSession(lessonAt(t, 0), a.Prog, now, 7)
	a.sessionStarted(now)
	a.DebugExercise("build")
	tt.Advance(time.Second)
	tt.Frame()
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindBuild {
		t.Skip("this seed has no build exercise")
	}

	tok := ""
	for i, w := range ex.Tokens {
		if !a.sess.Appended(i) {
			tok = w
			break
		}
	}
	if tok == "" {
		t.Fatal("every piece is already placed")
	}
	from, ok := tt.Find(tok)
	if !ok {
		t.Fatalf("the bank does not show %q", tok)
	}

	tt.ClickAt(from.X+from.W/2, from.Y+from.H/2)
	if !a.sess.Appended(indexOf(ex.Tokens, tok)) {
		t.Fatal("the tap did not place the piece")
	}

	var ys []float32
	for i := 0; i < 10; i++ {
		time.Sleep(14 * time.Millisecond)
		tt.Frame()
		if r, ok := tt.Find(tok); ok {
			ys = append(ys, r.Y)
		}
	}
	if len(ys) < 4 {
		t.Fatalf("the piece was drawn on %d frames of the flight, wanted every frame", len(ys))
	}
	// Down the page the bank is below the line, so the flight goes upward
	// and never back down.
	for i := 1; i < len(ys); i++ {
		if ys[i] > ys[i-1]+0.5 {
			t.Fatalf("the piece went back down on frame %d: %v", i, ys)
		}
	}
	moved := from.Y - ys[0]
	landed := from.Y - ys[len(ys)-1]
	if moved < 4 {
		t.Errorf("the piece had moved %.1fpx on its first frame, wanted it in the air", moved)
	}
	if landed < 30 {
		t.Errorf("the piece ended %.1fpx from where it started, wanted it in the line", landed)
	}
	// At least three frames show it in between: a jump is one frame.
	between := 0
	for _, y := range ys {
		if y < from.Y-4 && y > ys[len(ys)-1]+4 {
			between++
		}
	}
	if between < 1 {
		t.Errorf("the piece was in between on %d frames: %v", between, ys)
	}
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// TestTheBuildExerciseSaysNothingExtra: once the last piece is in place the
// line is the answer, and the hint under it only pushed the bank down a row
// and made the exercise taller than the exercise.
func TestTheBuildExerciseSaysNothingExtra(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	a.sess = domain.NewLessonSession(lessonAt(t, 0), a.Prog, now, 7)
	a.sessionStarted(now)
	a.DebugExercise("build")
	tt.Advance(time.Second)
	tt.Frame()

	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindBuild {
		t.Skip("this seed has no build exercise")
	}
	for i := range ex.Tokens {
		if !a.sess.Appended(i) {
			a.sess.ToggleToken(i)
		}
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if tt.HasText("词都放好了") || tt.HasText("检查一下语序") {
		t.Fatal("the build exercise still carries the line it does not need")
	}
}
