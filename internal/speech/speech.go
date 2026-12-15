// Package speech reads English aloud with the operating system's own voice.
//
// The interface is deliberately narrow — a voice, a rate, say, stop — so the
// platform files behind it can change without touching a line of the
// interface. macOS speaks through `say`, the same engine the system's own
// apps use; other platforms answer the same calls with nothing for now, and
// gain a real voice when Lilt ships there.
package speech

import (
	"strings"
	"sync"
	"unicode"
)

// Voice is one of the system's voices.
type Voice struct {
	// ID is the name the system knows the voice by, as `say` wants it.
	ID string
	// Name is how the voice reads on a menu.
	Name string
	// Locale is the language and region, such as "en_US".
	Locale string
}

// Label is how a voice reads in a settings list.
func (v Voice) Label() string {
	name := v.Name
	if v.Locale != "" {
		return name + " · " + strings.ReplaceAll(v.Locale, "_", "-")
	}
	return name
}

// Speaker reads text aloud. It is safe for concurrent use, and it is
// deliberately impatient: saying something new stops whatever is still
// being said, because in a lesson a tap means "this one, now".
type Speaker struct {
	mu    sync.Mutex
	voice string
	rate  int
	stop  func()
	muted bool
	// gen counts every new sound asked for, so a clip that was still
	// downloading when the learner moved on does not play over the newer one.
	gen uint64
}

// New returns a speaker reading at a teacher's pace.
func New() *Speaker {
	return &Speaker{rate: 150}
}

// SetVoice chooses the system voice by its name; empty asks for the
// system's default for English.
func (s *Speaker) SetVoice(name string) {
	s.mu.Lock()
	s.voice = name
	s.mu.Unlock()
}

// Voice is the chosen voice.
func (s *Speaker) Voice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voice
}

// SetRate sets the pace in words a minute, held between 80 and 260 so that
// a slip of a slider cannot make the voice unintelligible.
func (s *Speaker) SetRate(wpm int) {
	if wpm < 80 {
		wpm = 80
	}
	if wpm > 260 {
		wpm = 260
	}
	s.mu.Lock()
	s.rate = wpm
	s.mu.Unlock()
}

// Rate is the pace in words a minute.
func (s *Speaker) Rate() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rate
}

// SetMuted stops the speaker from making a sound, for a test or for a
// learner who wants the app quiet.
func (s *Speaker) SetMuted(on bool) {
	s.mu.Lock()
	s.muted = on
	s.mu.Unlock()
	if on {
		s.Stop()
	}
}

// Say reads text at the current voice and rate, replacing whatever is being
// read. It returns at once; the voice runs on its own.
func (s *Speaker) Say(text string) {
	text = Clean(text)
	if text == "" {
		return
	}
	s.mu.Lock()
	muted := s.muted
	s.mu.Unlock()
	if muted {
		return
	}
	s.mu.Lock()
	voice, rate, stop := s.voice, s.rate, s.stop
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	s.mu.Lock()
	s.gen++
	s.stop = speak(text, voice, rate)
	s.mu.Unlock()
}

// Stop ends whatever is being read.
func (s *Speaker) Stop() {
	s.mu.Lock()
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// Clean strips what a voice should not read out: the phonetic hint in
// brackets, the gap of a fill-in-the-blank, and repeated whitespace.
func Clean(text string) string {
	var b strings.Builder
	depth := 0
	for _, r := range text {
		switch r {
		case '[':
			depth++
			continue
		case ']':
			if depth > 0 {
				depth--
				continue
			}
		}
		if depth > 0 {
			continue
		}
		if r == '▁' {
			b.WriteRune(' ')
			continue
		}
		// Whitespace that is not a newline still separates words, so it
		// becomes a space; dropping it would run two words together.
		if r == '\t' || r == '\r' {
			b.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) && r != '\n' {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
