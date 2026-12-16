package views

import (
	"testing"
	"time"

	"lilt/internal/dictionary"
)

func TestFindGrammarShowsForWordAndLine(t *testing.T) {
	a, tt := newTestApp(t)
	a.openFind()
	a.findQuery = "fragile"
	a.refreshFind()
	if len(a.findHits) == 0 {
		t.Fatal("fragile not found on the shelf")
	}
	tt.Frame()
	if !tt.HasText("语法分析") {
		t.Fatalf("local word lookup has no grammar card: %v", tt.Texts())
	}
	if !tt.HasText("词形变化") {
		t.Fatalf("local word lookup has no word forms: %v", tt.Texts())
	}

	// A whole line read online: the sentence card shows its kind, pattern,
	// rule and word-by-word roles.
	a.findQuery = "The book was written by him."
	a.refreshFind()
	a.findHits = nil
	a.findTypedAt = time.Now().Add(-time.Second)
	a.findWeb = &dictionary.Result{
		Query: "The book was written by him.", Word: "The book was written by him.",
		Sentence: true, Translation: "这本书是他写的。", TranslatedTo: "zh",
	}
	tt.Frame()
	if !tt.HasText("语法分析") {
		t.Fatalf("sentence lookup has no grammar card: %v", tt.Texts())
	}
	if !tt.HasText("被动语态：be + 过去分词；主语是动作的承受者。") {
		t.Fatalf("sentence lookup has no rule line: %v", tt.Texts())
	}
	if !tt.HasText("主 + 谓(被) + 状") {
		t.Fatalf("sentence lookup has no pattern: %v", tt.Texts())
	}

	// A Chinese lookup whose English answer is a word still gets the word
	// card for that answer.
	a.findQuery = "脆弱"
	a.refreshFind()
	a.findWeb = &dictionary.Result{
		Query: "脆弱", Word: "fragile", ChineseQuery: true, TranslatedTo: "en",
		Translation: "fragile",
	}
	if len(a.findHits) > 0 {
		a.findHits = nil
	}
	tt.Frame()
	if !tt.HasText("语法分析") {
		t.Fatalf("Chinese lookup has no grammar card: %v", tt.Texts())
	}
}
