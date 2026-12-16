package domain

import (
	"strings"
	"sync"
	"unicode"
)

// cleanReplacer folds curly apostrophes once, at package load. Building a
// strings.Replacer for every token was the single biggest cost of a long
// article: the full transcript is re-laid out on every frame, so a reader
// looking at one paragraph paid for thousands of throwaway replacers.
var cleanReplacer = strings.NewReplacer("’", "'", "‘", "'")

// The shelf is a vocabulary, not a dictionary: it holds the words a course
// teaches, and a sentence always carries a few words the course has not
// reached yet. This file closes that gap in two ways — it folds an inflected
// form back to the word it is built from (going to go, studies to study), and
// it keeps a small table of the function words and phrases a learner meets
// everywhere but no word book lists on its own.
//
// A lookup is for reading, not for grading: a hit here never joins the
// learner's schedule, it only answers "what is this word in front of me?".

// Hit is a lookup that found something, along with what the card should
// call it and the word it was built from.
type Hit struct {
	// Word is the entry the card draws.
	Word Word
	// Display is the token as it appears in the sentence, cleaned of
	// punctuation and lower-cased.
	Display string
	// Base is the headword the form comes from, when it differs from
	// Display: 原形 go for going.
	Base string
	// Phrase marks a multi-word hit, which is named rather than lemmatised.
	Phrase bool
}

// CleanToken trims the punctuation a sentence attaches to a word and folds
// it to the spelling a lookup uses. A curly apostrophe is the same mark as a
// straight one: a sentence set in a book is full of them, and a lookup that
// only knows the keyboard's version quietly misses half the contractions.
func CleanToken(token string) string {
	s := strings.ToLower(strings.TrimSpace(token))
	s = strings.Trim(s, ".,!?;:\"'“”‘’()[]{}-—…/")
	s = cleanReplacer.Replace(s)
	return s
}

// resolveCache and phraseCache keep the result of a lookup that never
// changes: the word books are compiled into the app and nothing adds to them
// while it runs. A long article resolves the same handful of words again on
// every frame; answering from these maps turns that into a handful of map
// reads and is what keeps 全部文章 smooth even at several thousand words.
// Both maps are bounded so a rambling session cannot grow them without end.
const lookupCacheLimit = 4096

var (
	lookupMu     sync.RWMutex
	resolveCache = make(map[string]hitResult, 512)
	phraseCache  = make(map[string]phraseResult, 256)
)

type hitResult struct {
	hit Hit
	ok  bool
}

type phraseResult struct {
	n   int
	hit Hit
	ok  bool
}

func cacheResolve(key string) (hitResult, bool) {
	lookupMu.RLock()
	v, found := resolveCache[key]
	lookupMu.RUnlock()
	return v, found
}

func cacheResolvePut(key string, v hitResult) {
	lookupMu.Lock()
	if _, exists := resolveCache[key]; !exists && len(resolveCache) >= lookupCacheLimit {
		for k := range resolveCache {
			delete(resolveCache, k)
			break
		}
	}
	resolveCache[key] = v
	lookupMu.Unlock()
}

func cachePhrase(key string) (phraseResult, bool) {
	lookupMu.RLock()
	v, found := phraseCache[key]
	lookupMu.RUnlock()
	return v, found
}

func cachePhrasePut(key string, v phraseResult) {
	lookupMu.Lock()
	if _, exists := phraseCache[key]; !exists && len(phraseCache) >= lookupCacheLimit {
		for k := range phraseCache {
			delete(phraseCache, k)
			break
		}
	}
	phraseCache[key] = v
	lookupMu.Unlock()
}

// Resolve looks a single token up: as written, as a possessive, as a
// contraction, as a regular or irregular inflection, and finally as one of
// the common words the shelf does not teach.
func Resolve(token string) (Hit, bool) {
	if v, ok := cacheResolve(token); ok {
		return v.hit, v.ok
	}
	hit, ok := resolveUncached(token)
	cacheResolvePut(token, hitResult{hit, ok})
	return hit, ok
}

func resolveUncached(token string) (Hit, bool) {
	term := CleanToken(token)
	if term == "" {
		return Hit{}, false
	}
	// A possessive names the thing it belongs to: women's is woman, and
	// today's is today. The card still calls it what the sentence says.
	if base := possessiveBase(term); base != "" {
		if hit, ok := resolvePlain(base); ok {
			hit.Display = term
			return hit, true
		}
	}
	return resolvePlain(term)
}

// possessiveBase cuts the 's or s' off a possessive.
func possessiveBase(term string) string {
	switch {
	case strings.HasSuffix(term, "'s") && len(term) > 2:
		return strings.TrimSuffix(term, "'s")
	case strings.HasSuffix(term, "s'") && len(term) > 2:
		return term[:len(term)-1]
	}
	return ""
}

// resolvePlain is the rest of a lookup, once the token is clean. The shelf's
// own entry is checked first; the floor under it — the hand-written extras
// and the grammar table — is checked after the forms that fold one word into
// another, so "was" still answers with the word it comes from.
func resolvePlain(term string) (Hit, bool) {
	if w, ok := Lookup(term); ok {
		return Hit{Word: w, Display: term, Base: w.EN}, true
	}
	// A contraction says its stem: it's is it, don't is do, we're is we.
	if base, ok := contraction(term); ok {
		if w, ok := lookupAny(base); ok {
			return Hit{Word: w, Display: term, Base: base}, true
		}
	}
	// An irregular form has a base that no rule would find.
	if base, ok := irregular[term]; ok {
		if w, ok := lookupAny(base); ok {
			return Hit{Word: w, Display: term, Base: base}, true
		}
	}
	// A regular ending leaves a handful of possible stems; the first one
	// the shelf knows is the answer.
	for _, base := range lemmaCandidates(term) {
		if w, ok := lookupAny(base); ok {
			return Hit{Word: w, Display: term, Base: w.EN}, true
		}
	}
	if w, ok := lookupFloor(term); ok {
		return Hit{Word: w, Display: term, Base: term}, true
	}
	return Hit{}, false
}

// lookupAny is a word from any of the dictionary's three tables.
func lookupAny(term string) (Word, bool) {
	if w, ok := Lookup(term); ok {
		return w, true
	}
	return lookupFloor(term)
}

// lookupFloor checks the hand-written additions and the small grammar table.
func lookupFloor(term string) (Word, bool) {
	if w, ok := extraWords[term]; ok {
		return w, true
	}
	if w, ok := commonWords[term]; ok {
		return w, true
	}
	return Word{}, false
}

// ResolvePhrase tries the two to four words starting a sentence at a phrase
// in the table, longest first. It returns how many tokens the phrase covers
// so the caller can set them as one piece of the line, and so the pointer
// has one target instead of three unrelated words.
func ResolvePhrase(tokens []string) (int, Hit, bool) {
	if len(tokens) < 2 {
		return 0, Hit{}, false
	}
	max := min(4, len(tokens))
	// The key only needs the first four tokens: a phrase never looks past
	// them, whatever follows is irrelevant to the answer.
	key := strings.Join(tokens[:max], "\x00")
	if v, ok := cachePhrase(key); ok {
		return v.n, v.hit, v.ok
	}
	n, hit, ok := phraseUncached(tokens)
	cachePhrasePut(key, phraseResult{n, hit, ok})
	return n, hit, ok
}

func phraseUncached(tokens []string) (int, Hit, bool) {
	max := min(4, len(tokens))
	raw := make([]string, 0, max)
	for _, t := range tokens[:max] {
		raw = append(raw, CleanToken(t))
	}
	for n := max; n >= 2; n-- {
		key := strings.Join(raw[:n], " ")
		if w, ok := phrases[key]; ok {
			display := make([]string, 0, n)
			for _, t := range tokens[:n] {
				display = append(display, strings.Trim(t, ".,!?;:\"'“”‘’()[]{}-—…/"))
			}
			return n, Hit{Word: w, Display: strings.Join(display, " "), Base: w.EN, Phrase: true}, true
		}
	}
	// A phrase whose first word is inflected ("gave up") still names the
	// phrase; the table is keyed by the plain form.
	for n := max; n >= 2; n-- {
		base := make([]string, 0, n)
		for _, t := range raw[:n] {
			base = append(base, lemmaOf(t))
		}
		key := strings.Join(base, " ")
		if w, ok := phrases[key]; ok {
			display := make([]string, 0, n)
			for _, t := range tokens[:n] {
				display = append(display, strings.Trim(t, ".,!?;:\"'“”‘’()[]{}-—…/"))
			}
			return n, Hit{Word: w, Display: strings.Join(display, " "), Base: w.EN, Phrase: true}, true
		}
	}
	return 0, Hit{}, false
}

// lemmaOf folds a single token to its plain form for phrase matching.
func lemmaOf(term string) string {
	term = CleanToken(term)
	if term == "" {
		return ""
	}
	if base := possessiveBase(term); base != "" {
		term = base
	}
	if w, ok := lookupAny(term); ok {
		return w.EN
	}
	if base, ok := contraction(term); ok {
		if _, ok := lookupAny(base); ok {
			return base
		}
	}
	if base, ok := irregular[term]; ok {
		return base
	}
	for _, base := range lemmaCandidates(term) {
		if _, ok := lookupAny(base); ok {
			return base
		}
	}
	return term
}

// contraction folds the common short forms to the word they shorten.
func contraction(term string) (string, bool) {
	if base, ok := contractions[term]; ok {
		return base, true
	}
	if strings.HasSuffix(term, "n't") {
		if base, ok := contractions[strings.TrimSuffix(term, "n't")+" not"]; ok {
			return strings.Fields(base)[0], true
		}
		return strings.TrimSuffix(term, "n't"), true
	}
	if i := strings.IndexByte(term, '\''); i > 0 {
		return term[:i], true
	}
	return "", false
}

// lemmaCandidates is the regular endings, in the order that gives the most
// natural stem first: studies before study, making before mak.
func lemmaCandidates(term string) []string {
	var out []string
	add := func(s string) {
		if len(s) >= 2 && s != term {
			out = append(out, s)
		}
	}
	switch {
	case strings.HasSuffix(term, "ies"):
		add(strings.TrimSuffix(term, "ies") + "y")
	case strings.HasSuffix(term, "ves"):
		add(strings.TrimSuffix(term, "ves") + "f")
		add(strings.TrimSuffix(term, "ves") + "fe")
	}
	if strings.HasSuffix(term, "ied") {
		add(strings.TrimSuffix(term, "ied") + "y")
	}
	if strings.HasSuffix(term, "ing") {
		stem := strings.TrimSuffix(term, "ing")
		add(stem + "e")
		add(stem)
		if doubled(stem) {
			add(stem[:len(stem)-1])
		}
	}
	if strings.HasSuffix(term, "ed") {
		stem := strings.TrimSuffix(term, "ed")
		add(stem + "e")
		add(stem)
		if doubled(stem) {
			add(stem[:len(stem)-1])
		}
	}
	if strings.HasSuffix(term, "ily") {
		add(strings.TrimSuffix(term, "ily") + "y")
	}
	if strings.HasSuffix(term, "ly") {
		stem := strings.TrimSuffix(term, "ly")
		add(stem)
		add(stem + "le")
	}
	if strings.HasSuffix(term, "ier") {
		add(strings.TrimSuffix(term, "ier") + "y")
	}
	if strings.HasSuffix(term, "iest") {
		add(strings.TrimSuffix(term, "iest") + "y")
	}
	if strings.HasSuffix(term, "er") {
		stem := strings.TrimSuffix(term, "er")
		add(stem)
		add(stem + "e")
		if doubled(stem) {
			add(stem[:len(stem)-1])
		}
	}
	if strings.HasSuffix(term, "est") {
		stem := strings.TrimSuffix(term, "est")
		add(stem)
		add(stem + "e")
		if doubled(stem) {
			add(stem[:len(stem)-1])
		}
	}
	if strings.HasSuffix(term, "es") {
		add(strings.TrimSuffix(term, "es"))
		add(strings.TrimSuffix(term, "s"))
	} else if strings.HasSuffix(term, "s") && !strings.HasSuffix(term, "ss") {
		add(strings.TrimSuffix(term, "s"))
	}
	return out
}

// doubled reports whether a stem ends in the same consonant twice, which is
// how English keeps a short vowel: runn, stopp, bigg.
func doubled(stem string) bool {
	if len(stem) < 2 {
		return false
	}
	return stem[len(stem)-1] == stem[len(stem)-2]
}

// irregular maps the forms no ending rule reaches.
var irregular = map[string]string{
	"am": "be", "is": "be", "are": "be", "was": "be", "were": "be",
	"been": "be", "being": "be",
	"has": "have", "had": "have", "having": "have",
	"does": "do", "did": "do", "done": "do", "doing": "do",
	"went": "go", "gone": "go", "goes": "go",
	"said": "say", "made": "make", "took": "take", "taken": "take",
	"came": "come", "saw": "see", "seen": "see", "knew": "know",
	"known": "know", "got": "get", "gotten": "get", "gave": "give",
	"given": "give", "found": "find", "thought": "think", "told": "tell",
	"became": "become", "left": "leave", "felt": "feel", "brought": "bring",
	"began": "begin", "begun": "begin", "kept": "keep", "held": "hold",
	"wrote": "write", "written": "write", "stood": "stand", "heard": "hear",
	"meant": "mean", "met": "meet", "ran": "run", "paid": "pay",
	"sat": "sit", "spoke": "speak", "spoken": "speak", "lay": "lie",
	"lain": "lie", "lying": "lie", "led": "lead", "grew": "grow",
	"grown": "grow", "lost": "lose", "fell": "fall", "fallen": "fall",
	"sent": "send", "built": "build", "understood": "understand",
	"drew": "draw", "drawn": "draw", "broke": "break", "broken": "break",
	"spent": "spend", "rose": "rise", "risen": "rise", "drove": "drive",
	"driven": "drive", "bought": "buy", "wore": "wear", "worn": "wear",
	"chose": "choose", "chosen": "choose", "sought": "seek",
	"threw": "throw", "thrown": "throw", "caught": "catch",
	"dealt": "deal", "won": "win", "forgot": "forget", "forgotten": "forget",
	"ate": "eat", "eaten": "eat", "taught": "teach", "sold": "sell",
	"fought": "fight", "flew": "fly", "flown": "fly", "slept": "sleep",
	"drank": "drink", "drunk": "drink", "sang": "sing", "sung": "sing",
	"swam": "swim", "swum": "swim",
	"better": "good", "best": "good", "worse": "bad", "worst": "bad",
	"more": "many", "most": "many", "less": "little", "least": "little",
	"further": "far", "furthest": "far", "farther": "far", "farthest": "far",
	"elder": "old", "eldest": "old",
	"children": "child", "men": "man", "women": "woman", "feet": "foot",
	"teeth": "tooth", "mice": "mouse", "lives": "life", "knives": "knife",
	"wives": "wife", "leaves": "leaf",
	// The rest of the irregular verbs a reader meets in a plain sentence.
	"arose": "arise", "arisen": "arise", "awoke": "awake", "awoken": "awake",
	"bore": "bear", "born": "bear", "borne": "bear",
	"beaten": "beat", "bent": "bend", "bound": "bind", "bit": "bite",
	"bitten": "bite", "bled": "bleed", "bred": "breed", "blew": "blow",
	"blown": "blow", "burnt": "burn", "crept": "creep", "dug": "dig",
	"dwelt": "dwell", "fled": "flee", "forbade": "forbid", "forbidden": "forbid",
	"froze": "freeze", "frozen": "freeze", "ground": "grind", "hung": "hang",
	"hid": "hide", "hidden": "hide", "knelt": "kneel", "laid": "lay",
	"leant": "lean", "leapt": "leap", "learnt": "learn", "lent": "lend",
	"lit": "light", "mistook": "mistake", "mistaken": "mistake",
	"mowed": "mow", "mown": "mow", "overcame": "overcome", "proven": "prove",
	"rang": "ring", "rung": "ring", "rode": "ride", "ridden": "ride",
	"sank": "sink", "sunk": "sink", "shook": "shake", "shaken": "shake",
	"shone": "shine", "shot": "shoot", "shrank": "shrink", "shrunk": "shrink",
	"slew": "slay", "slain": "slay", "slid": "slide", "spun": "spin",
	"spat": "spit", "sped": "speed", "spelt": "spell", "spilt": "spill",
	"sprang": "spring", "sprung": "spring", "stank": "stink", "stung": "sting",
	"stole": "steal", "stolen": "steal", "struck": "strike", "strove": "strive",
	"striven": "strive", "swore": "swear", "sworn": "swear", "swept": "sweep",
	"swelled": "swell", "swollen": "swell", "swung": "swing", "tore": "tear",
	"torn": "tear", "trod": "tread", "trodden": "tread", "undertook": "undertake",
	"undertaken": "undertake", "woke": "wake", "woken": "wake", "wept": "weep",
	"wove": "weave", "woven": "weave", "wound": "wind", "withstood": "withstand",
	"stuck": "stick",
}

// contractions is the short forms a spoken sentence is full of.
var contractions = map[string]string{
	"it's": "it", "that's": "that", "there's": "there", "what's": "what",
	"who's": "who", "he's": "he", "she's": "she", "here's": "here",
	"i'm": "i", "you're": "you", "we're": "we", "they're": "they",
	"i've": "i", "you've": "you", "we've": "we", "they've": "they",
	"i'll": "i", "you'll": "you", "he'll": "he", "she'll": "she",
	"we'll": "we", "they'll": "they", "let's": "let",
	"don't": "do", "doesn't": "does", "didn't": "did",
	"can't": "can", "cannot": "can", "won't": "will", "wouldn't": "would",
	"couldn't": "could", "shouldn't": "should", "isn't": "is", "aren't": "are",
	"wasn't": "was", "weren't": "were", "haven't": "have", "hasn't": "has",
}

// commonWords are the words a reader meets before any course reaches them:
// the small grammar of a sentence, plus the plain verbs the irregular table
// leans on. A book may teach one of these too; the shelf's entry wins, this
// is only the floor under a lookup.
var commonWords = map[string]Word{
	"a":       {EN: "a", POS: "det.", ZH: "一个（泛指）"},
	"an":      {EN: "an", POS: "det.", ZH: "一个（用于元音前）"},
	"the":     {EN: "the", POS: "det.", ZH: "这；那（特指）"},
	"be":      {EN: "be", POS: "v.", ZH: "是；存在"},
	"am":      {EN: "am", POS: "v.", ZH: "是（be 的第一人称单数）"},
	"is":      {EN: "is", POS: "v.", ZH: "是（be 的第三人称单数）"},
	"are":     {EN: "are", POS: "v.", ZH: "是（be 的复数）"},
	"was":     {EN: "was", POS: "v.", ZH: "是（be 的过去式）"},
	"were":    {EN: "were", POS: "v.", ZH: "是（be 的过去式复数）"},
	"been":    {EN: "been", POS: "v.", ZH: "是（be 的过去分词）"},
	"have":    {EN: "have", POS: "v.", ZH: "有；吃；经历"},
	"has":     {EN: "has", POS: "v.", ZH: "有（have 的第三人称单数）"},
	"had":     {EN: "had", POS: "v.", ZH: "有（have 的过去式）"},
	"do":      {EN: "do", POS: "v.", ZH: "做；干"},
	"does":    {EN: "does", POS: "v.", ZH: "做（do 的第三人称单数）"},
	"did":     {EN: "did", POS: "v.", ZH: "做（do 的过去式）"},
	"done":    {EN: "done", POS: "v.", ZH: "做完（do 的过去分词）"},
	"go":      {EN: "go", POS: "v.", ZH: "去；走"},
	"goes":    {EN: "goes", POS: "v.", ZH: "去（go 的第三人称单数）"},
	"went":    {EN: "went", POS: "v.", ZH: "去了（go 的过去式）"},
	"make":    {EN: "make", POS: "v.", ZH: "做；制造；使得"},
	"take":    {EN: "take", POS: "v.", ZH: "拿；带走；花费"},
	"come":    {EN: "come", POS: "v.", ZH: "来"},
	"see":     {EN: "see", POS: "v.", ZH: "看见；明白"},
	"know":    {EN: "know", POS: "v.", ZH: "知道；认识"},
	"get":     {EN: "get", POS: "v.", ZH: "得到；变得"},
	"give":    {EN: "give", POS: "v.", ZH: "给"},
	"find":    {EN: "find", POS: "v.", ZH: "找到；发现"},
	"think":   {EN: "think", POS: "v.", ZH: "想；认为"},
	"tell":    {EN: "tell", POS: "v.", ZH: "告诉；讲述"},
	"say":     {EN: "say", POS: "v.", ZH: "说"},
	"leave":   {EN: "leave", POS: "v.", ZH: "离开；留下"},
	"feel":    {EN: "feel", POS: "v.", ZH: "感觉"},
	"bring":   {EN: "bring", POS: "v.", ZH: "带来"},
	"begin":   {EN: "begin", POS: "v.", ZH: "开始"},
	"keep":    {EN: "keep", POS: "v.", ZH: "保持；保留"},
	"hold":    {EN: "hold", POS: "v.", ZH: "握住；举行"},
	"write":   {EN: "write", POS: "v.", ZH: "写"},
	"stand":   {EN: "stand", POS: "v.", ZH: "站；忍受"},
	"hear":    {EN: "hear", POS: "v.", ZH: "听见"},
	"mean":    {EN: "mean", POS: "v.", ZH: "意思是"},
	"meet":    {EN: "meet", POS: "v.", ZH: "遇见；满足"},
	"run":     {EN: "run", POS: "v.", ZH: "跑；经营"},
	"pay":     {EN: "pay", POS: "v.", ZH: "支付"},
	"sit":     {EN: "sit", POS: "v.", ZH: "坐"},
	"speak":   {EN: "speak", POS: "v.", ZH: "说话"},
	"grow":    {EN: "grow", POS: "v.", ZH: "生长；变得"},
	"lose":    {EN: "lose", POS: "v.", ZH: "失去；输"},
	"fall":    {EN: "fall", POS: "v.", ZH: "落下；跌倒"},
	"send":    {EN: "send", POS: "v.", ZH: "发送；寄"},
	"build":   {EN: "build", POS: "v.", ZH: "建造"},
	"break":   {EN: "break", POS: "v.", ZH: "打破；休息"},
	"spend":   {EN: "spend", POS: "v.", ZH: "花费（时间或钱）"},
	"buy":     {EN: "buy", POS: "v.", ZH: "买"},
	"eat":     {EN: "eat", POS: "v.", ZH: "吃"},
	"sleep":   {EN: "sleep", POS: "v.", ZH: "睡觉"},
	"fly":     {EN: "fly", POS: "v.", ZH: "飞；乘飞机"},
	"good":    {EN: "good", POS: "adj.", ZH: "好的"},
	"bad":     {EN: "bad", POS: "adj.", ZH: "坏的"},
	"many":    {EN: "many", POS: "adj.", ZH: "许多"},
	"little":  {EN: "little", POS: "adj.", ZH: "小的；少量"},
	"child":   {EN: "child", POS: "n.", ZH: "孩子"},
	"man":     {EN: "man", POS: "n.", ZH: "男人；人"},
	"woman":   {EN: "woman", POS: "n.", ZH: "女人"},
	"foot":    {EN: "foot", POS: "n.", ZH: "脚；英尺"},
	"life":    {EN: "life", POS: "n.", ZH: "生活；生命"},
	"okay":    {EN: "okay", POS: "adj.", ZH: "好的；可以"},
	"ok":      {EN: "ok", POS: "adj.", ZH: "好的；可以"},
	"yes":     {EN: "yes", POS: "adv.", ZH: "是；对"},
	"no":      {EN: "no", POS: "adv.", ZH: "不；没有"},
	"not":     {EN: "not", POS: "adv.", ZH: "不；没有"},
	"very":    {EN: "very", POS: "adv.", ZH: "非常"},
	"too":     {EN: "too", POS: "adv.", ZH: "也；太"},
	"just":    {EN: "just", POS: "adv.", ZH: "刚刚；只是"},
	"only":    {EN: "only", POS: "adv.", ZH: "只；仅"},
	"also":    {EN: "also", POS: "adv.", ZH: "也"},
	"again":   {EN: "again", POS: "adv.", ZH: "再一次"},
	"still":   {EN: "still", POS: "adv.", ZH: "仍然"},
	"already": {EN: "already", POS: "adv.", ZH: "已经"},
	"always":  {EN: "always", POS: "adv.", ZH: "总是"},
	"never":   {EN: "never", POS: "adv.", ZH: "从不"},
	"often":   {EN: "often", POS: "adv.", ZH: "经常"},
	"here":    {EN: "here", POS: "adv.", ZH: "这里"},
	"there":   {EN: "there", POS: "adv.", ZH: "那里"},
	"now":     {EN: "now", POS: "adv.", ZH: "现在"},
	"then":    {EN: "then", POS: "adv.", ZH: "然后；那时"},
	"so":      {EN: "so", POS: "adv.", ZH: "所以；如此"},
	"such":    {EN: "such", POS: "det.", ZH: "这样的"},
	"than":    {EN: "than", POS: "conj.", ZH: "比"},
	"because": {EN: "because", POS: "conj.", ZH: "因为"},
	"if":      {EN: "if", POS: "conj.", ZH: "如果"},
	"when":    {EN: "when", POS: "conj.", ZH: "当……时"},
	"while":   {EN: "while", POS: "conj.", ZH: "当……时；然而"},
	"before":  {EN: "before", POS: "prep.", ZH: "在……之前"},
	"after":   {EN: "after", POS: "prep.", ZH: "在……之后"},
	"about":   {EN: "about", POS: "prep.", ZH: "关于；大约"},
	"of":      {EN: "of", POS: "prep.", ZH: "……的"},
	"to":      {EN: "to", POS: "prep.", ZH: "到；向；去"},
	"for":     {EN: "for", POS: "prep.", ZH: "为了；给"},
	"with":    {EN: "with", POS: "prep.", ZH: "和……一起；带有"},
	"without": {EN: "without", POS: "prep.", ZH: "没有"},
	"from":    {EN: "from", POS: "prep.", ZH: "从"},
	"by":      {EN: "by", POS: "prep.", ZH: "通过；在……旁边"},
	"at":      {EN: "at", POS: "prep.", ZH: "在（某处或某时）"},
	"in":      {EN: "in", POS: "prep.", ZH: "在……里"},
	"on":      {EN: "on", POS: "prep.", ZH: "在……上"},
	"into":    {EN: "into", POS: "prep.", ZH: "进入"},
	"over":    {EN: "over", POS: "prep.", ZH: "在……上方；超过"},
	"under":   {EN: "under", POS: "prep.", ZH: "在……下面"},
	"through": {EN: "through", POS: "prep.", ZH: "穿过"},
	"between": {EN: "between", POS: "prep.", ZH: "在……之间"},
	"up":      {EN: "up", POS: "adv.", ZH: "向上"},
	"down":    {EN: "down", POS: "adv.", ZH: "向下"},
	"out":     {EN: "out", POS: "adv.", ZH: "向外"},
	"off":     {EN: "off", POS: "adv.", ZH: "离开；关闭"},
	"back":    {EN: "back", POS: "adv.", ZH: "回来；向后"},
	"away":    {EN: "away", POS: "adv.", ZH: "离开；远离"},
	"home":    {EN: "home", POS: "n.", ZH: "家"},
	"one":     {EN: "one", POS: "num.", ZH: "一；一个"},
	"two":     {EN: "two", POS: "num.", ZH: "二；两个"},
	"first":   {EN: "first", POS: "adj.", ZH: "第一的"},
	"last":    {EN: "last", POS: "adj.", ZH: "最后的；上一个"},
	"new":     {EN: "new", POS: "adj.", ZH: "新的"},
	"old":     {EN: "old", POS: "adj.", ZH: "旧的；年老的"},
	"same":    {EN: "same", POS: "adj.", ZH: "相同的"},
	"other":   {EN: "other", POS: "adj.", ZH: "其他的"},
	"each":    {EN: "each", POS: "det.", ZH: "每个"},
	"every":   {EN: "every", POS: "det.", ZH: "每个"},
	"some":    {EN: "some", POS: "det.", ZH: "一些"},
	"any":     {EN: "any", POS: "det.", ZH: "任何"},
	"all":     {EN: "all", POS: "det.", ZH: "所有"},
	"more":    {EN: "more", POS: "adj.", ZH: "更多的"},
	"most":    {EN: "most", POS: "adj.", ZH: "最多的"},
	"people":  {EN: "people", POS: "n.", ZH: "人们"},
	"thing":   {EN: "thing", POS: "n.", ZH: "东西；事情"},
	"time":    {EN: "time", POS: "n.", ZH: "时间；次数"},
	"day":     {EN: "day", POS: "n.", ZH: "天；白天"},
	"way":     {EN: "way", POS: "n.", ZH: "方法；路"},
	"work":    {EN: "work", POS: "v.", ZH: "工作；起作用"},
	"want":    {EN: "want", POS: "v.", ZH: "想要"},
	"need":    {EN: "need", POS: "v.", ZH: "需要"},
	"like":    {EN: "like", POS: "v.", ZH: "喜欢；像"},
	"look":    {EN: "look", POS: "v.", ZH: "看；看起来"},
	"help":    {EN: "help", POS: "v.", ZH: "帮助"},
	"turn":    {EN: "turn", POS: "v.", ZH: "转动；变成"},
	"start":   {EN: "start", POS: "v.", ZH: "开始"},
	"stop":    {EN: "stop", POS: "v.", ZH: "停止"},
	"try":     {EN: "try", POS: "v.", ZH: "尝试"},
	"use":     {EN: "use", POS: "v.", ZH: "使用"},
	"ask":     {EN: "ask", POS: "v.", ZH: "问；请求"},
	"play":    {EN: "play", POS: "v.", ZH: "玩；演奏"},
	"read":    {EN: "read", POS: "v.", ZH: "读"},
	"walk":    {EN: "walk", POS: "v.", ZH: "走"},
	"call":    {EN: "call", POS: "v.", ZH: "打电话；称呼"},
	"wait":    {EN: "wait", POS: "v.", ZH: "等待"},
	"live":    {EN: "live", POS: "v.", ZH: "居住；生活"},
	"open":    {EN: "open", POS: "v.", ZH: "打开"},
	"close":   {EN: "close", POS: "v.", ZH: "关闭"},
	"love":    {EN: "love", POS: "v.", ZH: "爱"},
	"mind":    {EN: "mind", POS: "n.", ZH: "头脑；介意"},
	"world":   {EN: "world", POS: "n.", ZH: "世界"},
	"school":  {EN: "school", POS: "n.", ZH: "学校"},
	"family":  {EN: "family", POS: "n.", ZH: "家庭"},
	"friend":  {EN: "friend", POS: "n.", ZH: "朋友"},
	"water":   {EN: "water", POS: "n.", ZH: "水"},
	"food":    {EN: "food", POS: "n.", ZH: "食物"},
	"book":    {EN: "book", POS: "n.", ZH: "书"},
	"year":    {EN: "year", POS: "n.", ZH: "年"},
	"week":    {EN: "week", POS: "n.", ZH: "星期；周"},
	"morning": {EN: "morning", POS: "n.", ZH: "早晨"},
	"night":   {EN: "night", POS: "n.", ZH: "夜晚"},
}

// extraWords are the words a reader is likely to point at that no word book
// on the shelf happens to list: the everyday derivatives and the plainer
// nouns a story uses. The shelf's own entry always wins, so an extra here is
// only a floor under a lookup, never a replacement for a taught word.
var extraWords = map[string]Word{
	"investigation":  {EN: "investigation", POS: "n.", ZH: "调查；研究"},
	"allegation":     {EN: "allegation", POS: "n.", ZH: "指控；说法"},
	"liar":           {EN: "liar", POS: "n.", ZH: "说谎的人"},
	"flattery":       {EN: "flattery", POS: "n.", ZH: "奉承；恭维话"},
	"elegance":       {EN: "elegance", POS: "n.", ZH: "优雅；简洁"},
	"presidential":   {EN: "presidential", POS: "adj.", ZH: "总统的；总统选举的"},
	"unemployed":     {EN: "unemployed", POS: "adj.", ZH: "失业的；没有工作的"},
	"voter":          {EN: "voter", POS: "n.", ZH: "选民；投票人"},
	"opposition":     {EN: "opposition", POS: "n.", ZH: "反对；对立面"},
	"closure":        {EN: "closure", POS: "n.", ZH: "关闭；结束"},
	"insecurity":     {EN: "insecurity", POS: "n.", ZH: "不安全感；不安全"},
	"greed":          {EN: "greed", POS: "n.", ZH: "贪婪"},
	"campaigner":     {EN: "campaigner", POS: "n.", ZH: "运动参与者；活动家"},
	"injustice":      {EN: "injustice", POS: "n.", ZH: "不公正；非正义"},
	"supporter":      {EN: "supporter", POS: "n.", ZH: "支持者；拥护者"},
	"acceleration":   {EN: "acceleration", POS: "n.", ZH: "加速；加速度"},
	"gunman":         {EN: "gunman", POS: "n.", ZH: "持枪歹徒"},
	"cardboard":      {EN: "cardboard", POS: "n.", ZH: "硬纸板"},
	"vegetarianism":  {EN: "vegetarianism", POS: "n.", ZH: "素食主义"},
	"personify":      {EN: "personify", POS: "v.", ZH: "把……拟人化；是……的化身"},
	"algorithm":      {EN: "algorithm", POS: "n.", ZH: "算法"},
	"functional":     {EN: "functional", POS: "adj.", ZH: "功能的；实用的"},
	"baleful":        {EN: "baleful", POS: "adj.", ZH: "恶意的；有害的"},
	"hermit":         {EN: "hermit", POS: "n.", ZH: "隐士"},
	"saliva":         {EN: "saliva", POS: "n.", ZH: "唾液"},
	"disobedience":   {EN: "disobedience", POS: "n.", ZH: "不服从；违抗"},
	"undemocratic":   {EN: "undemocratic", POS: "adj.", ZH: "不民主的"},
	"honeycomb":      {EN: "honeycomb", POS: "n.", ZH: "蜂巢；蜂窝"},
	"oceanic":        {EN: "oceanic", POS: "adj.", ZH: "海洋的"},
	"duly":           {EN: "duly", POS: "adv.", ZH: "按时地；适当地"},
	"speedy":         {EN: "speedy", POS: "adj.", ZH: "快速的"},
	"lifesaver":      {EN: "lifesaver", POS: "n.", ZH: "救星；救命的东西"},
	"taint":          {EN: "taint", POS: "v.", ZH: "玷污；使腐坏"},
	"tulip":          {EN: "tulip", POS: "n.", ZH: "郁金香"},
	"moonlight":      {EN: "moonlight", POS: "n.", ZH: "月光"},
	"tidings":        {EN: "tidings", POS: "n.", ZH: "消息；音信"},
	"uninhabited":    {EN: "uninhabited", POS: "adj.", ZH: "无人居住的"},
	"evolutionary":   {EN: "evolutionary", POS: "adj.", ZH: "进化的；演变的"},
	"paternalist":    {EN: "paternalist", POS: "adj.", ZH: "家长式的"},
	"scientifically": {EN: "scientifically", POS: "adv.", ZH: "科学地"},
	"bearish":        {EN: "bearish", POS: "adj.", ZH: "看跌的；悲观的"},
	"colourful":      {EN: "colourful", POS: "adj.", ZH: "色彩丰富的；生动的"},
	"diabetic":       {EN: "diabetic", POS: "n.", ZH: "糖尿病患者"},
	"gush":           {EN: "gush", POS: "v.", ZH: "涌出；滔滔不绝地说"},
	"impregnate":     {EN: "impregnate", POS: "v.", ZH: "使怀孕；使浸透"},
	"concretion":     {EN: "concretion", POS: "n.", ZH: "凝结物；具体化"},
	"tryptophan":     {EN: "tryptophan", POS: "n.", ZH: "色氨酸"},
	"mid-life":       {EN: "mid-life", POS: "n.", ZH: "中年"},
	"low-income":     {EN: "low-income", POS: "adj.", ZH: "低收入的"},
	"soft-spoken":    {EN: "soft-spoken", POS: "adj.", ZH: "说话温柔的"},
	"epoch-making":   {EN: "epoch-making", POS: "adj.", ZH: "划时代的"},
	"dig":            {EN: "dig", POS: "v.", ZH: "挖；掘"},
}

// phrases are the everyday combinations a word-by-word reading misses. Each
// one is a single thing to look up, which is the difference between knowing
// "look" and knowing "look after".
var phrases = map[string]Word{
	"look after":       {EN: "look after", POS: "短语", ZH: "照顾；照料"},
	"look for":         {EN: "look for", POS: "短语", ZH: "寻找"},
	"look forward to":  {EN: "look forward to", POS: "短语", ZH: "期待"},
	"look into":        {EN: "look into", POS: "短语", ZH: "调查"},
	"look up":          {EN: "look up", POS: "短语", ZH: "查阅；抬头看"},
	"look out":         {EN: "look out", POS: "短语", ZH: "小心；留意"},
	"give up":          {EN: "give up", POS: "短语", ZH: "放弃"},
	"give in":          {EN: "give in", POS: "短语", ZH: "让步；屈服"},
	"give away":        {EN: "give away", POS: "短语", ZH: "赠送；泄露"},
	"take care of":     {EN: "take care of", POS: "短语", ZH: "照顾；处理"},
	"take part in":     {EN: "take part in", POS: "短语", ZH: "参加"},
	"take place":       {EN: "take place", POS: "短语", ZH: "发生；举行"},
	"take off":         {EN: "take off", POS: "短语", ZH: "起飞；脱下"},
	"take over":        {EN: "take over", POS: "短语", ZH: "接管"},
	"take up":          {EN: "take up", POS: "短语", ZH: "开始从事；占用"},
	"pick up":          {EN: "pick up", POS: "短语", ZH: "捡起；接人"},
	"put on":           {EN: "put on", POS: "短语", ZH: "穿上；上演"},
	"put off":          {EN: "put off", POS: "短语", ZH: "推迟"},
	"put up with":      {EN: "put up with", POS: "短语", ZH: "忍受"},
	"turn on":          {EN: "turn on", POS: "短语", ZH: "打开（电器）"},
	"turn off":         {EN: "turn off", POS: "短语", ZH: "关掉（电器）"},
	"turn up":          {EN: "turn up", POS: "短语", ZH: "出现；调高"},
	"turn down":        {EN: "turn down", POS: "短语", ZH: "拒绝；调低"},
	"get up":           {EN: "get up", POS: "短语", ZH: "起床"},
	"get along":        {EN: "get along", POS: "短语", ZH: "相处"},
	"get rid of":       {EN: "get rid of", POS: "短语", ZH: "摆脱；去掉"},
	"come true":        {EN: "come true", POS: "短语", ZH: "实现"},
	"come up with":     {EN: "come up with", POS: "短语", ZH: "想出"},
	"come across":      {EN: "come across", POS: "短语", ZH: "偶然遇到"},
	"carry out":        {EN: "carry out", POS: "短语", ZH: "执行；实施"},
	"carry on":         {EN: "carry on", POS: "短语", ZH: "继续"},
	"break down":       {EN: "break down", POS: "短语", ZH: "出故障；崩溃"},
	"break out":        {EN: "break out", POS: "短语", ZH: "爆发"},
	"bring up":         {EN: "bring up", POS: "短语", ZH: "抚养；提出"},
	"call off":         {EN: "call off", POS: "短语", ZH: "取消"},
	"deal with":        {EN: "deal with", POS: "短语", ZH: "处理；应付"},
	"depend on":        {EN: "depend on", POS: "短语", ZH: "依靠；取决于"},
	"figure out":       {EN: "figure out", POS: "短语", ZH: "弄明白"},
	"find out":         {EN: "find out", POS: "短语", ZH: "查明"},
	"focus on":         {EN: "focus on", POS: "短语", ZH: "专注于"},
	"go on":            {EN: "go on", POS: "短语", ZH: "继续"},
	"grow up":          {EN: "grow up", POS: "短语", ZH: "长大"},
	"hand in":          {EN: "hand in", POS: "短语", ZH: "上交"},
	"hold on":          {EN: "hold on", POS: "短语", ZH: "等一下；坚持"},
	"keep on":          {EN: "keep on", POS: "短语", ZH: "继续"},
	"make sure":        {EN: "make sure", POS: "短语", ZH: "确保"},
	"make up":          {EN: "make up", POS: "短语", ZH: "编造；组成；化妆"},
	"pay attention to": {EN: "pay attention to", POS: "短语", ZH: "注意"},
	"point out":        {EN: "point out", POS: "短语", ZH: "指出"},
	"run out of":       {EN: "run out of", POS: "短语", ZH: "用完"},
	"set up":           {EN: "set up", POS: "短语", ZH: "建立；安排"},
	"show up":          {EN: "show up", POS: "短语", ZH: "出现"},
	"stand out":        {EN: "stand out", POS: "短语", ZH: "突出"},
	"stay up":          {EN: "stay up", POS: "短语", ZH: "熬夜"},
	"think about":      {EN: "think about", POS: "短语", ZH: "考虑"},
	"think of":         {EN: "think of", POS: "短语", ZH: "想起；想到"},
	"work out":         {EN: "work out", POS: "短语", ZH: "解决；锻炼"},
	"wake up":          {EN: "wake up", POS: "短语", ZH: "醒来"},
	"in fact":          {EN: "in fact", POS: "短语", ZH: "事实上"},
	"in the end":       {EN: "in the end", POS: "短语", ZH: "最后"},
	"at least":         {EN: "at least", POS: "短语", ZH: "至少"},
	"at first":         {EN: "at first", POS: "短语", ZH: "起初"},
	"at once":          {EN: "at once", POS: "短语", ZH: "立刻"},
	"as well as":       {EN: "as well as", POS: "短语", ZH: "以及"},
	"of course":        {EN: "of course", POS: "短语", ZH: "当然"},
	"a lot of":         {EN: "a lot of", POS: "短语", ZH: "许多"},
	"on time":          {EN: "on time", POS: "短语", ZH: "准时"},
	"in time":          {EN: "in time", POS: "短语", ZH: "及时"},
	"by the way":       {EN: "by the way", POS: "短语", ZH: "顺便说"},
	"for example":      {EN: "for example", POS: "短语", ZH: "例如"},
	"so far":           {EN: "so far", POS: "短语", ZH: "到目前为止"},
	"once again":       {EN: "once again", POS: "短语", ZH: "再一次"},
	"right now":        {EN: "right now", POS: "短语", ZH: "现在"},
	"each other":       {EN: "each other", POS: "短语", ZH: "彼此"},
	"more and more":    {EN: "more and more", POS: "短语", ZH: "越来越"},
	"as soon as":       {EN: "as soon as", POS: "短语", ZH: "一……就"},
	"such as":          {EN: "such as", POS: "短语", ZH: "例如"},
	"because of":       {EN: "because of", POS: "短语", ZH: "因为"},
	"instead of":       {EN: "instead of", POS: "短语", ZH: "代替；而不是"},
	"according to":     {EN: "according to", POS: "短语", ZH: "根据"},
	"in order to":      {EN: "in order to", POS: "短语", ZH: "为了"},
	"as a result":      {EN: "as a result", POS: "短语", ZH: "结果"},
	"no longer":        {EN: "no longer", POS: "短语", ZH: "不再"},
	"not only":         {EN: "not only", POS: "短语", ZH: "不仅"},
	"rather than":      {EN: "rather than", POS: "短语", ZH: "而不是"},
	"thanks to":        {EN: "thanks to", POS: "短语", ZH: "多亏"},
	"up to":            {EN: "up to", POS: "短语", ZH: "多达；取决于"},
	"all over":         {EN: "all over", POS: "短语", ZH: "到处；结束"},
	"over and over":    {EN: "over and over", POS: "短语", ZH: "一遍又一遍"},
	"one another":      {EN: "one another", POS: "短语", ZH: "彼此"},
	"in common":        {EN: "in common", POS: "短语", ZH: "共同"},
	"on purpose":       {EN: "on purpose", POS: "短语", ZH: "故意"},
	"in advance":       {EN: "in advance", POS: "短语", ZH: "提前"},
	"by accident":      {EN: "by accident", POS: "短语", ZH: "偶然"},
	"in public":        {EN: "in public", POS: "短语", ZH: "公开地"},
	"for free":         {EN: "for free", POS: "短语", ZH: "免费"},
	"at home":          {EN: "at home", POS: "短语", ZH: "在家"},
	"on foot":          {EN: "on foot", POS: "短语", ZH: "步行"},
}

// enScore ranks a headword against a typed spelling.
func enScore(en, q string) (int, bool) {
	switch {
	case en == q:
		return 0, true
	case strings.HasPrefix(en, q):
		return 1, true
	case strings.Contains(en, q):
		return 2, true
	}
	return 0, false
}

// zhScore ranks a meaning against a typed Chinese query. A word whose first
// sense is the query is the best answer; one that only mentions it later is
// still worth showing.
func zhScore(zh, q string) (int, bool) {
	if !strings.Contains(zh, q) {
		return 0, false
	}
	if strings.HasPrefix(zh, q) {
		return 0, true
	}
	for _, part := range strings.FieldsFunc(zh, func(r rune) bool {
		return strings.ContainsRune("；;，,、/／", r)
	}) {
		if strings.TrimSpace(part) == q {
			return 1, true
		}
	}
	return 2, true
}

// hasHan reports whether a query is Chinese, which decides which side of the
// dictionary it is searched from.
func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
