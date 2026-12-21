package views

import (
	"strings"
	"testing"
	"time"

	"lilt/internal/speecher"
)

func TestCourseProseExtractsLabelAndSentences(t *testing.T) {
	spans := []speecher.Span{
		{Text: "否定句。", Bold: true},
		{Text: "在 "},
		{Text: "be", EN: true},
		{Text: " 动词后加 "},
		{Text: "not", EN: true},
		{Text: "，表示否定。"},
		{Text: "I am not Anna.", EN: true},
		{Text: " 缩写为 "},
		{Text: "I'm not Anna.", EN: true},
		{Text: "。"},
	}
	plan := formatCourseProse(spans)
	if len(plan.label) != 1 || plan.label[0].text != "否定句。" || !plan.label[0].bold {
		t.Fatalf("label = %+v", plan.label)
	}
	if len(plan.lines) < 2 {
		t.Fatalf("expected sentences split into lines: %+v", plan.lines)
	}
	var joined strings.Builder
	for _, ln := range plan.lines {
		for _, at := range ln {
			joined.WriteString(at.text)
		}
	}
	for _, want := range []string{"be", "not", "表示否定", "I am not Anna.", "I'm not Anna."} {
		if !strings.Contains(joined.String(), want) {
			t.Fatalf("prose lost %q: %q", want, joined.String())
		}
	}
	for _, ln := range plan.lines {
		if len(ln) == 0 {
			t.Fatalf("empty line in plan")
		}
		if s := strings.TrimSpace(concatAtoms(ln)); s == "" {
			t.Fatalf("blank line in plan")
		}
	}
}

func concatAtoms(atoms []proseAtom) string {
	var b strings.Builder
	for _, at := range atoms {
		b.WriteString(at.text)
	}
	return b.String()
}

func TestCourseProseFoldsLongSentenceAtPunctuation(t *testing.T) {
	long := "这是一个很长的中文句子，用来检查排版算法会不会在逗号附近把长句均衡地折成几行，" +
		"这样读起来不会因为一行太长而串行，同时英文例子 I am Anna 和 You are Tom 也应该保持完整，" +
		"最后再加一个收尾的说明让自己的宽度明显超过舒适的一行宽度。"
	plan := formatCourseProse([]speecher.Span{{Text: long}})
	if len(plan.lines) < 2 {
		t.Fatalf("long sentence was not folded: %d lines", len(plan.lines))
	}
	var maxW float32
	for _, ln := range plan.lines {
		w := proseWidth(concatAtoms(ln))
		if w > maxW {
			maxW = w
		}
		if w > proseBudget+16 {
			t.Fatalf("line too wide (%.1f): %q", w, concatAtoms(ln))
		}
	}
	// Folding keeps every word in order, without dropping characters.
	rejoined := strings.Join(func() []string {
		out := make([]string, len(plan.lines))
		for i, ln := range plan.lines {
			out[i] = concatAtoms(ln)
		}
		return out
	}(), "")
	if strings.ReplaceAll(rejoined, " ", "") != strings.ReplaceAll(long, " ", "") {
		t.Fatalf("fold changed content:\n got %q", rejoined)
	}
}

func TestCourseProseDoesNotSplitInsideQuotes(t *testing.T) {
	text := "老师说：“This is a long example, with a comma inside the quote.” 紧接着补充说明为什么这里需要停顿，再继续给出更多的中文解释，让总宽度超过预算。"
	plan := formatCourseProse([]speecher.Span{{Text: text}})
	if len(plan.lines) < 2 {
		t.Fatalf("expected folded lines, got %d", len(plan.lines))
	}
	// The quoted English sentence stays in one line.
	found := false
	for _, ln := range plan.lines {
		s := concatAtoms(ln)
		if strings.Contains(s, "This is a long example, with a comma inside the quote.") {
			found = true
		}
	}
	if !found {
		t.Fatalf("quote was split: %+v", plan.lines)
	}
}

func TestCourseProseCacheReusesPlan(t *testing.T) {
	setExtraCache(t)
	a, _ := newTestApp(t)
	spans := []speecher.Span{{Text: "Hello there. ", EN: true}, {Text: "你好。"}}
	p1 := a.prosePlanFor("k", spans)
	p2 := a.prosePlanFor("k", spans)
	if len(p1.lines) != len(p2.lines) || len(a.courseProseCache) != 1 {
		t.Fatalf("plan not cached: %d entries", len(a.courseProseCache))
	}
}

func TestCourseStepsGhostFarSectionsAndRestoreOnScroll(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenCourse
	a.courseView = 1
	a.courseSlug = "ghost-test"
	a.courseCatalogLoaded = true
	stepText := strings.Repeat("This is a paragraph with enough words to make the step tall for the test. ", 12)
	var steps []speecher.CourseStep
	for i := 0; i < 7; i++ {
		steps = append(steps, speecher.CourseStep{
			ID:    "gs" + itoa(i),
			No:    i + 1,
			Title: "步骤" + itoa(i) + "标题",
			Blocks: []speecher.CourseBlock{{
				Kind:  "p",
				Spans: []speecher.Span{{Text: stepText, EN: true}},
			}},
		})
	}
	a.courseLesson = speecher.CourseLesson{Slug: "ghost-test", Title: "Ghost Test", Steps: steps}
	a.courseLessonLoaded = true
	a.courseEnsureState()
	tt.SetSize(1180, 840)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	for i := range steps {
		key := courseStepKey("ghost-test", steps[i], i)
		if h := a.courseStepH[key]; h <= 0 {
			t.Fatalf("step %d height not cached, map=%v", i, a.courseStepH)
		}
	}
	// Let the page settle; far steps turn into ghosts without changing the
	// scroll extent.
	tt.Frame()
	max1 := a.courseDetailScroll.MaxY
	tt.Frame()
	max2 := a.courseDetailScroll.MaxY
	if absf(max1-max2) > 1 {
		t.Fatalf("ghosting changed the scroll extent: %.1f -> %.1f", max1, max2)
	}
	lastKey := courseStepKey("ghost-test", steps[len(steps)-1], len(steps)-1)
	if _, hidden := a.courseStepHidden(lastKey, 840); !hidden {
		// The last step may already be inside a tall lesson; require at
		// least one far step to be a ghost by scrolling back to the top.
		a.courseDetailScroll.Y = 0
		tt.Frame()
		if _, hidden := a.courseStepHidden(lastKey, 840); !hidden {
			t.Fatalf("far step was not ghosted (h=%.0f abs=%.0f)", a.courseStepH[lastKey], a.courseStepAbs[lastKey])
		}
	}
	// Scroll to the last step: it must render for real again.
	a.courseDetailScroll.Y = a.courseStepAbs[lastKey] - 60
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if _, hidden := a.courseStepHidden(lastKey, 840); hidden {
		t.Fatalf("last step stayed ghosted after scrolling to it")
	}
	if !tt.HasText("步骤6标题") {
		t.Fatalf("last step did not render after scroll: %v", tt.Texts())
	}
}
