package domain

import (
	"strings"
	"sync"
)

// The word levels a listening line is coloured by.
//
// The question is one question per word: which book would I meet this in?
// The answer is the earliest book of the ladder below that holds it, and the
// whole of the algorithm is these four steps:
//
//  1. Build the ladder index once, lazily: every headword of every graded
//     book, lower-cased, mapped to that book's rung. Because the books are
//     read in the order a learner meets them, the first book to claim a word
//     keeps it — a word in both a junior and a GRE list is a junior word.
//  2. Cut the line into tokens: letters and apostrophes are one word,
//     everything else is the quiet run between words. A token of fewer than
//     two letters is not classified at all: colouring every article turns the
//     aid into confetti.
//  3. Look the token up as written. If it is not there, fold it back the way
//     the shelf's own lemmatizer does — "encodings" to "encoding", irregular
//     forms, contractions — and try again, including one second layer for a
//     form built on a form ("surprisingly" -> "surprising" -> "surprise").
//     When two restorations are both real words (a short verb and the same
//     verb with its last consonant doubled), the earlier rung wins.
//  4. What is still unresolved is 超纲: a real word no graded book holds.
//
// The work is shaped for a frame that repaints while a lesson plays: the
// index is built once per run, and a lesson's lines are cut once when the
// lesson changes, never per frame. See Classify and Segments.
const (
	LevelJunior = iota
	LevelSenior
	LevelCET4
	LevelCET6
	LevelPostgrad
	LevelTOEFL
	LevelGRE
	LevelBeyond
	// LevelNone is punctuation, a number, or a one-letter word: there is
	// nothing to classify and nothing to colour.
	LevelNone = -1
)

// LevelNames are the labels the interface shows, in the same order as the
// constants above. The last is the group for words no book holds.
var LevelNames = [8]string{"初中", "高中", "四级", "六级", "考研", "托福", "GRE", "超纲"}

// levelBooks is the ladder. Books of the same rung are read together, and
// the order is the order of first meeting: intro and 中考 before 高考, and
// 雅思 beside 托福 because they ask for the same vocabulary.
var levelBooks = []struct {
	level int
	ids   []string
}{
	{LevelJunior, []string{"intro", "zhongkaohexin"}},
	{LevelSenior, []string{"gaokao3500"}},
	{LevelCET4, []string{"cet4"}},
	{LevelCET6, []string{"cet6"}},
	{LevelPostgrad, []string{"kaoyan"}},
	{LevelTOEFL, []string{"toefl", "ielts"}},
	{LevelGRE, []string{"gre", "gmat"}},
}

var (
	levelOnce  sync.Once
	levelIndex map[string]int
	levelWord  map[string]string
)

func buildLevels() {
	levelIndex = make(map[string]int, 30000)
	levelWord = make(map[string]string, 30000)
	for _, rung := range levelBooks {
		for _, book := range rung.ids {
			for _, idx := range bookList[book] {
				en := words[idx].EN
				key := strings.ToLower(en)
				if key == "" {
					continue
				}
				if _, ok := levelIndex[key]; ok {
					continue
				}
				levelIndex[key] = rung.level
				levelWord[key] = en
			}
		}
	}
}

// Classify finds the rung a word belongs to. It returns LevelBeyond for a
// word no book holds, and the canonical headword when one was found.
//
// The token is tried as written first, then through the lemmatizer: a
// sentence says "encodings", and the shelf holds "encode". The lemmatizer
// trades a handful of rare ambiguities for never leaving a common inflection
// grey, which is the right trade for a reading aid.
func Classify(token string) (int, string) {
	levelOnce.Do(buildLevels)
	low := CleanToken(token)
	if low == "" {
		return LevelBeyond, ""
	}
	if lvl, ok := levelIndex[low]; ok {
		return lvl, levelWord[low]
	}
	cands := levelCandidates(low)
	// A candidate and the same candidate with its last consonant doubled
	// are both plausible restorations of a short verb (put/putt, cod/code).
	// If both are real words, the earlier level wins; that is the only
	// choice a plain "longest first" cannot make.
	loser := map[string]bool{}
	for _, a := range cands {
		last := a[len(a)-1]
		if strings.ContainsRune("aeiou", rune(last)) {
			continue
		}
		b := a + string(last)
		if indexHas(a) && indexHas(b) {
			if levelIndex[b] < levelIndex[a] {
				loser[a] = true
			} else {
				loser[b] = true
			}
		}
	}
	for _, cand := range cands {
		if loser[cand] {
			continue
		}
		if lvl, ok := levelIndex[cand]; ok {
			return lvl, levelWord[cand]
		}
	}
	return LevelBeyond, ""
}

func indexHas(w string) bool {
	_, ok := levelIndex[w]
	return ok
}

// Segment is one piece of a line: either a word that can be classified and
// touched, or the punctuation and space between words.
type Segment struct {
	Text  string
	Level int
	// Word is the headword to open when the segment is selected; empty for
	// punctuation and for a word no book holds.
	Word string
}

// Word reports whether the segment is a word worth colouring and touching.
func (s Segment) Wordish() bool { return s.Level != LevelNone }

// Segments cuts a subtitle line into renderable pieces, keeping every byte of
// the original text. Letters and apostrophes are a word; everything else is
// the quiet run between them, coalesced so a line of commas is one element.
//
// A one-letter token is left quiet: "a" and "I" are words, but colouring
// every article in a sentence turns the aid into confetti.
func Segments(line string) []Segment {
	out := make([]Segment, 0, 20)
	plain := func(s string) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Level == LevelNone {
			out[n-1].Text += s
			return
		}
		out = append(out, Segment{Text: s, Level: LevelNone})
	}
	for i := 0; i < len(line); {
		if isWordByte(line[i]) {
			j, letters := i, 0
			for j < len(line) && isWordByte(line[j]) {
				if line[j] != '\'' {
					letters++
				}
				j++
			}
			tok := line[i:j]
			if letters < 2 {
				plain(tok)
			} else {
				lvl, word := Classify(tok)
				out = append(out, Segment{Text: tok, Level: lvl, Word: word})
			}
			i = j
			continue
		}
		j := i
		for j < len(line) && !isWordByte(line[j]) {
			j++
		}
		plain(line[i:j])
		i = j
	}
	return out
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '\''
}

// levelCandidates reuses the shelf's own fold-back rules, plus a second
// layer for a form built on a form: surprisingly -> surprising -> surprise.
// The order is the natural stem first, which is what keeps coding from
// settling on cod.
func levelCandidates(tok string) []string {
	seen := map[string]bool{tok: true}
	out := make([]string, 0, 12)
	add := func(s string) {
		if len(s) < 2 || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	addAll := func(word string) {
		for _, base := range lemmaCandidates(word) {
			add(base)
		}
		if base, ok := irregular[word]; ok {
			add(base)
		}
		if base, ok := contraction(word); ok {
			add(base)
		}
	}
	addAll(tok)
	first := append([]string(nil), out...)
	for _, cand := range first {
		if len(cand) >= 4 {
			addAll(cand)
		}
	}
	return out
}
