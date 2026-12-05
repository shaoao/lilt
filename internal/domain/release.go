package domain

// What changed, newest first. The list is short on purpose: a changelog
// nobody reads is a changelog nobody should write. Every release adds one
// entry at the top and bumps the number by one.
//
// Version is three numbers: the first two are the shape of the app, the
// last one is the build, which only ever goes up by one.

// Version is the build the learner is running.
const Version = "1.4.0"

// Release is one round of work worth telling a learner about.
type Release struct {
	Version string
	Title   string
	Lines   []string
}

// Releases is the whole list, newest first.
var Releases = []Release{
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
