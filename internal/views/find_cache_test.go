package views

import (
	"testing"

	"lilt/internal/dictionary"
	"lilt/internal/domain"
)

// TestFindCacheReusesAndStaysBounded checks the lookup's small memory does
// what it promises: a repeated query is answered from the map, and past the
// cap the map starts over instead of growing without limit.
func TestFindCacheReusesAndStaysBounded(t *testing.T) {
	a, _ := newTestApp(t)
	a.openFind()
	a.findQuery = "fragile"
	a.refreshFind()
	if len(a.findHits) == 0 {
		t.Fatal("fragile should be in the shelf")
	}
	cached, ok := a.findCache["fragile"]
	if !ok {
		t.Fatal("the first query was not remembered")
	}
	if len(cached) != len(a.findHits) || cached[0].EN != a.findHits[0].EN {
		t.Fatalf("cached answer differs: %v vs %v", cached, a.findHits)
	}
	// Ask the same query again after another one: it must come back from
	// the map as the same slice, with no new search.
	a.findQuery = "frag"
	a.refreshFind()
	a.findQuery = "fragile"
	a.refreshFind()
	if len(a.findHits) == 0 || &a.findHits[0] != &cached[0] {
		t.Fatal("a repeated query was not answered from the cache")
	}
	for i := 0; i < findCacheCap+10; i++ {
		a.findQuery = "zzq" + itoa(i)
		a.refreshFind()
	}
	if len(a.findCache) > findCacheCap {
		t.Fatalf("find cache grew to %d entries, cap is %d", len(a.findCache), findCacheCap)
	}
}

// TestFindWebCacheIsBoundedAndCarriesLineWords checks the online half: a
// finished entry remembers the shelf's reading of a sentence, and the map
// resets at its cap.
func TestFindWebCacheIsBoundedAndCarriesLineWords(t *testing.T) {
	a, _ := newTestApp(t)
	a.openFind()
	a.findWords = []domain.Word{{EN: "look", ZH: "看"}}
	a.rememberFindWeb("look forward to", dictionary.Result{
		Word: "look forward to", ZH: "期待", Sentence: true,
	})
	hit, ok := a.findWebCache["look forward to"]
	if !ok {
		t.Fatal("finished web entry was not cached")
	}
	if len(hit.words) != 1 || hit.words[0].EN != "look" {
		t.Fatalf("cached line words = %v", hit.words)
	}
	for i := 0; i < findWebCacheCap+3; i++ {
		a.rememberFindWeb("q"+itoa(i), dictionary.Result{Word: "w" + itoa(i)})
	}
	if len(a.findWebCache) > findWebCacheCap {
		t.Fatalf("web cache grew to %d entries, cap is %d", len(a.findWebCache), findWebCacheCap)
	}
}
