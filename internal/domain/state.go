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
	// HoverSpeak reads a word aloud as its lookup card shows. It is a
	// pointer rather than a bool so a record written before the switch
	// existed still reads as on: nil is the default, which is yes.
	HoverSpeak *bool `json:"hover_speak,omitempty"`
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
	// Accent is the colour the primary controls and the progress line
	// take. "ink" is the neutral black-and-white look; a hex value is a
	// colour the learner chose from the palette.
	Accent string `json:"accent,omitempty"`
	// ReviewBatch is how many words one review sitting takes on. 1000 is
	// the "all of them" choice.
	ReviewBatch int `json:"review_batch,omitempty"`
	// AccentRecent is the last few colours picked from the palette, newest
	// first. Three is enough to keep a learner's own colours at hand without
	// turning the picker into a history.
	AccentRecent []string `json:"accent_recent,omitempty"`
	// DeckAuto lets the review deck turn itself. It is a pointer so a record
	// written before the switch existed still reads as on: nil is the
	// default, which is yes.
	DeckAuto *bool `json:"deck_auto,omitempty"`
	// DailyWords is the pace the learner chose: how many new words a day.
	// It is a plan, not a cap; lessons are not cut short by it.
	DailyWords int `json:"daily_words,omitempty"`
	// Pinned is the books kept at the top of the shelf and the online list,
	// newest first. A pin is a shortcut, not a schedule.
	Pinned []string `json:"pinned,omitempty"`
}

// DeckAutoOn reports whether the review deck turns itself.
func (s Settings) DeckAutoOn() bool {
	return s.DeckAuto == nil || *s.DeckAuto
}

// DefaultSettings is what a new learner starts with.
func DefaultSettings() Settings {
	hover := true
	deckAuto := true
	return Settings{
		Appearance: "system", Rate: 150, SpeakOnOpen: true, Sound: true,
		HoverSpeak: &hover, DeckAuto: &deckAuto,
		Goal: 20, Name: "学习者", Book: BookIntro,
		Accent: "ink", ReviewBatch: 20, DailyWords: 20,
	}
}

// DailyWordCount is the day's plan, defaulted for a record written before
// the choice existed.
func (s Settings) DailyWordCount() int {
	if s.DailyWords <= 0 {
		return 20
	}
	return s.DailyWords
}

// BookPinned reports whether a book is kept at the top of its lists.
func (s Settings) BookPinned(id string) bool {
	return slices.Contains(s.Pinned, id)
}

// SpeakOnHover reports whether showing a lookup card reads the word once.
func (s Settings) SpeakOnHover() bool {
	return s.HoverSpeak == nil || *s.HoverSpeak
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
	// StudySeconds is time spent inside a lesson or a review, and only
	// that: a window left open on the path counts nothing.
	StudySeconds int64    `json:"study_seconds,omitempty"`
	Settings     Settings `json:"settings"`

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

// TogglePin keeps a book at the top of its lists, or lets it go. It returns
// whether the book is pinned afterwards. The newest pin leads, and the list
// is capped: a shelf with everything pinned has nothing at the top.
func (p *Progress) TogglePin(id string) bool {
	if id == "" {
		return false
	}
	pins := p.Settings.Pinned
	if i := slices.Index(pins, id); i >= 0 {
		p.Settings.Pinned = append(pins[:i], pins[i+1:]...)
		p.dirty = true
		return false
	}
	pins = append([]string{id}, pins...)
	if len(pins) > 12 {
		pins = pins[:12]
	}
	p.Settings.Pinned = pins
	p.dirty = true
	return true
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
	// Equal overdue times are common: words learned in one sitting come due
	// together. Without a second key the order of those words follows the
	// map's iteration and the list reshuffles on every frame it is drawn.
	sort.Slice(due, func(i, j int) bool {
		if due[i].lack != due[j].lack {
			return due[i].lack > due[j].lack
		}
		return due[i].id < due[j].id
	})
	out := make([]string, 0, min(limit, len(due)))
	for i := 0; i < len(due) && i < limit; i++ {
		out = append(out, due[i].id)
	}
	return out
}

// SmartReviewIDs picks a sitting by how much the words are at risk rather
// than by how many happen to be due. Overdue words come first, the most
// overdue first; if there are fewer than a sitting's worth, the weakest
// words not yet due fill the rest, because a review is also the chance to
// save a word before it slips.
func (p *Progress) SmartReviewIDs(now time.Time, limit int) []string {
	if limit <= 0 {
		limit = len(p.Cards)
	}
	out := p.DueIDs(now, limit)
	if len(out) >= limit {
		return out
	}
	seen := make(map[string]bool, len(out))
	for _, id := range out {
		seen[id] = true
	}
	for _, id := range p.Learned(now) {
		if seen[id] || len(out) >= limit {
			continue
		}
		c := p.Card(id)
		if c.RetrievabilityAt(now) > 0.88 {
			continue
		}
		out = append(out, id)
		seen[id] = true
	}
	return out
}

// PriorWords lists the words of the lessons before one unit of a book, in
// the order the book teaches them. It is the material of a placement test:
// what the learner would have met by the time they reached that unit.
func (p *Progress) PriorWords(book string, unit int) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range LessonsIn(book) {
		if l.Unit >= unit {
			break
		}
		for _, id := range l.Words {
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// SkipTo marks everything before a unit of a book as learned, which is what
// passing its placement test means. The lessons are recorded as done and
// their words enter the schedule on a first successful review, so they come
// back in the ordinary way instead of being forgotten by the jump.
func (p *Progress) SkipTo(book string, unit int, accuracy float32, now time.Time) int {
	n := 0
	for _, l := range LessonsIn(book) {
		if l.Unit >= unit {
			break
		}
		if rec := p.Lessons[l.ID]; rec.Done == 0 {
			rec.Done = 1
			rec.Best = max(rec.Best, max(0.8, accuracy))
			rec.LastAt = now.Unix()
			p.Lessons[l.ID] = rec
			n++
		}
		for _, id := range l.Words {
			c := p.Card(id)
			if c.State == StateNew {
				c, _ = c.Review(Good, now)
				p.Cards[id] = c
			}
		}
	}
	if n > 0 {
		p.XP += n * 20
		p.Days[DayKey(now)] = addXP(p.Days[DayKey(now)], n*20)
		p.dirty = true
	}
	return n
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

// AddStudy banks time spent inside a sitting. A single sitting is capped at
// three hours so a window left open overnight is not counted as a marathon;
// what the page says is time at the desk, not time since the clock started.
func (p *Progress) AddStudy(d time.Duration) {
	secs := int64(d.Seconds())
	if secs <= 0 {
		return
	}
	p.StudySeconds += min(secs, 3*60*60)
}

// StudyMinutes is the whole time spent learning, in minutes.
func (p *Progress) StudyMinutes() int { return int(p.StudySeconds / 60) }

// TotalReviews is every answer ever given: a lesson asks a word several
// ways, so this counts answers rather than words.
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
// last few answers, but never the file. The file that was there is kept as
// a .bak before it is replaced, so one bad save is never the end of a
// learner's history.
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
	if old, err := os.ReadFile(path); err == nil && len(old) > 0 {
		_ = os.WriteFile(path+".bak", old, 0o644)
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
		// A file that will not parse is set aside, and the previous save
		// is tried before a new learner is started: the backup is the
		// difference between a bad write and a lost month.
		_ = os.Rename(path, path+".corrupt")
		if backup, err := os.ReadFile(path + ".bak"); err == nil {
			var b Progress
			if json.Unmarshal(backup, &b) == nil {
				if b.Cards == nil {
					b.Cards = map[string]Card{}
				}
				if b.Lessons == nil {
					b.Lessons = map[string]LessonRecord{}
				}
				if b.Days == nil {
					b.Days = map[string]DayStat{}
				}
				if b.Settings.Appearance == "" {
					b.Settings = DefaultSettings()
				}
				if b.Settings.Rate == 0 {
					b.Settings.Rate = 150
				}
				if b.Settings.Accent == "" {
					b.Settings.Accent = "ink"
				}
				if b.Settings.ReviewBatch == 0 {
					b.Settings.ReviewBatch = 20
				}
				if b.Version == 0 {
					b.Version = 1
				}
				return &b, nil
			}
		}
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
	if p.Settings.Accent == "" {
		p.Settings.Accent = "ink"
	}
	if p.Settings.ReviewBatch == 0 {
		p.Settings.ReviewBatch = 20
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

// Learned lists every word the learner has met, weakest first: the words
// closest to slipping are the ones a review list is for.
func (p *Progress) Learned(now time.Time) []string {
	out := make([]string, 0, len(p.Cards))
	for id, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		if _, ok := Lookup(id); !ok {
			continue
		}
		out = append(out, id)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := p.Card(out[i]), p.Card(out[j])
		sa, sb := a.RetrievabilityAt(now), b.RetrievabilityAt(now)
		if sa != sb {
			return sa < sb
		}
		return out[i] < out[j]
	})
	return out
}

// Forecast counts what is due on each of the next days, today first. An
// item already overdue counts today, which is when it will be met.
func (p *Progress) Forecast(now time.Time, days int) []int {
	out := make([]int, max(1, days))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, c := range p.Cards {
		if c.State == StateNew || c.Due == 0 {
			continue
		}
		// Day boundaries are taken in one place: the learner's own day.
		// Mixing the record's location with now's would put a word due
		// tomorrow evening into today's bucket.
		at := time.Unix(c.Due, 0).In(today.Location())
		day := int(time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location()).Sub(today).Hours() / 24)
		if day < 0 {
			day = 0
		}
		if day < len(out) {
			out[day]++
		}
	}
	return out
}

// DueBuckets splits the queue by how late it is: words more than a day
// overdue, words due today, and the rest that are waiting.
func (p *Progress) DueBuckets(now time.Time) (late, today, later int) {
	for _, c := range p.Cards {
		if c.State == StateNew || c.Due == 0 {
			continue
		}
		over, by := c.Overdue(now)
		if !over {
			later++
			continue
		}
		if by >= 24*time.Hour {
			late++
		} else {
			today++
		}
	}
	return late, today, later
}

// AverageRetrievability is how much of the learned vocabulary is held
// right now, on the memory model's own terms.
func (p *Progress) AverageRetrievability(now time.Time) float32 {
	n, sum := 0, 0.0
	for _, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		n++
		sum += c.RetrievabilityAt(now)
	}
	if n == 0 {
		return 0
	}
	return float32(sum / float64(n))
}

// StageCounts counts the learned words in the four buckets.
func (p *Progress) StageCounts(now time.Time) [4]int {
	var out [4]int
	for id, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		// A card can outlive its word when a book is edited; counting it
		// would make the buckets disagree with the shelf they describe.
		if _, ok := Lookup(id); !ok {
			continue
		}
		out[c.Stage(now)]++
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
