package domain

import (
	"strings"
	"testing"
)

func TestGrammarAnalyzeCoreClauses(t *testing.T) {
	cases := []struct {
		in       string
		kind     string
		pattern  string
		roleOf   map[string]string
		partWith string
	}{
		{
			in:      "Who is the busiest person in your family?",
			kind:    "特殊疑问句",
			pattern: "主 + 系 + 表 + 状",
			roleOf: map[string]string{
				"Who": "主语", "is": "系动词", "person": "表语", "family": "状语",
			},
			partWith: "the busiest person",
		},
		{
			in:      "I quickly opened the door.",
			kind:    "陈述句",
			pattern: "主 + 状 + 谓 + 宾",
			roleOf: map[string]string{
				"I": "主语", "quickly": "状语", "opened": "谓语", "door": "宾语",
			},
			partWith: "the door",
		},
		{
			in:       "Does the hotel have a pool?",
			kind:     "一般疑问句",
			pattern:  "谓 + 主 + 宾",
			roleOf:   map[string]string{"hotel": "主语", "pool": "宾语"},
			partWith: "a pool",
		},
		{
			in:       "Open the door.",
			kind:     "祈使句",
			pattern:  "谓 + 宾",
			roleOf:   map[string]string{"Open": "谓语", "door": "宾语"},
			partWith: "the door",
		},
		{
			in:       "There is a book on the desk.",
			kind:     "陈述句",
			pattern:  "存 + 系 + 主 + 状",
			roleOf:   map[string]string{"There": "引导词", "book": "主语", "desk": "状语"},
			partWith: "a book",
		},
		{
			in:       "She has been reading a book quietly.",
			kind:     "陈述句",
			pattern:  "主 + 谓 + 宾 + 状",
			roleOf:   map[string]string{"She": "主语", "reading": "谓语", "book": "宾语", "quietly": "状语"},
			partWith: "a book",
		},
	}
	for _, tc := range cases {
		g, ok := AnalyzeEnglish(tc.in)
		if !ok {
			t.Fatalf("%q: not analyzed", tc.in)
		}
		if g.Kind != tc.kind {
			t.Errorf("%q: kind %q, want %q", tc.in, g.Kind, tc.kind)
		}
		if g.Pattern != tc.pattern {
			t.Errorf("%q: pattern %q, want %q", tc.in, g.Pattern, tc.pattern)
		}
		for word, role := range tc.roleOf {
			found := ""
			for _, tok := range g.Tokens {
				if strings.EqualFold(tok.Text, word) {
					found = tok.Role
					break
				}
			}
			if found != role {
				t.Errorf("%q: %s is %q, want %q (tokens %+v)", tc.in, word, found, role, g.Tokens)
			}
		}
		joined := ""
		for _, p := range g.Parts {
			joined += " " + p.Text
		}
		if !strings.Contains(joined, tc.partWith) {
			t.Errorf("%q: parts %q do not contain %q", tc.in, joined, tc.partWith)
		}
	}
}

func TestGrammarRejectsFragments(t *testing.T) {
	if _, ok := AnalyzeEnglish("hello"); ok {
		t.Error("a single word should not carry a clause analysis")
	}
	if g, ok := AnalyzeEnglish("the quick brown fox"); ok {
		t.Logf("noun phrase read as %+v", g)
	}
}
