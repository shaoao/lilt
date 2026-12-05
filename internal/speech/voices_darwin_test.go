//go:build darwin

package speech

import "testing"

// TestVoicesAreFound checks that the system's voices are actually reachable
// and enumerated. An empty list would leave the voice menu with nothing but
// the default and the whole read-aloud feature silently degraded.
func TestVoicesAreFound(t *testing.T) {
	vs := Voices()
	if len(vs) < 3 {
		t.Fatalf("only %d English voices found", len(vs))
	}
	for _, v := range vs {
		if v.ID == "" || v.Name == "" {
			t.Errorf("voice with no name: %+v", v)
		}
		if len(v.Locale) != 5 || v.Locale[2] != '_' {
			t.Errorf("voice %q has locale %q", v.Name, v.Locale)
		}
		if novelty[v.Name] {
			t.Errorf("a joke voice was offered: %q", v.Name)
		}
	}
	if id := DefaultVoice(); id == "" {
		t.Error("no default voice")
	}
}

// TestParseVoice reads the shape of `say -v ?` without running it.
func TestParseVoice(t *testing.T) {
	line := "Samantha            en_US    # Hello, my name is Samantha."
	v, ok := parseVoice(line)
	if !ok {
		t.Fatal("a normal line was rejected")
	}
	if v.ID != "Samantha" || v.Locale != "en_US" {
		t.Errorf("parsed %+v", v)
	}
	if _, ok := parseVoice("Bad News            en_US    # Boo"); ok {
		t.Error("a joke voice was accepted")
	}
	if _, ok := parseVoice(""); ok {
		t.Error("an empty line was accepted")
	}
}
