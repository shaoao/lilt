package listening

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCatalogHoldsFourBooksAndEveryLesson(t *testing.T) {
	books := Books()
	if len(books) != 4 {
		t.Fatalf("the shelf has %d volumes, want 4", len(books))
	}
	want := []int{72, 96, 60, 48}
	for i, b := range books {
		if b.Number != i+1 {
			t.Errorf("volume %d is numbered %d", i, b.Number)
		}
		if len(b.Lessons) != want[i] {
			t.Errorf("volume %d holds %d lessons, want %d", b.Number, len(b.Lessons), want[i])
		}
	}
	if n := Total(); n != 276 {
		t.Errorf("the shelf holds %d lessons, want 276", n)
	}
	first := books[0].Lessons[0]
	if first.Number != "001&002" || first.Title != "Excuse Me" {
		t.Errorf("the first lesson is %q %q", first.Number, first.Title)
	}
	if first.DisplayNumber() != "001–002" {
		t.Errorf("the first lesson displays as %q", first.DisplayNumber())
	}
	if first.MP3 == "" || first.LRC == "" || first.Bytes <= 0 {
		t.Errorf("the first lesson has no file: %+v", first)
	}
}

func TestParseLRC(t *testing.T) {
	raw := "[al:album]\r\n[00:00.61]Lesson 1 | 第1课\r\n[00:02.71]Excuse me! | 打扰一下！\r\n[00:05.10][00:07.20]Again"
	lines := ParseLRC([]byte(raw))
	if len(lines) != 4 {
		t.Fatalf("read %d lines, want 4: %+v", len(lines), lines)
	}
	if lines[0].At != 610*time.Millisecond || lines[0].Text != "Lesson 1" || lines[0].Chinese != "第1课" {
		t.Errorf("first line is %+v", lines[0])
	}
	if lines[1].At != 2710*time.Millisecond || lines[1].Text != "Excuse me!" || lines[1].Chinese != "打扰一下！" {
		t.Errorf("second line is %+v", lines[1])
	}
	if lines[2].At != 5100*time.Millisecond || lines[3].At != 7200*time.Millisecond {
		t.Errorf("a repeated line lost a timestamp: %+v", lines)
	}
	if lines[2].Chinese != "" {
		t.Errorf("a line without a translation invented one: %+v", lines[2])
	}
}

func TestLocalFilesAreFiledByBook(t *testing.T) {
	dir := t.TempDir()
	SetCacheDir(dir)
	defer SetCacheDir("")
	audio := Local("新概念英语第1册美音（MP3+LRC）/NCE1-美音-(MP3+LRC)/001&002－Excuse Me.mp3")
	if want := filepath.Join(dir, "NCE1", "001&002－Excuse Me.mp3"); audio != want {
		t.Errorf("audio is kept at %q, want %q", audio, want)
	}
	lrc := Local("us/NCE2/003.Please Send Me a Card.lrc")
	if got, want := filepath.Dir(lrc), filepath.Join(dir, "NCE2"); got != want {
		t.Errorf("subtitle is filed in %q, want %q", got, want)
	}
	if other := Local("us/misc/a.lrc"); filepath.Base(filepath.Dir(other)) != "其他" {
		t.Errorf("an unfiled file landed in %q", other)
	}
}

func TestLegacyCacheMovesIntoItsBookFolder(t *testing.T) {
	dir := t.TempDir()
	SetCacheDir(dir)
	defer SetCacheDir("")
	rel := "us/NCE1/001&002.Excuse Me.lrc"
	old := filepath.Join(dir, legacyName(rel))
	if err := os.WriteFile(old, []byte("[00:00.00]Hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := EnsureText(rel)
	if err != nil || len(b) == 0 {
		t.Fatalf("the old cache file was not adopted: %v", err)
	}
	if _, err := os.Stat(Local(rel)); err != nil {
		t.Errorf("the adopted file is not in its volume folder: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the flat file was left behind")
	}
}
