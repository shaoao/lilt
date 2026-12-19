package views

import (
	"strings"
	"testing"
	"time"

	"lilt/internal/domain"
	"lilt/internal/speecher"
)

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
	for _, want := range []string{"筛选课程", "只看未完成", "复习与测试", "显示 3 / 3 课"} {
		if !tt.HasText(want) {
			t.Errorf("filter sheet is missing %q", want)
		}
	}

	a.courseFilterOpen = false
	a.courseHideDone = true
	tt.Frame()
	if tt.HasText("问对方名字") {
		t.Fatalf("a finished lesson stayed under 只看未完成")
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
	for _, want := range []string{"继续上次学习", "当前位置", "已完成", "第 2 / 3 步"} {
		if !tt.HasText(want) {
			t.Errorf("lesson is missing %q", want)
		}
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
