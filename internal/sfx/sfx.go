// Package sfx is the small sound layer: a click, a right answer, a wrong
// one, and the chime that ends a run. The sounds are synthesised once at
// start, so the app carries no audio files and never reads the disk to make
// a noise.
package sfx

import (
	"math"
	"sync"

	"github.com/egoist/mygo/audio"
)

const rate = 44100

type kit struct {
	click   *audio.Sound
	correct *audio.Sound
	wrong   *audio.Sound
	done    *audio.Sound
}

var (
	once    sync.Once
	sounds  kit
	active  bool
	enabled = true
)

// Start builds the sounds and allows playback. Tests and headless runs never
// call it, so nothing tries to open an audio device there.
func Start() {
	once.Do(func() {
		sounds = kit{
			click:   render([]note{{freq: 1500, dur: .035, vol: .16}, {freq: 980, at: .018, dur: .03, vol: .12}}),
			correct: render([]note{{freq: 1046.5, dur: .10, vol: .22}, {freq: 1318.5, at: .055, dur: .14, vol: .20}, {freq: 1568, at: .11, dur: .16, vol: .14}}),
			wrong:   render([]note{{freq: 246.9, dur: .10, vol: .20}, {freq: 185, at: .085, dur: .16, vol: .18}}),
			done: render([]note{
				{freq: 523.25, dur: .12, vol: .18},
				{freq: 659.25, at: .07, dur: .12, vol: .18},
				{freq: 783.99, at: .14, dur: .14, vol: .18},
				{freq: 1046.5, at: .22, dur: .26, vol: .16},
			}),
		}
	})
	active = true
}

// SetEnabled is the settings switch. It is safe to call at any time.
func SetEnabled(v bool) { enabled = v }

// Click is the soft tick under a button.
func Click() { play(sounds.click, .8) }

// Correct is the two-step rise under a right answer.
func Correct() { play(sounds.correct, 1) }

// Wrong is the low fall under a missed one.
func Wrong() { play(sounds.wrong, 1) }

// Done ends a run.
func Done() { play(sounds.done, .9) }

func play(s *audio.Sound, vol float64) {
	if !active || !enabled || s == nil {
		return
	}
	if p := s.Play(); p != nil {
		p.SetVolume(vol)
	}
}

type note struct {
	at    float64 // seconds into the cue
	dur   float64
	freq  float64
	vol   float64
	glide float64 // Hz added across the note, for a small bend
}

// render mixes a few sine notes into one mono buffer. A short attack and an
// exponential tail keep each note from clicking at its edges; the second
// harmonic is quiet enough to give the note a body without making it shrill.
func render(notes []note) *audio.Sound {
	end := 0.0
	for _, n := range notes {
		end = math.Max(end, n.at+n.dur)
	}
	buf := make([]float32, int(end*rate)+1)
	for _, n := range notes {
		start := int(n.at * rate)
		length := int(n.dur * rate)
		for i := 0; i < length && start+i < len(buf); i++ {
			t := float64(i) / rate
			env := math.Min(1, t/.006) * math.Exp(-3.2*t/n.dur)
			f := n.freq + n.glide*(t/n.dur)
			v := math.Sin(2*math.Pi*f*t) + .28*math.Sin(4*math.Pi*f*t)
			buf[start+i] += float32(v * env * n.vol)
		}
	}
	for i, v := range buf {
		buf[i] = max(-.95, min(.95, v))
	}
	return audio.NewSound(rate, 1, buf)
}
