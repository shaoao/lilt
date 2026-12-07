// Package listening is the New Concept English shelf: four books, 276
// lessons of American-English audio and a subtitle file for each.
//
// The audio does not live in this program. It lives in a GitHub repository
// of the same content, served through the CDN the online word shelf already
// uses, and is cached locally the first time a lesson is opened. The
// catalog below is the only thing compiled in: it is what the shelf needs
// to draw itself without a network.
package listening

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

//go:embed catalog.tsv
var catalogTSV string

// Repo is the repository that holds the audio. It is a fork of the original
// collection, made so the shelf has a stable name of its own to address.
const Repo = "shaoao/New-Concept-English"

// mirrors are the same repository served by the CDN's edges, tried in turn.
// One edge sometimes answers 403 for a file it has not cached while another
// has it, so a file that exists is a file that opens.
var mirrors = []string{
	"https://cdn.jsdmirror.com/gh/" + Repo + "@main",
	"https://fastly.jsdelivr.net/gh/" + Repo + "@main",
	"https://gcore.jsdelivr.net/gh/" + Repo + "@main",
	"https://testingcf.jsdelivr.net/gh/" + Repo + "@main",
}

// lrcMirrors is the collection the bilingual subtitles come from. The
// audio's own subtitles are English only; this collection pairs every line
// with its Chinese translation, and it is kept separate so the two can be
// fetched from the source that has each.
var lrcMirrors = []string{
	"https://cdn.jsdmirror.com/gh/wychl/nce@main",
	"https://fastly.jsdelivr.net/gh/wychl/nce@main",
	"https://gcore.jsdelivr.net/gh/wychl/nce@main",
	"https://testingcf.jsdelivr.net/gh/wychl/nce@main",
}

// Lesson is one audio file: the number a book calls it by, its title, and
// where its audio and lyrics live in the repository.
type Lesson struct {
	Book   int
	Number string
	Title  string
	MP3    string
	LRC    string
	// Bytes is the size of the audio file, so the shelf can say how large
	// a lesson is before it is fetched.
	Bytes int64
}

// Book is one of the four volumes.
type Book struct {
	Number  int
	Title   string
	English string
	Sub     string
	Lessons []Lesson
}

var (
	parseOnce sync.Once
	books     []Book
)

// booksMeta is the fixed description of the four volumes. The audio files
// only know "第1册"; the shelf says what the volume is about.
var booksMeta = []Book{
	{Number: 1, Title: "英语初阶", English: "First Things First", Sub: "从第一句开始，打牢句型与发音"},
	{Number: 2, Title: "实践与进步", English: "Practice and Progress", Sub: "把学过的句型放进完整的段落"},
	{Number: 3, Title: "培养技能", English: "Developing Skills", Sub: "更长的文章，更细的语气与逻辑"},
	{Number: 4, Title: "流利英语", English: "Fluency in English", Sub: "原汁原味的课文，走向流利"},
}

// Books returns the four volumes, each with its lessons in order.
func Books() []Book {
	parseOnce.Do(parse)
	return books
}

// BookByNumber finds a volume by its number, 1 to 4.
func BookByNumber(n int) (Book, bool) {
	for _, b := range Books() {
		if b.Number == n {
			return b, true
		}
	}
	return Book{}, false
}

// parse reads the embedded catalog. Its columns are: book, number, title,
// audio path, lyric path, audio size.
func parse() {
	byNumber := make(map[int]*Book, len(booksMeta))
	for i := range booksMeta {
		b := booksMeta[i]
		b.Lessons = nil
		byNumber[b.Number] = &b
	}
	for _, line := range strings.Split(catalogTSV, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 5 {
			continue
		}
		book, _ := strconv.Atoi(f[0])
		size, _ := strconv.ParseInt(f[5], 10, 64)
		b := byNumber[book]
		if b == nil {
			continue
		}
		b.Lessons = append(b.Lessons, Lesson{
			Book:   book,
			Number: f[1],
			Title:  f[2],
			MP3:    f[3],
			LRC:    f[4],
			Bytes:  size,
		})
	}
	books = books[:0]
	for _, meta := range booksMeta {
		if b := byNumber[meta.Number]; b != nil && len(b.Lessons) > 0 {
			books = append(books, *b)
		}
	}
}

// Total is how many lessons the shelf holds.
func Total() int {
	n := 0
	for _, b := range Books() {
		n += len(b.Lessons)
	}
	return n
}

// DisplayNumber is the number a person reads: the two lesson numbers joined
// by a dash rather than by the ampersand the file name uses.
func (l Lesson) DisplayNumber() string {
	return strings.ReplaceAll(l.Number, "&", "–")
}
