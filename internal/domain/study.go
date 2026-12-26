package domain

import (
	"sort"
	"strings"
	"sync"
	"unicode"
)

// The lookups behind the lookup window and the word's study card.
//
// Find is called on every keystroke, so the dictionary is indexed once:
// each entry keeps its own lower-cased spelling, meaning and phonetic, and a
// query scans those instead of calling strings.ToLower fourteen thousand
// times. StudyOf is what a word card shows beyond its first meaning — the
// affixes it is built from, the phrases it appears in, the words that look
// like it and the words that share its root.

type findEntry struct {
	w       Word
	en, zh  string
	ipa     string
	alpha   bool
	spellID int
}

var (
	findMu    sync.RWMutex
	findReady bool
	findIndex []findEntry
	// rootIndex groups headwords by the base word they are built on, so the
	// "同根词" list is one map lookup rather than a walk of the shelf.
	rootIndex map[string][]string
)

// ensureFindIndex builds the search index on first use. It is a lock rather
// than a sync.Once because the shelf can be reloaded at runtime when a book
// is downloaded or opened from the online library, and the index must be
// rebuilt from the new words instead of keeping the old ones forever.
func ensureFindIndex() {
	findMu.RLock()
	ready := findReady
	findMu.RUnlock()
	if ready {
		return
	}
	findMu.Lock()
	defer findMu.Unlock()
	if findReady {
		return
	}
	buildFindIndexLocked()
	findReady = true
}

// resetLookup drops every index and cache derived from the word shelf. It is
// called after load() rebuilds the shelf, so a newly added book is visible
// to search, study cards and sentence resolution at once.
func resetLookup() {
	findMu.Lock()
	findIndex = nil
	rootIndex = nil
	findReady = false
	findMu.Unlock()
	lookupMu.Lock()
	resolveCache = make(map[string]hitResult, 512)
	phraseCache = make(map[string]phraseResult, 256)
	lookupMu.Unlock()
	studyMu.Lock()
	studyCache = map[string]Study{}
	studyMu.Unlock()
}

// buildFindIndexLocked walks every word the dictionary holds once. The
// caller holds findMu for writing.
func buildFindIndexLocked() {
	entries := make([]findEntry, 0, len(words)+len(extraWords)+len(commonWords)+len(phrases)+32)
	seen := make(map[string]bool, cap(entries))
	add := func(w Word) {
		if w.EN == "" || seen[w.EN] {
			return
		}
		seen[w.EN] = true
		entries = append(entries, findEntry{
			w:     w,
			en:    strings.ToLower(w.EN),
			zh:    strings.ToLower(w.ZH),
			ipa:   strings.ToLower(w.IPA),
			alpha: isAlphaWord(w.EN),
		})
	}
	for i := range words {
		add(words[i])
	}
	for _, w := range extraWords {
		add(w)
	}
	for _, w := range commonWords {
		add(w)
	}
	for _, w := range phrases {
		add(w)
	}
	findIndex = entries

	rootIndex = map[string][]string{}
	for i := range entries {
		e := &entries[i]
		if !e.alpha || len(e.en) < 4 {
			continue
		}
		if root, _, _ := splitAffixes(e.en); root != "" && root != e.en {
			rootIndex[root] = append(rootIndex[root], e.w.EN)
		}
	}
}

// isAlphaWord reports whether a headword is a single plain English word,
// which is what the spelling search and the confusable table look at.
func isAlphaWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// findScored keeps scoring a small list of headwords: prefix matches before
// substring matches, shorter before longer, and alphabetical after that.
type findScored struct {
	w     Word
	score int
}

// SearchSpelling returns the entries of the dictionary whose spelling
// contains q, best match first. It is the fast half of Find, shared with the
// whole-word list, and it never allocates a lower-cased copy of the shelf.
func searchSpelling(q string, limit int) []findScored {
	if q == "" || limit <= 0 {
		return nil
	}
	ensureFindIndex()
	findMu.RLock()
	defer findMu.RUnlock()
	out := make([]findScored, 0, 48)
	for i := range findIndex {
		e := &findIndex[i]
		score, ok := enScore(e.en, q)
		if !ok {
			continue
		}
		out = append(out, findScored{w: e.w, score: score})
	}
	return out
}

// searchMeaning returns the entries whose lower-cased meaning contains q.
func searchMeaning(q string, limit int) []findScored {
	if q == "" || limit <= 0 {
		return nil
	}
	ensureFindIndex()
	findMu.RLock()
	defer findMu.RUnlock()
	out := make([]findScored, 0, 48)
	for i := range findIndex {
		e := &findIndex[i]
		s, ok := zhScore(e.zh, q)
		if !ok {
			continue
		}
		out = append(out, findScored{w: e.w, score: s})
	}
	return out
}

// Find returns the entries a lookup window should show for a query. A query
// in Chinese finds words by their meaning; anything else finds them by
// spelling, with the exact headword first, then the forms that start with it,
// then the words that merely contain it. A reader who types "went" also sees
// the word it comes from, because that is the entry the card can explain.
func Find(query string, limit int) []Word {
	q := strings.TrimSpace(query)
	if q == "" || limit <= 0 {
		return nil
	}
	ensureFindIndex()
	scored := make([]findScored, 0, 48)
	seen := make(map[string]bool, 48)
	add := func(w Word, score int) {
		if w.EN == "" || seen[w.EN] {
			return
		}
		seen[w.EN] = true
		scored = append(scored, findScored{w: w, score: score})
	}

	if hasHan(q) {
		lower := strings.ToLower(q)
		findMu.RLock()
		for i := range findIndex {
			e := &findIndex[i]
			if s, ok := zhScore(e.zh, lower); ok {
				add(e.w, s)
			}
		}
		findMu.RUnlock()
	} else {
		lower := strings.ToLower(q)
		if hit, ok := Resolve(lower); ok {
			add(hit.Word, -1)
		}
		findMu.RLock()
		for i := range findIndex {
			e := &findIndex[i]
			if s, ok := enScore(e.en, lower); ok {
				add(e.w, s)
			}
		}
		findMu.RUnlock()
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score < scored[j].score
		}
		if len(scored[i].w.EN) != len(scored[j].w.EN) {
			return len(scored[i].w.EN) < len(scored[j].w.EN)
		}
		return scored[i].w.EN < scored[j].w.EN
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	out := make([]Word, 0, len(scored))
	for _, s := range scored {
		out = append(out, s.w)
	}
	return out
}

// eachWord walks every entry the dictionary floor holds, once.
func eachWord(fn func(Word)) {
	ensureFindIndex()
	findMu.RLock()
	defer findMu.RUnlock()
	for i := range findIndex {
		fn(findIndex[i].w)
	}
}

// Study is the deeper picture of one word shown when it is introduced: what
// it is made of, where else it is used, and which words are one letter or
// one root away from it. Every list is optional; an empty one is simply not
// drawn.
type Study struct {
	// Parts is the word broken into prefix, root and suffix, when those
	// pieces are real words or endings: un- · happy · -ness.
	Parts []string
	// Phrases are collocations the shelf knows that contain this word.
	Phrases []Word
	// Similar are words spelled almost alike, the ones a reader confuses.
	Similar []Word
	// Family are words sharing the same root.
	Family []Word
	// Syllables is the word split for reading aloud, for longer words.
	Syllables []string
}

var studyPrefixes = []string{
	"under", "inter", "trans", "super", "anti", "auto", "over", "fore",
	"post", "semi", "sub", "pre", "mis", "non", "dis", "un", "re", "im",
	"in", "de", "ex", "en", "co", "bi", "tri", "out", "mid",
}

var studySuffixes = []string{
	"ization", "ation", "ition", "ment", "ness", "able", "ible", "less",
	"ship", "hood", "ward", "wise", "ful", "ous", "ive", "ity", "ism",
	"ist", "ize", "ise", "ify", "ing", "ance", "ence", "ant", "ent", "ary",
	"ory", "tion", "sion", "ly", "er", "or", "al", "ic", "ed", "es", "s",
	"y",
}

// splitAffixes breaks a lower-case word into prefix, base and suffix when
// the base is a word the shelf actually knows. Returning an empty base means
// no honest split was found; the caller then shows the word whole.
func splitAffixes(en string) (root, prefix, suffix string) {
	if len(en) < 5 {
		return "", "", ""
	}
	try := func(pre, suf string) (string, bool) {
		mid := en
		if pre != "" {
			if !strings.HasPrefix(mid, pre) {
				return "", false
			}
			mid = mid[len(pre):]
		}
		if suf != "" {
			if !strings.HasSuffix(mid, suf) || len(mid) <= len(suf) {
				return "", false
			}
			mid = mid[:len(mid)-len(suf)]
		}
		if len(mid) < 3 {
			return "", false
		}
		// The stem may need its final e or y put back: making → make,
		// happiness → happy, studies → study.
		cands := []string{mid}
		if strings.HasSuffix(mid, "i") {
			cands = append(cands, mid[:len(mid)-1]+"y")
		}
		if len(mid) >= 3 && !strings.HasSuffix(mid, "e") && !strings.HasSuffix(mid, "y") {
			cands = append(cands, mid+"e")
		}
		if n := len(mid); n >= 3 && mid[n-1] == mid[n-2] {
			cands = append(cands, mid[:n-1])
		}
		for _, c := range cands {
			if _, ok := byID[c]; ok {
				return c, true
			}
		}
		return "", false
	}
	for _, p := range studyPrefixes {
		if len(en) < len(p)+4 || !strings.HasPrefix(en, p) {
			continue
		}
		rest := en[len(p):]
		for _, s := range studySuffixes {
			if len(rest) <= len(s)+2 || !strings.HasSuffix(rest, s) {
				continue
			}
			if r, ok := try(p, s); ok {
				return r, p + "-", "-" + s
			}
		}
		if r, ok := try(p, ""); ok {
			return r, p + "-", ""
		}
	}
	for _, s := range studySuffixes {
		if len(en) <= len(s)+3 || !strings.HasSuffix(en, s) {
			continue
		}
		if r, ok := try("", s); ok {
			return r, "", "-" + s
		}
	}
	return "", "", ""
}

// The study card is rebuilt on every frame of the page that shows it, so
// each word's card is worked out once and kept. It is a reading aid, not
// learner state: a bounded map is cleared when it fills rather than growing
// with every word ever hovered.
const studyCacheCap = 512

var (
	studyMu    sync.RWMutex
	studyCache = map[string]Study{}
)

// StudyOf builds the study card for a word. It is cheap after the first
// call for a root because the index is built once, and the finished card is
// remembered so drawing a page never repeats the look-alike scan.
func StudyOf(w Word) Study {
	var st Study
	en := strings.ToLower(strings.TrimSpace(w.EN))
	if en == "" {
		return st
	}
	studyMu.RLock()
	if hit, ok := studyCache[en]; ok {
		studyMu.RUnlock()
		return hit
	}
	studyMu.RUnlock()
	ensureFindIndex()
	findMu.RLock()
	defer findMu.RUnlock()
	if root, pre, suf := splitAffixes(en); root != "" {
		if pre != "" {
			st.Parts = append(st.Parts, pre)
		}
		st.Parts = append(st.Parts, root)
		if suf != "" {
			st.Parts = append(st.Parts, suf)
		}
		seenFam := map[string]bool{w.EN: true}
		addFam := func(other string) {
			if seenFam[other] || len(st.Family) >= 4 {
				return
			}
			seenFam[other] = true
			if fw, ok := Lookup(other); ok && fw.ZH != "" {
				st.Family = append(st.Family, fw)
			}
		}
		addFam(root)
		for _, other := range rootIndex[root] {
			addFam(other)
		}
	}
	if len(st.Family) > 0 {
		sort.SliceStable(st.Family, func(i, j int) bool {
			return len(st.Family[i].EN) < len(st.Family[j].EN)
		})
	}
	// Phrases that contain the word as a whole word.
	for key, p := range phrases {
		if len(st.Phrases) >= 4 {
			break
		}
		if strings.Contains(key, " "+en+" ") || strings.HasPrefix(key, en+" ") ||
			strings.HasSuffix(key, " "+en) {
			if !strings.EqualFold(p.EN, w.EN) {
				st.Phrases = append(st.Phrases, p)
			}
		}
	}
	sort.SliceStable(st.Phrases, func(i, j int) bool {
		return len(st.Phrases[i].EN) < len(st.Phrases[j].EN)
	})
	// Words spelled almost alike, same part of speech first.
	if len(en) >= 3 && isAlphaWord(w.EN) {
		type cand struct {
			w Word
			d int
		}
		var cands []cand
		for i := range findIndex {
			e := &findIndex[i]
			if !e.alpha || e.en == en || e.w.ZH == w.ZH {
				continue
			}
			if len(e.en) < 3 || absInt(len(e.en)-len(en)) > 1 {
				continue
			}
			d := editDistanceAtMost(e.en, en, 1)
			if d < 0 {
				continue
			}
			// Same first letter or same ending makes a genuine look-alike
			// rather than two unrelated short words.
			if d > 0 && e.en[0] != en[0] {
				continue
			}
			if e.w.POS != w.POS && len(cands) > 0 {
				d++
			}
			cands = append(cands, cand{w: e.w, d: d})
		}
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].d != cands[j].d {
				return cands[i].d < cands[j].d
			}
			return cands[i].w.EN < cands[j].w.EN
		})
		for _, c := range cands {
			if len(st.Similar) >= 3 {
				break
			}
			st.Similar = append(st.Similar, c.w)
		}
	}
	if len(en) >= 7 && isAlphaWord(w.EN) {
		st.Syllables = Syllables(w.EN)
	}
	studyMu.Lock()
	if len(studyCache) >= studyCacheCap {
		studyCache = map[string]Study{}
	}
	studyCache[en] = st
	studyMu.Unlock()
	return st
}

// absInt is the absolute value of an int, kept local so this file has no
// dependency on the math package for one call.
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// editDistanceAtMost returns the Levenshtein distance between a and b when
// it is at most max, and -1 otherwise. Only the confusable table calls it,
// on words of the same length or one apart.
func editDistanceAtMost(a, b string, max int) int {
	if a == b {
		return 0
	}
	la, lb := len(a), len(b)
	if absInt(la-lb) > max {
		return -1
	}
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := prev[j-1] + cost
			if prev[j]+1 < v {
				v = prev[j] + 1
			}
			if cur[j-1]+1 < v {
				v = cur[j-1] + 1
			}
			cur[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > max {
			return -1
		}
		prev, cur = cur, prev
	}
	if prev[lb] > max {
		return -1
	}
	return prev[lb]
}

// Syllables splits an English word into readable beats: a consonant starts
// the next beat when a vowel follows it, and a vowel cluster stays whole.
// It is a guide for pronouncing longer words, not a phonetic transcript.
func Syllables(en string) []string {
	s := strings.ToLower(en)
	isVowel := func(b byte) bool {
		return b == 'a' || b == 'e' || b == 'i' || b == 'o' || b == 'u' || b == 'y'
	}
	if len(s) <= 3 {
		return nil
	}
	var cuts []int
	i := 0
	for i < len(s) {
		// move across a vowel cluster (consonant + vowel stays together)
		if isVowel(s[i]) {
			j := i
			for j < len(s) && isVowel(s[j]) {
				j++
			}
			// From j, consonants follow. The last consonant before the next
			// vowel starts the next syllable: hap·py, win·ter.
			k := j
			for k < len(s) && !isVowel(s[k]) {
				k++
			}
			if k < len(s) && k-j >= 2 {
				cuts = append(cuts, k-1)
			}
			i = k
			continue
		}
		i++
	}
	if len(cuts) == 0 {
		return nil
	}
	out := make([]string, 0, len(cuts)+1)
	last := 0
	for _, cut := range cuts {
		if cut > last {
			out = append(out, en[last:cut])
			last = cut
		}
	}
	if last < len(en) {
		out = append(out, en[last:])
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// similarWordsFor returns up to n confusable words for a word, for building
// a multiple-choice question whose distractors look like the answer.
func similarWordsFor(w Word, n int) []Word {
	if n <= 0 {
		return nil
	}
	st := StudyOf(w)
	out := make([]Word, 0, n)
	for _, s := range st.Similar {
		if s.EN != "" && s.EN != w.EN && s.ZH != w.ZH {
			out = append(out, s)
		}
		if len(out) >= n {
			break
		}
	}
	return out
}

// isHanRune reports whether a rune is a Chinese character, kept next to the
// search index that needs the same test.
func isHanRune(r rune) bool { return unicode.Is(unicode.Han, r) }

// distractorsWithLookalike is the ordinary distractor set with one slot
// given to a word spelled almost like the answer. A learner who reads carelessly
// then has to tell the two apart, which is the part of vocabulary memory that
// a set of unrelated meanings never tests.
func distractorsWithLookalike(w Word, n, seed int) []Word {
	base := Distractors(w, n, seed)
	if n <= 0 || len(base) == 0 {
		return base
	}
	for _, s := range similarWordsFor(w, 3) {
		dup := false
		for _, b := range base {
			if b.EN == s.EN {
				dup = true
				break
			}
		}
		if dup || s.ZH == "" {
			continue
		}
		at := absInt(seed) % len(base)
		base[at] = s
		return base
	}
	return base
}
