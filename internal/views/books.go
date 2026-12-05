package views

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// Choosing a word list. A learner's goal decides which list is worth their
// evenings, and the app should say so in words rather than in a settings
// dialog full of codes.

func (a *App) booksPage(c *ui.Context, tk design.Palette) {
	current := a.Prog.Settings.Book
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.booksScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(12).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			a.backRow(c, tk)

			ui.Column(c).Gap(4).Children(func() {
				text(c, "选择词书", design.SizeTitle, 700, tk.Text)
				text(c, "选中的词书决定学习路径。已经学过的课不会丢，换回来还在原来的位置。",
					design.SizeCallout, 400, tk.Muted)
			})

			list := ui.Column(c).FillWidth().Gap(10)
			design.RiseIn(c, list)
			list.Children(func() {
				for _, b := range domain.Books() {
					a.bookCard(c, tk, b, b.ID == current)
				}
			})

			text(c, "词表来自 ECDICT（MIT），共 "+itoa(domain.WordCount())+" 个词，按考试频率分段。",
				design.SizeMicro, 400, tk.Faint)
		})
	})
}

// bookCard is one word list, with what it holds and how far the learner is.
func (a *App) bookCard(c *ui.Context, tk design.Palette, b domain.Book, selected bool) {
	done, total, words := a.Prog.BookProgress(b)
	card := ui.ButtonBase(c).Key("book" + b.ID).FillWidth().Padding(16).
		Radius(design.RadiusCard).Column().Gap(10).Cursor(ui.CursorPointer)
	card.Label(b.Title)
	card.Border(1, tk.Border)
	if selected {
		card.BorderColor(tk.BorderStrong)
	}
	bg := tk.Surface
	if selected {
		bg = tk.Raised
	}
	card.Background(card.AnimateColor("bg", bg, design.Cross))
	if card.Hovered() && !selected {
		card.Background(card.AnimateColor("bg", tk.Raised, design.Cross))
	}
	pressPose(card)

	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, b.Title, design.SizeHeadline, 700, tk.Text)
					if selected {
						// The chosen one is marked with the same green as a
						// right answer, because it is one.
						pill(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
					}
				})
				text(c, b.Sub, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
			})
			ui.Column(c).Shrink(0).AlignItems(ui.End).Gap(2).Children(func() {
				text(c, itoa(words)+" 词", design.SizeCaption, 600, tk.Text)
				text(c, itoa(total)+" 课", design.SizeMicro, 400, tk.Faint)
			})
		})

		// Progress inside the book is worth a line even at zero: an empty
		// bar is a beginning, not a hole.
		p := bar(c, tk, float32(done)/float32(max(1, total)), "book"+b.ID)
		p.FillWidth()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, itoa(done)+" 课已学", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
			if selected {
				text(c, "路径正在显示这本", design.SizeMicro, 400, tk.Success)
			} else {
				text(c, "切换", design.SizeMicro, 500, tk.Muted)
			}
		})
	})

	if card.Clicked() && !selected {
		a.Prog.Settings.Book = b.ID
		a.save()
		a.openUnit = 0
		a.showHistory = false
		a.noteNow("已切换到 " + b.Title)
		a.screen = ScreenHome
	}
}
