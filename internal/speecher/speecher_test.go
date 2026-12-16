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

func TestTrimID3AndJoinMP3(t *testing.T) {
	dir := t.TempDir()
	setTestDir(t, dir)
	a := filepath.Join(dir, "a.mp3")
	b := filepath.Join(dir, "b.mp3")
	_ = os.WriteFile(a, []byte("ID3\x04\x00\x00\x00\x00\x00\x02xxMP3A"), 0o644)
	_ = os.WriteFile(b, []byte("MP3B"), 0o644)
	dst := filepath.Join(dir, "out.mp3")
	if err := JoinMP3(dst, []string{a, b}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "MP3AMP3B" {
		t.Fatalf("joined = %q", got)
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
	list, err := ListeningCatalog(ctx)
	if err != nil || len(list) < 100 {
		t.Fatalf("listening catalogue: %d %v", len(list), err)
	}
	cat, err := ReadingLibrary(ctx)
	if err != nil || len(cat.Lessons) < 100 {
		t.Fatalf("reading catalogue: %v %v", cat, err)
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
	p, err := EnsureListeningAudio(ctx, "a-bad-saturday", "gb", nil)
	if err != nil {
		t.Fatalf("audio: %v", err)
	}
	if st, err := os.Stat(p); err != nil || st.Size() < 10000 {
		t.Fatalf("audio file: %v", st)
	}
}
