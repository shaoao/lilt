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
// how hard, how long — and opened, previewed or kept one at a time.
//
// A book that is opened is written to the online cache and read by the same
// loader as the built-in shelf, so its lessons, its schedule and its progress
// are the ones every other book uses. Downloading writes the same file into
// the learner's own folder; the two are the same book, and the copy wins.

// onlineRowHeight is one book's row. Fixed, because a list of two hundred
// rows should scroll like a list, not like a page that keeps measuring.
const onlineRowHeight = 84

// openOnlineShelf opens the panel and starts reading the list the first time
// it is asked for.
func (a *App) openOnlineShelf(c *ui.Context) {
	a.onlineOpen = true
	a.onlineAt = ui.ListState{}
	a.onlineTag = ""
	a.onlineFilterOpen = false
	a.onlineMenu = ""
	a.leavePreview()
	if !a.onlineReady && !a.onlineLoading {
		a.startOnlineIndex()
	}
	c.Invalidate()
}

// startOnlineIndex reads the shelf list off the frame. It is restarted by the
// refresh control, which is how a book added to the folder after a release
// shows up without relaunching the app.
func (a *App) startOnlineIndex() {
	a.onlineSpin++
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
		// A download reports how much has arrived; four frames a second
		// is enough for the ring to look like it is filling, and cheap
		// enough that a book of two megabytes stays smooth.
		c.After(70 * time.Millisecond)
	}
}

// startOnlineBook fetches one book for a tap. The tap says what to do with
// it when it arrives, so the buttons stay usable while it is on its way.
func (a *App) startOnlineBook(b online.Book, action string) {
	if a.onlineBusy != "" {
		return
	}
	a.onlineBusy, a.onlineAction = b.ID, action
	a.onlineProgDone.Store(0)
	a.onlineProgTotal.Store(0)
	go func() {
		body, err := online.FetchBookProgress(b.Path, func(done, total int64) {
			a.onlineProgDone.Store(done)
			a.onlineProgTotal.Store(total)
		})
		msg := ""
		if err != nil {
			msg = "没下载下来，稍后再试试。"
			if action == "learn" {
				msg = "这本书没有加载下来，稍后再试试。"
			}
			if action == "preview" {
				msg = "词表没有打开，稍后再试试。"
			}
		}
		select {
		case a.onlineBookCh <- onlineBookResult{id: b.ID, action: action, body: body, err: msg}:
		default:
		}
	}()
}

// applyOnlineBook stores the book and then does what its tap asked.
func (a *App) applyOnlineBook(r onlineBookResult) {
	if r.action == "preview" && r.id != a.onlinePreview {
		// The preview was closed, or another book was opened, while this
		// one was on its way.
		return
	}
	if r.err != "" {
		if r.action == "preview" {
			a.onlinePreviewErr = r.err
			return
		}
		a.setNote(r.err, false)
		return
	}
	switch r.action {
	case "download":
		if err := online.Store(domain.UserBookDir(), r.id, r.body); err != nil {
			a.setNote("没写进词库目录，稍后再试试。", false)
			return
		}
		domain.SetUserBookDir(domain.UserBookDir())
		a.setNote("已下载，离线也能学。", true)
	case "learn":
		if err := online.Store(domain.OnlineBookDir(), r.id, r.body); err != nil {
			a.setNote("这本书没有存下来，稍后再试试。", false)
			return
		}
		domain.SetOnlineBookDir(domain.OnlineBookDir())
		a.openOnlineBook(r.id)
	case "preview":
		words, err := online.ParseWords(r.body)
		if err != nil {
			a.onlinePreviewErr = "这本书的词表读不出来。"
			return
		}
		a.onlinePreviewWord = words
	}
}

// setNote is the one line the panel says about what just happened. It is
// said at the bottom of the sheet, not beside the search field, so an
// occasional failure never looks like part of the shelf.
func (a *App) setNote(s string, ok bool) {
	a.onlineNote, a.onlineNoteAt, a.onlineNoteOK = s, time.Now(), ok
}

// openOnlineBook starts, or continues, a book that is now on the shelf.
func (a *App) openOnlineBook(id string) {
	if _, ok := domain.DictByID(id); !ok {
		a.setNote("这本书还没有加载进来。", false)
		return
	}
	a.onlineOpen = false
	a.onlineQuery = ""
	a.onlineCat = ""
	a.onlineTag = ""
	a.onlineMenu = ""
	a.onlineFilterOpen = false
	a.leavePreview()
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

// leavePreview closes a book's word list and forgets its words.
func (a *App) leavePreview() {
	a.onlinePreview = ""
	a.onlinePreviewName = ""
	a.onlinePreviewWord = nil
	a.onlinePreviewQ = ""
	a.onlinePreviewErr = ""
	a.onlinePreviewAt = ui.ListState{}
}

// onlinePreviewBook opens a book's word list. A book already on disk opens
// at once; one that has never been here is fetched first.
func (a *App) openOnlinePreview(b online.Book) {
	a.onlineMenu = ""
	a.onlineFilterOpen = false
	a.onlinePreview = b.ID
	a.onlinePreviewName = b.Name
	a.onlinePreviewQ = ""
	a.onlinePreviewErr = ""
	a.onlinePreviewAt = ui.ListState{}
	if words, ok := previewFromDisk(b.ID); ok {
		a.onlinePreviewWord = words
		return
	}
	a.onlinePreviewWord = nil
	a.startOnlineBook(b, "preview")
}

// previewFromDisk reads a book that is already kept locally, without asking
// the network for words it has already paid for.
func previewFromDisk(id string) ([]online.Word, bool) {
	for _, dir := range []string{domain.UserBookDir(), domain.OnlineBookDir()} {
		if !online.Has(dir, id) {
			continue
		}
		body, err := os.ReadFile(dir + "/" + online.Filename(id))
		if err != nil {
			continue
		}
		if words, err := online.ParseWords(body); err == nil {
			return words, true
		}
	}
	return nil, false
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
		a.onlineTag = ""
		a.onlineMenu = ""
		a.onlineFilterOpen = false
		a.leavePreview()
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
			panelX := (winW - panelW) / 2
			panelY := (winH - panelH) / 2
			panel := ui.Column(c).Width(panelW).Height(panelH).Radius(design.RadiusPanel).
				Background(tk.Surface).Border(1, tk.Border).
				Shadow(0, 30, 80, -30, ui.RGBA(0, 0, 0, 0.45)).Modal()
			panel.OnClick(func() {})
			panel.ClipInset(0, 0, 0, 0, design.RadiusPanel)
			design.Enter(c, panel, "onlineshelf", ui.Pose{Y: 16, Scale: 0.97, Fade: 1}, design.Settle)
			panel.Children(func() {
				a.onlineHead(c, tk, close)
				a.onlineBody(c, tk)
				a.onlineToast(c, tk)
				a.onlineSheets(c, tk, panelX, panelY, panelW, panelH)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
	})
}

// onlineHead is the panel's title, its numbers, the search field, and the
// category and tag the list is narrowed to.
func (a *App) onlineHead(c *ui.Context, tk design.Palette, close func()) {
	if a.onlinePreview != "" {
		a.onlinePreviewHead(c, tk, close)
		return
	}
	ui.Column(c).Shrink(0).Padding(20, 20, 8, 20).Gap(12).Children(func() {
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
				line := "正在读取书单…"
				if a.onlineReady {
					line = formatCount(a.onlineShelf.Total) + " 本 · " +
						formatCount(a.onlineShelf.Words) + " 词"
				}
				text(c, line, design.SizeCaption, 400, tk.Faint).SingleLine().NoWrap()
			})
			a.onlineRefreshButton(c, tk)
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.SearchField(c, &a.onlineQuery).Grow(1).Height(36).
				Placeholder("搜索词书、考试或标签").Label("搜索在线词库")
		})

		// The categories arrive in the index's own order, which is the order
		// someone reads an exam shelf in. The filter control sits at the
		// end of the same line, where a shelf puts its narrowing tools.
		cats := append([]string{"全部"}, a.onlineCategories()...)
		current := 0
		for i, cat := range cats {
			if cat == a.onlineCat {
				current = i
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			for i, label := range cats {
				sel := i == current
				b := ui.ButtonBase(c).Key("ocat" + label).Height(28).PaddingX(12).Radius(14).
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
					if i == 0 {
						a.onlineCat = ""
					} else {
						a.onlineCat = label
					}
					a.onlineTag = ""
					a.onlineAt = ui.ListState{}
					a.onlineFilterOpen = false
					a.onlineMenu = ""
				}
			}
			ui.Box(c).Grow(1)
			fb, clicked := a.onlineFilterButton(c, tk)
			if clicked {
				if a.onlineFilterOpen {
					a.onlineFilterOpen = false
				} else {
					a.onlineFilterAt = fb.LayoutBounds()
					a.onlineFilterOpen = true
					a.onlineMenu = ""
				}
			}
		})
	})
}

// onlineRefreshButton is the small control that reads the list again. A tap
// turns it one full circle, which is the whole feedback the action needs.
func (a *App) onlineRefreshButton(c *ui.Context, tk design.Palette) {
	b := ui.ButtonBase(c).Key("orefresh").Size(30, 30).Radius(9).Center().
		Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() || b.Pressed() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	rot := b.Keyframes("spin", []ui.Keyframe{
		{Value: 0},
		{At: 520 * time.Millisecond, Value: 360, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{Run: a.onlineSpin})
	b.Rotate(rot)
	b.Children(func() {
		ui.Icon(c, lucide.RefreshCw()).FontSize(15).TextColor(tk.Muted)
	})
	if b.Clicked() {
		// The one turn of the icon is the feedback; the shelf stays where
		// it is until the new list actually arrives.
		a.startOnlineIndex()
	}
}

// onlineFilterButton shows the tag the list is narrowed to, or just the word
// for what it does.
func (a *App) onlineFilterButton(c *ui.Context, tk design.Palette) (ui.Element, bool) {
	label := "筛选"
	if a.onlineTag != "" {
		label = a.onlineTag
	}
	b := ui.ButtonBase(c).Key("ofilter").Height(28).PaddingX(11).Radius(14).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	fg, bg := tk.Muted, tk.Well
	if a.onlineTag != "" {
		fg, bg = tagTone(tk, a.onlineCat)
	}
	if b.Hovered() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.ListFilter()).FontSize(12).TextColor(fg)
		text(c, label, design.SizeMicro, 600, fg)
	})
	return b, b.Clicked()
}

// onlineBody is the list of books, one book's words, or the state of the
// fetch when there is no list to show yet.
func (a *App) onlineBody(c *ui.Context, tk design.Palette) {
	if a.onlinePreview != "" {
		a.onlinePreviewBody(c, tk)
		return
	}
	if !a.onlineReady {
		a.onlineLoadingBody(c, tk)
		return
	}

	books := a.filteredOnlineBooks()
	if len(books) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的词书", design.SizeCallout, 400, tk.Faint)
		})
		return
	}

	ui.Box(c).Padding(16, 4, 4, 20).Shrink(0).Children(func() {
		text(c, "找到 "+itoa(len(books))+" 本", design.SizeMicro, 400, tk.Faint)
	})
	ui.List(c, &a.onlineAt, len(books), func(i int) {
		a.onlineRow(c, tk, books[i])
	}).Grow(1).Basis(0).Padding(0, 12)
	ui.Box(c).Shrink(0).Padding(8, 20, 14, 20).Background(tk.Surface).Children(func() {
		text(c, "「…」里可以看词表、下载或移除；学习总是接着上次的进度。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// onlineLoadingBody is the wait, and the way out of a failed one.
func (a *App) onlineLoadingBody(c *ui.Context, tk design.Palette) {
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
				text(c, "正在读取词库…", design.SizeCallout, 400, tk.Muted)
				text(c, "第一次打开会慢一点，之后会记住这份书单。",
					design.SizeMicro, 400, tk.Faint)
			} else {
				ui.Icon(c, lucide.WifiOff()).FontSize(22).TextColor(tk.Faint)
				text(c, "在线词库没有读下来", design.SizeCallout, 500, tk.Text)
				if a.onlineErr != "" {
					text(c, a.onlineErr, design.SizeMicro, 400, tk.Faint)
				}
				if _, clicked := primaryAt(c, tk, "再试一次", true, 38); clicked {
					a.startOnlineIndex()
				}
			}
		})
	})
}

// filteredOnlineBooks narrows the shelf by the query, the category and the
// tag, and puts the books a learner can actually start with at the top.
func (a *App) filteredOnlineBooks() []online.Book {
	q := strings.ToLower(strings.TrimSpace(a.onlineQuery))
	out := make([]online.Book, 0, len(a.onlineShelf.Books))
	for _, b := range a.onlineShelf.Books {
		if a.onlineCat != "" && b.Category != a.onlineCat {
			continue
		}
		if a.onlineTag != "" && !hasTag(b, a.onlineTag) {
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

func hasTag(b online.Book, tag string) bool {
	for _, t := range b.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// bestTag is the tag a row shows: the most specific one it has, so "考研"
// says more than "其他" when both are on the book.
func bestTag(tags []string) string {
	for _, t := range tags {
		if t != "其他" && t != "通用" {
			return t
		}
	}
	if len(tags) > 0 {
		return tags[0]
	}
	return ""
}

// onlineRow is one book: what it is, what it asks, and the ways in.
func (a *App) onlineRow(c *ui.Context, tk design.Palette, b online.Book) {
	row := ui.Row(c).Key("ob"+b.ID).FillWidth().Height(onlineRowHeight).
		Padding(0, 10).Gap(12).AlignItems(ui.Center).Radius(12)
	if row.Hovered() {
		row.Background(tk.Well)
	}

	busy := a.onlineBusy == b.ID
	downloading := busy && a.onlineAction == "download"
	pct := 0
	if downloading {
		total := a.onlineProgTotal.Load()
		done := a.onlineProgDone.Load()
		if total > 0 {
			pct = int(done * 100 / total)
			if pct > 99 && done < total {
				pct = 99
			}
		}
	}
	progress, total, loaded := a.onlineProgress(b.ID)
	studying := a.Prog.Settings.Book == b.ID
	downloaded := online.Has(domain.UserBookDir(), b.ID)

	row.Children(func() {
		a.onlineSpine(c, tk, b, downloading, float32(pct)/100)

		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, b.Name, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
				if studying {
					chip(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
				} else if loaded && progress >= total && total > 0 {
					chip(c, tk, "已学完", nil, tk.Success, tk.SuccessTint)
				} else if loaded && progress > 0 {
					chip(c, tk, "已学 "+itoa(int(100*float32(progress)/float32(max(1, total))))+"%",
						nil, tk.Muted, tk.Well)
				}
				if downloaded {
					chip(c, tk, "已下载", lucide.HardDriveDownload(), tk.Muted, tk.Well)
				}
			})
			desc := b.Desc
			if desc == "" {
				desc = b.Category
			}
			if desc != "" {
				text(c, desc, design.SizeCaption, 400, tk.Muted).SingleLine().Ellipsis("…")
			}
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				lf, lb := levelTone(tk, b.Level, b.Difficulty)
				chip(c, tk, b.Difficulty, nil, lf, lb)
				if tag := bestTag(b.Tags); tag != "" {
					tf, tb := tagTone(tk, b.Category)
					chip(c, tk, tag, nil, tf, tb)
				}
				meta := formatCount(b.Words) + " 词 · " + formatBytes(b.Bytes)
				if b.Updated != "" {
					meta += " · 更新 " + b.Updated
				}
				text(c, meta, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
			})
		})

		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
			if busy && !downloading {
				chip(c, tk, "加载中…", nil, tk.Muted, tk.Well)
				return
			}
			if downloading {
				label := "下载中"
				if pct > 0 {
					label = itoa(pct) + "%"
				}
				chip(c, tk, label, lucide.ArrowDownToLine(), tk.Text, tk.Well)
				return
			}
			label := "学习"
			if studying || progress > 0 {
				label = "继续"
			}
			btn, clicked := miniButton(c, tk, "olearn"+b.ID, label, true, 28)
			_ = btn
			if clicked {
				if _, ok := domain.DictByID(b.ID); ok {
					// Already on the shelf: opening it is not a download.
					a.openOnlineBook(b.ID)
				} else {
					a.startOnlineBook(b, "learn")
				}
			}
			more, clicked := miniIcon(c, tk, "omore"+b.ID, lucide.MoreHorizontal(), 28)
			more.Label("管理 " + b.Name)
			if clicked {
				if a.onlineMenu == b.ID {
					a.onlineMenu = ""
				} else {
					a.onlineMenu = b.ID
					a.onlineMenuAt = more.LayoutBounds()
					a.onlineFilterOpen = false
				}
			}
		})
	})
}

// onlineSpine is the book's initial on its little tile, and while a download
// is running, a ring around it that fills with the bytes that have arrived.
func (a *App) onlineSpine(c *ui.Context, tk design.Palette, b online.Book,
	downloading bool, proportion float32) {
	tile := tk.Well
	if tk.Dark {
		// A well on a dark panel is all but the same black; one step up
		// gives the monogram a home without making it a button.
		tile = tk.Raised
	}
	ui.Box(c).Size(48, 48).Center().Shrink(0).Children(func() {
		inside := func() {
			ui.Box(c).Size(40, 40).Radius(11).Center().Background(tile).
				Children(func() {
					text(c, initial(b.Name), 15, 700, tk.Text)
				})
		}
		if downloading {
			r := ring(c, tk, proportion, 48, 2.5)
			r.Children(func() {
				ui.Box(c).Fill().Center().Children(inside)
			})
			return
		}
		inside()
	})
}

// onlineProgress is how far a learner is in a book that is on the shelf.
func (a *App) onlineProgress(id string) (done, total int, loaded bool) {
	d, ok := domain.DictByID(id)
	if !ok {
		return 0, 0, false
	}
	done, total, _ = a.Prog.DictProgress(d)
	if total < 0 {
		total = 0
	}
	return done, total, true
}

// onlinePreviewHead is the panel's head while a book's words are open: the
// way back, the book, and the search field for its words.
func (a *App) onlinePreviewHead(c *ui.Context, tk design.Palette, close func()) {
	ui.Column(c).Shrink(0).Padding(20, 20, 8, 20).Gap(12).Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10)
		row.DragWindow()
		row.Children(func() {
			if _, clicked := iconButton(c, tk, lucide.ChevronLeft(), 18, 32, tk.Text); clicked {
				a.leavePreview()
			}
			ui.Box(c).Size(34, 34).Radius(11).Center().Background(tk.Well).Children(func() {
				text(c, initial(a.onlinePreviewName), 14, 700, tk.Text)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, a.onlinePreviewName, design.SizeHeadline, 700, tk.Text).SingleLine().NoWrap()
				n := len(a.onlinePreviewWord)
				line := "稍等，正在打开…"
				if n > 0 {
					line = formatCount(n) + " 词 · 在线词表"
				}
				text(c, line, design.SizeCaption, 400, tk.Faint)
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})
		ui.SearchField(c, &a.onlinePreviewQ).Height(36).
			Placeholder("在这本书里找词").Label("搜索这本书的词")
	})
}

// onlinePreviewBody is a book's words, or the pause while they are coming.
func (a *App) onlinePreviewBody(c *ui.Context, tk design.Palette) {
	if len(a.onlinePreviewWord) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(10).Children(func() {
				switch {
				case a.onlinePreviewErr != "":
					ui.Icon(c, lucide.WifiOff()).FontSize(22).TextColor(tk.Faint)
					text(c, a.onlinePreviewErr, design.SizeCallout, 500, tk.Text)
					if b, ok := a.bookByID(a.onlinePreview); ok {
						if _, clicked := primaryAt(c, tk, "再试一次", true, 38); clicked {
							a.startOnlineBook(b, "preview")
						}
					}
				case a.onlineBusy == a.onlinePreview:
					spin := ui.Box(c).Size(26, 26)
					rot := spin.Keyframes("spin", []ui.Keyframe{
						{Value: 0},
						{At: 900 * time.Millisecond, Value: 360, Ease: ui.Linear},
					}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
					spin.Rotate(rot).Children(func() {
						ui.Icon(c, lucide.LoaderCircle()).FontSize(24).TextColor(tk.Faint)
					})
					text(c, "正在打开词表…", design.SizeCallout, 400, tk.Muted)
				default:
					text(c, "这本书的词表还没打开", design.SizeCallout, 400, tk.Faint)
				}
			})
		})
		return
	}

	words := a.filteredPreviewWords()
	if len(words) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的词", design.SizeCallout, 400, tk.Faint)
		})
		return
	}
	ui.Box(c).Padding(16, 4, 4, 20).Shrink(0).Children(func() {
		text(c, "找到 "+itoa(len(words))+" 个词", design.SizeMicro, 400, tk.Faint)
	})
	ui.List(c, &a.onlinePreviewAt, len(words), func(i int) {
		w := words[i]
		ui.Row(c).FillWidth().Height(54).Padding(0, 12).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, w.W, design.SizeBody, 600, tk.Text)
					if ipa := strings.Trim(w.IPA, "/"); ipa != "" {
						text(c, "/"+ipa+"/", 11, 400, tk.Faint)
					}
					if w.Pos != "" {
						text(c, w.Pos, 10, 600, tk.Muted)
					}
				})
				line := w.ZH
				if line == "" {
					line = w.Ex
				}
				text(c, line, design.SizeCaption, 400, tk.Muted).SingleLine().Ellipsis("…")
			})
		})
	}).Grow(1).Basis(0).Padding(0, 12)
	ui.Box(c).Shrink(0).Padding(8, 20, 14, 20).Background(tk.Surface).Children(func() {
		text(c, "共 "+formatCount(len(a.onlinePreviewWord))+" 词 · 上下滚动查看全部",
			design.SizeMicro, 400, tk.Faint)
	})
}

// filteredPreviewWords narrows a preview by its own query.
func (a *App) filteredPreviewWords() []online.Word {
	q := strings.ToLower(strings.TrimSpace(a.onlinePreviewQ))
	if q == "" {
		return a.onlinePreviewWord
	}
	out := make([]online.Word, 0, len(a.onlinePreviewWord))
	for _, w := range a.onlinePreviewWord {
		if strings.Contains(strings.ToLower(w.W), q) ||
			strings.Contains(strings.ToLower(w.ZH), q) {
			out = append(out, w)
		}
	}
	return out
}

// bookByID finds a shelf entry again, which is what a retry needs.
func (a *App) bookByID(id string) (online.Book, bool) {
	for _, b := range a.onlineShelf.Books {
		if b.ID == id {
			return b, true
		}
	}
	return online.Book{}, false
}

// onlineToast says what just happened at the bottom of the sheet, where it
// cannot be mistaken for part of the shelf.
func (a *App) onlineToast(c *ui.Context, tk design.Palette) {
	if a.onlineNote == "" {
		return
	}
	age := time.Since(a.onlineNoteAt)
	if age > 3600*time.Millisecond {
		a.onlineNote = ""
		return
	}
	c.After(time.Until(a.onlineNoteAt.Add(3700 * time.Millisecond)))
	ui.Box(c).Absolute().Left(0).Right(0).Bottom(52).Center().PassThrough().Children(func() {
		bg, fg := tk.Ink, tk.InkText
		icon := lucide.Check()
		if !a.onlineNoteOK {
			bg, fg = tk.ErrorTint, tk.Error
			icon = lucide.Info()
		}
		card := ui.Row(c).Height(34).PaddingX(14).Gap(7).Radius(17).
			AlignItems(ui.Center).Background(bg).Border(0, ui.Transparent)
		card.Shadow(0, 8, 24, -8, ui.RGBA(0, 0, 0, 0.35))
		design.Enter(c, card, "onote:"+a.onlineNote, ui.Pose{Y: 8, Fade: 1}, design.Settle)
		card.Children(func() {
			ui.Icon(c, icon).FontSize(13).TextColor(fg)
			text(c, a.onlineNote, 12, 600, fg)
		})
	})
}

// onlineSheets draws the filter and row menus over the shelf.
func (a *App) onlineSheets(c *ui.Context, tk design.Palette, panelX, panelY, panelW, panelH float32) {
	if !a.onlineFilterOpen && a.onlineMenu == "" {
		return
	}
	ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).OnClick(func() {
		a.onlineFilterOpen = false
		a.onlineMenu = ""
	})
	if a.onlineFilterOpen {
		anchor := a.onlineFilterAt
		w := float32(360)
		h := min(float32(320), panelH-160)
		x, y := popoverAt(anchor, panelX, panelY, panelW, panelH, w, h)
		a.onlineFilterSheet(c, tk, x, y, w, h)
	}
	if a.onlineMenu != "" {
		anchor := a.onlineMenuAt
		w := float32(178)
		items := a.onlineMenuItemCount(a.onlineMenu)
		h := float32(16 + items*34)
		x, y := popoverAt(anchor, panelX, panelY, panelW, panelH, w, h)
		a.onlineRowMenu(c, tk, a.onlineMenu, x, y, w)
	}
}

// popoverAt puts a sheet under the control that opened it, and flips it above
// when there is no room below.
func popoverAt(anchor ui.Rect, panelX, panelY, panelW, panelH, w, h float32) (float32, float32) {
	x := anchor.X - panelX + anchor.W - w
	y := anchor.Y - panelY + anchor.H + 6
	if y+h > panelH-12 {
		y = anchor.Y - panelY - h - 6
	}
	x = max(12, min(x, panelW-w-12))
	y = max(12, min(y, panelH-h-12))
	return x, y
}

// onlineFilterSheet is the small list of tags a category can be narrowed by.
// With no category chosen it shows every category's tags, grouped, and
// choosing one chooses its category with it.
func (a *App) onlineFilterSheet(c *ui.Context, tk design.Palette, x, y, w, h float32) {
	card := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).Radius(14).
		Background(tk.Surface).Border(1, tk.Border).
		Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
	card.OnClick(func() {})
	design.Enter(c, card, "ofilter", ui.Pose{Y: 6, Scale: 0.98, Fade: 1}, design.Snap)
	card.Children(func() {
		ui.Row(c).FillWidth().Shrink(0).Padding(14, 14, 6, 14).AlignItems(ui.Center).Children(func() {
			text(c, "按标签筛选", design.SizeCaption, 600, tk.Text)
			ui.Box(c).Grow(1)
			if a.onlineTag != "" {
				if b, clicked := miniButton(c, tk, "otagclear", "清除", false, 24); clicked {
					_ = b
					a.onlineTag = ""
				}
			}
		})
		ui.Scroll(c).Grow(1).Basis(0).Children(func() {
			ui.Column(c).Padding(6, 14, 14, 14).Gap(10).Children(func() {
				groups := a.onlineTagGroups()
				for _, g := range groups {
					ui.Column(c).Gap(6).Children(func() {
						if g.Category != "" {
							text(c, g.Category, design.SizeMicro, 600, tk.Faint).LetterSpacing(0.8)
						}
						ui.Row(c).Wrap().Gap(6).Children(func() {
							for _, t := range g.Tags {
								sel := a.onlineTag == t.Name
								b := ui.ButtonBase(c).Key("otag" + g.Category + t.Name).
									Height(26).PaddingX(10).Radius(13).Row().
									AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer)
								b.Label(t.Name)
								fg, bg := tk.Muted, tk.Well
								if sel {
									fg, bg = tk.InkText, tk.Ink
								} else if b.Hovered() {
									bg = tk.Raised
								}
								b.Background(b.AnimateColor("bg", bg, design.Cross))
								pressPose(b)
								b.Children(func() {
									text(c, t.Name, design.SizeMicro, 600, fg)
									text(c, itoa(t.Count), 10, 400, tk.Faint)
								})
								if b.Clicked() {
									a.onlineTag = t.Name
									a.onlineCat = g.Category
									a.onlineFilterOpen = false
									a.onlineAt = ui.ListState{}
								}
							}
						})
					})
				}
			})
		})
	})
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

// tagCount is one tag and how many books carry it.
type tagCount struct {
	Name  string
	Count int
}

// tagGroup is a category's tags.
type tagGroup struct {
	Category string
	Tags     []tagCount
}

// onlineTagGroups is the tags the filter offers, for one category or for all
// of them.
func (a *App) onlineTagGroups() []tagGroup {
	count := map[string]map[string]int{}
	for _, b := range a.onlineShelf.Books {
		if a.onlineCat != "" && b.Category != a.onlineCat {
			continue
		}
		if count[b.Category] == nil {
			count[b.Category] = map[string]int{}
		}
		for _, t := range b.Tags {
			count[b.Category][t]++
		}
	}
	var cats []string
	if a.onlineCat != "" {
		cats = []string{a.onlineCat}
	} else {
		for _, c := range a.onlineCategories() {
			cats = append(cats, c)
		}
	}
	var out []tagGroup
	for _, cat := range cats {
		tags := count[cat]
		if len(tags) == 0 {
			continue
		}
		g := tagGroup{Category: cat}
		for name, n := range tags {
			g.Tags = append(g.Tags, tagCount{Name: name, Count: n})
		}
		sort.Slice(g.Tags, func(i, j int) bool {
			if g.Tags[i].Count != g.Tags[j].Count {
				return g.Tags[i].Count > g.Tags[j].Count
			}
			return g.Tags[i].Name < g.Tags[j].Name
		})
		out = append(out, g)
	}
	return out
}

// onlineMenuItemCount is how many lines a book's menu has, so its sheet can
// be sized before it is drawn.
func (a *App) onlineMenuItemCount(id string) int {
	n := 2 // 查看词表, 下载到本地
	if online.Has(domain.UserBookDir(), id) {
		n = 1
	}
	if online.Has(domain.UserBookDir(), id) || online.Has(domain.OnlineBookDir(), id) {
		n++
	}
	return n
}

// onlineRowMenu is one book's ways in: read its words, keep it, or let the
// local copy go.
func (a *App) onlineRowMenu(c *ui.Context, tk design.Palette, id string, x, y, w float32) {
	b, ok := a.bookByID(id)
	if !ok {
		if a.onlineReady {
			a.onlineMenu = ""
		}
		return
	}
	downloaded := online.Has(domain.UserBookDir(), id)
	loaded := downloaded || online.Has(domain.OnlineBookDir(), id)

	card := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Padding(6).Radius(12).
		Background(tk.Surface).Border(1, tk.Border).
		Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
	card.OnClick(func() {})
	design.Enter(c, card, "orowmenu:"+id, ui.Pose{Y: 6, Scale: 0.98, Fade: 1}, design.Snap)
	card.Children(func() {
		item := func(key, label string, icon *ui.SVG, danger bool) bool {
			row := ui.ButtonBase(c).Key(key).FillWidth().Height(32).PaddingX(9).Radius(8).
				Row().AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
			row.Label(label)
			col := tk.Text
			if danger {
				col = tk.Error
			}
			if row.Hovered() {
				row.Background(tk.Well)
			}
			row.Children(func() {
				ui.Icon(c, icon).FontSize(14).TextColor(col)
				text(c, label, 12, 500, col)
			})
			return row.Clicked()
		}
		if item("omenuview"+id, "查看词表", lucide.BookOpen(), false) {
			a.openOnlinePreview(b)
		}
		if !downloaded {
			if item("omenudl"+id, "下载到本地", lucide.Download(), false) {
				a.onlineMenu = ""
				if loaded {
					if err := copyCached(id); err == nil {
						domain.SetUserBookDir(domain.UserBookDir())
						a.setNote("已下载，离线也能学。", true)
					} else {
						a.setNote("没下载下来，稍后再试试。", false)
					}
				} else {
					a.startOnlineBook(b, "download")
				}
			}
		}
		if loaded {
			if item("omenurm"+id, "移除本地副本", lucide.Trash2(), true) {
				a.removeOnlineBook(id)
			}
		}
	})
}

// removeOnlineBook lets go of the local copy of a book. It is the only way
// back to a book that is no longer on the shelf, and it never touches what
// the learner has already learned.
func (a *App) removeOnlineBook(id string) {
	a.onlineMenu = ""
	if a.onlinePreview == id {
		a.leavePreview()
	}
	_ = online.Remove(domain.UserBookDir(), id)
	_ = online.Remove(domain.OnlineBookDir(), id)
	domain.SetOnlineBookDir(domain.OnlineBookDir())
	if a.Prog.Settings.Book == id {
		if ds := domain.Dicts(); len(ds) > 0 {
			a.Prog.Settings.Book = ds[0].ID
		}
		a.save()
	}
	a.setNote("已从本地移除，学过的还在。", true)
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

// miniButton is the compact solid control a list row can carry without
// turning into a toolbar.
func miniButton(c *ui.Context, tk design.Palette, key, label string, solid bool, h float32) (ui.Element, bool) {
	b := ui.ButtonBase(c).Key(key).Height(h).PaddingX(12).Radius(10).
		Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	bg, fg := tk.Well, tk.Text
	if solid {
		bg, fg = tk.Accent, tk.AccentText
	}
	if !solid && b.Hovered() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	b.Children(func() {
		text(c, label, 12, 600, fg)
	})
	return b, b.Clicked()
}

// miniIcon is the same control's icon-only form.
func miniIcon(c *ui.Context, tk design.Palette, key string, icon *ui.SVG, h float32) (ui.Element, bool) {
	b := ui.ButtonBase(c).Key(key).Size(h, h).Radius(10).Center().
		Cursor(ui.CursorPointer)
	bg := tk.Well
	if b.Hovered() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(tk.Muted)
	})
	return b, b.Clicked()
}

// tagTone colours a category's small tag: a different family for each shelf,
// muted enough to sit on the page without shouting.
func tagTone(tk design.Palette, category string) (ui.Color, ui.Color) {
	switch category {
	case "中国考试":
		return pair(tk, ui.RGB(240, 190, 110), ui.RGBA(240, 190, 110, 0.13),
			ui.RGB(138, 88, 16), ui.RGB(252, 244, 226))
	case "国际考试":
		return pair(tk, ui.RGB(190, 170, 255), ui.RGBA(170, 150, 255, 0.15),
			ui.RGB(94, 74, 190), ui.RGB(241, 236, 255))
	case "青少年英语":
		return pair(tk, ui.RGB(120, 220, 170), ui.RGBA(80, 210, 150, 0.13),
			ui.RGB(22, 110, 70), ui.RGB(228, 247, 238))
	case "代码练习":
		return pair(tk, ui.RGB(120, 210, 225), ui.RGBA(90, 200, 220, 0.13),
			ui.RGB(12, 100, 115), ui.RGB(224, 244, 247))
	}
	return tk.Muted, tk.Well
}

// levelTone colours difficulty by how far up the shelf it is: green for the
// first step, rose for the last, so a glance sorts the list.
func levelTone(tk design.Palette, level int, label string) (ui.Color, ui.Color) {
	_ = label
	switch level {
	case 1:
		return pair(tk, ui.RGB(120, 220, 170), ui.RGBA(80, 210, 150, 0.13),
			ui.RGB(22, 110, 70), ui.RGB(228, 247, 238))
	case 2:
		return pair(tk, ui.RGB(120, 210, 225), ui.RGBA(90, 200, 220, 0.13),
			ui.RGB(12, 100, 115), ui.RGB(224, 244, 247))
	case 4:
		return pair(tk, ui.RGB(190, 170, 255), ui.RGBA(170, 150, 255, 0.15),
			ui.RGB(94, 74, 190), ui.RGB(241, 236, 255))
	case 5:
		return pair(tk, ui.RGB(246, 160, 180), ui.RGBA(246, 140, 170, 0.14),
			ui.RGB(165, 45, 75), ui.RGB(253, 233, 238))
	}
	return pair(tk, ui.RGB(240, 190, 110), ui.RGBA(240, 190, 110, 0.13),
		ui.RGB(138, 88, 16), ui.RGB(252, 244, 226))
}

// pair chooses the dark or light half of a tag's colours.
func pair(tk design.Palette, dfg, dbg, lfg, lbg ui.Color) (ui.Color, ui.Color) {
	if tk.Dark {
		return dfg, dbg
	}
	return lfg, lbg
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
