package domain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadReadErrorReturnsUsableProgress(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	prog, err := Load(dir, now)
	if err == nil {
		t.Fatal("loading a directory should report an error")
	}
	if prog == nil {
		t.Fatal("a failed load returned a nil progress")
	}
	if prog.Settings.Book == "" {
		t.Error("the fallback progress has no default book")
	}
}

func TestCompleteDayAcrossMissedDayKeepsLostStreak(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	p.Streak = 5
	p.BestStreak = 5
	p.LastDay = DayKey(now.AddDate(0, 0, -2))
	p.CompleteDay(now)
	if p.Streak != 1 {
		t.Fatalf("streak after a missed day = %d, want 1", p.Streak)
	}
	if p.LostStreak != 5 {
		t.Fatalf("lost streak = %d, want 5", p.LostStreak)
	}
	if p.RestoreCount != 1 {
		t.Fatalf("restore count = %d, want 1", p.RestoreCount)
	}
	p.CompleteDay(now)
	p.CompleteDay(now)
	if p.LostStreak != 0 || p.Streak != 5 {
		t.Fatalf("after three sittings streak=%d lost=%d, want 5/0", p.Streak, p.LostStreak)
	}
}

func TestFinishLessonBonusOnlyOnce(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	p.FinishLesson("test-lesson", 1, true, now)
	if p.XP != 20 {
		t.Fatalf("first completion xp = %d, want 20", p.XP)
	}
	p.FinishLesson("test-lesson", 1, true, now)
	if p.XP != 20 {
		t.Fatalf("repeat completion xp = %d, want 20", p.XP)
	}
	if got := p.Days[DayKey(now)].Lessons; got != 2 {
		t.Fatalf("lessons = %d, want 2", got)
	}
}

func TestSkipToDoesNotMintXP(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	units := []Unit{}
	for _, u := range Units {
		if u.Book == BookIntro {
			units = append(units, u)
		}
	}
	if len(units) < 2 {
		t.Skip("book has only one unit")
	}
	n := p.SkipTo(BookIntro, units[1].Index, 0.9, now)
	if n == 0 {
		t.Fatal("skip marked no lessons")
	}
	if p.XP != 0 || p.Days[DayKey(now)].XP != 0 {
		t.Fatalf("skipped lessons minted xp: total=%d day=%d", p.XP, p.Days[DayKey(now)].XP)
	}
}

func TestRecordTypingUsesPracticeXP(t *testing.T) {
	now := time.Now()
	p := NewProgress(now)
	if !p.RecordTyping("water", true, now) {
		t.Fatal("a clean typing pass was not recorded")
	}
	if p.XP != 5 {
		t.Fatalf("typing xp = %d, want 5", p.XP)
	}
}

func TestExampleFitsAcceptsInflectedForm(t *testing.T) {
	w := Word{EN: "study", POS: "v.", ZH: "学习；研究",
		Example: "She studies English every day.", ExampleZH: "她每天学习英语。"}
	if !ExampleFits(w) {
		t.Fatal("an inflected example was rejected")
	}
	if !TokenMatchesWord("studies", "study") || !TokenMatchesWord("booked", "book") {
		t.Error("inflected tokens did not match their headword")
	}
	if TokenMatchesWord("unrelated", "study") {
		t.Error("an unrelated token matched the headword")
	}
	blanked, answer, ok := blank(w.Example, w.EN)
	if !ok || answer != "studies" || !strings.Contains(blanked, "▁▁▁▁") {
		t.Fatalf("blank = %q, answer = %q, ok = %v", blanked, answer, ok)
	}
	ex, ok := buildExercise(KindFill, w, 3)
	if !ok {
		t.Fatal("an inflected example did not build a fill question")
	}
	if ex.AnswerText != "studies" {
		t.Errorf("fill answer = %q, want studies", ex.AnswerText)
	}
	foundBase := false
	for _, o := range ex.Options {
		if o.Text == "study" {
			foundBase = true
		}
	}
	if !foundBase {
		t.Error("the base form was not offered as a distractor")
	}
	if _, ok := buildExercise(KindBuild, w, 3); !ok {
		t.Error("an inflected example did not build a sentence question")
	}
	if _, ok := buildExercise(KindSentenceZH, w, 3); !ok {
		t.Error("an inflected example did not build a meaning question")
	}
}

func TestSessionPauseExcludesAwayTime(t *testing.T) {
	now := time.Now()
	s := &Session{
		Queue: []Exercise{{
			ID: "q", Kind: KindChooseZH, WordID: "water",
			Options: []Option{{Text: "水", WordID: "water"}, {Text: "火", WordID: "fire"}, {Text: "风", WordID: "wind"}},
			Answer:  0,
		}},
		Total: 1, Started: now, ShownAt: now, Picked: -1,
		MatchOpen: -1, MatchOther: -1, MatchBad: -1,
	}
	s.Pick(0)
	s.Pause(now.Add(2 * time.Second))
	s.Resume(now.Add(12 * time.Second))
	ans, ok := s.Submit(now.Add(13 * time.Second))
	if !ok {
		t.Fatal("submit failed")
	}
	if ans.Elapsed != 3*time.Second {
		t.Fatalf("elapsed = %v, want 3s", ans.Elapsed)
	}
	if ans.Rating != Easy {
		t.Fatalf("rating = %v, want Easy for a 3s recall", ans.Rating)
	}
	if got := s.Elapsed(now.Add(13 * time.Second)); got != 3*time.Second {
		t.Fatalf("session elapsed = %v, want 3s", got)
	}
}

func TestFindSeesReloadedBook(t *testing.T) {
	dir := t.TempDir()
	book := `{"id":"tiny","name":"Tiny","words":[{"w":"zorblax","zh":"测试词"}]}`
	if err := os.WriteFile(filepath.Join(dir, "tiny.json"), []byte(book), 0o644); err != nil {
		t.Fatal(err)
	}
	// Build the index and cache a miss before the reload.
	_ = Find("water", 1)
	if _, ok := Resolve("zorblax"); ok {
		t.Fatal("zorblax existed before the book was added")
	}
	SetUserBookDir(dir)
	defer SetUserBookDir("")
	if got := Find("zorblax", 5); len(got) == 0 || got[0].EN != "zorblax" {
		t.Fatalf("Find after reload = %v, want zorblax", got)
	}
	if hit, ok := Resolve("zorblax"); !ok || hit.Word.EN != "zorblax" {
		t.Fatalf("Resolve after reload = %+v, %v", hit, ok)
	}
}
