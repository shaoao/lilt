package views

import (
	"math"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The hand-drawn theme. Its palette is a sheet of cream paper, a charcoal
// pencil and one terracotta accent; this file supplies the hand itself:
// wobbly double-stroked borders, pencil shadows, diagonal hatching, washi
// tape and a box of little SVG doodles.
//
// Everything is drawn from a seed, never from a clock or a random source,
// so the same card keeps the same slightly uneven edge on every frame and
// scrolling never makes a line boil. The wobble functions are cheap sums of
// sines, so a page full of cards still costs less than a millisecond a frame.

// skNoise is a smooth deterministic wobble in [-1, 1] for a seed and distance.
func skNoise(seed, t float32) float32 {
	x, s := float64(t), float64(seed)
	v := math.Sin(x*0.91+s*1.7)*0.52 +
		math.Sin(x*2.17+s*3.1)*0.30 +
		math.Sin(x*4.63+s*5.3)*0.18
	return float32(v)
}

// skSeed hashes a short label into the seed space of the wobble functions.
func skSeed(label string) float32 {
	var h uint32 = 2166136261
	for _, r := range label {
		h ^= uint32(r)
		h *= 16777619
	}
	return float32(h%9973) * 0.0731
}

// skRectSeed derives a seed from an element's size alone: a card keeps its
// exact edge while it scrolls, and two cards of different proportions do not
// wobble alike.
func skRectSeed(r ui.Rect) float32 {
	n := int(r.W*3) + int(r.H*7)
	f := math.Mod(float64(n)*0.6180339887, 1.0)
	return float32(f) * 19.0
}

// Wobbly outlines are pure functions of their geometry and seed, and the
// same card, chip or grid line is asked for on every frame while it is on
// screen. The points are therefore computed once and kept in a small bounded
// cache: a frame only moves them into a path. Each call still returns a new
// path, so a caller that dashes or trims it cannot change the cached shape.
type skPathKey struct {
	kind       uint8
	a, b, c, d float32
	e, f       float32
}

const skPathCacheCap = 512

var skPathCache = map[skPathKey][]float32{}

func skCachedPoints(key skPathKey, build func(add func(x, y float32))) []float32 {
	if pts, ok := skPathCache[key]; ok {
		return pts
	}
	pts := make([]float32, 0, 96)
	build(func(x, y float32) { pts = append(pts, x, y) })
	if len(skPathCache) >= skPathCacheCap {
		// A bounded map: a scroll through many sizes starts over rather than
		// growing into a second shelf of shapes.
		skPathCache = make(map[skPathKey][]float32, skPathCacheCap)
	}
	skPathCache[key] = pts
	return pts
}

func skPointsPath(pts []float32, ox, oy float32, closed bool) *ui.Path {
	p := &ui.Path{}
	for i := 0; i+1 < len(pts); i += 2 {
		if i == 0 {
			p.MoveTo(pts[i]+ox, pts[i+1]+oy)
		} else {
			p.LineTo(pts[i]+ox, pts[i+1]+oy)
		}
	}
	if closed {
		p.Close()
	}
	return p
}

// skWobbleRect walks a rounded rectangle and returns it as an organic pencil
// line: every six points or so the line is nudged along the outward normal by
// a smooth noise, so long edges waver gently and corners are never quite the
// same curve twice.
func skWobblePts(w, h, rad, amp, seed float32) []float32 {
	rad = max(0.5, min(rad, min(w, h)/2-0.5))
	key := skPathKey{kind: 1, a: w, b: h, c: rad, d: amp, e: seed}
	return skCachedPoints(key, func(add func(float32, float32)) {
		x0, y0 := float32(0), float32(0)
		x1, y1 := w, h

		type sample struct{ x, y, nx, ny float32 }
		var samples []sample
		edgeStep := float32(7)
		addEdge := func(ax, ay, bx, by, nx, ny float32) {
			n := max(1, int(math.Ceil(math.Hypot(float64(bx-ax), float64(by-ay))/float64(edgeStep))))
			for i := 0; i < n; i++ {
				t := float32(i) / float32(n)
				samples = append(samples, sample{ax + (bx-ax)*t, ay + (by-ay)*t, nx, ny})
			}
		}
		addCorner := func(cx, cy, a0, a1 float32) {
			n := max(2, int(math.Ceil(float64(rad)*math.Abs(float64(a1-a0))*math.Pi/180/5)))
			for i := 0; i < n; i++ {
				a := (a0 + (a1-a0)*float32(i)/float32(n)) * math.Pi / 180
				ca, sa := float32(math.Cos(float64(a))), float32(math.Sin(float64(a)))
				samples = append(samples, sample{cx + rad*ca, cy + rad*sa, ca, sa})
			}
		}
		// Clockwise on screen, from the end of the top-left corner.
		addEdge(x0+rad, y0, x1-rad, y0, 0, -1)
		addCorner(x1-rad, y0+rad, -90, 0)
		addEdge(x1, y0+rad, x1, y1-rad, 1, 0)
		addCorner(x1-rad, y1-rad, 0, 90)
		addEdge(x1-rad, y1, x0+rad, y1, 0, 1)
		addCorner(x0+rad, y1-rad, 90, 180)
		addEdge(x0, y1-rad, x0, y0+rad, -1, 0)
		addCorner(x0+rad, y0+rad, 180, 270)

		s := float32(0)
		for i, q := range samples {
			if i > 0 {
				prev := samples[i-1]
				s += float32(math.Hypot(float64(q.x-prev.x), float64(q.y-prev.y)))
			}
			// Two frequencies: a slow waver of the whole edge and a short
			// pencil tremor riding on top of it.
			d := amp * (skNoise(seed, s*0.045)*0.82 + skNoise(seed+3.7, s*0.21)*0.18)
			add(q.x+q.nx*d, q.y+q.ny*d)
		}
	})
}

func skWobbleRect(r ui.Rect, rad, amp, seed float32) *ui.Path {
	if r.W < 1 || r.H < 1 {
		return &ui.Path{}
	}
	return skPointsPath(skWobblePts(r.W, r.H, rad, amp, seed), r.X, r.Y, true)
}

// skOpaque keeps a pencil line translucent as it looks over its paper, the
// way the hand-drawn theme paints it: the ink shows through the page instead
// of sitting on it as a flat colour. The blend is worked out against the
// base here and returned opaque, so the line can draw without a coverage
// mask on the GPU: a translucent stroke of a card-sized loop would fill the
// glyph atlas with a mask the size of every card it crosses.
func skOpaque(base ui.Color, col ui.Color, a float32) ui.Color {
	a = max(0, min(a, 1))
	mix := func(b, c uint8) uint8 {
		return uint8(math.Round(float64(b)*(1-float64(a)) + float64(c)*float64(a)))
	}
	return ui.RGB(mix(base.R, col.R), mix(base.G, col.G), mix(base.B, col.B))
}

// skSolid passes a pencil colour through unchanged, translucent as drawn.
func skSolid(col ui.Color) ui.Color {
	return col
}

// skLineMaskArea is the largest stroke, in square DIPs, drawn as a cached
// coverage mask. Small shapes — a chip edge, a day square, a ring — pack
// into a few pixels of the mask atlas each and reuse their cached mask on
// every frame, drawn as one glyph. Larger strokes would put a bitmap the
// size of the shape into the atlas, so they are drawn segment by segment
// in short runs through StrokePolyline instead: the runs stay on the GPU
// path, and a fading frame only ever masks a thin strip of each run.
const skLineMaskArea = 4000

// skLineMaskSide caps either side of a mask, in DIPs.
const skLineMaskSide = 240

// skStrokeRun is how many points share one StrokePolyline call for a large
// stroke; consecutive runs meet at an end point, so the line stays whole.
const skStrokeRun = 9

// skPolyline strokes cached wobble points offset by (ox, oy). Closed loops
// repeat their first point so the pencil line closes.
func skPolyline(p *ui.Painter, pts []float32, ox, oy, width float32, col ui.Color, closed bool) {
	n := len(pts) / 2
	if n < 2 || width <= 0 {
		return
	}
	if col.A == 255 {
		minX, minY := pts[0], pts[1]
		maxX, maxY := minX, minY
		for i := 2; i < len(pts); i += 2 {
			minX, maxX = min(minX, pts[i]), max(maxX, pts[i])
			minY, maxY = min(minY, pts[i+1]), max(maxY, pts[i+1])
		}
		bw, bh := maxX-minX+width, maxY-minY+width
		// A mask is bounded on each side too: a long thin rule running
		// across the window would otherwise need an atlas wider than the
		// largest one, for a strip only a few pixels tall.
		if bw > skLineMaskSide || bh > skLineMaskSide || bw*bh > skLineMaskArea {
			// Draw in short runs rather than one closed loop: on the GPU
			// the runs are the same rounded segments, while a fading page
			// (when a run falls back to a mask) only ever masks a thin
			// strip, never the large empty middle of the loop's bounds.
			var buf [skStrokeRun][2]float32
			m := n
			if closed {
				m++
			}
			for start := 0; start < m-1; {
				k := 0
				for k < skStrokeRun && start+k < m {
					q := (start + k) % n
					buf[k] = [2]float32{pts[q*2] + ox, pts[q*2+1] + oy}
					k++
				}
				if k < 2 {
					break
				}
				p.StrokePolyline(buf[:k], width, col)
				start += k - 1
			}
			return
		}
	}
	p.StrokePath(skPointsPath(pts, ox, oy, closed), width, col)
}

// skWobbleStroke strokes a wobbling rounded rectangle with skPolyline.
func skWobbleStroke(p *ui.Painter, r ui.Rect, rad, amp, seed, width float32, col ui.Color) {
	if r.W < 1 || r.H < 1 {
		return
	}
	skPolyline(p, skWobblePts(r.W, r.H, rad, amp, seed), r.X, r.Y, width, col, true)
}

// skLineStroke strokes a wobbling straight line with skPolyline.
func skLineStroke(p *ui.Painter, x1, y1, x2, y2, amp, seed, width float32, col ui.Color) {
	dx, dy := x2-x1, y2-y1
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 0.5 {
		return
	}
	key := skPathKey{kind: 2, a: dx, b: dy, c: amp, d: seed}
	pts := skCachedPoints(key, func(add func(float32, float32)) {
		n := max(1, int(math.Ceil(float64(length)/8)))
		nx, ny := -dy/length, dx/length
		for i := 0; i <= n; i++ {
			t := float32(i) / float32(n)
			env := float32(math.Sin(float64(t) * math.Pi))
			d := amp * env * skNoise(seed, t*length*0.09)
			add(dx*t+nx*d, dy*t+ny*d)
		}
	})
	skPolyline(p, pts, x1, y1, width, col, false)
}

// skWobbleLine is a straight line drawn by hand: subdivided and nudged off
// its nominal course by a smooth noise, with round caps.
func skWobbleLine(x1, y1, x2, y2, amp, seed float32) *ui.Path {
	dx, dy := x2-x1, y2-y1
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 0.5 {
		return &ui.Path{}
	}
	key := skPathKey{kind: 2, a: dx, b: dy, c: amp, d: seed}
	pts := skCachedPoints(key, func(add func(float32, float32)) {
		n := max(1, int(math.Ceil(float64(length)/8)))
		nx, ny := -dy/length, dx/length
		for i := 0; i <= n; i++ {
			t := float32(i) / float32(n)
			// Ends stay pinned; the middle wanders the most.
			env := float32(math.Sin(float64(t) * math.Pi))
			d := amp * env * skNoise(seed, t*length*0.09)
			add(dx*t+nx*d, dy*t+ny*d)
		}
	})
	return skPointsPath(pts, x1, y1, false)
}

// skOval is a circle or an arc drawn in one continuous pencil stroke: the
// radius breathes in and out, and a full circle is asked for a little past
// 360 degrees so the line crosses where it started, the way a hand closes a
// loop.
func skOval(cx, cy, rad, fromDeg, toDeg, seed float32) *ui.Path {
	return skPointsPath(skOvalPts(rad, fromDeg, toDeg, seed), cx, cy, false)
}

// skOvalPts is the cached point loop of a hand-drawn circle or arc, relative
// to its own centre.
func skOvalPts(rad, fromDeg, toDeg, seed float32) []float32 {
	key := skPathKey{kind: 3, a: rad, b: fromDeg, c: toDeg, d: seed}
	return skCachedPoints(key, func(add func(float32, float32)) {
		steps := max(4, int(math.Abs(float64(toDeg-fromDeg))/5))
		for i := 0; i <= steps; i++ {
			a := fromDeg + (toDeg-fromDeg)*float32(i)/float32(steps)
			ar := a * math.Pi / 180
			j := rad * (1 + 0.026*skNoise(seed, a*0.055) + 0.012*skNoise(seed+9.1, a*0.16))
			add(j*float32(math.Cos(float64(ar))), j*float32(math.Sin(float64(ar))))
		}
	})
}

// skOvalStroke strokes a hand-drawn circle or arc through skPolyline: on a
// GPU an opaque loop is drawn as solid segments without a mask.
func skOvalStroke(p *ui.Painter, cx, cy, rad, fromDeg, toDeg, width float32,
	col ui.Color, seed float32) {
	skPolyline(p, skOvalPts(rad, fromDeg, toDeg, seed), cx, cy, width, col, false)
}

// skCardBorder draws the hand-ruled edge of a card or sheet: two passes of
// pencil, the first firm and the second lighter and slightly askew, plus a
// quick pencil shadow along the bottom and right edges.
func skCardBorder(p *ui.Painter, r ui.Rect, rad float32, tk design.Palette, seed float32, strong bool) {
	if r.W < 8 || r.H < 8 {
		return
	}
	inset := float32(1.3)
	rr := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
	br := max(rad-2, 3)
	mainA, secondA, shadowA := float32(0.74), float32(0.30), float32(0.17)
	w := float32(1.7)
	if strong {
		mainA = 0.90
		w = 2.1
	}
	bg := tk.Surface
	skWobbleStroke(p, rr, br, 1.2, seed, w, skOpaque(bg, tk.Ink, mainA))
	skWobbleStroke(p, rr, br+1, 1.7, seed+11.3, 0.85, skOpaque(bg, tk.Ink, secondA))
	// Shadow strokes sitting just outside the bottom and right edges.
	col := skOpaque(bg, tk.Ink, shadowA)
	skLineStroke(p, r.X+br+8, r.Y+r.H+2.4, r.X+r.W+1.4, r.Y+r.H+2.4, 1.0, seed+2.3, 1.5, col)
	skLineStroke(p, r.X+r.W+2.4, r.Y+br+6, r.X+r.W+2.4, r.Y+r.H+1.2, 1.0, seed+5.1, 1.5, col)
}

// skFrame gives an element the sketch theme's card face: a wobbly ink
// outline, a light second pass and a hard pencil shadow instead of the soft
// blur the other looks use. In every other theme the element is returned as
// it was, so callers need no branch of their own.
func skFrame(e ui.Element, tk design.Palette, rad float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Border(0, ui.Transparent)
	e.Radius(rad)
	e.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.13))
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		skCardBorder(p, r, rad, tk, skRectSeed(r), false)
	})
	return e
}

// skFrameStrong is skFrame for the one surface a page wants looked at: the
// ink line is firmer, as if it were gone over twice.
func skFrameStrong(e ui.Element, tk design.Palette, rad float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Border(0, ui.Transparent)
	e.Radius(rad)
	e.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.16))
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		skCardBorder(p, r, rad, tk, skRectSeed(r)+4.7, true)
	})
	return e
}

// skFrameOver is skFrame with the pencil edge painted over the element's
// children: a list whose rows light up under the pointer keeps its drawn
// frame whole, instead of the hover fill painting the frame's edge away.
func skFrameOver(e ui.Element, tk design.Palette, rad float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Border(0, ui.Transparent)
	e.Radius(rad)
	e.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.13))
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		skCardBorder(p, r, rad, tk, skRectSeed(r), false)
	})
	return e
}

// skBox gives a small inset block — an example sentence, a quoted line —
// the theme's hand-drawn edge over its tinted fill, in the sketch theme
// only. Other looks keep the quiet filled box unchanged.
func skBox(e ui.Element, tk design.Palette, rad, seed float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Shadow(2, 2.4, 0, 0, ui.RGBA(43, 43, 43, 0.10))
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		skStrokeOutline(p, r, rad, withAlpha(tk.Ink, 0.55), 1.35, seed)
	})
	return e
}

// skStrokeOutline paints a double pencil line around a box, over its fill.
func skStrokeOutline(p *ui.Painter, r ui.Rect, rad float32, col ui.Color, width, seed float32) {
	if r.W < 5 || r.H < 5 {
		return
	}
	rr := ui.Rect{X: r.X + 1.4, Y: r.Y + 1.4, W: r.W - 2.8, H: r.H - 2.8}
	br := max(rad-1.2, 2)
	skWobbleStroke(p, rr, br, 1.0, seed, width, skSolid(col))
	skWobbleStroke(p, rr, br+1, 1.45, seed+7.9, width*0.52, skSolid(withAlpha(col, 0.40)))
}

// skOutline paints a double pencil line around an element, over its fill.
// It is what turns a filled button, chip or option into a drawn one.
func skOutline(e ui.Element, rad float32, col ui.Color, width, seed float32) {
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		skStrokeOutline(p, r, rad, col, width, seed)
	})
}

// skStrokeOutlineOn paints the double pencil line blended against the fill
// already on the control, so both passes are opaque and draw as GPU
// segments instead of filling the mask atlas with a card-sized bitmap.
func skStrokeOutlineOn(p *ui.Painter, r ui.Rect, rad float32, base, col ui.Color, a, width, seed float32) {
	if r.W < 5 || r.H < 5 {
		return
	}
	rr := ui.Rect{X: r.X + 1.4, Y: r.Y + 1.4, W: r.W - 2.8, H: r.H - 2.8}
	br := max(rad-1.2, 2)
	skWobbleStroke(p, rr, br, 1.0, seed, width, skOpaque(base, col, a))
	skWobbleStroke(p, rr, br+1, 1.45, seed+7.9, width*0.52, skOpaque(base, col, a*0.40))
}

// skOutlineOn is skOutline for a control whose fill colour is known: the
// pencil is blended against it and drawn opaque, without masks.
func skOutlineOn(e ui.Element, rad float32, base, col ui.Color, a, width, seed float32) {
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		skStrokeOutlineOn(p, r, rad, base, col, a, width, seed)
	})
}

// skOutlineHover is skOutline for a control that is only outlined while the
// pointer is on it. The hover state is read when the control is built and
// handed in: a Draw callback may be replayed from a retained layer in a
// later pass, and the element it closed over is no longer valid there.
func skOutlineHover(e ui.Element, rad float32, col ui.Color, width, seed float32, hot bool) {
	if !hot {
		return
	}
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 5 || r.H < 5 {
			return
		}
		rr := ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
		skWobbleStroke(p, rr, max(rad-1, 4), 1.0, seed, width, skSolid(col))
	})
}

// skHatch fills a rectangle with diagonal pencil strokes, clipped to its
// rounded corners. Keep it to small areas — a bar, a badge, a stamp.
func skHatch(p *ui.Painter, r ui.Rect, rad, gap float32, col ui.Color, seed float32) {
	if r.W < 2 || r.H < 2 || gap < 2 {
		return
	}
	p.Clip(r, rad, func() {
		const slope = float32(0.6)
		for i := 0; ; i++ {
			x0 := r.X - r.H*slope + float32(i)*gap
			if x0 > r.X+r.W+gap {
				break
			}
			j := skNoise(seed+float32(i)*0.9, 1.3) * 1.3
			p.StrokePath(skWobbleLine(x0+j, r.Y-1, x0+j+r.H*slope, r.Y+r.H+1, 0.45, seed+float32(i)*1.7), 1.25, col)
		}
	})
}

// skField adds the theme's hand-drawn outline to a text field or search box
// without disturbing its own text, caret or focus ring.
func skField(e ui.Element, tk design.Palette, rad float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Border(0, ui.Transparent)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 8 || r.H < 8 {
			return
		}
		rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
		seed := 3.1 + float32(int(r.W*0.07))
		bg := tk.Surface
		skWobbleStroke(p, rr, max(rad-1.5, 4), 0.95, seed, 1.6, skOpaque(bg, tk.Ink, 0.5))
		skWobbleStroke(p, rr, max(rad, 4), 1.35, seed+6.2, 0.85, skOpaque(bg, tk.Ink, 0.24))
	})
	return e
}

// skTrackLine draws the two uneven pencil lines and faint hatching that
// close a hand-drawn progress track, over whatever fill it carries.
func skTrackLine(p *ui.Painter, r ui.Rect, rad, seed float32, tk design.Palette) {
	if r.W < 8 || r.H < 4 {
		return
	}
	rr := ui.Rect{X: r.X + 0.9, Y: r.Y + 1.1, W: r.W - 1.8, H: r.H - 2.2}
	br := max(rad-0.5, 1.5)
	skWobbleStroke(p, rr, br, 0.7, seed, 1.45, skOpaque(tk.Well, tk.Ink, 0.58))
	skWobbleStroke(p, rr, br+0.5, 1.1, seed+6.4, 0.72, skOpaque(tk.Well, tk.Ink, 0.26))
	skHatch(p, rr, br, 6.0, withAlpha(tk.Ink, 0.10), seed+1.9)
}

// skBarTrack adds the hand-drawn treatment to an element used as the track
// of a progress bar, in the sketch theme only.
func skBarTrack(e ui.Element, tk design.Palette, rad, seed float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		skTrackLine(p, r, rad, seed, tk)
	})
	return e
}

// skBarFill adds a light diagonal marker hatch to a progress bar's fill in
// the sketch theme, so the fill reads as a marker stroke over pencil.
func skBarFill(e ui.Element, tk design.Palette, rad, seed float32) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 2.5 || r.H < 2 {
			return
		}
		skHatch(p, r, rad, 4.8, ui.RGBA(252, 247, 238, 0.24), seed)
	})
	return e
}

// skSearchField gives a search field the hand-drawn frame in the sketch
// theme. Other looks keep the field exactly as the toolkit drew it.
func skSearchField(e ui.Element, tk design.Palette) ui.Element {
	if !tk.Sketch {
		return e
	}
	e.Radius(11)
	return skField(e, tk, 11)
}

// sketchSlider is the toolkit's slider with the sketch theme's pencil look:
// a ruled track, a terracotta marker stroke for the filled part and a round
// thumb drawn in ink. SliderBase keeps dragging, the arrow keys and the
// accessibility role exactly as they are.
func sketchSlider(c *ui.Context, tk design.Palette, key string, v *float64, lo, hi float64) ui.Element {
	frac := float32(0)
	if hi > lo {
		frac = clamp01(float32((*v - lo) / (hi - lo)))
	}
	seed := skSeed("slider:" + key)
	s := ui.SliderBase(c, v, lo, hi).Height(24).PaddingX(10)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 20 || r.H < 8 {
			return
		}
		cy := r.Y + r.H/2
		rr := ui.Rect{X: r.X + 0.9, Y: cy - 4.2, W: r.W - 1.8, H: 8.4}
		p.Fill(rr, tk.Well, 4)
		skWobbleStroke(p, rr, 4, 0.65, seed, 1.35, skOpaque(tk.Well, tk.Ink, 0.55))
		skWobbleStroke(p, rr, 4.6, 1.0, seed+6.2, 0.7, skOpaque(tk.Well, tk.Ink, 0.24))
		fw := (rr.W - 3) * frac
		if fw > 2.5 {
			fx := rr.X + 1.5
			p.Fill(ui.Rect{X: fx, Y: cy - 2.1, W: fw, H: 4.2}, withAlpha(tk.Accent, 0.84), 2.1)
			skLineStroke(p, fx, cy, fx+fw, cy, 0.5, seed+3.3, 1.3,
				skOpaque(tk.Accent, tk.Surface, 0.32))
		}
		cx := rr.X + rr.W*frac
		cx = min(max(cx, rr.X+2), rr.X+rr.W-2)
		p.Fill(ui.Rect{X: cx - 7.6, Y: cy - 7.6, W: 15.2, H: 15.2}, tk.Surface, 7.6)
		skOvalStroke(p, cx, cy, 7.4, 0, 364, 1.55, skOpaque(tk.Surface, tk.Ink, 0.82), seed+1.4)
		skOvalStroke(p, cx, cy, 5.9, 40, 316, 0.7, skOpaque(tk.Surface, tk.Ink, 0.30), seed+5.6)
		p.Fill(ui.Rect{X: cx - 2.1, Y: cy - 2.1, W: 4.2, H: 4.2}, withAlpha(tk.Accent, 0.9), 2.1)
	})
	return s
}

// skPin places a doodle absolutely inside the enclosing container.
func skPin(c *ui.Context, svg *ui.SVG, w, h float32, x, y float32, right bool, col ui.Color, opacity, rotate float32) {
	e := ui.Image(c, svg).Size(w, h).TextColor(col).Opacity(opacity).IgnoreInput(true)
	e = e.Absolute().Top(y)
	if right {
		e = e.Right(x)
	} else {
		e = e.Left(x)
	}
	if rotate != 0 {
		e.Rotate(rotate)
	}
}

// sketchBackdrop is the sheet of paper the whole window is drawn on: a few
// dozen pencil flecks in the grain, a hand-ruled line under the title bar,
// and three large faint doodles half out of the corners. It is painted
// before the bar and the page, so everything else sits over it.
func sketchBackdrop(c *ui.Context, tk design.Palette, topH float32) {
	winW, winH := c.Size()
	lay := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).IgnoreInput(true)
	lay.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 10 || r.H < 10 {
			return
		}
		// Paper grain: sparse, tiny, irregular flecks.
		for i := 0; i < 72; i++ {
			f := float32(i)
			x := c01(skNoise(f*1.31, 0.7)) * (r.W - 24)
			y := c01(skNoise(f*2.17, 4.1)) * (r.H - 24)
			rad := float32(0.5) + 0.85*c01(skNoise(f*3.3, 8.2))
			alpha := 0.022 + 0.034*c01(skNoise(f*0.9, 2.2))
			p.Fill(ui.Rect{X: r.X + 12 + x, Y: r.Y + 12 + y, W: rad * 2, H: rad * 2}, withAlpha(tk.Ink, alpha), rad)
		}
		// A ruled pencil line under the title bar.
		y := topH + 0.5
		skLineStroke(p, r.X+14, y, r.X+r.W-14, y, 1.0, 3.7, 1.5, skOpaque(tk.Bg, tk.Ink, 0.26))
		skLineStroke(p, r.X+22, y+2.2, r.X+r.W-40, y+2.0, 1.2, 8.9, 0.8, skOpaque(tk.Bg, tk.Ink, 0.12))
	})
	lay.Children(func() {
		// Large, faint corner doodles: present as texture, never as content.
		skPin(c, sketchSpiral, 148, 148, -34, winH-126, false, tk.Muted, 0.12, -10)
		skPin(c, sketchFlower, 74, 88, winW-64, winH-98, false, tk.Muted, 0.14, 8)
		skPin(c, sketchStarBig, 54, 54, winW-92, 74, false, tk.Muted, 0.10, 12)
		skPin(c, sketchPlane, 96, 70, 116, winH-112, false, tk.Muted, 0.09, -4)
	})
}

// sketchPageTitle is a page's own name, with a small hand-drawn emblem
// pinned beside it in the sketch theme. Every other look gets the plain
// title, so a page header needs no branch of its own.
func sketchPageTitle(c *ui.Context, tk design.Palette, title string, art *ui.SVG, w, h, rotate float32) {
	if !tk.Sketch || art == nil {
		text(c, title, design.SizeTitle, 700, tk.Text)
		return
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		text(c, title, design.SizeTitle, 700, tk.Text)
		ui.Image(c, art).Size(w, h).TextColor(tk.Accent).Opacity(0.82).Rotate(rotate).IgnoreInput(true)
	})
}

// c01 maps noise in [-1, 1] to [0, 1].
func c01(v float32) float32 {
	return min(1, max(0, v*0.5+0.5))
}

// skRule is a horizontal hand-drawn divider, used where the app wants a
// separator that looks ruled with a pencil rather than filled with a
// rectangle.
func skRule(c *ui.Context, tk design.Palette) ui.Element {
	rule := ui.Box(c).FillWidth().Height(3)
	rule.Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + r.H/2
		skLineStroke(p, r.X, y, r.X+r.W, y, 0.9, 2.9+float32(int(r.W*0.03)), 1.4, skOpaque(tk.Bg, tk.Ink, 0.26))
	})
	return rule
}

// ---------------------------------------------------------------------------
// The doodle box. Every drawing is stroke-first, in currentColor, so one SVG
// takes the colour of the spot it is pinned to: pencil grey, terracotta, or
// the green of a right answer.

var sketchPencil = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 46" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M4 37 C 12 31 18 41 27 36 S 41 30 48 37"/>
<path d="M54 39 C 60 35 66 40 72 36"/>
<path d="M56 38 L63.4 26.6 L96 8.6 Q100.4 6.4 103.4 11.2 Q106 15.8 101.8 19.2 L69 38.8 Z"/>
<path d="M63.4 26.6 L70 38.4"/>
<path d="M56 38 L60.8 34.1"/>
<path d="M94.8 12.4 L102 21.4"/>
<path d="M66 28.4 L97.4 11.6" stroke-width="1" opacity="0.5"/>
</svg>`))

var sketchStar = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
<path d="M16 3.4 L19.7 12.1 L29 13.1 L21.9 19.2 L24.2 28.4 L16.1 23.3 L7.8 28.3 L10.3 19.1 L3.2 12.9 L12.5 12.2 Z"/>
<path d="M15.2 7.2 L17 11.6 M25.8 14.4 L22.5 17.3 M21.4 25.2 L19.4 22.2" stroke-width="0.9" opacity="0.55"/>
</svg>`))

// sketchStarBig is the same star with a more generous viewbox for corner
// doodles; the geometry is shared with sketchStar by hand.
var sketchStarBig = sketchStar

var sketchSpark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
<path d="M12 2.4 C 12.7 7.4 16.1 10.8 21.4 11.8 C 16.3 12.5 12.9 16 12.2 21.5 C 11.5 16.2 8.1 12.7 2.7 12 C 8 11.3 11.4 7.6 12 2.4 Z"/>
</svg>`))

var sketchArrow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 84 52" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M4 38 C 18 18 38 9 55 17 C 65 22 71 30 75 40"/>
<path d="M63 36 L75 41 L78 27"/>
</svg>`))

var sketchSquiggle = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 140 16" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
<path d="M4 7 C 14 2 22 12 34 7 S 56 2 70 7 S 92 12 108 5 S 128 3 136 8"/>
<path d="M16 12.5 C 30 9 46 14 62 10.5 S 94 8 116 12" stroke-width="1.2" opacity="0.55"/>
</svg>`))

var sketchTape = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 84 26">
<path d="M2 4 L6 8 L2 12 L6 16 L2 20 L6 24 L78 24 L82 20 L78 16 L82 12 L78 8 L82 4 Z" fill="currentColor" fill-opacity="0.62"/>
<path d="M18 5 L10 23 M37 5 L29 23 M56 5 L48 23 M75 5 L67 23" stroke="#FFF9EC" stroke-opacity="0.65" stroke-width="3.4" fill="none"/>
<path d="M6 24 L78 24 L82 20 L78 16 L82 12 L78 8 L82 4 L6 4" fill="none" stroke="currentColor" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round" opacity="0.7"/>
</svg>`))

var sketchClip = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 56" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M8 18 V43 C8 49 16 49 16 43 V13 C16 4 6 4 6 13 V45 C6 55 20 55 20 45 V19"/>
<path d="M8.4 18 V42" stroke-width="0.8" opacity="0.45"/>
</svg>`))

var sketchBook = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 68 56" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M34 14 C 26 8.6 16 7.6 7 9.4 L7 42 C 16 40 26 41 34 46.4 C 42 41 52 40 61 42 L61 9.4 C 52 7.6 42 8.6 34 14 Z"/>
<path d="M34 14 V46"/>
<path d="M13 17.5 C 18 16.6 23 17.4 28 19.4 M13 24 C 18 23.2 23 24 28 26 M13 30.5 C 18 29.7 23 30.5 28 32.5"/>
<path d="M40 19.4 C 45 17.4 50 16.6 55 17.5 M40 26 C 45 24 50 23.2 55 24"/>
<path d="M46 2.6 C 46.4 5 48.4 7 51 7.4 C 48.4 7.8 46.5 9.8 46.2 12.4 C 45.8 9.9 43.8 7.9 41.2 7.5 C 43.8 7.1 45.6 5.2 46 2.6 Z" stroke-width="1.4"/>
</svg>`))

var sketchBulb = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 60" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M24 2.4 V7 M8.4 9.4 L11.8 12.4 M39.6 9.4 L36.2 12.4 M2.4 25 H7 M41 25 H45.6"/>
<path d="M24 44 C 14 44 8.6 36 10.8 27 C 12.8 17 20 10 25 10 C 35 10 41 19 39 29 C 37.8 35 34 39 31 44 Z"/>
<path d="M19 45 H30 M20 49.4 H29 M22 53.6 H27"/>
<path d="M20 34 C 22 30 24 33 25 29 C 26 33 28 31 29 34" stroke-width="1.4"/>
<path d="M16 24 C 16.8 18 20 14.6 24 13.6" stroke-width="1" opacity="0.5"/>
</svg>`))

var sketchPlane = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 70 52" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M6 24 L62 5 L43 46 L32 30 Z"/>
<path d="M32 30 L62 5"/>
<path d="M32 30 L31 42 L37.4 35.4"/>
<path d="M4 42 C 9 46 15 45 21 41" stroke-width="1.4" stroke-dasharray="2 5"/>
</svg>`))

var sketchFlower = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 54" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
<path d="M22 50 C 22 40 19 31 22 24"/>
<path d="M21 42 C 13 40 9 34 10 30 C 16 31 20 36 21 42 Z"/>
<g><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<g transform="rotate(60 22 18)"><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<g transform="rotate(120 22 18)"><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<g transform="rotate(180 22 18)"><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<g transform="rotate(240 22 18)"><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<g transform="rotate(300 22 18)"><path d="M22 17 C 17 11 18 4 22 3 C 26 4 27 11 22 17 Z"/></g>
<circle cx="22" cy="18" r="2.6" fill="currentColor" stroke="none"/>
</svg>`))

var sketchSpiral = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M32 32 C 34 30 37 32 36 36 C 34 42 26 42 23 36 C 19 28 26 20 34 20 C 44 20 50 30 46 40 C 42 52 26 54 16 46 C 4 36 8 16 22 8 C 32 2 46 4 54 12"/>
<path d="M29 36 C 29.4 34.6 31 34.8 31.4 36.4" stroke-width="1.2" opacity="0.6"/>
</svg>`))

var sketchSeal = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round">
<circle cx="32" cy="32" r="26" stroke-width="4.2" stroke-dasharray="0.1 6.2"/>
<circle cx="32" cy="32" r="20" stroke-width="1.6"/>
<path d="M32 22.6 L35 29.4 L42.4 30.2 L36.9 35.1 L38.5 42.4 L32 38.7 L25.5 42.4 L27.1 35.1 L21.6 30.2 L29 29.4 Z" stroke-width="1.6"/>
</svg>`))

var sketchCheck = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
<path d="M24 5 C 37 4 44 14 43 25 C 42 37 31 44 21 42 C 10 40 4 30 6 20 C 8 10 17 5 26 6 C 34 7 40 14 40 22"/>
<path d="M15 25 L22 32.4 L34.4 15.6"/>
</svg>`))

var sketchCross = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
<path d="M24 5 C 37 4 44 14 43 25 C 42 37 31 44 21 42 C 10 40 4 30 6 20 C 8 10 17 5 26 6 C 34 7 40 14 40 22"/>
<path d="M17 17 L31.4 31.6 M31.6 17 L16.8 31.2"/>
</svg>`))

var sketchSun = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 44" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M22 13.6 C 27.2 13 32 17 31.8 22.2 C 31.6 27.6 27 31.8 21.6 31.4 C 16.6 31 12.6 26.4 13.2 21.4 C 13.8 16.6 17.8 13.6 22 13.6 Z"/>
<path d="M22 3.6 V8.6 M22 35.4 V40.6 M3.6 22 H8.6 M35.4 22 H40.6 M9 9 L12.6 12.6 M31.4 31.4 L35 35 M35 9 L31.4 12.6 M12.6 31.4 L9 35"/>
</svg>`))

var sketchHeart = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 34 34" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M17 28.4 C 8.6 22 4.2 15.8 7.2 10.6 C 10 5.8 15 7.8 17 12.4 C 19.2 7.6 24 5.8 27 10.6 C 30 15.8 25.6 22 17 28.4 Z"/>
</svg>`))

var sketchMusic = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 34 34" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M13 24.6 V7.4 L27 4.6 V21.4"/>
<path d="M13 12.4 L27 9.6"/>
<ellipse cx="9" cy="25.6" rx="4.2" ry="3.2" transform="rotate(-18 9 25.6)"/>
<ellipse cx="23" cy="22.4" rx="4.2" ry="3.2" transform="rotate(-18 23 22.4)"/>
</svg>`))

var sketchCup = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M8 17 H33 L30 39 C 29.8 41.4 27.8 42.6 25.4 42.6 H15.6 C 13.2 42.6 11.2 41.4 11 39 Z"/>
<path d="M33 21 C 41.6 20.6 42.4 32.4 31.4 32.4"/>
<path d="M16 12 C 14 9 18 7 16 3.6 M23 12 C 21 9 25 7 23 3.6" stroke-width="1.5"/>
<path d="M13 21.4 H29" stroke-width="1" opacity="0.45"/>
</svg>`))

var sketchZig = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 92 16" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
<path d="M2 11 L10 5 L18 11 L26 5 L34 11 L42 5 L50 11 L58 5 L66 11 L74 5 L82 11"/>
<path d="M88 6 C 88.3 8 89.8 9.4 91.4 9.8 C 89.8 10.1 88.4 11.4 88.1 13.4 C 87.8 11.5 86.4 10.2 84.8 9.9 C 86.4 9.6 87.7 8.2 88 6 Z" stroke-width="1.3"/>
</svg>`))

var sketchDots = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 12" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round">
<path d="M4 7 L4.4 7 M13 5 L13.4 5 M22 8 L22.4 8 M31 5.4 L31.4 5.4 M40 7.4 L40.4 7.4 M46 5.6 L46.4 5.6"/>
</svg>`))

var sketchLeaf = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 34 34" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
<path d="M6 28 C 6 15 15 6 28 5 C 28 18 20 27 8 28"/>
<path d="M6 28 C 12 21 18 15 25 9"/>
<path d="M13 21 L12 15 M18 16 L24 16.4" stroke-width="1.2" opacity="0.6"/>
</svg>`))

var sketchCorner = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 44" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
<path d="M4 38 C 4.6 19 15 5.6 38 4.6"/>
<path d="M10 30 C 11 20 17 12 26 9" stroke-width="1.2" opacity="0.55"/>
<path d="M34 9 C 37 8 40 8.6 42 11" stroke-width="1.4"/>
</svg>`))
