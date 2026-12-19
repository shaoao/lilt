package views

import (
	"testing"

	"lilt/internal/speecher"
)

func TestCourseAnswerMatching(t *testing.T) {
	cases := []struct {
		given   string
		answers []string
		want    bool
	}{
		{"Am", []string{"am"}, true},
		{"  am  ", []string{"am"}, true},
		{"I'm Anna.", []string{"I am Anna. / I'm Anna."}, true},
		{"I am Anna", []string{"I am Anna."}, true},
		{"What time is it ?", []string{"What time is it?"}, true},
		{"is", []string{"are"}, false},
		{"", []string{"am"}, false},
	}
	for _, c := range cases {
		if got := courseAnswerAny(c.given, c.answers); got != c.want {
			t.Errorf("courseAnswerAny(%q, %v) = %v, want %v", c.given, c.answers, got, c.want)
		}
	}
}

func TestCourseNormalize(t *testing.T) {
	if got := courseNormalize("  I’m   Anna. "); got != "i'm anna" {
		t.Fatalf("normalize = %q", got)
	}
}

func TestCourseKeyLines(t *testing.T) {
	task := &speecher.CourseTask{
		Items: []speecher.CourseItem{
			{Answers: []string{"am", "are"}},
			{Answers: []string{"I am Anna."}},
		},
	}
	lines := courseKeyLines(task)
	if len(lines) != 2 || lines[0] != "am / are" {
		t.Fatalf("key lines = %v", lines)
	}
	task.Key = "am; are; is"
	lines = courseKeyLines(task)
	if len(lines) != 3 || lines[2] != "is" {
		t.Fatalf("key lines from key = %v", lines)
	}
}
