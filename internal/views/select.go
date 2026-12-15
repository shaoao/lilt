package views

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// sketchSelect is the drop-down of the hand-drawn theme: the trigger is a
// wobbly pencil field and the list is a little sheet of paper whose rows
// are marked in pencil and whose current choice carries a tick. It keeps
// the keyboard and accessibility behaviour of the toolkit's own select —
// arrows, Enter, Space, Escape and type-ahead all still work — and only
// swaps the look. Callers in the other themes keep the themed native select.
//
// width <= 0 makes the trigger take the room its row leaves it; a positive
// width fixes it, as the voice picker does.
func sketchSelect(c *ui.Context, tk design.Palette, key, current string, options []string, width float32, scroll *ui.ScrollState) (string, bool) {
	if len(options) == 0 {
		return current, false
	}
	chosen := current
	sel := ui.SelectBase(c, &chosen)
	trig := sel.Trigger
	if width > 0 {
		trig = trig.Width(width)
	} else {
		trig = trig.Grow(1).Basis(0)
	}
	isOpen := sel.Open()
	trig.Height(34).PaddingX(11).Radius(11).Row().AlignItems(ui.Center).Gap(6).
		Cursor(ui.CursorPointer).Border(0, ui.Transparent).Background(tk.Surface)
	trig.Label(current)
	hot := trig.Hovered() || trig.Pressed() || isOpen
	bg := tk.Surface
	if hot {
		bg = withAlpha(tk.Ink, 0.035)
	}
	trig.Background(trig.AnimateColor("bg", bg, design.Cross))
	seed := skSeed(key) + 2.6
	trig.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W < 8 || r.H < 8 {
			return
		}
		rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
		line := withAlpha(tk.Ink, 0.58)
		if isOpen {
			line = withAlpha(tk.Accent, 0.88)
		}
		p.StrokePath(skWobbleRect(rr, 10, 0.95, seed), 1.6, line)
		p.StrokePath(skWobbleRect(rr, 11, 1.35, seed+6.4), 0.8, withAlpha(tk.Ink, 0.22))
	})
	pressPose(trig)
	trig.Children(func() {
		text(c, current, design.SizeCallout, 500, tk.Text).Grow(1).Basis(0).
			SingleLine().Ellipsis("…")
		if isOpen {
			ui.Icon(c, lucide.ChevronUp()).FontSize(13).TextColor(tk.Accent)
		} else {
			ui.Icon(c, lucide.ChevronDown()).FontSize(13).TextColor(tk.Muted)
		}
	})
	sel.Popup(func(panel ui.Element) {
		// The list is a small sheet laid on the page: a hard pencil
		// shadow, the same two uneven ink passes as a card, and rows that
		// only warm under the pointer or when they are the choice.
		panel.Padding(6).Gap(0).Radius(13).Background(tk.Surface).
			Border(0, ui.Transparent).
			Shadow(3, 4, 0, 0, ui.RGBA(43, 43, 43, 0.16)).
			Shadow(0, 16, 34, -12, ui.RGBA(43, 43, 43, 0.22)).
			MaxHeight(300)
		panelSeed := skSeed(key) + 9.2
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W < 8 || r.H < 8 {
				return
			}
			rr := ui.Rect{X: r.X + 1.4, Y: r.Y + 1.4, W: r.W - 2.8, H: r.H - 2.8}
			p.StrokePath(skWobbleRect(rr, 12, 1.0, panelSeed), 1.7, withAlpha(tk.Ink, 0.78))
			p.StrokePath(skWobbleRect(rr, 13, 1.4, panelSeed+5.8), 0.9, withAlpha(tk.Ink, 0.32))
		})
		if scroll != nil && !isOpen {
			scroll.X, scroll.Y = 0, 0
		}
		listH := float32(len(options))*32 + float32(len(options)-1)*2
		if listH > 276 {
			listH = 276
		}
		panel.Children(func() {
			sc := ui.Scroll(c).Height(listH).Gap(2).MinHeight(0).Clip()
			if scroll != nil {
				sc.TrackScroll(scroll)
			}
			sc.Children(func() {
				for _, opt := range options {
					opt := opt
					item := sel.Item(opt).Height(32).PaddingX(10).Radius(8).Row().
						AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
					hot := item.Highlighted()
					isSel := opt == current
					rowBg := ui.Transparent
					fg := tk.Muted
					weight := 500
					if isSel {
						rowBg, fg, weight = tk.Well, tk.Text, 650
					}
					if hot {
						rowBg, fg, weight = hoverWash(tk), tk.Text, 600
					}
					item.Background(item.AnimateColor("bg", rowBg, design.Cross))
					item.Children(func() {
						text(c, opt, design.SizeCallout, weight,
							item.AnimateColor("fg", fg, design.Cross)).
							Grow(1).Basis(0).SingleLine().Ellipsis("…")
						if isSel {
							ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Accent)
						}
					})
				}
			})
		})
	})
	return chosen, chosen != current
}

// sketchSelScroll returns the saved scroll state for the drop-down called key.
func (a *App) sketchSelScroll(key string) *ui.ScrollState {
	if a.skSelScrolls == nil {
		a.skSelScrolls = map[string]*ui.ScrollState{}
	}
	s := a.skSelScrolls[key]
	if s == nil {
		s = &ui.ScrollState{}
		a.skSelScrolls[key] = s
	}
	return s
}
