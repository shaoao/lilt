package views

import (
	"context"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/listening"
)

// 听力 is the second app in the window: New Concept English, all four
// volumes, read aloud in American English.
//
// It has its own little stack — the shelf, one volume's lessons, and the
// player — and the same rule as the rest of the app: a page arrives the way
// the learner moved, and a control does the same thing wherever it appears.

// listenInk is one volume's colour: the deep tone a cover is made of, the
// bright tone a progress line takes, and the quiet tint a selected row sits
// on. They are fixed per volume so a learner reads the shelf by colour.
type listenInk struct {
	deep, bright, tint ui.Color
}

// text is the colour ink takes on its own tint: the deep tone on a light
// page, the bright one on a dark one.
func (k listenInk) text(tk design.Palette) ui.Color {
	if tk.Dark {
		return k.bright
	}
	return k.deep
}

// The six ways a lesson can play, in the order the menu lists them.
const (
	listenModeDefault = iota
	listenModeClick
	listenModeFollow
	listenModeOne
	listenModeList
	listenModeBook
)

// The ways the subtitles can be shown. 全部文章 shows the whole transcript
// as one readable block with clickable words instead of timed lines.
const (
	listenTextBoth = iota
	listenTextEnglish
	listenTextChinese
	listenTextBlur
	listenTextAll
)

// The menus over the player.
const (
	listenMenuNone = iota
	listenMenuMode
	listenMenuSpeed
	listenMenuText
	listenMenuLessons
)

// listenModeLabels is what each playing mode is called.
var listenModeLabels = []string{"默认模式", "点读模式", "跟读模式", "单句循环", "本课循环", "本书循环"}

// listenModeShorts is what fits on the button.
var listenModeShorts = []string{"默认", "点读", "跟读", "单句", "本课", "本书"}

// listenModeIcons gives each mode a small mark.
var listenModeIcons = []*ui.SVG{
	lucide.Play(),
	lucide.CirclePlay(),
	lucide.Rabbit(),
	lucide.Repeat1(),
	lucide.Repeat(),
	lucide.BookOpen(),
}

// listenTextLabels is what each subtitle mode is called.
var listenTextLabels = []string{"显示双语", "显示英文", "显示中文", "模糊内容", "全部文章"}

// listenTextShorts is what fits on the button.
var listenTextShorts = []string{"双语", "英文", "中文", "模糊", "全文"}

// listenSpeedChoices are the readings the player offers.
var listenSpeedChoices = []float64{0.5, 0.8, 1, 1.2, 1.5, 1.8, 2}

// levelInk is the colour of a CEFR level. The five steps read as a
// progression at a glance — green, cyan, blue, violet, pink — on either a
// light or a dark page. Every level badge and level button in the listening
// and reading shelves uses it, so A1 in one place is A1 everywhere.
func levelInk(tk design.Palette, level string) listenInk {
	dark := tk.Dark
	switch strings.ToLower(level) {
	case "a1":
		if dark {
			return listenInk{ui.RGB(24, 58, 42), ui.RGB(126, 222, 166), ui.RGBA(126, 222, 166, 0.15)}
		}
		return listenInk{ui.RGB(26, 92, 56), ui.RGB(24, 132, 76), ui.RGBA(24, 132, 76, 0.12)}
	case "a2":
		if dark {
			return listenInk{ui.RGB(20, 54, 60), ui.RGB(112, 214, 226), ui.RGBA(112, 214, 226, 0.15)}
		}
		return listenInk{ui.RGB(22, 88, 98), ui.RGB(16, 124, 142), ui.RGBA(16, 124, 142, 0.12)}
	case "b1":
		if dark {
			return listenInk{ui.RGB(26, 46, 82), ui.RGB(132, 174, 244), ui.RGBA(132, 174, 244, 0.15)}
		}
		return listenInk{ui.RGB(38, 66, 126), ui.RGB(50, 94, 184), ui.RGBA(50, 94, 184, 0.12)}
	case "b2":
		if dark {
			return listenInk{ui.RGB(52, 38, 88), ui.RGB(178, 150, 246), ui.RGBA(178, 150, 246, 0.15)}
		}
		return listenInk{ui.RGB(76, 52, 128), ui.RGB(104, 70, 176), ui.RGBA(104, 70, 176, 0.12)}
	case "c1":
		if dark {
			return listenInk{ui.RGB(78, 34, 64), ui.RGB(240, 146, 206), ui.RGBA(240, 146, 206, 0.15)}
		}
		return listenInk{ui.RGB(124, 42, 92), ui.RGB(176, 56, 128), ui.RGBA(176, 56, 128, 0.12)}
	}
	return readColors(tk)
}

// listenColors is one volume's palette.
func listenColors(tk design.Palette, book int) listenInk {
	dark := tk.Dark
	switch book {
	case 2:
		if dark {
			return listenInk{ui.RGB(38, 58, 94), ui.RGB(122, 158, 214), ui.RGBA(122, 158, 214, 0.14)}
		}
		return listenInk{ui.RGB(54, 84, 140), ui.RGB(70, 108, 178), ui.RGBA(70, 108, 178, 0.10)}
	case 3:
		if dark {
			return listenInk{ui.RGB(92, 66, 26), ui.RGB(214, 164, 92), ui.RGBA(214, 164, 92, 0.14)}
		}
		return listenInk{ui.RGB(150, 102, 36), ui.RGB(176, 122, 42), ui.RGBA(176, 122, 42, 0.10)}
	case 4:
		if dark {
			return listenInk{ui.RGB(30, 74, 52), ui.RGB(126, 190, 154), ui.RGBA(126, 190, 154, 0.14)}
		}
		return listenInk{ui.RGB(48, 106, 76), ui.RGB(64, 132, 96), ui.RGBA(64, 132, 96, 0.10)}
	case 5:
		if dark {
			return listenInk{ui.RGB(28, 70, 68), ui.RGB(112, 188, 178), ui.RGBA(112, 188, 178, 0.14)}
		}
		return listenInk{ui.RGB(38, 96, 92), ui.RGB(52, 132, 124), ui.RGBA(52, 132, 124, 0.10)}
	case 6:
		if dark {
			return listenInk{ui.RGB(62, 48, 104), ui.RGB(160, 140, 228), ui.RGBA(160, 140, 228, 0.14)}
		}
		return listenInk{ui.RGB(82, 64, 140), ui.RGB(104, 84, 176), ui.RGBA(104, 84, 176, 0.10)}
	default:
		if dark {
			return listenInk{ui.RGB(96, 40, 36), ui.RGB(224, 128, 116), ui.RGBA(224, 128, 116, 0.14)}
		}
		return listenInk{ui.RGB(154, 60, 52), ui.RGB(186, 78, 66), ui.RGBA(186, 78, 66, 0.10)}
	}
}

// listeningPage draws whichever of the app's three pages is showing.
func (a *App) listeningPage(c *ui.Context, tk design.Palette) {
	a.ensureImports()
	a.ensureOnline()
	a.pollListenExtras(c)
	a.resumeListen()
	a.listenWordsDefault()
	a.listenPoll(c)
	// The arm and the fade run from the app's page rather than the library,
	// so a removal still finishes if the learner turns the page while the
	// row is going out.
	a.listenDeletePoll(c)
	page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key("listen·" + itoa(a.listenView))
	design.PageIn(c, page, a.listenDir, 40+a.listenView)
	page.Children(func() {
		switch a.listenView {
		case 1:
			a.listenBookPage(c, tk)
		case 2:
			a.listenPlayerPage(c, tk)
		case 3:
			a.listenOfflinePage(c, tk)
		default:
			a.listenShelf(c, tk)
		}
	})
	a.listenMenus(c, tk)
	if a.listenImportOpen {
		a.listenImportSheet(c, tk)
	}
}

// listenShelf is the front page: a short introduction, the volume last
// opened, and the four covers.
func (a *App) listenShelf(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenShelfScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(24).PaddingBottom(64).
			Gap(22).AlignSelf(ui.Center).Children(func() {

			ui.Column(c).Gap(5).Children(func() {
				sketchPageTitle(c, tk, "听力", sketchMusic, 30, 30, -5)
				text(c, "新概念英语 · 全四册 · 美音", design.SizeCallout, 400, tk.Muted)
			})

			a.listenContinue(c, tk)

			ui.Column(c).FillWidth().Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					text(c, "四册书", design.SizeHeadline, 600, tk.Text)
					ui.Spacer(c).Grow(1)
					text(c, itoa(listening.Total())+" 课 · 可按册下载", design.SizeCaption, 400, tk.Faint)
					a.listenOfflineEntry(c, tk, 0)
				})
				ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Start).Children(func() {
					for _, b := range listening.Books() {
						a.listenShelfBook(c, tk, b)
					}
				})
			})

			a.listenExtrasShelf(c, tk)

			ui.Column(c).Gap(3).PaddingTop(6).Children(func() {
				text(c, "音频与中英字幕来自公开的新概念英语合集，打开一课后会下载并缓存在本地，同一课再听不需要联网。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "点开一册选课；播放页可以点任意一句从那里听，也可以在跟读模式里一句一句说。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
}

// listenContinue is the card that takes a learner back to where they were.
// Before anything has been opened it explains what the shelf is instead.
func (a *App) listenContinue(c *ui.Context, tk design.Palette) {
	cur := a.Prog.Settings.ListenBook
	lesson := a.Prog.Settings.ListenLesson
	if info, ok := a.listenInfo(cur, lesson); ok {
		ink := listenColors(tk, cur)
		box := card(c, tk).FillWidth().Padding(18).Row().AlignItems(ui.Center).Gap(14)
		box.Children(func() {
			ui.Box(c).Size(42, 42).Radius(11).Center().Background(ink.tint).Shrink(0).
				Children(func() {
					ui.Icon(c, listenInfoIcon(cur)).FontSize(22).TextColor(ink.text(tk))
				})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "继续收听 · "+info.sub, design.SizeMicro, 600, tk.Faint)
				text(c, info.display+"  "+info.title, design.SizeBody, 600, tk.Text).
					MaxLines(1).Ellipsis("…")
			})
			play := ui.ButtonBase(c).Key("listen-continue").Height(34).PaddingX(14).
				Radius(10).Center().Background(tk.Accent).Cursor(ui.CursorPointer)
			play.Label("继续")
			if tk.Sketch {
				play.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.22))
				skOutline(play, 9, withAlpha(tk.Ink, 0.82), 1.6, skSeed("listen-continue")+1.4)
			}
			pressPose(play)
			play.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, lucide.Headphones()).FontSize(11).TextColor(tk.AccentText)
					text(c, "继续收听", design.SizeCaption, 600, tk.AccentText)
				})
			})
			if play.Clicked() {
				a.listenOpen(cur, lesson)
			}
		})
		return
	}

	ink := listenColors(tk, 1)
	box := ui.Column(c).FillWidth().Padding(20).Gap(8).Radius(design.RadiusCard).
		Gradient(ink.deep, ui.RGB(30, 26, 32), 120)
	if !tk.Dark {
		box.Shadow(0, 10, 28, -14, ui.RGBA(0, 0, 0, 0.18))
	}
	if tk.Sketch {
		// A chalk frame on the dark board so the banner is drawn in the
		// same hand as the rest of the page.
		box.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.20))
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W < 8 || r.H < 8 {
				return
			}
			rr := ui.Rect{X: r.X + 1.5, Y: r.Y + 1.5, W: r.W - 3, H: r.H - 3}
			chalk := ui.RGB(255, 250, 238)
			skWobbleStroke(p, rr, 15, 1.0, 4.3, 1.6, skOpaque(ui.RGB(30, 26, 32), chalk, 0.58))
			skWobbleStroke(p, rr, 16, 1.4, 11.2, 0.85, skOpaque(ui.RGB(30, 26, 32), chalk, 0.28))
		})
	}
	box.Children(func() {
		text(c, "Listen, then say it back", design.SizeHeadline, 700, ui.RGB(255, 255, 255))
		text(c, "从第一册的第一课开始。每一课都有逐句字幕，点一句就从那一句听起。",
			design.SizeCallout, 400, ui.RGBA(255, 255, 255, 0.74))
		goBtn := ui.ButtonBase(c).Key("listen-start").Height(34).PaddingX(14).Radius(10).
			Center().Background(ui.RGBA(255, 255, 255, 0.92)).Shrink(0).Cursor(ui.CursorPointer)
		goBtn.AlignSelf(ui.Start)
		if goBtn.Hovered() {
			goBtn.Background(ui.RGB(255, 255, 255))
		}
		if tk.Sketch {
			goBtn.Shadow(1.5, 2, 0, 0, ui.RGBA(0, 0, 0, 0.26))
			skOutline(goBtn, 9, ui.RGBA(24, 22, 26, 0.78), 1.5, 6.8)
		}
		pressPose(goBtn)
		goBtn.Children(func() {
			text(c, "打开第一册", design.SizeCaption, 700, ui.RGB(24, 22, 26))
		})
		if goBtn.Clicked() {
			a.listenOpenBook(1)
		}
	})
}

// listenShelfBook is one volume's cover on the shelf. The four covers share
// the row equally — each is the same width as the others, and the row spans
// the reading width — so the shelf reads as four equal things rather than a
// stack pushed against the left edge.
func (a *App) listenShelfBook(c *ui.Context, tk design.Palette, b listening.Book) {
	btn := ui.ButtonBase(c).Key("nce:" + itoa(b.Number)).Padding(0).Radius(16).
		Grow(1).Basis(0).Cursor(ui.CursorPointer)
	btn.Label(b.Title)
	pressPose(btn)
	lift := float32(0)
	if btn.Hovered() {
		lift = -4
	}
	btn.Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			// The cover and its hat share one box, so the hat rises with the
			// cover under the pointer instead of staying behind.
			art := ui.Box(c).FillWidth().AspectRatio(158.0 / 212.0).Shrink(0)
			art.Translate(0, art.AnimateTo("lift", lift, design.Snap))
			art.Children(func() {
				a.listenCover(c, tk, b, 0, 0)
				if tk.Festive {
					// A Santa hat is perched on the cover's top-left
					// corner, a little crooked. It tips with the slow clock,
					// and perks up a few degrees when the pointer is on the
					// book, so the hat reads as worn rather than stamped.
					tilt := float32(-21)
					if btn.Hovered() {
						tilt += 6
					}
					if !design.Still() {
						tilt += float32(4.5 * math.Sin(festiveSeconds()*1.2+float64(b.Number)*0.8))
					}
					hat := ui.Image(c, festiveHat).Size(34, 25.5).
						Absolute().Left(-10).Top(-7).IgnoreInput(true)
					hat.Rotate(hat.AnimateTo("hat", tilt, design.Snap))
				}
			})
			ui.Column(c).FillWidth().Gap(1).PaddingX(2).Children(func() {
				text(c, "第 "+itoa(b.Number)+" 册 · "+b.Title, design.SizeBody, 600, tk.Text).
					MaxLines(1).Ellipsis("…")
				text(c, b.English, design.SizeMicro, 400, tk.Faint).
					MaxLines(1).Ellipsis("…")
			})
		})
	})
	if btn.Clicked() {
		a.listenOpenBook(b.Number)
	}
}

// listenCover is the artwork: a gradient board with the volume's number,
// its name in both languages, and a hairline frame. It is drawn rather than
// fetched, so it is sharp at every size and dark-mode aware.
//
// A zero width asks for the shelf's fill variant: the cover takes the width
// its flex column gives it and holds the printed board's proportions, so
// four covers share the row no matter how wide the window is.
func (a *App) listenCover(c *ui.Context, tk design.Palette, b listening.Book, w, h float32) ui.Element {
	ink := listenColors(tk, b.Number)
	top := ink.deep
	bottom := ink.deep
	if tk.Dark {
		top = lighten(ink.deep, 0.06)
		bottom = darken(ink.deep, 0.22)
	} else {
		top = lighten(ink.deep, 0.12)
		bottom = darken(ink.deep, 0.10)
	}
	cover := ui.Column(c).Radius(14).Gradient(top, bottom, 142).
		ClipInset(0, 0, 0, 0, 14).Shrink(0)
	if w > 0 {
		cover.Width(w).Height(h)
	} else {
		cover.FillWidth().AspectRatio(158.0 / 212.0)
	}
	if !tk.Dark {
		cover.Shadow(0, 14, 34, -14, ui.RGBA(0, 0, 0, 0.30))
	}
	if tk.Sketch {
		// A hand-bound cover: the colour board stays, and a pencil outline,
		// a stitched spine and a little corner shading make it a drawn book
		// rather than a flat swatch.
		cover = skFrameStrong(cover, tk, 14)
		seed := skSeed("cover:" + itoa(b.Number))
		cover.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W < 20 || r.H < 20 {
				return
			}
			p.StrokePath(skWobbleLine(r.X+11, r.Y+8, r.X+11, r.Y+r.H-8, 0.7, seed), 1.3, ui.RGBA(255, 255, 255, 0.42))
			p.StrokePath(skWobbleLine(r.X+14.5, r.Y+9, r.X+14.5, r.Y+r.H-9, 0.9, seed+3.3), 0.9, ui.RGBA(255, 255, 255, 0.22))
			tri := ui.Rect{X: r.X + r.W - 34, Y: r.Y + r.H - 26, W: 24, H: 18}
			skHatch(p, tri, 4, 4.6, ui.RGBA(255, 255, 255, 0.20), seed+5.1)
		})
	}
	cover.Children(func() {
		// A soft highlight across the top, so the board reads as a printed
		// cover rather than a flat rectangle.
		if !tk.Sketch {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).HeightPercent(52).
				Radius(14).Gradient(ui.RGBA(255, 255, 255, 0.16), ui.RGBA(255, 255, 255, 0), 90)
		}
		ui.Column(c).Fill().Padding(16).Gap(0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				text(c, "NCE", 10, 700, ui.RGBA(255, 255, 255, 0.72)).LetterSpacing(1.2)
				ui.Spacer(c).Grow(1)
				text(c, "美音", 9, 600, ui.RGBA(255, 255, 255, 0.55))
			})
			ui.Spacer(c).Grow(1)
			text(c, itoa(b.Number), 52, 700, ui.RGBA(255, 255, 255, 0.28)).
				LineHeight(1).LetterSpacing(-1)
			text(c, b.Title, 19, 700, ui.RGB(255, 255, 255)).LetterSpacing(0.2)
			text(c, b.English, 10, 500, ui.RGBA(255, 255, 255, 0.66)).MaxLines(1).Ellipsis("…")
			ui.Spacer(c).Grow(1)
			if tk.Sketch {
				rule := ui.Box(c).FillWidth().Height(2)
				rule.Draw(func(p *ui.Painter, r ui.Rect) {
					y := r.Y + r.H/2
					p.StrokePath(skWobbleLine(r.X, y, r.X+r.W, y, 0.7, 2.4+float32(b.Number)), 1.2, ui.RGBA(255, 255, 255, 0.30))
				})
			} else {
				ui.Box(c).FillWidth().Height(1).Background(ui.RGBA(255, 255, 255, 0.20))
			}
			text(c, "新概念英语", 9, 500, ui.RGBA(255, 255, 255, 0.58)).PaddingTop(8)
		})
	})
	return cover
}

// listenOpenBook moves to one volume's lesson list.
func (a *App) listenOpenBook(n int) {
	if _, ok := listening.BookByNumber(n); !ok {
		return
	}
	a.listenMenu = listenMenuNone
	a.listenBook = n
	a.listenView = 1
	a.listenDir = 1
	a.listenBookScroll.Y = 0
}

// listenBookPage is one volume: its cover, what it holds, and every lesson.
func (a *App) listenBookPage(c *ui.Context, tk design.Palette) {
	if a.listenBook == listenBookImports {
		a.listenImportPage(c, tk)
		return
	}
	if a.listenBook == listenBookOnline {
		a.listenOnlinePage(c, tk)
		return
	}
	b, ok := listening.BookByNumber(a.listenBook)
	if !ok {
		b, _ = listening.BookByNumber(1)
	}
	ink := listenColors(tk, b.Number)
	downloading := int(a.listenDlBook.Load()) == b.Number
	if downloading {
		// A volume download runs off the frame; keep drawing while it does.
		c.After(180 * time.Millisecond)
	}

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenBookScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(12).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(22).Children(func() {
				a.listenCover(c, tk, b, 138, 186)
				ui.Column(c).Grow(1).Basis(0).Gap(8).Children(func() {
					text(c, "第 "+itoa(b.Number)+" 册", design.SizeMicro, 600, tk.Faint)
					text(c, b.Title, design.SizeTitle, 700, tk.Text)
					text(c, b.English, design.SizeCallout, 500, tk.Muted)
					text(c, b.Sub, design.SizeCallout, 400, tk.Muted).PaddingTop(2)
					ui.Row(c).Gap(8).PaddingTop(6).AlignItems(ui.Center).Children(func() {
						pill(c, tk, itoa(len(b.Lessons))+" 课", nil, tk.Muted, tk.Well)
						pill(c, tk, "美音", lucide.Headphones(), tk.Muted, tk.Well)
						a.listenDownloadButton(c, tk, b)
					})
					ui.Row(c).Gap(8).PaddingTop(8).Children(func() {
						start, clicked := primary(c, tk, a.listenBookStartLabel(b), true)
						if clicked {
							a.listenOpen(b.Number, a.listenBookStart(b))
						}
						_ = start
					})
				})
			})

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).PaddingX(2).Children(func() {
					text(c, "全部课次", design.SizeHeadline, 600, tk.Text)
					ui.Spacer(c).Grow(1)
					text(c, "点一课开始播放", design.SizeCaption, 400, tk.Faint)
				})
				list := card(c, tk).FillWidth().Padding(6).Gap(1)
				list.Children(func() {
					for i, l := range b.Lessons {
						l := l
						i := i
						got := listening.Has(l.MP3)
						row := ui.ButtonBase(c).Key("nce-lesson:" + itoa(b.Number) + ":" + itoa(i)).
							FillWidth().Height(52).PaddingX(12).Radius(9).Row().
							AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
						// The lesson the learner last had open stays marked on the
						// list itself, not only inside the player's picker.
						current := a.listenBook == b.Number && a.listenLesson == i
						rowBG := ui.Transparent
						if current {
							rowBG = ink.tint
						} else if row.Hovered() {
							rowBG = tk.Well
						}
						row.Background(row.AnimateColor("bg", rowBG, design.Cross))
						pressPose(row)
						row.Children(func() {
							ui.Box(c).Width(58).Shrink(0).Children(func() {
								text(c, l.DisplayNumber(), 11, 600, pick(ink.text(tk), tk.Muted, current))
							})
							text(c, l.Title, design.SizeBody, 500, tk.Text).Shrink(1).
								MaxLines(1).Ellipsis("…")
							ui.Spacer(c).Grow(1)
							// A fixed slot for the downloaded tag keeps the
							// sizes and play marks in one column on every row,
							// whether a lesson is kept or not.
							ui.Box(c).Width(74).Shrink(0).Children(func() {
								if got {
									chip(c, tk, "已下载", lucide.BadgeCheck(), tk.Success, tk.SuccessTint)
								}
							})
							text(c, sizeText(l.Bytes), design.SizeMicro, 400, tk.Faint).
								Width(52).Shrink(0).TextAlign(ui.End)
							ui.Box(c).Width(16).Shrink(0).Children(func() {
								if current {
									ui.Icon(c, lucide.Check()).FontSize(16).TextColor(ink.text(tk))
								} else {
									ui.Icon(c, lucide.CirclePlay()).FontSize(15).TextColor(tk.Faint)
								}
							})
						})
						if row.Clicked() {
							a.listenOpen(b.Number, i)
						}
					}
				})
			})
		})
	})
}

// listenDownloadButton keeps a whole volume on disk, beside the 美音 tag it
// belongs with. A learner reads it as the same kind of fact — what this
// volume is, and whether it is here — rather than as another primary action.
func (a *App) listenDownloadButton(c *ui.Context, tk design.Palette, b listening.Book) {
	downloading := int(a.listenDlBook.Load()) == b.Number
	done := !downloading && listenBookDownloaded(b)
	label := "下载整册"
	icon := lucide.CloudDownload()
	fg := tk.Muted
	bg := tk.Well
	if downloading {
		den := a.listenDlTotal.Load()
		pct := 0
		if den > 0 {
			pct = int(float64(a.listenDlDone.Load()) / float64(den) * 100)
		}
		// Say which lesson is arriving, not just how far the volume is: a
		// number that only climbs tells a learner nothing about the wait.
		where := "准备中"
		if idx := int(a.listenDlLesson.Load()); idx > 0 && idx <= len(b.Lessons) {
			where = b.Lessons[idx-1].DisplayNumber()
		}
		label = "下载 " + where + " · " + itoa(pct) + "%"
		icon = lucide.DownloadCloud()
		fg, bg = tk.Warm, tk.WarmTint
	} else if done {
		label = "已离线"
		icon = lucide.BadgeCheck()
		fg, bg = tk.Success, tk.SuccessTint
	}
	btn := tap(c).Key("nce-download:" + itoa(b.Number)).Height(30).PaddingX(10).
		Radius(9).Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	btn.Label(label)
	if btn.Hovered() && !done && !downloading {
		bg = hoverWash(tk)
	}
	btn.Background(btn.AnimateColor("bg", bg, design.Cross))
	pressPose(btn)
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(fg)
		text(c, label, design.SizeMicro, 600, fg)
	})
	if !done && !downloading {
		smallTip(c, tk, btn, "把整册音频和中英字幕存到本地，之后断网也能听")
	}
	if btn.Clicked() && !done && !downloading {
		a.listenDownloadBook(b)
	}
	if downloading {
		stop, clicked := iconButton(c, tk, lucide.X(), 11, 24, tk.Muted)
		smallTip(c, tk, stop, "取消下载")
		if clicked {
			a.listenCancelDownload()
		}
	}
}

// listenCancelDownload stops the volume download now, including the request
// already in flight, and leaves the finished lessons on disk.
func (a *App) listenCancelDownload() {
	if a.listenDlCancel != nil {
		a.listenDlCancel()
		a.listenDlCancel = nil
	}
	a.listenDlGen.Add(1)
	a.listenDlBook.Store(0)
	a.listenDlLesson.Store(0)
}

// listenBookDownloaded reports whether every lesson's audio is already on
// disk. The answer is cached per file, so an opened volume costs a stat per
// lesson once and a map read after that.
func listenBookDownloaded(b listening.Book) bool {
	if len(b.Lessons) == 0 {
		return false
	}
	for _, l := range b.Lessons {
		if !listening.Has(l.MP3) {
			return false
		}
	}
	return true
}

// listenDownloadBook fetches a volume's audio and subtitles one lesson at a
// time, off the frame. One at a time is deliberate: the point of this button
// is a calm, complete copy, not a burst of parallel connections. The context
// is what the cancel button stops.
func (a *App) listenDownloadBook(b listening.Book) {
	if len(b.Lessons) == 0 || a.listenDlBook.Load() != 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.listenDlCancel = cancel
	gen := a.listenDlGen.Add(1)
	a.listenDlBook.Store(int32(b.Number))
	a.listenDlLesson.Store(1)
	a.listenDlDone.Store(0)
	a.listenDlTotal.Store(int64(len(b.Lessons)))
	go func() {
		defer cancel()
		defer func() {
			// A newer download owns the counters now; leave them alone.
			if a.listenDlGen.Load() == gen {
				a.listenDlBook.Store(0)
				a.listenDlLesson.Store(0)
			}
		}()
		for i, l := range b.Lessons {
			if ctx.Err() != nil {
				return
			}
			a.listenDlLesson.Store(int32(i + 1))
			if _, err := listening.EnsureCtx(ctx, l.MP3, nil); err != nil {
				if ctx.Err() != nil {
					return
				}
			} else {
				_, _ = listening.EnsureTextCtx(ctx, l.LRC)
			}
			if ctx.Err() != nil {
				return
			}
			a.listenDlDone.Add(1)
		}
	}()
}

// listenBookStart is where a volume should start: the last lesson heard in
// this volume, or the first one.
func (a *App) listenBookStart(b listening.Book) int {
	if a.Prog.Settings.ListenBook == b.Number {
		if n := a.Prog.Settings.ListenLesson; n >= 0 && n < len(b.Lessons) {
			return n
		}
	}
	return 0
}

func (a *App) listenBookStartLabel(b listening.Book) string {
	n := a.listenBookStart(b)
	if n == 0 {
		return "从第 1 课开始"
	}
	return "继续第 " + b.Lessons[n].DisplayNumber() + " 课"
}

// easeInOut is the ease both ends of the lesson fade use: slow to leave,// quick through the middle, slow to arrive. No corner changes speed.
func easeInOut(t float32) float32 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}

// listenSwapTick releases the new lesson at the bottom of the fade. The page
// keeps drawing the lesson being left until then; when the new wording is in
// hand and the dip has been held long enough, it swaps and starts the fade
// back up.
func (a *App) listenSwapTick(c *ui.Context) {
	if a.listenSwapHold.IsZero() {
		return
	}
	if time.Now().Before(a.listenSwapHold) {
		c.AnimationFrame()
		return
	}
	// The new wording may still be on its way: stay at the bottom of the dip
	// rather than showing a half-empty lesson.
	if !a.listenHoldPending {
		c.AnimationFrame()
		return
	}
	a.listenLines = a.listenHoldLines
	a.listenHoldLines = nil
	a.listenHoldPending = false
	a.listenPos = 0
	a.listenLocked, a.listenFollowLine = a.listenHoldLocked, a.listenHoldFollow
	a.listenScrollLine = -1
	a.listenLyricScroll.Y = 0
	a.listenTextShown = a.listenText
	a.listenTextAt = time.Time{}
	// The new lesson is cut from its own text; the panel stays as the learner
	// left it and fills with the new lesson's words.
	a.listenWordsReset()
	a.listenFollowTL = a.listenHoldFollowTL
	a.listenHoldFollowTL = nil
	// Start the fade back up from the bottom, wherever the clock has got to.
	a.listenSwapAt = time.Now().Add(-170 * time.Millisecond)
	a.listenSwapIn = false
	a.listenSwapHold = time.Time{}
	// The run-on lesson starts as it comes into view, never under the fade.
	if a.listenAuto && a.listenPlayer != nil {
		a.listenAuto = false
		a.listenPlayer.Play()
	}
	c.AnimationFrame()
}

// listenPlayerPage is the player: a compact line saying what is playing, the
// transport, and every sentence of the lesson, each one a place to start
// from. The sentences get the room: they are the lesson, and the header is
// only there to tell a learner which lesson it is.
func (a *App) listenPlayerPage(c *ui.Context, tk design.Palette) {
	a.listenSwapTick(c)
	hinfo, ok := a.listenInfo(a.listenBook, a.listenLesson)
	if !ok {
		a.listenView = 0
		return
	}
	ink := listenColors(tk, a.listenBook)
	// While the fade is out, the header is still the lesson being left.
	if !a.listenSwapHold.IsZero() {
		if oh, ok := a.listenInfo(a.listenSwapFromBook, a.listenSwapFromLesson); ok {
			hinfo = oh
		}
	}

	// The player listens to the keyboard: space is play and pause, the
	// arrows move the ten seconds the buttons move. A menu that is open owns
	// the keys, so space never both closes a menu and starts the audio.
	if a.listenMenu == listenMenuNone && a.listenPlayer != nil {
		if c.Shortcut(0, ui.KeySpace) {
			a.listenTogglePlay()
		}
		if c.Shortcut(0, ui.KeyLeft) {
			a.listenSeek(max(0, a.listenNow()-10*time.Second))
		}
		if c.Shortcut(0, ui.KeyRight) {
			a.listenSeek(a.listenNow() + 10*time.Second)
		}
	}

	// A lesson stepped into from 上一课 / 下一课 fades with an ease at both
	// ends: out to a third of the light, a breath at the bottom, then back
	// up. The lesson being left is what dims; the new one is released at the
	// bottom by listenSwapTick, so no frame ever shows it bright and then
	// darker.
	swapK := float32(1)
	if !a.listenSwapAt.IsZero() {
		age := time.Since(a.listenSwapAt)
		const out = 170 * time.Millisecond
		const in = 300 * time.Millisecond
		switch {
		case age < out:
			swapK = 1 - 0.68*easeInOut(float32(age)/float32(out))
			c.AnimationFrame()
		case !a.listenSwapHold.IsZero():
			// Waiting for the new wording: stay at the bottom of the dip.
			swapK = 0.32
			c.AnimationFrame()
		default:
			t := float32(age-out) / float32(in)
			if t >= 1 {
				a.listenSwapAt = time.Time{}
			} else {
				swapK = 0.32 + 0.68*easeInOut(t)
				c.AnimationFrame()
			}
		}
	}

	// The lesson and its word panel are one reading area: on a wide window
	// the pair is centred together instead of the lesson floating in the
	// middle and the panel stranded at the far edge.
	stage := ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().Justify(ui.Center)
	stage.Children(func() {
		work := ui.Row(c).Grow(1).Basis(0).MinHeight(0).MaxWidth(1200).
			AlignSelf(ui.Stretch)
		work.Children(func() {
			// A wrapper owns the horizontal centring: inside a row, AlignSelf
			// would centre the lesson vertically instead.
			_, winH := c.Size()
			onlineQuiz := a.listenBook == listenBookOnline && len(a.listenQuiz) > 0
			fillH := max(float32(260), winH-titleBarHeight(c)-188)
			subH := max(float32(320), fillH*0.72)
			ui.Column(c).Grow(1).Basis(0).MinHeight(0).FillWidth().
				AlignSelf(ui.Stretch).AlignItems(ui.Center).Children(func() {
				col := ui.Column(c).Grow(1).Basis(0).MinHeight(0).FillWidth().
					PaddingTop(8).PaddingBottom(14).Gap(10)
				// A lesson with questions scrolls the page all the way out to
				// the right edge of the stage: the scrollbar belongs to the
				// window, not to the middle of it, so it is easy to grab. The
				// reading column keeps its own 760 width inside the scroll.
				if !onlineQuiz {
					col = col.MaxWidth(760).PaddingX(28)
				}
				col.Children(func() {
					top := ui.Column(c).FillWidth().Gap(10)
					if onlineQuiz {
						top = top.MaxWidth(760).PaddingX(28)
					}
					top.AlignSelf(ui.Center).Children(func() {
						head := ui.Column(c).FillWidth().Gap(0)
						head.Opacity(swapK)
						head.Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
								ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
									text(c, hinfo.sub, design.SizeMicro, 600, tk.Faint)
									text(c, hinfo.display+"  "+hinfo.title, design.SizeHeadline, 700, tk.Text).
										MaxLines(1).Ellipsis("…")
								})
								if a.listenBook <= 4 {
									if b, ok := listening.BookByNumber(hinfo.book); ok &&
										hinfo.idx >= 0 && hinfo.idx < len(b.Lessons) && listening.Has(b.Lessons[hinfo.idx].MP3) {
										chip(c, tk, "已离线", lucide.BadgeCheck(), tk.Success, tk.SuccessTint)
									}
								}
								if a.listenBook == listenBookOnline {
									a.listenQuizJump(c, tk, ink)
									a.listenAccentChip(c, tk, ink)
								}
								pickIdx := a.listenLesson
								if !a.listenSwapHold.IsZero() {
									pickIdx = a.listenSwapFromLesson
								}
								a.listenLessonPickButton(c, tk, a.listenBook, pickIdx)
								if a.Prog.Settings.ListenLevels && a.listenText != listenTextAll {
									wordsBtn, clicked := tapIconButton(c, tk, lucide.Bookmark(), 14, 30,
										pick(tk.Muted, tk.Text, a.listenWordsOpen))
									wordsBtn.Label("生词面板")
									tip := "生词面板"
									if a.listenWordsOpen {
										tip = "隐藏生词面板"
									}
									smallTip(c, tk, wordsBtn, tip)
									if clicked {
										a.listenWordsOpen = !a.listenWordsOpen
									}
								}
							})
						})

						a.listenTransport(c, tk, ink)
					})

					body := ui.Column(c).Grow(1).Basis(0).MinHeight(0).FillWidth()
					body.Opacity(swapK)
					body.Children(func() {
						// An online lesson with questions has two scrolls,
						// exactly like the reading article: the subtitles scroll
						// inside their own box, and the page around that box
						// scrolls down to the 听力理解 questions. A wheel over the
						// box moves the subtitles; a wheel outside it moves the page.
						flow := func(build func()) {
							inner := ui.Column(c).FillWidth().Gap(12)
							if onlineQuiz {
								inner = inner.MaxWidth(760).PaddingX(28).AlignSelf(ui.Center)
							}
							inner.Children(build)
						}
						if a.listenLoading {
							// While a lesson is being swapped, the lesson on screen
							// stays drawn under the fade; the download card would only
							// flash between two lessons.
							if a.listenSwapIn {
								if len(a.listenLines) > 0 {
									a.listenLyrics(c, tk, ink)
								}
							} else {
								flow(func() { a.listenLoadingCard(c, tk, ink) })
							}
						} else if a.listenErr != "" {
							flow(func() { a.listenErrorCard(c, tk) })
						} else if a.listenText == listenTextAll {
							// 全部文章: the whole transcript as one readable
							// block with every word a target for lookup, above
							// the online lesson's questions when it has them.
							if onlineQuiz {
								play := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).FillWidth().
									TrackScroll(&a.listenPlayScroll)
								play.Children(func() {
									flow(func() {
										a.listenFullArticleFlow(c, tk, ink, subH)
										a.listenQuizInline(c, tk, ink)
									})
								})
								a.listenPlayBox = play.Bounds()
							} else {
								a.listenFullArticle(c, tk, ink)
							}
						} else if onlineQuiz {
							play := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).FillWidth().
								TrackScroll(&a.listenPlayScroll)
							play.Children(func() {
								flow(func() {
									a.listenLyricsFlow(c, tk, ink, subH)
									a.listenQuizInline(c, tk, ink)
								})
							})
							a.listenPlayBox = play.Bounds()
						} else {
							a.listenLyrics(c, tk, ink)
						}
					})
				})
			})
			// The collected words sit beside the lesson rather than over it: a
			// learner can read a line and scan its words without the panel
			// covering either.
			a.listenWordsPanel(c, tk)
		})
	})
}

// listenLessonPickButton is the way to another lesson without leaving the
// player. It says where this lesson sits in the volume, and opens the whole
// list, so the next lesson is one click rather than a trip back to the shelf.
func (a *App) listenLessonPickButton(c *ui.Context, tk design.Palette, book, idx int) {
	open := a.listenMenu == listenMenuLessons
	btn := tap(c).Key("lmenu:lessons").Height(30).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := tk.Well
	if open {
		bg = tk.Raised
	} else if btn.Hovered() {
		bg = hoverWash(tk)
	}
	btn.Background(btn.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		col := withAlpha(tk.Ink, 0.42)
		if open {
			col = withAlpha(listenColors(tk, book).text(tk), 0.58)
		}
		skOutline(btn, 9, col, 1.35, skSeed("listen-lessons")+2.2)
	}
	btn.Label("选择课次")
	smallTip(c, tk, btn, "选择课次")
	pressPose(btn)
	btn.Children(func() {
		ui.Icon(c, lucide.ListMusic()).FontSize(12).TextColor(tk.Muted)
		text(c, itoa(idx+1)+" / "+itoa(a.listenCount(book)), design.SizeMicro, 600, tk.Text)
		ui.Icon(c, lucide.ChevronDown()).FontSize(10).TextColor(tk.Faint)
	})
	if !btn.Clicked() {
		return
	}
	if open {
		a.listenMenu = listenMenuNone
		return
	}
	a.listenMenu = listenMenuLessons
	a.listenMenuAt = btn.Bounds()
	a.listenMenuAt0 = time.Now()
	// Open the list around the playing lesson rather than at lesson one.
	a.listenPickScroll.Y = max(0, float32(a.listenLesson)*46-70)
}

// listenTransport is the progress line, the three controls that move the
// lesson, and the three chips that say how it plays. There is no ten-second
// step: this is a lesson read aloud, and the sentence list is the precise
// way to move.
func (a *App) listenTransport(c *ui.Context, tk design.Palette, ink listenInk) {
	dur := a.listenDuration
	if dur <= 0 && a.listenPlayer != nil {
		dur = a.listenPlayer.Duration()
	}
	pos := a.listenPos
	if a.listenPlayer != nil {
		pos = a.listenPlayer.Position()
	}
	frac := float32(0)
	if dur > 0 {
		frac = float32(pos) / float32(dur)
	}
	frac = min(1, max(0, frac))

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			track := ui.Box(c).FillWidth().Height(18).Center().Cursor(ui.CursorPointer)
			bh := float32(4)
			if tk.Sketch {
				bh = 6
			}
			track.Children(func() {
				rail := ui.Box(c).FillWidth().Height(bh).Radius(bh / 2).Background(tk.Well)
				if tk.Sketch {
					rail = skBarTrack(rail, tk, 3, skSeed("listen-rail"))
				}
				rail.Children(func() {
					// The line is a spring, not a ruler: a ten-second step or
					// a sentence click moves the head there over a moment,
					// so the ear and the eye arrive together.
					target := frac * 100
					fill := ui.Box(c).Height(bh).Radius(bh / 2)
					shown := fill.AnimateTo("w", target, design.Settle)
					fill.WidthPercent(shown).Background(ink.bright)
					if tk.Sketch {
						fill = skBarFill(fill, tk, 3, 4.6)
					}
					if shown < target-0.05 || shown > target+0.05 {
						c.AnimationFrame()
					}
					fill.Children(func() {
						knob := ui.Box(c).Absolute().Right(-5).Top(-4).Size(14, 14).Radius(7).
							Background(ink.bright).Border(2, tk.Surface).PassThrough()
						if tk.Sketch {
							knob.Border(0, ui.Transparent)
							skOutline(knob, 7, withAlpha(tk.Ink, 0.72), 1.4, 5.8)
						}
					})
				})
			})
			if x, _, ok := track.PointerPosition(); ok && track.Pressed() && dur > 0 {
				w := track.Bounds().W
				if w > 0 {
					a.listenSeek(time.Duration(float64(dur) * float64(min(1, max(0, x/w)))))
				}
			}
			ui.Row(c).FillWidth().Children(func() {
				text(c, clockOf(pos), 11, 500, tk.Faint)
				ui.Spacer(c).Grow(1)
				text(c, clockOf(dur), 11, 500, tk.Faint)
			})
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(16).Children(func() {
			seek := func(d time.Duration) {
				a.listenSeek(max(0, a.listenNow()+d))
			}
			a.listenStepButton(c, tk, lucide.SkipBack(), "上一课", func() {
				if a.listenLesson > 0 {
					a.listenOpen(a.listenBook, a.listenLesson-1)
				}
			})
			a.listenStepButton(c, tk, lucide.RotateCcw(), "后退 10 秒", func() {
				seek(-10 * time.Second)
			})
			a.listenPlayButton(c, tk, ink)
			a.listenStepButton(c, tk, lucide.RotateCw(), "前进 10 秒", func() {
				seek(10 * time.Second)
			})
			a.listenStepButton(c, tk, lucide.SkipForward(), "下一课", func() {
				next := a.listenLesson + 1
				if next < a.listenCount(a.listenBook) {
					a.listenOpen(a.listenBook, next)
				}
			})
		})

		// Three chips on one well, the way a segmented control holds its
		// choices: they are one control that says how the lesson plays, not
		// three loose labels.
		chips := ui.Row(c).AlignSelf(ui.Center).Padding(3).Radius(12).Background(tk.Well)
		if tk.Sketch {
			chips.Draw(func(p *ui.Painter, r ui.Rect) {
				rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
				p.StrokePath(skWobbleRect(rr, 11, 0.9, 7.1), 1.35, withAlpha(tk.Ink, 0.42))
				p.StrokePath(skWobbleRect(rr, 12, 1.25, 14.3), 0.75, withAlpha(tk.Ink, 0.20))
			})
		}
		chips.Children(func() {
			ui.Row(c).Gap(2).Children(func() {
				a.listenMenuButton(c, tk, listenMenuMode, listenModeShorts[a.listenMode],
					listenModeIcon(a.listenMode))
				a.listenMenuButton(c, tk, listenMenuSpeed, speedText(a.listenSpeed), lucide.CircleGauge())
				a.listenMenuButton(c, tk, listenMenuText, listenTextShorts[a.listenText], lucide.Languages())
				a.listenFollowChip(c, tk, ink)
			})
		})
	})
}

// speedText writes a reading speed the way a player does.
func speedText(s float64) string {
	return strconv.FormatFloat(s, 'f', -1, 64) + "×"
}

// validSpeed reports whether a speed is one the menu offers.
func validSpeed(s float64) bool {
	for _, c := range listenSpeedChoices {
		if c == s {
			return true
		}
	}
	return false
}

// listenModeIcon is the mark of one mode.
func listenModeIcon(mode int) *ui.SVG {
	if mode >= 0 && mode < len(listenModeIcons) {
		return listenModeIcons[mode]
	}
	return lucide.Play()
}

// listenMenuButton is one of the three chips in the player's control row.
// It has no fill of its own: the row it sits in is the well. Only the open
// one lifts onto a surface, the same way a chosen segment does.
func (a *App) listenMenuButton(c *ui.Context, tk design.Palette, menu int,
	label string, icon *ui.SVG) {
	b := tap(c).Key("lmenu:" + itoa(menu)).Height(26).PaddingX(9).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := ui.Transparent
	fg := tk.Muted
	if a.listenMenu == menu {
		bg, fg = tk.Surface, tk.Text
		if tk.Dark {
			bg = tk.Raised
		}
	} else if b.Hovered() {
		bg = withAlpha(tk.Ink, 0.05)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(label)
	pressPose(b)
	if a.listenMenu == menu && !tk.Dark {
		b.Shadow(0, 1, 4, -1, ui.RGBA(0, 0, 0, 0.12))
	}
	if a.listenMenu == menu && tk.Sketch {
		b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.16))
		skOutline(b, 8, withAlpha(tk.Ink, 0.7), 1.45, skSeed(label)+2.6)
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(12).TextColor(fg)
		}
		text(c, label, design.SizeMicro, 600, fg)
		ui.Icon(c, lucide.ChevronDown()).FontSize(10).TextColor(tk.Faint)
	})
	if b.Clicked() {
		if a.listenMenu == menu {
			a.listenMenu = listenMenuNone
		} else {
			a.listenMenu = menu
			a.listenMenuAt = b.Bounds()
			a.listenMenuAt0 = time.Now()
		}
	}
}

// listenMenus draws the one small menu over the player. A menu is a sheet
// like every other window in the app, so it carries the same surface and
// shadow and never seems to be painted on the page.
func (a *App) listenMenus(c *ui.Context, tk design.Palette) {
	if a.listenMenu == listenMenuNone {
		return
	}
	if c.KeyDown(ui.KeyEscape) {
		a.listenMenu = listenMenuNone
		return
	}
	if a.listenMenu == listenMenuLessons {
		a.listenLessonMenu(c, tk)
		return
	}
	winW, winH := c.Size()
	items := a.listenMenuItems()
	if len(items) == 0 {
		return
	}
	const itemH = float32(36)
	pw := float32(196)
	ph := float32(len(items))*itemH + 12
	x := min(max(a.listenMenuAt.X, 12), max(12, winW-pw-12))
	y := a.listenMenuAt.Y + a.listenMenuAt.H + 6
	if y+ph > winH-12 {
		y = max(12, a.listenMenuAt.Y-ph-6)
	}

	sheetScrim(c, tk, false, false, func() { a.listenMenu = listenMenuNone })
	ui.Overlay(c, func() {
		k := windowIn(a.listenMenuAt0, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Padding(6).Gap(1).Children(func() {
				for i, it := range items {
					it := it
					i := i
					active := it.active
					row := ui.ButtonBase(c).Key("lmenuitem:" + itoa(i)).FillWidth().
						Height(itemH).PaddingX(10).Radius(8).Row().
						AlignItems(ui.Center).Gap(9).Cursor(ui.CursorPointer)
					bg := ui.Transparent
					if active {
						// The chosen row is a quiet surface, not a tinted
						// accent: a menu is a list of facts, and the check is
						// what says which one is true.
						bg = tk.Well
					} else if row.Hovered() {
						bg = tk.Well
					}
					row.Background(row.AnimateColor("bg", bg, design.Cross))
					row.Label(it.label)
					row.Children(func() {
						if it.icon != nil {
							ui.Icon(c, it.icon).FontSize(13).TextColor(pick(tk.Text, tk.Muted, active))
						}
						text(c, it.label, design.SizeCaption, pickN(400, 600, active), tk.Text)
						ui.Spacer(c).Grow(1)
						if active {
							ui.Icon(c, lucide.Check()).FontSize(13).TextColor(tk.Text)
						}
					})
					if row.Clicked() {
						a.listenMenu = listenMenuNone
						it.act()
					}
				}
			})
		})
	})
}

// listenLessonMenu is the lesson list over the player: every lesson of the
// volume in one scroll, the one playing marked, and the ones kept on disk
// checked. It is the same list the volume page shows, without leaving the
// lesson that is playing.
func (a *App) listenLessonMenu(c *ui.Context, tk design.Palette) {
	count := a.listenCount(a.listenBook)
	if count <= 0 {
		a.listenMenu = listenMenuNone
		return
	}
	winW, winH := c.Size()
	pw := float32(340)
	ph := min(float32(440), winH-24)
	x := min(max(a.listenMenuAt.X, 12), max(12, winW-pw-12))
	y := a.listenMenuAt.Y + a.listenMenuAt.H + 6
	if y+ph > winH-12 {
		y = max(12, winH-ph-12)
	}

	sheetScrim(c, tk, false, false, func() { a.listenMenu = listenMenuNone })
	ui.Overlay(c, func() {
		k := windowIn(a.listenMenuAt0, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).Height(ph).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			title, note := a.listenListName(a.listenBook)
			ui.Row(c).FillWidth().Padding(12, 14).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, lucide.ListMusic()).FontSize(14).TextColor(tk.Muted)
				text(c, title, design.SizeCaption, 600, tk.Text)
				ui.Spacer(c).Grow(1)
				text(c, itoa(count)+" 篇", design.SizeMicro, 400, tk.Faint)
				_ = note
			})
			hairline(c, tk)
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenPickScroll).Children(func() {
				ui.Column(c).FillWidth().Padding(6).Gap(1).Children(func() {
					from, to := 0, count
					if count > 60 {
						from = max(0, a.listenLesson-25)
						to = min(count, a.listenLesson+26)
					}
					for i := from; i < to; i++ {
						it, ok := a.listenInfo(a.listenBook, i)
						if !ok {
							continue
						}
						i := i
						on := i == a.listenLesson
						row := ui.ButtonBase(c).Key("lpick:" + itoa(i)).FillWidth().
							Height(46).PaddingX(10).Radius(8).Row().AlignItems(ui.Center).
							Gap(10).Cursor(ui.CursorPointer)
						bg := ui.Transparent
						if on {
							bg = tk.Well
						} else if row.Hovered() {
							bg = withAlpha(tk.Ink, 0.04)
						}
						row.Background(row.AnimateColor("bg", bg, design.Cross))
						row.Label(it.title)
						row.Children(func() {
							ui.Box(c).Width(52).Shrink(0).Children(func() {
								text(c, it.display, 10, 600, pick(tk.Text, tk.Faint, on))
							})
							text(c, it.title, design.SizeCallout, pickN(400, 600, on), tk.Text).
								Grow(1).MaxLines(1).Ellipsis("…")
							if a.listenBook <= 4 {
								if b, ok := listening.BookByNumber(a.listenBook); ok && i < len(b.Lessons) &&
									listening.Has(b.Lessons[i].MP3) {
									ui.Icon(c, lucide.BadgeCheck()).FontSize(12).TextColor(tk.Success)
								}
							}
							if on {
								ui.Box(c).Width(18).Shrink(0).Center().Children(func() {
									ui.Icon(c, lucide.Check()).FontSize(15).TextColor(tk.Text)
								})
							}
						})
						if row.Clicked() {
							a.listenMenu = listenMenuNone
							a.listenOpen(a.listenBook, i)
						}
					}
				})
			})
		})
	})
}

// listenMenuItem is one line in one of the three menus.
type listenMenuItem struct {
	label  string
	icon   *ui.SVG
	active bool
	act    func()
}

// listenMenuItems builds the open menu's rows.
func (a *App) listenMenuItems() []listenMenuItem {
	var out []listenMenuItem
	switch a.listenMenu {
	case listenMenuMode:
		for i, label := range listenModeLabels {
			i, label := i, label
			out = append(out, listenMenuItem{
				label: label, icon: listenModeIcon(i), active: a.listenMode == i,
				act: func() { a.listenSetMode(i) },
			})
		}
	case listenMenuSpeed:
		for _, s := range listenSpeedChoices {
			s := s
			out = append(out, listenMenuItem{
				label: speedText(s), active: a.listenSpeed == s,
				act: func() { a.listenSetSpeed(s) },
			})
		}
	case listenMenuText:
		// If the text mode changes to the full article, close the word
		// panel: the whole transcript is read plainly there, with every
		// word still a target for lookup.
		for i, label := range listenTextLabels {
			i, label := i, label
			out = append(out, listenMenuItem{
				label: label, active: a.listenText == i,
				act: func() {
					a.listenText = i
					if i == listenTextAll {
						a.listenWordsOpen = false
					}
					a.Prog.Settings.ListenText = i
					a.Prog.Settings.ListenTextSet = true
					a.save()
				},
			})
		}
	}
	return out
}

// listenSetMode changes how the lesson plays and puts the playhead on a
// sentence the new mode can hold.
func (a *App) listenSetMode(mode int) {
	a.listenMode = mode
	a.Prog.Settings.ListenMode = mode
	a.save()
	a.listenHoldUntil = time.Time{}
	if mode == listenModeClick || mode == listenModeOne {
		a.listenLocked = a.listenDisplayLine()
	} else {
		a.listenLocked = -1
	}
	if mode == listenModeFollow {
		a.listenFollowLine = a.listenDisplayLine()
	}
}

// pickN chooses between two integers.
func pickN(off, on int, second bool) int {
	if second {
		return on
	}
	return off
}

func (a *App) listenPlayButton(c *ui.Context, tk design.Palette, ink listenInk) {
	playing := a.listenPlayer != nil && a.listenPlayer.Playing()
	b := tap(c).Key("listen-play").Size(50, 50).Radius(25).Center().
		Cursor(ui.CursorPointer).Background(ink.bright)
	b.Label(pickTernary("播放", "暂停", playing))
	smallTip(c, tk, b, pickTernary("播放 · 空格", "暂停 · 空格", playing))
	if tk.Sketch {
		b.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.26))
		skOutline(b, 25, withAlpha(tk.Ink, 0.82), 1.9, skSeed("listen-play")+1.8)
	}
	pressPose(b)
	b.Children(func() {
		iconCol := ui.RGB(255, 255, 255)
		if tk.Dark {
			// The bright tone is a light salmon on black; a white glyph on
			// it would be the one low-contrast spot on the page.
			iconCol = ui.RGB(28, 20, 18)
		}
		target := float32(0)
		if playing {
			target = 1
		}
		// One value carries the pair: the triangle shrinks away as the two
		// bars grow in, so starting and stopping reads as one control
		// changing rather than two icons being swapped.
		m := b.AnimateTo("toggle", target, design.Settle)
		ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Opacity(1-m).Scale(0.7+0.3*(1-m), 0.7+0.3*(1-m)).Children(func() {
			ui.Icon(c, lucide.Play()).FontSize(22).TextColor(iconCol)
		})
		ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Opacity(m).Scale(0.7+0.3*m, 0.7+0.3*m).Children(func() {
			ui.Icon(c, lucide.Pause()).FontSize(22).TextColor(iconCol)
		})
		if m < 0.998 || target > m {
			c.AnimationFrame()
		}
	})
	if b.Clicked() {
		a.listenTogglePlay()
	}
}

func (a *App) listenStepButton(c *ui.Context, tk design.Palette, icon *ui.SVG, tip string, act func()) {
	b := tap(c).Height(34).Width(38).Radius(9).Center().Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() {
		bg = hoverFill(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(tip)
	smallTip(c, tk, b, tip)
	if tk.Sketch {
		skOutlineHover(b, 9, withAlpha(tk.Ink, 0.5), 1.45, skSeed(tip)+1.1, b.Hovered() || b.Pressed())
	}
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(17).TextColor(tk.Muted)
	})
	if b.Clicked() {
		act()
	}
}

// listenLoadingCard shows a fetch in progress: a turning mark, a sentence,
// a progress bar that eases towards the bytes that have arrived, and a
// percentage that counts up with the same ease instead of jumping between
// whole numbers.
func (a *App) listenLoadingCard(c *ui.Context, tk design.Palette, ink listenInk) {
	done := a.listenProgDone.Load()
	total := a.listenProgTotal.Load()
	finishing := !a.listenFinishAt.IsZero()
	unknown := total <= 0 && !finishing
	// The bar only ever moves forward. While the length is unknown it
	// creeps towards 92% and rests there; once bytes arrive it eases after
	// the real fraction; and when the lesson is ready it runs to the end
	// and shows a check rather than bouncing or sliding back.
	switch {
	case finishing:
		a.listenProgAnim += (1 - a.listenProgAnim) * 0.34
		if a.listenProgAnim > 0.996 {
			a.listenProgAnim = 1
		}
	case total > 0:
		target := min(0.992, max(0, float32(done)/float32(total)))
		if target < a.listenProgAnim {
			a.listenProgAnim = min(0.992, a.listenProgAnim+0.002)
		} else {
			d := target - a.listenProgAnim
			step := d * 0.12
			if step < 0.0012 {
				step = 0.0012
			}
			a.listenProgAnim = min(target, a.listenProgAnim+step)
		}
	default:
		if a.listenProgAnim < 0.92 {
			d := 0.92 - a.listenProgAnim
			step := d * 0.02
			if step < 0.0008 {
				step = 0.0008
			}
			a.listenProgAnim = min(0.92, a.listenProgAnim+step)
		}
	}
	shown := a.listenProgAnim

	box := card(c, tk).FillWidth().Padding(22).Gap(12)
	title := "正在把这一课收到本地…"
	note := "下载一次后就会留在本机，下次打开不用再等。"
	switch a.listenBook {
	case listenBookImports:
		title = "正在合成朗读语音…"
		note = "首次合成后会保存到离线内容里，下次打开不用再等。"
	case listenBookOnline:
		title = "正在在线加载听力录音…"
		note = "在线播放；听完会缓存在本地，缓存总量不超过 100 MB，旧内容会自动清理。"
	}
	if finishing {
		title = "加载完成"
		if a.listenBook == listenBookOnline {
			note = "录音和字幕都准备好了，马上开始。"
		} else {
			note = "朗读语音准备好了，马上开始。"
		}
	}
	bh := float32(5)
	if tk.Sketch {
		bh = 8
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			switch {
			case finishing && shown >= 1:
				ui.Icon(c, lucide.CircleCheck()).FontSize(17).TextColor(tk.Success)
			case finishing:
				spinner(c, tk, tk.Success, 16)
			case a.listenBook >= listenBookImports && a.listenBook <= listenBookOnline:
				spinner(c, tk, ink.text(tk), 17)
			default:
				ui.Icon(c, lucide.Download()).FontSize(16).TextColor(tk.Muted)
			}
			text(c, title, design.SizeCallout, 500, tk.Text)
			ui.Spacer(c).Grow(1)
			if !unknown {
				pct := int(shown*100 + 0.5)
				text(c, itoa(pct)+"%", design.SizeCaption, 600, pick(tk.Success, ink.text(tk), finishing))
			} else {
				text(c, "加载中", design.SizeCaption, 600, tk.Faint)
			}
		})
		bar := ui.Box(c).FillWidth().Height(bh).Radius(bh / 2).Background(tk.Well)
		if tk.Sketch {
			bar = skBarTrack(bar, tk, 3, 3.4)
		}
		bar.Children(func() {
			fill := ui.Box(c).Height(bh).Radius(bh/2).WidthPercent(shown*100).
				Gradient(lighten(ink.bright, 0.30), ink.bright, 90)
			if tk.Sketch {
				fill = skBarFill(fill, tk, 3, 4.8)
			}
			fill.Children(func() {
				// A soft bead at the head makes the moving end read as
				// progress being poured in rather than a bar that resized.
				ui.Box(c).Absolute().Right(-2).Top(0).Size(bh, bh).Radius(bh / 2).
					Background(withAlpha(ink.bright, 0.55)).PassThrough()
			})
		})
		text(c, note, design.SizeMicro, 400, tk.Faint)
	})
	if a.listenLoading {
		c.After(16 * time.Millisecond)
	}
}

func (a *App) listenErrorCard(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(22).Gap(12)
	box.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
			text(c, "没有打开这一课", design.SizeCallout, 600, tk.Text)
		})
		text(c, a.listenErr, design.SizeCaption, 400, tk.Muted)
		btn, clicked := tagButton(c, tk, "listen-retry", "再试一次", lucide.RotateCw())
		btn.AlignSelf(ui.Start)
		if clicked {
			a.listenOpen(a.listenBook, a.listenLesson)
		}
	})
}

// listenWaitLines says subtitles are still on their way: a turning mark
// and a few soft placeholder rows that breathe, so the wait reads as work
// rather than as an empty lesson.
func (a *App) listenWaitLines(c *ui.Context, tk design.Palette, ink listenInk, minH float32) {
	box := ui.Column(c).FillWidth().Gap(10).Padding(18).Radius(design.RadiusCard).
		Background(tk.Well)
	if minH > 0 {
		box.MinHeight(minH)
	}
	if tk.Sketch {
		box = skFrame(box, tk, design.RadiusCard)
	}
	box.Children(func() {
		if !a.listenWaitText {
			text(c, "这一课没有字幕，直接听就好。", design.SizeCallout, 400, tk.Faint)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			spinner(c, tk, ink.text(tk), 15)
			text(c, "字幕加载中，正在整理这一篇的句子…", design.SizeCaption, 500, tk.Muted)
		})
		ui.Column(c).FillWidth().Gap(9).Children(func() {
			skeletonLine(c, tk, 92, 0)
			skeletonLine(c, tk, 78, 110*time.Millisecond)
			skeletonLine(c, tk, 64, 220*time.Millisecond)
		})
	})
}

// listenLyricRows fills one column with the reading mark and every
// sentence, and returns the row boxes measured for the next frame. Both
// the self-scrolling transcript and the flow version used above the online
// questions share these rows, so the two read as the same list.
func (a *App) listenLyricRows(c *ui.Context, tk design.Palette, ink listenInk,
	inner ui.Element, mode int, fade float32) []ui.Rect {
	var rows []ui.Rect
	current := a.listenDisplayLine()
	inner.Opacity(fade).Translate(0, 5*(1-fade))
	baseY := inner.Bounds().Y
	inner.Children(func() {
		// The reading mark is one box, painted before the rows and moved
		// between them by a spring. It is drawn from the rect the previous
		// frame measured, which is the same rect the rows will have this
		// frame: the box arrives with the text it marks.
		if a.listenHiH > 0 {
			hl := ui.Box(c).Absolute().Left(8).Right(8).Radius(8).
				Background(ink.tint).PassThrough()
			if tk.Sketch {
				skOutline(hl, 8, withAlpha(ink.text(tk), 0.36), 1.4, 6.4)
			}
			top := hl.AnimateTo("hy", a.listenHiY, design.Settle)
			h := hl.AnimateTo("hh", a.listenHiH, design.Settle)
			hl.Top(top).Height(h)
			if absf(top-a.listenHiY) > 0.4 || absf(h-a.listenHiH) > 0.4 {
				c.AnimationFrame()
			}
			hl.Children(func() {
				ui.Box(c).Absolute().Top(0).Bottom(0).Right(12).Width(16).
					Center().Children(func() {
					ui.Icon(c, lucide.AudioLines()).FontSize(14).TextColor(ink.text(tk))
				})
			})
		}
		for i, line := range a.listenLines {
			line := line
			i := i
			on := i == current
			row := tap(c).Key("lyric:"+itoa(i)).FillWidth().
				Padding(9, 12).Radius(8).Row().AlignItems(ui.Start).Gap(10).
				Cursor(ui.CursorPointer)
			hovered := row.Hovered()
			if hovered && !on {
				row.Background(row.AnimateColor("bg", hoverWash(tk), design.Cross))
			}
			row.Children(func() {
				ui.Box(c).Width(46).Shrink(0).PaddingTop(2).Children(func() {
					text(c, clockOf(line.At), 10, 500, pick(ink.text(tk), tk.Faint, on))
				})
				a.listenLineBody(c, tk, ink, line, on, hovered, i, mode)
				ui.Row(c).Width(16).Shrink(0).AlignSelf(ui.Center)
			})
			if row.Clicked() {
				a.listenActivateLine(i, line.At)
			}
			rows = append(rows, row.Bounds())
		}
		if current >= 0 && current < len(rows) {
			if rows[current].H > 0 {
				ny := rows[current].Y - baseY
				nh := rows[current].H
				if a.listenHiY != ny || a.listenHiH != nh {
					a.listenHiY, a.listenHiH = ny, nh
					c.AnimationFrame()
				}
			}
		} else {
			a.listenHiH = 0
		}
	})
	return rows
}

// listenLyrics is the sentence list in its own box. The line under the
// playhead is one box that slides from sentence to sentence on a spring;
// every other line is quiet, and every one of them is a place to start from.
func (a *App) listenLyrics(c *ui.Context, tk design.Palette, ink listenInk) {
	if len(a.listenLines) == 0 {
		a.listenWaitLines(c, tk, ink, 120)
		return
	}
	current := a.listenDisplayLine()
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).
		Radius(design.RadiusCard).ClipInset(0, 0, 0, 0, design.RadiusCard).
		Background(tk.Well).
		TrackScroll(&a.listenLyricScroll)
	if tk.Sketch {
		scroll = skFrame(scroll, tk, design.RadiusCard)
	}
	mode, fade := a.listenTextFade(c)
	var rows []ui.Rect
	scroll.Children(func() {
		inner := ui.Column(c).FillWidth().Padding(10, 8).Radius(design.RadiusCard).Gap(2)
		rows = a.listenLyricRows(c, tk, ink, inner, mode, fade)
	})
	a.listenLyricBox = scroll.Bounds()
	a.listenLyricRects = rows

	// Keep the sentence being heard in the middle of the list. It scrolls
	// only when the sentence changes, so a learner who scrolls away is not
	// pulled back on every frame.
	if current >= 0 && current != a.listenScrollLine &&
		current < len(rows) && rows[current].H > 0 && a.listenLyricBox.H > 0 {
		target := a.listenLyricScroll.Y +
			(rows[current].Y - a.listenLyricBox.Y) -
			(a.listenLyricBox.H-rows[current].H)/2
		a.listenLyricScroll.ScrollTo(0, max(0, target), design.Settle)
		a.listenScrollLine = current
	}
	if a.listenLyricScroll.Scrolling() {
		c.Invalidate()
	}
	if a.listenPlayer != nil && (a.listenPlayer.Playing() || !a.listenHoldUntil.IsZero()) {
		if a.Prog.Settings.ListenFollow {
			c.AnimationFrame()
		} else {
			c.After(60 * time.Millisecond)
		}
	}
}

// listenLyricsFlow is the subtitle box on a lesson with questions. It has
// its own scrollbar: the wheel over the box moves the transcript, while the
// wheel anywhere outside it moves the page down to 听力理解. The box keeps a
// bounded height so the questions below are always one gesture away.
func (a *App) listenLyricsFlow(c *ui.Context, tk design.Palette, ink listenInk, h float32) {
	if len(a.listenLines) == 0 {
		a.listenWaitLines(c, tk, ink, h)
		return
	}
	current := a.listenDisplayLine()
	mode, fade := a.listenTextFade(c)
	scroll := ui.Scroll(c).FillWidth().Height(h).
		Radius(design.RadiusCard).ClipInset(0, 0, 0, 0, design.RadiusCard).
		Background(tk.Well).TrackScroll(&a.listenLyricScroll)
	if tk.Sketch {
		scroll = skFrame(scroll, tk, design.RadiusCard)
	}
	var rows []ui.Rect
	scroll.Children(func() {
		inner := ui.Column(c).FillWidth().Padding(10, 8).Radius(design.RadiusCard).Gap(2)
		rows = a.listenLyricRows(c, tk, ink, inner, mode, fade)
	})
	a.listenLyricBox, a.listenLyricRects = scroll.Bounds(), rows
	if current >= 0 && current != a.listenScrollLine &&
		current < len(rows) && rows[current].H > 0 && a.listenLyricBox.H > 0 {
		target := a.listenLyricScroll.Y +
			(rows[current].Y - a.listenLyricBox.Y) -
			(a.listenLyricBox.H-rows[current].H)/2
		a.listenLyricScroll.ScrollTo(0, max(0, target), design.Settle)
		a.listenScrollLine = current
	}
	if a.listenLyricScroll.Scrolling() {
		c.Invalidate()
	}
	if a.listenPlayer != nil && (a.listenPlayer.Playing() || !a.listenHoldUntil.IsZero()) {
		if a.Prog.Settings.ListenFollow {
			c.AnimationFrame()
		} else {
			c.After(60 * time.Millisecond)
		}
	}
}

// listenFullArticle is 全部文章: the whole transcript set as one block of
// prose rather than timed lines. Every word can be looked up, while the
// graded colours of the word levels stay off so the article reads plainly.
func (a *App) listenFullArticle(c *ui.Context, tk design.Palette, ink listenInk) {
	if len(a.listenLines) == 0 {
		a.listenWaitLines(c, tk, ink, 120)
		return
	}
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).
		Radius(design.RadiusCard).ClipInset(0, 0, 0, 0, design.RadiusCard).
		Background(tk.Well).TrackScroll(&a.listenFullScroll)
	if tk.Sketch {
		scroll = skFrame(scroll, tk, design.RadiusCard)
	}
	scroll.Children(func() {
		a.listenFullArticleInner(c, tk, ink)
	})
	a.listenFullFollowTick(c)
}

// listenFullArticleFlow is the full transcript in its own scroll above an
// online lesson's questions. The page scroll outside it still reaches the
// questions, the way the reading article does.
func (a *App) listenFullArticleFlow(c *ui.Context, tk design.Palette, ink listenInk, h float32) {
	if len(a.listenLines) == 0 {
		a.listenWaitLines(c, tk, ink, h)
		return
	}
	scroll := ui.Scroll(c).FillWidth().Height(h).
		Radius(design.RadiusCard).ClipInset(0, 0, 0, 0, design.RadiusCard).
		Background(tk.Well).TrackScroll(&a.listenFullScroll)
	if tk.Sketch {
		scroll = skFrame(scroll, tk, design.RadiusCard)
	}
	scroll.Children(func() {
		a.listenFullArticleInner(c, tk, ink)
	})
	a.listenFullFollowTick(c)
}

// listenFullFollowTick keeps frames coming while 全部文章 follows the
// recording, using the same cadence as the sentence list. The whole-article
// view always follows, so it always asks for animation frames while playing.
func (a *App) listenFullFollowTick(c *ui.Context) {
	if !a.Prog.Settings.ListenFollow {
		return
	}
	if a.listenPlayer != nil && (a.listenPlayer.Playing() || !a.listenHoldUntil.IsZero()) {
		c.AnimationFrame()
	}
}

func (a *App) listenFullArticleInner(c *ui.Context, tk design.Palette, ink listenInk) {
	inner := ui.Column(c).FillWidth().Padding(22, 20).Radius(design.RadiusCard).Gap(12)
	inner.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, lucide.BookOpenText()).FontSize(14).TextColor(ink.text(tk))
			text(c, "全部文章 · "+itoa(len(a.listenLines))+" 句", design.SizeCaption, 600,
				ink.text(tk))
		})
		// 全部文章 follows the recording only while 朗读跟随 is on, so the
		// toggle and the page always agree.
		a.listenFollowFull(c, tk, ink)
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, lucide.MousePointerClick()).FontSize(11).TextColor(tk.Faint)
			text(c, "点击单词查词", design.SizeMicro, 400, tk.Faint)
		})
	})
}

// listenFollowFull is 全部文章: the whole transcript is one flowing
// paragraph where every word is a click target. With 朗读跟随 on, each word
// lights with an animated background as the recording reaches it: words
// already heard keep a soft wash, the one being said fills in, and words
// still ahead stay plain. With the toggle off the paragraph stays plain,
// but a hovered or opened word still takes the theme's accent block, the
// same way a reading passage does.
func (a *App) listenFollowFull(c *ui.Context, tk design.Palette, ink listenInk) ui.Element {
	const size, leading = float32(17), float32(1.64)
	follow := a.Prog.Settings.ListenFollow
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(size * 0.28)
	now := a.listenNow()
	tl := a.listenTimeline()
	cur := a.listenDisplayLine()
	litOf := func(li, first, last int) float32 {
		if !follow {
			return 0
		}
		if li < cur {
			return 1
		}
		if li > cur {
			return 0
		}
		if tl == nil {
			return 0
		}
		// Each word follows its own span on the timeline, so a multi-word
		// phrase lights up word by word instead of filling linearly across
		// the whole phrase.
		var sum float32
		n := 0
		for wi := first; wi <= last; wi++ {
			sum += tl.lit(li, wi, now)
			n++
		}
		if n == 0 {
			return 0
		}
		return sum / float32(n)
	}
	wash := func(e ui.Element, key string, p float32) ui.Element {
		// The same spacing as a reading passage: only the small block
		// around a hovered or followed word, never an airy gap between
		// every pair of words.
		e = e.Radius(4).Padding(1, 2)
		bg := ui.Transparent
		open := a.lookupOn && a.lookupClick && a.lookupKey == key
		switch {
		case open:
			bg = withAlpha(tk.Accent, 0.24)
		case e.Hovered():
			bg = withAlpha(tk.Accent, 0.14)
		case follow && p > 0:
			bg = withAlpha(ink.bright, 0.30*p)
		}
		return e.Background(e.AnimateColor("follow-wash", bg, design.Cross))
	}
	row.Children(func() {
		for li, l := range a.listenLines {
			li := li
			textLine := l.Text
			if textLine == "" {
				textLine = l.Chinese
			}
			fields := strings.Fields(textLine)
			for wi := 0; wi < len(fields); {
				baseKey := "lfull:" + itoa(li) + ":" + itoa(wi)
				if n, hit, ok := domain.ResolvePhrase(fields[wi:]); ok {
					span := strings.Join(fields[wi:wi+n], " ")
					lookupKey := "listen-full:" + itoa(li) + ":" + itoa(wi)
					w := text(c, span, size, 400, tk.Text).LineHeight(leading).Key(baseKey)
					w = a.clickHit(c, tk, hit, lookupKey, w)
					w = wash(w, lookupKey, litOf(li, wi, wi+n-1))
					wi += n
					continue
				}
				lookupKey := "listen-full:" + itoa(li) + ":" + itoa(wi)
				w := text(c, fields[wi], size, 400, tk.Text).LineHeight(leading).Key(baseKey)
				w = a.clickWord(c, tk, fields[wi], lookupKey, w)
				w = wash(w, lookupKey, litOf(li, wi, wi))
				wi++
			}
		}
	})
	return row
}

// listenTextFade is the subtitle mode change as one short dip: the block
// fades where it is, the new mode takes its place, and it fades back in. It
// is the read that felt calmest: nothing reflows while the words change.
func (a *App) listenTextFade(c *ui.Context) (int, float32) {
	mode := a.listenText
	if a.listenTextShown == mode {
		if a.listenTextAt.IsZero() {
			return mode, 1
		}
		age := time.Since(a.listenTextAt)
		k := float32(age-110*time.Millisecond) / float32(180*time.Millisecond)
		if k >= 1 {
			a.listenTextAt = time.Time{}
			return mode, 1
		}
		c.AnimationFrame()
		return mode, max(0, k)
	}
	if a.listenTextAt.IsZero() {
		a.listenTextAt = time.Now()
	}
	age := time.Since(a.listenTextAt)
	if age < 110*time.Millisecond {
		c.AnimationFrame()
		return a.listenTextShown, 1 - float32(age)/float32(110*time.Millisecond)
	}
	a.listenTextShown = mode
	c.AnimationFrame()
	return mode, 0
}

// listenLineBody is a sentence in the subtitle mode the learner chose:
// both languages, one of them, or blurred for listening practice. Every
// English word is a place to look a word up, and switching to the blurred
// reading fades and softens the line rather than snapping to it. A blurred
// line the pointer rests on comes back into focus for as long as it rests
// there, and softens again when the pointer moves on: the blur is a curtain
// to peek behind, not a wall.
func (a *App) listenLineBody(c *ui.Context, tk design.Palette, ink listenInk, line listening.Line, on, hover bool, idx, mode int) {
	col := tk.Text
	weight := 400
	if on {
		col, weight = ink.text(tk), 600
	}
	en, zh := line.Text, line.Chinese
	if en == "" {
		en = zh
	}
	sub := pick(ink.text(tk), tk.Faint, on)

	blurred := mode == listenTextBlur
	// Only the blurred reading has anything to soften: every other mode is
	// already plain type. Within the blurred reading, the resting state is
	// the curtain and the hovered state is the line itself.
	blur := float32(0)
	dim := float32(1)
	if blurred {
		blur = pickFloat(4, 0, hover)
		dim = pickFloat(0.55, 1, hover)
	}
	key := "lyricw:" + itoa(idx)
	lookup := a.Prog.Settings.ListenLookup

	// enBody is the English line. With 词库分级 on it is a row of coloured
	// words that can be collected; with only lookup on, the same row without
	// the colour; with neither, one quiet line of type.
	enBody := func() ui.Element {
		if a.Prog.Settings.ListenFollow && !blurred && en != "" {
			return a.listenFollowWords(c, tk, ink, en, design.SizeBody, weight, col, key, idx, on)
		}
		if a.Prog.Settings.ListenLevels && !blurred && en != "" {
			return a.listenLevelLine(c, tk, en, design.SizeBody, weight, col, key, idx, on)
		}
		if lookup {
			return a.englishLine(c, tk, en, design.SizeBody, weight, col, key)
		}
		return text(c, en, design.SizeBody, weight, col)
	}

	// soften is the one animation every text line uses, so a mode change
	// softens the words in place instead of replacing them.
	soften := func(e ui.Element, k string) ui.Element {
		b := e.AnimateTo(k+"-blur", blur, design.Settle)
		o := e.AnimateTo(k+"-dim", dim, design.Settle)
		return e.Blur(b).Opacity(o)
	}

	body := ui.Column(c).Grow(1).Basis(0).Gap(2)
	if tk.Sketch {
		// In the sketch theme the first line sits a little higher so its
		// visual mass lines up with the small time on its left.
		body.Translate(0, -2)
	}
	body.Children(func() {
		switch mode {
		case listenTextBlur:
			if en != "" {
				soften(enBody(), "en")
			}
			if zh != "" {
				soften(text(c, zh, design.SizeCaption, 400, sub), "zh")
			}
		case listenTextChinese:
			if zh != "" {
				soften(text(c, zh, design.SizeBody, weight, col), "zh")
			} else if en != "" {
				soften(enBody(), "en")
			}
		case listenTextEnglish:
			soften(enBody(), "en")
		default:
			soften(enBody(), "en")
			if zh != "" {
				soften(text(c, zh, design.SizeCallout, 400, sub), "zh")
			}
		}
	})
}

// listenActivateLine is a click on a sentence: the player goes there, and
// the mode decides what to hold.
func (a *App) listenActivateLine(index int, at time.Duration) {
	a.listenMenu = listenMenuNone
	a.listenSeek(at)
	switch a.listenMode {
	case listenModeClick, listenModeOne:
		a.listenLocked = index
	case listenModeFollow:
		a.listenFollowLine = index
	}
	a.listenScrollLine = -1
	a.listenPlay()
}

// listenDisplayLine is the sentence the page marks as current: the one in a
// follow-reading pause, the locked one in 点读 and 单句循环, and otherwise
// the one under the playhead.
func (a *App) listenDisplayLine() int {
	if len(a.listenLines) == 0 {
		return -1
	}
	if !a.listenHoldUntil.IsZero() && a.listenHoldLine >= 0 {
		return a.listenHoldLine
	}
	if (a.listenMode == listenModeClick || a.listenMode == listenModeOne) && a.listenLocked >= 0 {
		return min(a.listenLocked, len(a.listenLines)-1)
	}
	return listenLineAt(a.listenLines, a.listenPos)
}

// listenBack walks the app's own stack up one page: the player to its
// volume, the volume to the shelf. The corner control calls it, so 听力
// uses the same back as the rest of the window instead of a second arrow
// drawn inside each page.
func (a *App) listenBack() {
	a.listenMenu = listenMenuNone
	switch a.listenView {
	case 2:
		a.listenStopPlayer()
		back := a.listenPlayerFrom
		if back != 1 && back != 3 {
			back = 1
		}
		a.listenView = back
	case 1:
		a.listenView = 0
	case 3:
		a.listenView = a.listenOfflineFrom
		if a.listenView == 2 {
			a.listenDir = 1
			return
		}
	default:
		return
	}
	a.listenDir = -1
}

// listenWordsDefault opens the word panel the first time a lesson is heard
// with 词库分级 on, so the feature arrives showing what it does. A learner who
// puts the panel away keeps it away until they open it again.
func (a *App) listenWordsDefault() {
	if a.Prog.Settings.ListenLevels && !a.listenWordsInit {
		a.listenWordsOpen = true
		a.listenWordsInit = true
	}
}

// resumeListen reopens the lesson the learner was hearing when they left for
// another Lilt page, at the place they had reached. The stop on leaving is
// what keeps audio from playing behind a page with no controls; the reopen is
// what keeps the page from coming back as an empty player.
func (a *App) resumeListen() {
	if !a.listenResume {
		return
	}
	pos := a.listenResumePos
	a.listenResume = false
	a.listenResumePos = 0
	book, lesson := a.Prog.Settings.ListenBook, a.Prog.Settings.ListenLesson
	if _, ok := a.listenInfo(book, lesson); !ok {
		return
	}
	a.listenOpenAt(book, lesson, pos)
}

// ---- playback -----------------------------------------------------------

// leaveListening stops the audio when the learner leaves the app for a Lilt
// page: a lesson must not keep playing behind another page with no controls.
// The lesson and its playhead are remembered so coming back reopens it.
func (a *App) leaveListening(next Screen) {
	if a.screen == ScreenListening && next != ScreenListening {
		if a.listenView == 2 {
			a.listenResume = true
			if a.listenPlayer != nil {
				a.listenResumePos = a.listenPlayer.Position()
			} else {
				a.listenResumePos = a.listenPos
			}
		}
		a.listenStopPlayer()
	}
}

// stopListening is the same, for a page that leaves the app altogether.
func (a *App) stopListening() { a.listenStopPlayer() }

// listenCredit adds the audible stretch since the last poll to the listening
// total. Only a playing player counts, and a gap longer than two seconds is a
// stall or a sleep rather than listening, so it is dropped instead of being
// credited as a marathon.
func (a *App) listenCredit(now time.Time, playing bool) {
	if !playing {
		a.listenStudyAt = time.Time{}
		return
	}
	if a.listenStudyAt.IsZero() {
		a.listenStudyAt = now
		return
	}
	d := now.Sub(a.listenStudyAt)
	a.listenStudyAt = now
	if d <= 0 || d > 2*time.Second {
		return
	}
	a.listenStudy += d
}

// bankListen folds the listening kept in memory into the record. It is called
// before every save and whenever the player stops, so quitting or switching a
// lesson loses no minutes.
func (a *App) bankListen() {
	if a.Prog == nil || a.listenStudy <= 0 {
		return
	}
	a.Prog.AddListenStudy(a.listenStudy)
	a.listenStudy = 0
}

func (a *App) listenStopPlayer() {
	a.bankListen()
	a.listenStudyAt = time.Time{}
	a.listenWordsReset()
	a.listenGen++
	if a.listenPlayer != nil {
		a.listenPlayer.Close()
		a.listenPlayer = nil
	}
	a.listenLoading = false
	a.listenErr = ""
	a.listenAuto = false
	a.listenWaitText = false
	a.listenLines = nil
	a.listenDuration = 0
	a.listenPos = 0
	a.listenHoldUntil = time.Time{}
	a.listenLocked = -1
	a.listenFollowLine = -1
	a.listenScrollLine = -1
	a.listenLyricRects = nil
	a.listenHiY, a.listenHiH = 0, 0
	a.listenMenu = listenMenuNone
	a.lookupOn = false
	a.hoverKey, a.hoverSaid = "", ""
}

// listenOpen fetches and starts one lesson. The fetch runs off the frame;
// its result comes back on the channel so nothing built from a frame is
// touched by another goroutine.
func (a *App) listenOpen(book, idx int) {
	a.listenOpenAt(book, idx, 0)
}

// listenOpenAt is listenOpen with a place to start from, which is what coming
// back to a lesson asks: the same lesson, where the learner left it.
func (a *App) listenOpenAt(book, idx int, pos time.Duration) {
	if book == listenBookImports {
		a.listenOpenImported(idx, pos)
		return
	}
	if book == listenBookOnline {
		a.listenOpenOnline(idx, pos)
		return
	}
	b, ok := listening.BookByNumber(book)
	if !ok || idx < 0 || idx >= len(b.Lessons) {
		return
	}
	a.listenResume = false
	a.listenResumePos = 0
	a.listenResumeApply = pos
	l := b.Lessons[idx]
	// An open waits for a press unless 本书循环 asks for the run-on start
	// below, so stepping into a lesson never surprises the learner.
	a.listenAuto = false
	// A lesson already on disk fades across; one that still has to come down
	// shows its download card instead, so the learner can see it arriving.
	swap := a.listenView == 2 && a.listenLesson != idx && listening.Has(l.MP3)
	if swap {
		// The fade starts on the press, while the lesson being left is
		// still on screen. The new lesson is revealed at the bottom of the
		// dip, not on the press, so nothing new ever appears at full
		// brightness and then dims — that was the flash.
		a.listenSwapAt = time.Now()
		a.listenSwapIn = true
		a.listenSwapHold = a.listenSwapAt.Add(170 * time.Millisecond)
		a.listenSwapFromBook, a.listenSwapFromLesson = a.listenBook, a.listenLesson
		a.listenHoldPending = false
		a.listenHoldLines = nil
	} else {
		a.listenSwapAt = time.Time{}
		a.listenSwapIn = false
		a.listenSwapHold = time.Time{}
		a.listenHoldPending = false
		a.listenHoldLines = nil
	}
	// 返回 goes back to the page this player was opened from, and stays
	// that page even after stepping through several lessons.
	if a.listenView != 2 {
		a.listenPlayerFrom = a.listenView
	}
	// While the fade runs, the page keeps drawing the lesson being left.
	// Its lines and playhead are restored after the stop so the block does
	// not empty out under the fade.
	var keepLines []listening.Line
	var keepPos time.Duration
	var keepScroll, keepLocked, keepFollow int
	if swap && len(a.listenLines) > 0 {
		keepLines, keepPos, keepScroll = a.listenLines, a.listenPos, a.listenScrollLine
		keepLocked, keepFollow = a.listenLocked, a.listenFollowLine
	}
	a.listenStopPlayer()
	a.listenGen++
	gen := a.listenGen
	a.listenView = 2
	a.listenDir = 1
	a.listenBook = book
	a.listenLesson = idx
	a.listenLoading = true
	a.listenFinishAt = time.Time{}
	a.listenErr = ""
	a.listenFollowLine = 0
	a.listenLocked = -1
	a.listenScrollLine = -1
	a.listenLyricRects = nil
	a.listenHiY, a.listenHiH = 0, 0
	a.listenMenu = listenMenuNone
	a.Prog.Settings.ListenBook = book
	a.Prog.Settings.ListenLesson = idx
	a.save()
	a.listenProgDone.Store(0)
	a.listenProgTotal.Store(max(0, l.Bytes))
	a.listenProgAnim = 0
	a.listenProgAt = time.Now()
	if len(keepLines) > 0 {
		a.listenLines = keepLines
		a.listenPos = keepPos
		a.listenScrollLine = keepScroll
		a.listenLocked, a.listenFollowLine = keepLocked, keepFollow
		a.listenWaitText = false
	}

	go func() {
		path, err := listening.Ensure(l.MP3, func(done, total int64) {
			a.listenProgDone.Store(done)
			if total > 0 {
				a.listenProgTotal.Store(total)
			}
		})
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "这一课没有下载下来：" + err.Error()})
			return
		}
		f, err := os.Open(path)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "本地文件打不开：" + err.Error()})
			return
		}
		p, err := audio.OpenStream(f)
		if err != nil {
			_ = f.Close()
			a.deliverListen(listenLoaded{gen: gen, err: "音频格式读不出来：" + err.Error()})
			return
		}
		p.SetPreservesPitch(true)
		// The player goes over as soon as the audio is ready, so a slow
		// subtitle host never holds up the first sentence. The lines follow
		// as a second message.
		a.deliverListen(listenLoaded{
			gen:      gen,
			player:   p,
			duration: p.Duration(),
		})
		text, _ := listening.EnsureText(l.LRC)
		var lines []listening.Line
		if len(text) > 0 {
			lines = listening.ParseLRC(text)
		}
		// The local recording is on disk, so its loudness envelope is cheap
		// to read: use it to keep each LRC line's words on its voiced time
		// (and, for a file without LRC stamps, to align the sentences by
		// the pauses the reader actually makes).
		var tl *followTimeline
		if len(lines) > 0 {
			var env []float32
			if raw, rerr := os.ReadFile(path); rerr == nil {
				env = speechEnvelope(raw)
			}
			timed := false
			for _, ln := range lines {
				if ln.At > 0 {
					timed = true
					break
				}
			}
			if timed {
				tl = buildLineTimelineEnv(lines, env, p.Duration())
			} else {
				texts := make([]string, len(lines))
				for i, ln := range lines {
					texts[i] = ln.Text
				}
				tl = buildFollowTimeline(texts, env, p.Duration())
				applyTimelineAt(lines, tl)
			}
		}
		// Always answer, even with nothing: an empty lesson and a subtitle
		// host that will not answer look the same on screen, and only one of
		// them means the page should stop waiting.
		a.deliverListen(listenLoaded{gen: gen, lines: lines, follow: tl, textDone: true})
	}()
}

// listenOpenAuto opens a lesson and starts it as soon as its audio is here.
// 本书循环 is meant to be left running, so the end of one course is not a
// place to wait for a press.
func (a *App) listenOpenAuto(book, idx int) {
	a.listenOpen(book, idx)
	a.listenAuto = true
}

// deliverListen hands one fetched lesson over without ever blocking the
// fetch: a result nobody is waiting for is closed instead.
func (a *App) deliverListen(r listenLoaded) {
	select {
	case a.listenLoadCh <- r:
	default:
		if r.player != nil {
			r.player.Close()
		}
	}
}

// applyListenLoad puts one fetched message on the page. A stale message is
// closed and dropped; the subtitle message always lands, even empty, and
// clears the waiting state.
func (a *App) applyListenLoad(r listenLoaded, now time.Time) {
	if r.gen != a.listenGen {
		if r.player != nil {
			r.player.Close()
		}
		return
	}
	wasLoading := a.listenLoading
	a.listenLoading = false
	if r.err != "" {
		a.listenFinishAt = time.Time{}
		a.listenErr = r.err
		a.listenAuto = false
		a.listenWaitText = false
		a.listenResumeApply = 0
		a.listenSwapIn = false
		a.listenSwapAt = time.Time{}
		a.listenSwapHold = time.Time{}
		a.listenHoldPending = false
		return
	}
	if r.player != nil {
		a.listenPlayer = r.player
		a.listenDuration = r.duration
		// While a fade is running, the lesson being left keeps its playhead
		// and scroll: only when the new wording lands does the page move on.
		if !a.listenSwapIn {
			a.listenPos = 0
			a.listenLocked = -1
			a.listenFollowLine = 0
			a.listenScrollLine = -1
		}
		r.player.SetPreservesPitch(true)
		r.player.SetSpeed(a.listenSpeed)
		r.player.OnEnd(func() { a.listenEnded.Store(true) })
		// Opening a lesson arrives paused. A lesson is something a learner
		// sits down to, not a sound that starts at them.
		a.listenWaitText = !r.textDone
		// 本书循环 starts the run-on lesson once its fade has been released;
		// a plain open stays paused.
		if a.listenAuto && !a.listenSwapIn {
			a.listenAuto = false
			r.player.Play()
		}
		// The next lesson is fetched while this one plays, so pressing next
		// finds its audio already here instead of waiting on the network.
		a.listenPrefetchNext()
	}
	// Subtitles can arrive a moment after the audio; the lesson opens at
	// once and the lines fill in when they are here.
	if r.textDone {
		a.listenWaitText = false
		if r.translationUpdate {
			// The English lines are already being read; only the Chinese
			// half has arrived. Keep the sentence, playhead and scroll where
			// the learner left them and swap the translation underneath.
			a.listenLines = r.lines
			if r.follow != nil {
				a.listenFollowTL = r.follow
			}
			return
		}
		if a.listenBook == listenBookImports {
			// The background translation saved itself; read it back so the
			// list and the next open show the Chinese lines.
			a.refreshImports()
		}
		// An online listening lesson brings its comprehension questions
		// with the transcript.
		if a.listenBook == listenBookOnline && r.quiz != nil {
			a.listenQuiz = r.quiz
			a.listenQuizSel = make([]int, len(r.quiz))
			for i := range a.listenQuizSel {
				a.listenQuizSel[i] = -1
			}
			a.listenQuizChecked = false
			a.listenQuizCheckedAt = time.Time{}
		}
		pos := time.Duration(0)
		if a.listenPlayer != nil {
			pos = a.listenPlayer.Position()
		}
		line := listenLineAt(r.lines, pos)
		if !a.listenSwapHold.IsZero() {
			// Keep the lesson being left on screen; the new wording waits
			// at the bottom of the dip for its turn.
			a.listenHoldPending = true
			a.listenHoldLines = r.lines
			a.listenHoldFollowTL = r.follow
			a.listenHoldLocked, a.listenHoldFollow = line, line
		} else {
			a.listenLines = r.lines
			a.listenScrollLine = -1
			a.listenPos = pos
			a.listenLocked, a.listenFollowLine = line, line
			a.listenTextShown = a.listenText
			a.listenTextAt = time.Time{}
			a.listenWordsReset()
			a.listenFollowTL = r.follow
		}
	}
	// A lesson reopened after a trip to another page starts where it was
	// left. The seek comes after the subtitle branch has chosen its line, so
	// a player that still reports the old position cannot pull the lesson
	// back to the top.
	if a.listenResumeApply > 0 && a.listenPlayer != nil {
		pos := a.listenResumeApply
		a.listenResumeApply = 0
		a.listenPlayer.Seek(pos)
		a.listenPos = pos
		line := listenLineAt(a.listenLines, pos)
		a.listenLocked, a.listenFollowLine = -1, line
		a.listenScrollLine = -1
	}
	// Online and imported lessons pause on the loading card for a breath at
	// 100% with a check, so finishing reads as success instead of the card
	// vanishing mid-bar. Local volumes open immediately.
	if wasLoading && (a.listenBook == listenBookOnline || a.listenBook == listenBookImports) {
		if a.listenFinishAt.IsZero() {
			a.listenFinishAt = now
		}
		a.listenLoading = true
	}
}

// listenPrefetchNext fetches the lesson after this one in the background, so
// pressing next finds its audio and subtitles already on disk. It is best
// effort: a failure just means the next press waits, as it always would.
func (a *App) listenPrefetchNext() {
	if a.listenBook < 1 || a.listenBook > 4 {
		return
	}
	b, ok := listening.BookByNumber(a.listenBook)
	if !ok {
		return
	}
	next := a.listenLesson + 1
	if next < 0 || next >= len(b.Lessons) {
		return
	}
	// A whole volume is already being fetched, and that download will reach
	// this lesson on its own; two writers would only race for bandwidth.
	if a.listenDlBook.Load() != 0 || listening.Has(b.Lessons[next].MP3) {
		return
	}
	// One prefetch at a time. The key records which lesson is in flight, so
	// replaying the same lesson does not start the same fetch twice.
	key := int64(a.listenBook)<<20 | int64(next+1)
	if !a.listenPrefetch.CompareAndSwap(0, key) {
		return
	}
	l := b.Lessons[next]
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := listening.EnsureCtx(ctx, l.MP3, nil); err != nil {
			a.listenPrefetch.CompareAndSwap(key, 0)
			return
		}
		// The words come too, so next lesson opens whole rather than
		// filling its subtitles in a moment later.
		_, _ = listening.EnsureTextCtx(ctx, l.LRC)
		a.listenPrefetch.Store(0)
	}()
}

func (a *App) listenPoll(c *ui.Context) {
	// Take everything the fetch has ready. The audio and the subtitles come
	// over as two messages, and a paused lesson has no other reason to
	// repaint: reading one message a frame left the lines sitting in the
	// channel until some unrelated event woke the window, which is why a
	// downloaded lesson came back with no subtitles.
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.listenLoadCh:
			a.applyListenLoad(r, c.Now())
		default:
			n = 4
		}
	}
	if !a.listenFinishAt.IsZero() {
		if !c.Now().Before(a.listenFinishAt.Add(300 * time.Millisecond)) {
			a.listenFinishAt = time.Time{}
			a.listenLoading = false
			c.Invalidate()
		} else if a.listenLoading {
			c.After(16 * time.Millisecond)
		} else {
			a.listenFinishAt = time.Time{}
		}
	}
	if a.listenWaitText {
		c.After(40 * time.Millisecond)
	}

	p := a.listenPlayer
	if p == nil {
		return
	}
	now := time.Now()

	// A follow-reading pause is the learner's turn. When it ends, the next
	// sentence starts.
	if !a.listenHoldUntil.IsZero() {
		if now.Before(a.listenHoldUntil) {
			c.After(60 * time.Millisecond)
			return
		}
		a.listenHoldUntil = time.Time{}
		p.Seek(listenLineEnd(a.listenLines, a.listenHoldLine, a.listenDuration))
		a.listenFollowLine = a.listenHoldLine + 1
		p.Play()
	}

	a.listenPos = p.Position()
	playing := p.Playing()
	a.listenCredit(now, playing)

	if playing && len(a.listenLines) > 0 {
		switch a.listenMode {
		case listenModeClick, listenModeOne:
			// 点读 holds one sentence: play it, stop at its end. 单句循环
			// plays the same sentence again and again.
			if a.listenLocked < 0 || a.listenLocked >= len(a.listenLines) {
				a.listenLocked = listenLineAt(a.listenLines, a.listenPos)
			}
			end := listenLineStop(a.listenLines, a.listenLocked, a.listenDuration)
			if a.listenPos >= end {
				start := a.listenLines[a.listenLocked].At
				p.Seek(start)
				if a.listenMode == listenModeClick {
					p.Pause()
				}
				a.listenPos = start
			}
		case listenModeFollow:
			// Stop at the end of the sentence, wait about as long as the
			// sentence took to say, then go on. The pause is deliberately
			// generous; a learner should not be rushed to speak.
			if a.listenFollowLine < 0 || a.listenFollowLine >= len(a.listenLines) {
				a.listenFollowLine = listenLineAt(a.listenLines, a.listenPos)
			}
			end := listenLineStop(a.listenLines, a.listenFollowLine, a.listenDuration)
			if a.listenPos >= end {
				p.Pause()
				a.listenHoldLine = a.listenFollowLine
				a.listenPos = end
				if a.listenFollowLine+1 >= len(a.listenLines) {
					// The last sentence has been said. 跟读 has nothing
					// left to read, so it stops here instead of holding a
					// pause that would immediately end at the audio's end.
					a.listenHoldUntil = time.Time{}
					return
				}
				start := a.listenLines[a.listenFollowLine].At
				a.listenHoldUntil = now.Add(followGap(end - start))
				c.After(60 * time.Millisecond)
				return
			}
		}
	}

	if a.listenEnded.Swap(false) {
		switch a.listenMode {
		case listenModeList:
			// 本课循环: the same lesson from the top.
			p.Seek(0)
			a.listenLocked = -1
			a.listenFollowLine = 0
			a.listenPos = 0
			p.Play()
		case listenModeBook:
			// 本书循环: the next lesson, wrapping at the last one, and
			// started without a press — the point of the mode is to keep
			// playing on its own.
			if b, ok := listening.BookByNumber(a.listenBook); ok && len(b.Lessons) > 0 {
				a.listenOpenAuto(a.listenBook, (a.listenLesson+1)%len(b.Lessons))
			}
		}
		return
	}

	if playing || !a.listenHoldUntil.IsZero() {
		c.After(60 * time.Millisecond)
	}
}

// listenNow is where the playhead is: the player's own position once it is
// open, and the stored position while it is still being fetched.
func (a *App) listenNow() time.Duration {
	if a.listenPlayer != nil {
		return a.listenPlayer.Position()
	}
	return a.listenPos
}

func (a *App) listenTogglePlay() {
	if a.listenPlayer == nil {
		if !a.listenLoading && a.listenErr != "" {
			a.listenOpen(a.listenBook, a.listenLesson)
		}
		return
	}
	if a.listenPlayer.Playing() {
		a.listenPlayer.Pause()
		return
	}
	if a.listenDuration > 0 && a.listenPos >= a.listenDuration-200*time.Millisecond {
		a.listenPlayer.Seek(0)
		a.listenFollowLine = 0
	}
	a.listenPlayer.Play()
}

func (a *App) listenPlay() {
	if a.listenPlayer != nil {
		a.listenPlayer.Play()
	}
}

func (a *App) listenSeek(at time.Duration) {
	if at < 0 {
		at = 0
	}
	if a.listenDuration > 0 && at > a.listenDuration {
		at = a.listenDuration
	}
	a.listenHoldUntil = time.Time{}
	a.listenPos = at
	if a.listenPlayer != nil {
		a.listenPlayer.Seek(at)
	}
	line := listenLineAt(a.listenLines, at)
	a.listenFollowLine = line
	a.listenLocked = line
	a.listenScrollLine = -1
}

func (a *App) listenSetSpeed(s float64) {
	if !validSpeed(s) {
		return
	}
	a.listenSpeed = s
	a.Prog.Settings.ListenSpeed = s
	a.save()
	if a.listenPlayer != nil {
		a.listenPlayer.SetPreservesPitch(true)
		a.listenPlayer.SetSpeed(s)
	}
}

// ---- small helpers ------------------------------------------------------

// listenLineAt is the line being heard at a position: the last one that has
// started.
func listenLineAt(lines []listening.Line, at time.Duration) int {
	i := 0
	for j, l := range lines {
		if l.At <= at {
			i = j
		} else {
			break
		}
	}
	return i
}

// listenLineEnd is where a line stops being heard: the next line's start, or
// the end of the audio.
func listenLineEnd(lines []listening.Line, i int, dur time.Duration) time.Duration {
	if i >= 0 && i+1 < len(lines) {
		return lines[i+1].At
	}
	return dur
}

// listenLineStop is where playback cuts a sentence: a sliver before the next
// line starts, so the first syllable of the next sentence is never read into
// the end of this one. The gap between two LRC lines is usually longer than
// the guard; a line shorter than that is not cut at all.
func listenLineStop(lines []listening.Line, i int, dur time.Duration) time.Duration {
	start := time.Duration(0)
	if i >= 0 && i < len(lines) {
		start = lines[i].At
	}
	end := listenLineEnd(lines, i, dur)
	// Only a sentence that is followed by another needs the guard; the last
	// one runs out with the audio.
	if i >= 0 && i+1 < len(lines) && end-start > 600*time.Millisecond {
		end -= 70 * time.Millisecond
	}
	if end <= start {
		end = start + 30*time.Millisecond
	}
	return end
}

// followGap is the pause after a sentence: about as long as the sentence
// itself, kept between a breath and a few seconds.
func followGap(said time.Duration) time.Duration {
	g := time.Duration(float64(said) * 1.2)
	return min(6*time.Second, max(800*time.Millisecond, g))
}

// clockOf writes a duration as m:ss.
func clockOf(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d / time.Second)
	return itoa(s/60) + ":" + twoDigits(s%60)
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// sizeText writes a lesson's audio size.
// The offline library: what is kept on this Mac, book by book, with the way
// to add to it and the way to let a lesson go.

// listenSpaceBook is one volume's footprint on disk.
type listenSpaceBook struct {
	Have  []bool
	Count int
	Bytes int64
}

// listenSpace is the whole library's footprint at one moment.
type listenSpace struct {
	Total int64
	Books map[int]*listenSpaceBook
}

// listenDelete is a confirmed removal in motion: which lesson (or a whole
// volume when Lesson is negative), and when its row started to fade. The
// files are removed only after the fade, so the list is never yanked out
// from under a moving row.
type listenDelete struct {
	Book   int
	Lesson int
	RowAt  time.Time
}

// listenOpenOffline opens the library from a page, and remembers that page
// so the arrow can return there.
func (a *App) listenOpenOffline(from int) {
	a.listenMenu = listenMenuNone
	a.listenOfflineFrom = from
	a.listenView = 3
	a.listenDir = 1
	a.listenSpaceReady = false
	a.listenOfflineImportsAll = false
}

// listenOpenDir shows the lessons in Finder. They live under Application
// Support beside the learner's record, not in a cache folder, so showing the
// folder is safe and it is clear where the files are.
func listenOpenDir() {
	dir := listening.CacheDir()
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	_ = exec.Command("open", dir).Start()
}

// listenOfflineEntry is the small drawer button: on the shelf and in the
// player's header, it opens the same library.
func (a *App) listenOfflineEntry(c *ui.Context, tk design.Palette, from int) {
	b, clicked := iconButton(c, tk, iconOffline, 18, 34, tk.Muted)
	smallTip(c, tk, b, "离线内容")
	if clicked {
		a.listenOpenOffline(from)
	}
}

// listenRefreshSpace walks the kept files once and holds the totals.
func (a *App) listenRefreshSpace() {
	sp := listenSpace{Books: make(map[int]*listenSpaceBook, len(listening.Books()))}
	for _, b := range listening.Books() {
		bs := &listenSpaceBook{Have: make([]bool, len(b.Lessons))}
		for i, l := range b.Lessons {
			if st, err := os.Stat(listening.Local(l.MP3)); err == nil && st.Size() > 0 {
				bs.Have[i] = true
				bs.Count++
				bs.Bytes += st.Size()
			}
			if st, err := os.Stat(listening.Local(l.LRC)); err == nil {
				bs.Bytes += st.Size()
			}
		}
		sp.Total += bs.Bytes
		sp.Books[b.Number] = bs
	}
	a.listenSpace = sp
	a.listenImportCount, a.listenImportBytes = listening.ImportStats()
	a.listenSpaceReady = true
	a.listenSpaceDone = a.listenDlDone.Load()
}

// listenSpaceTick keeps the disk picture current while a download is filling
// it, without walking the folders on every frame.
func (a *App) listenSpaceTick(c *ui.Context) {
	if !a.listenSpaceReady {
		a.listenRefreshSpace()
	}
	if a.listenDlBook.Load() != 0 {
		if a.listenDlDone.Load() != a.listenSpaceDone {
			a.listenRefreshSpace()
		}
		c.After(500 * time.Millisecond)
	} else if a.listenDlDone.Load() != a.listenSpaceDone {
		a.listenRefreshSpace()
	}
}

// listenOfflinePage is the library page.
func (a *App) listenOfflinePage(c *ui.Context, tk design.Palette) {
	a.listenSpaceTick(c)
	// A glide to a volume and the cascade of newly shown lessons both need
	// frames of their own to stay at the window's rate.
	if a.listenOfflineScroll.Scrolling() {
		c.AnimationFrame()
	}
	if !a.listenRevealAt.IsZero() && time.Since(a.listenRevealAt) < 800*time.Millisecond {
		c.AnimationFrame()
	}
	a.ensureImports()
	sp := a.listenSpace
	totalLessons := 0
	for _, bs := range sp.Books {
		totalLessons += bs.Count
	}
	imports := a.listenImports
	importCount, importBytes := len(imports), a.listenImportBytes
	totalBytes := sp.Total + importBytes

	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenOfflineScroll)
	scroll.Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(14).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.End).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					text(c, "离线内容", design.SizeTitle, 700, tk.Text)
					text(c, "下载过的音频、中英字幕与导入的文章，都在这一台 Mac 上。", design.SizeCallout, 400, tk.Muted)
				})
				ui.Spacer(c).Grow(1)
				openBtn, clicked := tagButton(c, tk, "nce-open-dir", "打开目录", lucide.FolderOpen())
				smallTip(c, tk, openBtn, "在访达中打开离线课程的文件夹")
				if clicked {
					listenOpenDir()
				}
			})

			if totalLessons == 0 && importCount == 0 {
				empty := card(c, tk).FillWidth().Padding(36).Center().Gap(10)
				empty.Children(func() {
					ui.Box(c).Size(52, 52).Radius(26).Center().Background(tk.Well).Children(func() {
						ui.Icon(c, iconOffline).FontSize(24).TextColor(tk.Faint)
					})
					text(c, "还没有离线内容", design.SizeHeadline, 600, tk.Text)
					ui.Box(c).Width(420).Children(func() {
						text(c, "在册页点「下载整册」，或在播放页开始听；导入的文章也会分篇出现在这里，占用多少空间一眼看得到。",
							design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
					})
				})
				return
			}

			sum := card(c, tk).FillWidth().Padding(20, 22)
			sum.Children(func() {
				ui.Column(c).Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Gap(2).Shrink(0).Children(func() {
							text(c, listenBytes(totalBytes), design.SizeTitle, 700, tk.Text).MaxLines(1).Shrink(0)
							sub := "共 " + itoa(totalLessons) + " 课"
							if importCount > 0 {
								sub += " · " + itoa(importCount) + " 篇导入文章"
							}
							text(c, sub, design.SizeMicro, 400, tk.Muted).MaxLines(1)
						})
						ui.Spacer(c).Grow(1)
						ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
							for _, b := range listening.Books() {
								bs := sp.Books[b.Number]
								if bs == nil || bs.Count == 0 {
									continue
								}
								ink := listenColors(tk, b.Number)
								focus := a.listenOfflineFocus == b.Number &&
									!a.listenOfflineFocusAt.IsZero() &&
									time.Since(a.listenOfflineFocusAt) < 900*time.Millisecond
								btn := tap(c).Key("offbookgo:" + itoa(b.Number)).Height(26).PaddingX(8).
									Radius(13).Row().AlignItems(ui.Center).Justify(ui.Center).
									Shrink(0).Cursor(ui.CursorPointer)
								fg, bg := ink.text(tk), ink.tint
								if focus {
									bg = ink.bright
									fg = ui.RGB(255, 255, 255)
								} else if btn.Hovered() || btn.Pressed() {
									bg = lighten(ink.tint, 0.10)
								}
								btn.Background(btn.AnimateColor("bg", bg, design.Cross))
								pressPose(btn)
								btn.Label("第 " + itoa(b.Number) + " 册")
								if tk.Sketch {
									btn.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.12))
									skOutline(btn, 14, withAlpha(fg, 0.5), 1.4, skSeed("book"+itoa(b.Number)))
								}
								btn.Children(func() {
									text(c, "第"+itoa(b.Number)+"册 "+itoa(bs.Count)+"课",
										design.SizeMicro, 600, fg).MaxLines(1)
								})
								if btn.Clicked() {
									a.listenOfflineGoto = b.Number
									a.listenOfflineGotoImports = false
									a.listenOfflineFocus = b.Number
									a.listenOfflineFocusAt = time.Now()
									c.Invalidate()
								}
							}
							if importCount > 0 {
								ink := listenColors(tk, listenBookImports)
								focus := a.listenOfflineFocus == listenBookImports &&
									!a.listenOfflineFocusAt.IsZero() &&
									time.Since(a.listenOfflineFocusAt) < 900*time.Millisecond
								btn := tap(c).Key("offimportsgo").Height(26).PaddingX(8).
									Radius(13).Row().AlignItems(ui.Center).Justify(ui.Center).
									Shrink(0).Cursor(ui.CursorPointer)
								fg, bg := ink.text(tk), ink.tint
								if focus {
									bg = ink.bright
									fg = ui.RGB(255, 255, 255)
								} else if btn.Hovered() || btn.Pressed() {
									bg = lighten(ink.tint, 0.10)
								}
								btn.Background(btn.AnimateColor("bg", bg, design.Cross))
								pressPose(btn)
								btn.Label("导入文章")
								if tk.Sketch {
									btn.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.12))
									skOutline(btn, 14, withAlpha(fg, 0.5), 1.4, skSeed("imports"))
								}
								btn.Children(func() {
									text(c, "导入 "+itoa(importCount)+" 篇",
										design.SizeMicro, 600, fg).MaxLines(1)
								})
								if btn.Clicked() {
									a.listenOfflineGoto = 0
									a.listenOfflineGotoImports = true
									a.listenOfflineFocus = listenBookImports
									a.listenOfflineFocusAt = time.Now()
									c.Invalidate()
								}
							}
						})
					})
					// One bar: how the whole footprint divides between the
					// volumes and the imported articles, at a glance.
					bar := ui.Row(c).FillWidth().Height(8).Radius(4).
						ClipInset(0, 0, 0, 0, 4).Background(tk.Well)
					if tk.Sketch {
						bar = skBarTrack(bar, tk, 4, 8.3)
					}
					bar.Children(func() {
						if totalBytes <= 0 {
							return
						}
						for _, b := range listening.Books() {
							bs := sp.Books[b.Number]
							if bs == nil || bs.Bytes <= 0 {
								continue
							}
							ink := listenColors(tk, b.Number)
							seg := ui.Box(c).Height(8).
								WidthPercent(float32(bs.Bytes) / float32(totalBytes) * 100).
								Background(ink.bright)
							if tk.Sketch {
								seg = skBarFill(seg, tk, 4, 2.6+float32(b.Number)*1.3)
							}
						}
						if importBytes > 0 {
							ink := listenColors(tk, listenBookImports)
							seg := ui.Box(c).Height(8).
								WidthPercent(float32(importBytes) / float32(totalBytes) * 100).
								Background(ink.bright)
							if tk.Sketch {
								seg = skBarFill(seg, tk, 4, 3.4)
							}
						}
					})
				})
			})

			if importCount > 0 {
				a.listenOfflineImports(c, tk, imports, importBytes)
			}
			for _, b := range listening.Books() {
				a.listenOfflineBook(c, tk, b, sp.Books[b.Number])
			}
		})
	})
	a.listenOfflineTop = scroll.Bounds().Y
	if a.listenOfflineGoto != 0 || a.listenOfflineGotoImports {
		var abs float32
		ok := false
		if a.listenOfflineGotoImports {
			if a.listenOfflineImportsAbs > 0 {
				abs, ok = a.listenOfflineImportsAbs, true
			}
			a.listenOfflineGotoImports = false
		} else if y, found := a.listenOfflineBookAbs[a.listenOfflineGoto]; found && y > 0 {
			abs, ok = y, true
			a.listenOfflineGoto = 0
		} else {
			a.listenOfflineGoto = 0
		}
		if ok {
			contentY := a.listenOfflineScroll.Y + (abs - a.listenOfflineTop)
			a.listenOfflineScroll.ScrollTo(0, max(0, contentY-14), design.Settle)
			c.Invalidate()
		}
	}
	if a.listenOfflineScroll.Scrolling() {
		c.AnimationFrame()
	}
	if a.listenOfflineFocus != 0 && !a.listenOfflineFocusAt.IsZero() {
		if time.Since(a.listenOfflineFocusAt) < 900*time.Millisecond {
			c.AnimationFrame()
		} else {
			a.listenOfflineFocus = 0
			a.listenOfflineFocusAt = time.Time{}
		}
	}
}

// listenOfflineImports is the 导入文章 folder in the offline library: every
// imported article is a folder of its own, and this card lets the learner
// see how much room each takes, open it, or delete it after a second press.
func (a *App) listenOfflineImports(c *ui.Context, tk design.Palette, imports []listening.Imported, bytes int64) {
	ink := listenColors(tk, listenBookImports)
	box := card(c, tk).FillWidth().Padding(16).Gap(12)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			mini := ui.Box(c).Width(46).Height(46).Radius(11).Shrink(0).Center().
				Background(ink.tint)
			if tk.Sketch {
				mini = skFrameStrong(mini, tk, 10)
			}
			mini.Children(func() {
				ui.Icon(c, lucide.FileText()).FontSize(20).TextColor(ink.text(tk))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "导入文章", design.SizeBody, 600, tk.Text)
				text(c, itoa(len(imports))+" 篇 · "+listenBytes(bytes)+
					" · 每篇一个文件夹，放在离线目录的「导入文章」里", design.SizeCaption, 400, tk.Faint)
			})
		})
		show := len(imports)
		if !a.listenOfflineImportsAll && show > 8 {
			show = 8
		}
		ui.Column(c).FillWidth().Gap(1).Padding(5).Radius(10).Background(tk.Well).Children(func() {
			for i := 0; i < show; i++ {
				imp := imports[i]
				delKey := "off-imp:" + imp.ID
				armed := a.listenArmed(delKey)
				row := ui.Row(c).Key("offimp:" + imp.ID).FillWidth().Height(48).PaddingX(8).
					Radius(8).AlignItems(ui.Center).Gap(8)
				a.moreReveal(c, row, i, 8)
				if row.Hovered() {
					row.Background(withAlpha(tk.Ink, 0.05))
				}
				row.Children(func() {
					ui.Box(c).Width(38).Height(28).Radius(8).Center().Shrink(0).
						Background(ink.tint).Children(func() {
						text(c, itoa(len(imp.Sentences))+" 句", 10, 650, ink.text(tk))
					})
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, imp.Title, design.SizeCallout, 500, tk.Text).
							MaxLines(1).Ellipsis("…")
						meta := imp.CreatedAt.Local().Format("2006-01-02")
						if len(imp.Chinese) > 0 {
							meta += " · 已翻译"
						}
						meta += " · " + listenBytes(listening.ImportSize(imp.ID))
						text(c, meta, design.SizeMicro, 400, tk.Faint)
					})
					play := ui.ButtonBase(c).Key("offimp-play:" + imp.ID).Width(58).Height(26).
						Radius(7).Row().AlignItems(ui.Center).Justify(ui.Center).Gap(5).
						Shrink(0).Cursor(ui.CursorPointer)
					play.Label("学习 " + imp.Title)
					pbg := ui.Transparent
					if play.Hovered() || play.Pressed() {
						pbg = ink.tint
					}
					play.Background(play.AnimateColor("bg", pbg, design.Cross))
					pressPose(play)
					play.Children(func() {
						ui.Icon(c, lucide.Play()).FontSize(10).TextColor(ink.text(tk))
						text(c, "学习", design.SizeMicro, 600, ink.text(tk))
					})
					smallTip(c, tk, play, "打开这篇文章，开始学习")
					if play.Clicked() {
						a.listenArmKey = ""
						for j, it := range a.listenImports {
							if it.ID == imp.ID {
								a.listenOpen(listenBookImports, j)
								break
							}
						}
					}
					del := tap(c).Key("offimp-del:"+imp.ID).Size(22, 22).Radius(11).Center().
						Cursor(ui.CursorPointer)
					fg, dbg := tk.Faint, ui.Transparent
					if armed {
						fg, dbg = ui.RGB(255, 255, 255), tk.Error
					} else if del.Hovered() {
						fg, dbg = tk.Muted, tk.Well
					}
					del.Background(del.AnimateColor("bg", dbg, design.Cross))
					if armed {
						del.Translate(a.listenShake(), 0)
					}
					del.Label("删除")
					smallTip(c, tk, del, "再点一次删除这篇文章及其文件")
					del.Children(func() {
						ui.Icon(c, lucide.Trash2()).FontSize(11).TextColor(fg)
					})
					if del.Clicked() {
						if armed {
							a.listenArmKey = ""
							_ = listening.DeleteImport(imp.ID)
							if a.listenBook == listenBookImports && a.listenLesson >= len(a.listenImports) {
								a.listenLesson = max(0, len(a.listenImports)-1)
							}
							a.refreshImports()
							a.listenRefreshSpace()
							c.Invalidate()
						} else {
							a.listenArmKey = delKey
							a.listenArmAt = time.Now()
						}
					}
				})
			}
			if rest := len(imports) - show; rest > 0 {
				more := tap(c).Key("offimp-more").FillWidth().Height(34).Radius(8).
					Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).
					Cursor(ui.CursorPointer)
				mbg := ui.Transparent
				if more.Hovered() || more.Pressed() {
					mbg = withAlpha(tk.Ink, 0.04)
				}
				more.Background(more.AnimateColor("bg", mbg, design.Cross))
				more.Label("加载剩余 " + itoa(rest) + " 条")
				more.Children(func() {
					ui.Icon(c, lucide.ChevronDown()).FontSize(11).TextColor(ink.text(tk))
					text(c, "加载剩余 "+itoa(rest)+" 条", design.SizeCaption, 600, ink.text(tk))
				})
				if more.Clicked() {
					a.listenOfflineImportsAll = true
					a.moreAt = time.Now()
					c.Invalidate()
				}
			}
		})
	})
	a.listenOfflineImportsAbs = box.Bounds().Y
}

// listenOfflineBook is one volume in the library: how much of it is here,
// the way to fill the rest, the way to empty it, and the lessons themselves.
func (a *App) listenOfflineBook(c *ui.Context, tk design.Palette, b listening.Book, bs *listenSpaceBook) {
	if bs == nil {
		bs = &listenSpaceBook{Have: make([]bool, len(b.Lessons))}
	}
	ink := listenColors(tk, b.Number)
	delBook := !a.listenDel.RowAt.IsZero() && a.listenDel.Book == b.Number && a.listenDel.Lesson < 0
	k := float32(1)
	if delBook {
		k = 1 - a.listenDelProgress()
	}
	box := card(c, tk).FillWidth().Padding(16).Gap(12)
	box.Opacity(k).Translate(0, 10*(1-k)).Scale(1-0.015*(1-k), 1-0.015*(1-k))
	if a.listenOfflineFocus == b.Number && !a.listenOfflineFocusAt.IsZero() {
		age := time.Since(a.listenOfflineFocusAt)
		if age < 900*time.Millisecond {
			t := float32(age) / float32(900*time.Millisecond)
			pulse := 1 - t
			box.Scale(1+0.008*pulse, 1+0.008*pulse)
		}
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			mini := ui.Box(c).Width(46).Height(58).Radius(10).Shrink(0).Center().
				Gradient(lighten(ink.deep, 0.10), darken(ink.deep, 0.16), 150)
			if tk.Sketch {
				mini = skFrameStrong(mini, tk, 10)
			}
			mini.Children(func() { text(c, itoa(b.Number), 20, 700, ui.RGB(255, 255, 255)) })
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "第 "+itoa(b.Number)+" 册 · "+b.Title, design.SizeBody, 600, tk.Text)
				sub := itoa(bs.Count) + " / " + itoa(len(b.Lessons)) + " 课"
				if bs.Bytes > 0 {
					sub += " · " + listenBytes(bs.Bytes)
				}
				text(c, sub, design.SizeCaption, 400, tk.Faint)
			})
			if bs.Count < len(b.Lessons) {
				switch {
				case int(a.listenDlBook.Load()) == b.Number:
					a.listenDownloadButton(c, tk, b)
				case a.listenDlBook.Load() != 0:
					chip(c, tk, "另有下载进行中", nil, tk.Faint, tk.Well)
				default:
					label := "下载整册"
					if bs.Count > 0 {
						label = "下载其余"
					}
					tb, clicked := tagButton(c, tk, "nce-dl:"+itoa(b.Number), label, lucide.CloudDownload())
					smallTip(c, tk, tb, "把整册音频和中英字幕存到本地")
					if clicked {
						a.listenDownloadBook(b)
					}
				}
			}
			if bs.Count > 0 {
				a.listenDeleteButton(c, tk, "book:"+itoa(b.Number), b.Number, -1, 28)
			}
		})
		if bs.Count > 0 {
			downloaded := make([]int, 0, bs.Count)
			for i := range b.Lessons {
				if bs.Have[i] {
					downloaded = append(downloaded, i)
				}
			}
			const perPage = 8
			shown := len(downloaded)
			if !a.listenExpanded[b.Number] && shown > perPage {
				shown = perPage
			}
			ui.Column(c).FillWidth().Gap(1).Padding(5).Radius(10).Background(tk.Well).Children(func() {
				// The header row is drawn, not measured: the columns are the
				// same widths as the rows, so every lesson's size and the two
				// controls line up down the list.
				ui.Row(c).FillWidth().Height(22).PaddingX(8).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Box(c).Width(54).Shrink(0).Children(func() {
						text(c, "课次", 10, 600, tk.Faint)
					})
					text(c, "标题", 10, 600, tk.Faint)
					ui.Spacer(c).Grow(1)
					text(c, "大小", 10, 600, tk.Faint).Width(52).Shrink(0).TextAlign(ui.End)
					ui.Box(c).Width(58).Shrink(0)
					ui.Box(c).Width(22).Shrink(0)
				})
				for ord, i := range downloaded[:shown] {
					i := i
					l := b.Lessons[i]
					del := !a.listenDel.RowAt.IsZero() && a.listenDel.Book == b.Number &&
						a.listenDel.Lesson == i
					// A row leaves the way a card does in 管理: it tips, lifts
					// and fades, and its height goes with it so the volume
					// closes up underneath rather than jumping.
					t := float32(0)
					if del {
						t = a.listenDelProgress()
					}
					e := t * t
					// The thirteenth lesson onwards arrives as a short
					// cascade: each row starts at nothing and grows into the
					// list, so the card gains height instead of snapping.
					grow := float32(1)
					if a.listenRevealBook == b.Number && !a.listenRevealAt.IsZero() &&
						ord >= a.listenRevealFrom {
						age := time.Since(a.listenRevealAt)
						delay := time.Duration(min(ord-a.listenRevealFrom, 10)) * 12 * time.Millisecond
						gt := float32(age-delay) / float32(280*time.Millisecond)
						gt = min(1, max(0, gt))
						grow = 1 - (1-gt)*(1-gt)
					}
					k := grow * (1 - e)
					hover := false
					row := ui.Row(c).Key("off:" + itoa(b.Number) + ":" + itoa(i)).
						FillWidth().Height(38 * k).PaddingX(8).Radius(8).
						AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
					if k < 0.999 {
						row.ClipInset(0, 0, 0, 0, 8)
					}
					if row.Hovered() && k > 0.99 {
						hover = true
					}
					if hover {
						row.Background(row.AnimateColor("bg", withAlpha(tk.Ink, 0.05), design.Cross))
					}
					row.Opacity(k).Translate(0, -4*(1-grow)-5*e)
					if e > 0 {
						row.Rotate(-1.2*e).Scale(1-0.02*e, 1)
					}
					row.Children(func() {
						ui.Box(c).Width(54).Shrink(0).Children(func() {
							text(c, l.DisplayNumber(), 10, 600, tk.Muted)
						})
						text(c, l.Title, design.SizeCallout, 500, tk.Text).Shrink(1).
							MaxLines(1).Ellipsis("…")
						ui.Spacer(c).Grow(1)
						text(c, listenBytes(l.Bytes), design.SizeMicro, 400, tk.Faint).
							Width(52).Shrink(0).TextAlign(ui.End)
						learn := ui.ButtonBase(c).Key("learn:" + itoa(b.Number) + ":" + itoa(i)).
							Width(58).Height(24).Radius(7).Row().AlignItems(ui.Center).
							Justify(ui.Center).Gap(5).Shrink(0).Cursor(ui.CursorPointer)
						learn.Label("学习 " + l.DisplayNumber())
						lbg := ui.Transparent
						if learn.Hovered() || learn.Pressed() {
							lbg = ink.tint
						}
						learn.Background(learn.AnimateColor("bg", lbg, design.Cross))
						pressPose(learn)
						learn.Children(func() {
							ui.Icon(c, lucide.Play()).FontSize(10).TextColor(ink.text(tk))
							text(c, "学习", design.SizeMicro, 600, ink.text(tk))
						})
						smallTip(c, tk, learn, "打开这一课，开始学习")
						if learn.Clicked() {
							a.listenOpen(b.Number, i)
						}
						a.listenDeleteButton(c, tk, "lesson:"+itoa(b.Number)+":"+itoa(i), b.Number, i, 22)
					})
				}
				if rest := len(downloaded) - shown; rest > 0 {
					more := tap(c).Key("more:" + itoa(b.Number)).FillWidth().Height(34).Radius(8).
						Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).
						Cursor(ui.CursorPointer)
					mbg := ui.Transparent
					if more.Hovered() || more.Pressed() {
						mbg = withAlpha(tk.Ink, 0.04)
					}
					more.Background(more.AnimateColor("bg", mbg, design.Cross))
					more.Label("加载剩余 " + itoa(rest) + " 条")
					more.Children(func() {
						ui.Icon(c, lucide.ChevronDown()).FontSize(11).TextColor(ink.text(tk))
						text(c, "加载剩余 "+itoa(rest)+" 条", design.SizeCaption, 600, ink.text(tk))
					})
					if more.Clicked() {
						if a.listenExpanded == nil {
							a.listenExpanded = map[int]bool{}
						}
						a.listenExpanded[b.Number] = true
						a.listenRevealBook = b.Number
						a.listenRevealFrom = shown
						a.listenRevealAt = time.Now()
					}
				}
			})
		}
	})
	if a.listenOfflineBookAbs == nil {
		a.listenOfflineBookAbs = map[int]float32{}
	}
	a.listenOfflineBookAbs[b.Number] = box.Bounds().Y
}

// The delete gesture: one press arms a button (red, shaking), a second
// press within three seconds removes. No sheet — the second press is the
// confirmation, and it happens where the finger already is.

const listenArmWindow = 2600 * time.Millisecond

// listenShatter is how long a removed lesson takes to come apart. It is the
// same span 管理 gives a removed book, so deletion reads the same wherever it
// happens.
const listenShatter = 380 * time.Millisecond

// listenDelProgress is how far the fade of a row has gone, 0 to 1.
func (a *App) listenDelProgress() float32 {
	if a.listenDel.RowAt.IsZero() {
		return 0
	}
	f := float32(time.Since(a.listenDel.RowAt)) / float32(listenShatter)
	return min(1, max(0, f))
}

// listenArmed reports whether a delete button is in its second-press state.
func (a *App) listenArmed(key string) bool {
	return a.listenArmKey == key && time.Since(a.listenArmAt) < listenArmWindow
}

// listenShake is the sideways offset of an armed button: a quickly decaying
// shake that says "press me again" without moving the row it lives in.
func (a *App) listenShake() float32 {
	if a.listenArmKey == "" {
		return 0
	}
	t := time.Since(a.listenArmAt)
	if t > 380*time.Millisecond {
		return 0
	}
	f := float32(t) / float32(380*time.Millisecond)
	return float32(math.Sin(float64(t)/float64(16*time.Millisecond))) * 3 * (1 - f)
}

// listenDeleteButton is the one trash control, used for a lesson and for a
// whole volume. It arms on the first press and deletes on the second.
func (a *App) listenDeleteButton(c *ui.Context, tk design.Palette, key string, book, lesson int, size float32) {
	armed := a.listenArmed(key)
	btn := tap(c).Key("del:"+key).Size(size, size).Radius(size / 2).Center().
		Cursor(ui.CursorPointer)
	fg := tk.Faint
	bg := ui.Transparent
	if armed {
		fg, bg = ui.RGB(255, 255, 255), tk.Error
	} else if btn.Hovered() {
		fg, bg = tk.Muted, tk.Well
	}
	btn.Background(btn.AnimateColor("bg", bg, design.Cross))
	if armed {
		btn.Translate(a.listenShake(), 0)
	}
	btn.Label("删除")
	smallTip(c, tk, btn, "点击删除")
	btn.Children(func() {
		ui.Icon(c, lucide.Trash2()).FontSize(size * 0.46).TextColor(fg)
	})
	if btn.Clicked() {
		if armed {
			a.listenArmKey = ""
			a.listenStartDelete(book, lesson)
		} else {
			a.listenArmKey = key
			a.listenArmAt = time.Now()
		}
	}
}

// listenStartDelete begins the row's fade. The files go when it is done.
func (a *App) listenStartDelete(book, lesson int) {
	a.listenDel = listenDelete{Book: book, Lesson: lesson, RowAt: time.Now()}
}

// listenDeletePoll runs the arm's cool-off and the fade; the removal happens
// at the end of the fade.
func (a *App) listenDeletePoll(c *ui.Context) {
	if a.listenArmKey != "" {
		age := time.Since(a.listenArmAt)
		switch {
		case age >= listenArmWindow:
			a.listenArmKey = ""
			c.Invalidate()
		case age < 420*time.Millisecond:
			c.After(16 * time.Millisecond)
		default:
			c.After(200 * time.Millisecond)
		}
	}
	if !a.listenDel.RowAt.IsZero() {
		if time.Since(a.listenDel.RowAt) < listenShatter {
			c.After(16 * time.Millisecond)
			return
		}
		a.listenDeleteNow()
		a.listenDel = listenDelete{}
		c.Invalidate()
	}
}

// listenDeleteNow removes the confirmed files. Already-kept lessons of a
// volume stay; deleting a volume means every lesson in it.
func (a *App) listenDeleteNow() {
	b, ok := listening.BookByNumber(a.listenDel.Book)
	if !ok {
		return
	}
	if a.listenDel.Lesson >= 0 && a.listenDel.Lesson < len(b.Lessons) {
		l := b.Lessons[a.listenDel.Lesson]
		_ = listening.Remove(l.MP3)
		_ = listening.Remove(l.LRC)
	} else {
		for _, l := range b.Lessons {
			_ = listening.Remove(l.MP3)
			_ = listening.Remove(l.LRC)
		}
	}
	a.listenRefreshSpace()
}

// listenBytes writes a disk size the way Finder does.
func listenBytes(n int64) string {
	if n <= 0 {
		return "0 MB"
	}
	if n < 1<<20 {
		return itoa(int((n+1023)/1024)) + " KB"
	}
	mb := float64(n) / (1 << 20)
	if mb >= 1024 {
		gb := mb / 1024
		return itoa(int(gb*10+0.5)/10) + "." + itoa(int(gb*10+0.5)%10) + " GB"
	}
	return itoa(int(mb*10+0.5)/10) + "." + itoa(int(mb*10+0.5)%10) + " MB"
}

func sizeText(n int64) string {
	if n <= 0 {
		return ""
	}
	mb := float64(n) / (1024 * 1024)
	if mb < 1 {
		return itoa(int(float64(n)/1024)) + " KB"
	}
	return itoa(int(mb*10+0.5)/10) + "." + itoa(int(mb*10+0.5)%10) + " MB"
}

// lighten and darken mix a colour towards white or black, for the top and
// bottom of a cover.
func lighten(c ui.Color, f float32) ui.Color {
	return ui.RGBA(
		uint8(float32(c.R)+(255-float32(c.R))*f),
		uint8(float32(c.G)+(255-float32(c.G))*f),
		uint8(float32(c.B)+(255-float32(c.B))*f),
		float32(c.A)/255,
	)
}

func darken(c ui.Color, f float32) ui.Color {
	return ui.RGBA(
		uint8(float32(c.R)*(1-f)),
		uint8(float32(c.G)*(1-f)),
		uint8(float32(c.B)*(1-f)),
		float32(c.A)/255,
	)
}

// debugListenPlay fills the player with a lesson of sample lines, for the
// screenshot harness: the real one would have to fetch audio first.
func (a *App) debugListenPlay() {
	a.listenView = 2
	a.listenBook = 1
	a.listenLesson = 0
	a.listenLoading = false
	a.listenErr = ""
	a.listenDuration = 92 * time.Second
	a.listenPos = 17 * time.Second
	a.listenLines = []listening.Line{
		{At: 0, Text: "Lesson 1", Chinese: "第1课"},
		{At: 2 * time.Second, Text: "Excuse me!", Chinese: "打扰一下！"},
		{At: 5 * time.Second, Text: "Listen to the tape then answer this question.", Chinese: "听录音，然后回答这个问题。"},
		{At: 10 * time.Second, Text: "Whose handbag is it?", Chinese: "这是谁的手提包？"},
		{At: 15 * time.Second, Text: "Excuse me!", Chinese: "打扰一下！"},
		{At: 17 * time.Second, Text: "Yes?", Chinese: "怎么了？"},
		{At: 19 * time.Second, Text: "Is this your handbag?", Chinese: "这是你的手提包吗？"},
		{At: 23 * time.Second, Text: "Pardon?", Chinese: "抱歉？"},
		{At: 25 * time.Second, Text: "Is this your handbag?", Chinese: "这是你的手提包吗？"},
		{At: 29 * time.Second, Text: "Yes it is.", Chinese: "是的，是我的。"},
		{At: 32 * time.Second, Text: "Thank you very much.", Chinese: "非常感谢。"},
	}
	a.listenFollowLine = 5
	a.listenScrollLine = -1
}
