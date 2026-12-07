package views

import (
	"errors"
	"math"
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
	a.onlineClosing = false
	a.onlineManage = false
	a.onlineManageAt = ui.ScrollState{}
	a.onlineManageTab = 0
	a.manageTabAt = time.Time{}
	a.onlineRemoving = ""
	a.onlinePageAt = time.Time{}
	a.onlineSpin = 0
	a.onlineRefreshing = false
	a.onlineAt = ui.ListState{}
	a.onlineTag = ""
	a.onlineFilterOpen = false
	a.onlineShownAt = time.Now()
	a.leavePreview()
	if !a.onlineReady && !a.onlineLoading {
		a.startOnlineIndex()
	}
	c.Invalidate()
}

// startOnlineIndex reads the shelf list off the frame. It is restarted by the
// refresh control, which is how a book added to the folder after a release
// shows up without relaunching the app. Opening the panel does not turn the
// refresh control: only a tap does.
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

// refreshOnline reads the list again on a tap. Every tap adds one turn to
// the icon, and the answer is said out loud when the new list lands, so a
// press is never met with a screen that looks exactly as it did before.
func (a *App) refreshOnline() {
	a.onlineSpin++
	a.onlineRefreshing = true
	a.startOnlineIndex()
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
			if a.onlineRefreshing {
				a.setNote("没有连上，书单还是上次的。", false)
			}
		} else {
			a.onlineShelf, a.onlineReady, a.onlineErr = r.idx, true, ""
			if a.onlineRefreshing {
				a.setNote("书单已更新，共 "+itoa(r.idx.Total)+" 本。", true)
			}
		}
		a.onlineRefreshing = false
	default:
	}
	if a.onlineLoading || a.onlineSettling() {
		// A spinner turned once every 120ms is a spinner that stutters.
		// While anything is still arriving, every frame is drawn.
		c.AnimationFrame()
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
	// A new attempt is not the last one's failure: without this the error
	// card stayed up over the spinner it had just started.
	a.onlinePreviewErr = ""
	a.onlineProgDone.Store(0)
	a.onlineProgTotal.Store(0)
	// The index already knows how big the file is. When an edge answers
	// without a length — a compressed or chunked reply — the ring still
	// has a denominator, so a download never looks stuck at zero.
	expected := int64(b.Bytes)
	go func() {
		body, err := online.FetchBookProgress(b.Path, func(done, total int64) {
			if total <= 0 {
				total = expected
			}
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
	a.onlineClosing = false
	a.onlineManage = false
	a.onlinePageAt = time.Time{}
	a.onlineQuery = ""
	a.onlineCat = ""
	a.onlineTag = ""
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
	a.onlinePreviewFromManage = false
}

// backFromPreview returns to the page the word list was opened from: the
// management page when it was opened there, the shelf otherwise.
func (a *App) backFromPreview() {
	fromManage := a.onlinePreviewFromManage
	a.leavePreview()
	if fromManage {
		a.onlineManage = true
		a.onlineManageAt = ui.ScrollState{}
	}
	a.enterOnlinePage(-18)
}

// onlinePreviewBook opens a book's word list. A book already on disk opens
// at once; one that has never been here is fetched first.
func (a *App) openOnlinePreview(b online.Book) {
	a.onlineFilterOpen = false
	a.onlinePreviewFromManage = a.onlineManage
	a.onlineManage = false
	a.onlinePreview = b.ID
	a.onlinePreviewName = b.Name
	a.onlinePreviewQ = ""
	a.onlinePreviewErr = ""
	a.onlinePreviewAt = ui.ListState{}
	a.enterOnlinePage(26)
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
	if !a.onlineOpen && !a.onlineClosing {
		return
	}
	if a.onlineClosing {
		// The sheet leaves along the path it arrived on: down, a little
		// smaller, fading. The state is kept until that has played, so the
		// exit frames still have a sheet to draw.
		if time.Since(a.onlineCloseAt) >= design.SheetExit {
			a.clearOnlinePanel()
			return
		}
		c.After(time.Until(a.onlineCloseAt.Add(design.SheetExit)))
	}
	if a.onlineOpen && !a.onlineClosing {
		if !a.onlineReady && !a.onlineLoading && a.onlineErr == "" {
			// The panel can be opened by the harness as well as by its
			// button; either way the first frame is what asks for the list.
			a.startOnlineIndex()
		}
		a.pollOnline(c)
	}
	close := func() { a.beginOnlineClose() }
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		alpha := float32(1)
		if a.onlineClosing {
			alpha = 0
		}
		back.Opacity(back.AnimateTo("ofade", alpha, design.Cross))
		if !a.onlineClosing {
			back.OnClick(close)
		}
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
			// The window arrives the way every window arrives: the surface
			// fades up from the page and the contents settle the last few
			// points into place. The quantity is read from the clock, so
			// the entrance plays on a window the app rebuilds every frame.
			k := windowIn(a.onlineShownAt, a.onlineCloseAt, a.onlineClosing)
			panel := ui.Column(c).Key("onlineshelf").Width(panelW).Height(panelH).
				Radius(design.RadiusPanel).Modal()
			panel.OnClick(func() {})
			panel.ClipInset(0, 0, 0, 0, design.RadiusPanel)
			if a.onlineClosing {
				panel.PassThrough()
			}
			inner := windowLook(c, tk, panel, k)
			inner.Children(func() {
				a.onlineHead(c, tk, close)
				a.onlineBody(c, tk)
				a.onlineToast(c, tk)
				a.onlineSheets(c, tk, panelX, panelY, panelW, panelH)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			// Escape steps back through the panel first: a word list or the
			// management page returns to the shelf, and only the shelf
			// itself closes.
			switch {
			case a.onlineClosing:
			case a.onlinePreview != "":
				a.backFromPreview()
			case a.onlineManage:
				a.onlineManage = false
				a.onlineManageAt = ui.ScrollState{}
				a.enterOnlinePage(-18)
			default:
				close()
			}
		}
	})
}

// beginOnlineClose dismisses the panel and clearOnlinePanel finishes it once
// the exit has played.
func (a *App) beginOnlineClose() {
	if a.onlineClosing {
		return
	}
	a.onlineClosing = true
	a.onlineCloseAt = time.Now()
}

func (a *App) clearOnlinePanel() {
	a.onlineOpen = false
	a.onlineClosing = false
	a.onlinePageAt = time.Time{}
	a.onlineRemoving = ""
	a.manageTabAt = time.Time{}
	a.onlineQuery = ""
	a.onlineTag = ""
	a.onlineFilterOpen = false
	a.onlineManage = false
	a.leavePreview()
	a.onlineShownAt = time.Time{}
}

// onlineHead is the panel's title, its numbers, the search field, and the
// category and tag the list is narrowed to.
func (a *App) onlineHead(c *ui.Context, tk design.Palette, close func()) {
	if a.onlineManage {
		a.onlineManageHead(c, tk, close)
		return
	}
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
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.SearchField(c, &a.onlineQuery).Grow(1).Height(36).
				Placeholder("搜索词书、考试或标签").Label("搜索在线词库")
		})

		// The categories arrive in the index's own order, which is the order
		// someone reads an exam shelf in. The tools sit at the end of the
		// same line, where a shelf puts its narrowing tools — and outside
		// the drag strip, so a click on one is a click.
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
				}
			}
			mb, clicked := tagButton(c, tk, "omanage", "管理", lucide.Library())
			mb.Height(28).PaddingX(10)
			smallTip(c, tk, mb, "管理正在学和已下载的词书")
			if clicked {
				a.onlineManage = true
				a.onlineManageAt = ui.ScrollState{}
				a.onlineManageTab = 0
				a.manageTabAt = time.Time{}
				a.onlineFilterOpen = false
				a.enterOnlinePage(26)
			}
			a.onlineRefreshButton(c, tk)
		})
	})
}

// onlineRefreshButton is the small control that reads the list again. A tap
// turns it one full circle, which is the whole feedback the action needs.
func (a *App) onlineRefreshButton(c *ui.Context, tk design.Palette) {
	b := ui.ButtonBase(c).Key("orefresh").Size(28, 28).Radius(9).Center().
		Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() || b.Pressed() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	b.Label("刷新在线词库")
	smallTip(c, tk, b, "刷新书单")
	// The angle is the tap count in turns. A new tap moves the target one
	// turn on, so the icon keeps turning instead of restarting from where
	// the last turn ended — the old keyframe replay had nothing left to
	// travel the second time.
	rot := b.AnimateTo("spin", 360*float32(a.onlineSpin),
		ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut})
	b.Rotate(rot)
	b.Children(func() {
		ui.Icon(c, lucide.RefreshCw()).FontSize(14).TextColor(tk.Muted)
	})
	if b.Clicked() {
		a.refreshOnline()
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

// onlineBody is the list of books, the management page, a book's words, or
// the state of the fetch when there is no list to show yet. The three pages
// share one frame, so each arrives along the same horizontal path: the
// management page from the right, the shelf from the left on the way back.
func (a *App) onlineBody(c *ui.Context, tk design.Palette) {
	body := ui.Column(c).Grow(1).Basis(0).MinHeight(0)
	switch {
	case a.onlineManage:
		body.Children(func() { a.onlineManageBody(c, tk) })
	case a.onlinePreview != "":
		body.Children(func() { a.onlinePreviewBody(c, tk) })
	default:
		body.Children(func() { a.onlineShelfBody(c, tk) })
	}
	a.slideOnlinePage(c, body)
}

// slideOnlinePage brings the page that just arrived in from its side, on a
// short ease-out. The exit is the page being replaced, so animating the
// arrival is enough to read as one move rather than a cut.
func (a *App) slideOnlinePage(c *ui.Context, body ui.Element) {
	if a.onlinePageAt.IsZero() || design.Still() {
		return
	}
	const d = 260 * time.Millisecond
	age := time.Since(a.onlinePageAt)
	if age >= d || age < 0 {
		return
	}
	t := float32(age) / float32(d)
	e := 1 - (1-t)*(1-t)*(1-t)
	body.Translate(a.onlinePageFrom*(1-e), 0)
	c.AnimationFrame()
}

// enterOnlinePage notes a page change so the arriving page slides in. A
// page opened deeper in the stack comes from the right; going back comes
// from the left.
func (a *App) enterOnlinePage(from float32) {
	a.onlinePageFrom = from
	a.onlinePageAt = time.Now()
}

// onlineSettling reports whether the panel is still inside the short window
// it takes to show its contents arriving. The shelf is held back for that
// window even when its list is already in memory, so opening the panel always
// reads as fetching something rather than as switching a flag.
func (a *App) onlineSettling() bool {
	if a.onlineShownAt.IsZero() {
		return false
	}
	return time.Since(a.onlineShownAt) < onlineSettle
}

// onlineShelfBody is the shelf itself: the count, the virtual list, and the
// line that says what the row buttons do.
func (a *App) onlineShelfBody(c *ui.Context, tk design.Palette) {
	if !a.onlineReady || a.onlineSettling() {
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
		line := "找到 " + itoa(len(books)) + " 本"
		if a.onlineRefreshing {
			line = "正在刷新书单…"
		}
		text(c, line, design.SizeMicro, 400, tk.Faint)
	})
	ui.List(c, &a.onlineAt, len(books), func(i int) {
		a.onlineRow(c, tk, books[i])
	}).Grow(1).Basis(0).Padding(0, 12)
	ui.Box(c).Shrink(0).Padding(8, 20, 14, 20).Background(tk.Surface).Children(func() {
		text(c, "每本书右边是词表和下载；学习总是接着上次的进度，已下载的书在「管理」里。",
			design.SizeMicro, 400, tk.Faint)
	})
}

// onlineManageHead is the panel's head on the management page: the way back
// to the shelf, the two counts, and the way out.
func (a *App) onlineManageHead(c *ui.Context, tk design.Palette, close func()) {
	studying, downloaded := 0, 0
	if a.onlineReady {
		studying = len(a.onlineStudyingBooks())
		downloaded = len(a.onlineDownloadedBooks())
	}
	ui.Column(c).Shrink(0).Padding(20, 20, 8, 20).Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10)
		row.DragWindow()
		row.Children(func() {
			if _, clicked := iconButton(c, tk, lucide.ChevronLeft(), 18, 32, tk.Text); clicked {
				a.onlineManage = false
				a.onlineManageAt = ui.ScrollState{}
				a.enterOnlinePage(-18)
			}
			ui.Box(c).Size(34, 34).Radius(11).Center().Background(tk.Well).Children(func() {
				ui.Icon(c, lucide.Library()).FontSize(17).TextColor(tk.Text)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "管理", design.SizeHeadline, 700, tk.Text)
				line := "正在学 " + itoa(studying) + " 本"
				if downloaded > 0 {
					line += " · 已下载 " + itoa(downloaded) + " 本"
				}
				text(c, line, design.SizeCaption, 400, tk.Faint).SingleLine().NoWrap()
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})
	})
}

// manageShatter is how long a removed row takes to come apart before the
// copy is actually let go. The delete happens when the animation is over,
// not before it: the eye should see the last of the row leaving.
const manageShatter = 380 * time.Millisecond

// manageShards are the pieces a row breaks into: position as a fraction of
// the row, then how far each piece travels and how big it is.
var manageShards = []struct {
	x, y, dx, dy, size float32
}{
	{0.10, 0.28, -30, -16, 3},
	{0.20, 0.62, -18, 18, 2},
	{0.30, 0.36, -8, -24, 2},
	{0.40, 0.74, 2, 20, 3},
	{0.50, 0.30, 10, -20, 2},
	{0.58, 0.66, 18, 16, 2},
	{0.68, 0.40, 26, -14, 3},
	{0.76, 0.72, 32, 18, 2},
	{0.86, 0.34, 38, -8, 2},
}

// onlineManageBody is the management page. Its two pages — the books being
// studied and the ones kept offline — replace each other, so one thing is
// on screen at a time and neither has to be read past.
func (a *App) onlineManageBody(c *ui.Context, tk design.Palette) {
	if !a.onlineReady {
		a.onlineLoadingBody(c, tk)
		return
	}
	studying := a.onlineStudyingBooks()
	downloaded := a.onlineDownloadedBooks()
	books := studying
	if a.onlineManageTab == 1 {
		books = downloaded
	}

	// A removed row finishes its shatter before the copy is gone.
	if a.onlineRemoving != "" {
		if time.Since(a.onlineRemoveAt) >= manageShatter {
			a.removeOnlineBook(a.onlineRemoving)
			a.onlineRemoving = ""
			// The list is read again here: the row has just left the shelf,
			// and drawing the list from before the delete would put it back
			// for one frame at full size.
			studying = a.onlineStudyingBooks()
			downloaded = a.onlineDownloadedBooks()
			if a.onlineManageTab == 1 {
				books = downloaded
			} else {
				books = studying
			}
		} else {
			c.After(time.Until(a.onlineRemoveAt.Add(manageShatter)))
			c.AnimationFrame()
		}
	}

	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		a.manageTabs(c, tk, len(studying), len(downloaded))

		list := ui.Box(c).Grow(1).Basis(0).MinHeight(0)
		if !a.manageTabAt.IsZero() {
			if age := time.Since(a.manageTabAt); age >= 0 && age < 240*time.Millisecond {
				t := float32(age) / float32(240*time.Millisecond)
				e := 1 - (1-t)*(1-t)*(1-t)
				list.Translate(a.manageTabFrom*(1-e), 0)
				c.AnimationFrame()
			}
		}
		list.Children(func() {
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.onlineManageAt).Children(func() {
				ui.Column(c).FillWidth().Padding(16, 8, 20, 24).Gap(8).Children(func() {
					if len(books) == 0 {
						ui.Box(c).FillWidth().Padding(18).Radius(12).Background(tk.Well).Children(func() {
							hint := "还没有正在学的在线书。打开一本，学几课就会出现在这里。"
							if a.onlineManageTab == 1 {
								hint = "还没有下载的书。在词表里点下载，就能留着离线学。"
							}
							text(c, hint, design.SizeCaption, 400, tk.Faint)
						})
						return
					}
					for _, b := range books {
						a.onlineManageRow(c, tk, b)
					}
				})
			})
		})
	})
}

// manageTabs is the two-page switch: what is being studied on one side, what
// is kept offline on the other. The selected page sits on a raised pill, so
// the state is a surface rather than a colour.
func (a *App) manageTabs(c *ui.Context, tk design.Palette, studying, downloaded int) {
	labels := []string{"正在学 " + itoa(studying), "已下载 " + itoa(downloaded)}
	ui.Row(c).FillWidth().Padding(16, 12, 8, 16).Children(func() {
		bar := ui.Row(c).FillWidth().Padding(3).Radius(10).Background(tk.Well).Gap(3)
		bar.Children(func() {
			for i, label := range labels {
				sel := a.onlineManageTab == i
				b := ui.ButtonBase(c).Key("otab" + itoa(i)).Height(30).Grow(1).Basis(0).Radius(8).
					Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				b.Label(label)
				if sel {
					bg := tk.Surface
					if tk.Dark {
						bg = tk.Raised
					}
					b.Background(b.AnimateColor("bg", bg, design.Cross))
					if !tk.Dark {
						b.Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.10))
					}
				} else {
					b.Background(b.AnimateColor("bg", ui.Transparent, design.Cross))
				}
				pressPose(b)
				b.Children(func() {
					weight, col := 500, tk.Muted
					if sel {
						weight, col = 600, tk.Text
					}
					text(c, label, design.SizeCaption, weight, col)
				})
				if b.Clicked() && !sel {
					a.onlineManageTab = i
					a.onlineManageAt = ui.ScrollState{}
					a.manageTabFrom = 16
					if i == 0 {
						a.manageTabFrom = -16
					}
					a.manageTabAt = time.Now()
				}
			}
		})
	})
}

// onlineManageRow is one managed book: where it stands, and the three things
// that can be done with it.
func (a *App) onlineManageRow(c *ui.Context, tk design.Palette, b online.Book) {
	d, known := domain.DictByID(b.ID)
	downloaded := online.Has(domain.UserBookDir(), b.ID)
	studying := a.Prog.Settings.Book == b.ID
	done, total, _ := 0, 0, 0
	if known {
		done, total, _ = a.Prog.DictProgress(d)
	}

	// A row being removed comes apart in place: a short lean and lift, the
	// pieces flying out, and then the row is gone. It never just vanishes.
	removing := a.onlineRemoving == b.ID
	t := float32(0)
	if removing {
		t = min(max(float32(time.Since(a.onlineRemoveAt))/float32(manageShatter), 0), 1)
	}

	row := ui.Row(c).FillWidth().Padding(10).Gap(12).Radius(12).
		Background(tk.Surface).Border(1, tk.Border).AlignItems(ui.Center)
	if removing {
		e := t * t
		row.Opacity(1-e).Translate(0, -5*e).Rotate(-1.4*e).Scale(1-0.03*e, 1)
	}

	row.Children(func() {
		tileBg, tileFg := tk.Well, tk.Text
		if studying {
			tileBg, tileFg = tk.Accent, tk.AccentText
		}
		ui.Box(c).Size(38, 38).Radius(11).Center().Shrink(0).Background(tileBg).Children(func() {
			text(c, initial(b.Name), 14, 700, tileFg)
		})

		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, b.Name, design.SizeBody, 600, tk.Text).SingleLine().NoWrap()
				if studying {
					chip(c, tk, "正在学", lucide.Check(), tk.Success, tk.SuccessTint)
				}
				if downloaded {
					chip(c, tk, "已下载", lucide.HardDriveDownload(), tk.Muted, tk.Well)
				}
			})
			line := formatCount(b.Words) + " 词"
			switch {
			case total > 0 && done > 0:
				line += " · 已完成 " + itoa(done) + "/" + itoa(total) + " 课"
			case total > 0:
				line += " · 共 " + itoa(total) + " 课，还没开始"
			}
			text(c, line, design.SizeMicro, 400, tk.Faint).SingleLine().NoWrap()
		})

		if !removing {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
				view, clicked := iconButton(c, tk, lucide.BookOpen(), 14, 28, tk.Muted)
				view.Label("查看 " + b.Name + " 的词表")
				if clicked {
					a.openOnlinePreview(b)
				}
				if downloaded || online.Has(domain.OnlineBookDir(), b.ID) {
					rm, clicked := iconButton(c, tk, lucide.Trash2(), 14, 28, tk.Error)
					rm.Label("移除 " + b.Name + " 的本地副本")
					if clicked && a.onlineRemoving == "" {
						a.onlineRemoving = b.ID
						a.onlineRemoveAt = time.Now()
					}
				}
				if known {
					label := "继续"
					if done == 0 {
						label = "开始"
					}
					btn, clicked := miniButton(c, tk, "olearn"+b.ID, label, true, 28)
					btn.Label(label + " " + b.Name)
					if clicked {
						a.openOnlineBook(b.ID)
					}
				}
			})
		}

		if removing {
			// The pieces: a handful of flakes flung out of the row, fading
			// as the row itself fades. Enough to read as breaking, cheap
			// enough to stay smooth.
			e := t * t
			for i, s := range manageShards {
				col := tk.Accent
				if i%3 == 0 {
					col = tk.Muted
				}
				ui.Box(c).Absolute().LeftPercent(s.x*100).TopPercent(s.y*100).
					Size(s.size, s.size).Radius(1).Background(col).
					Opacity(1-e).Translate(s.dx*e, s.dy*e+12*e*e)
			}
		}
	})
}

// pinIcon is the glyph that says whether a book is pinned.
func pinIcon(pinned bool) *ui.SVG {
	if pinned {
		return lucide.PinOff()
	}
	return lucide.Pin()
}

// dailyMinutes turns a daily word count into the minutes it takes: about
// forty seconds a word, counting the listening and the feedback.
func dailyMinutes(words int) int {
	return max(1, int(math.Ceil(float64(words)*40/60)))
}

// onlineStudyingBooks is the online books with something in them: the one
// being walked, the ones opened earlier, and the ones with a lesson behind
// them. Merely sharing words with another book does not count — a book is
// in progress once it has been opened, not once its vocabulary overlaps.
func (a *App) onlineStudyingBooks() []online.Book {
	var out []online.Book
	for _, b := range a.onlineShelf.Books {
		d, ok := domain.DictByID(b.ID)
		if !ok {
			continue
		}
		done, _, _ := a.Prog.DictProgress(d)
		if done > 0 || a.Prog.Settings.Book == b.ID ||
			online.Has(domain.OnlineBookDir(), b.ID) {
			out = append(out, b)
		}
	}
	a.sortManaged(out)
	return out
}

// onlineDownloadedBooks is the online books kept in the learner's folder.
func (a *App) onlineDownloadedBooks() []online.Book {
	var out []online.Book
	for _, b := range a.onlineShelf.Books {
		if online.Has(domain.UserBookDir(), b.ID) {
			out = append(out, b)
		}
	}
	a.sortManaged(out)
	return out
}

// sortManaged puts the book being walked first, then the ones touched most
// recently.
func (a *App) sortManaged(books []online.Book) {
	cur := a.Prog.Settings.Book
	sort.SliceStable(books, func(i, j int) bool {
		ci, cj := books[i].ID == cur, books[j].ID == cur
		if ci != cj {
			return ci
		}
		return a.bookLastAt(books[i].ID) > a.bookLastAt(books[j].ID)
	})
}

// bookLastAt is when a book was last studied: the newest lesson it finished.
func (a *App) bookLastAt(id string) int64 {
	var last int64
	for _, l := range domain.LessonsIn(id) {
		if rec := a.Prog.Lessons[l.ID]; rec.LastAt > last {
			last = rec.LastAt
		}
	}
	return last
}

// onlineSettle is how long the shelf is held behind its skeleton when the
// panel opens. Short enough not to be a wait, long enough to be seen.
const onlineSettle = 280 * time.Millisecond

// onlineLoadingBody is the wait, and the way out of a failed one. It is a
// skeleton of the rows that are coming, breathing, rather than a spinner in
// the middle of an empty panel: the shape of the answer is the animation.
func (a *App) onlineLoadingBody(c *ui.Context, tk design.Palette) {
	if a.onlineErr != "" && !a.onlineLoading {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, lucide.WifiOff()).FontSize(22).TextColor(tk.Faint)
				text(c, "在线词库没有读下来", design.SizeCallout, 500, tk.Text)
				text(c, a.onlineErr, design.SizeMicro, 400, tk.Faint)
				if _, clicked := primaryAt(c, tk, "再试一次", true, 38); clicked {
					a.startOnlineIndex()
				}
			})
		})
		return
	}

	// The rows that are coming, drawn where they will be and no narrower: a
	// skeleton in the same shape as the list means the list does not jump
	// when it arrives.
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(0, 12, 0, 12).Gap(0).Children(func() {
		ui.Box(c).Padding(16, 6, 16, 4).Shrink(0).Children(func() {
			a.skeletonLine(c, tk, 96, 0)
		})
		for i := 0; i < 6; i++ {
			a.skeletonRow(c, tk, i)
		}
	})
}

// skeletonRow is one row of the shelf before its contents are known: a cover,
// two lines of title, and the room the button will take.
func (a *App) skeletonRow(c *ui.Context, tk design.Palette, i int) {
	ui.Row(c).FillWidth().Height(66).Gap(14).AlignItems(ui.Center).
		Padding(16, 8).Children(func() {
		a.skeletonBox(c, tk, 34, 34, 10, i)
		ui.Column(c).Grow(1).Basis(0).Gap(8).Children(func() {
			a.skeletonLine(c, tk, 178, i)
			a.skeletonLine(c, tk, 300, i+3)
		})
		a.skeletonBox(c, tk, 54, 26, 13, i+7)
	})
}

// skeletonBox is a block of placeholder material.
func (a *App) skeletonBox(c *ui.Context, tk design.Palette, w, h, r float32, seed int) {
	box := ui.Box(c).Size(w, h).Radius(r).Background(withAlpha(tk.Ink, 0.11))
	box.Opacity(box.Keyframes("breathe"+itoa(seed), []ui.Keyframe{
		{Value: 0.68},
		{At: 700 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		{At: 1400 * time.Millisecond, Value: 0.68, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever}))
}

// skeletonLine is one line of placeholder text, breathing a beat behind the
// block above it.
func (a *App) skeletonLine(c *ui.Context, tk design.Palette, w float32, seed int) {
	line := ui.Box(c).Width(w).Height(11).Radius(5).Background(withAlpha(tk.Ink, 0.07))
	line.Opacity(line.Keyframes("breathe"+itoa(100+seed), []ui.Keyframe{
		{Value: 0.45},
		{At: 700 * time.Millisecond, Value: 0.95, Ease: ui.EaseInOut},
		{At: 1400 * time.Millisecond, Value: 0.45, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever}))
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
		// A pinned book is the one the learner keeps coming back to, so it
		// leads the list; the rest climb by how easy they are.
		pi, pj := a.Prog.Settings.BookPinned(out[i].ID), a.Prog.Settings.BookPinned(out[j].ID)
		if pi != pj {
			return pi
		}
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

// onlineRow is one book: what it is, what it asks, and the ways in. The
// ways in are icons that say what they do, not a menu that hides them.
func (a *App) onlineRow(c *ui.Context, tk design.Palette, b online.Book) {
	row := ui.Row(c).Key("ob"+b.ID).FillWidth().Height(onlineRowHeight).
		Padding(0, 10).Gap(12).AlignItems(ui.Center).Radius(12)
	if row.Hovered() {
		row.Background(tk.Well)
	}

	busy := a.onlineBusy == b.ID
	downloading := busy && a.onlineAction == "download"
	proportion := float32(0)
	pct := 0
	if downloading {
		total := a.onlineProgTotal.Load()
		done := a.onlineProgDone.Load()
		if total > 0 {
			proportion = min(max(float32(done)/float32(total), 0), 1)
			pct = int(proportion * 100)
			if pct > 99 && done < total {
				pct = 99
			}
		}
	}
	progress, total, loaded := a.onlineProgress(b.ID)
	studying := a.Prog.Settings.Book == b.ID
	downloaded := online.Has(domain.UserBookDir(), b.ID)
	pinned := a.Prog.Settings.BookPinned(b.ID)

	row.Children(func() {
		a.onlineSpine(c, tk, b, downloading, proportion)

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
				if pinned {
					chip(c, tk, "置顶", lucide.Pin(), tk.Muted, tk.Well)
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
			view, clicked := miniIcon(c, tk, "oview"+b.ID, lucide.BookOpen(), 28)
			view.Label("查看 " + b.Name + " 的词表")
			smallTip(c, tk, view, "查看词表")
			if clicked {
				a.openOnlinePreview(b)
			}
			if !downloaded {
				dl, clicked := miniIcon(c, tk, "odl"+b.ID, lucide.ArrowDownToLine(), 28)
				dl.Label("下载 " + b.Name)
				smallTip(c, tk, dl, "下载到本地")
				if clicked {
					a.downloadOnlineBook(b)
				}
			}
			label := "学习"
			if studying || progress > 0 {
				label = "继续"
			}
			btn, clicked := miniButton(c, tk, "olearn"+b.ID, label, true, 28)
			btn.Label(label + " " + b.Name)
			if clicked {
				if _, ok := domain.DictByID(b.ID); ok {
					// Already on the shelf: opening it is not a download.
					a.openOnlineBook(b.ID)
				} else {
					a.startOnlineBook(b, "learn")
				}
			}
		})
	})
	if downloading {
		// The bytes arriving, as one line under the row. The ring on the
		// spine says what is happening; this says how far along it is
		// without asking the eye to measure an arc.
		row.Children(func() {
			ui.Box(c).Absolute().Left(10).Right(10).Bottom(3).Children(func() {
				bar(c, tk, proportion, "odlbar"+b.ID)
			})
		})
	}
}

// downloadOnlineBook keeps a book for offline use: a copy from the online
// cache when it is already here, a fetch when it is not.
func (a *App) downloadOnlineBook(b online.Book) {
	if a.onlineBusy != "" || online.Has(domain.UserBookDir(), b.ID) {
		return
	}
	if online.Has(domain.OnlineBookDir(), b.ID) {
		if err := copyCached(b.ID); err == nil {
			domain.SetUserBookDir(domain.UserBookDir())
			a.setNote("已下载，离线也能学。", true)
		} else {
			a.setNote("没下载下来，稍后再试试。", false)
		}
		return
	}
	a.startOnlineBook(b, "download")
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
				a.backFromPreview()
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
				// The wait is asked for before the failure, so a retry
				// shows the spinner and not the card it is retrying.
				switch {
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
				case a.onlinePreviewErr != "":
					ui.Icon(c, lucide.WifiOff()).FontSize(22).TextColor(tk.Faint)
					text(c, a.onlinePreviewErr, design.SizeCallout, 500, tk.Text)
					if b, ok := a.bookByID(a.onlinePreview); ok {
						if _, clicked := primaryAt(c, tk, "再试一次", true, 38); clicked {
							a.startOnlineBook(b, "preview")
						}
					}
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

// onlineSheets draws the tag filter over the shelf. It is the only sheet
// left: a book's actions are buttons on its row.
func (a *App) onlineSheets(c *ui.Context, tk design.Palette, panelX, panelY, panelW, panelH float32) {
	if !a.onlineFilterOpen {
		return
	}
	ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).OnClick(func() {
		a.onlineFilterOpen = false
	})
	anchor := a.onlineFilterAt
	w := float32(360)
	h := min(float32(320), panelH-160)
	x, y := popoverAt(anchor, panelX, panelY, panelW, panelH, w, h)
	a.onlineFilterSheet(c, tk, x, y, w, h)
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
	// 代码练习是另一件事：它不按考试或学段分，放在最后，前面的书单才
	// 读起来是一条从易到难的路。
	for i, cat := range out {
		if cat == "代码练习" {
			out = append(append(out[:i], out[i+1:]...), cat)
			break
		}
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

// removeOnlineBook lets go of the local copy of a book. It is the only way
// back to a book that is no longer on the shelf, and it never touches what
// the learner has already learned.
func (a *App) removeOnlineBook(id string) {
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
