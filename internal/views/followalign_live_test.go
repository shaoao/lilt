package views

import (
	"context"
	"os"
	"testing"
	"time"

	"lilt/internal/speecher"
)

// TestLiveFollowAlignment fetches a real online lesson whose recording reads
// the title before the body and checks that the body is aligned after the
// pause that follows the title, not at the proportional share of the clip.
func TestLiveFollowAlignment(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to run a live alignment check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	const slug = "a-flower-in-a-pot"
	lesson, err := speecher.FetchLesson(ctx, slug)
	if err != nil {
		t.Fatalf("lesson: %v", err)
	}
	data, err := speecher.ListeningAudioData(ctx, slug, "gb", nil)
	if err != nil {
		t.Fatalf("audio: %v", err)
	}
	env := speechEnvelope(data)
	if len(env) < 100 {
		t.Fatalf("no envelope: %d frames", len(env))
	}
	sents := speecher.SplitSentences(lesson.Body)
	dur := time.Duration(len(env)) * followHopMS * time.Millisecond
	tl := buildFollowTimeline(lesson.Title, sents, env, dur)
	if tl == nil {
		t.Fatal("no timeline")
	}
	if len(tl.Words) != len(splitWords(joinLines(sents))) {
		t.Fatalf("words = %d, want %d", len(tl.Words), len(splitWords(joinLines(sents))))
	}
	// The lesson title is read first and takes several seconds; the first
	// sentence "Good morning." must not start before the title has ended.
	first := tl.Words[0]
	if first.Start < 3*time.Second {
		t.Fatalf("body starts at %v, inside the title", first.Start)
	}
	t.Logf("title=%q first body word starts at %v (%.2fs), clip %.1fs",
		lesson.Title, first.Start, first.Start.Seconds(), dur.Seconds())
	prev := time.Duration(0)
	for i, sp := range tl.Words {
		if sp.Start < prev || sp.End < sp.Start {
			t.Fatalf("word %d out of order: %v after %v", i, sp, prev)
		}
		prev = sp.End
	}
	if last := tl.Words[len(tl.Words)-1]; last.End > dur {
		t.Fatalf("last word ends at %v, past the clip (%v)", last.End, dur)
	}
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
