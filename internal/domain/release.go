package domain

// What changed, newest first. The list is short on purpose: a changelog
// nobody reads is a changelog nobody should write. Every release adds one
// entry at the top and bumps the number by one.
//
// Version is three numbers: the first two are the shape of the app, the
// last one is the build, which only ever goes up by one.

// Version is the build the learner is running.
const Version = "0.1.11"

// Change is one line of a release, tagged with what kind of work it was.
type Change struct {
	Kind string
	Text string
}

// Release is one round of work worth telling a learner about.
type Release struct {
	Version string
	Title   string
	// Category is kept for the older releases, whose lines were not
	// tagged one by one.
	Category string
	// Changes is the tagged form: 新功能, 优化, 修复.
	Changes []Change
	// Lines is the untagged form the early releases used.
	Lines []string
}

// Entries returns the release as tagged lines, giving an untagged old
// release the one tag that is always true of it.
func (r Release) Entries() []Change {
	if len(r.Changes) > 0 {
		return r.Changes
	}
	out := make([]Change, 0, len(r.Lines))
	for _, l := range r.Lines {
		out = append(out, Change{Kind: "优化", Text: l})
	}
	return out
}

// ReleaseKinds is the order a release's sections are read in.
var ReleaseKinds = []string{"新功能", "优化", "修复"}

// Releases is the whole list, newest first.
var Releases = []Release{
	{
		Version: "0.1.11",
		Title:   "顺手的细节",
		Changes: []Change{
			{"修复", "同一单词在例句里多处同时高亮的问题修复了，只点亮指针下的那一个，并且只变色，不再加下划线。"},
			{"修复", "悬停朗读需要停留片刻才出声，鼠标掠过不再误读。"},
			{"优化", "造句的词片位置固定：取走一个不会把后面的词往前推，放回去也回到原处。"},
			{"优化", "设置的开关按平台习惯重做：更小、更安静，状态只由颜色和滑块表示。"},
			{"新功能", "强调色改为弹出式调色板，分三组颜色，并记住最近用过的三个颜色。"},
			{"新功能", "复习页新增卡片堆：自动轮播、拖动翻页、方向键翻阅，用于快速浏览即将复习的词。"},
			{"优化", "配对完成时增加一道从上到下的波浪，让完成感更明确。"},
			{"优化", "退出课时改成更短的收缩淡出，且不再逐帧重建页面，回主页更快。"},
			{"修复", "到期单词顺序稳定了，不再随着重绘上下跳动。"},
		},
	},
	{
		Version: "0.1.10",
		Title:   "顺手的一课",
		Changes: []Change{
			{"优化", "造句题不再显示虚线占位，词片从点下的位置滑到句子里，拖动换位跟着光标走。"},
			{"优化", "退出确认改成居中的毛玻璃卡片，写着还剩几分钟；答满三题才会询问，退出时整页收缩淡出。"},
			{"优化", "查词卡片收起改为一次合成动画，不再逐帧重排，消失干净利落。"},
			{"优化", "复习数量在学过的词页直接可选，按钮和实际队列始终一致。"},
			{"优化", "点锁住的课时不再弹出提示，而是高亮并轻推跳级测试块。"},
			{"优化", "全部单词的词条例句支持悬停查词，词头本身不再触发。"},
			{"优化", "设置里的开关改为强调色轨道和可见的开关状态，一眼能读懂。"},
			{"修复", "去掉两种不好用的差异化题型，题型测试页同步移除。"},
			{"修复", "普通按钮不再发出声音，声音只留在答对、答错和完成课时。"},
		},
	},
	{
		Version: "0.1.9",
		Title:   "更多题型，更像玩",
		Changes: []Change{
			{"新功能", "题型测试页：一次生成全部题型，也可以逐种试玩，不计入学习记录。"},
			{"新功能", "主题强调色：六种预设加上一组调色板，主按钮、进度条和头像一起换色。"},
			{"新功能", "答题音效：答对、答错和完成课时各有一声轻提示，设置里可以关。"},
			{"新功能", "跳级测试：想直接学后面一段，先做上一段的内容测试，通过就解锁，前面的课时算学过。"},
			{"新功能", "复习数量可选 10 / 20 / 30 / 50 / 全部，并按遗忘风险挑词。"},
			{"优化", "每课题型打散随机，听写、连线、造句和句子理解不会再缺席，也不再扎堆出现。"},
			{"优化", "学习时长始终按分钟累计，进出课时、保存和退出都计时准确。"},
			{"优化", "锁定课时只开一节，点锁住的课时会指向跳级测试。"},
			{"优化", "全部单词面板更高，长词表一屏能看更多。"},
			{"修复", "课时完成页会重复加载一次的问题。"},
			{"修复", "输入答案按回车后，空格无法继续下一题的问题。"},
			{"修复", "查词卡片消失时补上了收起动画。"},
			{"修复", "查词卡片只在学习页面出现，其他页面不再弹出。"},
		},
	},
	{
		Version:  "0.1.8",
		Title:    "查得更全，课更顺",
		Category: "查词",
		Lines: []string{
			"悬停查词改成向下的卡片，鼠标能移进去看，离开才收起。",
			"going、went 这类变形也能查到原形；look after 这样的短语整条讲。",
			"复习和拼写题都能听，按 R 重听。",
			"造句的词片会从下面飞进框里，再点飞回去，框里的词可以拖动换位置。",
			"每课先认识本课的全部新词，再开始练习，句子围着这些词走。",
			"记忆曲线换成了平滑曲线，悬停能看到每一天到期多少词。",
			"学过的词整页滚动，筛选排成一行；四个熟练度用固定的颜色。",
			"全部单词每行两个，喇叭挪到词旁边；我的页显示学习了多少分钟。",
			"更新记录可以搜索和按类别看；学习记录不再提供一键清空，每次保存留一份备份。",
		},
	},
	{
		Version:  "0.1.7",
		Title:    "查词、全部词与记忆曲线",
		Category: "查词",
		Lines: []string{
			"句子、例句和单词支持悬浮查词：小窗展示音标、释义、例句与复习状态，并朗读一次（设置里可关）",
			"词书详情新增「查看全部」：高斯模糊背景里搜索整本书的单词，逐条看音标、词性、释义与例句",
			"配对与选项最多两行，溢出的字用省略号收住，版面更整齐",
			"答对答错后直接显示这个词最常用的中文意思",
			"快捷键改成键帽样式，去掉多余的 1–4 提示；修好点过喇叭后空格不再继续的问题",
			"结算页只留一个出口，重练错词页更顺、更稳",
			"统计新增「学过的词」页：搜索、筛选、按记忆状态复习",
			"复习页加入记忆曲线预测、到期分组与平均记忆保持度",
			"版本号从 0.1.7 重新开始",
		},
	},
	{
		Version:  "1.4.2",
		Title:    "词书就是文件",
		Category: "词库",
		Lines: []string{
			"词库成为第四个一级菜单：学习 / 词库 / 复习 / 统计",
			"词书变成文件：13 本书，一本书一个 JSON，放在 books 文件夹里；自己的词表放进去，重启就出现在书架上",
			"每本书有自己的详情页：词数、课数、时长、已认识、难度分布、前 12 个词、全部单元",
			"点选项就是回答：选完立刻判对错，不用再点按钮",
			"键盘可用：1–4 选答案、1–8 配对、空格检查与继续、回车检查拼写",
			"新增整句中译题：给一句英文，选出它的中文",
			"连对 5 题浮出连胜提示，结算页加连胜目标与「重练这几个错词」",
			"设置里可开「跳过已会的词」，并直接打开词书文件夹",
			"修掉：下一课会跳到别的书、课时答完出现空白页、同一课连着考同一个词、到期数三处口径不一",
			"规模：13971 个词、6594 节课、555 个单元、12547 条例句",
		},
	},
	{
		Version:  "1.4.1",
		Title:    "词库与对错",
		Category: "复习",
		Lines: []string{
			"配对题：配错一次仍算通过，不再出现「再试一次」；错过的词更早回来复习",
			"配对页去掉「4 / 4 已配对」计数，只在全部配对时留一个绿色标记",
			"复习与再练的题目在左上角标出「复习」",
			"填空题可以点喇叭再听一次整句",
			"顶栏去掉标题与经验，左上角改为返回箭头，回到上一页",
			"头像与旁边的图标同样大小",
			"今日目标改为柱状选择：四根柱子就是四档工作量",
			"新增词库页：九本词书（起步·中考·高考·四级·六级·考研·托福·雅思·GRE），各自记着学到哪一课",
			"每本词书显示已认识多少词，换书不丢进度",
			"词表扩到 11565 个词，例句 3092 条",
		},
	},
	{
		Version:  "1.4.0",
		Title:    "单元、词书与句子",
		Category: "课程",
		Lines: []string{
			"学习路径按单元展开，点单元进二级页，一单元 12 节",
			"课时不再固定 5 个词，4 到 7 个词轮换",
			"新增词书选择页：起步、中考、高考、四级、六级、考研",
			"配对题配对成功变绿并带勾，全部配对后停一拍再判分",
			"补齐例句，拼句子（把句子排好）题型真正出现",
			"顶栏改为头像与齿轮，我的与设置各走各的门",
			"修好「回到路径」崩溃，以及结算页等级晚一课",
		},
	},
	{
		Version:  "1.3.0",
		Title:    "我的",
		Category: "我的",
		Lines: []string{
			"新增个人页：等级、今日目标、十二个成就",
			"结算页在跨级时播报新等级",
		},
	},
}

// Latest is the newest release.
func Latest() Release {
	if len(Releases) == 0 {
		return Release{Version: Version}
	}
	return Releases[0]
}
