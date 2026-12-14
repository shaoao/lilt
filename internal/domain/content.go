package domain

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A word book is a file.
//
// That sentence is the whole design. The shelf is a folder of JSON files — one
// file per book, the book's own name and blurb inside it, the words in the
// order the book walks them — and the course is built from whatever files are
// there. Adding a book is dropping a file into the folder; it is not a
// release.
//
// Two folders are read, in this order: the books built into the program
// (books/*.json, embedded below — the shelf a learner starts with) and the
// learner's own folder (SetUserBookDir). A file in the second folder with the
// id of a built-in book replaces it, which is how a book gets corrected
// without waiting for a version.
//
//go:embed books/*.json
var bookFS embed.FS

// BookIntro is the hand-written opening: the only book written by hand rather
// than assembled from a dictionary, and the one a new learner starts on.
const BookIntro = "intro"

// bookWord is one entry as a book file writes it. Only W and ZH are required;
// a file with just those two still makes a usable book, which is the point —
// a learner's own list is usually a column of words and a column of meanings.
type bookWord struct {
	W    string `json:"w"`
	IPA  string `json:"ipa"`
	POS  string `json:"pos"`
	ZH   string `json:"zh"`
	EX   string `json:"ex"`
	EXZH string `json:"exzh"`
}

// bookDoc is one book file.
type bookDoc struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Group  string     `json:"group"`
	Sub    string     `json:"sub"`
	Source string     `json:"source"`
	Level  int        `json:"level"`
	Words  []bookWord `json:"words"`
}

// Word is one item of the core vocabulary.
//
// The order of the fields is the order the word is introduced in: a learner
// meets a word, hears it, sees what it means, then meets it inside a sentence
// they can already read.
type Word struct {
	// EN is the headword and doubles as its identity.
	EN string `json:"en"`
	// IPA is the pronunciation in the International Phonetic Alphabet, as
	// the system voice says it.
	IPA string `json:"ipa"`
	// ZH is the meaning in the learner's own language.
	ZH string `json:"zh"`
	// POS is the part of speech, abbreviated.
	POS string `json:"pos"`
	// Level is 1 for the words the easiest book asks for to 6 for the ones
	// only GRE does. It is derived from the shelf, not stored: see
	// gradeWords.
	Level int `json:"level"`
	// Example is a short sentence the word lives in.
	Example string `json:"example"`
	// ExampleZH is that sentence in the learner's language.
	ExampleZH string `json:"example_zh"`
}

// Lesson is one sitting: a handful of words and the exercises around them.
type Lesson struct {
	ID     string
	Title  string
	Sub    string
	Unit   int
	Words  []string
	Level  int
	Review bool
}

// Unit groups lessons that teach one stretch of one book.
type Unit struct {
	Index    int
	Title    string
	Subtitle string
	Level    int
	// Book is the word list this unit belongs to.
	Book string
	// Stage is how hard the unit's words are, from the book levels of its
	// words: 入门 / 常见 / 进阶 / 挑战.
	Stage   string
	Lessons []Lesson
}

// A Dict is one word book a learner can study: the hand-written opening, an
// exam list, or a file they dropped into the folder themselves.
//
// Nothing is lost by switching: a word's memory belongs to the word, not to
// the book it was met in, and a book remembers which lesson of itself was last
// finished.
type Dict struct {
	ID    string
	Title string
	Sub   string
	// Group shelves the books: 起步 / 升学 / 大学 / 经典 / 留学 / 进阶 /
	// 兴趣 / 我的.
	Group string
	Level int
	// Source names the file the book came from, for the about line.
	Source string
	// Stages counts the book's words by difficulty: 入门 / 常见 / 进阶 /
	// 挑战. The shelf draws it as one bar, so a learner can see what a book
	// asks of them before opening it.
	Stages [4]int

	Units   []int
	Words   int
	Lessons int
}

// groupOrder is the shelf's order. A group not named here sits at the end,
// which is where a learner's own books belong.
var groupOrder = []string{"起步", "升学", "大学", "经典", "留学", "进阶", "兴趣", "我的"}

func groupRank(g string) int {
	for i, name := range groupOrder {
		if g == name {
			return i
		}
	}
	return len(groupOrder)
}

var (
	// words is every word in every book, once, in the order the shelf
	// meets them.
	words []Word
	byID  = map[string]*Word{}

	// wordBooks is which books teach a word. The books share most of their
	// vocabulary, so this is also how a book's progress is counted.
	wordBooks = map[string][]string{}

	// bookList keeps each book's words in its own order, which is the order
	// its lessons walk.
	bookList = map[string][]string{}

	poolsByLevel [7][]Word
	poolsByPOS   [7]map[string][]Word

	Units         []Unit
	dicts         []Dict
	allLessons    []Lesson
	byLesson      = map[string]*Lesson{}
	lessonsByBook = map[string][]Lesson{}

	// bookBytes is how big each book's file is, so the shelf can say what a
	// book costs before it is opened — the same fact for a built-in book, a
	// downloaded one and an online one.
	bookBytes = map[string]int{}

	// bookOrigin remembers the folder a book was read from, so the shelf can
	// tell a book that came with the app from one fetched online without
	// putting a visible label in the file itself.
	bookOrigin = map[string]string{}
)

// The places a book can come from.
const (
	// OriginBuiltin is a book embedded in the binary.
	OriginBuiltin = "builtin"
	// OriginOnline is a book in the cache the online shelf writes to.
	OriginOnline = "online"
	// OriginUser is a book in the learner's own folder, whether dropped
	// there by hand or downloaded from the shelf.
	OriginUser = "user"
)

// BookOrigin is where a book was read from, or empty for a book that is not
// on the shelf.
func BookOrigin(id string) string { return bookOrigin[id] }

// userBookDir is the folder a learner can drop their own book files into. It
// is empty in tests and when the app has no data directory.
var userBookDir string

// onlineBookDir is the folder books fetched from the online shelf are kept
// in. A book studied online is written here, so the next launch still has it
// and its progress with it. It is read between the built-in shelf and the
// learner's own folder: downloading a book writes the same file into the
// learner's folder, which then wins.
var onlineBookDir string

// SetUserBookDir points the loader at the learner's own book folder. Files
// there are read after the built-in ones and may replace a book with the same
// id. The shelf is then rebuilt, because a folder nobody loaded is a folder
// the learner cannot see.
func SetUserBookDir(dir string) {
	userBookDir = dir
	load()
}

// SetOnlineBookDir points the loader at the cache a book studied online is
// kept in. It is rebuilt like any other folder: opening a new book online is
// a file appearing there.
func SetOnlineBookDir(dir string) {
	onlineBookDir = dir
	load()
}

// UserBookDir is the folder the learner's own books are read from, so the
// app can show it and open it rather than only describe it.
func UserBookDir() string { return userBookDir }

// OnlineBookDir is the cache the online shelf writes a studied book into.
func OnlineBookDir() string { return onlineBookDir }

// loadBookDocs reads every book file: the built-in shelf first, then the
// learner's own folder. A file that will not parse is skipped rather than
// fatal — one broken book must not cost the other twelve.
func loadBookDocs() []bookDoc {
	var out []bookDoc
	index := map[string]int{}

	entries, err := bookFS.ReadDir("books")
	if err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			b, err := bookFS.ReadFile("books/" + name)
			if err != nil {
				continue
			}
			if d, ok := decodeBook(b, name); ok {
				index[d.ID] = len(out)
				out = append(out, d)
				bookBytes[d.ID] = len(b)
				bookOrigin[d.ID] = OriginBuiltin
			}
		}
	}

	// The two writable folders are read in the order they are trusted: the
	// online cache first, so a book that was studied online is on the shelf,
	// then the learner's own folder, so a downloaded copy replaces it.
	for _, dir := range []string{onlineBookDir, userBookDir} {
		if dir == "" {
			continue
		}
		origin := OriginOnline
		if dir == userBookDir {
			origin = OriginUser
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			d, ok := decodeBook(b, name)
			if !ok {
				continue
			}
			if i, ok := index[d.ID]; ok {
				out[i] = d
			} else {
				index[d.ID] = len(out)
				out = append(out, d)
			}
			bookBytes[d.ID] = len(b)
			bookOrigin[d.ID] = origin
		}
	}
	return out
}

// decodeBook reads one file into a book, filling in what a hand-written file
// leaves out: an id from the file name, a group, a level.
func decodeBook(b []byte, name string) (bookDoc, bool) {
	var d bookDoc
	if err := json.Unmarshal(b, &d); err != nil {
		return bookDoc{}, false
	}
	if len(d.Words) == 0 {
		return bookDoc{}, false
	}
	if d.ID == "" {
		d.ID = strings.TrimSuffix(name, ".json")
	}
	if d.Name == "" {
		d.Name = d.ID
	}
	if d.Group == "" {
		d.Group = "我的"
	}
	if d.Level < 1 || d.Level > 6 {
		d.Level = 3
	}
	return d, true
}

func init() {
	load()
}

// load builds the whole vocabulary from the book files. It is separate from
// init because the folder can change after the program starts: pointing the
// loader somewhere else rebuilds the shelf, and every derived table with it.
//
// The tables are rebuilt from scratch rather than added to, so a reload can
// never leave a word from a folder that is no longer read behind.
func load() {
	words, byID = nil, map[string]*Word{}
	wordBooks, bookList = map[string][]string{}, map[string][]string{}
	poolsByLevel, poolsByPOS = [7][]Word{}, [7]map[string][]Word{}
	Units, dicts, allLessons = nil, nil, nil
	byLesson, lessonsByBook = map[string]*Lesson{}, map[string][]Lesson{}
	bookBytes = map[string]int{}
	bookOrigin = map[string]string{}

	docs := loadBookDocs()
	if len(docs) == 0 {
		return
	}
	gradeWords(docs)
	buildCourse(docs)
	fillLessonIndex()
	buildPools()
	dicts = buildDicts(docs)
}

// gradeWords folds every book's words into one vocabulary.
//
// A word's level is the easiest book that asks for it: a word 中考 already
// wants is a level-1 word even if GRE lists it too. That is what makes a
// distractor plausible — it comes from the same shelf height as the answer —
// and it needs no frequency table of its own, because the shelf already says
// which words are for beginners.
func gradeWords(docs []bookDoc) {
	at := map[string]int{}
	for _, d := range docs {
		for _, bw := range d.Words {
			en := strings.ToLower(strings.TrimSpace(bw.W))
			if en == "" || strings.TrimSpace(bw.ZH) == "" {
				continue
			}
			bookList[d.ID] = append(bookList[d.ID], en)
			if i, ok := at[en]; ok {
				w := &words[i]
				if d.Level < w.Level {
					w.Level = d.Level
				}
				if w.IPA == "" {
					w.IPA = bw.IPA
				}
				if w.POS == "" {
					w.POS = bw.POS
				}
				if w.Example == "" && bw.EX != "" {
					w.Example, w.ExampleZH = bw.EX, bw.EXZH
				}
				continue
			}
			at[en] = len(words)
			words = append(words, Word{
				EN: en, IPA: bw.IPA, ZH: strings.TrimSpace(bw.ZH), POS: bw.POS,
				Level: clampLevel(d.Level), Example: bw.EX, ExampleZH: bw.EXZH,
			})
		}
	}
	byID = make(map[string]*Word, len(words))
	for i := range words {
		byID[words[i].EN] = &words[i]
	}
	// A book's list may name a word twice if its file does; the second copy
	// would teach nothing, and a duplicate on a matching board is a board
	// that cannot be finished.
	for id, list := range bookList {
		seen := make(map[string]bool, len(list))
		clean := make([]string, 0, len(list))
		for _, en := range list {
			if seen[en] {
				continue
			}
			seen[en] = true
			clean = append(clean, en)
			wordBooks[en] = append(wordBooks[en], id)
		}
		bookList[id] = clean
	}
}

func clampLevel(l int) int {
	if l < 1 {
		return 1
	}
	if l > 6 {
		return 6
	}
	return l
}

// buildCourse lays every book out as lessons, one book after another, so a
// switch of books is a change of road rather than a jump within one.
//
// A lesson is four to seven words, never the same length twice in a row: a
// fixed five makes every sitting feel the same size, and the point of a lesson
// is that it fits the minute the learner actually has. Twelve lessons make a
// unit, so a unit lasts a week rather than an afternoon.
func buildCourse(docs []bookDoc) {
	const perUnit = 12
	sizes := []int{4, 5, 6, 5, 7, 4, 6, 5, 5, 6, 4, 7}

	unitIndex := 0
	for _, d := range docs {
		// The path is dealt from difficulty, not from the file's order: easy
		// words first, a hard one only now and then, and every sitting starts
		// with the easiest word it holds.
		list := StudyOrder(bookList[d.ID], d.ID)
		var (
			unit *Unit
			step int
			part int
			own  int
			uSum int
			uN   int
		)
		for i := 0; i < len(list); {
			size := sizes[step%len(sizes)]
			if i+size > len(list) {
				size = len(list) - i
			}
			// A last lesson of one or two words is not a lesson; it joins
			// the one before it instead.
			if size < 4 {
				if unit != nil && len(unit.Lessons) > 0 {
					last := &unit.Lessons[len(unit.Lessons)-1]
					last.Words = append(last.Words, list[i:]...)
					last.Sub = joinWords(last.Words, 3)
				}
				break
			}
			chunk := warmUpWords(list[i : i+size])
			if unit == nil || len(unit.Lessons) >= perUnit {
				unitIndex++
				part++
				Units = append(Units, Unit{
					Index: unitIndex,
					Title: d.Name + " · 第 " + itoaDomain(part) + " 段",
					Book:  d.ID,
				})
				unit = &Units[len(Units)-1]
				uSum, uN = 0, 0
			}
			own++
			sum := 0
			for _, en := range chunk {
				sum += MustWord(en).Level
			}
			unit.Lessons = append(unit.Lessons, Lesson{
				ID:    d.ID + pad4(own),
				Title: "第 " + itoaDomain(own) + " 课",
				Sub:   joinWords(chunk, 3),
				Words: append([]string(nil), chunk...),
			})
			uSum += sum
			uN += len(chunk)
			mean := float64(uSum) / float64(max(1, uN))
			unit.Stage = stageOf(mean)
			unit.Level = clampLevel(int(mean + 0.5))
			// The range is written from what the unit holds, so a short
			// last unit does not promise a lesson it does not have.
			first := own - len(unit.Lessons) + 1
			unit.Subtitle = "第 " + itoaDomain(first) + "–" + itoaDomain(own) + " 课 · " +
				itoaDomain(len(unit.Lessons)) + " 节"
			i += size
			step++
		}
	}
}

// joinWords writes the first n words of a list on one line, which is what a
// learner scanning a lesson wants to see: which words are in there.
func joinWords(list []string, n int) string {
	head := list
	if len(head) > n {
		head = head[:n]
	}
	s := strings.Join(head, " · ")
	if len(list) > n {
		s += " +" + itoaDomain(len(list)-n)
	}
	return s
}

func fillLessonIndex() {
	allLessons = allLessons[:0]
	for u := range Units {
		unit := &Units[u]
		for l := range unit.Lessons {
			lesson := &unit.Lessons[l]
			lesson.Unit = unit.Index
			lesson.Level = unit.Level
			byLesson[lesson.ID] = lesson
			lessonsByBook[unit.Book] = append(lessonsByBook[unit.Book], *lesson)
		}
		allLessons = append(allLessons, unit.Lessons...)
	}
}

// stageOf labels a unit by how hard its words are, computed from the mean
// level of what it teaches. A learner deciding what to do with twenty minutes
// should not have to open a unit to find out whether it is an easy one.
func stageOf(meanLevel float64) string {
	switch {
	case meanLevel <= 1.6:
		return "入门"
	case meanLevel <= 2.6:
		return "常见"
	case meanLevel <= 4.2:
		return "进阶"
	default:
		return "挑战"
	}
}

// stageSlot is where a word level falls in the four-bucket difficulty bar.
func stageSlot(level int) int {
	switch {
	case level <= 2:
		return 0
	case level == 3:
		return 1
	case level <= 5:
		return 2
	default:
		return 3
	}
}

// buildDicts totals each book: how much it holds, how many sittings, and how
// its words spread over the four difficulty buckets.
func buildDicts(docs []bookDoc) []Dict {
	out := make([]Dict, 0, len(docs))
	at := map[string]int{}
	for _, d := range docs {
		at[d.ID] = len(out)
		out = append(out, Dict{
			ID: d.ID, Title: d.Name, Sub: d.Sub, Group: d.Group,
			Level: clampLevel(d.Level), Source: d.Source,
		})
	}
	for i := range out {
		d := &out[i]
		for _, en := range bookList[d.ID] {
			d.Words++
			d.Stages[stageSlot(MustWord(en).Level)]++
		}
	}
	for _, u := range Units {
		i, ok := at[u.Book]
		if !ok {
			continue
		}
		out[i].Units = append(out[i].Units, u.Index)
		out[i].Lessons += len(u.Lessons)
	}
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := groupRank(out[i].Group), groupRank(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return false
	})
	return out
}

// pad4 zero-pads a lesson number, so ids sort as the path does.
func pad4(n int) string {
	s := itoaDomain(n)
	for len(s) < 4 {
		s = "0" + s
	}
	return s
}

func itoaDomain(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Dicts lists every word book, shelved in the order they are studied.
func Dicts() []Dict { return dicts }

// DictByID returns one word book by id.
func DictByID(id string) (Dict, bool) {
	for _, d := range dicts {
		if d.ID == id {
			return d, true
		}
	}
	return Dict{}, false
}

// DictOf is the word book a unit belongs to.
func DictOf(u Unit) (Dict, bool) { return DictByID(u.Book) }

// LessonsIn lists one book's lessons in the order it walks them, which is the
// list the path and the next lesson both read.
func LessonsIn(book string) []Lesson { return lessonsByBook[book] }

// WordCount is how many distinct words the shelf holds, across every book.
func WordCount() int { return len(words) }

// TotalLessons is how many sittings every book adds up to.
func TotalLessons() int { return len(allLessons) }

// BookWordsPreview returns the first n words of a book, which is what a
// learner wants to see before choosing it: what the words actually look like.
func BookWordsPreview(id string, n int) []Word {
	list := bookList[id]
	if len(list) > n {
		list = list[:n]
	}
	out := make([]Word, 0, len(list))
	for _, en := range list {
		out = append(out, MustWord(en))
	}
	return out
}

// BookWordIDs lists a book's words in the order it walks them, as ids.
// The slice is the book's own and must not be changed.
func BookWordIDs(id string) []string { return bookList[id] }

// BookBytes is the size of the book's file on disk, or of the embedded file
// for a built-in book.
func BookBytes(id string) int { return bookBytes[id] }

// Lookup returns the word with that headword.
func Lookup(term string) (Word, bool) {
	w, ok := byID[term]
	if !ok {
		return Word{}, false
	}
	return *w, true
}

// MustWord returns the word with that headword, or an empty one.
func MustWord(term string) Word {
	w, _ := Lookup(term)
	return w
}

// Gloss is the word's most common meaning: the first sense of its entry,
// with parenthetical asides and the senses after it dropped. A dictionary
// entry is written for a reader who wants all of it; a verdict needs the
// one meaning a learner should have had in mind.
func (w Word) Gloss() string {
	s := w.ZH
	var b strings.Builder
	depth := 0
	cut := false
	for _, r := range s {
		switch {
		case r == '（' || r == '(' || r == '【' || r == '[' || r == '《':
			depth++
		case r == '）' || r == ')' || r == '】' || r == ']' || r == '》':
			if depth > 0 {
				depth--
			}
		case depth > 0:
			// An aside says which field a sense belongs to, not what the
			// word means.
		case strings.ContainsRune("；;，,、/／", r):
			cut = true
		default:
			b.WriteRune(r)
		}
		if cut {
			break
		}
	}
	out := strings.Trim(b.String(), " ：:。.，,、~～")
	if out == "" {
		out = strings.TrimSpace(w.ZH)
	}
	return shortGloss(out)
}

// shortGloss keeps a gloss inside one line's worth of characters, so a
// verdict never grows a second line because a dictionary was thorough.
func shortGloss(s string) string {
	const limit = 14
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}

// LessonByID returns the lesson with that id.
func LessonByID(id string) (Lesson, bool) {
	l, ok := byLesson[id]
	if !ok {
		return Lesson{}, false
	}
	return *l, true
}

// AllLessons lists every lesson in the order the path shows them.
func AllLessons() []Lesson { return allLessons }

// LessonIndex is the lesson's place along the whole path, from zero.
func LessonIndex(id string) int {
	for i, l := range AllLessons() {
		if l.ID == id {
			return i
		}
	}
	return -1
}

// NextLesson is the lesson after the one with that id, on the same shelf.
func NextLesson(id string) (Lesson, bool) {
	// The next lesson is the next one in the same book. Walking the whole
	// shelf instead would step from the last lesson of 中考 into the first
	// of 高考, which is a different course and not what "next" means.
	for _, d := range dicts {
		ls := lessonsByBook[d.ID]
		for i, l := range ls {
			if l.ID != id {
				continue
			}
			if i+1 < len(ls) {
				return ls[i+1], true
			}
			return Lesson{}, false
		}
	}
	return Lesson{}, false
}

// UnitByIndex returns one unit of the path.
func UnitByIndex(i int) (Unit, bool) {
	for _, u := range Units {
		if u.Index == i {
			return u, true
		}
	}
	return Unit{}, false
}

// Tokens splits a sentence into the words a learner can tap. The punctuation
// around a word is dropped: a piece of a sentence is a word, and a full stop
// on one piece would tell the learner that this is the last one before they
// have read the rest. The pieces are joined with spaces when they are put
// back together, so the line still reads as the sentence it is.
func Tokens(sentence string) []string {
	fields := strings.Fields(sentence)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if t := strings.Trim(f, ".,!?;:\"'“”‘’()[]{}-—…/"); t != "" {
			out = append(out, t)
			continue
		}
		// A token that is only punctuation is kept as it is: dropping it
		// would silently shorten a sentence that has a dash of its own.
		out = append(out, f)
	}
	return out
}

// buildPools fills the indexes the distractors are drawn from.
func buildPools() {
	for lv := range poolsByPOS {
		poolsByPOS[lv] = map[string][]Word{}
		poolsByLevel[lv] = poolsByLevel[lv][:0]
	}
	for _, w := range words {
		lv := clampLevel(w.Level)
		poolsByLevel[lv] = append(poolsByLevel[lv], w)
		poolsByPOS[lv][w.POS] = append(poolsByPOS[lv][w.POS], w)
	}
}

// Distractors picks words from the same part of speech and a nearby level,
// which is what makes a wrong option plausible rather than obviously wrong.
//
// Three pools, each tried in turn: the same part of speech at the same level,
// then the same level at all, then the whole vocabulary. The pools are
// indexed, and a stride through one picks a spread of choices rather than a
// cluster, so the same seed always draws the same options — which is what lets
// the view rebuild a question on every frame without the answers moving under
// the learner's hand.
func Distractors(w Word, n int, seed int) []Word {
	lv := clampLevel(w.Level)
	tries := [][]Word{
		poolsByPOS[lv][w.POS],
		poolsByLevel[lv],
		words,
	}
	for _, pool := range tries {
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	// Nothing indexed was wide enough, which only happens at the very edges
	// of the vocabulary; widen by level until something fits.
	for _, delta := range []int{1, 2, 6} {
		var pool []Word
		for l := max(1, lv-delta); l <= min(6, lv+delta); l++ {
			pool = append(pool, poolsByLevel[l]...)
		}
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	return nil
}

// sample walks a pool with a stride and keeps the first n words that are not
// the answer itself and do not share its gloss.
func sample(pool []Word, w Word, n int, seed int) []Word {
	size := len(pool)
	if size < n {
		return nil
	}
	out := make([]Word, 0, n)
	start := (seed*7 + 3) % size
	step := 1 + (seed*13+5)%max(1, size-1)
	seen := map[string]bool{w.EN: true}
	for k := 0; k < size && len(out) < n; k++ {
		o := pool[(start+k*step)%size]
		if seen[o.EN] || o.ZH == w.ZH {
			continue
		}
		seen[o.EN] = true
		out = append(out, o)
	}
	return out
}
