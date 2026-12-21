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
// sentence is its own RichText, so the eye returns to the left margin after
// every complete thought instead of facing a wall of text.
func (a *App) courseProse(c *ui.Context, tk design.Palette, ink listenInk,
	spans []speecher.Span, size float32, weight int, key string, say bool) ui.Element {
	plan := a.prosePlanFor(key, spans)
	if len(plan.label) == 0 && len(plan.lines) == 0 {
		return ui.Box(c)
	}
	box := ui.Column(c).FillWidth().Gap(8)
	box.Children(func() {
		if len(plan.label) > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).PaddingTop(1).Children(func() {
				ui.Box(c).Width(3).Height(14).Radius(2).Shrink(0).
					Background(withAlpha(ink.bright, 0.72))
				a.courseProseLine(c, tk, ink, plan.label, size+0.5, 700,
					key+":lb", false, true)
			})
		}
		if len(plan.lines) > 0 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for i, line := range plan.lines {
					a.courseProseLine(c, tk, ink, line, size, weight,
						key+":l"+itoa(i), say, false)
				}
			})
		}
	})
	return box
}

// courseProseLine is one RichText paragraph: Chinese and English flow in one
// line with shared wrapping, unlike a Row of word boxes that breaks at every
// gap.
func (a *App) courseProseLine(c *ui.Context, tk design.Palette, ink listenInk,
	atoms []proseAtom, size float32, weight int, key string, say, strong bool) ui.Element {
	rt := ui.RichText(c).FillWidth().FontSize(size).LineHeight(1.78).
		FontWeight(weight).TextColor(tk.Text)
	if tr := design.Tracking(size); tr != 0 {
		rt = rt.LetterSpacing(tr)
	}
	rt.Children(func() {
		a.courseProseAtoms(c, tk, ink, atoms, weight, key, say, strong)
	})
	return rt
}

func (a *App) courseProseAtoms(c *ui.Context, tk design.Palette, ink listenInk,
	atoms []proseAtom, weight int, key string, say, strong bool) {
	var prev rune
	prevEN := false
	for _, at := range atoms {
		if at.en {
			phrase := strings.TrimSpace(at.text)
			fields := strings.Fields(phrase)
			if len(fields) == 0 {
				continue
			}
			wgt := weight
			if at.bold {
				wgt = 650
			} else if wgt < 450 {
				wgt = 500
			}
			first := proseFirstRune(fields[0])
			if say && at.say {
				lead := ""
				if prev != 0 && prev != '“' && prev != '‘' && prev != '「' && prev != '（' && prev != '(' {
					lead = " "
				}
				// The whole-phrase speaker is a real inline text target, so
				// it joins the paragraph's baseline and wrap like a word.
				markKey := "say:" + key + ":s" + itoa(at.src)
				_, busy, playing := a.courseAudioState(markKey)
				mark := "▸"
				markCol := ink.text(tk)
				markBG := ink.tint
				switch {
				case busy:
					mark = "…"
				case playing:
					mark = "Ⅱ"
					markBG = withAlpha(ink.bright, 0.20)
				}
				var mel ui.Element
				mel = ui.Text(c, lead+mark).Key(markKey).FontWeight(600).
					TextColor(markCol).Background(markBG)
				if mel.Hovered() {
					mel = mel.Background(withAlpha(ink.bright, 0.18))
				}
				mel = mel.Label("朗读 " + phrase)
				playPhrase := phrase
				mel = mel.OnClick(func() {
					a.courseToggleAudio(markKey, playPhrase)
					c.Invalidate()
				})
				_ = mel
				prev = '▸'
				// A space separates the marker from the phrase it introduces.
				first = 0
			}
			for wi, word := range fields {
				label := word
				if wi < len(fields)-1 {
					label += " "
				}
				wkey := key + ":en" + itoa(at.src) + ":" + itoa(wi)
				prefix := ""
				if wi == 0 {
					if prev != 0 && (prev == '▸' || proseNeedsGap(prev, first) ||
						prevEN && proseIsLatin(prev) && proseIsLatin(first)) {
						prefix = " "
					}
				}
				col := ink.text(tk)
				bg := withAlpha(ink.bright, 0.075)
				if at.bold {
					col = ink.text(tk)
				}
				active := a.lookupOn && a.lookupKey == wkey
				if active {
					col = tk.Warm
					bg = withAlpha(tk.Accent, 0.24)
				}
				var el ui.Element
				el = ui.Text(c, prefix+label).Key(wkey).FontWeight(wgt).
					TextColor(col).Background(bg).Cursor(ui.CursorPointer)
				if !active && el.Hovered() {
					el = el.Background(withAlpha(ink.bright, 0.16))
				}
				el = el.Label(word)
				clickKey, clickWord := wkey, word
				el = el.OnClick(func() {
					a.courseProseWordClick(c, el, clickKey, clickWord)
				})
				_ = el
				prev = proseLastRune(word)
			}
			prevEN = true
			continue
		}

		txt := at.text
		if strings.TrimSpace(txt) == "" {
			continue
		}
		if prev != 0 {
			first := proseFirstRune(txt)
			if proseNeedsGap(prev, first) {
				txt = " " + txt
			}
		}
		col := tk.Text
		wgt := weight
		bg := ui.Transparent
		switch {
		case at.bad:
			col, bg = tk.Error, tk.ErrorTint
		case at.good:
			col, bg = tk.Success, tk.SuccessTint
		case at.arrow:
			col = tk.Faint
		case at.ipa:
			col = tk.Faint
		case strong:
			col = ink.text(tk)
		}
		if at.bold && !at.bad && !at.good {
			wgt = 650
			col = tk.Text
			if strong {
				col = ink.text(tk)
			}
		}
		style := ui.Text(c, txt).FontWeight(wgt).TextColor(col)
		if at.italic || at.ipa {
			style = style.Italic()
		}
		if bg.A > 0 {
			style = style.Background(bg)
		}
		_ = style
		prev = proseLastRune(at.text)
		prevEN = false
	}
}

// courseProseWordClick resolves and toggles a lookup only when the learner
// presses a word, so laying out a lesson does not run the dictionary over
// every word in it.
func (a *App) courseProseWordClick(c *ui.Context, anchor ui.Element, key, token string) {
	hit, ok := domain.Resolve(token)
	if !ok || hit.Word.EN == "" {
		return
	}
	if a.lookupOn && a.lookupClick && a.lookupKey == key {
		a.lookupOn, a.lookupClick = false, false
		a.hoverKey, a.hoverSaid = "", ""
	} else {
		a.lookupOn, a.lookupClick = true, true
		a.lookupHit, a.lookupKey = hit, key
		a.lookupAnchor = anchor.Bounds()
		a.lookupUntil = time.Now().Add(6 * time.Second)
		a.hoverKey, a.hoverSaid = "", ""
		if a.Voice != nil && a.Prog.Settings.SpeakOnHover() {
			a.Voice.Say(hit.Display)
		}
	}
	c.Invalidate()
}
