package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The kind bench: every shape a question can take, in one place, so a new
// one can be looked at and played without walking through a course to meet
// it. Nothing here touches the learner's record.

func (a *App) labPage(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.labScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(16).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			head := ui.Column(c).FillWidth().Gap(10).Padding(20).Radius(design.RadiusCard).
				Background(tk.Surface).Border(1, tk.Border)
			design.RiseIn(c, head)
			head.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
						text(c, "题型测试", design.SizeTitle, 700, tk.Text)
						text(c, "一次生成全部题型，或逐种试玩。这里的答题不计入学习记录。",
							design.SizeCallout, 400, tk.Muted)
					})
					btn, clicked := primaryAt(c, tk, "生成全部题型", true, 44)
					if clicked {
						a.startKindTest(nil)
					}
					_ = btn
				})
			})

			list := ui.Column(c).FillWidth().Gap(8)
			design.RiseIn(c, list)
			list.Children(func() {
				for _, k := range domain.AllKinds {
					a.kindRow(c, tk, k)
				}
			})
		})
	})
}

// kindRow is one question kind: what it asks, and a way to try it.
func (a *App) kindRow(c *ui.Context, tk design.Palette, k domain.Kind) {
	row := ui.Row(c).FillWidth().Padding(16).Radius(design.RadiusCard).
		AlignItems(ui.Center).Gap(14).Background(tk.Surface).Border(1, tk.Border)
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				text(c, k.KindName(), design.SizeBody, 600, tk.Text)
				if k == domain.KindOdd || k == domain.KindSpell {
					chip(c, tk, "新", nil, tk.AccentText, tk.Accent)
				}
			})
			text(c, k.KindNote(), design.SizeCaption, 400, tk.Muted)
		})
		if _, clicked := tagButton(c, tk, "try"+itoa(int(k)), "试一试", lucide.Play()); clicked {
			a.startKindTest([]domain.Kind{k})
		}
	})
}

// startKindTest opens a run made of the kinds asked for. An empty list
// means all of them.
func (a *App) startKindTest(kinds []domain.Kind) {
	now := time.Now()
	words := a.kindWords()
	if len(words) == 0 {
		a.note = "还没有可以出题的单词。"
		a.noteAt = now
		return
	}
	a.result = nil
	a.jump = nil
	a.sess = domain.NewTestSession(kinds, words, now, int(now.UnixNano()%9973))
	if len(a.sess.Queue) == 0 {
		a.sess = nil
		a.note = "这一组题还生成不出来，换一组词再试。"
		a.noteAt = now
		return
	}
	a.sessionStarted(now)
}

// kindWords is the material a test question is built from: the words of the
// lesson the learner is on, or the opening lesson when the course is done.
func (a *App) kindWords() []string {
	book := a.Prog.Settings.Book
	next := a.Prog.NextLessonIn(book)
	if l, ok := domain.LessonByID(next); ok && len(l.Words) > 0 {
		return l.Words
	}
	for _, l := range domain.LessonsIn(book) {
		if len(l.Words) > 0 {
			return l.Words
		}
	}
	for _, l := range domain.LessonsIn(domain.BookIntro) {
		if len(l.Words) > 0 {
			return l.Words
		}
	}
	return nil
}
