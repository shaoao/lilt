// Package sfx is the small sound layer: a right answer, a wrong one, the
// chime that ends a run, and the switch under a typing key. The cues are
// synthesised once at start; the key sounds are four short recordings of a
// real switch, carried in the binary so the app never reads the disk to make
// a noise.
package sfx

import (
	"bytes"
	"embed"
	"io"
	"math"
	"sync"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

//go:embed keys/*
var keyFiles embed.FS

// keySwitches are the recordings, in the order the settings offer them, as
// qwerty.kaiyi.cool lists them. A file that fails to decode simply drops out.
var keySwitches = []struct{ name, file string }{
	{"Default", "default.mp3"},
	{"Alpacas", "alpacas.mp3"},
	{"Buckling Spring", "buckling-spring.mp3"},
	{"Cherry MX Blacks", "cherry-mx-blacks.mp3"},
	{"Cherry MX Blues", "cherry-mx-blues.mp3"},
	{"Cherry MX Browns", "cherry-mx-browns.mp3"},
	{"Gateron Black Inks", "gateron-black-inks.mp3"},
	{"Gateron Red Inks", "gateron-red-inks.mp3"},
	{"Holy Pandas", "holy-pandas.mp3"},
	{"Kailh Box Navies", "kailh-box-navies.mp3"},
	{"NovelKeys Creams", "novelkeys-creams.mp3"},
	{"SKCM Blue Alps", "skcm-blue-alps.mp3"},
	{"Topre", "topre.mp3"},
	{"Turquoise Tealios", "turquoise-tealios.mp3"},
}

const rate = 44100

// keySwitch is one recording the page can play under a key. The recordings
// are decoded on first use rather than all at start: a learner who never
// types should not carry fourteen decoded clips, and one who does only needs
// the switch they chose.
type keySwitch struct {
	name  string
	file  string
	once  sync.Once
	sound *audio.Sound
}

func (k *keySwitch) audio() *audio.Sound {
	k.once.Do(func() {
		data, err := keyFiles.ReadFile("keys/" + k.file)
		if err != nil {
			return
		}
		s, err := loadKey(data)
		if err != nil {
			return
		}
		k.sound = s
	})
	return k.sound
}

type kit struct {
	correct *audio.Sound
	wrong   *audio.Sound
	done    *audio.Sound
	keys    []keySwitch
}

var (
	once      sync.Once
	sounds    kit
	active    bool
	enabled   = true
	keyOn     = true
	keyChoice int
	keySeq    int
)

// Start builds the sounds and allows playback. Tests and headless runs never
// call it, so nothing tries to open an audio device there.
func Start() {
	once.Do(func() {
		sounds = kit{
			correct: render([]note{{freq: 1046.5, dur: .10, vol: .22}, {freq: 1318.5, at: .055, dur: .14, vol: .20}, {freq: 1568, at: .11, dur: .16, vol: .14}}),
			wrong:   render([]note{{freq: 246.9, dur: .10, vol: .20}, {freq: 185, at: .085, dur: .16, vol: .18}}),
			done: render([]note{
				{freq: 523.25, dur: .12, vol: .18},
				{freq: 659.25, at: .07, dur: .12, vol: .18},
				{freq: 783.99, at: .14, dur: .14, vol: .18},
				{freq: 1046.5, at: .22, dur: .26, vol: .16},
			}),
		}
		// Key switches, in the order the settings offer them. Decoding is
		// lazy: a file that fails to load simply falls silent rather than
		// the app failing to open, and unused recordings cost no memory.
		for _, sw := range keySwitches {
			sounds.keys = append(sounds.keys, keySwitch{name: sw.name, file: sw.file})
		}
	})
	active = true
}

// SetEnabled is the settings switch. It is safe to call at any time.
func SetEnabled(v bool) { enabled = v }

// SetKeyEnabled is the typing page's own switch for the switch sound.
func SetKeyEnabled(v bool) { keyOn = v }

// SetKeyChoice picks which recording the key uses.
func SetKeyChoice(i int) { keyChoice = i }

// loadKey decodes one switch recording and brings it up to a usable level.
// The files are recorded quietly — a peak around 0.1 — so at the volume a
// key should play, they were inaudible; normalising puts every switch on the
// same footing instead of making the choice a choice of loudness.
func loadKey(data []byte) (*audio.Sound, error) {
	samples, channels, rate, err := keySamples(data)
	if err != nil {
		return nil, err
	}
	return audio.NewSound(rate, channels, samples), nil
}

// keySamples decodes a recording, normalised to a peak of .9.
func keySamples(data []byte) ([]float32, int, int, error) {
	d, _, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	channels := min(d.Channels(), 2)
	if channels < 1 || d.SampleRate() <= 0 {
		return nil, 0, 0, audio.ErrFormat
	}
	var samples []float32
	buf := make([]float32, 4096/channels*channels)
	for {
		n, err := d.Read(buf)
		n -= n % channels
		samples = append(samples, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, 0, err
		}
		if n == 0 {
			return nil, 0, 0, io.ErrNoProgress
		}
	}
	normalize(samples, .9)
	return samples, channels, d.SampleRate(), nil
}

// normalize scales samples so their loudest moment is target.
func normalize(samples []float32, target float32) {
	if peak := peakOf(samples); peak > 0 {
		scale := target / peak
		for i := range samples {
			samples[i] *= scale
		}
	}
}

// peakOf is the largest absolute sample.
func peakOf(samples []float32) float32 {
	peak := float32(0)
	for _, v := range samples {
		if a := float32(math.Abs(float64(v))); a > peak {
			peak = a
		}
	}
	return peak
}

// KeyNames lists the switches the settings offer, in setting order.
func KeyNames() []string {
	names := make([]string, 0, len(keySwitches))
	for _, sw := range keySwitches {
		names = append(names, sw.name)
	}
	return names
}

// Key is one switch under one key. It is quieter than the answer cues and
// varies a hair in pitch, because a key press that sounds identical every
// time reads as a machine rather than a keyboard.
func Key() {
	if !active || !keyOn || len(sounds.keys) == 0 {
		return
	}
	keySeq++
	playKey(sounds.keys[keyIndex()].audio())
}

// Preview plays the chosen switch once, whether or not the page's own
// switch is on: it is what the settings panel uses to let a learner hear
// what they just picked.
func Preview() {
	if len(sounds.keys) == 0 {
		return
	}
	keySeq++
	playKey(sounds.keys[keyIndex()].audio())
}

// keyIndex is the chosen switch, kept inside the recordings that decoded.
func keyIndex() int {
	if keyChoice < 0 || keyChoice >= len(sounds.keys) {
		return 0
	}
	return keyChoice
}

// playKey starts one switch at the level keys are played at.
func playKey(s *audio.Sound) {
	if s == nil {
		return
	}
	if p := s.Play(); p != nil {
		p.SetVolume(.75)
		p.SetSpeed(.97 + float64(keySeq%3)*.02)
	}
}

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
