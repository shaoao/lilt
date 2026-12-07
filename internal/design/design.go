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
	"strconv"
	"sync"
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

	// Accent is the colour of the primary controls and every progress
	// line. Ink is the neutral default; a chosen accent warms the whole
	// interface without recolouring anything that carries meaning.
	Accent     ui.Color
	AccentText ui.Color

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
		Faint:        ui.RGB(112, 112, 118),
		Ink:          ui.RGB(242, 242, 244),
		InkText:      ui.RGB(10, 10, 11),
		Accent:       ui.RGB(242, 242, 244),
		AccentText:   ui.RGB(10, 10, 11),
		Success:      ui.RGB(59, 227, 143),
		SuccessTint:  ui.RGBA(59, 227, 143, 0.14),
		Error:        ui.RGB(255, 107, 107),
		ErrorTint:    ui.RGBA(255, 107, 107, 0.14),
		Warm:         ui.RGB(255, 184, 77),
		WarmTint:     ui.RGBA(255, 184, 77, 0.14),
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
		Faint:        ui.RGB(140, 140, 146),
		Ink:          ui.RGB(24, 24, 27),
		InkText:      ui.RGB(255, 255, 255),
		Accent:       ui.RGB(24, 24, 27),
		AccentText:   ui.RGB(255, 255, 255),
		Success:      ui.RGB(15, 185, 129),
		SuccessTint:  ui.RGBA(15, 185, 129, 0.10),
		Error:        ui.RGB(240, 68, 56),
		ErrorTint:    ui.RGBA(240, 68, 56, 0.10),
		Warm:         ui.RGB(245, 165, 36),
		WarmTint:     ui.RGBA(245, 165, 36, 0.12),
	}
}

// Stage colours are the one place the interface spends colour on state.
// They are fixed for good: 待加固 is warm, 初识 blue, 熟练 green and 稳固
// violet, in both appearances. Reusing the same four everywhere a word's
// stage is shown is what makes the colours readable without a legend.
var (
	stageLight = [4]ui.Color{
		ui.RGB(232, 94, 58),
		ui.RGB(47, 107, 255),
		ui.RGB(0, 196, 106),
		ui.RGB(139, 92, 246),
	}
	stageDark = [4]ui.Color{
		ui.RGB(255, 138, 92),
		ui.RGB(110, 156, 255),
		ui.RGB(59, 227, 143),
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

// Accent is one named emphasis colour. The six fixed ones are picked to sit
// beside the four stage colours without competing with them: none is the
// same hue as a stage, and all are quiet enough to fill a button.
type Accent struct {
	Key   string
	Name  string
	Light ui.Color
	Dark  ui.Color
}

// Accents are the fixed choices the settings page shows first.
var Accents = []Accent{
	{Key: "ink", Name: "墨黑", Light: ui.RGB(24, 24, 27), Dark: ui.RGB(242, 242, 244)},
	{Key: "klein", Name: "克莱因蓝", Light: ui.RGB(47, 91, 255), Dark: ui.RGB(110, 156, 255)},
	{Key: "jade", Name: "翡翠绿", Light: ui.RGB(0, 178, 107), Dark: ui.RGB(59, 227, 143)},
	{Key: "coral", Name: "珊瑚橘", Light: ui.RGB(255, 90, 78), Dark: ui.RGB(255, 138, 128)},
	{Key: "amber", Name: "琥珀金", Light: ui.RGB(214, 145, 10), Dark: ui.RGB(255, 196, 75)},
	{Key: "violet", Name: "鸢尾紫", Light: ui.RGB(123, 97, 255), Dark: ui.RGB(179, 162, 255)},
	{Key: "ocean", Name: "湖水青", Light: ui.RGB(8, 145, 178), Dark: ui.RGB(56, 208, 238)},
}

// PaletteChoices is the small custom palette: hues that stay legible as a
// button fill in both appearances.
var PaletteChoices = []string{
	"#1F6FEB", "#2F5BFF", "#5B8CFF",
	"#0FB981", "#00B27A", "#3DDC97",
	"#E8590C", "#FF7A45", "#F5A524",
	"#7B61FF", "#B15CFF", "#E64980",
	"#0E7490", "#0891B2", "#22B8CF",
	"#5C6B7A", "#8A94A6", "#C2410C",
}

// WithAccent returns the palette with its accent set. An unknown key falls
// back to the neutral ink, so a settings file that names a colour this build
// no longer has still opens.
func WithAccent(p Palette, key string) Palette {
	apply := func(c ui.Color) Palette {
		p.Accent, p.AccentText = c, onColor(c)
		return p
	}
	if key == "" || key == "ink" {
		p.Accent, p.AccentText = p.Ink, p.InkText
		return p
	}
	for _, a := range Accents {
		if a.Key == key {
			if p.Dark {
				return apply(a.Dark)
			}
			return apply(a.Light)
		}
	}
	if c, ok := ParseColor(key); ok {
		return apply(c)
	}
	p.Accent, p.AccentText = p.Ink, p.InkText
	return p
}

// ParseColor reads a #rrggbb or #rgb value.
func ParseColor(s string) (ui.Color, bool) {
	if len(s) != 7 && len(s) != 4 {
		return ui.Color{}, false
	}
	if s[0] != '#' {
		return ui.Color{}, false
	}
	for _, r := range s[1:] {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F') {
			return ui.Color{}, false
		}
	}
	return ui.Hex(s), true
}

// onColor is black or white, whichever reads better on a fill.
func onColor(c ui.Color) ui.Color {
	lum := (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
	if lum > 0.62 {
		return ui.RGB(18, 18, 20)
	}
	return ui.RGB(255, 255, 255)
}

// AccentColor is the colour a named accent looks like in an appearance.
func AccentColor(dark bool, key string) (ui.Color, bool) {
	for _, a := range Accents {
		if a.Key == key {
			if dark {
				return a.Dark, true
			}
			return a.Light, true
		}
	}
	return ParseColor(key)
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
		Accent:          p.Accent,
		AccentHover:     p.Accent,
		AccentPressed:   p.Accent,
		AccentText:      p.AccentText,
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
// Enter brings an element in from a pose. It is driven from the clock rather
// than from the element's own state: a view that is rebuilt every frame keeps
// no state of its own, and an entrance kept there never gets a second frame to
// move in — the element simply shows at the pose it was meant to start from.
// A key remembers when its element last appeared, so a panel that closes and
// opens again comes in every time, and one that stays put costs nothing.
func Enter(c *ui.Context, e ui.Element, key string, from ui.Pose, a ui.Animation) {
	if still {
		return
	}
	now := time.Now()
	k, fresh := progress(key, now, duration(a))
	if debugEnter {
		println("enter", key, int(k*1000))
	}
	if k >= 1 {
		// Home: an element that stays put costs nothing, which is what a page
		// of cards needs on every frame after the page has arrived. The one
		// frame that finishes the entrance puts it back at rest.
		if fresh {
			e.Opacity(1)
			e.Translate(0, 0)
			e.Scale(1, 1)
		}
		return
	}
	c.Invalidate()
	ease := 1 - (1-k)*(1-k)*(1-k)

	scale := from.Scale
	if scale == 0 {
		scale = 1
	}
	e.Opacity(1 - from.Fade*(1-ease))
	if from.X != 0 || from.Y != 0 {
		e.Translate(from.X*(1-ease), from.Y*(1-ease))
	}
	if scale != 1 {
		s := scale + (1-scale)*ease
		e.Scale(s, s)
	}
}

// Ease is how far an entrance that began at started has come, eased out: 0
// at the start, 1 once it is home. A panel is moved with it rather than with
// a transform — the layer a window is drawn on does not carry the transforms
// of the elements in it, so the entrance is built from things the layer does
// draw: where the contents sit, and how opaque the surface is.
func Ease(started time.Time) float32 {
	if started.IsZero() {
		return 1
	}
	t := float32(time.Since(started)) / float32(SettleTime)
	if t >= 1 {
		return 1
	}
	if t < 0 {
		return 0
	}
	return 1 - (1-t)*(1-t)*(1-t)
}

// duration is how long an entrance takes: its animation's own, or the
// toolkit's default when it is a spring without one.
func duration(a ui.Animation) time.Duration {
	if a.Duration > 0 {
		return a.Duration
	}
	if a.Spring.Duration > 0 {
		return a.Spring.Duration
	}
	return 340 * time.Millisecond
}

// progress says how far along an entrance is, and remembers that the key
// appeared at this moment. An element missing for longer than a breath starts
// again; one drawn on every frame keeps its place.
func progress(key string, now time.Time, d time.Duration) (float32, bool) {
	const breath = 120 * time.Millisecond
	v, ok := intros.Load(key)
	rec, _ := v.(*intro)
	if !ok || rec == nil || now.Sub(rec.last) > breath {
		rec = &intro{at: now}
		intros.Store(key, rec)
	}
	rec.last = now
	t := float32(now.Sub(rec.at)) / float32(max(time.Millisecond, d))
	if t >= 1 {
		fresh := !rec.done
		rec.done = true
		return 1, fresh
	}
	return max(0, t), false
}

type intro struct {
	at, last time.Time
	done     bool
}

var intros sync.Map

var debugEnter = false

// DebugEntrances prints how far along each entrance is, for a test.
func DebugEntrances(v bool) { debugEnter = v }

// still suppresses every entrance, for a still capture. A screenshot only
// sees the frames the window happened to draw, so an entrance caught halfway
// looks like a bug that is not there; a capture asks for the settled state
// instead. Nothing sets it in a normal run.
var still bool

// SetStill turns entrances off, or back on.
func SetStill(v bool) { still = v }

// Still reports whether entrances are off.
func Still() bool { return still }

// Every panel that opens over a page moves the same way: it comes from a few
// points away, a hair smaller than it will be, and it leaves along that same
// path. The sheet over the page and the card over a word differ in where they
// are anchored, not in how they move, because a window that opens four
// different ways reads as four different windows.
const SheetExit = 180 * time.Millisecond

// SettleTime is how long the standard spring takes to settle.
const SettleTime = 340 * time.Millisecond

var (
	// SheetPose is a sheet's resting place: up from below it, barely
	// smaller, nothing of it showing yet.
	SheetPose = ui.Pose{Y: 14, Scale: 0.97, Fade: 1}
	// CardPose is a card's: down from the word it belongs to, since a card
	// anchored under a word should look like it came out of that word.
	CardPose = ui.Pose{Y: -7, Scale: 0.98, Fade: 1}
)

// SheetEnter brings a sheet in.
func SheetEnter(c *ui.Context, e ui.Element, key string) {
	Enter(c, e, key, SheetPose, Settle)
}

// CardEnter brings an anchored card in.
func CardEnter(c *ui.Context, e ui.Element, key string) {
	Enter(c, e, key, CardPose, Settle)
}

// Leaving sends a sheet back along the path it arrived on. The caller keeps
// the sheet's state for SheetExit after this, or the frames of the retreat
// would have nothing to draw.
func Leaving(e ui.Element, from ui.Pose) {
	if still {
		return
	}
	e.AnimatePose(from, ui.Animation{Duration: SheetExit, Ease: ui.EaseOut})
}

// ExitTransition is the same retreat for an element the compositor removes on
// its own: one copy animating out, rather than a rebuild on every frame.
func ExitTransition(from ui.Pose) ui.ElementTransition {
	return ui.ElementTransition{
		ExitDuration: SheetExit,
		ExitEase:     ui.EaseOut,
		Exit:         &ui.Motion{Y: from.Y, Scale: from.Scale, Opacity: 0},
	}
}

// RiseIn is the standard entrance: a little up, a little in.
func RiseIn(c *ui.Context, e ui.Element) {
	Enter(c, e, "rise", ui.Pose{Y: 10, Fade: 1}, Settle)
}

// PageIn is the entrance of a page under the chrome. Forward comes from the
// right and back from the left, both by a few points: the direction is felt
// as the page arrives rather than watched as a slide.
func PageIn(c *ui.Context, e ui.Element, dir int, page int) {
	p := ui.Pose{Y: 10, Fade: 1}
	switch {
	case dir > 0:
		p = ui.Pose{X: 12, Fade: 1}
	case dir < 0:
		p = ui.Pose{X: -12, Fade: 1}
	}
	Enter(c, e, "page·"+strconv.Itoa(page), p, Settle)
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
