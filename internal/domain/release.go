package domain

// What changed, newest first. The list is short on purpose: a changelog
// nobody reads is a changelog nobody should write. Every release adds one
// entry at the top and bumps the number by one.
//
// Version is three numbers: the first two are the shape of the app, the
// last one is the build, which only ever goes up by one.

// Version is the build the learner is running.
const Version = "1.4.2"

// Release is one round of work worth telling a learner about.
type Release struct {
	Version string
	Title   string
	Lines   []string
}

// Releases is the whole list, newest first.
var Releases = []Release{
	{
		Version: "1.4.2",
		Title:   "词书就是文件",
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
		Version: "1.4.1",
		Title:   "词库与对错",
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
		Version: "1.4.0",
		Title:   "单元、词书与句子",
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
		Version: "1.3.0",
		Title:   "我的",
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
