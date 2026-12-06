package views

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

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

// TestOnlineBookKeepsItsPlaceWhenAnotherOneStarts is the management promise:
// switching to another online book does not erase the first one's place.
func TestOnlineBookKeepsItsPlaceWhenAnotherOneStarts(t *testing.T) {
	defer domain.SetOnlineBookDir("")
	defer domain.SetUserBookDir("")
	a, tt := newTestApp(t)

	const (
		first  = "tw-online-first"
		second = "tw-online-second"
	)
	dir := t.TempDir()
	domain.SetOnlineBookDir(dir)

	a.applyOnlineBook(onlineBookResult{id: first, action: "learn", body: bookFile(t, first)})
	if a.sess == nil {
		t.Fatal("the first book did not start")
	}
	a.Prog.FinishLesson(a.sess.LessonID, 1, true, time.Now())
	a.sess = nil

	a.applyOnlineBook(onlineBookResult{id: second, action: "learn", body: bookFile(t, second)})
	if a.sess == nil {
		t.Fatal("the second book did not start")
	}
	done, total, loaded := a.onlineProgress(first)
	if !loaded || done == 0 || total == 0 {
		t.Fatalf("first book kept %d/%d lessons (loaded %v)", done, total, loaded)
	}
	if a.Prog.Settings.Book != second {
		t.Fatalf("the current book is %q", a.Prog.Settings.Book)
	}
	tt.Frame()
}

// TestOnlineBookRemovesItsLocalCopy checks the other half of management: the
// local file can be let go, and a book that was being studied hands the
// current-book setting back instead of leaving it dangling.
func TestOnlineBookRemovesItsLocalCopy(t *testing.T) {
	defer domain.SetOnlineBookDir("")
	defer domain.SetUserBookDir("")
	a, tt := newTestApp(t)

	const id = "tw-online-remove"
	dir := t.TempDir()
	domain.SetOnlineBookDir(dir)
	a.applyOnlineBook(onlineBookResult{id: id, action: "learn", body: bookFile(t, id)})
	if !online.Has(dir, id) {
		t.Fatal("the studied book was not kept")
	}
	a.removeOnlineBook(id)
	if online.Has(dir, id) {
		t.Fatal("the local copy is still there")
	}
	if _, ok := domain.DictByID(id); ok {
		t.Fatal("the removed book is still on the shelf")
	}
	if _, ok := domain.DictByID(a.Prog.Settings.Book); !ok {
		t.Fatalf("the current book points at %q", a.Prog.Settings.Book)
	}
	tt.Frame()
}

// TestOnlineTagFilter checks the small tags the shelf is narrowed by.
func TestOnlineTagFilter(t *testing.T) {
	a, _ := newTestApp(t)
	a.onlineShelf = online.Index{Books: []online.Book{
		{ID: "a", Name: "考研词汇", Category: "中国考试", Tags: []string{"考研"}, Level: 4, Words: 5000},
		{ID: "b", Name: "大学英语", Category: "中国考试", Tags: []string{"大学英语"}, Level: 3, Words: 2607},
		{ID: "c", Name: "IELTS", Category: "国际考试", Tags: []string{"IELTS"}, Level: 4, Words: 3575},
	}}
	a.onlineCat = "中国考试"
	a.onlineTag = "考研"
	got := a.filteredOnlineBooks()
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("filtered to %d books", len(got))
	}
	groups := a.onlineTagGroups()
	if len(groups) != 1 || groups[0].Category != "中国考试" || len(groups[0].Tags) != 2 {
		t.Fatalf("tag groups: %+v", groups)
	}
}
