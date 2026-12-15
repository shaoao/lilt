package views

import (
	"testing"
	"time"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// TestConfettiRollsFreshEachRound pins the paper scraps of the settlement:
// the same seed always rolls the same toss, a different seed rolls a
// different one, and the pile is irregular by construction — triangles,
// torn quads and curled ribbons mixed, with a spread of sizes, colours,
// spin and launch delays rather than a tidy repeated pattern.
func TestConfettiRollsFreshEachRound(t *testing.T) {
	a := rollConfetti(42, confettiCount)
	b := rollConfetti(42, confettiCount)
	if len(a) != confettiCount {
		t.Fatalf("rolled %d scraps, want %d", len(a), confettiCount)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("scrap %d differs between two rolls of the same seed", i)
		}
	}
	c := rollConfetti(43, confettiCount)
	same := 0
	for i := range a {
		if a[i] == c[i] {
			same++
		}
	}
	if same > 1 {
		t.Errorf("%d of %d scraps repeated across two seeds", same, len(a))
	}

	pile := rollConfetti(7, 200)
	kinds := map[int]int{}
	colors := map[int]int{}
	minSize, maxSize := float32(1<<30), float32(0)
	minDelay, maxDelay := float32(1<<30), float32(0)
	var moving int
	for _, p := range pile {
		if p.n < 3 || p.n > 6 {
			t.Fatalf("scrap has %d corners, want 3..6", p.n)
		}
		kinds[p.n]++
		colors[p.color]++
		if p.size < minSize {
			minSize = p.size
		}
		if p.size > maxSize {
			maxSize = p.size
		}
		if p.delay < minDelay {
			minDelay = p.delay
		}
		if p.delay > maxDelay {
			maxDelay = p.delay
		}
		if p.spin != 0 || p.tumbleRate != 0 || p.vx != 0 || p.vy >= 0 {
			moving++
		}
		for j := 0; j < p.n; j++ {
			x, y := p.pts[j][0], p.pts[j][1]
			if x*x+y*y > 2.2 {
				t.Fatalf("scrap corner %d sits at (%.2f, %.2f), outside the unit outline", j, x, y)
			}
		}
	}
	if len(kinds) < 3 {
		t.Errorf("only %d corner counts in the pile: %v", len(kinds), kinds)
	}
	if kinds[6] == 0 || kinds[3] == 0 || kinds[4]+kinds[5] == 0 {
		t.Errorf("scrap shapes are not mixed: %v", kinds)
	}
	if len(colors) < 5 {
		t.Errorf("pile draws from only %d colours: %v", len(colors), colors)
	}
	if maxSize-minSize < 4 {
		t.Errorf("sizes run %.1f..%.1f, want a wider spread", minSize, maxSize)
	}
	if maxDelay-minDelay < 0.04 {
		t.Errorf("delays run %.3f..%.3f, want a ragged launch", minDelay, maxDelay)
	}
	if moving != len(pile) {
		t.Errorf("%d scraps are not moving", len(pile)-moving)
	}
}

// TestTypingSettlementRollsFreshTossAndPaints checks the live path: each
// settlement tosses a new pile, and the result page with a recent toss
// draws its scraps (not only the cards around them) without a panic.
func TestTypingSettlementRollsFreshTossAndPaints(t *testing.T) {
	still := design.Still()
	design.SetStill(false)
	defer design.SetStill(still)

	a, tt := newTestApp(t)
	a.appearance = "sketch"

	a.typingResultRun = 1
	a.tossConfetti()
	if len(a.burstPieces) != confettiCount {
		t.Fatalf("settlement rolled %d scraps, want %d", len(a.burstPieces), confettiCount)
	}
	// The pile is exactly the roll of the recorded seed.
	a.typingResultRun = 2
	a.tossConfetti()
	roll := rollConfetti(a.burstSeed, confettiCount)
	for i := range a.burstPieces {
		if a.burstPieces[i] != roll[i] {
			t.Fatalf("scrap %d is not from the roll of burstSeed", i)
		}
	}
	seedA, firstA := a.burstSeed, a.burstPieces[0]
	a.typingResultRun = 3
	a.tossConfetti()
	if a.burstSeed == seedA && a.burstPieces[0] == firstA {
		t.Error("successive settlements produced the same toss")
	}

	a.screen = ScreenTyping
	a.typingView = 2
	a.typingResultAt = time.Now()
	tt.Frame()
	if len(tt.Texts()) == 0 {
		t.Fatal("typing result drew no text in the sketch theme")
	}
	// Advance past the burst: the next frame must drop it cleanly.
	a.typingResultAt = time.Now().Add(-confettiDur - 10*time.Millisecond)
	tt.Frame()
}

// TestStudyNotesSwitchGatesTheRichCard checks the settings switch for the
// extra learning card: it is on by default, the settings page names it, the
// first-meeting card shows its rows when on and none of them when off, and
// the verdict's one-line insight follows the same switch.
func TestStudyNotesSwitchGatesTheRichCard(t *testing.T) {
	a, tt := newTestApp(t)
	if !a.Prog.Settings.StudyNotesOn() {
		t.Fatal("study notes should start on")
	}
	a.appearance = "sketch"
	a.screen = ScreenSettings
	tt.Frame()
	if !tt.HasText("学习卡") {
		t.Error("settings has no study-card switch")
	}

	labels := []string{"音节", "拆解", "同根", "形近", "短语"}
	hasNoteLabel := func() bool {
		for _, l := range labels {
			if tt.HasText(l) {
				return true
			}
		}
		return false
	}

	// Find an introduction whose word carries something to note.
	found := false
	for _, l := range domain.LessonsIn(domain.BookIntro) {
		a.startLesson(l.ID)
		ex, ok := a.sess.Current()
		if !ok || ex.Kind != domain.KindIntro || ex.WordID == "" {
			a.endRun()
			continue
		}
		st := domain.StudyOf(domain.MustWord(ex.WordID))
		if len(st.Syllables) <= 1 && len(st.Parts) < 2 && len(st.Family) == 0 &&
			len(st.Similar) == 0 && len(st.Phrases) == 0 {
			a.endRun()
			continue
		}
		found = true
		tt.Frame()
		if !hasNoteLabel() {
			t.Errorf("intro card for %s shows no study notes while the switch is on", ex.WordID)
		}

		off := false
		a.Prog.Settings.StudyNotes = &off
		tt.Frame()
		if hasNoteLabel() {
			t.Errorf("intro card for %s still shows study notes after the switch is off", ex.WordID)
		}

		on := true
		a.Prog.Settings.StudyNotes = &on
		a.endRun()
		break
	}
	if !found {
		t.Skip("no opening-book introduction carries study notes")
	}

	// The verdict insight is gated by the same setting.
	var ex domain.Exercise
	found = false
	for _, l := range domain.AllLessons() {
		for _, w := range l.Words {
			cand := domain.Exercise{Kind: domain.KindChooseZH, WordID: w}
			if verdictInsight(cand, true) != "" {
				ex, found = cand, true
				break
			}
		}
		if found {
			break
		}
	}
	if found {
		if verdictInsight(ex, false) != "" {
			t.Error("verdict insight is shown even with the study-card switch off")
		}
	}
}

// TestSketchThemeRendersAndControlsWork builds every page in the hand-drawn
// theme by day and at night, then opens the overlays that add chrome of
// their own: the lookup window, the typing shelf, the share card, the exit
// sheet, a lesson verdict and the result page with its paper burst. It also
// checks the 手绘 choice in settings writes back to the record and that a
// click still lands through the paper backdrop.
func TestSketchThemeRendersAndControlsWork(t *testing.T) {
	a, tt := newTestApp(t)
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		a.appearance = "sketch"
		if tk := design.Sketch(); !tk.Sketch {
			t.Fatal("sketch palette reports Sketch=false")
		}
		for _, s := range []Screen{ScreenHome, ScreenReview, ScreenStats, ScreenProfile,
			ScreenSettings, ScreenUnit, ScreenBooks, ScreenDict, ScreenWords,
			ScreenLab, ScreenListening} {
			switch s {
			case ScreenUnit:
				a.DebugShow("unit")
			case ScreenDict:
				a.openDict(domain.Dicts()[0].ID)
			default:
				a.screen = s
			}
			tt.Frame()
			if len(tt.Texts()) == 0 {
				t.Fatalf("screen %d in sketch theme (dark=%v) drew no text", s, dark)
			}
		}

		// Typing round and its result.
		a.DebugShow("typing-round")
		tt.Frame()
		a.screen = ScreenTyping
		a.typingView = 2
		a.typingResultAt = time.Now()
		a.typingResultRun++
		a.tossConfetti()
		tt.Frame()
		if !tt.HasText("这一组打完了") {
			t.Errorf("typing result missing its title in sketch theme (dark=%v)", dark)
		}
		a.DebugTicket()
		tt.Frame()
		a.typingCardOpen = false
		a.endRun()
	}

	// The lookup window, with local hits only (no network).
	a.appearance = "sketch"
	a.screen = ScreenHome
	a.openFind()
	a.findQuery = "fragile"
	a.refreshFind()
	tt.Frame()
	if !tt.HasText("查词") || len(a.findHits) == 0 {
		t.Fatal("lookup window did not render its local answer in the sketch theme")
	}
	a.closeFind()

	// The typing book shelf sheet.
	a.DebugTypingBooks()
	tt.Frame()
	if len(tt.Texts()) == 0 {
		t.Fatal("typing book sheet drew no text in the sketch theme")
	}

	// Exit confirmation over a running lesson.
	a.startLesson(lessonAt(t, 0).ID)
	a.DebugExitAsk()
	tt.Frame()
	a.exitAsk = false
	a.endRun()

	// A verdict band after a right answer.
	a.startLesson(lessonAt(t, 1).ID)
	a.DebugExercise("choose-zh")
	if a.sess != nil {
		if ex, ok := a.sess.Current(); ok && ex.Kind == domain.KindChooseZH {
			a.DebugAnswer(true)
			tt.Frame()
		}
		a.endRun()
	}

	// The 手绘 appearance choice writes back, and a click lands through the
	// paper backdrop.
	a.appearance = "light"
	a.screen = ScreenSettings
	tt.Frame()
	if err := tt.Click("手绘"); err != nil {
		t.Fatalf("click 手绘: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "sketch" {
		t.Errorf("appearance %q after choosing 手绘", a.Prog.Settings.Appearance)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click 浅色 under the sketch backdrop: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "light" {
		t.Errorf("appearance %q after clicking 浅色 under the sketch backdrop", a.Prog.Settings.Appearance)
	}
}
