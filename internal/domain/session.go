package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// NewLessonSession builds a run through one lesson.
//
// Every word the learner has never met is introduced before it is asked
// about, whether or not the rest of the lesson is new: a lesson that mixes
// a word from an earlier sitting with five unseen ones must not quiz the
// five cold. plan decides per word, by its tier, so the whole lesson no
// longer needs to be new for an introduction to happen.
func NewLessonSession(l Lesson, prog *Progress, now time.Time, seed int) *Session {
	queue := plan(l.Words, prog, now, seed, true)

	// A matching round after a few questions works as a breather and
	// revisits words already met in this sitting. Where it lands is drawn
	// from the same seed as the rest of the lesson, so it is not always the
	// third question.
	if ex, ok := planMatch(l.Words, seed); ok {
		at := 0
		for at < len(queue) && queue[at].Kind == KindIntro {
			at++
		}
		span := len(queue) - at
		if span > 1 {
			at += 2 + (seed/7)%span
		}
		at = min(len(queue), at)
		queue = slices.Insert(queue, at, ex)
	}

	s := &Session{
		ID:         fmt.Sprintf("L%d", now.UnixNano()),
		LessonID:   l.ID,
		Title:      l.Title,
		Subtitle:   l.Sub,
		Queue:      queue,
		Total:      len(queue),
		Started:    now,
		ShownAt:    now,
		Picked:     -1,
		MatchOpen:  -1,
		MatchOther: -1,
		MatchBad:   -1,
		Matched:    map[int]bool{},
		retries:    map[string]int{},
		expected:   map[string]bool{},
	}
	return s
}

// NewReviewSession builds a run over items the scheduler says are due.
func NewReviewSession(ids []string, prog *Progress, now time.Time, seed int, title string) *Session {
	queue := plan(ids, prog, now, seed, false)
	s := &Session{
		ID:         fmt.Sprintf("R%d", now.UnixNano()),
		LessonID:   "review",
		Title:      title,
		Subtitle:   fmt.Sprintf("%d 个待复习的词", len(ids)),
		Review:     true,
		Queue:      queue,
		Total:      len(queue),
		Started:    now,
		ShownAt:    now,
		Picked:     -1,
		MatchOpen:  -1,
		MatchOther: -1,
		MatchBad:   -1,
		Matched:    map[int]bool{},
		retries:    map[string]int{},
		expected:   map[string]bool{},
	}
	return s
}

// NewTestSession builds one question for each kind asked for, so the test
// page can show every shape without a learner hunting through lessons for
// it. A run it builds is marked Test: it never touches the schedule or the
// lesson record.
func NewTestSession(kinds []Kind, words []string, now time.Time, seed int) *Session {
	if len(kinds) == 0 {
		kinds = AllKinds
	}
	queue := make([]Exercise, 0, len(kinds))
	n := 0
	for i, k := range kinds {
		if k == KindMatch {
			if ex, ok := planMatch(words, seed+i); ok {
				queue = append(queue, ex)
			}
			continue
		}
		for _, id := range words {
			if ex, ok := buildExercise(k, MustWord(id), seed+n*13+i*7); ok {
				queue = append(queue, ex)
				n++
				break
			}
		}
	}
	s := &Session{
		ID:         fmt.Sprintf("T%d", now.UnixNano()),
		LessonID:   "test",
		Title:      "题型测试",
		Subtitle:   fmt.Sprintf("%d 种题型", len(kinds)),
		Test:       true,
		Queue:      queue,
		Total:      len(queue),
		Started:    now,
		ShownAt:    now,
		Picked:     -1,
		MatchOpen:  -1,
		MatchOther: -1,
		MatchBad:   -1,
		Matched:    map[int]bool{},
		retries:    map[string]int{},
		expected:   map[string]bool{},
	}
	return s
}

// NewJumpSession builds a placement test over the words a learner would have
// met before a later part of a book. Passing it starts that part directly.
func NewJumpSession(words []string, prog *Progress, now time.Time, seed int) *Session {
	queue := plan(words, prog, now, seed, false)
	if len(queue) > 12 {
		queue = queue[:12]
	}
	s := &Session{
		ID:         fmt.Sprintf("J%d", now.UnixNano()),
		LessonID:   "jump",
		Title:      "跳级测试",
		Subtitle:   fmt.Sprintf("从 %d 个词中抽 %d 题 · 正确率 80%% 即可跳级", len(words), len(queue)),
		Jump:       true,
		Queue:      queue,
		Total:      len(queue),
		Started:    now,
		ShownAt:    now,
		Picked:     -1,
		MatchOpen:  -1,
		MatchOther: -1,
		MatchBad:   -1,
		Matched:    map[int]bool{},
		retries:    map[string]int{},
		expected:   map[string]bool{},
	}
	return s
}

// Pick chooses an option in the current exercise.
func (s *Session) Pick(i int) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer {
		return
	}
	if i < 0 || i >= len(ex.Options) {
		return
	}
	if ex.Kind == KindIntro {
		return
	}
	s.Picked = i
}

// ToggleToken adds or removes a piece of a sentence being built. A token
// can be used once, as a word bank does, so pressing one already placed
// takes it back to the bank.
func (s *Session) ToggleToken(i int) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer || ex.Kind != KindBuild {
		return
	}
	if i < 0 || i >= len(ex.Tokens) {
		return
	}
	if at := slices.Index(s.Built, i); at >= 0 {
		s.Built = slices.Delete(s.Built, at, at+1)
		return
	}
	s.Built = append(s.Built, i)
}

// Appended reports whether a bank token has been placed.
func (s *Session) Appended(i int) bool { return slices.Contains(s.Built, i) }

// InsertToken places a bank token at a slot in the line. A tap appends; a
// piece dragged straight from the bank lands where it was let go instead.
func (s *Session) InsertToken(i, at int) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer || ex.Kind != KindBuild {
		return
	}
	if i < 0 || i >= len(ex.Tokens) || slices.Contains(s.Built, i) {
		return
	}
	at = max(0, min(at, len(s.Built)))
	s.Built = slices.Insert(s.Built, at, i)
}

// BuiltSentence is the sentence as it reads so far.
func (s *Session) BuiltSentence() string {
	ex, ok := s.Current()
	if !ok {
		return ""
	}
	parts := make([]string, 0, len(s.Built))
	for _, i := range s.Built {
		if i >= 0 && i < len(ex.Tokens) {
			parts = append(parts, ex.Tokens[i])
		}
	}
	return strings.Join(parts, " ")
}

// MatchPick plays one cell of a matching exercise. Side 0 is the left
// column of words and side 1 the right column of meanings; cell numbers are
// rows on screen, and either column may be clicked first — the second pick
// resolves the pairing.
//
// A row on the right is only a position: the pair it carries is
// Shuffle[cell]. Pairing compares pair numbers, never rows.
func (s *Session) MatchPick(side, cell int) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer || ex.Kind != KindMatch {
		return
	}
	pair := cell
	if side == 1 {
		if cell < 0 || cell >= len(ex.Shuffle) {
			return
		}
		pair = ex.Shuffle[cell]
	}
	if pair < 0 || pair >= len(ex.Pairs) || s.Matched[pair] {
		return
	}

	if side == 0 {
		if s.MatchOpen == pair {
			s.MatchOpen = -1
			return
		}
		s.MatchOpen = pair
	} else {
		if s.MatchOther == pair {
			s.MatchOther = -1
			return
		}
		s.MatchOther = pair
	}

	// Nothing to compare until one cell from each column is chosen.
	if s.MatchOpen < 0 || s.MatchOther < 0 {
		return
	}

	if s.MatchOpen == s.MatchOther {
		s.Matched[s.MatchOpen] = true
		s.MatchFound++
		s.MatchOpen, s.MatchOther = -1, -1
		return
	}

	// A miss. The cell picked first stays chosen and the one just picked
	// is released, so trying again costs one click instead of two.
	s.MatchMiss++
	s.MatchBad, s.MatchBadSide, s.MatchBadAt = cell, side, time.Now()
	if side == 0 {
		s.MatchOpen = -1
	} else {
		s.MatchOther = -1
	}
}

// MatchComplete reports whether every pair has been found.
func (s *Session) MatchComplete() bool {
	ex, ok := s.Current()
	if !ok || ex.Kind != KindMatch {
		return false
	}
	return s.MatchFound >= len(ex.Pairs)
}

// PairAt is the pair a cell of a board shows, -1 for a cell off the board.
// The left column shows pair i at row i; the right column shows whatever
// Shuffle put there.
func PairAt(ex Exercise, side, cell int) int {
	if side == 0 {
		if cell < 0 || cell >= len(ex.Pairs) {
			return -1
		}
		return cell
	}
	if cell < 0 || cell >= len(ex.Shuffle) {
		return -1
	}
	return ex.Shuffle[cell]
}

// SolveMatch clears the board the one way it can be cleared. A matching
// exercise has exactly one solution, which makes it the one kind of question
// a test — or the screenshot harness — can answer without knowing anything
// about the learner.
func (s *Session) SolveMatch() {
	ex, ok := s.Current()
	if !ok || ex.Kind != KindMatch {
		return
	}
	// A half-made pick left over from a mis-pair would be read as the
	// first half of the next pair, so clearing a board starts from
	// nothing picked at all.
	s.MatchOpen, s.MatchOther = -1, -1
	for i := range ex.Pairs {
		if s.Matched[i] {
			continue
		}
		s.MatchPick(0, i)
		for k := range ex.Shuffle {
			if PairAt(ex, 1, k) == i {
				s.MatchPick(1, k)
				break
			}
		}
	}
}

// WrongWords lists the words the run got wrong, once each, in the order they
// were first missed. The result offers to practise them again, which is the
// only moment the mistakes are still worth anything.
func (s *Session) WrongWords() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(s.Answers))
	for _, a := range s.Answers {
		if a.Correct || a.WordID == "" || seen[a.WordID] || a.Kind == KindIntro {
			continue
		}
		seen[a.WordID] = true
		out = append(out, a.WordID)
	}
	return out
}

// CanSubmit reports whether the current answer is ready to be judged.
func (s *Session) CanSubmit() bool {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer {
		return false
	}
	switch ex.Kind {
	case KindIntro:
		return true
	case KindTypeEN:
		return strings.TrimSpace(s.Typed) != ""
	case KindBuild:
		return len(s.Built) > 0
	case KindMatch:
		return s.MatchComplete()
	default:
		return s.Picked >= 0
	}
}

// CorrectNow judges the current answer without recording it, so the view
// can show which option was right as soon as the learner commits.
func (s *Session) CorrectNow() bool {
	ex, ok := s.Current()
	if !ok {
		return false
	}
	switch ex.Kind {
	case KindIntro:
		return true
	case KindTypeEN:
		return norm(s.Typed) == norm(ex.AnswerText)
	case KindBuild:
		return norm(s.BuiltSentence()) == norm(strings.Join(ex.Solution, " "))
	case KindMatch:
		// A board is right when every pair is made. Mis-pairing on the
		// way is part of pairing, not a wrong answer: the board has one
		// solution, and a learner who found it found it. What the misses
		// cost is the grade below, which brings the words back sooner.
		return s.MatchComplete()
	default:
		return s.Picked == ex.Answer
	}
}

// Submit records the answer and moves the session into feedback.
//
// A miss costs more than a correct answer earns, in the only currency that
// matters here: time. The missed item is put back into the queue a few
// questions later, and the progress bar grows to show the extra work, so
// the learner sees that the lesson got longer rather than being told it did
// not.
func (s *Session) Submit(now time.Time) (Answer, bool) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer {
		return Answer{}, false
	}
	correct := s.CorrectNow()
	elapsed := now.Sub(s.ShownAt) - s.shownPaused - s.pausedNow(now)
	if elapsed < 0 {
		elapsed = 0
	}
	first := !ex.Retry && !s.expected[ex.WordID]
	if ex.Kind == KindMatch && s.MatchMiss > 0 {
		// A board cleared after a miss is still a pass, but it is not a
		// first-try recall: it earns the smaller experience share too.
		first = false
	}
	rating := GradeFor(correct, elapsed, ex.Kind.Expected(), first)
	// Pairing by elimination is not recall: a board finished after a miss
	// earns the next review sooner than one cleared without a stumble,
	// which is what makes a mistake cost something without costing the
	// exercise.
	if ex.Kind == KindMatch && s.MatchMiss > 0 && rating > Hard {
		rating = Hard
	}

	a := Answer{
		ExerciseID: ex.ID,
		WordID:     ex.WordID,
		Kind:       ex.Kind,
		Correct:    correct,
		FirstTry:   first,
		Elapsed:    elapsed,
		Rating:     rating,
		At:         now,
	}
	s.Answers = append(s.Answers, a)
	// A board is one exercise but four words: each pair is a word that was
	// retrieved, so each pair gets its own answer and its own card. One
	// stub for the board would leave the four words exactly where they
	// were.
	if ex.Kind == KindMatch && len(ex.PairWords) > 0 {
		s.Recorded = s.Recorded[:0]
		for _, w := range ex.PairWords {
			one := a
			one.WordID = w
			s.Recorded = append(s.Recorded, one)
		}
	} else {
		s.Recorded = append(s.Recorded[:0], a)
	}
	s.Done++
	if correct {
		s.Correct++
	} else {
		s.Wrong++
		if ex.Kind != KindIntro && s.retries[ex.WordID] < 2 {
			s.retries[ex.WordID]++
			retry := ex
			retry.ID = ex.ID + "·again"
			retry.Retry = true
			s.requeue(retry)
		}
	}
	s.Phase = PhaseFeedback
	return a, correct
}

// requeue puts an exercise a few places further on, which is close enough
// that the right answer is still warm and far enough that it takes a fresh
// retrieval rather than a parroted one.
func (s *Session) requeue(ex Exercise) {
	at := s.At + 4
	if at > len(s.Queue) {
		at = len(s.Queue)
	}
	s.Queue = slices.Insert(s.Queue, at, ex)
	s.Total++
	s.expected[ex.WordID] = true
}

// Skip leaves an introduction card without answering it. A card that asks
// nothing must not put a rating into the schedule, or a word would be
// counted as remembered before the learner has ever been asked about it.
func (s *Session) Skip(now time.Time) {
	ex, ok := s.Current()
	if !ok || s.Phase != PhaseAnswer {
		return
	}
	if ex.Kind != KindIntro {
		s.Submit(now)
		s.Advance(now)
		return
	}
	s.Done++
	s.next(now)
}

// DropWord takes a word out of the rest of the sitting. When a learner says
// they already know it, the questions still queued about it are exactly the
// teaching they declined; what is already behind the cursor is left alone.
func (s *Session) DropWord(id string) {
	if id == "" || s.Phase == PhaseDone {
		return
	}
	keep := s.Queue[:0]
	for i, ex := range s.Queue {
		if i >= s.At && ex.WordID == id {
			s.Total--
			continue
		}
		keep = append(keep, ex)
	}
	s.Queue = keep
	if s.At >= len(s.Queue) {
		s.Phase = PhaseDone
		return
	}
	// The exercise under the cursor may be a different one than the last
	// frame drew; clear the half-made answer so nothing carries over.
	s.Picked = -1
	s.Built = nil
	s.Typed = ""
	s.MatchOpen = -1
	s.MatchOther = -1
	s.Matched = map[int]bool{}
	s.MatchFound = 0
	s.MatchMiss = 0
	s.MatchBad = -1
	s.MatchBadSide = -1
	s.Recorded = s.Recorded[:0]
	s.shownPaused = 0
}

// next moves to the exercise after the current one, or finishes.
func (s *Session) next(now time.Time) {
	s.At++
	s.Picked = -1
	s.Built = nil
	s.Typed = ""
	s.MatchOpen = -1
	s.MatchOther = -1
	s.Matched = map[int]bool{}
	s.MatchFound = 0
	s.MatchMiss = 0
	s.MatchBad = -1
	s.MatchBadSide = -1
	s.Recorded = s.Recorded[:0]
	// A pause that spans the move belongs to the old question; the new
	// question starts its own clock from now.
	if !s.pausedAt.IsZero() {
		if d := now.Sub(s.pausedAt); d > 0 {
			s.pausedTotal += d
		}
		s.pausedAt = now
	}
	s.shownPaused = 0
	s.ShownAt = now
	if s.At >= len(s.Queue) {
		s.Phase = PhaseDone
		return
	}
	s.Phase = PhaseAnswer
}

// Advance leaves feedback and shows the next exercise, or finishes.
func (s *Session) Advance(now time.Time) {
	if s.Phase != PhaseFeedback {
		return
	}
	s.next(now)
}

// Pause stops the answer clock while the window is not in front, so a
// phone call or another app does not turn a quick recall into a slow one.
func (s *Session) Pause(now time.Time) {
	if s.pausedAt.IsZero() {
		s.pausedAt = now
	}
}

// Resume restarts the answer clock after a pause.
func (s *Session) Resume(now time.Time) {
	if s.pausedAt.IsZero() {
		return
	}
	if d := now.Sub(s.pausedAt); d > 0 {
		s.pausedTotal += d
		s.shownPaused += d
	}
	s.pausedAt = time.Time{}
}

// pausedNow is the part of the current pause that has already elapsed.
func (s *Session) pausedNow(now time.Time) time.Duration {
	if s.pausedAt.IsZero() || !now.After(s.pausedAt) {
		return 0
	}
	return now.Sub(s.pausedAt)
}

// Elapsed is how long the session has run, away time excluded.
func (s *Session) Elapsed(now time.Time) time.Duration {
	d := now.Sub(s.Started) - s.pausedTotal - s.pausedNow(now)
	if d < 0 {
		return 0
	}
	return d
}

// Words lists the vocabulary the session touched, in first-seen order.
func (s *Session) Words() []string {
	var out []string
	for _, ex := range s.Queue {
		if ex.WordID == "" {
			continue
		}
		if !slices.Contains(out, ex.WordID) {
			out = append(out, ex.WordID)
		}
	}
	return out
}

// RequeueCurrent puts the exercise just answered back on the queue, for a
// learner who says it was too hard. The words come round again in this
// sitting rather than whenever the schedule would have brought them.
func (s *Session) RequeueCurrent() bool {
	ex, ok := s.Current()
	if !ok {
		return false
	}
	if s.retries == nil {
		s.retries = map[string]int{}
	}
	if s.retries[ex.WordID] >= 3 {
		return false
	}
	s.retries[ex.WordID]++
	again := ex
	again.ID = ex.ID + "·hard"
	again.Retry = true
	s.requeue(again)
	return true
}
