package views

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/sfx"
)

// 打字 is the third app in the window: a keyboard room rather than a lesson.
// It takes the words the learner already owns — the lesson in front of them,
// the book they chose, or the queue that is due — and asks for them at typing
// speed. Nothing here grades memory: the typing record is kept apart from
// FSRS, because fast hands and a good memory are two different skills, and a
// typing round should never quietly rewrite what the scheduler believes.
//
// The shape is the same as the other two apps: a shelf, a round, and a result.
// The shelf is where the choices are, the round is a single line of focused
// work, and the result is the one place that shows what the hands just did.

// typingModeNames are the stored names of the three modes, in order.
var typingModeNames = []string{"word", "sentence", "dictation"}

// typingModeTitles are what the shelf calls them.
var typingModeTitles = []string{"单词", "句子", "听写"}

// typingModeNotes are the one line under each mode.
var typingModeNotes = []string{
	"看中文，敲出英文",
	"照着句子打，练节奏",
	"听一个词，再写下来",
}

// typingModeIcons gives each mode its mark.
var typingModeIcons = []*ui.SVG{
	lucide.Keyboard(),
	lucide.TextCursorInput(),
	lucide.Headphones(),
}

// typingSourceNames are the stored names of the three word sources.
var typingSourceNames = []string{"lesson", "book", "due"}

// typingSourceTitles are what the chips say.
var typingSourceTitles = []string{"本课", "当前词书", "到期复习"}

// typingSourceIcons give each source its mark on the shelf tile.
var typingSourceIcons = []*ui.SVG{
	lucide.BookOpen(),
	lucide.Library(),
	lucide.CalendarClock(),
}

// typingCounts are the lengths a round offers.
var typingCounts = []int{10, 20, 30}

// typingItem is one prompt of a round. The answer is what must end up in the
// field; the prompt is what the learner is given; Say is what the voice reads
// in dictation or when a speaker is tapped.
type typingItem struct {
	Word   string
	Answer string
	Prompt string
	// Gloss is the word's own Chinese meaning, which stays the same across
	// modes: the pair at the top of the page needs it even when the prompt
	// itself is a sentence translation.
	Gloss string
	// POS, Example and ExampleZH are for the round's word list: the sheet
	// shows what this sitting is made of, not only what is being typed now.
	POS       string
	Example   string
	ExampleZH string
	Sub       string
	IPA       string
	Say       string
}

// typingPage draws whichever of the app's three pages is showing.
func (a *App) typingPage(c *ui.Context, tk design.Palette) {
	a.pollTicketSave(c)
	page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key("type·" + itoa(a.typingView))
	design.PageIn(c, page, 1, a.typingView)
	page.Children(func() {
		switch a.typingView {
		case 1:
			a.typingRound(c, tk)
		case 2:
			a.typingResult(c, tk)
		default:
			a.typingShelf(c, tk)
		}
	})
	if a.typingView == 1 {
		a.typingSettings(c, tk)
	}
	if a.typingView == 2 {
		a.typingTicket(c, tk)
	}
	if a.typingView == 0 {
		a.typingBookPanel(c, tk)
	}
}

// typingShelf is the front page: choose a mode and a source, see how the hands
// have been doing, and start.
func (a *App) typingShelf(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.typingScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(860).PaddingX(28).PaddingTop(24).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				sketchPageTitle(c, tk, "打字", sketchPencil, 50, 19, -4)
				text(c, "把认识的词，用键盘写出来。", design.SizeCallout, 400, tk.Muted)
			})

			a.typingHero(c, tk)
			a.typingModeRow(c, tk)
			a.typingChoices(c, tk)
			a.typingStatsRow(c, tk)
			text(c, "打对的词会作为一次复习记入记忆安排；错词会回到复习里再出现。",
				design.SizeMicro, 400, tk.Faint).AlignSelf(ui.Center)
		})
	})
}

// typingHero is the one card that starts a round: what the next sitting will
// be, and the button that begins it. A learner should not have to read the
// page to know what pressing it does.
func (a *App) typingHero(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(22).Row().AlignItems(ui.Center).Gap(18)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Box(c).Size(54, 54).Radius(15).Center().Background(tk.Accent).Shrink(0).
			Children(func() {
				ui.Icon(c, lucide.Keyboard()).FontSize(26).TextColor(tk.AccentText)
			})
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			text(c, "下一组", design.SizeMicro, 600, tk.Faint)
			text(c, a.typingPlanLine(), design.SizeHeadline, 700, tk.Text).
				MaxLines(2).Ellipsis("…")
			parts := make([]string, 0, 2)
			if best := a.Prog.TypingBestWPM(); best > 0 {
				parts = append(parts, "最佳 "+itoa(int(math.Round(best)))+" WPM")
			}
			if today := a.typingTodayChars(); today > 0 {
				parts = append(parts, "今天已打 "+itoa(today)+" 字符")
			}
			if len(parts) == 0 {
				parts = append(parts, "按开始，第一个词就会出现在屏幕中央")
			}
			text(c, strings.Join(parts, " · "), design.SizeCaption, 400, tk.Muted)
		})
		btn, clicked := primary(c, tk, "开始一组", true)
		btn.Height(46).PaddingX(22).Shrink(0)
		if clicked {
			a.typingStart()
		}
	})
}

// typingPlanLine says what pressing 开始 will actually use.
func (a *App) typingPlanLine() string {
	source := typingSourceTitles[a.typingSource]
	if a.typingSource == 0 {
		if l, ok := a.typingLesson(); ok {
			source = l.Title
		}
	} else if a.typingSource == 1 {
		title := "当前词书"
		if d, ok := domain.DictByID(a.typingBook()); ok {
			title = d.Title
		}
		if total := domain.TypingGroupCount(a.typingBook(), a.typingCount); total > 0 {
			source = "第 " + itoa(a.Prog.TypingNextGroup(a.typingBook(), a.typingCount)+1) + "/" +
				itoa(total) + " 组 · " + title
		} else {
			source = title
		}
	} else {
		source = "到期复习 · " + itoa(a.Prog.DueCount(time.Now())) + " 个词"
	}
	return itoa(a.typingCount) + " 个 · " + typingModeTitles[a.typingMode] + " · " + source
}

// typingGroupProgressLine is the whole-book progress on the shelf: just the
// group the hands will pick up next. The group picker itself lives in the
// round's 本组词 sheet, so the front page stays quiet.
func (a *App) typingGroupProgressLine() string {
	book := a.typingBook()
	total := domain.TypingGroupCount(book, a.typingCount)
	if total == 0 {
		return "尚未分组"
	}
	if a.Prog.TypingGroupDoneCount(book, a.typingCount) >= total {
		return "全部打完"
	}
	return "第 " + itoa(a.Prog.TypingNextGroup(book, a.typingCount)+1) + " / " + itoa(total) + " 组"
}

// typingModeRow is three cards: the modes are different enough to deserve
// their own shape, and the chosen one is a filled card rather than a radio.
func (a *App) typingModeRow(c *ui.Context, tk design.Palette) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
		for i := range typingModeTitles {
			a.typingModeCard(c, tk, i)
		}
	})
}

func (a *App) typingModeCard(c *ui.Context, tk design.Palette, mode int) {
	on := a.typingMode == mode
	btn := ui.ButtonBase(c).Key("type-mode:" + itoa(mode)).Grow(1).Basis(0).
		Padding(14).Radius(design.RadiusCard).Row().AlignItems(ui.Center).Gap(11).
		Cursor(ui.CursorPointer)
	bg := tk.Surface
	if on {
		bg = withAlpha(tk.Accent, 0.10)
	}
	if btn.Hovered() && !on {
		bg = tk.Well
	}
	btn.Background(btn.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		// Each mode is a little drawn card; the chosen one is gone over
		// twice and sits a touch higher on its pencil shadow.
		if on {
			btn = skFrameStrong(btn, tk, 17)
		} else {
			btn = skFrame(btn, tk, 17)
		}
	}
	pressPose(btn)
	btn.Children(func() {
		tile := ui.Box(c).Size(34, 34).Radius(9).Center().Shrink(0).
			Background(pickColor(on, tk.Accent, tk.Well))
		if tk.Sketch {
			if on {
				tile.Draw(func(p *ui.Painter, r ui.Rect) {
					skHatch(p, r, 8, 4.4, ui.RGBA(252, 247, 238, 0.26), skSeed(typingModeTitles[mode]))
				})
			}
			skOutline(tile, 8, pickColor(on, withAlpha(tk.Ink, 0.78), withAlpha(tk.Ink, 0.42)), 1.45,
				skSeed(typingModeTitles[mode])+3.1)
		}
		tile.Children(func() {
			ui.Icon(c, typingModeIcons[mode]).FontSize(17).
				TextColor(pickColor(on, tk.AccentText, tk.Muted))
		})
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			text(c, typingModeTitles[mode], design.SizeBody, 650, tk.Text)
			text(c, typingModeNotes[mode], design.SizeCaption, 400, tk.Muted).
				MaxLines(1).Ellipsis("…")
		})
		if on {
			dot := ui.Box(c).Size(18, 18).Radius(9).Center().Shrink(0).
				Background(tk.Accent)
			if tk.Sketch {
				skOutline(dot, 8, withAlpha(tk.Ink, 0.8), 1.4, skSeed(typingModeTitles[mode])+6.6)
			}
			dot.Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(11).TextColor(tk.AccentText)
			})
		}
	})
	if btn.Clicked() && !on {
		a.typingMode = mode
		a.Prog.Settings.TypingMode = mode
		a.save()
	}
}

// typingChoices is the sitting's two choices, as a small control panel: where
// the words come from, set as three tiles that carry the size of their pool,
// then how long the round is, as a row of short pills. The old long segmented
// bars made every option look equally far away; tiles let the eye pick a
// source first and read its size in the same glance.
func (a *App) typingChoices(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(20).Gap(16)
	design.RiseIn(c, box)
	box.Children(func() {
		text(c, "这一组", design.SizeHeadline, 650, tk.Text)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
			for i := range typingSourceTitles {
				a.typingSourceTile(c, tk, i)
			}
		})
		if a.typingSource != 2 {
			a.typingBookRow(c, tk)
		}
		if tk.Sketch {
			skRule(c, tk)
		} else {
			ui.Box(c).Height(1).FillWidth().Background(tk.Border)
		}
		if a.typingSource == 1 {
			// 主界面只说打到第几组；组号按钮放在「本组词」里。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				text(c, "当前进度", design.SizeCaption, 600, tk.Muted)
				ui.Spacer(c).Grow(1)
				text(c, a.typingGroupProgressLine(), design.SizeCaption, 500, tk.Faint)
			})
		}
		if a.typingSource != 2 {
			// 本课与当前词书共用同一套每组词数；三个预设和一个自定义
			// 输入框放在同一行，自定义只要在框里敲数字即可。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				text(c, "每组多长", design.SizeCaption, 600, tk.Muted)
				ui.Spacer(c).Grow(1)
				for i, n := range typingCounts {
					a.typingLengthPill(c, tk, i, n)
				}
				a.typingCustomCount(c, tk)
			})
		}
	})
}

// typingSourceTile is one source: its icon, name and the size behind it. The
// chosen tile is a quiet wash with an accent hairline, not a black bar.
func (a *App) typingSourceTile(c *ui.Context, tk design.Palette, i int) {
	on := a.typingSource == i
	b := ui.ButtonBase(c).Key("type-src-" + itoa(i)).Grow(1).Basis(0).
		Padding(13).Radius(14).Row().AlignItems(ui.Center).Gap(10).
		Cursor(ui.CursorPointer)
	b.Label(typingSourceTitles[i])
	bg := tk.Well
	if on {
		bg = withAlpha(tk.Accent, 0.10)
	} else if b.Hovered() {
		bg = withAlpha(tk.Ink, 0.05)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Border(1, pickColor(on, withAlpha(tk.Accent, 0.45), ui.Transparent))
	if tk.Sketch {
		if on {
			b = skFrameStrong(b, tk, 15)
		} else {
			b = skFrame(b, tk, 15)
		}
	}
	pressPose(b)
	b.Children(func() {
		tile := ui.Box(c).Size(32, 32).Radius(9).Center().Shrink(0).
			Background(pickColor(on, tk.Accent, tk.Surface))
		if tk.Sketch {
			skOutline(tile, 8, pickColor(on, withAlpha(tk.Ink, 0.72), withAlpha(tk.Ink, 0.40)), 1.35,
				skSeed(typingSourceTitles[i])+1.9)
		}
		tile.Children(func() {
			ui.Icon(c, typingSourceIcons[i]).FontSize(16).
				TextColor(pickColor(on, tk.AccentText, tk.Muted))
		})
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, typingSourceTitles[i], design.SizeCaption, 650, tk.Text).
				MaxLines(1).Ellipsis("…")
			text(c, a.typingSourceMeta(i), design.SizeMicro, 400,
				pickColor(on, tk.Accent, tk.Faint)).MaxLines(1).Ellipsis("…")
		})
		if on {
			ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Accent).Shrink(0)
		}
	})
	if b.Clicked() && !on {
		a.typingSource = i
		a.Prog.Settings.TypingSource = i
		a.Prog.Settings.TypingSourceSet = true
		a.save()
	}
}

// typingBookRow is the typing app's own book, separate from the path's: the
// hands may practise a list the lessons have already left.
func (a *App) typingBookRow(c *ui.Context, tk design.Palette) {
	d, ok := domain.DictByID(a.typingBook())
	title := "入门词表"
	count := ""
	if ok {
		title, count = d.Title, itoa(d.Words)+" 词"
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, lucide.BookOpen()).FontSize(14).TextColor(tk.Faint)
		text(c, "打字词库", design.SizeMicro, 600, tk.Faint)
		text(c, title, design.SizeCaption, 600, tk.Text).SingleLine().MaxLines(1).
			Ellipsis("…")
		if count != "" {
			text(c, count, design.SizeMicro, 400, tk.Faint)
		}
		ui.Spacer(c).Grow(1)
		if _, clicked := tagButton(c, tk, "type-book", "更换", lucide.ChevronRight()); clicked {
			a.openTypingBooks()
		}
	})
}

// typingBookPanel is the book shelf of the typing app: a small page of the
// lists, searchable, with the one in use marked.
func (a *App) typingBookPanel(c *ui.Context, tk design.Palette) {
	if !a.typingBookOpen {
		return
	}
	if c.KeyDown(ui.KeyEscape) && !a.findOpen {
		a.typingBookOpen = false
		return
	}
	// The page behind is frosted, on a layer of its own so the panel
	// stacks after it and keeps its paper: a blur paints over everything
	// painted before it.
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		back.OnClick(func() { a.closeTypingBooks(c) })
	})
	ui.Overlay(c, func() {
		winW, winH := c.Size()
		w := min(440, winW-32)
		h := min(560, winH-96)
		x := (winW - w) / 2
		y := max(48, (winH-h)/2-10)
		k := windowIn(a.typingBookAt, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().FillHeight().Padding(16, 18, 18, 18).Gap(12).
				Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						text(c, "选择打字词库", design.SizeBody, 700, tk.Text)
						ui.Spacer(c).Grow(1)
						if _, clicked := iconButton(c, tk, lucide.X(), 14, 26, tk.Muted); clicked {
							a.closeTypingBooks(c)
						}
					})
					fk := design.SpringIn(a.typingBookAt, 0.42, 0.66)
					if !design.SettledSpring(a.typingBookAt, 0.42, 0.66) {
						c.AnimationFrame()
					}
					search := a.searchField(c, tk, &a.typingBookQuery, "搜索词库", "搜索词库", 40, 13, false, true)
					search.Scale(0.94+0.06*fk, 0.94+0.06*fk).Translate(0, 5*(1-fk))
					ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).
						TrackScroll(&a.typingBookScroll).Children(func() {
						ui.Column(c).FillWidth().Gap(4).Children(func() {
							a.typingBookList(c, tk)
						})
					})
				})
		})
	})
}

// typingBookList is every word book, narrowed by the query, in the shelf's
// order.
func (a *App) typingBookList(c *ui.Context, tk design.Palette) {
	q := strings.ToLower(strings.TrimSpace(a.typingBookQuery))
	shown := 0
	for _, d := range domain.Dicts() {
		if q != "" && !strings.Contains(strings.ToLower(d.Title+" "+d.Sub+" "+d.Group), q) {
			continue
		}
		on := d.ID == a.typingBook()
		row := ui.ButtonBase(c).Key("tbook:"+d.ID).FillWidth().Padding(10, 12).
			Radius(12).Row().AlignItems(ui.Center).Gap(10).
			Cursor(ui.CursorPointer)
		bg := ui.Transparent
		if on {
			bg = withAlpha(tk.Accent, 0.10)
		} else if row.Hovered() {
			bg = tk.Well
		}
		row.Background(row.AnimateColor("bg", bg, design.Cross))
		// Opening the shelf should land on the book in use, not at the top
		// of a long list. One scroll per opening keeps it calm and direct.
		if on && !a.typingBookScrolled {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{
				Block: ui.ScrollCenter, Animation: &ui.Smooth,
			})
			a.typingBookScrolled = true
		}
		if tk.Sketch {
			if on {
				row = skFrameStrong(row, tk, 13)
			} else {
				row = skFrame(row, tk, 13)
			}
		}
		pressPose(row)
		row.Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, d.Title, design.SizeBody, 600, tk.Text).SingleLine().MaxLines(1).
					Ellipsis("…")
				text(c, a.typingBookMeta(d), design.SizeMicro, 400, tk.Faint).
					SingleLine().MaxLines(1).Ellipsis("…")
			})
			if on {
				ui.Icon(c, lucide.Check()).FontSize(14).TextColor(tk.Accent)
			}
		})
		if row.Clicked() {
			a.Prog.Settings.TypingBook = d.ID
			a.save()
			a.closeTypingBooks(c)
		}
		shown++
	}
	if shown == 0 {
		text(c, "没有匹配的词库", design.SizeCaption, 400, tk.Faint).Padding(16)
	}
}

// typingBookMeta is the one quiet line under a book in the typing shelf:
// its shelf, its size and how far this book's whole-book typing has reached.
func (a *App) typingBookMeta(d domain.Dict) string {
	line := d.Group + " · " + itoa(len(domain.BookWordIDs(d.ID))) + " 词"
	if total := domain.TypingGroupCount(d.ID, a.typingCount); total > 0 {
		if a.Prog.TypingGroupDoneCount(d.ID, a.typingCount) >= total {
			return line + " · 已打完"
		}
		return line + " · 第 " +
			itoa(a.Prog.TypingNextGroup(d.ID, a.typingCount)+1) + "/" + itoa(total) + " 组"
	}
	return line + " · " + itoa(d.Lessons) + " 课"
}

// openTypingBooks shows the typing app's book shelf.
func (a *App) openTypingBooks() {
	a.typingBookOpen = true
	a.typingBookAt = time.Now()
	a.typingBookQuery = ""
	a.typingBookScroll = ui.ScrollState{}
	a.typingBookScrolled = false
}

// closeTypingBooks puts the shelf away and gives the keyboard back.
func (a *App) closeTypingBooks(c *ui.Context) {
	a.typingBookOpen = false
	a.typingFocus = true
	c.Invalidate()
}

// typingSourceMeta says how large each source is, so a learner can tell a
// four-word lesson from the whole book before starting.
func (a *App) typingSourceMeta(src int) string {
	switch src {
	case 1:
		book := a.typingBook()
		words := len(domain.BookWordIDs(book))
		total := domain.TypingGroupCount(book, a.typingCount)
		if words > 0 && total > 0 {
			return itoa(words) + " 词 · " + itoa(total) + " 组"
		}
		return "当前词书"
	case 2:
		return "今天 " + itoa(a.Prog.DueCount(time.Now())) + " 个"
	default:
		if l, ok := a.typingLesson(); ok {
			return itoa(len(l.Words)) + " 个词"
		}
		return "当前课"
	}
}

// typingLengthPill is one round length. Short pills sit on the right of the
// row where a numeric value belongs, instead of a bar that spans the card.
func (a *App) typingLengthPill(c *ui.Context, tk design.Palette, i, n int) {
	on := a.typingCount == n
	b := ui.ButtonBase(c).Key("type-n-" + itoa(n)).Height(30).PaddingX(14).
		Radius(15).Center().Cursor(ui.CursorPointer)
	b.Label(itoa(n) + " 个")
	bg := tk.Well
	if on {
		bg = tk.Accent
	} else if b.Hovered() {
		bg = withAlpha(tk.Ink, 0.06)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		if on {
			b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
			skOutline(b, 14, withAlpha(tk.Ink, 0.82), 1.6, skSeed("len"+itoa(n))+1.2)
		} else {
			skOutline(b, 14, withAlpha(tk.Ink, 0.45), 1.35, skSeed("len"+itoa(n))+1.2)
		}
	}
	pressPose(b)
	b.Children(func() {
		weight := 500
		if on {
			weight = 650
		}
		text(c, itoa(n)+" 个", design.SizeCaption, weight,
			pickColor(on, tk.AccentText, tk.Muted))
	})
	if b.Clicked() && !on {
		a.setTypingCount(typingCounts[i])
	}
}

// typingCustomCount is the escape hatch behind the three presets: one small
// field where any group length from 1 to 200 can be typed. While the field is
// focused the digits are parsed for a live preview, but the bound text is
// never rewritten here — writing it back mid-edit is what made the caret jump.
func (a *App) typingCustomCount(c *ui.Context, tk design.Palette) {
	a.countField(c, tk, 58)
	if a.countFieldFocused {
		if n, err := strconv.Atoi(strings.TrimSpace(a.typingCountText)); err == nil {
			a.applyTypingCount(n)
		}
	}
}

// commitCountText folds whatever is typed into a real group length and shows
// the clamped number back in the field. It runs on Enter and blur, never on
// every keystroke.
func (a *App) commitCountText() {
	n, err := strconv.Atoi(strings.TrimSpace(a.typingCountText))
	if err != nil {
		n = a.typingCount
	}
	a.setTypingCount(n)
}

// applyTypingCount commits a group length without touching the field text.
// Clamping here keeps a typed value from turning a group into an empty or
// endless queue.
func (a *App) applyTypingCount(n int) {
	if n < 1 {
		n = 1
	}
	if n > 200 {
		n = 200
	}
	if n == a.typingCount {
		return
	}
	a.typingCount = n
	a.Prog.Settings.TypingCount = n
	a.save()
}

// setTypingCount is the presets'/blur/Enter path: commit and show the value.
func (a *App) setTypingCount(n int) {
	a.applyTypingCount(n)
	a.typingCountText = itoa(a.typingCount)
}

// typingStatsRow is the record at a glance: the best speed as the one big
// number, three supporting counts, a small trend of the last rounds, and the
// words the hands keep missing, offered back as a round of their own.
func (a *App) typingStatsRow(c *ui.Context, tk design.Palette) {
	runs := a.Prog.TypingRuns()
	box := card(c, tk).FillWidth().Padding(20).Gap(16)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(18).Children(func() {
			ui.Column(c).Gap(4).Shrink(0).Children(func() {
				text(c, "最佳", design.SizeMicro, 500, tk.Faint)
				ui.Row(c).AlignItems(ui.End).Gap(5).Children(func() {
					text(c, itoa(int(math.Round(a.Prog.TypingBestWPM()))),
						design.SizeTitle, 700, tk.Text)
					text(c, "WPM", design.SizeCaption, 500, tk.Faint).PaddingBottom(4)
				})
			})
			ui.Spacer(c).Grow(1)
			ui.Row(c).Gap(24).Children(func() {
				a.typingStat(c, tk, "平均正确", itoa(int(math.Round(a.Prog.TypingAverageAccuracy()))), "%")
				a.typingStat(c, tk, "累计字符", itoa(a.typingTotalChars()), "")
				a.typingStat(c, tk, "今日字符", itoa(a.typingTodayChars()), "")
			})
			a.typingSpark(c, tk, runs)
		})
		if weak := a.Prog.TypingWeakWords(6); len(weak) > 0 {
			hairline(c, tk)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				text(c, "常错词", design.SizeMicro, 600, tk.Faint).Shrink(0)
				ui.Row(c).Grow(1).Basis(0).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
					for _, w := range weak {
						chip(c, tk, w.Word+" ×"+itoa(w.Errors), nil, tk.Error, tk.ErrorTint)
					}
				})
				if _, clicked := tagButton(c, tk, "type-weak", "重练", lucide.RotateCcw()); clicked {
					a.typingStartWeak()
				}
			})
		}
		if len(runs) == 0 {
			text(c, "第一次打字会从这里开始留下记录。", design.SizeCaption, 400, tk.Faint)
		}
	})
}

func (a *App) typingStat(c *ui.Context, tk design.Palette, label, value, unit string) {
	ui.Column(c).Gap(1).Children(func() {
		text(c, label, design.SizeMicro, 500, tk.Faint)
		ui.Row(c).AlignItems(ui.End).Gap(3).Children(func() {
			text(c, value, design.SizeHeadline, 700, tk.Text)
			if unit != "" {
				text(c, unit, design.SizeMicro, 500, tk.Faint)
			}
		})
	})
}

// typingSpark is a tiny bar trend of the last fourteen rounds. It is a shape,
// not a chart: no axes, just whether the hand has been getting faster.
func (a *App) typingSpark(c *ui.Context, tk design.Palette, runs []domain.TypingRun) {
	start := max(0, len(runs)-14)
	recent := runs[start:]
	if len(recent) == 0 {
		return
	}
	top := 0.0
	for _, r := range recent {
		if r.WPM > top {
			top = r.WPM
		}
	}
	if top <= 0 {
		top = 1
	}
	ui.Row(c).Shrink(0).Height(54).AlignItems(ui.End).Gap(3).Children(func() {
		for i, r := range recent {
			h := float32(6 + 40*(r.WPM/top))
			col := tk.Accent
			if i < len(recent)-1 {
				col = withAlpha(col, 0.42)
			}
			ui.Box(c).Width(5).Height(h).Radius(2.5).Background(col)
		}
	})
}

// typingRound is the working page: the word itself, no field around it. The
// keyboard writes straight into the word — typed letters in the colour of
// correctness, the current one in ink, the rest quiet — which is the shape
// both reference apps settled on: the page is the exercise, not a form.
//
// The page is read in three bands: the two neighbours at the top, the word in
// the middle with the whole window to breathe, and one quiet line at the
// bottom for where the round is, how the hands are doing, the track, and the
// list of this sitting's words.
func (a *App) typingRound(c *ui.Context, tk design.Palette) {
	now := time.Now()
	if !a.typingAdvanceAt.IsZero() {
		if now.Before(a.typingAdvanceAt) {
			c.After(time.Until(a.typingAdvanceAt))
		} else {
			a.typingAdvance(c, false)
			if a.typingView != 1 {
				return
			}
		}
	}
	if a.typingIdx >= len(a.typingQueue) {
		a.typingFinish()
		c.Invalidate()
		return
	}
	if !a.typingClearAt.IsZero() && now.After(a.typingClearAt) {
		// The shake has played: start the word over from an empty line.
		a.typingTyped, a.typingSeen = "", ""
		a.typingShakeAt, a.typingClearAt = time.Time{}, time.Time{}
		a.typingFocus = true
		a.typingHint = "打错一个字母，从第一个字母重新写"
		a.typingHintAt = now
		c.Invalidate()
	}
	item := a.typingQueue[a.typingIdx]
	total := len(a.typingQueue)
	if a.typingAuto && a.typingAdvanceAt.IsZero() {
		a.typingTyped = item.Answer
		a.typingSeen = ""
		a.typingFeed(item.Answer)
	}

	root := ui.Column(c).Grow(1).Basis(0).MinHeight(0).FillWidth().
		PaddingX(28).PaddingTop(8).PaddingBottom(14).Children(func() {
		// The neighbours sit in the two top corners, each one a small card of
		// its own: the word and what it means. The middle of the band stays
		// empty, because the word below it is the subject. The band is the
		// learner's to hide.
		if a.Prog.Settings.TypingNeighboursOn() {
			ui.Row(c).FillWidth().MaxWidth(900).AlignSelf(ui.Center).
				AlignItems(ui.Start).Justify(ui.SpaceBetween).Gap(20).Children(func() {
				left := ui.Box(c).Grow(1).Basis(0).MaxWidth(360).Shrink(1)
				left.Children(func() {
					if a.typingIdx > 0 {
						a.typingNeighbour(c, tk, a.typingIdx-1, true)
					}
				})
				right := ui.Box(c).Grow(1).Basis(0).MaxWidth(360).Shrink(1)
				right.Children(func() {
					if a.typingIdx+1 < len(a.typingQueue) {
						a.typingNeighbour(c, tk, a.typingIdx+1, false)
					}
				})
			})
		}

		ui.Spacer(c).Grow(1)

		// A new prompt dissolves in where the last one stood: no direction,
		// no displacement, only a soft fade. The key carries the index, which
		// is what makes the entrance play again on every prompt.
		stage := ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).
			AlignItems(ui.Center).Gap(14).Key("type-stage·" + itoa(a.typingIdx))
		design.Enter(c, stage, "stage", ui.Pose{Fade: 0.7}, typingFade)
		stage.Children(func() { a.typingStage(c, tk, item) })

		ui.Spacer(c).Grow(1)

		foot := ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Gap(11)
		foot.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				label := "第 " + itoa(a.typingIdx+1) + " / " + itoa(total) + " 个"
				if n := a.Prog.Settings.TypingRepeatCount(); n != 1 {
					if n < 0 {
						label += " · 第 " + itoa(a.typingPass) + " 遍"
					} else {
						label += " · 第 " + itoa(a.typingPass) + " / " + itoa(n) + " 遍"
					}
				}
				// What the schedule already knows about this word is a note
				// about the round, so it rides with the progress rather than
				// standing under the word.
				if st := a.Prog.Card(item.Word).State; st != domain.StateNew {
					label += " · " + typingStateLabel(st)
				}
				text(c, label, design.SizeCaption, 500, tk.Faint)
				ui.Spacer(c).Grow(1)
				live := "输入即开始"
				if a.typingAttempts > 0 {
					live = itoa(int(math.Round(a.typingWPM()))) + " WPM · " +
						itoa(int(math.Round(a.typingAccuracy()))) + "%"
					if a.typingCombo >= 3 {
						live += " · ×" + itoa(a.typingCombo) + " 连击"
					}
				}
				text(c, live, design.SizeMicro, 400, tk.Faint)
				btn, clicked := iconButton(c, tk, lucide.List(), 15, 28, tk.Muted)
				btn.Label("打开本组词")
				smallTip(c, tk, btn, "本组词")
				if clicked {
					a.typingOpenList(c)
				}
				// Settings is a small door beside the word list, because both
				// are about the round rather than about the word in front.
				gear, gearClicked := iconButton(c, tk, lucide.SlidersHorizontal(), 15, 28, tk.Muted)
				gear.Label("打字设置")
				smallTip(c, tk, gear, "打字设置")
				if gearClicked {
					if a.typingSetOpen {
						a.closeTypingSettings(c)
					} else {
						a.typingSetOpen = true
						a.typingCloseList(c)
						a.typingSetAt = time.Now()
						c.Invalidate()
					}
				}
			})
			a.typingTrack(c, tk, total)
			hint, hintCol := "Tab 跳过 · Enter 验证 · Esc 返回", tk.Faint
			if a.Prog.Settings.TypingRepeatCount() < 0 && a.typingPass > 1 {
				hint = "Enter 换词 · Tab 跳过 · Esc 返回"
			}
			if a.typingHint != "" && time.Since(a.typingHintAt) < 1500*time.Millisecond {
				hint, hintCol = a.typingHint, tk.Warm
				c.After(1500*time.Millisecond - time.Since(a.typingHintAt))
			}
			text(c, hint, design.SizeMicro, 400, hintCol).AlignSelf(ui.Center)
		})
	})
	// A click anywhere on the room puts the keyboard back in the word, which
	// is what a learner expects after tapping the speaker or the page.
	root.OnClick(func() {
		a.typingFocus = true
		c.Invalidate()
	})
	// The field is always built so the page's height never changes; while the
	// list is up it is disabled, so nothing typed behind the panel can land in
	// the word. Esc belongs to the panel then, and closes it rather than the
	// round.
	a.typingKeys(c, tk, item)
	if a.findOpen {
		// The lookup window owns the keyboard while it is up.
	} else if a.typingSetOpen {
		if c.KeyDown(ui.KeyEscape) {
			a.closeTypingSettings(c)
		}
	} else if a.typingListOpen || a.typingListClosing {
		if a.typingListOpen && !a.typingListClosing && c.KeyDown(ui.KeyEscape) {
			a.typingCloseList(c)
		}
	} else if c.KeyDown(ui.KeyEscape) {
		a.typingFinish()
		c.Invalidate()
	}
	a.typingWordsSheet(c, tk)
}

// typingStage centres what the mode asks for: the word, the sentence with its
// translation, or the speaker and the line being written from ear alone.
func (a *App) typingStage(c *ui.Context, tk design.Palette, item typingItem) {
	switch a.typingMode {
	case 1:
		a.typingTarget(c, tk, item.Answer, 30)
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			if _, clicked := speakerButton(c, tk, 28); clicked {
				a.say(item.Say)
				a.typingFocus = true
				c.Invalidate()
			}
			text(c, "听句子", design.SizeMicro, 400, tk.Faint)
		})
		if item.Prompt != "" {
			text(c, item.Prompt, design.SizeCallout, 400, tk.Muted).
				FillWidth().MaxLines(2).TextAlign(ui.Center)
		}
	case 2:
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			if _, clicked := speakerButton(c, tk, 56); clicked {
				a.say(item.Say)
				a.typingFocus = true
				c.Invalidate()
			}
			ui.Column(c).Gap(2).Children(func() {
				text(c, "听写", design.SizeBody, 600, tk.Text)
				text(c, "再听一次可点喇叭", design.SizeMicro, 400, tk.Faint)
			})
		})
		if item.Prompt != "" {
			text(c, item.Prompt, design.SizeCallout, 400, tk.Muted).
				FillWidth().MaxLines(2).TextAlign(ui.Center)
		}
		a.typingTypedLine(c, tk, 42)
	default:
		word := ui.Box(c)
		// A mistake shakes the word itself, decaying over the beat before
		// the line is cleared: the eye is told what happened, and the hand
		// is given its place back.
		if !a.typingShakeAt.IsZero() {
			if t := float32(time.Since(a.typingShakeAt)) / float32(typingMissBeat); t < 1 {
				word.Translate(float32(math.Sin(float64(t)*26))*6*(1-t), 0)
				c.Invalidate()
			} else {
				a.typingShakeAt = time.Time{}
			}
		}
		word.Children(func() {
			if a.Prog.Settings.TypingHide > 0 {
				size := a.typingWordSize()
				box := ui.Box(c).PaddingX(22).PaddingY(2)
				box.Children(func() {
					if a.Prog.Settings.TypingPeekOn() && box.Hovered() {
						a.typingTarget(c, tk, item.Answer, size)
					} else {
						a.typingMaskedTarget(c, tk, item.Answer, size)
					}
				})
			} else {
				a.typingTarget(c, tk, item.Answer, a.typingWordSize())
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			if _, clicked := speakerButton(c, tk, 26); clicked {
				a.say(item.Say)
				a.typingFocus = true
				c.Invalidate()
			}
			// The pronunciation spells the word; in dictation it would
			// answer the question, so it waits until the mask is off.
			if item.IPA != "" && a.Prog.Settings.TypingHide == 0 {
				text(c, "AmE: ["+item.IPA+"]", design.SizeCaption, 400, tk.Faint)
			}
		})
		if a.Prog.Settings.TypingGlossOn() && item.Prompt != "" {
			a.cjkText(c, item.Prompt, a.typingGlossSize(), 400, tk.Muted).
				FillWidth().MaxLines(2).TextAlign(ui.Center)
		}
	}
	// Where the word stands in the schedule is a note about the round rather
	// than about the word: it sits with the progress line at the bottom, so
	// the middle of the page belongs to the word alone.
}

// typingTarget is the word or sentence as the hands are writing it. Every
// character keeps its own place in the line: right is the success colour,
// wrong is red, the next one is ink, and the rest wait quietly. Words stay
// whole when a sentence wraps, because a letter is never split off its word.
func (a *App) typingTarget(c *ui.Context, tk design.Palette, answer string, size float32) {
	typed := []rune(a.typingTyped)
	pos := 0
	line := ui.Row(c).FillWidth().Wrap().Justify(ui.Center).
		AlignItems(ui.Baseline).Gap(size * 0.30)
	line.Children(func() {
		for _, token := range strings.Fields(answer) {
			ui.Row(c).AlignItems(ui.Baseline).Gap(size * 0.04).Children(func() {
				for _, ch := range token {
					col := tk.Muted
					switch {
					case pos < len(typed):
						if a.typingSame(typed[pos], ch) {
							col = tk.Success
						} else {
							col = tk.Error
						}
					case pos == len(typed):
						col = tk.Text
					}
					// The hand-off from one letter to the next is a spring, not
					// a cut: the colour snaps into place and the letter the
					// hands are on swells a touch, then settles.
					// The word is written in the font the learner chose in
					// the typing settings; the default stays the app's own
					// font in every theme. The sketch hand is an explicit
					// choice there, not a silent override.
					el := a.latinText(c, string(ch), size, 600, col)
					el.TextColor(el.AnimateColor("ink", col, typingSpring))
					cur := float32(1)
					if pos == len(typed) {
						cur = 1.06
					}
					scale := el.AnimateTo("cur", cur, typingSpring)
					el.Scale(scale, scale)
					pos++
				}
			})
			pos++ // the space between words is part of the line too
		}
	})
}

// typingMaskedTarget is the word in dictation: the letters the setting hides
// are underlines until the hand reaches them, and a written letter takes the
// answer's place so the mask fills in as the word is written.
func (a *App) typingMaskedTarget(c *ui.Context, tk design.Palette, answer string, size float32) {
	typed := []rune(a.typingTyped)
	pos := 0
	line := ui.Row(c).FillWidth().Wrap().Justify(ui.Center).
		AlignItems(ui.Baseline).Gap(size * 0.30)
	line.Children(func() {
		for _, token := range strings.Fields(answer) {
			ui.Row(c).AlignItems(ui.Baseline).Gap(size * 0.04).Children(func() {
				for _, ch := range token {
					hidden := a.typingHidden(ch, pos, answer)
					if hidden && pos >= len(typed) {
						// A hidden letter nothing has reached yet is a bar on
						// the baseline, not an underscore glyph: glyphs sit at
						// different heights in a proportional font, while bars
						// make one straight line.
						bar := withAlpha(tk.Muted, .45)
						if pos == len(typed) {
							bar = tk.Text
						}
						slot := ui.Box(c).Width(size * .60).Height(size * .96).
							Row().AlignItems(ui.End).Justify(ui.Center).Shrink(0)
						slot.Children(func() {
							ui.Box(c).Width(size * .52).Height(size * .055).
								Radius(size * .03).Background(bar).
								MarginBottom(size * .16)
						})
						pos++
						continue
					}
					col := tk.Muted
					switch {
					case pos < len(typed):
						if a.typingSame(typed[pos], ch) {
							col = tk.Success
						} else {
							col = tk.Error
						}
					case pos == len(typed):
						col = tk.Text
					}
					show := string(ch)
					if hidden {
						show = string(typed[pos])
					}
					el := a.latinText(c, show, size, 600, col)
					el.TextColor(el.AnimateColor("ink", col, typingSpring))
					cur := float32(1)
					if pos == len(typed) {
						cur = 1.06
					}
					scale := el.AnimateTo("cur", cur, typingSpring)
					el.Scale(scale, scale)
					pos++
				}
			})
			pos++
		}
	})
}

// typingHidden answers whether this letter is masked in the mode the learner
// chose. The random mask is seeded by the word, so the same letters are
// hidden on every pass rather than dancing between them.
func (a *App) typingHidden(ch rune, pos int, word string) bool {
	if !unicode.IsLetter(ch) {
		return false
	}
	switch a.Prog.Settings.TypingHide {
	case 1:
		return true
	case 2:
		return strings.ContainsRune("aeiouAEIOU", ch)
	case 3:
		return !strings.ContainsRune("aeiouAEIOU", ch)
	case 4:
		h := 0
		for _, r := range word {
			h = h*31 + int(r)
		}
		return (h+pos*7)%2 == 0
	}
	return false
}

// typingWordSize is the size the word is drawn at; a record from before the
// size existed, or a zero left by a test, gets the page's own.
func (a *App) typingWordSize() float32 {
	if n := a.Prog.Settings.TypingWordSize; n > 0 {
		return float32(n)
	}
	return 56
}

// typingGlossSize is the same for the Chinese meaning.
func (a *App) typingGlossSize() float32 {
	if n := a.Prog.Settings.TypingGlossSize; n > 0 {
		return float32(n)
	}
	return design.SizeCallout
}

// latinText writes a word in the family the learner chose for foreign text.
func (a *App) latinText(c *ui.Context, s string, size float32, weight int, col ui.Color) ui.Element {
	el := text(c, s, size, weight, col)
	if f := a.Prog.Settings.TypingFontLatin; f != "" {
		el.Font(f)
	}
	return el
}

// cjkText is the same for a Chinese meaning.
func (a *App) cjkText(c *ui.Context, s string, size float32, weight int, col ui.Color) ui.Element {
	el := text(c, s, size, weight, col)
	if f := a.Prog.Settings.TypingFontCJK; f != "" {
		el.Font(f)
	}
	return el
}

// typingTypedLine is the dictation mirror: there is no target to colour, so
// the page shows what the hands have written and a caret waiting for more.
func (a *App) typingTypedLine(c *ui.Context, tk design.Palette, size float32) {
	answer := []rune(a.typingQueue[a.typingIdx].Answer)
	line := ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.End).Gap(1)
	line.Children(func() {
		for i, ch := range []rune(a.typingTyped) {
			col := tk.Text
			if i >= len(answer) || !a.typingSame(ch, answer[i]) {
				col = tk.Error
			}
			if ch == ' ' {
				ui.Box(c).Width(size * 0.28).Shrink(0)
			} else {
				a.latinText(c, string(ch), size, 600, col)
			}
		}
		ui.Box(c).Width(2).Height(size * 0.86).Radius(1).Shrink(0).
			Background(tk.Accent)
	})
}

// typingSpring is the hand-off between letters: short enough to feel like the
// key itself, with just enough give to say the letter landed. The soft, slow
// version of this motion read as hesitation rather than typing.
var typingSpring = ui.Animation{Spring: ui.SpringOptions{
	Duration: 170 * time.Millisecond, Bounce: 0.18,
}}

// typingFade is the motion between prompts: a soft, fully eased dissolve.
// Nothing travels, so the eye is never asked to track a word across the page.
var typingFade = ui.Animation{Duration: 260 * time.Millisecond}

// typingMissBeat is how long one mistake is shown: the word shakes for it,
// then the line empties. Long enough to read, short enough that the retry
// does not feel like a wait.
const typingMissBeat = 420 * time.Millisecond

// typingNeighbour is one side of the top band. It is a small card rather than
// a bare word: the word itself and what it means, with the arrow on the
// outside so the two cards lean away from the centre and the round reads as a
// list that can be walked back and on.
func (a *App) typingNeighbour(c *ui.Context, tk design.Palette, idx int, prev bool) {
	item := a.typingQueue[idx]
	b := ui.ButtonBase(c).Key("type-near·"+itoa(idx)).FillWidth().
		Padding(10, 12, 10, 12).Radius(12).Row().AlignItems(ui.Center).Gap(10).
		Cursor(ui.CursorPointer)
	if prev {
		b.Justify(ui.Start)
	} else {
		b.Justify(ui.End)
	}
	bg := ui.Transparent
	if b.Hovered() {
		bg = tk.Well
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutline(b, 11, withAlpha(tk.Ink, 0.2), 1.2, skSeed(itoa(idx))+2.2)
	}
	b.Label(pickTernary("上一个词", "下一个词", prev))
	pressPose(b)
	// The two cards dissolve with the prompt, so the whole band changes as
	// one surface rather than as pieces sliding at different times.
	design.Enter(c, b, "near", ui.Pose{Fade: 0.7}, typingFade)
	b.Children(func() {
		if prev {
			ui.Icon(c, lucide.ArrowLeft()).FontSize(14).TextColor(tk.Faint).Shrink(0)
		}
		align := ui.Start
		if !prev {
			align = ui.End
		}
		ui.Column(c).Grow(1).Basis(0).Gap(1).AlignItems(align).Children(func() {
			// Dictation hides the words, and its neighbours hide them too:
			// seeing the next spelling would answer the next prompt early.
			// The same is true of a masked round.
			if a.typingMode != 2 && a.Prog.Settings.TypingHide == 0 {
				ui.Row(c).AlignItems(ui.Baseline).Gap(6).Children(func() {
					a.latinText(c, item.Word, design.SizeBody, 600, tk.Muted).
						MaxLines(1).Ellipsis("…")
					if item.IPA != "" {
						text(c, "["+item.IPA+"]", design.SizeMicro, 400, tk.Faint)
					}
				})
			}
			if a.Prog.Settings.TypingGlossOn() {
				if zh := shortMeaning(item.Gloss); zh != "" {
					a.cjkText(c, zh, design.SizeCaption, 400, tk.Faint).
						MaxLines(1).Ellipsis("…")
				}
			}
		})
		if !prev {
			ui.Icon(c, lucide.ArrowRight()).FontSize(14).TextColor(tk.Faint).Shrink(0)
		}
	})
	if b.Clicked() {
		a.typingJump(c, idx)
	}
}

// typingJump puts the round back on a word already in the list, either the one
// before or the one after. Nothing is graded retroactively: the word simply
// gets written again when its turn comes.
func (a *App) typingJump(c *ui.Context, idx int) {
	if idx < 0 || idx >= len(a.typingQueue) {
		return
	}
	a.typingIdx = idx
	a.typingPass = 1
	a.typingTyped, a.typingSeen = "", ""
	a.typingFocus = true
	a.typingAdvanceAt = time.Time{}
	a.typingItemErr = false
	a.typingHint = ""
	a.say(a.typingQueue[idx].Say)
	c.Invalidate()
}

// shortMeaning is the first sense of a Chinese gloss, for the two neighbour
// lines: a hint at what the word is, not a paragraph under the word.
func shortMeaning(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "；;"); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	r := []rune(s)
	if len(r) > 14 {
		s = string(r[:14]) + "…"
	}
	return s
}

// typingTrack is the one line that says how far the round has come. It sits
// under the word, a little above the bottom edge, where a hand resting on the
// keyboard can see it without leaving the word.
func (a *App) typingTrack(c *ui.Context, tk design.Palette, total int) {
	frac := float32(a.typingIdx) / float32(max(total, 1))
	if tk.Sketch {
		// A pencil-ruled track with a terracotta marker stroke inside it.
		track := ui.Box(c).FillWidth().Height(7).Radius(3.5).Shrink(0).
			Background(tk.Well).Clip()
		anim := track.AnimateTo("frac", frac*100, typingSpring)
		track.Children(func() {
			fill := ui.Box(c).Height(7).Radius(3.5).WidthPercent(anim).Background(tk.Accent)
			fill = skBarFill(fill, tk, 3.5, 3.9)
		})
		track.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if r.W < 12 {
				return
			}
			rr := ui.Rect{X: r.X + 0.8, Y: r.Y + 0.9, W: r.W - 1.6, H: r.H - 1.8}
			p.StrokePath(skWobbleRect(rr, 3, 0.65, 6.1), 1.35, withAlpha(tk.Ink, 0.58))
			skHatch(p, rr, 3, 5.8, withAlpha(tk.Ink, 0.12), 3.7)
		})
		return
	}
	track := ui.Box(c).FillWidth().Height(3).Radius(2).Shrink(0).
		Background(withAlpha(tk.Text, 0.09))
	anim := track.AnimateTo("frac", frac*100, typingSpring)
	track.Children(func() {
		ui.Box(c).Height(3).Radius(2).WidthPercent(anim).Background(tk.Accent)
	})
}

// typingKeys is the keyboard's door: an invisible field that owns the
// keystrokes while the word itself is the only thing on screen. Focus, IME
// and backspace stay native; nothing of the field is drawn. It is always in
// the tree, even while the word list is open, so the page under the panel
// never moves: the field is only disabled, not removed.
func (a *App) typingKeys(c *ui.Context, tk design.Palette, item typingItem) {
	listUp := a.typingListOpen || a.typingListClosing || a.typingSetOpen || a.findOpen
	input := ui.TextInput(c, &a.typingTyped).Size(1, 1).Opacity(0).
		CaretWidth(0).MaxLength(len([]rune(item.Answer))).
		Autocorrect(false).AccessHidden(true).Label("打字输入").
		Disabled(listUp)
	input.OnPaste(func(string) bool { return true })
	input.OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEscape:
			if a.typingSetOpen {
				a.closeTypingSettings(c)
				return true
			}
			a.typingFinish()
			c.Invalidate()
			return true
		case ui.KeyTab:
			a.typingSkip(c)
			return true
		case ui.KeyEnter:
			// Return checks the line that is there. Auto-completion already
			// fires the moment the last character matches; this is the door for
			// everything the keyboard does differently from the answer — a
			// smart quote, a doubled space, a missing final stop.
			a.typingVerify(c)
			return true
		}
		return false
	})
	if a.typingFocus && !listUp {
		input.Focus()
		a.typingFocus = false
	}
	a.wantEnglish(input.Focused() && !listUp)
	a.typingFeed(item.Answer)
}

// typingResult is the page after the last prompt: what the hands did, and the
// keyboard that shows where they hesitated.
//
// It is the one page in the app that is allowed to celebrate: the speed
// counts up on a spring, the stat cards deal themselves in, the keys light
// up in typing order, and a small burst of paper dots marks the finish. The
// motion plays once and then stops asking for frames.
func (a *App) typingResult(c *ui.Context, tk design.Palette) {
	a.typingBurst(c, tk)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(28).PaddingTop(18).PaddingBottom(48).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			head := ui.Column(c).Gap(4)
			design.Enter(c, head, "tres-head", ui.Pose{Y: 8, Fade: 1}, design.Thrown)
			head.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					if tk.Sketch {
						ui.Image(c, sketchStar).Size(24, 24).TextColor(tk.Warm).Rotate(-10).IgnoreInput(true)
					}
					done := text(c, "这一组打完了", design.SizeTitle, 700, tk.Text)
					if tk.Sketch {
						done = done.Font("Bradley Hand")
					}
					ui.Spacer(c).Grow(1)
					if tk.Sketch {
						ui.Image(c, sketchSpark).Size(18, 18).TextColor(tk.Accent).Rotate(8).IgnoreInput(true)
					}
					pill(c, tk, ticketMotto(a.typingRunWPM), lucide.Sparkles(), tk.Warm, tk.WarmTint)
				})
				text(c, typingModeTitles[a.typingMode]+" · "+typingSourceTitles[a.typingSource],
					design.SizeCallout, 400, tk.Muted)
			})

			hero := card(c, tk).FillWidth().Padding(22).Row().AlignItems(ui.End).Gap(18)
			design.RiseIn(c, hero)
			hero.Children(func() {
				ui.Column(c).Gap(0).Children(func() {
					// The speed rolls up from zero and lands on its figure.
					shown := a.typingRunWPM
					if !design.Still() {
						k := design.SpringIn(a.typingResultAt, 0.62, 0.84)
						shown *= float64(clamp01(k))
						if !design.SettledSpring(a.typingResultAt, 0.62, 0.84) {
							c.AnimationFrame()
						}
					}
					num := text(c, itoa(int(math.Round(shown))), design.SizeDisplay, 700, tk.Text)
					if tk.Sketch {
						num = num.Font("Bradley Hand")
					}
					if !design.Still() {
						pop := num.Keyframes("pop", []ui.Keyframe{
							{Value: 0.8},
							{At: 220 * time.Millisecond, Value: 1.07, Ease: ui.EaseOut},
							{At: 400 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
						}, ui.KeyframeOptions{Run: a.typingResultRun})
						num.Scale(pop, pop)
					}
					text(c, "WPM · 每分钟词数", design.SizeMicro, 500, tk.Faint)
				})
				ui.Spacer(c).Grow(1)
				if a.typingRunWPM >= a.Prog.TypingBestWPM()-0.01 && len(a.Prog.TypingRuns()) > 1 {
					rec := chip(c, tk, "新纪录", lucide.Sparkles(), tk.Warm, tk.WarmTint)
					design.Enter(c, rec, "tres-rec·"+itoa(int(a.typingResultRun)),
						ui.Pose{Scale: 0.7, Fade: 1}, design.Thrown)
				}
				ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
					acc := a.typingRunAcc
					started := a.typingResultAt.Add(90 * time.Millisecond)
					if !design.Still() {
						acc *= float64(clamp01(design.SpringIn(started, 0.62, 0.82)))
						if !design.SettledSpring(started, 0.62, 0.82) {
							c.AnimationFrame()
						}
					}
					text(c, itoa(int(math.Round(acc)))+"%", design.SizeHeadline, 700, tk.Text)
					text(c, "首次正确率", design.SizeMicro, 500, tk.Faint)
				})
			})

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.typingResultStat(c, tk, "用时",
					clockSpan(time.Duration(a.typingRunSecs*float64(time.Second))), 2)
				a.typingResultStat(c, tk, "字符", itoa(a.typingRunChars), 3)
				a.typingResultStat(c, tk, "连击", itoa(a.typingBestCombo), 4)
			})

			a.typingKeyboard(c, tk)

			actions := ui.Row(c).FillWidth().Gap(10)
			stagger(actions, a.typingResultRun, 9)
			actions.Children(func() {
				btn, clicked := primary(c, tk, "再来一组", true)
				btn.Grow(1).Basis(0).Height(46)
				if clicked {
					a.typingStart()
				}
				if len(a.typingRunWrong) > 0 {
					if _, clicked := tagButton(c, tk, "type-retry",
						"重练 "+itoa(len(a.typingRunWrong))+" 个错词", lucide.RotateCcw()); clicked {
						a.typingStartWords(a.typingRunWrong, a.typingMode)
					}
				}
				if _, clicked := tagButton(c, tk, "type-share",
					"分享卡", lucide.Ticket()); clicked {
					a.typingCardAt = time.Now()
					a.typingCardOpen = true
					a.ticketNote, a.ticketNoteAt = "", time.Time{}
					c.Invalidate()
				}
				if _, clicked := tagButton(c, tk, "type-home", "回到打字", lucide.ChevronLeft()); clicked {
					a.typingView = 0
				}
			})
			text(c, "这一组打对的词已写进复习安排；错词会回到复习里再练。",
				design.SizeMicro, 400, tk.Faint)
		})
	})
}

// typingResultStat is one figure under the hero. It deals itself in a beat
// after the card above it, with a small spring lift on its number.
func (a *App) typingResultStat(c *ui.Context, tk design.Palette, label, value string, slot int) {
	box := ui.Column(c).Grow(1).Basis(0).Padding(14).Radius(12).Gap(2).
		Background(tk.Well)
	if tk.Sketch {
		skOutline(box, 11, withAlpha(tk.Ink, 0.34), 1.3, skSeed(label)+1.1)
	}
	stagger(box, a.typingResultRun, slot)
	box.Children(func() {
		text(c, label, design.SizeMicro, 500, tk.Faint)
		text(c, value, design.SizeBody, 650, tk.Text)
	})
}

// typingBurst throws a handful of torn paper scraps into the air when the
// result lands. Everything is painted by one callback on one surface: a
// scrap is a polygon, not an element with a keyframe of its own, so sixty of
// them cost no layout and no style work per frame and the burst leaves as
// smoothly as it arrived. A still capture skips it entirely.
func (a *App) typingBurst(c *ui.Context, tk design.Palette) {
	if design.Still() || a.typingResultAt.IsZero() || len(a.burstPieces) == 0 {
		return
	}
	if time.Since(a.typingResultAt) >= confettiDur {
		return
	}
	c.AnimationFrame()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawConfetti(p, r, tk, a.burstPieces, time.Since(a.typingResultAt), confettiDur)
			})
	})
}

// typingKeyboard is the small keyboard at the end of a round. Keys that were
// expected often are filled; a key that was wrong more than a few times turns
// warm and then red. It is the one picture that says where the hand lives.
func (a *App) typingKeyboard(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(18).Gap(10)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "手感键盘", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "颜色越深，错得越多", design.SizeMicro, 400, tk.Faint)
		})
		rows := []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}
		for r, letters := range rows {
			ui.Row(c).FillWidth().Justify(ui.Center).Gap(5).Children(func() {
				for col, ch := range letters {
					stat := a.Prog.Typing.Keys[string(ch)]
					ratio := 0.0
					if stat.Attempts > 0 {
						ratio = float64(stat.Errors) / float64(stat.Attempts)
					}
					bg, fg := tk.Well, tk.Faint
					switch {
					case stat.Attempts == 0:
					case ratio < 0.04:
						bg, fg = tk.SuccessTint, tk.Success
					case ratio < 0.12:
						bg, fg = tk.WarmTint, tk.Warm
					default:
						bg, fg = tk.ErrorTint, tk.Error
					}
					key := ui.Box(c).Size(34, 34).Radius(8).Center().Background(bg)
					// The keys light up in typing order, a hair apart, the
					// way the hands crossed them.
					stagger(key, a.typingResultRun, 5+r*6+col)
					key.Children(func() {
						text(c, string(ch), 13, 600, fg)
					})
				}
			})
		}
	})
}

// openTypingDue is the door from 复习: the same due words, handed to the
// keyboard instead of to a quiz. It is a warm-up, not a replacement.
func (a *App) openTypingDue() {
	a.typingSource = 2
	a.Prog.Settings.TypingSource = 2
	a.Prog.Settings.TypingSourceSet = true
	a.save()
	a.leaveListening(ScreenTyping)
	a.goTo(ScreenTyping)
	a.typingView = 0
}

// DebugTypeMode sets the mode and source the next typing round uses, for the
// screenshot harness.
func (a *App) DebugTypeMode(mode, source int) {
	if mode >= 0 && mode < len(typingModeNames) {
		a.typingMode = mode
	}
	if source >= 0 && source < len(typingSourceNames) {
		a.typingSource = source
	}
}

// DebugTypingBooks opens the typing app's book shelf, for the screenshot
// harness.
func (a *App) DebugTypingBooks() {
	a.screen = ScreenTyping
	a.typingView = 0
	a.openTypingBooks()
}

// DebugTypeTyped writes a prefix into the live field, for the screenshot
// harness: it shows the per-character feedback without a keyboard.
func (a *App) DebugTypeTyped(s string) {
	if a.typingView == 1 {
		a.typingTyped = s
	}
}

// DebugTypeList opens the round's word list, for the screenshot harness.
func (a *App) DebugTypeList() {
	if a.typingView == 1 {
		a.typingListOpen = true
		a.typingListClosing = false
		a.typingListAt = time.Now()
	}
}

// DebugTypeWeak plants missed words and a short run, for the screenshot
// harness: the shelf's weak-word row and its trend need data to show.
func (a *App) DebugTypeWeak() {
	if a.Prog.Typing.Words == nil {
		a.Prog.Typing.Words = map[string]domain.TypingWord{}
	}
	for i, w := range []string{"night", "hello", "city", "beautiful"} {
		a.Prog.Typing.Words[w] = domain.TypingWord{Attempts: 6, Errors: 5 - i}
	}
	if len(a.Prog.Typing.Runs) == 0 {
		now := time.Now()
		for i := 0; i < 8; i++ {
			secs := 60 + float64(i*7)
			a.Prog.Typing.Runs = append(a.Prog.Typing.Runs, domain.TypingRun{
				At:   now.Add(-time.Duration(8-i) * time.Hour).Unix(),
				Mode: "word", Source: "lesson", Items: 10, Chars: 120 + i*9,
				WPM: 28 + float64(i*3), Accuracy: 90 + float64(i), Seconds: secs,
			})
		}
	}
}

// DebugTypeAuto walks a whole round without a keyboard, for the screenshot
// harness: it is the only way to see the real round-to-result transition.
func (a *App) DebugTypeAuto() {
	a.typingAuto = true
}

// typingStart builds a round from the current choices and opens it.
func (a *App) typingStart() {
	a.typingCardOpen = false
	// Pin the source this round belongs to before drawing the words. Only
	// 本课 finishes a lesson; only 整本书 finishes one group. The book and
	// the group length are pinned too, so nothing later can move the wrong
	// book's progress.
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook = "", -1, ""
	a.typingRoundSize = 0
	if a.typingSource == 0 {
		if l, ok := a.typingLesson(); ok {
			a.typingRoundLesson = l.ID
		}
	} else if a.typingSource == 1 {
		book := a.typingBook()
		a.typingRoundBook = book
		a.typingRoundSize = a.typingCount
		a.typingRoundGroup = a.Prog.TypingNextGroup(book, a.typingCount)
	}
	a.typingBegin(a.typingItems())
}

// typingStartWeak is the shelf's 重练: the words the hands have missed most,
// in the mode already chosen, falling back to plain words when that mode has
// no sentence for them.
func (a *App) typingStartWeak() {
	weak := a.Prog.TypingWeakWords(10)
	words := make([]string, 0, len(weak))
	for _, w := range weak {
		words = append(words, w.Word)
	}
	a.typingStartWords(words, a.typingMode)
}

// typingStartWords opens a round from a given list of words, used by the two
// retry doors: the shelf's weak words and the result page's misses.
func (a *App) typingStartWords(words []string, mode int) {
	// A retry of missed words is practice, not progress: it owns no lesson
	// and no whole-book group.
	a.typingRoundLesson, a.typingRoundGroup, a.typingRoundBook = "", -1, ""
	a.typingRoundSize = 0
	build := func(m int) []typingItem {
		a.typingMode = m
		items := make([]typingItem, 0, len(words))
		for _, en := range words {
			w := domain.MustWord(en)
			if w.EN == "" {
				continue
			}
			if item, ok := a.typingItemFor(w); ok {
				items = append(items, item)
			}
		}
		return items
	}
	items := build(mode)
	if len(items) == 0 && mode != 0 {
		// A word without a usable example can still be typed as a word.
		items = build(0)
	}
	a.typingBegin(items)
}

// typingBegin resets the live state and opens the round page.
func (a *App) typingBegin(items []typingItem) {
	if len(items) == 0 {
		a.note = "这一组没有可用的内容，换一种模式或词源试试。"
		a.noteAt = time.Now()
		return
	}
	// The same chosen length governs 本课 and 当前词书; a whole-book group
	// is already cut to that length, so this only guards other sources.
	if len(items) > a.typingCount {
		items = items[:a.typingCount]
	}
	a.typingQueue = items
	a.typingIdx = 0
	a.typingPass = 1
	a.typingSetOpen = false
	a.typingTyped, a.typingSeen = "", ""
	a.typingShakeAt, a.typingClearAt = time.Time{}, time.Time{}
	a.typingFocus = true
	a.typingStarted = time.Time{}
	a.typingAdvanceAt = time.Time{}
	a.typingHint = ""
	a.typingListOpen, a.typingListClosing = false, false
	a.typingRunKeys = map[string]domain.TypingKey{}
	a.typingRunWords = map[string]domain.TypingWord{}
	a.typingReviewed = map[string]bool{}
	a.typingRunWrong = nil
	a.typingAttempts, a.typingCorrect, a.typingErrors = 0, 0, 0
	a.typingCombo, a.typingBestCombo = 0, 0
	a.typingItemErr = false
	a.typingRunChars = 0
	a.typingView = 1
	a.Prog.Settings.TypingMode = a.typingMode
	a.Prog.Settings.TypingSource = a.typingSource
	a.Prog.Settings.TypingCount = a.typingCount
	a.save()
	// The voice follows the prompt, not the completion: what is on screen is
	// what is read, so the sound can never belong to a word already gone.
	a.say(items[0].Say)
}

// typingItems builds the round's prompts. The pool is shuffled every time, so
// the same lesson does not come back in the same order. 本课 is special: its
// own words come first, and the rest of the book fills the round behind them,
// because one lesson holds four or five words and a round is never that small.
func (a *App) typingItems() []typingItem {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	if a.typingSource == 0 {
		if out := a.typingLessonItems(rng); len(out) > 0 {
			return out
		}
	}
	if a.typingSource == 1 {
		// 整本书按组推进：取已经洗好的当前组，照固定顺序打，而不是每次
		// 都重洗整本。这样一组打完可以记下来，下次接着打后面的部分。
		book := a.typingBook()
		group := a.Prog.TypingNextGroup(book, a.typingCount)
		if out := a.typingGroupItems(rng, book, group, a.typingCount); len(out) > 0 {
			return out
		}
	}
	pool := a.typingPool()
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	out := make([]typingItem, 0, len(pool))
	for _, w := range pool {
		item, ok := a.typingItemFor(w)
		if ok {
			out = append(out, item)
		}
	}
	return out
}

// typingLessonItems is the 本课 round: the lesson's own words shuffled first,
// then the rest of the book, shuffled separately, so the sitting opens on what
// the learner is studying and still has the length they asked for.
func (a *App) typingLessonItems(rng *rand.Rand) []typingItem {
	seen := map[string]bool{}
	var own, rest []typingItem
	add := func(dst *[]typingItem, w domain.Word) {
		if w.EN == "" || seen[w.EN] {
			return
		}
		seen[w.EN] = true
		if item, ok := a.typingItemFor(w); ok {
			*dst = append(*dst, item)
		}
	}
	if l, ok := a.typingLesson(); ok {
		for _, id := range l.Words {
			add(&own, domain.MustWord(id))
		}
	}
	if len(own) < a.typingCount {
		for _, l := range domain.LessonsIn(a.typingLessonBook()) {
			for _, id := range l.Words {
				add(&rest, domain.MustWord(id))
			}
		}
	}
	rng.Shuffle(len(own), func(i, j int) { own[i], own[j] = own[j], own[i] })
	rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	return append(own, rest...)
}

// typingGroupItems 是一个分组的题目：这一组的词洗好后固定顺序，之后每次
// 都照同一顺序出题。句子模式里没有可用例句的词会被跳过。
func (a *App) typingGroupItems(rng *rand.Rand, book string, group, size int) []typingItem {
	ids := a.Prog.TypingGroupOrder(book, group, size, rng)
	if len(ids) == 0 {
		return nil
	}
	out := make([]typingItem, 0, len(ids))
	for _, id := range ids {
		w := domain.MustWord(id)
		if w.EN == "" {
			continue
		}
		if item, ok := a.typingItemFor(w); ok {
			out = append(out, item)
		}
	}
	return out
}

// typingItemFor turns one word into a prompt for the chosen mode, or reports
// that this word cannot serve that mode.
func (a *App) typingItemFor(w domain.Word) (typingItem, bool) {
	if w.EN == "" {
		return typingItem{}, false
	}
	item := typingItem{Word: w.EN, Answer: w.EN, Prompt: w.ZH, Gloss: w.ZH,
		Sub: strings.TrimSpace(w.POS + " · " + w.IPA), IPA: strings.TrimSpace(w.IPA),
		POS: w.POS, Example: w.Example, ExampleZH: w.ExampleZH, Say: w.EN}
	switch a.typingMode {
	case 1:
		if !domain.ExampleFits(w) {
			return typingItem{}, false
		}
		item.Answer = w.Example
		item.Prompt = w.ExampleZH
		item.Sub = w.EN
		item.Say = w.Example
	case 2:
		// Dictation is for words, not sentences: the ear hears one word and
		// the hands write that word. A whole sentence belongs to 句子 mode.
	}
	return item, true
}

// typingPool gathers the words the chosen source offers.
func (a *App) typingPool() []domain.Word {
	book := a.typingBook()
	now := time.Now()
	var ids []string
	switch a.typingSource {
	case 2:
		ids = a.Prog.DueIDs(now, 0)
		if len(ids) == 0 {
			ids = a.Prog.Learned(now)
		}
	case 1:
		for _, l := range domain.LessonsIn(book) {
			ids = append(ids, l.Words...)
		}
	default:
		if l, ok := a.typingLesson(); ok {
			ids = append(ids, l.Words...)
		}
	}
	if len(ids) == 0 {
		for _, l := range domain.LessonsIn(book) {
			ids = append(ids, l.Words...)
		}
	}
	seen := map[string]bool{}
	out := make([]domain.Word, 0, min(len(ids), 400))
	for _, id := range ids {
		w := domain.MustWord(id)
		if w.EN == "" || seen[w.EN] {
			continue
		}
		seen[w.EN] = true
		out = append(out, w)
	}
	return out
}

// typingBook is the word list the typing app draws from. It can be a
// different book from the one the path is studying: the hands may want an
// old list for speed while the path moves on.
func (a *App) typingBook() string {
	if id := a.Prog.Settings.TypingBook; id != "" {
		if _, ok := domain.DictByID(id); ok {
			return id
		}
	}
	if a.Prog.Settings.Book != "" {
		return a.Prog.Settings.Book
	}
	return domain.BookIntro
}

// typingLessonBook is the course the 本课 source follows: the same book the
// study path is on. 当前词书 is the only source that uses the typing-only
// book. This is what makes finishing a 本课 round advance exactly the lesson
// the learner sees next on the path.
func (a *App) typingLessonBook() string {
	if b := a.Prog.Settings.Book; b != "" {
		if _, ok := domain.DictByID(b); ok {
			return b
		}
	}
	return domain.BookIntro
}

// typingLesson finds the lesson the learner is on, or the last one in the book.
func (a *App) typingLesson() (domain.Lesson, bool) {
	book := a.typingLessonBook()
	ls := domain.LessonsIn(book)
	if len(ls) == 0 {
		return domain.Lesson{}, false
	}
	id := a.Prog.NextLessonIn(book)
	for _, l := range ls {
		if l.ID == id {
			return l, true
		}
	}
	return ls[len(ls)-1], true
}

// typingVerify is Enter: check the line that is there. Auto-completion still
// fires the instant the last character lands; this is the explicit door for
// answers the keyboard wrote slightly differently from the dictionary.
func (a *App) typingVerify(c *ui.Context) {
	if a.typingView != 1 || a.typingIdx >= len(a.typingQueue) || !a.typingAdvanceAt.IsZero() {
		return
	}
	item := a.typingQueue[a.typingIdx]
	if typingAnswerMatches(a.typingTyped, item.Answer, a.Prog.Settings.TypingCase) {
		a.typingComplete()
		c.Invalidate()
		return
	}
	if strings.TrimSpace(a.typingTyped) == "" {
		// An endless drill has no natural end: once a clean lap is on the
		// board, an empty field means the learner is ready for the next word,
		// so Return moves on instead of asking for more.
		if a.Prog.Settings.TypingRepeatCount() < 0 && a.typingPass > 1 {
			a.typingItemErr = false
			a.typingAdvance(c, true)
			return
		}
		a.typingHint = "先写一点，再按 Enter"
	} else {
		a.typingHint = "还没对上，再检查一下"
		if !a.typingItemErr {
			a.typingItemErr = true
			if a.Prog.Settings.Sound {
				sfx.Wrong()
			}
		}
	}
	a.typingHintAt = time.Now()
	c.Invalidate()
}

// foldTypingPunct makes the characters a keyboard substitutes comparable with
// the ones in the dictionary: macOS turns a typed apostrophe into ’, a dash
// into –, and quotes into their curly pair. To a learner they are the same
// letter, so the app should treat them that way. Case is left alone; whether
// it matters is the learner's setting.
func foldTypingPunct(r rune) rune {
	switch r {
	case '’', '‘', '`', '´':
		return '\''
	case '“', '”':
		return '"'
	case '–', '—', '−':
		return '-'
	}
	return r
}

// foldTypingRune is the case-blind fold the app compared with before the
// case setting existed.
func foldTypingRune(r rune) rune {
	return unicode.ToLower(foldTypingPunct(r))
}

// typingSame compares one written character with one expected character.
// Punctuation is always folded; capitals matter only when the learner asked
// for them to.
func (a *App) typingSame(written, want rune) bool {
	if a.Prog.Settings.TypingCase {
		return foldTypingPunct(written) == foldTypingPunct(want)
	}
	return foldTypingRune(written) == foldTypingRune(want)
}

// typingNorm is the form two answers are compared in: folded characters, one
// space between words, no leading or trailing space. Case is kept when the
// learner asked capitals to matter.
func typingNorm(s string, caseSensitive bool) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		if r == '…' {
			b.WriteString("...")
			space = false
			continue
		}
		r = foldTypingPunct(r)
		if !caseSensitive {
			r = unicode.ToLower(r)
		}
		if unicode.IsSpace(r) {
			if !space {
				b.WriteRune(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// typingAnswerMatches accepts the answer a person means, not the bytes they
// typed. Besides folded characters and spaces, a sentence's final stop may be
// left off: it is the one character a keyboard habitually swallows, and
// everything before it still has to be exact. A capital that the setting
// makes meaningful is not forgiven.
func typingAnswerMatches(got, want string, caseSensitive bool) bool {
	g, w := typingNorm(got, caseSensitive), typingNorm(want, caseSensitive)
	if g == w {
		return true
	}
	trim := func(s string) string { return strings.TrimRight(s, ".!?") }
	return g != "" && trim(g) == trim(w)
}

// typingFeed reads the difference between last frame's field and this one.
// Only appended characters are judged: a backspace is a correction, not a new
// mistake. The first attempt at each position is what the record keeps.
func (a *App) typingFeed(answer string) {
	if a.typingTyped == a.typingSeen {
		return
	}
	if !a.typingClearAt.IsZero() {
		// A mistake is being shown: the line is about to be emptied, so
		// anything typed during the shake is not judged as a new attempt.
		a.typingSeen = a.typingTyped
		return
	}
	oldR := []rune(a.typingSeen)
	newR := []rune(a.typingTyped)
	target := []rune(answer)
	if len(newR) > len(oldR) && string(newR[:len(oldR)]) == string(oldR) {
		a.typingHint = ""
		for i := len(oldR); i < len(newR); i++ {
			// The switch under the key, in the recording the learner chose.
			// It is its own sound, so it is not tied to the answer cues.
			sfx.Key()
			a.typingAttempts++
			if a.typingStarted.IsZero() {
				a.typingStarted = time.Now()
			}
			if i < len(target) && a.typingSame(newR[i], target[i]) {
				a.typingCorrect++
				a.typingCombo++
				if a.typingCombo > a.typingBestCombo {
					a.typingBestCombo = a.typingCombo
				}
			} else {
				a.typingErrors++
				a.typingCombo = 0
				if !a.typingItemErr {
					a.typingItemErr = true
					if a.Prog.Settings.Sound {
						sfx.Wrong()
					}
				}
				// One wrong letter ends the attempt: the word gives a short
				// shake, then the line is emptied for a fresh try rather
				// than letting the rest of the word be typed over it.
				if a.typingClearAt.IsZero() {
					a.typingShakeAt = time.Now()
					a.typingClearAt = time.Now().Add(typingMissBeat)
				}
			}
			if a.typingRunKeys == nil {
				a.typingRunKeys = map[string]domain.TypingKey{}
			}
			if i < len(target) && !unicode.IsSpace(target[i]) {
				k := strings.ToLower(string(target[i]))
				st := a.typingRunKeys[k]
				st.Attempts++
				if !a.typingSame(newR[i], target[i]) {
					st.Errors++
				}
				a.typingRunKeys[k] = st
			}
		}
	} else if len(newR) < len(oldR) {
		// A backspace is a key too, but it is not judged.
		sfx.Key()
	}
	a.typingSeen = a.typingTyped
	if !a.typingStarted.IsZero() && typingAnswerMatches(a.typingTyped, answer, a.Prog.Settings.TypingCase) {
		a.typingComplete()
	}
}

// typingComplete marks an item done and lets the last letter rest before the
// next prompt arrives.
func (a *App) typingComplete() {
	if !a.typingAdvanceAt.IsZero() {
		return
	}
	a.typingAdvanceAt = time.Now().Add(240 * time.Millisecond)
	if a.typingIdx < len(a.typingQueue) {
		a.typingRunChars += len([]rune(a.typingQueue[a.typingIdx].Answer))
	}
	if a.Prog.Settings.Sound {
		sfx.Correct()
	}
}

// typingAdvance moves to the next item, or closes the round. The word it
// leaves behind is written into the round's per-word record first, which is
// what the shelf and the result page use to offer the misses again. force
// leaves the word even when the repeat setting would ask for another lap.
func (a *App) typingAdvance(c *ui.Context, force bool) {
	if a.typingIdx < len(a.typingQueue) {
		item := a.typingQueue[a.typingIdx]
		if a.typingRunWords == nil {
			a.typingRunWords = map[string]domain.TypingWord{}
		}
		st := a.typingRunWords[item.Word]
		st.Attempts++
		if a.typingItemErr {
			st.Errors++
			if !slices.Contains(a.typingRunWrong, item.Word) {
				a.typingRunWrong = append(a.typingRunWrong, item.Word)
			}
		}
		a.typingRunWords[item.Word] = st
		// A word that ended up written is also written into the schedule, so
		// the next review sitting sees what the keyboard has taught.
		if typingAnswerMatches(a.typingTyped, item.Answer, a.Prog.Settings.TypingCase) {
			if a.typingReviewed == nil {
				a.typingReviewed = map[string]bool{}
			}
			if !a.typingReviewed[item.Word] &&
				a.Prog.RecordTyping(item.Word, !a.typingItemErr, time.Now()) {
				a.typingReviewed[item.Word] = true
				a.save()
			}
		}
	}
	// A word can be asked for more than once. A clean pass takes another lap
	// when the setting asks for one, and the same word is written again
	// without the prompt moving: this is a drill, not a new question. A pass
	// with a mistake goes on, because the mistake is what needs attention.
	if !a.typingItemErr && !force {
		if n := a.Prog.Settings.TypingRepeatCount(); n < 0 || a.typingPass < n {
			a.typingPass++
			a.typingTyped, a.typingSeen = "", ""
			a.typingShakeAt, a.typingClearAt = time.Time{}, time.Time{}
			a.typingFocus = true
			a.typingAdvanceAt = time.Time{}
			a.typingItemErr = false
			a.typingHint = ""
			c.Invalidate()
			return
		}
	}
	a.typingIdx++
	a.typingPass = 1
	a.typingTyped, a.typingSeen = "", ""
	a.typingFocus = true
	a.typingAdvanceAt = time.Time{}
	a.typingShakeAt, a.typingClearAt = time.Time{}, time.Time{}
	a.typingItemErr = false
	a.typingHint = ""
	if a.typingIdx >= len(a.typingQueue) {
		a.typingFinish()
		// This frame was the round's last; the result page still needs the
		// frame that paints it.
		c.Invalidate()
		return
	}
	// Read the prompt that just arrived, so the voice always belongs to the
	// word on screen rather than to the one that was just finished.
	a.say(a.typingQueue[a.typingIdx].Say)
	c.Invalidate()
}

// typingSkip is Tab: leave this prompt without writing it. It counts as a
// miss for the word record, because a word left behind is a word to see
// again, but it does not touch the character accuracy.
func (a *App) typingSkip(c *ui.Context) {
	if a.typingView != 1 || a.typingIdx >= len(a.typingQueue) {
		return
	}
	a.typingItemErr = true
	a.typingAdvance(c, true)
}

// advanceStudyFromRound connects keyboard practice to the course in exactly
// one case: a round drawn from 本课. Finishing that round finishes the lesson,
// so the path — and every page that reads NextLesson — moves to the next one.
// A whole-book group round only records its group; a retry of missed words
// owns neither. The two stores never cross.
func (a *App) advanceStudyFromRound(acc float64) {
	now := time.Now()
	if a.typingRoundLesson != "" {
		// 本课 completed. Accuracy is kept on a 0..1 scale, as lessons use.
		score := float32(acc / 100)
		if score > 1 {
			score = 1
		}
		perfect := a.typingErrors == 0 && score >= 0.95
		a.Prog.FinishLesson(a.typingRoundLesson, score, perfect, now)
		return
	}
	if a.typingRoundGroup >= 0 {
		// 整本书 completed one group. This never writes Lessons, and the
		// group is banked against the book and length the round drew from.
		book := a.typingRoundBook
		if book == "" {
			book = a.typingBook()
		}
		size := a.typingRoundSize
		if size <= 0 {
			size = a.typingCount
		}
		a.Prog.FinishTypingGroup(book, a.typingRoundGroup, size)
	}
}

// typingFinish banks the round and shows its result. A round left before a
// single key was judged is not a run: it returns to the shelf rather than
// writing a zero into the record.
func (a *App) typingFinish() {
	if a.typingView != 1 {
		return
	}
	a.typingListOpen, a.typingListClosing = false, false
	a.typingHint = ""
	if a.typingAttempts == 0 {
		a.typingView = 0
		return
	}
	secs := 0.0
	if !a.typingStarted.IsZero() {
		secs = time.Since(a.typingStarted).Seconds()
	}
	wpm := 0.0
	if secs > 0 {
		wpm = float64(a.typingRunChars) / 5 / (secs / 60)
	}
	acc := 0.0
	if a.typingAttempts > 0 {
		acc = float64(a.typingCorrect) / float64(a.typingAttempts) * 100
	}
	a.typingRunWPM, a.typingRunAcc, a.typingRunSecs = wpm, acc, secs
	run := domain.TypingRun{
		At: time.Now().Unix(), Mode: typingModeNames[a.typingMode],
		Source: typingSourceNames[a.typingSource], Items: a.typingIdx,
		Chars: a.typingRunChars, Errors: a.typingErrors, Seconds: secs,
		WPM: wpm, Accuracy: acc,
	}
	a.Prog.AddTypingRun(run, a.typingRunKeys, a.typingRunWords, secs)
	a.advanceStudyFromRound(acc)
	// A finished typing set is a full sitting: it lights the flame the same
	// way a finished lesson does.
	a.Prog.CompleteDay(time.Now())
	a.save()
	a.typingResultAt = time.Now()
	a.typingResultRun++
	a.tossConfetti()
	a.ticketNote, a.ticketNoteAt = "", time.Time{}
	a.typingView = 2
	if a.Prog.Settings.Sound {
		sfx.Done()
	}
}

// typingBack leaves the round or the result for the shelf. The round is not
// saved: a half-typed sentence is not a sitting worth keeping.
func (a *App) typingBack() {
	a.typingListOpen, a.typingListClosing = false, false
	a.typingCardOpen = false
	if a.typingView != 0 {
		a.typingView = 0
		a.typingAdvanceAt = time.Time{}
	}
}

// typingOpenList raises the sitting's word list. While it is up the hidden
// input is out of the tree, so the sheet owns the keyboard.
func (a *App) typingOpenList(c *ui.Context) {
	if a.typingListOpen {
		return
	}
	a.typingListOpen = true
	a.typingListClosing = false
	a.typingListAt = time.Now()
	a.typingListFrames = 0
	a.typingListScrolled = false
	a.typingListScroll.Y = 0
	c.Invalidate()
}

// typingCloseList sends the sheet back along the path it arrived on. The
// keyboard is taken back when the retreat has finished, not when it starts.
func (a *App) typingCloseList(c *ui.Context) {
	if !a.typingListOpen || a.typingListClosing {
		return
	}
	a.typingListOpen = false
	a.typingListClosing = true
	a.typingListCloseAt = time.Now()
	a.typingListFrames = 0
	c.Invalidate()
}

// typingWordsSheet is the round's own dictionary: every prompt of this
// sitting with the word, the sound, the meaning and the example, the current
// one marked. It is an inspector, not a dialog: flush to the right edge of
// the window, full height, rounded only on the side it opens from. It slides
// in from that edge, leaves the same way, and a click on the page closes it
// without a veil over the word being typed.
func (a *App) typingWordsSheet(c *ui.Context, tk design.Palette) {
	if !a.typingListOpen && !a.typingListClosing {
		return
	}
	if a.typingListClosing {
		a.typingListFrames++
		if a.typingListFrames >= 2 && time.Since(a.typingListCloseAt) >= design.SheetExit {
			a.typingListClosing = false
			a.typingListFrames = 0
			a.typingListScroll.Y = 0
			a.typingFocus = true
			c.Invalidate()
			return
		}
		c.After(time.Until(a.typingListCloseAt.Add(design.SheetExit)))
	}
	close := func() { a.typingCloseList(c) }
	winW, _ := c.Size()
	width := min(float32(380), winW-24)
	k := windowIn(a.typingListAt, a.typingListCloseAt, a.typingListClosing)

	// The only thing the page loses while the panel is up is the click: the
	// round stays lit and readable behind the list.
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		if !a.typingListClosing {
			back.OnClick(close)
		}
	})
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Right(0).Top(0).Bottom(0).Width(width).
			Radius(18, 0, 0, 18).Modal()
		panel.OnClick(func() {})
		if a.typingListClosing {
			panel.PassThrough()
		}
		windowSurface(c, tk, panel, k, a.typingListClosing)
		// Home is flush with the edge; as k falls the panel travels past it,
		// far enough that its wide shadow clears the window too. It stays
		// opaque on the way: an inspector is a solid surface moving, not a
		// sheet dissolving over the page.
		panel.Opacity(1).Translate((width+120)*(1-k), 0)
		panel.Children(func() {
			inner := ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0)
			inner.Children(func() {
				a.typingWordsHead(c, tk, close)
				a.typingWordsList(c, tk)
			})
		})
	})
}

// typingWordsHead is the panel's title and the one line that says what is in
// it. For the whole-book source the group picker lives here: the learner can
// change which group this book continues from without leaving the word list
// and without any buttons on the shelf.
func (a *App) typingWordsHead(c *ui.Context, tk design.Palette, close func()) {
	ui.Column(c).Shrink(0).Padding(22, 20, 16, 20).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				text(c, "本组词", design.SizeHeadline, 700, tk.Text)
				text(c, a.typingSheetSubtitle(), design.SizeCaption, 400, tk.Faint).
					MaxLines(1).Ellipsis("…")
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 15, 28, tk.Muted); clicked {
				close()
			}
		})
		if book, group, size := a.typingSheetGroup(); group >= 0 {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				text(c, "打字组", design.SizeMicro, 600, tk.Faint).Shrink(0)
				a.typingSheetGroupSelect(c, tk, book, group, size)
			})
		}
	})
	a.typingPanelRule(c, tk)
}

// typingSheetGroup is the book, group and group length the 本组词 sheet is
// looking at. During a whole-book round the pinned source wins; the group
// follows the saved continue point so a choice made in the sheet shows at once.
func (a *App) typingSheetGroup() (string, int, int) {
	if a.typingSource != 1 {
		return "", -1, 0
	}
	book := a.typingRoundBook
	size := a.typingRoundSize
	if a.typingRoundGroup < 0 || book == "" {
		book, size = a.typingBook(), a.typingCount
	}
	if size <= 0 {
		size = a.typingCount
	}
	total := domain.TypingGroupCount(book, size)
	if total == 0 {
		return book, -1, size
	}
	group := a.Prog.TypingNextGroup(book, size)
	if group < 0 || group >= total {
		group = 0
	}
	return book, group, size
}

// typingSheetGroupSelect is a small select inside the sheet, styled by the
// theme: the native popup elsewhere, the pencil sheet in the sketch theme.
// Choosing a row moves that book's continue point; if a whole-book round of
// the same book is on screen, it also switches the live round at once — the
// words, their fixed order and the position all follow the chosen group.
func (a *App) typingSheetGroupSelect(c *ui.Context, tk design.Palette, book string, group, size int) {
	total := domain.TypingGroupCount(book, size)
	if total <= 0 {
		return
	}
	options := make([]string, total)
	for i := range options {
		options[i] = "第" + itoa(i+1) + "组 · " +
			itoa(len(domain.TypingGroupWords(book, i, size))) + "词"
	}
	current := options[group]
	picked := current
	if tk.Sketch {
		picked, _ = sketchSelect(c, tk, "type-sheet-group", current, options, 0,
			a.sketchSelScroll("type-sheet-group"))
	} else {
		ui.Select(c, &picked, options).Grow(1).Basis(0).Height(34)
	}
	for i, opt := range options {
		if opt == picked && i != group {
			a.switchTypingGroup(book, i, size)
			c.Invalidate()
			return
		}
	}
}

// switchTypingGroup moves a book's continue point to group. If the live round
// is a whole-book round of this same book and size, the round is rebuilt on
// the chosen group immediately instead of waiting for the next group.
func (a *App) switchTypingGroup(book string, group, size int) {
	if group < 0 || group >= domain.TypingGroupCount(book, size) {
		return
	}
	if a.typingSource == 1 && a.typingView == 1 && a.typingRoundGroup >= 0 &&
		a.typingRoundBook == book && a.typingRoundSize == size {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		items := a.typingGroupItems(rng, book, group, size)
		if len(items) == 0 {
			a.note = "这一组没有当前模式可用的内容。"
			a.noteAt = time.Now()
			return
		}
		a.Prog.SelectTypingGroup(book, group, size)
		a.typingRoundBook = book
		a.typingRoundGroup = group
		a.typingRoundSize = size
		a.typingBegin(items)
		return
	}
	a.Prog.SelectTypingGroup(book, group, size)
	a.save()
}

// typingSheetSubtitle names the words the sheet is showing and where the
// hands are. The position is counted in the displayed order, not the round's
// internal index, so row 18 is never described as word one.
func (a *App) typingSheetSubtitle() string {
	items := a.typingSheetItems()
	sub := itoa(len(items)) + " 个词"
	book, group, _ := a.typingSheetGroup()
	if group >= 0 {
		if d, ok := domain.DictByID(book); ok {
			sub = d.Title + " · " + sub
		}
		sub += " · 第 " + itoa(group+1) + " 组"
		if group == a.typingRoundGroup {
			sub += " · 正在打第 " + itoa(a.typingSheetCurrentIndex(items)) + " 个"
		} else {
			sub += " · 下轮继续"
		}
		return sub
	}
	return sub + " · 正在打第 " + itoa(a.typingSheetCurrentIndex(items)) + " 个"
}

// typingSheetCurrentIndex reports the current word's place in the list the
// learner actually sees. A one-based fallback keeps the line sane if the word
// is no longer in the sheet.
func (a *App) typingSheetCurrentIndex(items []typingItem) int {
	word := a.typingSheetCurrentWord()
	if word == "" {
		return 0
	}
	for i, item := range items {
		if item.Word == word {
			return i + 1
		}
	}
	return a.typingIdx + 1
}

// typingSheetItems is the sheet's word set. The whole-book source uses the
// shuffled order fixed for that group, so the list and the typing queue agree;
// other sources keep the round's queue. It is a view of words, not a round.
func (a *App) typingSheetItems() []typingItem {
	book, group, size := a.typingSheetGroup()
	if group < 0 {
		return a.typingQueue
	}
	ids := a.Prog.TypingGroupOrder(book, group, size, nil)
	out := make([]typingItem, 0, len(ids))
	for _, id := range ids {
		w := domain.MustWord(id)
		if w.EN == "" {
			continue
		}
		out = append(out, a.typingDisplayItem(w))
	}
	return out
}

// typingDisplayItem shows a word with its own gloss and example regardless
// of the round's mode: a sentence round still needs to show the word that
// sits behind the sentence.
func (a *App) typingDisplayItem(w domain.Word) typingItem {
	return typingItem{
		Word: w.EN, Answer: w.EN, Prompt: w.ZH, Gloss: w.ZH,
		POS: w.POS, IPA: w.IPA, Example: w.Example, ExampleZH: w.ExampleZH,
		Sub: strings.TrimSpace(w.POS + " · " + w.IPA), Say: w.EN,
	}
}

// typingSheetCurrentWord is the word the round is on, used only to mark the
// current row when the sheet is showing that same group.
func (a *App) typingSheetCurrentWord() string {
	if a.typingIdx < 0 || a.typingIdx >= len(a.typingQueue) {
		return ""
	}
	item := a.typingQueue[a.typingIdx]
	if item.Word != "" {
		return item.Word
	}
	return item.Answer
}

// typingWordsList is every prompt of the sitting, in order, the current one
// raised so the eye finds its place. The rows are cards rather than a table:
// each one is a rounded target that speaks its word when tapped.
func (a *App) typingWordsList(c *ui.Context, tk design.Palette) {
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).
		TrackScroll(&a.typingListScroll)
	items := a.typingSheetItems()
	_, sheetGroup, _ := a.typingSheetGroup()
	curWord := a.typingSheetCurrentWord()
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(8, 10, 12, 10).Gap(2).Children(func() {
			for i, item := range items {
				cur := i == a.typingIdx
				if sheetGroup >= 0 {
					cur = sheetGroup == a.typingRoundGroup &&
						curWord != "" && item.Word == curWord
				}
				a.typingWordsRow(c, tk, i, item, cur)
			}
		})
	})
}

// typingPanelRule is the hairline under the panel's head, drawn edge to edge
// as an inspector's are.
func (a *App) typingPanelRule(c *ui.Context, tk design.Palette) {
	ui.Box(c).Shrink(0).Height(1).FillWidth().Background(tk.Border)
}

// typingWordsRow is one word of the sitting: its place, the word, the sound,
// the meaning and the example. The whole row is the play button: tapping it
// says the word while the eyes stay on the list.
func (a *App) typingWordsRow(c *ui.Context, tk design.Palette, i int, item typingItem, cur bool) {
	word := item.Word
	if word == "" {
		word = item.Answer
	}
	state := a.Prog.Card(word).State

	row := ui.ButtonBase(c).Key("type-row·"+itoa(i)).FillWidth().
		Padding(10, 10, 11, 10).Radius(12).Column().AlignItems(ui.Start).Gap(2).
		Cursor(ui.CursorPointer)
	row.Label(word)
	bg := ui.Transparent
	switch {
	case cur:
		bg = withAlpha(tk.Accent, 0.10)
	case row.Hovered():
		bg = tk.Well
	}
	row.Background(row.AnimateColor("bg", bg, design.Cross))
	pressPose(row)
	// The sheet opens on the word being typed rather than at the top of the
	// sitting: the current row is the only one a learner is looking for.
	if cur && !a.typingListScrolled {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{
			Block: ui.ScrollCenter, Animation: &ui.Smooth,
		})
		a.typingListScrolled = true
	}
	typingRowIn(c, row, a.typingListAt, i, a.typingListClosing)
	if row.Clicked() {
		a.say(item.Say)
		c.Invalidate()
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Box(c).Width(16).Shrink(0).Children(func() {
				text(c, itoa(i+1), design.SizeMicro, 500, tk.Faint)
			})
			text(c, word, design.SizeBody, 650, pickColor(cur, tk.Accent, tk.Text)).
				MaxLines(1).Ellipsis("…")
			if item.IPA != "" {
				text(c, "["+item.IPA+"]", design.SizeMicro, 400, tk.Faint).
					MaxLines(1).Ellipsis("…")
			}
			ui.Spacer(c).Grow(1)
			// A word the schedule already knows is marked here: the typing
			// app is not a separate island, it sees what 学习 has taught.
			if state != domain.StateNew {
				text(c, typingStateLabel(state), design.SizeMicro, 500, tk.Faint)
			}
			if cur {
				chip(c, tk, "当前", nil, tk.Accent, withAlpha(tk.Accent, 0.14))
			}
			iconCol := tk.Faint
			if row.Hovered() {
				iconCol = tk.Muted
			}
			ui.Icon(c, lucide.Volume2()).FontSize(13).TextColor(iconCol)
		})
		// The meaning and the example line up under the word rather than
		// under the number, which keeps the column of text one block.
		body := ui.Column(c).FillWidth().PaddingLeft(23).Gap(2)
		body.Children(func() {
			if item.Gloss != "" {
				text(c, item.Gloss, design.SizeCaption, 400, tk.Muted).
					MaxLines(2).Ellipsis("…")
			}
			if item.Example != "" && item.Example != item.Word {
				text(c, item.Example, design.SizeCaption, 400, tk.Text).
					MaxLines(2).Ellipsis("…")
				if item.ExampleZH != "" {
					text(c, item.ExampleZH, design.SizeMicro, 400, tk.Faint).
						MaxLines(2).Ellipsis("…")
				}
			}
		})
	})
}

// typingStateLabel names where a word already stands in the memory schedule,
// so the keyboard app can show what the learner has met before.
func typingStateLabel(s domain.CardState) string {
	switch s {
	case domain.StateLearning:
		return "学习中"
	case domain.StateReview:
		return "复习中"
	case domain.StateRelearning:
		return "重学"
	}
	return "新词"
}

// typingRowIn unrolls the list: each row waits a beat behind the one above
// it and fades up, so the panel lays itself out without anything sliding down
// the page.
func typingRowIn(c *ui.Context, e ui.Element, shownAt time.Time, i int, closing bool) {
	if closing || design.Still() || shownAt.IsZero() {
		return
	}
	delay := time.Duration(min(i, 12)) * 18 * time.Millisecond
	t := float32(time.Since(shownAt)-delay) / float32(220*time.Millisecond)
	if t >= 1 {
		return
	}
	c.Invalidate()
	t = max(0, t)
	ease := 1 - (1-t)*(1-t)*(1-t)
	e.Opacity(ease)
}

// typingWPM is the live speed, counted from the first keystroke and from the
// characters already accepted.
func (a *App) typingWPM() float64 {
	if a.typingStarted.IsZero() {
		return 0
	}
	secs := time.Since(a.typingStarted).Seconds()
	if secs <= 0 {
		return 0
	}
	chars := a.typingRunChars + a.typingCorrect
	return float64(chars) / 5 / (secs / 60)
}

// typingAccuracy is the share of first attempts that were right.
func (a *App) typingAccuracy() float64 {
	if a.typingAttempts == 0 {
		return 100
	}
	return float64(a.typingCorrect) / float64(a.typingAttempts) * 100
}

// typingTotalChars counts every character typed in finished rounds.
func (a *App) typingTotalChars() int {
	n := 0
	for _, r := range a.Prog.TypingRuns() {
		n += r.Chars
	}
	return n
}

// typingTodayChars counts the characters typed since midnight.
func (a *App) typingTodayChars() int {
	today := time.Now().Format("2006-01-02")
	n := 0
	for _, r := range a.Prog.TypingRuns() {
		if time.Unix(r.At, 0).Format("2006-01-02") == today {
			n += r.Chars
		}
	}
	return n
}

// clockSpan writes a duration as m:ss, so a four-second round does not read
// as 0:04 seconds with a trailing unit.
func clockSpan(d time.Duration) string {
	secs := int(math.Round(d.Seconds()))
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// pickColor keeps a boolean choice readable at the call site.
func pickColor(on bool, yes, no ui.Color) ui.Color {
	if on {
		return yes
	}
	return no
}

// The two short lists the typing page offers instead of a font browser. The
// first entry is the app's own font; the rest are families macOS ships with
// and keeps installed, so a choice does not turn into a missing face.
var typingLatinFonts = []string{
	"", "Bradley Hand", "Georgia", "Times New Roman", "Avenir Next",
	"Helvetica Neue", "Menlo", "Courier New", "Palatino",
}

var typingCJKFonts = []string{
	"", "PingFang SC", "Songti SC", "Kaiti SC",
	"Hiragino Sans GB", "STSong", "STFangsong",
}

// typingSettings is the small panel behind the sliders button: the few
// choices that change how a round feels, in one place, saved as they are
// made. It opens above the button that owns it and leaves on a copy, so the
// eye never has to find a new corner of the window.
func (a *App) typingSettings(c *ui.Context, tk design.Palette) {
	if !a.typingSetOpen {
		return
	}
	ui.Overlay(c, func() {
		if !a.typingSetOpen {
			return
		}
		// A quiet scrim, not a modal wall: the word stays readable behind
		// the panel, and a click anywhere else closes it.
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.OnClick(func() { a.closeTypingSettings(c) })
	})
	ui.Overlay(c, func() {
		if !a.typingSetOpen {
			return
		}
		k := windowIn(a.typingSetAt, time.Time{}, false)
		panel := ui.Column(c).Absolute().Right(26).Bottom(64).Width(360).
			Radius(18).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			inner := ui.Column(c).FillWidth().Padding(16).Gap(10)
			inner.Children(func() {
				a.typingSettingsBody(c, tk)
			})
		})
	})
}

// closeTypingSettings puts the panel away and gives the keyboard back to the
// word, so a learner who changed a switch can keep typing without a click.
func (a *App) closeTypingSettings(c *ui.Context) {
	a.typingSetOpen = false
	a.typingFocus = true
	c.Invalidate()
}

func (a *App) typingSettingsBody(c *ui.Context, tk design.Palette) {
	s := &a.Prog.Settings
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		text(c, "打字设置", design.SizeBody, 700, tk.Text)
		ui.Spacer(c).Grow(1)
		if _, clicked := iconButton(c, tk, lucide.X(), 14, 26, tk.Muted); clicked {
			a.closeTypingSettings(c)
		}
	})
	hairline(c, tk)

	a.typingToggle(c, tk, "tskey", "按键音", s.TypingKeyOn(), func(v bool) {
		s.TypingKeySound = &v
		a.save()
		c.Invalidate()
	})
	if s.TypingKeyOn() {
		names := sfx.KeyNames()
		chosen := s.TypingKey
		if chosen < 0 || chosen >= len(names) {
			chosen = 0
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			picked := names[chosen]
			changed := false
			if tk.Sketch {
				picked, changed = sketchSelect(c, tk, "tskeysel", names[chosen], names, 0, a.sketchSelScroll("tskeysel"))
			} else {
				ui.Select(c, &picked, names).Grow(1).Basis(0)
				changed = picked != names[chosen]
			}
			if changed {
				next := 0
				for i, n := range names {
					if n == picked {
						next = i
						break
					}
				}
				s.TypingKey = next
				a.save()
				// Picking a switch plays it once, so the choice is heard
				// rather than read.
				sfx.SetKeyChoice(next)
				sfx.Preview()
			}
			if _, clicked := tagButton(c, tk, "tskeypreview", "试听", lucide.Volume2()); clicked {
				sfx.SetKeyChoice(s.TypingKey)
				sfx.Preview()
			}
		})
	}
	a.typingToggle(c, tk, "tsgloss", "释义", s.TypingGlossOn(), func(v bool) {
		s.TypingGloss = &v
		a.save()
		c.Invalidate()
	})
	a.typingToggle(c, tk, "tsnear", "上一个 / 下一个", s.TypingNeighboursOn(), func(v bool) {
		s.TypingNeighbours = &v
		a.save()
		c.Invalidate()
	})
	a.typingToggle(c, tk, "tscase", "区分大小写", s.TypingCase, func(v bool) {
		s.TypingCase = v
		a.save()
		c.Invalidate()
	})

	hairline(c, tk)
	text(c, "单个词循环", design.SizeMicro, 500, tk.Faint)
	if v, ok := choiceRow(c, tk, "tsloop",
		[]string{"1 遍", "3 遍", "5 遍", "无限"}, s.TypingRepeat); ok {
		s.TypingRepeat = v
		a.save()
	}

	a.typingToggle(c, tk, "tshideon", "默写模式", s.TypingHide > 0, func(v bool) {
		if v {
			s.TypingHide = 1
		} else {
			s.TypingHide = 0
		}
		a.save()
		c.Invalidate()
	})
	if s.TypingHide > 0 {
		if v, ok := choiceRow(c, tk, "tshide",
			[]string{"全部隐藏", "隐藏元音", "隐藏辅音", "随机隐藏"}, s.TypingHide-1); ok {
			s.TypingHide = v + 1
			a.save()
		}
		// The hint belongs to the drill it softens, so it only appears while
		// a mask is on.
		a.typingToggle(c, tk, "tspeek", "悬浮看答案", s.TypingPeekOn(), func(v bool) {
			s.TypingPeek = &v
			a.save()
			c.Invalidate()
		})
	}

	hairline(c, tk)
	a.typingFontRow(c, tk, "外语字体", &s.TypingFontLatin, typingLatinFonts,
		&s.TypingWordSize, 30, 96)
	a.typingFontRow(c, tk, "中文字体", &s.TypingFontCJK, typingCJKFonts,
		&s.TypingGlossSize, 10, 26)
}

// typingToggle is one row of the panel: a label, and the two-state control
// the rest of the app already uses for a switch. Its keys are namespaced by
// the row so two switches never share a hit target.
func (a *App) typingToggle(c *ui.Context, tk design.Palette, key, label string,
	on bool, pick func(bool)) {
	ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Children(func() {
		text(c, label, design.SizeCallout, 500, tk.Text)
		ui.Spacer(c).Grow(1)
		track := ui.Row(c).Shrink(0).Height(28).Padding(3).Gap(2).Radius(9).
			Background(tk.Well)
		if tk.Sketch {
			track = skFrame(track, tk, 9)
		}
		track.Children(func() {
			a.segment(c, tk, key, "关", !on, func() { pick(false) })
			a.segment(c, tk, key, "开", on, func() { pick(true) })
		})
	})
}

// typingFontRow is the font choice without a browser: a slider for the size
// at a glance, and a drop-down that names the face the word will be written
// in. The first choice is always the app's own font, shown as 系统默认, so
// the default is never quietly replaced — a hand-written face is something
// the learner picks from the list rather than something a theme imposes.
// The size and the face share the row, because neither means much without
// the other and two rows would read as two unrelated settings.
func (a *App) typingFontRow(c *ui.Context, tk design.Palette, label string,
	value *string, choices []string, size *int, lo, hi int) {
	labels := make([]string, len(choices))
	if len(labels) > 0 {
		labels[0] = "系统默认"
	}
	for i := 1; i < len(choices); i++ {
		labels[i] = choices[i]
	}
	curLabel := "系统默认"
	if *value != "" {
		curLabel = *value
	}
	ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(6).Children(func() {
		text(c, label, design.SizeCallout, 500, tk.Text).Width(56).Shrink(0)
		px := float64(*size)
		if tk.Sketch {
			sketchSlider(c, tk, "font-size-"+label, &px, float64(lo), float64(hi)).Grow(1).Basis(0)
		} else {
			ui.Slider(c, &px, float64(lo), float64(hi)).Grow(1).Basis(0)
		}
		if n := int(math.Round(px)); n != *size {
			*size = n
			// A drag changes the value on every frame, and every write
			// marshals the whole record: the size is kept in memory at once
			// and written when the hand has stopped moving.
			a.saveSoon(c)
			c.Invalidate()
		}
		text(c, itoa(*size), design.SizeMicro, 500, tk.Faint).Width(20).
			TextAlign(ui.End)
		var picked string
		picked = curLabel
		if tk.Sketch {
			picked, _ = sketchSelect(c, tk, "font"+label, curLabel, labels, 108, a.sketchSelScroll("font"+label))
		} else {
			ui.Select(c, &picked, labels).Width(108)
		}
		if picked != curLabel {
			if picked == "系统默认" {
				*value = ""
			} else {
				*value = picked
			}
			a.save()
			c.Invalidate()
		}
	})
}
