package speecher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitSentencesDialogueAndAbbreviations(t *testing.T) {
	body := "Driver: Good evening. Where do you want to go?\nPassenger: To my hotel, please. But I don't know the address.\nMr. Smith paid 3.5 pounds! Is that right?"
	got := SplitSentences(body)
	want := []string{
		"Driver: Good evening.",
		"Where do you want to go?",
		"Passenger: To my hotel, please.",
		"But I don't know the address.",
		"Mr. Smith paid 3.5 pounds!",
		"Is that right?",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d sentences %q, want %d %q", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sentence %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplitParagraphs(t *testing.T) {
	got := SplitParagraphs("One line.\n\nSecond line.\r\nThird.")
	if len(got) != 3 || got[1] != "Second line." || got[2] != "Third." {
		t.Fatalf("paragraphs = %q", got)
	}
}

func TestGrabJSONBalanced(t *testing.T) {
	page := `<script>window.LN_LESSONS = [{"slug":"a","title":"A [b] c","q":4}]; window.LN_REV = 12;</script>`
	raw, ok := grabJSON(page, "LN_LESSONS")
	if !ok || !strings.HasPrefix(raw, "[{") || !strings.HasSuffix(raw, "}]") {
		t.Fatalf("grab failed: %q %v", raw, ok)
	}
	raw, ok = grabJSON(page, "LN_REV")
	if !ok || raw != "12" {
		t.Fatalf("number grab = %q %v", raw, ok)
	}
}

func TestTrimID3AndWriteJoinedMP3(t *testing.T) {
	dir := t.TempDir()
	setTestDir(t, dir)
	dst := filepath.Join(dir, "out.mp3")
	parts := [][]byte{
		[]byte("ID3\x04\x00\x00\x00\x00\x00\x02xxMP3A"),
		[]byte("MP3B"),
	}
	if err := WriteJoinedMP3(dst, parts); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "MP3AMP3B" {
		t.Fatalf("joined = %q", got)
	}
}

func TestSetCacheDirClearsOldDiskCache(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "speecher")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "old.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	setTestDir(t, dir)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old speecher cache folder should be removed, err=%v", err)
	}
}

func setTestDir(t *testing.T, dir string) {
	t.Helper()
	SetCacheDir(dir)
	t.Cleanup(func() { SetCacheDir("") })
}

// The live tests are skipped unless LILT_LIVE=1: they touch the public
// speecher.org site, which the normal test run should not depend on.
func TestLiveCatalogAndTranslate(t *testing.T) {
	if os.Getenv("LILT_LIVE") == "" {
		t.Skip("set LILT_LIVE=1 to reach speecher.org")
	}
	dir := t.TempDir()
	setTestDir(t, dir)
	ctx := context.Background()
	list, err := RefreshListeningCatalog(ctx)
	if err != nil || len(list) < 100 {
		t.Fatalf("listening catalogue: %d %v", len(list), err)
	}
	cat, err := RefreshReadingLibrary(ctx)
	if err != nil || len(cat.Lessons) != 700 {
		t.Fatalf("reading catalogue: %d %v", len(cat.Lessons), err)
	}
	counts := map[string]int{}
	for _, l := range cat.Lessons {
		if l.Questions <= 0 {
			t.Fatalf("reading catalogue kept a lesson without questions: %s", l.Slug)
		}
		counts[l.Level]++
	}
	if counts["a1"] != 150 || counts["a2"] != 170 || counts["b1"] != 170 ||
		counts["b2"] != 130 || counts["c1"] != 80 {
		t.Fatalf("reading level counts = %v", counts)
	}
	if cat.Segments("a-hotel-with-no-address", "gb") <= 1 {
		t.Fatalf("multi-clip article reported one clip")
	}
	zh, err := Translate(ctx, "Hello world")
	if err != nil || zh == "" {
		t.Fatalf("translate: %q %v", zh, err)
	}
	l, err := FetchLesson(ctx, "a-bad-saturday")
	if err != nil || l.Body == "" || len(l.Questions) == 0 {
		t.Fatalf("lesson: %v %v", l.Title, err)
	}
	data, err := ListeningAudioData(ctx, "a-bad-saturday", "gb", nil)
	if err != nil || len(data) < 10000 {
		t.Fatalf("audio: %d %v", len(data), err)
	}
	// The lesson, its recording and the shelves are kept in the app's own
	// cache folder, so reopening works at once and offline.
	for _, name := range []string{"listening.json", "reading.json"} {
		if _, err := os.Stat(filepath.Join(dir, "speecher_online", name)); err != nil {
			t.Fatalf("catalogue cache %s missing: %v", name, err)
		}
	}
	if _, err := os.Stat(lessonCachePath("a-bad-saturday")); err != nil {
		t.Fatalf("lesson cache missing: %v", err)
	}
}
