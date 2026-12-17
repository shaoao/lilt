package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// write creates a sparse file of the given size with a chosen age.
func write(t *testing.T, dir, name string, size int64, age time.Duration) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if age > 0 {
		old := time.Now().Add(-age)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestExpiredCacheGoesButProtectedStays(t *testing.T) {
	dir := t.TempDir()
	old := MaxAge + 48*time.Hour
	audio := write(t, dir, "old.mp3", 1024, old)
	body := write(t, dir, "old.json", 1024, old)
	text := write(t, dir, "article.txt", 1024, old)
	article := write(t, dir, "article.json", 1024, old)
	shelf := write(t, dir, "listening.json", 1024, old)
	if n := EnforceDirs(dir); n != 2 {
		t.Fatalf("removed %d files, want 2 (audio and fetched body)", n)
	}
	if exists(audio) || exists(body) {
		t.Fatalf("expired cache files should be swept")
	}
	for _, p := range []string{text, article, shelf} {
		if !exists(p) {
			t.Fatalf("protected %s was removed", filepath.Base(p))
		}
	}
}

func TestBudgetEvictsOldestCacheFirst(t *testing.T) {
	dir := t.TempDir()
	// Four 30 MB recordings = 120 MB, over the 100 MB budget. The oldest
	// goes, leaving 90 MB; protected files do not count toward eviction.
	a := write(t, dir, "a.mp3", 30<<20, 40*time.Hour)
	b := write(t, dir, "b.mp3", 30<<20, 30*time.Hour)
	c := write(t, dir, "c.mp3", 30<<20, 20*time.Hour)
	d := write(t, dir, "d.mp3", 30<<20, 10*time.Hour)
	keep := write(t, dir, "article.json", 8<<20, 50*time.Hour)

	if n := EnforceDirs(dir); n != 1 {
		t.Fatalf("removed %d files, want 1", n)
	}
	if exists(a) {
		t.Fatalf("oldest cache file should be evicted first")
	}
	for _, p := range []string{b, c, d, keep} {
		if !exists(p) {
			t.Fatalf("%s should have survived", filepath.Base(p))
		}
	}
}

func TestUnderBudgetKeepsFreshFiles(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.mp3", 40<<20, time.Hour)
	b := write(t, dir, "b.mp3", 40<<20, 2*time.Hour)
	if n := EnforceDirs(dir); n != 0 {
		t.Fatalf("removed %d files under budget, want 0", n)
	}
	if !exists(a) || !exists(b) {
		t.Fatalf("fresh files should stay")
	}
}

func TestTouchRefreshesAge(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "lesson.mp3", 16, 40*24*time.Hour)
	Touch(p)
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if age := time.Since(info.ModTime()); age > time.Minute {
		t.Fatalf("Touch left file age at %v", age)
	}
	if n := EnforceDirs(dir); n != 0 {
		t.Fatalf("touched file was swept")
	}
}

func TestEnforceSoonThrottles(t *testing.T) {
	dir := t.TempDir()
	SetRoots(dir)
	t.Cleanup(func() { SetRoots() })
	write(t, dir, "a.mp3", 16, MaxAge+time.Hour)
	if n := EnforceSoon(); n != 1 {
		t.Fatalf("first sweep removed %d, want 1", n)
	}
	write(t, dir, "b.mp3", 16, MaxAge+time.Hour)
	if n := EnforceSoon(); n != 0 {
		t.Fatalf("second sweep inside the soothe interval removed %d, want 0", n)
	}
	if n := Enforce(); n != 1 {
		t.Fatalf("explicit Enforce removed %d, want 1", n)
	}
}
