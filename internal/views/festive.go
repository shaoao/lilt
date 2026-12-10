package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The Christmas theme's decoration lives here: a string of lights under the
// title bar, a little snow across the window, and one large flake turning in
// the corner. Everything is drawn by hand as SVG, in the three colours the
// palette is built on, and everything is quiet enough to live above the
// page without asking to be looked at — no banner, no greeting, no confetti.
//
// The layer runs at about twenty frames a second rather than sixty. Snow
// falls slowly and the lights breathe slowly, so a coarser clock is invisible
// and the window stays cheap to draw; the request is made in shell, once,
// rather than by each flake.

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

// festiveNoise is a stable pseudo-random number in [0, 1) for one flake.
// Each flake keeps its own size, speed and lane for the whole session, so
// snow drifts rather than teleports; nothing here is random per frame.
func festiveNoise(seed float64) float64 {
	x := math.Sin(seed*12.9898+4.1414) * 43758.5453
	return x - math.Floor(x)
}

// festiveGarland hangs a string of lights along the bottom edge of the title
// bar: one gold thread, and bulbs in pine, gold and berry breathing out of
// phase with each other. It is drawn before the bar and the page, so the
// controls sit over it and the bulbs only dip a few points into the page.
func festiveGarland(c *ui.Context, tk design.Palette, height float32) {
	winW, _ := c.Size()
	lay := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(height).IgnoreInput(true)
	lay.Children(func() {
		ui.Box(c).Absolute().Left(36).Right(36).Top(height - 6).Height(1).
			Background(withAlpha(tk.Gold, 0.24))

		colours := [3]ui.Color{tk.Pine, tk.Gold, tk.Berry}
		n := int((winW - 72) / 74)
		if n < 7 {
			n = 7
		}
		if n > 18 {
			n = 18
		}
		span := winW - 72
		t := festiveSeconds()
		for i := 0; i < n; i++ {
			x := 36 + span*float32(i)/float32(n-1)
			k := float32(0.5 + 0.5*math.Sin(t*1.6+float64(i)*0.9))
			col := colours[i%3]
			ui.Image(c, festiveGlow).Size(24, 24).Absolute().Left(x - 12).Top(height - 15).
				TextColor(col).Opacity(0.14 + 0.20*k)
			ui.Image(c, festiveBulb).Size(9, 15).Absolute().Left(x - 4.5).Top(height - 7).
				TextColor(col).Opacity(0.78 + 0.22*k)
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

		const flakes = 20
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
// the festival look is on, and never for a still capture.
func festiveFrame(c *ui.Context) {
	if design.Still() {
		return
	}
	c.After(45 * time.Millisecond)
}
