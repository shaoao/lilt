package views

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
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

// tintPixels counts the follow-wash pixels (lavender-blue, clearly not paper
// and not text) in one horizontal band of the frame.
func tintPixels(im image.Image, y0, y1 int) int {
	b := im.Bounds()
	y0 = max(0, min(y0, b.Max.Y))
	y1 = max(y0, min(y1, b.Max.Y))
	n := 0
	for y := y0; y < y1; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := im.At(x, y).RGBA()
			r8, g8, b8 := r>>8, g>>8, bl>>8
			if b8 > g8+6 && b8 > 150 && r8 > 120 && r8 < 240 && b8 < 250 {
				n++
			}
		}
	}
	return n
}

// Clicking 朗读跟随 while a lesson is playing must not make the highlight
// frame around the current sentence disappear, and turning it back on must
// bring the word wash back on the same row.
func TestListenFollowToggleKeepsHighlightFrame(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.appearance = "sketch"
	a.Prog.Settings.Appearance = "sketch"
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Secs: 10}}
	a.listenOnlineLoaded = true
	a.listenLines = []listening.Line{
		{At: 0, Text: "First line here."},
		{At: 2 * time.Second, Text: "Second line here."},
	}
	a.listenDuration = 6 * time.Second
	a.listenPos = 2500 * time.Millisecond
	a.listenText = listenTextEnglish
	a.listenTextShown = listenTextEnglish
	a.listenWordsOpen = false
	a.Prog.Settings.ListenFollow = true
	a.Prog.Settings.ListenLevels = true
	a.Prog.Settings.ListenLookup = false
	tt.SetSize(1180, 1000)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.listenHiH <= 0 {
		t.Fatal("no highlight frame before toggling")
	}
	h, y := a.listenHiH, a.listenHiY
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.ListenFollow {
		t.Fatal("click did not turn 朗读跟随 off")
	}
	if a.listenHiH <= 0 || absf(a.listenHiH-h) > 1.5 || absf(a.listenHiY-y) > 1.5 {
		t.Fatalf("highlight frame changed on toggle: %.1f/%.1f -> %.1f/%.1f",
			h, y, a.listenHiH, a.listenHiY)
	}
	if !tt.HasText("Second") {
		t.Fatal("sentence disappeared after toggling follow")
	}
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随 again: %v", err)
	}
	tt.Frame()
	if !a.Prog.Settings.ListenFollow {
		t.Fatal("second click did not turn 朗读跟随 back on")
	}
	if a.listenHiH <= 0 || absf(a.listenHiH-h) > 1.5 || absf(a.listenHiY-y) > 1.5 {
		t.Fatalf("highlight frame moved after re-enabling: %.1f/%.1f -> %.1f/%.1f",
			h, y, a.listenHiH, a.listenHiY)
	}
}

// 全部文章 obeys the 朗读跟随 toggle: plain while it is off, washing the
// words as the recording reaches them once it is turned on, and plain again
// when it is turned back off.
func TestListenFullArticleRespectsFollowToggle(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Secs: 10}}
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
	a.Prog.Settings.ListenFollow = false
	a.Prog.Settings.ListenLookup = false
	tt.SetSize(1180, 1000)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("全部文章") || !tt.HasText("Second") {
		t.Fatal("full article view is missing its text")
	}
	r, ok := tt.Find("Second")
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("word not found in full article: %+v ok=%v", r, ok)
	}
	y0, y1 := int(r.Y-r.H), int(r.Y+2*r.H)
	wordTint := func() int {
		im := tt.Image()
		x0, x1 := max(0, int(r.X-2)), int(r.X+r.W+2)
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1 && x < im.Bounds().Max.X; x++ {
				rr, g, bl, _ := im.At(x, y).RGBA()
				r8, g8, b8 := rr>>8, g>>8, bl>>8
				if b8 > g8+6 && b8 > 150 && r8 > 120 && r8 < 240 && b8 < 250 {
					n++
				}
			}
		}
		return n
	}
	// With the toggle off, the word at the playhead must carry no follow wash.
	if n := wordTint(); n > 0 {
		t.Fatalf("full article followed with the toggle off (tint=%d)", n)
	}
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随 on: %v", err)
	}
	tt.Frame()
	if !a.Prog.Settings.ListenFollow {
		t.Fatal("click did not turn 朗读跟随 on")
	}
	// The wash fades in and out over the crossfade rather than snapping.
	tint := wordTint()
	for i := 0; i < 10 && tint == 0; i++ {
		tt.Advance(70 * time.Millisecond)
		tt.Frame()
		tint = wordTint()
	}
	if tint == 0 {
		t.Fatalf("full article did not follow after toggling on (tint=%d)", tint)
	}
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随 off: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.ListenFollow {
		t.Fatal("second click did not turn 朗读跟随 off")
	}
	tint = wordTint()
	for i := 0; i < 10 && tint > 0; i++ {
		tt.Advance(70 * time.Millisecond)
		tt.Frame()
		tint = wordTint()
	}
	if tint > 0 {
		t.Fatalf("full article still followed after toggling off (tint=%d)", tint)
	}
}

// On the reading page, toggling 朗读跟随 during playback keeps the
// word-by-word wash on the word the recording is saying.
func TestReadingFollowToggleDuringPlaybackKeepsWash(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.appearance = "sketch"
	a.Prog.Settings.Appearance = "sketch"
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea. Behind the block there is a yard.",
	})
	env := synthEnv(6, [2]float64{0.1, 1.2}, [2]float64{1.8, 3.1}, [2]float64{3.7, 5.9})
	sents := speecher.SplitSentences(a.readLesson.Body)
	tl := buildFollowTimeline(sents, env, 6*time.Second)
	if tl == nil {
		t.Fatal("no timeline")
	}
	a.readFollowTL = tl
	a.readAudioDur = 6 * time.Second
	a.readAudioPos = 2400 * time.Millisecond
	a.Prog.Settings.ListenFollow = false
	a.Prog.Settings.ListenLookup = false
	tt.SetSize(1180, 1000)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随: %v", err)
	}
	tt.Frame()
	if !a.Prog.Settings.ListenFollow {
		t.Fatal("click did not turn reading follow on")
	}
	r, ok := tt.Find("block")
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("word not found in reading passage: %+v ok=%v", r, ok)
	}
	y0, y1 := int(r.Y-2*r.H), int(r.Y+3*r.H)
	if n := tintPixels(tt.Image(), y0, y1); n == 0 {
		t.Fatalf("reading follow wash missing after toggling on (tint=%d)", n)
	}
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随 off: %v", err)
	}
	tt.Frame()
	if err := tt.Click("朗读跟随"); err != nil {
		t.Fatalf("click 朗读跟随 on again: %v", err)
	}
	tt.Frame()
	if n := tintPixels(tt.Image(), y0, y1); n == 0 {
		t.Fatalf("reading follow wash missing after toggling off and on (tint=%d)", n)
	}
	for _, want := range []string{"Swansea.", "yard."} {
		if !tt.HasText(want) {
			t.Fatalf("passage word %q disappeared after toggling", want)
		}
	}
}

// In 全部文章, hovering a word always shows the same theme-coloured block the
// reading passage shows, whether or not 朗读跟随 is on, and the hand cursor
// without opening the card.
func TestListenFullArticleHoverShowsAccentBlock(t *testing.T) {
	setExtraCache(t)
	// The page entrance moves the article for a moment on the wall clock,
	// which would leave the pointer on where the word used to be.
	wasStill := design.Still()
	design.SetStill(true)
	defer design.SetStill(wasStill)
	for _, follow := range []bool{false, true} {
		a, tt := newTestApp(t)
		a.screen = ScreenListening
		a.listenView = 2
		a.listenBook = listenBookOnline
		a.listenLesson = 0
		a.listenLoading = false
		a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Secs: 10}}
		a.listenOnlineLoaded = true
		a.listenLines = []listening.Line{
			{At: 0, Text: "First line here."},
			{At: 2 * time.Second, Text: "Second line here."},
		}
		a.listenDuration = 6 * time.Second
		// Before the second line is reached, so with 朗读跟随 on it is not
		// yet lit and only the hover can tint it.
		a.listenPos = 500 * time.Millisecond
		a.listenText = listenTextAll
		a.listenTextShown = listenTextAll
		a.Prog.Settings.Accent = "klein"
		a.Prog.Settings.ListenFollow = follow
		a.Prog.Settings.ListenLookup = true
		tt.SetSize(1180, 1000)
		tt.Frame()
		r, ok := tt.Find("Second")
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("word not found: %+v", r)
		}
		x0, x1 := max(0, int(r.X-6)), int(r.X+r.W+6)
		y0, y1 := max(0, int(r.Y-6)), int(r.Y+r.H+6)
		accentPixels := func() int {
			im := tt.Image()
			b := im.Bounds()
			n := 0
			for y := y0; y < min(y1, b.Max.Y); y++ {
				for x := x0; x < min(x1, b.Max.X); x++ {
					rr, g, bl, _ := im.At(x, y).RGBA()
					r8, g8, b8 := rr>>8, g>>8, bl>>8
					if b8 > r8+12 && b8 > g8+6 && b8 > 40 {
						n++
					}
				}
			}
			return n
		}
		if n := accentPixels(); n > 0 {
			t.Fatalf("follow=%v: word tinted before hovering (n=%d)", follow, n)
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		n := accentPixels()
		for i := 0; i < 10 && n == 0; i++ {
			tt.Advance(80 * time.Millisecond)
			tt.Frame()
			n = accentPixels()
		}
		if n == 0 {
			t.Fatalf("follow=%v: hovering the word showed no accent block", follow)
		}
		if a.lookupOn {
			t.Fatalf("follow=%v: hover opened the lookup card before a click", follow)
		}
	}
}

// Clicking 生词面板 must not take keyboard focus: Space on the player stays
// play/pause instead of pressing the panel button again.
func TestSpaceAfterWordsPanelClickDoesNotTogglePanel(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenListening
	a.listenView = 2
	a.listenBook = listenBookOnline
	a.listenLesson = 0
	a.listenLoading = false
	a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Secs: 10}}
	a.listenOnlineLoaded = true
	a.listenLines = []listening.Line{{At: 0, Text: "A sentence here."}}
	a.listenDuration = 6 * time.Second
	a.listenPos = 500 * time.Millisecond
	a.listenText = listenTextEnglish
	a.listenTextShown = listenTextEnglish
	a.listenWordsOpen = false
	a.listenWordsInit = true
	a.Prog.Settings.ListenLevels = true
	a.Prog.Settings.ListenLookup = true
	a.Prog.Settings.ListenFollow = true
	tt.SetSize(1180, 1000)
	tt.Frame()
	if err := tt.Click("生词面板"); err != nil {
		t.Fatalf("click 生词面板: %v", err)
	}
	tt.Frame()
	if !a.listenWordsOpen {
		t.Fatal("clicking 生词面板 did not open the panel")
	}
	if tt.Focused("生词面板") {
		t.Fatal("clicking 生词面板 left keyboard focus on the button")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.listenWordsOpen {
		t.Fatal("Space pressed the words panel button again instead of staying on playback control")
	}
}

// 全部文章 must sit at the reading passage's tight word spacing whether or
// not 朗读跟随 is on: the highlight block is there when needed, not as an
// airy gap between every pair of words.
func TestListenFullArticleWordSpacingTight(t *testing.T) {
	setExtraCache(t)
	for _, follow := range []bool{false, true} {
		a, tt := newTestApp(t)
		a.screen = ScreenListening
		a.listenView = 2
		a.listenBook = listenBookOnline
		a.listenLesson = 0
		a.listenLoading = false
		a.listenOnline = []speecher.ListeningLesson{{Slug: "clip", Level: "a1", Title: "Clip", Secs: 10}}
		a.listenOnlineLoaded = true
		a.listenLines = []listening.Line{{At: 0, Text: "Alpha bravo charlie delta."}}
		a.listenDuration = 6 * time.Second
		a.listenPos = 1200 * time.Millisecond
		a.listenText = listenTextAll
		a.listenTextShown = listenTextAll
		a.Prog.Settings.ListenFollow = follow
		tt.SetSize(1180, 1000)
		tt.Frame()
		r1, ok1 := tt.Find("Alpha")
		r2, ok2 := tt.Find("bravo")
		if !ok1 || !ok2 {
			t.Fatalf("follow=%v: words not found", follow)
		}
		gap := r2.X - (r1.X + r1.W)
		if gap > 6 {
			t.Fatalf("follow=%v: gap between words is %.1fpx, want the reading passage's tight ~4.8px", follow, gap)
		}
	}
}
