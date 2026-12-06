package domain

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
)

// Settings are the choices a learner keeps.
type Settings struct {
	// Appearance is "system", "light" or "dark".
	Appearance string `json:"appearance"`
	// Voice is the system voice used to speak English, empty for the
	// system default.
	Voice string `json:"voice"`
	// Rate is how fast the voice reads, in words a minute: 165 is a
	// comfortable teacher, 120 is slow enough to hear every sound.
	Rate int `json:"rate"`
	// SpeakOnOpen reads a new word aloud as its card appears.
	SpeakOnOpen bool `json:"speak_on_open"`
	// Sound plays the short cues for right and wrong.
	Sound bool `json:"sound"`
	// Goal is the day's target in experience; a day that has met it is a
	// day that counts, whether it took five minutes or fifty.
	Goal int `json:"goal"`
	// Name is what the profile calls the learner.
	Name string `json:"name"`
	// Book is the word list the path is showing.
	Book string `json:"book"`
	// SkipKnown lets a book walk past a lesson whose words the learner
	// already owns from another book. Off by default, because a second
	// pass over familiar words is worth something when it is chosen and
	// worth nothing when it is not.
	SkipKnown bool `json:"skip_known"`
}

// DefaultSettings is what a new learner starts with.
func DefaultSettings() Settings {
	return Settings{
		Appearance: "system", Rate: 150, SpeakOnOpen: true, Sound: true,
		Goal: 20, Name: "学习者", Book: BookIntro,
	}
}

// DayStat is what one day of practice did.
type DayStat struct {
	Reviews int `json:"reviews"`
	New     int `json:"new"`
	Correct int `json:"correct"`
	XP      int `json:"xp"`
}

// LessonRecord is what a learner made of one lesson.
type LessonRecord struct {
	Done    int     `json:"done"`
	Best    float32 `json:"best"`
	LastAt  int64   `json:"last_at"`
	Perfect bool    `json:"perfect"`
}

// Progress is everything Lilt remembers about one learner. It is small
// enough to hold in memory and to write as one file, which keeps the app
// free of a database and of the state a database would let drift.
type Progress struct {
	Version    int                     `json:"version"`
	Created    int64                   `json:"created"`
	Cards      map[string]Card         `json:"cards"`
	Lessons    map[string]LessonRecord `json:"lessons"`
	Days       map[string]DayStat      `json:"days"`
	XP         int                     `json:"xp"`
	Streak     int                     `json:"streak"`
	BestStreak int                     `json:"best_streak"`
	LastDay    string                  `json:"last_day"`
	Settings   Settings                `json:"settings"`

	// dirty marks changes not yet written, so the app can save on a timer
	// rather than on every keystroke of a lesson.
	dirty bool
}

// NewProgress is a clean slate.
func NewProgress(now time.Time) *Progress {
	return &Progress{
		Version:  1,
		Created:  now.Unix(),
		Cards:    map[string]Card{},
		Lessons:  map[string]LessonRecord{},
		Days:     map[string]DayStat{},
		Settings: DefaultSettings(),
	}
}

// DayKey is the calendar day of a moment, in the learner's own time zone,
// which is what a streak counts in.
func DayKey(t time.Time) string { return t.Format("2006-01-02") }

// Card returns the card of an item, or a new one.
func (p *Progress) Card(id string) Card {
	if p.Cards == nil {
		p.Cards = map[string]Card{}
	}
	if c, ok := p.Cards[id]; ok {
		return c
	}
	return NewCard()
}

// Tier is how much of a word the learner already owns, from 0 (never met)
// to 3 (settled). It decides which kinds of question a word is asked in.
func (p *Progress) Tier(id string, now time.Time) int {
	c := p.Card(id)
	switch c.State {
	case StateNew:
		return 0
	case StateLearning, StateRelearning:
		return 1
	}
	if c.RetrievabilityAt(now) < 0.7 {
		return 1
	}
	if c.Reps <= 2 {
		return 2
	}
	return 3
}

// RecordAnswer folds one answer into the learner's history: the card's
// schedule, the day's counts, and the streak.
func (p *Progress) RecordAnswer(a Answer, now time.Time) {
	if a.WordID == "" {
		return
	}
	c := p.Card(a.WordID)
	was := c.State
	c, _ = c.Review(a.Rating, now)
	p.Cards[a.WordID] = c

	day := DayKey(now)
	d := p.Days[day]
	d.Reviews++
	if a.Correct {
		d.Correct++
	}
	if was == StateNew {
		d.New++
	}
	xp := 10
	if !a.FirstTry {
		xp = 5
	}
	if !a.Correct {
		xp = 0
	}
	d.XP += xp
	p.XP += xp
	p.Days[day] = d

	p.touchStreak(now)
	p.dirty = true
}

// touchStreak keeps the count of days in a row with at least one answer.
func (p *Progress) touchStreak(now time.Time) {
	today := DayKey(now)
	if p.LastDay == today {
		return
	}
	yesterday := DayKey(now.AddDate(0, 0, -1))
	switch p.LastDay {
	case yesterday:
		p.Streak++
	case "":
		p.Streak = 1
	default:
		p.Streak = 1
	}
	if p.Streak > p.BestStreak {
		p.BestStreak = p.Streak
	}
	p.LastDay = today
}

// FinishLesson records the outcome of a lesson.
func (p *Progress) FinishLesson(id string, accuracy float32, perfect bool, now time.Time) {
	rec := p.Lessons[id]
	rec.Done++
	rec.LastAt = now.Unix()
	if accuracy > rec.Best {
		rec.Best = accuracy
	}
	if perfect {
		rec.Perfect = true
	}
	p.Lessons[id] = rec
	p.XP += 20
	p.Days[DayKey(now)] = addXP(p.Days[DayKey(now)], 20)
	p.dirty = true
}

func addXP(d DayStat, xp int) DayStat {
	d.XP += xp
	return d
}

// LessonDone reports whether a lesson has been finished at least once.
func (p *Progress) LessonDone(id string) bool {
	rec, ok := p.Lessons[id]
	return ok && rec.Done > 0
}

// DoneCount is how many lessons have been finished.
func (p *Progress) DoneCount() int {
	n := 0
	for _, l := range AllLessons() {
		if p.LessonDone(l.ID) {
			n++
		}
	}
	return n
}

// NextLessonID is the first lesson of the chosen book not yet finished,
// which is where the path offers to continue. An empty id means that book
// is complete.
func (p *Progress) NextLessonID() string {
	return p.NextLessonIn(p.Settings.Book)
}

// NextLessonIn is the next lesson of one book: the first it has not yet
// finished, which is the whole memory a book needs. Reopening a book puts the
// learner back where they stopped, without a second pointer to keep in step
// with the first.
func (p *Progress) NextLessonIn(book string) string {
	now := time.Now()
	for _, l := range LessonsIn(book) {
		if p.LessonDone(l.ID) {
			continue
		}
		if p.Settings.SkipKnown && p.LessonKnown(l, now) {
			continue
		}
		return l.ID
	}
	return ""
}

// LessonKnown reports whether every word of a lesson is already settled, so
// the lesson would teach nothing. It is what SkipKnown walks past, and what
// lets a learner who studied 高考 last year start a 四级 book where it is
// actually new.
func (p *Progress) LessonKnown(l Lesson, now time.Time) bool {
	if len(l.Words) == 0 {
		return false
	}
	for _, id := range l.Words {
		if p.Tier(id, now) < 3 {
			return false
		}
	}
	return true
}

// DictProgress counts what a book still has ahead of it: lessons finished out
// of lessons it holds, and words already met out of words it teaches. The
// second number is what makes switching books legible — a 四级 book is mostly
// words a 高考 book already taught, and the page should say so rather than
// pretend the work is all new.
//
// It walks the book's own lessons and the learner's own cards, never the
// whole course: the 词库 page asks this for nine books on every frame.
func (p *Progress) DictProgress(d Dict) (done, total, known int) {
	lessons := LessonsIn(d.ID)
	total = len(lessons)
	for _, l := range lessons {
		if p.LessonDone(l.ID) {
			done++
		}
	}
	if d.ID == BookIntro {
		// The opening's words are hand-written, so they are not in a
		// dictionary index: count them where they are taught.
		for _, l := range lessons {
			for _, id := range l.Words {
				if p.Card(id).State != StateNew {
					known++
				}
			}
		}
		return done, total, known
	}
	// Nine books share most of their words, so the answer to "how much of
	// this book do I know" is a lookup per known word, not a walk of the
	// book.
	for id, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		if slices.Contains(wordBooks[id], d.ID) {
			known++
		}
	}
	return done, total, known
}

// DueIDs lists the items due at now, most overdue first, up to limit.
func (p *Progress) DueIDs(now time.Time, limit int) []string {
	type entry struct {
		id   string
		lack time.Duration
	}
	var due []entry
	for id, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		over, by := c.Overdue(now)
		if !over {
			continue
		}
		due = append(due, entry{id, by})
	}
	sort.Slice(due, func(i, j int) bool { return due[i].lack > due[j].lack })
	out := make([]string, 0, min(limit, len(due)))
	for i := 0; i < len(due) && i < limit; i++ {
		out = append(out, due[i].id)
	}
	return out
}

// DueCount is how many items are waiting for review.
func (p *Progress) DueCount(now time.Time) int {
	n := 0
	for _, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		if over, _ := c.Overdue(now); over {
			n++
		}
	}
	return n
}

// KnownCount is how many words the learner has met.
func (p *Progress) KnownCount() int {
	n := 0
	for _, c := range p.Cards {
		if c.State != StateNew {
			n++
		}
	}
	return n
}

// MasteryCount is how many words are settled enough to be recalled after a
// month.
func (p *Progress) MasteryCount() int {
	n := 0
	for _, c := range p.Cards {
		if c.State == StateReview && c.RetrievabilityAt(time.Now()) >= TargetRetention && c.Stability >= 21 {
			n++
		}
	}
	return n
}

// Day returns the statistics of a day.
func (p *Progress) Day(key string) DayStat { return p.Days[key] }

// TotalReviews is every answer ever given.
func (p *Progress) TotalReviews() int {
	n := 0
	for _, d := range p.Days {
		n += d.Reviews
	}
	return n
}

// Accuracy is the share of right answers over all time.
func (p *Progress) Accuracy() float32 {
	rev, ok := 0, 0
	for _, d := range p.Days {
		rev += d.Reviews
		ok += d.Correct
	}
	if rev == 0 {
		return 0
	}
	return float32(ok) / float32(rev)
}

// Dirty reports changes not yet written.
func (p *Progress) Dirty() bool { return p.dirty }

// Saved marks everything written.
func (p *Progress) Saved() { p.dirty = false }

// Save writes the progress file atomically: a crash mid-write can lose the
// last few answers, but never the file.
func (p *Progress) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	p.Saved()
	return nil
}

// Load reads a progress file, or starts a new learner if there is none.
func Load(path string, now time.Time) (*Progress, error) {
	buf, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewProgress(now), nil
	}
	if err != nil {
		return nil, err
	}
	var p Progress
	if err := json.Unmarshal(buf, &p); err != nil {
		// A corrupt file is kept beside the new one rather than thrown
		// away, so a learner can still recover their history by hand.
		_ = os.Rename(path, path+".corrupt")
		return NewProgress(now), err
	}
	if p.Cards == nil {
		p.Cards = map[string]Card{}
	}
	if p.Lessons == nil {
		p.Lessons = map[string]LessonRecord{}
	}
	if p.Days == nil {
		p.Days = map[string]DayStat{}
	}
	if p.Settings.Appearance == "" {
		p.Settings = DefaultSettings()
	}
	if p.Settings.Rate == 0 {
		p.Settings.Rate = 150
	}
	if p.Version == 0 {
		p.Version = 1
	}
	return &p, nil
}

// DueIDsIn is DueIDs limited to the words one book teaches, which is what the
// book's own page offers when a learner wants to review that book alone.
func (p *Progress) DueIDsIn(book string, now time.Time, limit int) []string {
	out := make([]string, 0, limit)
	for _, id := range p.DueIDs(now, len(p.Cards)) {
		if slices.Contains(wordBooks[id], book) {
			out = append(out, id)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

// Ease marks a word as too easy for the learner. The card's stability is
// doubled and its next review pushed out, which is the same thing a clean
// recall after a long gap would have done. It is what the 「太简单」 button
// under a correct answer means: the schedule was wrong about this word, and
// the learner is correcting it.
func (p *Progress) Ease(id string, now time.Time) {
	if id == "" {
		return
	}
	c := p.Card(id)
	if c.State == StateNew {
		c.State = StateLearning
	}
	if c.Stability < 3 {
		c.Stability = 3
	} else {
		c.Stability *= 2
	}
	c.Reps++
	c.Interval = max(c.Interval*2, 4)
	c.Last = now.Unix()
	c.Due = now.AddDate(0, 0, int(c.Interval)).Unix()
	p.Cards[id] = c
	p.dirty = true
}
