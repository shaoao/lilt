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
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// Palette is the colour set of one appearance.
type Palette struct {
	Dark bool

	// Festive marks the Christmas theme. It is the one appearance with its
	// own decoration, so the parts of the view that draw garlands, snow and
	// warm hairlines ask this rather than comparing a name.
	Festive bool

	// Sketch marks the hand-drawn theme: an off-white page, ink lines and
	// pencil doodles. The view asks this for wobbly borders, hand-set
	// headings and the paper ornaments rather than comparing a name.
	Sketch bool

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

	// The three colours the Christmas theme is built on: pine for the
	// evergreen, berry for the fruit, gold for the lights and the thread
	// that lines every card. They are set only by Christmas; the other
	// appearances leave them zero, and nothing that is not festive reads
	// them.
	Pine      ui.Color
	PineTint  ui.Color
	Berry     ui.Color
	BerryTint ui.Color
	Gold      ui.Color
	GoldTint  ui.Color
	// Snow is the colour a flake is drawn in: a cool grey-green on paper,
	// a warm white at night.
	Snow ui.Color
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

// Christmas is the festival appearance. By day it is a warm paper page with
// pine ink and a pine accent; after dark it is an evergreen night lit by
// gold. The accent is fixed — pine in daylight, gold at night — because the
// theme's one job is to feel like the season, and the learner's usual accent
// would break the set. Everything else keeps the discipline of the other two
// appearances: colour still means right, wrong and a streak, and no more.
func Christmas(dark bool) Palette {
	if dark {
		return Palette{
			Dark:    true,
			Festive: true,
			// A cool near-black night rather than a green-black one: the
			// page is the sky, and the pine, berry and gold are the lights
			// hanging in it. A green ground made the whole window feel like
			// one shade of evergreen.
			Bg:           ui.RGB(8, 10, 13),
			Surface:      ui.RGB(15, 18, 22),
			Raised:       ui.RGB(24, 28, 33),
			Well:         ui.RGB(20, 24, 28),
			Border:       ui.RGBA(226, 232, 238, 0.08),
			BorderStrong: ui.RGBA(226, 232, 238, 0.26),
			Text:         ui.RGB(242, 239, 232),
			Muted:        ui.RGB(160, 167, 172),
			Faint:        ui.RGB(112, 119, 125),
			Ink:          ui.RGB(236, 229, 213),
			InkText:      ui.RGB(17, 20, 24),
			Accent:       ui.RGB(230, 201, 130),
			AccentText:   ui.RGB(30, 24, 10),
			Success:      ui.RGB(110, 214, 150),
			SuccessTint:  ui.RGBA(110, 214, 150, 0.14),
			Error:        ui.RGB(240, 138, 143),
			ErrorTint:    ui.RGBA(240, 138, 143, 0.14),
			Warm:         ui.RGB(230, 201, 130),
			WarmTint:     ui.RGBA(230, 201, 130, 0.14),
			Pine:         ui.RGB(127, 209, 168),
			PineTint:     ui.RGBA(127, 209, 168, 0.14),
			Berry:        ui.RGB(240, 138, 143),
			BerryTint:    ui.RGBA(240, 138, 143, 0.14),
			Gold:         ui.RGB(230, 201, 130),
			GoldTint:     ui.RGBA(230, 201, 130, 0.16),
			Snow:         ui.RGB(238, 242, 246),
		}
	}
	return Palette{
		Festive:      true,
		Bg:           ui.RGB(247, 243, 235),
		Surface:      ui.RGB(255, 253, 248),
		Raised:       ui.RGB(255, 255, 255),
		Well:         ui.RGB(241, 235, 225),
		Border:       ui.RGBA(74, 58, 34, 0.10),
		BorderStrong: ui.RGBA(31, 77, 58, 0.32),
		Text:         ui.RGB(29, 39, 32),
		Muted:        ui.RGB(95, 107, 96),
		Faint:        ui.RGB(138, 146, 135),
		Ink:          ui.RGB(30, 77, 58),
		InkText:      ui.RGB(251, 248, 240),
		Accent:       ui.RGB(31, 105, 74),
		AccentText:   ui.RGB(252, 250, 243),
		Success:      ui.RGB(24, 148, 95),
		SuccessTint:  ui.RGBA(24, 148, 95, 0.12),
		Error:        ui.RGB(190, 58, 68),
		ErrorTint:    ui.RGBA(190, 58, 68, 0.12),
		Warm:         ui.RGB(176, 128, 40),
		WarmTint:     ui.RGBA(176, 128, 40, 0.14),
		Pine:         ui.RGB(31, 105, 74),
		PineTint:     ui.RGBA(31, 105, 74, 0.10),
		Berry:        ui.RGB(190, 58, 68),
		BerryTint:    ui.RGBA(190, 58, 68, 0.12),
		Gold:         ui.RGB(190, 143, 54),
		GoldTint:     ui.RGBA(190, 143, 54, 0.18),
		Snow:         ui.RGB(110, 132, 116),
	}
}

// Sketch is the hand-drawn appearance: an off-white paper page with ink
// lines, a warm terracotta accent and flat, muted fills chosen to sit
// beside the charcoal without competing with the three feedback colours.
// The palette is the one part of the theme that does not change; the rest
// of the look is drawn wherever the view asks for tk.Sketch.
func Sketch() Palette {
	return Palette{
		Sketch:       true,
		Bg:           ui.RGB(250, 245, 235),
		Surface:      ui.RGB(255, 252, 245),
		Raised:       ui.RGB(255, 255, 250),
		Well:         ui.RGB(241, 233, 217),
		Border:       ui.RGBA(43, 43, 43, 0.16),
		BorderStrong: ui.RGBA(43, 43, 43, 0.52),
		Text:         ui.RGB(43, 43, 43),
		Muted:        ui.RGB(112, 100, 86),
		Faint:        ui.RGB(154, 142, 126),
		Ink:          ui.RGB(45, 43, 40),
		InkText:      ui.RGB(252, 247, 238),
		Accent:       ui.RGB(226, 108, 70),
		AccentText:   ui.RGB(255, 250, 244),
		Success:      ui.RGB(74, 138, 96),
		SuccessTint:  ui.RGBA(123, 160, 91, 0.16),
		Error:        ui.RGB(194, 72, 62),
		ErrorTint:    ui.RGBA(194, 72, 62, 0.13),
		Warm:         ui.RGB(201, 138, 46),
		WarmTint:     ui.RGBA(242, 193, 78, 0.20),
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
	focus, selection := p.Text, p.SuccessTint
	if p.Festive {
		// A field's focus ring and its selected text take the season's gold,
		// so the controls MyGo draws belong to the same theme as the cards.
		focus, selection = p.Gold, p.GoldTint
	}
	if p.Sketch {
		focus, selection = p.Accent, p.WarmTint
	}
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
		Selection:       selection,
		Focus:           focus,
		FocusRingWidth:  2,
		FocusRingOffset: 3,
		Scrollbar:       p.Faint,
		ScrollbarWidth:  4,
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
	// Spring is the house spring for content that arrives or changes state:
	// critically damped with a touch of give, used through AnimateTo on
	// transform and opacity so the compositor runs it.
	Spring = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.10}}
	// SpringPop is for a number or a card that should land with a visible nod.
	SpringPop = ui.Animation{Spring: ui.SpringOptions{Duration: 440 * time.Millisecond, Bounce: 0.26}}
	// SpringSheet is for a sheet or a panel arriving from below.
	SpringSheet = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.04}}
	// Instant is for what must not look animated at all.
	Instant = ui.Animation{Duration: 1 * time.Millisecond, Ease: ui.Linear}
)

// Enter moves an element in from a pose the first time it is built.
//
// An entrance belongs to the element it is drawn on, not to the app: the
// moment it started is kept in the element's own state, so it lasts as long
// as the element does and is forgotten when the element leaves. A clock kept
// in a map keyed by a shared name would be reset whenever the window went
// quiet and a later event drew a frame, and every page would fade in again
// on a scroll.
func Enter(c *ui.Context, e ui.Element, key string, from ui.Pose, a ui.Animation) {
	if still {
		return
	}
	started := ui.Local(e, "enter·"+key, func() time.Time { return time.Now() })
	if started == nil {
		// An element with no node keeps no state, so it is simply shown at
		// rest rather than blinking through an entrance it cannot finish.
		return
	}
	t := float32(time.Since(*started)) / float32(duration(a))
	if t >= 1 {
		// Home: an element that stays put costs nothing, which is what a
		// page of cards needs on every frame after the page has arrived.
		return
	}
	c.Invalidate()
	t = max(0, t)
	ease := 1 - (1-t)*(1-t)*(1-t)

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

// SpringIn is how far a physical spring has travelled at now, starting from
// 0 and resting at 1. Response is roughly how long it takes to settle, in
// seconds, and damping is Apple's damping ratio: 1 is critically damped with
// no overshoot, 0.8 lets a sheet or flick overshoot a little. A value above 1
// is the spring passing its target; callers clamp opacity themselves.
func SpringIn(started time.Time, response, damping float32) float32 {
	if started.IsZero() {
		return 1
	}
	if response <= 0 {
		response = 0.34
	}
	t := float32(time.Since(started).Seconds())
	return springAt(t, response, damping)
}

// springAt evaluates the closed form of a spring at t seconds. It is an
// analytic curve rather than an integration: the same value at the same
// moment on every frame, however many frames were skipped.
func springAt(t, response, damping float32) float32 {
	if t <= 0 {
		return 0
	}
	if damping <= 0 {
		damping = 0.001
	}
	omega := 2 * math.Pi / float64(response)
	zeta := float64(damping)
	if zeta >= 1 {
		x := 1 - (1+omega*float64(t))*math.Exp(-omega*float64(t))
		return float32(x)
	}
	wd := omega * math.Sqrt(1-zeta*zeta)
	x := 1 - math.Exp(-zeta*omega*float64(t))*(math.Cos(wd*float64(t))+zeta*omega/wd*math.Sin(wd*float64(t)))
	return float32(x)
}

// SettledSpring reports whether the spring started at started has come to
// rest close enough that a frame need not be requested for it.
func SettledSpring(started time.Time, response, damping float32) bool {
	if started.IsZero() {
		return true
	}
	return time.Since(started) > time.Duration(response*float32(time.Second))*3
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

// TargetRetention is the recall probability the schedule aims for, mirrored
// from the learning model so a chart can draw its goal line without the
// design package importing the scheduler.
const TargetRetention = 0.90

// TargetRetentionPct is TargetRetention as a whole percent.
func TargetRetentionPct() int { return int(math.Round(TargetRetention * 100)) }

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
