package views

import (
	"testing"
	"time"

	"lilt/internal/listening"
)

// synthEnv builds a 20 ms-frame loudness envelope with the given voiced
// ranges (in seconds) and silence everywhere else.
func synthEnv(dur float64, voiced ...[2]float64) []float32 {
	n := int(dur * 1000 / followHopMS)
	env := make([]float32, n)
	for _, r := range voiced {
		for i := int(r[0] * 1000 / followHopMS); i < int(r[1]*1000/followHopMS) && i < n; i++ {
			if i >= 0 {
				env[i] = 0.25
			}
		}
	}
	return env
}

func TestSpeechWeightFollowsSyllables(t *testing.T) {
	if speechWeight("a") >= speechWeight("beautiful") {
		t.Fatal("a long word must weigh more than a single letter")
	}
	if speechWeight("cat") >= speechWeight("elephant") {
		t.Fatal("a multisyllable word must weigh more than a short one")
	}
	if speechWeight("...") != 0 {
		t.Fatal("punctuation must carry no speaking time")
	}
}

// A recording that reads its title first, pauses, and then reads the body
// must place the body after the pause, not where proportional spreading of
// the whole clip would put it.
func TestFollowTimelineSkipsTitleAndPause(t *testing.T) {
	const dur = 9.5
	env := synthEnv(dur, [2]float64{0.1, 2.4}, [2]float64{3.0, 9.0})
	title := "A Flower in a Pot"
	body := "Good morning everyone and welcome to our little lesson about growing a flower " +
		"at home today. We will water it every day and put it near the window so it can " +
		"see the sun and grow tall."
	tl := buildFollowTimeline(title, []string{body}, env, time.Duration(dur*float64(time.Second)))
	if tl == nil {
		t.Fatal("no timeline")
	}
	if tl.Duration != time.Duration(dur*float64(time.Second)) {
		t.Fatalf("duration %v", tl.Duration)
	}
	if len(tl.Words) != len(splitWords(body)) {
		t.Fatalf("words = %d, want %d", len(tl.Words), len(splitWords(body)))
	}
	first := tl.Words[0]
	if first.Start < 2950*time.Millisecond {
		t.Fatalf("body starts at %v, inside the title pause (want >= 2.95s)", first.Start)
	}
	if first.Start > 3200*time.Millisecond {
		t.Fatalf("body starts at %v, too late (want <= 3.2s)", first.Start)
	}
	last := tl.Words[len(tl.Words)-1]
	if last.End < 8800*time.Millisecond || last.End > 9100*time.Millisecond {
		t.Fatalf("body ends at %v, want about 9s", last.End)
	}
	prev := time.Duration(0)
	for i, sp := range tl.Words {
		if sp.Start < prev || sp.End < sp.Start {
			t.Fatalf("word %d span %v not ordered", i, sp)
		}
		prev = sp.End
	}
}

// Without a title, the words still follow the voiced part and skip the
// silence before the first word and after the last.
func TestFollowTimelineTrimsSilence(t *testing.T) {
	const dur = 4.0
	env := synthEnv(dur, [2]float64{1.0, 3.0})
	tl := buildFollowTimeline("", []string{"one two three four five"}, env, time.Duration(dur*float64(time.Second)))
	if tl == nil {
		t.Fatal("no timeline")
	}
	if tl.Words[0].Start < 900*time.Millisecond || tl.Words[0].Start > 1100*time.Millisecond {
		t.Fatalf("first word starts at %v, want about 1s", tl.Words[0].Start)
	}
	if last := tl.Words[len(tl.Words)-1]; last.End < 2900*time.Millisecond || last.End > 3100*time.Millisecond {
		t.Fatalf("last word ends at %v, want about 3s", last.End)
	}
}

func TestFollowTimelineWithoutEnvelopeIsLinear(t *testing.T) {
	tl := buildFollowTimeline("A Bench", []string{"I live in a block of flats."}, nil, 8*time.Second)
	if tl == nil || len(tl.Words) != 7 {
		t.Fatalf("timeline = %+v", tl)
	}
	// The title takes its slower share, so the body starts well after 0 and
	// the words run in order to the end of the clip.
	if tl.Words[0].Start <= time.Second {
		t.Fatalf("first body word starts at %v, want the title share before it", tl.Words[0].Start)
	}
	if end := tl.Words[len(tl.Words)-1].End; end != 8*time.Second {
		t.Fatalf("last word ends at %v, want 8s", end)
	}
	for i := 1; i < len(tl.Words); i++ {
		if tl.Words[i].Start < tl.Words[i-1].End {
			t.Fatalf("body words overlap at %d: %+v", i, tl.Words[i-1:i+1])
		}
	}
}

func TestFollowTimelineLitAndLines(t *testing.T) {
	env := synthEnv(4.0, [2]float64{0.2, 3.8})
	tl := buildFollowTimeline("", []string{"one two", "three four"}, env, 4*time.Second)
	a, b, ok := tl.line(1)
	if !ok || a != 2 || b != 4 {
		t.Fatalf("line 1 = %d..%d ok=%v", a, b, ok)
	}
	sp, ok := tl.span(1, 1)
	if !ok {
		t.Fatal("span missing")
	}
	mid := sp.Start + (sp.End-sp.Start)/2
	if got := tl.lit(1, 1, mid); got < 0.45 || got > 0.55 {
		t.Fatalf("lit at mid = %v, want about 0.5", got)
	}
	if got := tl.lit(1, 1, sp.Start-time.Millisecond); got != 0 {
		t.Fatalf("lit before start = %v", got)
	}
	if got := tl.lit(1, 1, sp.End+time.Millisecond); got != 1 {
		t.Fatalf("lit after end = %v", got)
	}
	if ln := tl.timelineLineAt(0); ln != -1 {
		t.Fatalf("line before speech = %d, want -1", ln)
	}
	if ln := tl.timelineLineAt(sp.End - time.Millisecond); ln != 1 {
		t.Fatalf("line at second line = %d, want 1", ln)
	}
	if _, _, ok := tl.line(2); ok {
		t.Fatal("out of range line reported")
	}
	var nilTL *followTimeline
	if nilTL.lit(0, 0, time.Second) != 0 || nilTL.timelineLineAt(time.Second) != -1 {
		t.Fatal("nil timeline must be quiet")
	}
}

func TestBuildLineTimelineUsesLineStarts(t *testing.T) {
	lines := []listening.Line{
		{At: 610 * time.Millisecond, Text: "Lesson One"},
		{At: 2700 * time.Millisecond, Text: "Excuse me!"},
	}
	tl := buildLineTimeline(lines, 5*time.Second)
	if tl == nil || len(tl.LineStarts) != 3 {
		t.Fatalf("timeline = %+v", tl)
	}
	first, _ := tl.span(0, 0)
	if first.Start < 600*time.Millisecond || first.Start > 700*time.Millisecond {
		t.Fatalf("first line starts at %v, want 0.61s", first.Start)
	}
	a, b, _ := tl.line(0)
	lastLine0 := tl.Words[b-1]
	if lastLine0.End >= 2700*time.Millisecond {
		t.Fatalf("first line runs into the next line (ends %v)", lastLine0.End)
	}
	second, _ := tl.span(1, 0)
	if second.Start < 2690*time.Millisecond {
		t.Fatalf("second line starts at %v, want 2.7s", second.Start)
	}
	if last := tl.Words[len(tl.Words)-1]; last.End > 5*time.Second {
		t.Fatalf("last word ends at %v, past the recording", last.End)
	}
	_ = a
}

func TestSpeechEnvelopeRejectsNonAudio(t *testing.T) {
	if env := speechEnvelope(nil); env != nil {
		t.Fatal("nil audio produced an envelope")
	}
	if env := speechEnvelope([]byte("not an audio file")); env != nil {
		t.Fatal("garbage produced an envelope")
	}
}

func splitWords(s string) []string {
	var out []string
	cur := []rune{}
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' {
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = cur[:0]
			}
		} else {
			cur = append(cur, r)
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}
