package domain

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

// TypingRecord is the typing half of the learner's record.
type TypingRecord struct {
	// Runs keeps the last eighty rounds: enough for a trend, bounded so a
	// daily habit does not grow the record without end.
	Runs []TypingRun `json:"runs,omitempty"`
	// Keys is keyed by the character that was expected, lower-cased.
	Keys map[string]TypingKey `json:"keys,omitempty"`
}

// TypingRuns returns the recorded rounds, oldest first.
func (p *Progress) TypingRuns() []TypingRun { return p.Typing.Runs }

// AddTypingRun banks one round. It contributes to the typing timeline and the
// per-key totals, but never to Cards: keyboard speed is not a memory rating.
func (p *Progress) AddTypingRun(run TypingRun, keys map[string]TypingKey, seconds float64) {
	if p.Typing.Keys == nil {
		p.Typing.Keys = map[string]TypingKey{}
	}
	for k, v := range keys {
		cur := p.Typing.Keys[k]
		cur.Attempts += v.Attempts
		cur.Errors += v.Errors
		p.Typing.Keys[k] = cur
	}
	p.Typing.Runs = append(p.Typing.Runs, run)
	if len(p.Typing.Runs) > 80 {
		p.Typing.Runs = p.Typing.Runs[len(p.Typing.Runs)-80:]
	}
	if seconds > 0 {
		p.TypingSeconds += int64(seconds)
	}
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
