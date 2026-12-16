package views

import (
	"fmt"
	"testing"
	"time"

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
	for _, want := range []string{"导入文章", "英文正文", "生成朗读并打开", "只支持英文文章"} {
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
		"What colour is the new bench?", "听录音", "朗读", "中文"} {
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

	// Read-aloud panel renders the sentence list.
	a.readShowZH = false
	a.readSpeakMode = true
	a.readSpeakIdx = 0
	tt.Frame()
	if !tt.HasText("逐句朗读") || !tt.HasText("Behind the block there is a yard.") {
		t.Fatalf("read-aloud panel did not show its sentences")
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
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !a.lookupOn || !tt.HasText(w.IPA) {
		t.Fatalf("hovering bench did not open its card (lookupOn=%v)", a.lookupOn)
	}
	// The left control goes to the previous passage. Move off the word so
	// the lookup card has closed before pressing it.
	tt.Move(4, 4)
	time.Sleep(420 * time.Millisecond)
	tt.Frame()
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
	tt.SetSize(1180, 1500)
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
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !a.lookupOn || !tt.HasText(w.IPA) {
		t.Fatalf("full article word lookup did not open (lookupOn=%v)", a.lookupOn)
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
