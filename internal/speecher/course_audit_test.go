package speecher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuditLiveLessons(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1")
	}
	data := os.Getenv("LILT_DATA")
	if data == "" {
		t.Skip("set LILT_DATA to the app folder with speecher_session.json")
	}
	SetCacheDir(filepath.Join(data, "listening"))
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cat, err := CourseLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Levels) != 5 {
		t.Fatalf("levels = %d", len(cat.Levels))
	}
	for _, slug := range []string{"a1-01", "a1-12", "a2-01", "b1-01", "b2-01", "c1-01"} {
		l, err := FetchCourseLesson(ctx, slug)
		if err != nil {
			t.Errorf("%s: %v", slug, err)
			continue
		}
		blocks, tasks, words := 0, 0, 0
		empty := 0
		var walk func([]CourseBlock)
		walk = func(bs []CourseBlock) {
			for _, b := range bs {
				if b.Kind == "" {
					empty++
					t.Logf("%s: empty block title=%q", slug, b.Title)
				}
				blocks++
				if b.Kind == "task" {
					tasks++
				}
				if b.Kind == "words" {
					words += len(b.Words)
				}
				walk(b.Child)
				if b.Task != nil {
					walk(b.Task.Stem)
				}
			}
		}
		for _, s := range l.Steps {
			walk(s.Blocks)
		}
		t.Logf("%s steps=%d blocks=%d tasks=%d words=%d empty=%d", slug, len(l.Steps), blocks, tasks, words, empty)
		if len(l.Steps) == 0 || blocks == 0 {
			t.Errorf("%s parsed nothing", slug)
		}
		if empty > 0 {
			t.Errorf("%s has %d unparsed blocks", slug, empty)
		}
	}
}
