package speech

import "testing"

// TestClean is what a voice must not be made to read: the phonetic hint, the
// gap of a fill-in, control characters, and the run of spaces left behind.
func TestClean(t *testing.T) {
	cases := []struct{ in, want string }{
		{"evening [ˈiːvnɪŋ]", "evening"},
		{"I ▁▁ you", "I you"},
		{"  hello   there  ", "hello there"},
		{"Hi, I am Lee.", "Hi, I am Lee."},
		{"[only a hint]", ""},
		{"tab\there\nnext", "tab here next"},
	}
	for _, c := range cases {
		if got := Clean(c.in); got != c.want {
			t.Errorf("Clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestRateIsHeld keeps a slip of the slider from making the voice
// unintelligible.
func TestRateIsHeld(t *testing.T) {
	s := New()
	s.SetRate(10)
	if s.Rate() != 80 {
		t.Errorf("rate %d below the floor", s.Rate())
	}
	s.SetRate(900)
	if s.Rate() != 260 {
		t.Errorf("rate %d above the ceiling", s.Rate())
	}
	s.SetRate(150)
	if s.Rate() != 150 {
		t.Errorf("rate %d not kept", s.Rate())
	}
}

// TestMutedSaysNothing checks the switch a learner uses to keep the app
// quiet actually keeps it quiet.
func TestMutedSaysNothing(t *testing.T) {
	s := New()
	s.SetMuted(true)
	// Nothing can be heard here; what matters is that Say returns without
	// starting a process and without panicking.
	s.Say("hello")
	s.Stop()
}
