package speecher

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"lilt/internal/cache"
)

//go:embed course_snapshot.json
var courseSnapFS embed.FS

var (
	courseSnapOnce sync.Once
	courseSnap     *CourseCatalog
)

// snapshotCourse is the shelf compiled into the app, so 课程 paints the
// moment it is opened even when the network is slow or challenged.
func snapshotCourse() *CourseCatalog {
	courseSnapOnce.Do(func() {
		data, err := courseSnapFS.ReadFile("course_snapshot.json")
		if err != nil {
			return
		}
		var f struct {
			Levels []CourseLevel `json:"levels"`
		}
		if json.Unmarshal(data, &f) != nil {
			return
		}
		courseSnap = &CourseCatalog{Levels: f.Levels}
	})
	return courseSnap
}

// 课程 is speecher.org's grammar course: 180 lessons from A1 to C1, each one
// a page of Chinese explanations, tables, pronunciation notes, a dialogue
// and graded exercises. The shelf is a small catalogue kept in memory, on
// disk and in the snapshot below; a lesson page is parsed into a block model
// the view can lay out in its own type, rather than the site's HTML.

// CourseEntry is one row of the catalogue.
type CourseEntry struct {
	Slug  string `json:"slug"`
	Level string `json:"level"`
	Unit  int    `json:"unit"`
	No    int    `json:"no"`
	Title string `json:"title"`
	Goal  string `json:"goal,omitempty"`
	Kind  string `json:"kind,omitempty"` // lesson, review or control
}

// CourseUnit is a block of six lessons inside one level.
type CourseUnit struct {
	No      int           `json:"no"`
	From    int           `json:"from,omitempty"`
	To      int           `json:"to,omitempty"`
	Lessons []CourseEntry `json:"lessons"`
}

// CourseLevel is one CEFR level on the shelf.
type CourseLevel struct {
	Code  string       `json:"code"`
	Name  string       `json:"name"`
	Blurb string       `json:"blurb,omitempty"`
	Units []CourseUnit `json:"units"`
}

// CourseCatalog is the whole course shelf.
type CourseCatalog struct {
	Levels []CourseLevel `json:"levels"`
}

// Lessons flattens the shelf into reading order.
func (c *CourseCatalog) Lessons() []CourseEntry {
	if c == nil {
		return nil
	}
	var out []CourseEntry
	for _, lv := range c.Levels {
		for _, u := range lv.Units {
			out = append(out, u.Lessons...)
		}
	}
	return out
}

// Span is one run of text with its emphasis. English runs are the words a
// learner can look up and hear; they are kept apart so the view can set them
// in its own colour instead of copying the site's markup.
type Span struct {
	Text   string `json:"t"`
	EN     bool   `json:"en,omitempty"`
	IPA    bool   `json:"ipa,omitempty"`
	Bold   bool   `json:"b,omitempty"`
	Italic bool   `json:"i,omitempty"`
	Bad    bool   `json:"bad,omitempty"`
	Good   bool   `json:"good,omitempty"`
	Arrow  bool   `json:"arrow,omitempty"`
}

// CourseTurn is one line of a dialogue.
type CourseTurn struct {
	Speaker string `json:"who,omitempty"`
	Spans   []Span `json:"s"`
}

// CourseFix is one common-mistake box.
type CourseFix struct {
	No   int    `json:"no"`
	Head []Span `json:"head"`
	Why  []Span `json:"why"`
}

// CoursePart is one piece of a fill-in item: either text or one blank.
type CoursePart struct {
	Input bool   `json:"in,omitempty"`
	Slot  int    `json:"slot,omitempty"`
	Spans []Span `json:"s,omitempty"`
}

// CourseItem is one line of an exercise.
type CourseItem struct {
	Parts   []CoursePart `json:"p,omitempty"`
	Prompt  []Span       `json:"pr,omitempty"`
	Answers []string     `json:"a,omitempty"`
	Options []string     `json:"o,omitempty"`
	Bank    []string     `json:"bank,omitempty"`
}

// CourseTask is one exercise with its items and, when the site gives one,
// the answer key behind a reveal.
type CourseTask struct {
	No    int           `json:"no,omitempty"`
	Kind  string        `json:"kind"`
	Title []Span        `json:"title,omitempty"`
	Hint  string        `json:"hint,omitempty"`
	Stem  []CourseBlock `json:"stem,omitempty"`
	Items []CourseItem  `json:"items,omitempty"`
	Key   string        `json:"key,omitempty"`
}

// CourseWord is one card in a lesson's vocabulary deck.
type CourseWord struct {
	EN  string `json:"en"`
	IPA string `json:"ipa,omitempty"`
	ZH  string `json:"zh"`
}

// CourseBlock is one paragraph, table, dialogue, exercise, deck or note.
type CourseBlock struct {
	Kind   string        `json:"k"`
	Spans  []Span        `json:"s,omitempty"`
	Rows   [][]Span      `json:"rows,omitempty"`
	Header bool          `json:"hdr,omitempty"`
	Turns  []CourseTurn  `json:"turns,omitempty"`
	Chat   bool          `json:"chat,omitempty"`
	Fix    *CourseFix    `json:"fix,omitempty"`
	Task   *CourseTask   `json:"task,omitempty"`
	Words  []CourseWord  `json:"words,omitempty"`
	Items  [][]Span      `json:"items,omitempty"`
	Child  []CourseBlock `json:"child,omitempty"`
	Title  string        `json:"title,omitempty"`
	Note   string        `json:"note,omitempty"`
}

// CourseStep is one numbered section of a lesson.
type CourseStep struct {
	ID       string        `json:"id,omitempty"`
	No       int           `json:"no,omitempty"`
	Title    string        `json:"title"`
	Kind     string        `json:"kind,omitempty"`
	Minutes  int           `json:"minutes,omitempty"`
	Optional bool          `json:"opt,omitempty"`
	Blocks   []CourseBlock `json:"blocks"`
}

// CourseNext is the lesson the page offers at its end.
type CourseNext struct {
	Slug  string `json:"slug"`
	Label string `json:"label,omitempty"`
	Title string `json:"title,omitempty"`
}

// CourseLesson is one parsed lesson.
type CourseLesson struct {
	Slug    string        `json:"slug"`
	Level   string        `json:"level"`
	No      int           `json:"no,omitempty"`
	Title   string        `json:"title"`
	Goal    string        `json:"goal,omitempty"`
	Tag     string        `json:"tag,omitempty"`
	Minutes int           `json:"minutes,omitempty"`
	Intro   []CourseBlock `json:"intro,omitempty"`
	Steps   []CourseStep  `json:"steps"`
	Next    *CourseNext   `json:"next,omitempty"`
}

var (
	courseMu        sync.Mutex
	courseCat       *CourseCatalog
	courseLessonMap = map[string]courseEntry{}
	// courseRefreshed remembers which older lessons this run already asked
	// the site about, so one miss does not turn into a stream of requests.
	courseRefreshed = map[string]bool{}
)

const (
	courseLessonTTL = 20 * time.Minute
	courseLessonMax = 4
	// courseSchema rides in the cache names. A parser change that adds a
	// field or a colour must not be served from JSON written by the old one.
	courseSchema = "v5"
)

type courseEntry struct {
	l  CourseLesson
	at time.Time
}

// CourseLibrary returns the course shelf at once: memory, then the disk
// copy, then the snapshot compiled into the app. RefreshCourseCatalog reads
// a newer copy quietly in the background.
func CourseLibrary(ctx context.Context) (*CourseCatalog, error) {
	courseMu.Lock()
	if courseCat != nil {
		out := courseCat
		courseMu.Unlock()
		return out, nil
	}
	courseMu.Unlock()
	if cat, ok := loadCourseCatalogDisk(); ok {
		courseMu.Lock()
		courseCat = cat
		courseMu.Unlock()
		return cat, nil
	}
	if cat := snapshotCourse(); cat != nil && len(cat.Levels) > 0 {
		courseMu.Lock()
		courseCat = cat
		courseMu.Unlock()
		return cat, nil
	}
	return RefreshCourseCatalog(ctx)
}

// RefreshCourseCatalog fetches and parses the live shelf.
func RefreshCourseCatalog(ctx context.Context) (*CourseCatalog, error) {
	body, err := fetchBytes(ctx, siteURL+"/zh/english/lessons", nil)
	if err != nil {
		return nil, err
	}
	cat, err := ParseCourseCatalog(body)
	if err != nil {
		return nil, err
	}
	if base := snapshotCourse(); base != nil {
		if b, n := len(base.Lessons()), len(cat.Lessons()); b >= 100 && n < b/2 {
			return nil, errors.New("课程目录不完整")
		}
	}
	courseMu.Lock()
	courseCat = cat
	courseMu.Unlock()
	saveCourseCatalogDisk(cat)
	return cat, nil
}

// FetchCourseLesson reads one lesson: memory, then the disk copy, then the
// site. Parsing happens here so the view receives blocks rather than HTML.
func FetchCourseLesson(ctx context.Context, slug string) (CourseLesson, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return CourseLesson{}, errors.New("没有课程")
	}
	courseMu.Lock()
	if e, ok := courseLessonMap[slug]; ok && time.Since(e.at) < courseLessonTTL {
		courseMu.Unlock()
		return e.l, nil
	}
	courseMu.Unlock()
	if l, schema, ok := loadCourseLessonDisk(slug); ok {
		storeCourseLesson(slug, l)
		// A lesson served from an older cache still lacks the answer text
		// the newer parser reads. Fetch it once in the background; the next
		// open gets the full copy without delaying this one.
		if schema != courseSchema {
			go refreshCourseLesson(slug)
		}
		return l, nil
	}
	pageURL := siteURL + "/zh/english/lessons/" + slug
	body, err := fetchBytesReferer(ctx, pageURL, siteURL+"/zh/english/lessons", nil)
	if err != nil {
		return CourseLesson{}, err
	}
	l, err := ParseCourseLesson(slug, body)
	if err != nil {
		return CourseLesson{}, err
	}
	storeCourseLesson(slug, l)
	saveCourseLessonDisk(slug, l)
	return l, nil
}

func storeCourseLesson(slug string, l CourseLesson) {
	courseMu.Lock()
	defer courseMu.Unlock()
	if len(courseLessonMap) >= courseLessonMax {
		var oldestKey string
		var oldest time.Time
		for k, e := range courseLessonMap {
			if oldestKey == "" || e.at.Before(oldest) {
				oldestKey, oldest = k, e.at
			}
		}
		delete(courseLessonMap, oldestKey)
	}
	courseLessonMap[slug] = courseEntry{l: l, at: time.Now()}
}

// ---- catalogue parsing ---------------------------------------------------

var courseUnitRE = regexp.MustCompile(`第\s*(\d+)\s*单元`)

// ParseCourseCatalog reads the shelf out of the lessons page.
func ParseCourseCatalog(page []byte) (*CourseCatalog, error) {
	root, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	cat := &CourseCatalog{}
	for _, sec := range findNodes(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.Section && hasClass(n, "ls-level")
	}) {
		lv := CourseLevel{
			Code: strings.ToUpper(attr(sec, "data-level")),
		}
		if sm := findNode(sec, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.DataAtom == atom.Summary
		}); sm != nil {
			if h := findNode(sm, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.DataAtom == atom.H2
			}); h != nil {
				lv.Name = plainText(h)
			}
			if s := findNode(sm, func(n *html.Node) bool {
				return hasClass(n, "ls-lv-sub")
			}); s != nil {
				lv.Blurb = plainText(s)
			}
		}
		for _, block := range findNodes(sec, func(n *html.Node) bool {
			return hasClass(n, "ls-block")
		}) {
			u := CourseUnit{}
			if l := findNode(block, func(n *html.Node) bool {
				return hasClass(n, "ls-block-l")
			}); l != nil {
				if b := findNode(l, func(n *html.Node) bool {
					return n.Type == html.ElementNode && n.DataAtom == atom.B
				}); b != nil {
					if m := courseUnitRE.FindStringSubmatch(plainText(b)); len(m) > 1 {
						u.No, _ = strconv.Atoi(m[1])
					}
				}
			}
			for _, li := range findNodes(block, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.DataAtom == atom.Li && hasClass(n, "ls-row")
			}) {
				slug := attr(li, "data-slug")
				if slug == "" {
					continue
				}
				e := CourseEntry{
					Slug:  slug,
					Level: strings.ToLower(lv.Code),
					Unit:  u.No,
					Kind:  attr(li, "data-kind"),
				}
				if e.Kind == "" {
					e.Kind = "lesson"
				}
				if n := findNode(li, func(n *html.Node) bool { return hasClass(n, "ls-row-n") }); n != nil {
					e.No, _ = strconv.Atoi(strings.TrimSpace(plainText(n)))
				}
				if t := findNode(li, func(n *html.Node) bool { return hasClass(n, "ls-row-t") }); t != nil {
					e.Title = plainText(t)
				}
				if d := findNode(li, func(n *html.Node) bool { return hasClass(n, "ls-row-d") }); d != nil {
					e.Goal = plainText(d)
				}
				if e.No <= 0 {
					if n, err := strconv.Atoi(slug[strings.LastIndex(slug, "-")+1:]); err == nil {
						e.No = n
					}
				}
				if e.Title == "" {
					e.Title = e.Slug
				}
				u.Lessons = append(u.Lessons, e)
			}
			if u.No == 0 {
				u.No = len(lv.Units) + 1
			}
			if len(u.Lessons) > 0 {
				u.From = u.Lessons[0].No
				u.To = u.Lessons[len(u.Lessons)-1].No
				lv.Units = append(lv.Units, u)
			}
		}
		if len(lv.Units) > 0 {
			cat.Levels = append(cat.Levels, lv)
		}
	}
	if len(cat.Levels) == 0 {
		return nil, errors.New("课程目录格式不对")
	}
	return cat, nil
}

// ---- lesson parsing ------------------------------------------------------

// ParseCourseLesson reads one lesson page into blocks.
func ParseCourseLesson(slug string, page []byte) (CourseLesson, error) {
	root, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return CourseLesson{}, err
	}
	main := findNode(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.Main && hasClass(n, "ls-page")
	})
	if main == nil {
		return CourseLesson{}, errors.New("课程页面格式不对")
	}
	l := CourseLesson{Slug: slug}
	if h := findNode(main, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.H1
	}); h != nil {
		l.Title = plainText(h)
	}
	if c := findNode(main, func(n *html.Node) bool { return hasClass(n, "ls-crumbs") }); c != nil {
		if code := findNode(c, func(n *html.Node) bool { return hasClass(n, "ls-code") }); code != nil {
			l.Level = strings.ToLower(strings.TrimSpace(plainText(code)))
		}
		if m := regexp.MustCompile(`第\s*(\d+)\s*课`).FindStringSubmatch(plainText(c)); len(m) > 1 {
			l.No, _ = strconv.Atoi(m[1])
		}
		if t := findNode(c, func(n *html.Node) bool { return hasClass(n, "ls-tag") }); t != nil {
			l.Tag = plainText(t)
		}
	}
	if l.No <= 0 {
		if n, err := strconv.Atoi(slug[strings.LastIndex(slug, "-")+1:]); err == nil {
			l.No = n
		}
	}
	if l.Level == "" {
		l.Level = strings.ToLower(slug[:strings.IndexAny(slug, "-")])
	}
	if g := findNode(main, func(n *html.Node) bool { return hasClass(n, "ls-cando") }); g != nil {
		if p := findNode(g, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.DataAtom == atom.P
		}); p != nil {
			l.Goal = plainText(p)
		}
	}
	if meta := findNode(main, func(n *html.Node) bool { return hasClass(n, "ls-meta") }); meta != nil {
		if m := regexp.MustCompile(`核心\s*(\d+)\s*分钟`).FindStringSubmatch(plainText(meta)); len(m) > 1 {
			l.Minutes, _ = strconv.Atoi(m[1])
		}
	}
	if intro := findNode(main, func(n *html.Node) bool { return hasClass(n, "ls-intro") }); intro != nil {
		l.Intro = parseCourseBlocks(intro)
	}
	for _, sec := range findNodes(main, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.Section && hasClass(n, "lsn-step")
	}) {
		step := CourseStep{ID: attr(sec, "id"), Optional: hasClass(sec, "is-opt")}
		for _, c := range strings.Fields(attr(sec, "class")) {
			if strings.HasPrefix(c, "lsn-r-") {
				step.Kind = strings.TrimPrefix(c, "lsn-r-")
			}
		}
		if h := findNode(sec, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.DataAtom == atom.H2
		}); h != nil {
			step.Title = plainText(h)
		}
		if n := findNode(sec, func(n *html.Node) bool { return hasClass(n, "lsn-step-n") }); n != nil {
			digits := onlyDigits(plainText(n))
			step.No, _ = strconv.Atoi(digits)
		}
		if t := findNode(sec, func(n *html.Node) bool { return hasClass(n, "lsn-step-t") }); t != nil {
			if m := regexp.MustCompile(`(\d+)\s*分钟`).FindStringSubmatch(plainText(t)); len(m) > 1 {
				step.Minutes, _ = strconv.Atoi(m[1])
			} else if m := regexp.MustCompile(`(\d+)\s*词`).FindStringSubmatch(plainText(t)); len(m) > 1 {
				step.Minutes = 0
			}
		}
		if body := findNode(sec, func(n *html.Node) bool { return hasClass(n, "lsn-step-body") }); body != nil {
			step.Blocks = parseCourseBlocks(body)
		}
		if step.Title != "" {
			l.Steps = append(l.Steps, step)
		}
	}
	if nav := findNode(main, func(n *html.Node) bool { return hasClass(n, "ls-nav") }); nav != nil {
		if a := findNode(nav, func(n *html.Node) bool { return hasClass(n, "is-next") }); a != nil {
			href := attr(a, "href")
			if i := strings.LastIndex(href, "/"); i >= 0 {
				next := &CourseNext{Slug: href[i+1:]}
				if k := findNode(a, func(n *html.Node) bool { return hasClass(n, "ls-navcard-k") }); k != nil {
					next.Label = plainText(k)
				}
				if b := findNode(a, func(n *html.Node) bool {
					return n.Type == html.ElementNode && n.DataAtom == atom.B
				}); b != nil {
					next.Title = plainText(b)
				}
				l.Next = next
			}
		}
	}
	if len(l.Steps) == 0 {
		return CourseLesson{}, errors.New("这节课程还没有正文")
	}
	return l, nil
}

// parseCourseBlocks walks the children of a section body and turns each
// element into the block model. Only site furniture (ads, share bars, tools)
// is dropped.
func parseCourseBlocks(body *html.Node) []CourseBlock {
	var out []CourseBlock
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				if strings.TrimSpace(c.Data) != "" {
					out = append(out, CourseBlock{Kind: "p", Spans: parseCourseSpans(c, Span{})})
				}
				continue
			}
			if c.Type != html.ElementNode {
				continue
			}
			switch {
			case hasClass(c, "lsn-fix"):
				out = append(out, CourseBlock{Kind: "fix", Fix: parseCourseFix(c)})
			case hasClass(c, "lsn-dialogue"):
				out = append(out, parseCourseDialogue(c))
			case hasClass(c, "lsn-task"):
				out = append(out, CourseBlock{Kind: "task", Task: parseCourseTask(c)})
			case hasClass(c, "lsn-deck"):
				out = append(out, parseCourseDeck(c))
			case hasClass(c, "lsn-l1"):
				out = append(out, parseCourseNote(c))
			case hasClass(c, "lsn-write"):
				out = append(out, CourseBlock{Kind: "write", Note: "写作练习"})
			case hasClass(c, "lsn-tools"), hasClass(c, "lsn-step-end"),
				hasClass(c, "ls-ad"), hasClass(c, "ad-slot"), hasClass(c, "share-bar"),
				hasClass(c, "ls-practice"), hasClass(c, "ls-finish"):
				continue
			case c.DataAtom == atom.Table:
				out = append(out, parseCourseTable(c))
			case c.DataAtom == atom.Details:
				title := "示例"
				if s := findNode(c, func(n *html.Node) bool {
					return n.Type == html.ElementNode && n.DataAtom == atom.Summary
				}); s != nil {
					title = plainText(s)
				}
				// The site wraps the answer in a box beside the summary,
				// but the box is sometimes only the disclosure's furniture
				// (six empty paragraphs). Read it first; if it holds no
				// words, read everything else under the details, then fall
				// back to the details' own text. An answer that is on the
				// page must never arrive blank.
				var child []CourseBlock
				if box := findNode(c, func(n *html.Node) bool { return hasClass(n, "box") }); box != nil {
					child = parseCourseBlocks(box)
				}
				if !courseBlocksHaveText(child) {
					child = nil
					for d := c.FirstChild; d != nil; d = d.NextSibling {
						if d.Type != html.ElementNode || d.DataAtom == atom.Summary {
							continue
						}
						child = append(child, parseCourseBlocks(d)...)
					}
				}
				child = dropEmptyCourseBlocks(child)
				if !courseBlocksHaveText(child) {
					if body := strings.TrimSpace(strings.TrimPrefix(plainText(c), title)); body != "" {
						child = []CourseBlock{{Kind: "p", Spans: []Span{{Text: body, EN: isLatinRun(body)}}}}
					}
				}
				out = append(out, CourseBlock{
					Kind:  "sample",
					Title: title,
					Child: child,
				})
			case c.DataAtom == atom.P:
				if hasClass(c, "lsn-fix-h") || hasClass(c, "lsn-fix-why") || hasClass(c, "lsn-turn") {
					continue
				}
				spans := parseCourseSpans(c, Span{})
				if len(spans) > 0 {
					out = append(out, CourseBlock{Kind: "p", Spans: spans})
				}
			case c.DataAtom == atom.H3 || c.DataAtom == atom.H4:
				out = append(out, CourseBlock{Kind: "heading", Spans: parseCourseSpans(c, Span{})})
			case c.DataAtom == atom.Ul || c.DataAtom == atom.Ol:
				var items [][]Span
				for _, li := range findNodes(c, func(n *html.Node) bool {
					return n.Type == html.ElementNode && n.DataAtom == atom.Li
				}) {
					if s := parseCourseSpans(li, Span{}); len(s) > 0 {
						items = append(items, s)
					}
				}
				if len(items) > 0 {
					out = append(out, CourseBlock{Kind: "list", Items: items})
				}
			case c.DataAtom == atom.Div:
				if hasClass(c, "lsn-stem") {
					out = append(out, parseCourseBlocks(c)...)
					continue
				}
				// A wrapper around paragraphs and tables (the site nests a
				// few): walk into it rather than lose its content.
				if findNode(c, func(n *html.Node) bool {
					return n.Type == html.ElementNode && (n.DataAtom == atom.P || n.DataAtom == atom.Table)
				}) != nil {
					walk(c)
					continue
				}
				if s := parseCourseSpans(c, Span{}); len(s) > 0 {
					out = append(out, CourseBlock{Kind: "p", Spans: s})
				}
			}
		}
	}
	walk(body)
	return out
}

// courseBlocksHaveText reports whether a run of blocks carries any words a
// reader could see. It is used to tell a parsed answer from furniture: the
// site's disclosure sometimes holds only empty paragraphs.
func courseBlocksHaveText(blocks []CourseBlock) bool {
	for _, b := range blocks {
		if courseSpansHaveText(b.Spans) || courseSpanListsHaveText(b.Items) ||
			len(b.Rows) > 0 || len(b.Turns) > 0 || len(b.Words) > 0 ||
			b.Task != nil || b.Fix != nil ||
			strings.TrimSpace(b.Note) != "" || strings.TrimSpace(b.Title) != "" ||
			len(b.Child) > 0 && courseBlocksHaveText(b.Child) {
			return true
		}
	}
	return false
}

func courseSpansHaveText(spans []Span) bool {
	for _, s := range spans {
		if strings.TrimSpace(s.Text) != "" {
			return true
		}
	}
	return false
}

func courseSpanListsHaveText(lists [][]Span) bool {
	for _, spans := range lists {
		if courseSpansHaveText(spans) {
			return true
		}
	}
	return false
}

// dropEmptyCourseBlocks removes paragraph-like blocks that hold no words,
// so an answer made of six empty paragraphs renders as nothing rather than
// as six gaps.
func dropEmptyCourseBlocks(in []CourseBlock) []CourseBlock {
	out := in[:0]
	for _, b := range in {
		switch b.Kind {
		case "p", "heading", "list":
			if !courseSpansHaveText(b.Spans) && !courseSpanListsHaveText(b.Items) {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// parseCourseSpans reads the inline markup of one element.
func parseCourseSpans(n *html.Node, style Span) []Span {
	var out []Span
	var walk func(n *html.Node, st Span)
	walk = func(n *html.Node, st Span) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				t := collapseSpace(c.Data)
				if t == "" {
					continue
				}
				s := st
				s.Text = t
				// The site wraps prose examples in <span class="en">, but a
				// dialogue line or a table cell is often plain text. Any run
				// without Chinese is English to a learner, so it is marked
				// here: one colour, one click target, everywhere on the page.
				if !s.EN && !s.IPA && isLatinRun(t) {
					s.EN = true
				}
				out = append(out, s)
			case html.ElementNode:
				s := st
				switch {
				case c.DataAtom == atom.Br:
					if len(out) > 0 {
						out[len(out)-1].Text += "\n"
					}
					continue
				case hasClass(c, "en"):
					s.EN = true
				case hasClass(c, "ipa"):
					s.IPA = true
				case hasClass(c, "arrow"):
					s.Arrow = true
				case hasClass(c, "bad"):
					s.Bad = true
				case hasClass(c, "good"):
					s.Good = true
				}
				switch c.DataAtom {
				case atom.B, atom.Strong:
					s.Bold = true
				case atom.I, atom.Em:
					s.Italic = true
				}
				walk(c, s)
			}
		}
	}
	walk(n, style)
	return joinLatinSpans(trimSpans(out))
}

// joinLatinSpans puts the space back between English runs. The site splits
// a line into a span per word and leaves the spaces as indentation between
// tags; trimming each node silently welds the words together, so any two
// adjacent English runs that do not end in a hyphen or apostrophe get the
// space the source meant.
func joinLatinSpans(in []Span) []Span {
	for i := 1; i < len(in); i++ {
		p, cur := &in[i-1], &in[i]
		if p.IPA || cur.IPA || !p.EN || !cur.EN {
			continue
		}
		if strings.HasSuffix(p.Text, " ") || strings.HasSuffix(p.Text, "-") ||
			strings.HasSuffix(p.Text, "'") || strings.HasSuffix(p.Text, "’") {
			continue
		}
		if cur.Text == "" {
			continue
		}
		c := cur.Text[0]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '(' {
			cur.Text = " " + cur.Text
		}
	}
	return in
}

func parseCourseTable(t *html.Node) CourseBlock {
	b := CourseBlock{Kind: "table"}
	for _, tr := range findNodes(t, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.DataAtom == atom.Tr
	}) {
		var row []Span
		header := true
		for c := tr.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || (c.DataAtom != atom.Td && c.DataAtom != atom.Th) {
				continue
			}
			if c.DataAtom != atom.Th {
				header = false
			}
			row = append(row, parseCourseSpans(c, Span{})...)
			row = append(row, Span{Text: "\x00"}) // cell break
		}
		row = trimSpanBreaks(row)
		if len(row) > 0 {
			if len(b.Rows) == 0 && header {
				b.Header = true
			}
			b.Rows = append(b.Rows, row)
		}
	}
	return b
}

// cellBreaks splits a table row's spans on the marker the parser put
// between cells.
func CellBreaks(row []Span) [][]Span {
	var cells [][]Span
	var cur []Span
	for _, s := range row {
		if s.Text == "\x00" {
			cells = append(cells, trimSpans(cur))
			cur = nil
			continue
		}
		cur = append(cur, s)
	}
	if len(cur) > 0 || len(cells) == 0 {
		cells = append(cells, trimSpans(cur))
	}
	return cells
}

func parseCourseDialogue(n *html.Node) CourseBlock {
	b := CourseBlock{Kind: "dialogue", Chat: hasClass(n, "lsn-chat")}
	for _, p := range findNodes(n, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.DataAtom == atom.P
	}) {
		turn := CourseTurn{}
		if hasClass(p, "lsn-a") {
			turn.Speaker = "A"
		} else if hasClass(p, "lsn-b") {
			turn.Speaker = "B"
		}
		turn.Spans = parseCourseSpans(p, Span{})
		if len(turn.Spans) > 0 {
			b.Turns = append(b.Turns, turn)
		}
	}
	return b
}

func parseCourseFix(n *html.Node) *CourseFix {
	f := &CourseFix{}
	if no := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-fix-n") }); no != nil {
		f.No, _ = strconv.Atoi(onlyDigits(plainText(no)))
	}
	if h := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-fix-h") }); h != nil {
		f.Head = parseCourseSpans(h, Span{})
	}
	if w := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-fix-why") }); w != nil {
		f.Why = parseCourseSpans(w, Span{})
	}
	return f
}

func parseCourseNote(n *html.Node) CourseBlock {
	note := CourseBlock{Kind: "note", Note: "已针对中文母语者编写"}
	var inner []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && hasClass(c, "lsn-pill") {
			note.Note = plainText(c)
			continue
		}
		inner = append(inner, c)
	}
	wrapper := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, c := range inner {
		wrapper.AppendChild(cloneNode(c))
	}
	note.Spans = nil
	blocks := parseCourseBlocks(wrapper)
	if len(blocks) > 0 {
		// The note's paragraphs are stored in Items as a flat list of spans:
		// the view draws them inside one tinted card.
		for _, b := range blocks {
			if b.Kind == "p" {
				note.Items = append(note.Items, b.Spans)
			}
		}
	}
	return note
}

func parseCourseDeck(n *html.Node) CourseBlock {
	b := CourseBlock{Kind: "words"}
	type deck struct {
		Cards []struct {
			A string `json:"a"`
			B string `json:"b"`
		} `json:"cards"`
	}
	var d deck
	if raw := attr(n, "data-deck"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &d)
	}
	ipas := map[string]string{}
	for _, li := range findNodes(n, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.DataAtom == atom.Li
	}) {
		en := ""
		if e := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-deck-en") }); e != nil {
			en = plainText(e)
		}
		if en == "" {
			continue
		}
		ipa := ""
		if i := findNode(li, func(x *html.Node) bool { return hasClass(x, "ipa") }); i != nil {
			ipa = plainText(i)
		}
		ipas[en] = ipa
	}
	if len(d.Cards) > 0 {
		for _, c := range d.Cards {
			if strings.TrimSpace(c.A) == "" {
				continue
			}
			b.Words = append(b.Words, CourseWord{EN: c.A, IPA: ipas[c.A], ZH: c.B})
		}
		return b
	}
	for _, li := range findNodes(n, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.DataAtom == atom.Li
	}) {
		w := CourseWord{}
		if e := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-deck-en") }); e != nil {
			w.EN = plainText(e)
		}
		if i := findNode(li, func(x *html.Node) bool { return hasClass(x, "ipa") }); i != nil {
			w.IPA = plainText(i)
		}
		if t := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-deck-tr") }); t != nil {
			w.ZH = plainText(t)
		}
		if w.EN != "" {
			b.Words = append(b.Words, w)
		}
	}
	return b
}

func parseCourseTask(n *html.Node) *CourseTask {
	t := &CourseTask{Kind: attr(n, "data-kind")}
	if t.Kind == "" {
		t.Kind = "write"
	}
	if h := findNode(n, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.DataAtom == atom.H3
	}); h != nil {
		t.Title = stripTaskNo(parseCourseSpans(h, Span{}))
		if no := findNode(h, func(x *html.Node) bool { return hasClass(x, "lsn-task-n") }); no != nil {
			t.No, _ = strconv.Atoi(onlyDigits(plainText(no)))
		}
	}
	if hint := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-task-hint") }); hint != nil {
		t.Hint = plainText(hint)
	}
	if stem := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-stem") }); stem != nil {
		t.Stem = parseCourseBlocks(stem)
	}
	for _, li := range findNodes(n, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.DataAtom == atom.Li
	}) {
		item := CourseItem{}
		if raw := attr(li, "data-answers"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &item.Answers)
		}
		switch t.Kind {
		case "gap":
			if line := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-line") }); line != nil {
				slot := 0
				var spans []Span
				var flush = func() {
					if len(spans) > 0 {
						item.Parts = append(item.Parts, CoursePart{Spans: trimSpans(spans)})
						spans = nil
					}
				}
				for c := line.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && c.DataAtom == atom.Input {
						flush()
						n, _ := strconv.Atoi(attr(c, "data-slot"))
						if attr(c, "data-slot") == "" {
							n = slot
						}
						item.Parts = append(item.Parts, CoursePart{Input: true, Slot: n})
						slot = n + 1
						continue
					}
					spans = append(spans, parseCourseSpans(c, Span{})...)
				}
				flush()
			}
		case "write":
			if line := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-line") }); line != nil {
				item.Prompt = parseCourseSpans(line, Span{})
			}
		case "choice":
			for _, opt := range findNodes(li, func(x *html.Node) bool { return hasClass(x, "lsn-opt") }) {
				v := attr(opt, "value")
				if in := findNode(opt, func(x *html.Node) bool {
					return x.Type == html.ElementNode && x.DataAtom == atom.Input
				}); in != nil {
					if v == "" {
						v = attr(in, "value")
					}
				}
				label := opt
				if s := findNode(opt, func(x *html.Node) bool { return hasClass(x, "lsn-opt-t") }); s != nil {
					label = s
				}
				text := plainText(label)
				if text == "" {
					text = v
				}
				item.Options = append(item.Options, text)
			}
		case "match":
			if left := findNode(li, func(x *html.Node) bool { return hasClass(x, "lsn-left") }); left != nil {
				item.Prompt = parseCourseSpans(left, Span{})
			}
			for _, opt := range findNodes(li, func(x *html.Node) bool {
				return x.Type == html.ElementNode && x.DataAtom == atom.Option
			}) {
				v := strings.TrimSpace(plainText(opt))
				if v != "" && attr(opt, "value") != "" {
					item.Options = append(item.Options, v)
				}
			}
		case "order":
			for _, w := range findNodes(li, func(x *html.Node) bool { return hasClass(x, "lsn-word") }) {
				if s := plainText(w); s != "" {
					item.Bank = append(item.Bank, s)
				}
			}
		}
		if len(item.Answers) > 0 || len(item.Parts) > 0 || len(item.Options) > 0 || len(item.Bank) > 0 {
			t.Items = append(t.Items, item)
		}
	}
	if key := findNode(n, func(x *html.Node) bool { return hasClass(x, "lsn-key") }); key != nil {
		if box := findNode(key, func(x *html.Node) bool { return hasClass(x, "box") }); box != nil {
			t.Key = plainText(box)
		}
	}
	return t
}

// ---- helpers -------------------------------------------------------------

func findNodes(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if pred(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func findNode(root *html.Node, pred func(*html.Node) bool) *html.Node {
	if root == nil {
		return nil
	}
	if pred(root) {
		return root
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if found := findNode(c, pred); found != nil {
			return found
		}
	}
	return nil
}

func hasClass(n *html.Node, class string) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func plainText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isLatinRun reports whether a run of text is English: at least one Latin
// letter and no Chinese.
func isLatinRun(s string) bool {
	letter := false
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
			letter = true
		case r >= 0x4E00 && r <= 0x9FFF, r >= 0x3400 && r <= 0x4DBF:
			return false
		}
	}
	return letter
}

var courseTaskNoRE = regexp.MustCompile(`^\s*\d+\s*[.、]\s*`)

// stripTaskNo removes the "3." the site puts inside an exercise heading,
// because the card prints its own number badge beside it.
func stripTaskNo(spans []Span) []Span {
	if len(spans) == 0 {
		return spans
	}
	// The number is usually its own <span class="lsn-task-n">, with the
	// heading text in the next run.
	if len(spans) > 1 && strings.TrimSpace(spans[0].Text) != "" &&
		onlyDigits(spans[0].Text) == strings.TrimSpace(spans[0].Text) {
		return spans[1:]
	}
	s := spans[0].Text
	if s = courseTaskNoRE.ReplaceAllString(s, ""); strings.TrimSpace(s) == "" {
		return spans[1:]
	}
	spans[0].Text = s
	return spans
}

func trimSpans(in []Span) []Span {
	out := in[:0]
	for _, s := range in {
		s.Text = strings.TrimSpace(s.Text)
		if s.Text == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

func trimSpanBreaks(in []Span) []Span {
	for len(in) > 0 && in[len(in)-1].Text == "\x00" {
		in = in[:len(in)-1]
	}
	return in
}

func cloneNode(n *html.Node) *html.Node {
	cp := *n
	cp.Parent, cp.FirstChild, cp.LastChild, cp.PrevSibling, cp.NextSibling = nil, nil, nil, nil, nil
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		cp.AppendChild(cloneNode(c))
	}
	cp.Attr = append([]html.Attribute(nil), n.Attr...)
	return &cp
}

// ---- disk cache ----------------------------------------------------------

func courseCachePath(parts ...string) string {
	dir := CacheDir()
	if dir == "" {
		return ""
	}
	all := append([]string{dir, "speecher_online", "course"}, parts...)
	path := all[0]
	for _, p := range all[1:] {
		path = path + string(os.PathSeparator) + p
	}
	return path
}

type courseCatalogCache struct {
	Saved   time.Time     `json:"saved"`
	Catalog CourseCatalog `json:"catalog"`
}

func loadCourseCatalogDisk() (*CourseCatalog, bool) {
	path := courseCachePath("catalog-" + courseSchema + ".json")
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var c courseCatalogCache
	if json.Unmarshal(data, &c) != nil || len(c.Catalog.Levels) == 0 {
		return nil, false
	}
	return &c.Catalog, true
}

func saveCourseCatalogDisk(cat *CourseCatalog) {
	path := courseCachePath("catalog-" + courseSchema + ".json")
	if path == "" || cat == nil || len(cat.Levels) == 0 {
		return
	}
	data, err := json.Marshal(courseCatalogCache{Saved: time.Now(), Catalog: *cat})
	if err != nil {
		return
	}
	_ = writeFileAtomic(path, data, 0o644)
}

func courseLessonPath(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" || !isFreshName(slug) {
		return ""
	}
	return courseCachePath("lessons-"+courseSchema, slug+".json")
}

func loadCourseLessonDisk(slug string) (CourseLesson, string, bool) {
	path := courseLessonPath(slug)
	if path == "" {
		return CourseLesson{}, "", false
	}
	if l, ok := readCourseLessonFile(path); ok {
		return l, courseSchema, true
	}
	// A parser change bumps the schema, but an older copy still holds a
	// whole lesson. Serve it rather than fail: the answer text a newer
	// parser reads is better, yet a readable lesson is better than none.
	for _, schema := range []string{"v4", "v3"} {
		if l, ok := readCourseLessonFile(courseCachePath("lessons-"+schema, slug+".json")); ok {
			return l, schema, true
		}
	}
	return CourseLesson{}, "", false
}

// refreshCourseLesson upgrades one older cached lesson in the background.
// Each lesson is tried once per run, so a site that asks for a human check
// is not hammered.
func refreshCourseLesson(slug string) {
	courseMu.Lock()
	if courseRefreshed == nil {
		courseRefreshed = map[string]bool{}
	}
	if courseRefreshed[slug] {
		courseMu.Unlock()
		return
	}
	courseRefreshed[slug] = true
	courseMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	body, err := fetchBytesReferer(ctx, siteURL+"/zh/english/lessons/"+slug,
		siteURL+"/zh/english/lessons", nil)
	if err != nil {
		return
	}
	l, err := ParseCourseLesson(slug, body)
	if err != nil || len(l.Steps) == 0 {
		return
	}
	storeCourseLesson(slug, l)
	saveCourseLessonDisk(slug, l)
}

func readCourseLessonFile(path string) (CourseLesson, bool) {
	if path == "" {
		return CourseLesson{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return CourseLesson{}, false
	}
	var l CourseLesson
	if json.Unmarshal(data, &l) != nil || len(l.Steps) == 0 {
		return CourseLesson{}, false
	}
	cache.Touch(path)
	return l, true
}

func saveCourseLessonDisk(slug string, l CourseLesson) {
	path := courseLessonPath(slug)
	if path == "" || len(l.Steps) == 0 {
		return
	}
	data, err := json.Marshal(l)
	if err != nil {
		return
	}
	if writeFileAtomic(path, data, 0o644) == nil {
		pruneFiles(courseCachePath("lessons-"+courseSchema), 300, 48<<20)
		cache.EnforceSoon()
	}
}
