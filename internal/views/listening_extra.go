package views

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/cache"
	"lilt/internal/design"
	"lilt/internal/dictionary"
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

// ensureOnline puts the online listening shelf on screen at once from the
// local copy (disk cache or the snapshot inside the app), then asks the
// site for a newer one in the background. The refresh is quiet: a slow or
// challenged page leaves the shelf that is already showing as it is.
func (a *App) ensureOnline() {
	if a.listenOnlineLoaded || a.listenOnlineLoading {
		return
	}
	a.listenOnlineLoading = true
	a.listenOnlineErr = ""
	go func() {
		list, err := speecher.ListeningCatalog(context.Background())
		a.listenOnlineCh <- listenOnlineResult{list: list, err: err}
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if fresh, rerr := speecher.RefreshListeningCatalog(ctx); rerr == nil && len(fresh) > 0 {
			a.listenOnlineCh <- listenOnlineResult{list: fresh, refresh: true}
		}
	}()
}

// pollListenExtras takes the catalogue and an accent swap when they
// arrive, and keeps the page repainting while either is on its way.
func (a *App) pollListenExtras(c *ui.Context) {
	select {
	case r := <-a.listenOnlineCh:
		a.listenOnlineLoading = false
		if r.err != nil {
			if r.refresh {
				return
			}
			a.listenOnlineErr = a.speecherError(r.err)
			a.addCheckRetry(r.err, func() {
				a.listenOnlineLoading = false
				a.listenOnlineErr = ""
				a.ensureOnline()
			})
			return
		}
		if len(r.list) > 0 {
			a.listenOnline = r.list
			a.listenOnlineLoaded = true
			a.listenOnlineErr = ""
		}
	default:
	}
	select {
	case r := <-a.listenAccentCh:
		a.applyListenAccent(c, r)
	default:
	}
	if a.listenOnlineLoading || a.listenAccentBusy || a.listenFilePicking {
		c.After(70 * time.Millisecond)
	}
	a.pollImportFiles(c)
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
		a.listenImportAll = false
		a.listenImpQuery = ""
		a.listenImpSortOpen = false
		a.listenBookScroll.Y = 0
	} else {
		a.ensureOnline()
		a.listenOnlineScroll.Y = 0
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

// importSortNames are the ways the imported articles can be ordered. The
// first keeps the natural newest-first order; the rest sort by date either
// way, by file size, or by how many sentences the article was cut into.
var importSortNames = []string{"最新优先", "最早优先", "容量最大", "容量最小", "句子最多", "句子最少"}

// sortedImports returns the indices into a.listenImports that match the
// search box in the order the chosen sort asks for. Sizes come from the
// files on disk and are read once per pass rather than once per row.
func (a *App) sortedImports() []int {
	q := strings.ToLower(strings.TrimSpace(a.listenImpQuery))
	idx := make([]int, 0, len(a.listenImports))
	for i, it := range a.listenImports {
		if q != "" && !strings.Contains(strings.ToLower(it.Title), q) {
			continue
		}
		idx = append(idx, i)
	}
	sizes := make(map[string]int64, len(idx))
	for _, i := range idx {
		sizes[a.listenImports[i].ID] = listening.ImportSize(a.listenImports[i].ID)
	}
	sort.SliceStable(idx, func(i, j int) bool {
		x, y := a.listenImports[idx[i]], a.listenImports[idx[j]]
		switch a.listenImpSort {
		case 1:
			return x.CreatedAt.Before(y.CreatedAt)
		case 2:
			return sizes[x.ID] > sizes[y.ID]
		case 3:
			return sizes[x.ID] < sizes[y.ID]
		case 4:
			return len(x.Sentences) > len(y.Sentences)
		case 5:
			return len(x.Sentences) < len(y.Sentences)
		default:
			return x.CreatedAt.After(y.CreatedAt)
		}
	})
	return idx
}

func (a *App) listenImportPage(c *ui.Context, tk design.Palette) {
	a.ensureImports()
	ink := listenColors(tk, listenBookImports)
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.listenBookScroll)
	scroll.Children(func() {
		dropped := scroll.DroppedFiles()
		if len(dropped) > 0 {
			a.importFilePaths(dropped, false)
			c.Invalidate()
		}
		over := scroll.FileDragOver()
		ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(16).PaddingBottom(64).
			Gap(18).AlignSelf(ui.Center).Children(func() {

			if over {
				banner := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(12, 14).Radius(14).
					Background(ink.tint).Border(1, withAlpha(ink.bright, 0.55))
				design.Enter(c, banner, "imp-drop-banner", ui.Pose{Y: -6, Fade: 1}, design.Cross)
				banner.Children(func() {
					ui.Icon(c, lucide.FileUp()).FontSize(18).TextColor(ink.text(tk))
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, "松开即可导入文件", design.SizeCallout, 650, ink.text(tk))
						text(c, "文章、字幕、词表或 Word / Excel / EPUB 都可以",
							design.SizeMicro, 400, tk.Muted)
					})
				})
			}

			// One clean header: the title and its promise on the left, one
			// solid action on the right. The file picker, clipboard and drop
			// live inside the editor, so no second button competes here.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Box(c).Size(38, 38).Radius(11).Center().Shrink(0).Background(ink.tint).
					Children(func() {
						ui.Icon(c, lucide.FileText()).FontSize(19).TextColor(ink.text(tk))
					})
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					text(c, "导入文章", design.SizeTitle, 700, tk.Text)
					text(c, "粘贴英文、导入文件或拖入字幕与词表，自动分句、翻译并朗读。",
						design.SizeCallout, 400, tk.Muted)
				})
				btn, clicked := importAction(c, tk, "imp-open", "导入新文章",
					lucide.FilePlus(), true, true)
				_ = btn
				if clicked {
					a.openImportSheet(c)
					c.Invalidate()
				}
			})

			if len(a.listenImports) == 0 {
				// The empty state is one quiet drop surface. It reads as a
				// place to put a file, not as another card of buttons.
				drop := ui.ButtonBase(c).Key("imp-empty-drop").FillWidth().Radius(16).
					Padding(32, 24).Column().AlignItems(ui.Center).Gap(10).
					Cursor(ui.CursorPointer)
				hot := drop.Hovered() || drop.Pressed()
				bg := pick(tk.Surface, withAlpha(ink.bright, 0.055), hot)
				if hot && tk.Dark {
					bg = withAlpha(ink.bright, 0.09)
				}
				drop.Background(drop.AnimateColor("bg", bg, design.Cross))
				switch {
				case tk.Sketch:
					drop = skFrame(drop, tk, 16)
				case tk.Festive:
					drop.Border(1.5, withAlpha(tk.Gold, 0.46)).BorderStyle(ui.BorderDashed)
				default:
					bc := tk.Border
					if hot {
						bc = withAlpha(ink.bright, 0.55)
					}
					drop.Border(1.5, bc).BorderStyle(ui.BorderDashed)
				}
				pressPose(drop)
				drop.Children(func() {
					ui.Box(c).Size(46, 46).Radius(23).Center().Shrink(0).
						Background(ink.tint).Children(func() {
						ui.Icon(c, lucide.FileUp()).FontSize(21).TextColor(ink.text(tk))
					})
					text(c, "还没有导入的文章", design.SizeBody, 650, tk.Text)
					text(c, "把文件拖到窗口里，或点这里粘贴英文、选择文件，自动分句并生成翻译与朗读。",
						design.SizeCaption, 400, tk.Muted).MaxLines(2).TextAlign(ui.Center)
					ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Wrap().Gap(5).
						PaddingTop(2).MaxWidth(430).Children(func() {
						for _, f := range []string{"TXT", "MD", "SRT", "VTT", "CSV", "XLSX", "DOCX", "EPUB"} {
							formatPill(c, tk, f)
						}
					})
				})
				design.Enter(c, drop, "imp-empty", ui.Pose{Y: 10, Fade: 1}, design.Settle)
				if drop.Clicked() {
					a.openImportSheet(c)
					c.Invalidate()
				}
			} else {
				ui.Row(c).FillWidth().AlignItems(ui.Center).PaddingX(2).Children(func() {
					text(c, "全部文章", design.SizeHeadline, 600, tk.Text)
					ui.Spacer(c).Grow(1)
					text(c, itoa(len(a.listenImports))+" 篇 · 保存在本地", design.SizeCaption, 400, tk.Faint)
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					a.searchField(c, tk, &a.listenImpQuery, "搜索导入文章标题…", "搜索导入文章", 36, 10, false, true).Grow(1).Basis(0)
					sortLabel := "排序 · " + importSortNames[a.listenImpSort]
					sb := tap(c).Key("imp-sort").Height(36).PaddingX(12).Radius(10).
						Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).Shrink(0)
					fg := tk.Muted
					if a.listenImpSortOpen {
						fg = ink.text(tk)
					}
					sb.Background(sb.AnimateColor("sb", pick(tk.Well, ink.tint, a.listenImpSortOpen), design.Cross))
					if tk.Sketch {
						skOutline(sb, 9, withAlpha(fg, 0.55), 1.4, skSeed("impsort"))
					}
					pressPose(sb)
					sb.Children(func() {
						ui.Icon(c, lucide.ArrowDownUp()).FontSize(13).TextColor(fg)
						text(c, sortLabel, design.SizeCaption, 600, fg).MaxLines(1)
					})
					if sb.Clicked() {
						a.listenImpSortOpen = !a.listenImpSortOpen
						a.listenImpSortAt = time.Now()
						a.listenImpSortAnchor = sb.Bounds()
						c.Invalidate()
					}
				})
				order := a.sortedImports()
				if len(order) == 0 && strings.TrimSpace(a.listenImpQuery) != "" {
					box := card(c, tk).FillWidth().Padding(24).Center().Gap(6)
					box.Children(func() {
						text(c, "没有找到匹配的文章", design.SizeBody, 600, tk.Text)
						text(c, "换个关键词试试。", design.SizeCaption, 400, tk.Faint)
					})
				}
				show := len(order)
				if !a.listenImportAll && show > 8 {
					show = 8
				}
				list := card(c, tk).FillWidth().Padding(6).Gap(1)
				list.Children(func() {
					for n, orig := range order[:show] {
						i, it := orig, a.listenImports[orig]
						row := ui.Row(c).Key("imp-row:" + it.ID).FillWidth().Height(66).
							AlignItems(ui.Center).Gap(4).PaddingX(2)
						design.Enter(c, row, "imp-row-enter", ui.Pose{Y: 8, Fade: 1}, design.Settle)
						a.moreReveal(c, row, n, 8)
						row.Children(func() {
							playBtn := ui.ButtonBase(c).Key("imp:" + it.ID).Grow(1).Basis(0).Height(56).
								PaddingX(10).Radius(10).Row().AlignItems(ui.Center).Gap(12).
								Cursor(ui.CursorPointer)
							playBtn.Label(it.Title)
							bg := ui.Transparent
							if playBtn.Hovered() {
								bg = tk.Well
							}
							playBtn.Background(playBtn.AnimateColor("bg", bg, design.Cross))
							pressPose(playBtn)
							playBtn.Children(func() {
								ui.Box(c).Size(36, 36).Radius(10).Center().Shrink(0).
									Background(ink.tint).Children(func() {
									ui.Icon(c, lucide.Play()).FontSize(14).TextColor(ink.text(tk))
								})
								ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
									text(c, it.Title, design.SizeCallout, 600, tk.Text).
										MaxLines(1).Ellipsis("…")
									meta := itoa(len(it.Sentences)) + " 句"
									if !it.CreatedAt.IsZero() {
										meta += " · " + it.CreatedAt.Format("1月2日")
									}
									if sz := listening.ImportSize(it.ID); sz > 0 {
										meta += " · " + listenBytes(sz)
									}
									if it.Source != "" {
										src := it.Source
										if r := []rune(src); len(r) > 22 {
											src = string(r[:20]) + "…"
										}
										meta += " · 来自 " + src
									}
									text(c, meta, design.SizeMicro, 400, tk.Faint).MaxLines(1).Ellipsis("…")
								})
								ui.Icon(c, lucide.ChevronRight()).FontSize(15).TextColor(tk.Faint)
							})
							if playBtn.Clicked() {
								a.listenOpen(listenBookImports, i)
								c.Invalidate()
							}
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
									a.listenRefreshSpace()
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
				if show < len(order) {
					more := ui.Row(c).FillWidth().Center().PaddingTop(6)
					more.Children(func() {
						btn, clicked := tagButton(c, tk, "imp-more",
							"加载剩余 "+itoa(len(order)-show)+" 条", lucide.ChevronDown())
						_ = btn
						if clicked {
							a.listenImportAll = true
							a.moreAt = time.Now()
							c.Invalidate()
						}
					})
				}
			}

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).PaddingTop(2).Children(func() {
				ui.Icon(c, lucide.Info()).FontSize(12).TextColor(tk.Faint).Shrink(0)
				text(c, "语音与中文翻译来自 speecher.org，首次打开文章时合成并缓存在本地。",
					design.SizeMicro, 400, tk.Faint).MaxLines(1).Ellipsis("…")
			})
		})
	})
	a.importSortPopover(c, tk)
}

// importSortPopover is the small list of orderings that drops out of the
// 排序 button. Choosing one reorders the list in place; the page behind is
// left alone, since a popover this small needs no frost.
func (a *App) importSortPopover(c *ui.Context, tk design.Palette) {
	if !a.listenImpSortOpen {
		return
	}
	close := func() { a.listenImpSortOpen = false }
	if c.KeyDown(ui.KeyEscape) && !c.FocusTakesText() {
		close()
		return
	}
	winW, winH := c.Size()
	w := float32(168)
	h := float32(len(importSortNames))*32 + 12
	x, y := popoverAt(a.listenImpSortAnchor, 0, 0, winW, winH, w, h)
	sheetScrim(c, tk, false, false, close)
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(14).Background(tk.Surface).Border(1, tk.Border).
			Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
		if tk.Sketch {
			panel = skFrame(panel, tk, 13)
		}
		panel.OnClick(func() {})
		design.Enter(c, panel, "impsort", ui.Pose{Y: 6, Scale: 0.98, Fade: 1}, design.Cross)
		panel.Children(func() {
			ui.Column(c).FillWidth().Padding(6).Gap(2).Children(func() {
				for i, name := range importSortNames {
					i, name := i, name
					on := a.listenImpSort == i
					b := ui.ButtonBase(c).Key("impsort:" + itoa(i)).FillWidth().
						Height(32).PaddingX(9).Radius(8).Row().
						AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
					b.Label(name)
					bg := ui.Transparent
					if on {
						bg = tk.Well
					} else if b.Hovered() {
						bg = hoverWash(tk)
					}
					b.Background(b.AnimateColor("bg", bg, design.Cross))
					pressPose(b)
					b.Children(func() {
						text(c, name, design.SizeCaption, pickN(400, 600, on), tk.Text)
						ui.Spacer(c).Grow(1)
						if on {
							ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Text)
						}
					})
					if b.Clicked() {
						a.listenImpSort = i
						a.listenImpSortOpen = false
						a.listenImportAll = false
						c.Invalidate()
					}
				}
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
	a.listenImportSource = ""
	a.listenImportHint = ""
	a.listenImportAuto = ""
	a.listenImportLoadedAt = time.Time{}
	a.listenImportFocus = true
	c.Invalidate()
}

func (a *App) closeImportSheet() {
	a.listenImportOpen = false
	a.listenImportErr = ""
	a.listenImportFocus = false
	a.listenImportHint = ""
}

// listenImportSheet is the small editor over the page: a title, the body
// to paste or read from a file, and one button that cuts it into sentences
// and opens it. Files arrive from the picker, the clipboard or a drop on
// the sheet, and the loaded source slides in as a little badge.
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
	h := min(float32(640), winH-48)
	x := (winW - w) / 2
	y := (winH - h) / 2
	k := windowIn(a.listenImportAt, time.Time{}, false)
	ink := listenColors(tk, listenBookImports)

	sheetScrim(c, tk, false, true, func() { a.closeImportSheet() })
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		dropped := panel.DroppedFiles()
		over := panel.FileDragOver()
		if len(dropped) > 0 {
			a.loadImportFilesInSheet(dropped)
			c.Invalidate()
		}
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Padding(22).Gap(12).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Box(c).Size(36, 36).Radius(10).Center().Background(ink.tint).
						Children(func() {
							ui.Icon(c, lucide.FilePlus()).FontSize(18).
								TextColor(ink.text(tk))
						})
					ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
						text(c, "导入文章", design.SizeHeadline, 700, tk.Text)
						text(c, "粘贴英文，或导入文件、字幕与词表，自动分句并生成翻译与朗读",
							design.SizeMicro, 400, tk.Faint)
					})
					if _, clicked := iconButton(c, tk, lucide.X(), 15, 30, tk.Muted); clicked {
						a.closeImportSheet()
						return
					}
				})

				// File actions: picker, clipboard, and a quiet hint that the
				// whole sheet takes a dropped file.
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					pickLabel := "选择文件…"
					if a.listenFilePicking {
						pickLabel = "正在选择文件…"
					}
					fb, fc := importAction(c, tk, "import-pick", pickLabel,
						lucide.FolderOpen(), false, true)
					_ = fb
					if fc {
						a.pickImportFiles()
						c.Invalidate()
					}
					cb, cc := importAction(c, tk, "import-clip", "粘贴剪贴板",
						lucide.ClipboardPaste(), false, true)
					_ = cb
					if cc {
						a.pasteImportClipboard(c)
						c.Invalidate()
					}
					ui.Spacer(c).Grow(1)
					text(c, "或把文件拖进来", design.SizeMicro, 400, tk.Faint)
				})

				if a.listenImportHint != "" {
					info := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).
						Padding(7, 9).Radius(9).Background(withAlpha(ink.bright, 0.08))
					design.Enter(c, info, "imp-hint:"+a.listenImportSource, ui.Pose{Y: 6, Fade: 1}, design.Cross)
					info.Children(func() {
						ui.Icon(c, lucide.FileCheck()).FontSize(13).TextColor(ink.text(tk))
						text(c, a.listenImportHint, design.SizeMicro, 500, ink.text(tk)).
							MaxLines(1).Ellipsis("…")
					})
				}

				// Title
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					text(c, "标题", design.SizeMicro, 600, tk.Faint)
					field := ui.Row(c).FillWidth().Height(36).PaddingX(12).AlignItems(ui.Center).
						Radius(10).Background(tk.Well).Border(1, tk.Border).Cursor(ui.CursorText)
					field.OnClick(func() {})
					var inp ui.Element
					field.Children(func() {
						inp = ui.TextInputBase(c, &a.listenImportTitle).Grow(1).MinWidth(48).
							FontSize(14).PaddingX(0).PaddingY(0).Label("文章标题")
						inp.Placeholder("不填就用文件名或第一句作标题")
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
						MinHeight(140).FontSize(14).LineHeight(1.46).Padding(12).
						Radius(12).Background(tk.Well).Border(1, tk.Border).Label("英文正文")
					area.Placeholder("粘贴英文文章，或点上方「选择文件…」，也可以把文件拖到这里…\n\nLast summer I visited a small town by the sea…")
					if tk.Sketch {
						area = skField(area, tk, 12)
					}
					if a.listenImportFocus {
						area.Focus()
						a.listenImportFocus = false
					}
				})

				if a.listenImportErr != "" {
					errRow := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).
						Padding(7, 9).Radius(9).Background(tk.ErrorTint)
					design.Enter(c, errRow, "imp-err", ui.Pose{Y: 4, Fade: 1}, design.Cross)
					errRow.Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(13).TextColor(tk.Error)
						text(c, a.listenImportErr, design.SizeCaption, 500, tk.Error).
							Grow(1).Basis(0)
					})
				}

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, "支持 txt · md · 字幕 · 词表 · Word · EPUB",
						design.SizeMicro, 400, tk.Faint)
					ui.Spacer(c).Grow(1)
					cancel, clicked := importAction(c, tk, "import-cancel", "取消",
						nil, false, true)
					_ = cancel
					if clicked {
						a.closeImportSheet()
						return
					}
					ok := strings.TrimSpace(a.listenImportBody) != ""
					btn, submitted := importAction(c, tk, "import-submit", "生成朗读并打开",
						lucide.Sparkles(), true, ok)
					_ = btn
					if submitted && ok {
						it, err := listening.AddImportSource(a.listenImportTitle, a.listenImportBody, a.listenImportSource)
						if err != nil {
							a.listenImportErr = err.Error()
							return
						}
						a.refreshImports()
						a.listenImportAll = false
						a.listenImpQuery = ""
						a.closeImportSheet()
						a.noteNow("已导入《" + it.Title + "》")
						// Newest first: the new article is row zero.
						a.listenOpen(listenBookImports, 0)
					}
				})
			})
		})
		if over {
			ui.Overlay(c, func() {
				box := ui.Box(c).Absolute().Left(x).Top(y).Width(w).Height(h).
					Radius(design.RadiusPanel).Background(withAlpha(tk.Accent, 0.10)).
					Border(2, withAlpha(tk.Accent, 0.85)).IgnoreInput(true)
				box.Children(func() {
					ui.Column(c).FillWidth().Height(h).Center().Gap(8).IgnoreInput(true).Children(func() {
						ui.Icon(c, lucide.FileUp()).FontSize(30).TextColor(tk.Accent)
						text(c, "松开即可读取文件", design.SizeHeadline, 650, tk.Text)
						text(c, "文章、字幕、词表或 Word / Excel / EPUB 都可以", design.SizeCaption, 400, tk.Muted)
					})
				})
			})
		}
	})
}

// ---- 在线精听 catalogue ----------------------------------------------------

var listenLevels = []string{"", "a1", "a2", "b1", "b2", "c1"}
var listenLevelNames = []string{"全部", "A1", "A2", "B1", "B2", "C1"}

// listenLevelNamesFull and listenLevelDescs are the level captions and
// short descriptions speecher shows above each group of recordings.
var listenLevelNamesFull = map[string]string{
	"a1": "初级", "a2": "基础", "b1": "中级", "b2": "中高级", "c1": "高级",
}
var listenLevelDescs = map[string]string{
	"a1": "非常简短的文本，使用简单词汇和现在时句子。",
	"a2": "简短的日常故事，包含常用词汇和过去时态。",
	"b1": "较长的叙述，包含更广泛的时态和连接词。",
	"b2": "详细的文本，词汇更丰富，句子更复杂。",
	"c1": "细腻、接近母语水平的文本，包含习语和抽象语言。",
}

// listenOnlineStats counts a level's recordings and how many the learner
// has heard and completed.
func (a *App) listenOnlineStats(level string) (total, heard, done int) {
	for _, l := range a.listenOnline {
		if l.Level != level {
			continue
		}
		total++
		if a.Prog.Settings.ListenHeard[l.Slug] {
			heard++
		}
		if a.Prog.Settings.ListenDone[l.Slug] {
			done++
		}
	}
	return
}

// markListenOnline records that an online recording was opened or its quiz
// was checked, so the level header can show the progress.
func (a *App) markListenOnline(slug string, done bool) {
	if slug == "" {
		return
	}
	if done {
		if a.Prog.Settings.ListenDone == nil {
			a.Prog.Settings.ListenDone = map[string]bool{}
		}
		if a.Prog.Settings.ListenDone[slug] {
			return
		}
		a.Prog.Settings.ListenDone[slug] = true
		if a.Prog.Settings.ListenHeard == nil {
			a.Prog.Settings.ListenHeard = map[string]bool{}
		}
		a.Prog.Settings.ListenHeard[slug] = true
	} else {
		if a.Prog.Settings.ListenHeard == nil {
			a.Prog.Settings.ListenHeard = map[string]bool{}
		}
		if a.Prog.Settings.ListenHeard[slug] {
			return
		}
		a.Prog.Settings.ListenHeard[slug] = true
	}
	a.save()
}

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
			})

			// Search on the left, level chips and 筛选 on the right: one
			// row, the same arrangement as the reading shelf.
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Width(250).Shrink(0).Children(func() {
					a.searchField(c, tk, &a.listenQuery, "搜索听力标题…", "搜索在线听力", 38, 10, false, true)
				})
				ui.Spacer(c).Grow(1)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					for i, lv := range listenLevels {
						i, lv := i, lv
						on := a.listenOnlineLevel == lv
						onlvlInk := levelInk(tk, lv)
						b := tap(c).Key("onlvl:" + itoa(i)).Height(30).PaddingX(12).Radius(9).
							Center().Cursor(ui.CursorPointer)
						if on {
							b.Background(onlvlInk.tint)
						} else {
							b.Background(tk.Well)
							if b.Hovered() {
								b.Background(hoverWash(tk))
							}
						}
						if tk.Sketch {
							if on {
								skOutline(b, 8, withAlpha(onlvlInk.bright, 0.62), 1.4, skSeed("onlvl"+itoa(i)))
							} else {
								skOutline(b, 8, withAlpha(tk.Ink, 0.45), 1.2, skSeed("onlvl"+itoa(i)))
							}
						}
						b.Label(listenLevelNames[i])
						pressPose(b)
						b.Children(func() {
							fg := tk.Muted
							if on {
								fg = onlvlInk.text(tk)
							}
							text(c, listenLevelNames[i], design.SizeCaption, pickN(500, 700, on), fg)
						})
						if b.Clicked() {
							a.listenOnlineLevel = lv
							a.listenOnlineListScrollReset()
							c.Invalidate()
						}
					}
				})
				a.topicFilterButton(c, tk, ink, 1, a.listenTopic)
			})

			switch {
			case a.listenOnlineLoading && len(a.listenOnline) == 0:
				a.loadingPanel(c, tk, ink, "正在准备在线听力…",
					"从 speecher.org 读取分级目录；近期听过的录音与原文会缓存在本地，总量不超过 100 MB。")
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
				q := strings.ToLower(strings.TrimSpace(a.listenQuery))
				topic := a.listenTopic
				if topic == "all" {
					topic = ""
				}
				key := strings.ToLower(a.listenQuery) + "\x00" + topic + "\x00" + a.listenOnlineLevel
				if a.listenOnlineKey != key {
					a.listenOnlineKey = key
					a.listenOnlineAll = nil
					a.listenOnlineScroll.Y = 0
				}
				any := false
				for _, lv := range listenLevels {
					if lv == "" || (a.listenOnlineLevel != "" && lv != a.listenOnlineLevel) {
						continue
					}
					var idxs []int
					for i, l := range a.listenOnline {
						if l.Level != lv {
							continue
						}
						if topic != "" && l.Topic != topic {
							continue
						}
						if q != "" && !strings.Contains(strings.ToLower(l.Title), q) {
							continue
						}
						idxs = append(idxs, i)
					}
					if len(idxs) == 0 {
						continue
					}
					any = true
					a.listenOnlineSection(c, tk, ink, lv, idxs)
				}
				if !any {
					box := card(c, tk).FillWidth().Padding(28).Center().Gap(8)
					box.Children(func() {
						ui.Box(c).Size(46, 46).Radius(13).Center().Background(ink.tint).
							Children(func() {
								ui.Icon(c, lucide.Search()).FontSize(21).TextColor(ink.text(tk))
							})
						text(c, "没有找到匹配的听力", design.SizeHeadline, 600, tk.Text)
						text(c, "换一个关键词，或切到其他级别、主题看看。", design.SizeCaption, 400, tk.Faint)
						btn, clicked := tagButton(c, tk, "online-clear", "清除搜索和筛选", lucide.RotateCcw())
						_ = btn
						if clicked {
							a.listenQuery = ""
							a.listenTopic = ""
							a.listenOnlineLevel = ""
							a.listenOnlineKey = ""
							a.listenOnlineAll = nil
							c.Invalidate()
						}
					})
				}
			}

			ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
				text(c, "录音、原文与理解题来自 speecher.org，在线播放；用过的会缓存在本地，总量不超过 100 MB，一个月未用会自动清理。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "播放页里可以切换英音 / 美音、答题并查看原文翻译。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
	if a.topicOpen == 1 {
		a.topicSheet(c, tk, ink)
	}
}

// listenOnlineListScrollReset clears the reveal state of level groups when
// the filter changes, so every group opens with its first eight rows.
func (a *App) listenOnlineListScrollReset() {
	a.listenOnlineAll = nil
}

// listenOnlineSection is one level's heading, description, progress and
// list of recordings. The list shows eight rows at a time and offers
// 加载剩余 N 条 for the rest, like every other list in the app.
func (a *App) listenOnlineSection(c *ui.Context, tk design.Palette, ink listenInk, level string, idxs []int) {
	ink = levelInk(tk, level)
	total, heard, done := a.listenOnlineStats(level)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Height(30).PaddingX(10).Radius(9).Center().Shrink(0).
				Background(ink.tint).Children(func() {
				text(c, strings.ToUpper(level), 12, 700, ink.text(tk))
			})
			text(c, listenLevelNamesFull[level], design.SizeHeadline, 650, tk.Text)
			text(c, itoa(total)+" 段录音", design.SizeCaption, 500, tk.Faint)
			ui.Spacer(c).Grow(1)
			stat := "已收听 " + itoa(heard) + " / " + itoa(total) +
				" · 已完成 " + itoa(done) + " / " + itoa(total)
			text(c, stat, design.SizeMicro, 600, pick(tk.Success, tk.Faint, heard > 0 || done > 0))
		})
		if desc := listenLevelDescs[level]; desc != "" {
			text(c, desc, design.SizeCaption, 400, tk.Muted)
		}
		show := len(idxs)
		if !a.listenOnlineAll[level] && show > 8 {
			show = 8
		}
		list := card(c, tk).FillWidth().Padding(6).Gap(1)
		list.Children(func() {
			for n, idx := range idxs[:show] {
				n, idx := n, idx
				l := a.listenOnline[idx]
				row := ui.ButtonBase(c).Key("onl:" + l.Slug).FillWidth().Height(62).
					PaddingX(12).Radius(9).Row().AlignItems(ui.Center).Gap(12).
					Cursor(ui.CursorPointer)
				// The lesson the learner last opened is marked on the shelf too,
				// so returning to the list still shows where they left off.
				cur := a.listenBook == listenBookOnline && a.listenLesson == idx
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
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							text(c, l.Title, design.SizeBody, 600, tk.Text).
								MaxLines(1).Ellipsis("…")
						})
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							meta := clockOf(time.Duration(l.Secs*float64(time.Second))) +
								" · " + itoa(l.Questions) + " 题"
							text(c, meta, design.SizeMicro, 400, tk.Faint)
							if a.Prog.Settings.ListenDone[l.Slug] {
								text(c, "已完成", 10, 600, tk.Success)
							} else if a.Prog.Settings.ListenHeard[l.Slug] {
								text(c, "已收听", 10, 600, ink.text(tk))
							}
						})
					})
					if cur {
						ui.Icon(c, lucide.Check()).FontSize(16).TextColor(ink.text(tk))
					} else {
						ui.Icon(c, lucide.CirclePlay()).FontSize(16).TextColor(tk.Faint)
					}
				})
				a.moreReveal(c, row, n, 8)
				if row.Clicked() {
					a.listenOpen(listenBookOnline, idx)
					c.Invalidate()
				}
			}
		})
		if show < len(idxs) {
			more := ui.Row(c).FillWidth().Center().PaddingTop(4)
			more.Children(func() {
				btn, clicked := tagButton(c, tk, "online-more:"+level,
					"加载剩余 "+itoa(len(idxs)-show)+" 条", lucide.ChevronDown())
				_ = btn
				if clicked {
					if a.listenOnlineAll == nil {
						a.listenOnlineAll = map[string]bool{}
					}
					a.listenOnlineAll[level] = true
					a.moreAt = time.Now()
					c.Invalidate()
				}
			})
		}
	})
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
	a.listenFinishAt = time.Time{}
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
	a.listenQuizCheckedAt = time.Time{}
	a.Prog.Settings.ListenBook = book
	a.Prog.Settings.ListenLesson = idx
	a.save()
	a.listenProgDone.Store(0)
	a.listenProgTotal.Store(0)
	a.listenProgAnim = 0
	a.listenProgAt = time.Now()
	a.listenFinishAt = time.Time{}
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

// applyTimelineAt writes a follow timeline's line starts onto subtitles
// that have no timestamps of their own, so the current sentence and the
// word-by-word wash agree with the voice, title included.
func applyTimelineAt(lines []listening.Line, tl *followTimeline) {
	if tl == nil || len(lines) == 0 {
		return
	}
	if len(tl.LineStarts) < len(lines)+1 {
		return
	}
	prev := time.Duration(0)
	for i := range lines {
		a, b := tl.LineStarts[i], tl.LineStarts[i+1]
		if a < b && a < len(tl.Words) {
			at := tl.Words[a].Start
			if at < prev {
				at = prev
			}
			lines[i].At = at
			prev = at
		} else {
			lines[i].At = prev
		}
	}
}

// openListenAudioBytes opens an mp3 that was fetched into memory, so an
// online recording plays without ever being written to disk.
func openListenAudioBytes(data []byte) (*audio.Player, error) {
	p, err := audio.OpenStream(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	p.SetPreservesPitch(true)
	return p, nil
}

// ensureImportAudio builds one audio file for an imported article: every
// sentence is turned into speech by speecher's TTS endpoint, then the
// pieces are joined into the article's own audio.mp3 under 导入文章/<id>/.
// That file is the learner's offline copy and is listed in 离线内容.
func ensureImportAudio(ctx context.Context, imp listening.Imported, on func(done, total int64)) (string, error) {
	dst := listening.ImportAudioPath(imp.ID)
	if dst == "" {
		return "", errors.New("没有听力数据目录")
	}
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 {
		cache.Touch(dst)
		return dst, nil
	}
	if len(imp.Sentences) == 0 {
		return "", errors.New("这篇文章没有句子")
	}
	parts := make([][]byte, len(imp.Sentences))
	for i, s := range imp.Sentences {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		data, err := speecher.TTSAudioData(ctx, s, "en-us")
		if err != nil {
			return "", err
		}
		parts[i] = data
		if on != nil {
			on(int64(i+1), int64(len(imp.Sentences)))
		}
	}
	if err := speecher.WriteJoinedMP3(dst, parts); err != nil {
		return "", err
	}
	cache.EnforceSoon()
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
			a.deliverListen(listenLoaded{gen: gen, err: "朗读语音没有生成：" + a.speecherError(err)})
			return
		}
		p, err := openListenAudio(path)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "音频读不出来：" + err.Error()})
			return
		}
		dur := p.Duration()
		a.deliverListen(listenLoaded{gen: gen, player: p, duration: dur})
		// The article's speech is synthesised sentence by sentence into one
		// file, so the gaps between sentences are what tell the timed lines
		// where each sentence begins and ends.
		var env []float32
		if raw, rerr := os.ReadFile(path); rerr == nil {
			env = speechEnvelope(raw)
		}
		tl := buildFollowTimeline(imp.Sentences, env, dur)

		// The English article is already in hand, so its subtitles go up
		// before any translation work. Saved Chinese comes with them; the
		// rest is filled in quietly and swapped under the reader later.
		zh := make([]string, len(imp.Sentences))
		copy(zh, imp.Chinese)
		makeLines := func() []listening.Line {
			lines := make([]listening.Line, len(imp.Sentences))
			for i, s := range imp.Sentences {
				lineZh := ""
				if i < len(zh) {
					lineZh = zh[i]
				}
				lines[i] = listening.Line{Text: s, Chinese: lineZh}
			}
			if tl != nil {
				applyTimelineAt(lines, tl)
			} else {
				alignListenLines(lines, dur)
			}
			return lines
		}
		a.deliverListen(listenLoaded{gen: gen, lines: makeLines(), follow: tl, textDone: true})
		need := false
		for i := range zh {
			if strings.TrimSpace(zh[i]) == "" {
				need = true
				break
			}
		}
		if need {
			go func() {
				tctx, tcancel := context.WithTimeout(context.Background(), 45*time.Second)
				got := dictionary.TranslateLines(tctx, imp.Sentences)
				tcancel()
				for i := range zh {
					if strings.TrimSpace(zh[i]) == "" && i < len(got) && got[i] != "" {
						zh[i] = got[i]
					}
				}
				if a.listenGen != gen {
					return
				}
				_, _ = listening.SaveImportTranslations(imp.ID, zh)
				a.deliverListen(listenLoaded{
					gen: gen, lines: makeLines(), follow: tl, textDone: true, translationUpdate: true,
				})
			}()
		}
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
		// The transcript and the recording travel together: starting both now
		// means opening a lesson waits for the slower one, not for their sum.
		var (
			lesson speecher.Lesson
			lerr   error
			data   []byte
			derr   error
			wg     sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			lesson, lerr = speecher.FetchLesson(ctx, l.Slug)
		}()
		go func() {
			defer wg.Done()
			data, derr = speecher.ListeningAudioData(ctx, l.Slug, accent, func(done, total int64) {
				a.listenProgDone.Store(done)
				if total > 0 {
					a.listenProgTotal.Store(total)
				}
			})
		}()
		wg.Wait()
		if lerr != nil {
			a.addCheckRetry(lerr, func() {
				if a.screen == ScreenListening && a.listenBook == listenBookOnline && a.listenLesson == idx && a.listenGen == gen {
					a.listenOpenOnline(idx, pos)
				}
			})
			a.deliverListen(listenLoaded{gen: gen, err: "没有拿到这篇听力：" + a.speecherError(lerr)})
			return
		}
		if derr != nil {
			a.addCheckRetry(derr, func() {
				if a.screen == ScreenListening && a.listenBook == listenBookOnline && a.listenLesson == idx && a.listenGen == gen {
					a.listenOpenOnline(idx, pos)
				}
			})
			a.deliverListen(listenLoaded{gen: gen, err: "录音没有加载下来：" + a.speecherError(derr)})
			return
		}
		p, err := openListenAudioBytes(data)
		if err != nil {
			a.deliverListen(listenLoaded{gen: gen, err: "录音读不出来：" + err.Error()})
			return
		}
		// The accent may have been switched while this fetch was in flight.
		if a.listenGen != gen {
			p.Close()
			return
		}
		if a.Prog.Settings.ListenHeard == nil || !a.Prog.Settings.ListenHeard[l.Slug] {
			a.markListenOnline(l.Slug, false)
		}
		dur := p.Duration()
		a.deliverListen(listenLoaded{gen: gen, player: p, duration: dur})

		// Show the English transcript and the questions as soon as the
		// recording is ready. The Chinese half is a silent follow-up, so a
		// slow translation never leaves the learner staring at a loading
		// card while the sentences are already known.
		sentences := speecher.SplitSentences(lesson.Body)
		zh := make([]string, len(sentences))
		// Align the sentences with the recording's loudness envelope: the
		// clip goes straight into the first sentence, and the pauses between
		// sentences tell the word clock where each one really starts.
		env := speechEnvelope(data)
		tl := buildFollowTimeline(sentences, env, dur)
		makeLines := func() []listening.Line {
			lines := make([]listening.Line, len(sentences))
			for i, s := range sentences {
				lineZh := ""
				if i < len(zh) {
					lineZh = zh[i]
				}
				lines[i] = listening.Line{Text: s, Chinese: lineZh}
			}
			applyTimelineAt(lines, tl)
			return lines
		}
		a.deliverListen(listenLoaded{
			gen: gen, lines: makeLines(), follow: tl, textDone: true, quiz: lesson.Questions,
		})
		go func() {
			tctx, tcancel := context.WithTimeout(context.Background(), 45*time.Second)
			got := dictionary.TranslateLines(tctx, sentences)
			tcancel()
			if a.listenGen != gen {
				return
			}
			copy(zh, got)
			a.deliverListen(listenLoaded{
				gen: gen, lines: makeLines(), follow: tl, textDone: true, translationUpdate: true,
			})
		}()
	}()
}

// listenAccentChip toggles the online recording between British and
// American. The subtitles, quiz and place in the lesson stay exactly where
// they are: only the audio is replaced, at the same playhead, so the switch
// is quick and never redraws the page.
func (a *App) listenAccentChip(c *ui.Context, tk design.Palette, ink listenInk) {
	label := "英音"
	if a.listenAccent == "us" {
		label = "美音"
	}
	if a.listenAccentBusy {
		label = "切换中…"
	}
	b := tap(c).Key("listen-accent").Height(30).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
		Background(tk.Well)
	if b.Hovered() && !a.listenAccentBusy {
		b.Background(b.AnimateColor("bg", hoverWash(tk), design.Cross))
	}
	if tk.Sketch {
		skOutline(b, 9, withAlpha(tk.Ink, 0.42), 1.35, skSeed("listen-accent")+1.9)
	}
	b.Label("切换口音")
	smallTip(c, tk, b, "切换英音 / 美音")
	pressPose(b)
	b.Children(func() {
		if a.listenAccentBusy {
			spinner(c, tk, ink.text(tk), 12)
		} else {
			ui.Icon(c, lucide.Languages()).FontSize(12).TextColor(ink.text(tk))
		}
		text(c, label, design.SizeMicro, 600, tk.Text)
	})
	if !b.Clicked() || a.listenAccentBusy {
		return
	}
	prev, next := "gb", "us"
	if a.listenAccent == "us" {
		prev, next = "us", "gb"
	}
	if a.listenBook == listenBookOnline && a.listenPlayer != nil {
		pos := a.listenPlayer.Position()
		play := a.listenPlayer.Playing()
		if play {
			a.listenPlayer.Pause()
		}
		slug := ""
		if a.listenLesson >= 0 && a.listenLesson < len(a.listenOnline) {
			slug = a.listenOnline[a.listenLesson].Slug
		}
		texts := make([]string, len(a.listenLines))
		for i, l := range a.listenLines {
			texts[i] = l.Text
		}
		a.listenAccent = next
		a.listenAccentBusy = true
		a.listenAccentGen++
		gen := a.listenAccentGen
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			data, err := speecher.ListeningAudioData(ctx, slug, next, nil)
			if err != nil {
				a.listenAccentCh <- listenAccentResult{gen: gen, accent: prev, pos: pos, play: play,
					err: a.speecherError(err)}
				return
			}
			p, err := openListenAudioBytes(data)
			if err != nil {
				a.listenAccentCh <- listenAccentResult{gen: gen, accent: prev, pos: pos, play: play,
					err: "录音读不出来：" + err.Error()}
				return
			}
			dur := p.Duration()
			var tl *followTimeline
			if len(texts) > 0 {
				tl = buildFollowTimeline(texts, speechEnvelope(data), dur)
			}
			a.listenAccentCh <- listenAccentResult{gen: gen, accent: next, player: p,
				duration: dur, follow: tl, pos: pos, play: play}
		}()
		c.Invalidate()
		return
	}
	a.listenAccent = next
	if a.listenBook == listenBookOnline && a.listenLoading {
		// The first recording is still arriving: restart it for the new
		// accent while the loading card stays on screen.
		a.listenOpenOnline(a.listenLesson, a.listenPos)
	}
	c.Invalidate()
}

// applyListenAccent puts the newly fetched accent on the open player
// without touching the lines, quiz or scroll position.
func (a *App) applyListenAccent(c *ui.Context, r listenAccentResult) {
	if r.gen != a.listenAccentGen {
		if r.player != nil {
			r.player.Close()
		}
		return
	}
	a.listenAccentBusy = false
	if r.err != "" {
		if r.accent != "" {
			a.listenAccent = r.accent
		}
		if old := a.listenPlayer; old != nil {
			if r.pos > 0 && r.pos < a.listenDuration {
				old.Seek(r.pos)
			}
			if r.play {
				old.Play()
			}
		}
		a.noteNow("口音切换没有成功，继续使用原来的录音")
		c.Invalidate()
		return
	}
	if r.player == nil {
		c.Invalidate()
		return
	}
	if old := a.listenPlayer; old != nil {
		old.Close()
	}
	p := r.player
	p.SetPreservesPitch(true)
	p.SetSpeed(a.listenSpeed)
	p.OnEnd(func() { a.listenEnded.Store(true) })
	a.listenPlayer = p
	a.listenDuration = r.duration
	a.listenPos = r.pos
	if len(a.listenLines) > 0 {
		// The other accent runs a different length and its own pauses;
		// re-align the words with the new recording so the highlight stays
		// with the voice.
		if r.follow != nil {
			a.listenFollowTL = r.follow
			applyTimelineAt(a.listenLines, r.follow)
		} else {
			a.listenFollowTL = nil
			alignListenLines(a.listenLines, r.duration)
		}
		a.listenScrollLine = -1
	}
	if r.pos > 0 && r.pos < r.duration {
		p.Seek(r.pos)
	}
	if r.accent != "" {
		a.listenAccent = r.accent
	}
	if r.play {
		p.Play()
	}
	c.Invalidate()
}

// ---- quiz inline beneath the subtitles -----------------------------------

// listenQuizJump is the header's one-gesture route from the transcript to
// 听力理解. It sits right beside the accent chip, left of it, so the two
// reading aids share one row; the page itself owns the outer scrollbar and
// this button aims it at the quiz heading measured on the previous frame.
func (a *App) listenQuizJump(c *ui.Context, tk design.Palette, ink listenInk) {
	if len(a.listenQuiz) == 0 {
		return
	}
	b := tap(c).Key("listen-quiz-jump").Height(30).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := tk.Well
	if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutline(b, 8, withAlpha(tk.Ink, 0.42), 1.35, skSeed("listen-quiz-jump")+2.1)
	}
	b.Label("听力理解")
	smallTip(c, tk, b, "直达听力理解")
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.ArrowDown()).FontSize(12).TextColor(ink.text(tk))
		text(c, "听力理解", design.SizeMicro, 600, tk.Text)
	})
	if b.Clicked() && a.listenQuizY > 0 {
		target := a.listenPlayScroll.Y + a.listenQuizY - a.listenPlayBox.Y - 12
		a.listenPlayScroll.ScrollTo(0, max(0, target), design.Settle)
		c.Invalidate()
	}
}

// listenQuizInline is the comprehension check under an online lesson's
// subtitles. It sits in the page's own scroll, so that scrolling down from
// the recording and transcript arrives at the questions without a sheet
// covering either. Every question has to be answered before 查看答案 opens;
// each lesson is checked once, marks right and wrong where they were picked,
// and can then be tried again.
func (a *App) listenQuizInline(c *ui.Context, tk design.Palette, ink listenInk) {
	qs := a.listenQuiz
	if len(qs) == 0 {
		return
	}
	right, answered := 0, 0
	for i, q := range qs {
		if i < len(a.listenQuizSel) && a.listenQuizSel[i] >= 0 {
			answered++
			if a.listenQuizSel[i] == q.Correct {
				right++
			}
		}
	}
	quiz := ui.Column(c).FillWidth().Gap(10)
	quiz.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(10).Center().Shrink(0).Background(ink.tint).
				Children(func() {
					ui.Icon(c, lucide.ListChecks()).FontSize(16).TextColor(ink.text(tk))
				})
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				text(c, "听力理解", design.SizeHeadline, 700, tk.Text)
				text(c, "共 "+itoa(len(qs))+" 题 · 全部选好后查看答案，可重新作答",
					design.SizeMicro, 400, tk.Faint)
			})
			if a.listenQuizChecked {
				pill(c, tk, "答对 "+itoa(right)+" / "+itoa(len(qs)),
					lucide.CircleCheck(), tk.Success, tk.SuccessTint)
			} else {
				text(c, "已答 "+itoa(answered)+" / "+itoa(len(qs)),
					design.SizeCaption, 500, tk.Faint)
			}
		})

		box := card(c, tk).FillWidth().Padding(18).Gap(18)
		box.Children(func() {
			for qi, q := range qs {
				qi, q := qi, q
				sel := -1
				if qi < len(a.listenQuizSel) {
					sel = a.listenQuizSel[qi]
				}
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
						ui.Box(c).Width(26).Height(24).Radius(8).Center().Shrink(0).
							Background(ink.tint).Children(func() {
							text(c, fmt.Sprintf("%02d", qi+1), 10, 700, ink.text(tk))
						})
						text(c, q.Prompt, design.SizeBody, 600, tk.Text).Grow(1).Basis(0)
					})
					ui.Column(c).FillWidth().Gap(6).PaddingLeft(36).Children(func() {
						for ci, choice := range q.Choices {
							ci, choice := ci, choice
							row := tap(c).Key(fmt.Sprintf("quiz:%d:%d", qi, ci)).
								FillWidth().Height(42).PaddingX(12).Radius(10).
								Row().AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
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
							if tk.Sketch {
								col := withAlpha(tk.Ink, 0.38)
								switch {
								case a.listenQuizChecked && ci == q.Correct:
									col = withAlpha(tk.Success, 0.78)
								case a.listenQuizChecked && chosen:
									col = withAlpha(tk.Error, 0.78)
								case chosen:
									col = withAlpha(ink.bright, 0.75)
								}
								skOutline(row, 10, col, 1.35, skSeed(fmt.Sprintf("quiz:%d:%d", qi, ci))+0.6)
							}
							pressPose(row)
							row.Children(func() {
								ui.Box(c).Size(24, 24).Radius(12).Center().Shrink(0).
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
											text(c, string(rune('A'+ci)), 10, 700,
												pick(tk.Muted, ink.text(tk), chosen))
										}
									})
								text(c, choice, design.SizeCaption, 500, fg).Grow(1).Basis(0)
							})
							if row.Clicked() && !a.listenQuizChecked {
								if qi >= len(a.listenQuizSel) {
									a.listenQuizSel = make([]int, len(qs))
									for j := range a.listenQuizSel {
										a.listenQuizSel[j] = -1
									}
								}
								a.listenQuizSel[qi] = ci
								c.Invalidate()
							}
						}
					})
				})
			}

			hairline(c, tk)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				if a.listenQuizChecked {
					msg := "答对 " + itoa(right) + " / " + itoa(len(qs))
					if right == len(qs) {
						msg = "全部答对 · 很好"
					}
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.Sparkles()).FontSize(14).TextColor(tk.Success)
						text(c, msg, design.SizeCallout, 650, tk.Text)
					})
					ui.Spacer(c).Grow(1)
					btn, clicked := tagButton(c, tk, "quiz-again", "重新作答", lucide.RotateCcw())
					_ = btn
					if clicked {
						for i := range a.listenQuizSel {
							a.listenQuizSel[i] = -1
						}
						a.listenQuizChecked = false
						a.listenQuizCheckedAt = time.Time{}
						c.Invalidate()
					}
				} else {
					if answered < len(qs) {
						text(c, "还有 "+itoa(len(qs)-answered)+" 题没选，全部选好后再查看答案",
							design.SizeCaption, 500, tk.Faint)
					} else {
						text(c, "全部选好了，可以查看答案", design.SizeCaption, 500, tk.Faint)
					}
					ui.Spacer(c).Grow(1)
					btn, clicked := primary(c, tk, "查看答案", answered == len(qs))
					_ = btn
					if clicked && answered == len(qs) {
						a.listenQuizChecked = true
						a.listenQuizCheckedAt = time.Now()
						if a.listenBook == listenBookOnline && a.listenLesson >= 0 &&
							a.listenLesson < len(a.listenOnline) {
							a.markListenOnline(a.listenOnline[a.listenLesson].Slug, true)
						}
						c.Invalidate()
					}
				}
			})
		})
	})
	a.listenQuizY = quiz.Bounds().Y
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
	}
	a.listenQuizChecked = false
	a.listenQuizCheckedAt = time.Time{}
	sentences := speecher.SplitSentences(lesson.Body)
	a.listenLines = make([]listening.Line, len(sentences))
	for i, s := range sentences {
		a.listenLines[i] = listening.Line{Text: s}
	}
	alignListenLines(a.listenLines, 55*time.Second)
	a.listenDuration = 55 * time.Second
	a.listenPos = 8 * time.Second
	a.listenLoading = false
	a.listenErr = ""
}
