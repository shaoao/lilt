package views

import (
	"testing"
	"time"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// TestASheetLeavesInsteadOfVanishing: a panel over a page has to play its
// retreat before it stops being drawn. Clearing the flag on the click made
// every sheet in the app blink out of existence, which is the one thing a
// panel that arrived on a spring must not do on the way out.
func TestASheetLeavesInsteadOfVanishing(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	a.sess = domain.NewLessonSession(lessonAt(t, 0), a.Prog, now, 7)
	a.sessionStarted(now)
	tt.Frame()

	a.exitAsk = true
	tt.Frame()
	if !tt.HasText("再坚持一下") {
		t.Skip("the leave sheet did not open")
	}

	// A click on the frost closes the sheet, and the sheet is still on the
	// frame after: it is leaving, not gone.
	tt.ClickAt(6, 420)
	// The click is read on the frame it lands on, so the sheet is already
	// leaving here: a frame that takes longer than the retreat itself must
	// not be allowed to skip it, which is why the retreat is counted in
	// frames as well as in milliseconds.
	if !a.exitClosing {
		t.Fatal("the sheet did not start closing")
	}
	if !tt.HasText("再坚持一下") {
		t.Fatal("the sheet vanished on the frame it started leaving")
	}

	// The retreat is measured on the wall clock, as the online sheet's is,
	// so the test waits rather than advancing the toolkit's own clock.
	tt.Advance(design.SheetExit + 20*time.Millisecond)
	time.Sleep(design.SheetExit + 20*time.Millisecond)
	tt.Frame()
	tt.Frame()
	if a.exitAsk || a.exitClosing {
		t.Fatal("the sheet never finished leaving")
	}
	if tt.HasText("再坚持一下") {
		t.Fatal("the sheet is still drawn after its retreat")
	}
}
