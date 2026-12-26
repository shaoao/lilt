package domain

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Settings are the choices a learner keeps.
type Settings struct {
	// Appearance is "system", "light", "dark", "christmas" or "sketch".
	Appearance string `json:"appearance"`
	// Voice is the system voice used to speak English, empty for the
	// system default.
	Voice string `json:"voice"`
	// Rate is how fast the voice reads, in words a minute: 165 is a
	// comfortable teacher, 120 is slow enough to hear every sound.
	Rate int `json:"rate"`
	// SpeakOnOpen reads a new word aloud as its card appears.
	SpeakOnOpen bool `json:"speak_on_open"`
	// StudyNotes shows the extra learning card on a first-meeting card:
	// syllables, word parts, root family, look-alikes and phrases, plus one
	// extra fact after each verdict. A pointer so a record written before
	// the switch existed reads as on: nil is the default, which is yes.
	StudyNotes *bool `json:"study_notes,omitempty"`
	// HoverSpeak reads a word aloud as its lookup card shows. It is a
	// pointer rather than a bool so a record written before the switch
	// existed still reads as on: nil is the default, which is yes.
	HoverSpeak *bool `json:"hover_speak,omitempty"`
	// Grammar shows the sentence grammar analysis (subject, verb, object,
	// adverbials and so on) under a looked-up sentence. A pointer so a
	// record written before the switch existed still reads as on: nil is
	// the default, which is yes.
	Grammar *bool `json:"grammar,omitempty"`
	// Sound plays the short cues for right and wrong.
	Sound bool `json:"sound"`
	// Goal is the day's target in experience; a day that has met it is a
	// day that counts, whether it took five minutes or fifty.
	Goal int `json:"goal"`
	// Name is what the profile calls the learner.
	Name string `json:"name"`
	// Avatar is the chosen built-in portrait key. Empty is the default
	// monogram with the learner's initial.
	Avatar string `json:"avatar,omitempty"`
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
	// ListenBook and ListenLesson are where 听力 was left: the volume, 1 to
	// 4, and the lesson's place in it. Zero means nothing has been opened.
	ListenBook   int `json:"listen_book,omitempty"`
	ListenLesson int `json:"listen_lesson,omitempty"`
	// ListenMode, ListenText and ListenSpeed are the listening preferences:
	// which playing mode, which side of the subtitles, and how fast. Zero is
	// a real choice for the first two, so the defaults are named in the view.
	ListenMode int `json:"listen_mode,omitempty"`
	// ListenTextSet distinguishes a saved choice from the zero value of an
	// older profile. The app now opens on English; once the learner picks a
	// subtitle mode the choice is remembered as before.
	ListenTextSet bool    `json:"listen_text_set,omitempty"`
	ListenText    int     `json:"listen_text,omitempty"`
	ListenSpeed   float64 `json:"listen_speed,omitempty"`
	// ListenLookup turns the listening page's word lookup on. It is off by
	// default: a learner listening is listening, and a card following the
	// pointer is a reading tool they should ask for.
	ListenLookup bool `json:"listen_lookup,omitempty"`
	// ListenLevels marks the words of the sentence being heard with a
	// background in the colour of the book that teaches them, and lists that
	// sentence's words in a panel by level. Off by default: reading a lesson
	// does not need a colour on every word unless the learner asked to study
	// the vocabulary in it.
	ListenLevels bool `json:"listen_levels,omitempty"`
	// ListenFollow lights the words of the transcript as the recording
	// reaches them: heard words keep a soft wash and the word under the
	// playhead arrives with an animated background. It is a reading aid the
	// learner switches on for the player, off by default like the levels.
	ListenFollow bool `json:"listen_follow,omitempty"`
	// ListenOffLevels is the levels the panel leaves out, one bit each, in
	// the order of LevelNames. Zero shows every level, which is where a
	// learner starts.
	ListenOffLevels uint8 `json:"listen_off_levels,omitempty"`
	// ListenHeard and ListenDone remember the online listening lessons the
	// learner has opened and finished the quiz for, keyed by slug, so the
	// shelf can show per-level progress like the site does.
	ListenHeard map[string]bool `json:"listen_heard,omitempty"`
	ListenDone  map[string]bool `json:"listen_done,omitempty"`
	// TypingMode is 0 for words, 1 for sentences, 2 for dictation: what the
	// typing app asks for when a round starts.
	TypingMode int `json:"typing_mode,omitempty"`
	// TypingSource is where the round draws its words: 0 the lesson the
	// learner is on, 1 the whole book, 2 the words due today.
	TypingSource int `json:"typing_source,omitempty"`
	// TypingSourceSet is whether TypingSource was an actual choice. Zero is
	// also the zero value of a record from before the app had a default, and
	// a learner who never picked should open on their book rather than on a
	// four-word lesson.
	TypingSourceSet bool `json:"typing_source_set,omitempty"`
	// TypingCount is how many items one round holds.
	TypingCount int `json:"typing_count,omitempty"`
	// TypingBook is the word list the typing app draws from. It is kept apart
	// from Book so the hands can practise a book the path is not studying;
	// empty means the path's book.
	TypingBook string `json:"typing_book,omitempty"`
	// TypingKeySound plays a switch under each key. It is a pointer so a
	// record written before the setting existed still reads as on.
	TypingKeySound *bool `json:"typing_key_sound,omitempty"`
	// TypingKey is which switch the sound is: 0 clicky, 1 tactile, 2 topre,
	// 3 linear.
	TypingKey int `json:"typing_key,omitempty"`
	// TypingRepeat is how many times one word is written before the round
	// moves on: 0 once, 1 three times, 2 five times, 3 without end.
	TypingRepeat int `json:"typing_repeat,omitempty"`
	// TypingHide is the dictation mask on a word: 0 off, 1 every letter, 2
	// the vowels, 3 the consonants, 4 a stable random half.
	TypingHide int `json:"typing_hide,omitempty"`
	// TypingGloss shows the Chinese meaning under the word.
	TypingGloss *bool `json:"typing_gloss,omitempty"`
	// TypingNeighbours shows the words on either side of the round.
	TypingNeighbours *bool `json:"typing_neighbours,omitempty"`
	// TypingCase makes capitals matter: a word with a capital has to be
	// written with that capital. Off, case is ignored as it always was.
	TypingCase bool `json:"typing_case,omitempty"`
	// TypingFontLatin and TypingFontCJK are the families the typing page
	// writes its words and meanings in. Empty is the app's own font.
	TypingFontLatin string `json:"typing_font_latin,omitempty"`
	TypingFontCJK   string `json:"typing_font_cjk,omitempty"`
	// TypingWordSize and TypingGlossSize are the sizes the word and its
	// meaning are drawn at. Zero is the page's own default.
	TypingWordSize  int `json:"typing_word_size,omitempty"`
	TypingGlossSize int `json:"typing_gloss_size,omitempty"`
	// TypingPeek shows the whole answer while the pointer rests on a masked
	// word, which is the hint a learner who is stuck wants.
	TypingPeek *bool `json:"typing_peek,omitempty"`
	// LastScreen is the app the learner was in, not the page: "listening"
	// opens 听力's shelf, anything else opens 学习. Each app has one first
	// page, so there is nothing else to remember.
	LastScreen string `json:"last_screen,omitempty"`
}

// typingKeyCount mirrors the switch recordings internal/sfx carries; a
// stored index outside it is from a build with a shorter list.
const typingKeyCount = 14

// StudyNotesOn reports whether the extra learning card is shown.
func (s Settings) StudyNotesOn() bool { return s.StudyNotes == nil || *s.StudyNotes }

// DeckAutoOn reports whether the review deck turns itself.
func (s Settings) DeckAutoOn() bool {
	return s.DeckAuto == nil || *s.DeckAuto
}

// TypingKeyOn reports whether a switch sounds under each key.
func (s Settings) TypingKeyOn() bool { return s.TypingKeySound == nil || *s.TypingKeySound }

// TypingGlossOn reports whether a word's meaning is shown under it.
func (s Settings) TypingGlossOn() bool { return s.TypingGloss == nil || *s.TypingGloss }

// TypingNeighboursOn reports whether the words on either side are shown.
func (s Settings) TypingNeighboursOn() bool {
	return s.TypingNeighbours == nil || *s.TypingNeighbours
}

// TypingPeekOn reports whether resting on a masked word shows the answer.
func (s Settings) TypingPeekOn() bool { return s.TypingPeek != nil && *s.TypingPeek }

// TypingRepeatCount is how many times one word is written; -1 is without
// end.
func (s Settings) TypingRepeatCount() int {
	switch s.TypingRepeat {
	case 1:
		return 3
	case 2:
		return 5
	case 3:
		return -1
	}
	return 1
}

// DefaultSettings is what a new learner starts with.
func DefaultSettings() Settings {
	hover := true
	studyNotes := true
	deckAuto := true
	keySound := true
	typingGloss := true
	neighbours := true
	peek := false
	grammar := true
	return Settings{
		Appearance: "system", Rate: 150, SpeakOnOpen: true, Sound: true,
		HoverSpeak: &hover, StudyNotes: &studyNotes, Grammar: &grammar, DeckAuto: &deckAuto,
		TypingKeySound: &keySound, TypingGloss: &typingGloss,
		TypingNeighbours: &neighbours, TypingPeek: &peek,
		TypingWordSize: 56, TypingGlossSize: 15,
		Goal: 20, Name: "学习者", Book: BookIntro,
		Accent: "ink", ReviewBatch: 20, DailyWords: 20, TypingCount: 10,
	}
}

// fillDefaults replaces the fields left empty by a record written by an
// older build, one field at a time. A missing appearance must not cost the
// learner their book, their voice or their pins: only the fields that are
// actually empty are filled.
func (s *Settings) fillDefaults() {
	d := DefaultSettings()
	if s.Appearance == "" {
		s.Appearance = d.Appearance
	}
	if s.Rate == 0 {
		s.Rate = d.Rate
	}
	if s.Accent == "" {
		s.Accent = d.Accent
	}
	if s.ReviewBatch == 0 {
		s.ReviewBatch = d.ReviewBatch
	}
	if s.Goal == 0 {
		s.Goal = d.Goal
	}
	if s.Name == "" {
		s.Name = d.Name
	}
	if s.Book == "" {
		s.Book = d.Book
	}
	if s.DailyWords == 0 {
		s.DailyWords = d.DailyWords
	}
	if s.HoverSpeak == nil {
		s.HoverSpeak = d.HoverSpeak
	}
	if s.Grammar == nil {
		s.Grammar = d.Grammar
	}
	if s.StudyNotes == nil {
		s.StudyNotes = d.StudyNotes
	}
	if s.DeckAuto == nil {
		s.DeckAuto = d.DeckAuto
	}
	if s.TypingCount <= 0 {
		s.TypingCount = d.TypingCount
	}
	if s.TypingKeySound == nil {
		s.TypingKeySound = d.TypingKeySound
	}
	if s.TypingGloss == nil {
		s.TypingGloss = d.TypingGloss
	}
	if s.TypingNeighbours == nil {
		s.TypingNeighbours = d.TypingNeighbours
	}
	if s.TypingPeek == nil {
		// The hint is off until asked for: a word that reveals itself on the
		// way past the mouse would make the drill pointless.
		s.TypingPeek = d.TypingPeek
	}
	if s.TypingWordSize == 0 {
		s.TypingWordSize = d.TypingWordSize
	}
	if s.TypingGlossSize == 0 {
		s.TypingGlossSize = d.TypingGlossSize
	}
	if s.TypingWordSize < 30 || s.TypingWordSize > 96 {
		s.TypingWordSize = d.TypingWordSize
	}
	if s.TypingGlossSize < 10 || s.TypingGlossSize > 26 {
		s.TypingGlossSize = d.TypingGlossSize
	}
	if s.TypingKey < 0 || s.TypingKey >= typingKeyCount {
		s.TypingKey = 0
	}
	if s.TypingRepeat < 0 || s.TypingRepeat > 3 {
		s.TypingRepeat = 0
	}
	if s.TypingHide < 0 || s.TypingHide > 4 {
		s.TypingHide = 0
	}
	// Sound and SpeakOnOpen default to on, and a stored false is a choice;
	// only a record that predates them is missing them entirely.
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

// GrammarOn reports whether a looked-up sentence carries its grammar
// analysis. On by default; off hides the whole section.
func (s Settings) GrammarOn() bool { return s.Grammar == nil || *s.Grammar }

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
	// The rest of a day's work, kept so a weekly report can read every part
	// of the app a day at a time. Older records leave them zero.
	Lessons        int     `json:"lessons,omitempty"`
	TypingRuns     int     `json:"typing_runs,omitempty"`
	TypingChars    int     `json:"typing_chars,omitempty"`
	TypingSeconds  float64 `json:"typing_seconds,omitempty"`
	StudySeconds   int64   `json:"study_seconds,omitempty"`
	ListenSeconds  int64   `json:"listen_seconds,omitempty"`
	ReadingSeconds int64   `json:"reading_seconds,omitempty"`
	CourseSeconds  int64   `json:"course_seconds,omitempty"`
	Lookups        int     `json:"lookups,omitempty"`
}

// CourseRecord is where one course lesson was left and what has been
// finished in it. It is small on purpose: a step key, its place in the
// lesson, the page's scroll offset, and the keys of the steps already done.
// A lesson is a page, so the record is one line in the file.
type CourseRecord struct {
	Step     string   `json:"step,omitempty"`
	Index    int      `json:"index,omitempty"`
	Title    string   `json:"title,omitempty"`
	Offset   float32  `json:"offset,omitempty"`
	Total    int      `json:"total,omitempty"`
	Done     []string `json:"done,omitempty"`
	Complete bool     `json:"complete,omitempty"`
	At       int64    `json:"at,omitempty"`
}

// CourseMark is a highlight, a note, or both, left on one sentence of a
// course lesson. It is keyed by the sentence's line id in Progress; the
// step key lets a notes drawer jump back to the right step, Quote keeps the
// sentence readable before layout, and Color picks one highlighter tone
// (0 means no highlight, 1–4 the four tones). A mark with neither note nor
// colour is deleted rather than stored.
type CourseMark struct {
	Slug  string `json:"slug,omitempty"`
	Step  string `json:"step,omitempty"`
	Quote string `json:"quote,omitempty"`
	Note  string `json:"note,omitempty"`
	Color int    `json:"color,omitempty"`
	At    int64  `json:"at,omitempty"`
	UpAt  int64  `json:"up_at,omitempty"`
}

// ReadingRecord is where one passage was left, as a fraction of its scroll,
// and when it was last read. A fraction survives a different window width;
// an absolute offset does not.
type ReadingRecord struct {
	Ratio float32 `json:"ratio,omitempty"`
	At    int64   `json:"at,omitempty"`
}

// StudyAppTime is one app's share of the learning clock: its whole time and
// the part of it that belongs to the week being reported. The five apps are
// kept apart so a weekly report can say where the hours went, while the
// profile still shows one total.
type StudyAppTime struct {
	Key   string
	Total int64
	Week  int64
}

// The keys of the five apps the switcher holds.
const (
	StudyLearn  = "learn"
	StudyListen = "listen"
	StudyTyping = "typing"
	StudyRead   = "reading"
	StudyCourse = "course"
)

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
	// LostStreak is the count a missed day broke, kept so a few full
	// sittings can bring it back instead of starting over from one.
	LostStreak int `json:"lost_streak,omitempty"`
	// RestoreCount is how many full sittings have gone toward that.
	RestoreCount int `json:"restore_count,omitempty"`
	// StudySeconds is time spent inside a lesson or a review, and only
	// that: a window left open on the path counts nothing.
	StudySeconds int64 `json:"study_seconds,omitempty"`
	// ListenSeconds is time spent with a listening lesson playing. It is kept
	// apart from StudySeconds so the two sources stay distinguishable in the
	// record; the profile still shows one total, because a learner does not
	// need the split to know they studied.
	ListenSeconds int64 `json:"listen_seconds,omitempty"`
	// TypingSeconds is time spent in the typing app. It is its own source,
	// like listening, because typing practice is neither a lesson nor a
	// review and should not be mistaken for one.
	TypingSeconds int64        `json:"typing_seconds,omitempty"`
	Typing        TypingRecord `json:"typing,omitempty"`
	// ReadingSeconds and CourseSeconds are the reading and course apps'
	// share of the learning clock. Each app keeps its own source so the
	// profile can show five lines and a week can say where the time went.
	ReadingSeconds int64 `json:"reading_seconds,omitempty"`
	CourseSeconds  int64 `json:"course_seconds,omitempty"`
	// Courses is where each lesson was left, and Readings is how far each
	// passage was read. LastCourse and LastReading name the one the shelf
	// offers as 继续, so opening Lilt again lands on the work in progress.
	Courses     map[string]CourseRecord  `json:"courses,omitempty"`
	Readings    map[string]ReadingRecord `json:"readings,omitempty"`
	CourseMarks map[string]CourseMark    `json:"course_marks,omitempty"`
	LastCourse  string                   `json:"last_course,omitempty"`
	LastReading string                   `json:"last_reading,omitempty"`
	Settings    Settings                 `json:"settings"`

	// dirty marks changes not yet written, so the app can save on a timer
	// rather than on every keystroke of a lesson.
	dirty bool

	// rev counts changes to the record. The pages do not read cards one at
	// a time; they read whole-book counts and a sorted list of every word
	// met, and those are the same from frame to frame until the record
	// changes. snap keeps them and is rebuilt when rev (or the day, or a
	// due time crossing now) makes it wrong.
	rev  uint64
	snap *snapshot
}

// touch marks the record changed, so the next page rebuilds its counts.
func (p *Progress) touch() {
	p.rev++
	p.dirty = true
}

// Rev is the record's change count, for a page that caches a list built
// from it.
func (p *Progress) Rev() uint64 { return p.rev }

// Touch marks the record changed after a caller has edited Cards itself.
// Every write through a Progress method touches on its own; this is for the
// debug seeds and the tests, which build a record by hand.
func (p *Progress) Touch() { p.touch() }

// NewProgress is a clean slate.
func NewProgress(now time.Time) *Progress {
	return &Progress{
		Version:     1,
		Created:     now.Unix(),
		Cards:       map[string]Card{},
		Lessons:     map[string]LessonRecord{},
		Days:        map[string]DayStat{},
		Courses:     map[string]CourseRecord{},
		Readings:    map[string]ReadingRecord{},
		CourseMarks: map[string]CourseMark{},
		Settings:    DefaultSettings(),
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

	p.touch()
}

// RecordTyping folds one finished typing prompt into the same schedule as a
// lesson answer, so the keyboard app and the word path share one memory. A
// clean pass is a Good review; a prompt that needed corrections is Again. A
// word never met before is only introduced when it was typed cleanly: a slip
// on a brand-new word should not plant a card the word path never taught.
func (p *Progress) RecordTyping(wordID string, clean bool, now time.Time) bool {
	if wordID == "" {
		return false
	}
	if p.Card(wordID).State == StateNew && !clean {
		return false
	}
	rating := Good
	if !clean {
		rating = Again
	}
	p.RecordAnswer(Answer{
		ExerciseID: "typing:" + wordID,
		WordID:     wordID,
		Correct:    clean,
		// Typing is practice rather than a first retrieval, so a clean
		// pass earns the smaller experience share and cannot be farmed by
		// repeating an easy round.
		FirstTry: false,
		Rating:   rating,
		At:       now,
	}, now)
	return true
}

// KnownDays is how long a word the learner has declared known stays out of
// the way: a season, long enough to be gone, short enough that the model can
// still be wrong about it.
const KnownDays = 90

// KnowWord settles a word the learner says they already know. It is not an
// answer, so nothing goes into the day's counts or the streak; it only gives
// the card the state a well-known word would have earned. The word stops
// being taught as new and stops coming up in reviews until the far due date.
// The learner is overruling the model here, and "再学一次" is the way back.
func (p *Progress) KnowWord(id string, now time.Time) {
	if id == "" {
		return
	}
	c := p.Card(id)
	c.State = StateReview
	if c.Stability < KnownDays {
		c.Stability = KnownDays
	}
	// A word the learner calls known is easy by definition; a difficulty
	// left over from earlier misses would only pull the next interval back.
	if c.Difficulty <= 0 || c.Difficulty > 4 {
		c.Difficulty = 4
	}
	c.Reps = max(c.Reps, 4)
	c.Interval = KnownDays
	c.Last = now.Unix()
	c.Due = now.AddDate(0, 0, KnownDays).Unix()
	p.Cards[id] = c
	p.touch()
}

// RestoreSessions is how many full sittings bring a broken streak back. The
// rule is deliberately small enough to say in one line on the profile: finish
// a lesson, or a typing set, and it counts.
const RestoreSessions = 3

// CompleteDay marks a full sitting: a lesson finished or a typing set done.
// The flame moves only here; a single answer is not a day. When a streak was
// broken, these same sittings also count toward bringing it back.
func (p *Progress) CompleteDay(now time.Time) {
	today := DayKey(now)

	if p.LastDay != today {
		if p.LastDay == DayKey(now.AddDate(0, 0, -1)) {
			p.Streak++
		} else {
			// The app can stay open across midnight, so a missed day is
			// noticed here as well as at launch. Keep the broken count so
			// the restore path is offered instead of silently starting over.
			if p.Streak > 0 && p.LostStreak == 0 {
				p.LostStreak = p.Streak
				p.RestoreCount = 0
			}
			p.Streak = 1
		}
		if p.Streak > p.BestStreak {
			p.BestStreak = p.Streak
		}
		p.LastDay = today
	}

	// A lost streak is held until a few full sittings have gone by, then put
	// back. Restoring never shortens what the new days have already built.
	if p.LostStreak > 0 {
		p.RestoreCount++
		if p.RestoreCount >= RestoreSessions {
			if p.LostStreak > p.Streak {
				p.Streak = p.LostStreak
			}
			if p.Streak > p.BestStreak {
				p.BestStreak = p.Streak
			}
			p.LostStreak = 0
			p.RestoreCount = 0
		}
	}
	p.touch()
}

// CheckStreak is read once when the app opens. A day with no full sitting
// behind it puts the flame out, and the count it lost is remembered so the
// profile can offer the way back. It returns how many days went out.
func (p *Progress) CheckStreak(now time.Time) int {
	today := DayKey(now)
	yesterday := DayKey(now.AddDate(0, 0, -1))
	if p.Streak <= 0 || p.LastDay == "" || p.LastDay == today || p.LastDay == yesterday {
		return 0
	}
	lost := p.Streak
	p.LostStreak = lost
	p.RestoreCount = 0
	p.Streak = 0
	p.touch()
	return lost
}

// FinishLesson records the outcome of a lesson.
func (p *Progress) FinishLesson(id string, accuracy float32, perfect bool, now time.Time) {
	rec := p.Lessons[id]
	first := rec.Done == 0
	rec.Done++
	rec.LastAt = now.Unix()
	if accuracy > rec.Best {
		rec.Best = accuracy
	}
	if perfect {
		rec.Perfect = true
	}
	p.Lessons[id] = rec
	// The completion bonus belongs to the first time a lesson is finished.
	// Replaying a lesson still earns the per-answer experience, but not a
	// second completion bonus, so repeating an easy lesson cannot farm XP.
	bonus := 0
	if first {
		bonus = 20
	}
	p.XP += bonus
	day := DayKey(now)
	st := p.Days[day]
	st.XP += bonus
	st.Lessons++
	p.Days[day] = st
	p.touch()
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
// The counts come from the snapshot, which walks the cards once for all nine
// books instead of once per book on every frame.
func (p *Progress) DictProgress(d Dict) (done, total, known int) {
	s := p.ensure(time.Now())
	if c, ok := s.dicts[d.ID]; ok {
		return c[0], c[1], c[2]
	}
	return 0, d.Lessons, 0
}

// DueIDs lists the items due at now, most overdue first, up to limit.
func (p *Progress) DueIDs(now time.Time, limit int) []string {
	due := p.ensure(now).due
	if limit <= 0 || limit > len(due) {
		limit = len(due)
	}
	return due[:limit:limit]
}

// SmartReviewIDs picks a sitting by how much the words are at risk rather
// than by how many happen to be due. Recall decides most of the order, an
// overdue word counts for more the longer it has waited, and a word that has
// lapsed before is worth a little more than one that never has. If there are
// fewer due words than a sitting's worth, the weakest words not yet due fill
// the rest, because a review is also the chance to save a word before it
// slips.
func (p *Progress) SmartReviewIDs(now time.Time, limit int) []string {
	s := p.ensure(now)
	if limit <= 0 {
		limit = len(p.Cards)
	}
	if got, ok := s.smart[limit]; ok {
		return got
	}
	out := p.reviewQueue(now, limit)
	if s.smart == nil {
		s.smart = map[int][]string{}
	}
	s.smart[limit] = out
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
		// Skipped lessons are marked done so the path can move on, but they
		// were not studied: no completion bonus is minted for them.
		p.touch()
	}
	return n
}

// DueCount is how many items are waiting for review.
func (p *Progress) DueCount(now time.Time) int { return p.ensure(now).dueN }

// KnownCount is how many words the learner has met.
func (p *Progress) KnownCount() int { return p.ensure(time.Now()).known }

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
	banked := min(secs, 3*60*60)
	p.StudySeconds += banked
	day := DayKey(time.Now())
	st := p.Days[day]
	st.StudySeconds += banked
	p.Days[day] = st
}

// AddListenStudy banks time a listening lesson was actually playing. It is
// kept separate from AddStudy so the record knows which app the minutes came
// from, while the total below treats both as study.
func (p *Progress) AddListenStudy(d time.Duration) {
	secs := int64(d.Seconds())
	if secs <= 0 {
		return
	}
	banked := min(secs, 3*60*60)
	p.ListenSeconds += banked
	day := DayKey(time.Now())
	st := p.Days[day]
	st.ListenSeconds += banked
	p.Days[day] = st
}

// AddReadingStudy banks time a passage was actually being read: the page
// open, the window in front, and the reader still moving through it. Like
// listening, it is its own source rather than part of AddStudy.
func (p *Progress) AddReadingStudy(d time.Duration) {
	secs := int64(d.Seconds())
	if secs <= 0 {
		return
	}
	banked := min(secs, 3*60*60)
	p.ReadingSeconds += banked
	day := DayKey(time.Now())
	st := p.Days[day]
	st.ReadingSeconds += banked
	p.Days[day] = st
}

// AddCourseStudy banks time a course lesson was being read or answered.
func (p *Progress) AddCourseStudy(d time.Duration) {
	secs := int64(d.Seconds())
	if secs <= 0 {
		return
	}
	banked := min(secs, 3*60*60)
	p.CourseSeconds += banked
	day := DayKey(time.Now())
	st := p.Days[day]
	st.CourseSeconds += banked
	p.Days[day] = st
}

// TotalStudySeconds is every app's time together: the profile's one total.
func (p *Progress) TotalStudySeconds() int64 {
	return p.StudySeconds + p.ListenSeconds + p.TypingSeconds + p.ReadingSeconds + p.CourseSeconds
}

// StudyMinutes is the whole time spent learning, in minutes: all five apps
// together, because each of them is time with the language.
func (p *Progress) StudyMinutes() int {
	return int(p.TotalStudySeconds() / 60)
}

// LearnMinutes, ListenMinutes, ReadingMinutes and CourseMinutes keep each
// source readable without putting the split on the profile's first card.
func (p *Progress) LearnMinutes() int   { return int(p.StudySeconds / 60) }
func (p *Progress) ListenMinutes() int  { return int(p.ListenSeconds / 60) }
func (p *Progress) ReadingMinutes() int { return int(p.ReadingSeconds / 60) }
func (p *Progress) CourseMinutes() int  { return int(p.CourseSeconds / 60) }

// StudyAppTimes is the five apps' totals and their shares of the week
// holding now, in switcher order. A weekly report reads the week part; the
// profile reads both.
func (p *Progress) StudyAppTimes(now time.Time) []StudyAppTime {
	apps := []StudyAppTime{
		{Key: StudyLearn, Total: p.StudySeconds},
		{Key: StudyListen, Total: p.ListenSeconds},
		{Key: StudyTyping, Total: p.TypingSeconds},
		{Key: StudyRead, Total: p.ReadingSeconds},
		{Key: StudyCourse, Total: p.CourseSeconds},
	}
	monday := WeekMonday(now)
	for i := 0; i < 7; i++ {
		st := p.Days[DayKey(monday.AddDate(0, 0, i))]
		apps[0].Week += st.StudySeconds
		apps[1].Week += st.ListenSeconds
		apps[2].Week += int64(st.TypingSeconds)
		apps[3].Week += st.ReadingSeconds
		apps[4].Week += st.CourseSeconds
	}
	return apps
}

// CourseRecordOf is where a lesson was left. An unknown lesson reads as a
// clean record rather than as a miss, so a page can ask without a check.
func (p *Progress) CourseRecordOf(slug string) CourseRecord {
	if p.Courses == nil {
		return CourseRecord{}
	}
	return p.Courses[slug]
}

// PutCourseRecord keeps a lesson's place and its finished steps, and marks
// it as the lesson the course shelf offers to continue.
func (p *Progress) PutCourseRecord(slug string, r CourseRecord, now time.Time) {
	if slug == "" {
		return
	}
	if p.Courses == nil {
		p.Courses = map[string]CourseRecord{}
	}
	r.At = now.Unix()
	p.Courses[slug] = r
	p.LastCourse = slug
	p.touch()
}

// CourseMarkOf reads the highlight and note on one course sentence.
func (p *Progress) CourseMarkOf(lineID string) (CourseMark, bool) {
	if p == nil || p.CourseMarks == nil {
		return CourseMark{}, false
	}
	m, ok := p.CourseMarks[lineID]
	return m, ok
}

// PutCourseMark stores a highlight or note on one course sentence. A mark
// with nothing left in it is deleted so the record never keeps empty rows.
func (p *Progress) PutCourseMark(lineID string, m CourseMark, now time.Time) {
	if lineID == "" {
		return
	}
	if m.Note == "" && m.Color == 0 {
		p.DeleteCourseMark(lineID)
		return
	}
	if p.CourseMarks == nil {
		p.CourseMarks = map[string]CourseMark{}
	}
	if m.At == 0 {
		m.At = now.Unix()
	}
	m.UpAt = now.Unix()
	p.CourseMarks[lineID] = m
	p.touch()
}

// DeleteCourseMark removes a sentence's highlight and note.
func (p *Progress) DeleteCourseMark(lineID string) {
	if p == nil || p.CourseMarks == nil {
		return
	}
	if _, ok := p.CourseMarks[lineID]; !ok {
		return
	}
	delete(p.CourseMarks, lineID)
	p.touch()
}

// CourseMarksOf lists the marks left in one lesson, keyed by line id.
func (p *Progress) CourseMarksOf(slug string) map[string]CourseMark {
	out := map[string]CourseMark{}
	if p == nil || slug == "" {
		return out
	}
	for lineID, m := range p.CourseMarks {
		if m.Slug == slug {
			out[lineID] = m
		}
	}
	return out
}

// ReadingRecordOf is how far a passage was read, as a fraction.
func (p *Progress) ReadingRecordOf(slug string) ReadingRecord {
	if p.Readings == nil {
		return ReadingRecord{}
	}
	return p.Readings[slug]
}

// PutReadingRecord keeps a passage's place and makes it the one the reading
// shelf offers to continue.
func (p *Progress) PutReadingRecord(slug string, r ReadingRecord, now time.Time) {
	if slug == "" {
		return
	}
	if p.Readings == nil {
		p.Readings = map[string]ReadingRecord{}
	}
	r.Ratio = min(1, max(0, r.Ratio))
	r.At = now.Unix()
	p.Readings[slug] = r
	p.LastReading = slug
	p.touch()
}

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

// Saved marks everything written.
func (p *Progress) Saved() { p.dirty = false }

// Save writes the progress file atomically: a crash mid-write can lose the
// last few answers, but never the file. The file that was there is kept as
// a .bak before it is replaced, so one bad save is never the end of a
// learner's history.
//
// The record is written compactly and synced before the rename. The backup
// is a hard link to the previous inode when the filesystem allows it, which
// costs no bytes and no copy; a copy is the fallback.
func (p *Progress) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	buf, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path + ".bak")
		if err := os.Link(path, path+".bak"); err != nil {
			if old, rerr := os.ReadFile(path); rerr == nil {
				_ = os.WriteFile(path+".bak", old, 0o644)
			}
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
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
		// A record that cannot be read is not a reason to hand the caller a
		// nil pointer: the app still needs a usable record to open with, and
		// the error tells it the file was not loaded.
		return NewProgress(now), err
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
				if b.Courses == nil {
					b.Courses = map[string]CourseRecord{}
				}
				if b.Readings == nil {
					b.Readings = map[string]ReadingRecord{}
				}
				b.Settings.fillDefaults()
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
	if p.Courses == nil {
		p.Courses = map[string]CourseRecord{}
	}
	if p.Readings == nil {
		p.Readings = map[string]ReadingRecord{}
	}
	p.Settings.fillDefaults()
	if p.Version == 0 {
		p.Version = 1
	}
	return &p, nil
}

// DueIDsIn is DueIDs limited to the words one book teaches, which is what the
// book's own page offers when a learner wants to review that book alone.
func (p *Progress) DueIDsIn(book string, now time.Time, limit int) []string {
	out := make([]string, 0, min(limit, 16))
	for _, id := range p.ensure(now).due {
		idx, ok := byID[id]
		if !ok || !bookTeaches(book, idx) {
			continue
		}
		out = append(out, id)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// Learned lists every word the learner has met, weakest first: the words
// closest to slipping are the ones a review list is for.
func (p *Progress) Learned(now time.Time) []string { return p.ensure(now).learned }

// LearnedCount is how many words the learner has met, without sorting them.
func (p *Progress) LearnedCount(now time.Time) int { return len(p.ensure(now).learned) }

// Forecast counts what is due on each of the next days, today first. An
// item already overdue counts today, which is when it will be met.
func (p *Progress) Forecast(now time.Time, days int) []int {
	if days <= 0 {
		days = 1
	}
	f := p.ensure(now).forecast
	out := make([]int, days)
	copy(out, f[:min(days, len(f))])
	return out
}

// DueBuckets splits the queue by how late it is: words more than a day
// overdue, words due today, and the rest that are waiting.
func (p *Progress) DueBuckets(now time.Time) (late, today, later int) {
	b := p.ensure(now).buckets
	return b[0], b[1], b[2]
}

// AverageRetrievability is how much of the learned vocabulary is held
// right now, on the memory model's own terms.
func (p *Progress) AverageRetrievability(now time.Time) float32 {
	return p.ensure(now).avg
}

// retentionDays is the horizon of the memory projection: four weeks plus a
// couple of days, matching the load forecast on the same card.
const retentionDays = 30

// RetentionCurve projects how much of the learned vocabulary will be held
// on each of the next days, today first, if nothing is reviewed in between.
// It is the forgetting curve of the whole vocabulary rather than of one
// card: day 0 is today's average recall and every later point is the mean
// of all learned cards' retrievability at that future moment. A learner can
// see the slope they are on and decide whether to review before it dips
// under the 90% target.
func (p *Progress) RetentionCurve(now time.Time, days int) []float32 {
	if days <= 0 {
		days = 1
	}
	s := p.ensure(now)
	p.ensureRetention(s, now)
	out := make([]float32, days)
	copy(out, s.retention[:min(days, len(s.retention))])
	return out
}

// RetentionBuckets counts learned words by how well they are held now:
// solid at 90% recall or better, slipping between 75% and 90%, and at risk
// below 75%. Together they add up to the learned words in the record.
func (p *Progress) RetentionBuckets(now time.Time) [3]int {
	s := p.ensure(now)
	p.ensureRetention(s, now)
	return s.retBuckets
}

// ensureRetention fills the projection for the snapshot if it belongs to an
// older revision or day. It is lazy so a page that never asks for the curve
// never pays for the power functions, and cached so a page that does ask
// pays once.
func (p *Progress) ensureRetention(s *snapshot, now time.Time) {
	if s.retReady && s.retRev == p.rev && s.retDay == s.day {
		return
	}
	curve := make([]float32, retentionDays)
	var buckets [3]int
	n := 0
	for _, c := range p.Cards {
		if c.State == StateNew || c.Stability <= 0 {
			continue
		}
		n++
		r0 := c.RetrievabilityAt(now)
		switch {
		case r0 >= TargetRetention:
			buckets[0]++
		case r0 >= 0.75:
			buckets[1]++
		default:
			buckets[2]++
		}
		if c.Last == 0 {
			continue
		}
		last := time.Unix(c.Last, 0)
		// R(t) = (1 + factor*t/S)^decay, in days since the last answer at
		// each future day. Day 0 uses the same elapsed time as r0 so the
		// first point matches AverageRetrievability.
		for d := 0; d < retentionDays; d++ {
			elapsed := now.Add(time.Duration(d)*24*time.Hour).Sub(last).Hours() / 24
			curve[d] += float32(c.Retrievability(elapsed))
		}
	}
	if n > 0 {
		for d := range curve {
			curve[d] /= float32(n)
		}
	}
	s.retention = curve
	s.retBuckets = buckets
	s.retReady = true
	s.retRev = p.rev
	s.retDay = s.day
}

// StageCounts counts the learned words in the four buckets.
func (p *Progress) StageCounts(now time.Time) [4]int { return p.ensure(now).stages }
