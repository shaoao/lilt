package views

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDraggingAPieceOpensTheSlot holds the rule behind the row: while a piece
// is held over a slot, every piece between its old place and its new one is
// one slot wide aside, and nothing else on the row moves.
func TestDraggingAPieceOpensTheSlot(t *testing.T) {
	a := &App{}
	a.dragRects = []ui.Rect{
		{X: 0, Y: 0, W: 60, H: 40},
		{X: 68, Y: 0, W: 70, H: 40},
		{X: 146, Y: 0, W: 50, H: 40},
		{X: 204, Y: 0, W: 80, H: 40},
	}

	// First piece carried to the third slot: the two it passes step left by
	// its own width and the gap, the last one stays.
	a.dragIndex, a.dropAt, a.dragDX = 0, 2, 0
	if d := a.dragShift(1); d != -68 {
		t.Fatalf("the piece after the one in hand moved %v, want -68", d)
	}
	if d := a.dragShift(2); d != -68 {
		t.Fatalf("the piece at the target moved %v, want -68", d)
	}
	if d := a.dragShift(3); d != 0 {
		t.Fatalf("a piece past the target moved %v, want 0", d)
	}
	if d := a.dragShift(0); d != 0 {
		t.Fatalf("the piece in hand was shifted %v, want 0", d)
	}

	// Last piece carried back to the front: the three it passes step right.
	a.dragIndex, a.dropAt = 3, 0
	for k := 0; k < 3; k++ {
		if d := a.dragShift(k); d != 88 {
			t.Fatalf("piece %d moved %v, want 88", k, d)
		}
	}

	// A row that has wrapped is left alone: its slots are no longer on one
	// line, so a horizontal nudge would be a lie about the drop.
	a.dragRects[2].Y = 48
	a.dragIndex, a.dropAt = 0, 2
	if d := a.dragShift(1); d != 0 {
		t.Fatalf("a wrapped row moved a piece by %v, want 0", d)
	}
}

// TestTheSlotUnderThePieceIsTheOneItLandsIn checks that the target follows the
// piece's centre rather than the pointer's position, which is what keeps the
// row agreeing with the drop.
func TestTheSlotUnderThePieceIsTheOneItLandsIn(t *testing.T) {
	a := &App{}
	a.dragRects = []ui.Rect{
		{X: 0, Y: 0, W: 60, H: 40},
		{X: 68, Y: 0, W: 60, H: 40},
		{X: 136, Y: 0, W: 60, H: 40},
	}
	a.dragIndex = 0
	a.dragDX = 0
	if got := a.dropIndex(); got != 0 {
		t.Fatalf("home slot is %d, want 0", got)
	}
	a.dragDX = 70 // the centre is now over the second slot
	if got := a.dropIndex(); got != 1 {
		t.Fatalf("slot is %d, want 1", got)
	}
	a.dragDX = 140
	if got := a.dropIndex(); got != 2 {
		t.Fatalf("slot is %d, want 2", got)
	}
}
