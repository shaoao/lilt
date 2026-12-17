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
	if tk.Sketch {
		col := withAlpha(tk.Ink, 0.45)
		if open || (active != "" && active != "all") {
			col = withAlpha(ink.text(tk), 0.62)
		}
		skOutline(b, 8, col, 1.25, skSeed("topic-btn")+float32(which)*1.7)
	}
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
			a.topicAnchor = b.Bounds()
		}
		c.Invalidate()
	}
}

// topicSheet is the subject filter beside the level chips: a compact card
// of wrapped tags that drops out of the 筛选 button, the way the site's own
// filters look. Selecting a subject filters the list at once; 所有主题
// clears it. The card fades and lifts in and leaves the page behind clear.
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
	w := min(float32(388), winW-32)
	h := min(float32(322), winH-72)
	x, y := popoverAt(a.topicAnchor, 0, 0, winW, winH, w, h)
	sheetScrim(c, tk, false, false, close)
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(14).Background(tk.Surface).Border(1, tk.Border).
			Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
		if tk.Sketch {
			panel = skFrame(panel, tk, 13)
		}
		panel.OnClick(func() {})
		design.Enter(c, panel, "topic", ui.Pose{Y: 6, Scale: 0.98, Fade: 1}, design.Cross)
		panel.Children(func() {
			ui.Column(c).FillWidth().FillHeight().Children(func() {
				ui.Row(c).FillWidth().Shrink(0).Padding(14, 14, 6, 14).AlignItems(ui.Center).Children(func() {
					text(c, "按主题筛选", design.SizeBody, 700, tk.Text)
				})
				hairline(c, tk)
				ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
					ui.Column(c).FillWidth().Padding(12, 14, 14, 14).Gap(12).Children(func() {
						ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
							for i, t := range topicChoices {
								t := t
								i := i
								on := cur == t.Key || (t.Key == "" && cur == "")
								b := ui.ButtonBase(c).Key("topic:" + itoa(i)).Height(28).PaddingX(11).
									Radius(15).Row().AlignItems(ui.Center).Gap(4).
									Cursor(ui.CursorPointer)
								b.Label(t.Name)
								fg, bg := tk.Muted, tk.Well
								if on {
									fg, bg = ink.text(tk), ink.tint
								} else if b.Hovered() {
									bg = hoverWash(tk)
								}
								b.Background(b.AnimateColor("bg", bg, design.Cross))
								if tk.Sketch {
									skOutline(b, 14, withAlpha(tk.Ink, pickFloat(0.32, 0.72, on)), 1.3,
										skSeed("topic"+itoa(i)))
								}
								pressPose(b)
								b.Children(func() {
									text(c, t.Name, design.SizeCaption, pickN(500, 700, on), fg)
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
		})
	})
}
