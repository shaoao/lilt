package views

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTempFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportPageTakesDroppedFiles(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImportsReady = true
	a.listenImports = nil
	tt.Frame()
	if !tt.HasText("还没有导入的文章") {
		t.Fatalf("empty import page missing")
	}
	md := writeTempFile(t, "A_River_Walk.md", "# A River Walk\n\nThe river is quiet today. We walk slowly.")
	csv := writeTempFile(t, "words.csv", "word,meaning\nhello,你好\nriver,河流\n")
	tt.DropFiles(590, 400, md, csv)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if len(a.listenImports) != 2 {
		t.Fatalf("imports = %d (%+v)", len(a.listenImports), a.listenImports)
	}
	byTitle := map[string]string{}
	for _, it := range a.listenImports {
		byTitle[it.Title] = it.Source
		if len(it.Sentences) == 0 {
			t.Fatalf("no sentences for %+v", it)
		}
	}
	if byTitle["A River Walk"] != "A_River_Walk.md" {
		t.Fatalf("titles/sources = %+v", byTitle)
	}
	if byTitle["words"] != "words.csv" {
		t.Fatalf("csv import missing: %+v", byTitle)
	}
	if !tt.HasText("A River Walk") || !tt.HasText("words") {
		t.Fatalf("new rows missing from the page: %v", tt.Texts())
	}
	if !tt.HasText("来自 A_River_Walk.md") && !tt.HasText("来自 words.csv") {
		t.Fatalf("source label missing: %v", tt.Texts())
	}
}

func TestImportSheetLoadsDroppedFileAndSubmits(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImportsReady = true
	a.listenImports = nil
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	// Open the editor from the page header's single action.
	if err := tt.Click("导入新文章"); err != nil {
		t.Fatalf("click 导入新文章: %v", err)
	}
	tt.Frame()
	if !a.listenImportOpen {
		t.Fatalf("sheet did not open")
	}
	srt := writeTempFile(t, "clip.srt", "1\n00:00:01,000 --> 00:00:03,000\nGood morning, Anna.\n\n2\n00:00:04,000 --> 00:00:06,000\nHow are you today?\n")
	tt.DropFiles(600, 450, srt)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !a.listenImportOpen {
		t.Fatalf("sheet closed on drop")
	}
	if a.listenImportSource != "clip.srt" || a.listenImportTitle != "clip" || a.listenImportBody == "" {
		t.Fatalf("drop did not load: src=%q title=%q body=%q err=%q", a.listenImportSource, a.listenImportTitle, a.listenImportBody, a.listenImportErr)
	}
	if !tt.HasText("已读取 clip.srt") {
		t.Fatalf("hint missing: %v", tt.Texts())
	}
	// Submitting cuts the subtitles into sentences, stores the source and opens it.
	if err := tt.Click("生成朗读并打开"); err != nil {
		t.Fatalf("click generate: %v", err)
	}
	tt.Frame()
	if a.listenImportOpen {
		t.Fatalf("sheet stayed open after import")
	}
	if len(a.listenImports) != 1 {
		t.Fatalf("imports = %+v", a.listenImports)
	}
	it := a.listenImports[0]
	if it.Source != "clip.srt" || len(it.Sentences) != 2 {
		t.Fatalf("imported = %+v", it)
	}
}

func TestImportPickerAnswerImportsFromPage(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImportsReady = true
	a.listenImports = nil
	tt.Frame()
	ch := make(chan listenFilePickResult, 1)
	ch <- listenFilePickResult{paths: []string{writeTempFile(t, "letters.txt", "Dear Anna. This is a short letter.")}}
	a.listenFileCh = ch
	a.listenFilePicking = true
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if a.listenFilePicking {
		t.Fatalf("picker result was not polled")
	}
	if len(a.listenImports) != 1 || a.listenImports[0].Title != "letters" {
		t.Fatalf("imports = %+v", a.listenImports)
	}
	if !tt.HasText("letters") {
		t.Fatalf("page did not show the imported row: %v", tt.Texts())
	}
}

func TestImportSheetPasteClipboardAndBadFile(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImportsReady = true
	a.listenImports = nil
	a.listenImportOpen = true
	a.listenImportAt = time.Now()
	tt.Frame()
	// An unsupported file reports an error in the sheet without closing it.
	pdf := writeTempFile(t, "book.pdf", "%PDF-1.4")
	tt.DropFiles(600, 450, pdf)
	tt.Frame()
	if !a.listenImportOpen {
		t.Fatalf("sheet closed on bad file")
	}
	if a.listenImportErr == "" {
		t.Fatalf("no error shown for PDF")
	}
	if !tt.HasText(a.listenImportErr) {
		t.Fatalf("error line missing: %v", tt.Texts())
	}
}
