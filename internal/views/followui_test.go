package views

import (
	"testing"
	"time"

	"lilt/internal/listening"
	"lilt/internal/speecher"
)

// The progress pill belongs to the recording status row: hidden while idle,
// beside 正在录音… while a take is running, and beside 检查完成 afterwards.
func TestPronScorePillSitsInStatusRow(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea.",
	})
	a.readPron.gen = 3
	a.readPron.hasScore = true
	a.readPron.res = speecher.PronResult{Total: 6, Correct: 2}
	tt.Frame()
	if tt.HasText("2 / 6") || tt.HasText("检查完成") {
		t.Fatal("score pill showed while nothing was recording or done")
	}

	a.readPron.phase = pronPhaseRecording
	a.readPron.started = time.Now()
	tt.Frame()
	if !tt.HasText("正在录音") {
		t.Fatal("recording status row is missing")
	}
	if !tt.HasText("2 / 6") {
		t.Fatal("score pill is not in the recording status row")
	}

	a.readPron.phase = pronPhaseDone
	a.readPron.hasRes = true
	a.readPron.ops = []speecher.PronOp{
		{T: "wrong", Want: "block", Got: "black"},
		{T: "miss", Want: "Swansea."},
	}
	a.readPron.takes = []pronTake{{start: 0, dur: 4, from: 0, to: 3}}
	tt.Frame()
	if !tt.HasText("检查完成") || !tt.HasText("2 / 6") {
		t.Fatal("finished status row lost its score")
	}
	for _, want := range []string{"待改进的单词", "2 个", "读错", "漏读", "听到的是：black"} {
		if !tt.HasText(want) {
			t.Fatalf("mistake grid missing %q", want)
		}
	}
	// The wording of the result is not a second toolbar chip: the tool row
	// still offers 检查发音 to run it again.
	if !tt.HasText("检查发音") {
		t.Fatal("missing 检查发音 control")
	}
}

// 全部文章 must keep its word-by-word follow rendering and still reach the
// questions below when the lesson has them.
func TestListenFullArticleFollowHasTimelineAndWords(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Questions: 1, Secs: 10}}
	a.listenOnlineLoaded = true
	a.listenLines = []listening.Line{
		{At: 0, Text: "First line here."},
		{At: 2 * time.Second, Text: "Second line here."},
	}
	a.listenDuration = 6 * time.Second
	a.listenPos = 2500 * time.Millisecond
	a.listenText = listenTextAll
	a.listenTextShown = listenTextAll
	a.listenWordsOpen = false
	a.listenQuiz = []speecher.Question{
		{Prompt: "A question?", Choices: []string{"one", "two"}, Correct: 0},
	}
	a.Prog.Settings.ListenFollow = true
	a.Prog.Settings.ListenLookup = false
	tt.SetSize(1180, 1000)
	tt.Frame()
	tl := a.listenTimeline()
	if tl == nil || len(tl.Words) != 6 {
		t.Fatalf("timeline = %+v", tl)
	}
	for _, want := range []string{"全部文章", "First", "line", "here.", "Second", "听力理解"} {
		if !tt.HasText(want) {
			t.Fatalf("full article follow view missing %q", want)
		}
	}
	// The word at 2.5s is already lit, while a word far into the second line
	// is still ahead of the playhead.
	sp0, _ := tl.span(1, 0)
	if sp0.Start > a.listenPos {
		t.Fatalf("first word of line 2 starts at %v, after the playhead %v", sp0.Start, a.listenPos)
	}
	last, _ := tl.span(1, 2)
	if last.End <= a.listenPos {
		t.Fatalf("last word of line 2 ends at %v, before the playhead %v", last.End, a.listenPos)
	}
}

// On a lesson with questions the page scroll spans the whole stage, so its
// scrollbar sits at the far right edge rather than the middle of the window.
func TestListenPlayScrollReachesStageEdge(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Questions: 1, Secs: 60}}
	a.listenOnlineLoaded = true
	a.listenLines = []listening.Line{{Text: "A sentence."}}
	a.listenQuiz = []speecher.Question{{Prompt: "A question?", Choices: []string{"one", "two"}, Correct: 0}}
	a.listenWordsOpen = false
	tt.SetSize(1180, 900)
	tt.Frame()
	if a.listenPlayBox.W <= 0 || a.listenLyricBox.W <= 0 {
		t.Fatal("scroll boxes were not laid out")
	}
	playRight := a.listenPlayBox.X + a.listenPlayBox.W
	lyricRight := a.listenLyricBox.X + a.listenLyricBox.W
	if playRight < lyricRight+40 {
		t.Fatalf("page scroll ends at %.0f, only %.0f past the reading column (%.0f)",
			playRight, playRight-lyricRight, lyricRight)
	}
	if playRight > 1180 {
		t.Fatalf("page scroll runs past the window: %.0f", playRight)
	}
}
