package views

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/domain"
	"lilt/internal/listening"
	"lilt/internal/speecher"
)

func setExtraCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	listening.SetCacheDir(dir)
	speecher.SetCacheDir(dir)
	t.Cleanup(func() {
		listening.SetCacheDir("")
		speecher.SetCacheDir("")
	})
}

func TestAlignListenLines(t *testing.T) {
	lines := []listening.Line{
		{Text: "Hello there."},
		{Text: "This is a much longer sentence than the first one."},
		{Text: "Bye."},
	}
	alignListenLines(lines, 30*time.Second)
	if lines[0].At != 0 {
		t.Fatalf("first line starts at %v, want 0", lines[0].At)
	}
	if lines[1].At <= lines[0].At || lines[2].At <= lines[1].At {
		t.Fatalf("lines not increasing: %v %v %v", lines[0].At, lines[1].At, lines[2].At)
	}
	if lines[2].At >= 30*time.Second {
		t.Fatalf("last line starts at %v, past the end", lines[2].At)
	}
}

func TestListeningExtrasRenderInEveryTheme(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	imp, err := listening.AddImport("My Sunday Walk", "I walked by the river. The sun was warm.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listening.SaveImportTranslations(imp.ID, []string{"我沿着河边散步。", "阳光很暖。"}); err != nil {
		t.Fatal(err)
	}
	a.refreshImports()
	a.listenOnline = []speecher.ListeningLesson{
		{Slug: "a-bad-saturday", Level: "a1", Title: "A Bad Saturday", Questions: 4, Secs: 55.4},
		{Slug: "a-hotel", Level: "b1", Title: "A Hotel", Questions: 5, Secs: 72},
	}
	a.listenOnlineLoaded = true

	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		a.screen = ScreenListening
		a.listenView = 0
		tt.Frame()
		for _, want := range []string{"导入文章", "在线精听", "更多精听"} {
			if !tt.HasText(want) {
				t.Fatalf("dark=%v shelf missing %q", dark, want)
			}
		}
	}

	// Imported page lists the learner's article.
	a.listenOpenExtra(listenBookImports)
	tt.Frame()
	if !tt.HasText("My Sunday Walk") || !tt.HasText("全部文章") {
		t.Fatalf("imported page did not show the article")
	}

	// Online page filters by level.
	a.listenOpenExtra(listenBookOnline)
	a.listenOnlineLevel = "b1"
	tt.Frame()
	if !tt.HasText("A Hotel") || tt.HasText("A Bad Saturday") {
		t.Fatalf("level filter did not filter the online shelf")
	}
	a.listenOnlineLevel = ""
	tt.Frame()
	if !tt.HasText("A Bad Saturday") {
		t.Fatalf("all level did not show the a1 article")
	}
}

func TestImportSheetRenders(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImportsReady = true
	a.listenImportOpen = true
	a.listenImportAt = time.Now()
	a.listenImportFocus = true
	tt.Frame()
	for _, want := range []string{"导入新文章", "英文正文", "生成朗读并打开", "选择文件…", "粘贴剪贴板", "支持 txt · md · 字幕"} {
		if !tt.HasText(want) {
			t.Fatalf("import sheet missing %q", want)
		}
	}
}

func TestListeningQuizInlineRendersAndChecks(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.listenOnline = []speecher.ListeningLesson{
		{Slug: "a-bad-saturday", Level: "a1", Title: "A Bad Saturday", Questions: 2, Secs: 55.4},
	}
	a.listenOnlineLoaded = true
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLines = []listening.Line{{Text: "Reuben sleeps until ten o'clock."}}
	a.listenLoading = false
	a.listenQuiz = []speecher.Question{
		{Prompt: "Until what time does Reuben sleep?", Choices: []string{"ten o'clock", "nine o'clock"}, Correct: 1},
		{Prompt: "Which sport does he play?", Choices: []string{"golf", "tennis"}, Correct: 1},
	}
	a.listenQuizSel = []int{-1, -1}
	tt.Frame()
	for _, want := range []string{"听力理解", "Until what time does Reuben sleep?", "nine o'clock"} {
		if !tt.HasText(want) {
			t.Fatalf("inline quiz missing %q", want)
		}
	}
	// Not everything is answered yet: 查看答案 must stay out of reach.
	if a.listenQuizChecked {
		t.Fatalf("checked before answering")
	}
	// Checking marks the right one and counts the score.
	a.listenQuizSel = []int{1, 0}
	a.listenQuizChecked = true
	a.listenQuizCheckedAt = time.Now()
	tt.Frame()
	if !tt.HasText("答对 1 / 2") {
		t.Fatalf("checked quiz did not show 答对 1 / 2")
	}
}

func TestReadingShelfAndArticleRender(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.readCatalog = []speecher.ReadingLesson{
		{Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard", Words: 149, Questions: 5,
			Excerpt: "I live in a block of flats in Swansea."},
		{Slug: "a-bottle-between-the-rocks", Level: "a2", Title: "A Bottle Between the Rocks", Words: 158, Questions: 5},
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.screen = ScreenReading
	a.readView = 0

	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		tt.Frame()
		for _, want := range []string{"阅读", "A Bench in the Yard", "149 词", "A1"} {
			if !tt.HasText(want) {
				t.Fatalf("dark=%v reading shelf missing %q", dark, want)
			}
		}
		if tt.HasText("A Bottle Between the Rocks") {
			t.Fatalf("reading shelf showed an a2 article under the a1 filter")
		}
	}

	// Open the article with a lesson already in hand.
	a.readSlug = "a-bench-in-the-yard"
	a.readView = 1
	a.readLesson = speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea. Behind the block there is a yard.\n\nIt is not big, but I like it.",
		Questions: []speecher.Question{
			{Prompt: "What colour is the new bench?", Choices: []string{"brown", "red"}, Correct: 1},
			{Prompt: "How many people can sit on the bench?", Choices: []string{"four", "five"}, Correct: 0},
		},
	}
	a.applyReadLesson(a.readLesson)
	tt.Frame()
	for _, want := range []string{"A Bench in the Yard", "Swansea.", "理解题",
		"What colour is the new bench?", "听录音", "检查发音", "中文"} {
		if !tt.HasText(want) {
			t.Fatalf("article page missing %q", want)
		}
	}

	// Chinese translation appears under paragraphs.
	a.readShowZH = true
	a.readZH = []string{"我住在斯旺西的一栋公寓里。", "它不大，但我喜欢它。"}
	tt.Frame()
	if !tt.HasText("我住在斯旺西的一栋公寓里。") {
		t.Fatalf("Chinese translation did not show")
	}

	// Answering and checking marks the score.
	a.readAnswers = []int{1, 0}
	a.readChecked = true
	a.readCheckedAt = time.Now()
	tt.Frame()
	if !tt.HasText("全部答对 · 很好") {
		t.Fatalf("checked reading quiz did not show the full score")
	}

	// The pronunciation check paints the passage and lists the words to work
	// on with their replay buttons.
	a.readShowZH = false
	toks := []string{"I", "live", "in", "a", "block", "of", "flats", "in", "Swansea.", "Behind", "the", "block"}
	ops := []speecher.PronOp{
		{T: "ok", Want: "I", Got: "I"},
		{T: "ok", Want: "live", Got: "live"},
		{T: "ok", Want: "in", Got: "in"},
		{T: "wrong", Want: "a", Got: "the"},
		{T: "ok", Want: "block", Got: "block"},
		{T: "ok", Want: "of", Got: "of"},
		{T: "ok", Want: "flats", Got: "flats"},
		{T: "ok", Want: "in", Got: "in"},
		{T: "miss", Want: "Swansea."},
		{T: "ok", Want: "Behind", Got: "Behind"},
		{T: "ok", Want: "the", Got: "the"},
		{T: "ok", Want: "block", Got: "block"},
	}
	a.readPron.tokens = toks
	a.readPron.ops = ops
	a.readPron.marks = buildPronMarks(ops)
	a.readPron.res = speecher.PronResult{Total: len(toks), Correct: len(toks) - 2, Wrong: 1, Missing: 1, Ops: ops}
	a.readPron.hasRes = true
	a.readPron.hasScore = true
	a.readPron.phase = pronPhaseDone
	a.readPron.takes = []pronTake{{start: 0, dur: 4, from: 0, to: len(toks)}}
	a.readPron.takeSec = 4
	tt.Frame()
	for _, want := range []string{"待改进的单词", "a", "Swansea.", "正确", "我的发音", "听到的是：the"} {
		if !tt.HasText(want) {
			t.Fatalf("pronunciation result missing %q", want)
		}
	}
}

func TestReadingSwitcherEntryAndBack(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.goTo(ScreenReading)
	tt.Frame()
	if a.screen != ScreenReading || a.readView != 0 {
		t.Fatalf("goTo reading landed on %v view %d", a.screen, a.readView)
	}
	a.readCatalog = []speecher.ReadingLesson{{Slug: "x", Level: "a1", Title: "X", Words: 50, Questions: 1}}
	a.readCatalogLoaded = true
	a.readSlug = "x"
	a.readView = 1
	a.readPageKey++
	tt.Frame()
	if !a.cornerCan() {
		t.Fatalf("corner should be a back arrow inside an article")
	}
	a.readBack()
	if a.readView != 0 || a.readDir != -1 {
		t.Fatalf("readBack left view=%d dir=%d", a.readView, a.readDir)
	}
	// Leaving the reading app stops the page and lands on the shared page.
	a.readView = 1
	a.readSlug = "x"
	a.openShared(ScreenSettings)
	if a.screen != ScreenSettings || !a.readCtx {
		t.Fatalf("shared page from reading lost its context: screen=%v readCtx=%v", a.screen, a.readCtx)
	}
	a.back()
	if a.screen != ScreenReading {
		t.Fatalf("back from shared page landed on %v, want reading", a.screen)
	}
	// screen name round-trips through save/restore.
	if screenName(ScreenReading) != "reading" {
		t.Fatalf("screenName = %q", screenName(ScreenReading))
	}
	a.Prog.Settings.LastScreen = "reading"
	a.screen = ScreenHome
	a.restoreLastScreen()
	if a.screen != ScreenReading || a.readView != 0 {
		t.Fatalf("restoreLastScreen did not reopen reading on its shelf")
	}
	_ = domain.Version
}

func TestReadingQuizNeedsEveryAnswer(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.readCatalog = []speecher.ReadingLesson{
		{Slug: "a-card", Level: "a1", Title: "A Card", Words: 20, Questions: 2},
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.readSlug = "a-card"
	a.readView = 1
	a.screen = ScreenReading
	a.readLesson = speecher.Lesson{
		Slug: "a-card", Level: "a1", Title: "A Card", Body: "A card for you.",
		Questions: []speecher.Question{
			{Prompt: "Who sent it?", Choices: []string{"Ann", "Ben"}, Correct: 1},
			{Prompt: "What is it?", Choices: []string{"card", "book"}, Correct: 0},
		},
	}
	a.applyReadLesson(a.readLesson)
	tt.SetSize(1180, 1400)
	tt.Frame()
	a.readAnswers = []int{1, -1}
	tt.Frame()
	if !tt.HasText("还有 1 题没选") {
		t.Fatalf("unfinished quiz did not say one question is left")
	}
	_ = tt.Click("查看答案")
	tt.Frame()
	if a.readChecked {
		t.Fatalf("查看答案 checked the quiz with a question unanswered")
	}
	a.readAnswers = []int{1, 0}
	tt.Frame()
	if err := tt.Click("查看答案"); err != nil {
		t.Fatalf("click 查看答案: %v", err)
	}
	tt.Frame()
	if !a.readChecked || !tt.HasText("答对 2 / 2") {
		t.Fatalf("checked=%v, texts=%v", a.readChecked, tt.Texts())
	}
}

func TestReadingShelfShowsEightThenRemaining(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	for i := 0; i < 10; i++ {
		a.readCatalog = append(a.readCatalog, speecher.ReadingLesson{
			Slug: fmt.Sprintf("s-%d", i), Level: "a1", Title: fmt.Sprintf("Story %02d", i+1),
			Words: 100, Questions: 1,
		})
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.readLimit = 0
	a.screen = ScreenReading
	a.readView = 0
	tt.SetSize(1180, 1700)
	tt.Frame()
	if !tt.HasText("Story 01") || !tt.HasText("Story 08") || tt.HasText("Story 09") {
		t.Fatalf("shelf did not stop at eight rows")
	}
	if !tt.HasText("加载剩余 2 条") {
		t.Fatalf("shelf missing 加载剩余 2 条")
	}
	if err := tt.Click("加载剩余 2 条"); err != nil {
		t.Fatalf("click more: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Story 09") || !tt.HasText("Story 10") {
		t.Fatalf("loading the rest did not show the remaining rows")
	}
}

func TestReadingLookupAndPrevNext(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.readCatalog = []speecher.ReadingLesson{
		{Slug: "one", Level: "a1", Title: "First Story", Words: 12, Questions: 0},
		{Slug: "two", Level: "a1", Title: "Second Story", Words: 12, Questions: 0},
		{Slug: "three", Level: "a1", Title: "Third Story", Words: 12, Questions: 0},
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.readSlug = "two"
	a.readView = 1
	a.screen = ScreenReading
	a.readLesson = speecher.Lesson{Slug: "two", Level: "a1", Title: "Second Story", Body: "A bench is in the yard."}
	a.applyReadLesson(a.readLesson)
	tt.SetSize(1180, 1400)
	tt.Frame()
	// The page entrance moves the article while it settles; take the word's
	// position after it has come to rest.
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("上一篇") || !tt.HasText("下一篇") {
		t.Fatalf("article bottom missing 上一篇 / 下一篇")
	}
	// Words in the passage can be looked up.
	w, ok := domain.Lookup("bench")
	if !ok || w.IPA == "" {
		t.Skip("bench missing from the dictionary")
	}
	rect, ok := tt.Find("bench")
	if !ok {
		t.Fatalf("passage word is not a separate lookup target")
	}
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Move(cx, cy)
	tt.Frame()
	tt.Frame()
	if a.lookupOn {
		t.Fatal("hovering a reading word opened its card before the click")
	}
	if got := tt.Cursor(); got != ui.CursorPointer {
		t.Fatalf("hovering a reading word showed cursor %v, want hand", got)
	}
	tt.ClickAt(cx, cy)
	tt.Frame()
	if !a.lookupOn || !a.lookupClick || !tt.HasText(w.IPA) {
		t.Fatalf("clicking bench did not open its card (lookupOn=%v)", a.lookupOn)
	}
	// Pressing empty space puts the card away without waiting for a hover
	// grace period.
	tt.ClickAt(4, 4)
	tt.Frame()
	if a.lookupOn {
		t.Fatal("clicking away did not close the word card")
	}
	if err := tt.Click("上一篇"); err != nil {
		t.Fatalf("click 上一篇: %v", err)
	}
	tt.Frame()
	if a.readSlug != "one" {
		t.Fatalf("上一篇 opened %q, want one", a.readSlug)
	}
}

func TestReadingSpeedMenuChangesPlaybackRate(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.readCatalog = []speecher.ReadingLesson{{Slug: "one", Level: "a1", Title: "First Story", Words: 12, Questions: 0}}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.readSlug = "one"
	a.readView = 1
	a.screen = ScreenReading
	a.readLesson = speecher.Lesson{Slug: "one", Level: "a1", Title: "First Story", Body: "A short story."}
	a.applyReadLesson(a.readLesson)
	tt.SetSize(1180, 1000)
	tt.Frame()
	if tt.HasText("1×") {
		t.Fatalf("speed chip is visible before the recording is loaded")
	}
	// Starting the recording (here: its fetch is in flight) is what brings
	// the compact speed chip in.
	a.readAudioBusy = true
	tt.Frame()
	if err := tt.Click("1×"); err != nil {
		t.Fatalf("click speed chip: %v", err)
	}
	tt.Frame()
	if !a.readSpeedOpen {
		t.Fatalf("speed menu did not open")
	}
	if err := tt.Click("1.5×"); err != nil {
		t.Fatalf("click 1.5×: %v", err)
	}
	tt.Frame()
	if a.readAudioSpeed != 1.5 || a.readSpeedOpen {
		t.Fatalf("speed=%v open=%v", a.readAudioSpeed, a.readSpeedOpen)
	}
}

func TestOnlineListeningLevelsEightAndProgress(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	for i := 0; i < 10; i++ {
		a.listenOnline = append(a.listenOnline, speecher.ListeningLesson{
			Slug: fmt.Sprintf("clip-%d", i), Level: "a1", Title: fmt.Sprintf("Clip %02d", i+1),
			Questions: 3, Secs: 60,
		})
	}
	a.listenOnlineLoaded = true
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookOnline
	tt.SetSize(1180, 1800)
	tt.Frame()
	if !tt.HasText("Clip 08") || tt.HasText("Clip 09") {
		t.Fatalf("online level list did not stop at eight rows")
	}
	for _, want := range []string{"加载剩余 2 条", "已收听 0 / 10", "已完成 0 / 10",
		"初级", "10 段录音", listenLevelDescs["a1"]} {
		if !tt.HasText(want) {
			t.Fatalf("online level header missing %q", want)
		}
	}
	if err := tt.Click("加载剩余 2 条"); err != nil {
		t.Fatalf("click online more: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Clip 09") || !tt.HasText("Clip 10") {
		t.Fatalf("online remaining rows did not load")
	}
}

func TestListeningQuizNeedsEveryAnswerAndMarksDone(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.listenOnline = []speecher.ListeningLesson{
		{Slug: "a-bad-saturday", Level: "a1", Title: "A Bad Saturday", Questions: 2, Secs: 55.4},
	}
	a.listenOnlineLoaded = true
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenLines = []listening.Line{{Text: "Reuben sleeps until ten o'clock."}}
	a.listenQuiz = []speecher.Question{
		{Prompt: "Until what time does Reuben sleep?", Choices: []string{"ten o'clock", "nine o'clock"}, Correct: 1},
		{Prompt: "Which sport does he play?", Choices: []string{"golf", "tennis"}, Correct: 1},
	}
	a.listenQuizSel = []int{1, -1}
	a.listenQuizChecked = false
	tt.SetSize(1180, 900)
	tt.Frame()
	if !tt.HasText("还有 1 题没选") {
		t.Fatalf("inline quiz did not say one question is left")
	}
	_ = tt.Click("查看答案")
	tt.Frame()
	if a.listenQuizChecked {
		t.Fatalf("listening quiz was checked with a question unanswered")
	}
	a.listenQuizSel = []int{1, 0}
	tt.Frame()
	// The subtitle box has its own scroll; the wheel outside it moves the
	// page, just as the reading article does. At this size the box ends
	// around y=614, so y=700 is on the page and below it.
	for i := 0; i < 12; i++ {
		if r, ok := tt.Find("查看答案"); ok && r.Y > 0 && r.Y+r.H < 900 {
			break
		}
		tt.Scroll(590, 760, 0, 400)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	if a.listenPlayScroll.Y <= 0 {
		t.Fatalf("quiz is not reachable by scrolling outside the subtitle box")
	}
	if err := tt.Click("查看答案"); err != nil {
		t.Fatalf("click 查看答案: %v", err)
	}
	tt.Frame()
	if !a.listenQuizChecked || !tt.HasText("答对 1 / 2") {
		t.Fatalf("checked=%v texts=%v", a.listenQuizChecked, tt.Texts())
	}
	if !a.Prog.Settings.ListenHeard["a-bad-saturday"] || !a.Prog.Settings.ListenDone["a-bad-saturday"] {
		t.Fatalf("checking the quiz did not mark heard/done")
	}
}

func TestListenFullArticleShowsPlainTextWithLookup(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.debugListenPlay()
	a.listenBook = 1
	a.listenView = 2
	a.listenText = listenTextAll
	a.listenTextShown = listenTextAll
	a.listenWordsOpen = false
	a.Prog.Settings.ListenLookup = false
	a.Prog.Settings.ListenLevels = true
	tt.SetSize(1180, 1000)
	tt.Frame()
	if !tt.HasText("全部文章") || !tt.HasText("11 句") {
		t.Fatalf("full article view missing its heading")
	}
	if tt.HasText("生词面板") {
		t.Fatalf("word panel control should be hidden in full-article mode")
	}
	w, ok := domain.Lookup("excuse")
	if !ok || w.IPA == "" {
		t.Skip("excuse missing from the dictionary")
	}
	rect, ok := tt.Find("Excuse")
	if !ok {
		t.Fatalf("full article words are not separate lookup targets")
	}
	// A whole article opens a card on a click, not on hover, so moving the
	// pointer across the prose never flashes cards or schedules speech.
	tt.Move(4, 4)
	tt.Frame()
	if a.lookupOn {
		t.Fatalf("hovering the article opened a lookup card")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if !a.lookupOn || !a.lookupClick || !tt.HasText(w.IPA) {
		t.Fatalf("clicking a full article word did not open its card (lookupOn=%v)", a.lookupOn)
	}
}

func TestImportRowOpensPlayerAndOfflineLibraryListsIt(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	if _, err := listening.AddImport("My Sunday Walk", "I walked by the river. The sun was warm."); err != nil {
		t.Fatal(err)
	}
	a.refreshImports()
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	tt.Frame()
	if !tt.HasText("My Sunday Walk") || !tt.HasText("2 句") {
		t.Fatalf("imported list missing the article row")
	}
	if err := tt.Click("My Sunday Walk"); err != nil {
		t.Fatalf("click imported row: %v", err)
	}
	tt.Frame()
	if a.listenView != 2 || a.listenBook != listenBookImports || a.listenLesson != 0 {
		t.Fatalf("clicking the row did not open the player: view=%d book=%d lesson=%d",
			a.listenView, a.listenBook, a.listenLesson)
	}
	// The offline library lists imported articles with their size.
	a.DebugListenOffline()
	tt.SetSize(1180, 1400)
	tt.Frame()
	for _, want := range []string{"离线内容", "导入文章", "My Sunday Walk", "1 篇"} {
		if !tt.HasText(want) {
			t.Fatalf("offline library missing %q", want)
		}
	}
}

func TestOnlineListeningSearchAndTopicFilter(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.listenOnline = []speecher.ListeningLesson{
		{Slug: "rain-1", Level: "a1", Title: "Rainy Morning", Topic: "nature", Questions: 1, Secs: 40},
		{Slug: "market-1", Level: "a1", Title: "At the Market", Topic: "food", Questions: 1, Secs: 40},
		{Slug: "plane-1", Level: "a2", Title: "Taking a Plane", Topic: "travel", Questions: 1, Secs: 40},
	}
	a.listenOnlineLoaded = true
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookOnline
	tt.SetSize(1180, 1200)
	tt.Frame()
	if tt.HasText("3 篇") {
		t.Fatalf("online head still shows the total count pill")
	}
	if !tt.HasText("Rainy Morning") || !tt.HasText("At the Market") || !tt.HasText("Taking a Plane") {
		t.Fatalf("online list did not render all lessons")
	}
	// The search box narrows by title.
	a.listenQuery = "plane"
	tt.Frame()
	if tt.HasText("Rainy Morning") || !tt.HasText("Taking a Plane") {
		t.Fatalf("search did not filter the online list")
	}
	// The 筛选 button opens the topic sheet; choosing nature keeps only it.
	a.listenQuery = ""
	tt.Frame()
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("click 筛选: %v", err)
	}
	tt.Frame()
	if a.topicOpen != 1 || !tt.HasText("按主题筛选") || !tt.HasText("自然与闲暇") {
		t.Fatalf("topic sheet did not open (open=%d)", a.topicOpen)
	}
	for _, want := range []string{"所有主题", "日常生活", "艺术与文化"} {
		if !tt.HasText(want) {
			t.Fatalf("topic sheet missing %q", want)
		}
	}
	if err := tt.Click("自然与闲暇"); err != nil {
		t.Fatalf("click nature topic: %v", err)
	}
	tt.Frame()
	if a.listenTopic != "nature" || a.topicOpen != 0 {
		t.Fatalf("topic=%q open=%d", a.listenTopic, a.topicOpen)
	}
	if !tt.HasText("Rainy Morning") || tt.HasText("At the Market") || tt.HasText("Taking a Plane") {
		t.Fatalf("topic filter did not narrow the online list")
	}
	// A query that matches nothing shows the empty state and clears filters.
	a.listenQuery = "zzz"
	tt.Frame()
	if !tt.HasText("没有找到匹配的听力") {
		t.Fatalf("empty search state missing")
	}
	if err := tt.Click("清除搜索和筛选"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	tt.Frame()
	if a.listenQuery != "" || a.listenTopic != "" || a.listenOnlineLevel != "" {
		t.Fatalf("clear left query=%q topic=%q level=%q", a.listenQuery, a.listenTopic, a.listenOnlineLevel)
	}
}

func TestReadingTopicFilter(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.readCatalog = []speecher.ReadingLesson{
		{Slug: "people-1", Level: "a1", Title: "A New Neighbour", Topic: "people", Words: 100, Questions: 1},
		{Slug: "nature-1", Level: "a1", Title: "The Quiet Lake", Topic: "nature", Words: 100, Questions: 1},
	}
	a.readCatalogLoaded = true
	a.readLevel = "a1"
	a.screen = ScreenReading
	a.readView = 0
	tt.SetSize(1180, 1100)
	tt.Frame()
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("click reading 筛选: %v", err)
	}
	tt.Frame()
	if a.topicOpen != 2 || !tt.HasText("按主题筛选") {
		t.Fatalf("reading topic sheet did not open (open=%d)", a.topicOpen)
	}
	if err := tt.Click("自然与闲暇"); err != nil {
		t.Fatalf("click topic: %v", err)
	}
	tt.Frame()
	if a.readTopic != "nature" {
		t.Fatalf("readTopic=%q", a.readTopic)
	}
	if !tt.HasText("The Quiet Lake") || tt.HasText("A New Neighbour") {
		t.Fatalf("reading topic filter did not narrow the shelf")
	}
}

func TestOfflineSummarySizeAndGlideToSection(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	for i := 0; i < 10; i++ {
		if _, err := listening.AddImport(fmt.Sprintf("Walk %02d", i+1),
			"I walked by the river. The sun was warm."); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshImports()
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.DebugListenOffline()
	tt.SetSize(1180, 720)
	tt.Frame()
	if tt.HasText("册保存") {
		t.Fatalf("offline summary still says 分 N 册保存")
	}
	if !tt.HasText("共 0 课 · 10 篇导入文章") {
		t.Fatalf("offline summary missing small lesson count line")
	}
	if err := tt.Click("导入 10 篇"); err != nil {
		t.Fatalf("click imports pill: %v", err)
	}
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if a.listenOfflineScroll.Y <= 0 {
		t.Fatalf("clicking the imports pill did not glide the page (Y=%.1f)", a.listenOfflineScroll.Y)
	}
}

func TestListenLoadingProgressNeverGoesBack(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.listenOnline = []speecher.ListeningLesson{
		{Slug: "clip-1", Level: "a1", Title: "Clip One", Questions: 2, Secs: 30},
	}
	a.listenOnlineLoaded = true
	a.listenOnlineLoading = false
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = true
	a.listenLines = nil
	a.listenWaitText = true
	a.listenProgDone.Store(2)
	a.listenProgTotal.Store(10)
	a.listenProgAnim = 0
	a.listenFinishAt = time.Time{}
	tt.SetSize(1180, 1000)
	tt.Frame()
	first := a.listenProgAnim
	if first <= 0 {
		t.Fatalf("loading card did not advance its progress")
	}
	// Reopening a new lesson resets counters lower; the seen bar must still
	// only creep forward, never slide back.
	a.listenProgDone.Store(1)
	a.listenProgTotal.Store(10)
	tt.Frame()
	second := a.listenProgAnim
	if second < first {
		t.Fatalf("progress went backwards: %.4f -> %.4f", first, second)
	}
	// Finishing glides the bar to 100% and shows the success state.
	a.listenFinishAt = tt.Now()
	for i := 0; i < 18; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if a.listenProgAnim < 0.99 {
		t.Fatalf("finishing did not bring progress to 100%%: %.3f", a.listenProgAnim)
	}
	if !tt.HasText("加载完成") {
		t.Fatalf("finishing loading card does not show 加载完成")
	}
}

func TestListenWaitLinesShowsLoadingAnimation(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = 1
	a.listenLines = nil
	a.listenWaitText = true
	a.listenLoading = false
	a.listenErr = ""
	a.listenText = listenTextBoth
	a.listenQuiz = nil
	tt.SetSize(1180, 900)
	tt.Frame()
	if !tt.HasText("字幕加载中，正在整理这一篇的句子…") {
		t.Fatalf("waiting transcript does not show its animated loading line")
	}
}

func TestImportPageSearchAndSort(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	// Add three articles with distinct titles, dates and sentence counts.
	specs := []struct {
		title string
		body  string
	}{
		{"Zebra at Dawn", "One. Two."},
		{"Apple in Spring", "One. Two. Three. Four."},
		{"Mango by the Sea", "One."},
	}
	for _, sp := range specs {
		if _, err := listening.AddImport(sp.title, sp.body); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshImports()
	if len(a.listenImports) != 3 {
		t.Fatalf("got %d imports", len(a.listenImports))
	}
	// sortedImports: default newest-first has every article.
	order := a.sortedImports()
	if len(order) != 3 {
		t.Fatalf("default order has %d entries", len(order))
	}
	// Search narrows to a title substring.
	a.listenImpQuery = "mango"
	order = a.sortedImports()
	if len(order) != 1 || a.listenImports[order[0]].Title != "Mango by the Sea" {
		t.Fatalf("search returned %v", order)
	}
	a.listenImpQuery = ""
	// Sentence sort: the four-sentence article first, one-sentence last.
	a.listenImpSort = 4
	order = a.sortedImports()
	if got := a.listenImports[order[0]].Title; got != "Apple in Spring" {
		t.Fatalf("most sentences first = %q", got)
	}
	if got := a.listenImports[order[len(order)-1]].Title; got != "Mango by the Sea" {
		t.Fatalf("least sentences last = %q", got)
	}
	a.listenImpSort = 5
	order = a.sortedImports()
	if got := a.listenImports[order[0]].Title; got != "Mango by the Sea" {
		t.Fatalf("fewest sentences first = %q", got)
	}
	// The page renders the controls.
	a.screen = ScreenListening
	a.listenView = 1
	a.listenBook = listenBookImports
	a.listenImpSort = 0
	tt.SetSize(1180, 900)
	tt.Frame()
	if !tt.HasText("排序 · 最新优先") {
		t.Fatalf("sort button missing")
	}
	if !tt.HasText("Zebra at Dawn") || !tt.HasText("Apple in Spring") {
		t.Fatalf("import rows missing")
	}
	if err := tt.Click("排序 · 最新优先"); err != nil {
		t.Fatalf("click sort: %v", err)
	}
	tt.Frame()
	if !a.listenImpSortOpen || !tt.HasText("句子最多") {
		t.Fatalf("sort popover did not open")
	}
	if err := tt.Click("句子最多"); err != nil {
		t.Fatalf("click sort option: %v", err)
	}
	tt.Frame()
	if a.listenImpSort != 4 {
		t.Fatalf("sort not applied: %d", a.listenImpSort)
	}
}

func TestQuizPageHasTwoIndependentScrolls(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip-long", Level: "a1", Title: "A Long Clip", Questions: 1, Secs: 60}}
	a.listenOnlineLoaded = true
	lines := make([]listening.Line, 0, 40)
	for i := 0; i < 40; i++ {
		lines = append(lines, listening.Line{At: time.Duration(i) * time.Second, Text: "Line " + itoa(i) + " of the transcript."})
	}
	a.listenLines = lines
	a.listenQuiz = []speecher.Question{{Prompt: "A question?", Choices: []string{"one", "two"}, Correct: 0}}
	tt.SetSize(1180, 900)
	tt.Frame()
	if a.listenLyricBox.H <= 0 {
		t.Fatal("subtitle box was not laid out")
	}
	// A wheel inside the subtitle box moves its own scroll, not the page.
	for i := 0; i < 3; i++ {
		tt.Scroll(590, a.listenLyricBox.Y+a.listenLyricBox.H/2, 0, 200)
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
	}
	if a.listenLyricScroll.Y <= 0 {
		t.Fatalf("wheel inside the subtitle box did not scroll the transcript (Y=%v)", a.listenLyricScroll.Y)
	}
	if a.listenPlayScroll.Y != 0 {
		t.Fatalf("wheel inside the subtitle box also moved the page (Y=%v)", a.listenPlayScroll.Y)
	}
	// A wheel below the box moves only the page.
	for i := 0; i < 6; i++ {
		tt.Scroll(590, 800, 0, 300)
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
	}
	if a.listenPlayScroll.Y <= 0 {
		t.Fatal("wheel below the subtitle box did not reach the quiz")
	}
}

func TestReadingAllGroupsByLevel(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	cat := []speecher.ReadingLesson{}
	for _, lv := range []string{"a1", "b1", "c1"} {
		for i := 0; i < 3; i++ {
			cat = append(cat, speecher.ReadingLesson{
				Slug: lv + itoa(i), Level: lv, Title: strings.ToUpper(lv) + " Story " + itoa(i),
				Excerpt: "a short passage", Words: 90, Questions: 1,
			})
		}
	}
	a.readCatalog = cat
	a.readCatalogLoaded = true
	a.readLevel = ""
	a.screen = ScreenReading
	a.readView = 0
	tt.SetSize(1180, 1500)
	tt.Frame()
	for _, want := range []string{"初级", "中级", "高级", "A1 Story 0", "B1 Story 0", "C1 Story 0"} {
		if !tt.HasText(want) {
			t.Fatalf("全部 shelf missing %q", want)
		}
	}
	// Each group has its own reveal when there are more than eight articles.
	a.readCatalog = nil
	for i := 0; i < 10; i++ {
		a.readCatalog = append(a.readCatalog, speecher.ReadingLesson{
			Slug: "a1more" + itoa(i), Level: "a1", Title: "Extra " + itoa(i), Words: 90,
		})
	}
	a.readLevelAll = nil
	tt.Frame()
	if err := tt.Click("加载剩余 2 条"); err != nil {
		t.Fatalf("click level reveal: %v", err)
	}
	tt.Frame()
	if !a.readLevelAll["a1"] {
		t.Fatalf("a1 group was not revealed")
	}
}

func TestDefaultSubtitleModeIsEnglishAndRemembersChoice(t *testing.T) {
	setExtraCache(t)
	a, _ := newTestApp(t)
	if a.listenText != listenTextEnglish {
		t.Fatalf("fresh app opened in mode %d, want English (%d)", a.listenText, listenTextEnglish)
	}
	a.listenMenu = listenMenuText
	var bilingual bool
	for _, item := range a.listenMenuItems() {
		if item.label == listenTextLabels[listenTextBoth] {
			item.act()
			bilingual = true
		}
	}
	if !bilingual || a.listenText != listenTextBoth || !a.Prog.Settings.ListenTextSet {
		t.Fatalf("chosen subtitle mode was not remembered: mode=%d set=%v",
			a.listenText, a.Prog.Settings.ListenTextSet)
	}
}

func TestTranslationUpdateLeavesSubtitleReadingInPlace(t *testing.T) {
	setExtraCache(t)
	a, _ := newTestApp(t)
	a.listenLines = []listening.Line{{Text: "Good morning.", Chinese: ""}}
	a.listenPlayScroll.Y = 128
	a.listenScrollLine = 7
	a.listenWaitText = true
	a.applyListenLoad(listenLoaded{
		gen:      a.listenGen,
		lines:    []listening.Line{{Text: "Good morning.", Chinese: "早上好。"}},
		textDone: true, translationUpdate: true,
	}, time.Now())
	if a.listenWaitText || a.listenPlayScroll.Y != 128 || a.listenScrollLine != 7 {
		t.Fatalf("translation update moved the reader: wait=%v page=%v line=%d",
			a.listenWaitText, a.listenPlayScroll.Y, a.listenScrollLine)
	}
	if len(a.listenLines) != 1 || a.listenLines[0].Chinese != "早上好。" {
		t.Fatalf("translation update did not land: %+v", a.listenLines)
	}
}

func TestReadingTranslationKeepsParagraphsQuietly(t *testing.T) {
	setExtraCache(t)
	a, _ := newTestApp(t)
	a.readShowZH = false
	a.applyReadLesson(speecher.Lesson{
		Slug: "quiet", Level: "a1", Title: "Quiet",
		Body: "The sun was warm. The river moved slowly.",
	})
	// The reading page must keep the lesson's paragraph shape: two sentences
	// in one paragraph stay one paragraph.
	if len(a.readParas) != 1 {
		t.Fatalf("passage became %d paragraphs, want 1", len(a.readParas))
	}
	if !a.readZHBusy {
		t.Fatal("translation was not prefetched while 中文 was off")
	}
}

func TestQuizJumpButtonScrollsToQuestions(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenOnline = []speecher.ListeningLesson{{Slug: "quiz-jump", Level: "a1", Title: "Quiz Jump", Questions: 1, Secs: 30}}
	a.listenOnlineLoaded = true
	a.listenLoading = false
	a.listenLines = []listening.Line{{Text: "A sentence."}}
	a.listenQuiz = []speecher.Question{{Prompt: "A question?", Choices: []string{"one", "two"}, Correct: 0}}
	tt.SetSize(1180, 900)
	tt.Frame()
	tt.Frame()
	if a.listenQuizY <= 0 {
		t.Fatalf("quiz was not measured on the page (quizY=%v box=%+v lines=%d)",
			a.listenQuizY, a.listenPlayBox, len(a.listenLines))
	}
	if err := tt.Click("听力理解"); err != nil {
		t.Fatalf("click quiz jump: %v", err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if a.listenPlayScroll.Y <= 0 {
		t.Fatalf("quiz jump did not scroll the page (Y=%v)", a.listenPlayScroll.Y)
	}
}

func TestCatalogRefreshIsSilentAndNeverOpensCheck(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	tt.SetSize(1180, 900)

	// Listening shelf: a refresh meeting the picture check must be ignored,
	// not pop the check over a shelf that is already usable.
	a.screen = ScreenListening
	a.listenView = 0
	a.listenOnline = []speecher.ListeningLesson{{Slug: "keep-me", Level: "a1", Title: "Keep Me", Questions: 2}}
	a.listenOnlineLoaded = true
	a.listenOnlineLoading = true
	tt.Frame()
	a.listenOnlineCh <- listenOnlineResult{err: &speecher.HumanCheckError{URL: "https://speecher.org/?action=check"}, refresh: true}
	tt.Frame()
	if a.checkOpen {
		t.Fatal("a background listening refresh opened the picture check")
	}
	if len(a.listenOnline) != 1 || a.listenOnline[0].Slug != "keep-me" {
		t.Fatalf("listening shelf changed on failed refresh: %+v", a.listenOnline)
	}
	fresh := []speecher.ListeningLesson{{Slug: "new-one", Level: "a2", Title: "New One", Questions: 3}}
	a.listenOnlineCh <- listenOnlineResult{list: fresh, refresh: true}
	tt.Frame()
	if len(a.listenOnline) != 1 || a.listenOnline[0].Slug != "new-one" {
		t.Fatalf("listening refresh was not applied: %+v", a.listenOnline)
	}

	// Reading shelf: same rule.
	a.screen = ScreenReading
	a.readView = 0
	a.readCatalog = []speecher.ReadingLesson{{Slug: "keep-read", Level: "a1", Title: "Keep Read", Questions: 1}}
	a.readCatalogLoaded = true
	a.readCatalogBusy = true
	tt.Frame()
	a.readCatalogCh <- readCatalogResult{err: &speecher.HumanCheckError{URL: "https://speecher.org/?action=check"}, refresh: true}
	tt.Frame()
	if a.checkOpen {
		t.Fatal("a background reading refresh opened the picture check")
	}
	if len(a.readCatalog) != 1 || a.readCatalog[0].Slug != "keep-read" {
		t.Fatalf("reading shelf changed on failed refresh: %+v", a.readCatalog)
	}
	readFresh := &speecher.ReadingCatalog{Lessons: []speecher.ReadingLesson{{Slug: "fresh-read", Level: "b1", Title: "Fresh Read", Questions: 2}}}
	a.readCatalogCh <- readCatalogResult{cat: readFresh, refresh: true}
	tt.Frame()
	if len(a.readCatalog) != 1 || a.readCatalog[0].Slug != "fresh-read" {
		t.Fatalf("reading refresh was not applied: %+v", a.readCatalog)
	}
}
