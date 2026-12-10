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

// festiveHat is the Santa hat for a book cover: crimson felt bent to one
// side, a cream fur band and a pompom at the tip. It is drawn in its own
// colours so it stays a hat at twenty points.
var festiveHat = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 18">
<path d="M3.8 13.4C6.2 8 11 3.8 17.2 2.6c1.9-.35 3 1.5 2.2 3-.55 1.1-1.8 1.5-2.9 1l-1.9 6.8z" fill="#BE4A55"/>
<path d="M9.6 7.4c-.5 2-.7 4-.6 6" stroke="#96323D" stroke-width="0.7" stroke-opacity="0.45" fill="none" stroke-linecap="round"/>
<path d="M6.2 11.2c.9-2.1 2.4-3.8 4.4-5" stroke="#D96A73" stroke-width="0.7" stroke-opacity="0.7" fill="none" stroke-linecap="round"/>
<rect x="1.2" y="13.2" width="16.4" height="3.8" rx="1.9" fill="#FAF6EA"/>
<path d="M2.1 16h14.6" stroke="#E7DECC" stroke-width="0.7" stroke-linecap="round"/>
<circle cx="19.2" cy="3.4" r="2" fill="#FAF6EA"/>
</svg>`))

// festiveStocking is one knitted stocking: a cream cuff, a leg that turns
// into a toe, and two drawn highlights. The body is currentColor, so the
// same drawing can be berry, pine or gold depending on where it hangs.
var festiveStocking = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 32">
<path d="M8.4 6.2v8.2c0 4.2 3.2 7.2 7.3 7.2 3.2 0 5.7-1.9 5.7-4.5 0-1.9-1.1-3.3-3.2-4.4-1.4-.7-2.1-1.6-2.1-3V6.2z" fill="currentColor"/>
<path d="M8.6 9.6c2.6 1.1 5.2 1.1 7.8 0" stroke="#FFFFFF" stroke-opacity="0.22" stroke-width="0.8" fill="none" stroke-linecap="round"/>
<rect x="7.2" y="3.2" width="9.6" height="3.4" rx="1.7" fill="#FAF6EA"/>
<path d="M15.6 21.8c1.2-.3 2.2-.9 2.8-1.7" stroke="#FFFFFF" stroke-opacity="0.28" stroke-width="0.8" fill="none" stroke-linecap="round"/>
</svg>`))

// festiveGift is a wrapped box with a cream ribbon and a pair of bows. The
// box is currentColor; the ribbon stays paper-coloured so the parcel reads
// at any size.
var festiveGift = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
<rect x="2.6" y="5" width="18.8" height="5.4" rx="1.8" fill="currentColor"/>
<rect x="3.8" y="9.4" width="16.4" height="12.2" rx="2" fill="currentColor" opacity="0.92"/>
<rect x="10.7" y="5" width="2.6" height="16.6" fill="#FFF9EC" opacity="0.82"/>
<path d="M12 5.2C10.2 2 7.4 1.3 6.5 2.7c-1 1.5.5 2.9 5.5 2.5z" fill="#FFF9EC" opacity="0.85"/>
<path d="M12 5.2c1.8-3.2 4.6-3.9 5.5-2.5 1 1.5-.5 2.9-5.5 2.5z" fill="#FFF9EC" opacity="0.85"/>
</svg>`))

// festiveAntlers are a pair of reindeer antlers, drawn as one stroke each
// and a few tines. They are stroked in currentColor, so they can be gold on
// the wall or the avatar's own ink on its rim.
var festiveAntlers = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 28">
<g fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
<path d="M18 27c-.6-6-2-10.4-4.8-14.2"/>
<path d="M13.2 12.8C11.4 10.4 9.6 8.8 7.4 7.8"/>
<path d="M13.2 12.8c-2.6-.8-5.2-.8-7.6-.2"/>
<path d="M15.4 17.2c-2.4-2-5.2-2.8-8-2.6"/>
<path d="M22 27c.6-6 2-10.4 4.8-14.2"/>
<path d="M26.8 12.8c1.8-2.4 3.6-4 5.8-5"/>
<path d="M26.8 12.8c2.6-.8 5.2-.8 7.6-.2"/>
<path d="M24.6 17.2c2.4-2 5.2-2.8 8-2.6"/>
</g>
</svg>`))

// festiveFireplace is the corner scene's hearth: a chimney, a mantel, an
// arched firebox, two logs and a small fire. The stone is line art in
// currentColor; the fire and logs are fixed, because a fire is a fire.
var festiveFireplace = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 140 110">
<g fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M86 2h34v34M86 2v34M80 2h40M80 2v6M120 2v6"/>
<path d="M86 12h10M103 12h9M86 23h6M98 23h10M114 23h6" stroke-opacity="0.6"/>
<path d="M4 40.6c22-1.1 44-.9 66-.3 22 .6 44 .5 66-.3M8 48.4c41-.6 83-.7 124-.2"/>
<path d="M8 48.4v49.6c0 5 3 8 8 8h108c5 0 8-3 8-8V48.6"/>
<path d="M40 106V80c0-15 13-27 30-27s30 12 30 27v26"/>
<path d="M28 106h84" stroke-opacity="0.7"/>
</g>
<path d="M52 96l36-5M52 90l36 5" stroke="#8B5A2B" stroke-width="3.4" stroke-linecap="round"/>
<path d="M70 55c6 8 11 14 11 21 0 8-5 13-11 13s-11-5-11-13c0-7 5-13 11-21z" fill="#E6B34A"/>
<path d="M70 67c3.5 4.5 6 8 6 11 0 4-2.7 7-6 7s-6-3-6-7c0-3 2.5-6.5 6-11z" fill="#D26069"/>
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
// other: three shallow swags, a small uneven ripple, and a slow breath of
// the whole line, so the string hangs and sways rather than sitting drawn
// on the glass.
func festiveWave(x, t float64) float64 {
	return math.Sin(x*math.Pi*3)*7.4 + math.Sin(x*math.Pi*7+0.9)*1.3 +
		math.Sin(t*0.7+x*4.1)*3.0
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

// festiveParcel is the gift tied to a primary button: a berry box, a cream
// ribbon and bow, and a gold bead where the thread is knotted. It keeps its
// own colours rather than taking the button's, so a present stays a present
// against any accent the fill happens to be.
var festiveParcel = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
<rect x="2.8" y="9.6" width="18.4" height="11.8" rx="2.1" fill="#BE4A55"/>
<rect x="2.8" y="5.2" width="18.4" height="5.4" rx="1.8" fill="#D2606B"/>
<rect x="10.6" y="5.2" width="2.8" height="16.2" fill="#FAF0DA"/>
<path d="M12 5.4C10.2 2.4 7.4 1.7 6.5 3.1c-1 1.4.7 2.8 5.5 2.5z" fill="#FAF0DA"/>
<path d="M12 5.4c1.8-3 4.6-3.7 5.5-2.3 1 1.4-.7 2.8-5.5 2.5z" fill="#FAF0DA"/>
<circle cx="12" cy="5.3" r="1.4" fill="#E3C27E"/>
<path d="M4.2 9.6h15.6" stroke="#A83B46" stroke-width="0.8" stroke-opacity="0.55"/>
</svg>`))

// festiveCharm ties a small parcel to the top-right corner of a primary
// button on a point of gold thread, a few points outside the fill. It hangs
// there on purpose: the label keeps the button's own ink, and the parcel is
// a thing tied on rather than an icon pressed into the words. It sways on
// the slow clock.
func festiveCharm(c *ui.Context, tk design.Palette, key string, height float32) {
	// Inline buttons have no room above them; the parcel is for the one tall
	// control at the end of a page, not for every small solid button.
	if height < 44 {
		return
	}
	h := festiveHash(key)
	const gift = float32(15)
	const right = float32(15)
	const thread = float32(5)
	ui.Box(c).Width(1).Height(thread).Absolute().Top(-thread).
		Right(right + gift/2 - 0.5).Background(withAlpha(tk.Gold, 0.75)).IgnoreInput(true)
	parcel := ui.Image(c, festiveParcel).Size(gift, gift).Absolute().
		Top(-thread - gift).Right(right).IgnoreInput(true)
	parcel.Rotate(float32(5 * math.Sin(festiveSeconds()*1.1+float64(h)*0.23)))
}

// festiveBellAt is the idea for a button that gets a small brass bell in a
// top corner, swinging on its own. Pressing the button does not move it;
// only the slow clock does.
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
		t := festiveSeconds()
		// The wire is short bars turned along the curve rather than one long
		// straight line: at this thickness the eye reads a drawn line, and
		// the whole line breathes slowly as if a window were open.
		const segs = 26
		for i := 0; i < segs; i++ {
			x1 := float32(i) / segs
			x2 := float32(i+1) / segs
			p1x := left + span*x1
			p1y := baseY + float32(festiveWave(float64(x1), t))
			p2x := left + span*x2
			p2y := baseY + float32(festiveWave(float64(x2), t))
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
		for i := 0; i < n; i++ {
			xn := (float64(i) + 0.5) / float64(n)
			x := left + span*float32(xn)
			y := baseY + float32(festiveWave(xn, t))
			col := colours[i%3]
			k := float32(0.5 + 0.5*math.Sin(t*1.35+float64(i)*0.85))
			sway := float32(math.Sin(t*(0.9+0.12*float64(i%4))+float64(i)*0.7) * 8.5)
			ui.Box(c).Width(1).Height(4).Absolute().Left(x - 0.5).Top(y).
				Background(withAlpha(tk.Gold, 0.5))
			ui.Image(c, festiveGlow).Size(26, 26).Absolute().Left(x - 13).Top(y + 3).
				TextColor(col).Opacity(0.11 + 0.17*k)
			// Four shapes take turns on the string: a bulb, a stocking, a
			// bell and a parcel. The repetition is uneven, so the line reads
			// as hung by hand rather than printed.
			switch i % 6 {
			case 2:
				ui.Image(c, festiveStocking).Size(13, 17).Absolute().Left(x - 6.5).Top(y + 4).
					TextColor(col).Opacity(0.9)
			case 3:
				ui.Image(c, festiveBell).Size(15, 15).Absolute().Left(x - 7.5).Top(y + 6).
					TextColor(col).Opacity(0.82 + 0.18*k).Rotate(sway)
			case 5:
				ui.Image(c, festiveGift).Size(12, 12).Absolute().Left(x - 6).Top(y + 6).
					TextColor(col).Opacity(0.9)
			default:
				ui.Image(c, festiveBulb).Size(10, 16).Absolute().Left(x - 5).Top(y + 5).
					TextColor(col).Opacity(0.82 + 0.18*k).Rotate(sway * 0.6)
			}
		}
	})
}

// festiveHearth is the fireplace on the listening shelf: a line-drawn hearth
// with a chimney, antlers above the mantel, two stockings and a pair of
// parcels by the fire. It belongs to that page's content — centered under
// the four covers — rather than sitting in a corner of every window, so the
// elements are spread where they mean something instead of stamped in one
// spot.
func festiveHearth(c *ui.Context, tk design.Palette) {
	ui.Box(c).Size(240, 195).Shrink(0).AlignSelf(ui.Center).IgnoreInput(true).Children(func() {
		ui.Image(c, festiveGlow).Size(84, 84).Absolute().Left(83).Top(60).
			TextColor(tk.Gold).Opacity(0.12)
		ui.Image(c, festiveFireplace).Size(210, 165).Absolute().Left(15).Top(20).
			TextColor(tk.Muted).Opacity(0.62)
		ui.Image(c, festiveAntlers).Size(44, 31).Absolute().Left(98).Top(36).
			TextColor(tk.Gold).Opacity(0.8)
		ui.Image(c, festiveStocking).Size(22, 29).Absolute().Left(84).Top(75).
			TextColor(tk.Berry).Opacity(0.9)
		ui.Image(c, festiveStocking).Size(22, 29).Absolute().Left(108).Top(77).
			TextColor(tk.Pine).Opacity(0.9)
		ui.Image(c, festiveGift).Size(30, 30).Absolute().Left(172).Top(154).
			TextColor(tk.Gold).Opacity(0.92)
		ui.Image(c, festiveGift).Size(20, 20).Absolute().Left(200).Top(164).
			TextColor(tk.Berry).Opacity(0.88)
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

		// Snow starts below the bar, never on the navigation: a flake beside
		// a tab label reads as punctuation, not weather. It fades in over
		// the first few points so nothing appears at the bar's edge.
		top := float64(titleBarHeight(c) + 4)
		const flakes = 24
		for i := 0; i < flakes; i++ {
			seed := float64(i) + 1
			size := float32(6 + 6*festiveNoise(seed*3.17))
			period := 13 + 9*festiveNoise(seed*7.73)
			phase := festiveNoise(seed * 13.37)
			fall := t/period + phase
			fall -= math.Floor(fall)
			y := float32(top - 16 + (float64(winH)+32-top)*fall)
			base := 12 + festiveNoise(seed*5.51)*(float64(winW)-24)
			sway := math.Sin(t*(0.5+0.45*festiveNoise(seed*9.91))+phase*6.283) *
				(9 + 20*festiveNoise(seed*4.41))
			op := 0.16 + 0.22*festiveNoise(seed*11.13)
			if tk.Dark {
				op += 0.05
			}
			if float64(y) < top+20 {
				op *= math.Max(0, (float64(y)-top+16)/36)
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
