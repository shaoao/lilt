package views

import (
	"embed"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// The hand-drawn portraits built into the app, in two deliberately different
// families. Doodle is the warm paper-and-ink set the app already shipped:
// soft lines, cream grounds and small props. Ink is the black-marker set:
// bold ink strokes, flat colour blocks and little sparkles. They are small
// enough to live in the binary, and a learner picks one on 我的.
//
//go:embed avatars/*.svg
var doodleAvatarFS embed.FS

//go:embed inkavatars/*.svg
var inkAvatarFS embed.FS

// The four small faces of the app switcher are Doodle portraits too, chosen
// from portraits that are not offered in the avatar picker so an app's icon
// and a person's portrait never look alike.
//
//go:embed appicons/*.svg
var appIconFS embed.FS

const (
	styleDoodle = "doodle"
	styleInk    = "ink"

	genderMale   = "m"
	genderFemale = "f"
)

type avatarOption struct {
	Key    string
	Name   string
	Style  string
	Gender string
	File   string
}

// doodleAvatars is the first family. The original twenty keep their old keys
// so a portrait saved before the update still opens; the nineteen added
// alongside come from the gallery's explicit masculine and feminine cuts.
var doodleAvatars = []avatarOption{
	{"alex", "Alex", styleDoodle, genderFemale, "Alex.svg"},
	{"amir", "Amir", styleDoodle, genderMale, "Amir.svg"},
	{"anas", "Anas", styleDoodle, genderMale, "Anas.svg"},
	{"aria", "Aria", styleDoodle, genderFemale, "Aria.svg"},
	{"avery", "Avery", styleDoodle, genderFemale, "Avery.svg"},
	{"chris", "Chris Kim", styleDoodle, genderFemale, "Chris Kim.svg"},
	{"cleo", "Cleo", styleDoodle, genderMale, "Cleo.svg"},
	{"ellis", "Ellis", styleDoodle, genderFemale, "Ellis.svg"},
	{"harper", "Harper", styleDoodle, genderFemale, "Harper.svg"},
	{"jordan", "Jordan", styleDoodle, genderMale, "Jordan.svg"},
	{"kai", "Kai", styleDoodle, genderMale, "Kai.svg"},
	{"leo", "Leo", styleDoodle, genderFemale, "Leo.svg"},
	{"max", "Max", styleDoodle, genderMale, "Max.svg"},
	{"maya", "Maya", styleDoodle, genderFemale, "Maya.svg"},
	{"nora", "Nora", styleDoodle, genderFemale, "Nora.svg"},
	{"oliver", "Oliver", styleDoodle, genderMale, "Oliver.svg"},
	{"sam", "Sam", styleDoodle, genderMale, "Sam.svg"},
	{"sara", "Sara", styleDoodle, genderFemale, "Sara.svg"},
	{"sasha", "Sasha", styleDoodle, genderFemale, "Sasha.svg"},
	{"skyler", "Skyler", styleDoodle, genderFemale, "Skyler.svg"},

	{"doodle-alex-m", "Alex", styleDoodle, genderMale, "Alex-m.svg"},
	{"doodle-anas-m", "Anas", styleDoodle, genderMale, "Anas-m.svg"},
	{"doodle-chris-m", "Chris Kim", styleDoodle, genderMale, "Chris-Kim-m.svg"},
	{"doodle-cleo-m", "Cleo", styleDoodle, genderMale, "Cleo-m.svg"},
	{"doodle-ellis-m", "Ellis", styleDoodle, genderMale, "Ellis-m.svg"},
	{"doodle-harper-m", "Harper", styleDoodle, genderMale, "Harper-m.svg"},
	{"doodle-maya-m", "Maya", styleDoodle, genderMale, "Maya-m.svg"},
	{"doodle-sara-m", "Sara", styleDoodle, genderMale, "Sara-m.svg"},
	{"doodle-skyler-m", "Skyler", styleDoodle, genderMale, "Skyler-m.svg"},
	{"doodle-taylor-m", "Taylor", styleDoodle, genderMale, "Taylor-m.svg"}, // 10 masculine

	{"doodle-adalee-f", "Ada Lee", styleDoodle, genderFemale, "Ada-Lee-f.svg"},
	{"doodle-amir-f", "Amir", styleDoodle, genderFemale, "Amir-f.svg"},
	{"doodle-jordan-f", "Jordan", styleDoodle, genderFemale, "Jordan-f.svg"},
	{"doodle-leo-f", "Leo", styleDoodle, genderFemale, "Leo-f.svg"},
	{"doodle-max-f", "Max", styleDoodle, genderFemale, "Max-f.svg"},
	{"doodle-maya-f", "Maya", styleDoodle, genderFemale, "Maya-f.svg"},
	{"doodle-nora-f", "Nora", styleDoodle, genderFemale, "Nora-f.svg"},
	{"doodle-sara-f", "Sara", styleDoodle, genderFemale, "Sara-f.svg"},
	{"doodle-taylor-f", "Taylor", styleDoodle, genderFemale, "Taylor-f.svg"}, // 9 feminine
}

// inkAvatars is the second family: forty portraits, twenty on each side,
// picked from the gallery's ink set for strong silhouettes and a spread of
// backgrounds.
var inkAvatars = []avatarOption{
	{"ink-ada-m", "Ada Lee", styleInk, genderMale, "ada-m.svg"},
	{"ink-alex-m", "Alex", styleInk, genderMale, "alex-m.svg"},
	{"ink-amir-m", "Amir", styleInk, genderMale, "amir-m.svg"},
	{"ink-anas-m", "Anas", styleInk, genderMale, "anas-m.svg"},
	{"ink-aria-m", "Aria", styleInk, genderMale, "aria-m.svg"},
	{"ink-avery-m", "Avery", styleInk, genderMale, "avery-m.svg"},
	{"ink-chris-m", "Chris Kim", styleInk, genderMale, "chris-m.svg"},
	{"ink-cleo-m", "Cleo", styleInk, genderMale, "cleo-m.svg"},
	{"ink-ellis-m", "Ellis", styleInk, genderMale, "ellis-m.svg"},
	{"ink-harper-m", "Harper", styleInk, genderMale, "harper-m.svg"},
	{"ink-jordan-m", "Jordan", styleInk, genderMale, "jordan-m.svg"},
	{"ink-leo-m", "Leo", styleInk, genderMale, "leo-m.svg"},
	{"ink-max-m", "Max", styleInk, genderMale, "max-m.svg"},
	{"ink-nora-m", "Nora", styleInk, genderMale, "nora-m.svg"},
	{"ink-oliver-m", "Oliver", styleInk, genderMale, "oliver-m.svg"},
	{"ink-sam-m", "Sam", styleInk, genderMale, "sam-m.svg"},
	{"ink-sara-m", "Sara", styleInk, genderMale, "sara-m.svg"},
	{"ink-sasha-m", "Sasha", styleInk, genderMale, "sasha-m.svg"},
	{"ink-skyler-m", "Skyler", styleInk, genderMale, "skyler-m.svg"},
	{"ink-taylor-m", "Taylor", styleInk, genderMale, "taylor-m.svg"},

	{"ink-ada-f", "Ada Lee", styleInk, genderFemale, "ada-f.svg"},
	{"ink-alex-f", "Alex", styleInk, genderFemale, "alex-f.svg"},
	{"ink-amir-f", "Amir", styleInk, genderFemale, "amir-f.svg"},
	{"ink-anas-f", "Anas", styleInk, genderFemale, "anas-f.svg"},
	{"ink-aria-f", "Aria", styleInk, genderFemale, "aria-f.svg"},
	{"ink-avery-f", "Avery", styleInk, genderFemale, "avery-f.svg"},
	{"ink-chris-f", "Chris Kim", styleInk, genderFemale, "chris-f.svg"},
	{"ink-cleo-f", "Cleo", styleInk, genderFemale, "cleo-f.svg"},
	{"ink-ellis-f", "Ellis", styleInk, genderFemale, "ellis-f.svg"},
	{"ink-harper-f", "Harper", styleInk, genderFemale, "harper-f.svg"},
	{"ink-jordan-f", "Jordan", styleInk, genderFemale, "jordan-f.svg"},
	{"ink-max-f", "Max", styleInk, genderFemale, "max-f.svg"},
	{"ink-maya-f", "Maya", styleInk, genderFemale, "maya-f.svg"},
	{"ink-nora-f", "Nora", styleInk, genderFemale, "nora-f.svg"},
	{"ink-oliver-f", "Oliver", styleInk, genderFemale, "oliver-f.svg"},
	{"ink-sam-f", "Sam", styleInk, genderFemale, "sam-f.svg"},
	{"ink-sara-f", "Sara", styleInk, genderFemale, "sara-f.svg"},
	{"ink-sasha-f", "Sasha", styleInk, genderFemale, "sasha-f.svg"},
	{"ink-skyler-f", "Skyler", styleInk, genderFemale, "skyler-f.svg"},
	{"ink-taylor-f", "Taylor", styleInk, genderFemale, "taylor-f.svg"},
}

var avatarOptions = append(append([]avatarOption{}, doodleAvatars...), inkAvatars...)

var avatarIndex = func() map[string]avatarOption {
	m := make(map[string]avatarOption, len(avatarOptions))
	for _, o := range avatarOptions {
		m[o.Key] = o
	}
	return m
}()

var (
	avatarSVGCache = map[string]*ui.SVG{}
	appIconCache   = map[string]*ui.SVG{}
)

// avatarFor returns the learner's chosen portrait, or nil when the default
// monogram is showing. Unknown keys fall back to the monogram so a record
// naming a portrait this build dropped still opens.
func (a *App) avatarFor() *ui.SVG {
	return avatarByKey(a.Prog.Settings.Avatar)
}

func avatarByKey(key string) *ui.SVG {
	if key == "" {
		return nil
	}
	if svg, ok := avatarSVGCache[key]; ok {
		return svg
	}
	o, ok := avatarIndex[key]
	if !ok {
		return nil
	}
	var b []byte
	var err error
	if o.Style == styleInk {
		b, err = inkAvatarFS.ReadFile("inkavatars/" + o.File)
	} else {
		b, err = doodleAvatarFS.ReadFile("avatars/" + o.File)
	}
	if err != nil {
		return nil
	}
	svg := ui.MustParseSVG(b)
	avatarSVGCache[key] = svg
	return svg
}

// trimAvatarCache drops parsed portraits the picker loaded, keeping only the
// one on the learner's card: an idle app should not sit on eighty SVG trees.
func trimAvatarCache(keep string) {
	for k := range avatarSVGCache {
		if k != keep {
			delete(avatarSVGCache, k)
		}
	}
}

// appIcon returns one of the switcher's four illustrated faces.
func appIcon(name string) *ui.SVG {
	if svg, ok := appIconCache[name]; ok {
		return svg
	}
	b, err := appIconFS.ReadFile("appicons/" + name + ".svg")
	if err != nil {
		return nil
	}
	svg := ui.MustParseSVG(b)
	appIconCache[name] = svg
	return svg
}

// avatarImage draws a portrait clipped to a circle of the given size.
func avatarImage(c *ui.Context, svg *ui.SVG, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Radius(size/2).
		ClipInset(0, 0, 0, 0, size/2).Shrink(0).Center()
	box.Children(func() {
		ui.Image(c, svg).Size(size, size).IgnoreInput(true)
	})
	return box
}

// toggleAvatarPicker opens or closes the chooser under the profile portrait.
func (a *App) toggleAvatarPicker(c *ui.Context) {
	if a.avatarPickOpen {
		a.closeAvatarPicker(c)
		return
	}
	a.avatarPickOpen = true
	a.avatarPickTab = 0
	a.avatarPickSex = avatarSexAll
	a.avatarPickLoading = false
	a.avatarPickChoice = ""
}

// closeAvatarPicker drops the chooser from the page. The panel's compositor
// transition then plays a copy of its last frame out: the page is built
// just once without it, never once per frame, so the retreat stays smooth.
// The panel collapses upward (top edge fixed, bottom rising) while the rows
// below it ride up by the same distance, so content and animation stay in
// step instead of the rows jumping home before the panel has finished.
func (a *App) closeAvatarPicker(c *ui.Context) {
	if !a.avatarPickOpen {
		return
	}
	a.avatarPickOpen = false
	a.avatarPickLoading = false
	a.avatarPickChoice = ""
	a.avatarPickTab, a.avatarPickSex = 0, avatarSexAll
	trimAvatarCache(a.Prog.Settings.Avatar)
}

// pickAvatar starts the short load on a tapped portrait: its ring spins
// while the choice is applied, then the chooser retreats.
func (a *App) pickAvatar(c *ui.Context, key string) {
	if a.avatarPickLoading {
		return
	}
	a.avatarPickLoading = true
	a.avatarPickChoice = key
	a.avatarPickAt = c.Now()
}

// commitAvatarPick saves the chosen portrait and closes the chooser.
func (a *App) commitAvatarPick(c *ui.Context) {
	a.Prog.Settings.Avatar = a.avatarPickChoice
	a.save()
	a.closeAvatarPicker(c)
}

const (
	avatarSexAll    = 0
	avatarSexMale   = 1
	avatarSexFemale = 2

	// avatarPickLoad is how long a tap shows its loading ring before the
	// portrait lands: long enough to read as work, short enough not to
	// feel like a wait.
	avatarPickLoad = 420 * time.Millisecond

	// The chooser and the rows beneath it share these timings so they move
	// as one piece: the panel fades in over avatarPanelOpen, collapses away
	// over avatarPanelClose, and the rows glide the same distance alongside.
	avatarPanelOpen  = 320 * time.Millisecond
	avatarPanelClose = 200 * time.Millisecond
)

// avatarFollow returns the transition for the rows under the chooser. They
// slide down as the panel opens and ride back up as it retracts, at the same
// duration and easing as the panel, so the gap beneath it closes smoothly
// instead of the rows jumping home before the panel has finished leaving.
func (a *App) avatarFollow() ui.ElementTransition {
	if design.Still() {
		return ui.ElementTransition{Duration: -1}
	}
	if a.avatarPickOpen {
		return ui.ElementTransition{Position: true, Duration: avatarPanelOpen, Ease: ui.EaseOut}
	}
	return ui.ElementTransition{Position: true, Duration: avatarPanelClose, Ease: ui.EaseInOut}
}

// avatarPicker is the chooser on 我的: two style tabs (Doodle first, Ink
// second), a gender filter written only with the symbols, and a grid of
// faces. 收起 sits at the right end of the filter row; every face carries
// its gender mark, the chosen one a ring and a tick, and the one being
// applied a spinning ring until it lands. Both tabs and filters re-enter
// the grid with a short slide; the box itself drops in and lifts away as
// one piece on the compositor, so even 40 faces move smoothly.
func (a *App) avatarPicker(c *ui.Context, tk design.Palette) {
	if !a.avatarPickOpen {
		return
	}
	if a.avatarPickLoading {
		if c.Now().Sub(a.avatarPickAt) >= avatarPickLoad {
			a.commitAvatarPick(c)
			return
		}
		c.After(time.Until(a.avatarPickAt.Add(avatarPickLoad)))
	}
	style := a.avatarPickTab
	if style != 1 {
		style = 0
	}
	panel := ui.Column(c).Key("avatar-picker").FillWidth().Padding(14).Radius(14).Background(tk.Well).Gap(10)
	if tk.Sketch {
		panel = skFrame(panel, tk, 14)
	}
	if !design.Still() {
		// The whole box drops in as it fades up. On the way out it
		// collapses upward: its top edge stays put while its bottom rises
		// and fades, so it takes its own space away as it goes. The rows
		// below carry avatarFollow, sliding up by exactly that space over
		// the same 200 ms. Both run on the compositor's copy of the last
		// frame, so no page rebuild happens while anything moves, however
		// many faces are inside: that is what keeps the retreat smooth and
		// the content in step with it.
		panel.Transition(ui.ElementTransition{
			Duration:     avatarPanelOpen,
			Ease:         ui.EaseOut,
			ExitDuration: avatarPanelClose,
			ExitEase:     ui.EaseInOut,
			Enter:        &ui.Motion{Y: -14, Opacity: 0},
			Exit:         &ui.Motion{Collapse: true, Opacity: 0},
		})
	}
	panel.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			track := ui.Row(c).Padding(3).Radius(12).Background(tk.Surface).
				Border(1, tk.Border).Gap(2)
			track.Children(func() {
				a.avatarStyleTab(c, tk, 0, "Doodle", "alex")
				a.avatarStyleTab(c, tk, 1, "Ink", "ink-alex-m")
			})
			ui.Spacer(c).Grow(1)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				for i, g := range []string{"全部", "♂", "♀"} {
					sel := a.avatarPickSex == i
					b := tap(c).Key("avatar-sex:" + itoa(i)).Height(26).PaddingX(9).Radius(13).
						Center().Cursor(ui.CursorPointer)
					bg := ui.Transparent
					if sel {
						bg = withAlpha(tk.Accent, 0.16)
					} else if b.Hovered() {
						bg = tk.Surface
					}
					b.Background(b.AnimateColor("bg", bg, design.Cross))
					b.Children(func() {
						fg, weight := tk.Muted, 500
						if sel {
							fg, weight = tk.Accent, 600
						}
						text(c, g, 12, weight, fg)
					})
					if b.Clicked() && !sel && !a.avatarPickLoading {
						a.avatarPickSex = i
						c.Invalidate()
					}
				}
			})
			closeB := tap(c).Key("avatar-pick-close").Height(26).PaddingX(9).Radius(13).
				Center().Cursor(ui.CursorPointer)
			if closeB.Hovered() {
				closeB.Background(tk.Surface)
			}
			closeB.Children(func() {
				text(c, "收起", design.SizeMicro, 500, tk.Muted)
			})
			if closeB.Clicked() {
				a.closeAvatarPicker(c)
				c.Invalidate()
			}
		})

		desc := "Doodle · " + itoa(len(doodleAvatars)) + " 个手绘涂鸦：奶油底色、软线稿与小道具"
		if style == 1 {
			desc = "Ink · " + itoa(len(inkAvatars)) + " 个墨线肖像：纯黑墨线、大色块与星芒"
		}
		text(c, desc, 11, 400, tk.Faint)

		grid := ui.Row(c).Key("avatar-grid:" + itoa(style) + ":" + itoa(a.avatarPickSex)).
			FillWidth().Wrap().Gap(10).Justify(ui.SpaceBetween)
		grid.Children(func() {
			if style == 0 && a.avatarPickSex == avatarSexAll {
				a.avatarDefaultTile(c, tk)
			}
			list := doodleAvatars
			if style == 1 {
				list = inkAvatars
			}
			for _, o := range list {
				if a.avatarPickSex == avatarSexMale && o.Gender != genderMale {
					continue
				}
				if a.avatarPickSex == avatarSexFemale && o.Gender != genderFemale {
					continue
				}
				a.avatarChoiceTile(c, tk, o)
			}
		})
		// The grid's entrance rides the compositor, not a per-frame spring.
		// design.Enter invalidates every frame to drive its pose, re-running
		// the hand-drawn tile builders each frame; in the sketch theme that
		// doubled the open animation's frame cost. An ElementTransition
		// animates the compositor's copy of the keyed tiles instead.
		if !design.Still() {
			grid.Transition(ui.ElementTransition{
				Duration: design.Cross.Duration,
				Ease:     ui.EaseOut,
				Enter:    &ui.Motion{Y: -8, Opacity: 0},
			})
		}
	})
}

// avatarStyleTab is one of the chooser's two family tabs: a little face from
// the family, its name and how many portraits it holds.
func (a *App) avatarStyleTab(c *ui.Context, tk design.Palette, tab int, label, swatch string) {
	sel := a.avatarPickTab == tab
	b := tap(c).Key("avatar-tab:" + itoa(tab)).Height(32).PaddingX(10).Radius(9).
		Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if sel {
		bg = tk.Accent
	} else if b.Hovered() {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(label)
	b.Children(func() {
		if svg := avatarByKey(swatch); svg != nil {
			avatarImage(c, svg, 20)
		}
		fg, weight := tk.Muted, 500
		if sel {
			fg, weight = tk.AccentText, 600
		}
		text(c, label, design.SizeCaption, weight, fg)
		count := len(doodleAvatars)
		if tab == 1 {
			count = len(inkAvatars)
		}
		text(c, itoa(count), 10, 600, fg).Opacity(0.66)
	})
	if b.Clicked() && !sel && !a.avatarPickLoading {
		a.avatarPickTab = tab
		c.Invalidate()
	}
}

// avatarTile builds one round tile on 我的: a soft disc at rest, lifted under
// the pointer, ringed and ticked when chosen. glyph, when set, is the small
// gender mark at its lower right; the empty key is the default monogram. A
// tile whose portrait is being applied shows a spinning ring in its place.
func (a *App) avatarTile(c *ui.Context, tk design.Palette, key, label, glyph string, sel bool, pick func()) ui.Element {
	loading := a.avatarPickLoading && a.avatarPickChoice == key
	locked := a.avatarPickLoading
	outer := ui.Box(c).Size(54, 54).Shrink(0)
	outer.Children(func() {
		tile := tap(c).Key("avatar-pick:"+key).Size(54, 54).Radius(27).Center().Cursor(ui.CursorPointer)
		bg := tk.Surface
		if sel || loading {
			bg = withAlpha(tk.Accent, 0.12)
		} else if tile.Hovered() && !locked {
			bg = tk.Raised
		}
		tile.Background(tile.AnimateColor("avatar-bg", bg, design.Cross))
		ring := ui.Transparent
		if sel || loading {
			ring = tk.Accent
		} else if tile.Hovered() && !locked {
			ring = withAlpha(tk.Accent, 0.45)
		}
		tile.Border(2, ring)
		tile.Label(label)
		smallTip(c, tk, tile, label)
		if key == "" {
			tile.Children(func() {
				ui.Box(c).Size(38, 38).Radius(19).Center().Background(tk.Ink).Children(func() {
					text(c, initial(a.Prog.Settings.Name), 14, 700, tk.InkText)
				})
			})
		} else if svg := avatarByKey(key); svg != nil {
			tile.Children(func() { avatarImage(c, svg, 46) })
		}
		if sel && !loading {
			ui.Box(c).Size(17, 17).Radius(9).Absolute().Left(0).Top(0).Center().
				Background(tk.Accent).Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(10).TextColor(tk.AccentText)
			})
		}
		if glyph != "" {
			ui.Box(c).Size(17, 17).Radius(9).Absolute().Right(0).Bottom(0).Center().
				Background(tk.Surface).Border(1, tk.Border).Children(func() {
				text(c, glyph, 10, 700, tk.Muted)
			})
		}
		if loading {
			// A soft disc of the panel colour under the turning ring hides
			// the portrait while the choice is being applied, so the ring
			// reads clearly instead of over the face it belongs to.
			ui.Box(c).Size(50, 50).Radius(25).Absolute().Left(2).Top(2).Center().
				Background(withAlpha(tk.Well, 0.86)).Children(func() {
				spinner(c, tk, tk.Accent, 26)
			})
		}
		if tile.Clicked() && !locked {
			pick()
			c.Invalidate()
		}
	})
	return outer
}

func (a *App) avatarChoiceTile(c *ui.Context, tk design.Palette, o avatarOption) {
	glyph := "♂"
	if o.Gender == genderFemale {
		glyph = "♀"
	}
	a.avatarTile(c, tk, o.Key, o.Name, glyph, a.Prog.Settings.Avatar == o.Key, func() {
		a.pickAvatar(c, o.Key)
	})
}

// avatarDefaultTile is the monogram choice: the name's first letter on ink.
func (a *App) avatarDefaultTile(c *ui.Context, tk design.Palette) {
	a.avatarTile(c, tk, "", "默认字母", "", a.Prog.Settings.Avatar == "", func() {
		a.pickAvatar(c, "")
	})
}
