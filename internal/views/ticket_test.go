package views

import (
	"bytes"
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTicketArtRenders checks the hand-drawn ticket is a valid SVG that
// rasterizes to a real picture: cream paper, plenty of ink, and a PNG small
// enough to keep in memory but rich enough to be a card.
func TestTicketArtRenders(t *testing.T) {
	d := ticketData{
		Serial: 42, WPM: 68, Acc: 96, Chars: 420, Words: 30, Spent: "1:35",
		Date: "2026.12.06  00:46", Mode: "单词", Source: "本课",
		Best: true, Rating: 4, Motto: "行云流水",
	}
	src := ticketSVGString(d)
	s, err := ui.ParseSVG([]byte(src))
	if err != nil {
		t.Fatalf("ticket SVG does not parse: %v", err)
	}
	img := s.Image(ticketCardW*2, ticketCardH*2, nil)
	if img.Bounds().Dx() != ticketCardW*2 || img.Bounds().Dy() != ticketCardH*2 {
		t.Fatalf("raster is %v, want %dx%d", img.Bounds(), ticketCardW*2, ticketCardH*2)
	}
	// Sample the corners: the card must be opaque paper, not a transparent hole.
	if a := img.RGBAAt(2, 2).A; a != 255 {
		t.Fatalf("paper corner alpha = %d, want opaque", a)
	}
	// Count how much of the card carries ink: a frame, a gauge, stars and a
	// stamp should be clearly visible against the cream.
	ink, total := 0, 0
	for y := 0; y < img.Bounds().Dy(); y += 4 {
		for x := 0; x < img.Bounds().Dx(); x += 4 {
			r, g, b, _ := img.RGBAAt(x, y).RGBA()
			total++
			if r < 0x9000 || g < 0x9000 || b < 0x9000 {
				ink++
			}
		}
	}
	ratio := float64(ink) / float64(total)
	if ratio < 0.02 || ratio > 0.6 {
		t.Fatalf("ink coverage %.3f looks wrong for a drawn ticket", ratio)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	if buf.Len() < 20000 || buf.Len() > 4<<20 {
		t.Fatalf("ticket PNG is %d bytes, outside the sensible range", buf.Len())
	}
	if out := os.Getenv("TICKET_PREVIEW"); out != "" {
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			t.Fatalf("write preview: %v", err)
		}
	}
}
