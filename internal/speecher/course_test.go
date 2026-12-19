package speecher

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const courseCatalogFixture = `<html><body><main class="ls-page">
<section class="ls-level" id="lv-a1" data-level="a1">
  <summary class="ls-lv-h"><h2>A1 入门</h2><span class="ls-lv-sub">能应付最简单的日常交流</span></summary>
  <div class="ls-block">
    <div class="ls-block-l"><b>[第 1 单元]</b><span>第 1–6 课</span></div>
    <ol class="ls-rows">
      <li class="ls-row" data-slug="a1-01" data-kind="lesson"><span class="ls-row-n">1</span><b class="ls-row-t">自我介绍，请对方重复</b><span class="ls-row-d">能打招呼，说出名字</span></li>
      <li class="ls-row is-review" data-slug="a1-06" data-kind="review"><span class="ls-row-n">6</span><b class="ls-row-t">复习一</b><span class="ls-row-d">巩固前五课</span></li>
    </ol>
  </div>
</section>
<section class="ls-level" id="lv-a2" data-level="a2">
  <summary class="ls-lv-h"><h2>A2 初级</h2><span class="ls-lv-sub">日常场景</span></summary>
  <div class="ls-block">
    <div class="ls-block-l"><b>[第 1 单元]</b></div>
    <ol class="ls-rows">
      <li class="ls-row" data-slug="a2-01" data-kind="lesson"><span class="ls-row-n">1</span><b class="ls-row-t">问路</b></li>
    </ol>
  </div>
</section>
</main></body></html>`

func TestParseCourseCatalog(t *testing.T) {
	cat, err := ParseCourseCatalog([]byte(courseCatalogFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Levels) != 2 {
		t.Fatalf("levels = %d", len(cat.Levels))
	}
	a1 := cat.Levels[0]
	if a1.Code != "A1" || a1.Name != "A1 入门" || a1.Blurb == "" {
		t.Fatalf("level = %+v", a1)
	}
	if len(a1.Units) != 1 || a1.Units[0].No != 1 || a1.Units[0].From != 1 || a1.Units[0].To != 6 {
		t.Fatalf("unit = %+v", a1.Units)
	}
	entries := cat.Lessons()
	if len(entries) != 3 {
		t.Fatalf("entries = %d", len(entries))
	}
	if entries[0].Slug != "a1-01" || entries[0].Level != "a1" || entries[0].No != 1 || entries[0].Title == "" {
		t.Fatalf("entry = %+v", entries[0])
	}
	if entries[1].Kind != "review" {
		t.Fatalf("review kind = %q", entries[1].Kind)
	}
}

const courseLessonFixture = `<html><body><main class="ls-page">
<header>
  <div class="ls-crumbs"><span class="ls-code">a1</span><span>第 3 课</span><span class="ls-tag">复习</span></div>
  <h1>测试课：介绍自己</h1>
  <div class="ls-cando"><p>能打招呼，说出自己的名字，并请对方重复。</p></div>
  <div class="ls-meta"><b>核心 25 分钟</b><span>7 个步骤</span></div>
  <div class="ls-intro"><p>先看 <span class="en">hello</span> 这个词。</p></div>
</header>
<section class="lsn-step lsn-r-grammar" id="s0">
  <div class="lsn-step-head"><span class="lsn-step-n">1</span><h2>语法</h2><span class="lsn-step-t">10 分钟</span></div>
  <div class="lsn-step-body">
    <p>这是 <span class="en">be</span> 动词，后面用 <span class="en">am</span>。</p>
    <p>没有动作时，充当动词的是 <span class="en">be</span>。</p>
    <table class="lsn-tbl">
      <tr><th> 英语 </th><th> 汉语 </th></tr>
      <tr><td> <span class="en">I am Anna.</span> </td><td> 我是安娜。 </td></tr>
    </table>
    <div class="lsn-fix">
      <span class="lsn-fix-n">1</span>
      <div class="lsn-fix-b"><p class="lsn-fix-h">别说 <span class="en">I am</span>。</p><p class="lsn-fix-why">用 <span class="bad">I</span> 而不用 <span class="good">I am</span>。</p></div>
    </div>
  </div>
</section>
<section class="lsn-step lsn-r-errors is-opt" id="s1">
  <div class="lsn-step-head"><h2>常见错误</h2><span class="lsn-step-t">5 分钟</span></div>
  <div class="lsn-step-body"><p>说明文字。</p></div>
</section>
<section class="lsn-step lsn-r-text" id="s2">
  <div class="lsn-step-head"><span class="lsn-step-n">3</span><h2>课文</h2><span class="lsn-step-t">4 分钟</span></div>
  <div class="lsn-step-body">
    <p>汤姆见到一位新同事。</p>
    <div class="lsn-dialogue lsn-chat">
      <p class="lsn-turn lsn-a">Good morning. Are you Anna?</p>
      <p class="lsn-turn lsn-b">Yes, I am.</p>
      <div class="lsn-tools"><button data-act="say-block">听</button></div>
    </div>
  </div>
</section>
<section class="lsn-step lsn-r-exercises" id="s3">
  <div class="lsn-step-head"><span class="lsn-step-n">4</span><h2>练习</h2><span class="lsn-step-t">6 分钟</span></div>
  <div class="lsn-step-body">
    <div class="lsn-task" data-kind="gap">
      <h3><span class="lsn-task-n">1</span> 填空。填入 am 或 are。</h3>
      <div class="lsn-task-hint">每题一个词。</div>
      <ol class="lsn-items">
        <li data-answers='["am"]'><span class="lsn-line"><span class="en">I</span> <input class="lsn-in" data-slot="0"> <span class="en">Anna</span>.</span></li>
      </ol>
    </div>
    <div class="lsn-task" data-kind="choice">
      <h3>2. 选择正确的形式。</h3>
      <ol class="lsn-items">
        <li data-answers='["is"]'>
          <label class="lsn-opt"><input type="radio" name="q" value="is">is</label>
          <label class="lsn-opt"><input type="radio" name="q" value="are">are</label>
        </li>
      </ol>
    </div>
    <div class="lsn-task" data-kind="order">
      <h3>3. 连词成句。</h3>
      <ol class="lsn-items">
        <li data-answers='["I am Anna."]'>
          <span class="lsn-word">Anna</span><span class="lsn-word">am</span><span class="lsn-word">I</span>
        </li>
      </ol>
    </div>
    <div class="lsn-task" data-kind="write">
      <h3>4. 翻译。</h3>
      <ol class="lsn-items">
        <li data-answers='["I am Anna. / I&apos;m Anna."]'><span class="lsn-line">我是安娜。</span></li>
      </ol>
    </div>
    <div class="lsn-task" data-kind="open">
      <h3>5. 写几句话介绍自己。</h3>
      <div class="lsn-stem"><p>提示：名字、来自哪里。</p></div>
      <details class="lsn-key"><summary>显示答案</summary><div class="box"><p>I am Li Ming.</p></div></details>
    </div>
  </div>
</section>
<section class="lsn-step lsn-r-cards" id="s4">
  <div class="lsn-step-head"><span class="lsn-step-n">5</span><h2>词卡</h2><span class="lsn-step-t">20 词</span></div>
  <div class="lsn-step-body">
    <ul class="lsn-deck" data-deck='{"cards":[{"a":"hello","b":"你好"},{"a":"name","b":"名字"}]}'>
      <li><button class="lsn-play">听</button><span class="lsn-deck-w"><span class="lsn-deck-en">hello</span><span class="ipa">/həˈləʊ/</span><span class="lsn-deck-tr">你好</span></span></li>
      <li><button class="lsn-play">听</button><span class="lsn-deck-w"><span class="lsn-deck-en">name</span><span class="ipa">/neɪm/</span><span class="lsn-deck-tr">名字</span></span></li>
    </ul>
    <div class="lsn-l1"><span class="lsn-pill">写给中文母语者</span><p>汉语没有冠词。</p></div>
    <div class="lsn-tools"><button data-out="reading">朗读</button></div>
  </div>
</section>
<nav class="ls-nav"><a class="is-next" href="/zh/english/lessons/a1-04"><span class="ls-navcard-k">下一课</span><b>介绍别人</b></a></nav>
</main></body></html>`

// TestSampleAnswerIsReadWhenBoxIsEmpty pins the disclosure fallback: when a
// details' box is only empty paragraphs, the answer beside it must still be
// read. The live site does exactly this on a1-01.
func TestSampleAnswerIsReadWhenBoxIsEmpty(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<html><body><div>
		<details><summary>显示答案</summary>
		<div class="box"><p></p><p></p><p></p></div>
		<div class="ans"><p>三个词——I am Tom</p></div>
		</details></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	body := findNode(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.Body
	})
	if body == nil {
		t.Fatal("no body")
	}
	blocks := parseCourseBlocks(body)
	if len(blocks) == 0 || blocks[0].Kind != "sample" {
		t.Fatalf("blocks = %+v", blocks)
	}
	if len(blocks[0].Child) == 0 {
		t.Fatalf("the answer was dropped: %+v", blocks[0])
	}
	if !courseBlocksHaveText(blocks[0].Child) {
		t.Fatalf("the answer is blank: %+v", blocks[0].Child)
	}
	if got := spansPlain(blocks[0].Child[0].Spans); !strings.Contains(got, "I am Tom") {
		t.Fatalf("answer = %q", got)
	}
}

func TestParseCourseLesson(t *testing.T) {
	l, err := ParseCourseLesson("a1-03", []byte(courseLessonFixture))
	if err != nil {
		t.Fatal(err)
	}
	if l.Title != "测试课：介绍自己" || l.Level != "a1" || l.No != 3 || l.Tag != "复习" {
		t.Fatalf("lesson = %+v", l)
	}
	if l.Minutes != 25 || l.Goal == "" {
		t.Fatalf("minutes/goal = %d %q", l.Minutes, l.Goal)
	}
	if len(l.Steps) != 5 {
		t.Fatalf("steps = %d", len(l.Steps))
	}
	if l.Steps[1].Optional != true || l.Steps[0].Minutes != 10 || l.Steps[0].Kind != "grammar" {
		t.Fatalf("step = %+v", l.Steps[0])
	}
	if l.Next == nil || l.Next.Slug != "a1-04" || l.Next.Title != "介绍别人" {
		t.Fatalf("next = %+v", l.Next)
	}

	// English is marked by colour, not by the site's <span class="en">.
	first := l.Steps[0].Blocks[0]
	if first.Kind != "p" || !spanHasEN(first.Spans, "be") {
		t.Fatalf("first paragraph = %+v", first)
	}
	if !spanHasEN(first.Spans, "be") {
		t.Fatalf("be not English")
	}

	table := l.Steps[0].Blocks[2]
	if table.Kind != "table" || !table.Header || len(table.Rows) != 2 {
		t.Fatalf("table = %+v", table)
	}
	if cells := CellBreaks(table.Rows[1]); len(cells) != 2 || spansPlain(cells[0]) == "" {
		t.Fatalf("cells = %+v", cells)
	}

	fix := l.Steps[0].Blocks[3]
	if fix.Kind != "fix" || fix.Fix == nil || fix.Fix.No != 1 || len(fix.Fix.Head) == 0 {
		t.Fatalf("fix = %+v", fix)
	}

	dialogue := l.Steps[2].Blocks[1]
	if dialogue.Kind != "dialogue" || !dialogue.Chat || len(dialogue.Turns) != 2 {
		t.Fatalf("dialogue = %+v", dialogue)
	}
	if dialogue.Turns[0].Speaker != "A" || dialogue.Turns[1].Speaker != "B" {
		t.Fatalf("speakers = %+v", dialogue.Turns)
	}
	if txt := spansPlain(dialogue.Turns[0].Spans); txt != "Good morning. Are you Anna?" {
		t.Fatalf("turn text = %q", txt)
	}

	tasks := l.Steps[3].Blocks
	if tasks[0].Task.Kind != "gap" || tasks[0].Task.Items[0].Parts[1].Input != true {
		t.Fatalf("gap = %+v", tasks[0].Task)
	}
	if got := tasks[0].Task.Items[0].Answers; len(got) != 1 || got[0] != "am" {
		t.Fatalf("gap answers = %v", got)
	}
	if got := spansPlain(tasks[0].Task.Title); strings.HasPrefix(got, "1") || !strings.HasPrefix(got, "填空") {
		t.Fatalf("task title kept its number: %q", got)
	}
	if got := tasks[1].Task.Items[0].Options; len(got) != 2 || got[1] != "are" {
		t.Fatalf("choices = %v", got)
	}
	if got := tasks[2].Task.Items[0].Bank; len(got) != 3 || got[0] != "Anna" {
		t.Fatalf("bank = %v", got)
	}
	if got := tasks[3].Task.Items[0].Prompt; spansPlain(got) != "我是安娜。" {
		t.Fatalf("write prompt = %q", spansPlain(got))
	}
	open := tasks[4].Task
	if open.Kind != "open" || len(open.Stem) == 0 || open.Key == "" {
		t.Fatalf("open = %+v", open)
	}

	wordsBlock := l.Steps[4].Blocks[0]
	if wordsBlock.Kind != "words" || len(wordsBlock.Words) != 2 ||
		wordsBlock.Words[0].EN != "hello" || wordsBlock.Words[0].IPA != "/həˈləʊ/" ||
		wordsBlock.Words[0].ZH != "你好" {
		t.Fatalf("words = %+v", wordsBlock.Words)
	}
	note := l.Steps[4].Blocks[1]
	if note.Kind != "note" || note.Note == "" || len(note.Items) != 1 {
		t.Fatalf("note = %+v", note)
	}
}

func spanHasEN(spans []Span, text string) bool {
	for _, s := range spans {
		if s.EN && strings.Contains(s.Text, text) {
			return true
		}
	}
	return false
}

func spansPlain(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Text == "\x00" {
			continue
		}
		b.WriteString(s.Text)
		b.WriteByte(' ')
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
