package views

import (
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

func TestListeningQuizSheetRendersAndChecks(t *testing.T) {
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
	a.listenLoading = true
	a.listenQuiz = []speecher.Question{
		{Prompt: "Until what time does Reuben sleep?", Choices: []string{"ten o'clock", "nine o'clock"}, Correct: 1},
		{Prompt: "Which sport does he play?", Choices: []string{"golf", "tennis"}, Correct: 1},
	}
	a.listenQuizSel = []int{1, 0}
	a.listenQuizOpen = true
	a.listenQuizAt = time.Now()
	tt.Frame()
	for _, want := range []string{"听力理解", "Until what time does Reuben sleep?", "nine o'clock"} {
		if !tt.HasText(want) {
			t.Fatalf("quiz sheet missing %q", want)
		}
	}
	// Checking marks the right one and counts the score.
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
	for _, want := range []string{"A Bench in the Yard", "I live in a block of flats in Swansea.", "理解题",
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
