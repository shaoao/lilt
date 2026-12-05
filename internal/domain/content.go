package domain

import (
	"strings"
)

// Word is one item of the core vocabulary.
//
// The order of the fields is the order the word is introduced in: a learner
// meets a word, hears it, sees what it means, then meets it inside a
// sentence they can already read.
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
	// Level is 1 for the most common words to 6 for the least.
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

// Unit groups lessons that teach one situation.
type Unit struct {
	Index    int
	Title    string
	Subtitle string
	Level    int
	// Book is the word list this unit belongs to.
	Book string
	// Stage is how hard the unit's words are, computed from their mean
	// frequency rank: 入门 / 常见 / 进阶 / 挑战.
	Stage   string
	Lessons []Lesson
}

// A Dict is one word list a learner can study: the hand-written opening, or
// one exam. Each book is a course of its own, laid out from its own words, so
// switching books changes the road rather than jumping around inside one.
//
// Nothing is lost by switching: a word's memory belongs to the word, not to
// the book it was met in, and a book remembers which lesson of itself was
// last finished.
type Dict struct {
	ID    string
	Title string
	Sub   string
	// Group shelves the books on the 词库 page: 起步 / 升学 / 大学 / 留学.
	Group string
	Level int

	Units   []int
	Words   int
	Lessons int
}

// words is the core vocabulary, ordered from the most needed to the least.
// Every entry is chosen so that it can be used in a sentence the same day
// it is learned: concrete, frequent, and free of idiom.
var words = []Word{
	// 1 · 打招呼
	{"hello", "həˈloʊ", "你好", "int.", 1, "Hello, how are you?", "你好，你好吗？"},
	{"hi", "haɪ", "嗨", "int.", 1, "Hi, I am Lee.", "嗨，我是李。"},
	{"bye", "baɪ", "再见", "int.", 1, "Bye, see you tomorrow.", "再见，明天见。"},
	{"thanks", "θæŋks", "谢谢", "n.", 1, "Thanks for your help.", "谢谢你的帮助。"},
	{"sorry", "ˈsɑːri", "对不起", "adj.", 1, "Sorry, I am late.", "对不起，我迟到了。"},

	// 2 · 我与你
	{"I", "aɪ", "我", "pron.", 1, "I drink coffee.", "我喝咖啡。"},
	{"you", "juː", "你", "pron.", 1, "You are my friend.", "你是我的朋友。"},
	{"we", "wiː", "我们", "pron.", 1, "We go home.", "我们回家。"},
	{"they", "ðeɪ", "他们", "pron.", 1, "They work here.", "他们在这里工作。"},
	{"he", "hiː", "他", "pron.", 1, "He is my brother.", "他是我哥哥。"},

	// 3 · 是·有·去
	{"be", "biː", "是", "v.", 1, "I want to be ready.", "我想准备好。"},
	{"have", "hæv", "有", "v.", 1, "I have a question.", "我有一个问题。"},
	{"do", "duː", "做", "v.", 1, "What do you do?", "你做什么工作？"},
	{"go", "ɡoʊ", "去", "v.", 1, "We go to the city.", "我们去城里。"},
	{"come", "kʌm", "来", "v.", 1, "Come with me.", "跟我来。"},

	// 4 · 身边物
	{"water", "ˈwɔːtər", "水", "n.", 1, "I drink water every morning.", "我每天早上喝水。"},
	{"food", "fuːd", "食物", "n.", 1, "The food is good here.", "这里的食物很好。"},
	{"coffee", "ˈkɔːfi", "咖啡", "n.", 1, "One coffee, please.", "请来一杯咖啡。"},
	{"home", "hoʊm", "家", "n.", 1, "I am at home.", "我在家。"},
	{"name", "neɪm", "名字", "n.", 1, "My name is Lee.", "我叫李。"},

	// 5 · 动作
	{"eat", "iːt", "吃", "v.", 2, "We eat at seven.", "我们七点吃饭。"},
	{"drink", "drɪŋk", "喝", "v.", 2, "I drink tea at night.", "我晚上喝茶。"},
	{"sleep", "sliːp", "睡", "v.", 2, "I sleep eight hours.", "我睡八个小时。"},
	{"work", "wɜːrk", "工作", "v.", 2, "I work from home.", "我在家工作。"},
	{"study", "ˈstʌdi", "学习", "v.", 2, "I study English every day.", "我每天学英语。"},

	// 6 · 时间
	{"morning", "ˈmɔːrnɪŋ", "早上", "n.", 2, "The morning is quiet.", "早上很安静。"},
	{"afternoon", "ˌæftərˈnuːn", "下午", "n.", 2, "I work in the afternoon.", "我下午工作。"},
	{"evening", "ˈiːvnɪŋ", "傍晚", "n.", 2, "We meet in the evening.", "我们傍晚见面。"},
	{"night", "naɪt", "夜晚", "n.", 2, "The city at night is beautiful.", "夜晚的城市很美。"},
	{"today", "təˈdeɪ", "今天", "adv.", 2, "Today is a good day.", "今天是好日子。"},

	// 7 · 家里
	{"house", "haʊs", "房子", "n.", 2, "Their house is near the water.", "他们的房子在水边。"},
	{"room", "ruːm", "房间", "n.", 2, "My room is small.", "我的房间很小。"},
	{"door", "dɔːr", "门", "n.", 2, "Please open the door.", "请开门。"},
	{"table", "ˈteɪbl", "桌子", "n.", 2, "The coffee is on the table.", "咖啡在桌上。"},
	{"chair", "tʃer", "椅子", "n.", 2, "This chair is not good.", "这把椅子不好。"},

	// 8 · 频率
	{"always", "ˈɔːlweɪz", "总是", "adv.", 2, "She is always busy.", "她总是很忙。"},
	{"usually", "ˈjuːʒuəli", "通常", "adv.", 2, "I usually walk home.", "我通常走路回家。"},
	{"sometimes", "ˈsʌmtaɪmz", "有时", "adv.", 2, "Sometimes we eat out.", "我们有时在外面吃饭。"},
	{"never", "ˈnevər", "从不", "adv.", 2, "I never drink coffee at night.", "我晚上从不喝咖啡。"},
	{"again", "əˈɡen", "再一次", "adv.", 2, "Please say it again.", "请再说一次。"},

	// 9 · 出行
	{"city", "ˈsɪti", "城市", "n.", 3, "This city is very old.", "这座城市很老。"},
	{"street", "striːt", "街道", "n.", 3, "The street is quiet at night.", "这条街晚上很安静。"},
	{"car", "kɑːr", "汽车", "n.", 3, "We go by car.", "我们开车去。"},
	{"bus", "bʌs", "公交车", "n.", 3, "The bus is late today.", "公交车今天晚点。"},
	{"train", "treɪn", "火车", "n.", 3, "I take the train to work.", "我坐火车上班。"},

	// 10 · 买卖
	{"shop", "ʃɑːp", "商店", "n.", 3, "The shop is open.", "这家店开着。"},
	{"buy", "baɪ", "买", "v.", 3, "I want to buy some food.", "我想买点吃的。"},
	{"pay", "peɪ", "付款", "v.", 3, "Can I pay by phone?", "我可以用手机付款吗？"},
	{"money", "ˈmʌni", "钱", "n.", 3, "I have no money today.", "我今天没钱。"},
	{"price", "praɪs", "价格", "n.", 3, "The price is too high.", "价格太高了。"},

	// 11 · 联系
	{"phone", "foʊn", "手机", "n.", 3, "My phone is on the table.", "我的手机在桌上。"},
	{"message", "ˈmesɪdʒ", "消息", "n.", 3, "I send you a message.", "我给你发消息。"},
	{"call", "kɔːl", "打电话", "v.", 3, "Call me in the morning.", "早上给我打电话。"},
	{"send", "send", "发送", "v.", 3, "Please send it again.", "请再发一次。"},
	{"read", "riːd", "读", "v.", 3, "I read a story at night.", "我晚上读故事。"},

	// 12 · 身边的人
	{"friend", "frend", "朋友", "n.", 3, "My friend works in the city.", "我的朋友在城里工作。"},
	{"family", "ˈfæməli", "家人", "n.", 3, "My family is small.", "我家人口不多。"},
	{"mother", "ˈmʌðər", "母亲", "n.", 3, "My mother drinks tea.", "我妈妈喝茶。"},
	{"father", "ˈfɑːðər", "父亲", "n.", 3, "My father is at home.", "我爸爸在家。"},
	{"sister", "ˈsɪstər", "姐妹", "n.", 3, "My sister studies English.", "我妹妹学英语。"},

	// 13 · 记得
	{"think", "θɪŋk", "想；认为", "v.", 4, "I think it is possible.", "我认为这是可能的。"},
	{"know", "noʊ", "知道", "v.", 4, "I know this word.", "我知道这个词。"},
	{"remember", "rɪˈmembər", "记得", "v.", 4, "I remember your name.", "我记得你的名字。"},
	{"forget", "fərˈɡet", "忘记", "v.", 4, "I forget the answer.", "我忘了答案。"},
	{"learn", "lɜːrn", "学会", "v.", 4, "We learn a new word today.", "我们今天学一个新词。"},

	// 14 · 情绪
	{"happy", "ˈhæpi", "高兴", "adj.", 4, "I am happy today.", "我今天很高兴。"},
	{"sad", "sæd", "难过", "adj.", 4, "The story is sad.", "这个故事很难过。"},
	{"tired", "ˈtaɪərd", "疲倦", "adj.", 4, "You look tired.", "你看起来很累。"},
	{"busy", "ˈbɪzi", "忙", "adj.", 4, "I am busy this morning.", "我今天早上很忙。"},
	{"afraid", "əˈfreɪd", "害怕", "adj.", 4, "I am afraid of the dark.", "我怕黑。"},

	// 15 · 连接词
	{"because", "bɪˈkɔːz", "因为", "conj.", 4, "I walk because it is near.", "我走路，因为很近。"},
	{"but", "bʌt", "但是", "conj.", 4, "It is old but good.", "它旧了，但是很好。"},
	{"and", "ænd", "和", "conj.", 4, "Coffee and water, please.", "请给我咖啡和水。"},
	{"or", "ɔːr", "或者", "conj.", 4, "Tea or coffee?", "茶还是咖啡？"},
	{"so", "soʊ", "所以", "conj.", 4, "It is late, so I go home.", "太晚了，所以我回家。"},

	// 16 · 形容
	{"good", "ɡʊd", "好的", "adj.", 4, "This is a good day.", "这是美好的一天。"},
	{"bad", "bæd", "坏的", "adj.", 4, "The food is not bad.", "食物还不错。"},
	{"easy", "ˈiːzi", "容易的", "adj.", 4, "The question is easy.", "这个问题很简单。"},
	{"hard", "hɑːrd", "难的", "adj.", 4, "English is hard but fun.", "英语难但有趣。"},
	{"new", "nuː", "新的", "adj.", 4, "I have a new phone.", "我有一部新手机。"},

	// 17 · 计量
	{"hour", "ˈaʊər", "小时", "n.", 5, "I wait for an hour.", "我等了一个小时。"},
	{"minute", "ˈmɪnɪt", "分钟", "n.", 5, "Wait a minute, please.", "请等一下。"},
	{"week", "wiːk", "周", "n.", 5, "I study five days a week.", "我每周学习五天。"},
	{"month", "mʌnθ", "月", "n.", 5, "The price changes every month.", "价格每月都变。"},
	{"year", "jɪr", "年", "n.", 5, "I work here for a year.", "我在这里工作一年了。"},

	// 18 · 动起来
	{"start", "stɑːrt", "开始", "v.", 5, "We start at nine.", "我们九点开始。"},
	{"finish", "ˈfɪnɪʃ", "完成", "v.", 5, "I finish work at six.", "我六点下班。"},
	{"wait", "weɪt", "等待", "v.", 5, "Wait for me here.", "在这里等我。"},
	{"meet", "miːt", "见面", "v.", 5, "Let us meet tomorrow.", "我们明天见吧。"},
	{"leave", "liːv", "离开", "v.", 5, "I leave home at eight.", "我八点离开家。"},

	// 19 · 程度
	{"very", "ˈveri", "很", "adv.", 5, "The water is very cold.", "水很凉。"},
	{"really", "ˈriːəli", "真的", "adv.", 5, "I really like this story.", "我真的很喜欢这个故事。"},
	{"too", "tuː", "太", "adv.", 5, "It is too late now.", "现在太晚了。"},
	{"almost", "ˈɔːlmoʊst", "几乎", "adv.", 5, "I am almost ready.", "我快准备好了。"},
	{"still", "stɪl", "仍然", "adv.", 5, "He is still at work.", "他还在工作。"},

	// 20 · 方位
	{"here", "hɪr", "这里", "adv.", 5, "Come here, please.", "请到这里来。"},
	{"there", "ðer", "那里", "adv.", 5, "The shop is over there.", "商店在那边。"},
	{"near", "nɪr", "近", "adj.", 5, "My home is near the city.", "我家离城市很近。"},
	{"far", "fɑːr", "远", "adj.", 5, "The station is not far.", "车站不远。"},
	{"left", "left", "左边", "adj.", 5, "Turn left at the door.", "在门口左转。"},

	// 21 · 判断
	{"important", "ɪmˈpɔːrtnt", "重要的", "adj.", 6, "This is an important question.", "这是一个重要的问题。"},
	{"different", "ˈdɪfrənt", "不同的", "adj.", 6, "Every city is different.", "每座城市都不同。"},
	{"possible", "ˈpɑːsəbl", "可能的", "adj.", 6, "It is possible today.", "今天有可能。"},
	{"true", "truː", "真的", "adj.", 6, "The story is true.", "这个故事是真的。"},
	{"sure", "ʃʊr", "确定的", "adj.", 6, "Are you sure?", "你确定吗？"},

	// 22 · 行动
	{"try", "traɪ", "尝试", "v.", 6, "Try again tomorrow.", "明天再试一次。"},
	{"help", "help", "帮助", "v.", 6, "Can you help me?", "你能帮我吗？"},
	{"show", "ʃoʊ", "展示", "v.", 6, "Show me the word.", "把这个词给我看。"},
	{"keep", "kiːp", "保持", "v.", 6, "Keep the door open.", "让门开着。"},
	{"open", "ˈoʊpən", "打开", "adj.", 6, "The shop is open now.", "商店现在开着。"},

	// 23 · 数量
	{"many", "ˈmeni", "许多", "adj.", 6, "Many people work here.", "很多人在这里工作。"},
	{"few", "fjuː", "少", "adj.", 6, "Few people know this word.", "很少人知道这个词。"},
	{"all", "ɔːl", "全部", "adj.", 6, "All the food is good.", "所有食物都很好。"},
	{"some", "sʌm", "一些", "adj.", 6, "I buy some coffee.", "我买了一些咖啡。"},
	{"more", "mɔːr", "更多", "adj.", 6, "I want more time.", "我想要更多时间。"},

	// 24 · 语言
	{"question", "ˈkwestʃən", "问题", "n.", 6, "I have a question.", "我有一个问题。"},
	{"answer", "ˈænsər", "答案", "n.", 6, "The answer is easy.", "答案很简单。"},
	{"story", "ˈstɔːri", "故事", "n.", 6, "She reads a story at night.", "她晚上读故事。"},
	{"word", "wɜːrd", "单词", "n.", 6, "This word is new to me.", "这个词对我很新。"},
	{"English", "ˈɪŋɡlɪʃ", "英语", "n.", 6, "I study English every day.", "我每天学英语。"},
}

// Units is the course: six situations, four lessons each, five words a
// lesson. The path the learner walks is this list, in order.
var Units = []Unit{
	{Index: 1, Title: "开口", Subtitle: "第一句话", Level: 1, Lessons: []Lesson{
		{ID: "u1l1", Title: "打招呼", Sub: "hi, thanks, sorry", Words: []string{"hello", "hi", "bye", "thanks", "sorry"}},
		{ID: "u1l2", Title: "我与你", Sub: "I, you, we", Words: []string{"I", "you", "we", "they", "he"}},
		{ID: "u1l3", Title: "是·有·去", Sub: "be, have, go", Words: []string{"be", "have", "do", "go", "come"}},
		{ID: "u1l4", Title: "身边物", Sub: "water, coffee, home", Words: []string{"water", "food", "coffee", "home", "name"}},
	}},
	{Index: 2, Title: "日常", Subtitle: "一天的样子", Level: 2, Lessons: []Lesson{
		{ID: "u2l1", Title: "动作", Sub: "eat, sleep, work", Words: []string{"eat", "drink", "sleep", "work", "study"}},
		{ID: "u2l2", Title: "时间", Sub: "morning, night", Words: []string{"morning", "afternoon", "evening", "night", "today"}},
		{ID: "u2l3", Title: "家里", Sub: "house, room, door", Words: []string{"house", "room", "door", "table", "chair"}},
		{ID: "u2l4", Title: "频率", Sub: "always, never", Words: []string{"always", "usually", "sometimes", "never", "again"}},
	}},
	{Index: 3, Title: "城市", Subtitle: "走出门口", Level: 3, Lessons: []Lesson{
		{ID: "u3l1", Title: "出行", Sub: "car, bus, train", Words: []string{"city", "street", "car", "bus", "train"}},
		{ID: "u3l2", Title: "买卖", Sub: "shop, buy, pay", Words: []string{"shop", "buy", "pay", "money", "price"}},
		{ID: "u3l3", Title: "联系", Sub: "phone, message", Words: []string{"phone", "message", "call", "send", "read"}},
		{ID: "u3l4", Title: "身边的人", Sub: "friend, family", Words: []string{"friend", "family", "mother", "father", "sister"}},
	}},
	{Index: 4, Title: "想法", Subtitle: "说出来", Level: 4, Lessons: []Lesson{
		{ID: "u4l1", Title: "记得", Sub: "think, know, learn", Words: []string{"think", "know", "remember", "forget", "learn"}},
		{ID: "u4l2", Title: "情绪", Sub: "happy, tired", Words: []string{"happy", "sad", "tired", "busy", "afraid"}},
		{ID: "u4l3", Title: "连接", Sub: "because, but, so", Words: []string{"because", "but", "and", "or", "so"}},
		{ID: "u4l4", Title: "形容", Sub: "good, hard, new", Words: []string{"good", "bad", "easy", "hard", "new"}},
	}},
	{Index: 5, Title: "节奏", Subtitle: "时间与方向", Level: 5, Lessons: []Lesson{
		{ID: "u5l1", Title: "计量", Sub: "hour, week, year", Words: []string{"hour", "minute", "week", "month", "year"}},
		{ID: "u5l2", Title: "动起来", Sub: "start, wait, leave", Words: []string{"start", "finish", "wait", "meet", "leave"}},
		{ID: "u5l3", Title: "程度", Sub: "very, almost", Words: []string{"very", "really", "too", "almost", "still"}},
		{ID: "u5l4", Title: "方位", Sub: "here, near, far", Words: []string{"here", "there", "near", "far", "left"}},
	}},
	{Index: 6, Title: "成句", Subtitle: "连成片", Level: 6, Lessons: []Lesson{
		{ID: "u6l1", Title: "判断", Sub: "important, true", Words: []string{"important", "different", "possible", "true", "sure"}},
		{ID: "u6l2", Title: "行动", Sub: "try, help, keep", Words: []string{"try", "help", "show", "keep", "open"}},
		{ID: "u6l3", Title: "数量", Sub: "many, few, more", Words: []string{"many", "few", "all", "some", "more"}},
		{ID: "u6l4", Title: "语言", Sub: "word, answer", Words: []string{"question", "answer", "story", "word", "English"}},
	}},
}

// byID indexes the vocabulary for lookup by headword.
var byID = map[string]*Word{}

// pools index the vocabulary by level and by part of speech, so a multiple
// choice can offer three plausible wrong answers without walking eleven
// thousand words: planning a lesson of thirteen questions used to cost a few
// milliseconds, and a review of twenty words cost a tenth of a second.
var (
	poolsByLevel [7][]Word
	poolsByPOS   [7]map[string][]Word
)

// byLesson indexes lessons for lookup by id.
var byLesson = map[string]*Lesson{}

// allLessons is the path flattened once, because the path is walked on every
// frame and the course is long enough that rebuilding it would show.
var allLessons []Lesson

// dicts is every word list, built once beside the course.
var dicts []Dict

// wordBooks and wordRank are what the dictionary knows about a word beyond
// what a lesson shows: which lists it belongs to, and how often people use
// it. They are kept beside the vocabulary rather than inside it so a Word
// stays exactly what a screen needs to draw.
var (
	wordBooks = map[string][]string{}
	wordRank  = map[string]int{}
)

// lessonsByBook indexes the course by the book that owns it, so the path can
// ask a book for its lessons instead of scanning nine of them.
var lessonsByBook = map[string][]Lesson{}

func init() {
	mergeVocab()
	for i := range words {
		w := &words[i]
		byID[w.EN] = w
	}
	buildPools()
	mergeIntro()
	buildCourse()
	for u := range Units {
		unit := &Units[u]
		if unit.Book == "" {
			unit.Book = BookIntro
		}
		for l := range unit.Lessons {
			lesson := &unit.Lessons[l]
			lesson.Unit = unit.Index
			lesson.Level = unit.Level
			byLesson[lesson.ID] = lesson
			lessonsByBook[unit.Book] = append(lessonsByBook[unit.Book], *lesson)
		}
		allLessons = append(allLessons, unit.Lessons...)
	}
	dicts = buildDicts()
}

// The two kinds of book id: the opening the app writes itself, and one per
// exam list of the dictionary core.
const (
	BookIntro = "intro"
)

// dictSpecs are the word books, in the order the 词库 page shelves them: the
// opening a first evening needs, the school exams, the university ones, and
// the two people study for going abroad.
var dictSpecs = []struct {
	ID    string
	Title string
	Sub   string
	Group string
	Level int
}{
	{BookIntro, "起步", "手写开口课：打招呼、日常、城市、想法", "起步", 1},
	{"zk", "中考核心", "初中三年最该先认识的词", "升学", 1},
	{"gk", "高考核心", "高考阅读与写作的主力词", "升学", 2},
	{"cet4", "四级核心", "四级真题里反复出现的那一批", "大学", 3},
	{"cet6", "六级核心", "六级与长文阅读的门槛", "大学", 4},
	{"ky", "考研核心", "考研阅读的常客", "升学", 5},
	{"toefl", "托福核心", "托福听读的学术词汇", "留学", 6},
	{"ielts", "雅思核心", "雅思写作与口语的高频词", "留学", 6},
	{"gre", "GRE 核心", "填空与阅读里的硬词", "进阶", 6},
}

// buildDicts groups the units by the book they belong to, in path order.
func buildDicts() []Dict {
	out := make([]Dict, 0, len(dictSpecs))
	index := map[string]int{}
	for _, spec := range dictSpecs {
		out = append(out, Dict{
			ID: spec.ID, Title: spec.Title, Sub: spec.Sub,
			Group: spec.Group, Level: spec.Level,
		})
		index[spec.ID] = len(out) - 1
	}
	for _, u := range Units {
		i, ok := index[u.Book]
		if !ok {
			continue
		}
		out[i].Units = append(out[i].Units, u.Index)
		out[i].Lessons += len(u.Lessons)
		for _, l := range u.Lessons {
			out[i].Words += len(l.Words)
		}
	}
	return out
}

// Dicts lists every word list the learner can choose from, shelved in the
// order they are usually studied.
func Dicts() []Dict { return dicts }

// DictByID returns one word list by id.
func DictByID(id string) (Dict, bool) {
	for _, d := range dicts {
		if d.ID == id {
			return d, true
		}
	}
	return Dict{}, false
}

// DictOf is the word list a unit belongs to.
func DictOf(u Unit) (Dict, bool) { return DictByID(u.Book) }

// LessonsIn lists one book's lessons in the order it walks them, which is the
// list the path and the next lesson both read. It is kept beside the course
// because the whole record is nine books deep and a per-frame scan of all of
// them would be work thrown away.
func LessonsIn(book string) []Lesson { return lessonsByBook[book] }

// WordCount is how many words the vocabulary holds, across every book.
func WordCount() int { return len(words) }

// TotalLessons is how many sittings every book adds up to.
func TotalLessons() int { return len(allLessons) }

// unitWords is how many words a unit teaches.
func unitWords(u Unit) int {
	n := 0
	for _, l := range u.Lessons {
		n += len(l.Words)
	}
	return n
}

// stageOf labels a unit by how hard its words are, computed from the mean
// frequency rank of what it teaches. A learner deciding what to do with
// twenty minutes should not have to open a unit to find out whether it is an
// easy one.
func stageOf(meanRank float64) string {
	switch {
	case meanRank <= 900:
		return "入门"
	case meanRank <= 2800:
		return "常见"
	case meanRank <= 8000:
		return "进阶"
	default:
		return "挑战"
	}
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

// mergeVocab adds the dictionary core behind the hand-written words. The
// hand-written entry wins where both have the same headword: it is the one
// with a sentence, and a sentence is what the harder questions are made of.
func mergeVocab() {
	core := loadVocab()
	if len(core) == 0 {
		return
	}
	seen := make(map[string]bool, len(words)+len(core))
	for i := range words {
		seen[words[i].EN] = true
	}
	for _, w := range core {
		if seen[w.EN] {
			continue
		}
		seen[w.EN] = true
		words = append(words, w)
	}
}

// mergeIntro regroups the hand-written opening into units of twelve lessons,
// the same size as every other unit. The opening is written as six small
// situations, which is how it was written, not how it is walked: a unit is
// what a week of evenings adds up to.
func mergeIntro() {
	const per = 12
	var all []Lesson
	for _, u := range Units {
		all = append(all, u.Lessons...)
	}
	titles := []string{"开口与日常", "城市与想法"}
	subs := []string{"打招呼、我与你、身边物", "出行、买卖、身边的人"}
	Units = nil
	for i := 0; i*per < len(all); i++ {
		end := min((i+1)*per, len(all))
		k := min(i, len(titles)-1)
		u := Unit{
			Index: i + 1,
			Title: titles[k],
			Level: 1,
			Stage: "起步",
			Book:  BookIntro,
		}
		u.Lessons = all[i*per : end]
		u.Subtitle = "第 " + itoaDomain(i*per+1) + "–" + itoaDomain(end) + " 课 · " +
			itoaDomain(len(u.Lessons)) + " 节 · " + subs[k]
		Units = append(Units, u)
	}
}

// buildCourse lays every word book out as lessons, after the hand-written
// opening.
//
// A lesson is four to seven words, never the same length twice in a row: a
// fixed five makes every sitting feel the same size, and the point of a
// lesson is that it fits the minute the learner actually has. Inside a book
// the words are taken in frequency order — the words people actually use
// soonest come first — and twelve lessons make a unit, so a unit lasts a week
// rather than an afternoon.
//
// Each book is built from its own list, which is why a learner can switch
// from 中考 to 四级 without walking the same road again: the second book is a
// different road.
func buildCourse() {
	const perUnit = 12
	// The lengths lessons cycle through. Five is the resting size; the
	// short ones are for a tired evening, the long ones for a free hour.
	sizes := []int{4, 5, 6, 5, 7, 4, 6, 5, 5, 6, 4, 7}

	// The opening is already on the path, so its lessons hold the first
	// unit numbers: nothing here can see allLessons yet, it is built after.
	unitIndex := len(Units)

	lists := wordLists()
	for _, spec := range dictSpecs {
		if spec.ID == BookIntro {
			continue
		}
		list := lists[spec.ID]
		if len(list) == 0 {
			continue
		}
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
			// A last lesson of one or two words is not a lesson; it
			// joins the one before it instead.
			if size < 4 {
				if unit != nil && len(unit.Lessons) > 0 {
					last := &unit.Lessons[len(unit.Lessons)-1]
					for _, w := range list[i:] {
						last.Words = append(last.Words, w.EN)
					}
					last.Sub = strings.Join(last.Words[:min(3, len(last.Words))], " · ")
				}
				break
			}
			chunk := list[i : i+size]
			if unit == nil || len(unit.Lessons) >= perUnit {
				unitIndex++
				part++
				Units = append(Units, Unit{
					Index: unitIndex,
					Title: spec.Title + " · 第 " + itoaDomain(part) + " 段",
					Level: spec.Level,
					Book:  spec.ID,
				})
				unit = &Units[len(Units)-1]
				uSum, uN = 0, 0
			}
			own++
			ids := make([]string, 0, len(chunk))
			sum := 0
			for _, w := range chunk {
				ids = append(ids, w.EN)
				sum += wordRank[w.EN]
			}
			unit.Lessons = append(unit.Lessons, Lesson{
				ID:    spec.ID + pad4(own),
				Title: "第 " + itoaDomain(own) + " 课",
				Sub:   strings.Join(ids[:min(3, len(ids))], " · "),
				Words: ids,
			})
			uSum += sum
			uN += len(chunk)
			unit.Stage = stageOf(float64(uSum) / float64(max(1, uN)))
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

// wordLists splits the vocabulary into the books it belongs to, keeping the
// order the words are stored in, which is frequency order.
func wordLists() map[string][]Word {
	out := make(map[string][]Word, len(dictSpecs))
	for _, w := range words {
		for _, b := range wordBooks[w.EN] {
			out[b] = append(out[b], w)
		}
	}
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

// Lookup returns the word with that headword.
func Lookup(term string) (Word, bool) {
	w, ok := byID[term]
	if !ok {
		return Word{}, false
	}
	return *w, true
}

// MustWord returns the word with that headword, or an empty one.
func MustWord(term string) Word {
	w, _ := Lookup(term)
	return w
}

// Lesson returns the lesson with that id.
func LessonByID(id string) (Lesson, bool) {
	l, ok := byLesson[id]
	if !ok {
		return Lesson{}, false
	}
	return *l, true
}

// AllLessons lists every lesson in the order the path shows them.
func AllLessons() []Lesson {
	return allLessons
}

// LessonIndex is the lesson's place along the whole path, from zero.
func LessonIndex(id string) int {
	for i, l := range AllLessons() {
		if l.ID == id {
			return i
		}
	}
	return -1
}

// NextLesson is the lesson after the one with that id.
func NextLesson(id string) (Lesson, bool) {
	all := AllLessons()
	for i, l := range all {
		if l.ID == id && i+1 < len(all) {
			return all[i+1], true
		}
	}
	return Lesson{}, false
}

// Tokens splits a sentence into the words a learner can tap, keeping
// punctuation attached so a sentence built from them reads correctly.
func Tokens(sentence string) []string {
	return strings.Fields(sentence)
}

// buildPools fills the indexes the distractors are drawn from.
func buildPools() {
	for lv := range poolsByPOS {
		poolsByPOS[lv] = map[string][]Word{}
	}
	for _, w := range words {
		lv := min(max(w.Level, 1), 6)
		poolsByLevel[lv] = append(poolsByLevel[lv], w)
		poolsByPOS[lv][w.POS] = append(poolsByPOS[lv][w.POS], w)
	}
}

// Distractors picks words from the same part of speech and a nearby level,
// which is what makes a wrong option plausible rather than obviously wrong.
//
// Three pools, each tried in turn: the same part of speech at the same level,
// then the same level at all, then the whole vocabulary. The pools are
// indexed, and a stride through one picks a spread of choices rather than a
// cluster, so the same seed always draws the same options — which is what
// lets the view rebuild a question on every frame without the answers moving
// under the learner's hand.
func Distractors(w Word, n int, seed int) []Word {
	lv := min(max(w.Level, 1), 6)
	tries := [][]Word{
		poolsByPOS[lv][w.POS],
		poolsByLevel[lv],
		words,
	}
	for _, pool := range tries {
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	// Nothing indexed was wide enough, which only happens at the very
	// edges of the vocabulary; widen by level until something fits.
	for _, delta := range []int{1, 2, 6} {
		var pool []Word
		for l := max(1, lv-delta); l <= min(6, lv+delta); l++ {
			pool = append(pool, poolsByLevel[l]...)
		}
		if out := sample(pool, w, n, seed); len(out) == n {
			return out
		}
	}
	return nil
}

// sample walks a pool with a stride and keeps the first n words that are not
// the answer itself and do not share its gloss.
func sample(pool []Word, w Word, n int, seed int) []Word {
	size := len(pool)
	if size < n {
		return nil
	}
	out := make([]Word, 0, n)
	start := (seed*7 + 3) % size
	step := 1 + (seed*13+5)%max(1, size-1)
	seen := map[string]bool{w.EN: true}
	for k := 0; k < size && len(out) < n; k++ {
		o := pool[(start+k*step)%size]
		if seen[o.EN] || o.ZH == w.ZH {
			continue
		}
		seen[o.EN] = true
		out = append(out, o)
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
