package domain

import (
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Kind is the shape of an exercise. The set is deliberately small: each
// kind asks for the word in a different direction, so the learner meets it
// as a meaning, as a sound, as a written form and as a piece of a sentence.
type Kind int

// The exercise kinds, roughly from receptive to productive.
const (
	// KindIntro shows a word for the first time: headword, sound,
	// meaning, and one sentence it lives in. No answer is asked.
	KindIntro Kind = iota
	// KindChooseZH asks what a word means.
	KindChooseZH
	// KindChooseEN asks which word carries a meaning.
	KindChooseEN
	// KindListen plays the word and asks which one was said.
	KindListen
	// KindTypeEN asks the learner to produce the spelling.
	KindTypeEN
	// KindFill blanks a word out of a sentence.
	KindFill
	// KindBuild asks the learner to put a sentence together.
	KindBuild
	// KindMatch asks the learner to pair four words with their meanings.
	KindMatch
	// KindSentenceZH shows an English sentence and asks which Chinese one
	// says the same thing. It is the only kind that asks about a whole
	// sentence rather than a word, which is where comprehension actually
	// lives.
	KindSentenceZH
)

// AllKinds is every kind in the order the test page lists them.
var AllKinds = []Kind{
	KindIntro, KindChooseZH, KindChooseEN, KindListen, KindTypeEN,
	KindFill, KindBuild, KindMatch, KindSentenceZH,
}

// KindName is the short name a test page puts on a card.
func (k Kind) KindName() string {
	switch k {
	case KindIntro:
		return "新词认识"
	case KindChooseZH:
		return "英译中"
	case KindChooseEN:
		return "中译英"
	case KindListen:
		return "听音选词"
	case KindTypeEN:
		return "拼写"
	case KindFill:
		return "句子填空"
	case KindBuild:
		return "造句"
	case KindMatch:
		return "连线配对"
	case KindSentenceZH:
		return "句意理解"
	}
	return ""
}

// KindNote is one line a test card uses to say what the kind asks.
func (k Kind) KindNote() string {
	switch k {
	case KindIntro:
		return "先认识：词、音标、释义和一句例句"
	case KindChooseZH:
		return "看英文词，选出中文意思"
	case KindChooseEN:
		return "看中文，选出英文词"
	case KindListen:
		return "只听声音，选出听到的词"
	case KindTypeEN:
		return "看中文和音标，把单词写出来"
	case KindFill:
		return "句子缺一个词，从四个里选"
	case KindBuild:
		return "把打乱的词片排成一句话"
	case KindMatch:
		return "四个词和四个释义一一配对"
	case KindSentenceZH:
		return "看英文句子，选出正确的中文"
	}
	return ""
}

// Instruction is the line above an exercise.
func (k Kind) Instruction() string {
	switch k {
	case KindIntro:
		return "新词"
	case KindChooseZH:
		return "这个词是什么意思？"
	case KindChooseEN:
		return "用英语怎么说？"
	case KindListen:
		return "听，然后选出你听到的词"
	case KindTypeEN:
		return "把它写出来"
	case KindFill:
		return "填空"
	case KindBuild:
		return "把句子排好"
	case KindMatch:
		return "配对"
	case KindSentenceZH:
		return "这句话是什么意思？"
	}
	return ""
}

// Expected is how long the kind usually takes, which the grader compares an
// answer against to tell instant recall from a laboured one.
func (k Kind) Expected() time.Duration {
	switch k {
	case KindListen:
		return 8 * time.Second
	case KindTypeEN:
		return 14 * time.Second
	case KindBuild:
		return 18 * time.Second
	case KindMatch:
		return 24 * time.Second
	case KindSentenceZH:
		return 12 * time.Second
	case KindFill:
		return 9 * time.Second
	default:
		return 7 * time.Second
	}
}

// Option is one choice in an exercise.
type Option struct {
	Text string
	// Sub is a second line, used for the phonetic hint under a headword.
	Sub string
	// WordID links the option back to the vocabulary.
	WordID string
}

// Pair is one left-to-right match in a matching exercise.
type Pair struct {
	Left  string
	Right string
}

// Exercise is one question, fully built before it is shown. Nothing about
// it is generated while the interface draws: the view is rebuilt on every
// frame, so every random choice a lesson makes is made once, here.
type Exercise struct {
	ID     string
	Kind   Kind
	WordID string

	// Head is the large text the exercise shows, if any.
	Head string
	// Sub is the line under it, usually the phonetic spelling.
	Sub string
	// Body is supporting text, as the sentence a fill blanks.
	Body string

	Options []Option
	Answer  int

	// AnswerText is what a typed answer must equal, case and outer
	// punctuation aside.
	AnswerText string

	// Tokens are the pieces a build exercise offers, in the order shown,
	// and Solution the order that reads.
	Tokens   []string
	Solution []string

	// Pairs is a matching board's word-and-meaning pairs, and Shuffle is
	// the row each meaning is dealt to, as indices into Pairs. Identity
	// stays in Pairs: the order is only where a thing sits on screen.
	Pairs   []Pair
	Shuffle []int
	// PairWords are the words a board pairs, in pair order. One board is
	// four words retrieved, so each of them is graded when the board is
	// answered; without them a board would leave every card untouched.
	PairWords []string

	// Say is what the voice reads when the exercise opens.
	Say string
	// Retry marks a queued second chance at an item missed earlier.
	Retry bool
}

// Answer records what the learner did with one exercise.
type Answer struct {
	ExerciseID string
	WordID     string
	Kind       Kind
	Correct    bool
	FirstTry   bool
	Elapsed    time.Duration
	Rating     Rating
	At         time.Time
}

// Phase is where a session stands between two exercises.
type Phase int

// The phases of a session.
const (
	// PhaseAnswer is waiting for an answer.
	PhaseAnswer Phase = iota
	// PhaseFeedback has the answer and shows what came of it.
	PhaseFeedback
	// PhaseDone has nothing left to answer.
	PhaseDone
)

// Session is one run through a lesson or a review. Everything the view
// shows comes from here, and every change the learner makes lands here, so
// the interface stays a pure drawing of this value.
type Session struct {
	ID       string
	LessonID string
	Title    string
	Subtitle string
	Review   bool
	// Test marks a run built to look at the question kinds themselves. It
	// never touches the learner's schedule or their lesson record.
	Test bool
	// Jump marks a placement test taken to start a later part of a book.
	Jump bool

	Queue []Exercise
	At    int
	// Total is how many exercises completing the session takes. It grows
	// when an item is missed: the missed item comes back, and the bar
	// shows that honestly rather than pretending the lesson is shorter.
	Total int
	Done  int

	Correct int
	Wrong   int

	Started time.Time
	ShownAt time.Time
	// pausedAt, pausedTotal and shownPaused keep the answer clock honest
	// while the window is in the background. pausedTotal is the whole
	// sitting, shownPaused the current question.
	pausedAt    time.Time
	pausedTotal time.Duration
	shownPaused time.Duration
	Answers     []Answer
	// Recorded is what the last Submit is worth to the schedule: the
	// answer itself, or one answer per pair for a board. The view folds
	// exactly these into the record.
	Recorded []Answer

	Phase Phase

	// Picked is the option the learner chose, -1 before they choose.
	Picked int
	// Built is the order of tokens chosen in a build exercise, as indices
	// into the current exercise's Tokens.
	Built []int
	// Typed is the text of a typed answer.
	Typed string

	// A matching exercise is played one cell at a time from either
	// column, so each side keeps its own pick and its own set of cells
	// already used.
	//
	// MatchOpen is the word picked on the left and MatchOther the meaning
	// picked on the right, both -1 for none. LeftDone and RightDone hold
	// the cells of each column that are already paired — kept per side
	// because index 2 on the left and index 2 on the right are different
	// words, and a single map would cross them.
	MatchOpen  int
	MatchOther int
	// Matched holds the pairs already found, by pair number.
	Matched map[int]bool
	// MatchFound counts the pairs made, which is what decides the board
	// is finished.
	MatchFound int
	MatchMiss  int
	// MatchBad is the cell of the last wrong pairing and MatchBadAt when
	// it was made, so the view can flash the miss the moment it happens
	// instead of staying silent until the end.
	MatchBad int
	// MatchBadSide is which column read the miss, so only that cell
	// flashes rather than both cells that share the index.
	MatchBadSide int
	MatchBadAt   time.Time

	// retries counts how often an item has been queued again, capping the
	// repeats so a persistent miss cannot loop forever.
	retries map[string]int
	// expected gates the auto-grade, so a retried item cannot be graded
	// Easy just because the answer was just seen.
	expected map[string]bool
}

// Current returns the exercise being answered.
func (s *Session) Current() (Exercise, bool) {
	if s.At < 0 || s.At >= len(s.Queue) {
		return Exercise{}, false
	}
	return s.Queue[s.At], true
}

// Progress is how much of the session is finished, from 0 to 1.
func (s *Session) Progress() float32 {
	if s.Total <= 0 {
		return 0
	}
	return min(1, float32(s.Done)/float32(s.Total))
}

// Accuracy is the share of answers that were right.
func (s *Session) Accuracy() float32 {
	n := s.Correct + s.Wrong
	if n == 0 {
		return 0
	}
	return float32(s.Correct) / float32(n)
}

// tierKinds is the menu a word at a tier is asked from. Which two or three
// it actually gets is drawn at random, so two sittings over the same words
// do not ask the same questions in the same order.
var tierKinds = map[int][]Kind{
	0: {KindChooseZH, KindListen, KindSentenceZH},
	1: {KindChooseEN, KindListen, KindFill, KindSentenceZH},
	2: {KindFill, KindTypeEN, KindBuild, KindSentenceZH, KindChooseEN},
	3: {KindTypeEN, KindBuild, KindSentenceZH, KindFill},
}

// plan builds the exercise list for a set of words at a level.
//
// The shape follows the words and then lets chance do the rest. A word is
// asked from two or three directions, the questions are shuffled, and the
// lesson is then checked for the kinds it should never be without: spelling,
// a sentence, a sentence to build, and one odd one out. That is what keeps a
// sitting varied without letting a whole kind go missing.
func plan(words []string, prog *Progress, now time.Time, seed int, withIntro bool) []Exercise {
	rng := rand.New(rand.NewSource(int64(seed) + 7))
	intros := make([]Exercise, 0, len(words))
	pool := make([]Exercise, 0, len(words)*3)
	seen := map[Kind]bool{}
	count := map[string]int{}
	n := 0

	// The same lesson should not be walked in the same order every sitting.
	// The set of words is fixed by the course, but which one opens the sitting
	// is the session's own draw — deterministic per run, different the next.
	order := append([]string(nil), words...)
	rng.Shuffle(len(order), func(a, b int) { order[a], order[b] = order[b], order[a] })

	for i, id := range order {
		w := MustWord(id)
		if w.EN == "" {
			continue
		}
		tier := prog.Tier(id, now)
		if withIntro && tier == 0 {
			if ex, ok := buildExercise(KindIntro, w, seed+n*13); ok {
				intros = append(intros, ex)
				n++
			}
		}

		kinds := append([]Kind(nil), tierKinds[tier]...)
		rng.Shuffle(len(kinds), func(a, b int) { kinds[a], kinds[b] = kinds[b], kinds[a] })
		take := 2 + rng.Intn(2)
		for _, k := range kinds[:min(take, len(kinds))] {
			if ex, ok := buildExercise(k, w, seed+n*13+i*7); ok {
				pool = append(pool, ex)
				seen[k] = true
				count[id]++
				n++
			}
		}
	}

	// Four kinds are the backbone of a lesson. If chance left one out, the
	// first word that can carry it supplies it: a learner should never
	// finish a lesson without having produced a word, read a sentence, put
	// one together, or told four words apart.
	for _, k := range []Kind{KindTypeEN, KindSentenceZH, KindBuild} {
		if seen[k] {
			continue
		}
		// Spread the backbone over the words: the word carrying the fewest
		// questions gets the next one, so a single word with a sentence
		// does not end up as half the lesson.
		backbone := append([]string(nil), order...)
		sort.SliceStable(backbone, func(a, b int) bool { return count[backbone[a]] < count[backbone[b]] })
		for _, id := range backbone {
			if ex, ok := buildExercise(k, MustWord(id), seed+n*13); ok {
				pool = append(pool, ex)
				seen[k] = true
				count[id]++
				n++
				break
			}
		}
	}

	rng.Shuffle(len(pool), func(a, b int) { pool[a], pool[b] = pool[b], pool[a] })
	// The new words are the lesson's opening, and they are introduced from
	// the easiest one: a word a learner can already half-read is the right
	// first thing to be shown.
	sort.SliceStable(intros, func(a, b int) bool {
		wa, wb := WordDifficulty(MustWord(intros[a].WordID)), WordDifficulty(MustWord(intros[b].WordID))
		if wa != wb {
			return wa < wb
		}
		return intros[a].WordID < intros[b].WordID
	})
	lastWord := ""
	if len(intros) > 0 {
		lastWord = intros[len(intros)-1].WordID
	}
	arrange(pool, lastWord)
	ladderSentences(pool)
	queue := append(intros, pool...)
	fixAdjacent(queue)
	return queue
}

// fixAdjacent is the last guard against a word twice in a row. arrange and
// the sentence ladder both try to avoid it, but each has a moment where the
// only piece left is the one just placed. One trade with any exercise about a
// different word settles it, and the trade is checked in both of its new
// places, so it cannot create the pair it was fixing.
func fixAdjacent(q []Exercise) {
	swapOK := func(i, j int) bool {
		q[i], q[j] = q[j], q[i]
		for _, p := range []int{i, j} {
			if q[p].WordID == "" {
				continue
			}
			if p > 0 && q[p].WordID == q[p-1].WordID {
				q[i], q[j] = q[j], q[i]
				return false
			}
			if p+1 < len(q) && q[p].WordID == q[p+1].WordID {
				q[i], q[j] = q[j], q[i]
				return false
			}
		}
		return true
	}
	for i := 1; i < len(q); i++ {
		if q[i].WordID == "" || q[i].WordID != q[i-1].WordID {
			continue
		}
		for j := 0; j < len(q); j++ {
			if j == i || j == i-1 || q[j].WordID == "" || q[j].WordID == q[i].WordID {
				continue
			}
			if swapOK(i, j) {
				break
			}
		}
	}
}

// sentenceWeight is how much reading a sentence asks for: its length, and a
// little more for a fill, which asks the learner to choose a word inside it.
// It is the only difficulty the exercise itself carries; the word behind it
// was already placed by the path.
func sentenceWeight(ex Exercise) int {
	switch ex.Kind {
	case KindBuild:
		return len(ex.Solution)
	case KindSentenceZH:
		return len(Tokens(ex.Head))
	case KindFill:
		return len(Tokens(ex.Head)) + 1
	}
	return 0
}

// ladderSentences makes the sentence questions climb. They keep the places
// the lesson gave them — so a sentence is still surrounded by words, not
// gathered at the front — but the earliest sentence slot takes the shortest
// sentence, and the last takes the longest. A learner meets the easy sentence
// before the hard one, which is the difference between reading practice and a
// comprehension test.
//
// The place matters as much as the order: a sentence may only move into a
// slot whose neighbours are about different words, which is the rule
// arrange() has already kept. If no ordering can satisfy that, the original
// deal is left alone, because a word asked twice in a row is worse than a
// sentence ladder that leans a little.
func ladderSentences(q []Exercise) {
	var slots []int
	for i := range q {
		if sentenceWeight(q[i]) > 0 {
			slots = append(slots, i)
		}
	}
	if len(slots) < 2 {
		return
	}
	original := make([]Exercise, len(slots))
	picked := make([]Exercise, len(slots))
	for k, at := range slots {
		original[k], picked[k] = q[at], q[at]
	}
	sort.SliceStable(picked, func(a, b int) bool {
		wa, wb := sentenceWeight(picked[a]), sentenceWeight(picked[b])
		if wa != wb {
			return wa < wb
		}
		return picked[a].WordID < picked[b].WordID
	})
	used := make([]bool, len(picked))
	for _, at := range slots {
		choose := -1
		for k := range picked {
			if used[k] {
				continue
			}
			w := picked[k].WordID
			if at > 0 && q[at-1].WordID == w {
				continue
			}
			if at+1 < len(q) && q[at+1].WordID == w {
				continue
			}
			choose = k
			break
		}
		if choose < 0 {
			for k, back := range slots {
				q[back] = original[k]
			}
			return
		}
		q[at] = picked[choose]
		used[choose] = true
	}
}

// arrange deals questions so that no two neighbours are about the same
// word. The word with the most questions left is taken whenever it is not
// the word just placed, which is exactly the rhythm that keeps a frequent
// word from clumping; a repeated kind is only avoided when there is a
// choice, because a word said twice in a row is the part a learner feels.
func arrange(q []Exercise, lastWord string) {
	left := append([]Exercise{}, q...)
	count := map[string]int{}
	for _, ex := range q {
		if ex.WordID != "" {
			count[ex.WordID]++
		}
	}
	lastKind := Kind(-1)
	out := make([]Exercise, 0, len(q))
	for len(left) > 0 {
		best, bestScore := -1, -1<<30
		for i, ex := range left {
			if ex.WordID != "" && ex.WordID == lastWord && len(left) > 1 {
				continue
			}
			score := 0
			if ex.WordID != "" {
				score = count[ex.WordID] * 10
			}
			if ex.Kind != lastKind {
				score += 5
			}
			if score > bestScore {
				best, bestScore = i, score
			}
		}
		if best < 0 {
			best = 0
		}
		ex := left[best]
		out = append(out, ex)
		if ex.WordID != "" {
			count[ex.WordID]--
		}
		lastWord, lastKind = ex.WordID, ex.Kind
		left = append(left[:best], left[best+1:]...)
	}
	copy(q, out)
}

// planMatch inserts one matching exercise, which works best as a warm-up
// over words the learner has already met in this lesson.
func planMatch(words []string, seed int) (Exercise, bool) {
	if len(words) < 4 {
		return Exercise{}, false
	}
	var pairs []Pair
	for i := 0; i < 4 && i < len(words); i++ {
		w := MustWord(words[i])
		if w.EN == "" {
			continue
		}
		pairs = append(pairs, Pair{Left: w.EN, Right: w.ZH})
	}
	if len(pairs) < 4 {
		return Exercise{}, false
	}
	// Shuffle where the meanings sit, never which word they belong to. A
	// pair keeps its identity in Pairs; Shuffle only decides the row the
	// meaning is dealt to, so the board cannot be dealt into a state with
	// no right answer.
	order := make([]int, len(pairs))
	for i := range order {
		order[i] = i
	}
	for i := len(order) - 1; i > 0; i-- {
		j := (seed*11 + i*5) % (i + 1)
		order[i], order[j] = order[j], order[i]
	}
	boardWords := make([]string, len(pairs))
	for i, p := range pairs {
		boardWords[i] = p.Left
	}
	return Exercise{
		ID:        fmt.Sprintf("m%d", seed),
		Kind:      KindMatch,
		Pairs:     pairs,
		PairWords: boardWords,
		Shuffle:   order,
		Answer:    0,
	}, true
}

// buildExercise makes one exercise for a word, or reports that the word
// cannot carry that kind of question.
func buildExercise(k Kind, w Word, seed int) (Exercise, bool) {
	ex := Exercise{
		ID:     fmt.Sprintf("%s·%d·%d", w.EN, int(k), seed),
		Kind:   k,
		WordID: w.EN,
	}
	switch k {
	case KindIntro:
		ex.Head = w.EN
		ex.Sub = w.IPA
		ex.Body = w.Example
		ex.Say = w.EN
	case KindChooseZH:
		ex.Head = w.EN
		ex.Sub = w.IPA
		opts := []Option{{Text: w.ZH, WordID: w.EN}}
		for _, d := range distractorsWithLookalike(w, 3, seed) {
			opts = append(opts, Option{Text: d.ZH, WordID: d.EN})
		}
		if len(opts) < 3 {
			return ex, false
		}
		ex.Options, ex.Answer = shuffleOptions(opts, seed)
		ex.Say = w.EN
	case KindChooseEN:
		ex.Head = w.ZH
		ex.Sub = w.POS
		opts := []Option{{Text: w.EN, WordID: w.EN}}
		for _, d := range distractorsWithLookalike(w, 3, seed) {
			opts = append(opts, Option{Text: d.EN, WordID: d.EN})
		}
		if len(opts) < 3 {
			return ex, false
		}
		ex.Options, ex.Answer = shuffleOptions(opts, seed)
	case KindListen:
		ex.Say = w.EN
		ex.Sub = "点击喇叭再听一次"
		opts := []Option{{Text: w.EN, WordID: w.EN}}
		for _, d := range distractorsWithLookalike(w, 3, seed) {
			opts = append(opts, Option{Text: d.EN, WordID: d.EN})
		}
		if len(opts) < 3 {
			return ex, false
		}
		ex.Options, ex.Answer = shuffleOptions(opts, seed)
	case KindSentenceZH:
		// A sentence the word lives in, and four Chinese sentences to
		// choose from. The other three are real translations of other
		// entries, never invented: a made-up wrong sentence would be a
		// grammar lesson hiding inside a vocabulary question. They are
		// drawn from examples of similar length and the same part of speech
		// so the question tests comprehension rather than counting words.
		if !ExampleFits(w) {
			return ex, false
		}
		ex.Head = w.Example
		ex.AnswerText = w.ExampleZH
		ex.Say = w.Example
		opts := []Option{{Text: w.ExampleZH, WordID: w.EN}}
		for _, d := range ExampleDistractors(w, 3, seed) {
			opts = append(opts, Option{Text: d.ExampleZH, WordID: d.EN})
		}
		if len(opts) < 4 {
			for _, d := range Distractors(w, 12, seed) {
				if d.ExampleZH == "" || d.ExampleZH == w.ExampleZH {
					continue
				}
				dup := false
				for _, o := range opts {
					if o.Text == d.ExampleZH {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				opts = append(opts, Option{Text: d.ExampleZH, WordID: d.EN})
				if len(opts) >= 4 {
					break
				}
			}
		}
		if len(opts) < 3 {
			return ex, false
		}
		ex.Options, ex.Answer = shuffleOptions(opts, seed)
	case KindTypeEN:
		ex.Head = w.ZH
		ex.Sub = w.POS + " · " + w.IPA
		ex.AnswerText = w.EN
		ex.Say = w.EN
	case KindFill:
		if !ExampleFits(w) {
			return ex, false
		}
		blanked, answer, ok := blank(w.Example, w.EN)
		if !ok {
			return ex, false
		}
		ex.Head = blanked
		ex.Body = w.ExampleZH
		ex.AnswerText = answer
		opts := []Option{{Text: answer, WordID: w.EN}}
		if !strings.EqualFold(answer, w.EN) {
			// The sentence uses an inflected form: the base form is the
			// most instructive wrong option, so it takes one slot.
			opts = append(opts, Option{Text: w.EN, WordID: w.EN + "·base"})
		}
		for _, d := range distractorsWithLookalike(w, 3, seed) {
			if len(opts) >= 4 {
				break
			}
			if strings.EqualFold(d.EN, answer) {
				continue
			}
			opts = append(opts, Option{Text: d.EN, WordID: d.EN})
		}
		if len(opts) < 3 {
			return ex, false
		}
		ex.Options, ex.Answer = shuffleOptions(opts, seed)
		ex.Say = w.Example
	case KindBuild:
		if !ExampleFits(w) {
			return ex, false
		}
		sol := Tokens(w.Example)
		if len(sol) < 4 || len(sol) > 9 {
			return ex, false
		}
		ex.Head = w.ExampleZH
		ex.Solution = sol
		ex.Tokens = shuffleTokens(sol, seed)
		ex.Say = w.Example
	default:
		return ex, false
	}
	return ex, true
}

// blank replaces the headword (or one of its inflected forms) in a
// sentence with a gap, keeping the punctuation that follows it. It returns
// the surface form the sentence actually uses, which is the answer for an
// inflected example: "She ___ English" wants "studies", not "study".
func blank(sentence, term string) (string, string, bool) {
	fields := Tokens(sentence)
	for i, f := range fields {
		if TokenMatchesWord(f, term) {
			surface := strings.Trim(f, ".,?!;:'\"“”")
			if strings.EqualFold(surface, term) {
				surface = term
			}
			fields[i] = "▁▁▁▁"
			out := strings.Join(fields, " ")
			// The pieces carry no punctuation, so the sentence's own full
			// stop is put back where it belongs: at the end of the line.
			if r := []rune(sentence); len(r) > 0 && strings.ContainsRune(".!?", r[len(r)-1]) {
				out += string(r[len(r)-1])
			}
			return out, surface, true
		}
	}
	return "", "", false
}

// exampleFits is the sentence gate: an example is only used for a sentence
// question when it is one short, self-contained sentence that actually
// contains the word, and whose translation mentions one of the word's own
// senses. That last test is what stops an idiom from being taught as the
// meaning of a plain noun: "That's cheating in my book." translates as
// "依我看那是欺骗。", which shares none of "书" with the word, so it is not a
// sentence about the word and is left out rather than explained mid-lesson.
func ExampleFits(w Word) bool {
	ex := strings.TrimSpace(w.Example)
	zh := strings.TrimSpace(w.ExampleZH)
	if ex == "" || zh == "" {
		return false
	}
	if len([]rune(zh)) < 3 || len([]rune(zh)) > 48 {
		return false
	}
	if strings.ContainsAny(ex, "\"“”") {
		return false
	}
	if !hasHeadword(ex, w.EN) {
		return false
	}
	return literalTranslation(w, zh)
}

// hasHeadword reports whether the sentence actually uses the word, rather
// than merely containing its letters inside another word. Inflected forms
// count: "She studies English" is an example of study, and excluding it
// used to hide a large share of the shelf's sentences from the sentence
// questions.
func hasHeadword(sentence, word string) bool {
	word = strings.TrimSpace(word)
	if word == "" {
		return false
	}
	if strings.Contains(word, " ") {
		return strings.Contains(strings.ToLower(sentence), strings.ToLower(word))
	}
	for _, tok := range Tokens(sentence) {
		if TokenMatchesWord(tok, word) {
			return true
		}
	}
	return false
}

// TokenMatchesWord reports whether one token of a sentence is the word or
// one of its inflected forms. The lookup table already knows the irregular
// and regular forms, so the sentence gate and the sentence highlight share
// one answer instead of keeping a second list of endings.
func TokenMatchesWord(token, word string) bool {
	word = strings.TrimSpace(word)
	if word == "" {
		return false
	}
	if strings.Contains(word, " ") {
		return strings.Contains(strings.ToLower(token), strings.ToLower(word))
	}
	clean := CleanToken(token)
	if clean == "" {
		return false
	}
	if strings.EqualFold(clean, word) {
		return true
	}
	if hit, ok := Resolve(clean); ok && strings.EqualFold(hit.Word.EN, word) {
		return true
	}
	return false
}

// ExampleDistractors picks the wrong Chinese sentences for a sentence
// question. They come from the same part of speech and level as the answer
// and are ordered by how close their length is to the right translation, so
// a learner cannot pick the answer by counting characters.
func ExampleDistractors(w Word, n, seed int) []Word {
	if n <= 0 || w.ExampleZH == "" {
		return nil
	}
	target := len([]rune(w.ExampleZH))
	pool := Distractors(w, max(24, n*8), seed)
	if len(pool) < n {
		pool = append(pool, Distractors(w, 12, seed)...)
	}
	seen := map[string]bool{w.ExampleZH: true}
	cands := make([]Word, 0, len(pool))
	for _, d := range pool {
		if d.ExampleZH == "" || d.EN == w.EN || seen[d.ExampleZH] {
			continue
		}
		if !ExampleFits(d) {
			continue
		}
		seen[d.ExampleZH] = true
		cands = append(cands, d)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		di := absInt(len([]rune(cands[i].ExampleZH)) - target)
		dj := absInt(len([]rune(cands[j].ExampleZH)) - target)
		if di != dj {
			return di < dj
		}
		return cands[i].EN < cands[j].EN
	})
	if len(cands) > n {
		cands = cands[:n]
	}
	return cands
}

// literalTranslation checks that the Chinese sentence is about one of the
// word's own senses. Function words are exempt: "of" or "the" have no content
// sense to find, and their examples are short enough to judge by eye.
func literalTranslation(w Word, zh string) bool {
	pos := strings.ToLower(w.POS)
	for _, p := range []string{"prep", "conj", "pron", "art", "det", "num", "aux", "part"} {
		if strings.HasPrefix(pos, p) {
			return true
		}
	}
	for _, key := range zhKeys(w.ZH) {
		if strings.Contains(zh, key) {
			return true
		}
	}
	return false
}

// zhKeys cuts a meaning into its Chinese sense words: punctuation and the
// part-of-speech abbreviations around them fall away, leaving the pieces a
// translation should share.
func zhKeys(zh string) []string {
	fields := strings.FieldsFunc(zh, func(r rune) bool {
		return !unicode.Is(unicode.Han, r)
	})
	out := make([]string, 0, 4)
	for _, f := range fields {
		n := len([]rune(f))
		if n >= 1 && n <= 6 {
			out = append(out, f)
		}
	}
	return out
}

// shuffleOptions mixes the choices with a seed, and reports where the right
// one landed.
func shuffleOptions(opts []Option, seed int) ([]Option, int) {
	out := slices.Clone(opts)
	answer := 0
	for i, o := range out {
		if o.WordID == opts[0].WordID {
			answer = i
			break
		}
	}
	for i := len(out) - 1; i > 0; i-- {
		j := (seed*13 + i*17) % (i + 1)
		out[i], out[j] = out[j], out[i]
	}
	for i, o := range out {
		if o.WordID == opts[0].WordID {
			answer = i
			break
		}
	}
	return out, answer
}

// shuffleTokens mixes the pieces of a sentence, never landing on the answer.
func shuffleTokens(sol []string, seed int) []string {
	out := slices.Clone(sol)
	for attempt := 0; attempt < 4; attempt++ {
		for i := len(out) - 1; i > 0; i-- {
			j := (seed*7 + attempt*3 + i*11) % (i + 1)
			out[i], out[j] = out[j], out[i]
		}
		if !slices.Equal(out, sol) {
			break
		}
	}
	return out
}

// norm strips the differences that should not count as a mistake when a
// learner types or builds a sentence.
func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, ".,?!;:…")
	return strings.Join(strings.Fields(s), " ")
}
