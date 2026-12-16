package domain

import (
	"strings"
	"unicode"
)

// WordForm is one inflected form of a single word: its name and spelling.
type WordForm struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// WordGrammar is the word-level grammar card for a single-word lookup: its
// part of speech, its inflected forms and a usage rule to remember.
type WordGrammar struct {
	Word    string     `json:"word"`
	Base    string     `json:"base,omitempty"`
	POS     string     `json:"pos"`
	POSName string     `json:"pos_name"`
	Forms   []WordForm `json:"forms,omitempty"`
	Tip     string     `json:"tip"`
}

func gDictPosKeys(pos string) []string {
	s := strings.ToLower(strings.TrimSpace(pos))
	if s == "" {
		return nil
	}
	repl := strings.NewReplacer("&", " ", ",", " ", "/", " ", ";", " ", "，", " ", "；", " ", "|", " ")
	s = repl.Replace(s)
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, tok := range strings.Fields(s) {
		tok = strings.Trim(tok, ".")
		switch tok {
		case "n", "noun", "名词":
			add("noun")
		case "v", "vt", "vi", "verb", "动词":
			add("verb")
		case "adj", "a", "adjective", "形容词":
			add("adj")
		case "adv", "ad", "adverb", "副词":
			add("adv")
		case "prep", "preposition", "介词":
			add("prep")
		case "conj", "conjunction", "连词":
			add("conj")
		case "pron", "pronoun", "代词":
			add("pron")
		case "num", "number", "数词":
			add("num")
		case "art", "article", "冠词":
			add("art")
		case "int", "interj", "感叹词":
			add("int")
		case "aux", "auxiliary", "助动词":
			add("aux")
		case "modal", "情态动词":
			add("modal")
		case "det", "determiner", "限定词":
			add("det")
		default:
			switch {
			case strings.HasPrefix(tok, "pron"):
				add("pron")
			case strings.HasPrefix(tok, "prep"):
				add("prep")
			case strings.HasPrefix(tok, "conj"):
				add("conj")
			case strings.HasPrefix(tok, "adj"):
				add("adj")
			case strings.HasPrefix(tok, "adv"):
				add("adv")
			case strings.HasPrefix(tok, "interj") || strings.HasPrefix(tok, "int"):
				add("int")
			case strings.HasPrefix(tok, "num"):
				add("num")
			case strings.HasPrefix(tok, "art"):
				add("art")
			case strings.HasPrefix(tok, "aux"):
				add("aux")
			case strings.HasPrefix(tok, "modal"):
				add("modal")
			case strings.HasPrefix(tok, "det"):
				add("det")
			case strings.HasPrefix(tok, "vt") || strings.HasPrefix(tok, "vi") || strings.HasPrefix(tok, "v"):
				add("verb")
			case strings.HasPrefix(tok, "n"):
				add("noun")
			}
		}
	}
	return keys
}

func gPosName(key string) string {
	switch key {
	case "noun":
		return "名词 n."
	case "verb":
		return "动词 v."
	case "adj":
		return "形容词 adj."
	case "adv":
		return "副词 adv."
	case "prep":
		return "介词 prep."
	case "conj":
		return "连词 conj."
	case "pron":
		return "代词 pron."
	case "num":
		return "数词 num."
	case "art":
		return "冠词 art."
	case "int":
		return "感叹词 int."
	case "aux":
		return "助动词 aux."
	case "modal":
		return "情态动词 modal"
	case "det":
		return "限定词 det."
	}
	return key
}

func gPosTip(key string) string {
	switch key {
	case "noun":
		return "名词：可数名词可用 a/an 修饰、有复数；不可数名词没有复数，用 much/some 修饰。"
	case "verb":
		return "动词：注意时态变化——三单加 -s，过去式/过去分词，现在分词 -ing；情态动词后接动词原形。"
	case "adj":
		return "形容词：修饰名词放在名词前；放在系动词（be/look/feel…）后作表语。"
	case "adv":
		return "副词：修饰动词、形容词或整个句子；多由形容词加 -ly 构成。"
	case "prep":
		return "介词：后面接名词、代词宾格或动名词（doing），构成介词短语。"
	case "conj":
		return "连词：连接单词、短语或句子；because/if/when 等后面跟从句。"
	case "pron":
		return "代词：作主语用主格（I/he/she），作宾语用宾格（me/him/her），my/your 等作定语。"
	case "num":
		return "数词：修饰可数名词复数（two books）；序数词前常加 the。"
	case "art":
		return "冠词：a/an 用于泛指单数可数名词（元音音素前用 an），the 用于特指。"
	case "int":
		return "感叹词：独立表达情绪，如 oh/hello/wow，不充当句子成分。"
	case "modal":
		return "情态动词：后接动词原形，没有人称变化（can/will/must…）。"
	case "aux":
		return "助动词：do/have/be 用来构成疑问、否定、时态和被动语态。"
	case "det":
		return "限定词：放在名词前限定范围（this/that/my/some/every…）。"
	}
	return "结合它所在的句子判断词性和用法。"
}

func gInferWordPos(low string) string {
	switch {
	case gModal[low]:
		return "modal"
	case gBe[low] || gHave[low] || gDo[low]:
		return "aux"
	case gDet[low] && low != "no":
		return "det"
	case gPrep[low]:
		return "prep"
	case gConj[low] && low != "that":
		return "conj"
	case gSubjPron[low] || gObjPron[low] || gWh[low]:
		return "pron"
	case gAdv[low] || gNeg[low]:
		return "adv"
	case gAdjBase(low):
		return "adj"
	case gVerbish(low):
		return "verb"
	case strings.HasSuffix(low, "ly") && len(low) > 4:
		return "adv"
	case low != "" && low[0] >= '0' && low[0] <= '9':
		return "num"
	}
	return "noun"
}

func gVowel(b byte) bool {
	switch b {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}

func gCons(b byte) bool {
	return b >= 'a' && b <= 'z' && !gVowel(b)
}

func gVowelGroups(low string) int {
	n := 0
	prev := false
	for i := 0; i < len(low); i++ {
		v := gVowel(low[i])
		if v && !prev {
			n++
		}
		prev = v
	}
	return n
}

func gShouldDouble(low string) bool {
	if gDoubleEnd[low] {
		return true
	}
	if len(low) == 3 && gCons(low[0]) && gVowel(low[1]) && gCons(low[2]) && low[2] != 'w' && low[2] != 'x' && low[2] != 'y' {
		return true
	}
	return false
}

func gMatchCase(orig, word string) string {
	if word == "" {
		return word
	}
	r := []rune(orig)
	if len(r) > 0 && unicode.IsUpper(r[0]) {
		w := []rune(word)
		w[0] = unicode.ToUpper(w[0])
		return string(w)
	}
	return word
}

func gThirdForm(w string) string {
	low := strings.ToLower(w)
	switch low {
	case "be":
		return gMatchCase(w, "is")
	case "have":
		return gMatchCase(w, "has")
	case "do":
		return gMatchCase(w, "does")
	case "go":
		return gMatchCase(w, "goes")
	}
	if strings.HasSuffix(low, "y") && len(low) > 1 && !gVowel(low[len(low)-2]) {
		return w[:len(w)-1] + "ies"
	}
	if strings.HasSuffix(low, "s") || strings.HasSuffix(low, "x") || strings.HasSuffix(low, "z") ||
		strings.HasSuffix(low, "ch") || strings.HasSuffix(low, "sh") || strings.HasSuffix(low, "o") {
		return w + "es"
	}
	return w + "s"
}

func gIngForm(w string) string {
	low := strings.ToLower(w)
	switch low {
	case "be":
		return gMatchCase(w, "being")
	case "see":
		return gMatchCase(w, "seeing")
	case "agree":
		return gMatchCase(w, "agreeing")
	case "free":
		return gMatchCase(w, "freeing")
	case "dye":
		return gMatchCase(w, "dyeing")
	case "singe":
		return gMatchCase(w, "singeing")
	}
	if strings.HasSuffix(low, "ie") && len(low) > 2 && !strings.HasSuffix(low, "eie") {
		return w[:len(w)-2] + "ying"
	}
	if strings.HasSuffix(low, "e") && len(low) > 2 &&
		!strings.HasSuffix(low, "ee") && !strings.HasSuffix(low, "ye") && !strings.HasSuffix(low, "oe") {
		return w[:len(w)-1] + "ing"
	}
	if gShouldDouble(low) {
		c := string(low[len(low)-1])
		return w + c + "ing"
	}
	return w + "ing"
}

func gPastForms(w string) (past, pp string) {
	low := strings.ToLower(w)
	if f, ok := gIrregular[low]; ok {
		return gMatchCase(w, f[0]), gMatchCase(w, f[1])
	}
	if strings.HasSuffix(low, "e") {
		return w + "d", w + "d"
	}
	if strings.HasSuffix(low, "y") && len(low) > 1 && !gVowel(low[len(low)-2]) {
		return w[:len(w)-1] + "ied", w[:len(w)-1] + "ied"
	}
	if gShouldDouble(low) {
		c := string(low[len(low)-1])
		return w + c + "ed", w + c + "ed"
	}
	return w + "ed", w + "ed"
}

func gPluralForm(w string) string {
	low := strings.ToLower(w)
	if p, ok := gIrrNouns[low]; ok {
		return gMatchCase(w, p)
	}
	switch {
	case strings.HasSuffix(low, "s"), strings.HasSuffix(low, "x"), strings.HasSuffix(low, "z"),
		strings.HasSuffix(low, "ch"), strings.HasSuffix(low, "sh"):
		return w + "es"
	case strings.HasSuffix(low, "y") && len(low) > 1 && !gVowel(low[len(low)-2]):
		return w[:len(w)-1] + "ies"
	case strings.HasSuffix(low, "fe") && len(low) > 2 && !gFNoV[low]:
		return w[:len(w)-2] + "ves"
	case strings.HasSuffix(low, "f") && len(low) > 1 && !gFNoV[low]:
		return w[:len(w)-1] + "ves"
	case strings.HasSuffix(low, "o") && gOtoEs[low]:
		return w + "es"
	}
	return w + "s"
}

func gPluralBaseLookup(low string) (string, bool) {
	for base, plural := range gIrrNouns {
		if plural == low && base != low {
			return base, true
		}
	}
	return low, false
}

func gCompareBase(low string) (string, bool) {
	if b, ok := gIrregularAdj[low]; ok {
		return b, true
	}
	if gAdj[low] || !gAdjBase(low) {
		return low, false
	}
	for _, suf := range []struct{ s, r string }{
		{"iest", "y"}, {"ier", "y"}, {"est", ""}, {"st", ""}, {"er", ""}, {"r", ""},
	} {
		if !strings.HasSuffix(low, suf.s) || len(low) <= len(suf.s)+1 {
			continue
		}
		stem := low[:len(low)-len(suf.s)]
		cands := []string{stem, stem + suf.r, stem + "e"}
		if suf.r == "y" {
			cands = append(cands, stem+"y")
		}
		for _, c := range cands {
			if c != "" && gAdj[c] {
				return c, true
			}
		}
		if len(stem) > 1 && stem[len(stem)-1] == stem[len(stem)-2] && gAdj[stem[:len(stem)-1]] {
			return stem[:len(stem)-1], true
		}
		if strings.HasSuffix(stem, "i") && gAdj[stem[:len(stem)-1]+"y"] {
			return stem[:len(stem)-1] + "y", true
		}
	}
	return low, false
}

func gCompareForms(w string) (comp, sup string) {
	low := strings.ToLower(w)
	switch low {
	case "good", "well":
		return "better", "best"
	case "bad", "badly", "ill":
		return "worse", "worst"
	case "many", "much":
		return "more", "most"
	case "little":
		return "less", "least"
	case "far":
		return "farther / further", "farthest / furthest"
	case "old":
		return "older / elder", "oldest / eldest"
	case "late":
		return "later / latter", "latest / last"
	case "early":
		return "earlier", "earliest"
	}
	if strings.HasSuffix(low, "ly") && len(low) > 4 {
		return "more " + w, "most " + w
	}
	if len(low) >= 7 || gVowelGroups(low) >= 4 {
		if !(strings.HasSuffix(low, "y") || strings.HasSuffix(low, "er") || strings.HasSuffix(low, "le") || strings.HasSuffix(low, "ow")) {
			return "more " + w, "most " + w
		}
	}
	if strings.HasSuffix(low, "y") && len(low) > 1 && !gVowel(low[len(low)-2]) {
		return w[:len(w)-1] + "ier", w[:len(w)-1] + "iest"
	}
	if strings.HasSuffix(low, "e") && len(low) > 1 {
		return w + "r", w + "st"
	}
	if gShouldDouble(low) {
		c := string(low[len(low)-1])
		return w + c + "er", w + c + "est"
	}
	return w + "er", w + "est"
}

// AnalyzeWord builds the word-level grammar card: part of speech, inflected
// forms and a short usage rule. pos is the dictionary's part-of-speech tag;
// when it is empty the part of speech is inferred from the word itself.
func AnalyzeWord(word, pos string) (WordGrammar, bool) {
	w := strings.TrimSpace(word)
	if w == "" || strings.ContainsAny(w, " \t\n") {
		return WordGrammar{}, false
	}
	low := strings.ToLower(w)
	keys := gDictPosKeys(pos)
	if len(keys) == 0 {
		keys = []string{gInferWordPos(low)}
	}
	var names []string
	for _, k := range keys {
		names = append(names, gPosName(k))
	}
	primary := keys[0]
	wg := WordGrammar{
		Word:    w,
		POS:     strings.Join(keys, " "),
		POSName: strings.Join(names, " / "),
	}
	switch primary {
	case "verb":
		base := low
		if !gVerbBase[base] && !gBe[base] && !gHave[base] && !gDo[base] {
			if b, ok := gIrrBase[low]; ok {
				base = b
			} else if b, ok := gIngBase(low); ok {
				base = b
			} else if b, ok := gPastBase(low); ok {
				base = b
			} else if b, ok := gThirdBase(low); ok {
				base = b
			}
		}
		baseW := gMatchCase(w, base)
		if base != low {
			wg.Base = baseW
			wg.Forms = append(wg.Forms, WordForm{Name: "原形", Text: baseW})
		}
		past, pp := gPastForms(baseW)
		wg.Forms = append(wg.Forms,
			WordForm{Name: "第三人称单数", Text: gThirdForm(baseW)},
			WordForm{Name: "现在分词", Text: gIngForm(baseW)},
			WordForm{Name: "过去式", Text: past},
			WordForm{Name: "过去分词", Text: pp},
		)
		wg.Tip = gPosTip("verb")
	case "noun":
		base := low
		if b, ok := gPluralBaseLookup(low); ok && b != low {
			base = b
		}
		baseW := gMatchCase(w, base)
		if base != low {
			wg.Base = baseW
			wg.Forms = append(wg.Forms, WordForm{Name: "单数", Text: baseW})
		}
		wg.Forms = append(wg.Forms, WordForm{Name: "复数", Text: gPluralForm(baseW)})
		wg.Tip = gPosTip("noun")
	case "adj", "adv":
		base := low
		if b, ok := gCompareBase(low); ok && b != low {
			base = b
		}
		baseW := gMatchCase(w, base)
		if base != low {
			wg.Base = baseW
			wg.Forms = append(wg.Forms, WordForm{Name: "原级", Text: baseW})
		}
		comp, sup := gCompareForms(baseW)
		wg.Forms = append(wg.Forms,
			WordForm{Name: "比较级", Text: comp},
			WordForm{Name: "最高级", Text: sup},
		)
		wg.Tip = gPosTip(primary)
	default:
		wg.Tip = gPosTip(primary)
	}
	return wg, true
}
