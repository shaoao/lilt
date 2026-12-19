package views

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// The widgets Lilt is made of. Everything here takes the palette it should
// draw in rather than reaching for a global one, so a card can sit on the
// black page or on a white sheet without knowing which it is.

// text draws a line of type at a size, with the tracking and leading that
// size wants.
func text(c *ui.Context, s string, size float32, weight int, col ui.Color) ui.Element {
	e := ui.Text(c, s).FontSize(size).FontWeight(weight).TextColor(col)
	if t := design.Tracking(size); t != 0 {
		e = e.LetterSpacing(t)
	}
	return e.LineHeight(design.Leading(size))
}

// card is the surface most content sits on.
func card(c *ui.Context, tk design.Palette) ui.Element {
	if tk.Sketch {
		// A sheet of paper pinned to the page: a slightly wobbly double ink
		// outline and a hard pencil shadow, with no soft blur anywhere.
		e := ui.Column(c).Radius(15).Background(tk.Surface).
			Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.13))
		e.Draw(func(p *ui.Painter, r ui.Rect) {
			skCardBorder(p, r, 15, tk, skRectSeed(r), false)
		})
		return e
	}
	e := ui.Column(c).Radius(design.RadiusCard).Background(tk.Surface).Border(1, tk.Border)
	if tk.Festive {
		// A gold thread along the edge is the whole of the festival card:
		// no tinted fill, no pattern, just the one warm hairline and, on
		// paper, a shadow the colour of candlelight rather than of ink.
		e.Border(1, withAlpha(tk.Gold, 0.28))
		if !tk.Dark {
			e.Shadow(0, 1, 2, 0, ui.RGBA(122, 90, 32, 0.05)).
				Shadow(0, 8, 24, -8, ui.RGBA(122, 90, 32, 0.12))
		}
		return e
	}
	if !tk.Dark {
		// A white card on a grey page needs the shadow to read as lifted;
		// on black, the hairline and the value step already do the work,
		// and a shadow would only muddy the black.
		e.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.04)).Shadow(0, 6, 20, -6, ui.RGBA(0, 0, 0, 0.10))
	}
	return e
}

// pressPose is the one way anything in Lilt responds to a press: it
// shrinks a little on the way down, immediately, and springs back on the
// way up. Responding on the press rather than the release is the whole
// difference between an interface that feels alive and one that feels
// merely clickable.
func pressPose(e ui.Element) {
	scale := float32(1)
	if e.Pressed() {
		scale = 0.972
	}
	e.AnimatePose(ui.Pose{Scale: scale}, design.Snap)
}

// tap makes an element a pointer target without giving it the keyboard
// focus. A lesson's options and speakers are answered with the mouse or
// with 1–8 and Space; a mouse click must not leave Space meaning "press
// the thing I just clicked again", which would make the key that means
// continue play a word instead.
func tap(c *ui.Context) ui.Element {
	e := ui.Row(c)
	e.OnClick(func() {})
	e.Cursor(ui.CursorPointer)
	return e
}

// smallTip is a tip at caption size. The theme's own tip is sized for a
// line of prose; a one-word label should arrive in a small box, not one
// twice its size.
func smallTip(c *ui.Context, tk design.Palette, anchor ui.Element, label string) {
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.Padding(4, 9).Radius(7).Background(tk.Ink).Border(0, ui.Transparent)
		if !tk.Dark {
			tip.Shadow(0, 4, 12, -3, ui.RGBA(0, 0, 0, 0.24))
		}
		tip.Children(func() {
			text(c, label, 11, 500, tk.InkText)
		})
	})
}

// tagButton is a small label that opens something, drawn as a tag rather
// than a primary control: it is an aside to the page's one action, and it
// should read as one. It has no border: a hairline around a label this size
// makes an aside look like a second button competing with the action.
func tagButton(c *ui.Context, tk design.Palette, key, label string, icon *ui.SVG) (ui.Element, bool) {
	b := ui.ButtonBase(c).Key(key).Height(28).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := tk.Well
	if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		// A tag is still a drawn label: a light pencil edge as if the well
		// under it were boxed in by hand.
		skOutline(b, 8, withAlpha(tk.Ink, 0.42), 1.35, skSeed(key)+2.1)
	}
	pressPose(b)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(11).TextColor(tk.Muted)
		}
		text(c, label, design.SizeMicro, 600, tk.Muted)
	})
	return b, b.Clicked()
}

// spaceKey is the keycap drawn inside a button that a space press answers:
// a key outline with the wide bar of the space bar under it. It says the
// shortcut inside the control, so no hint line is needed beneath it.
var spaceKey = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
<rect x="2.4" y="4.6" width="19.2" height="14.8" rx="3.4"/>
<path d="M7.6 12.2v2.6h8.8v-2.6"/>
</svg>`))

// returnKey is the same keycap with the return arrow, for the fields that
// are checked with Enter.
var returnKey = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
<rect x="2.4" y="4.6" width="19.2" height="14.8" rx="3.4"/>
<path d="M16.6 9.4v4.2H8.6"/>
<path d="M11.2 11.2 8.6 13.6l2.6 2.4"/>
</svg>`))

// primary is the one solid button: the accent colour, the wrong way round
// from the page.
func primary(c *ui.Context, tk design.Palette, label string, enabled bool) (ui.Element, bool) {
	return primaryIconAt(c, tk, label, enabled, nil, 52)
}

// primaryAt is the solid button at a height, for a bar that already has a
// height of its own.
func primaryAt(c *ui.Context, tk design.Palette, label string, enabled bool, height float32) (ui.Element, bool) {
	return primaryIconAt(c, tk, label, enabled, nil, height)
}

// primaryIconAt is the solid button with an optional mark in front of its
// label. The mark is the same colour as the words, because it is part of
// the label's meaning rather than a separate object on the fill.
func primaryIconAt(c *ui.Context, tk design.Palette, label string, enabled bool,
	icon *ui.SVG, height float32) (ui.Element, bool) {
	b := ui.ButtonBase(c).Height(height).PaddingX(26).Radius(min(16, height/2)).
		Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	bg, fg := tk.Accent, tk.AccentText
	if !enabled {
		// A well rather than a surface, so the shape of a button that
		// cannot be pressed still reads as a button in both appearances.
		bg, fg = tk.Well, tk.Faint
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross)).Disabled(!enabled)
	if tk.Festive && enabled {
		// The one solid button keeps a gold edge, so it reads as a ribbon
		// rather than as a plain dark slab on the festival page. A faint
		// warm sheen along the top and a gold thread near the foot give
		// the ribbon some cloth without changing the button's colour.
		b.Border(1, withAlpha(tk.Gold, 0.62))
		if tk.Dark {
			b.Shadow(0, 2, 12, -3, withAlpha(tk.Gold, 0.16))
		} else {
			b.Shadow(0, 2, 10, -3, ui.RGBA(122, 90, 32, 0.14))
		}
		sheen := ui.RGBA(255, 250, 238, 0.14)
		thread := withAlpha(tk.Gold, 0.42)
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W < 36 || r.H < 24 {
				return
			}
			p.Fill(ui.Rect{X: r.X + 6, Y: r.Y + 2, W: r.W - 12, H: min(12, r.H*0.28)},
				sheen, min(10, r.H/2-2))
			p.Line(r.X+14, r.Y+r.H-3.2, r.X+r.W-14, r.Y+r.H-3.2, 0.9, thread)
		})
	}
	if tk.Sketch {
		// A marker-filled button: the fill is flat, the edge is gone over in
		// pencil twice, and a hard shadow makes it sit on the paper rather
		// than float above it.
		if enabled {
			b.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.24))
		}
		line := tk.Ink
		if !enabled {
			line = tk.Faint
		}
		seed := skSeed(label)
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			skStrokeOutline(p, r, min(13, height/2-1), withAlpha(line, 0.9), 2.0, seed)
			if enabled && height >= 44 && r.W > 44 {
				// A short hatch in the corner is the pencil shading of a
				// marker stroke that was gone over twice.
				tri := ui.Rect{X: r.X + r.W - 26, Y: r.Y + r.H - 16, W: 18, H: 9}
				skHatch(p, tri, 4, 4.4, ui.RGBA(252, 247, 238, 0.34), seed+2.2)
			}
		})
	}
	pressPose(b)
	b.Children(func() {
		if icon != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon).FontSize(18).TextColor(withAlpha(fg, 0.8))
				text(c, label, design.SizeBody, 600, fg)
			})
		} else {
			text(c, label, design.SizeBody, 600, fg)
		}
		if tk.Festive && enabled {
			// A small parcel hangs off the top edge on a thread, outside the
			// fill and in its own colour. The words are left alone.
			festiveCharm(c, tk, label, height)
		}
	})
	return b, b.Clicked()
}

// quiet is the second button: no fill, a hairline, the page showing
// through, so a screen can offer a way out without competing with its way
// forward.
func quiet(c *ui.Context, tk design.Palette, label string) (ui.Element, bool) {
	b := ui.ButtonBase(c).Height(52).PaddingX(24).Radius(16).
		Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	b.Background(b.AnimateColor("bg", pick(tk.Well, hoverWash(tk), b.Hovered()), design.Cross))
	if tk.Festive {
		// A quiet button keeps the room's gold hairline, no heavier than
		// the card's, so the bell next to its label feels tied on.
		b.Border(1, withAlpha(tk.Gold, 0.30))
	}
	if tk.Sketch {
		b.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.14))
		skOutline(b, 13, withAlpha(tk.Ink, 0.62), 1.8, skSeed(label)+1.3)
	}
	pressPose(b)
	b.Children(func() {
		if tk.Festive {
			// The second button carries a small bell instead of the hat: it
			// swings slowly on its own, so a quiet control still feels part
			// of the season without competing with the way forward.
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				bell := ui.Image(c, festiveBell).Size(15, 15).TextColor(tk.Gold).IgnoreInput(true)
				bell.Rotate(float32(7 * math.Sin(festiveSeconds()*2.3)))
				text(c, label, design.SizeCallout, 500, tk.Text)
			})
			return
		}
		text(c, label, design.SizeCallout, 500, tk.Text)
	})
	return b, b.Clicked()
}

// hoverFill is the ground a quiet control takes under the pointer. In dark
// it is the raised surface; in light that surface is the page's own white
// and would say nothing, so the fill is a wash of ink instead.
func hoverFill(tk design.Palette) ui.Color {
	if tk.Festive {
		// Every quiet control warms under the pointer instead of turning
		// grey: the same lift, lit by the season.
		return withAlpha(tk.Gold, 0.14)
	}
	if tk.Dark {
		return tk.Raised
	}
	return withAlpha(tk.Ink, 0.06)
}

// hoverWash is the same answer for a control that already sits on a Well:
// a little ink in light, a little light in dark. Lifting a Well to Raised
// says nothing in dark, where the two colours are the same.
func hoverWash(tk design.Palette) ui.Color {
	if tk.Festive {
		return withAlpha(tk.Gold, 0.16)
	}
	return withAlpha(tk.Ink, 0.07)
}

// tapIconButton is iconButton without the keyboard focus: a quiet icon
// beside a player must never take Space from play/pause.
func tapIconButton(c *ui.Context, tk design.Palette, icon *ui.SVG, size, box float32, col ui.Color) (ui.Element, bool) {
	b := tap(c).Size(box, box).Radius(box / 2).Center().Cursor(ui.CursorPointer)
	bg := ui.Transparent
	hot := b.Hovered() || b.Pressed()
	if hot {
		bg = hoverFill(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutlineHover(b, box/2, withAlpha(tk.Ink, 0.42), 1.5, float32(int(box*1.7)), hot)
	}
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(size).TextColor(col)
	})
	return b, b.Clicked()
}

// iconButton is a round, quiet target for one action.
func iconButton(c *ui.Context, tk design.Palette, icon *ui.SVG, size, box float32, col ui.Color) (ui.Element, bool) {
	b := ui.ButtonBase(c).Size(box, box).Radius(box / 2).Center().Cursor(ui.CursorPointer)
	bg := ui.Transparent
	hot := b.Hovered() || b.Pressed()
	if hot {
		bg = hoverFill(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		// Under the pointer a quiet icon gets a quick hand-drawn circle
		// instead of a fill: a pencil ring around the thing it is about to
		// press.
		skOutlineHover(b, box/2, withAlpha(tk.Ink, 0.42), 1.5, float32(int(box*1.7)), hot)
	}
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(size).TextColor(col)
	})
	return b, b.Clicked()
}

// pill is a small label on a tinted ground, for a streak, a count, a word's
// part of speech.
func pill(c *ui.Context, tk design.Palette, label string, icon *ui.SVG, fg, bg ui.Color) ui.Element {
	p := ui.Row(c).Height(30).PaddingX(11).Gap(6).Radius(15).
		AlignItems(ui.Center).Justify(ui.Center).Background(bg)
	if tk.Sketch {
		p.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.12))
		skOutline(p, 14, withAlpha(fg, 0.5), 1.4, skSeed(label))
	}
	p.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(fg)
		}
		text(c, label, design.SizeCaption, 600, fg)
	})
	return p
}

// chip is a pill the size of a caption: a state, a tag, a word about the
// word. It sits beside a line of type without making the line taller.
func chip(c *ui.Context, tk design.Palette, label string, icon *ui.SVG, fg, bg ui.Color) ui.Element {
	p := ui.Row(c).Height(22).PaddingX(9).Gap(5).Radius(11).
		AlignItems(ui.Center).Justify(ui.Center).Background(bg)
	if tk.Sketch {
		skOutline(p, 10, withAlpha(fg, 0.42), 1.2, skSeed(label)+2.4)
	}
	p.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(11).TextColor(fg)
		}
		text(c, label, design.SizeMicro, 600, fg)
	})
	return p
}

// choiceRow is a short list of exclusive choices, drawn as chips: the chosen
// one in ink, the rest quiet. It is the same shape as the pages in the top
// bar, because it is the same act — saying where you want to be.
func choiceRow(c *ui.Context, tk design.Palette, key string, options []string, current int) (int, bool) {
	chosen, picked := current, false
	// The choices sit in a well, the way a segmented control does: two or
	// three labels floating on a page read as text, and a label on a
	// track reads as something that can be moved.
	track := ui.Row(c).Padding(3).Radius(13).Background(tk.Well).AlignSelf(ui.Start)
	if tk.Sketch {
		// The track is a pencil box around the choices, a little smaller on
		// the page than a filled one would be.
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
			skWobbleStroke(p, rr, 11, 0.9, 2.4, 1.4, skOpaque(tk.Well, tk.Ink, 0.42))
			skWobbleStroke(p, rr, 12, 1.3, 9.8, 0.8, skOpaque(tk.Well, tk.Ink, 0.20))
		})
	}
	track.Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			for i, label := range options {
				sel := i == current
				b := ui.ButtonBase(c).Key(key + label).Height(28).PaddingX(14).Radius(10).
					Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				b.Label(label)
				bg, fg, weight := ui.Transparent, tk.Muted, 500
				if sel {
					bg, fg, weight = tk.Accent, tk.AccentText, 600
				} else if b.Hovered() {
					bg = tk.Raised
				}
				b.Background(b.AnimateColor("bg", bg, design.Cross))
				if sel && tk.Sketch {
					b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
					skOutline(b, 9, withAlpha(tk.Ink, 0.82), 1.6, skSeed(label)+0.7)
				}
				pressPose(b)
				b.Children(func() {
					text(c, label, design.SizeCaption, weight, b.AnimateColor("fg", fg, design.Cross))
					if sel && tk.Festive {
						// The chosen chip carries one small flake in its
						// corner: the season's way of saying "this one",
						// quieter than a second tick.
						ui.Image(c, festiveFlake).Size(6, 6).Absolute().Right(4).Top(4).
							TextColor(tk.AccentText).Opacity(0.7).IgnoreInput(true)
					}
				})
				if b.Clicked() && !sel {
					chosen, picked = i, true
				}
			}
		})
	})
	return chosen, picked
}

// Amount is one choice in the goal picker: a name and what it costs.
type Amount struct {
	Label string
	XP    int
}

// segmentedAmount is the same choice as a segmented control: four amounts,
// one of them raised on its own surface. It is the control Apple uses when
// the choice is one of a few named options, and it keeps the card from
// turning into a chart of its own settings.
func segmentedAmount(c *ui.Context, tk design.Palette, key string, options []Amount, current int) (int, bool) {
	if len(options) == 0 {
		return current, false
	}
	chosen := current
	picked := false

	track := ui.Row(c).FillWidth().Padding(3).Radius(11).Background(tk.Well)
	if tk.Sketch {
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			rr := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
			skWobbleStroke(p, rr, 9, 0.8, 5.2, 1.4, skOpaque(tk.Well, tk.Ink, 0.42))
			skWobbleStroke(p, rr, 10, 1.2, 12.6, 0.8, skOpaque(tk.Well, tk.Ink, 0.20))
		})
	}
	track.Children(func() {
		for _, o := range options {
			sel := o.XP == current
			seg := ui.ButtonBase(c).Key(key + o.Label).Grow(1).Basis(0).Height(30).
				Radius(8).Center().Cursor(ui.CursorPointer)
			pressPose(seg)
			bg := ui.Transparent
			if sel {
				bg = tk.Surface
				if tk.Dark {
					bg = tk.Raised
				}
			} else if seg.Hovered() {
				bg = withAlpha(tk.Ink, 0.04)
			}
			seg.Background(seg.AnimateColor("bg", bg, design.Cross))
			if sel && !tk.Dark {
				seg.Shadow(0, 1, 4, -1, ui.RGBA(0, 0, 0, 0.12))
			}
			if sel && tk.Sketch {
				seg.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.18))
				skOutline(seg, 8, withAlpha(tk.Ink, 0.78), 1.6, skSeed(o.Label)+0.9)
			}
			seg.Children(func() {
				text(c, o.Label, design.SizeCaption, pickWeight(sel), pick(tk.Text, tk.Muted, sel))
			})
			if seg.Clicked() && !sel {
				chosen, picked = o.XP, true
			}
		}
	})
	return chosen, picked
}

// pickWeight is the weight a chosen label carries.
func pickWeight(selected bool) int {
	if selected {
		return 600
	}
	return 500
}

// bar is a progress line. It moves on a spring, so a step forward reads as
// one motion rather than a jump.
func bar(c *ui.Context, tk design.Palette, progress float32, key string) ui.Element {
	progress = min(max(progress, 0), 1)
	if tk.Sketch {
		// A hand-shaded bar: the fill is the accent, the whole strip is gone
		// over in diagonal pencil hatch, and two uneven ink lines close it.
		track := ui.Row(c).Height(10).Radius(5).Background(tk.Well).Clip().AlignItems(ui.Stretch)
		v := track.AnimateTo(key, progress, design.Settle)
		track.Children(func() {
			if v <= 0.004 {
				return
			}
			fill := ui.Box(c).WidthPercent(v * 100).Radius(5).Background(tk.Accent)
			fill.Draw(func(p *ui.Painter, r ui.Rect) {
				skHatch(p, r, 5, 4.6, ui.RGBA(252, 247, 238, 0.22), 3.3)
			})
		})
		seed := skSeed(key)
		track.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if r.W < 8 || r.H < 4 {
				return
			}
			rr := ui.Rect{X: r.X + 0.9, Y: r.Y + 1.1, W: r.W - 1.8, H: r.H - 2.2}
			p.StrokePath(skWobbleRect(rr, 4.5, 0.8, seed), 1.5, withAlpha(tk.Ink, 0.62))
			p.StrokePath(skWobbleRect(rr, 5, 1.1, seed+6.4), 0.75, withAlpha(tk.Ink, 0.28))
			skHatch(p, rr, 4.5, 6.4, withAlpha(tk.Ink, 0.12), seed+1.9)
		})
		return track
	}
	// A well, not a raised surface: in the light appearance a raised track
	// is the same white as the card it sits on, so the line vanished and
	// only the fill was left floating in the card.
	track := ui.Row(c).Height(6).Radius(3).Background(tk.Well).Clip().AlignItems(ui.Stretch)
	v := track.AnimateTo(key, progress, design.Settle)
	track.Children(func() {
		// A sliver of a percent is a dot, not a length: rounding a single
		// lesson out of hundreds into a 2px blob reads as a speck of dirt.
		if v <= 0.004 {
			return
		}
		fill := ui.Box(c).WidthPercent(v * 100).Radius(3).Background(tk.Accent)
		if v > 0.999 {
			fill.Radius(4)
		}
	})
	return track
}

// ring draws a circular progress. A full circle of track and an arc of ink
// over it: no gradient, no glow, just the length of the day's work.
func ring(c *ui.Context, tk design.Palette, progress float32, size, width float32) ui.Element {
	box := ui.Box(c).Size(size, size)
	v := box.AnimateTo("ring", min(max(progress, 0), 1), design.Settle)
	if tk.Sketch {
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			rad := r.W/2 - width/2 - 1
			// Two pencil loops for the track and one firm terracotta loop,
			// closed a few degrees past the start, for the progress.
			skOvalStroke(p, cx, cy, rad, 0, 376, width*0.8, tk.Well, 2.1)
			skOvalStroke(p, cx, cy, rad+0.8, 3.2, 370, width*0.42,
				skOpaque(tk.Surface, tk.Ink, 0.18), 5.6)
			if v > 0.002 {
				skOvalStroke(p, cx, cy, rad, -90, -90+360*v, width, tk.Accent, 4.4)
				skOvalStroke(p, cx, cy, rad, -88, -90+360*v, width*0.42,
					skOpaque(tk.Surface, tk.Ink, 0.34), 9.7)
			}
		})
		return box
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := r.W/2 - width/2
		p.StrokePath(arc(cx, cy, rad, 0, 359.9), width, tk.Well)
		if v > 0.002 {
			p.StrokePath(arc(cx, cy, rad, -90, -90+360*v), width, tk.Accent)
		}
	})
	return box
}

// arc is a path along a circle, in degrees clockwise from three o'clock.
func arc(cx, cy, r, from, to float32) *ui.Path {
	p := &ui.Path{}
	steps := int(max(2, math.Abs(float64(to-from))/4))
	for i := 0; i <= steps; i++ {
		a := (from + (to-from)*float32(i)/float32(steps)) * math.Pi / 180
		x := cx + r*float32(math.Cos(float64(a)))
		y := cy + r*float32(math.Sin(float64(a)))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p
}

// check draws a check mark that writes itself in, which is the smallest
// possible confirmation and still reads as one.
func check(c *ui.Context, tk design.Palette, size float32, shown bool, col ui.Color) ui.Element {
	box := ui.Box(c).Size(size, size)
	v := float32(0)
	if shown {
		v = 1
	}
	v = box.AnimateTo("write", v, design.Snap)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if v <= 0.002 {
			return
		}
		if tk.Sketch {
			// A looser tick with a curved down-stroke, the way a quick
			// pencil tick lands.
			s := min(r.W, r.H) / 24
			x, y := r.X, r.Y
			path := (&ui.Path{}).MoveTo(x+4.4*s, y+11.8*s).
				QuadTo(x+6.4*s, y+15.4*s, x+8.6*s, y+17.8*s).
				QuadTo(x+12.4*s, y+13.4*s, x+19.4*s, y+6.4*s)
			p.StrokePath(path.Trim(0, v), max(1.8, 2.6*s), col)
			return
		}
		s := min(r.W, r.H) / 24
		path := (&ui.Path{}).
			MoveTo(r.X+5*s, r.Y+12.5*s).
			LineTo(r.X+10*s, r.Y+17.5*s).
			LineTo(r.X+19*s, r.Y+7*s)
		p.StrokePath(path.Trim(0, v), max(1.6, 2.4*s), col)
	})
	return box
}

// speaker is the play-a-word button. It is deliberately large and round:
// hearing the word is the one thing a learner reaches for constantly, and
// it should never be a small target.
//
// It is a tap rather than a button, because a focused button takes Space:
// a learner who clicked the speaker and then pressed Space to continue
// would hear the word again instead of moving on.
func speakerButton(c *ui.Context, tk design.Palette, size float32) (ui.Element, bool) {
	b := tap(c).Size(size, size).Radius(size / 2).Center()
	b.Background(b.AnimateColor("bg", pick(tk.Well, hoverWash(tk), b.Hovered()), design.Cross))
	if tk.Sketch {
		b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.14))
		skOutline(b, size/2, withAlpha(tk.Ink, 0.62), 1.6, 4.2)
	}
	// A press gives the icon a small, dry squeeze: the sound is the
	// feedback, so the motion only has to acknowledge the touch.
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.Volume2()).FontSize(size * 0.42).TextColor(tk.Text)
	})
	return b, b.Clicked()
}

// hairline is a one-pixel separator that does not read as a border.
func hairline(c *ui.Context, tk design.Palette) ui.Element {
	if tk.Sketch {
		return skRule(c, tk)
	}
	return ui.Box(c).Height(1).FillWidth().Background(tk.Border)
}

// scrollPage is the page body: a scrolling column centred to a reading
// width, so a wide window does not stretch a sentence across it.
func scrollPage(c *ui.Context, st *ui.ScrollState, maxWidth float32) ui.Element {
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(st)
	scroll.Children(func() {
		ui.Column(c).FillWidth().MaxWidth(maxWidth).PaddingX(24).PaddingY(28).Gap(20)
	})
	return scroll
}

// stagger brings a row of things in one after another, a few frames apart.
// A list that arrives all at once reads as a page; a list dealt out reads as
// something being handed to you, and the eye follows the order.
//
// run changes when the question does, which is what makes the sequence play
// again on the next question rather than only on the first.
func stagger(e ui.Element, run uint64, i int) {
	if design.Still() {
		return
	}
	v := e.Keyframes("deal", []ui.Keyframe{
		{Value: 0},
		{At: 240 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}, ui.KeyframeOptions{Run: run, Delay: time.Duration(i*45) * time.Millisecond})
	e.Opacity(v).Translate(0, (1-v)*10)
}

// typingCaret draws a solid caret at the end of a text field whose own caret
// has been hidden with CaretWidth(0). It is placed by the measured width of
// what has been typed, and it glides to each new letter rather than blinking:
// the cursor follows the hand, the way the lookup card follows the word it is
// anchored to, so typing reads as one smooth motion instead of a line that
// keeps switching itself off.
func (a *App) typingCaret(c *ui.Context, tk design.Palette, input ui.Element,
	typed string, size, padX, top, height float32) {
	if !input.Focused() {
		return
	}
	w, _ := c.MeasureText(0, ui.Span{Text: typed, Size: size, Weight: 400})
	caret := ui.Box(c).Key("caret").Absolute().Top(top).
		Width(2).Height(height).Radius(1).Background(tk.Text)
	// A short spring, not a fade: a new letter moves the target, and the
	// caret eases into it with just enough give to feel attached.
	x := caret.AnimateTo("caretX", padX+w,
		ui.Animation{Spring: ui.SpringOptions{Duration: 130 * time.Millisecond, Bounce: 0.12}})
	caret.Left(x)
}

// searchField is a search box built from the same parts as the toolkit's
// SearchField — magnifier, text input and a clear button once there is
// something to clear — with the input kept in hand so its hard-blinking
// native caret can be replaced by the spring caret. It glides after each
// letter the way the spelling box does, instead of snapping on and off.
func (a *App) searchField(c *ui.Context, tk design.Palette, query *string,
	placeholder, label string, height, radius float32, focus, fill bool) ui.Element {
	const padX, gap, iconW, fontSize float32 = 10, 6, 15, 15
	const caretH float32 = 19

	box := ui.Row(c).AlignItems(ui.Center).Gap(gap).PaddingX(padX).Height(height).
		Radius(radius).Background(tk.Surface).Border(1, tk.Border).Cursor(ui.CursorText)
	box.OnClick(func() {})
	if fill {
		box.FillWidth()
	} else {
		box.Grow(1)
	}
	var input ui.Element
	box.Children(func() {
		ui.Icon(c, lucide.Search()).FontSize(iconW).TextColor(tk.Muted).Shrink(0)
		input = ui.TextInputBase(c, query).Grow(1).MinWidth(48).FontSize(fontSize)
		input.Placeholder(placeholder).Label(label).CaretWidth(0).PaddingX(0).PaddingY(0)
		if focus {
			input.Focus()
		}
		if *query != "" {
			clear := ui.ButtonBase(c).Key("clear").Size(16, 16).Radius(8).Shrink(0).
				Background(withAlpha(tk.Muted, 0.5)).Cursor(ui.CursorPointer).Label("清除")
			clear.Draw(func(p *ui.Painter, r ui.Rect) {
				k := r.W * 0.3
				var x ui.Path
				x.MoveTo(r.X+k, r.Y+k).LineTo(r.X+r.W-k, r.Y+r.H-k).
					MoveTo(r.X+r.W-k, r.Y+k).LineTo(r.X+k, r.Y+r.H-k)
				p.StrokePath(&x, 1.5, tk.Surface)
			})
			if clear.Clicked() || input.Shortcut(0, ui.KeyEscape) {
				*query = ""
				c.Invalidate()
			}
		}
		if input.Focused() {
			w, _ := c.MeasureText(0, ui.Span{Text: *query, Size: fontSize, Weight: 400})
			x := padX + iconW + gap + w
			if br := box.Bounds(); br.W > 0 {
				right := br.W - padX - 2
				if *query != "" {
					right -= 22
				}
				if x > right {
					x = max(padX+iconW+gap, right)
				}
			}
			caret := ui.Box(c).Key("caret").Absolute().Top((height - caretH) / 2).
				Width(2).Height(caretH).Radius(1).Background(tk.Text).IgnoreInput(true)
			cx := caret.AnimateTo("caretX", x, ui.Animation{
				Spring: ui.SpringOptions{Duration: 130 * time.Millisecond, Bounce: 0.12},
			})
			caret.Left(cx)
		}
	})
	if box.Clicked() {
		input.Focus()
	}
	if tk.Sketch {
		box = skField(box, tk, radius)
	} else if input.Focused() {
		box.BorderColor(tk.Accent)
	} else if box.Hovered() {
		box.BorderColor(mixColor(tk.Border, tk.Text, 0.25))
	}
	return box
}

// countField is a compact numeric input for the group length. It shares the
// spelling box's spring caret and has no stepper: one small box is enough.
//
// The caret is drawn at padX + textWidth, clamped to the field: the padding
// was missing before, so the caret sat in the middle of "11" and escaped the
// box when the text was cleared. The bound string is never rewritten while
// the field is focused — doing so reset the editor's own cursor and made the
// caret jump in front of what was typed. It is normalised only on blur/Enter.
func (a *App) countField(c *ui.Context, tk design.Palette, width float32) ui.Element {
	const padX, fontSize, caretH float32 = 9, 13, 17

	box := ui.Row(c).AlignItems(ui.Center).PaddingX(padX).Height(30).Width(width).
		Radius(10).Background(tk.Surface).Border(1, tk.Border).Cursor(ui.CursorText)
	box.OnClick(func() {})
	var input ui.Element
	box.Children(func() {
		input = ui.TextInputBase(c, &a.typingCountText).Grow(1).MinWidth(24).
			FontSize(fontSize).CaretWidth(0).PaddingX(0).PaddingY(0).
			Label("每组词数")
		focused := input.Focused()
		if focused != a.countFieldFocused {
			if !focused {
				a.setTypingCount(a.typingCount)
			}
			a.countFieldFocused = focused
		}
		if focused && input.Shortcut(0, ui.KeyEnter) {
			a.commitCountText()
		}
		if focused {
			w, _ := c.MeasureText(0, ui.Span{Text: a.typingCountText,
				Size: fontSize, Weight: 400})
			x := padX + w
			if right := width - padX - 2; x > right {
				x = right
			}
			if x < padX {
				x = padX
			}
			caret := ui.Box(c).Key("caret").Absolute().Top((30 - caretH) / 2).
				Width(2).Height(caretH).Radius(1).Background(tk.Text).IgnoreInput(true)
			cx := caret.AnimateTo("caretX", x, ui.Animation{
				Spring: ui.SpringOptions{Duration: 130 * time.Millisecond, Bounce: 0.12},
			})
			caret.Left(cx)
		}
	})
	if box.Clicked() {
		input.Focus()
	}
	if tk.Sketch {
		box = skField(box, tk, 10)
	} else if input.Focused() {
		box.BorderColor(tk.Accent)
	} else if box.Hovered() {
		box.BorderColor(mixColor(tk.Border, tk.Text, 0.25))
	}
	return box
}

// gap is a spacer of a number of grid units.
func gap(c *ui.Context, units float32) ui.Element {
	return ui.Box(c).Height(design.Unit * units).Shrink(0)
}

// TileState is how an option reads.
type TileState int

// What an option can read as.
const (
	// TileIdle is an option waiting to be chosen.
	TileIdle TileState = iota
	// TileSelected is the option the learner picked, before judging.
	TileSelected
	// TileCorrect is the right answer, after judging.
	TileCorrect
	// TileWrong is a wrong pick.
	TileWrong
	// TileMuted is an option that is neither.
	TileMuted
	// TileMatched is a pair that has just been made: the one state in a
	// matching board that means yes rather than no.
	TileMatched
)

// option is one answer in a multiple choice, and in a match's columns.
//
// The four states are the whole feedback vocabulary of a lesson: chosen,
// right, wrong, and out of the running. The tint carries the verdict, the
// border carries the choice, and the mark that writes itself in carries the
// confirmation, so no state is told by colour alone.
func option(c *ui.Context, tk design.Palette, key any, label, sub string, st TileState, height float32) (ui.Element, bool) {
	return optionN(c, tk, key, label, sub, st, height, 0)
}

// optionN is option with a shortcut number in front of the text. The number is
// not decoration: it is what makes 1-4 a real way to answer, so a learner can
// keep both hands on the keyboard and their eyes on the question.
func optionN(c *ui.Context, tk design.Palette, key any, label, sub string, st TileState, height float32, num int) (ui.Element, bool) {
	// The content is left-aligned rather than centred: a number in a
	// centred row moves with the length of the text, and four numbers at
	// four different heights is a list that cannot be scanned with the eye
	// or answered with the fingers without looking down.
	t := tap(c).Key(key).Height(height).PaddingX(14).PaddingY(8).
		Radius(design.RadiusField).Row().AlignItems(ui.Center).Justify(ui.Start).
		Gap(12)

	bg, bd, fg := tk.Surface, tk.Border, tk.Text
	mark := ui.Color{}
	switch st {
	case TileSelected:
		bg, bd = tk.Raised, tk.BorderStrong
	case TileCorrect:
		bg, bd, fg = tk.SuccessTint, tk.Success, tk.Success
		mark = tk.Success
	case TileWrong:
		bg, bd, fg = tk.ErrorTint, tk.Error, tk.Error
		mark = tk.Error
	case TileMuted:
		fg = tk.Muted
	case TileMatched:
		bg, bd, fg = tk.SuccessTint, tk.Success, tk.Success
	}

	if tk.Sketch {
		// A tile is a little paper slip: fill by state, a firm hand-drawn
		// edge in the verdict's colour, and a pencil shadow while it waits
		// to be answered.
		t.Border(0, ui.Transparent)
		bg2, line2 := bg, withAlpha(tk.Ink, 0.55)
		switch st {
		case TileSelected:
			line2 = withAlpha(tk.Ink, 0.88)
		case TileCorrect, TileMatched:
			line2 = tk.Success
			bg2 = tk.SuccessTint
		case TileWrong:
			line2 = tk.Error
			bg2 = tk.ErrorTint
		case TileMuted:
			line2 = withAlpha(tk.Ink, 0.18)
		}
		t.Background(t.AnimateColor("bg", bg2, design.Cross))
		if st == TileIdle || st == TileSelected {
			t.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.13))
		}
		seed := skSeed(label) + float32(num)*3.1
		wob := float32(1.5)
		if st == TileSelected || st == TileCorrect || st == TileMatched {
			wob = 2.0
		}
		t.Draw(func(p *ui.Painter, r ui.Rect) {
			skStrokeOutline(p, r, design.RadiusField-2, line2, wob, seed)
		})
	} else {
		t.Border(1, tk.Border)
		t.Background(t.AnimateColor("bg", bg, design.Cross))
		t.BorderColor(t.AnimateColor("bd", bd, design.Cross))
	}
	pressPose(t)

	// A wrong pick shakes once, and only once: the motion is the message,
	// and a message repeated is noise.
	if st == TileWrong {
		x := t.Keyframes("shake", []ui.Keyframe{
			{Value: 0},
			{At: 50 * time.Millisecond, Value: -7},
			{At: 130 * time.Millisecond, Value: 6},
			{At: 210 * time.Millisecond, Value: -3},
			{At: 280 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
		}, ui.KeyframeOptions{})
		t.Translate(x, 0)
	}

	// A pair landing overshoots by six percent and settles back: a small
	// physical nod, the same gesture whether the tile was tapped first or
	// second. It plays once, on the frame the pair is made.
	if st == TileMatched {
		pop := t.Keyframes("land", []ui.Keyframe{
			{Value: 1},
			{At: 110 * time.Millisecond, Value: 1.055, Ease: ui.EaseOut},
			{At: 300 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{})
		t.Scale(pop, pop)
		mark = tk.Success
		t.Disabled(true)
	}

	t.Children(func() {
		if num > 0 {
			badge := ui.Box(c).Size(22, 22).Radius(7).Center().Shrink(0)
			numBg, numFg := ui.Transparent, tk.Faint
			switch st {
			case TileSelected:
				numBg, numFg = tk.Ink, tk.InkText
			case TileCorrect, TileMatched:
				numBg, numFg = tk.Success, tk.Bg
			case TileWrong:
				numBg, numFg = tk.Error, tk.Bg
			}
			badge.Background(badge.AnimateColor("bg", numBg, design.Cross))
			badge.Border(1, tk.Border)
			badge.Children(func() {
				text(c, itoa(num), design.SizeMicro, 600, numFg)
			})
		}
		ui.Column(c).Gap(2).Grow(1).Basis(0).AlignItems(ui.Start).Children(func() {
			// A meaning is allowed two lines and no more: a dictionary
			// entry that runs to five lines makes four options four
			// different heights, and a board of them cannot be scanned.
			text(c, label, design.SizeBody, 500, fg).TextAlign(ui.Start).
				MaxLines(2).Ellipsis("…").LineHeight(1.22)
			if sub != "" {
				text(c, sub, design.SizeCaption, 400, tk.Faint).TextAlign(ui.Start).
					MaxLines(1).Ellipsis("…")
			}
		})
		if mark != (ui.Color{}) {
			ui.Row(c).Absolute().Right(14).Top((height - 20) / 2).Children(func() {
				if st == TileCorrect || st == TileMatched {
					check(c, tk, 20, true, mark)
				} else {
					ui.Icon(c, lucide.X()).FontSize(17).TextColor(mark)
				}
			})
		}
	})
	return t, t.Clicked()
}

// windowIn is how far a window has come in from behind the page, or how far
// it has gone back: 0 is not there yet, 1 is home. It is read from the clock
// because the app rebuilds its windows every frame, and an entrance kept in a
// window's own state never gets a second frame to play in.
func windowIn(shownAt, closeAt time.Time, closing bool) float32 {
	if closing {
		if closeAt.IsZero() {
			return 0
		}
		t := float32(time.Since(closeAt)) / float32(design.SheetExit)
		return max(0, 1-min(1, t))
	}
	// A physical spring rather than a cubic ease: panels arrive with a
	// fraction of overshoot and settle, which reads as an object with mass.
	return design.SpringIn(shownAt, 0.36, 0.82)
}

// windowSurface paints a window's surface for the part of its entrance it
// has reached, and asks for the next frame while it is still arriving.
//
// The entrance fades and lifts the window as a whole, never a layer inside
// it: the surface keeps the palette's own hairline border and its own alpha,
// so a quiet border stays quiet in both appearances instead of turning into
// a solid white or black outline while the window arrives.
//
// The shadow is fixed, not scaled by k. Scaling both the shadow and the
// panel by the same entrance would fade the shadow twice, and it would seem
// to arrive after the window it belongs to. Opacity(k) already fades the
// shadow along with the surface, so the window and its shadow appear as one
// object — which is the rule every popup in the app follows.
func windowSurface(c *ui.Context, tk design.Palette, panel ui.Element, k float32, closing bool) {
	windowSurfaceWith(c, tk, panel, k, closing,
		ui.Pose{Y: 14, Scale: 0.975, Fade: 1},
		ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.18}})
}

// windowSurfaceWith paints a window's surface with a caller's own entrance
// pose and spring. It exists so one窗口 — the avatar chooser — can arrive
// with a more playful spring while every other sheet keeps its usual quiet
// one; the two share every pixel of the surface itself.
func windowSurfaceWith(c *ui.Context, tk design.Palette, panel ui.Element, k float32, closing bool, start ui.Pose, spring ui.Animation) {
	sidePanelSurface(tk, panel)
	windowPoseWith(c, panel, closing, start, spring)
}

// sidePanelSurface paints what every side window shares: a sheet flush to an
// edge, the word sheet, a popover and the course outline. It owns the fill,
// the hairline, the two shadows and, in the sketch look, the paper sheet with
// its pencil double edge; the caller owns the shape — the radius and which
// corners are rounded — so a sheet pinned to one edge and a card inset from
// it still read as the same object arriving.
func sidePanelSurface(tk design.Palette, panel ui.Element) {
	// Two shadows: a tight one that draws the edge of the sheet, and a wide
	// one that lifts it off the page. The wide one is what makes a large
	// sheet read as a window rather than as part of the page, so it stays
	// strong even though the palette's small card needs only a hint.
	ambient := float32(0.16)
	key := float32(0.50)
	if tk.Dark {
		ambient, key = 0.30, 0.72
	}
	border := tk.Border
	if tk.Festive {
		border = withAlpha(tk.Gold, 0.30)
	}
	if tk.Sketch {
		// A sheet laid on the desk: hard pencil shadow, a wobbly double ink
		// edge, and the same spring entrance as every other look.
		panel.Background(tk.Surface).
			Border(0, ui.Transparent).
			Shadow(5, 6, 0, 0, ui.RGBA(43, 43, 43, 0.16)).
			Shadow(0, 34, 80, -26, ui.RGBA(43, 43, 43, 0.20)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if r.W < 12 || r.H < 12 {
					return
				}
				inset := float32(2.2)
				rr := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}
				seed := skRectSeed(r) + 4.4
				skWobbleStroke(p, rr, 21, 1.6, seed, 2.2, skOpaque(tk.Surface, tk.Ink, 0.82))
				skWobbleStroke(p, rr, 22, 2.2, seed+7.7, 1.0, skOpaque(tk.Surface, tk.Ink, 0.36))
			})
		return
	}
	panel.Background(tk.Surface).
		Border(1, border).
		Shadow(0, 8, 18, -4, ui.RGBA(0, 0, 0, ambient)).
		Shadow(0, 40, 100, -24, ui.RGBA(0, 0, 0, key))
}

// windowPose runs a window's entrance and retreat on the compositor rather
// than rebuilding the whole view every frame: the first build places the
// panel at the start pose and asks for one more frame, and that frame hands
// the rest of the spring to AnimatePose, whose frames only paint. The result
// is the same spring as windowIn, without a full page rebuild per frame.
func windowPose(c *ui.Context, panel ui.Element, closing bool) {
	windowPoseWith(c, panel, closing,
		ui.Pose{Y: 14, Scale: 0.975, Fade: 1},
		ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.18}})
}

// windowPoseWith runs the compositor entrance/retreat with a caller's pose.
// The first build places the panel at start and asks for one more frame;
// that frame hands the spring to AnimatePose, whose frames only paint.
func windowPoseWith(c *ui.Context, panel ui.Element, closing bool, start ui.Pose, spring ui.Animation) {
	if design.Still() {
		return
	}
	if closing {
		panel.AnimatePose(start, ui.Animation{Duration: design.SheetExit, Ease: ui.EaseOut})
		return
	}
	entered := ui.Local(panel, "window-entered", func() bool { return false })
	if !*entered {
		*entered = true
		panel.AnimatePose(start, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
		c.Invalidate()
		return
	}
	panel.AnimatePose(ui.Pose{}, spring)
}

// windowLook paints a window's surface and builds the column its contents go
// in, inside the panel. Every window in the app arrives this way — the whole
// window fading up from the page and settling the last few points into place
// — so a sheet, a card and a popover read as the same kind of thing arriving.
// The contents are built with panel.Children, or they would be laid out
// beside the panel rather than in it.
func windowLook(c *ui.Context, tk design.Palette, panel ui.Element, k float32, closing bool, contents func()) {
	windowSurface(c, tk, panel, k, closing)
	panel.Children(func() {
		inner := ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0)
		inner.Children(contents)
	})
}

// titleBarHeight is the room the window gives its own bar: as tall as the
// room its controls need on the macOS of the day, and a usual bar when the
// title bar is hidden in full screen and reports nothing.
func titleBarHeight(c *ui.Context) float32 {
	tb := c.TitleBar()
	if tb.Height > 0 {
		return max(tb.Height, 52)
	}
	return 64
}

// shell is the window's frame: the bar across the top, then the page.
//
// The bar is a dragging region, because the window has no title bar of its
// own; anything clickable inside it still takes its clicks, as a child of a
// drag region should.
func shell(c *ui.Context, tk design.Palette, barContent func(), body func()) {
	ui.Column(c).Fill().Background(tk.Bg).Children(func() {
		tb := c.TitleBar()
		height := titleBarHeight(c)
		left := max(tb.Left, 78) + 8
		// The festival string goes down first, so the bar's controls and the
		// page sit over it and only the ornaments' tips show.
		if tk.Festive {
			festiveGarland(c, tk, height)
		}
		// The sketch theme's paper, grain and corner doodles go down first
		// too, so the bar's controls and the page sit over them.
		if tk.Sketch {
			sketchBackdrop(c, tk, height)
		}
		row := ui.Row(c).Height(height).Shrink(0).Padding(0, 20, 0, left).
			AlignItems(ui.Center).Gap(12).DragWindow()
		row.Children(barContent)
		body()
		// Snow is the last thing drawn and the first thing forgotten: it
		// carries no information and takes no clicks.
		if tk.Festive {
			festiveSnow(c, tk)
			festiveFrame(c)
		}
	})
}

// sheetScrim draws a dialog's backdrop. A large window blurs the page behind
// it; a small popover leaves the page untouched and only offers a transparent
// click-away. Either way the backdrop fades in on the compositor, so every
// sheet arrives without rebuilding the page each frame.
func sheetScrim(c *ui.Context, tk design.Palette, closing bool, blur bool, onClick func()) {
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		if blur {
			back.Material(glass.Blur{Radius: 18})
		}
		op := float32(1)
		if closing {
			op = 0
		} else {
			entered := ui.Local(back, "scrim-entered", func() bool { return false })
			if !*entered {
				*entered = true
				// Start invisible, then let the next frames fade the scrim up.
				// Setting the opacity directly avoids a one-frame flash from
				// the default 1 down to 0.
				back.Opacity(0)
				c.Invalidate()
				if onClick != nil {
					back.OnClick(onClick)
				}
				return
			}
		}
		back.Opacity(back.AnimateTo("scrim-fade", op, design.Cross))
		if onClick != nil && !closing {
			back.OnClick(onClick)
		}
	})
}

// moreReveal staggers the rows revealed by 加载剩余 N 条: the first new row
// rises in at once and the rest follow a frame later each, so the list
// opens out instead of jumping to its full height in one frame.
func (a *App) moreReveal(c *ui.Context, row ui.Element, i, base int) {
	if a.moreAt.IsZero() || i < base {
		return
	}
	age := time.Since(a.moreAt)
	if age > 900*time.Millisecond {
		a.moreAt = time.Time{}
		return
	}
	c.AnimationFrame()
	d := time.Duration(i-base) * 28 * time.Millisecond
	t := float32(age-d) / float32(260*time.Millisecond)
	if t <= 0 {
		row.Opacity(0).Translate(0, 8)
		return
	}
	if t >= 1 {
		return
	}
	e := 1 - (1-t)*(1-t)*(1-t)
	row.Opacity(e).Translate(0, 8*(1-e))
}

// absf is the float32 magnitude used by small spring-ish tracking checks.
func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
