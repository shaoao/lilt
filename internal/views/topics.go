package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// topicChoices are speecher's subject tags in the order its own catalogue
// shows them, with 所有主题 first as the way to clear the filter. Both the
// online listening library and the reading library carry the same tags on
// every card, so one sheet serves both.
var topicChoices = []struct{ Key, Name string }{
	{"", "所有主题"},
	{"people", "日常生活"},
	{"home", "住房和租赁"},
	{"food", "食物和外出就餐"},
	{"services", "商店和服务"},
	{"travel", "旅行与交通"},
	{"health", "健康与医学"},
	{"sport", "体育与健身"},
	{"study", "学校与学习"},
	{"work", "工作与职位"},
	{"money", "货币与银行"},
	{"business", "商业与经济"},
	{"law", "法律与官场"},
	{"nature", "自然与闲暇"},
	{"culture", "艺术与文化"},
	{"digital", "互联网与人工智能"},
	{"tech", "科技与机械"},
	{"science", "科学与太空"},
	{"society", "社会与社区"},
}

// topicLabel is the Chinese name of one subject tag.
func topicLabel(key string) string {
	for _, t := range topicChoices {
		if t.Key == key {
			return t.Name
		}
	}
	return ""
}

// topicFilterButton is the 筛选 control beside the level chips. It carries
// the chosen subject's name when one is on, so the list says why it is
// narrowed without opening the sheet again.
func (a *App) topicFilterButton(c *ui.Context, tk design.Palette, ink listenInk, which int, active string) {
	label := "筛选"
	if active != "" && active != "all" {
		label = "筛选 · " + topicLabel(active)
	}
	open := a.topicOpen == which
	b := tap(c).Key("topic-btn:" + itoa(which)).Height(30).PaddingX(11).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := tk.Well
	fg := tk.Muted
	if open || (active != "" && active != "all") {
		bg = ink.tint
		fg = ink.text(tk)
	} else if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(label)
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.SlidersHorizontal()).FontSize(12).TextColor(fg)
		text(c, label, design.SizeCaption, 600, fg)
	})
	if b.Clicked() {
		if open {
			a.topicOpen = 0
		} else {
			a.topicOpen = which
			a.topicAt = time.Now()
		}
		c.Invalidate()
	}
}

// topicSheet is the subject filter over the shelf: the site's own topic
// chips in a small frosted sheet. Choosing one filters the list behind it;
// 所有主题 clears the filter.
func (a *App) topicSheet(c *ui.Context, tk design.Palette, ink listenInk) {
	which := a.topicOpen
	if which == 0 {
		return
	}
	close := func() { a.topicOpen = 0 }
	if c.KeyDown(ui.KeyEscape) && !c.FocusTakesText() {
		close()
		return
	}
	cur := a.listenTopic
	if which == 2 {
		cur = a.readTopic
	}
	if cur == "all" {
		cur = ""
	}
	winW, winH := c.Size()
	w := min(float32(640), winW-40)
	k := windowIn(a.topicAt, time.Time{}, false)
	sheetScrim(c, tk, false, true, close)
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left((winW - w) / 2).Top(max(40, (winH-330)/2)).
			Width(w).Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Padding(20).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(34, 34).Radius(10).Center().Shrink(0).
						Background(ink.tint).Children(func() {
						ui.Icon(c, lucide.SlidersHorizontal()).FontSize(16).
							TextColor(ink.text(tk))
					})
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, "按主题筛选", design.SizeHeadline, 700, tk.Text)
						text(c, "和 speecher.org 一样的主题分类，选一个只看这一类。",
							design.SizeMicro, 400, tk.Faint)
					})
					if _, clicked := iconButton(c, tk, lucide.X(), 14, 28, tk.Muted); clicked {
						close()
					}
				})
				hairline(c, tk)
				ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
					for i, t := range topicChoices {
						t := t
						i := i
						on := cur == t.Key || (t.Key == "" && cur == "")
						b := tap(c).Key("topic:" + itoa(i)).Height(32).PaddingX(12).Radius(10).
							Center().Cursor(ui.CursorPointer)
						pressPose(b)
						if on {
							b.Background(tk.Accent)
						} else {
							b.Background(tk.Well)
							if b.Hovered() {
								b.Background(hoverWash(tk))
							}
						}
						b.Label(t.Name)
						b.Children(func() {
							fg := tk.Muted
							if on {
								fg = tk.AccentText
							}
							text(c, t.Name, design.SizeCaption, 600, fg)
						})
						if b.Clicked() {
							a.topicOpen = 0
							if which == 1 {
								a.listenTopic = t.Key
								a.listenOnlineListScrollReset()
								a.listenOnlineKey = ""
							} else {
								a.readTopic = t.Key
								a.readLimit = 0
								a.readShelfKey = ""
							}
							c.Invalidate()
						}
					}
				})
			})
		})
	})
}
