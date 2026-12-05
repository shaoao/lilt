package views

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// 词库 is the shelf: every word list the app carries, what each one holds,
// and how far the learner already is in it.
//
// A learner does not study "the dictionary". They study 中考, or 四级, or
// 考研, and they change their mind about which one matters. So the shelf is
// not a settings drop-down: it is a page with the books on it, the one being
// walked at the top, and each book's own progress kept the way a bookmark
// keeps a place.

func (a *App) booksPage(c *ui.Context, tk design.Palette) {
	cur, _ := a.dict()
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.booksScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(12).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "词库", design.SizeTitle, 700, tk.Text)
				text(c, "九本词书，选一本开始。每本各自记着学到哪一课，换回来就在原处。",
					design.SizeCallout, 400, tk.Muted)
			})

			a.shelfCurrent(c, tk, cur)
			a.shelf(c, tk, cur.ID)

			text(c, "词表由 ECDICT（MIT）生成，共 "+itoa(domain.WordCount())+
				" 个词，按考试所属分组；每组之内按使用频率排序，一个单元十二课，难词在后。",
				design.SizeMicro, 400, tk.Faint)
		})
	})
}

// shelfCurrent is the book being walked: the one thing on this page that is
// not a choice but a continuation.
func (a *App) shelfCurrent(c *ui.Context, tk design.Palette, cur domain.Dict) {
	done, total, known := a.Prog.DictProgress(cur)
	box := card(c, tk).Padding(18).Gap(14)
	design.RiseIn(c, box)

	next, hasNext := domain.LessonByID(a.Prog.NextLessonID())

	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Column(c).Shrink(0).Children(func() {
				r := ring(c, tk, float32(done)/float32(max(1, total)), 56, 5)
				r.Children(func() {
					ui.Box(c).Fill().Center().Children(func() {
						text(c, itoa(int(100*float32(done)/float32(max(1, total))))+"%",
							13, 700, tk.Text)
					})
				})
			})

			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				text(c, "正在学", design.SizeMicro, 600, tk.Faint).LetterSpacing(1)
				text(c, cur.Title, design.SizeHeadline, 700, tk.Text)
				line := itoa(done) + " / " + itoa(total) + " 课 · 已认识 " + itoa(known) + " 词"
				if hasNext {
					line = next.Title + " · " + line
				}
				text(c, line, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
			})

			if hasNext {
				btn, clicked := primaryAt(c, tk, "继续", true, 44)
				btn.PaddingX(20)
				_ = btn
				if clicked {
					a.startLesson(next.ID)
				}
			} else {
				pill(c, tk, "这本书学完了", lucide.Check(), tk.Success, tk.SuccessTint)
			}
		})
	})
}

// shelf lists the books in groups. Grouping is what makes nine of them
// readable: they are not nine equal choices, they are three stages of one
// road. The book being walked is not repeated here — it is the card above,
// and the same book twice on one screen is the kind of clutter this page is
// meant to avoid.
func (a *App) shelf(c *ui.Context, tk design.Palette, current string) {
	groups := []string{"起步", "升学", "大学", "留学", "进阶"}
	run := uint64(1)
	for _, g := range groups {
		var in []domain.Dict
		for _, d := range domain.Dicts() {
			if d.Group == g && d.ID != current {
				in = append(in, d)
			}
		}
		if len(in) == 0 {
			continue
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			text(c, g, design.SizeMicro, 600, tk.Faint).LetterSpacing(1.2)
			for i, d := range in {
				card := a.bookCard(c, tk, d, d.ID == current)
				stagger(card, run, i)
				run++
			}
		})
	}
}

// bookCard is one word list: what it holds, how much of it is met, and where
// the learner would continue inside it.
func (a *App) bookCard(c *ui.Context, tk design.Palette, d domain.Dict, selected bool) ui.Element {
	done, total, known := a.Prog.DictProgress(d)

	card := ui.ButtonBase(c).Key("book" + d.ID).FillWidth().Padding(16).
		Radius(design.RadiusCard).Column().Gap(12).Cursor(ui.CursorPointer)
	card.Label(d.Title)
	card.Border(1, tk.Border)
	bg := tk.Surface
	if selected {
		bg = tk.Raised
		card.BorderColor(tk.BorderStrong)
	}
	card.Background(card.AnimateColor("bg", bg, design.Cross))
	if card.Hovered() && !selected {
		card.Background(card.AnimateColor("bg", tk.Raised, design.Cross))
	}
	pressPose(card)

	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, d.Title, design.SizeBody, 600, tk.Text)
					if selected {
						pill(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
					}
				})
				text(c, d.Sub, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
			})

			// The numbers: what the book holds, and how much of it the
			// learner already carries. The second one is the honest
			// measure of a book that mostly overlaps the easier ones.
			ui.Column(c).Shrink(0).AlignItems(ui.End).Gap(2).Children(func() {
				text(c, itoa(d.Words)+" 词", design.SizeCaption, 600, tk.Text)
				text(c, "已认识 "+itoa(min(known, d.Words)), design.SizeMicro, 400, tk.Faint)
			})

			ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
		})

		p := bar(c, tk, float32(done)/float32(max(1, total)), "book"+d.ID)
		p.FillWidth()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, itoa(done)+" / "+itoa(total)+" 课", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
			if selected {
				text(c, "一起在学的就是这本", design.SizeMicro, 400, tk.Success)
			} else {
				text(c, "换到这本", design.SizeMicro, 500, tk.Muted)
			}
		})
	})

	if card.Clicked() && !selected {
		a.switchBook(d)
	}
	return card
}

// switchBook changes the list under the path and goes back to it. The trail
// is cleared rather than kept: the path is the root, and a shelf behind the
// path is a page nobody wants to return to.
func (a *App) switchBook(d domain.Dict) {
	a.Prog.Settings.Book = d.ID
	a.save()
	a.homeScroll = ui.ScrollState{}
	a.booksScroll = ui.ScrollState{}
	a.noteNow("已换到 " + d.Title)
	a.goHome()
}
