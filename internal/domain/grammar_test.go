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

func TestGrammarAdvancedClauses(t *testing.T) {
	cases := []struct {
		in      string
		kind    string
		pattern string
		roleOf  map[string]string
		hasText string
	}{
		{"What do you like?", "特殊疑问句", "疑 + 谓 + 主", map[string]string{"What": "疑问词", "like": "谓语", "you": "主语"}, ""},
		{"Where is the hotel?", "特殊疑问句", "疑 + 系 + 主", map[string]string{"Where": "疑问词", "is": "系动词", "hotel": "主语"}, ""},
		{"Which book do you like?", "特殊疑问句", "疑 + 谓 + 主", map[string]string{"book": "疑问词", "like": "谓语"}, ""},
		{"He doesn't like apples.", "陈述句", "主 + 谓 + 宾", map[string]string{"He": "主语", "like": "谓语", "apples": "宾语"}, ""},
		{"I read a book.", "陈述句", "主 + 谓 + 宾", map[string]string{"book": "宾语", "read": "谓语"}, ""},
		{"The letter was written by Tom.", "陈述句", "主 + 谓(被) + 状", map[string]string{"letter": "主语", "written": "谓语", "Tom": "状语"}, ""},
		{"I like apples because they are sweet.", "陈述句", "主 + 谓 + 宾 + 连 + 主 + 系 + 表", map[string]string{"because": "连词", "they": "主语", "sweet": "表语"}, ""},
		{"I think that he is right.", "陈述句", "主 + 谓 + 连 + 主 + 系 + 表", map[string]string{"that": "连词", "he": "主语", "right": "表语"}, ""},
		{"Reading books is fun.", "陈述句", "主 + 系 + 表", map[string]string{"Reading": "主语", "is": "系动词", "fun": "表语"}, ""},
		{"The book which I bought is good.", "陈述句", "", map[string]string{"which": "关系词", "bought": "谓语", "is": "系动词", "good": "表语"}, "主 + "},
		{"Open the door and close the window.", "祈使句", "谓 + 宾 + 连 + 谓 + 宾", map[string]string{"close": "谓语", "window": "宾语"}, ""},
		{"I have to go.", "陈述句", "主 + 谓", map[string]string{"go": "谓语", "have": "助动词"}, ""},
		{"He is very happy.", "陈述句", "主 + 系 + 状 + 表", map[string]string{"happy": "表语"}, ""},
		{"What a nice day!", "感叹句", "感 + 叹", map[string]string{"What": "感叹词", "day": "表语"}, ""},
		{"Don't be late.", "祈使句", "", map[string]string{"late": "表语"}, ""},
		{"My friend and I went home.", "陈述句", "主 + 谓 + 状", map[string]string{"went": "谓语", "home": "状语"}, ""},
		{"Last week I visited my uncle.", "陈述句", "状 + 主 + 谓 + 宾", map[string]string{"week": "状语", "I": "主语", "visited": "谓语", "uncle": "宾语"}, ""},
		{"Open the door.", "祈使句", "谓 + 宾", map[string]string{"Open": "谓语"}, ""},
	}
	for _, tc := range cases {
		g, ok := AnalyzeEnglish(tc.in)
		if !ok {
			t.Fatalf("%q: not analyzed", tc.in)
		}
		if tc.kind != "" && g.Kind != tc.kind {
			t.Errorf("%q: kind %q, want %q (pattern %q tokens %+v)", tc.in, g.Kind, tc.kind, g.Pattern, g.Tokens)
		}
		if tc.pattern != "" && g.Pattern != tc.pattern {
			t.Errorf("%q: pattern %q, want %q (parts %+v tokens %+v)", tc.in, g.Pattern, tc.pattern, g.Parts, g.Tokens)
		}
		if tc.hasText != "" && !strings.Contains(g.Pattern, tc.hasText) {
			t.Errorf("%q: pattern %q missing %q", tc.in, g.Pattern, tc.hasText)
		}
		if g.Rule == "" {
			t.Errorf("%q: missing rule text", tc.in)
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
	}
}

func TestGrammarPhraseFallback(t *testing.T) {
	g, ok := AnalyzeEnglish("the quick brown fox")
	if !ok {
		t.Fatal("multi-word phrase should still come back labelled")
	}
	if g.Kind != "短语" || g.Pattern != "定 + 中" {
		t.Errorf("phrase: kind %q pattern %q tokens %+v", g.Kind, g.Pattern, g.Tokens)
	}
	if _, ok := AnalyzeEnglish("hello"); ok {
		t.Error("single word is handled by word grammar, not sentence analysis")
	}
}

func TestWordGrammarForms(t *testing.T) {
	cases := []struct {
		word, pos string
		want      []string
		tip       string
	}{
		{"study", "v.", []string{"studies", "studying", "studied"}, "动词"},
		{"stop", "v.", []string{"stops", "stopping", "stopped"}, ""},
		{"go", "v.", []string{"goes", "going", "went", "gone"}, ""},
		{"child", "n.", []string{"children"}, "名词"},
		{"busy", "adj.", []string{"busier", "busiest"}, "形容词"},
		{"quickly", "adv.", []string{"more quickly", "most quickly"}, "副词"},
		{"make", "v.", []string{"makes", "making", "made"}, ""},
		{"write", "v.", []string{"writes", "writing", "wrote", "written"}, ""},
	}
	for _, tc := range cases {
		g, ok := AnalyzeWord(tc.word, tc.pos)
		if !ok {
			t.Fatalf("%q: no word grammar", tc.word)
		}
		if g.POSName == "" || g.Tip == "" {
			t.Errorf("%q: empty pos name or tip: %+v", tc.word, g)
		}
		joined := ""
		for _, f := range g.Forms {
			joined += " | " + f.Text
		}
		for _, w := range tc.want {
			if !strings.Contains(joined, w) {
				t.Errorf("%q: forms %q missing %q", tc.word, joined, w)
			}
		}
		if tc.tip != "" && !strings.Contains(g.Tip, tc.tip) {
			t.Errorf("%q: tip %q missing %q", tc.word, g.Tip, tc.tip)
		}
	}
	if _, ok := AnalyzeWord("hello world", "n."); ok {
		t.Error("a multi-word phrase is not a single word")
	}
}
