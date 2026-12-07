package online

import "testing"

// TestFilenameIsAlwaysAName is the guard on where a downloaded book lands: the
// id comes from a file anyone can publish, so it may not climb out of the
// books folder and over the learner's own record.
func TestFilenameIsAlwaysAName(t *testing.T) {
	// Ids that are already names keep their name; ids that are not are
	// cleaned and tagged, so two books can never share one file.
	plain := []string{"cet4", "kaoyan-2024", "nce_1.v2"}
	for _, id := range plain {
		if got := Filename(id); got != id+".json" {
			t.Errorf("Filename(%q) = %q, want %q", id, got, id+".json")
		}
	}
	if got := Filename(""); got != "book.json" {
		t.Errorf("Filename(\"\") = %q, want book.json", got)
	}
	odd := []string{"../progress", "../../.config/x", "a/b", "a\\b", "..", ".",
		"…", "四 级", "a..b", "/etc/passwd"}
	seen := map[string]string{}
	for _, id := range odd {
		got := Filename(id)
		if len(got) <= len(".json") {
			t.Errorf("Filename(%q) = %q, which is not a name", id, got)
		}
		if got[0] == '.' || got[0] == '/' {
			t.Errorf("Filename(%q) = %q, which is hidden or absolute", id, got)
		}
		for _, r := range got {
			if r == '/' || r == '\\' {
				t.Errorf("Filename(%q) = %q, which still has a separator", id, got)
			}
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%q and %q both land in %q", id, other, got)
		}
		seen[got] = id
		if again := Filename(id); again != got {
			t.Errorf("Filename(%q) changed between calls: %q then %q", id, got, again)
		}
	}
}
