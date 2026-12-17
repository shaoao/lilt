package views

import (
	"embed"

	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
)

// The hand-drawn portraits built into the app. Twenty faces from the same
// paper-and-ink family, small enough to live in the binary rather than be
// fetched: a learner picks one on 我的 and it follows them in the top bar.
//
//go:embed avatars/*.svg
var avatarFS embed.FS

// The four small illustrated faces of the app switcher. They come from the
// same series as the avatars but none is one of the twenty a learner can
// choose, so an app's icon and a person's portrait never look alike.
//
//go:embed inkicons/*.svg
var inkIconFS embed.FS

type avatarOption struct {
	Key  string
	Name string
	File string
}

var avatarOptions = []avatarOption{
	{"alex", "Alex", "avatars/Alex.svg"},
	{"amir", "Amir", "avatars/Amir.svg"},
	{"anas", "Anas", "avatars/Anas.svg"},
	{"aria", "Aria", "avatars/Aria.svg"},
	{"avery", "Avery", "avatars/Avery.svg"},
	{"chris", "Chris", "avatars/Chris Kim.svg"},
	{"cleo", "Cleo", "avatars/Cleo.svg"},
	{"ellis", "Ellis", "avatars/Ellis.svg"},
	{"harper", "Harper", "avatars/Harper.svg"},
	{"jordan", "Jordan", "avatars/Jordan.svg"},
	{"kai", "Kai", "avatars/Kai.svg"},
	{"leo", "Leo", "avatars/Leo.svg"},
	{"max", "Max", "avatars/Max.svg"},
	{"maya", "Maya", "avatars/Maya.svg"},
	{"nora", "Nora", "avatars/Nora.svg"},
	{"oliver", "Oliver", "avatars/Oliver.svg"},
	{"sam", "Sam", "avatars/Sam.svg"},
	{"sara", "Sara", "avatars/Sara.svg"},
	{"sasha", "Sasha", "avatars/Sasha.svg"},
	{"skyler", "Skyler", "avatars/Skyler.svg"},
}

var (
	avatarSVGCache = map[string]*ui.SVG{}
	inkIconCache   = map[string]*ui.SVG{}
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
	for _, o := range avatarOptions {
		if o.Key != key {
			continue
		}
		b, err := avatarFS.ReadFile(o.File)
		if err != nil {
			return nil
		}
		svg := ui.MustParseSVG(b)
		avatarSVGCache[key] = svg
		return svg
	}
	return nil
}

// appIcon returns one of the switcher's four illustrated faces.
func appIcon(name string) *ui.SVG {
	if svg, ok := inkIconCache[name]; ok {
		return svg
	}
	b, err := inkIconFS.ReadFile("inkicons/" + name + ".svg")
	if err != nil {
		return nil
	}
	svg := ui.MustParseSVG(b)
	inkIconCache[name] = svg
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

// avatarPicker is the 20-portrait chooser on 我的, opened from the portrait
// or the 换头像 tag.
func (a *App) avatarPicker(c *ui.Context, tk design.Palette) {
	panel := ui.Column(c).FillWidth().Padding(14).Radius(12).Background(tk.Well).Gap(10)
	if tk.Sketch {
		panel = skFrame(panel, tk, 12)
	}
	panel.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "选择头像", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, itoa(len(avatarOptions))+" 个内置手绘头像 · 点一下立即更换",
				design.SizeMicro, 400, tk.Faint)
		})
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			a.avatarChoiceTile(c, tk, "", "默认字母")
			for _, o := range avatarOptions {
				a.avatarChoiceTile(c, tk, o.Key, o.Name)
			}
		})
	})
}

func (a *App) avatarChoiceTile(c *ui.Context, tk design.Palette, key, name string) {
	sel := a.Prog.Settings.Avatar == key
	tile := tap(c).Key("avatar-pick:"+key).Size(46, 46).Radius(23).
		Center().Cursor(ui.CursorPointer).Background(tk.Surface)
	if sel {
		tile.Border(2, tk.Text)
	} else {
		tile.Border(2, ui.Transparent)
	}
	smallTip(c, tk, tile, name)
	tile.Label(name)
	tile.Children(func() {
		if key == "" {
			ui.Box(c).Size(36, 36).Radius(18).Center().Background(tk.Ink).
				Children(func() {
					text(c, initial(a.Prog.Settings.Name), 14, 700, tk.InkText)
				})
		} else if svg := avatarByKey(key); svg != nil {
			avatarImage(c, svg, 38)
		}
	})
	if tile.Clicked() {
		a.Prog.Settings.Avatar = key
		a.avatarPickOpen = false
		a.save()
		c.Invalidate()
	}
}
