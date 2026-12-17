package speecher

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEmbeddedCatalogSnapshotShipsWithApp(t *testing.T) {
	setTestDir(t, t.TempDir())
	ctx := context.Background()
	list, err := ListeningCatalog(ctx)
	if err != nil || len(list) != 300 {
		t.Fatalf("embedded listening shelf: %d %v", len(list), err)
	}
	topics := 0
	for _, l := range list {
		if l.Slug == "" || l.Title == "" || l.Level == "" {
			t.Fatalf("incomplete listening entry: %+v", l)
		}
		if l.Topic != "" {
			topics++
		}
	}
	if topics < 250 {
		t.Fatalf("only %d of %d listening entries carry a topic", topics, len(list))
	}

	cat, err := ReadingLibrary(ctx)
	if err != nil || cat == nil || len(cat.Lessons) != 700 {
		t.Fatalf("embedded reading shelf: %v %v", cat, err)
	}
	counts := map[string]int{}
	readTopics := 0
	for _, l := range cat.Lessons {
		if l.Questions <= 0 || l.Slug == "" {
			t.Fatalf("bad reading entry: %+v", l)
		}
		counts[l.Level]++
		if l.Topic != "" {
			readTopics++
		}
	}
	if counts["a1"] != 150 || counts["a2"] != 170 || counts["b1"] != 170 ||
		counts["b2"] != 130 || counts["c1"] != 80 {
		t.Fatalf("snapshot level counts = %v", counts)
	}
	if readTopics < 600 {
		t.Fatalf("only %d of %d reading entries carry a topic", readTopics, len(cat.Lessons))
	}
	if cat.Segments("a-hotel-with-no-address", "gb") <= 1 {
		t.Fatalf("multi-clip article lost its clip count")
	}
}

func TestCatalogReturnsImmediatelyOffline(t *testing.T) {
	setTestDir(t, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	list, err := ListeningCatalog(ctx)
	if err != nil || len(list) != 300 {
		t.Fatalf("listening shelf with dead context: %d %v", len(list), err)
	}
	cat, err := ReadingLibrary(ctx)
	if err != nil || cat == nil || len(cat.Lessons) != 700 {
		t.Fatalf("reading shelf with dead context: %v %v", cat, err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("shelves waited %v on the network", d)
	}
}

func TestCatalogDiskCacheBeatsSnapshot(t *testing.T) {
	setTestDir(t, t.TempDir())
	saveListeningDisk([]ListeningLesson{
		{Slug: "cached-listening", Level: "a1", Title: "Cached Listening", Questions: 3, Secs: 40, Topic: "life"},
	})
	saveReadingDisk(&ReadingCatalog{
		Lessons: []ReadingLesson{
			{Slug: "cached-reading", Level: "b1", Title: "Cached Reading", Words: 120, Questions: 2, Topic: "nature"},
		},
		Audio:   map[string][]float64{"cached-reading": {12.5}},
		Accents: map[string]string{"gb": "GB"},
	})
	resetMemory()

	ctx := context.Background()
	list, err := ListeningCatalog(ctx)
	if err != nil || len(list) != 1 || list[0].Slug != "cached-listening" || list[0].Topic != "life" {
		t.Fatalf("listening shelf did not come from disk: %+v %v", list, err)
	}
	cat, err := ReadingLibrary(ctx)
	if err != nil || cat == nil || len(cat.Lessons) != 1 || cat.Lessons[0].Slug != "cached-reading" ||
		cat.Lessons[0].Topic != "nature" || len(cat.Audio["cached-reading"]) != 1 {
		t.Fatalf("reading shelf did not come from disk: %+v %v", cat, err)
	}
}

func TestLessonDiskCacheServesReopenOffline(t *testing.T) {
	setTestDir(t, t.TempDir())
	want := Lesson{
		Slug: "zz-offline-lesson", Level: "a2", Title: "Offline Lesson",
		Body:      "A bench is in the yard.",
		Questions: []Question{{Prompt: "Where?", Choices: []string{"yard", "road"}, Correct: 0}},
	}
	saveLessonDisk(want.Slug, want)
	resetMemory()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := FetchLesson(ctx, want.Slug)
	if err != nil {
		t.Fatalf("fetch from disk: %v", err)
	}
	if got.Title != want.Title || got.Body != want.Body || len(got.Questions) != 1 {
		t.Fatalf("lesson from disk = %+v", got)
	}
}

func TestAudioDiskCacheRoundTripAndPrune(t *testing.T) {
	setTestDir(t, t.TempDir())
	key := "read\x00zz-article\x00gb"
	saveAudioDisk(key, []byte("MP3DATA"))
	resetMemory()
	data, ok := loadAudioDisk(key)
	if !ok || string(data) != "MP3DATA" {
		t.Fatalf("audio cache = %q %v", data, ok)
	}

	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i, name := range []string{"a.bin", "b.bin", "c.bin"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 10), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	// Three 10-byte files under a 15-byte budget keeps only the newest one.
	pruneFiles(dir, 0, 15)
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].Name() != "c.bin" {
		t.Fatalf("pruned folder = %v, want only c.bin", namesOf(left))
	}
}

func namesOf(entries []os.DirEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name()
	}
	return out
}

func TestApplyHeadersLeavesCompressionToTransport(t *testing.T) {
	setTestDir(t, t.TempDir())
	req, _ := http.NewRequest(http.MethodGet, siteURL+"/zh/english/listening", nil)
	applyHeaders(req, "")
	if got := req.Header.Get("Accept-Encoding"); got != "" {
		t.Fatalf("Accept-Encoding pinned to %q, want the transport to negotiate gzip", got)
	}
	if req.Header.Get("User-Agent") != userAgent {
		t.Fatalf("user agent = %q", req.Header.Get("User-Agent"))
	}
	if req.Header.Get("Referer") != siteReferer {
		t.Fatalf("referer = %q", req.Header.Get("Referer"))
	}
}
