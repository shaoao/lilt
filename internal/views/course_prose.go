package views

import (
	"hash/fnv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

// 课程里的说明文字是给中文母语者读的：一段里常同时塞着中文讲解、英文例句、
// 粗体规则和转折。逐段铺成一条长行时，英文和中文挤在一起，一整块没有停顿，
// 读起来很费劲。这里的排版算法先把文本切成“可一眼读完”的小行：
//
//   - 段首短粗体（“否定句。”“比较：”）单独提成小标题；
//   - 按中英文句末标点断句，每句一行，句间留出呼吸；
//   - 仍然太长的句子在逗号、分号、冒号、破折号处按视觉宽度均衡折行，
//     不拆开引号里的内容，也不把英文例句拆散；
//   - 最后用 RichText 在同一行内混排中英文：英文例句带淡色底、逐词可点，
//     点前面的小三角朗读整句，中文保持正文墨色与舒适的 1.8 倍行距。
//
// 段落只切一次并缓存，滚动时不再重复分词和计算。

// proseAtom is one styled run of a formatted paragraph. It is a compact
// value so splitting and copying are cheap.
type proseAtom struct {
	text                  string
	en, bold, italic, ipa bool
	bad, good, arrow, say bool
	src                   int
}

// prosePlan is one paragraph ready to draw: an optional label and the
// sentences a learner reads one at a time.
type prosePlan struct {
	label []proseAtom
	lines [][]proseAtom
}

const (
	// proseBudget is the comfortable run of Chinese text on one line inside
	// the lesson card, counted in full-width glyphs. A longer sentence is
	// folded at punctuation near this width so lines stay even.
	proseBudget = 36.0
	// proseMinBreak keeps folds from making a very short first or last piece.
	proseMinBreak = 13.0
)

func proseRuneWidth(r rune) float32 {
	switch {
	case r == '\t' || r == ' ':
		return 0.3
	case r >= 0x2E80:
		return 1
	case r < 128:
		return 0.56
	default:
		return 0.8
	}
}

func proseWidth(s string) float32 {
	var w float32
	for _, r := range s {
		w += proseRuneWidth(r)
	}
	return w
}

func proseLastRune(s string) rune {
	for i := len(s); i > 0; {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !unicode.IsSpace(r) {
			return r
		}
		i -= n
	}
	return 0
}

func proseFirstRune(s string) rune {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return r
		}
	}
	return 0
}

func proseIsTerminal(r rune) bool {
	switch r {
	case '。', '！', '？', '；', '!', '?', ';', '\n':
		return true
	}
	return false
}

func proseIsClose(r rune) bool {
	switch r {
	case '”', '’', '」', '』', '）', '】', ')', ']', '"', '\'':
		return true
	}
	return false
}

func proseNoSpaceBefore(r rune) bool {
	switch r {
	case '。', '，', '、', '；', '：', '！', '？', '”', '’', '）', '》', '」', '』', '】',
		')', ']', '}', ',', '.', ';', ':', '!', '?', '—', '…', '·':
		return true
	}
	return false
}

func proseIsWide(r rune) bool {
	return r >= 0x3000 && r <= 0x9FFF || r >= 0xFF00 && r <= 0xFFEF
}

func proseIsLatin(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// proseNeedsGap reports whether a breath is needed where a Chinese run meets
// an English one. Chinese punctuation already carries its own space, so it
// never asks for one before it.
func proseNeedsGap(prev, next rune) bool {
	if prev == 0 || next == 0 || unicode.IsSpace(prev) || unicode.IsSpace(next) {
		return false
	}
	if proseNoSpaceBefore(next) {
		return false
	}
	if proseIsWide(prev) && proseIsLatin(next) {
		return true
	}
	if proseIsLatin(prev) && proseIsWide(next) {
		return true
	}
	if (prev == '“' || prev == '‘' || prev == '「' || prev == '（' || prev == '(') && proseIsLatin(next) {
		return true
	}
	return false
}

// parseProseAtoms turns the parsed spans into compact styling runs. Word
// lookup is resolved when a word is clicked rather than while laying out, so
// an idle scroll does not touch the dictionary for every English word.
func parseProseAtoms(spans []speecher.Span) []proseAtom {
	out := make([]proseAtom, 0, len(spans))
	for i, s := range spans {
		if s.Text == "" || s.Text == "\x00" || strings.TrimSpace(s.Text) == "" {
			continue
		}
		out = append(out, proseAtom{
			text:   s.Text,
			en:     s.EN && hasLatinLetters(s.Text),
			bold:   s.Bold,
			italic: s.Italic,
			ipa:    s.IPA,
			bad:    s.Bad,
			good:   s.Good,
			arrow:  s.Arrow,
			say:    s.EN && hasLatinLetters(s.Text),
			src:    i,
		})
	}
	return out
}

// splitProseLabel lifts a short bold lead-in like “否定句。” out of the start
// of a paragraph. It is a scan post: the eye can find the rule before the
// explanation.
func splitProseLabel(atoms []proseAtom) ([]proseAtom, []proseAtom) {
	if len(atoms) == 0 || atoms[0].en || !atoms[0].bold {
		return nil, atoms
	}
	r := []rune(strings.TrimSpace(atoms[0].text))
	if len(r) == 0 || len(r) > 18 {
		return nil, atoms
	}
	switch r[len(r)-1] {
	case '。', '：', ':':
	default:
		return nil, atoms
	}
	label := []proseAtom{{text: strings.TrimSpace(atoms[0].text), bold: true, src: atoms[0].src}}
	return label, atoms[1:]
}

// splitProseSentences breaks a paragraph at sentence ends. A sentence that
// still runs wider than proseBudget is then folded at its commas so each
// visual line reads as one thought.
func splitProseSentences(atoms []proseAtom) [][]proseAtom {
	var out [][]proseAtom
	var cur []proseAtom
	flush := func() {
		if len(cur) == 0 {
			return
		}
		cur = trimProseLine(cur)
		if len(cur) > 0 {
			out = append(out, cur)
		}
		cur = nil
	}
	for _, at := range atoms {
		if at.en {
			cur = append(cur, at)
			continue
		}
		rs := []rune(at.text)
		start := 0
		for i := 0; i < len(rs); i++ {
			r := rs[i]
			end := proseIsTerminal(r)
			if r == '.' {
				// A period ends a sentence only at the end or before a space,
				// and not inside a decimal.
				nextEnd := i+1 >= len(rs) || unicode.IsSpace(rs[i+1]) || proseIsClose(rs[i+1])
				prevDigit := i > 0 && unicode.IsDigit(rs[i-1])
				end = nextEnd && !prevDigit
			}
			if !end {
				continue
			}
			j := i
			for j+1 < len(rs) && (proseIsTerminal(rs[j+1]) || proseIsClose(rs[j+1])) {
				j++
			}
			piece := string(rs[start : j+1])
			if strings.TrimSpace(piece) != "" {
				n := at
				n.text = piece
				cur = append(cur, n)
			}
			flush()
			start = j + 1
			i = j
		}
		if start < len(rs) {
			piece := string(rs[start:])
			if strings.TrimSpace(piece) != "" {
				n := at
				n.text = piece
				cur = append(cur, n)
			}
		}
	}
	flush()

	folded := make([][]proseAtom, 0, len(out))
	for _, line := range out {
		folded = append(folded, foldProseLine(line)...)
	}
	return folded
}

// trimProseLine trims only the outer edges of a line, keeping the spacing the
// spans themselves carry between Chinese and English words.
func trimProseLine(line []proseAtom) []proseAtom {
	for len(line) > 0 {
		t := strings.TrimLeftFunc(line[0].text, unicode.IsSpace)
		if t == "" {
			line = line[1:]
			continue
		}
		line[0].text = t
		break
	}
	for len(line) > 0 {
		last := len(line) - 1
		t := strings.TrimRightFunc(line[last].text, unicode.IsSpace)
		if t == "" {
			line = line[:last]
			continue
		}
		line[last].text = t
		break
	}
	return line
}

type proseCut struct {
	atom  int
	runes int
	units float32
}

// foldProseLine splits one long sentence at punctuation near the middle of
// the comfortable measure. Breaks inside quotes are ignored, and a sentence
// without a good punctuation point is left to the text engine's own wrap.
func foldProseLine(line []proseAtom) [][]proseAtom {
	var out [][]proseAtom
	rest := line
	for len(rest) > 0 {
		total := float32(0)
		for _, at := range rest {
			total += proseWidth(at.text)
		}
		if total <= proseBudget {
			if tr := trimProseLine(rest); len(tr) > 0 {
				out = append(out, tr)
			}
			break
		}
		cut, ok := bestProseCut(rest, total)
		if !ok {
			if tr := trimProseLine(rest); len(tr) > 0 {
				out = append(out, tr)
			}
			break
		}
		left, right := splitProseAtoms(rest, cut.atom, cut.runes)
		if tr := trimProseLine(left); len(tr) > 0 {
			out = append(out, tr)
		}
		rest = trimProseLine(right)
	}
	return out
}

func bestProseCut(atoms []proseAtom, total float32) (proseCut, bool) {
	var cands []proseCut
	units := float32(0)
	depth := 0
	for ai, at := range atoms {
		if at.en {
			units += proseWidth(at.text)
			continue
		}
		rs := []rune(at.text)
		for ri, r := range rs {
			units += proseRuneWidth(r)
			switch r {
			case '“', '‘', '「', '『', '（', '《', '【':
				depth++
			case '”', '’', '」', '』', '）', '》', '】':
				if depth > 0 {
					depth--
				}
			}
			if depth != 0 {
				continue
			}
			preferred := false
			switch r {
			case '，', '；', '：', '、', '—':
				preferred = true
			}
			if !preferred {
				continue
			}
			// A dash pair breaks after the second dash, not between them.
			if r == '—' && ri+1 < len(rs) && rs[ri+1] == '—' {
				continue
			}
			leftW := units
			rightW := total - units
			if leftW < proseMinBreak || rightW < proseMinBreak*0.55 {
				continue
			}
			cands = append(cands, proseCut{atom: ai, runes: ri + 1, units: leftW})
		}
	}
	if len(cands) == 0 {
		return proseCut{}, false
	}
	best := cands[0]
	bestScore := float32(1e9)
	for _, c := range cands {
		// Prefer a cut whose left side is close to the budget, not so wide
		// that it wraps again, and balance the two pieces.
		score := absf(c.units-float32(total/2)) + absf(c.units-proseBudget)*0.35
		if c.units > proseBudget+8 {
			score += (c.units - proseBudget - 8) * 4
		}
		if score < bestScore {
			best, bestScore = c, score
		}
	}
	return best, true
}

func splitProseAtoms(atoms []proseAtom, ai, ri int) ([]proseAtom, []proseAtom) {
	if ai < 0 || ai >= len(atoms) {
		return atoms, nil
	}
	left := append([]proseAtom(nil), atoms[:ai]...)
	right := append([]proseAtom(nil), atoms[ai+1:]...)
	rs := []rune(atoms[ai].text)
	ri = max(0, min(ri, len(rs)))
	if ri > 0 {
		l := atoms[ai]
		l.text = string(rs[:ri])
		left = append(left, l)
	}
	if ri < len(rs) {
		r := atoms[ai]
		r.text = string(rs[ri:])
		right = append([]proseAtom{r}, right...)
	}
	return left, right
}

// formatCourseProse is the pure typography pass. It returns the label and
// the readable lines for one paragraph.
func formatCourseProse(spans []speecher.Span) prosePlan {
	atoms := parseProseAtoms(spans)
	label, body := splitProseLabel(atoms)
	return prosePlan{label: label, lines: splitProseSentences(body)}
}

func proseSpansSig(spans []speecher.Span) uint64 {
	h := fnv.New64a()
	for _, s := range spans {
		_, _ = h.Write([]byte(s.Text))
		var flags byte
		if s.EN {
			flags |= 1
		}
		if s.Bold {
			flags |= 2
		}
		if s.Italic {
			flags |= 4
		}
		if s.IPA {
			flags |= 8
		}
		if s.Bad {
			flags |= 16
		}
		if s.Good {
			flags |= 32
		}
		if s.Arrow {
			flags |= 64
		}
		_, _ = h.Write([]byte{0, flags})
	}
	return h.Sum64()
}

type courseProseCacheEntry struct {
	sig  uint64
	plan prosePlan
}

func (a *App) prosePlanFor(key string, spans []speecher.Span) prosePlan {
	sig := proseSpansSig(spans)
	if a.courseProseCache != nil {
		if e, ok := a.courseProseCache[key]; ok && e.sig == sig {
			return e.plan
		}
	}
	plan := formatCourseProse(spans)
	if a.courseProseCache == nil {
		a.courseProseCache = map[string]courseProseCacheEntry{}
	}
	a.courseProseCache[key] = courseProseCacheEntry{sig: sig, plan: plan}
	return plan
}

// courseProse draws one paragraph with the reading layout above. Each
// sentence is its own row, so the eye returns to the left margin after every
// complete thought instead of facing a wall of text. Styling stays exactly
// as the rest of the course page has always drawn it: English in the
// course's teal ink with a quiet round speaker, words that take a soft
// rounded wash under the pointer, and rounded error/success chips.
func (a *App) courseProse(c *ui.Context, tk design.Palette, ink listenInk,
	spans []speecher.Span, size float32, weight int, key string, say bool) ui.Element {
	plan := a.prosePlanFor(key, spans)
	if len(plan.label) == 0 && len(plan.lines) == 0 {
		return ui.Box(c)
	}
	box := ui.Column(c).FillWidth().Gap(8)
	box.Children(func() {
		if len(plan.label) > 0 {
			ui.Column(c).FillWidth().Gap(6).PaddingTop(1).Children(func() {
				a.courseProseLine(c, tk, ink, plan.label, size+0.5, 700, key, false, "")
			})
		}
		if len(plan.lines) > 0 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for i, line := range plan.lines {
					lineID := key + ":l" + itoa(i)
					a.courseRegisterLine(lineID, proseAtomsQuote(line))
					ui.Column(c).Key("cpline:" + lineID).FillWidth().Gap(3).Children(func() {
						a.courseProseLine(c, tk, ink, line, size, weight, key, say, lineID)
						if m, ok := a.courseLineMark(lineID); ok && strings.TrimSpace(m.Note) != "" {
							a.courseProseNoteRow(c, tk, ink, lineID, m)
						}
					})
				}
			})
		}
	})
	return box
}

// courseProseSelectable makes one run of a sentence take the click that
// selects its line. Word lookup keeps its own click on the Latin words; the
// Chinese prose, the arrows, the phonetics and the rounded correction chips
// all select the sentence. Inline prose (tables, dialogue, prompts) passes
// lineID "" and keeps its old, purely readable behaviour.
func (a *App) courseProseSelectable(c *ui.Context, e ui.Element, lineID string) ui.Element {
	if lineID == "" {
		return e
	}
	e.OnClick(func() {})
	if e.Clicked() {
		a.courseSelectLine(c, lineID)
	}
	return e
}

// courseProseLine is one sentence or folded line: Chinese and English flow
// and wrap together in a single row, sharing the page's baseline. The old
// course styling is kept — no tint at rest, the small speaker, the word
// washes — and a learner's highlight or selection is painted over it as a
// rounded wash that animates between colours.
func (a *App) courseProseLine(c *ui.Context, tk design.Palette, ink listenInk,
	atoms []proseAtom, size float32, weight int, key string, say bool, lineID string) ui.Element {
	mark, hasMark := a.courseLineMark(lineID)
	selected := lineID != "" && a.courseSelLine == lineID
	selectedVisual := selected && !a.courseSelClosing
	flashing := lineID != "" && a.courseFlashLine == lineID && !a.courseFlashAt.IsZero() &&
		time.Since(a.courseFlashAt) < courseFlashDur

	base := ui.Transparent
	if hasMark && mark.Color > 0 {
		_, soft := courseMarkTone(tk, mark.Color)
		base = soft
	}
	if selectedVisual {
		if base == ui.Transparent {
			base = courseSelWash(tk)
		} else {
			base = mixColor(base, courseSelWash(tk), 0.5)
		}
	}
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(1.5).
		Padding(0, 6).Margin(0, -6).Radius(8)
	if lineID != "" {
		row = row.Key("course-line:" + lineID)
		row.OnClick(func() {})
	}
	row.Background(row.AnimateColor("mark-bg", base, design.Spring))
	row.Children(func() {
		if flashing {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(8).
				Background(courseFlashCol(tk, time.Since(a.courseFlashAt))).IgnoreInput(true)
		}
		a.courseProseAtoms(c, tk, ink, atoms, size, weight, key, say, lineID)
		if lineID != "" {
			ring := ui.Box(c).Key("sel-ring:" + lineID).Absolute().Left(0).Top(0).
				Right(0).Bottom(0).Radius(8).IgnoreInput(true)
			if tk.Sketch {
				skOutline(ring, 8, withAlpha(tk.Ink, 0.55), 1.3, skSeed("sel"+lineID))
			} else if tk.Festive {
				ring.Border(1, withAlpha(tk.Gold, 0.55))
			} else {
				ring.Border(1, courseSelRing(tk))
			}
			on := float32(0)
			if selectedVisual {
				on = 1
			}
			ring.Opacity(ring.AnimateTo("sel-on", on, design.Cross))
			a.courseProseGutter(c, tk, ink, lineID, mark, hasMark, selected, row.Hovered())
		}
	})
	if row.Clicked() && lineID != "" && !a.courseSelClosing {
		a.courseSelectLine(c, lineID)
	}
	if lineID != "" {
		if b := row.Bounds(); b.H > 0 {
			if a.courseLineAbs == nil {
				a.courseLineAbs = map[string]float32{}
			}
			a.courseLineAbs[lineID] = b.Y - a.courseScrollTop + a.courseDetailScroll.Y
		}
	}
	return row
}

// courseFlashCol is the short pulse a line plays when the notes drawer
// jumps back to it.
func courseFlashCol(tk design.Palette, age time.Duration) ui.Color {
	t := float32(age) / float32(courseFlashDur)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	k := (1 - t) * (1 - t)
	if tk.Festive {
		return withAlpha(tk.Gold, 0.30*k)
	}
	if tk.Sketch {
		return withAlpha(tk.Warm, 0.30*k)
	}
	return withAlpha(tk.Accent, 0.20*k)
}

// courseProseAtoms adds one line's styled runs to the row being built.
// Words resolve their dictionary entry only when clicked, so laying out a
// lesson does not walk the dictionary over every English word in it.
func (a *App) courseProseAtoms(c *ui.Context, tk design.Palette, ink listenInk,
	atoms []proseAtom, size float32, weight int, key string, say bool, lineID string) {
	var prev rune
	prevSpace := false
	for _, at := range atoms {
		if at.en {
			phrase := strings.TrimSpace(at.text)
			if phrase == "" {
				continue
			}
			fields := strings.Fields(phrase)
			if len(fields) == 0 {
				continue
			}
			if say && at.say {
				a.courseSayIcon(c, tk, ink, "say:"+key+":s"+itoa(at.src), phrase, 12, 0.62)
			}
			w := weight
			if at.bold {
				w = 650
			} else if len(fields) > 1 && w < 450 {
				w = 500
			}
			first := proseFirstRune(fields[0])
			if prev != 0 && !prevSpace && !(say && at.say) && proseNeedsGap(prev, first) {
				text(c, " ", size, weight, tk.Text).LineHeight(1.72)
			}
			for wi, word := range fields {
				label := word
				if wi > 0 {
					label = " " + word
				}
				e := text(c, label, size, w, ink.text(tk)).LineHeight(1.72)
				if hasLatinLetters(word) {
					e = a.courseProseWord(c, tk, word,
						key+":en"+itoa(at.src)+":"+itoa(wi), e)
				}
				prev = proseLastRune(word)
				prevSpace = false
			}
			continue
		}
		if at.arrow {
			a.courseProseSelectable(c, text(c, "→", size, 500, tk.Faint).LineHeight(1.72), lineID)
			prev = '→'
			prevSpace = false
			continue
		}
		if at.ipa {
			lead := ""
			if prev != 0 && !prevSpace && proseNeedsGap(prev, proseFirstRune(at.text)) {
				lead = " "
			}
			a.courseProseSelectable(c, text(c, lead+at.text, size-1.5, 400, tk.Faint).Italic().LineHeight(1.72), lineID)
			prev = proseLastRune(at.text)
			prevSpace = false
			continue
		}
		if strings.TrimSpace(at.text) == "" {
			continue
		}
		lead := ""
		if prev != 0 && !prevSpace && proseNeedsGap(prev, proseFirstRune(at.text)) {
			lead = " "
		}
		var e ui.Element
		switch {
		case at.bad:
			e = text(c, lead+at.text, size, weight, tk.Error).
				LineHeight(1.72).Radius(4).Padding(0, 2).Background(tk.ErrorTint)
			if at.italic {
				e = e.Italic()
			}
		case at.good:
			e = text(c, lead+at.text, size, weight, tk.Success).
				LineHeight(1.72).Radius(4).Padding(0, 2).Background(tk.SuccessTint)
			if at.italic {
				e = e.Italic()
			}
		default:
			w := weight
			if at.bold {
				w = 650
			}
			e = text(c, lead+at.text, size, w, tk.Text).LineHeight(1.72)
			if at.italic {
				e = e.Italic()
			}
		}
		a.courseProseSelectable(c, e, lineID)
		prev = proseLastRune(at.text)
		prevSpace = strings.HasSuffix(at.text, " ")
	}
}

// courseProseWord hangs the lookup interaction on one word with the page's
// long-standing style: no fill at rest, a soft accent wash on hover, a
// stronger rounded wash and warm ink while its card is open.
func (a *App) courseProseWord(c *ui.Context, tk design.Palette, token, key string, e ui.Element) ui.Element {
	if a.sess == nil && !a.dictAll && !a.findOpen {
		switch a.screen {
		case ScreenListening:
			if a.listenText == listenTextBlur {
				return e
			}
		case ScreenReading:
			if a.readView != 1 || !a.readLessonLoaded {
				return e
			}
		case ScreenCourse:
			if a.courseView != 1 || !a.courseLessonLoaded {
				return e
			}
		default:
			return e
		}
	}
	open := a.lookupOn && a.lookupClick && a.lookupKey == key
	wash := ui.Transparent
	if open {
		wash = withAlpha(tk.Accent, 0.24)
	} else if e.Hovered() {
		wash = withAlpha(tk.Accent, 0.14)
	}
	e = e.Cursor(ui.CursorPointer).Radius(5).
		Background(e.AnimateColor("word-wash", wash, design.Cross))
	if open {
		e = a.emphasize(e, tk)
	}
	if e.Clicked() {
		if a.lookupOn && a.lookupClick && a.lookupKey == key {
			a.lookupOn, a.lookupClick = false, false
			a.hoverKey, a.hoverSaid = "", ""
		} else if hit, ok := domain.Resolve(token); ok && hit.Word.EN != "" {
			a.lookupOn, a.lookupClick = true, true
			a.lookupHit, a.lookupKey = hit, key
			a.lookupAnchor = e.Bounds()
			a.lookupUntil = time.Now().Add(6 * time.Second)
			a.hoverKey, a.hoverSaid = "", ""
			if a.Voice != nil && a.Prog.Settings.SpeakOnHover() {
				a.Voice.Say(hit.Display)
			}
		}
		c.Invalidate()
	}
	return e
}
