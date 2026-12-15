package views

import (
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The update list: what changed, newest first, searchable and filtered by
// the part of the app a release touched. It stays in the program rather
// than on a web page, because the app is what a learner has open.

const (
	// releasePanelWidth is the sheet's width.
	releasePanelWidth = 700.0
	// releasePanelHeight is the sheet's height. A changelog with three
	// sections per version needs the room.
	releasePanelHeight = 740.0
	// releaseBatch is how many versions are built at a time. The list is a
	// history, so it can be long; only what has been scrolled to is worth
	// laying out.
	releaseBatch = 12
)

// releasesPanel draws the update sheet over the settings page.
func (a *App) releasesPanel(c *ui.Context, tk design.Palette) {
	if !a.relOpen && !a.relClosing {
		return
	}
	if a.relClosing {
		if time.Since(a.relCloseAt) >= design.SheetExit {
			a.relClosing = false
			a.relQuery = ""
			a.relFilter = 0
			a.relShown, a.relKey = 0, ""
			return
		}
		c.After(time.Until(a.relCloseAt.Add(design.SheetExit)))
	}
	// Closing is a retreat, not a disappearance: the sheet is kept for the
	// length of the same motion every other sheet in the app leaves on.
	close := func() {
		if a.relClosing {
			return
		}
		a.relOpen = false
		a.relClosing, a.relCloseAt = true, time.Now()
		a.relScroll.Y = 0
		c.Invalidate()
	}

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		alpha := float32(1)
		if a.relClosing {
			alpha = 0
		}
		back.Opacity(back.AnimateTo("ofade", alpha, design.Cross))
		if !a.relClosing {
			back.OnClick(close)
		}
	})
	ui.Overlay(c, func() {
		sheet := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough()
		sheet.Children(func() {
			panel := ui.Column(c).Width(releasePanelWidth).Height(releasePanelHeight).
				Radius(design.RadiusPanel).Modal()
			panel.OnClick(func() {})
			if a.relClosing {
				panel.PassThrough()
			}
			// No ClipInset here: clipping the sheet to its rounded corners
			// would clip its shadow too, and the sheet would seem to sit
			// flat on the page. Its scroll body clips itself.
			k := windowIn(a.relShownAt, a.relCloseAt, a.relClosing)
			windowLook(c, tk, panel, k, func() {
				a.releasesHead(c, tk, close)
				a.releasesList(c, tk)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
	})
}

// releasesHead is the title, the search and the category row.
func (a *App) releasesHead(c *ui.Context, tk design.Palette, close func()) {
	ui.Column(c).Shrink(0).Padding(20, 20, 12, 20).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "更新记录", design.SizeHeadline, 700, tk.Text)
				text(c, "每个阶段对使用有影响的改动 · 当前 "+
					domain.Version, design.SizeCaption, 400, tk.Faint)
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			search := ui.SearchField(c, &a.relQuery).Grow(1).Height(36).
				Placeholder("搜索更新内容").Label("搜索更新记录")
			search = skSearchField(search, tk)
			_ = search
		})

		cats := releaseCategories()
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			for i, cat := range cats {
				active := a.relFilter == i
				ch := tap(c).Height(28).PaddingX(10).Radius(8).Row().AlignItems(ui.Center)
				bg := tk.Well
				fg := tk.Muted
				if active {
					bg, fg = tk.Accent, tk.AccentText
				} else if ch.Hovered() {
					bg = hoverWash(tk)
				}
				ch.Background(ch.AnimateColor("bg", bg, design.Cross))
				if tk.Sketch {
					if active {
						ch.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
						skOutline(ch, 8, withAlpha(tk.Ink, 0.82), 1.55, skSeed(cat)+2.1)
					} else {
						skOutline(ch, 8, withAlpha(tk.Ink, 0.32), 1.3, skSeed(cat)+2.1)
					}
				}
				ch.Children(func() {
					text(c, cat, design.SizeCaption, 500, ch.AnimateColor("fg", fg, design.Cross))
				})
				if ch.Clicked() {
					a.relFilter = i
				}
			}
		})
	})
}

// releasesList draws the versions that survive the query and the kind.
func (a *App) releasesList(c *ui.Context, tk design.Palette) {
	q := strings.ToLower(strings.TrimSpace(a.relQuery))
	cats := releaseCategories()
	kind := ""
	if a.relFilter > 0 && a.relFilter < len(cats) {
		kind = cats[a.relFilter]
	}

	type view struct {
		release domain.Release
		entries []domain.Change
	}
	var views []view
	for _, r := range domain.Releases {
		var entries []domain.Change
		for _, ch := range r.Entries() {
			if kind != "" && ch.Kind != kind {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(ch.Text+" "+ch.Kind), q) {
				continue
			}
			entries = append(entries, ch)
		}
		if len(entries) == 0 {
			// A query that names the version itself still finds it.
			if q == "" || !strings.Contains(strings.ToLower(r.Version+" "+r.Title), q) {
				continue
			}
			entries = r.Entries()
		}
		views = append(views, view{r, entries})
	}

	if len(views) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的更新", design.SizeCallout, 400, tk.Faint)
		})
		return
	}

	// A new query or filter starts its own list, from the top. The rest of
	// the history is built only as the list is read down towards it.
	key := a.relQuery + "\x00" + itoa(a.relFilter)
	if a.relKey != key {
		a.relKey = key
		a.relShown = releaseBatch
		a.relScroll.Y = 0
	}
	shown := min(len(views), max(a.relShown, releaseBatch))

	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.relScroll)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(0, 20, 8, 20).Gap(10).Children(func() {
			for _, v := range views[:shown] {
				a.releaseCard(c, tk, v.release, v.entries)
			}
		})
	})
	if shown < len(views) && a.relScroll.MaxY > 0 &&
		a.relScroll.Y >= a.relScroll.MaxY-480 {
		a.relShown = shown + releaseBatch
		c.Invalidate()
	}
	ui.Box(c).Shrink(0).Padding(0, 20, 14, 20).Children(func() {
		hint := "按新功能、优化、修复筛选，或直接搜一个词 · Esc 关闭"
		if shown < len(views) {
			hint = "继续下滑，加载更早的更新 · 共 " + itoa(len(domain.Releases)) + " 个版本"
		}
		text(c, hint, design.SizeMicro, 400, tk.Faint)
	})
}

// releaseCard is one version's work, grouped by what kind it was.
func (a *App) releaseCard(c *ui.Context, tk design.Palette, r domain.Release, entries []domain.Change) {
	box := ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(14).Background(tk.Well)
	if tk.Sketch {
		box = skFrame(box, tk, 13)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			chip(c, tk, r.Version, nil, tk.AccentText, tk.Accent)
			ui.Spacer(c).Grow(1)
			if r.Date != "" {
				text(c, r.Date, design.SizeMicro, 400, tk.Faint)
			}
		})
		for _, kind := range domain.ReleaseKinds {
			var lines []string
			for _, ch := range entries {
				if ch.Kind == kind {
					lines = append(lines, ch.Text)
				}
			}
			if len(lines) == 0 {
				continue
			}
			fg, bg := changeColors(tk, kind)
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					chip(c, tk, kind, nil, fg, bg)
				})
				for _, line := range lines {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						ui.Box(c).Size(4, 4).Radius(2).Background(tk.Faint).Top(7).Shrink(0)
						text(c, line, design.SizeCaption, 400, tk.Text).Grow(1)
					})
				}
			})
		}
	})
}

// changeColors is the fixed tag colour of a kind of work, so the three
// sections read apart at a glance.
func changeColors(tk design.Palette, kind string) (ui.Color, ui.Color) {
	switch kind {
	case "新功能":
		return tk.Accent, withAlpha(tk.Accent, 0.16)
	case "修复":
		return tk.Warm, tk.WarmTint
	default:
		return tk.Success, tk.SuccessTint
	}
}

// releaseCategories is 全部 followed by the three fixed kinds.
func releaseCategories() []string {
	return append([]string{"全部"}, domain.ReleaseKinds...)
}
