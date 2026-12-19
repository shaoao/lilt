package views

import (
	"strings"
	"testing"
	"time"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

// TestCourseSavesScrolledPosition pins the record's step: scrolling into a
// later step must save that step, not always the first one.
func TestCourseSavesScrolledPosition(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	var long []speecher.CourseBlock
	for i := 0; i < 20; i++ {
		long = append(long, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把页面撑高，让后面的步骤落在视口之外。"}}})
	}
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "记录", Minutes: 30,
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Minutes: 10, Blocks: long},
			{ID: "s1", Title: "课文", Minutes: 10, Blocks: long},
			{ID: "s2", Title: "练习", Minutes: 10, Blocks: long},
		},
	}
	a.courseLessonLoaded = true
	a.courseDone = map[string]bool{}
	a.courseEnsureState()
	tt.Frame()
	for i := 0; i < 8; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	a.courseDetailScroll.ScrollTo(0, a.courseDetailScroll.MaxY, design.Instant)
	for i := 0; i < 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.courseCurrent != 2 {
		t.Fatalf("current = %d, want 2", a.courseCurrent)
	}
	a.courseStoreSpot(time.Now())
	rec := a.Prog.CourseRecordOf("test")
	if rec.Index != 2 || rec.Step != "test:s2" {
		t.Fatalf("saved index=%d step=%q, want 2 and test:s2", rec.Index, rec.Step)
	}
	if rec.Offset <= 0 {
		t.Fatalf("saved offset = %v", rec.Offset)
	}
}

// TestCourseSampleAnswerFolds pins the disclosure: the answer is hidden
// until 显示答案 is pressed, then the words parsed from the page appear.
func TestCourseSampleAnswerFolds(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "答案",
		Steps: []speecher.CourseStep{{
			ID: "s0", Title: "语法",
			Blocks: []speecher.CourseBlock{{
				Kind: "sample", Title: "显示答案",
				Child: []speecher.CourseBlock{{
					Kind: "p", Spans: []speecher.Span{{Text: "三个词——I am Tom", EN: false}},
				}},
			}},
		}},
	}
	a.courseLessonLoaded = true
	a.courseDone = map[string]bool{}
	a.courseEnsureState()
	tt.Frame()
	for i := 0; i < 20; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("显示答案") {
		t.Fatalf("the disclosure is missing")
	}
	if tt.HasText("I am Tom") {
		t.Fatalf("the answer should start folded")
	}
	if err := tt.Click("显示答案"); err != nil {
		t.Fatalf("show answer: %v", err)
	}
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if !tt.HasText("I am Tom") {
		t.Fatalf("the answer did not open")
	}
}

// TestCourseRecoversAfterAnotherApp pins the return path: leaving the course
// frees the lesson, and coming back must open it again instead of showing a
// blank page.
func TestCourseRecoversAfterAnotherApp(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseSlug = ""
	a.courseLessonLoaded = false
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.Prog.LastCourse = "a1-01"
	tt.Frame()
	if a.courseSlug != "a1-01" || !a.courseLessonBusy {
		t.Fatalf("the lesson was not reopened: slug=%q busy=%v", a.courseSlug, a.courseLessonBusy)
	}
	if !tt.HasText("正在打开课程") {
		t.Fatalf("the page is blank after returning")
	}
}

// TestCourseShelfShowsResumeAndCompletion pins the shelf marks: the lesson
// in progress carries 继续 and is offered as the resume card, and a finished
// one carries 已完成.
func TestCourseShelfShowsResumeAndCompletion(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 0
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	now := time.Now()
	a.Prog.PutCourseRecord("a1-02", domain.CourseRecord{
		Step: "a1-02:s1", Index: 1, Title: "问对方名字", Total: 2,
		Done: []string{"a1-02:s0", "a1-02:s1"}, Complete: true,
	}, now)
	a.Prog.PutCourseRecord("a1-01", domain.CourseRecord{
		Step: "a1-01:s1", Index: 1, Title: "自我介绍", Offset: 30, Total: 2,
		Done: []string{"a1-01:s0"},
	}, now)
	a.Prog.LastCourse = "a1-01"
	tt.Frame()

	for _, want := range []string{"继续上次学习", "继续学习", "已完成", "继续"} {
		if !tt.HasText(want) {
			t.Errorf("shelf is missing %q", want)
		}
	}
}

// TestCourseFilterSheetAndHidesDone pins both filters: the sheet lists the
// two switches, and 只看未完成 drops a finished lesson from the shelf.
func TestCourseFilterSheetAndHidesDone(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 0
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	now := time.Now()
	a.Prog.PutCourseRecord("a1-02", domain.CourseRecord{
		Step: "a1-02:s1", Index: 1, Total: 1, Done: []string{"a1-02:s0"}, Complete: true,
	}, now)
	a.Prog.LastCourse = "a1-02"
	tt.Frame()

	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("filter button: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"筛选课程", "未完成", "复习与测试", "显示 3 / 3 课"} {
		if !tt.HasText(want) {
			t.Errorf("filter sheet is missing %q", want)
		}
	}

	if err := tt.Click("未完成"); err != nil {
		t.Fatalf("未完成: %v", err)
	}
	tt.Frame()
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("close filter: %v", err)
	}
	tt.Frame()
	if tt.HasText("问对方名字") {
		t.Fatalf("a finished lesson stayed under 未完成")
	}
	if !tt.HasText("自我介绍") {
		t.Fatalf("the unfinished lesson disappeared")
	}

	a.courseOnlyReview = true
	a.courseHideDone = false
	tt.Frame()
	if tt.HasText("问路") {
		t.Fatalf("a plain lesson stayed under 复习与测试")
	}
	if !tt.HasText("问对方名字") {
		t.Fatalf("the review lesson disappeared")
	}
}

// TestCourseLessonResumesAndMarksDone pins the lesson page: it scrolls back
// to the recorded step, says 当前位置 with a bar per step, and marks the
// finished step.
func TestCourseLessonResumesAndMarksDone(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	var long []speecher.CourseBlock
	for i := 0; i < 16; i++ {
		long = append(long, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把页面撑高，让后面的步骤落在视口之外。"}}})
	}
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "续学", Minutes: 20,
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Minutes: 5, Blocks: long},
			{ID: "s1", Title: "课文", Minutes: 8, Blocks: long},
			{ID: "s2", Title: "练习", Minutes: 7, Blocks: long},
		},
	}
	a.courseLessonLoaded = true
	a.Prog.PutCourseRecord("test", domain.CourseRecord{
		Step: "test:s1", Index: 1, Title: "课文", Total: 3, Done: []string{"test:s0"},
	}, time.Now())
	a.courseLoadSpot()
	tt.Frame()
	for i := 0; i < 24; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	// The page opens at the top; the prompt offers the saved place.
	if a.courseDetailScroll.Y > 1 {
		t.Fatalf("the lesson should open at the top, y=%v", a.courseDetailScroll.Y)
	}
	if !tt.HasText("继续上次学习") {
		t.Fatalf("the resume prompt did not appear")
	}
	if err := tt.Click("继续第 2 步"); err != nil {
		t.Fatalf("continue: %v", err)
	}
	if a.courseResumeAsk || a.courseJump == "" {
		t.Fatalf("continue did not arm a jump: ask=%v jump=%q", a.courseResumeAsk, a.courseJump)
	}
	for i := 0; i < 60; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}

	if a.courseDetailScroll.Y <= 0 {
		t.Fatalf("the lesson did not resume: y=%v", a.courseDetailScroll.Y)
	}
	if a.courseCurrent != 1 {
		t.Fatalf("current step = %d, want 1", a.courseCurrent)
	}
	if tt.HasText("继续上次学习") {
		t.Fatalf("the resume prompt stayed after continuing")
	}

	// The outline is an overlay: it opens on request and jumps exactly.
	a.courseDetailScroll.Y = 0
	tt.Frame()
	if err := tt.Click("显示目录"); err != nil {
		t.Fatalf("show outline: %v", err)
	}
	for i := 0; i < 30; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("课程目录") {
		t.Fatalf("the outline did not open")
	}
	if !tt.HasText("已完成 1 / 3") {
		t.Fatalf("the outline progress is wrong")
	}
	before := a.courseDetailScroll.Y
	if err := tt.Click("跳到练习"); err != nil {
		t.Fatalf("jump to 练习: %v", err)
	}
	for i := 0; i < 60; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if a.courseCurrent != 2 || a.courseDetailScroll.Y <= before {
		t.Fatalf("jump landed at step %d y=%v (before %v)",
			a.courseCurrent, a.courseDetailScroll.Y, before)
	}
	if y, ok := a.courseStepAbs["test:s2"]; ok {
		want := max(0, y-courseJumpLead)
		if d := a.courseDetailScroll.Y - want; d < -2 || d > 2 {
			t.Fatalf("jump is off by %v (y=%v want=%v)", d, a.courseDetailScroll.Y, want)
		}
	}
}

// TestCourseResumeReturnsToSavedOffset pins the point of the resume offer:
// 继续 goes back to the viewport the reader left, not to the top of the step
// it happens to be called 语法.
func TestCourseResumeReturnsToSavedOffset(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	var long []speecher.CourseBlock
	for i := 0; i < 24; i++ {
		long = append(long, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把页面撑高，让后面的步骤落在视口之外。"}}})
	}
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "精确续学", Minutes: 30,
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Minutes: 10, Blocks: long},
			{ID: "s1", Title: "课文", Minutes: 10, Blocks: long},
			{ID: "s2", Title: "练习", Minutes: 10, Blocks: long},
		},
	}
	a.courseLessonLoaded = true
	a.Prog.PutCourseRecord("test", domain.CourseRecord{
		Step: "test:s1", Index: 1, Title: "课文", Total: 3, Done: []string{"test:s0"},
		Offset: 1180,
	}, time.Now())
	a.courseLoadSpot()
	tt.Frame()
	for i := 0; i < 24; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("继续第 2 步"); err != nil {
		t.Fatalf("continue: %v", err)
	}
	for i := 0; i < 90; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	want := float32(1180)
	if a.courseDetailScroll.MaxY > 0 {
		want = min(want, a.courseDetailScroll.MaxY)
	}
	if d := a.courseDetailScroll.Y - want; d < -3 || d > 3 {
		t.Fatalf("resumed at y=%v, want %v (max %v)", a.courseDetailScroll.Y, want, a.courseDetailScroll.MaxY)
	}
	if a.courseResumeAsk || !a.courseResumeOut.IsZero() {
		t.Fatalf("the offer stayed or is still on its way out")
	}
}

// TestCourseOutlineSlidesFromTheLeft pins the outline's bearings: it is shut
// until asked for, opens on a curve so both the pane and the lesson move,
// and goes away again when closed.
func TestCourseOutlineSlidesFromTheLeft(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", Title: "目录",
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Minutes: 5},
			{ID: "s1", Title: "课文", Minutes: 8},
			{ID: "s2", Title: "练习", Minutes: 7, Optional: true},
		},
	}
	a.courseLessonLoaded = true
	a.courseDone = map[string]bool{}
	a.courseEnsureState()
	tt.Frame()
	if a.courseSideOpen() != 0 {
		t.Fatalf("the outline opens on its own: %v", a.courseSideOpen())
	}
	if err := tt.Click("显示目录"); err != nil {
		t.Fatalf("show outline: %v", err)
	}
	// The pane is on its way in, not already there: the curve starts at the
	// shut end and only the clock finishes it.
	if a.courseSideAt.IsZero() || a.courseSideOpen() >= 1 {
		t.Fatalf("the outline jumped instead of sliding: at=%v open=%v",
			a.courseSideAt, a.courseSideOpen())
	}
	for i := 0; i < 120 && a.courseSideOpen() < 0.99; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if open := a.courseSideOpen(); open < 0.99 {
		t.Fatalf("the outline did not settle open: %v", open)
	}
	if !tt.HasText("课程目录") || !tt.HasText("可选") {
		t.Fatalf("the outline has no title or optional rule")
	}
	if err := tt.Click("收起目录"); err != nil {
		t.Fatalf("close outline: %v", err)
	}
	for i := 0; i < 120 && a.courseSideOpen() > 0.01; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if open := a.courseSideOpen(); open > 0.01 {
		t.Fatalf("the outline did not settle shut: %v", open)
	}
}

// TestCourseOutlineKeepsItsOwnSpace pins the layout rule: the outline is a
// column beside the lesson and puts itself away when the window has no room
// for both, then comes back by itself when the window is widened.
func TestCourseOutlineKeepsItsOwnSpace(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", Title: "占位",
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Minutes: 5},
			{ID: "s1", Title: "发音", Minutes: 5},
			{ID: "s2", Title: "练习", Minutes: 5},
		},
	}
	a.courseLessonLoaded = true
	a.courseDone = map[string]bool{}
	a.courseEnsureState()
	a.courseSidePinned = true
	a.courseSideAt = time.Time{}
	a.courseSideFrom, a.courseSideTo = 1, 1
	tt.Frame()
	if !a.courseSideFit {
		t.Fatalf("a 1180 window has no room for the outline")
	}
	tt.SetSize(900, 820)
	for i := 0; i < 120 && a.courseSideOpen() > 0.01; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if open := a.courseSideOpen(); open > 0.01 {
		t.Fatalf("the outline stayed open in a 900 window: %v", open)
	}
	if a.courseSideFit {
		t.Fatalf("the page still believes it has room")
	}
	tt.SetSize(1180, 820)
	for i := 0; i < 120 && a.courseSideOpen() < 0.99; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if open := a.courseSideOpen(); open < 0.99 {
		t.Fatalf("the outline did not return when the window widened: %v", open)
	}
}

// TestCourseTaskStepFinishesWhenAllChecked pins the exercise half of
// completion: a step whose every task has a verdict is done, and the whole
// lesson is complete once every required step is.
func TestCourseTaskStepFinishesWhenAllChecked(t *testing.T) {
	a, _ := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseSlug = "test"
	a.courseLesson = courseTestLesson()
	a.courseDone = map[string]bool{}
	a.courseChecked = map[string]bool{"test:t1": true, "test:t2": true, "test:t3": true, "test:t4": true}
	a.courseRefreshTaskDone()
	if !a.courseDone["test:s0"] {
		t.Fatalf("the exercise step did not finish: %v", a.courseDone)
	}
	if !a.courseAllDone() {
		t.Fatalf("the lesson should be complete")
	}
}

// TestReadingShelfAndArticleResume pins the reading half: the shelf offers
// the last passage, and opening it restores the recorded fraction.
func TestReadingShelfAndArticleResume(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 0
	a.readCatalog = []speecher.ReadingLesson{
		{Slug: "the-cat", Level: "a1", Title: "The Cat", Words: 120, Questions: 3},
		{Slug: "the-dog", Level: "a1", Title: "The Dog", Words: 130, Questions: 3},
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.Prog.PutReadingRecord("the-cat", domain.ReadingRecord{Ratio: 0.42}, time.Now())
	tt.Frame()
	if !tt.HasText("继续上次阅读") || !tt.HasText("继续 42%") {
		t.Fatalf("the reading shelf has no resume mark")
	}

	// Open the passage without the network, then restore its fraction.
	a.readView = 1
	a.readSlug = "the-cat"
	a.readLesson = speecher.Lesson{
		Slug: "the-cat", Level: "a1", Title: "The Cat", WordCount: 120,
		Body: strings.Repeat("The cat sat on a mat and looked at the dog. ", 60),
	}
	a.applyReadLesson(a.readLesson)
	a.readResumeRatio = 0.42
	a.readResumeDone = false
	a.readResumeTry = 0
	tt.Frame()
	for i := 0; i < 60; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if a.readDetailScroll.Y <= 0 {
		t.Fatalf("the article did not resume: y=%v max=%v",
			a.readDetailScroll.Y, a.readDetailScroll.MaxY)
	}
	if a.Prog.LastReading != "the-cat" {
		t.Fatalf("the reading record is not named")
	}
}
