package views

import (
	"testing"
	"time"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// TestWeeklyReportOpensFromItsDoors checks the weekly sheet is reachable
// from the home, the record and the profile, says the week's story and
// closes on Escape.
func TestWeeklyReportOpensFromItsDoors(t *testing.T) {
	a, tt := newTestApp(t)

	// Home's today card carries a small 周报 button.
	a.screen = ScreenHome
	tt.Frame()
	if err := tt.Click("周报"); err != nil {
		t.Fatalf("home has no weekly door: %v", err)
	}
	tt.Frame()
	if !a.weeklyOpen {
		t.Fatal("clicking 周报 did not open the weekly sheet")
	}
	for _, want := range []string{"这一周的节奏", "下周这样走", "学习", "打字与查词", "记忆与复习"} {
		if !tt.HasText(want) {
			t.Errorf("weekly sheet has no %q", want)
		}
	}
	// A click on the frosted backdrop puts the sheet away on the shared
	// exit motion.
	tt.ClickAt(10, 10)
	tt.Frame()
	if !a.weeklyClosing && a.weeklyOpen {
		t.Fatalf("clicking the backdrop left the sheet open (closing=%v since=%v)", a.weeklyClosing, time.Since(a.weeklyCloseAt))
	}
	a.weeklyCloseAt = time.Now().Add(-design.SheetExit - time.Millisecond)
	tt.Frame()
	if a.weeklyOpen || a.weeklyClosing {
		t.Fatalf("weekly sheet did not finish closing: open=%v closing=%v", a.weeklyOpen, a.weeklyClosing)
	}

	// Stats and profile each open it as well.
	for _, tc := range []struct {
		screen Screen
		label  string
	}{
		{ScreenStats, "本周周报"},
		{ScreenProfile, "完整周报"},
	} {
		a.screen = tc.screen
		tt.Frame()
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("screen %v has no %q door: %v", tc.screen, tc.label, err)
		}
		tt.Frame()
		if !a.weeklyOpen {
			t.Errorf("clicking %q did not open the weekly sheet", tc.label)
		}
		a.weeklyOpen, a.weeklyClosing = false, false
	}
}

// TestWeeklyReportRendersInEveryLook checks the weekly sheet draws its
// full report in every appearance, with some history in the record.
func TestWeeklyReportRendersInEveryLook(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	mon := domain.WeekMonday(now)
	for i := 0; i < 4; i++ {
		d := domain.DayKey(mon.AddDate(0, 0, -i))
		a.Prog.Days[d] = domain.DayStat{
			Reviews: 6 + i, Correct: 5 + i, New: 2, XP: 30 + i*7, Lessons: i % 2,
			TypingRuns: i % 2, TypingChars: 80, TypingSeconds: 45,
		}
	}
	a.Prog.Days[domain.DayKey(mon.AddDate(0, 0, -6))] = domain.DayStat{Reviews: 9, Correct: 7, XP: 40}
	a.Prog.Touch()

	for _, ap := range []string{"light", "dark", "christmas", "sketch"} {
		a.appearance = ap
		a.screen = ScreenStats
		a.openWeekly()
		tt.Frame()
		for _, want := range []string{"周报", "这一周的节奏", "下周这样走"} {
			if !tt.HasText(want) {
				t.Errorf("%s weekly sheet missing %q", ap, want)
			}
		}
		a.weeklyOpen, a.weeklyClosing = false, false
	}
}

// TestSketchSelectAndTypingFont checks the hand-drawn dropdown: the typing
// settings open on the hand-drawn theme, the font row starts on the system
// default (the app's own font, never forced to a handwriting face), and
// choosing a face writes it and choosing 系统默认 writes the empty string.
func TestSketchSelectAndTypingFont(t *testing.T) {
	a, tt := newTestApp(t)
	a.appearance = "sketch"
	a.DebugShow("typing-round")
	tt.Frame()
	if a.typingView != 1 {
		t.Fatalf("typing round did not start (view=%d)", a.typingView)
	}
	if err := tt.Click("打字设置"); err != nil {
		t.Fatalf("open typing settings: %v", err)
	}
	tt.Frame()
	if !a.typingSetOpen || !tt.HasText("外语字体") {
		t.Fatalf("typing settings did not open (open=%v)", a.typingSetOpen)
	}
	if a.Prog.Settings.TypingFontLatin != "" {
		t.Fatalf("default latin font = %q, want empty (system default)", a.Prog.Settings.TypingFontLatin)
	}
	if !tt.HasText("系统默认") {
		t.Fatal("font dropdown does not say 系统默认")
	}

	// Open the hand-drawn dropdown and pick a real face.
	if err := tt.Click("系统默认"); err != nil {
		t.Fatalf("open hand-drawn select: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Georgia") {
		t.Fatal("hand-drawn select did not list Georgia")
	}
	if err := tt.Click("Georgia"); err != nil {
		t.Fatalf("pick Georgia: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.TypingFontLatin != "Georgia" {
		t.Errorf("latin font = %q after choosing Georgia", a.Prog.Settings.TypingFontLatin)
	}

	// Back to the system default: an empty string, not the label.
	if err := tt.Click("Georgia"); err != nil {
		t.Fatalf("reopen hand-drawn select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("系统默认"); err != nil {
		t.Fatalf("pick 系统默认: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.TypingFontLatin != "" {
		t.Errorf("latin font = %q after choosing 系统默认", a.Prog.Settings.TypingFontLatin)
	}
	a.endRun()
}

// TestFindWrapsLongWordsAndCopies picks the longest entries in the shelf:
// the lookup shows the whole spelling and gloss, and its copy button turns
// into 已复制 after a click.
func TestFindWrapsLongWordsAndCopies(t *testing.T) {
	a, tt := newTestApp(t)
	long := domain.Word{EN: "hello"}
	best := 0
	for _, l := range domain.LessonsIn(domain.BookIntro) {
		for _, id := range l.Words {
			w := domain.MustWord(id)
			if n := len(w.EN) + len(w.ZH); n > best {
				best, long = n, w
			}
		}
	}
	a.openFind()
	a.findQuery = long.EN
	a.refreshFind()
	tt.Frame()
	if len(a.findHits) == 0 {
		t.Fatalf("lookup for %q found nothing", long.EN)
	}
	if !tt.HasText(long.EN) {
		t.Errorf("lookup does not show the full spelling %q", long.EN)
	}
	if !tt.HasText(long.ZH) {
		t.Errorf("lookup does not show the full gloss of %q", long.EN)
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("lookup has no copy button: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已复制") {
		t.Error("copy button did not confirm with 已复制")
	}
	if a.findCopiedAt.IsZero() {
		t.Error("copy click did not record the time")
	}
}

// TestReviewCardCarriesMemoryDetails checks the review card shows the
// learner's own record of the word, not only the word.
func TestReviewCardCarriesMemoryDetails(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	c := a.Prog.Card("hello")
	c, _ = c.Review(domain.Good, now.AddDate(0, 0, -3))
	a.Prog.Cards["hello"] = c
	a.Prog.Touch()
	a.screen = ScreenReview
	tt.Frame()
	if a.deckLen == 0 {
		t.Fatal("review page built no deck")
	}
	for _, want := range []string{"已复习 1 次", "稳定 ", "难度 "} {
		if !tt.HasText(want) {
			t.Errorf("review card has no %q", want)
		}
	}
}

// TestForecastHoverShowsTheDay checks the two memory charts' floating
// readouts: hovering a day on the curve names the day and its retention,
// and hovering a column of the load chart names how many words are due.
func TestForecastHoverShowsTheDay(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	for _, id := range []string{"hello", "water", "house", "window"} {
		c := a.Prog.Card(id)
		c, _ = c.Review(domain.Good, now.AddDate(0, 0, -1))
		a.Prog.Cards[id] = c
	}
	a.Prog.Touch()
	a.screen = ScreenReview
	tt.Frame()

	r, ok := tt.Find("记忆保持率")
	if !ok {
		t.Fatal("forecast card has no retention heading")
	}
	tt.Move(r.X+320, r.Y+118)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("保持率 ") && !tt.HasText("低于目标") && !tt.HasText("达标") {
		lbl, _ := tt.Find("现在 · 未来 30 天若不复习")
		t.Fatalf("hovering the curve showed no retention readout at r=%+v lbl=%+v curved=%d loaded=%d: %v", r, lbl, a.forecastCurveHover, a.forecastLoadHover, tt.Texts())
	}

	// Move down into the load chart, under the hairline and its heading.
	tt.Move(r.X+320, r.Y+272)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("个词到期") && !tt.HasText("没有词到期") {
		t.Fatalf("hovering the load chart showed no load readout: %v", tt.Texts())
	}
	if !tt.HasText("今天") {
		t.Error("load readout lost its today label")
	}
}
