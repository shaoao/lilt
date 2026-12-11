package sfx

import "testing"

// TestKeySoundsAreAudible guards the one bug this layer had: the switch
// recordings are quiet files, and played as they are they were silent under
// a key's volume. Every switch must arrive normalised, not merely decoded.
func TestKeySoundsAreAudible(t *testing.T) {
	if len(keySwitches) < 10 {
		t.Fatalf("%d switches carried, want the whole shelf", len(keySwitches))
	}
	for _, sw := range keySwitches {
		data, err := keyFiles.ReadFile("keys/" + sw.file)
		if err != nil {
			t.Fatalf("%s: %v", sw.name, err)
		}
		samples, channels, rate, err := keySamples(data)
		if err != nil {
			t.Fatalf("%s: decode: %v", sw.name, err)
		}
		if channels < 1 || rate <= 0 || len(samples) == 0 {
			t.Fatalf("%s: empty sound: %d channels at %d Hz, %d samples",
				sw.name, channels, rate, len(samples))
		}
		if peak := peakOf(samples); peak < .85 || peak > .95 {
			t.Errorf("%s: peak %.3f, want about .9", sw.name, peak)
		}
	}
}
