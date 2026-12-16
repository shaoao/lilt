package listening

import (
	"testing"
)

func TestImportArticleRoundTrip(t *testing.T) {
	dir := t.TempDir()
	SetCacheDir(dir)
	defer SetCacheDir("")

	it, err := AddImport("", "Hello there. This is a short article! Is it kept?")
	if err != nil {
		t.Fatal(err)
	}
	if it.Title != "Hello there." {
		t.Fatalf("title = %q", it.Title)
	}
	if len(it.Sentences) != 3 {
		t.Fatalf("sentences = %q", it.Sentences)
	}
	if _, err := SaveImportTranslations(it.ID, []string{"你好。", "这是一篇短文！", "它被保存了吗？"}); err != nil {
		t.Fatal(err)
	}
	list := Imports()
	if len(list) != 1 || list[0].ID != it.ID || len(list[0].Chinese) != 3 {
		t.Fatalf("imports = %+v", list)
	}
	if err := DeleteImport(it.ID); err != nil {
		t.Fatal(err)
	}
	if len(Imports()) != 0 {
		t.Fatalf("delete left %d articles", len(Imports()))
	}
	if _, err := AddImport("x", "   "); err == nil {
		t.Fatalf("empty body accepted")
	}
}
