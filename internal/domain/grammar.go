package domain

import (
	"strings"
	"unicode"
)

// An offline English grammar reader for the lookup window.
//
// It is not a linguistic parser meant to be right about every sentence: it
// finds the clause's backbone — subject, verb, object or complement, and the
// phrases around them — with a lexicon of function words, a verb list,
// irregular verb forms, contraction expansion and a few suffix rules. That is
// enough to show a learner the shape of a line they just looked up, the role
// of every word in it, and a short rule to remember.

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
	Rule    string         `json:"rule,omitempty"`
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
	gDet      = gSet("a an the this that these those my your his her its our their some any each every no another either neither much many few little all both such last next half")
	gSubjPron = gSet("i you he she it we they there")
	gObjPron  = gSet("me you him her it us them")
	gBe       = gSet("am is are was were be been being")
	gHave     = gSet("have has had having")
	gDo       = gSet("do does did")
	gModal    = gSet("will would shall should can could may might must ought")
	gWh       = gSet("who whom whose what which where when why how")
	gPrep     = gSet("in on at to for with of from by about into under over between among through during before after above below near around against without within across along behind beside beyond upon off out up down past per via since until till")
	gConj     = gSet("and or but so because if when while although though since unless until whether whereas nor yet that")
	gAdv      = gSet("not never always often sometimes usually still already just only really very too quite almost also even ever again here there now then soon today tomorrow yesterday tonight together perhaps maybe indeed instead however therefore forward back away upstairs downstairs please not")
	gLinking  = gSet("be seem become look feel sound taste smell grow turn appear remain stay get keep prove")
	gNeg      = gSet("not never no hardly scarcely neither nor")
	gAdjAdv   = gSet("hard fast late early well high low deep near straight long enough little much more most better best worse worst far farther further alone")

	gVerbBase = gSet(`accept achieve add admire admit adopt advise afford agree allow announce answer apologize appear apply appreciate approve argue arrange arrest arrive ask attach attempt attend attract avoid bake balance ban base bathe battle beg behave believe belong benefit blame bless boil book borrow bother bounce bow brake breathe brush bury calculate camp cancel care carry celebrate challenge charge chat cheat cheer chew chop claim clap classify clean clear climb close coach collect combine comfort command comment commit communicate compare compete complain complete concentrate concern conclude confirm confuse connect consider consist contact contain continue control convince cook cooperate copy correct cost cough count cover crash create cross cure curl cycle damage dance dare deal debate decay deceive declare decorate decrease defeat defend define delay deliver demand deny depend describe deserve design destroy determine develop devote differ dig direct disagree disappear disappoint discover discuss dislike display distribute disturb dive divide dominate donate doubt drag drain draw dream dress drift drill drink drive drop drown earn educate elect embarrass employ empty encourage end enjoy enter entertain escape establish estimate examine exceed exchange excite excuse exercise exist expand expect experience experiment explain explore express extend face fade fail fancy fasten fear feed fetch fight figure fill film finance find finish fire fit fix flash flee float flood flow fold follow force forecast forget forgive form fry gather gaze generate glance greet grind guarantee guard guess guide handle hang happen harm hate heal heat help hesitate hide hire hold hop hope hug hunt hurry identify ignore imagine impress improve include increase indicate influence inform injure insist inspect inspire install instruct intend interest introduce invent invest investigate invite involve iron jog join joke judge jump keep kick kill kiss knock know label lack land last laugh launch lay lead lean learn leave lend let lick lie lift light like limit link list listen live load lock look lose love lower maintain manage mark marry match matter measure meet melt mend mention mind miss mix moan model move multiply murder name need nod note notice obey object observe obtain occur offer open operate order organize own pack paint park pass pause pay perform permit persuade phone pick place plan plant play please point pour practice praise pray prefer prepare present preserve press pretend prevent print produce promise pronounce protect prove provide publish pull punish push put question quit race raise reach react read realize receive recognize recommend record recover reduce refuse regard regret relax release rely remain remember remind remove rent repair repeat replace reply report request require rescue reserve resist respect rest retire return review ride ring rise risk rob rock roll rub ruin rush sail satisfy save say scare scatter schedule score scream search seat secure see seek seem select sell send separate serve set settle shake shape share shave shine shoot shop shout show shut sigh sign sing sink sit skate ski sleep slide slip smell smile smoke sneak solve sort sound sow speak speed spell spend spill spin spit split spoil spread spring stand stare start starve stay steal steer stick sting stir stop store strengthen stretch strike study stuff submit succeed suffer suggest supply support suppose surprise surround survive suspect swallow swear sweep swim swing switch take talk taste teach tear tell tend test thank think threaten throw tie tip touch tour trace trade train transfer transform translate travel treat tremble trip trouble trust try turn twist type understand undertake unite update upset urge use value vanish vary visit wait wake walk wander want warn wash waste watch wave weaken wear weigh welcome wet whisper whistle win wipe wish wonder work worry wrap write yell become begin bring build buy call catch change chase check choose come cut decide die eat fall feel fly get give go grow hear make mean run step`)

	gAdj = gSet(`able afraid alive all alone angry bad beautiful best better big black blue boring bright broken brown busy careful certain cheap clean clear clever close closed cold comfortable common cool correct crazy crowded cute dangerous dark dead dear deep delicious different difficult dirty dry early easy empty enough excellent excited exciting expensive fair famous far fast favorite fine flat free fresh friendly full funny good grand great green happy hard healthy heavy helpful high honest hot huge hungry important interesting kind large late lazy left light little long loud lovely low lucky main married modern natural near neat necessary nervous new nice noisy normal old open ordinary original other outdoor perfect pink plain pleasant poor popular possible pretty proud public purple quick quiet ready real recent red regular right round sad safe same scared serious short shy sick silent silly simple slow small smart soft solid sorry special strange strong stupid sudden sure sweet tall terrible thick thin thirsty tidy tiny tired true ugly unhappy useful warm weak wet white whole wide wild wonderful wrong yellow young`)

	// Irregular verbs: base -> past / past participle.
	gIrregular = map[string][2]string{
		"arise": {"arose", "arisen"}, "awake": {"awoke", "awoken"}, "be": {"was/were", "been"},
		"bear": {"bore", "borne/born"}, "beat": {"beat", "beaten"}, "become": {"became", "become"},
		"begin": {"began", "begun"}, "bend": {"bent", "bent"}, "bet": {"bet", "bet"},
		"bind": {"bound", "bound"}, "bite": {"bit", "bitten"}, "bleed": {"bled", "bled"},
		"blow": {"blew", "blown"}, "break": {"broke", "broken"}, "breed": {"bred", "bred"},
		"bring": {"brought", "brought"}, "broadcast": {"broadcast", "broadcast"},
		"build": {"built", "built"}, "burn": {"burnt/burned", "burnt/burned"},
		"burst": {"burst", "burst"}, "buy": {"bought", "bought"}, "cast": {"cast", "cast"},
		"catch": {"caught", "caught"}, "choose": {"chose", "chosen"}, "cling": {"clung", "clung"},
		"come": {"came", "come"}, "cost": {"cost", "cost"}, "creep": {"crept", "crept"},
		"cut": {"cut", "cut"}, "deal": {"dealt", "dealt"}, "dig": {"dug", "dug"},
		"do": {"did", "done"}, "draw": {"drew", "drawn"}, "dream": {"dreamt/dreamed", "dreamt/dreamed"},
		"drink": {"drank", "drunk"}, "drive": {"drove", "driven"}, "dwell": {"dwelt", "dwelt"},
		"eat": {"ate", "eaten"}, "fall": {"fell", "fallen"}, "feed": {"fed", "fed"},
		"feel": {"felt", "felt"}, "fight": {"fought", "fought"}, "find": {"found", "found"},
		"flee": {"fled", "fled"}, "fling": {"flung", "flung"}, "fly": {"flew", "flown"},
		"forbid": {"forbade", "forbidden"}, "forecast": {"forecast", "forecast"},
		"forget": {"forgot", "forgotten"}, "forgive": {"forgave", "forgiven"},
		"freeze": {"froze", "frozen"}, "get": {"got", "got/gotten"}, "give": {"gave", "given"},
		"go": {"went", "gone"}, "grind": {"ground", "ground"}, "grow": {"grew", "grown"},
		"hang": {"hung", "hung"}, "have": {"had", "had"}, "hear": {"heard", "heard"},
		"hide": {"hid", "hidden"}, "hit": {"hit", "hit"}, "hold": {"held", "held"},
		"hurt": {"hurt", "hurt"}, "keep": {"kept", "kept"}, "kneel": {"knelt", "knelt"},
		"knit": {"knit", "knit"}, "know": {"knew", "known"}, "lay": {"laid", "laid"},
		"lead": {"led", "led"}, "lean": {"leant/leaned", "leant/leaned"}, "leap": {"leapt", "leapt"},
		"learn": {"learnt/learned", "learnt/learned"}, "leave": {"left", "left"},
		"lend": {"lent", "lent"}, "let": {"let", "let"}, "lie": {"lay", "lain"},
		"light": {"lit", "lit"}, "lose": {"lost", "lost"}, "make": {"made", "made"},
		"mean": {"meant", "meant"}, "meet": {"met", "met"}, "mistake": {"mistook", "mistaken"},
		"overcome": {"overcame", "overcome"}, "overhear": {"overheard", "overheard"},
		"pay": {"paid", "paid"}, "prove": {"proved", "proven/proved"}, "put": {"put", "put"},
		"quit": {"quit", "quit"}, "read": {"read", "read"}, "rebuild": {"rebuilt", "rebuilt"},
		"repay": {"repaid", "repaid"}, "rid": {"rid", "rid"}, "ride": {"rode", "ridden"},
		"ring": {"rang", "rung"}, "rise": {"rose", "risen"}, "run": {"ran", "run"},
		"say": {"said", "said"}, "see": {"saw", "seen"}, "seek": {"sought", "sought"},
		"sell": {"sold", "sold"}, "send": {"sent", "sent"}, "sew": {"sewed", "sewn/sewed"},
		"shake": {"shook", "shaken"}, "shine": {"shone", "shone"}, "shoot": {"shot", "shot"},
		"show": {"showed", "shown/showed"}, "shrink": {"shrank", "shrunk"}, "shut": {"shut", "shut"},
		"sing": {"sang", "sung"}, "sink": {"sank", "sunk"}, "sit": {"sat", "sat"},
		"sleep": {"slept", "slept"}, "slide": {"slid", "slid"}, "sling": {"slung", "slung"},
		"smell": {"smelt/smelled", "smelt/smelled"}, "sow": {"sowed", "sown"},
		"speak": {"spoke", "spoken"}, "speed": {"sped", "sped"}, "spell": {"spelt", "spelt"},
		"spend": {"spent", "spent"}, "spill": {"spilt/spilled", "spilt/spilled"},
		"spin": {"spun", "spun"}, "spit": {"spat/spit", "spat/spit"}, "split": {"split", "split"},
		"spoil": {"spoilt/spoiled", "spoilt/spoiled"}, "spread": {"spread", "spread"},
		"spring": {"sprang", "sprung"}, "stand": {"stood", "stood"}, "steal": {"stole", "stolen"},
		"stick": {"stuck", "stuck"}, "sting": {"stung", "stung"}, "stink": {"stank", "stunk"},
		"stride": {"strode", "stridden"}, "strike": {"struck", "struck"},
		"string": {"strung", "strung"}, "strive": {"strove", "striven"},
		"swear": {"swore", "sworn"}, "sweep": {"swept", "swept"}, "swell": {"swelled", "swollen"},
		"swim": {"swam", "swum"}, "swing": {"swung", "swung"}, "take": {"took", "taken"},
		"teach": {"taught", "taught"}, "tear": {"tore", "torn"}, "tell": {"told", "told"},
		"think": {"thought", "thought"}, "throw": {"threw", "thrown"}, "tread": {"trod", "trodden"},
		"understand": {"understood", "understood"}, "undertake": {"undertook", "undertaken"},
		"undo": {"undid", "undone"}, "unwind": {"unwound", "unwound"}, "uphold": {"upheld", "upheld"},
		"upset": {"upset", "upset"}, "wake": {"woke", "woken"}, "wear": {"wore", "worn"},
		"weave": {"wove", "woven"}, "weep": {"wept", "wept"}, "win": {"won", "won"},
		"withdraw": {"withdrew", "withdrawn"}, "withhold": {"withheld", "withheld"},
		"withstand": {"withstood", "withstood"}, "wring": {"wrung", "wrung"},
		"write": {"wrote", "written"},
	}
	gIrrBase = map[string]string{}
	gIrrPast = map[string]bool{}
	gIrrPP   = map[string]bool{}

	gIrregularAdj = map[string]string{
		"better": "good", "best": "good", "worse": "bad", "worst": "bad",
		"more": "many", "most": "many", "less": "little", "least": "little",
		"further": "far", "furthest": "far", "farther": "far", "farthest": "far",
		"elder": "old", "eldest": "old",
	}

	// Common intransitive verbs: a bare noun phrase after one is usually an
	// adverbial ("He lives next door"), not an object.
	gIntrans = gSet(`live sleep arrive happen occur appear disappear exist remain stay sit stand lie die fall rise wait work laugh smile cry cough sneeze travel swim walk come go listen reply respond matter belong depend agree insist apologize graduate participate hesitate emerge vanish`)

	// Words a learner may meet as either a noun or a verb. The classifier
	// keeps them nouns after a determiner or a preposition.
	gTimeWords = gSet(`morning afternoon evening night day days week weeks weekend month months year years monday tuesday wednesday thursday friday saturday sunday january february march april may june july august september october november december spring summer autumn winter time`)
	gFNoV      = gSet("roof belief chief proof chef safe cliff gulf")
	gDoubleEnd = gSet("stop plan drop shop sit run swim get put cut hit let set begin forget prefer refer occur admit permit commit submit regret cancel control pat pet nod clap chat jog hug dig win beg rob rub slip trip stir star equip travel")
	gOtoEs     = gSet("tomato potato hero echo mango volcano torpedo mosquito")
	gIrrNouns  = map[string]string{"man": "men", "woman": "women", "child": "children", "foot": "feet", "tooth": "teeth", "goose": "geese", "mouse": "mice", "louse": "lice", "ox": "oxen", "person": "people", "sheep": "sheep", "deer": "deer", "fish": "fish", "species": "species", "series": "series", "means": "means", "wife": "wives", "life": "lives", "knife": "knives", "leaf": "leaves", "wolf": "wolves", "shelf": "shelves", "half": "halves", "thief": "thieves", "loaf": "loaves", "calf": "calves", "self": "selves", "scarf": "scarves"}
)

func init() {
	for base := range gIrregular {
		gVerbBase[base] = true
	}
	for base, f := range gIrregular {
		for _, form := range strings.Split(f[0], "/") {
			if form != "" && form != "-" {
				gIrrPast[form] = true
				if _, ok := gIrrBase[form]; !ok {
					gIrrBase[form] = base
				}
			}
		}
		for _, form := range strings.Split(f[1], "/") {
			if form != "" && form != "-" {
				gIrrPP[form] = true
				if _, ok := gIrrBase[form]; !ok {
					gIrrBase[form] = base
				}
			}
		}
	}
}

func gIsModal(low string) bool { return gModal[low] }
func gIsBe(low string) bool    { return gBe[low] }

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

// gPastBase maps a past or past-participle form to its base verb.
func gPastBase(low string) (string, bool) {
	if base, ok := gIrrBase[low]; ok {
		return base, true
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
	if strings.HasSuffix(stem, "y") && gVerbBase[stem[:len(stem)-1]+"ie"] {
		return stem[:len(stem)-1] + "ie", true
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

func gIsParticiple(low string) bool {
	if gIrrPP[low] {
		return true
	}
	if strings.HasSuffix(low, "ed") && len(low) > 3 {
		if _, ok := gPastBase(low); ok {
			return true
		}
	}
	return false
}

func gIsIngWord(low string) bool {
	if !strings.HasSuffix(low, "ing") || len(low) <= 4 {
		return false
	}
	if low == "being" || low == "going" {
		return true
	}
	_, ok := gIngBase(low)
	return ok
}

// gClassify tags a word from the lexicon and the word before it.
func gClassify(low string, prev grammarPos, hasPrev bool, prevLow string) grammarPos {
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
		if gVerbish(low) {
			if hasPrev {
				switch prev {
				case gPosDet, gPosAux, gPosModal, gPosAdj, gPosAdv:
					return gPosAdj
				case gPosPrep:
					if prevLow != "to" {
						return gPosAdj
					}
				}
			}
			if !gAdj[low] && !hasPrev {
				return gPosAdj
			}
			return gPosVerb
		}
		return gPosAdj
	}
	if gVerbish(low) {
		// A word that can be both noun and verb stays a noun after a
		// determiner or a preposition ("a book", "by train", "in the park").
		if hasPrev && prev == gPosDet {
			return gPosNoun
		}
		if hasPrev && prev == gPosPrep && prevLow != "to" {
			return gPosNoun
		}
		// "a big book": the word after an adjective inside a noun phrase is
		// the noun head.
		if hasPrev && prev == gPosAdj {
			return gPosNoun
		}
		return gPosVerb
	}
	if strings.HasSuffix(low, "ly") && len(low) > 4 {
		return gPosAdv
	}
	return gPosNoun
}

func gExpandContraction(t string) []string {
	low := strings.ToLower(t)
	if !strings.Contains(low, "'") {
		if low == "cannot" {
			return []string{gCapLike(t, "can"), "not"}
		}
		return []string{t}
	}
	if low == "let's" {
		return []string{gCapLike(t, "let"), "us"}
	}
	if strings.HasSuffix(low, "n't") {
		base := low[:len(low)-3]
		switch base {
		case "ca":
			base = "can"
		case "wo":
			base = "will"
		case "sha":
			base = "shall"
		case "ai":
			base = "is"
		}
		if base != "" {
			return []string{gCapLike(t, base), "not"}
		}
		return []string{t}
	}
	for _, sf := range []struct{ suf, add string }{
		{"'m", "am"}, {"'re", "are"}, {"'ve", "have"}, {"'ll", "will"}, {"'d", "would"},
	} {
		if strings.HasSuffix(low, sf.suf) {
			base := low[:len(low)-len(sf.suf)]
			if base != "" {
				return []string{gCapLike(t, base), sf.add}
			}
			return []string{t}
		}
	}
	if strings.HasSuffix(low, "'s") {
		base := low[:len(low)-2]
		switch base {
		case "he", "she", "it", "that", "there", "what", "who", "where", "here", "how", "this", "everything", "nothing", "something", "everyone", "someone":
			return []string{gCapLike(t, base), "is"}
		}
	}
	return []string{t}
}

func gCapLike(orig, word string) string {
	r := []rune(orig)
	if len(r) > 0 && unicode.IsUpper(r[0]) {
		w := []rune(word)
		if len(w) > 0 {
			w[0] = unicode.ToUpper(w[0])
		}
		return string(w)
	}
	return word
}

// gTokenize splits a line into words, expands contractions into their parts
// and drops punctuation around each word.
func gTokenize(sentence string) []string {
	fields := strings.Fields(sentence)
	out := make([]string, 0, len(fields)+2)
	for _, f := range fields {
		t := strings.TrimFunc(f, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '-' && r != '’'
		})
		if t == "" {
			continue
		}
		t = strings.ReplaceAll(t, "’", "'")
		out = append(out, gExpandContraction(t)...)
	}
	return out
}

// gTokens keeps the old name as a plain tokenizer for tests and callers.
func gTokens(sentence string) []string { return gTokenize(sentence) }

func gJoin(toks []grammarTok, a, b int) string {
	if a < 0 {
		a = 0
	}
	if b > len(toks) {
		b = len(toks)
	}
	if a >= b {
		return ""
	}
	parts := make([]string, 0, b-a)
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
func gScanNP(toks []grammarTok, i, hi int) (end, head int) {
	if hi > len(toks) {
		hi = len(toks)
	}
	if i < 0 {
		i = 0
	}
	if i > hi {
		return hi, -1
	}
	end, head = i, -1
	for end < hi {
		t := toks[end]
		switch t.pos {
		case gPosDet, gPosAdj, gPosNumber:
			end++
		case gPosPronSubj, gPosPronObj:
			if head >= 0 {
				return end, head
			}
			return end + 1, end
		case gPosNoun:
			head = end
			end++
			if end < hi && (toks[end].pos == gPosNoun || toks[end].pos == gPosNumber) {
				continue
			}
			return end, head
		default:
			if head < 0 && end > i {
				head = end - 1
			}
			return end, head
		}
	}
	if head < 0 && end > i {
		head = end - 1
	}
	return end, head
}

func gAssignNP(toks []grammarTok, start, end, head int, role, group, note string) {
	if start < 0 {
		start = 0
	}
	if end > len(toks) {
		end = len(toks)
	}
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
	hi    int
}

func (b *grammarBuild) addPart(label, text, group string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	// Keep adjacent adverbials in one cell so the pattern stays readable.
	if len(b.parts) > 0 && b.parts[len(b.parts)-1].Label == label && b.parts[len(b.parts)-1].Group == group &&
		(group == GramAdverbial || label == "状语") {
		b.parts[len(b.parts)-1].Text += " " + text
		return
	}
	b.parts = append(b.parts, GrammarPart{Label: label, Text: text, Group: group})
}

func (b *grammarBuild) hasLabel(label string) bool {
	for _, p := range b.parts {
		if p.Label == label {
			return true
		}
	}
	return false
}

func gPartialNegate(low string) bool {
	return strings.HasSuffix(low, "n't") || low == "cannot"
}

func gIsAdvOnly(t grammarTok) bool {
	return t.pos == gPosAdv && !gNeg[t.low] && !gPartialNegate(t.low)
}

// parsePP reads a prepositional phrase at i. label is "状语" for an ordinary
// adverbial phrase, "定语" for a phrase modifying a noun, or "表语" after a
// linking verb.
func (b *grammarBuild) parsePP(i int, label, group string) int {
	toks := b.toks
	n := b.hi
	prep := toks[i].low
	gSetTok(toks, i, "介词", GramFunction, "")
	j := i + 1

	// to + verb is an infinitive, not a prepositional phrase.
	if prep == "to" && j < n && (toks[j].pos == gPosVerb || toks[j].pos == gPosAux || toks[j].pos == gPosModal) {
		partLabel, partGroup := "不定式", GramAdverbial
		if label != "状语" {
			partLabel, partGroup = label, group
		}
		onlyBe := toks[j].pos == gPosAux && gIsBe(toks[j].low)
		k := j
		hadMain := false
		for k < n {
			t := toks[k]
			if gPartialNegate(t.low) || (gNeg[t.low] && t.low != "no") || gIsAdvOnly(t) {
				gSetTok(toks, k, "状语", GramAdverbial, "")
				k++
				continue
			}
			if t.pos == gPosAux || t.pos == gPosModal {
				gSetTok(toks, k, "不定式", partGroup, "")
				if !gIsBe(t.low) {
					onlyBe = false
				}
				k++
				continue
			}
			if t.pos == gPosVerb && !hadMain {
				hadMain = true
				gSetTok(toks, k, "不定式", partGroup, "")
				k++
				break
			}
			break
		}
		_ = hadMain
		if k < n && gStartsNP(toks, k) && !gStartsClauseAt(toks, k, n) {
			end, head := gScanNP(toks, k, n)
			if head >= 0 && end > k {
				role, grp, note := "宾语", GramObject, "不定式的宾语"
				if onlyBe {
					role, grp, note = "表语", GramComplement, "不定式的表语"
				}
				gAssignNP(toks, k, end, head, role, grp, note)
				k = end
			}
		}
		gSetTok(toks, i, "不定式", partGroup, "to")
		b.addPart(partLabel, gJoin(toks, i, k), partGroup)
		return k
	}

	if j < n && gStartsNP(toks, j) {
		end, head := gScanNP(toks, j, n)
		if head >= 0 && end > j {
			objRole, objGroup := "状语", GramAdverbial
			if label != "状语" {
				objRole, objGroup = label, group
			}
			gAssignNP(toks, j, end, head, objRole, objGroup, "介词宾语")
			b.addPart(label, gJoin(toks, i, end), group)
			return end
		}
	}
	if j < n && (toks[j].pos == gPosWh || toks[j].pos == gPosAdv) {
		gSetTok(toks, j, "状语", GramAdverbial, "介词宾语")
		b.addPart(label, gJoin(toks, i, j+1), group)
		return j + 1
	}
	b.addPart(label, toks[i].text, group)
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
		case "谓语（被动）":
			return "谓(被)"
		case "宾语":
			return "宾"
		case "表语":
			return "表"
		case "补语":
			return "补"
		case "定语":
			return "定"
		case "中心语":
			return "中"
		case "状语":
			return "状"
		case "不定式":
			return "不定"
		case "引导词":
			return "存"
		case "连词":
			return "连"
		case "疑问词":
			return "疑"
		case "关系词":
			return "关"
		case "感叹词":
			return "感"
		case "感叹部分":
			return "叹"
		case "并列句":
			return "并"
		case "从句":
			return "从"
		case "动名词":
			return "动名"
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

// gFlags records the structural facts found while reading one clause.
type gFlags struct {
	passive     bool
	linking     bool
	existential bool
	imperative  bool
	whQuestion  bool
	yesNo       bool
	exclam      bool
	clause      bool
}

func gClearRoles(toks []grammarTok, lo, hi int) {
	if lo < 0 {
		lo = 0
	}
	if hi > len(toks) {
		hi = len(toks)
	}
	for i := lo; i < hi; i++ {
		toks[i].role, toks[i].group, toks[i].note = "", "", ""
	}
}

func gPosRole(p grammarPos) (string, string) {
	switch p {
	case gPosDet:
		return "限定词", GramModifier
	case gPosAdj:
		return "形容词", GramModifier
	case gPosAdv:
		return "副词", GramAdverbial
	case gPosVerb:
		return "动词", GramVerb
	case gPosAux:
		return "助动词", GramVerb
	case gPosModal:
		return "情态动词", GramVerb
	case gPosPronSubj:
		return "代词", GramSubject
	case gPosPronObj:
		return "代词", GramObject
	case gPosWh:
		return "疑问词", GramFunction
	case gPosPrep:
		return "介词", GramFunction
	case gPosConj:
		return "连词", GramFunction
	case gPosNumber:
		return "数词", GramModifier
	}
	return "名词", GramSubject
}

func gMarkPhrase(toks []grammarTok, lo, hi int) {
	if lo < 0 {
		lo = 0
	}
	if hi > len(toks) {
		hi = len(toks)
	}
	for i := lo; i < hi; i++ {
		if toks[i].role != "" {
			continue
		}
		role, group := gPosRole(toks[i].pos)
		toks[i].role, toks[i].group = role, group
	}
}

func gHasFiniteAhead(toks []grammarTok, i, hi int) bool {
	for k := i; k < hi; k++ {
		switch toks[k].pos {
		case gPosAux, gPosModal, gPosVerb:
			return true
		}
	}
	return false
}

// gPronSubjAhead finds a subject pronoun later in the clause before any finite
// verb; it tells a fronted participle ("Opening the door, he left") from a
// gerund subject ("Opening the door takes time").
func gPronSubjAhead(toks []grammarTok, i, hi int) int {
	for k := i; k < hi; k++ {
		if toks[k].pos == gPosPronSubj {
			return k
		}
		if toks[k].pos == gPosAux || toks[k].pos == gPosModal {
			return -1
		}
	}
	return -1
}

func gNonFiniteSpan(toks []grammarTok, i, hi int) (int, bool) {
	if i >= hi {
		return i, false
	}
	if toks[i].low == "to" && i+1 < hi && (toks[i+1].pos == gPosVerb || (toks[i+1].pos == gPosAux && gIsBe(toks[i+1].low))) {
		for k := i + 2; k < hi; k++ {
			t := toks[k]
			if t.pos == gPosPronSubj || t.pos == gPosPronObj {
				return i, false
			}
			if t.pos == gPosAux || t.pos == gPosModal {
				return k, true
			}
			if t.pos == gPosVerb && !gIsIngWord(t.low) {
				return k, true
			}
		}
		return i, false
	}
	if gIsIngWord(toks[i].low) {
		for k := i + 1; k < hi; k++ {
			t := toks[k]
			if t.pos == gPosPronSubj {
				return i, false
			}
			if t.pos == gPosAux || t.pos == gPosModal {
				return k, true
			}
			if t.pos == gPosVerb && !gIsIngWord(t.low) && k > i+1 {
				return k, true
			}
		}
		return i, false
	}
	return i, false
}

func gNonFiniteSubjectAt(toks []grammarTok, i, hi int) bool {
	_, ok := gNonFiniteSpan(toks, i, hi)
	return ok
}

func (b *grammarBuild) parseNonFiniteSubject(i int) int {
	toks := b.toks
	hi := b.hi
	end, ok := gNonFiniteSpan(toks, i, hi)
	if !ok || end <= i {
		return i
	}
	if toks[i].low == "to" {
		gSetTok(toks, i, "不定式", GramSubject, "作主语")
		gSetTok(toks, i+1, "主语", GramSubject, "不定式作主语")
		j := i + 2
		if j < end && gStartsNP(toks, j) {
			ne, nh := gScanNP(toks, j, hi)
			if nh >= 0 && ne > j && ne <= end {
				gAssignNP(toks, j, ne, nh, "宾语", GramObject, "不定式的宾语")
				j = ne
			}
		}
		for ; j < end; j++ {
			if toks[j].role == "" {
				gSetTok(toks, j, "状语", GramAdverbial, "")
			}
		}
	} else {
		gSetTok(toks, i, "主语", GramSubject, "动名词作主语")
		j := i + 1
		if j < end && gStartsNP(toks, j) {
			ne, nh := gScanNP(toks, j, hi)
			if nh >= 0 && ne > j && ne <= end {
				gAssignNP(toks, j, ne, nh, "宾语", GramObject, "动名词的宾语")
				j = ne
			}
		}
		for ; j < end; j++ {
			if toks[j].role == "" {
				gSetTok(toks, j, "状语", GramAdverbial, "")
			}
		}
	}
	b.addPart("主语", gJoin(toks, i, end), GramSubject)
	return end
}

func gLeadingAdverbialNP(toks []grammarTok, i, hi int) bool {
	if i >= hi || !gStartsNP(toks, i) {
		return false
	}
	if toks[i].pos == gPosPronSubj || toks[i].pos == gPosPronObj {
		return false
	}
	end, head := gScanNP(toks, i, hi)
	if head < 0 || end <= i || end >= hi {
		return false
	}
	nx := toks[end]
	if nx.pos == gPosPronSubj {
		return true
	}
	if gStartsNP(toks, end) && nx.pos != gPosPronObj {
		if e2, h2 := gScanNP(toks, end, hi); h2 >= 0 && e2 > end && gHasFiniteAhead(toks, e2, hi) {
			return true
		}
	}
	return false
}

func gRelAt(toks []grammarTok, i int) bool {
	if i <= 0 || i >= len(toks) {
		return false
	}
	switch toks[i].low {
	case "who", "whom", "whose", "which", "that":
	default:
		return false
	}
	prev := toks[i-1]
	if prev.pos != gPosNoun {
		return false
	}
	return prev.role == "主语" || prev.role == "宾语" || prev.role == "表语" || prev.role == "定语"
}

// gStartsClauseAt reports whether tokens at i open a clause rather than a noun
// phrase: "that he is right", "where she lives", "he is right".
func gStartsClauseAt(toks []grammarTok, i, hi int) bool {
	if i >= hi {
		return false
	}
	t := toks[i]
	if t.low == "that" {
		for k := i + 1; k < hi && k <= i+5; k++ {
			if toks[k].pos == gPosAux || toks[k].pos == gPosModal || toks[k].pos == gPosVerb {
				return k > i+1
			}
		}
		return false
	}
	if t.pos == gPosPronSubj && i+1 < hi {
		switch toks[i+1].pos {
		case gPosAux, gPosModal, gPosVerb:
			return true
		}
		return false
	}
	if t.pos == gPosWh || t.low == "if" || t.low == "whether" {
		for k := i + 1; k < hi && k <= i+5; k++ {
			if toks[k].pos == gPosAux || toks[k].pos == gPosModal || toks[k].pos == gPosVerb {
				return true
			}
		}
	}
	return false
}

func gFiniteStarts(toks []grammarTok, lo, hi int) []int {
	var out []int
	for k := lo; k < hi; k++ {
		t := toks[k]
		switch t.pos {
		case gPosAux, gPosModal:
			out = append(out, k)
		case gPosVerb:
			// A main verb after an auxiliary, modal or "to" belongs to the
			// same verb group, not a new one.
			m := k - 1
			for m >= lo && (gIsAdvOnly(toks[m]) || gNeg[toks[m].low] || gPartialNegate(toks[m].low)) {
				m--
			}
			if m >= lo && (toks[m].pos == gPosAux || toks[m].pos == gPosModal || toks[m].low == "to") {
				continue
			}
			out = append(out, k)
		}
	}
	return out
}

func gLastFiniteStart(toks []grammarTok, lo, hi int) int {
	starts := gFiniteStarts(toks, lo, hi)
	if len(starts) == 0 {
		return -1
	}
	return starts[len(starts)-1]
}

func gAssignWhSubject(toks []grammarTok, lo, hi int) {
	if hi-lo <= 1 {
		gSetTok(toks, lo, "主语", GramSubject, "疑问词作主语")
		return
	}
	for i := lo; i < hi; i++ {
		if i == hi-1 {
			gSetTok(toks, i, "主语", GramSubject, "疑问词作主语")
		} else {
			gSetTok(toks, i, "定语", GramModifier, "疑问词")
		}
	}
}

func gTimeNP(toks []grammarTok, lo, hi int) bool {
	if lo >= hi || toks[lo].pos != gPosDet {
		return false
	}
	for i := lo; i < hi; i++ {
		if gTimeWords[toks[i].low] {
			return true
		}
	}
	return false
}

func gVerbLemma(low string) string {
	if low == "" {
		return ""
	}
	if base, ok := gIrrBase[low]; ok {
		return base
	}
	if base, ok := gPastBase(low); ok {
		return base
	}
	if base, ok := gThirdBase(low); ok {
		return base
	}
	if base, ok := gIngBase(low); ok {
		return base
	}
	return low
}

func gPrevVerbRole(toks []grammarTok, i int) string {
	for k := i - 1; k >= 0; k-- {
		if toks[k].role == "谓语" || toks[k].role == "系动词" {
			return toks[k].low
		}
	}
	return ""
}

// gParseClause reads one clause and paints roles on its tokens.
func gParseClause(toks []grammarTok, lo, hi int, isQ, isExcl, embedded bool) ([]GrammarPart, gFlags, bool) {
	var fl gFlags
	if lo >= hi {
		return nil, fl, false
	}
	b := &grammarBuild{toks: toks, hi: hi}
	i := lo

	// Exclamations: "What a nice day!" / "How beautiful it is!"
	if isExcl && !embedded && (toks[i].low == "what" || toks[i].low == "how") {
		fl.exclam = true
		gSetTok(toks, i, "感叹词", GramFunction, "")
		b.addPart("感叹词", toks[i].text, GramFunction)
		i++
		eStart := i
		for ; i < hi; i++ {
			t := toks[i]
			switch t.pos {
			case gPosDet:
				gSetTok(toks, i, "定语", GramModifier, "限定词")
			case gPosAdj:
				gSetTok(toks, i, "表语", GramComplement, "")
			case gPosAdv:
				gSetTok(toks, i, "状语", GramAdverbial, "")
			case gPosNoun, gPosPronSubj, gPosPronObj:
				gSetTok(toks, i, "表语", GramComplement, "")
			default:
				gSetTok(toks, i, "其他", GramFunction, "")
			}
		}
		if eStart < hi {
			b.addPart("感叹部分", gJoin(toks, eStart, hi), GramComplement)
		}
		return b.parts, fl, len(b.parts) > 0
	}

	// Leading adverbials and prepositional phrases.
	for i < hi {
		t := toks[i]
		if t.pos == gPosAdv || gNeg[t.low] || gPartialNegate(t.low) || (t.pos == gPosAdj && gAdjAdv[t.low]) {
			note := ""
			if gNeg[t.low] || gPartialNegate(t.low) {
				note = "否定"
			}
			gSetTok(toks, i, "状语", GramAdverbial, note)
			b.addPart("状语", t.text, GramAdverbial)
			i++
			continue
		}
		if t.low == "to" && gNonFiniteSubjectAt(toks, i, hi) {
			break
		}
		if t.pos == gPosPrep {
			ni := b.parsePP(i, "状语", GramAdverbial)
			if ni <= i {
				ni = i + 1
			}
			i = ni
			continue
		}
		break
	}
	if i >= hi {
		return nil, fl, false
	}

	hasSubject := false
	leadingWh := false
	leadingAux := false
	imperative := false
	existential := false

	// Leading question word.
	if toks[i].pos == gPosWh {
		word := toks[i].low
		whIsNP := word == "who" || word == "whom" || word == "whose" || word == "what" || word == "which"
		whGroup := GramAdverbial
		if whIsNP {
			whGroup = GramObject
		}
		j := i + 1
		if word == "how" && j < hi && (toks[j].low == "many" || toks[j].low == "much" || toks[j].low == "far" || toks[j].low == "long" || toks[j].low == "old" || toks[j].low == "often" || toks[j].low == "big" || toks[j].low == "tall") {
			j++
			if j < hi && (toks[j].pos == gPosNoun || toks[j].pos == gPosNumber || toks[j].pos == gPosAdj) {
				end, head := gScanNP(toks, j, hi)
				if head >= 0 && end > j {
					j = end
					whGroup = GramObject
				}
			}
		} else if word == "which" || word == "what" || word == "whose" {
			if j < hi && toks[j].pos == gPosVerb && j+1 < hi && (toks[j+1].pos == gPosAux || toks[j+1].pos == gPosModal) {
				toks[j].pos = gPosNoun
			}
			if j < hi && (toks[j].pos == gPosNoun || toks[j].pos == gPosAdj || toks[j].pos == gPosNumber || toks[j].pos == gPosDet) {
				end, head := gScanNP(toks, j, hi)
				if head >= 0 && end > j {
					j = end
					whGroup = GramObject
				}
			}
		}
		whEnd := j
		fronted := false
		whSubject := false
		if j < hi {
			nx := toks[j]
			switch {
			case nx.pos == gPosAux || nx.pos == gPosModal:
				if gIsBe(nx.low) {
					nextSubj := j+1 < hi && toks[j+1].pos == gPosPronSubj
					nextNP := j+1 < hi && gStartsNP(toks, j+1) && !nextSubj
					switch {
					case nextSubj:
						fronted = true
					case nextNP:
						if whIsNP {
							whSubject = true
						} else {
							fronted = true
						}
					default:
						if whIsNP {
							whSubject = true
						} else {
							fronted = true
						}
					}
					if fronted && whIsNP && word == "who" {
						whGroup = GramComplement
					}
				} else {
					fronted = true
				}
			case nx.pos == gPosVerb:
				if whIsNP {
					whSubject = true
				} else {
					fronted = true
				}
			default:
				if whIsNP {
					whSubject = true
				} else {
					fronted = true
				}
			}
		} else if whIsNP {
			whSubject = true
		}
		if whSubject {
			leadingWh = true
			fl.whQuestion = true
			gAssignWhSubject(toks, i, whEnd)
			b.addPart("主语", gJoin(toks, i, whEnd), GramSubject)
			hasSubject = true
			i = whEnd
		} else if fronted {
			leadingWh = true
			fl.whQuestion = true
			note := "前置"
			switch whGroup {
			case GramObject:
				note = "前置宾语"
			case GramAdverbial:
				note = "前置状语"
			case GramComplement:
				note = "前置表语"
			}
			for x := i; x < whEnd; x++ {
				if x == i {
					gSetTok(toks, x, "疑问词", whGroup, note)
				} else {
					gSetTok(toks, x, "疑问词", whGroup, "疑问词短语")
				}
			}
			b.addPart("疑问词", gJoin(toks, i, whEnd), whGroup)
			i = whEnd
		}
	}

	// Find the subject (or recognise an imperative / existential / inversion).
	for !hasSubject && i < hi {
		t := toks[i]
		if !embedded && gNonFiniteSubjectAt(toks, i, hi) {
			i = b.parseNonFiniteSubject(i)
			hasSubject = true
			break
		}
		if t.pos == gPosAux || t.pos == gPosModal {
			if embedded {
				break
			}
			if isQ || leadingWh || (i+1 < hi && toks[i+1].pos == gPosPronSubj) {
				leadingAux = true
				if isQ && !leadingWh {
					fl.yesNo = true
				}
			} else {
				imperative = true
				fl.imperative = true
			}
			break
		}
		if t.pos == gPosVerb {
			if embedded {
				break
			}
			if gIsIngWord(t.low) {
				if k := gPronSubjAhead(toks, i+1, hi); k > i {
					for x := i; x < k; x++ {
						gSetTok(toks, x, "状语", GramAdverbial, "分词短语")
					}
					b.addPart("状语", gJoin(toks, i, k), GramAdverbial)
					i = k
					continue
				}
			}
			imperative = true
			fl.imperative = true
			break
		}
		if t.low == "there" && i+1 < hi && (toks[i+1].pos == gPosAux || toks[i+1].pos == gPosModal) {
			existential = true
			fl.existential = true
			gSetTok(toks, i, "引导词", GramFunction, "存现句")
			b.addPart("引导词", t.text, GramFunction)
			i++
			break
		}
		if gLeadingAdverbialNP(toks, i, hi) {
			end, _ := gScanNP(toks, i, hi)
			for x := i; x < end; x++ {
				if x == end-1 {
					gSetTok(toks, x, "状语", GramAdverbial, "时间/地点")
				} else {
					gSetTok(toks, x, "定语", GramModifier, "")
				}
			}
			b.addPart("状语", gJoin(toks, i, end), GramAdverbial)
			i = end
			continue
		}
		if gStartsNP(toks, i) {
			end, head := gScanNP(toks, i, hi)
			if head >= 0 && end > i {
				gAssignNP(toks, i, end, head, "主语", GramSubject, "")
				b.addPart("主语", gJoin(toks, i, end), GramSubject)
				hasSubject = true
				i = end
			} else {
				i = end
			}
			break
		}
		break
	}

	// Between the subject and the verb: adverbials, coordinated subjects,
	// relative clauses on the subject, and prepositional modifiers.
	for i < hi {
		t := toks[i]
		if t.pos == gPosAdv || gNeg[t.low] || gPartialNegate(t.low) || (t.pos == gPosAdj && gAdjAdv[t.low]) {
			note := ""
			if gNeg[t.low] || gPartialNegate(t.low) {
				note = "否定"
			}
			gSetTok(toks, i, "状语", GramAdverbial, note)
			b.addPart("状语", t.text, GramAdverbial)
			i++
			continue
		}
		if hasSubject && (t.low == "and" || t.low == "or") && t.pos == gPosConj && i+1 < hi && (toks[i+1].pos == gPosPronSubj || gStartsNP(toks, i+1)) {
			end, head := gScanNP(toks, i+1, hi)
			if head >= 0 && end > i+1 && end < hi && gHasFiniteAhead(toks, end, hi) && toks[end].pos != gPosNoun {
				gSetTok(toks, i, "连词", GramFunction, "并列主语")
				gAssignNP(toks, i+1, end, head, "主语", GramSubject, "")
				for k := len(b.parts) - 1; k >= 0; k-- {
					if b.parts[k].Label == "主语" {
						b.parts[k].Text += " " + toks[i].text + " " + gJoin(toks, i+1, end)
						break
					}
				}
				i = end
				continue
			}
		}
		if hasSubject && gRelAt(toks, i) && i+1 < hi {
			mainStart := gLastFiniteStart(toks, i+1, hi)
			if mainStart > i+1 {
				gSetTok(toks, i, "关系词", GramFunction, "引导定语从句")
				b.addPart("关系词", t.text, GramFunction)
				sub, _, ok := gParseClause(toks, i+1, mainStart, false, false, true)
				if ok && len(sub) > 0 {
					b.parts = append(b.parts, sub...)
					fl.clause = true
				} else {
					gClearRoles(toks, i+1, mainStart)
					gMarkPhrase(toks, i+1, mainStart)
					b.addPart("从句", gJoin(toks, i+1, mainStart), GramAdverbial)
				}
				i = mainStart
				continue
			}
		}
		if t.pos == gPosPrep && gHasFiniteAhead(toks, i, hi) && hasSubject {
			ni := b.parsePP(i, "定语", GramModifier)
			if ni <= i {
				ni = i + 1
			}
			i = ni
			continue
		}
		break
	}

	if i >= hi {
		return nil, fl, false
	}
	vt := toks[i]
	if !(vt.pos == gPosVerb || vt.pos == gPosAux || vt.pos == gPosModal) {
		return nil, fl, false
	}

	verbAt := i
	var auxIdx, verbIdx, advIdx []int
	haveTo := -1
	j := i
	for j < hi {
		tk := toks[j]
		if gPartialNegate(tk.low) || (gNeg[tk.low] && tk.low != "no") || gIsAdvOnly(tk) {
			advIdx = append(advIdx, j)
			j++
			continue
		}
		if tk.pos == gPosModal || tk.pos == gPosAux {
			auxIdx = append(auxIdx, j)
			j++
			continue
		}
		if tk.low == "to" && len(auxIdx) > 0 {
			lastAux := toks[auxIdx[len(auxIdx)-1]].low
			if (lastAux == "have" || lastAux == "has" || lastAux == "had") && j+1 < hi && toks[j+1].pos == gPosVerb {
				haveTo = j
				j++
				continue
			}
		}
		if tk.pos == gPosVerb && len(verbIdx) == 0 {
			verbIdx = append(verbIdx, j)
			j++
		}
		break
	}
	if len(auxIdx) == 0 && len(verbIdx) == 0 {
		return nil, fl, false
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
			if gIsBe(toks[ai].low) && gIsParticiple(main.low) {
				passive = true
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
		if passive {
			toks[verbIdx[0]].role = "谓语"
			toks[verbIdx[0]].note = "过去分词·被动"
		}
	} else {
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
	}
	if haveTo >= 0 {
		gSetTok(toks, haveTo, "不定式", GramVerb, "have to")
	}

	vStart, vEnd := verbAt, j
	texts := make([]string, 0, 4)
	for k := vStart; k < vEnd; k++ {
		if k == haveTo {
			texts = append(texts, toks[k].text)
			continue
		}
		if gPartialNegate(toks[k].low) || gNeg[toks[k].low] || gIsAdvOnly(toks[k]) {
			continue
		}
		texts = append(texts, toks[k].text)
	}
	label := verbLabel
	if passive {
		label = "谓语（被动）"
	}
	if len(texts) > 0 {
		b.addPart(label, strings.Join(texts, " "), GramVerb)
	}
	for _, ai := range advIdx {
		note := ""
		if gPartialNegate(toks[ai].low) || gNeg[toks[ai].low] {
			note = "否定"
		}
		gSetTok(toks, ai, "状语", GramAdverbial, note)
		if note == "" {
			b.addPart("状语", toks[ai].text, GramAdverbial)
		}
	}
	i = j

	// Inverted question: the subject follows the verb group.
	if leadingAux && !hasSubject {
		if i < hi && gStartsNP(toks, i) {
			end, head := gScanNP(toks, i, hi)
			if head >= 0 && end > i {
				gAssignNP(toks, i, end, head, "主语", GramSubject, "")
				b.addPart("主语", gJoin(toks, i, end), GramSubject)
				hasSubject = true
				i = end
			}
		}
		// A modifier of the subject before the main verb.
		for i < hi && toks[i].pos == gPosPrep && gHasFiniteAhead(toks, i, hi) {
			ni := b.parsePP(i, "定语", GramModifier)
			if ni <= i {
				ni = i + 1
			}
			i = ni
		}
		for !linking && i < hi && (gIsAdvOnly(toks[i]) || gNeg[toks[i].low] || gPartialNegate(toks[i].low) || (toks[i].pos == gPosAdj && gAdjAdv[toks[i].low])) {
			note := ""
			if gNeg[toks[i].low] || gPartialNegate(toks[i].low) {
				note = "否定"
			}
			gSetTok(toks, i, "状语", GramAdverbial, note)
			b.addPart("状语", toks[i].text, GramAdverbial)
			i++
		}
		if !linking && i < hi && toks[i].pos == gPosVerb {
			role := "谓语"
			if gIsParticiple(toks[i].low) && hasAuxBe(toks, auxIdx) {
				note := "过去分词·被动"
				gSetTok(toks, i, role, GramVerb, note)
				passive = true
			} else {
				gSetTok(toks, i, role, GramVerb, "")
			}
			for k := len(b.parts) - 1; k >= 0; k-- {
				if b.parts[k].Group == GramVerb && b.parts[k].Label != "谓语（被动）" {
					b.parts[k].Text += " " + toks[i].text
					if passive {
						b.parts[k].Label = "谓语（被动）"
					}
					break
				}
			}
			i++
		}
	}

	// After the verb.
	if existential {
		if i < hi && gStartsNP(toks, i) {
			end, head := gScanNP(toks, i, hi)
			if head >= 0 && end > i {
				gAssignNP(toks, i, end, head, "主语", GramSubject, "")
				b.addPart("主语", gJoin(toks, i, end), GramSubject)
				hasSubject = true
				i = end
			}
		}
	} else if linking {
		if i < hi && toks[i].pos == gPosPrep {
			ni := b.parsePP(i, "表语", GramComplement)
			if ni <= i {
				ni = i + 1
			}
			i = ni
		} else if i < hi && gStartsNP(toks, i) && !gStartsClauseAt(toks, i, hi) {
			end, head := gScanNP(toks, i, hi)
			if head >= 0 && end > i {
				gAssignNP(toks, i, end, head, "表语", GramComplement, "")
				b.addPart("表语", gJoin(toks, i, end), GramComplement)
				i = end
			}
		}
	} else {
		mainLow := ""
		if len(verbIdx) > 0 {
			mainLow = toks[verbIdx[0]].low
		} else {
			mainLow = toks[auxIdx[len(auxIdx)-1]].low
		}
		if i < hi && !gIntrans[gVerbLemma(mainLow)] && gStartsNP(toks, i) && !gStartsClauseAt(toks, i, hi) {
			end, head := gScanNP(toks, i, hi)
			if head >= 0 && end > i {
				gAssignNP(toks, i, end, head, "宾语", GramObject, "")
				b.addPart("宾语", gJoin(toks, i, end), GramObject)
				i = end
				// A second noun phrase: indirect + direct object, or an
				// object complement ("make me happy").
				if i < hi && gStartsNP(toks, i) && toks[i].pos != gPosPronSubj &&
					!(toks[i].pos == gPosAdj && gAdjAdv[toks[i].low]) && !gStartsClauseAt(toks, i, hi) {
					end2, head2 := gScanNP(toks, i, hi)
					if head2 >= 0 && end2 > i {
						label2, group2, note2 := "宾语", GramObject, "双宾语"
						if toks[head2].pos == gPosAdj {
							label2, group2, note2 = "补语", GramComplement, "宾语补足语"
						}
						gAssignNP(toks, i, end2, head2, label2, group2, note2)
						b.addPart(label2, gJoin(toks, i, end2), group2)
						i = end2
					}
				}
			}
		}
	}

	// Everything right of the verb group.
	for i < hi {
		t := toks[i]

		// Clause conjunctions, including "that ..." clauses.
		if t.pos == gPosConj || (t.low == "that" && gStartsClauseAt(toks, i, hi)) {
			subordinate := t.low != "and" && t.low != "or" && t.low != "but" && t.low != "so" && t.low != "nor" && t.low != "yet"
			sub, _, ok := gParseClause(toks, i+1, hi, false, false, true)
			if ok && len(sub) > 0 {
				note := "并列"
				if subordinate {
					note = "引导从句"
				}
				gSetTok(toks, i, "连词", GramFunction, note)
				b.addPart("连词", t.text, GramFunction)
				b.parts = append(b.parts, sub...)
				fl.clause = true
				i = hi
				break
			}
			gClearRoles(toks, i+1, hi)
			if (t.low == "and" || t.low == "or") && i+1 < hi && gStartsNP(toks, i+1) {
				end, head := gScanNP(toks, i+1, hi)
				if head >= 0 && end > i+1 {
					role, group, label := "宾语", GramObject, "宾语"
					for k := len(b.parts) - 1; k >= 0; k-- {
						if b.parts[k].Label != "谓语" && b.parts[k].Label != "系动词" && b.parts[k].Label != "谓语（被动）" && b.parts[k].Label != "连词" {
							role, group, label = b.parts[k].Label, b.parts[k].Group, b.parts[k].Label
							break
						}
					}
					gSetTok(toks, i, "连词", GramFunction, "并列")
					gAssignNP(toks, i+1, end, head, role, group, "并列")
					for k := len(b.parts) - 1; k >= 0; k-- {
						if b.parts[k].Label == label {
							b.parts[k].Text += " " + t.text + " " + gJoin(toks, i+1, end)
							break
						}
					}
					i = end
					continue
				}
			}
			note := "引导从句"
			if !subordinate {
				note = "并列"
			}
			gSetTok(toks, i, "连词", GramFunction, note)
			b.addPart("连词", t.text, GramFunction)
			i++
			continue
		}

		// Relative clauses and wh-clauses.
		if t.pos == gPosWh || (t.low == "that" && gRelAt(toks, i)) {
			if gRelAt(toks, i) {
				gSetTok(toks, i, "关系词", GramFunction, "引导定语从句")
				b.addPart("关系词", t.text, GramFunction)
				sub, _, ok := gParseClause(toks, i+1, hi, false, false, true)
				if ok && len(sub) > 0 {
					b.parts = append(b.parts, sub...)
					fl.clause = true
					i = hi
					break
				}
				gClearRoles(toks, i+1, hi)
				gMarkPhrase(toks, i+1, hi)
				b.addPart("从句", gJoin(toks, i+1, hi), GramAdverbial)
				i = hi
				break
			}
			if gStartsClauseAt(toks, i, hi) {
				gSetTok(toks, i, "连词", GramFunction, "引导从句")
				b.addPart("连词", t.text, GramFunction)
				sub, _, ok := gParseClause(toks, i+1, hi, false, false, true)
				if ok && len(sub) > 0 {
					b.parts = append(b.parts, sub...)
					fl.clause = true
					i = hi
					break
				}
				gClearRoles(toks, i+1, hi)
				i++
				continue
			}
			gSetTok(toks, i, "疑问词", GramFunction, "")
			b.addPart("疑问词", t.text, GramFunction)
			i++
			continue
		}

		// Object clause without a conjunction: "I think he is right."
		if t.pos == gPosPronSubj && i > lo && gStartsClauseAt(toks, i, hi) {
			sub, _, ok := gParseClause(toks, i, hi, false, false, true)
			if ok && len(sub) > 0 {
				b.parts = append(b.parts, sub...)
				fl.clause = true
				i = hi
				break
			}
			gClearRoles(toks, i, hi)
		}

		if t.pos == gPosPrep {
			ni := b.parsePP(i, "状语", GramAdverbial)
			if ni <= i {
				ni = i + 1
			}
			i = ni
			continue
		}
		if t.pos == gPosAdv || gNeg[t.low] || gPartialNegate(t.low) || (t.pos == gPosAdj && gAdjAdv[t.low]) {
			note := ""
			if gNeg[t.low] || gPartialNegate(t.low) {
				note = "否定"
			}
			gSetTok(toks, i, "状语", GramAdverbial, note)
			b.addPart("状语", t.text, GramAdverbial)
			i++
			continue
		}
		if t.pos == gPosVerb && gIsIngWord(t.low) && i > lo {
			prevV := gVerbLemma(gPrevVerbRole(toks, i))
			label, group, note := "宾语", GramObject, "动名词"
			if gIntrans[prevV] {
				label, group, note = "状语", GramAdverbial, "伴随"
			}
			gSetTok(toks, i, label, group, note)
			end := i + 1
			if end < hi && gStartsNP(toks, end) {
				ne, nh := gScanNP(toks, end, hi)
				if nh >= 0 && ne > end {
					gAssignNP(toks, end, ne, nh, "宾语", GramObject, "动名词的宾语")
					end = ne
				}
			}
			b.addPart(label, gJoin(toks, i, end), group)
			i = end
			continue
		}
		if gStartsNP(toks, i) {
			end, head := gScanNP(toks, i, hi)
			if head < 0 || end <= i {
				gSetTok(toks, i, "状语", GramAdverbial, "")
				b.addPart("状语", t.text, GramAdverbial)
				if end <= i {
					end = i + 1
				}
				i = end
				continue
			}
			prevV := gVerbLemma(gPrevVerbRole(toks, i))
			label, group, note := "状语", GramAdverbial, ""
			switch {
			case gTimeNP(toks, i, end):
				label, group, note = "状语", GramAdverbial, "时间"
			case len(b.parts) > 0 && b.parts[len(b.parts)-1].Label == "状语" && t.pos == gPosNoun:
				label, group = "状语", GramAdverbial
			case gIntrans[prevV]:
				label, group, note = "状语", GramAdverbial, "时间/地点"
			case !linking && !b.hasLabel("宾语") && !b.hasLabel("补语"):
				label, group = "宾语", GramObject
			case !linking && b.hasLabel("宾语"):
				label, group = "补语", GramComplement
			case linking:
				label, group = "状语", GramAdverbial
			}
			gAssignNP(toks, i, end, head, label, group, note)
			b.addPart(label, gJoin(toks, i, end), group)
			i = end
			continue
		}
		gSetTok(toks, i, "其他", GramFunction, "")
		b.addPart("其他", t.text, GramFunction)
		i++
	}

	if len(b.parts) == 0 {
		return nil, fl, false
	}
	_ = imperative
	fl.passive = passive
	fl.linking = linking
	fl.existential = existential
	return b.parts, fl, true
}

func hasAuxBe(toks []grammarTok, auxIdx []int) bool {
	for _, ai := range auxIdx {
		if gIsBe(toks[ai].low) {
			return true
		}
	}
	return false
}

func gRuleText(kind string, fl gFlags, pattern string) string {
	var rule string
	switch {
	case fl.passive:
		rule = "被动语态：be + 过去分词；主语是动作的承受者。"
	case fl.existential:
		rule = "There be 句型：There + be + 主语 + 地点/时间，be 后面才是真正的主语。"
	case fl.exclam:
		rule = "感叹句：What 后接名词，How 后接形容词或副词。"
	case fl.imperative:
		rule = "祈使句：省略主语 you，动词原形开头。"
	case fl.whQuestion:
		rule = "特殊疑问句：疑问词放句首，助动词/系动词提到主语前；不用 yes/no 回答。"
	case fl.yesNo:
		rule = "一般疑问句：助动词/系动词/情态动词提到主语前；用 yes/no 回答。"
	case kind == "感叹句":
		rule = "感叹句：What 后接名词，How 后接形容词或副词。"
	case fl.linking:
		rule = "主系表：系动词像等号，主语 = 表语。"
	case strings.Contains(pattern, "宾"):
		rule = "主谓宾：谁 + 做了什么 + 什么；状语说明时间、地点或方式。"
	default:
		rule = "主谓：主语 + 谓语，句子已经完整。"
	}
	if fl.clause {
		rule += " 连词后面是另一个分句，分句也要有主谓。"
	}
	return rule
}

func gPhraseAnalysis(toks []grammarTok, isQ bool) (GrammarAnalysis, bool) {
	if len(toks) == 0 {
		return GrammarAnalysis{}, false
	}
	for i := range toks {
		role, group := gPosRole(toks[i].pos)
		toks[i].role, toks[i].group, toks[i].note = role, group, ""
	}
	var mods, heads []string
	for _, t := range toks {
		if t.group == GramModifier || t.group == GramAdverbial {
			mods = append(mods, t.text)
		} else {
			heads = append(heads, t.text)
		}
	}
	var parts []GrammarPart
	if len(mods) > 0 {
		parts = append(parts, GrammarPart{Label: "定语", Text: strings.Join(mods, " "), Group: GramModifier})
	}
	if len(heads) > 0 {
		parts = append(parts, GrammarPart{Label: "中心语", Text: strings.Join(heads, " "), Group: GramSubject})
	}
	if len(parts) == 0 {
		return GrammarAnalysis{}, false
	}
	pattern := "中"
	if len(mods) > 0 {
		pattern = "定 + 中"
	}
	kind := "短语"
	if isQ {
		kind = "疑问短语"
	}
	out := GrammarAnalysis{
		Kind: kind, Pattern: pattern,
		Rule:  "这更像一个短语而不是完整句子：先找主语和谓语动词，再判断其余成分。",
		Parts: parts, Tokens: make([]GrammarToken, 0, len(toks)),
	}
	for _, t := range toks {
		out.Tokens = append(out.Tokens, GrammarToken{Text: t.text, Role: t.role, Group: t.group, Note: t.note})
	}
	return out, true
}

// AnalyzeEnglish reads the backbone of an English sentence. ok is false only
// when there is a single word (or no words at all): a multi-word line always
// comes back, at worst as a labelled phrase.
func AnalyzeEnglish(sentence string) (GrammarAnalysis, bool) {
	raw := gTokenize(sentence)
	if len(raw) < 2 {
		return GrammarAnalysis{}, false
	}
	toks := make([]grammarTok, len(raw))
	for i, w := range raw {
		low := strings.ToLower(w)
		prev := gPosNoun
		prevLow := ""
		hasPrev := false
		if i > 0 {
			prev, hasPrev = toks[i-1].pos, true
			prevLow = toks[i-1].low
		}
		toks[i] = grammarTok{text: w, low: low, pos: gClassify(low, prev, hasPrev, prevLow)}
	}
	trimmed := strings.TrimSpace(sentence)
	isQ := strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？")
	isExcl := strings.HasSuffix(trimmed, "!") || strings.HasSuffix(trimmed, "！")

	parts, fl, ok := gParseClause(toks, 0, len(toks), isQ, isExcl, false)
	if !ok || len(parts) == 0 {
		return gPhraseAnalysis(toks, isQ)
	}
	kind := "陈述句"
	switch {
	case fl.exclam:
		kind = "感叹句"
	case fl.whQuestion:
		kind = "特殊疑问句"
	case fl.yesNo:
		kind = "一般疑问句"
	case fl.imperative:
		kind = "祈使句"
	case isExcl:
		kind = "感叹句"
	}
	pattern := gPattern(parts)
	if pattern == "" {
		return gPhraseAnalysis(toks, isQ)
	}
	out := GrammarAnalysis{
		Kind: kind, Pattern: pattern,
		Rule:  gRuleText(kind, fl, pattern),
		Parts: parts, Tokens: make([]GrammarToken, 0, len(toks)),
	}
	for _, t := range toks {
		role, group := t.role, t.group
		if role == "" {
			role, group = "其他", GramFunction
		}
		if group == "" {
			group = GramFunction
		}
		out.Tokens = append(out.Tokens, GrammarToken{
			Text: t.text, Role: role, Group: group, Note: t.note,
		})
	}
	return out, true
}
