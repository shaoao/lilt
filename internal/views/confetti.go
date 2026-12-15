package views

import (
	"image"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The result's confetti is a small physics toy rather than a CSS effect:
// each scrap is an irregular slip of paper with its own launch velocity,
// drag, tumble and flutter, rolled fresh on every settlement so no two
// rounds scatter the same way.
//
// Every scrap is painted as one small pre-rendered paper stamp moved by a
// transform, not as a polygon path: a path changes every frame and has to
// be rasterised as a fresh coverage mask each time, which is what made the
// burst stutter. A stamp is uploaded once, then only blended, so seventy of
// them cost a fraction of a millisecond to lay down and the burst leaves as
// smoothly as it arrived.
//
// The seed is mixed from the clock and the round number, so two rounds a
// second apart differ and a round replayed in the same instant still does
// not repeat. The pieces themselves are plain values, so the whole toss is
// deterministic from its seed and can be tested.

const (
	confettiDur     = 1550 * time.Millisecond
	confettiCount   = 72
	confettiGravity = 1180.0
)

// confettiPiece is one scrap of paper, in window points and seconds.
type confettiPiece struct {
	// shape picks one of the paper outlines; they mix torn corners,
	// triangles and curled ribbons so the pile has no repeating silhouette.
	shape int
	// x, y are the launch point from the middle of the card, in points.
	x, y float32
	// vx, vy are the launch velocity in points a second.
	vx, vy float32
	// size is the scrap's half-extent in points; aspect stretches it one
	// way.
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
// construction: the outline is picked from a mixed set of torn corners,
// triangles and bent ribbons, and each scrap gets its own size, stretch,
// spin and flutter.
func rollConfetti(seed uint64, n int) []confettiPiece {
	rng := rand.New(rand.NewSource(int64(seed)))
	out := make([]confettiPiece, n)
	for i := range out {
		p := &out[i]
		p.shape = rng.Intn(len(confettiShapes))
		// A small clear space in the middle so the burst reads as a ring
		// opening outward rather than a clump.
		angle := rng.Float64() * 2 * math.Pi
		radius := 18 + rng.Float64()*64
		p.x = float32(math.Cos(angle) * radius)
		p.y = float32(math.Sin(angle)*radius*0.40 + 30)
		// Upward more than sideways: the burst leaps and then falls.
		spread := (rng.Float64() - 0.5) * 2
		p.vx = float32(spread * (280 + rng.Float64()*360))
		p.vy = float32(-(380 + rng.Float64()*600))
		p.size = float32(8.5 + rng.Float64()*8.5)
		p.aspect = float32(0.62 + rng.Float64()*0.95)
		p.angle = float32(rng.Float64() * 360)
		p.spin = float32((rng.Float64()*2 - 1) * 540)
		p.tumble = float32(rng.Float64() * 2 * math.Pi)
		p.tumbleRate = float32(4 + rng.Float64()*11)
		p.sway = float32(4 + rng.Float64()*18)
		p.swayHz = float32(1.2 + rng.Float64()*2.4)
		p.swayPhase = float32(rng.Float64() * 2 * math.Pi)
		p.delay = float32(rng.Float64() * 0.09)
		p.color = rng.Intn(6)
		p.shade = float32(0.74 + rng.Float64()*0.26)
	}
	return out
}

// confettiShapes are the paper outlines, in unit coordinates: three torn
// polygons of uneven corners, a shard, two triangles, two bent ribbons, a
// thin strip and a five-corner offcut. Every one is asymmetric so no two
// sides read as a printed icon.
var confettiShapes = [][][2]float32{
	{{-0.92, -0.58}, {0.34, -0.86}, {0.98, 0.08}, {0.22, 0.76}, {-0.72, 0.48}},
	{{-0.76, -0.74}, {0.56, -0.66}, {0.88, 0.34}, {-0.08, 0.92}, {-0.94, 0.16}},
	{{-0.88, -0.30}, {-0.06, -0.92}, {0.84, -0.52}, {0.66, 0.52}, {-0.22, 0.88}, {-0.86, 0.44}},
	{{-0.94, 0.10}, {-0.18, -0.86}, {0.92, -0.22}, {0.22, 0.84}},
	{{-0.90, 0.48}, {-0.10, -0.84}, {0.88, -0.36}},
	{{-0.70, -0.78}, {0.94, 0.06}, {0.16, 0.86}},
	{{-1.0, -0.20}, {-0.42, -0.66}, {1.0, 0.12}, {0.38, 0.56}, {-0.30, 0.28}},
	{{-0.96, -0.10}, {-0.44, -0.52}, {-0.24, 0.54}, {-0.82, 0.32}},
	{{-0.98, 0.0}, {-0.30, -0.58}, {0.42, -0.12}, {1.0, -0.42}, {0.52, 0.34}, {-0.36, 0.62}},
	{{-0.80, -0.44}, {0.12, -0.88}, {0.96, -0.20}, {0.62, 0.66}, {-0.54, 0.72}},
}

// confettiStamps renders the outlines once into small white paper textures.
// A tint multiplies the paper into any palette colour, and the fold shades
// baked into the stamp follow the tint, so one set serves every theme.
var (
	confettiStampOnce sync.Once
	confettiStamps    []*ui.Bitmap
)

const confettiStampSize = 48

func confettiPaper() []*ui.Bitmap {
	confettiStampOnce.Do(func() {
		confettiStamps = make([]*ui.Bitmap, len(confettiShapes))
		for si, poly := range confettiShapes {
			img := image.NewNRGBA(image.Rect(0, 0, confettiStampSize, confettiStampSize))
			const half = float32(confettiStampSize) / 2
			const unit = 19.0
			inside := func(ux, uy float32) bool {
				hit := false
				for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
					xi, yi := poly[i][0]*unit, poly[i][1]*unit
					xj, yj := poly[j][0]*unit, poly[j][1]*unit
					if (yi > uy) != (yj > uy) && ux < (xj-xi)*(uy-yi)/(yj-yi)+xi {
						hit = !hit
					}
				}
				return hit
			}
			for py := 0; py < confettiStampSize; py++ {
				for px := 0; px < confettiStampSize; px++ {
					cov := 0
					for sy := 0; sy < 3; sy++ {
						for sx := 0; sx < 3; sx++ {
							ux := float32(px) - half + (float32(sx)+0.5)/3
							uy := float32(py) - half + (float32(sy)+0.5)/3
							if inside(ux, uy) {
								cov++
							}
						}
					}
					if cov == 0 {
						continue
					}
					// A fold down one diagonal gives the slip a lighter and
					// a shaded half, the way a real scrap catches light.
					shade := uint8(255)
					if float32(px)-half > (float32(py)-half)*0.55+3 {
						shade = 214
					}
					o := img.PixOffset(px, py)
					img.Pix[o], img.Pix[o+1], img.Pix[o+2] = shade, shade, shade
					img.Pix[o+3] = uint8(cov * 255 / 9)
				}
			}
			confettiStamps[si] = ui.NewBitmap(img)
		}
	})
	return confettiStamps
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
	stamps := confettiPaper()
	if len(stamps) == 0 {
		return
	}
	src := ui.Rect{W: confettiStampSize, H: confettiStampSize}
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
		ang := (q.angle + q.spin*t*float32(math.Exp(-0.55*float64(t))))
		// The paper flip: the scrap's short axis shrinks and grows as it
		// turns in the air. Never exactly zero, so it does not flicker out.
		flip := float32(math.Cos(float64(t*q.tumbleRate + q.tumble)))
		if flip > -0.10 && flip < 0.10 {
			flip = 0.10
			if math.Cos(float64(t*q.tumbleRate+q.tumble)) < 0 {
				flip = -0.10
			}
		}
		w, h := q.size*q.aspect, q.size
		col := cols[q.color%len(cols)]
		tint := ui.RGBA(col.R, col.G, col.B, float32(col.A)/255*q.shade*fade)
		stamp := stamps[q.shape%len(stamps)]
		tf := ui.Scaling(w/confettiStampSize, h*flip/confettiStampSize).Then(ui.Rotation(ang))
		p.Transform(tf, x, y, func() {
			p.ImageRegion(stamp, src,
				ui.Rect{X: -confettiStampSize / 2, Y: -confettiStampSize / 2, W: confettiStampSize, H: confettiStampSize},
				ui.ImageOptions{Tint: tint})
		})
	}
}
