package domain

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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

// NextLessonIn is the next lesson in one book, or in the whole course when
// the book is BookAll.
func (p *Progress) NextLessonIn(book string) string {
	for _, l := range AllLessons() {
		if book != "" && book != BookAll {
			u, ok := UnitByIndex(l.Unit)
			if !ok || u.Book != book {
				continue
			}
		}
		if !p.LessonDone(l.ID) {
			return l.ID
		}
	}
	return ""
}

// BookProgress counts what a book still has ahead of it.
func (p *Progress) BookProgress(book Book) (done, total int, words int) {
	for _, idx := range book.Units {
		u, ok := UnitByIndex(idx)
		if !ok {
			continue
		}
		for _, l := range u.Lessons {
			total++
			if p.LessonDone(l.ID) {
				done++
			}
		}
	}
	return done, total, book.Words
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
