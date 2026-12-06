package views

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"lilt/internal/domain"
	"lilt/internal/online"
)

// bookFile is a small valid book, enough for one lesson, in the shape the
// online shelf stores.
func bookFile(t *testing.T, id string) []byte {
	t.Helper()
	words := make([]map[string]string, 0, 12)
	for i := 0; i < 12; i++ {
		words = append(words, map[string]string{
			"w":  "online" + string(rune('a'+i)),
			"zh": "在线词" + string(rune('a'+i)),
			"ex": "This is an online word.",
		})
	}
	doc := map[string]any{
		"id":    id,
		"name":  "在线测试书",
		"group": "我的",
		"level": 2,
		"words": words,
	}
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// TestOnlineBookLearnsFromCache walks the whole path a tap on 「学习」 takes:
// the file is written to the online cache, the shelf is rebuilt from it, and
// a lesson of that book starts with the same course a built-in book gets.
func TestOnlineBookLearnsFromCache(t *testing.T) {
	defer domain.SetOnlineBookDir("")
	defer domain.SetUserBookDir("")
	a, tt := newTestApp(t)

	const id = "tw-online-test"
	body := bookFile(t, id)

	onlineDir := t.TempDir()
	domain.SetOnlineBookDir(onlineDir)
	a.applyOnlineBook(onlineBookResult{id: id, action: "learn", body: body})

	if _, ok := domain.DictByID(id); !ok {
		t.Fatal("the studied book is not on the shelf")
	}
	if len(domain.LessonsIn(id)) == 0 {
		t.Fatal("the studied book has no lessons")
	}
	if a.sess == nil {
		t.Fatal("tapping learn did not start a lesson")
	}
	if a.sess.LessonID == "" || a.Prog.Settings.Book != id {
		t.Fatalf("lesson %q, book %q", a.sess.LessonID, a.Prog.Settings.Book)
	}
	if !online.Has(onlineDir, id) {
		t.Fatal("the book file was not kept in the online cache")
	}
	tt.Frame()
}

// TestOnlineBookDownloadsToOwnShelf checks that downloading is the same file
// arriving in the learner's own folder, which is what makes it offline.
func TestOnlineBookDownloads(t *testing.T) {
	defer domain.SetOnlineBookDir("")
	defer domain.SetUserBookDir("")
	a, tt := newTestApp(t)

	const id = "tw-online-download"
	userDir := t.TempDir()
	domain.SetUserBookDir(userDir)
	a.applyOnlineBook(onlineBookResult{id: id, action: "download", body: bookFile(t, id)})

	if !online.Has(userDir, id) {
		t.Fatal("the downloaded book is not in the learner's folder")
	}
	if _, ok := domain.DictByID(id); !ok {
		t.Fatal("the downloaded book is not on the shelf")
	}
	if st, err := os.Stat(filepath.Join(userDir, online.Filename(id))); err != nil || st.Size() == 0 {
		t.Fatalf("downloaded file: %v", err)
	}
	tt.Frame()
}
