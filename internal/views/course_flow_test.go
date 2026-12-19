package views

import (
	"testing"
	"time"

	"lilt/internal/speecher"
)

// courseTestCatalog is a two-level shelf; the real one is 180 rows and
// cannot be written down here, but the page draws them the same way.
func courseTestCatalog() *speecher.CourseCatalog {
	return &speecher.CourseCatalog{Levels: []speecher.CourseLevel{
		{
			Code: "A1", Name: "入门", Blurb: "能应付最基础的交流",
			Units: []speecher.CourseUnit{{No: 1, From: 1, To: 2, Lessons: []speecher.CourseEntry{
				{Slug: "a1-01", Level: "a1", Unit: 1, No: 1, Title: "自我介绍", Goal: "能打招呼"},
				{Slug: "a1-02", Level: "a1", Unit: 1, No: 2, Title: "问对方名字", Goal: "能问名字", Kind: "review"},
			}}},
		},
		{
			Code: "A2", Name: "初级", Blurb: "日常场景",
			Units: []speecher.CourseUnit{{No: 1, From: 1, To: 1, Lessons: []speecher.CourseEntry{
				{Slug: "a2-01", Level: "a2", Unit: 1, No: 1, Title: "问路", Goal: "能问路"},
			}}},
		},
	}}
}

func TestCourseShelfDrawsAndSearches(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 0
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	tt.Frame()

	for _, want := range []string{"课程", "3 课", "入门", "自我介绍", "问路", "第 1 单元"} {
		if !tt.HasText(want) {
			t.Errorf("shelf is missing %q", want)
		}
	}
	if !tt.HasText("2 课") {
		t.Errorf("level count missing")
	}

	a.courseQuery = "问路"
	tt.Frame()
	if !tt.HasText("找到 1 课") || !tt.HasText("问路") {
		t.Fatalf("search did not filter")
	}

	a.courseQuery = ""
	a.courseLevel = "a2"
	tt.Frame()
	if !tt.HasText("问路") || tt.HasText("自我介绍") {
		t.Fatalf("level filter did not filter")
	}
}

// courseTestLesson has one exercise task of each interactive kind and one
// reveal, enough to drive the page without a network.
func courseTestLesson() speecher.CourseLesson {
	spans := func(s string) []speecher.Span { return []speecher.Span{{Text: s}} }
	en := func(s string) []speecher.Span { return []speecher.Span{{Text: s, EN: true}} }
	taskBlock := func(task *speecher.CourseTask) speecher.CourseBlock {
		return speecher.CourseBlock{Kind: "task", Task: task}
	}
	return speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "测试课", Goal: "能介绍自己",
		Minutes: 12,
		Steps: []speecher.CourseStep{{
			ID: "s0", Title: "练习", Kind: "exercises",
			Blocks: []speecher.CourseBlock{
				taskBlock(&speecher.CourseTask{
					No: 1, Kind: "gap", Title: spans("填空。"),
					Items: []speecher.CourseItem{{
						Parts: []speecher.CoursePart{
							{Spans: en("I")},
							{Input: true, Slot: 0},
							{Spans: en("Anna.")},
						},
						Answers: []string{"am"},
					}},
				}),
				taskBlock(&speecher.CourseTask{
					No: 2, Kind: "choice", Title: spans("选择。"),
					Items: []speecher.CourseItem{{
						Prompt:  spans("She ___ Anna."),
						Options: []string{"is", "are"},
						Answers: []string{"is"},
					}},
				}),
				taskBlock(&speecher.CourseTask{
					No: 3, Kind: "order", Title: spans("连词成句。"),
					Items: []speecher.CourseItem{{
						Bank:    []string{"Anna", "am", "I"},
						Answers: []string{"I am Anna."},
					}},
				}),
				taskBlock(&speecher.CourseTask{
					No: 4, Kind: "write", Title: spans("翻译。"),
					Items: []speecher.CourseItem{{
						Prompt:  spans("我是安娜。"),
						Answers: []string{"I am Anna. / I'm Anna."},
					}},
				}),
			},
		}},
	}
}

func TestCourseSwitcherEntry(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenHome
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.DebugAppSwitch()
	tt.Frame()
	if !tt.HasText("课程") {
		t.Fatalf("the switcher has no course row")
	}
	if err := tt.Click("课程"); err != nil {
		t.Fatalf("click course: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenCourse || a.courseView != 0 {
		t.Fatalf("screen=%v view=%d", a.screen, a.courseView)
	}
	if !tt.HasText("3 课") || !tt.HasText("自我介绍") {
		t.Fatalf("the shelf did not draw")
	}
}

func TestCourseRailJumps(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	var long []speecher.CourseBlock
	for i := 0; i < 14; i++ {
		long = append(long, speecher.CourseBlock{Kind: "p",
			Spans: []speecher.Span{{Text: "这一段用来把页面撑高，让第二段落在视口之外。"}}})
	}
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "跳转",
		Steps: []speecher.CourseStep{
			{ID: "s0", Title: "语法", Blocks: long},
			{ID: "s1", Title: "课文", Blocks: long},
		},
	}
	a.courseLessonLoaded = true
	tt.Frame()
	if err := tt.Click("跳到课文"); err != nil {
		t.Fatalf("rail chip: %v", err)
	}
	for i := 0; i < 50; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if a.courseDetailScroll.Y <= 0 {
		t.Fatalf("the page did not scroll: %v", a.courseDetailScroll.Y)
	}
	if a.courseCurrent != 1 {
		t.Fatalf("current step = %d", a.courseCurrent)
	}
}

func TestCourseWordLookup(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	a.courseSlug = "test"
	a.courseLesson = speecher.CourseLesson{
		Slug: "test", Level: "a1", No: 1, Title: "查词",
		Steps: []speecher.CourseStep{{ID: "s0", Title: "语法", Kind: "grammar",
			Blocks: []speecher.CourseBlock{{
				Kind: "p",
				Spans: []speecher.Span{
					{Text: "先看 "},
					{Text: "hello", EN: true},
					{Text: " 这个词。"},
				},
			}},
		}},
	}
	a.courseLessonLoaded = true
	tt.Frame()
	if !tt.HasText("hello") {
		t.Fatalf("the paragraph did not draw")
	}
	if err := tt.Click("hello"); err != nil {
		t.Fatalf("click word: %v", err)
	}
	tt.Frame()
	if !a.lookupOn || a.lookupHit.Display != "hello" {
		t.Fatalf("lookup did not open: on=%v hit=%+v", a.lookupOn, a.lookupHit)
	}
}

func TestCourseCheckAndReveal(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseCatalog = courseTestCatalog()
	a.courseCatalogLoaded = true
	lesson := courseTestLesson()
	a.courseSlug = "test"
	a.courseLesson = lesson
	a.courseLessonLoaded = true
	tt.Frame()

	if !tt.HasText("测试课") || !tt.HasText("填空。") || !tt.HasText("连词成句。") {
		t.Fatalf("lesson did not draw its blocks")
	}

	// A perfect gap: one right of one.
	*a.courseInputField("test:t1:i0:s0") = "Am"
	if err := tt.Click("检查答案"); err != nil {
		t.Fatalf("check button: %v", err)
	}
	tt.Frame()
	if got := a.courseScores["test:t1"]; got != [2]int{1, 1} {
		t.Fatalf("gap score = %v", got)
	}
	if !tt.HasText("答对 1 / 1") {
		t.Fatalf("score pill missing")
	}

	// Show the answer key, then put the task back.
	if err := tt.Click("显示答案"); err != nil {
		t.Fatalf("reveal: %v", err)
	}
	tt.Frame()
	if !tt.HasText("参考答案") || !tt.HasText("1. am") {
		t.Fatalf("answer key did not open")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	tt.Frame()
	if a.courseChecked["test:t1"] {
		t.Fatalf("retry kept the verdict")
	}
	if v := *a.courseInputField("test:t1:i0:s0"); v != "" {
		t.Fatalf("retry kept the input %q", v)
	}

	// Choice, order and write are checked without the UI, but through the
	// same scorer the check button calls.
	a.coursePicks["test:t2:i0"] = 0
	a.courseOrder["test:t3:i0"] = []int{2, 1, 0}
	*a.courseInputField("test:t4:i0") = "I'm Anna."
	a.courseCheckTask(lesson.Steps[0].Blocks[1].Task, 2)
	a.courseCheckTask(lesson.Steps[0].Blocks[2].Task, 3)
	a.courseCheckTask(lesson.Steps[0].Blocks[3].Task, 4)
	if got := a.courseScores["test:t2"]; got != [2]int{1, 1} {
		t.Fatalf("choice score = %v", got)
	}
	if got := a.courseScores["test:t3"]; got != [2]int{1, 1} {
		t.Fatalf("order score = %v", got)
	}
	if got := a.courseScores["test:t4"]; got != [2]int{1, 1} {
		t.Fatalf("write score = %v", got)
	}

	// A wrong answer is still a score, and retry clears it.
	*a.courseInputField("test:t1:i0:s0") = "are"
	a.courseCheckTask(lesson.Steps[0].Blocks[0].Task, 1)
	if got := a.courseScores["test:t1"]; got != [2]int{0, 1} {
		t.Fatalf("wrong score = %v", got)
	}
	a.courseResetTask("test:t1")
	if _, ok := a.courseScores["test:t1"]; ok {
		t.Fatalf("reset left a score")
	}
}
