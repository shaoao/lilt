package domain

import (
	"sort"
	"time"
)

// 打字 keeps a light record of keyboard practice: the last runs, which are
// enough for a best, an average and a short trend, and per-key counts for the
// keyboard that shows where the hands hesitate. It is deliberately not tied to
// FSRS — a fast typist is not automatically a learner who remembers, and a
// slow one is not a learner who forgot — so typing never rewrites memory. The
// words it uses are still the learner's own words from the book or the due
// queue, which is what keeps the practice part of the same study.

// TypingRun is one finished round.
type TypingRun struct {
	// At is when the round ended, in Unix seconds, so a day's practice can be
	// counted without a second timeline.
	At int64 `json:"at"`
	// Mode is "word", "sentence" or "dictation".
	Mode string `json:"mode"`
	// Source is "lesson", "book" or "due": where the words came from.
	Source string `json:"source"`
	// Items is how many prompts were finished, and Chars how many answer
	// characters they held.
	Items int `json:"items"`
	Chars int `json:"chars"`
	// Errors counts the wrong characters typed, on the first attempt at each
	// position, not every backspace.
	Errors   int     `json:"errors"`
	Seconds  float64 `json:"seconds"`
	WPM      float64 `json:"wpm"`
	Accuracy float64 `json:"accuracy"`
}

// TypingKey is one key's history across runs: how often it was expected and
// how often the first attempt at it was wrong.
type TypingKey struct {
	Attempts int `json:"attempts"`
	Errors   int `json:"errors"`
}

// TypingWord is one word's typing history: how many times it was asked for,
// and how many of those sittings had a wrong key. It is what lets the shelf
// offer the words the hands keep missing, rather than a generic random round.
type TypingWord struct {
	Attempts int `json:"attempts"`
	Errors   int `json:"errors"`
}

// TypingWeak is one word that has been missed, with its count, for the shelf.
type TypingWeak struct {
	Word     string
	Attempts int
	Errors   int
}

// TypingRecord is the typing half of the learner's record.
type TypingRecord struct {
	// Runs keeps the last eighty rounds: enough for a trend, bounded so a
	// daily habit does not grow the record without end.
	Runs []TypingRun `json:"runs,omitempty"`
	// Keys is keyed by the character that was expected, lower-cased.
	Keys map[string]TypingKey `json:"keys,omitempty"`
	// Words is keyed by the English word that was asked for. A word counts as
	// missed when a sitting on it had any wrong key.
	Words map[string]TypingWord `json:"words,omitempty"`
	// Groups is the whole-book typing progress: which 20-word groups of each
	// book are done, and where to continue. It never touches lessons.
	Groups map[string]TypingBookGroup `json:"groups,omitempty"`
}

// TypingRuns returns the recorded rounds, oldest first.
func (p *Progress) TypingRuns() []TypingRun { return p.Typing.Runs }

// AddTypingRun banks one round. It contributes to the typing timeline, the
// per-key totals and the per-word record, but never to Cards: keyboard speed
// is not a memory rating.
func (p *Progress) AddTypingRun(run TypingRun, keys map[string]TypingKey,
	words map[string]TypingWord, seconds float64) {
	if p.Typing.Keys == nil {
		p.Typing.Keys = map[string]TypingKey{}
	}
	for k, v := range keys {
		cur := p.Typing.Keys[k]
		cur.Attempts += v.Attempts
		cur.Errors += v.Errors
		p.Typing.Keys[k] = cur
	}
	if len(words) > 0 && p.Typing.Words == nil {
		p.Typing.Words = map[string]TypingWord{}
	}
	for w, v := range words {
		cur := p.Typing.Words[w]
		cur.Attempts += v.Attempts
		cur.Errors += v.Errors
		p.Typing.Words[w] = cur
	}
	p.Typing.Runs = append(p.Typing.Runs, run)
	if len(p.Typing.Runs) > 80 {
		p.Typing.Runs = p.Typing.Runs[len(p.Typing.Runs)-80:]
	}
	if seconds > 0 {
		p.TypingSeconds += int64(seconds)
	}
	at := run.At
	if at == 0 {
		at = time.Now().Unix()
	}
	day := DayKey(time.Unix(at, 0))
	d := p.Days[day]
	d.TypingRuns++
	d.TypingChars += run.Chars
	if run.Seconds > 0 {
		d.TypingSeconds += run.Seconds
	}
	p.Days[day] = d
	p.touch()
}

// TypingBestWPM is the fastest finished round, zero before the first.
func (p *Progress) TypingBestWPM() float64 {
	best := 0.0
	for _, r := range p.Typing.Runs {
		if r.WPM > best {
			best = r.WPM
		}
	}
	return best
}

// TypingAverageAccuracy is the mean first-attempt accuracy of the last twenty
// rounds, zero before the first. Twenty is a habit, not a lifetime: a learner
// who has improved should see the improvement.
func (p *Progress) TypingAverageAccuracy() float64 {
	n := min(len(p.Typing.Runs), 20)
	if n == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range p.Typing.Runs[len(p.Typing.Runs)-n:] {
		sum += r.Accuracy
	}
	return sum / float64(n)
}

// TypingWeakWords lists the words that have been missed most often, worst
// first. A word only qualifies once it has been asked for: a single wrong key
// before the word was ever drilled is noise, not a weakness.
func (p *Progress) TypingWeakWords(limit int) []TypingWeak {
	out := make([]TypingWeak, 0, len(p.Typing.Words))
	for w, st := range p.Typing.Words {
		if st.Errors <= 0 || st.Attempts <= 0 {
			continue
		}
		out = append(out, TypingWeak{Word: w, Attempts: st.Attempts, Errors: st.Errors})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Errors != out[j].Errors {
			return out[i].Errors > out[j].Errors
		}
		return out[i].Word < out[j].Word
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
