package views

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

func courseMarksTestLesson() speecher.CourseLesson {
	spans := func(s string) []speecher.Span { return []speecher.Span{{Text: s}} }
	return speecher.CourseLesson{
		Slug: "marks", Level: "a1", No: 1, Title: "标记课", Goal: "测试高亮与笔记",
		Minutes: 8,
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Kind: "grammar", Blocks: []speecher.CourseBlock{
				{Kind: "p", Spans: spans("今天天气很好。")},
				{Kind: "p", Spans: []speecher.Span{
					{Text: "先看 "}, {Text: "hello", EN: true}, {Text: " 这个词。"},
				}},
				{Kind: "note", Note: "给中文母语者", Items: [][]speecher.Span{spans("注意否定句的语序。")}},
			}},
			{ID: "s1", Title: "练习", Kind: "exercises", Blocks: nil},
		},
	}
}

func openCourseMarksTest(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	setExtraCache(t)
	// Entrances run on the wall clock while the tester moves its own, so a
	// test that clicks a control while it is still sliding in would aim at
	// where the control was a frame ago. Keep the controls at rest; the
	// closing flags and their wall-clock cleanup are still exercised.
	wasStill := design.Still()
	design.SetStill(true)
	t.Cleanup(func() { design.SetStill(wasStill) })
	a, tt := newTestApp(t)
	a.appearance = "light"
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "marks"
	a.courseLesson = courseMarksTestLesson()
	a.courseLessonLoaded = true
	tt.Frame()
	return a, tt
}

func marksSettle(tt *ui.Tester) {
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
}

// marksWaitExit waits out a sheet's wall-clock exit (the app measures it
// with time.Now) and rebuilds so the cleanup runs.
func marksWaitExit(tt *ui.Tester) {
	time.Sleep(design.SheetExit + 30*time.Millisecond)
	tt.Frame()
	tt.Frame()
}

func markFor(t *testing.T, a *App, lineID string) (domain.CourseMark, bool) {
	t.Helper()
	if a.Prog == nil {
		t.Fatal("no progress")
	}
	return a.Prog.CourseMarkOf(lineID)
}

// TestCourseHighlightAndNote drives the whole highlight-and-note flow: select
// a sentence, choose a colour, write a note, list it in the drawer, filter,
// delete with its two-step confirmation, and remove a highlight with its
// armed clear. It also checks that the old word lookup still owns clicks on
// Latin words.
func TestCourseHighlightAndNote(t *testing.T) {
	a, tt := openCourseMarksTest(t)
	if !tt.HasText("高亮与笔记") {
		t.Fatalf("lesson head has no notes entry")
	}
	if !tt.HasText("今天天气很好。") {
		t.Fatalf("sentence did not draw: %v", tt.Texts())
	}

	// Selecting a sentence raises the floating bar.
	if err := tt.Click("今天天气很好。"); err != nil {
		t.Fatalf("click sentence: %v", err)
	}
	marksSettle(tt)
	lineID := "marks:s0:p0:l0"
	if a.courseSelLine != lineID {
		t.Fatalf("selected line = %q, want %q", a.courseSelLine, lineID)
	}
	if !tt.HasText("写笔记") || !tt.HasText("清除标记") {
		t.Fatalf("selection bar missing: %v", tt.Texts())
	}

	// A colour writes the mark with its lesson, step and quote.
	if err := tt.Click("黄色高亮"); err != nil {
		t.Fatalf("click yellow: %v", err)
	}
	marksSettle(tt)
	m, ok := markFor(t, a, lineID)
	if !ok || m.Color != 1 || m.Slug != "marks" || m.Step != "marks:s0" || m.Quote != "今天天气很好。" {
		t.Fatalf("yellow mark = %+v ok=%v", m, ok)
	}
	// Changing the colour keeps the same mark and updates its stamp.
	if err := tt.Click("绿色高亮"); err != nil {
		t.Fatalf("click green: %v", err)
	}
	marksSettle(tt)
	m, _ = markFor(t, a, lineID)
	if m.Color != 2 {
		t.Fatalf("colour did not change: %+v", m)
	}

	// The note card opens, types, and saves alongside the colour.
	if err := tt.Click("写笔记"); err != nil {
		t.Fatalf("click 写笔记: %v", err)
	}
	marksSettle(tt)
	if !a.courseNoteOpen || !tt.HasText("保存笔记") || !tt.HasText("句子笔记") {
		t.Fatalf("note card did not open: open=%v texts=%v", a.courseNoteOpen, tt.Texts())
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("note field did not take focus")
	}
	tt.Type("很自然的开场。")
	tt.Frame()
	if a.courseNoteDraft != "很自然的开场。" {
		t.Fatalf("draft = %q", a.courseNoteDraft)
	}
	if err := tt.Click("保存笔记"); err != nil {
		t.Fatalf("click 保存笔记: %v", err)
	}
	marksSettle(tt)
	m, _ = markFor(t, a, lineID)
	if m.Color != 2 || m.Note != "很自然的开场。" {
		t.Fatalf("saved mark = %+v", m)
	}
	marksWaitExit(tt)
	if a.courseNoteOpen || a.courseNoteClosing {
		t.Fatalf("note card stayed open")
	}
	if !tt.HasText("很自然的开场。") {
		t.Fatalf("note row is not drawn under the sentence: %v", tt.Texts())
	}

	// Clicking the note strip opens the note card pre-filled.
	if err := tt.Click("很自然的开场。"); err != nil {
		t.Fatalf("click note strip: %v", err)
	}
	marksSettle(tt)
	if !a.courseNoteOpen || a.courseNoteDraft != "很自然的开场。" {
		t.Fatalf("note card did not reopen with draft: open=%v draft=%q", a.courseNoteOpen, a.courseNoteDraft)
	}
	// Escape folds only the card, keeping the sentence selected.
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	marksSettle(tt)
	marksWaitExit(tt)
	if a.courseNoteOpen || a.courseNoteClosing || a.courseSelLine != lineID {
		t.Fatalf("cancel closed selection too: note=%v closing=%v sel=%q", a.courseNoteOpen, a.courseNoteClosing, a.courseSelLine)
	}

	// The drawer lists the mark with its quote and note.
	if err := tt.Click("高亮与笔记"); err != nil {
		t.Fatalf("open drawer: %v", err)
	}
	marksSettle(tt)
	if !a.courseMarksOpen || a.courseMarksClosing {
		t.Fatalf("drawer did not open")
	}
	for _, want := range []string{"今天天气很好。", "很自然的开场。", "全部", "高亮", "笔记", "跳转"} {
		if !tt.HasText(want) {
			t.Fatalf("drawer missing %q: %v", want, tt.Texts())
		}
	}
	// Filtering to notes keeps it, filtering to highlights keeps it, and the
	// counts read 1 / 1 / 1.
	if err := tt.Click("笔记标记"); err != nil {
		t.Fatalf("filter notes: %v", err)
	}
	marksSettle(tt)
	if a.courseMarksFilter != 2 || !tt.HasText("很自然的开场。") {
		t.Fatalf("note filter lost the mark")
	}
	if err := tt.Click("高亮标记"); err != nil {
		t.Fatalf("filter highlights: %v", err)
	}
	marksSettle(tt)
	if a.courseMarksFilter != 1 || !tt.HasText("今天天气很好。") {
		t.Fatalf("highlight filter lost the mark")
	}

	// Delete waits for a second press.
	if err := tt.Click("删除标记"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	tt.Frame()
	if _, ok := markFor(t, a, lineID); !ok {
		t.Fatalf("first press deleted the mark")
	}
	if !tt.HasText("再点一次删除") {
		t.Fatalf("delete did not arm: %v", tt.Texts())
	}
	if err := tt.Click("删除标记"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	marksSettle(tt)
	if _, ok := markFor(t, a, lineID); ok {
		t.Fatalf("second press did not delete the mark")
	}
	if a.Prog.CourseMarks == nil || len(a.Prog.CourseMarks) != 0 {
		t.Fatalf("marks left: %+v", a.Prog.CourseMarks)
	}
	// With nothing left, the drawer shows its empty state.
	if !tt.HasText("还没有高亮或笔记") {
		t.Fatalf("drawer empty state missing: %v", tt.Texts())
	}

	// Close the drawer and wait out its exit.
	if err := tt.Click("关闭笔记"); err != nil {
		t.Fatalf("close drawer: %v", err)
	}
	tt.Frame()
	if !a.courseMarksClosing {
		t.Fatalf("drawer did not start closing")
	}
	marksWaitExit(tt)
	if a.courseMarksOpen || a.courseMarksClosing {
		t.Fatalf("drawer did not finish closing")
	}

	// The armed clear on the bar expires after a moment; a second click
	// inside its window wipes both colour and note. Deleting the mark from
	// the drawer put the old selection bar away, so select the sentence again.
	if err := tt.Click("今天天气很好。"); err != nil {
		t.Fatalf("reselect sentence: %v", err)
	}
	marksSettle(tt)
	if err := tt.Click("绿色高亮"); err != nil {
		t.Fatalf("recolour: %v", err)
	}
	marksSettle(tt)
	if err := tt.Click("清除标记"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	tt.Frame()
	if !tt.HasText("再点一次清除") {
		t.Fatalf("clear did not arm")
	}
	a.courseClearArmAt = time.Now().Add(-courseClearArm - time.Millisecond)
	tt.Frame()
	if tt.HasText("再点一次清除") {
		t.Fatalf("clear arm did not expire")
	}
	if err := tt.Click("清除标记"); err != nil {
		t.Fatalf("click clear again: %v", err)
	}
	tt.Frame()
	if _, ok := markFor(t, a, lineID); !ok {
		t.Fatalf("re-armed click deleted without a fresh confirmation")
	}
	if err := tt.Click("再点一次清除"); err != nil {
		t.Fatalf("confirm clear: %v", err)
	}
	marksSettle(tt)
	if _, ok := markFor(t, a, lineID); ok {
		t.Fatalf("confirmed clear left the mark")
	}
	if a.courseSelLine == "" {
		t.Fatalf("clearing closed the selection bar on its own")
	}
	// Escape puts the bar away with its exit.
	if err := tt.Click("收起高亮工具条"); err != nil {
		t.Fatalf("close bar: %v", err)
	}
	marksSettle(tt)
	marksWaitExit(tt)
	if a.courseSelLine != "" || tt.HasText("写笔记") {
		t.Fatalf("bar stayed after closing: %q", a.courseSelLine)
	}

	// Word lookup still belongs to the Latin word, not the sentence.
	if err := tt.Click("hello"); err != nil {
		t.Fatalf("click hello: %v", err)
	}
	tt.Frame()
	if !a.lookupOn || a.lookupHit.Display != "hello" {
		t.Fatalf("word lookup did not open: on=%v hit=%+v", a.lookupOn, a.lookupHit)
	}
	if a.courseSelLine != "" {
		t.Fatalf("clicking a word selected its line: %q", a.courseSelLine)
	}
}

// TestCourseNoteEscapeAndKeyboardSave checks the note field's own keys: Esc
// folds the card without saving, Cmd+Enter saves, and deleting a note keeps
// the highlight colour.
func TestCourseNoteEscapeAndKeyboardSave(t *testing.T) {
	a, tt := openCourseMarksTest(t)
	lineID := "marks:s0:p0:l0"
	if err := tt.Click("今天天气很好。"); err != nil {
		t.Fatal(err)
	}
	marksSettle(tt)
	if err := tt.Click("黄色高亮"); err != nil {
		t.Fatal(err)
	}
	marksSettle(tt)
	if err := tt.Click("写笔记"); err != nil {
		t.Fatal(err)
	}
	marksSettle(tt)
	tt.Type("草稿")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	marksSettle(tt)
	marksWaitExit(tt)
	if a.courseNoteOpen || a.courseNoteClosing {
		t.Fatalf("Escape did not close the note card: open=%v closing=%v", a.courseNoteOpen, a.courseNoteClosing)
	}
	m, _ := markFor(t, a, lineID)
	if m.Note != "" || m.Color != 1 {
		t.Fatalf("Escape saved the draft or lost the colour: %+v", m)
	}
	if a.courseSelLine != lineID {
		t.Fatalf("Escape closed the whole bar instead of the card")
	}

	// Reopen, type and save with Cmd+Enter.
	if err := tt.Click("写笔记"); err != nil {
		t.Fatal(err)
	}
	marksSettle(tt)
	tt.Type("键盘保存")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	marksSettle(tt)
	m, _ = markFor(t, a, lineID)
	if m.Note != "键盘保存" || m.Color != 1 {
		t.Fatalf("keyboard save = %+v", m)
	}

	// Open the card from the note strip and delete only the note.
	if err := tt.Click("键盘保存"); err != nil {
		t.Fatalf("click note strip: %v", err)
	}
	marksSettle(tt)
	if err := tt.Click("删除笔记"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("再点一次删除") {
		t.Fatalf("delete note did not arm")
	}
	if err := tt.Click("再点一次删除"); err != nil {
		t.Fatal(err)
	}
	marksSettle(tt)
	m, ok := markFor(t, a, lineID)
	if !ok || m.Note != "" || m.Color != 1 {
		t.Fatalf("deleting the note changed the mark wrongly: %+v ok=%v", m, ok)
	}
}

// TestCourseMarksDrawerJumpsBack puts a mark on a line far down a long lesson,
// opens the drawer from the head and jumps to it: the off-screen step is built
// for the jump, the lesson glides to the marked line and the line pulses.
func TestCourseMarksDrawerJumpsBack(t *testing.T) {
	a, tt := openCourseMarksTest(t)
	lesson := courseMarksTestLesson()
	var filler []speecher.CourseBlock
	for i := 0; i < 16; i++ {
		filler = append(filler, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把页面撑高，让第二步落在视口之外，只能靠抽屉跳回去。"}}})
	}
	lesson.Steps[0].Blocks = filler
	lesson.Steps[1].Blocks = []speecher.CourseBlock{
		{Kind: "p", Spans: []speecher.Span{{Text: "第二段的目标句子。"}}},
	}
	a.courseLesson = lesson
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	targetID := "marks:s1:p0:l0"
	a.Prog.PutCourseMark(targetID, domain.CourseMark{
		Slug: "marks", Step: "marks:s1", Quote: "第二段的目标句子。", Color: 4,
		Note: "要复习", At: time.Now().Unix(),
	}, time.Now())
	tt.Frame()

	if err := tt.Click("高亮与笔记"); err != nil {
		t.Fatalf("open drawer: %v", err)
	}
	marksSettle(tt)
	if !a.courseMarksOpen || !tt.HasText("第二段的目标句子。") || !tt.HasText("要复习") {
		t.Fatalf("drawer item missing: %v", tt.Texts())
	}
	if a.courseDetailScroll.Y > 2 {
		t.Fatalf("lesson moved before the jump: %v", a.courseDetailScroll.Y)
	}
	if err := tt.Click("跳转"); err != nil {
		t.Fatalf("click jump: %v", err)
	}
	tt.Frame()
	if a.courseNoteJump == "" {
		t.Fatalf("jump was not queued")
	}
	// Let the drawer exit and the lesson glide to the line.
	arrived := false
	for i := 0; i < 80; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		if a.courseNoteJump == "" {
			arrived = true
			break
		}
	}
	if !arrived {
		t.Fatalf("jump never landed: y=%v scroll=%v abs=%v", a.courseNoteJump, a.courseDetailScroll.Y, a.courseLineAbs[targetID])
	}
	if a.courseDetailScroll.Y <= 0 {
		t.Fatalf("lesson did not scroll to the marked line")
	}
	if a.courseFlashLine != targetID {
		t.Fatalf("landing did not pulse the line: flash=%q", a.courseFlashLine)
	}
	if _, ok := a.courseLineAbs[targetID]; !ok {
		t.Fatalf("jumped line has no recorded position")
	}
	if _, ok := a.courseLineMark(targetID); !ok {
		t.Fatalf("mark disappeared")
	}
	// The pulse decays and the drawer is fully closed.
	time.Sleep(courseFlashDur + 30*time.Millisecond)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.courseFlashLine != "" {
		t.Fatalf("pulse did not decay: %q", a.courseFlashLine)
	}
	if a.courseMarksOpen || a.courseMarksClosing {
		t.Fatalf("drawer stayed open after jump")
	}
}

// TestCourseMarksThemeRender checks marks, the selection bar, the note card
// and the drawer in the hand-drawn and Christmas themes, by day and at night.
func TestCourseMarksThemeRender(t *testing.T) {
	for _, appearance := range []string{"sketch", "christmas"} {
		for _, dark := range []bool{false, true} {
			a, tt := openCourseMarksTest(t)
			tt.SetDark(dark)
			a.appearance = appearance
			tt.Frame()
			if err := tt.Click("今天天气很好。"); err != nil {
				t.Fatalf("%s dark=%v click sentence: %v", appearance, dark, err)
			}
			marksSettle(tt)
			if err := tt.Click("黄色高亮"); err != nil {
				t.Fatalf("%s dark=%v yellow: %v", appearance, dark, err)
			}
			marksSettle(tt)
			if err := tt.Click("写笔记"); err != nil {
				t.Fatalf("%s dark=%v write note: %v", appearance, dark, err)
			}
			marksSettle(tt)
			tt.Type("主题里的笔记")
			tt.Frame()
			if err := tt.Click("保存笔记"); err != nil {
				t.Fatalf("%s dark=%v save: %v", appearance, dark, err)
			}
			marksSettle(tt)
			if !tt.HasText("主题里的笔记") {
				t.Fatalf("%s dark=%v note missing", appearance, dark)
			}
			if err := tt.Click("高亮与笔记"); err != nil {
				t.Fatalf("%s dark=%v drawer: %v", appearance, dark, err)
			}
			marksSettle(tt)
			if !tt.HasText("高亮与笔记") || !tt.HasText("主题里的笔记") {
				t.Fatalf("%s dark=%v drawer missing text", appearance, dark)
			}
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			if a.courseMarksClosing || !a.courseMarksOpen {
				t.Fatalf("%s dark=%v drawer state", appearance, dark)
			}
		}
	}
}
