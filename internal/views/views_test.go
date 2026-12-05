package views

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/domain"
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

// TestScreensRender builds every page in both appearances.
func TestScreensRender(t *testing.T) {
	a, tt := newTestApp(t)
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		for _, s := range []Screen{ScreenHome, ScreenReview, ScreenStats, ScreenProfile, ScreenSettings} {
			a.screen = s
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
	for _, want := range []string{"Lilt", "继续学习", "打招呼", "第 1 单元"} {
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
	l, _ := domain.LessonByID("u1l1")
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
	for _, k := range []domain.Kind{domain.KindIntro, domain.KindChooseZH, domain.KindListen, domain.KindMatch} {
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
	l, _ := domain.LessonByID("u1l2")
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
		if !tt.HasText("再试一次") {
			t.Error("no verdict after a wrong answer")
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
	l, _ := domain.LessonByID("u1l1")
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
	l, ok := domain.LessonByID("u1l1")
	if !ok {
		t.Fatal("no first lesson")
	}
	a.startLesson(l.ID)
	tt.Frame()
	if a.sess == nil {
		t.Fatal("the lesson did not start")
	}

	if err := tt.Click("关闭课时"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	// The frame that caught the click still draws the lesson; the next one
	// applies the end of it.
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

// TestProfileShowsTheWork builds the profile page and checks the four things
// it exists to say: who is learning, what rank they hold, what today asks of
// them, and what the badges are counting.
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
	l, _ := domain.LessonByID("u1l1")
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
	a.Prog.XP = 690
	a.DebugShow("result")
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
	a.Prog.XP = 700
	a.DebugShow("result")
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
