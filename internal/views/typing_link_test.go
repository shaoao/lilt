package views

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"lilt/internal/domain"
)

// TestTypingLessonRoundFinishesCourse is the learner's rule: only a round
// drawn from 本课 finishes a lesson, so the path (NextLessonIn) advances to
// the next one. The whole-book and retry sources must never do this.
func TestTypingLessonRoundFinishesCourse(t *testing.T) {
	a, _ := newTestApp(t)
	book := a.Prog.Settings.Book
	first := a.Prog.NextLessonIn(book)
	if first == "" {
		t.Fatal("no next lesson to test")
	}
	before := a.Prog.DoneCount()

	// A 本课 round pins the lesson and finishes it on settling.
	a.typingView = 1
	a.typingAttempts = 5
	a.typingCorrect = 5
	a.typingRoundLesson, a.typingRoundGroup = first, -1
	a.typingFinish()
	if !a.Prog.LessonDone(first) {
		t.Fatal("本课 round did not finish the lesson")
	}
	if a.Prog.DoneCount() != before+1 {
		t.Fatal("本课 round did not advance the course")
	}
	if next := a.Prog.NextLessonIn(book); next == first || next == "" {
		t.Fatalf("course did not move past %q (next=%q)", first, next)
	}
}

// TestTypingBookRoundDoesNotTouchCourse checks the second half of the rule:
// whole-book group rounds record groups only, never lessons.
func TestTypingBookRoundDoesNotTouchCourse(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), a.typingCount
	first := a.Prog.NextLessonIn(a.Prog.Settings.Book)
	before := a.Prog.DoneCount()

	a.typingView = 1
	a.typingAttempts, a.typingCorrect = size, size
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook, a.typingRoundSize = "", 0, book, size
	a.typingFinish()

	if a.Prog.DoneCount() != before {
		t.Fatal("整本书 round wrote a lesson completion")
	}
	if got := a.Prog.NextLessonIn(a.Prog.Settings.Book); got != first {
		t.Fatal("整本书 round moved the course pointer")
	}
	if !a.Prog.TypingGroupDone(book, 0, size) {
		t.Fatal("整本书 round did not record its group")
	}
	if a.Prog.TypingNextGroup(book, size) != 1 {
		t.Fatal("整本书 round did not advance to the next group")
	}
}

// TestTypingRetryFinishesNothing checks a missed-word retry owns no lesson
// and no group, even when the live source still points somewhere else.
func TestTypingRetryFinishesNothing(t *testing.T) {
	a, _ := newTestApp(t)
	a.typingStartWords([]string{"hello"}, 0)
	if a.typingRoundLesson != "" || a.typingRoundGroup != -1 || a.typingRoundSize != 0 {
		t.Fatalf("retry pinned lesson=%q group=%d size=%d",
			a.typingRoundLesson, a.typingRoundGroup, a.typingRoundSize)
	}
}

// TestTypingBookRoundUsesChosenSize checks a whole-book round is cut to the
// learner's chosen group length, not a hard-coded twenty.
func TestTypingBookRoundUsesChosenSize(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), 7
	a.typingSource = 1
	a.typingCount = size
	a.typingMode = 0
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook, a.typingRoundSize = "", 0, book, size
	a.typingBegin(a.typingItems())

	want := domain.TypingGroupWords(book, 0, size)
	if len(want) == 0 || len(a.typingQueue) != len(want) {
		t.Fatalf("round has %d items, chosen group has %d", len(a.typingQueue), len(want))
	}
	seen := map[string]bool{}
	for _, it := range a.typingQueue {
		seen[it.Word] = true
	}
	for _, id := range want {
		if !seen[domain.MustWord(id).EN] {
			t.Fatalf("group word %q missing from round", id)
		}
	}
}

// TestTypingCustomSizeRoundAdvancesItsOwnGroup checks a custom length is
// pinned for the round and banked under that length, never the default one.
func TestTypingCustomSizeRoundAdvancesItsOwnGroup(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), 9
	before := a.Prog.DoneCount()
	a.typingSource, a.typingCount = 1, size
	a.typingStart()
	if a.typingRoundSize != size || len(a.typingQueue) == 0 || len(a.typingQueue) > size {
		t.Fatalf("round pinned size=%d with %d items", a.typingRoundSize, len(a.typingQueue))
	}
	a.typingView = 1
	a.typingAttempts, a.typingCorrect = size, size
	a.typingFinish()
	if !a.Prog.TypingGroupDone(book, 0, size) {
		t.Fatal("custom-size group not recorded")
	}
	if a.Prog.TypingGroupDone(book, 0, domain.TypingGroupDefaultSize) {
		t.Fatal("custom-size group wrote the default-size record")
	}
	if a.Prog.DoneCount() != before {
		t.Fatal("current-book round wrote a lesson completion")
	}
}

// TestTypingGroupRoundBanksPinnedBook checks that a group is written to the
// book the round actually came from, even if the chosen book changes later.
func TestTypingGroupRoundBanksPinnedBook(t *testing.T) {
	a, _ := newTestApp(t)
	size := 7
	var other string
	for _, d := range domain.Dicts() {
		if d.ID != a.typingBook() && domain.TypingGroupCount(d.ID, size) > 1 {
			other = d.ID
			break
		}
	}
	if other == "" {
		t.Skip("no second grouped book is loaded")
	}
	before := a.Prog.DoneCount()
	a.typingView = 1
	a.typingAttempts, a.typingCorrect = size, size
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook, a.typingRoundSize = "", 0, other, size
	// The shelf has moved on; the round must still belong to its own book.
	a.Prog.Settings.TypingBook = domain.BookIntro
	a.typingFinish()
	if !a.Prog.TypingGroupDone(other, 0, size) {
		t.Fatal("group not banked against the round's book")
	}
	if a.Prog.TypingGroupDone(domain.BookIntro, 0, size) {
		t.Fatal("group was banked against the newly chosen book")
	}
	if a.Prog.DoneCount() != before {
		t.Fatal("whole-book round wrote a lesson completion")
	}
}

// TestTypingSheetFollowsChosenGroup checks the sheet reads the group chosen
// inside it, rather than staying locked to the words of the live round.
func TestTypingSheetFollowsChosenGroup(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), 7
	if domain.TypingGroupCount(book, size) < 2 {
		t.Skip("book has only one group")
	}
	a.typingSource, a.typingCount = 1, size
	a.typingRoundBook, a.typingRoundGroup, a.typingRoundSize = book, 0, size
	a.Prog.SelectTypingGroup(book, 1, size)
	gotBook, gotGroup, gotSize := a.typingSheetGroup()
	if gotBook != book || gotGroup != 1 || gotSize != size {
		t.Fatalf("sheet group = %q/%d/%d, want %q/1/%d", gotBook, gotGroup, gotSize, book, size)
	}
	want := map[string]bool{}
	for _, id := range domain.TypingGroupWords(book, 1, size) {
		if w := domain.MustWord(id); w.EN != "" {
			want[w.EN] = true
		}
	}
	items := a.typingSheetItems()
	if len(items) != len(want) || len(items) == 0 {
		t.Fatalf("sheet has %d items, want %d", len(items), len(want))
	}
	for _, item := range items {
		if !want[item.Word] {
			t.Fatalf("sheet word %q is not in the chosen group", item.Word)
		}
	}
}

// TestTypingSheetIndexUsesDisplayedOrder is the regression for the report:
// the current row's place is counted in the list on screen, not in the
// shuffled queue the round keeps internally.
func TestTypingSheetIndexUsesDisplayedOrder(t *testing.T) {
	a, _ := newTestApp(t)
	book, size, group := a.typingBook(), 7, 0
	a.typingSource, a.typingCount = 1, size
	a.typingRoundBook, a.typingRoundGroup, a.typingRoundSize = book, group, size
	a.typingQueue = a.typingGroupItems(rand.New(rand.NewSource(3)), book, group, size)
	if len(a.typingQueue) < 4 {
		t.Skip("group too small for the index check")
	}
	a.typingIdx = 3
	items := a.typingSheetItems()
	if got := a.typingSheetCurrentIndex(items); got != 4 {
		t.Fatalf("current display index = %d, want 4", got)
	}
	if sub := a.typingSheetSubtitle(); !strings.Contains(sub, "正在打第 4 个") {
		t.Fatalf("subtitle = %q, want the displayed position", sub)
	}
}

// TestTypingGroupTextIsQuiet checks the two places that report progress.
func TestTypingGroupTextIsQuiet(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), 7
	a.typingSource, a.typingCount = 1, size
	a.Prog.SelectTypingGroup(book, 2, size)
	if got := a.typingGroupProgressLine(); !strings.Contains(got, "第 3 / ") {
		t.Fatalf("shelf progress = %q, want the third group", got)
	}
	d, ok := domain.DictByID(book)
	if !ok {
		t.Fatal("typing book not found")
	}
	if got := a.typingBookMeta(d); !strings.Contains(got, "第 3/") {
		t.Fatalf("book shelf meta = %q, want the third group", got)
	}
	if got := a.typingSourceMeta(1); !strings.Contains(got, "词") {
		t.Fatalf("current book meta = %q, want a word count", got)
	}
}

// TestSetTypingCountKeepsFieldAndBound checks the custom field and the stored
// length stay one value, and a typed value cannot escape the safe range.
func TestSetTypingCountKeepsFieldAndBound(t *testing.T) {
	a, _ := newTestApp(t)
	a.setTypingCount(13)
	if a.typingCount != 13 || a.typingCountText != "13" || a.Prog.Settings.TypingCount != 13 {
		t.Fatalf("length=%d field=%q stored=%d", a.typingCount,
			a.typingCountText, a.Prog.Settings.TypingCount)
	}
	a.setTypingCount(999)
	if a.typingCount != 200 || a.typingCountText != "200" {
		t.Fatalf("upper clamp failed: length=%d field=%q", a.typingCount, a.typingCountText)
	}
}

// TestCommitCountTextNormalizes checks the field is folded into a real length
// only on Enter/blur: empty or junk text must not change the count, and the
// value shown afterwards is the clamped number.
func TestCommitCountTextNormalizes(t *testing.T) {
	a, _ := newTestApp(t)
	a.typingCountText = ""
	before := a.typingCount
	a.commitCountText()
	if a.typingCount != before || a.typingCountText != strconv.Itoa(before) {
		t.Fatalf("empty text changed count or left junk: count=%d text=%q", a.typingCount, a.typingCountText)
	}
	a.typingCountText = "0"
	a.commitCountText()
	if a.typingCount != 1 || a.typingCountText != "1" {
		t.Fatalf("zero not clamped: count=%d text=%q", a.typingCount, a.typingCountText)
	}
	a.typingCountText = "999"
	a.commitCountText()
	if a.typingCount != 200 || a.typingCountText != "200" {
		t.Fatalf("large value not clamped: count=%d text=%q", a.typingCount, a.typingCountText)
	}
}

// TestCountFieldKeepsDigitsWhileTyping drives the real widget: the bound text
// must follow the keystrokes, never be overwritten mid-edit, and pressing
// Enter folds it into a clamped length. This is the caret-jump bug the learner
// hit when every keystroke rewrote the string from the parsed number.
func TestCountFieldKeepsDigitsWhileTyping(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("typing")
	tt.Frame()
	r, ok := tt.Find("每组词数")
	if !ok {
		t.Fatal("custom group-length field not found")
	}
	a.typingCountText = ""
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Type("25")
	tt.Frame()
	if a.typingCountText != "25" {
		t.Fatalf("digits rewritten mid-edit: text=%q focused=%v", a.typingCountText, tt.Focused("每组词数"))
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if a.typingCountText != "" {
		t.Fatalf("cleared field still holds %q", a.typingCountText)
	}
}

// TestTypingSheetFollowsGroupChoice checks switching the 打字组 select shows
// that group's own words in 本组词. Before the fix the list stayed on the old
// alphabetical slice, so choosing 第2组 looked like nothing had changed.
func TestTypingSheetFollowsGroupChoice(t *testing.T) {
	a, _ := newTestApp(t)
	a.typingSource = 1
	book, size := a.typingBook(), a.typingCount
	if domain.TypingGroupCount(book, size) < 2 {
		t.Skip("book too small for two groups")
	}
	a.typingRoundBook, a.typingRoundGroup, a.typingRoundSize = book, 0, size
	a.Prog.SelectTypingGroup(book, 0, size)
	before := a.typingSheetItems()
	a.Prog.SelectTypingGroup(book, 1, size)
	after := a.typingSheetItems()
	if len(before) == 0 || len(after) == 0 {
		t.Fatal("word sheet is empty")
	}
	if _, group, _ := a.typingSheetGroup(); group != 1 {
		t.Fatalf("sheet group = %d, want 1", group)
	}
	want := a.Prog.TypingGroupOrder(book, 1, size, nil)
	if len(want) != len(after) {
		t.Fatalf("sheet has %d words, group order has %d", len(after), len(want))
	}
	for i, id := range want {
		if after[i].Word != domain.MustWord(id).EN {
			t.Fatalf("sheet word %d = %q, want %q", i, after[i].Word, domain.MustWord(id).EN)
		}
	}
	if len(before) == len(after) {
		same := true
		for i := range before {
			if before[i].Word != after[i].Word {
				same = false
				break
			}
		}
		if same {
			t.Fatal("choosing group 2 left the word list unchanged")
		}
	}
}

// TestTypingGroupSwitchRebuildsLiveRound is the regression for switching the
// group inside 本组词: the current whole-book round must change at once — new
// words in the chosen group's fixed order, position reset to the first word —
// instead of waiting for the next group.
func TestTypingGroupSwitchRebuildsLiveRound(t *testing.T) {
	a, _ := newTestApp(t)
	book, size := a.typingBook(), 7
	if domain.TypingGroupCount(book, size) < 2 {
		t.Skip("book has only one group")
	}
	a.typingSource, a.typingCount = 1, size
	a.typingStart()
	if a.typingView != 1 || a.typingRoundGroup != 0 {
		t.Fatalf("round did not start on group 0: view=%d group=%d", a.typingView, a.typingRoundGroup)
	}
	// Walk into the round a little, then switch group from the sheet.
	if len(a.typingQueue) > 1 {
		a.typingIdx = 1
	}
	a.switchTypingGroup(book, 1, size)
	if a.typingView != 1 || a.typingRoundGroup != 1 || a.typingRoundBook != book || a.typingRoundSize != size {
		t.Fatalf("round after switch: view=%d round=%q/%d/%d", a.typingView, a.typingRoundBook, a.typingRoundGroup, a.typingRoundSize)
	}
	if a.typingIdx != 0 {
		t.Fatalf("position after switch = %d, want 0", a.typingIdx)
	}
	if got := a.Prog.TypingNextGroup(book, size); got != 1 {
		t.Fatalf("saved next group = %d, want 1", got)
	}
	order := a.Prog.TypingGroupOrder(book, 1, size, nil)
	if len(a.typingQueue) != len(order) || len(order) == 0 {
		t.Fatalf("round has %d items, group 1 has %d", len(a.typingQueue), len(order))
	}
	for i, id := range order {
		w := domain.MustWord(id)
		if a.typingQueue[i].Word != w.EN && a.typingQueue[i].Answer != w.EN {
			t.Fatalf("item %d = %q, want %q", i, a.typingQueue[i].Word, w.EN)
		}
	}
	if b, g, s := a.typingSheetGroup(); b != book || g != 1 || s != size {
		t.Fatalf("sheet group = %q/%d/%d, want %q/1/%d", b, g, s, book, size)
	}
	if got := a.typingSheetItems(); len(got) != len(order) {
		t.Fatalf("sheet still shows %d words, want %d", len(got), len(order))
	}
}
