package views

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilt/internal/speecher"
)

// TestLiveCourseAudio fetches one real course line and checks the play/pause
// contract the dialogue's 听 button depends on. It is opt-in: it needs the
// network and the cookie the site's human check leaves in the app's folder.
func TestLiveCourseAudio(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to run a live course audio check")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(home, "Library", "Application Support", "Lilt", "listening")
	speecher.SetCacheDir(dir)

	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "a1-01"
	a.courseLesson = speecher.CourseLesson{
		Slug: "a1-01", Level: "a1", No: 1, Title: "音频测试",
		Steps: []speecher.CourseStep{{ID: "s0", Title: "课文", Kind: "text",
			Blocks: []speecher.CourseBlock{{
				Kind: "dialogue", Chat: true,
				Turns: []speecher.CourseTurn{
					{Speaker: "A", Spans: []speecher.Span{{Text: "Good morning. Are you Anna?", EN: true}}},
					{Speaker: "B", Spans: []speecher.Span{{Text: "Yes, I am.", EN: true}}},
				},
			}},
		}},
	}
	a.courseLessonLoaded = true
	tt.Frame()
	if !tt.HasText("听课文") {
		t.Fatalf("the dialogue tools are missing")
	}

	audioKey := "text:a1-01:a1-01:s0:dl0"
	a.courseToggleAudio(audioKey, "Good morning. Are you Anna? Yes, I am.")
	step := func() {
		tt.Advance(120 * time.Millisecond)
		time.Sleep(120 * time.Millisecond)
		tt.Frame()
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) && a.courseAudioBusy {
		step()
	}
	if a.courseAudioErr != "" {
		t.Fatalf("audio failed: %s", a.courseAudioErr)
	}
	if a.courseAudioPlayer == nil {
		t.Fatalf("no audio player")
	}
	if !a.courseAudioPlayer.Playing() {
		t.Fatalf("audio did not start")
	}
	if !tt.HasText("暂停") {
		t.Fatalf("the button did not become 暂停")
	}

	a.courseToggleAudio(audioKey, "Good morning. Are you Anna? Yes, I am.")
	if a.courseAudioPlayer.Playing() {
		t.Fatalf("second press did not pause")
	}
	tt.Frame()
	if !tt.HasText("继续") {
		for _, s := range tt.Texts() {
			if strings.Contains(s, "听") || strings.Contains(s, "暂停") || strings.Contains(s, "继续") {
				t.Logf("button text %q", s)
			}
		}
		t.Fatalf("the button did not become 继续 (key=%q busy=%v player=%v)", a.courseAudioKey, a.courseAudioBusy, a.courseAudioPlayer)
	}

	a.courseToggleAudio(audioKey, "Good morning. Are you Anna? Yes, I am.")
	if !a.courseAudioPlayer.Playing() {
		t.Fatalf("third press did not resume")
	}
	a.courseStopAudio()
	if a.courseAudioPlayer != nil {
		t.Fatalf("stop left a player")
	}
	t.Logf("audio ok")
}
