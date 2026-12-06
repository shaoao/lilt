package views

import (
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/online"
)

// 在线词库 is the shelf the network has rather than the binary: every book
// TypeWords publishes, listed with what a learner chooses by — what it is,
// how hard, how long — and opened or kept one at a time.
//
// A book that is opened is written to the online cache and read by the same
// loader as the built-in shelf, so its lessons, its schedule and its progress
// are the ones every other book uses. Downloading writes the same file into
// the learner's own folder; the two are the same book, and the copy wins.

// onlineRowHeight is one book's row. Fixed, because a list of two hundred
// rows should scroll like a list, not like a page that keeps measuring.
const onlineRowHeight = 88

// openOnlineShelf opens the panel and starts reading the list the first time
// it is asked for.
func (a *App) openOnlineShelf(c *ui.Context) {
	a.onlineOpen = true
	a.onlineAt = ui.ListState{}
	if !a.onlineReady && !a.onlineLoading {
		a.startOnlineIndex()
	}
	c.Invalidate()
}

// startOnlineIndex reads the shelf list off the frame. It is restarted by the
// refresh control, which is how a book added to the folder after a release
// shows up without relaunching the app.
func (a *App) startOnlineIndex() {
	if a.onlineLoading {
		return
	}
	a.onlineLoading = true
	a.onlineErr = ""
	cache := ""
	if dir := domain.OnlineBookDir(); dir != "" {
		cache = dir + "/index.json"
	}
	go func() {
		idx, err := online.FetchIndex(cache)
		msg := ""
		if err != nil {
			msg = "连不上在线词库，检查网络后再试一次。"
		}
		select {
		case a.onlineIdxCh <- onlineIndexResult{idx: idx, err: msg}:
		default:
		}
	}()
}

// pollOnline folds whatever the network has finished into the view. It runs
// once a frame while the panel is open, and asks for another frame while a
// fetch is still out.
func (a *App) pollOnline(c *ui.Context) {
	select {
	case r := <-a.onlineIdxCh:
		a.onlineLoading = false
		if r.err != "" {
			a.onlineErr = r.err
		} else {
			a.onlineShelf, a.onlineReady, a.onlineErr = r.idx, true, ""
		}
	default:
	}
	if a.onlineLoading {
		c.After(120 * time.Millisecond)
	}

	select {
	case r := <-a.onlineBookCh:
		a.onlineBusy = ""
		a.applyOnlineBook(r)
	default:
	}
	if a.onlineBusy != "" {
		c.After(120 * time.Millisecond)
	}
}

// startOnlineBook fetches one book for a tap. The tap says what to do with
// it when it arrives, so the buttons stay usable while it is on its way.
func (a *App) startOnlineBook(b online.Book, action string) {
	if a.onlineBusy != "" {
		return
	}
	a.onlineBusy, a.onlineAction = b.ID, action
	a.onlineNote = ""
	go func() {
		body, err := online.FetchBook(b.Path)
		msg := ""
		if err != nil {
			msg = "这本书没有读下来，稍后再试。"
		}
		select {
		case a.onlineBookCh <- onlineBookResult{id: b.ID, action: action, body: body, err: msg}:
		default:
		}
	}()
}

// applyOnlineBook stores the book and then does what its tap asked.
func (a *App) applyOnlineBook(r onlineBookResult) {
	if r.err != "" {
		a.onlineNote, a.onlineNoteAt = r.err, time.Now()
		return
	}
	switch r.action {
	case "download":
		if err := online.Store(domain.UserBookDir(), r.id, r.body); err != nil {
			a.onlineNote, a.onlineNoteAt = "下载没有写进词库目录。", time.Now()
			return
		}
		domain.SetUserBookDir(domain.UserBookDir())
		a.onlineNote, a.onlineNoteAt = "已下载，离线也能学。", time.Now()
	case "learn":
		if err := online.Store(domain.OnlineBookDir(), r.id, r.body); err != nil {
			a.onlineNote, a.onlineNoteAt = "这本书没有存下来，稍后再试。", time.Now()
			return
		}
		domain.SetOnlineBookDir(domain.OnlineBookDir())
		a.openOnlineBook(r.id)
	}
}

// openOnlineBook starts, or continues, a book that is now on the shelf.
func (a *App) openOnlineBook(id string) {
	if _, ok := domain.DictByID(id); !ok {
		a.onlineNote, a.onlineNoteAt = "这本书还没有加载进来。", time.Now()
		return
	}
	a.onlineOpen = false
	a.onlineQuery = ""
	a.onlineCat = ""
	a.Prog.Settings.Book = id
	a.save()
	a.homeScroll = ui.ScrollState{}
	a.booksScroll = ui.ScrollState{}

	next := a.Prog.NextLessonIn(id)
	if next == "" {
		if ls := domain.LessonsIn(id); len(ls) > 0 {
			next = ls[0].ID
		}
	}
	if next != "" {
		a.startLesson(next)
	}
}

// onlinePanel is the window over the books page. It is built like the whole
// word list: a frost, then a sheet on a layer of its own, so the sheet keeps
// its surface instead of being blurred by the frost under it.
func (a *App) onlinePanel(c *ui.Context, tk design.Palette) {
	if !a.onlineOpen {
		return
	}
	if !a.onlineReady && !a.onlineLoading && a.onlineErr == "" {
		// The panel can be opened by the harness as well as by its button;
		// either way the first frame is what asks for the list.
		a.startOnlineIndex()
	}
	a.pollOnline(c)
	close := func() {
		a.onlineOpen = false
		a.onlineQuery = ""
		a.lookupOn = false
	}
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		back.OnClick(close)
	})
	ui.Overlay(c, func() {
		sheet := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			PassThrough()
		sheet.Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(36).DragWindow()
			winW, winH := c.Size()
			panelW := min(max(winW-64, 680), 980)
			panelH := min(max(winH-72, 500), 880)
			panel := ui.Column(c).Width(panelW).Height(panelH).Radius(design.RadiusPanel).
				Background(tk.Surface).Border(1, tk.Border).
				Shadow(0, 30, 80, -30, ui.RGBA(0, 0, 0, 0.45)).Modal()
			panel.OnClick(func() {})
			panel.ClipInset(0, 0, 0, 0, design.RadiusPanel)
			design.Enter(c, panel, "onlineshelf", ui.Pose{Y: 16, Scale: 0.97, Fade: 1}, design.Settle)
			panel.Children(func() {
				a.onlineHead(c, tk, close)
				a.onlineBody(c, tk)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
	})
}

// onlineHead is the panel's title, its numbers, the search field, and the
// category the list is narrowed to.
func (a *App) onlineHead(c *ui.Context, tk design.Palette, close func()) {
	ui.Column(c).Shrink(0).Padding(20, 20, 10, 20).Gap(12).Children(func() {
		titleRow := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
		// The title row is a drag region: with the window's own bar hidden,
		// a panel that covers the page must not take the window's handle
		// away. The buttons inside it still take their clicks.
		titleRow.DragWindow()
		titleRow.Children(func() {
			ui.Box(c).Size(34, 34).Radius(11).Center().Background(tk.Well).Children(func() {
				ui.Icon(c, lucide.Globe()).FontSize(17).TextColor(tk.Text)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "在线词库", design.SizeHeadline, 700, tk.Text)
				line := "从 typewords.cc 同步 · 打开即学，进度和内置词书共用"
				if a.onlineReady {
					line = formatCount(a.onlineShelf.Total) + " 本 · " +
						formatCount(a.onlineShelf.Words) + " 词 · " +
						formatBytes(a.onlineShelf.Bytes) + " · 来自 TypeWords"
				}
				text(c, line, design.SizeCaption, 400, tk.Faint).SingleLine().NoWrap()
			})
			if _, clicked := iconButton(c, tk, lucide.RefreshCw(), 15, 30, tk.Muted); clicked {
				a.onlineReady = false
				a.startOnlineIndex()
			}
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.SearchField(c, &a.onlineQuery).Grow(1).Height(36).
				Placeholder("搜索词书、考试或标签").Label("搜索在线词库")
			if a.onlineNote != "" && time.Since(a.onlineNoteAt) < 4*time.Second {
				text(c, a.onlineNote, design.SizeMicro, 500, tk.Muted).SingleLine().NoWrap()
			}
		})

		// The categories arrive in the index's own order, which is the order
		// someone reads an exam shelf in.
		cats := append([]string{"全部"}, a.onlineCategories()...)
		current := 0
		for i, cat := range cats {
			if cat == a.onlineCat {
				current = i
			}
		}
		if chosen, picked := a.onlineCatRow(c, tk, cats, current); picked {
			if chosen == 0 {
				a.onlineCat = ""
			} else {
				a.onlineCat = cats[chosen]
			}
			a.onlineAt = ui.ListState{}
		}
	})
}

// onlineCatRow is the category filter, wrapped so a narrow window keeps every
// category on screen instead of hiding the ones at the end.
func (a *App) onlineCatRow(c *ui.Context, tk design.Palette, cats []string, current int) (int, bool) {
	chosen, picked := current, false
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for i, label := range cats {
			sel := i == current
			b := ui.ButtonBase(c).Key("ocat" + label).Height(26).PaddingX(11).Radius(13).
				Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			b.Label(label)
			bg, fg, weight := tk.Well, tk.Muted, 500
			if sel {
				bg, fg, weight = tk.Ink, tk.InkText, 600
			} else if b.Hovered() {
				bg = tk.Raised
			}
			b.Background(b.AnimateColor("bg", bg, design.Cross))
			pressPose(b)
			b.Children(func() {
				text(c, label, design.SizeMicro, weight, fg)
			})
			if b.Clicked() && !sel {
				chosen, picked = i, true
			}
		}
	})
	return chosen, picked
}

// onlineCategories is every category in the shelf, once, in the order it
// first appears.
func (a *App) onlineCategories() []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range a.onlineShelf.Books {
		if b.Category == "" || seen[b.Category] {
			continue
		}
		seen[b.Category] = true
		out = append(out, b.Category)
	}
	return out
}

// onlineBody is the list of books, or the state of the fetch when there is no
// list to show yet.
func (a *App) onlineBody(c *ui.Context, tk design.Palette) {
	if !a.onlineReady {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(10).Children(func() {
				if a.onlineLoading {
					spin := ui.Box(c).Size(26, 26)
					rot := spin.Keyframes("spin", []ui.Keyframe{
						{Value: 0},
						{At: 900 * time.Millisecond, Value: 360, Ease: ui.Linear},
					}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
					spin.Rotate(rot).Children(func() {
						ui.Icon(c, lucide.LoaderCircle()).FontSize(24).TextColor(tk.Faint)
					})
					text(c, "正在从 CDN 读词库…", design.SizeCallout, 400, tk.Muted)
					text(c, "第一次打开会慢一点，之后会记住这份清单。",
						design.SizeMicro, 400, tk.Faint)
				} else {
					ui.Icon(c, lucide.WifiOff()).FontSize(22).TextColor(tk.Faint)
					text(c, "在线词库没有读下来", design.SizeCallout, 500, tk.Text)
					if a.onlineErr != "" {
						text(c, a.onlineErr, design.SizeMicro, 400, tk.Faint)
					}
					if btn, clicked := primaryAt(c, tk, "再试一次", true, 38); clicked {
						_ = btn
						a.startOnlineIndex()
					}
				}
			})
		})
		return
	}

	books := a.filteredOnlineBooks()
	if len(books) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的词书", design.SizeCallout, 400, tk.Faint)
		})
		return
	}

	ui.Box(c).Padding(18, 6, 6, 20).Shrink(0).Children(func() {
		text(c, "找到 "+itoa(len(books))+" 本", design.SizeMicro, 400, tk.Faint)
	})
	ui.List(c, &a.onlineAt, len(books), func(i int) {
		a.onlineRow(c, tk, books[i])
	}).Grow(1).Basis(0).Padding(0, 12)
	ui.Box(c).Shrink(0).Padding(0, 20, 14, 20).Children(func() {
		text(c, "学习 = 从 CDN 加载并记住进度；下载 = 存进本地词库，离线也能学。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// filteredOnlineBooks narrows the shelf by the query and the category, and
// puts the books a learner can actually start with at the top: the whole
// shelf ordered by difficulty first, then by how much it holds, so 入门 is
// not buried under GRE.
func (a *App) filteredOnlineBooks() []online.Book {
	q := strings.ToLower(strings.TrimSpace(a.onlineQuery))
	out := make([]online.Book, 0, len(a.onlineShelf.Books))
	for _, b := range a.onlineShelf.Books {
		if a.onlineCat != "" && b.Category != a.onlineCat {
			continue
		}
		if q != "" {
			hay := strings.ToLower(b.Name + " " + b.Desc + " " + b.Category + " " +
				strings.Join(b.Tags, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return out[i].Level < out[j].Level
		}
		return out[i].Words > out[j].Words
	})
	return out
}

// onlineRow is one book: what it is, what it asks, and the two ways in.
func (a *App) onlineRow(c *ui.Context, tk design.Palette, b online.Book) {
	row := ui.Row(c).Key("ob"+b.ID).FillWidth().Height(onlineRowHeight).
		Padding(0, 10).Gap(12).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(tk.Well)
	}
	row.Radius(12)

	learned := false
	if d, ok := domain.DictByID(b.ID); ok {
		if done, total, _ := a.Prog.DictProgress(d); done > 0 && done >= total {
			learned = true
		}
	}
	downloaded := online.Has(domain.UserBookDir(), b.ID)
	studying := a.Prog.Settings.Book == b.ID

	row.Children(func() {
		// The spine: the first character, so a wall of rows is told apart
		// before it is read.
		ui.Box(c).Size(42, 42).Radius(12).Center().Shrink(0).Background(tk.Well).
			Children(func() {
				text(c, initial(b.Name), 15, 700, tk.Text)
			})

		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, b.Name, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
				if studying {
					chip(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
				}
				if downloaded {
					chip(c, tk, "已下载", lucide.HardDriveDownload(), tk.Muted, tk.Well)
				} else if learned {
					chip(c, tk, "已学过", nil, tk.Muted, tk.Well)
				}
			})
			desc := b.Desc
			if desc == "" {
				desc = b.Category
			}
			if desc != "" {
				text(c, desc, design.SizeCaption, 400, tk.Muted).SingleLine().
					Ellipsis("…")
			}
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				chip(c, tk, b.Difficulty, nil, tk.Muted, tk.Well)
				meta := formatCount(b.Words) + " 词 · " + formatBytes(b.Bytes)
				if b.Category != "" {
					meta = b.Category + " · " + meta
				}
				if b.Updated != "" {
					meta += " · 更新 " + b.Updated
				}
				text(c, meta, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
			})
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
			if a.onlineBusy == b.ID {
				label := "加载中…"
				if a.onlineAction == "download" {
					label = "下载中…"
				}
				chip(c, tk, label, nil, tk.Muted, tk.Well)
				return
			}
			label := "学习"
			if studying || learned {
				label = "继续"
			}
			btn, clicked := primaryAt(c, tk, label, true, 32)
			btn.PaddingX(14)
			if clicked {
				if _, ok := domain.DictByID(b.ID); ok {
					// Already on the shelf: opening it is not a download.
					a.openOnlineBook(b.ID)
				} else {
					a.startOnlineBook(b, "learn")
				}
			}
			if !downloaded {
				dl, clicked := tagButton(c, tk, "odl"+b.ID, "", lucide.Download())
				dl.Label("下载 " + b.Name)
				smallTip(c, tk, dl, "下载到本地")
				if clicked {
					if _, ok := domain.DictByID(b.ID); ok && online.Has(domain.OnlineBookDir(), b.ID) {
						// Already cached from a lesson; download is just a
						// copy, with no second trip to the network.
						if err := copyCached(b.ID); err == nil {
							domain.SetUserBookDir(domain.UserBookDir())
							a.onlineNote, a.onlineNoteAt = "已下载，离线也能学。", time.Now()
						}
					} else {
						a.startOnlineBook(b, "download")
					}
				}
			}
		})
	})
}

// copyCached copies a book from the online cache into the learner's folder.
func copyCached(id string) error {
	src := domain.OnlineBookDir()
	dst := domain.UserBookDir()
	if src == "" || dst == "" {
		return errors.New("没有词库目录")
	}
	body, err := os.ReadFile(src + "/" + online.Filename(id))
	if err != nil {
		return err
	}
	return online.Store(dst, id, body)
}

func formatBytes(n int) string {
	if n <= 0 {
		return "未知"
	}
	const mb = 1024 * 1024
	if n >= mb {
		return itoa(n/mb) + "." + itoa((n%mb)*10/mb) + " MB"
	}
	return itoa(max(1, n/1024)) + " KB"
}

// formatCount writes a big number with thin thousands, the way a shelf of
// hundreds of thousands of words is read rather than counted.
func formatCount(n int) string {
	s := itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
