package views

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/listening"
	"lilt/internal/speecher"
)

// 听力's two extra shelves — articles the learner pasted in and the online
// listening library — live in the same player as the four NCE volumes. They
// take virtual book numbers 5 and 6 so the player, the subtitle engine and
// the record all speak one language.

const (
	listenBookImports = 5
	listenBookOnline  = 6
)

// listenInfo is what the player and every list say about one entry: its
// title, the quiet line above it, and the short mark at its left.
type listenInfo struct {
	book, idx int
	title     string
	sub       string
	display   string
}

func listenInfoIcon(book int) *ui.SVG {
	switch book {
	case listenBookImports:
		return lucide.FileText()
	case listenBookOnline:
		return lucide.Headphones()
	}
	return iconListen
}

// ensureImports reads the learner's imported articles from disk once.
func (a *App) ensureImports() {
	if a.listenImportsReady {
		return
	}
	a.refreshImports()
}

// refreshImports reads the folder again after an import or a translation.
func (a *App) refreshImports() {
	a.listenImports = listening.Imports()
	a.listenImportsReady = true
}

// ensureOnline fetches the online listening catalogue once, off the frame.
func (a *App) ensureOnline() {
	if a.listenOnlineLoaded || a.listenOnlineLoading {
		return
	}
	a.listenOnlineLoading = true
	a.listenOnlineErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		list, err := speecher.ListeningCatalog(ctx)
		a.listenOnlineCh <- listenOnlineResult{list: list, err: err}
	}()
}

// pollListenExtras takes the catalogue when it arrives and keeps the page
// repainting while it is on its way.
func (a *App) pollListenExtras(c *ui.Context) {
	select {
	case r := <-a.listenOnlineCh:
		a.listenOnlineLoading = false
		if r.err != nil {
			a.listenOnlineErr = speecherError(r.err)
			return
		}
		a.listenOnline = r.list
		a.listenOnlineLoaded = true
		a.listenOnlineErr = ""
	default:
	}
	if a.listenOnlineLoading {
		c.After(90 * time.Millisecond)
	}
}

func speecherError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "连接超时了，检查网络后再试一次。"
	}
	s := err.Error()
	if strings.Contains(s, "403") {
		return "speecher.org 暂时没有回答，稍后再试一次。"
	}
	return s
}

// listenCount is how many entries a book holds.
func (a *App) listenCount(book int) int {
	switch book {
	case listenBookImports:
		a.ensureImports()
		return len(a.listenImports)
	case listenBookOnline:
		return len(a.listenOnline)
	}
	if b, ok := listening.BookByNumber(book); ok {
		return len(b.Lessons)
	}
	return 0
}

// listenInfo describes one entry of any book the player can open.
func (a *App) listenInfo(book, idx int) (listenInfo, bool) {
	switch book {
	case listenBookImports:
		a.ensureImports()
		if idx < 0 || idx >= len(a.listenImports) {
			return listenInfo{}, false
		}
		it := a.listenImports[idx]
		return listenInfo{
			book: book, idx: idx, title: it.Title, sub: "导入文章 · 自动朗读",
			display: fmt.Sprintf("%02d", idx+1),
		}, true
	case listenBookOnline:
		if idx < 0 || idx >= len(a.listenOnline) {
			return listenInfo{}, false
		}
		l := a.listenOnline[idx]
		lvl := strings.ToUpper(l.Level)
		return listenInfo{
			book: book, idx: idx, title: l.Title, sub: "在线精听 · " + lvl,
			display: lvl,
		}, true
	}
	b, ok := listening.BookByNumber(book)
	if !ok || idx < 0 || idx >= len(b.Lessons) {
		return listenInfo{}, false
	}
	l := b.Lessons[idx]
	return listenInfo{
		book: book, idx: idx, title: l.Title,
		sub: "第 " + itoa(b.Number) + " 册 · " + b.Title, display: l.DisplayNumber(),
	}, true
}

// listenListName is the title over the lesson picker for a book.
func (a *App) listenListName(book int) (string, string) {
	switch book {
	case listenBookImports:
		return "导入文章 · 全部文章", ""
	case listenBookOnline:
		return "在线精听 · 全部文章", ""
	}
	if b, ok := listening.BookByNumber(book); ok {
		return "第 " + itoa(b.Number) + " 册 · 全部课次", ""
	}
	return "全部文章", ""
}

// listenOpenExtra moves to the page listing a virtual book's entries.
func (a *App) listenOpenExtra(book int) {
	a.listenMenu = listenMenuNone
	a.listenBook = book
	a.listenView = 1
	a.listenDir = 1
	if book == listenBookImports {
		a.refreshImports()
		a.listenBookScroll.Y = 0
	} else {
		a.ensureOnline()
		a.listenOnlineScroll.Y = 0
		a.listenOnlineLimit = 80
	}
}

// listenExtrasShelf is the pair of cards under the four NCE volumes: the
// way into imported articles and the online listening library. They keep
// the shelf's row rhythm rather than introducing a new one.
func (a *App) listenExtrasShelf(c *ui.Context, tk design.Palette) {
	a.ensureImports()
	a.ensureOnline()
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			text(c, "更多精听", design.SizeHeadline, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			text(c, "导入自己的文章 · 在线分级听力", design.SizeCaption, 400, tk.Faint)
		})
		ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Start).Children(func() {
			importNote := "粘贴英文文章 · 自动分句、翻译并朗读"
			if n := len(a.listenImports); n > 0 {
				importNote = itoa(n) + " 篇文章 · 自动分句、翻译并朗读"
			}
			a.listenExtraCard(c, tk, "listen-imports", listenBookImports,
				"导入文章", importNote, lucide.FileText(), "自己导入")
			onlineNote := "300 篇分级听力 · 附理解题与原文"
			if n := len(a.listenOnline); n > 0 {
				onlineNote = itoa(n) + " 篇分级听力 · 附理解题与原文"
			} else if a.listenOnlineLoading {
				onlineNote = "正在获取在线目录…"
			}
			a.listenExtraCard(c, tk, "listen-online", listenBookOnline,
				"在线精听", onlineNote, lucide.Headphones(), "A1–C1")
		})
	})
}

func (a *App) listenExtraCard(c *ui.Context, tk design.Palette, key string, book int,
	title, note string, icon *ui.SVG, tag string) {
	ink := listenColors(tk, book)
	btn := ui.ButtonBase(c).Key(key).Grow(1).Basis(0).Padding(0).Radius(16).
		Cursor(ui.CursorPointer)
	btn.Label(title)
	pressPose(btn)
	lift := float32(0)
	if btn.Hovered() {
		lift = -3
	}
	btn.Children(func() {
		body := card(c, tk).FillWidth().Padding(16).Row().AlignItems(ui.Center).Gap(14)
		body.Translate(0, body.AnimateTo("lift", lift, design.Snap))
		body.Children(func() {
			ui.Box(c).Size(46, 46).Radius(13).Center().Shrink(0).Background(ink.tint).
				Children(func() {
					ui.Icon(c, icon).FontSize(22).TextColor(ink.text(tk))
				})
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					text(c, title, design.SizeBody, 650, tk.Text)
					pill(c, tk, tag, nil, ink.text(tk), ink.tint)
				})
				text(c, note, design.SizeMicro, 400, tk.Faint).
					MaxLines(1).Ellipsis("…")
			})
			ui.Icon(c, lucide.ChevronRight()).FontSize(16).TextColor(tk.Faint)
		})
	})
	if btn.Clicked() {
		a.listenOpenExtra(book)
		c.Invalidate()
	}
}

// ---- 导入文章 page ---------------------------------------------------------

func (a *App) listenImportPage(c *ui.Context, tk design.Palette) {
	a.ensureImports()
	ink := listenColors(tk, listenBookImports)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenBookScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(12).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
				ui.Box(c).Size(54, 54).Radius(15).Center().Shrink(0).Background(ink.tint).
					Children(func() {
						ui.Icon(c, lucide.FileText()).FontSize(26).TextColor(ink.text(tk))
					})
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					text(c, "导入文章", design.SizeTitle, 700, tk.Text)
					text(c, "粘贴英文文章，自动切成句子、生成中文翻译，并用 speecher 的语音朗读。",
						design.SizeCallout, 400, tk.Muted)
				})
				btn, clicked := primary(c, tk, "导入文章", true)
				_ = btn
				if clicked {
					a.openImportSheet(c)
				}
			})

			if len(a.listenImports) == 0 {
				box := card(c, tk).FillWidth().Padding(28).Center().Gap(10)
				box.Children(func() {
					ui.Box(c).Size(52, 52).Radius(15).Center().Background(ink.tint).
						Children(func() {
							ui.Icon(c, lucide.ClipboardPaste()).FontSize(24).
								TextColor(ink.text(tk))
						})
					text(c, "还没有导入的文章", design.SizeHeadline, 600, tk.Text)
					text(c, "找一段英文粘贴进来，Lilt 会切成句子并准备中文翻译和朗读语音。",
						design.SizeCaption, 400, tk.Faint)
					btn, clicked := primary(c, tk, "导入第一篇", true)
					_ = btn
					if clicked {
						a.openImportSheet(c)
					}
				})
			} else {
				ui.Row(c).FillWidth().AlignItems(ui.Center).PaddingX(2).Children(func() {
					text(c, "全部文章", design.SizeHeadline, 600, tk.Text)
					ui.Spacer(c).Grow(1)
					text(c, itoa(len(a.listenImports))+" 篇 · 保存在本地", design.SizeCaption, 400, tk.Faint)
				})
				list := card(c, tk).FillWidth().Padding(6).Gap(1)
				list.Children(func() {
					for i, it := range a.listenImports {
						it := it
						i := i
						row := ui.Row(c).Key("imp-row:" + it.ID).FillWidth().AlignItems(ui.Center).Gap(4)
						playBtn := ui.ButtonBase(c).Key("imp:" + it.ID).Grow(1).Basis(0).Height(58).
							PaddingX(10).Radius(9).Row().AlignItems(ui.Center).Gap(12).
							Cursor(ui.CursorPointer)
						playBtn.Label(it.Title)
						bg := ui.Transparent
						if playBtn.Hovered() {
							bg = tk.Well
						}
						playBtn.Background(playBtn.AnimateColor("bg", bg, design.Cross))
						pressPose(playBtn)
						playBtn.Children(func() {
							ui.Box(c).Size(34, 34).Radius(10).Center().Shrink(0).
								Background(ink.tint).Children(func() {
								ui.Icon(c, lucide.Play()).FontSize(14).TextColor(ink.text(tk))
							})
							ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
								text(c, it.Title, design.SizeCallout, 600, tk.Text).
									MaxLines(1).Ellipsis("…")
								meta := itoa(len(it.Sentences)) + " 句"
								if !it.CreatedAt.IsZero() {
									meta += " · " + it.CreatedAt.Format("1月2日")
								}
								text(c, meta, design.SizeMicro, 400, tk.Faint)
							})
							ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
						})
						if playBtn.Clicked() {
							a.listenOpen(listenBookImports, i)
						}
						row.Children(func() {
							armed := a.listenImportArm == it.ID &&
								time.Since(a.listenImportArmAt) < 2500*time.Millisecond
							del, clicked := iconButton(c, tk, lucide.Trash2(), 14, 34,
								pick(tk.Muted, tk.Error, armed))
							if armed {
								del.Background(tk.ErrorTint)
							}
							smallTip(c, tk, del, pickTernary("删除文章", "再点一次删除", armed))
							if clicked {
								if armed {
									_ = listening.DeleteImport(it.ID)
									a.listenImportArm = ""
									a.refreshImports()
									a.noteNow("已删除这篇文章")
								} else {
									a.listenImportArm = it.ID
									a.listenImportArmAt = time.Now()
								}
								c.Invalidate()
							}
						})
					}
				})
			}

			ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
				text(c, "朗读语音与中文翻译由 speecher.org 提供，首次打开一篇文章时会合成并保存到本地。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "播放器与四册课程一致：可点句、跟读、单句循环，并支持语速与字幕模式。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
}

// openImportSheet raises the editor for a new imported article.
func (a *App) openImportSheet(c *ui.Context) {
	a.listenImportOpen = true
	a.listenImportAt = time.Now()
	a.listenImportTitle = ""
	a.listenImportBody = ""
	a.listenImportErr = ""
	a.listenImportFocus = true
	c.Invalidate()
}

func (a *App) closeImportSheet() {
	a.listenImportOpen = false
	a.listenImportErr = ""
	a.listenImportFocus = false
}

// listenImportSheet is the small editor over the page: a title, the body to
// paste, and one button that cuts it into sentences and opens it.
func (a *App) listenImportSheet(c *ui.Context, tk design.Palette) {
	if !a.listenImportOpen {
		return
	}
	if c.KeyDown(ui.KeyEscape) {
		a.closeImportSheet()
		return
	}
	winW, winH := c.Size()
	w := min(float32(600), winW-32)
	h := min(float32(620), winH-48)
	x := (winW - w) / 2
	y := (winH - h) / 2
	k := windowIn(a.listenImportAt, time.Time{}, false)
	ink := listenColors(tk, listenBookImports)

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.OnClick(func() { a.closeImportSheet() })
	})
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Padding(22).Gap(14).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(36, 36).Radius(10).Center().Background(ink.tint).
						Children(func() {
							ui.Icon(c, lucide.FilePlus()).FontSize(18).
								TextColor(ink.text(tk))
						})
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, "导入文章", design.SizeHeadline, 700, tk.Text)
						text(c, "粘贴英文，自动分句并生成中文翻译与朗读语音", design.SizeMicro, 400, tk.Faint)
					})
					if _, clicked := iconButton(c, tk, lucide.X(), 15, 30, tk.Muted); clicked {
						a.closeImportSheet()
						return
					}
				})

				// Title
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					text(c, "标题", design.SizeMicro, 600, tk.Faint)
					field := ui.Row(c).FillWidth().Height(38).PaddingX(12).AlignItems(ui.Center).
						Radius(10).Background(tk.Well).Border(1, tk.Border).Cursor(ui.CursorText)
					field.OnClick(func() {})
					var inp ui.Element
					field.Children(func() {
						inp = ui.TextInputBase(c, &a.listenImportTitle).Grow(1).MinWidth(48).
							FontSize(14).PaddingX(0).PaddingY(0).Label("文章标题")
						inp.Placeholder("不填就用第一句作标题")
						if tk.Sketch {
							field = skField(field, tk, 10)
						} else if inp.Focused() {
							field.BorderColor(tk.Accent)
						}
					})
					if field.Clicked() {
						inp.Focus()
					}
				})

				// Body
				ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(5).Children(func() {
					text(c, "英文正文", design.SizeMicro, 600, tk.Faint)
					area := ui.TextArea(c, &a.listenImportBody).FillWidth().Grow(1).Basis(0).
						MinHeight(180).FontSize(14).LineHeight(1.46).Padding(12).
						Radius(12).Background(tk.Well).Border(1, tk.Border).Label("英文正文")
					area.Placeholder("粘贴一段英文文章，例如：\n\nLast summer I visited a small town by the sea…")
					if tk.Sketch {
						area = skField(area, tk, 12)
					}
					if a.listenImportFocus {
						area.Focus()
						a.listenImportFocus = false
					}
				})

				if a.listenImportErr != "" {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(13).TextColor(tk.Error)
						text(c, a.listenImportErr, design.SizeCaption, 500, tk.Error)
					})
				}

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					text(c, "只支持英文文章 · 语音来自 speecher.org", design.SizeMicro, 400, tk.Faint)
					ui.Spacer(c).Grow(1)
					cancel, clicked := tagButton(c, tk, "import-cancel", "取消", nil)
					_ = cancel
					if clicked {
						a.closeImportSheet()
						return
					}
					ok := strings.TrimSpace(a.listenImportBody) != ""
					btn, submitted := primary(c, tk, "生成朗读并打开", ok)
					_ = btn
					if submitted && ok {
						it, err := listening.AddImport(a.listenImportTitle, a.listenImportBody)
						if err != nil {
							a.listenImportErr = err.Error()
							return
						}
						a.refreshImports()
						a.closeImportSheet()
						a.noteNow("已导入《" + it.Title + "》")
						// Newest first: the new article is row zero.
						a.listenOpen(listenBookImports, 0)
					}
				})
			})
		})
	})
}

// ---- 在线精听 catalogue ----------------------------------------------------

var listenLevels = []string{"", "a1", "a2", "b1", "b2", "c1"}
var listenLevelNames = []string{"全部", "A1", "A2", "B1", "B2", "C1"}

func (a *App) listenOnlinePage(c *ui.Context, tk design.Palette) {
	if !a.listenOnlineLoaded && !a.listenOnlineLoading && a.listenOnlineErr == "" {
		a.ensureOnline()
	}
	ink := listenColors(tk, listenBookOnline)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenOnlineScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(12).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
				ui.Box(c).Size(54, 54).Radius(15).Center().Shrink(0).Background(ink.tint).
					Children(func() {
						ui.Icon(c, lucide.Headphones()).FontSize(26).TextColor(ink.text(tk))
					})
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					text(c, "在线精听", design.SizeTitle, 700, tk.Text)
					text(c, "speecher 英文听力 · A1 到 C1 · 每篇附理解题与原文",
						design.SizeCallout, 400, tk.Muted)
				})
				if a.listenOnlineLoaded {
					pill(c, tk, itoa(len(a.listenOnline))+" 篇", nil, ink.text(tk), ink.tint)
				}
			})

			// Level filter chips
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				for i, lv := range listenLevels {
					i, lv := i, lv
					on := a.listenOnlineLevel == lv
					b := tap(c).Key("onlvl:" + itoa(i)).Height(30).PaddingX(12).Radius(9).
						Center().Cursor(ui.CursorPointer)
					if on {
						b.Background(tk.Accent)
					} else {
						b.Background(tk.Well)
						if b.Hovered() {
							b.Background(hoverWash(tk))
						}
					}
					b.Label(listenLevelNames[i])
					pressPose(b)
					b.Children(func() {
						fg := tk.Muted
						if on {
							fg = tk.AccentText
						}
						text(c, listenLevelNames[i], design.SizeCaption, 600, fg)
					})
					if b.Clicked() {
						a.listenOnlineLevel = lv
						a.listenOnlineLimit = 80
						a.listenOnlineScroll.Y = 0
						c.Invalidate()
					}
				}
				ui.Spacer(c).Grow(1)
				if a.listenOnlineLoaded {
					n := 0
					for _, l := range a.listenOnline {
						if a.listenOnlineLevel == "" || l.Level == a.listenOnlineLevel {
							n++
						}
					}
					text(c, itoa(n)+" 篇", design.SizeCaption, 400, tk.Faint)
				}
			})

			switch {
			case a.listenOnlineLoading && len(a.listenOnline) == 0:
				a.listenExtraNotice(c, tk, ink, lucide.Download(), "正在获取在线目录…",
					"第一次打开会读取 speecher 的听力列表，之后留在本地。", false)
			case a.listenOnlineErr != "" && len(a.listenOnline) == 0:
				box := card(c, tk).FillWidth().Padding(22).Gap(10)
				box.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
						text(c, "在线目录没有拿到", design.SizeCallout, 600, tk.Text)
					})
					text(c, a.listenOnlineErr, design.SizeCaption, 400, tk.Muted)
					btn, clicked := tagButton(c, tk, "online-retry", "再试一次", lucide.RotateCw())
					btn.AlignSelf(ui.Start)
					if clicked {
						a.listenOnlineLoading = false
						a.listenOnlineErr = ""
						a.ensureOnline()
					}
				})
			case a.listenOnlineLoaded:
				filtered := make([]int, 0, len(a.listenOnline))
				for i, l := range a.listenOnline {
					if a.listenOnlineLevel == "" || l.Level == a.listenOnlineLevel {
						filtered = append(filtered, i)
					}
				}
				limit := a.listenOnlineLimit
				if limit <= 0 {
					limit = 80
				}
				if len(filtered) == 0 {
					a.listenExtraNotice(c, tk, ink, lucide.Headphones(),
						"这一级暂时没有内容", "换一个级别看看。", false)
				} else {
					show := min(len(filtered), limit)
					list := card(c, tk).FillWidth().Padding(6).Gap(1)
					list.Children(func() {
						for _, idx := range filtered[:show] {
							if _, ok := a.listenInfo(listenBookOnline, idx); !ok {
								continue
							}
							l := a.listenOnline[idx]
							idx := idx
							row := ui.ButtonBase(c).Key("onl:" + l.Slug).FillWidth().Height(62).
								PaddingX(12).Radius(9).Row().AlignItems(ui.Center).Gap(12).
								Cursor(ui.CursorPointer)
							cur := a.screen == ScreenListening && a.listenView == 2 &&
								a.listenBook == listenBookOnline && a.listenLesson == idx
							bg := ui.Transparent
							if cur {
								bg = ink.tint
							} else if row.Hovered() {
								bg = tk.Well
							}
							row.Background(row.AnimateColor("bg", bg, design.Cross))
							pressPose(row)
							row.Label(l.Title)
							row.Children(func() {
								ui.Box(c).Width(40).Height(28).Radius(8).Center().Shrink(0).
									Background(ink.tint).Children(func() {
									text(c, strings.ToUpper(l.Level), 11, 700, ink.text(tk))
								})
								ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
									text(c, l.Title, design.SizeBody, 600, tk.Text).
										MaxLines(1).Ellipsis("…")
									meta := clockOf(time.Duration(l.Secs*float64(time.Second))) +
										" · " + itoa(l.Questions) + " 题"
									text(c, meta, design.SizeMicro, 400, tk.Faint)
								})
								ui.Icon(c, pickIcon(lucide.Play(), lucide.CirclePlay(), cur)).
									FontSize(16).TextColor(pick(ink.text(tk), tk.Faint, cur))
							})
							if row.Clicked() {
								a.listenOpen(listenBookOnline, idx)
							}
						}
					})
					if show < len(filtered) {
						more := ui.Row(c).FillWidth().Center().PaddingTop(4)
						more.Children(func() {
							btn, clicked := tagButton(c, tk, "online-more",
								"显示更多 · 还有 "+itoa(len(filtered)-show)+" 篇", lucide.ChevronDown())
							_ = btn
							if clicked {
								a.listenOnlineLimit = show + 80
								c.Invalidate()
							}
						})
					}
				}
			}

			ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
				text(c, "录音、原文与理解题来自 speecher.org，音频打开一次后缓存在本地。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "播放页里可以切换英音 / 美音、答题并查看原文翻译。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
	_ = ink
}

func (a *App) listenExtraNotice(c *ui.Context, tk design.Palette, ink listenInk,
	icon *ui.SVG, title, note string, button bool) {
	box := card(c, tk).FillWidth().Padding(26).Center().Gap(8)
	box.Children(func() {
		ui.Box(c).Size(46, 46).Radius(13).Center().Background(ink.tint).Children(func() {
			ui.Icon(c, icon).FontSize(21).TextColor(ink.text(tk))
		})
		text(c, title, design.SizeHeadline, 600, tk.Text)
		text(c, note, design.SizeCaption, 400, tk.Faint)
	})
	_ = button
	if a.listenOnlineLoading {
		c.After(120 * time.Millisecond)
	}
}

// ---- virtual lesson playback ----------------------------------------------

// listenPrepareVirtual resets the player for an imported article or an
// online listening lesson, the same way a volume lesson is opened.
func (a *App) listenPrepareVirtual(book, idx int, pos time.Duration) {
	a.listenResume = false
	a.listenResumePos = 0
	a.listenResumeApply = pos
	a.listenAuto = false
	a.listenSwapAt = time.Time{}
	a.listenSwapIn = false
	a.listenSwapHold = time.Time{}
	a.listenHoldPending = false
	a.listenHoldLines = nil
	if a.listenView != 2 {
		a.listenPlayerFrom = a.listenView
	}
	a.listenStopPlayer()
	a.listenGen++
	a.listenView = 2
	a.listenDir = 1
	a.listenBook = book
	a.listenLesson = idx
	a.listenLoading = true
	a.listenErr = ""
	a.listenFollowLine = 0
	a.listenLocked = -1
	a.listenScrollLine = -1
	a.listenLyricRects = nil
	a.listenHiY, a.listenHiH = 0, 0
	a.listenMenu = listenMenuNone
	a.listenQuiz = nil
	a.listenQuizSel = nil
	a.listenQuizChecked = false
	a.listenQuizOpen = false
	a.listenQuizCheckedAt = time.Time{}
	a.Prog.Settings.ListenBook = book
	a.Prog.Settings.ListenLesson = idx
	a.save()
	a.listenProgDone.Store(0)
	a.listenProgTotal.Store(0)
}

func openListenAudio(path string) (*audio.Player, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	p, err := audio.OpenStream(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	p.SetPreservesPitch(true)
	return p, nil
}

// alignListenLines spreads a lesson's sentences across its duration in
// proportion to their length, so the line under the playhead follows the
// read recording. Exact alignment is what speecher does in its own browser
// player by listening for silences; the proportions land within a sentence
// without decoding the waveform a second time.
func alignListenLines(lines []listening.Line, dur time.Duration) {
	if len(lines) == 0 || dur <= 0 {
		return
	}
	weights := make([]float64, len(lines))
	total := 0.0
	for i := range lines {
		w := float64(utf8.RuneCountInString(lines[i].Text)) + 7
		if w < 8 {
			w = 8
		}
		weights[i] = w
		total += w
	}
	acc := 0.0
	for i := range lines {
		at := time.Duration(float64(dur) * (acc / total))
		if at >= dur {
			at = dur - time.Millisecond
		}
		if at < 0 {
			at = 0
		}
		lines[i].At = at
		acc += weights[i]
	}
}

// ensureImportAudio builds one audio file for an imported article: every
// sentence is turned into speech by speecher's TTS endpoint and cached, then
// the pieces are joined into a single recording the player can seek in.
func ensureImportAudio(ctx context.Context, imp listening.Imported, on func(done, total int64)) (string, error) {
	dir := listening.CacheDir()
	if dir == "" {
		return "", errors.New("没有听力缓存目录")
	}
	dst := filepath.Join(dir, "导入文章", imp.ID+".mp3")
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		return dst, nil
	}
	if len(imp.Sentences) == 0 {
		return "", errors.New("这篇文章没有句子")
	}
	parts := make([]string, len(imp.Sentences))
	for i, s := range imp.Sentences {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		p, err := speecher.EnsureTTS(ctx, s, "en-us")
		if err != nil {
			return "", err
		}
		parts[i] = p
		if on != nil {
			on(int64(i+1), int64(len(imp.Sentences)))
		}
	}
	if err := speecher.JoinMP3(dst, parts); err != nil {
		return "", err
	}
	return dst, nil
}

// listenOpenImported plays one imported article: speech is synthesised on
// first open, Chinese lines are fetched if the article does not have them
// yet, and then the normal player takes over.
func (a *App) listenOpenImported(idx int, pos time.Duration) {
	imps := listening.Imports()
	if idx < 0 || idx >= len(imps) {
		return
	}
	imp := imps[idx]
	if a.listenImportsReady {
		a.listenImports = imps
	}
	a.listenPrepareVirtual(listenBookImports, idx, pos)
	gen := a.listenGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
		defer cancel()
		path, err := ensureImportAudio(ctx, imp, func(done, total int64) {
			a.listenProgDone.Store(done)
			if total > 0 {
				a.listenProgTotal.Store(total)
			}
		})
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "朗读语音没有生成：" + speecherError(err)})
			return
		}
		p, err := openListenAudio(path)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "音频读不出来：" + err.Error()})
			return
		}
		a.deliverListen(listenLoaded{gen: gen, player: p, duration: p.Duration()})

		// Chinese lines: what the article already has, plus whatever still
		// needs translating. Translation follows the audio so a slow
		// translator delays subtitles, never the first sound.
		zh := make([]string, len(imp.Sentences))
		copy(zh, imp.Chinese)
		need := false
		for i := range zh {
			if strings.TrimSpace(zh[i]) == "" {
				need = true
				break
			}
		}
		if need {
			tctx, tcancel := context.WithTimeout(context.Background(), 45*time.Second)
			got := speecher.TranslateLines(tctx, imp.Sentences)
			tcancel()
			for i := range zh {
				if strings.TrimSpace(zh[i]) == "" && got[i] != "" {
					zh[i] = got[i]
				}
			}
			_, _ = listening.SaveImportTranslations(imp.ID, zh)
		}
		lines := make([]listening.Line, len(imp.Sentences))
		for i, s := range imp.Sentences {
			lineZh := ""
			if i < len(zh) {
				lineZh = zh[i]
			}
			lines[i] = listening.Line{Text: s, Chinese: lineZh}
		}
		alignListenLines(lines, p.Duration())
		a.deliverListen(listenLoaded{gen: gen, lines: lines, textDone: true})
	}()
}

// listenOpenOnline plays one online listening lesson: its body and questions
// are fetched, the recording is downloaded for the chosen accent, and the
// sentences are translated for the bilingual subtitle modes.
func (a *App) listenOpenOnline(idx int, pos time.Duration) {
	if idx < 0 || idx >= len(a.listenOnline) {
		return
	}
	l := a.listenOnline[idx]
	accent := a.listenAccent
	if accent == "" {
		accent = "gb"
	}
	a.listenPrepareVirtual(listenBookOnline, idx, pos)
	gen := a.listenGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
		defer cancel()
		lesson, err := speecher.FetchLesson(ctx, l.Slug)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "没有拿到这篇听力：" + speecherError(err)})
			return
		}
		path, err := speecher.EnsureListeningAudio(ctx, l.Slug, accent, func(done, total int64) {
			a.listenProgDone.Store(done)
			if total > 0 {
				a.listenProgTotal.Store(total)
			}
		})
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "录音没有下载下来：" + speecherError(err)})
			return
		}
		p, err := openListenAudio(path)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "录音读不出来：" + err.Error()})
			return
		}
		// The accent may have been switched while this fetch was in flight.
		if a.listenGen != gen {
			p.Close()
			return
		}
		a.deliverListen(listenLoaded{gen: gen, player: p, duration: p.Duration()})

		sentences := speecher.SplitSentences(lesson.Body)
		tctx, tcancel := context.WithTimeout(context.Background(), 45*time.Second)
		zh := speecher.TranslateLines(tctx, sentences)
		tcancel()
		if a.listenGen != gen {
			// The quiz message below is stale too; deliverListen drops it.
		}
		lines := make([]listening.Line, len(sentences))
		for i, s := range sentences {
			lineZh := ""
			if i < len(zh) {
				lineZh = zh[i]
			}
			lines[i] = listening.Line{Text: s, Chinese: lineZh}
		}
		alignListenLines(lines, p.Duration())
		a.deliverListen(listenLoaded{gen: gen, lines: lines, textDone: true, quiz: lesson.Questions})
	}()
}

// listenAccentChip toggles the online recording between British and
// American and reopens the lesson at the same place.
func (a *App) listenAccentChip(c *ui.Context, tk design.Palette, ink listenInk) {
	label := "英音"
	if a.listenAccent == "us" {
		label = "美音"
	}
	b := tap(c).Key("listen-accent").Height(30).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
		Background(tk.Well)
	if b.Hovered() {
		b.Background(b.AnimateColor("bg", hoverWash(tk), design.Cross))
	}
	b.Label("切换口音")
	smallTip(c, tk, b, "切换英音 / 美音")
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.Languages()).FontSize(12).TextColor(ink.text(tk))
		text(c, label, design.SizeMicro, 600, tk.Text)
	})
	if b.Clicked() {
		pos := a.listenPos
		if a.listenPlayer != nil {
			pos = a.listenPlayer.Position()
		}
		if a.listenAccent == "us" {
			a.listenAccent = "gb"
		} else {
			a.listenAccent = "us"
		}
		a.listenOpenAt(listenBookOnline, a.listenLesson, pos)
		c.Invalidate()
	}
}

// ---- quiz for online listening ---------------------------------------------

func (a *App) listenQuizButton(c *ui.Context, tk design.Palette, ink listenInk) {
	label := "答题"
	if a.listenQuizChecked {
		right := 0
		for i, q := range a.listenQuiz {
			if i < len(a.listenQuizSel) && a.listenQuizSel[i] == q.Correct {
				right++
			}
		}
		label = itoa(right) + "/" + itoa(len(a.listenQuiz))
	}
	b := tap(c).Key("listen-quiz").Height(30).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
		Background(tk.Well)
	if a.listenQuizOpen {
		b.Background(tk.Raised)
	} else if b.Hovered() {
		b.Background(b.AnimateColor("bg", hoverWash(tk), design.Cross))
	}
	b.Label("答题")
	smallTip(c, tk, b, "听力理解题")
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.ListChecks()).FontSize(12).TextColor(ink.text(tk))
		text(c, label, design.SizeMicro, 600, tk.Text)
	})
	if b.Clicked() {
		a.listenQuizOpen = true
		a.listenQuizAt = time.Now()
		a.listenQuizScroll.Y = 0
		c.Invalidate()
	}
}

// listenQuizSheet is the comprehension questions over the player. Each
// lesson is checked once, showing right and wrong where they were picked,
// and can then be tried again. The audio keeps playing underneath so the
// learner can listen back to a line while answering.
func (a *App) listenQuizSheet(c *ui.Context, tk design.Palette) {
	if !a.listenQuizOpen || len(a.listenQuiz) == 0 {
		a.listenQuizOpen = false
		return
	}
	if c.KeyDown(ui.KeyEscape) {
		a.listenQuizOpen = false
		return
	}
	winW, winH := c.Size()
	w := min(float32(580), winW-32)
	h := min(float32(660), winH-44)
	x := (winW - w) / 2
	y := (winH - h) / 2
	k := windowIn(a.listenQuizAt, time.Time{}, false)
	ink := listenColors(tk, listenBookOnline)

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.OnClick(func() { a.listenQuizOpen = false })
	})
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Padding(4).Children(func() {
				// Header
				ui.Row(c).FillWidth().Padding(18, 16, 10, 16).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(34, 34).Radius(10).Center().Background(ink.tint).
						Children(func() {
							ui.Icon(c, lucide.ListChecks()).FontSize(17).TextColor(ink.text(tk))
						})
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, "听力理解", design.SizeHeadline, 700, tk.Text)
						text(c, "共 "+itoa(len(a.listenQuiz))+" 题 · 选好后查看答案，可重新作答",
							design.SizeMicro, 400, tk.Faint)
					})
					if _, clicked := iconButton(c, tk, lucide.X(), 15, 30, tk.Muted); clicked {
						a.listenQuizOpen = false
						return
					}
				})
				hairline(c, tk)

				// Questions
				ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenQuizScroll).Children(func() {
					ui.Column(c).FillWidth().Padding(16, 12).Gap(16).Children(func() {
						for qi, q := range a.listenQuiz {
							qi, q := qi, q
							sel := -1
							if qi < len(a.listenQuizSel) {
								sel = a.listenQuizSel[qi]
							}
							box := ui.Column(c).FillWidth().Gap(8)
							box.Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(9).Children(func() {
									ui.Box(c).Width(24).Height(22).Radius(7).Center().Shrink(0).
										Background(tk.Well).Children(func() {
										text(c, fmt.Sprintf("%02d", qi+1), 10, 700, tk.Muted)
									})
									text(c, q.Prompt, design.SizeBody, 600, tk.Text).Grow(1).Basis(0)
								})
								for ci, choice := range q.Choices {
									ci, choice := ci, choice
									row := ui.ButtonBase(c).Key(fmt.Sprintf("quiz:%d:%d", qi, ci)).
										FillWidth().Height(40).PaddingX(10).Radius(10).
										Row().AlignItems(ui.Center).Gap(10).
										Cursor(ui.CursorPointer)
									row.Label(choice)
									chosen := sel == ci
									bg := tk.Well
									border := ui.Transparent
									fg := tk.Text
									mark := ""
									switch {
									case a.listenQuizChecked && ci == q.Correct:
										bg, border, fg = tk.SuccessTint, tk.Success, tk.Text
										mark = "correct"
									case a.listenQuizChecked && chosen && ci != q.Correct:
										bg, border, fg = tk.ErrorTint, tk.Error, tk.Text
										mark = "wrong"
									case chosen:
										bg, border = withAlpha(ink.bright, 0.16), ink.bright
									case row.Hovered() && !a.listenQuizChecked:
										bg = hoverWash(tk)
									}
									row.Background(row.AnimateColor("bg", bg, design.Cross))
									row.BorderColor(row.AnimateColor("border", border, design.Cross))
									row.Border(1, ui.Transparent)
									pressPose(row)
									row.Children(func() {
										ui.Box(c).Size(22, 22).Radius(11).Center().Shrink(0).
											Background(pick(tk.Surface, border, border != ui.Transparent)).
											Children(func() {
												switch mark {
												case "correct":
													ui.Icon(c, lucide.Check()).FontSize(12).
														TextColor(tk.Success)
												case "wrong":
													ui.Icon(c, lucide.X()).FontSize(12).
														TextColor(tk.Error)
												default:
													text(c, string(rune('A'+ci)), 10, 700, tk.Muted)
												}
											})
										text(c, choice, design.SizeCaption, 500, fg).Grow(1).Basis(0)
									})
									if row.Clicked() && !a.listenQuizChecked {
										if qi >= len(a.listenQuizSel) {
											a.listenQuizSel = make([]int, len(a.listenQuiz))
											for j := range a.listenQuizSel {
												a.listenQuizSel[j] = -1
											}
										}
										a.listenQuizSel[qi] = ci
										c.Invalidate()
									}
								}
							})
						}
					})
				})

				// Footer
				hairline(c, tk)
				ui.Row(c).FillWidth().Padding(16, 12, 16, 16).AlignItems(ui.Center).Gap(10).Children(func() {
					answered := 0
					right := 0
					for i, q := range a.listenQuiz {
						if i < len(a.listenQuizSel) && a.listenQuizSel[i] >= 0 {
							answered++
							if a.listenQuizSel[i] == q.Correct {
								right++
							}
						}
					}
					if a.listenQuizChecked {
						text(c, "答对 "+itoa(right)+" / "+itoa(len(a.listenQuiz)), design.SizeCallout, 650, tk.Text)
					} else {
						text(c, "已答 "+itoa(answered)+" / "+itoa(len(a.listenQuiz)), design.SizeCaption, 500, tk.Faint)
					}
					ui.Spacer(c).Grow(1)
					if a.listenQuizChecked {
						again, clicked := tagButton(c, tk, "quiz-again", "重新作答", lucide.RotateCcw())
						_ = again
						if clicked {
							for i := range a.listenQuizSel {
								a.listenQuizSel[i] = -1
							}
							a.listenQuizChecked = false
							a.listenQuizCheckedAt = time.Time{}
							a.listenQuizScroll.Y = 0
							c.Invalidate()
						}
						done, clicked := primary(c, tk, "完成", true)
						_ = done
						if clicked {
							a.listenQuizOpen = false
							c.Invalidate()
						}
					} else {
						btn, clicked := primary(c, tk, "查看答案", answered > 0)
						_ = btn
						if clicked && answered > 0 {
							a.listenQuizChecked = true
							a.listenQuizCheckedAt = time.Now()
							c.Invalidate()
						}
					}
				})
			})
		})
	})
}

// A quiet pull-in helper used by the quiz choices when a colour animates.
var _ = math.Abs

// debugLoadOnline fills the online listening catalogue synchronously for
// the screenshot harness.
func (a *App) debugLoadOnline() {
	if len(a.listenOnline) > 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if list, err := speecher.ListeningCatalog(ctx); err == nil && len(list) > 0 {
		a.listenOnline = list
		a.listenOnlineLoaded = true
		a.listenOnlineErr = ""
		a.listenOnlineLoading = false
		if a.listenOnlineLimit <= 0 {
			a.listenOnlineLimit = 80
		}
	}
}

// debugLoadQuiz fills the listening quiz of the first online lesson for the
// screenshot harness.
func (a *App) debugLoadQuiz() {
	a.debugLoadOnline()
	if len(a.listenOnline) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	lesson, err := speecher.FetchLesson(ctx, a.listenOnline[0].Slug)
	if err != nil || len(lesson.Questions) == 0 {
		return
	}
	a.listenQuiz = lesson.Questions
	a.listenQuizSel = make([]int, len(lesson.Questions))
	for i := range a.listenQuizSel {
		a.listenQuizSel[i] = -1
		if lesson.Questions[i].Correct == 0 {
			a.listenQuizSel[i] = 1
		} else {
			a.listenQuizSel[i] = 0
		}
	}
	a.listenQuizOpen = true
	a.listenQuizAt = time.Now()
}
