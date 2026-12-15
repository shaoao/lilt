package views

import (
	"math"
	"math/rand"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The result's confetti is a small physics toy rather than a CSS effect:
// each scrap is an irregular polygon with its own launch velocity, drag,
// tumble and flutter, rolled fresh on every settlement so no two rounds
// scatter the same way. All the scraps are painted by one callback on one
// surface, which is what keeps a busy burst at a steady frame rate.
//
// The seed is mixed from the clock and the round number, so two rounds a
// second apart differ and a round replayed in the same instant still does
// not repeat. The pieces themselves are plain values, so the whole toss is
// deterministic from its seed and can be tested.

const (
	confettiDur     = 1550 * time.Millisecond
	confettiCount   = 64
	confettiGravity = 1180.0
)

// confettiPiece is one scrap of paper, in window points and seconds.
type confettiPiece struct {
	// pts is the local outline, roughly fitting the unit circle. n is how
	// many points of it are used: 3 a torn corner, 4–6 an irregular scrap.
	pts [6][2]float32
	n   int
	// x, y are the launch point from the middle of the card, in points.
	x, y float32
	// vx, vy are the launch velocity in points a second.
	vx, vy float32
	// size is the scrap's half-extent in points; aspect stretches it one
	// way; bend is how far a ribbon curves.
	size, aspect float32
	// angle and spin are in degrees and degrees a second.
	angle, spin float32
	// tumble and tumbleRate give the scrap a paper flip around its long
	// axis, which is what makes a scrap look like paper rather than a dot.
	tumble, tumbleRate float32
	// sway, swayHz and swayPhase are the sideways flutter of falling paper.
	sway, swayHz, swayPhase float32
	// delay lets a few scraps leave a hair after the first ones.
	delay float32
	// color is an index into the palette's confetti colours; shade scales
	// its opacity.
	color int
	shade float32
}

// tossConfetti rolls this round's scraps. It must be called on the drawing
// thread when a result lands.
func (a *App) tossConfetti() {
	seed := uint64(time.Now().UnixNano()) ^ (a.typingResultRun * 0x9E3779B97F4A7C15)
	a.burstSeed = seed
	a.burstPieces = rollConfetti(seed, confettiCount)
}

// confettiColors is the short list a scrap draws from: the palette's own
// accent and the three meaning colours, so the celebration belongs to the
// theme instead of importing a fixed party palette.
func confettiColors(tk design.Palette) []ui.Color {
	return []ui.Color{tk.Accent, tk.Warm, tk.Success, tk.Error, tk.Text, tk.Muted}
}

// rollConfetti builds n scraps from a seed. The shapes are irregular by
// construction: every vertex sits at its own angle and radius, triangles
// and bent ribbons mix in with quads, and each scrap gets its own size,
// stretch, spin and flutter.
func rollConfetti(seed uint64, n int) []confettiPiece {
	rng := rand.New(rand.NewSource(int64(seed)))
	out := make([]confettiPiece, n)
	for i := range out {
		p := &out[i]
		switch k := rng.Intn(10); {
		case k < 5:
			// Torn scrap: four to six corners at uneven angles.
			p.n = 4 + rng.Intn(3)
			base := rng.Float64() * 2 * math.Pi
			for j := 0; j < p.n; j++ {
				ang := base + float64(j)/float64(p.n)*2*math.Pi + (rng.Float64()-0.5)*0.55
				rad := 0.72 + rng.Float64()*0.5
				p.pts[j] = [2]float32{float32(math.Cos(ang) * rad), float32(math.Sin(ang) * rad)}
			}
		case k < 8:
			// A torn triangle.
			p.n = 3
			base := rng.Float64() * 2 * math.Pi
			for j := 0; j < 3; j++ {
				ang := base + float64(j)*2*math.Pi/3 + (rng.Float64()-0.5)*0.9
				rad := 0.75 + rng.Float64()*0.5
				p.pts[j] = [2]float32{float32(math.Cos(ang) * rad), float32(math.Sin(ang) * rad)}
			}
		default:
			// A curled ribbon: two edges of a bent strip.
			p.n = 6
			bend := (rng.Float64() - 0.5) * 0.9
			const stations = 3
			var top, bottom [stations][2]float32
			for j := 0; j < stations; j++ {
				s := float32(j)/(stations-1)*2 - 1
				cy := float32(bend)*(1-s*s) - 0.1
				half := float32(0.16 + 0.07*rng.Float64())
				top[j] = [2]float32{s, cy - half}
				bottom[j] = [2]float32{s, cy + half}
			}
			for j := 0; j < stations; j++ {
				p.pts[j] = top[j]
			}
			for j := 0; j < stations; j++ {
				p.pts[stations+j] = bottom[stations-1-j]
			}
		}
		// A small clear space in the middle so the burst reads as a ring
		// opening outward rather than a clump.
		angle := rng.Float64() * 2 * math.Pi
		radius := 18 + rng.Float64()*58
		p.x = float32(math.Cos(angle) * radius)
		p.y = float32(math.Sin(angle)*radius*0.48 + 34)
		// Upward more than sideways: the burst leaps and then falls.
		spread := (rng.Float64() - 0.5) * 2
		p.vx = float32(spread * (270 + rng.Float64()*330))
		p.vy = float32(-(360 + rng.Float64()*560))
		p.size = float32(6.5 + rng.Float64()*6.5)
		p.aspect = float32(0.62 + rng.Float64()*0.85)
		p.angle = float32(rng.Float64() * 360)
		p.spin = float32((rng.Float64()*2 - 1) * 520)
		p.tumble = float32(rng.Float64() * 2 * math.Pi)
		p.tumbleRate = float32(4 + rng.Float64()*11)
		p.sway = float32(4 + rng.Float64()*16)
		p.swayHz = float32(1.2 + rng.Float64()*2.2)
		p.swayPhase = float32(rng.Float64() * 2 * math.Pi)
		p.delay = float32(rng.Float64() * 0.085)
		p.color = rng.Intn(6)
		p.shade = float32(0.72 + rng.Float64()*0.28)
	}
	return out
}

// drawConfetti paints the scraps at the elapsed time. The motion is a
// closed-form integration: horizontal drag bleeds speed quickly, vertical
// drag is lighter so gravity takes over, flutter rides on top, and the last
// quarter of the burst fades out with a smoothstep so nothing snaps off.
func drawConfetti(p *ui.Painter, r ui.Rect, tk design.Palette, pieces []confettiPiece, elapsed, dur time.Duration) {
	if len(pieces) == 0 || r.W <= 0 {
		return
	}
	total := float32(dur.Seconds())
	tNow := float32(elapsed.Seconds())
	cx, cy := r.X+r.W/2, r.Y+min(r.H*0.30, 260)
	cols := confettiColors(tk)
	for i := range pieces {
		q := &pieces[i]
		t := tNow - q.delay
		if t <= 0 {
			continue
		}
		fade := float32(1)
		if k := tNow / total; k > 0.72 {
			u := min(1, (k-0.72)/0.28)
			fade = 1 - u*u*(3-2*u)
		}
		if fade <= 0.004 {
			continue
		}
		// Horizontal travel with drag, vertical travel with lighter drag
		// plus gravity. exp(-k t) is the analytic solution, so a dropped
		// frame never changes the path.
		const kh, kv = 2.1, 0.85
		dx := q.vx * (1 - float32(math.Exp(-kh*float64(t)))) / kh
		dy := q.vy*(1-float32(math.Exp(-kv*float64(t))))/kv + float32(0.5*confettiGravity*t*t)
		// Flutter: sideways drift that grows as the scrap slows down.
		flutter := float32(math.Sin(float64(t*q.swayHz*2*math.Pi)+float64(q.swayPhase))) *
			q.sway * min(1, t*2.2)
		x := cx + q.x + dx + flutter
		y := cy + q.y + dy
		if y > r.Y+r.H+60 || x < r.X-60 || x > r.X+r.W+60 {
			continue
		}
		ang := (q.angle + q.spin*t*float32(math.Exp(-0.55*float64(t)))) * math.Pi / 180
		// The paper flip: the scrap's short axis shrinks and grows as it
		// turns in the air. Never exactly zero, so it does not flicker out.
		flip := float32(math.Cos(float64(t*q.tumbleRate + q.tumble)))
		if flip > -0.06 && flip < 0.06 {
			flip = 0.06
			if math.Cos(float64(t*q.tumbleRate+q.tumble)) < 0 {
				flip = -0.06
			}
		}
		sa, ca := float32(math.Sin(float64(ang))), float32(math.Cos(float64(ang)))
		sx, sy := q.size*q.aspect, q.size*flip
		path := &ui.Path{}
		for j := 0; j < q.n; j++ {
			lx := q.pts[j][0] * sx
			ly := q.pts[j][1] * sy
			px := x + lx*ca - ly*sa
			py := y + lx*sa + ly*ca
			if j == 0 {
				path.MoveTo(px, py)
			} else {
				path.LineTo(px, py)
			}
		}
		path.Close()
		col := cols[q.color%len(cols)]
		p.FillPath(path, ui.RGBA(col.R, col.G, col.B, float32(col.A)/255*q.shade*fade))
	}
}
