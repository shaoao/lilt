package domain

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"lilt/internal/cache"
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
	// byID maps a headword to its index in words. Indices rather than
	// pointers keep the table half the size and the heap free of 14 000
	// interior pointers for the collector to scan.
	byID = map[string]uint32{}

	// wordBookMask is which books teach a word, as one bit per book in
	// bookIDs order. The books share most of their vocabulary, so this is
	// also how a book's progress is counted.
	wordBookMask []uint64
	bookIDs      []string
	bookIndex    = map[string]int{}

	// bookList keeps each book's words in its own order as indices into
	// words, which is the order its lessons walk. Sixteen-bit indices
	// hold thirty-five thousand entries in seventy kilobytes where the
	// old string slices spent three megabytes.
	bookList    = map[string][]uint32{}
	bookIDCache = map[string][]string{}

	// The pools are indices as well: a distractor is copied out when it
	// is picked, not kept in seven duplicate copies of the vocabulary.
	poolsByLevel [7][]uint32
	poolsByPOS   [7]map[string][]uint32

	Units    []Unit
	dicts    []Dict
	byLesson = map[string]*Lesson{}
	// The value views are what callers read. Every lesson is copied once
	// into allLessonsVals, and each book's list is a sub-slice of that
	// one table rather than a second copy of its lessons.
	allLessonsVals    []Lesson
	lessonsByBookVals = map[string][]Lesson{}
	allWordIdx        []uint32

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

// reloadMu serialises the two setters that rebuild the shelf at runtime.
var reloadMu sync.Mutex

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
	reloadMu.Lock()
	defer reloadMu.Unlock()
	userBookDir = dir
	load()
}

// SetOnlineBookDir points the loader at the cache a book studied online is
// kept in. It is rebuilt like any other folder: opening a new book online is
// a file appearing there.
func SetOnlineBookDir(dir string) {
	reloadMu.Lock()
	defer reloadMu.Unlock()
	onlineBookDir = dir
	load()
}

// UserBookDir is the folder the learner's own books are read from, so the
// app can show it and open it rather than only describe it.
func UserBookDir() string { return userBookDir }

// OnlineBookDir is the cache the online shelf writes a studied book into.
func OnlineBookDir() string { return onlineBookDir }

// bookMeta is what a shelf scan needs to know about a file before its
// thirty-five hundred word entries are decoded: enough to identify the book,
// name it on the shelf and know whether a later folder replaces it. Skipping
// the words here is what keeps only one book's decoded entries alive at a
// time in load.
type bookMeta struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Sub    string `json:"sub"`
	Source string `json:"source"`
	Level  int    `json:"level"`
}

// bookSource is one file that may provide a book. read is called lazily so
// the scan never holds every book's JSON in memory at once.
type bookSource struct {
	meta   bookMeta
	origin string
	size   int
	path   string
	read   func() ([]byte, error)
}

func readBookMeta(b []byte) (bookMeta, bool) {
	var m bookMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return bookMeta{}, false
	}
	return m, true
}

func normBookMeta(m bookMeta, name string) bookMeta {
	if m.ID == "" {
		m.ID = strings.TrimSuffix(name, ".json")
	}
	if m.Name == "" {
		m.Name = m.ID
	}
	if m.Group == "" {
		m.Group = "我的"
	}
	if m.Level < 1 || m.Level > 6 {
		m.Level = 3
	}
	return m
}

// scanBookSources lists every book file — the built-in shelf first, then the
// online cache, then the learner's own folder — reading only each file's
// metadata. Words stay on disk (or in the embedded filesystem) until the
// winning copy of a book is actually decoded.
func scanBookSources() ([]string, map[string][]bookSource) {
	var order []string
	sources := map[string][]bookSource{}
	add := func(m bookMeta, origin string, size int, path string, read func() ([]byte, error)) {
		if _, seen := sources[m.ID]; !seen {
			order = append(order, m.ID)
		}
		sources[m.ID] = append(sources[m.ID], bookSource{meta: m, origin: origin, size: size, path: path, read: read})
	}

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
			m, ok := readBookMeta(b)
			if !ok {
				continue
			}
			m = normBookMeta(m, name)
			fileName := name
			add(m, OriginBuiltin, len(b), "", func() ([]byte, error) {
				return bookFS.ReadFile("books/" + fileName)
			})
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
			path := filepath.Join(dir, name)
			b, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			m, ok := readBookMeta(b)
			if !ok {
				continue
			}
			m = normBookMeta(m, name)
			p := path
			add(m, origin, len(b), p, func() ([]byte, error) {
				return os.ReadFile(p)
			})
		}
	}
	return order, sources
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
	// Every derived lookup table is rebuilt from the new shelf; the
	// search index and the resolve caches must not outlive the words they
	// were built from.
	defer resetLookup()
	words = make([]Word, 0, 15000)
	byID = make(map[string]uint32, 15000)
	wordBookMask = make([]uint64, 0, 15000)
	bookIDs, bookIndex = nil, map[string]int{}
	bookList, bookIDCache = map[string][]uint32{}, map[string][]string{}
	poolsByLevel, poolsByPOS = [7][]uint32{}, [7]map[string][]uint32{}
	Units, dicts = nil, nil
	byLesson = map[string]*Lesson{}
	allLessonsVals, lessonsByBookVals = nil, map[string][]Lesson{}
	allWordIdx = nil
	bookBytes = map[string]int{}
	bookOrigin = map[string]string{}

	order, sources := scanBookSources()
	if len(order) == 0 {
		return
	}
	docs := loadWords(order, sources)
	if len(docs) == 0 {
		return
	}
	buildCourse(docs)
	fillLessonIndex()
	buildPools()
	dicts = buildDicts(docs)
}

// loadWords decodes each book's winning file, folds its entries into the
// shared vocabulary, and drops the parsed file before the next one is read.
// A word's level is the easiest book that asks for it: a word 中考 already
// wants is a level-1 word even if GRE lists it too. That is what makes a
// distractor plausible — it comes from the same shelf height as the answer —
// and it needs no frequency table of its own, because the shelf already says
// which words are for beginners.
func loadWords(order []string, sources map[string][]bookSource) []bookDoc {
	out := make([]bookDoc, 0, len(order))
	for _, id := range order {
		cands := sources[id]
		var (
			doc  bookDoc
			src  bookSource
			have bool
		)
		// The highest-priority file that actually decodes into a book wins;
		// a broken override falls back to the copy it replaced instead of
		// silently removing the book from the shelf.
		for i := len(cands) - 1; i >= 0; i-- {
			b, err := cands[i].read()
			if err != nil {
				continue
			}
			d, ok := decodeBook(b, cands[i].meta.ID+".json")
			if !ok {
				continue
			}
			d.Name, d.Group, d.Sub, d.Source, d.Level =
				cands[i].meta.Name, cands[i].meta.Group, cands[i].meta.Sub, cands[i].meta.Source, cands[i].meta.Level
			doc, src, have = d, cands[i], true
			break
		}
		if !have {
			continue
		}
		bookBytes[doc.ID] = src.size
		bookOrigin[doc.ID] = src.origin
		if src.origin == OriginOnline && src.path != "" {
			// A book studied from the online shelf is cache: opening it
			// keeps it fresh so the month-old sweep leaves it alone.
			cache.Touch(src.path)
		}
		bookIndex[doc.ID] = len(bookIDs)
		bookIDs = append(bookIDs, doc.ID)
		bitIdx := len(bookIDs) - 1
		var bit uint64
		if bitIdx < 64 {
			bit = uint64(1) << uint(bitIdx)
		}

		list := make([]uint32, 0, len(doc.Words))
		seen := make(map[uint32]bool, len(doc.Words))
		for _, bw := range doc.Words {
			en := strings.ToLower(strings.TrimSpace(bw.W))
			if en == "" || strings.TrimSpace(bw.ZH) == "" {
				continue
			}
			if i, ok := byID[en]; ok {
				w := &words[i]
				if doc.Level < w.Level {
					w.Level = doc.Level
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
				if !seen[i] {
					seen[i] = true
					list = append(list, i)
					if bit != 0 {
						wordBookMask[i] |= bit
					}
				}
				continue
			}
			i := uint32(len(words))
			words = append(words, Word{
				EN: en, IPA: bw.IPA, ZH: strings.TrimSpace(bw.ZH), POS: bw.POS,
				Level: clampLevel(doc.Level), Example: bw.EX, ExampleZH: bw.EXZH,
			})
			byID[en] = i
			wordBookMask = append(wordBookMask, bit)
			seen[i] = true
			list = append(list, i)
		}
		bookList[doc.ID] = list
		doc.Words = nil
		out = append(out, doc)
	}
	return out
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
		list := StudyOrder(BookWordIDs(d.ID), d.ID)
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
	// One value table in path order; a book's lessons sit next to each
	// other there because the course is built one book after another, so
	// each book's list is a sub-slice of this table, not a copy.
	allLessonsVals = allLessonsVals[:0]
	ranges := make(map[string][2]int, len(dicts))
	for u := range Units {
		unit := &Units[u]
		r := ranges[unit.Book]
		if _, ok := ranges[unit.Book]; !ok {
			r[0] = len(allLessonsVals)
		}
		for l := range unit.Lessons {
			lesson := &unit.Lessons[l]
			lesson.Unit = unit.Index
			lesson.Level = unit.Level
			byLesson[lesson.ID] = lesson
			allLessonsVals = append(allLessonsVals, *lesson)
		}
		r[1] = len(allLessonsVals)
		ranges[unit.Book] = r
	}
	lessonsByBookVals = make(map[string][]Lesson, len(ranges))
	for book, r := range ranges {
		lessonsByBookVals[book] = allLessonsVals[r[0]:r[1]:r[1]]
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
		for _, idx := range bookList[d.ID] {
			d.Words++
			d.Stages[stageSlot(words[idx].Level)]++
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
func LessonsIn(book string) []Lesson { return lessonsByBookVals[book] }

// WordCount is how many distinct words the shelf holds, across every book.
func WordCount() int { return len(words) }

// TotalLessons is how many sittings every book adds up to.
func TotalLessons() int { return len(allLessonsVals) }

// BookWordsPreview returns the first n words of a book, which is what a
// learner wants to see before choosing it: what the words actually look like.
func BookWordsPreview(id string, n int) []Word {
	list := bookList[id]
	if len(list) > n {
		list = list[:n]
	}
	out := make([]Word, 0, len(list))
	for _, idx := range list {
		out = append(out, words[idx])
	}
	return out
}

// BookWordIDs lists a book's words in the order it walks them, as ids.
// The slice is cached for the book and must not be changed.
func BookWordIDs(id string) []string {
	if ids, ok := bookIDCache[id]; ok {
		return ids
	}
	list := bookList[id]
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	for i, idx := range list {
		ids[i] = words[idx].EN
	}
	bookIDCache[id] = ids
	return ids
}

// bookTeaches reports whether book id holds the word at index i.
func bookTeaches(book string, i uint32) bool {
	bi, ok := bookIndex[book]
	if !ok {
		return false
	}
	if bi < 64 {
		return wordBookMask[i]&(1<<uint(bi)) != 0
	}
	for _, idx := range bookList[book] {
		if idx == i {
			return true
		}
	}
	return false
}

// WordBooks lists the ids of the books that teach a word. It is derived from
// the book masks rather than kept as another map of slices.
func WordBooks(id string) []string {
	i, ok := byID[id]
	if !ok {
		return nil
	}
	var out []string
	for bi, book := range bookIDs {
		if bi < 64 {
			if wordBookMask[i]&(1<<uint(bi)) != 0 {
				out = append(out, book)
			}
			continue
		}
		for _, idx := range bookList[book] {
			if idx == i {
				out = append(out, book)
				break
			}
		}
	}
	return out
}

// BookBytes is the size of the book's file on disk, or of the embedded file
// for a built-in book.
func BookBytes(id string) int { return bookBytes[id] }

// Lookup returns the word with that headword.
func Lookup(term string) (Word, bool) {
	i, ok := byID[term]
	if !ok {
		return Word{}, false
	}
	return words[i], true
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
func AllLessons() []Lesson { return allLessonsVals }

// LessonIndex is the lesson's place along the whole path, from zero.
func LessonIndex(id string) int {
	for i, l := range allLessonsVals {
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
		ls := lessonsByBookVals[d.ID]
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
		poolsByPOS[lv] = map[string][]uint32{}
		poolsByLevel[lv] = poolsByLevel[lv][:0]
	}
	allWordIdx = make([]uint32, len(words))
	for i := range words {
		allWordIdx[i] = uint32(i)
		w := words[i]
		lv := clampLevel(w.Level)
		poolsByLevel[lv] = append(poolsByLevel[lv], uint32(i))
		poolsByPOS[lv][w.POS] = append(poolsByPOS[lv][w.POS], uint32(i))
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
	tries := [][]uint32{
		poolsByPOS[lv][w.POS],
		poolsByLevel[lv],
		allWordIdx,
	}
	for _, pool := range tries {
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	// Nothing indexed was wide enough, which only happens at the very edges
	// of the vocabulary; widen by level until something fits.
	for _, delta := range []int{1, 2, 6} {
		var pool []uint32
		for l := max(1, lv-delta); l <= min(6, lv+delta); l++ {
			pool = append(pool, poolsByLevel[l]...)
		}
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	return nil
}

// sample walks a pool of indices with a stride and keeps the first n words
// that are not the answer itself and do not share its gloss.
func sample(pool []uint32, w Word, n int, seed int) []Word {
	size := len(pool)
	if size < n {
		return nil
	}
	out := make([]Word, 0, n)
	start := (seed*7 + 3) % size
	step := 1 + (seed*13+5)%max(1, size-1)
	seen := map[string]bool{w.EN: true}
	for k := 0; k < size && len(out) < n; k++ {
		o := words[pool[(start+k*step)%size]]
		if seen[o.EN] || o.ZH == w.ZH {
			continue
		}
		seen[o.EN] = true
		out = append(out, o)
	}
	return out
}
