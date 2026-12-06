package views

import (
	"strings"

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
	// releasesShown is how far back the panel reaches. A changelog is a
	// record of recent work, not an archive: six versions is enough to
	// catch up on, and short enough to read.
	releasesShown = 6
	// releasePanelWidth is the sheet's width.
	releasePanelWidth = 660.0
	// releasePanelHeight is the sheet's height.
	releasePanelHeight = 560.0
)

// releasesPanel draws the update sheet over the settings page.
func (a *App) releasesPanel(c *ui.Context, tk design.Palette) {
	if !a.relOpen {
		return
	}
	close := func() {
		a.relOpen = false
		a.relQuery = ""
		a.relFilter = 0
	}

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		back.OnClick(close)
	})
	ui.Overlay(c, func() {
		sheet := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough()
		sheet.Children(func() {
			panel := ui.Column(c).Width(releasePanelWidth).Height(releasePanelHeight).
				Radius(design.RadiusPanel).Background(tk.Surface).Border(1, tk.Border).
				Shadow(0, 30, 80, -30, ui.RGBA(0, 0, 0, 0.45)).Modal()
			panel.OnClick(func() {})
			panel.ClipInset(0, 0, 0, 0, design.RadiusPanel)
			design.Enter(c, panel, "releases", ui.Pose{Y: 16, Scale: 0.97, Fade: 1}, design.Settle)
			panel.Children(func() {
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
				text(c, "最近 "+itoa(min(releasesShown, len(domain.Releases)))+" 个版本 · 当前 "+
					domain.Version, design.SizeCaption, 400, tk.Faint)
			})
			if _, clicked := iconButton(c, tk, lucide.X(), 16, 30, tk.Muted); clicked {
				close()
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.SearchField(c, &a.relQuery).Grow(1).Height(36).
				Placeholder("搜索更新内容").Label("搜索更新记录")
		})

		cats := releaseCategories()
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			for i, cat := range cats {
				active := a.relFilter == i
				ch := tap(c).Height(28).PaddingX(10).Radius(8).Row().AlignItems(ui.Center)
				bg := tk.Well
				fg := tk.Muted
				if active {
					bg, fg = tk.Ink, tk.InkText
				} else if ch.Hovered() {
					bg = tk.Raised
				}
				ch.Background(ch.AnimateColor("bg", bg, design.Cross))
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

// releasesList draws the versions that survive the query and the category.
func (a *App) releasesList(c *ui.Context, tk design.Palette) {
	q := strings.ToLower(strings.TrimSpace(a.relQuery))
	cats := releaseCategories()
	category := ""
	if a.relFilter > 0 && a.relFilter < len(cats) {
		category = cats[a.relFilter]
	}

	type view struct {
		release domain.Release
		lines   []string
	}
	var views []view
	for i, r := range domain.Releases {
		if i >= releasesShown {
			break
		}
		if category != "" && r.Category != category {
			continue
		}
		var lines []string
		for _, line := range r.Lines {
			if q != "" && !strings.Contains(strings.ToLower(line), q) {
				continue
			}
			lines = append(lines, line)
		}
		if q != "" && len(lines) == 0 &&
			!strings.Contains(strings.ToLower(r.Version+" "+r.Title), q) {
			continue
		}
		views = append(views, view{r, lines})
	}

	if len(views) == 0 {
		ui.Box(c).Grow(1).Basis(0).Center().Children(func() {
			text(c, "没有匹配的更新", design.SizeCallout, 400, tk.Faint)
		})
		return
	}

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(0, 20, 8, 20).Gap(10).Children(func() {
			for _, v := range views {
				a.releaseCard(c, tk, v.release, v.lines)
			}
		})
	})
	ui.Box(c).Shrink(0).Padding(0, 20, 14, 20).Children(func() {
		text(c, "按类别筛选，或直接搜一个词 · Esc 关闭",
			design.SizeMicro, 400, tk.Faint)
	})
}

// releaseCard is one version: its number, its title and what changed.
func (a *App) releaseCard(c *ui.Context, tk design.Palette, r domain.Release, lines []string) {
	box := ui.Column(c).FillWidth().Padding(14).Gap(8).Radius(14).Background(tk.Well)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			chip(c, tk, r.Version, nil, tk.InkText, tk.Ink)
			text(c, r.Title, design.SizeBody, 600, tk.Text)
			ui.Spacer(c).Grow(1)
			if r.Category != "" {
				text(c, r.Category, design.SizeMicro, 500, tk.Faint)
			}
		})
		for _, line := range lines {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(4, 4).Radius(2).Background(tk.Faint).Top(7).Shrink(0)
				text(c, line, design.SizeCaption, 400, tk.Text).Grow(1)
			})
		}
	})
}

// releaseCategories is 全部 followed by the categories the releases name, in
// the order the newest releases use them.
func releaseCategories() []string {
	out := []string{"全部"}
	seen := map[string]bool{"全部": true}
	for _, r := range domain.Releases {
		if r.Category == "" || seen[r.Category] {
			continue
		}
		seen[r.Category] = true
		out = append(out, r.Category)
	}
	return out
}
