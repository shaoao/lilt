package domain

import (
	"strings"
	"unicode"
)

// A light, offline English grammar reader for the lookup window.
//
// It is not a linguistic parser meant to be right about every sentence: it
// finds the clause's backbone — subject, verb, object or complement, and the
// phrases around them — with a lexicon of function words, a short verb list
// and a few suffix rules. That is enough to show a learner the shape of a
// line they just translated, which is what the grammar card under a sentence
// is for.

// GrammarToken is one word of a looked-up sentence with its role.
type GrammarToken struct {
	Text  string `json:"text"`
	Role  string `json:"role"`
	Group string `json:"group"`
	Note  string `json:"note,omitempty"`
}

// GrammarPart is one phrase of the sentence: its role and its words.
type GrammarPart struct {
	Label string `json:"label"`
	Text  string `json:"text"`
	Group string `json:"group"`
}

// GrammarAnalysis is the reading of one sentence.
type GrammarAnalysis struct {
	Kind    string         `json:"kind"`
	Pattern string         `json:"pattern"`
	Parts   []GrammarPart  `json:"parts"`
	Tokens  []GrammarToken `json:"tokens"`
}

// The colour groups a view maps onto its palette.
const (
	GramSubject    = "subject"
	GramVerb       = "verb"
	GramObject     = "object"
	GramComplement = "complement"
	GramAdverbial  = "adverbial"
	GramModifier   = "modifier"
	GramFunction   = "function"
)

type grammarPos uint8

const (
	gPosNoun grammarPos = iota
	gPosVerb
	gPosAux
	gPosModal
	gPosAdj
	gPosAdv
	gPosDet
	gPosPronSubj
	gPosPronObj
	gPosWh
	gPosPrep
	gPosConj
	gPosNumber
)

type grammarTok struct {
	text  string
	low   string
	pos   grammarPos
	role  string
	group string
	note  string
}

func gSet(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

var (
	gDet      = gSet("a an the this that these those my your his her its our their some any each every no another either neither much many few little all both such")
	gSubjPron = gSet("i you he she it we they there")
	gObjPron  = gSet("me you him her it us them")
	gBe       = gSet("am is are was were be been being")
	gHave     = gSet("have has had having")
	gDo       = gSet("do does did done doing")
	gModal    = gSet("will would shall should can could may might must ought")
	gWh       = gSet("who whom whose what which where when why how")
	gPrep     = gSet("in on at to for with of from by about into under over between among through during before after above below near around against without within across along behind beside beyond upon off out up down past per via")
	gConj     = gSet("and or but so because if when while although though since unless until whether whereas nor yet that")
	gAdv      = gSet("not never always often sometimes usually still already just only really very too quite almost also even ever again here there now then soon today tomorrow yesterday together perhaps maybe indeed instead however therefore forward back away together upstairs downstairs tonight")
	gLinking  = gSet("be seem become look feel sound taste smell grow turn appear remain stay get")
	gNeg      = gSet("not never no hardly scarcely neither nor")

	gVerbBase = gSet(`accept add agree allow answer appear apply arrive ask avoid become begin believe belong bring build buy call carry catch change chase check choose clean clear climb close collect come compare complete continue cook copy count cover create cut decide describe design develop die discover discuss draw drink drive drop eat enjoy enter expect explain fall feel fill find finish fix fly follow forget forgive get give go grow guess happen hear help hide hold hope hurry improve include increase introduce invite join jump keep kill know land last laugh lead learn leave let lie like listen live look lose love make manage matter mean meet mention mind miss move need notice offer open order own pass pay pick place plan play point practice prefer prepare present produce promise protect prove provide pull push put raise reach read realize receive recognize reduce remember repeat reply report require rest return review ride ring rise run save say search see seem sell send serve set settle share shine shoot shop shout show shut sing sit sleep smile solve speak spend stand start stay steal step stop study succeed suggest supply support suppose surprise take talk teach tell thank think throw touch travel treat try turn understand use visit wait wake walk want warn wash watch wear win wish wonder work worry write`)

	gAdj = gSet(`able afraid alive all alone angry bad beautiful best better big black blue boring brave bright broken brown busy careful certain cheap clean clear clever close closed cold comfortable common cool correct crazy crowded cute dangerous dark dead dear deep delicious different difficult dirty dry early Easy easy empty enough excellent excited exciting expensive fair famous far fast favorite fine fine flat free fresh friendly full funny good grand great green happy hard healthy heavy helpful high honest hot huge hungry important interesting kind large late lazy left light little long loud lovely low lucky main married modern natural near neat necessary nervous new nice noisy normal old open ordinary original other outdoor perfect pink plain pleasant poor popular possible pretty proud public purple quick quiet ready real recent red regular right round sad safe same scared serious short shy sick silent silly simple slow small smart soft solid sorry special strange strong stupid sudden sure sweet tall terrible thick thin thirsty tidy tiny tired true ugly unhappy useful warm weak wet white whole wide wild wonderful wrong yellow young youngest older oldest bigger biggest`)

	gIrregularPast = gSet(`went came got made took saw gave found felt kept left put said told spoke knew thought brought bought ran sat stood slept wore won lost paid met held wrote read heard understood forgot chose began became drank ate fell flew grew hid rode rose sang shot showed shut spoke stole swam threw woke wore broke built caught chose did drove fed fought forgot froze hung laid led lent lit meant sent shook shone shot sang sank stole struck swept taught tore threw understood wove wrote`)

	gIrregularAdj = map[string]string{
		"better": "good", "best": "good", "worse": "bad", "worst": "bad",
		"more": "many", "most": "many", "less": "little", "least": "little",
		"further": "far", "furthest": "far", "elder": "old", "eldest": "old",
		"larger": "large", "largest": "large",
	}
)

func gIsModal(low string) bool { return gModal[low] }
func gIsBe(low string) bool    { return gBe[low] }

// gAuxWord reports whether a word is an auxiliary or modal, with the role and
// group it should be tagged as when it serves as one.
func gAuxWord(low string) (grammarPos, string, string) {
	switch {
	case gModal[low]:
		return gPosModal, "情态动词", GramVerb
	case gBe[low]:
		return gPosAux, "助动词", GramVerb
	case gHave[low], gDo[low]:
		return gPosAux, "助动词", GramVerb
	}
	return gPosNoun, "", ""
}

func gPastBase(low string) (string, bool) {
	if gIrregularPast[low] {
		return low, true
	}
	if strings.HasSuffix(low, "ied") && len(low) > 4 {
		return low[:len(low)-3] + "y", true
	}
	if strings.HasSuffix(low, "ed") && len(low) > 3 {
		if gVerbBase[low[:len(low)-2]] {
			return low[:len(low)-2], true
		}
		if gVerbBase[low[:len(low)-1]] {
			return low[:len(low)-1], true
		}
		// Doubled consonant: stopped -> stop, planned -> plan.
		if len(low) > 4 && low[len(low)-3] == low[len(low)-4] {
			return low[:len(low)-3], true
		}
	}
	return "", false
}

func gIngBase(low string) (string, bool) {
	if !strings.HasSuffix(low, "ing") || len(low) <= 4 {
		return "", false
	}
	stem := low[:len(low)-3]
	if gVerbBase[stem] {
		return stem, true
	}
	if gVerbBase[stem+"e"] {
		return stem + "e", true
	}
	if len(stem) > 2 && stem[len(stem)-1] == stem[len(stem)-2] {
		if gVerbBase[stem[:len(stem)-1]] {
			return stem[:len(stem)-1], true
		}
	}
	return "", false
}

func gThirdBase(low string) (string, bool) {
	if !strings.HasSuffix(low, "s") || len(low) <= 2 {
		return "", false
	}
	if strings.HasSuffix(low, "ies") && len(low) > 3 {
		if gVerbBase[low[:len(low)-3]+"y"] {
			return low[:len(low)-3] + "y", true
		}
	}
	if strings.HasSuffix(low, "es") && len(low) > 3 {
		if gVerbBase[low[:len(low)-2]] {
			return low[:len(low)-2], true
		}
	}
	if gVerbBase[low[:len(low)-1]] {
		return low[:len(low)-1], true
	}
	return "", false
}

func gAdjBase(low string) bool {
	if gAdj[low] {
		return true
	}
	if b, ok := gIrregularAdj[low]; ok && gAdj[b] {
		return true
	}
	if strings.HasSuffix(low, "est") && len(low) > 4 {
		stem := low[:len(low)-3]
		if gAdj[stem] || gAdj[stem+"e"] {
			return true
		}
		if len(stem) > 1 && stem[len(stem)-1] == stem[len(stem)-2] && gAdj[stem[:len(stem)-1]] {
			return true
		}
		if strings.HasSuffix(stem, "i") && gAdj[stem[:len(stem)-1]+"y"] {
			return true
		}
	}
	if strings.HasSuffix(low, "er") && len(low) > 3 {
		stem := low[:len(low)-2]
		if gAdj[stem] || gAdj[stem+"e"] {
			return true
		}
		if len(stem) > 1 && stem[len(stem)-1] == stem[len(stem)-2] && gAdj[stem[:len(stem)-1]] {
			return true
		}
		if strings.HasSuffix(stem, "i") && gAdj[stem[:len(stem)-1]+"y"] {
			return true
		}
	}
	for _, suf := range []string{"ful", "less", "ous", "ive", "able", "ible", "ish"} {
		if strings.HasSuffix(low, suf) && len(low) > len(suf)+2 {
			return true
		}
	}
	return false
}

func gVerbish(low string) bool {
	if gVerbBase[low] || gLinking[low] {
		return true
	}
	if _, ok := gPastBase(low); ok {
		return true
	}
	if _, ok := gIngBase(low); ok {
		return true
	}
	if _, ok := gThirdBase(low); ok {
		return true
	}
	return false
}

func gClassify(low string, prev grammarPos, hasPrev bool) grammarPos {
	if low == "" {
		return gPosNoun
	}
	if low[0] >= '0' && low[0] <= '9' {
		return gPosNumber
	}
	if gWh[low] {
		return gPosWh
	}
	if gDet[low] {
		return gPosDet
	}
	if gConj[low] && low != "that" {
		return gPosConj
	}
	if low == "there" {
		if !hasPrev || prev == gPosAux || prev == gPosModal {
			return gPosPronSubj
		}
		return gPosAdv
	}
	if gSubjPron[low] {
		return gPosPronSubj
	}
	if gObjPron[low] {
		return gPosPronObj
	}
	if gPrep[low] {
		return gPosPrep
	}
	if _, role, _ := gAuxWord(low); role != "" {
		if gModal[low] {
			return gPosModal
		}
		return gPosAux
	}
	if gNeg[low] || gAdv[low] {
		return gPosAdv
	}
	if gAdjBase(low) {
		if gVerbish(low) && hasPrev {
			switch prev {
			case gPosDet, gPosAux, gPosModal, gPosAdj, gPosAdv:
				return gPosAdj
			}
		}
		if gVerbish(low) {
			return gPosVerb
		}
		return gPosAdj
	}
	if gVerbish(low) {
		return gPosVerb
	}
	if strings.HasSuffix(low, "ly") && len(low) > 4 {
		return gPosAdv
	}
	return gPosNoun
}

func gTokens(sentence string) []string {
	fields := strings.Fields(sentence)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		t := strings.TrimFunc(f, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '-'
		})
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func gJoin(toks []grammarTok, a, b int) string {
	if a < 0 {
		a = 0
	}
	if b > len(toks) {
		b = len(toks)
	}
	parts := make([]string, 0, max(0, b-a))
	for i := a; i < b; i++ {
		parts = append(parts, toks[i].text)
	}
	return strings.Join(parts, " ")
}

func gSetTok(toks []grammarTok, i int, role, group, note string) {
	if i < 0 || i >= len(toks) {
		return
	}
	toks[i].role, toks[i].group, toks[i].note = role, group, note
}

func gStartsNP(toks []grammarTok, i int) bool {
	if i < 0 || i >= len(toks) {
		return false
	}
	switch toks[i].pos {
	case gPosDet, gPosAdj, gPosNumber, gPosPronSubj, gPosPronObj, gPosNoun:
		return true
	}
	return false
}

// gScanNP walks a noun phrase starting at i and returns the index after it and
// the index of its head word.
func gScanNP(toks []grammarTok, i int) (end, head int) {
	n := len(toks)
	end, head = i, -1
	for end < n {
		t := toks[end]
		switch t.pos {
		case gPosDet, gPosAdj, gPosNumber:
			end++
		case gPosPronSubj, gPosPronObj:
			if head >= 0 {
				return end, head
			}
			head = end
			return end + 1, head
		case gPosNoun:
			head = end
			end++
			if end < n && toks[end].pos == gPosNoun {
				continue
			}
			return end, head
		default:
			return end, head
		}
	}
	return end, head
}

func gAssignNP(toks []grammarTok, start, end, head int, role, group, note string) {
	// A noun phrase whose head was not found is still tagged so the words
	// do not go uncoloured.
	if head < 0 {
		head = max(start, end-1)
	}
	for i := start; i < end; i++ {
		if i == head {
			gSetTok(toks, i, role, group, note)
		} else {
			n := ""
			if toks[i].pos == gPosDet {
				n = "限定词"
			}
			gSetTok(toks, i, "定语", GramModifier, n)
		}
	}
}

type grammarBuild struct {
	toks  []grammarTok
	parts []GrammarPart
}

func (b *grammarBuild) addPart(label, text, group string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	b.parts = append(b.parts, GrammarPart{Label: label, Text: text, Group: group})
}

func gPartialNegate(low string) bool {
	return strings.HasSuffix(low, "n't") || low == "cannot"
}

func gIsAdvOnly(t grammarTok) bool {
	return t.pos == gPosAdv && !gNeg[t.low] && !gPartialNegate(t.low)
}

// gParsePP reads a prepositional phrase at i into the part list and returns
// the index after it.
func (b *grammarBuild) gParsePP(i int) int {
	toks := b.toks
	n := len(toks)
	prep := toks[i].low
	gSetTok(toks, i, "介词", GramFunction, "")
	j := i + 1
	// to + verb is an infinitive, not a prepositional phrase.
	if prep == "to" && j < n && toks[j].pos == gPosVerb {
		gSetTok(toks, j, "不定式", GramAdverbial, "")
		k := j + 1
		if k < n && gStartsNP(toks, k) {
			end, head := gScanNP(toks, k)
			gAssignNP(toks, k, end, head, "宾语", GramObject, "不定式宾语")
			k = end
		}
		b.addPart("不定式", gJoin(toks, i, k), GramAdverbial)
		return k
	}
	if j < n && gStartsNP(toks, j) {
		end, head := gScanNP(toks, j)
		gAssignNP(toks, j, end, head, "状语", GramAdverbial, "介词宾语")
		b.addPart("状语", gJoin(toks, i, end), GramAdverbial)
		return end
	}
	if j < n && (toks[j].pos == gPosWh || toks[j].pos == gPosAdv) {
		gSetTok(toks, j, "状语", GramAdverbial, "介词宾语")
		b.addPart("状语", gJoin(toks, i, j+1), GramAdverbial)
		return j + 1
	}
	b.addPart("状语", toks[i].text, GramAdverbial)
	return j
}

// gPattern turns the parts into the compact "主 + 系 + 表" line.
func gPattern(parts []GrammarPart) string {
	short := func(label string) string {
		switch label {
		case "主语":
			return "主"
		case "谓语":
			return "谓"
		case "系动词":
			return "系"
		case "宾语":
			return "宾"
		case "表语":
			return "表"
		case "补语":
			return "补"
		case "定语":
			return "定"
		case "状语":
			return "状"
		case "不定式":
			return "不定式"
		case "引导词":
			return "存"
		}
		return ""
	}
	var out []string
	for _, p := range parts {
		s := short(p.Label)
		if s == "" {
			continue
		}
		if len(out) > 0 && out[len(out)-1] == s {
			continue
		}
		out = append(out, s)
	}
	return strings.Join(out, " + ")
}

// AnalyzeEnglish reads the backbone of an English sentence. ok is false when
// there are too few words or no verb to read.
func AnalyzeEnglish(sentence string) (GrammarAnalysis, bool) {
	raw := gTokens(sentence)
	if len(raw) < 2 {
		return GrammarAnalysis{}, false
	}
	toks := make([]grammarTok, len(raw))
	for i, w := range raw {
		low := strings.ToLower(w)
		prev := gPosNoun
		hasPrev := false
		if i > 0 {
			prev, hasPrev = toks[i-1].pos, true
		}
		toks[i] = grammarTok{text: w, low: low, pos: gClassify(low, prev, hasPrev)}
	}
	b := &grammarBuild{toks: toks}
	n := len(toks)

	trimmed := strings.TrimSpace(sentence)
	isQ := strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？")
	isExcl := strings.HasSuffix(trimmed, "!") || strings.HasSuffix(trimmed, "！")

	// Leading adverbs and prepositional phrases: they sit outside the
	// subject–verb backbone and are read as adverbials first.
	i := 0
	for i < n {
		if gIsAdvOnly(toks[i]) || gNeg[toks[i].low] || gPartialNegate(toks[i].low) {
			note := ""
			if gNeg[toks[i].low] || gPartialNegate(toks[i].low) {
				note = "否定"
			}
			gSetTok(toks, i, "状语", GramAdverbial, note)
			b.addPart("状语", toks[i].text, GramAdverbial)
			i++
			continue
		}
		if toks[i].pos == gPosPrep {
			end := b.gParsePP(i)
			if end <= i {
				end = i + 1
			}
			i = end
			continue
		}
		break
	}
	if i >= n {
		return GrammarAnalysis{}, false
	}

	// The first word can be a question word, an auxiliary (a yes/no
	// question), a subject phrase, or the verb of an imperative.
	leadingWh := toks[i].pos == gPosWh
	whIsSubject := false
	hasSubject := false
	subjectText := ""
	verbAt := -1

	if leadingWh {
		nextIsVerbish := i+1 < n && (toks[i+1].pos == gPosAux || toks[i+1].pos == gPosModal || toks[i+1].pos == gPosVerb)
		if nextIsVerbish {
			// Who is ... / What happened: the question word itself is the
			// subject.
			whIsSubject = true
			gSetTok(toks, i, "主语", GramSubject, "疑问词作主语")
			hasSubject = true
			subjectText = toks[i].text
			b.addPart("主语", toks[i].text, GramSubject)
			i++
		} else {
			// Which book ... — the question word modifies the subject's head.
			gSetTok(toks, i, "定语", GramModifier, "疑问词")
			i++
			start := i
			if i < n && gStartsNP(toks, i) {
				end, head := gScanNP(toks, i)
				if head >= 0 {
					gAssignNP(toks, start, end, head, "主语", GramSubject, "")
					hasSubject = true
					subjectText = gJoin(toks, start-1, end)
					b.addPart("主语", subjectText, GramSubject)
					i = end
				}
			}
		}
	}

	// A leading auxiliary (or modal) opens a yes/no question: the subject
	// follows the verb group.
	leadingAux := !hasSubject && i < n && (toks[i].pos == gPosAux || toks[i].pos == gPosModal) && isQ
	imperative := false
	existential := false
	if !hasSubject && !leadingAux {
		// Subject noun phrase, e.g. "The cat ..." or "I ...".
		start := i
		if i < n && gStartsNP(toks, i) {
			// "There is ..." is an existential: there is a guide word and
			// the real subject follows the verb.
			if toks[i].low == "there" && i+1 < n && (toks[i+1].pos == gPosAux || toks[i+1].pos == gPosModal) {
				gSetTok(toks, i, "引导词", GramFunction, "存现句")
				b.addPart("引导词", toks[i].text, GramFunction)
				existential = true
				i++
			} else {
				end, head := gScanNP(toks, i)
				if head >= 0 {
					gAssignNP(toks, start, end, head, "主语", GramSubject, "")
					hasSubject = true
					subjectText = gJoin(toks, start, end)
					b.addPart("主语", subjectText, GramSubject)
					i = end
				}
			}
		}
	}
	if i < n && toks[i].pos == gPosVerb && !hasSubject && !leadingAux {
		imperative = true
	}

	// Adverbs between the subject and the verb.
	for i < n && gIsAdvOnly(toks[i]) {
		gSetTok(toks, i, "状语", GramAdverbial, "")
		b.addPart("状语", toks[i].text, GramAdverbial)
		i++
	}
	if i >= n || !(toks[i].pos == gPosVerb || toks[i].pos == gPosAux || toks[i].pos == gPosModal || gPartialNegate(toks[i].low)) {
		return GrammarAnalysis{}, false
	}
	verbAt = i

	// Collect the verb group: auxiliaries, modals, negation and the main
	// verb, skipping an adverb placed between them.
	var auxIdx, verbIdx, advIdx []int
	j := verbAt
	for j < n {
		t := toks[j]
		if gPartialNegate(t.low) || gNeg[t.low] && t.low != "no" {
			advIdx = append(advIdx, j)
			j++
			continue
		}
		if gIsAdvOnly(t) {
			advIdx = append(advIdx, j)
			j++
			continue
		}
		if t.pos == gPosModal || t.pos == gPosAux {
			auxIdx = append(auxIdx, j)
			j++
			continue
		}
		if t.pos == gPosVerb && len(verbIdx) == 0 {
			// A verb after "to" belongs to an infinitive, not the finite
			// group, but the leading "to" was already handled as a PP.
			verbIdx = append(verbIdx, j)
			j++
		}
		break
	}
	if len(auxIdx) == 0 && len(verbIdx) == 0 {
		return GrammarAnalysis{}, false
	}

	linking := false
	passive := false
	verbLabel := "谓语"
	if len(verbIdx) > 0 {
		main := toks[verbIdx[0]]
		if gLinking[main.low] {
			linking = true
			verbLabel = "系动词"
		}
		for _, ai := range auxIdx {
			if gIsBe(toks[ai].low) {
				// be + past participle is a passive predicate; be + a
				// present participle is progressive, still a predicate.
				if _, ok := gPastBase(main.low); ok || gIrregularPast[main.low] {
					passive = true
				}
			}
		}
		for _, ai := range auxIdx {
			role := "助动词"
			if toks[ai].pos == gPosModal {
				role = "情态动词"
			}
			gSetTok(toks, ai, role, GramVerb, "")
		}
		gSetTok(toks, verbIdx[0], verbLabel, GramVerb, "")
	} else {
		// No main verb: a be form is the linking verb, while have/do/modal
		// is the predicate itself ("I have a book", "I can").
		last := auxIdx[len(auxIdx)-1]
		if gIsBe(toks[last].low) {
			linking = true
			verbLabel = "系动词"
			gSetTok(toks, last, verbLabel, GramVerb, "")
		} else {
			verbLabel = "谓语"
			gSetTok(toks, last, verbLabel, GramVerb, "")
		}
		for _, ai := range auxIdx[:len(auxIdx)-1] {
			role := "助动词"
			if toks[ai].pos == gPosModal {
				role = "情态动词"
			}
			gSetTok(toks, ai, role, GramVerb, "")
		}
		auxIdx = auxIdx[len(auxIdx)-1:]
	}
	for _, ai := range advIdx {
		note := ""
		if gPartialNegate(toks[ai].low) || gNeg[toks[ai].low] {
			note = "否定"
		}
		gSetTok(toks, ai, "状语", GramAdverbial, note)
		b.addPart("状语", toks[ai].text, GramAdverbial)
	}
	// The verb phrase as one part: auxiliaries + main verb, without the
	// negation that sits between them.
	vStart, vEnd := verbAt, j
	texts := make([]string, 0, 4)
	for k := vStart; k < vEnd; k++ {
		if gPartialNegate(toks[k].low) || gNeg[toks[k].low] || gIsAdvOnly(toks[k]) {
			continue
		}
		texts = append(texts, toks[k].text)
	}
	label := verbLabel
	if passive {
		label = "谓语（被动）"
	}
	b.addPart(label, strings.Join(texts, " "), GramVerb)
	if label == "谓语（被动）" {
		verbLabel = "谓语"
	}

	// In a yes/no question the subject follows the auxiliary, and the main
	// verb (if there is one) follows the subject.
	if leadingAux && !hasSubject {
		if j < n && gStartsNP(toks, j) {
			end, head := gScanNP(toks, j)
			if head >= 0 {
				gAssignNP(toks, j, end, head, "主语", GramSubject, "")
				hasSubject = true
				subjectText = gJoin(toks, j, end)
				b.addPart("主语", subjectText, GramSubject)
				j = end
			}
		}
		if !linking && j < n && toks[j].pos == gPosVerb {
			gSetTok(toks, j, "谓语", GramVerb, "")
			for k := len(b.parts) - 1; k >= 0; k-- {
				if b.parts[k].Group == GramVerb && b.parts[k].Label != "谓语（被动）" {
					b.parts[k].Text += " " + toks[j].text
					break
				}
			}
			j++
		}
	}

	_ = whIsSubject
	_ = verbAt
	_ = imperative

	// After the verb: a complement for a linking verb, an object for a
	// predicate, then adverbials and anything left over.
	hasObject := false
	if linking && existential {
		if j < n && gStartsNP(toks, j) {
			end, head := gScanNP(toks, j)
			if head >= 0 {
				gAssignNP(toks, j, end, head, "主语", GramSubject, "")
				b.addPart("主语", gJoin(toks, j, end), GramSubject)
				j = end
			}
		}
	} else if linking {
		if j < n && gStartsNP(toks, j) {
			// A bare adverb or preposition before the complement would not
			// start an NP, so anything here is the subject complement.
			end, head := gScanNP(toks, j)
			if head >= 0 {
				gAssignNP(toks, j, end, head, "表语", GramComplement, "")
				b.addPart("表语", gJoin(toks, j, end), GramComplement)
				j = end
			}
		}
	} else if j < n && gStartsNP(toks, j) {
		end, head := gScanNP(toks, j)
		if head >= 0 {
			gAssignNP(toks, j, end, head, "宾语", GramObject, "")
			b.addPart("宾语", gJoin(toks, j, end), GramObject)
			hasObject = true
			j = end
			// A second noun phrase after the object is an indirect/direct
			// pair ("give me a book") or an object complement ("make me
			// happy"); either way it is the second half of the predicate.
			if j < n && gStartsNP(toks, j) && toks[j].pos != gPosPronSubj {
				end2, head2 := gScanNP(toks, j)
				if head2 >= 0 {
					label2, group2 := "宾语", GramObject
					if toks[head2].pos == gPosAdj {
						label2, group2 = "补语", GramComplement
					}
					gAssignNP(toks, j, end2, head2, label2, group2, "")
					b.addPart(label2, gJoin(toks, j, end2), group2)
					j = end2
				}
			}
		}
	}

	for j < n {
		t := toks[j]
		switch {
		case t.pos == gPosConj:
			gSetTok(toks, j, "连词", GramFunction, "")
			b.addPart("连词", t.text, GramFunction)
			j++
		case t.pos == gPosPrep:
			end := b.gParsePP(j)
			if end <= j {
				end = j + 1
			}
			j = end
		case gPostNeg(t):
			gSetTok(toks, j, "状语", GramAdverbial, "否定")
			b.addPart("状语", t.text, GramAdverbial)
			j++
		case t.pos == gPosAdv:
			gSetTok(toks, j, "状语", GramAdverbial, "")
			b.addPart("状语", t.text, GramAdverbial)
			j++
		case t.pos == gPosVerb && j > 0 && toks[j-1].low == "to":
			gSetTok(toks, j, "不定式", GramAdverbial, "")
			b.addPart("不定式", gJoin(toks, max(0, j-1), j+1), GramAdverbial)
			j++
		case gStartsNP(toks, j):
			end, head := gScanNP(toks, j)
			if head < 0 {
				gSetTok(toks, j, "状语", GramAdverbial, "")
				j++
				continue
			}
			// A noun phrase after the object, or after a prepositional
			// phrase, is an appositive or a leftover modifier; tag it as
			// a complement so it does not look like a second object.
			label, group, note := "补语", GramComplement, ""
			if !hasObject && !linking {
				label, group = "宾语", GramObject
				hasObject = true
			}
			gAssignNP(toks, j, end, head, label, group, note)
			b.addPart(label, gJoin(toks, j, end), group)
			j = end
		case t.pos == gPosWh:
			gSetTok(toks, j, "疑问词", GramFunction, "")
			j++
		default:
			// Anything the lexicon did not place gets the neutral role of
			// the word it follows.
			gSetTok(toks, j, "状语", GramAdverbial, "")
			j++
		}
	}

	if len(b.parts) == 0 {
		return GrammarAnalysis{}, false
	}
	kind := "陈述句"
	switch {
	case leadingWh:
		kind = "特殊疑问句"
	case leadingAux:
		kind = "一般疑问句"
	case imperative:
		kind = "祈使句"
	case isExcl:
		kind = "感叹句"
	}
	pattern := gPattern(b.parts)
	if pattern == "" {
		return GrammarAnalysis{}, false
	}

	out := GrammarAnalysis{Kind: kind, Pattern: pattern, Parts: b.parts, Tokens: make([]GrammarToken, 0, n)}
	for _, t := range toks {
		role, group := t.role, t.group
		if role == "" {
			role, group = "其他", GramFunction
		}
		out.Tokens = append(out.Tokens, GrammarToken{
			Text: t.text, Role: role, Group: group, Note: t.note,
		})
	}
	return out, true
}

func gPostNeg(t grammarTok) bool {
	return gNeg[t.low] || gPartialNegate(t.low)
}
