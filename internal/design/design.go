// Package design is Lilt's look: one palette for each appearance, a type
// scale, and the springs the interface moves on.
//
// The palette is deliberately almost colourless. A lesson has exactly three
// things worth a colour — right, wrong and a streak kept — and everything
// else is carried by weight, spacing and depth. Colour spent everywhere is
// colour that says nothing; spending it three times makes each one read
// instantly, which is what a learner needs from across a room.
package design

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Palette is the colour set of one appearance.
type Palette struct {
	Dark bool

	// Bg is the window behind everything.
	Bg ui.Color
	// Surface is a card, a row, a field.
	Surface ui.Color
	// Raised is a surface that has lifted: a chosen option, a menu.
	Raised ui.Color
	// Well is a fill sunk into a Surface: a track, an empty cell, a chip.
	// It has to differ from Surface in both appearances, or the thing it
	// fills disappears: white on white says nothing.
	Well ui.Color

	// Border is the hairline that separates, at rest.
	Border ui.Color
	// BorderStrong is the hairline of something chosen or focused.
	BorderStrong ui.Color

	// Text is the primary reading colour.
	Text ui.Color
	// Muted is a secondary line.
	Muted ui.Color
	// Faint is a hint, a number, a path that is spent.
	Faint ui.Color

	// Ink is the solid of a primary button, the wrong way round from the
	// page: white on black, black on white.
	Ink ui.Color
	// InkText sits on Ink.
	InkText ui.Color

	Success     ui.Color
	SuccessTint ui.Color
	Error       ui.Color
	ErrorTint   ui.Color
	Warm        ui.Color
	WarmTint    ui.Color
}

// Dark is the dark appearance: true black, so the window dissolves into an
// OLED display and the content floats.
func Dark() Palette {
	return Palette{
		Dark:         true,
		Bg:           ui.RGB(0, 0, 0),
		Surface:      ui.RGB(12, 12, 13),
		Raised:       ui.RGB(23, 23, 25),
		Well:         ui.RGB(23, 23, 25),
		Border:       ui.RGBA(255, 255, 255, 0.09),
		BorderStrong: ui.RGBA(255, 255, 255, 0.22),
		Text:         ui.RGB(245, 245, 247),
		Muted:        ui.RGB(158, 158, 165),
		Faint:        ui.RGB(94, 94, 100),
		Ink:          ui.RGB(242, 242, 244),
		InkText:      ui.RGB(10, 10, 11),
		Success:      ui.RGB(48, 209, 88),
		SuccessTint:  ui.RGBA(48, 209, 88, 0.14),
		Error:        ui.RGB(255, 92, 92),
		ErrorTint:    ui.RGBA(255, 92, 92, 0.14),
		Warm:         ui.RGB(255, 159, 10),
		WarmTint:     ui.RGBA(255, 159, 10, 0.14),
	}
}

// Light is the light appearance: a warm grey page with white cards, which
// keeps a white surface meaningful instead of invisible.
func Light() Palette {
	return Palette{
		Dark:         false,
		Bg:           ui.RGB(244, 244, 246),
		Surface:      ui.RGB(255, 255, 255),
		Raised:       ui.RGB(255, 255, 255),
		Well:         ui.RGB(239, 239, 242),
		Border:       ui.RGBA(0, 0, 0, 0.08),
		BorderStrong: ui.RGBA(0, 0, 0, 0.28),
		Text:         ui.RGB(24, 24, 27),
		Muted:        ui.RGB(110, 110, 115),
		Faint:        ui.RGB(158, 158, 163),
		Ink:          ui.RGB(24, 24, 27),
		InkText:      ui.RGB(255, 255, 255),
		Success:      ui.RGB(29, 141, 71),
		SuccessTint:  ui.RGBA(29, 141, 71, 0.10),
		Error:        ui.RGB(200, 40, 45),
		ErrorTint:    ui.RGBA(200, 40, 45, 0.10),
		Warm:         ui.RGB(180, 105, 10),
		WarmTint:     ui.RGBA(180, 105, 10, 0.10),
	}
}

// Stage colours are the one place the interface spends colour on state.
// They are fixed for good: 待加固 is warm, 初识 blue, 熟练 green and 稳固
// violet, in both appearances. Reusing the same four everywhere a word's
// stage is shown is what makes the colours readable without a legend.
var (
	stageLight = [4]ui.Color{
		ui.RGB(191, 76, 36),
		ui.RGB(33, 96, 200),
		ui.RGB(28, 128, 68),
		ui.RGB(109, 64, 191),
	}
	stageDark = [4]ui.Color{
		ui.RGB(255, 138, 92),
		ui.RGB(106, 165, 255),
		ui.RGB(74, 222, 128),
		ui.RGB(183, 156, 255),
	}
)

// StageColor is the fixed colour of a stage: 0 待加固, 1 初识, 2 熟练,
// 3 稳固.
func StageColor(dark bool, stage int) ui.Color {
	s := min(max(stage, 0), 3)
	if dark {
		return stageDark[s]
	}
	return stageLight[s]
}

// StageTint is the same colour at the weight of a background.
func StageTint(dark bool, stage int) ui.Color {
	c := StageColor(dark, stage)
	if dark {
		return ui.RGBA(c.R, c.G, c.B, 0.16)
	}
	return ui.RGBA(c.R, c.G, c.B, 0.11)
}

// For returns the palette of an appearance.
func For(dark bool) Palette {
	if dark {
		return Dark()
	}
	return Light()
}

// Theme maps a palette onto the theme MyGo's own widgets draw with, so a
// field, a slider and a switch match the cards around them instead of
// bringing a second design language into the window.
func (p Palette) Theme() *ui.Theme {
	hover := p.Raised
	return &ui.Theme{
		Dark:            p.Dark,
		Background:      p.Bg,
		Surface:         p.Surface,
		SurfaceHover:    hover,
		SurfacePressed:  hover,
		Border:          p.Border,
		Text:            p.Text,
		TextMuted:       p.Muted,
		Accent:          p.Ink,
		AccentHover:     p.Text,
		AccentPressed:   p.Text,
		AccentText:      p.InkText,
		Danger:          p.Error,
		Warning:         p.Warm,
		Success:         p.Success,
		Selection:       p.SuccessTint,
		Focus:           p.Text,
		FocusRingWidth:  2,
		FocusRingOffset: 3,
		Scrollbar:       p.Faint,
		ScrollbarWidth:  6,
		Radius:          12,
		Spacing:         4,
		FontSize:        15,
		// A tip that waits less than half a second still reads as a
		// deliberate rest rather than a jitter, and the words under a
		// sentence are meant to be looked up while reading it.
		TooltipDelay: 420 * time.Millisecond,
	}
}

// The type scale. Sizes are in points; the tracking and the leading change
// with the size, as they must: large text set with the same letter spacing
// as body text reads as if it were falling apart, and tight leading on body
// copy makes a paragraph breathe like a headline.
const (
	SizeDisplay  = 44.0
	SizeTitle    = 30.0
	SizeHeadline = 22.0
	SizeBody     = 17.0
	SizeCallout  = 15.0
	SizeCaption  = 13.0
	SizeMicro    = 11.0
)

// Tracking is the letter spacing for a size, in points.
func Tracking(size float32) float32 {
	switch {
	case size >= 40:
		return -1.4
	case size >= 28:
		return -0.8
	case size >= 20:
		return -0.3
	case size <= 11:
		return 0.2
	default:
		return 0
	}
}

// Leading is the line height for a size, as a multiple.
func Leading(size float32) float32 {
	switch {
	case size >= 40:
		return 1.06
	case size >= 28:
		return 1.12
	case size >= 20:
		return 1.24
	default:
		return 1.45
	}
}

// Radii. One scale, used everywhere, so corners sit on the same curve.
const (
	RadiusChip   = 8.0
	RadiusField  = 12.0
	RadiusCard   = 18.0
	RadiusPanel  = 24.0
	RadiusCircle = 999.0
)

// Spacing is the 4-point grid. Every gap in the app is a multiple of it.
const Unit = 4.0

// Motion. Apple's table, translated: a reposition settles critically
// damped; a thing that was thrown may overshoot a little, because the hand
// that threw it expects it to; and a cross-fade between two states of the
// same screen stays short enough to feel like a change of mind rather than
// a journey.
var (
	// Settle moves something from one place to another. No overshoot:
	// travel is not a throw.
	Settle = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond}}
	// Snap is for the small, immediate confirmations: a pressed tile, a
	// chip landing in the sentence, a check drawn in.
	Snap = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.08}}
	// Thrown is for motion that follows the pointer or a decisive tap,
	// where a little rebound is the point.
	Thrown = ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.22}}
	// Cross fades one screen into another.
	Cross = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	// Instant is for what must not look animated at all.
	Instant = ui.Animation{Duration: 1 * time.Millisecond, Ease: ui.Linear}
)

// Enter moves an element in from a pose the first time it is built.
//
// MyGo shows a new element at its first pose, so coming in from off a few
// points takes two builds: pose it away, ask for the next frame, and pose
// it home in that one. This is the helper that hides that from every page.
func Enter(c *ui.Context, e ui.Element, key string, from ui.Pose, a ui.Animation) {
	if still {
		return
	}
	entered := ui.Local(e, key, func() bool { return false })
	p := ui.Pose{}
	if !*entered {
		p, *entered = from, true
		c.Invalidate()
	}
	e.AnimatePose(p, a)
}

// still suppresses every entrance, for a still capture. A screenshot only
// sees the frames the window happened to draw, so an entrance caught halfway
// looks like a bug that is not there; a capture asks for the settled state
// instead. Nothing sets it in a normal run.
var still bool

// SetStill turns entrances off, or back on.
func SetStill(v bool) { still = v }

// Still reports whether entrances are off.
func Still() bool { return still }

// RiseIn is the standard entrance: a little up, a little in.
func RiseIn(c *ui.Context, e ui.Element) {
	Enter(c, e, "rise", ui.Pose{Y: 10, Fade: 1}, Settle)
}

// Star is a check mark, drawn rather than typed so it can be trimmed in.
// The path is in a 24-unit box scaled to size.
func Star(size float32) *ui.Path {
	s := size / 24
	var p ui.Path
	p.MoveTo(4*s, 12.5*s)
	p.LineTo(9.5*s, 18*s)
	p.LineTo(20*s, 6*s)
	return &p
}
