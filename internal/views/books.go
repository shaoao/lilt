package views

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// 词库 is the shelf: every word book the app carries, one file each.
//
// A learner does not study "the dictionary". They study 中考, or 四级, or NCE,
// and they change their mind about which one matters. So the shelf is a place
// of its own — the second tab in the top bar, not a control on the path — and
// every book on it answers the same four questions before it is opened: what
// is it for, how many words, how long it takes, and how hard it gets.

// minutesOf is how long a book takes, from its lessons: a lesson is four to
// seven words, and roughly three minutes with the feedback.
func minutesOf(d domain.Dict) int { return d.Lessons * 3 }

// spanWords writes a duration the way a person plans with it.
func spanWords(minutes int) string {
	if minutes < 60 {
		return "约 " + itoa(max(1, minutes)) + " 分钟"
	}
	h := float32(minutes) / 60
	if h < 10 {
		return "约 " + itoa(int(h)) + " 小时"
	}
	return "约 " + itoa(int(h+0.5)) + " 小时"
}

func (a *App) booksPage(c *ui.Context, tk design.Palette) {
	cur, _ := a.dict()
	total := len(domain.Dicts())

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.booksScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(16).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					sketchPageTitle(c, tk, "词库", sketchBook, 34, 28, -4)
					text(c, itoa(total)+" 本书，一本书一个文件。选一本开始，换回来还在原处。",
						design.SizeCallout, 400, tk.Muted)
				})
				btn, clicked := tagButton(c, tk, "online", "查看在线词库", lucide.Globe())
				btn.Height(34).PaddingX(12)
				btn.Label("查看在线词库")
				smallTip(c, tk, btn, "在线浏览更多词书")
				if clicked {
					a.openOnlineShelf(c)
				}
			})

			a.studyingHero(c, tk, cur)
			a.recentSection(c, tk)
			// The learner's own word lists sit with the books they are
			// actually using, not at the bottom of the catalogue under a
			// word that also names a group down there.
			a.mineSection(c, tk, cur.ID)
			a.pinnedSection(c, tk)
			a.shelf(c, tk, cur.ID)

			ui.Column(c).Gap(3).PaddingTop(4).Children(func() {
				text(c, "每行下面的那条是难度分布：墨越重，词越难（入门 · 常见 · 进阶 · 挑战）。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "想找更多词书，点右上角「查看在线词库」，打开过的会接着上次的进度。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "自己的词表放进 "+bookFolderHint()+"，重启后就会出现在这里。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
}

// bookFolderHint names the folder a learner's own books go in, without
// pretending to know the whole path on every machine.
func bookFolderHint() string { return "Application Support/Lilt/books" }

// mineSection is the word lists a learner brought with them: the only part
// of the shelf that is theirs rather than the app's.
func (a *App) mineSection(c *ui.Context, tk design.Palette, current string) {
	var mine []domain.Dict
	for _, d := range domain.Dicts() {
		if d.Group == "我的" && d.ID != current {
			mine = append(mine, d)
		}
	}
	if len(mine) == 0 {
		return
	}
	run := uint64(1)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.sectionHead(c, tk, "已下载", lampMine(tk), itoa(len(mine))+" 本")
		for i, d := range mine {
			row := a.bookRow(c, tk, d, "mine")
			stagger(row, run, i)
			run++
		}
	})
}

// recentEntry is one book in the last-studied list.
type recentEntry struct {
	d      domain.Dict
	last   int64
	online bool
}

// recentBooks is the other books worth coming back to, newest first. The book
// being walked has a card of its own and a pinned book has its own section, so
// neither is repeated here.
func (a *App) recentBooks(limit int) []recentEntry {
	// The book the page is about, resolved: a setting that names a book
	// that is no longer on the shelf falls back to the opening one, and the
	// card above would then be repeated here as "recently studied".
	cur, _ := a.dict()
	var out []recentEntry
	for _, d := range domain.Dicts() {
		if d.ID == cur.ID || a.Prog.Settings.BookPinned(d.ID) {
			continue
		}
		last := a.bookLastAt(d.ID)
		done, _, _ := a.Prog.DictProgress(d)
		if last == 0 && done == 0 {
			continue
		}
		out = append(out, recentEntry{
			d:      d,
			last:   last,
			online: domain.BookOrigin(d.ID) == domain.OriginOnline,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].last > out[j].last })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// sectionHead names a part of the shelf and lights a small lamp beside it in
// that part's own colour: green for the book being walked, blue for the
// recently studied, amber for the kept ones and violet for the rest. A glance
// down the page then sorts it before any word is read.
func (a *App) sectionHead(c *ui.Context, tk design.Palette, label string, lamp ui.Color, trailing string) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(lamp)
		text(c, label, design.SizeMicro, 600, tk.Faint).LetterSpacing(1.2)
		ui.Box(c).Grow(1)
		if trailing != "" {
			text(c, trailing, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
		}
	})
}

func lampStudying(tk design.Palette) ui.Color { return tk.Success }
func lampRecent(tk design.Palette) ui.Color   { fg, _ := levelTone(tk, 2, ""); return fg }
func lampPinned(tk design.Palette) ui.Color   { fg, _ := levelTone(tk, 0, ""); return fg }
func lampMine(tk design.Palette) ui.Color     { fg, _ := levelTone(tk, 4, ""); return fg }

// studyingHero is the one book being walked, given a card of its own: the
// next lesson by name, how far it got, and one way onward.
//
// The card is a white surface with a hairline and a soft shadow, the same
// material as every other card on the page: it is the tallest thing on the
// screen because it is the only thing asking to be resumed, not because it is
// painted a different colour. The progress line is the one place the accent
// appears, so the eye lands on it and then on the button beside it.
func (a *App) studyingHero(c *ui.Context, tk design.Palette, d domain.Dict) {
	done, total, known := a.Prog.DictProgress(d)
	if total == 0 {
		total = d.Lessons
	}
	pct := float32(0)
	if total > 0 {
		pct = float32(done) / float32(total)
	}
	next, hasNext := domain.LessonByID(a.Prog.NextLessonIn(d.ID))

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.sectionHead(c, tk, "正在学", lampStudying(tk), "")

		box := ui.ButtonBase(c).Key("hero"+d.ID).FillWidth().
			Padding(20, 22, 18, 22).Gap(15).Radius(20).Column().Cursor(ui.CursorPointer)
		box.Label(d.Title + " · 点开看这本书的详情")
		box.Background(tk.Surface).Border(1, tk.Border)
		if !tk.Dark && !tk.Sketch {
			// A card on a grey page needs the shadow to lift it; on black
			// the hairline and the value step already do the work.
			box.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.04)).
				Shadow(0, 10, 28, -12, ui.RGBA(0, 0, 0, 0.12))
		}
		box = skFrame(box, tk, 17)
		pressPose(box)
		design.RiseIn(c, box)

		box.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				spine := ui.Box(c).Size(46, 46).Radius(13).Center().Shrink(0).
					Background(tk.Well)
				if tk.Sketch {
					skOutline(spine, 12, withAlpha(tk.Ink, 0.45), 1.4, skSeed(d.ID)+1.6)
				}
				spine.Children(func() {
					text(c, initial(d.Title), 17, 700, tk.Text)
				})

				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					text(c, d.Title, design.SizeHeadline, 650, tk.Text).
						SingleLine().NoWrap()
					line := d.Sub
					if hasNext {
						line = "下一课 · " + next.Title
					}
					if line != "" {
						text(c, line, design.SizeCaption, 400, tk.Muted).
							SingleLine().NoWrap()
					}
				})

				if hasNext {
					cta := ui.ButtonBase(c).Key("herogo" + d.ID).Height(34).PaddingX(14).
						Radius(17).Row().AlignItems(ui.Center).Gap(4).
						Cursor(ui.CursorPointer).Shrink(0)
					cta.Label("继续 " + d.Title)
					// Painted, not animated in: a colour that eases in from
					// an empty element starts at black, so the one button on
					// the page that matters would fade up out of the card
					// every time the shelf is opened.
					cta.Background(tk.Accent)
					if tk.Sketch {
						cta.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.22))
						skOutline(cta, 16, withAlpha(tk.Ink, 0.82), 1.6, skSeed(d.ID)+3.4)
					}
					pressPose(cta)
					cta.Children(func() {
						text(c, "继续", design.SizeCallout, 600, tk.AccentText)
						ui.Icon(c, lucide.ChevronRight()).FontSize(14).TextColor(tk.AccentText)
					})
					if cta.Clicked() {
						a.startLesson(next.ID)
					}
				} else {
					pill(c, tk, "学完了", lucide.Check(), tk.Success, tk.SuccessTint)
				}
			})

			// The line and the two numbers under it: how far, out of how
			// much, and how many words came with it. The numbers sit on
			// one row with a spacer between them, so neither can push the
			// other into a second line on a narrow window.
			ui.Column(c).FillWidth().Gap(7).Children(func() {
				bh := float32(5)
				if tk.Sketch {
					bh = 7
				}
				track := ui.Box(c).FillWidth().Height(bh).Radius(bh / 2).
					Background(tk.Well).Clip()
				if tk.Sketch {
					track = skBarTrack(track, tk, 3.5, 2.7)
				}
				track.Children(func() {
					v := track.AnimateTo("hero-pct"+d.ID, pct, design.Settle)
					if v > 0.002 {
						fill := ui.Box(c).Height(bh).Radius(bh / 2).Background(tk.Accent).
							WidthPercent(v * 100)
						if tk.Sketch {
							fill = skBarFill(fill, tk, 3.5, 4.9)
						}
						_ = fill
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					text(c, itoa(done)+" / "+itoa(total)+" 课", design.SizeMicro, 500, tk.Faint)
					ui.Spacer(c).Grow(1)
					text(c, "已认识 "+itoa(min(known, d.Words))+" 词 · "+
						itoa(int(pct*100+0.5))+"%", design.SizeMicro, 400, tk.Faint)
				})
			})
		})

		if box.Clicked() {
			a.openDict(d.ID)
		}
	})
}

// recentSection is the books a learner is already in the middle of, minus the
// one on the card above and minus the pinned ones.
func (a *App) recentSection(c *ui.Context, tk design.Palette) {
	entries := a.recentBooks(3)
	if len(entries) == 0 {
		return
	}
	// No daily quota in the heading: the setting behind it was never read
	// by the scheduler, so the line promised a number of words a day that
	// nothing in the app kept.
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.sectionHead(c, tk, "最近在学", lampRecent(tk), "")
		for _, e := range entries {
			a.recentRow(c, tk, e)
		}
	})
}

// pinnedSection is the books kept for quick return. They are not mixed into
// the recent list: a pin is a decision, a recent visit is a fact.
func (a *App) pinnedSection(c *ui.Context, tk design.Palette) {
	books := a.pinnedBooks()
	if len(books) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		a.sectionHead(c, tk, "常用", lampPinned(tk), itoa(len(books))+" 本")
		for _, d := range books {
			a.bookRow(c, tk, d, "pin")
		}
	})
}

// pinnedBooks is the pinned books, in the order they were pinned, with the
// book on the card above left out of the repetition.
func (a *App) pinnedBooks() []domain.Dict {
	cur := a.Prog.Settings.Book
	var out []domain.Dict
	for _, id := range a.Prog.Settings.Pinned {
		if id == cur {
			continue
		}
		if d, ok := domain.DictByID(id); ok {
			out = append(out, d)
		}
	}
	return out
}

// recentRow is one book to come back to: what it is, how far it got, and the
// way onward. Double-clicking it opens the book's details, which keeps the
// row free of the two little icons that used to sit at its end.
func (a *App) recentRow(c *ui.Context, tk design.Palette, e recentEntry) {
	done, total, known := a.Prog.DictProgress(e.d)
	if total == 0 {
		total = e.d.Lessons
	}
	pct := float32(0)
	if total > 0 {
		pct = float32(done) / float32(total)
	}
	next, hasNext := domain.LessonByID(a.Prog.NextLessonIn(e.d.ID))

	row := ui.ButtonBase(c).Key("orecent" + e.d.ID).FillWidth().Padding(12).Gap(12).
		Radius(design.RadiusCard).Row().AlignItems(ui.Center).Cursor(ui.CursorPointer)
	row.Label(e.d.Title + " · 点开看这本书的详情")
	row.Border(1, tk.Border)
	// One click opens the book, so the whole row is the target: the fill
	// eases rather than switching, which is what made a hovered row look
	// like it had been repainted rather than lifted.
	bg := tk.Surface
	if row.Hovered() {
		bg = tk.Well
	}
	row.Background(row.AnimateColor("fill", bg, design.Cross))
	row = skFrame(row, tk, 15)
	smallTip(c, tk, row, "查看详情")
	pressPose(row)

	var toneFg, toneBg = tk.Muted, tk.Well
	if e.online {
		toneFg, toneBg = levelTone(tk, 2, "")
	}

	row.Children(func() {
		tileBg, tileFg := tk.Well, tk.Muted
		if e.online {
			tileBg, tileFg = toneBg, toneFg
		}
		tile := ui.Box(c).Size(42, 42).Radius(12).Center().Shrink(0).Background(tileBg)
		if tk.Sketch {
			skOutline(tile, 11, withAlpha(tk.Ink, 0.45), 1.35, skSeed(e.d.ID)+2.2)
		}
		tile.Children(func() {
			text(c, initial(e.d.Title), 15, 700, tileFg)
		})

		ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, e.d.Title, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
				if e.online {
					chip(c, tk, "在线", lucide.Globe(), toneFg, toneBg)
				} else {
					chip(c, tk, "本地", nil, tk.Muted, tk.Well)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Grow(1).Basis(0).Children(func() {
					bar(c, tk, pct, "recent"+e.d.ID)
				})
				text(c, itoa(done)+" / "+itoa(total)+" 课 · 已认识 "+itoa(min(known, e.d.Words))+" 词",
					design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
			})
		})

		if hasNext {
			btn, clicked := miniButton(c, tk, "recentgo"+e.d.ID, "继续", true, 28)
			btn.Label("继续 " + e.d.Title)
			if clicked {
				a.startLesson(next.ID)
			}
		} else if done > 0 {
			chip(c, tk, "学完", nil, tk.Success, tk.SuccessTint)
		}
	})
	if row.Clicked() {
		a.openDict(e.d.ID)
	}
}

// shelf lists the books in groups. Grouping is what makes thirteen of them
// readable: they are not thirteen equal choices, they are stages of one road.
// The book being walked is not repeated here — it is the card above, and the
// same book twice on one screen is the clutter this page exists to avoid.
func (a *App) shelf(c *ui.Context, tk design.Palette, current string) {
	groups := []string{"起步", "升学", "大学", "经典", "留学", "进阶", "兴趣"}
	run := uint64(1)
	ui.Column(c).FillWidth().Gap(14).Children(func() {
		// A rule, not a fourth heading: the three parts above are what the
		// learner is in the middle of, and everything under this line is
		// the catalogue. A heading here used to say "我的 · 12 本", which
		// counted the books on the shelf under a word that named a group
		// further down the page.
		hairline(c, tk).MarginBottom(2)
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
					row := a.bookRow(c, tk, d, "book")
					stagger(row, run, i)
					run++
				}
			})
		}
	})
}

// bookRow is one book on the shelf: what it is, what it asks, and how far the
// learner already is. A row rather than a tile: thirteen of these need to read
// as a list, the way a shelf does, not as a grid of equal cards.
func (a *App) bookRow(c *ui.Context, tk design.Palette, d domain.Dict, key string) ui.Element {
	done, total, known := a.Prog.DictProgress(d)
	if total == 0 {
		total = d.Lessons
	}

	row := ui.ButtonBase(c).Key(key + d.ID).FillWidth().Padding(14).
		Radius(design.RadiusCard).Row().AlignItems(ui.Center).Gap(14).
		Cursor(ui.CursorPointer)
	row.Label(d.Title)
	smallTip(c, tk, row, "打开 "+d.Title)
	row.Border(1, tk.Border).Background(tk.Surface)
	row.Background(row.AnimateColor("bg", tk.Surface, design.Cross))
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", tk.Raised, design.Cross))
		row.BorderColor(row.AnimateColor("bd", tk.BorderStrong, design.Cross))
	}
	row = skFrame(row, tk, 15)
	pressPose(row)

	row.Children(func() {
		// The spine: a monogram, so thirteen rows are told apart before they
		// are read.
		spine := ui.Box(c).Size(44, 44).Radius(12).Center().Shrink(0)
		spine.Background(tk.Well)
		if tk.Sketch {
			spine.Draw(func(p *ui.Painter, r ui.Rect) {
				skHatch(p, r, 9, 5.0, withAlpha(tk.Ink, 0.08), skSeed(d.ID)+4.4)
			})
			skOutline(spine, 11, withAlpha(tk.Ink, 0.45), 1.35, skSeed(d.ID)+2.8)
		}
		spine.Children(func() {
			text(c, initial(d.Title), 15, 700, tk.Muted)
		})

		ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				text(c, d.Title, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
				if done > 0 && done < total {
					chip(c, tk, "学到 "+itoa(done)+" 课", nil, tk.Muted, tk.Well)
				}
				if known > 0 {
					chip(c, tk, "已认识 "+itoa(min(known, d.Words)), nil, tk.Muted, tk.Well)
				}
			})
			text(c, d.Sub+" · "+itoa(d.Words)+" 词 · "+itoa(d.Lessons)+" 课 · "+
				spanWords(minutesOf(d)), design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
			a.difficultyBar(c, tk, d, key+"bar"+d.ID)
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(10).Children(func() {
			if done > 0 {
				text(c, itoa(int(100*float32(done)/float32(max(1, total))))+"%",
					design.SizeCaption, 600, tk.Text)
			}
			ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
		})
	})

	if row.Clicked() {
		a.openDict(d.ID)
	}
	return row
}

// stageNames is the four buckets a book's words are counted in.
var stageNames = [4]string{"入门", "常见", "进阶", "挑战"}

// stageTones is the colour of each bucket: the more ink a segment carries, the
// harder the word. Monochrome on purpose — a difficulty bar that needed four
// colours would be saying more than it knows.
func stageTones(tk design.Palette) [4]ui.Color {
	return [4]ui.Color{tk.Faint, tk.Muted, tk.Text, tk.Ink}
}

// difficultyBar is the four buckets of a book as one bar, light to dark, easy
// to hard. The segments are separated by a hairline of the page rather than
// butted together, so the bar reads as four parts instead of a gradient.
func (a *App) difficultyBar(c *ui.Context, tk design.Palette, d domain.Dict, key string) ui.Element {
	total := 0
	for _, n := range d.Stages {
		total += n
	}
	bh, brad := float32(6), float32(3)
	if tk.Sketch {
		bh, brad = 9, 4.5
	}
	box := ui.Box(c).FillWidth().Height(bh).Radius(brad).Clip()
	if total == 0 {
		return box
	}
	tones := stageTones(tk)
	v := box.AnimateTo(key, 1, design.Settle)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// Only the parts that are present get width; the dividers are
		// then spread across those, never after the last one.
		present := 0
		for _, n := range d.Stages {
			if n > 0 {
				present++
			}
		}
		x := r.X
		w := r.W * v
		seen := 0
		for i, n := range d.Stages {
			if n == 0 {
				continue
			}
			seg := w * float32(n) / float32(total)
			seen++
			draw := seg
			if seen < present {
				draw -= 2
			}
			if tk.Sketch {
				p.Fill(ui.Rect{X: x, Y: r.Y, W: max(1, draw), H: r.H}, tones[i], 3)
			} else {
				p.Fill(ui.Rect{X: x, Y: r.Y, W: max(1, draw), H: r.H}, tones[i], 2)
			}
			x += seg
		}
		if tk.Sketch {
			// The same pencil treatment the plain bars wear: hatch across
			// the filled stretch and two uneven ink lines around the strip.
			skHatch(p, ui.Rect{X: r.X, Y: r.Y, W: max(1, w), H: r.H}, 4.5, 4.8, withAlpha(tk.Ink, 0.16), skSeed(key)+1.6)
			rr := ui.Rect{X: r.X + 0.9, Y: r.Y + 0.9, W: r.W - 1.8, H: r.H - 1.8}
			p.StrokePath(skWobbleRect(rr, 4, 0.75, skSeed(key)), 1.4, withAlpha(tk.Ink, 0.58))
			p.StrokePath(skWobbleRect(rr, 4.5, 1.05, skSeed(key)+5.3), 0.7, withAlpha(tk.Ink, 0.26))
		}
	})
	return box
}

// openDict opens a book's own page rather than switching to it: looking at a
// book and committing to it are two different intentions, and a shelf that
// treats them as one is a shelf that switches books by accident.
func (a *App) openDict(id string) {
	if _, ok := domain.DictByID(id); !ok {
		return
	}
	a.dictOpen = id
	a.dictScroll = ui.ScrollState{}
	a.goTo(ScreenDict)
}

// dictPage is one book: what is in it, how hard it gets, the first words it
// will teach, and the one button that starts or continues it.
func (a *App) dictPage(c *ui.Context, tk design.Palette) {
	d, ok := domain.DictByID(a.dictOpen)
	if !ok {
		a.tabTo(ScreenBooks)
		return
	}
	done, total, known := a.Prog.DictProgress(d)
	if total == 0 {
		total = d.Lessons
	}
	cur, _ := a.dict()
	studying := cur.ID == d.ID
	next, hasNext := domain.LessonByID(a.Prog.NextLessonIn(d.ID))

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.dictScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(24).PaddingTop(20).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Column(c).Shrink(0).Children(func() {
					a.monogram(c, tk, d, 56, studying)
				})
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						text(c, d.Title, design.SizeTitle, 700, tk.Text)
						if studying {
							chip(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
						}
					})
					text(c, d.Sub, design.SizeCallout, 400, tk.Muted)
				})
				// Keeping a book at the top of the shelf is a small,
				// reversible choice, so it sits beside the title rather than
				// in a menu.
				pinned := a.Prog.Settings.BookPinned(d.ID)
				pinCol := tk.Muted
				if pinned {
					pinCol = tk.Accent
				}
				pin, clicked := iconButton(c, tk, pinIcon(pinned), 16, 32, pinCol)
				pin.Label("置顶 " + d.Title)
				smallTip(c, tk, pin, "常用置顶")
				if clicked {
					a.Prog.TogglePin(d.ID)
					a.save()
				}
			})

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.statBox(c, tk, "词", itoa(d.Words))
				a.statBox(c, tk, "课", itoa(d.Lessons))
				a.statBox(c, tk, "时长", spanWords(minutesOf(d)))
				a.statBox(c, tk, "大小", formatBytes(domain.BookBytes(d.ID)))
				a.statBox(c, tk, "已认识", itoa(min(known, d.Words)))
			})

			// The one action. A book already being walked continues; a book
			// not yet started starts; a finished book says so.
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				label, enabled := "开始学这本", true
				switch {
				case studying && hasNext:
					label = "继续 · " + next.Title
				case studying && !hasNext:
					label, enabled = "这本书学完了", false
				case done > 0:
					label = "接着学这本"
				}
				btn, clicked := primary(c, tk, label, enabled)
				btn.Grow(1)
				if clicked && enabled {
					if !studying {
						a.switchBook(d)
					}
					if hasNext {
						a.startLesson(next.ID)
					}
				}
				if studying && hasNext {
					if _, back := quiet(c, tk, "复习这本书"); back {
						a.startReviewOf(d.ID)
					}
				}
			})
			if a.note != "" && time.Since(a.noteAt) < 3*time.Second {
				// A note about this book is not a failure: "这本书今天
				// 没有到期的词" in red read like something had broken.
				text(c, a.note, design.SizeCaption, 400, tk.Muted)
			}
			if studying && !hasNext {
				text(c, "这本书的词已经走完一遍。复习会按记忆曲线把它们带回来，也可以换一本新的。",
					design.SizeCaption, 400, tk.Faint)
			}

			// What it asks of a learner, in four buckets.
			card(c, tk).Padding(16).Gap(10).Children(func() {
				text(c, "难度分布", design.SizeCaption, 600, tk.Muted)
				a.difficultyBar(c, tk, d, "detail"+d.ID)
				tones := stageTones(tk)
				ui.Row(c).FillWidth().Gap(14).Children(func() {
					for i, n := range d.Stages {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(2).Background(tones[i]).Shrink(0)
							text(c, stageNames[i]+" "+itoa(n), design.SizeMicro, 400, tk.Muted)
						})
					}
				})
			})

			// The first words, so the choice is made on words rather than on a
			// title. It is a taste of the book, not the book: 查看全部 opens
			// the whole list, searchable, over a frosted page.
			preview := domain.BookWordsPreview(d.ID, 12)
			card(c, tk).Padding(16).Gap(12).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					text(c, "这本书的前 "+itoa(len(preview))+" 个词", design.SizeCaption, 600, tk.Muted)
					ui.Spacer(c).Grow(1)
					if _, clicked := tagButton(c, tk, "dictall", "查看全部", lucide.ChevronRight()); clicked {
						a.dictAll = true
						a.allClosing = false
						a.allShownAt = time.Now()
						a.dictQuery = ""
						a.dictAllAt = ui.ListState{}
					}
				})
				for i := 0; i < len(preview); i += 2 {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(20).Children(func() {
						for j := i; j < min(i+2, len(preview)); j++ {
							a.previewWord(c, tk, preview[j])
						}
					})
				}
			})

			// The first units, as doors: a learner who wants to start in the
			// middle of a book can see where the middle is.
			if len(d.Units) > 0 {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Row(c).FillWidth().Children(func() {
						text(c, "单元", design.SizeCaption, 600, tk.Muted)
						ui.Spacer(c).Grow(1)
						text(c, itoa(len(d.Units))+" 个 · 一个单元十二课", design.SizeMicro, 400, tk.Faint)
					})
					shown := 0
					for _, idx := range d.Units {
						if shown == 6 {
							break
						}
						u, ok := domain.UnitByIndex(idx)
						if !ok {
							continue
						}
						shown++
						if a.unitRow(c, tk, u) {
							a.unitOpen = u.Index
							a.goTo(ScreenUnit)
						}
					}
					if len(d.Units) > shown {
						text(c, "还有 "+itoa(len(d.Units)-shown)+" 个单元，开始后在路径里看",
							design.SizeMicro, 400, tk.Faint)
					}
				})
			}

			text(c, "文件 "+d.ID+".json · 来自 "+d.Source, design.SizeMicro, 400, tk.Faint)
		})
	})
	a.allWords(c, tk, d)
}

// previewWord is one of the first twelve: the headword and how it sounds on
// one line, the leading meaning on the next, cut with an ellipsis rather
// than wrapped into a ragged block. Hovering it opens the lookup card, so
// the whole meaning is still one rest of the pointer away.
func (a *App) previewWord(c *ui.Context, tk design.Palette, w domain.Word) {
	ui.Column(c).Grow(1).Basis(0).Gap(2).MinHeight(38).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			text(c, w.EN, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
			if w.IPA != "" {
				text(c, w.IPA, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
			}
		})
		text(c, w.ZH, design.SizeCaption, 400, tk.Muted).SingleLine().Ellipsis("…")
	})
}

// allWords is a book's whole list, over its page: frosted behind, searchable
// inside, and built as a virtual list so three thousand words cost what ten
// cost.
func (a *App) allWords(c *ui.Context, tk design.Palette, d domain.Dict) {
	if !a.dictAll && !a.allClosing {
		return
	}
	if a.allClosing {
		if time.Since(a.allCloseAt) >= design.SheetExit {
			a.allClosing = false
			a.allShownAt = time.Now()
			a.dictQuery = ""
			return
		}
		c.After(time.Until(a.allCloseAt.Add(design.SheetExit)))
	}
	close := func() {
		if a.allClosing {
			return
		}
		// The sheet is closed at once; the flag below only keeps it drawn
		// for the frames of its retreat.
		a.dictAll = false
		a.allClosing, a.allCloseAt = true, time.Now()
		a.lookupOn = false
		c.Invalidate()
	}
	// Two layers: the frost, then the sheet. A blur paints over what was
	// painted before it, backgrounds included, so the panel cannot live in
	// the same layer as the frost and keep its own white. Stacking the
	// sheet on a second layer puts it after the frost, where it reads as a
	// real surface over a blurred page.
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		alpha := float32(1)
		if a.allClosing {
			alpha = 0
		}
		back.Opacity(back.AnimateTo("ofade", alpha, design.Cross))
		if !a.allClosing {
			back.OnClick(close)
		}
	})
	ui.Overlay(c, func() {
		sheet := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			PassThrough()
		sheet.Children(func() {
			// The frost took the page's bar with it; the sheet keeps a
			// strip of handle at the top so the list can be read without
			// pinning the window.
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(36).DragWindow()
			// The list is the page here, so the sheet takes nearly the
			// window's height instead of a fixed, short box.
			winW, winH := c.Size()
			panelW := min(max(winW-64, 620), 900)
			panelH := min(max(winH-72, 480), 860)
			panel := ui.Column(c).Width(panelW).Height(panelH).
				Radius(design.RadiusPanel).Modal()
			panel.OnClick(func() {})
			// The scroll body clips its own rows, so the sheet is not
			// clipped: a clip would also cut away the shadow that lifts it.
			if a.allClosing {
				panel.PassThrough()
			}
			k := windowIn(a.allShownAt, a.allCloseAt, a.allClosing)
			windowLook(c, tk, panel, k, func() {
				a.allWordsHead(c, tk, d, close)
				a.allWordsBody(c, tk, d)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
	})
}

// allWordsHead is the panel's title, count, search field and way out.
func (a *App) allWordsHead(c *ui.Context, tk design.Palette, d domain.Dict, close func()) {
	ui.Column(c).Shrink(0).Padding(20, 20, 12, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "全部单词", design.SizeHeadline, 700, tk.Text)
				_, _, known := a.Prog.DictProgress(d)
				text(c, d.Title+" · "+itoa(d.Words)+" 词 · 已认识 "+itoa(min(known, d.Words)),
					design.SizeCaption, 400, tk.Faint)
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			// The field carries its own clear button, so there is no second
			// one beside it.
			search := ui.SearchField(c, &a.dictQuery).Grow(1).Height(36).
				Placeholder("搜索单词、音标或中文").Label("搜索这本书的单词")
			search = skSearchField(search, tk)
			_ = search
		})
	})
}

// allWordsBody is the list of the book's words, filtered by the query. Only
// the rows in view are built.
func (a *App) allWordsBody(c *ui.Context, tk design.Palette, d domain.Dict) {
	q := strings.ToLower(strings.TrimSpace(a.dictQuery))
	ids := make([]string, 0, len(domain.BookWordIDs(d.ID)))
	for _, id := range domain.BookWordIDs(d.ID) {
		w := domain.MustWord(id)
		if q == "" || strings.Contains(w.EN, q) || strings.Contains(strings.ToLower(w.ZH), q) ||
			strings.Contains(strings.ToLower(w.IPA), q) {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的词", design.SizeCallout, 400, tk.Faint)
		})
		return
	}

	ui.Box(c).Padding(18, 8, 6, 20).Shrink(0).Children(func() {
		text(c, "找到 "+itoa(len(ids))+" 个", design.SizeMicro, 400, tk.Faint)
	})
	ui.List(c, &a.dictAllAt, (len(ids)+1)/2, func(i int) {
		row := ui.Row(c).FillWidth().AlignItems(ui.Stretch)
		if i > 0 {
			row.BorderWidth(1, 0, 0, 0).BorderColor(tk.Border)
		}
		row.Children(func() {
			a.allWordsCell(c, tk, ids[i*2])
			if j := i*2 + 1; j < len(ids) {
				a.allWordsCell(c, tk, ids[j])
			} else {
				ui.Spacer(c).Grow(1).Basis(0)
			}
		})
	}).Grow(1).Basis(0).Padding(0, 12)
	ui.Box(c).Shrink(0).Padding(0, 20, 14, 20).Children(func() {
		text(c, "输入单词或中文搜索 · 例句里的词可以停留查看",
			design.SizeMicro, 400, tk.Faint)
	})
}

// allWordsCell is one entry of the whole list. Two entries share a row, so
// the panel shows a book's vocabulary as a grid to scan rather than a
// column to scroll. The speaker sits beside the word it reads, not at the
// far edge of the row.
func (a *App) allWordsCell(c *ui.Context, tk design.Palette, id string) {
	w := domain.MustWord(id)
	card := a.Prog.Card(w.EN)
	ui.Column(c).Grow(1).Basis(0).Padding(9, 12, 10, 12).Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			text(c, w.EN, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
			if _, clicked := speakerButton(c, tk, 22); clicked {
				a.say(w.EN)
			}
			if w.IPA != "" {
				text(c, w.IPA, 10, 400, tk.Faint).SingleLine().Ellipsis("…")
			}
			ui.Spacer(c).Grow(1)
			if card.State != domain.StateNew {
				stage := card.Stage(time.Now())
				chip(c, tk, domain.StageNames[stage], nil,
					design.StageColor(tk.Dark, stage), design.StageTint(tk.Dark, stage))
			}
		})
		text(c, w.Gloss(), design.SizeCaption, 400, tk.Muted).SingleLine().Ellipsis("…")
		if w.Example != "" {
			// Only the example is a place to look words up: the headword
			// is already the entry, and hovering it would say nothing new.
			a.englishLineOne(c, tk, w.Example, design.SizeMicro, 400, tk.Faint, "aw:"+w.EN)
		}
	})
}

// monogram is a book's spine: its first character on a well, ink when it is
// the book being walked.
func (a *App) monogram(c *ui.Context, tk design.Palette, d domain.Dict, size float32, active bool) ui.Element {
	box := ui.Box(c).Size(size, size).Radius(14).Center()
	bg, fg := tk.Well, tk.Muted
	if active {
		bg, fg = tk.Ink, tk.InkText
	}
	box.Background(bg)
	if tk.Sketch {
		box.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.18))
		if active {
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				skHatch(p, r, 13, 5.2, ui.RGBA(252, 247, 238, 0.14), float32(d.Words)+1.9)
			})
			skOutline(box, 13, withAlpha(tk.Accent, 0.85), 1.6, skSeed(d.ID)+2.3)
		} else {
			skOutline(box, 13, withAlpha(tk.Ink, 0.45), 1.4, skSeed(d.ID)+2.3)
		}
	}
	box.Children(func() {
		text(c, initial(d.Title), size*0.36, 700, fg)
	})
	return box
}

// statBox is one number with its label, on the well: the four facts a learner
// compares books by.
func (a *App) statBox(c *ui.Context, tk design.Palette, label, value string) {
	box := ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(12).Radius(design.RadiusField).
		Background(tk.Well)
	if tk.Sketch {
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			skHatch(p, r, 9, 5.4, withAlpha(tk.Ink, 0.07), skSeed(label+value)+1.7)
		})
		box = skFrame(box, tk, design.RadiusField)
	}
	box.Children(func() {
		text(c, label, design.SizeMicro, 400, tk.Faint)
		text(c, value, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
	})
}

// unitRow is one unit of a book's own page: the same information as the
// path's card, one line shorter.
func (a *App) unitRow(c *ui.Context, tk design.Palette, u domain.Unit) bool {
	done, total := a.unitProgress(u)
	row := ui.ButtonBase(c).Key("dunit"+itoa(u.Index)).FillWidth().Padding(12, 14).
		Radius(12).Row().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
	row.Label(u.Title)
	row.Border(1, tk.Border).Background(tk.Surface)
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", tk.Raised, design.Cross))
	}
	row = skFrame(row, tk, 11)
	pressPose(row)

	row.Children(func() {
		// The book's name is on the page above; repeating it in all
		// forty-one rows would be the same word forty-one times.
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			text(c, unitShort(u.Title), design.SizeBody, 500, tk.Text).SingleLine().NoWrap()
			text(c, itoa(len(u.Lessons))+" 节 · "+u.Stage, design.SizeMicro, 400, tk.Faint)
		})
		text(c, itoa(done)+"/"+itoa(total), design.SizeCaption, 500, tk.Muted)
		ui.Icon(c, lucide.ChevronRight()).FontSize(14).TextColor(tk.Faint)
	})
	return row.Clicked()
}

// unitShort is a unit's name without the book's name in front of it.
func unitShort(title string) string {
	if _, after, ok := strings.Cut(title, " · "); ok {
		return after
	}
	return title
}

// switchBook changes the list the path walks. The shelf stays where it is: a
// learner who just chose a book should see it marked as the one being walked,
// not be thrown back to the path without knowing whether the choice landed.
func (a *App) switchBook(d domain.Dict) {
	a.Prog.Settings.Book = d.ID
	a.save()
	a.homeScroll = ui.ScrollState{}
	a.booksScroll = ui.ScrollState{}
}

// startReviewOf runs a review built from one book's words only.
func (a *App) startReviewOf(book string) {
	now := time.Now()
	ids := a.Prog.DueIDsIn(book, now, 20)
	if len(ids) == 0 {
		a.noteMove("这本书今天没有到期的词")
		return
	}
	a.sess = domain.NewReviewSession(ids, a.Prog, now, int(now.UnixNano()%9973),
		"复习 · "+bookTitle(book))
	a.sessionStarted(now)
}

func bookTitle(book string) string {
	if d, ok := domain.DictByID(book); ok {
		return d.Title
	}
	return book
}

// noteMove shows a line where the learner is looking, rather than three pages
// away in the settings they are not on.
func (a *App) noteMove(s string) {
	a.note = s
	a.noteAt = time.Now()
}
