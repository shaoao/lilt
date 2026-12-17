package views

import (
	"context"
	"os"
	"testing"
	"time"

	"lilt/internal/speecher"
)

// TestLiveFollowAlignment fetches real recordings and checks that the word
// clock lands on the speech: the reading starts straight into the first
// sentence, and every sentence sits on voiced time (not stretched across
// the pauses between sentences).
func TestLiveFollowAlignment(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to run a live alignment check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	check := func(name string, body string, data []byte) {
		t.Helper()
		env := speechEnvelope(data)
		if len(env) < 100 {
			t.Fatalf("%s: no envelope: %d frames", name, len(env))
		}
		dur := time.Duration(len(env)) * followHopMS * time.Millisecond
		sents := speecher.SplitSentences(body)
		tl := buildFollowTimeline(sents, env, dur)
		if tl == nil {
			t.Fatalf("%s: no timeline", name)
		}
		if len(tl.Words) != len(splitWords(joinLines(sents))) {
			t.Fatalf("%s: words = %d, want %d", name, len(tl.Words), len(splitWords(joinLines(sents))))
		}
		fe := newFollowEnvelope(env)
		hop := time.Duration(followHopMS) * time.Millisecond
		// The recording goes straight into the first sentence.
		if first := tl.Words[0].Start; first > 600*time.Millisecond {
			t.Fatalf("%s: first word starts at %v, want the opening speech", name, first)
		}
		prev := time.Duration(0)
		for i := range sents {
			a, b, ok := tl.line(i)
			if !ok || a >= b {
				t.Fatalf("%s: line %d missing", name, i)
			}
			st, en := tl.Words[a].Start, tl.Words[b-1].End
			if st < prev || en < st || en > dur {
				t.Fatalf("%s: line %d span %v-%v out of order (prev %v, clip %v)", name, i, st, en, prev, dur)
			}
			prev = en
			// Every sentence should sit mostly on voiced time: a stretch
			// that swallowed a long pause shows up here.
			f0, f1 := max(0, int(st/hop)), min(len(env), int(en/hop))
			voiced, total := 0, 0
			for f := f0; f < f1; f++ {
				total++
				if env[f] >= fe.thr {
					voiced++
				}
			}
			if total > 0 && float64(voiced)/float64(total) < 0.62 {
				t.Fatalf("%s: line %d %q (%.2f-%.2fs) only %.0f%% voiced", name, i, sents[i],
					st.Seconds(), en.Seconds(), 100*float64(voiced)/float64(total))
			}
		}
		if last := tl.Words[len(tl.Words)-1].End; last > dur {
			t.Fatalf("%s: last word ends at %v, past the clip (%v)", name, last, dur)
		}
	}
	const slug = "a-flower-in-a-pot"
	lesson, err := speecher.FetchLesson(ctx, slug)
	if err != nil {
		t.Fatalf("lesson: %v", err)
	}
	data, err := speecher.ListeningAudioData(ctx, slug, "gb", nil)
	if err != nil {
		t.Fatalf("audio: %v", err)
	}
	check("listen/"+slug, lesson.Body, data)

	const rslug = "a-bench-in-the-yard"
	rlesson, err := speecher.FetchLesson(ctx, rslug)
	if err != nil {
		t.Fatalf("reading lesson: %v", err)
	}
	rdata, err := speecher.ReadingAudioData(ctx, rslug, "gb", nil)
	if err != nil {
		t.Fatalf("reading audio: %v", err)
	}
	check("reading/"+rslug, rlesson.Body, rdata)
}

func joinLines(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += " "
		}
		out += s
	}
	return out
}
