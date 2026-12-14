package views

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/online"
	"lilt/internal/speech"
)

// The views are checked the way a person would use them: builds of the
// whole window, in both appearances, with clicks landing where the text is.
// These tests cannot say whether it looks good; they can say it draws at
// all, on every screen, for every kind of question, without a nil in the
// wrong place.

func newTestApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	now := time.Now()
	prog := domain.NewProgress(now)
	sp := speech.New()
	sp.SetMuted(true)
	path := filepath.Join(t.TempDir(), "progress.json")
	a := New(prog, path, nil, sp)
	tt := ui.NewTester(a.View, 1180, 820)
	tt.Frame()
	return a, tt
}

// lessonAt is the i-th lesson of the opening book, looked up rather than
// written down: the shelf is data, and a test that hardcodes a lesson id goes
// stale the moment the shelf is rebuilt.
func lessonAt(t *testing.T, i int) domain.Lesson {
	t.Helper()
	ls := domain.LessonsIn(domain.BookIntro)
	if i >= len(ls) {
		t.Fatalf("the opening book has %d lessons, wanted #%d", len(ls), i)
	}
	return ls[i]
}

// TestScreensRender builds every page in both appearances.
func TestScreensRender(t *testing.T) {
	a, tt := newTestApp(t)
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		for _, s := range []Screen{ScreenHome, ScreenReview, ScreenStats, ScreenProfile,
			ScreenSettings, ScreenUnit, ScreenBooks, ScreenDict, ScreenWords} {
			switch s {
			case ScreenUnit:
				// A unit page needs a unit to be about.
				a.DebugShow("unit")
			case ScreenDict:
				// So does a book's page.
				a.openDict(domain.Dicts()[0].ID)
			default:
				a.screen = s
			}
			tt.Frame()
			if len(tt.Texts()) == 0 {
				t.Fatalf("screen %d in dark=%v drew no text", s, dark)
			}
		}
	}
}

// TestHomeHasItsPieces checks the path actually shows the course.
func TestHomeHasItsPieces(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenHome
	tt.Frame()
	for _, want := range []string{"继续学习", "学习路径", domain.Units[0].Title} {
		if !tt.HasText(want) {
			t.Errorf("home is missing %q", want)
		}
	}
}

// TestLessonRunsThroughEveryExercise plays a whole lesson with right
// answers, building a frame for each state, including the verdict, and
// checks the run reaches its result screen.
func TestLessonRunsThroughEveryExercise(t *testing.T) {
	a, tt := newTestApp(t)
	l := lessonAt(t, 0)
	a.startLesson(l.ID)

	seen := map[domain.Kind]bool{}
	for guard := 0; a.sess != nil && guard < 400; guard++ {
		s := a.sess
		ex, ok := s.Current()
		if !ok {
			t.Fatalf("no question at %d of %d", s.At, len(s.Queue))
		}
		seen[ex.Kind] = true
		tt.Frame()

		switch ex.Kind {
		case domain.KindIntro:
			s.Skip(tt.Now())
		case domain.KindTypeEN:
			s.Typed = ex.AnswerText
			a.submit()
			tt.Frame()
			a.advance()
		case domain.KindBuild:
			s.Built = nil
			for _, want := range ex.Solution {
				for j, tok := range ex.Tokens {
					if tok == want && !s.Appended(j) {
						s.ToggleToken(j)
						break
					}
				}
			}
			a.submit()
			tt.Frame()
			a.advance()
		case domain.KindMatch:
			s.SolveMatch()
			tt.Frame()
			a.checkMatch()
			tt.Frame()
			a.advance()
		default:
			s.Pick(ex.Answer)
			a.submit()
			tt.Frame()
			a.advance()
		}
		tt.Advance(400 * time.Millisecond)
	}
	if a.sess != nil {
		t.Fatalf("the lesson did not finish: at %d of %d", a.sess.At, a.sess.Total)
	}
	if a.result == nil {
		t.Fatal("no result after the lesson")
	}
	tt.Frame()
	for _, k := range []domain.Kind{
		domain.KindIntro, domain.KindMatch, domain.KindTypeEN,
		domain.KindBuild, domain.KindSentenceZH,
	} {
		if !seen[k] {
			t.Errorf("the lesson never asked a %v", k)
		}
	}
	if a.result.Accuracy != 1 {
		t.Errorf("accuracy %v on a run of right answers", a.result.Accuracy)
	}
}

// TestWrongAnswersShowAVerdict checks the feedback band appears, and that
// the miss lengthens the run.
func TestWrongAnswersShowAVerdict(t *testing.T) {
	a, tt := newTestApp(t)
	l := lessonAt(t, 1)
	a.startLesson(l.ID)

	for {
		ex, ok := a.sess.Current()
		if !ok {
			t.Fatal("no question")
		}
		if ex.Kind == domain.KindIntro {
			a.sess.Skip(tt.Now())
			continue
		}
		if len(ex.Options) < 2 {
			a.sess.Skip(tt.Now())
			continue
		}
		before := a.sess.Total
		a.sess.Pick((ex.Answer + 1) % len(ex.Options))
		a.submit()
		tt.Frame()
		if !tt.HasText("正确答案") {
			t.Error("no verdict after a wrong answer")
		}
		// The verdict carries the way on and the word's leading meaning,
		// not three correction links: a verdict is something to read and
		// then leave, not a second question.
		if !tt.HasText("继续") {
			t.Error("the verdict offers no way on")
		}
		if tt.HasText("太简单") || tt.HasText("太难") || tt.HasText("报错") {
			t.Error("the verdict still offers the removed corrections")
		}
		if a.sess.Total != before+1 {
			t.Errorf("total %d after a miss, want %d", a.sess.Total, before+1)
		}
		break
	}
}

// TestBuildExerciseRenders builds the sentence exercise on its own, which
// is the one with the most moving parts.
func TestBuildExerciseRenders(t *testing.T) {
	a, tt := newTestApp(t)
	now := tt.Now()

	// Make the words well enough known that the plan asks for production.
	for _, id := range []string{"hello", "hi", "bye", "thanks", "sorry"} {
		c := domain.NewCard()
		for i := 0; i < 4; i++ {
			c, _ = c.Review(domain.Good, now.Add(time.Duration(i)*24*time.Hour))
		}
		a.Prog.Cards[id] = c
	}
	a.Prog.Touch()
	l := lessonAt(t, 0)
	a.startLesson(l.ID)
	tt.Frame()

	found := false
	for i := 0; i < 30 && a.sess != nil; i++ {
		ex, ok := a.sess.Current()
		if !ok {
			break
		}
		if ex.Kind == domain.KindBuild {
			found = true
			a.sess.ToggleToken(0)
			tt.Frame()
			if s := a.sess.BuiltSentence(); s == "" {
				t.Error("a piece was placed but the line stayed empty")
			}
			break
		}
		switch ex.Kind {
		case domain.KindIntro:
			a.sess.Skip(tt.Now())
		case domain.KindTypeEN:
			a.sess.Typed = ex.AnswerText
			a.submit()
			a.advance()
		default:
			if len(ex.Options) > 0 {
				a.sess.Pick(ex.Answer)
				a.submit()
				a.advance()
			} else {
				a.sess.Skip(tt.Now())
			}
		}
	}
	if !found {
		t.Skip("this run did not reach a build exercise")
	}
}

// TestSettingsControlsWork turns the look over and moves the rate, which is
// the only place a control writes straight back into the app.
func TestSettingsControlsWork(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenSettings
	tt.Frame()

	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click dark: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "dark" {
		t.Errorf("appearance %q after choosing dark", a.Prog.Settings.Appearance)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click light: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "light" {
		t.Errorf("appearance %q after choosing light", a.Prog.Settings.Appearance)
	}
	if err := tt.Click("圣诞"); err != nil {
		t.Fatalf("click christmas: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "christmas" {
		t.Errorf("appearance %q after choosing christmas", a.Prog.Settings.Appearance)
	}
	if !tt.HasText("卡片自动轮播") {
		t.Error("settings has no card-carousel switch")
	}
}

// TestChristmasThemeRenders builds the pages that carry the most chrome in
// the festival look, by day and at night. The theme adds two absolute
// layers, so this is the test that catches a nil or a bad geometry in the
// decoration before a learner does.
func TestChristmasThemeRenders(t *testing.T) {
	a, tt := newTestApp(t)
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		a.appearance = "christmas"
		for _, s := range []Screen{ScreenHome, ScreenSettings, ScreenTyping,
			ScreenReview, ScreenStats, ScreenBooks} {
			a.screen = s
			tt.Frame()
			if len(tt.Texts()) == 0 {
				t.Fatalf("screen %d in the christmas theme (dark=%v) drew no text", s, dark)
			}
		}
	}

	// The snow is drawn over the whole window; a click must still reach the
	// control beneath it.
	a.appearance = "christmas"
	a.screen = ScreenSettings
	tt.Frame()
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("click through the festival layer: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Appearance != "light" {
		t.Errorf("appearance %q after clicking under the snow", a.Prog.Settings.Appearance)
	}
}

// TestReviewPageWithNothingDue is the empty state, which must still show
// the way on rather than a dead end. It says two different things: one to a
// learner who has never learned a word, one to a learner whose queue is
// simply resting.
func TestReviewPageWithNothingDue(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenReview
	tt.Frame()
	if !tt.HasText("还没有要复习的词") {
		t.Error("the empty review page does not tell a first-timer what it is")
	}

	// One word learned: the page becomes the resting queue, not the empty
	// one, and says so.
	c := a.Prog.Card("hello")
	c, _ = c.Review(domain.Good, time.Now())
	a.Prog.Cards["hello"] = c
	a.Prog.Touch()
	tt.Frame()
	if !tt.HasText("今天没有到期的词") {
		t.Error("the empty review page does not tell a learner their queue is resting")
	}
	if err := tt.Click("去学习"); err != nil {
		t.Fatalf("click go-study: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenHome {
		t.Error("the empty review page did not lead home")
	}
}

// TestProgressSurvivesARestart writes and reads the record back.
func TestProgressSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "progress.json")
	now := time.Now()

	p := domain.NewProgress(now)
	p.RecordAnswer(domain.Answer{WordID: "water", Rating: domain.Good, Correct: true, FirstTry: true, At: now}, now)
	p.CompleteDay(now)
	p.XP += 40
	if err := p.Save(path); err != nil {
		t.Fatalf("save: %v", err)
	}

	back, err := domain.Load(path, now)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if back.XP != p.XP {
		t.Errorf("xp %d after a round trip, want %d", back.XP, p.XP)
	}
	if back.Card("water").State == domain.StateNew {
		t.Error("the answer did not survive the round trip")
	}
	if back.Streak != 1 {
		t.Errorf("streak %d after a round trip, want 1", back.Streak)
	}
}

// TestClosingALessonComesHomeSafely clicks the way out of a run. The button
// sits in the middle of the lesson's own frame, so ending the run there used
// to leave the rest of the frame drawing from a session that was already
// gone.
func TestClosingALessonComesHomeSafely(t *testing.T) {
	a, tt := newTestApp(t)
	l := lessonAt(t, 0)
	a.startLesson(l.ID)
	a.sess.Correct = 3 // enough answered for the pause to be worth showing
	tt.Frame()
	if a.sess == nil {
		t.Fatal("the lesson did not start")
	}

	if err := tt.Click("关闭课时"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	tt.Frame()
	if a.sess == nil {
		t.Fatal("the lesson ended without asking")
	}
	if err := tt.Click("退出本课"); err != nil {
		t.Fatalf("confirm exit: %v", err)
	}
	// The frame that caught the click still draws the lesson; it then
	// contracts away before the session ends.
	tt.Frame()
	time.Sleep(300 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if a.sess != nil {
		t.Fatal("the lesson did not end")
	}
	// And the window keeps drawing afterwards.
	tt.Frame()
	tt.Frame()
	if !tt.HasText("继续学习") {
		t.Error("closing a lesson did not come back to the path")
	}
}

// TestClosingAReviewDrawsThePageBeneath is the white screen a learner saw on
// the way out of a review: the contraction ended on a frame that only cleared
// the session, and nothing drew the page underneath until the next event, so
// the window sat on a blank background with the lesson shrunk to nothing.
func TestClosingAReviewDrawsThePageBeneath(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	for _, id := range []string{"water", "house"} {
		c := a.Prog.Card(id)
		c, _ = c.Review(domain.Good, now.AddDate(0, 0, -2))
		a.Prog.Cards[id] = c
	}
	a.Prog.Touch()

	a.screen = ScreenWords
	tt.Frame()
	a.startReview()
	tt.Frame()
	if a.sess == nil {
		t.Fatal("the review did not start")
	}

	// Nothing has been answered, so the cross closes the run at once.
	if err := tt.Click("关闭课时"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	tt.Frame()
	if a.exiting != true {
		t.Fatal("the run is not closing")
	}
	time.Sleep(240 * time.Millisecond)
	// One frame, and only one: this is the frame the window used to be left
	// on, and it has to carry the page beneath it.
	tt.Frame()
	if a.sess != nil {
		t.Fatal("the run did not end")
	}
	if !tt.HasText("学过的词") {
		t.Error("the frame that ends a review does not draw the page beneath it")
	}
	if a.screen != ScreenWords {
		t.Errorf("came out on %v, wanted the words page the review began on", a.screen)
	}
}

// TestResultBackToPathIsSafe clicks the quiet way out of the result screen.
// The row used to read the result it had just cleared, which took the window
// down the moment anyone went back to the path.
func TestResultBackToPathIsSafe(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("result")
	tt.Frame()
	if err := tt.Click("回到首页"); err != nil {
		t.Fatalf("click back: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.result != nil {
		t.Fatal("the result is still showing")
	}
	if !tt.HasText("学习路径") {
		t.Error("going back did not land on the path")
	}
}

// TestCompletedBoardHoldsBeforeJudging checks the matching board is not
// judged on the frame its last pair lands: the four pairs have to be visible
// as green before the lesson moves on.
func TestCompletedBoardHoldsBeforeJudging(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	a.DebugExercise("match")
	tt.Frame()
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindMatch {
		t.Fatal("not a matching exercise")
	}
	for pair, pr := range ex.Pairs {
		if err := tt.Click(pr.Left); err != nil {
			t.Fatalf("click %q: %v", pr.Left, err)
		}
		tt.Frame()
		if err := tt.Click(pr.Right); err != nil {
			t.Fatalf("click %q: %v", pr.Right, err)
		}
		tt.Frame()
		_ = pair
	}
	if a.sess.Phase != domain.PhaseAnswer {
		t.Fatalf("the board was judged at once: phase %v", a.sess.Phase)
	}
	if !tt.HasText("全部配对") {
		t.Error("a finished board does not say it is finished")
	}
	// Then, a beat later, it is judged.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.sess != nil && a.sess.Phase == domain.PhaseAnswer {
		time.Sleep(40 * time.Millisecond)
		tt.Frame()
	}
	if a.sess == nil || a.sess.Phase != domain.PhaseFeedback {
		t.Error("a finished board was never judged")
	}
}

// TestUnitPageIsTheSecondLevel opens a unit from the path and checks its page
// holds the whole unit: twelve lessons, not a fold in a long list.
func TestUnitPageIsTheSecondLevel(t *testing.T) {
	a, tt := newTestApp(t)
	a.Prog.Settings.Book = domain.BookIntro
	a.screen = ScreenHome
	tt.Frame()
	if !tt.HasText("学习路径") {
		t.Fatal("the path is not showing")
	}
	if err := tt.Click("第 1 单元"); err != nil {
		t.Fatalf("click the first unit: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenUnit {
		t.Fatalf("the unit did not open: screen %d", a.screen)
	}
	u, _ := domain.UnitByIndex(a.unitOpen)
	if len(u.Lessons) < 10 {
		t.Errorf("the unit holds %d lessons, which is not a week", len(u.Lessons))
	}
	if !tt.HasText("第 1 单元") {
		t.Error("the unit page does not say which unit it is")
	}
	// Going back lands on the path again. The arrow in the top bar is the
	// only way back: a second back link inside the page would be two
	// answers to one question.
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click back: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenHome {
		t.Error("going back did not return to the path")
	}
}

// TestChoosingABookChangesThePath checks the choice is real: the path shows
// the units of the chosen book and nothing else.
func TestChoosingABookChangesThePath(t *testing.T) {
	a, tt := newTestApp(t)
	if a.Prog.Settings.Book != domain.BookIntro {
		t.Fatalf("a new learner starts on %q", a.Prog.Settings.Book)
	}
	a.screen = ScreenBooks
	tt.Frame()
	if !tt.HasText("词库") {
		t.Fatal("the shelf is not showing")
	}
	if !tt.HasText("中考核心") {
		t.Error("the exam bands are not offered")
	}
	if err := tt.Click("中考核心"); err != nil {
		t.Fatalf("open a book: %v", err)
	}
	tt.Frame()
	// A row is a door, not a switch: it opens the book's own page, where
	// what the book holds and what it costs in evenings are both visible
	// before anything is committed to.
	if a.screen != ScreenDict || a.dictOpen != "zhongkaohexin" {
		t.Fatalf("the book did not open: screen %d, book %q", a.screen, a.dictOpen)
	}
	if !tt.HasText("中考核心") {
		t.Error("the book's page does not say which book it is")
	}
	if err := tt.Click("开始学这本"); err != nil {
		t.Fatalf("start the book: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Book != "zhongkaohexin" {
		t.Errorf("the book is %q after choosing 中考", a.Prog.Settings.Book)
	}
	if a.screen != ScreenDict {
		t.Error("choosing a book threw the learner out of the shelf")
	}
	// The path now starts in that book's first unit.
	a.screen = ScreenHome
	tt.Frame()
	next, ok := domain.LessonByID(a.Prog.NextLessonID())
	if !ok {
		t.Fatalf("the path offers no lesson: %q", a.Prog.NextLessonID())
	}
	if u, ok := domain.UnitByIndex(next.Unit); !ok || u.Book != "zhongkaohexin" {
		t.Errorf("the path offers lesson %q in unit %d", next.ID, next.Unit)
	}
}

// TestLessonLengthsVary checks lessons are not all the same size: a fixed
// five made every sitting feel like the same sitting.
func TestLessonLengthsVary(t *testing.T) {
	sizes := map[int]bool{}
	for _, l := range domain.AllLessons() {
		sizes[len(l.Words)] = true
	}
	if len(sizes) < 3 {
		t.Errorf("lessons come in %d sizes", len(sizes))
	}
	for size := range sizes {
		if size < 3 || size > 10 {
			t.Errorf("a lesson of %d words is not a sitting", size)
		}
	}
}
func TestProfileShowsTheWork(t *testing.T) {
	a, tt := newTestApp(t)
	a.Prog.Settings.Name = "小主"
	a.Prog.XP = 160 // rank 3, and 0 into it
	a.screen = ScreenProfile
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		tt.Frame()
		for _, want := range []string{"我的", "3 级 · 初上路", "今日目标", "成就"} {
			if !tt.HasText(want) {
				t.Errorf("profile in dark=%v is missing %q", dark, want)
			}
		}
	}
	// The name is an editable field rather than a label, so it is the
	// monogram that proves the page read it.
	if !tt.HasText("小") {
		t.Error("the monogram does not follow the name")
	}
	// A rank just reached has nothing in it yet, so the line promises all
	// of the next rank rather than some of it.
	if !tt.HasText("再用 140 经验升到 4 级") {
		t.Errorf("the way to the next rank reads wrong")
	}
}

// TestProfileBadgesSayHowFarAlong checks a locked badge carries its count,
// because a lock with no number is a wall rather than a next step.
func TestProfileBadgesSayHowFarAlong(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenProfile
	l := lessonAt(t, 0)
	a.Prog.Lessons[l.ID] = domain.LessonRecord{Done: 1, Best: 1, Perfect: true}
	tt.Frame()
	if !tt.HasText("1 / 1") {
		t.Error("the earned badge does not show its count")
	}
	if !tt.HasText("0 / 50") {
		t.Error("a locked badge does not say how far along it is")
	}
	if !tt.HasText("已获得") {
		t.Error("the header does not count what has been earned")
	}
}

// TestResultAnnouncesANewRank is the one moment the screen is allowed to
// interrupt the eye for: a run that crosses a rank boundary. The rank used
// to be read before the run's own experience was banked, so the announcement
// arrived a lesson late and never on the lesson that earned it.
func TestResultAnnouncesANewRank(t *testing.T) {
	a, tt := newTestApp(t)
	// Rank 6 is reached at 700; a finished run pays 20.
	a.DebugResultAt(690)
	if a.result == nil {
		t.Fatal("no result")
	}
	if a.result.PrevLevel != 5 || a.result.Level != 6 {
		t.Fatalf("result reads %d → %d, want 5 → 6", a.result.PrevLevel, a.result.Level)
	}
	tt.Frame()
	if !tt.HasText("升到 6 级 · 渐入佳境") {
		t.Error("a new rank was not announced")
	}
	// Inside the rank, the screen says how far the next one is instead.
	a.DebugResultAt(700)
	if a.result.Level != 6 || a.result.Into != 20 {
		t.Fatalf("result reads rank %d with %d in it", a.result.Level, a.result.Into)
	}
	tt.Frame()
	if tt.HasText("升到 6 级") {
		t.Error("a rank was announced when none was earned")
	}
	if !tt.HasText("6 级 · 240 经验到下一级") {
		t.Error("the way to the next rank is not shown")
	}
}

// TestAMistakeInAMatchingBoardIsNotAFailure covers the reported bug end to
// end: one wrong pairing, then the board cleared, and the band at the bottom
// must read 正确 rather than 再试一次.
func TestAMistakeInAMatchingBoardIsNotAFailure(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	a.DebugExercise("match")
	tt.Frame()

	a.DebugMatchMiss()
	if a.sess.MatchMiss == 0 {
		t.Fatal("the harness did not make a wrong pairing")
	}
	a.DebugMatchAll()

	// The board is held for a beat before it is judged, so the last pair is
	// seen landing; that hold is what these frames are for.
	for i := 0; i < 10; i++ {
		tt.Frame()
		time.Sleep(90 * time.Millisecond)
	}
	if a.sess == nil {
		t.Fatal("the run ended instead of showing a verdict")
	}
	if a.sess.Phase != domain.PhaseFeedback {
		t.Fatalf("the board was not judged: phase %v", a.sess.Phase)
	}
	if !tt.HasText("真棒") {
		t.Error("a cleared board does not read as correct")
	}
	if tt.HasText("正确答案") {
		t.Error("a cleared board still reads as a failure")
	}
	if tt.HasText("已配对") {
		t.Error("the pair counter is back on the board")
	}
}

// TestTheArrowWalksBack checks the top bar's arrow goes to the page before
// this one, and that the path — which has nothing behind it — offers no
// arrow at all.
func TestTheArrowWalksBack(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if len(a.hist) != 0 {
		t.Fatalf("a fresh app has %d pages behind it", len(a.hist))
	}
	if err := tt.Click("第 1 单元"); err != nil {
		t.Fatalf("open a unit: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenUnit {
		t.Fatalf("the unit did not open: screen %d", a.screen)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("press the arrow: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenHome {
		t.Errorf("the arrow went to screen %d, not the path", a.screen)
	}
	if len(a.hist) != 0 {
		t.Errorf("%d pages still behind the path", len(a.hist))
	}
}

// TestTheShelfShowsEveryBookAndItsProgress checks the 词库 page is a real
// shelf: the books are listed, each says what it holds, and progress inside
// one is visible without opening it.
func TestTheShelfShowsEveryBookAndItsProgress(t *testing.T) {
	a, tt := newTestApp(t)
	// Finish a lesson of the opening, so there is progress to show.
	l := lessonAt(t, 0)
	a.Prog.FinishLesson(l.ID, 1, true, time.Now())
	a.screen = ScreenBooks
	// What the current book's card should say, computed rather than
	// written down: the shelf is data and the test should follow it.
	_, total, known := a.Prog.DictProgress(domain.Dicts()[0])
	// The card gives the two numbers their own corners rather than one
	// sentence, so they are read as two facts and not as one long label.
	wantDone := "1 / " + itoa(total) + " 课"
	wantKnown := "已认识 " + itoa(known) + " 词"
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		tt.Frame()
		for _, want := range []string{"词库", "正在学", "起步", "升学", "中考核心", "高考 3500", "GRE 核心"} {
			if !tt.HasText(want) {
				t.Errorf("the shelf in dark=%v is missing %q", dark, want)
			}
		}
		// Progress inside the current book is on the page: the lesson
		// number reached, and how much of the book is already known.
		for _, w := range []string{wantDone, wantKnown} {
			if !tt.HasText(w) {
				t.Errorf("the shelf in dark=%v does not show %q", dark, w)
			}
		}
	}
	// Choosing from the shelf really moves the path.
	if err := tt.Click("四级核心"); err != nil {
		t.Fatalf("open a book: %v", err)
	}
	tt.Frame()
	if a.screen != ScreenDict {
		t.Fatalf("the book opened on screen %d", a.screen)
	}
	if err := tt.Click("开始学这本"); err != nil {
		t.Fatalf("start the book: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Book != "cet4" {
		t.Errorf("the shelf set the book to %q", a.Prog.Settings.Book)
	}
}

// TestTheGoalIsChosenInAmounts checks the daily target can be changed from
// the profile, which is the one number the whole page is about.
func TestTheGoalIsChosenInAmounts(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenProfile
	tt.Frame()
	if a.Prog.Settings.Goal != 20 {
		t.Fatalf("a new learner's goal is %d", a.Prog.Settings.Goal)
	}
	if err := tt.Click("疯狂"); err != nil {
		t.Fatalf("choose a bigger day: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.Goal != 50 {
		t.Errorf("the goal is %d after choosing 疯狂", a.Prog.Settings.Goal)
	}
}

// TestNumberKeysAnswer checks a choice question can be answered with 1-4, so
// a learner can keep both hands on the keyboard and their eyes on the word.
func TestNumberKeysAnswer(t *testing.T) {
	a, tt := newTestApp(t)
	a.startLesson(lessonAt(t, 0).ID)

	// Walk to a question that is answered by picking, skipping the
	// introduction on the way.
	ex, ok := choiceQuestion(t, a, tt)
	if !ok {
		t.Fatal("the lesson never asked a choice question")
	}
	tt.Frame()
	tt.Key(0, ui.Key1)
	tt.Frame()
	if a.sess == nil || a.sess.Phase != domain.PhaseFeedback {
		t.Fatalf("pressing 1 did not answer: phase %v", phaseOf(a))
	}
	// The first option is not always the right one, so the verdict may be
	// either colour; what matters is that the key was the answer and that
	// it was judged against the option it named.
	if a.sess.Picked != 0 {
		t.Errorf("pressing 1 picked option %d", a.sess.Picked)
	}
	if got, want := a.sess.Answers[len(a.sess.Answers)-1].Correct, ex.Options[0].WordID == ex.WordID; got != want {
		t.Errorf("option 1 scored %v, and it is right=%v", got, want)
	}

	// And space takes the verdict away, which is the other half of not
	// reaching for the mouse.
	before := a.sess.At
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.sess != nil && phaseOf(a) == domain.PhaseFeedback {
		t.Error("space did not move past the verdict")
	}
	if a.sess != nil && a.sess.At == before {
		t.Error("space did not advance the question")
	}
}

// TestNumberKeysPairTheBoard checks a matching board can be played from the
// keyboard: numbers 1-4 are the left column, 5-8 the right.
func TestNumberKeysPairTheBoard(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	a.DebugExercise("match")
	if a.sess == nil {
		t.Fatal("the lesson did not start")
	}
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindMatch {
		t.Fatalf("not a matching board: %v", ex.Kind)
	}
	tt.Frame()

	// Pair the first row by keyboard: its word, then the meaning that
	// belongs to it, which is dealt to some other row.
	tt.Key(0, ui.Key1)
	tt.Frame()
	cell := -1
	for k := range ex.Shuffle {
		if domain.PairAt(ex, 1, k) == domain.PairAt(ex, 0, 0) {
			cell = k
		}
	}
	if cell < 0 {
		t.Fatal("the first word has no meaning on the board")
	}
	tt.Key(0, digitKeyFor(cell+5))
	tt.Frame()
	if !a.sess.Matched[0] {
		t.Errorf("pairing by keyboard left pair 0 unmatched (cell %d)", cell)
	}
}

// choiceQuestion walks the running lesson to the first question answered by
// picking one option.
func choiceQuestion(t *testing.T, a *App, tt *ui.Tester) (domain.Exercise, bool) {
	t.Helper()
	for guard := 0; guard < 30; guard++ {
		if a.sess == nil {
			return domain.Exercise{}, false
		}
		ex, ok := a.sess.Current()
		if !ok {
			return domain.Exercise{}, false
		}
		if canPick(ex.Kind) {
			return ex, true
		}
		// A question that is not a tap is answered properly, so the walk
		// reaches the choice question instead of stalling on a spelling or
		// a build.
		switch ex.Kind {
		case domain.KindIntro:
			a.skipIntro()
		case domain.KindTypeEN:
			a.sess.Typed = ex.AnswerText
			a.submit()
			tt.Frame()
			a.advance()
		case domain.KindBuild:
			for _, want := range ex.Solution {
				for j, tok := range ex.Tokens {
					if tok == want && !a.sess.Appended(j) {
						a.sess.ToggleToken(j)
						break
					}
				}
			}
			a.submit()
			tt.Frame()
			a.advance()
		case domain.KindMatch:
			a.sess.SolveMatch()
			// The hold is a beat for the eye; a test has no eye, and
			// waiting it out would make the run depend on wall time.
			a.matchAt = time.Now().Add(-2 * time.Second)
			tt.Frame()
			a.advance()
		default:
			a.sess.Pick(ex.Answer)
			a.submit()
			tt.Frame()
			a.advance()
		}
		tt.Frame()
	}
	return domain.Exercise{}, false
}

// phaseOf is the phase of the running session, or a value that is not a
// phase when there is none.
func phaseOf(a *App) domain.Phase {
	if a.sess == nil {
		return domain.Phase(-1)
	}
	return a.sess.Phase
}

// digitKeyFor maps a number to the key above the letters, for tests that
// press a specific cell of a board.
func digitKeyFor(n int) ui.Key {
	switch n {
	case 1:
		return ui.Key1
	case 2:
		return ui.Key2
	case 3:
		return ui.Key3
	case 4:
		return ui.Key4
	case 5:
		return ui.Key5
	case 6:
		return ui.Key6
	case 7:
		return ui.Key7
	case 8:
		return ui.Key8
	}
	return ui.Key0
}

// TestLockedLessonPointsAtTheJumpTest keeps the lock honest: the lesson
// behind the next one cannot be opened, and tapping it points at the
// placement block rather than explaining the lock in a line of text.
func TestLockedLessonPointsAtTheJumpTest(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugUnit(2)
	tt.Frame()
	if !tt.HasText("跳级测试 · 上一段") {
		t.Fatal("a later unit does not offer its placement test")
	}
	if err := tt.Click("第 13 课"); err != nil {
		t.Fatalf("tap the locked lesson: %v", err)
	}
	tt.Frame()
	if a.sess != nil {
		t.Fatal("a locked lesson started")
	}
	if a.jumpHintAt.IsZero() {
		t.Error("the lock did not point at the placement test")
	}
	if a.note != "" {
		t.Error("the lock fell back to a note")
	}
}

// TestProfileShowsMinutesInMinutes checks the profile never changes unit:
// 180 minutes stays 180 minutes, not three hours and a half.
func TestProfileShowsMinutesInMinutes(t *testing.T) {
	a, tt := newTestApp(t)
	for range 3 {
		a.Prog.AddStudy(60 * time.Minute)
	}
	a.goTo(ScreenProfile)
	tt.Frame()
	if !tt.HasText("180 分钟") {
		t.Error("the profile does not show the minutes")
	}
	if !tt.HasText("累计学习") {
		t.Error("the profile does not label the minutes")
	}
}

// TestJumpTestUnlocksTheUnit plays a placement test through and checks it
// records the earlier lessons as done and offers the unit's first lesson.
func TestJumpTestUnlocksTheUnit(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugUnit(2)
	tt.Frame()
	if err := tt.Click("跳级测试 · 上一段"); err != nil {
		t.Fatalf("start the placement test: %v", err)
	}
	tt.Frame()
	if a.sess == nil || !a.sess.Jump {
		t.Fatal("the placement test did not start")
	}
	a.playThrough()
	if a.result == nil {
		t.Fatal("the placement test produced no result")
	}
	if !a.result.Jump || !a.result.JumpPass {
		t.Fatalf("placement result = %+v", a.result)
	}
	next := a.Prog.NextLessonIn(domain.BookIntro)
	l, ok := domain.LessonByID(next)
	if !ok || l.Unit != 2 {
		t.Errorf("next lesson %q is in unit %d, want 2", next, l.Unit)
	}
	tt.Frame()
	if !tt.HasText("开始 · " + l.Title) {
		t.Errorf("the result does not offer the unlocked lesson %q", l.Title)
	}
}

// TestTheResultOffersTheWordsJustMissed checks the end of a run hands back
// the words that were got wrong, which is the shortest path between a
// mistake and its repair.
func TestTheResultOffersTheWordsJustMissed(t *testing.T) {
	a, tt := newTestApp(t)
	a.startLesson(lessonAt(t, 0).ID)

	// One wrong answer, then right ones to the end.
	missed := false
	for guard := 0; a.sess != nil && guard < 400; guard++ {
		s := a.sess
		ex, ok := s.Current()
		if !ok {
			if s.Phase == domain.PhaseDone {
				// The result takes over on the next frame.
				tt.Frame()
				continue
			}
			t.Fatalf("no question at %d of %d", s.At, s.Total)
		}
		if missed && ex.Kind == domain.KindIntro {
			a.skipIntro()
		} else {
			switch {
			case ex.Kind == domain.KindMatch:
				s.SolveMatch()
				a.checkMatch()
				tt.Advance(600 * time.Millisecond)
				tt.Frame()
			case len(ex.Options) > 1:
				pick := ex.Answer
				if !missed {
					pick = (ex.Answer + 1) % len(ex.Options)
					missed = true
				}
				s.Pick(pick)
				a.submit()
			case ex.Kind == domain.KindTypeEN:
				if !missed {
					s.Typed = "wrong"
					missed = true
				} else {
					s.Typed = ex.AnswerText
				}
				a.submit()
			default:
				a.skipIntro()
			}
		}
		if a.sess != nil && phaseOf(a) == domain.PhaseFeedback {
			tt.Frame()
			a.advance()
		}
		tt.Advance(400 * time.Millisecond)
	}
	if !missed {
		t.Fatal("the run never got a word wrong")
	}
	if a.result == nil {
		t.Fatal("the run did not reach a result")
	}
	if len(a.result.Wrong) == 0 {
		t.Fatal("a run with a miss recorded no wrong words")
	}
	tt.Frame()
	if !tt.HasText("重练 " + itoa(len(a.result.Wrong)) + " 个错词") {
		t.Errorf("the result does not offer the %d words just missed", len(a.result.Wrong))
	}
	// And the streak ladder is there: a goal that outlives this sitting.
	if !tt.HasText("连学 ") {
		t.Error("the result does not show the streak")
	}
}

// TestSentenceWordsShowLookup rests the pointer on a word of a sentence and
// checks the lookup card arrives with the word's own record. The card is the
// one way to look a word up without leaving the sentence it lives in.
func TestSentenceWordsShowLookup(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	a.DebugExercise("sentence")
	tt.Frame()

	// A word of the sentence that the shelf knows, so the card has
	// something to say.
	var found ui.Rect
	var term string
	for _, tok := range []string{"Bye,", "see", "you", "tomorrow."} {
		w, ok := domain.Lookup(strings.ToLower(strings.Trim(tok, ".,!?;:")))
		if !ok || w.IPA == "" {
			continue
		}
		if r, ok := tt.Find(tok); ok {
			found, term = r, w.IPA
			break
		}
	}
	if term == "" {
		t.Skip("no sentence word to hover")
	}
	tt.Move(found.X+found.W/2, found.Y+found.H/2)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(term) {
		t.Errorf("hovering a word did not show its lookup card (want %q)", term)
	}
}

// TestSpaceStillContinuesAfterAClick is the bug that made continuing feel
// broken: clicking an answer gave that tile the keyboard focus, so Space
// pressed it again instead of moving on. The tiles are pointer targets now,
// not buttons, and Space keeps its one meaning.
func TestSpaceContinuesAfterTypedSubmit(t *testing.T) {
	a, tt := newTestApp(t)
	// A one-question review session, so the test is about the key that
	// follows the answer rather than about which lesson happens to have a
	// typed exercise today.
	now := time.Now()
	a.sess = &domain.Session{
		ID:       "t",
		LessonID: "review",
		Title:    "t",
		Review:   true,
		Queue: []domain.Exercise{{
			ID:         "x",
			Kind:       domain.KindTypeEN,
			WordID:     "line",
			Head:       "线",
			AnswerText: "line",
			Say:        "line",
		}},
		Total:   1,
		Started: now,
		ShownAt: now,
		Phase:   domain.PhaseAnswer,
		Picked:  -1,
	}
	tt.Frame()
	a.sess.Typed = "line"
	a.submit()
	tt.Frame()
	if a.sess == nil || a.sess.Phase != domain.PhaseFeedback {
		t.Fatalf("submitting did not land on a verdict")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.sess != nil && a.sess.Phase == domain.PhaseFeedback {
		t.Error("Space did not continue after checking a typed answer")
	}
}

func TestLookupCardStaysWhileThePointerIsInIt(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	tt.Frame()
	ex, ok := a.sess.Current()
	if !ok || ex.Head == "" {
		t.Skip("no lesson to open")
	}
	rect, ok := tt.Find(ex.Head)
	if !ok {
		t.Skip("the intro word is not on screen")
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if !a.lookupOn {
		t.Fatal("resting on the word did not open its card")
	}
	if a.lookupHit.Display != strings.ToLower(ex.Head) {
		t.Fatalf("card is about %q, want %q", a.lookupHit.Display, ex.Head)
	}
	// The pointer crosses the gap and lands inside the card. A tooltip
	// would close here; the card must stay open.
	below := ui.Rect{X: a.lookupAnchor.X + 24, Y: a.lookupAnchor.Y + a.lookupAnchor.H + 40}
	tt.Move(below.X, below.Y)
	tt.Frame()
	if !a.lookupOn {
		t.Error("the card closed as the pointer moved toward it")
	}
	// Leaving both closes it, after a beat and a short retreat.
	tt.Move(2, 2)
	time.Sleep(280 * time.Millisecond)
	tt.Frame()
	time.Sleep(220 * time.Millisecond)
	tt.Frame()
	if a.lookupOn {
		t.Error("the card stayed after the pointer left")
	}
}

// TestBuildChipFliesInAndBack checks the build exercise's motion and its
// reversibility: a piece thrown into the line can be thrown back out.
func TestBuildChipFliesInAndBack(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	toks := []string{"Hello,", "how", "are", "you?"}
	a.sess = &domain.Session{
		ID:       "t",
		LessonID: "review",
		Title:    "t",
		Review:   true,
		Queue: []domain.Exercise{{
			ID: "b", Kind: domain.KindBuild, WordID: "hello",
			Head: "你好", Say: "hello", Tokens: toks, Solution: toks,
		}},
		Total:   1,
		Started: now,
		ShownAt: now,
		Phase:   domain.PhaseAnswer,
		Picked:  -1,
	}
	tt.Frame()
	if err := tt.Click("Hello,"); err != nil {
		t.Skipf("the piece is not clickable: %v", err)
	}
	tt.Frame()
	if len(a.sess.Built) != 1 {
		t.Fatalf("clicking a piece put %d in the line, want 1", len(a.sess.Built))
	}
	if a.chipRun[0] == 0 {
		t.Error("the piece did not settle into the line")
	}
	time.Sleep(360 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("Hello,"); err != nil {
		t.Fatalf("the placed piece is not clickable: %v", err)
	}
	tt.Frame()
	if len(a.sess.Built) != 0 {
		t.Fatalf("clicking the placed piece left %d in the line, want 0", len(a.sess.Built))
	}
	if a.chipRun[0] != 2 {
		t.Errorf("the piece did not go back out: run %d, want 2", a.chipRun[0])
	}
}

// TestBuiltChipsCanBeDragged reorders a placed piece by holding it and
// moving it over a neighbour: the line is a sentence, and word order is
// most of a sentence.
func TestBuiltChipsCanBeDragged(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	toks := []string{"one", "two", "three"}
	a.sess = &domain.Session{
		ID: "t", LessonID: "review", Title: "t", Review: true,
		Queue: []domain.Exercise{{
			ID: "b", Kind: domain.KindBuild, WordID: "hello",
			Head: "你好", Say: "hello", Tokens: toks, Solution: toks,
		}},
		Total: 1, Started: now, ShownAt: now, Phase: domain.PhaseAnswer,
		Picked: -1, Built: []int{0, 1, 2},
	}
	tt.Frame()
	one, ok1 := tt.Find("one")
	three, ok3 := tt.Find("three")
	if !ok1 || !ok3 {
		t.Skip("pieces are not on screen")
	}
	startX, startY := one.X+one.W/2, one.Y+one.H/2
	endX, endY := three.X+three.W/2, three.Y+three.H/2
	tt.Move(startX, startY)
	tt.Frame()
	tt.Press(startX, startY)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		tt.Move(startX+(endX-startX)*float32(i)/6, startY+(endY-startY)*float32(i)/6)
		tt.Frame()
	}
	tt.Release(endX, endY)
	tt.Frame()
	if len(a.sess.Built) != 3 {
		t.Fatalf("drag changed the number of pieces: %v", a.sess.Built)
	}
	if a.sess.Built[0] == 0 {
		t.Fatalf("the dragged piece did not change order: %v", a.sess.Built)
	}
}

// TestBankPieceDragsStraightIntoTheLine checks a word can be pulled from the
// bank without a tap first, and that it lands where it was dropped.
func TestBankPieceDragsStraightIntoTheLine(t *testing.T) {
	a, tt := newTestApp(t)
	toks := []string{"one", "two", "three"}
	a.sess = buildTestSession(toks)
	tt.Frame()
	two, ok := tt.Find("two")
	if !ok {
		t.Skip("the bank piece is not on screen")
	}
	line := a.lineRect
	if line.W <= 0 {
		t.Skip("the line has no rect")
	}
	sx, sy := two.X+two.W/2, two.Y+two.H/2
	tx, ty := line.X+line.W/2, line.Y+line.H/2
	tt.Move(sx, sy)
	tt.Frame()
	tt.Press(sx, sy)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		tt.Move(sx+(tx-sx)*float32(i)/6, sy+(ty-sy)*float32(i)/6)
		tt.Frame()
	}
	tt.Release(tx, ty)
	tt.Frame()
	if len(a.sess.Built) != 1 || a.sess.Built[0] != 1 {
		t.Fatalf("dragging two into the line left %v, want [1]", a.sess.Built)
	}
}

// TestNumberKeyPlacesABankPiece checks the number under a piece is the key
// that places it.
func TestNumberKeyPlacesABankPiece(t *testing.T) {
	a, tt := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	tt.Frame()
	tt.Key(0, ui.Key2)
	tt.Frame()
	if len(a.sess.Built) != 1 || a.sess.Built[0] != 1 {
		t.Fatalf("key 2 left %v in the line, want [1]", a.sess.Built)
	}
}

// buildTestSession is one sentence-assembly question with an empty line.
func buildTestSession(toks []string) *domain.Session {
	now := time.Now()
	return &domain.Session{
		ID: "t", LessonID: "review", Title: "t", Review: true,
		Queue: []domain.Exercise{{
			ID: "b", Kind: domain.KindBuild, WordID: "hello",
			Head: "你好", Say: "hello", Tokens: toks, Solution: toks,
		}},
		Total: 1, Started: now, ShownAt: now, Phase: domain.PhaseAnswer,
		Picked: -1,
	}
}

// TestRemovingAPieceMovesTheRestOver checks the distance the pieces after a
// removed one travel: the width of the piece that left plus the line's gap.
// A wrapped row is left alone, because the move is no longer horizontal.
func TestRemovingAPieceMovesTheRestOver(t *testing.T) {
	a, _ := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	a.sess.Built = []int{0, 1, 2}
	a.reflow = map[int]*chipMove{}
	a.reflowNext = map[int]*chipMove{}
	a.dragRects = []ui.Rect{
		{X: 10, Y: 10, W: 60, H: 40},
		{X: 78, Y: 10, W: 60, H: 40},
		{X: 146, Y: 10, W: 60, H: 40},
	}
	a.shiftAfter(0, a.dragRects[0])
	if len(a.reflowNext) != 2 {
		t.Fatalf("moves queued for %d pieces, want 2", len(a.reflowNext))
	}
	if mv := a.reflowNext[1]; mv == nil || mv.dx != 68 || mv.dy != 0 {
		t.Errorf("the piece after the gap moves %v, want 68 to the right", mv)
	}
	if mv := a.reflowNext[2]; mv == nil || mv.dx != 68 {
		t.Errorf("the last piece moves %v, want 68 to the right", mv)
	}

	a.reflowNext = map[int]*chipMove{}
	a.dragRects[2].Y = 60
	a.shiftAfter(0, a.dragRects[0])
	if len(a.reflowNext) != 0 {
		t.Errorf("a wrapped row queued %d moves, want none", len(a.reflowNext))
	}
}

// TestADraggedPieceGoesBackAndUpAgain walks the sequence a learner hit: drag
// a piece, tap it back into the bank, tap it up again. The drag must not also
// count as a tap, and the second tap must fly the piece up rather than place
// it at rest — a drop that is never forgotten used to eat that flight.
func TestADraggedPieceGoesBackAndUpAgain(t *testing.T) {
	a, tt := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	a.sess.Built = []int{0, 1, 2}
	tt.Frame()

	one, ok1 := tt.Find("one")
	three, ok3 := tt.Find("three")
	if !ok1 || !ok3 {
		t.Skip("pieces are not on screen")
	}
	sx, sy := one.X+one.W/2, one.Y+one.H/2
	ex, ey := three.X+three.W/2, three.Y+three.H/2
	tt.Move(sx, sy)
	tt.Frame()
	tt.Press(sx, sy)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		tt.Move(sx+(ex-sx)*float32(i)/6, sy+(ey-sy)*float32(i)/6)
		tt.Frame()
	}
	tt.Release(ex, ey)
	// The release frame, plus a frame or two for the click that follows it:
	// a drag is one gesture, and its click must not take the piece out.
	tt.Frame()
	time.Sleep(40 * time.Millisecond)
	tt.Frame()
	if len(a.sess.Built) != 3 {
		t.Fatalf("the drag also counted as a tap: the line holds %v", a.sess.Built)
	}

	// The landing is a short animation; once it is over the piece must not
	// still be held as "just dropped". The tester keeps its own clock, so the
	// animation is moved on rather than waited for.
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if a.landToken != -1 {
		t.Errorf("a piece finished landing but is still marked as landing: %d", a.landToken)
	}

	// Tap the piece back into the bank, then tap it up again.
	if err := tt.Click("one"); err != nil {
		t.Fatalf("the placed piece is not clickable: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if len(a.sess.Built) != 2 {
		t.Fatalf("tapping the piece left %d in the line, want 2", len(a.sess.Built))
	}
	if err := tt.Click("one"); err != nil {
		t.Fatalf("the bank piece is not clickable: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if len(a.sess.Built) != 3 {
		t.Fatalf("tapping the bank piece left %d in the line, want 3", len(a.sess.Built))
	}
	f := a.flying[0]
	if f == nil {
		t.Fatal("the piece was put back in the line without a flight")
	}
	if f.src.Y <= f.dst.Y {
		t.Errorf("the piece did not fly up from the bank: from %v to %v", f.src, f.dst)
	}
}

// TestABankDragDoesNotTapThePieceOut checks the release of a bank drag is the
// end of the drag, not a second gesture: the piece that was just pulled in
// must stay in, not fly back out on the click that follows the release.
func TestABankDragDoesNotTapThePieceOut(t *testing.T) {
	a, tt := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	tt.Frame()
	two, ok := tt.Find("two")
	if !ok {
		t.Skip("the bank piece is not on screen")
	}
	line := a.lineRect
	if line.W <= 0 {
		t.Skip("the line has no rect")
	}
	sx, sy := two.X+two.W/2, two.Y+two.H/2
	tx, ty := line.X+line.W/2, line.Y+line.H/2
	tt.Move(sx, sy)
	tt.Frame()
	tt.Press(sx, sy)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		tt.Move(sx+(tx-sx)*float32(i)/6, sy+(ty-sy)*float32(i)/6)
		tt.Frame()
	}
	tt.Release(tx, ty)
	tt.Frame()
	time.Sleep(60 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if len(a.sess.Built) != 1 || a.sess.Built[0] != 1 {
		t.Fatalf("the bank drag was undone by its own click: %v", a.sess.Built)
	}
}

// TestALineIsReadWordByWord checks a looked-up sentence is broken at the
// collocations the shelf knows, so "look forward to" is one meaning rather
// than three.
func TestALineIsReadWordByWord(t *testing.T) {
	words := sentenceMeanings("I look forward to meeting you")
	if len(words) == 0 {
		t.Fatal("the line was read as no words at all")
	}
	phrase := false
	for _, w := range words {
		if w.EN == "look forward to" {
			phrase = true
		}
		if w.EN == "forward" {
			t.Errorf("the collocation was split into single words: %v", words)
		}
	}
	if !phrase {
		t.Errorf("the collocation is missing from %v", words)
	}
	if got := firstGloss("期待；期望"); got != "期待" {
		t.Errorf("the leading sense is %q, want 期待", got)
	}
	if got := firstGloss("名词 n. 鸟"); got != "鸟" {
		t.Errorf("the part of speech was kept as the meaning: %q", got)
	}
}

// TestAShortDragKeepsThePiece checks the jitter of a deliberate tap: a hand
// that moves a few pixels and lets go has tapped, and the piece stays where it
// was instead of being pulled back into the bank.
func TestAShortDragKeepsThePiece(t *testing.T) {
	a, tt := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	a.sess.Built = []int{0, 1, 2}
	tt.Frame()
	two, ok := tt.Find("two")
	if !ok {
		t.Skip("pieces are not on screen")
	}
	x, y := two.X+two.W/2, two.Y+two.H/2
	tt.Move(x, y)
	tt.Frame()
	tt.Press(x, y)
	tt.Frame()
	// Four pixels: within the slop, so this is still a press.
	tt.Move(x+4, y)
	tt.Frame()
	tt.Release(x+4, y)
	tt.Frame()
	tt.Frame()
	if len(a.sess.Built) != 3 {
		t.Fatalf("a four-pixel shake emptied a piece out of the line: %v", a.sess.Built)
	}
	if a.sess.Built[0] != 0 || a.sess.Built[1] != 1 || a.sess.Built[2] != 2 {
		t.Errorf("a four-pixel shake reordered the line: %v", a.sess.Built)
	}
}

// TestABankDragLetGoBelowTheLineIsCancelled checks a piece dropped back onto
// the bank never joined the line: the bank is where the piece already is.
func TestABankDragLetGoBelowTheLineIsCancelled(t *testing.T) {
	a, tt := newTestApp(t)
	a.sess = buildTestSession([]string{"one", "two", "three"})
	tt.Frame()
	two, ok := tt.Find("two")
	if !ok {
		t.Skip("the bank piece is not on screen")
	}
	line := a.lineRect
	if line.W <= 0 {
		t.Skip("the line has no rect")
	}
	sx, sy := two.X+two.W/2, two.Y+two.H/2
	// Straight down, well clear of the line, then let go.
	tt.Move(sx, sy)
	tt.Frame()
	tt.Press(sx, sy)
	tt.Frame()
	tt.Move(sx, sy+60)
	tt.Frame()
	tt.Release(sx, sy+60)
	tt.Frame()
	tt.Frame()
	if len(a.sess.Built) != 0 {
		t.Fatalf("a piece let go on the bank joined the line: %v", a.sess.Built)
	}
}

func TestSpaceStillContinuesAfterAClick(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("lesson")
	a.DebugExercise("choose-zh")
	tt.Frame()
	ex, ok := a.sess.Current()
	if !ok || len(ex.Options) == 0 {
		t.Skip("no choice to click")
	}
	label := ex.Options[0].Text
	if label == ex.Options[ex.Answer].Text {
		label = ex.Options[1].Text
	}
	if err := tt.Click(label); err != nil {
		t.Skipf("option not clickable: %v", err)
	}
	tt.Frame()
	if a.sess.Phase != domain.PhaseFeedback {
		t.Fatalf("clicking an option did not land on a verdict")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.sess != nil && a.sess.Phase == domain.PhaseFeedback {
		t.Error("Space did not continue after clicking an answer")
	}
}

// TestPracticeResultHasOneWayOut checks the result of a review run. It used
// to offer 回到首页 twice — a quiet copy and the large button — so a learner
// had to compare two controls that did the same thing.
func TestPracticeResultHasOneWayOut(t *testing.T) {
	a, tt := newTestApp(t)
	a.result = &Result{
		Title:    "重练错词",
		LessonID: "review",
		Correct:  3,
		Total:    5,
		Accuracy: 0.6,
		Level:    2,
		Wrong:    []string{"hello", "bye"},
		At:       time.Now(),
	}
	tt.Frame()
	if count := strings.Count(strings.Join(tt.Texts(), "\n"), "回到首页"); count > 0 {
		t.Errorf("a practice result still offers 回到首页 %d times", count)
	}
	if !tt.HasText("回到复习") {
		t.Error("a practice result has no way back to the queue")
	}
	if !tt.HasText("再练 2 个") {
		t.Error("a practice result does not offer the words still wrong")
	}
}

// TestAllWordsClosesFromOutside checks the way out of the whole-word panel
// that is not the close button: a click on the frosted page behind it.
func TestAllWordsClosesFromOutside(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("dictall")
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.dictAll {
		t.Fatal("the panel did not open")
	}
	// The panel is 720 wide in the middle; the left margin is the frost.
	tt.ClickAt(40, 400)
	tt.Frame()
	if a.dictAll {
		t.Error("clicking the page behind the panel did not close it")
	}
}

// TestReviewDeckTurnsWithoutABlankTop turns a two-card pile all the way
// round. The card behind has to be at the top while the old one leaves; an
// empty frame was what a fast flick used to show.
func TestReviewDeckTurnsWithoutABlankTop(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	for _, id := range []string{"water", "house"} {
		c := a.Prog.Card(id)
		c, _ = c.Review(domain.Good, now.AddDate(0, 0, -2))
		a.Prog.Cards[id] = c
	}
	a.Prog.Touch()
	a.screen = ScreenReview
	tt.Frame()
	if a.deckLen != 2 {
		t.Fatalf("the deck has %d cards, wanted 2", a.deckLen)
	}

	for i := 0; i < 5; i++ {
		before := a.deckIdx
		next := a.deckIDs[(a.deckIdx+1)%len(a.deckIDs)]
		a.deckNext()
		tt.Frame()
		if a.deckPhase != 1 {
			t.Fatalf("turn %d did not start a card leaving", i)
		}
		// The card coming up is drawn already, under the one leaving.
		if !tt.HasText(domain.MustWord(next).EN) {
			t.Errorf("turn %d shows no card coming up", i)
		}
		a.deckFlyAt = time.Now().Add(-time.Second)
		tt.Frame()
		if a.deckPhase != 0 {
			t.Fatalf("turn %d never finished leaving", i)
		}
		if want := (before + 1) % len(a.deckIDs); a.deckIdx != want {
			t.Errorf("turn %d moved to %d, want %d", i, a.deckIdx, want)
		}
	}
}

// TestAllWordsSearchNarrowsTheList checks that the whole-word panel is a
// search and not only a list: typing narrows it to the words that match the
// headword, the sound or the meaning.
func TestAllWordsSearchNarrowsTheList(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("dictall")
	a.dictQuery = "hello"
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.HasText("找到 1 个") {
		t.Errorf("searching for hello did not narrow the panel to one word (q=%q)", a.dictQuery)
	}
	if tt.HasText("找到 120 个") {
		t.Error("searching for hello kept the full list")
	}
}

// TestEnterChecksThenWaitsForAFreshPress is the bug the learner reported:
// pressing Enter to check a typed answer also continued past the verdict, so
// the answer was only on screen for a frame. One press does one thing.
func TestEnterChecksThenWaitsForAFreshPress(t *testing.T) {
	a, tt := newTestApp(t)
	a.startLesson(lessonAt(t, 0).ID)
	a.DebugExercise("type")
	tt.Frame()
	s := a.sess
	ex, ok := s.Current()
	if !ok || ex.Kind != domain.KindTypeEN {
		t.Skip("this lesson has no typed question")
	}
	s.Typed = ex.AnswerText
	a.typeFocus = true
	tt.Frame()

	tt.KeyDown(ui.KeyEnter)
	tt.Frame()
	if s.Phase != domain.PhaseFeedback {
		t.Fatalf("Enter did not check the answer: phase %d", s.Phase)
	}
	// The key is still held. The verdict must stay put.
	tt.Frame()
	if s.Phase != domain.PhaseFeedback {
		t.Fatal("holding Enter skipped the verdict")
	}

	tt.KeyUp(ui.KeyEnter)
	tt.Frame()
	tt.KeyDown(ui.KeyEnter)
	tt.Frame()
	if s.Phase == domain.PhaseFeedback {
		t.Fatal("a fresh Enter did not continue")
	}
	tt.KeyUp(ui.KeyEnter)
}

// TestOnlineManagePageHasTwoPages checks the management sheet opens on its
// two switchable pages and no longer carries the daily-plan control.
func TestOnlineManagePageHasTwoPages(t *testing.T) {
	a, tt := newTestApp(t)
	d := domain.Dicts()[0]
	a.onlineReady = true
	a.onlineShelf = online.Index{
		Version: 1, Total: 1, Words: d.Words,
		Books: []online.Book{{
			ID: d.ID, Name: d.Title, Category: "中国考试", Tags: []string{"考研"},
			Difficulty: "基础", Level: 1, Words: d.Words, Bytes: 1024, Path: "x.json",
		}},
	}
	a.Prog.Settings.Book = d.ID
	a.screen = ScreenOnline
	a.onlineManage = true
	tt.Frame()
	for _, want := range []string{"管理", "正在学", "已下载"} {
		if !tt.HasText(want) {
			t.Errorf("the management page is missing %q", want)
		}
	}
	if tt.HasText("每天学多少") {
		t.Error("the management page still shows the daily plan")
	}
}

// TestPinnedBooksHaveTheirOwnSection checks a pinned book leaves the recent
// list rather than being mixed into it: a pin is a decision, a visit is a
// fact, and the shelf keeps them apart.
func TestPinnedBooksHaveTheirOwnSection(t *testing.T) {
	a, tt := newTestApp(t)
	pinned := "cet4"
	if ls := domain.LessonsIn(pinned); len(ls) > 0 {
		a.Prog.FinishLesson(ls[0].ID, 1, true, time.Now())
	}
	a.Prog.TogglePin(pinned)
	if !a.Prog.Settings.BookPinned(pinned) {
		t.Fatal("the book was not pinned")
	}
	for _, e := range a.recentBooks(3) {
		if e.d.ID == pinned {
			t.Fatal("the pinned book is still in the recent list")
		}
	}
	got := a.pinnedBooks()
	if len(got) != 1 || got[0].ID != pinned {
		t.Fatalf("the pinned section has %+v, want just %q", got, pinned)
	}
	a.screen = ScreenBooks
	tt.Frame()
	if !tt.HasText("常用") {
		t.Error("the shelf has no section for pinned books")
	}
	if a.Prog.TogglePin(pinned) {
		t.Error("toggling a pinned book said it was pinned again")
	}
	if a.Prog.Settings.BookPinned(pinned) {
		t.Error("unpinning kept the book pinned")
	}
}

// TestDoubleClickOpensTheDetails checks a recent row has no little buttons
// at its end: the way into a book's details is a double-click on the row.
func TestDoubleClickOpensTheDetails(t *testing.T) {
	a, tt := newTestApp(t)
	d, ok := domain.DictByID("cet4")
	if !ok {
		t.Skip("no 四级 book in this build")
	}
	if ls := domain.LessonsIn(d.ID); len(ls) > 0 {
		a.Prog.FinishLesson(ls[0].ID, 1, true, time.Now())
	}
	a.screen = ScreenBooks
	tt.Frame()
	r, found := tt.Find(d.Title)
	if !found {
		t.Fatal("the recent row is not on the page")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.Frame()
	if a.screen != ScreenBooks {
		t.Skip("the title belongs to a row that opens on a single click")
	}
	tt.ClickAt(x, y)
	tt.Frame()
	if a.screen != ScreenDict {
		t.Fatalf("double-clicking the recent row opened screen %d, want the details", a.screen)
	}
}

// TestLastScreenOpensWhereItWasLeft: the record keeps the app, not the page.
// 听力 comes back on its shelf, and anything else comes back on 学习.
func TestLastScreenOpensWhereItWasLeft(t *testing.T) {
	a := &App{Prog: &domain.Progress{Settings: domain.DefaultSettings()}}
	a.Prog.Settings.LastScreen = "listening"
	a.listenView = 3
	a.listenBook = 2
	a.restoreLastScreen()
	if a.screen != ScreenListening {
		t.Fatalf("opened on screen %d, want 听力", a.screen)
	}
	if a.listenView != 0 || a.listenBook != 0 {
		t.Errorf("听力 opened at view %d book %d, want its shelf",
			a.listenView, a.listenBook)
	}

	// Pages inside 学习 are not remembered: a unit, a book or a stats page
	// all come back as the path.
	for _, last := range []string{"unit", "dict", "stats", "online", "books"} {
		b := &App{Prog: &domain.Progress{Settings: domain.DefaultSettings()}}
		b.Prog.Settings.LastScreen = last
		b.restoreLastScreen()
		if b.screen != ScreenHome {
			t.Errorf("last screen %q opened screen %d, want the path", last, b.screen)
		}
	}
}

// TestOnlineShelfKeepsItsWayBack guards the arrow on the online library: it
// is a page over 词库, so leaving it must be a step back even when neither
// of its own two steps (a book's words, the management page) is open.
func TestOnlineShelfKeepsItsWayBack(t *testing.T) {
	a := &App{screen: ScreenOnline}
	if a.cornerCan() {
		t.Fatal("with no history the corner should be the switcher")
	}
	a.hist = []Screen{ScreenBooks}
	if !a.cornerCan() {
		t.Fatal("the online shelf opened from 词库 must keep a back arrow")
	}
	a.hist = nil
	a.onlinePreview = "cet4"
	if !a.cornerCan() {
		t.Error("a book's word list must keep a back arrow")
	}
}

// TestTypingRoundTakesTheKeyboard checks the word screen has no visible field
// yet still takes every key: the word itself is the input. It also checks the
// two keyboard shortcuts the page promises, finishing a word and Tab to skip.
func TestTypingRoundTakesTheKeyboard(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("typing-round")
	tt.Frame()
	if a.typingView != 1 || len(a.typingQueue) == 0 {
		t.Fatal("the typing round did not open")
	}
	first := a.typingQueue[0]
	tt.Type(first.Answer)
	tt.Frame()
	if a.typingTyped != first.Answer {
		t.Fatalf("typing %q left the line holding %q", first.Answer, a.typingTyped)
	}
	if a.typingAdvanceAt.IsZero() {
		t.Error("a finished word did not schedule the next one")
	}
	// The pause after a finished word is on the wall clock, not the tester's:
	// let the real 240ms pass before the next frame.
	time.Sleep(260 * time.Millisecond)
	tt.Frame()
	if a.typingIdx != 1 {
		t.Fatalf("after a finished word the round is at %d, want 1", a.typingIdx)
	}
	idx := a.typingIdx
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if a.typingIdx != idx+1 {
		t.Errorf("Tab left the round at %d, want %d", a.typingIdx, idx+1)
	}
}

// TestTypingKeepsTheWordsItMissed checks the loop the typing app is built
// around: a word written wrong becomes a word on the shelf and a button on
// the result page, not just a lower percentage.
func TestTypingKeepsTheWordsItMissed(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("typing-round")
	tt.Frame()
	first := a.typingQueue[0]
	tt.Type("Ω")
	tt.Frame()
	// A wrong letter shakes the word and then empties the line, so the word
	// has to be written again from its first letter.
	time.Sleep(typingMissBeat + 40*time.Millisecond)
	tt.Frame()
	if a.typingTyped != "" {
		t.Fatalf("the line still holds %q after a mistake", a.typingTyped)
	}
	tt.Type(first.Answer)
	tt.Frame()
	time.Sleep(260 * time.Millisecond)
	tt.Frame()
	a.typingFinish()
	tt.Frame()
	if len(a.typingRunWrong) != 1 || a.typingRunWrong[0] != first.Word {
		t.Fatalf("the missed word is %v, want [%s]", a.typingRunWrong, first.Word)
	}
	weak := a.Prog.TypingWeakWords(5)
	if len(weak) == 0 || weak[0].Word != first.Word {
		t.Fatalf("the weak words are %v, want %s first", weak, first.Word)
	}
	if !tt.HasText("重练 1 个错词") {
		t.Error("the result page does not offer the missed word back")
	}
}

// TestLeavingTypingForLearning checks the app switcher's 学习 door: from a
// typing round, or from a shared page opened out of typing, it must land on
// the learning page and not stay in the typing app.
func TestLeavingTypingForLearning(t *testing.T) {
	a, _ := newTestApp(t)
	a.goHome()
	a.goTo(ScreenTyping)
	a.typingView = 2
	a.leaveToLearning()
	if a.screen != ScreenHome {
		t.Fatalf("leaving typing landed on %v, want home", a.screen)
	}
	if a.typeCtx {
		t.Error("leaving typing kept the typing top-bar context")
	}

	a.goTo(ScreenTyping)
	a.openShared(ScreenSettings)
	if a.screen != ScreenSettings || !a.typeCtx {
		t.Fatalf("the shared page did not keep the typing context: %v %v", a.screen, a.typeCtx)
	}
	a.leaveToLearning()
	if a.screen != ScreenHome || a.typeCtx {
		t.Fatalf("leaving from settings landed on %v (ctx %v), want home", a.screen, a.typeCtx)
	}
}

// TestTypingAnswersAreComparedAsWritten pins the sentence mode's match. What
// a keyboard substitutes — curly quotes, doubled spaces, a missing final stop
// — is not a mistake; a different word still is.
func TestTypingAnswersAreComparedAsWritten(t *testing.T) {
	cases := []struct {
		got, want string
		ok        bool
	}{
		{"Don’t worry about it.", "Don't worry about it.", true},
		{"hello  world", "Hello world", true},
		{"Hello world", "Hello world.", true},
		{"Hello world.", "Hello world", true},
		{"Hello world…", "Hello world...", true},
		{"Hello word", "Hello world.", false},
		{"", "Hello.", false},
	}
	for _, c := range cases {
		if got := typingAnswerMatches(c.got, c.want, false); got != c.ok {
			t.Errorf("typingAnswerMatches(%q, %q) = %v, want %v",
				c.got, c.want, got, c.ok)
		}
	}
	// With capitals made meaningful, the same letters in another case are
	// not the word that was asked for.
	if typingAnswerMatches("hello", "Hello", true) {
		t.Error("a lower-case hello matched a capital Hello while case mattered")
	}
	if !typingAnswerMatches("Hello!", "Hello", true) {
		t.Error("the final stop stopped matching while case mattered")
	}
}

// TestTypingSentenceFinishesWithoutTheFinalStop runs a sentence round and
// types the answer with its last stop left off: the round must still move on,
// which is the case that used to stall on the length check.
func TestTypingSentenceFinishesWithoutTheFinalStop(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugTypeMode(1, 0)
	a.DebugShow("typing-round")
	tt.Frame()
	if a.typingMode != 1 || len(a.typingQueue) == 0 {
		t.Fatal("a sentence round did not open")
	}
	answer := a.typingQueue[0].Answer
	typed := strings.TrimRight(answer, ".!?")
	if typed == answer {
		// The first prompt has no final stop to leave off; the matcher itself
		// is covered by TestTypingAnswersAreComparedAsWritten.
		return
	}
	tt.Type(typed)
	tt.Frame()
	if a.typingAdvanceAt.IsZero() {
		t.Fatalf("typing %q left the round waiting for %q", typed, answer)
	}
}

// TestTypingDictationOnlyAsksForWords checks that dictation never turns into
// a sentence exercise, even for a word that has a usable example.
func TestTypingDictationOnlyAsksForWords(t *testing.T) {
	a := &App{typingMode: 2}
	var word domain.Word
	for _, l := range domain.LessonsIn(domain.BookIntro) {
		for _, id := range l.Words {
			w := domain.MustWord(id)
			if w.EN != "" && domain.ExampleFits(w) {
				word = w
				break
			}
		}
		if word.EN != "" {
			break
		}
	}
	if word.EN == "" {
		t.Skip("the opening book has no word with an example")
	}
	item, ok := a.typingItemFor(word)
	if !ok || item.Answer != word.EN {
		t.Fatalf("dictation asked for %q, want the word %q", item.Answer, word.EN)
	}
	a.typingMode = 1
	if item, ok := a.typingItemFor(word); !ok || item.Answer != word.Example {
		t.Fatalf("sentence mode asked for %q, want the example %q", item.Answer, word.Example)
	}
}

// TestTypingWordListHoldsTheKeyboard opens the round's word list and checks
// three things the sheet promises: it appears, keys behind it do not reach
// the word, and a click on the page brings the round back with the keyboard
// in hand.
func TestTypingWordListHoldsTheKeyboard(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugShow("typing-round")
	tt.Frame()
	if err := tt.Click("打开本组词"); err != nil {
		t.Fatalf("the round has no word-list button: %v", err)
	}
	tt.Frame()
	if !a.typingListOpen {
		t.Fatal("the word list did not open")
	}
	if !tt.HasText("正在打第") {
		t.Fatal("the word list drew nothing")
	}
	before := a.typingTyped
	tt.Type("zzz")
	tt.Frame()
	if a.typingTyped != before {
		t.Fatalf("keys reached the word behind the sheet: %q -> %q", before, a.typingTyped)
	}
	// The scrim is the whole window; the sheet sits in the middle, so this
	// point is on the page and not on the sheet. The retreat may already have
	// played out inside the click's own settling, so only its end is asserted.
	tt.ClickAt(20, 400)
	if a.typingListOpen {
		t.Fatal("a click on the page did not close the sheet")
	}
	time.Sleep(design.SheetExit + 20*time.Millisecond)
	tt.Frame()
	tt.Frame()
	if a.typingListOpen || a.typingListClosing {
		t.Fatal("the sheet did not finish leaving")
	}
	tt.Type("a")
	tt.Frame()
	if a.typingTyped != "a" {
		t.Fatalf("the keyboard did not come back after the sheet: %q", a.typingTyped)
	}
}

// TestTypingLessonFillsTheRound checks that 本课 is no longer a four-word
// sitting: the lesson opens the round and the book fills it to the chosen
// length.
func TestTypingLessonFillsTheRound(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugTypeMode(0, 0)
	a.DebugShow("typing-round")
	tt.Frame()
	if len(a.typingQueue) != a.typingCount {
		t.Fatalf("a 本课 round holds %d items, want %d", len(a.typingQueue), a.typingCount)
	}
}

// TestTypingWritesIntoTheReviewSchedule checks the linkage the other way: a
// word typed cleanly is answered into the same schedule the word path uses.
func TestTypingWritesIntoTheReviewSchedule(t *testing.T) {
	a, tt := newTestApp(t)
	a.DebugTypeMode(0, 1)
	a.DebugShow("typing-round")
	tt.Frame()
	if len(a.typingQueue) == 0 {
		t.Fatal("the round opened empty")
	}
	item := a.typingQueue[0]
	before := a.Prog.Card(item.Word)
	tt.Type(item.Answer)
	tt.Frame()
	time.Sleep(280 * time.Millisecond)
	tt.Frame()
	after := a.Prog.Card(item.Word)
	if after.Reps <= before.Reps {
		t.Fatalf("typing %q did not reach the schedule: reps %d -> %d",
			item.Word, before.Reps, after.Reps)
	}
	if after.State == domain.StateNew {
		t.Fatalf("%q is still new after a clean typing", item.Word)
	}
}
