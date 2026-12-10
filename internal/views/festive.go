package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The Christmas theme's decoration lives here: a hand-drawn string of lights
// along the title bar, a little snow across the window, and one large flake
// turning in the corner. Everything is drawn by hand as SVG, in the three
// colours the palette is built on, and everything is quiet enough to live
// above the page without asking to be looked at — no banner, no greeting, no
// confetti.
//
// The layer runs at sixty frames a second. Snow that arrives in steps is the
// one thing that gives a decoration away, and the whole layer is cheap: a
// handful of cached SVG images moved by transforms, and the wire as short
// rotated bars. The request is made in shell, once, rather than by each
// flake.

// festiveFlake is a six-armed flake: one arm group, repeated on the hour.
// It is stroked in currentColor, so a flake can be grey-green on paper and
// warm white at night without a second asset.
var festiveFlake = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
<g><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<g transform="rotate(60 24 24)"><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<g transform="rotate(120 24 24)"><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<g transform="rotate(180 24 24)"><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<g transform="rotate(240 24 24)"><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<g transform="rotate(300 24 24)"><path d="M24 24V3.6"/><path d="M24 12 18.7 7M24 12l5.3-5"/><path d="M24 19.4 20.1 15.8M24 19.4l3.9-3.6"/></g>
<circle cx="24" cy="24" r="1.6" fill="currentColor" stroke="none"/>
</svg>`))

// festiveBulb is one light on the string: a gold cap, a glass teardrop in
// the light's own colour, and one white glint. The glint is fixed, because
// a highlight is the same highlight whatever colour the glass is.
var festiveBulb = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 20">
<path d="M4.7 1.6h2.6v1c0 .55.22.95.66 1.32a4.3 4.3 0 1 1-3.92 0c.44-.37.66-.77.66-1.32z" fill="currentColor"/>
<rect x="4.4" y="0" width="3.2" height="2.4" rx="0.9" fill="#C9A227"/>
<ellipse cx="5.3" cy="8.4" rx="1" ry="1.7" fill="#FFFFFF" opacity="0.45"/>
</svg>`))

// festiveBell is the other ornament on the string: a little hand-shaped bell
// with a brass cap, a dark clapper and one drawn glint. It swings a few
// degrees out of phase with its neighbours.
var festiveBell = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">
<path d="M8 2.1c2.9 0 4.7 2.1 4.7 5 0 2 .4 3.2 1.2 4 .3.3.1.9-.4.9H2.5c-.5 0-.7-.6-.4-.9.8-.8 1.2-2 1.2-4 0-2.9 1.8-5 4.7-5z" fill="currentColor"/>
<rect x="6.5" y="0.3" width="3" height="1.9" rx="0.95" fill="#C9A227"/>
<circle cx="8" cy="13.5" r="1.25" fill="#A87F24"/>
<path d="M5.7 6.2c.2-1.6 1.4-2.7 3-2.9" stroke="#FFFFFF" stroke-opacity="0.38" stroke-width="0.7" fill="none" stroke-linecap="round"/>
</svg>`))

// festiveHat is a small Santa hat for the corner of a button: crimson felt
// bent to one side, a cream fur band, and a pompom that overhangs the tip.
// It is drawn in its own colours so it reads at fifteen points.
var festiveHat = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 18">
<path d="M3.6 14.4C3.9 8.6 8.1 4 13.6 3.2c2.7-.4 4.9 1 5.6 3 .6 1.8-.4 3.6-2 4.2-1.7.6-3.5-.3-4.2-1.9-.6 2.2-.8 4.5-.4 6.1z" fill="#B23A44"/>
<path d="M10.6 5.2c-.8 2.5-1 5.2-.7 7.7" stroke="#8B2A33" stroke-width="0.7" stroke-opacity="0.5" fill="none" stroke-linecap="round"/>
<path d="M6.2 10c.6-1.9 1.9-3.4 3.6-4.2" stroke="#D26069" stroke-width="0.7" stroke-opacity="0.65" fill="none" stroke-linecap="round"/>
<rect x="1.6" y="13.1" width="16.2" height="3.7" rx="1.85" fill="#FAF6EA"/>
<path d="M2.4 15.9h14.6" stroke="#E7DECC" stroke-width="0.7" stroke-linecap="round"/>
<circle cx="18.6" cy="4.6" r="2" fill="#FAF6EA"/>
</svg>`))

// festiveGlow is the soft halo around a light: a radial wash of the same
// colour, at its strongest in the middle and gone at the rim.
var festiveGlow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
<defs><radialGradient id="g"><stop offset="0" stop-color="currentColor" stop-opacity="0.6"/><stop offset="0.55" stop-color="currentColor" stop-opacity="0.18"/><stop offset="1" stop-color="currentColor" stop-opacity="0"/></radialGradient></defs>
<circle cx="12" cy="12" r="12" fill="url(#g)"/>
</svg>`))

// festiveStart is the clock the decoration moves on. A still capture reads
// zero, so a screenshot always shows the same quiet frame instead of
// whatever moment the window happened to draw.
var festiveStart = time.Now()

// festiveSeconds is how far the decoration has moved.
func festiveSeconds() float64 {
	if design.Still() {
		return 0
	}
	return time.Since(festiveStart).Seconds()
}

// festiveNoise is a stable pseudo-random number in [0, 1) for one flake or
// one stretch of wire. Nothing here is random per frame: a flake keeps its
// lane for the whole session and the wire keeps its wobble, which is what
// makes the string look drawn rather than measured.
func festiveNoise(seed float64) float64 {
	x := math.Sin(seed*12.9898+4.1414) * 43758.5453
	return x - math.Floor(x)
}

// festiveWave is the sag of the string at x, from 0 at one end to 1 at the
// other: three shallow swags, plus a small uneven ripple so no two arcs look
// copied from the same template.
func festiveWave(x float64) float64 {
	return math.Sin(x*math.Pi*3)*5.2 + math.Sin(x*math.Pi*7+0.9)*0.9
}

// festiveHash is a stable little sum for choosing a corner. The same button
// always wears its ornament the same way, and neighbouring buttons do not
// all lean the same direction.
func festiveHash(s string) int {
	sum := 0
	for _, r := range s {
		sum += int(r)
	}
	return sum
}

// festiveHatAt pins the hat inside one top corner of a button, sized from
// the button's own height: a tall call to action gets a fuller hat, a short
// secondary one a smaller. The corner and the tip are chosen from the key,
// so a row of buttons looks dressed rather than stamped.
func festiveHatAt(c *ui.Context, height float32, key string, hovered bool) {
	h := height * 0.30
	if h > 16 {
		h = 16
	}
	if h < 11 {
		h = 11
	}
	// A small, stable variation on top of the height: two buttons of the
	// same size still wear hats that are not photocopies of each other.
	h *= float32(0.92 + 0.18*festiveNoise(float64(festiveHash(key))*1.37))
	right := festiveHash(key)%2 == 0
	tilt := float32(13)
	if right {
		tilt = -13
	}
	if hovered {
		// The hat tips a little further out of the corner, not across it.
		tilt *= 1.35
	}
	hat := ui.Image(c, festiveHat).Size(h*4/3, h).IgnoreInput(true)
	hat.Absolute().Top(2)
	if right {
		hat.Right(5)
	} else {
		hat.Left(5)
	}
	hat.Rotate(hat.AnimateTo("hat", tilt, design.Snap))
}

// festiveBellAt is the same idea for a button that gets a bell instead of a
// hat: one small brass bell in a top corner, swinging on its own.
func festiveBellAt(c *ui.Context, tk design.Palette, height float32, key string) {
	s := height * 0.27
	if s > 14 {
		s = 14
	}
	if s < 10 {
		s = 10
	}
	right := festiveHash(key)%2 == 0
	bell := ui.Image(c, festiveBell).Size(s, s).TextColor(tk.Gold).IgnoreInput(true)
	bell.Absolute().Top(3)
	if right {
		bell.Right(5)
	} else {
		bell.Left(5)
	}
	bell.Rotate(float32(8 * math.Sin(festiveSeconds()*2.4)))
}

// festiveGarland hangs a hand-drawn string of lights along the bottom edge of
// the title bar: a gold wire that sags in three uneven swags, and bulbs and
// bells hanging from it on short threads, swaying out of phase. It is drawn
// before the bar and the page, so the controls sit over it and the ornaments
// only dip a few points into the page.
func festiveGarland(c *ui.Context, tk design.Palette, height float32) {
	winW, _ := c.Size()
	baseY := height - 7
	left := float32(30)
	span := winW - left*2
	lay := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(height).IgnoreInput(true)
	lay.Children(func() {
		// The wire is short bars turned along the curve rather than one long
		// straight line: at this thickness the eye reads a drawn line, and
		// each stretch can carry its own wobble of thickness and opacity.
		const segs = 26
		for i := 0; i < segs; i++ {
			x1 := float32(i) / segs
			x2 := float32(i+1) / segs
			p1x := left + span*x1
			p1y := baseY + float32(festiveWave(float64(x1)))
			p2x := left + span*x2
			p2y := baseY + float32(festiveWave(float64(x2)))
			dx, dy := p2x-p1x, p2y-p1y
			length := float32(math.Hypot(float64(dx), float64(dy)))
			angle := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
			alpha := float32(0.20 + 0.10*festiveNoise(float64(i)*2.7))
			ui.Box(c).Width(length + 1).Height(1.2).Radius(0.6).
				Absolute().Left((p1x+p2x)/2 - length/2).Top((p1y+p2y)/2 - 0.6).
				Background(withAlpha(tk.Gold, alpha)).Rotate(angle)
		}

		colours := [3]ui.Color{tk.Pine, tk.Gold, tk.Berry}
		n := int(span / 66)
		if n < 7 {
			n = 7
		}
		if n > 16 {
			n = 16
		}
		t := festiveSeconds()
		for i := 0; i < n; i++ {
			xn := (float64(i) + 0.5) / float64(n)
			x := left + span*float32(xn)
			y := baseY + float32(festiveWave(xn))
			col := colours[i%3]
			k := float32(0.5 + 0.5*math.Sin(t*1.35+float64(i)*0.85))
			sway := float32(math.Sin(t*(0.9+0.12*float64(i%4))+float64(i)*0.7) * 5)
			ui.Box(c).Width(1).Height(4).Absolute().Left(x - 0.5).Top(y).
				Background(withAlpha(tk.Gold, 0.5))
			ui.Image(c, festiveGlow).Size(26, 26).Absolute().Left(x - 13).Top(y + 3).
				TextColor(col).Opacity(0.11 + 0.17*k)
			if i%4 == 2 {
				ui.Image(c, festiveBell).Size(15, 15).Absolute().Left(x - 7.5).Top(y + 6).
					TextColor(col).Opacity(0.82 + 0.18*k).Rotate(sway)
			} else {
				ui.Image(c, festiveBulb).Size(10, 16).Absolute().Left(x - 5).Top(y + 5).
					TextColor(col).Opacity(0.82 + 0.18*k).Rotate(sway * 0.6)
			}
		}
	})
}

// festiveSnow is the whole-window layer: a slow fall of flakes and one large
// flake half out of the bottom-right corner, turning a little as it goes.
// The flakes are small and faint on purpose — they read as weather in the
// room, not as content on the page.
func festiveSnow(c *ui.Context, tk design.Palette) {
	winW, winH := c.Size()
	t := festiveSeconds()
	lay := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).IgnoreInput(true)
	lay.Children(func() {
		turn := float32(22)
		if !design.Still() {
			turn = float32(18 + 10*math.Sin(t/14))
		}
		opacity := float32(0.055)
		if tk.Dark {
			opacity = 0.07
		}
		ui.Image(c, festiveFlake).Size(220, 220).
			Absolute().Left(winW - 176).Top(winH - 186).
			TextColor(tk.Snow).Opacity(opacity).Rotate(turn)

		const flakes = 24
		for i := 0; i < flakes; i++ {
			seed := float64(i) + 1
			size := float32(6 + 6*festiveNoise(seed*3.17))
			period := 13 + 9*festiveNoise(seed*7.73)
			phase := festiveNoise(seed * 13.37)
			fall := t/period + phase
			fall -= math.Floor(fall)
			y := float32(-24 + (float64(winH)+48)*fall)
			base := 12 + festiveNoise(seed*5.51)*(float64(winW)-24)
			sway := math.Sin(t*(0.5+0.45*festiveNoise(seed*9.91))+phase*6.283) *
				(9 + 20*festiveNoise(seed*4.41))
			op := 0.16 + 0.22*festiveNoise(seed*11.13)
			if tk.Dark {
				op += 0.05
			}
			spin := float32(t*14 + 180*festiveNoise(seed*2.23))
			ui.Image(c, festiveFlake).Size(size, size).
				Absolute().Left(float32(base + sway)).Top(y).
				TextColor(tk.Snow).Opacity(float32(op)).Rotate(spin)
		}
	})
}

// festiveFrame asks for the decoration's next frame. It is only called while
// the festival look is on, and never for a still capture. Sixteen
// milliseconds keeps the snow and the swinging ornaments at the window's own
// rate instead of stepping between frames.
func festiveFrame(c *ui.Context) {
	if design.Still() {
		return
	}
	c.After(16 * time.Millisecond)
}
