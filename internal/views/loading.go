package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// spinner is the small turning loader shared by online pages while their
// content is on the way. The rotation runs on the compositor's keyframes, so
// waiting stays smooth without a timer rebuilding the page.
func spinner(c *ui.Context, tk design.Palette, col ui.Color, size float32) ui.Element {
	box := ui.Box(c).Size(size+6, size+6).Center()
	rot := box.Keyframes("loader-spin", []ui.Keyframe{
		{Value: 0},
		{At: 900 * time.Millisecond, Value: 360, Ease: ui.Linear},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true})
	box.Rotate(rot)
	box.Children(func() {
		ui.Icon(c, lucide.LoaderCircle()).FontSize(size).TextColor(col)
	})
	return box
}

// skeletonLine is one pulsing placeholder row, with a small delay so the
// rows ripple rather than blink together.
func skeletonLine(c *ui.Context, tk design.Palette, pct float32, delay time.Duration) ui.Element {
	line := ui.Box(c).WidthPercent(pct).Height(11).Radius(6).Background(tk.Well)
	pulse := line.Keyframes("loader-pulse", []ui.Keyframe{
		{Value: 0.38},
		{At: 620 * time.Millisecond, Value: 0.92, Ease: ui.EaseInOut},
		{At: 1240 * time.Millisecond, Value: 0.38, Ease: ui.EaseInOut},
	}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Delay: delay, NonMotion: true})
	line.Opacity(pulse)
	return line
}

// loadingPanel is the card online pages show while their content is being
// fetched: a turning icon in the app's tint, a plain sentence, and a few
// soft skeleton lines that say something is arriving.
func (a *App) loadingPanel(c *ui.Context, tk design.Palette, ink listenInk, title, note string) {
	box := card(c, tk).FillWidth().Padding(24).Gap(14)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(46, 46).Radius(14).Center().Background(ink.tint).Children(func() {
				spinner(c, tk, ink.text(tk), 21)
			})
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				text(c, title, design.SizeHeadline, 600, tk.Text)
				text(c, note, design.SizeCaption, 400, tk.Faint)
			})
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			skeletonLine(c, tk, 94, 0)
			skeletonLine(c, tk, 82, 110*time.Millisecond)
			skeletonLine(c, tk, 64, 220*time.Millisecond)
		})
	})
}
