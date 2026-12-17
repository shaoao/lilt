package views

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/speecher"
)

// speecher.org sometimes answers a library page with a small picture check:
// four digits drawn in a picture, to be clicked from smallest to largest.
// Passing it sets an "hc" cookie that lasts thirty days. This file owns the
// popup, the clicks and the retry of whatever load the check interrupted.

type checkAsk struct {
	pageURL string
	retry   func()
}

type checkResult struct {
	gen       int
	ch        *speecher.HumanCheck
	err       error
	submitted bool
	submitErr error
}

// speecherError turns a network error into the line a card shows. When the
// site asked for the human check, it also opens the popup.
func (a *App) speecherError(err error) string {
	if err == nil {
		return ""
	}
	var hc *speecher.HumanCheckError
	if errors.As(err, &hc) {
		a.askHumanCheck(hc.URL)
	}
	return speecherError(err)
}

// speecherError is the plain text of an error, free of side effects so the
// background workers may call it too.
func speecherError(err error) string {
	if err == nil {
		return ""
	}
	var hc *speecher.HumanCheckError
	if errors.As(err, &hc) {
		return "speecher.org 需要先完成一次人机验证。"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "连接超时了，检查网络后再试一次。"
	}
	s := err.Error()
	if strings.Contains(s, "403") {
		return "speecher.org 暂时没有回答，稍后再试一次。"
	}
	return s
}

// askHumanCheck asks the popup to open, from any goroutine: the frame loop
// drains the channel.
func (a *App) askHumanCheck(pageURL string) {
	select {
	case a.checkAskCh <- checkAsk{pageURL: pageURL}:
	default:
	}
}

// addCheckRetry remembers what to load again once the check is passed. It
// does nothing when the error was something other than the check.
func (a *App) addCheckRetry(err error, retry func()) {
	if err == nil || retry == nil {
		return
	}
	var hc *speecher.HumanCheckError
	if !errors.As(err, &hc) {
		return
	}
	select {
	case a.checkAskCh <- checkAsk{retry: retry}:
	default:
	}
}

// PrewarmOnline starts both online catalogues when the app opens, so the
// first visit to 听力 or 阅读 paints its list at once instead of waiting
// for the network.
func (a *App) PrewarmOnline() {
	// One shelf at a time: both refreshes fetch, decode and re-save a page,
	// and running them back to back keeps the startup's transient memory to
	// one page instead of two at once.
	a.ensureOnline()
	time.AfterFunc(1500*time.Millisecond, a.ensureReadingCatalog)
}

// humanCheckLayer is the popup itself, drawn above every other sheet.
func (a *App) humanCheckLayer(c *ui.Context, tk design.Palette) {
	a.pollCheck(c)
	if !a.checkOpen {
		return
	}
	if c.KeyDown(ui.KeyEscape) {
		a.closeCheck()
		return
	}
	winW, winH := c.Size()
	pw := min(float32(560), winW-32)
	inner := pw - 48
	imgH := float32(204)
	if a.checkObj != nil && a.checkObj.Width > 0 {
		imgH = inner * float32(a.checkObj.Height) / float32(a.checkObj.Width)
	}
	ph := min(180+imgH, winH-24)
	x := (winW - pw) / 2
	y := max(float32(12), (winH-ph)/2-10)

	closeCheck := func() { a.closeCheck() }
	sheetScrim(c, tk, false, true, closeCheck)
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).Height(ph).
			Radius(design.RadiusPanel).Background(tk.Surface).Border(1, tk.Border).
			Shadow(0, 18, 40, -16, ui.RGBA(0, 0, 0, 0.45)).Modal()
		if tk.Sketch {
			panel = skFrame(panel, tk, design.RadiusPanel)
		}
		panel.OnClick(func() {})
		design.Enter(c, panel, "check", ui.Pose{Y: 8, Scale: 0.98, Fade: 1}, design.Cross)
		panel.Children(func() {
			ui.Column(c).FillWidth().FillHeight().Padding(22, 24).Gap(10).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, lucide.ShieldCheck()).FontSize(17).TextColor(tk.Accent)
					text(c, "过一下人机验证", design.SizeBody, 700, tk.Text)
					ui.Spacer(c).Grow(1)
					btn, clicked := tagButton(c, tk, "check-close", "关闭", lucide.X())
					if clicked {
						closeCheck()
					}
					_ = btn
				})
				text(c, "按从小到大的顺序，点选图片里的 4 个数字，然后提交。", design.SizeCaption, 400, tk.Muted)

				imgW := inner
				switch {
				case a.checkLoading:
					box := ui.Row(c).Width(imgW).Height(imgH).Radius(10).Background(tk.Well).
						AlignItems(ui.Center).Justify(ui.Center).Gap(8)
					box.Children(func() {
						spinner(c, tk, tk.Muted, 14)
						text(c, "正在获取验证图片…", design.SizeCaption, 500, tk.Muted)
					})
				case a.checkBmp != nil && a.checkObj != nil:
					a.humanCheckPicture(c, tk, imgW, imgH)
				default:
					box := ui.Row(c).Width(imgW).Height(imgH).Radius(10).Background(tk.Well).
						AlignItems(ui.Center).Justify(ui.Center)
					box.Children(func() {
						text(c, "验证图片还没有拿到", design.SizeCaption, 500, tk.Muted)
					})
				}

				ui.Row(c).FillWidth().Height(18).AlignItems(ui.Center).Children(func() {
					switch {
					case a.checkSubmitting:
						spinner(c, tk, tk.Faint, 11)
						text(c, " 正在验证…", design.SizeCaption, 500, tk.Muted)
					case a.checkErr != "":
						text(c, a.checkErr, design.SizeCaption, 500, tk.Error)
					case len(a.checkClicks) > 0:
						text(c, "已选 "+itoa(len(a.checkClicks))+"/4，点错了就重新取一张。",
							design.SizeCaption, 400, tk.Muted)
					default:
						text(c, "点一下数字所在的位置即可。", design.SizeCaption, 400, tk.Faint)
					}
				})

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					submit, goSubmit := tagButton(c, tk, "check-submit", "提交验证", lucide.Check())
					_ = submit
					if goSubmit && len(a.checkClicks) == 4 && !a.checkSubmitting && a.checkObj != nil {
						a.submitHumanCheck()
					}
					reload, goReload := tagButton(c, tk, "check-reload", "重新取一张", lucide.RotateCw())
					_ = reload
					if goReload && !a.checkSubmitting {
						a.beginHumanCheck(a.checkPage)
					}
					ui.Spacer(c).Grow(1)
					text(c, "验证通过后会保存 30 天", design.SizeMicro, 400, tk.Faint)
				})
			})
		})
	})
}

// humanCheckPicture draws the check picture and turns presses on it into
// clicks in the picture's own pixels.
func (a *App) humanCheckPicture(c *ui.Context, tk design.Palette, w, h float32) {
	ch := a.checkObj
	box := ui.Box(c).Width(w).Height(h).Radius(10)
	box.Children(func() {
		ui.Image(c, a.checkBmp).Size(w, h).IgnoreInput(true)
		for i, cl := range a.checkClicks {
			px := float32(cl.X) / float32(ch.Width) * w
			py := float32(cl.Y) / float32(ch.Height) * h
			dot := ui.Row(c).Absolute().Left(px-10).Top(py-10).Width(20).Height(20).Radius(10).
				Background(tk.Accent).Border(2, tk.Surface).AlignItems(ui.Center).Justify(ui.Center)
			dot.Children(func() {
				text(c, itoa(i+1), 11, 700, tk.Surface)
			})
		}
	})
	if a.checkLoading || a.checkSubmitting {
		return
	}
	lx, ly, over := box.PointerPosition()
	if over {
		if !a.checkHasLast {
			a.checkHasLast = true
			a.checkLastX, a.checkLastY = lx, ly
		} else if dx, dy := lx-a.checkLastX, ly-a.checkLastY; dx*dx+dy*dy > 9 {
			a.checkMoves++
			a.checkLastX, a.checkLastY = lx, ly
		}
	}
	pressed := box.PressedInside()
	if pressed && !a.checkPress && over {
		a.checkPress = true
		if len(a.checkClicks) < 4 {
			px := int(lx / w * float32(ch.Width))
			py := int(ly / h * float32(ch.Height))
			px = min(max(px, 0), ch.Width-1)
			py = min(max(py, 0), ch.Height-1)
			ms := int(time.Since(a.checkShownAt) / time.Millisecond)
			if ms < 0 {
				ms = 0
			}
			tr := ms
			if n := len(a.checkClicks); n > 0 {
				tr = ms - a.checkClicks[n-1].T
				if tr < 0 {
					tr = 0
				}
			}
			a.checkClicks = append(a.checkClicks, speecher.HumanCheckClick{
				X: px, Y: py, T: ms, TR: tr, PT: "mouse",
			})
			c.Invalidate()
		}
	} else if !pressed {
		a.checkPress = false
	}
}

// pollCheck drains the popup's channel: new check requests, a picture that
// arrived, or the verdict on a submitted answer.
func (a *App) pollCheck(c *ui.Context) {
	for {
		select {
		case req := <-a.checkAskCh:
			if req.retry != nil {
				a.checkRetries = append(a.checkRetries, req.retry)
			}
			if req.pageURL != "" && !a.checkOpen {
				a.beginHumanCheck(req.pageURL)
			}
		default:
			goto results
		}
	}
results:
	for {
		select {
		case r := <-a.checkCh:
			if r.gen != a.checkGen {
				continue
			}
			if r.submitted {
				a.checkSubmitting = false
				if r.submitErr != nil {
					a.beginHumanCheck(a.checkPage)
					a.checkErr = r.submitErr.Error()
					continue
				}
				retries := a.checkRetries
				a.closeCheck()
				for _, f := range retries {
					f()
				}
				c.Invalidate()
				continue
			}
			a.checkLoading = false
			if r.err != nil {
				a.checkErr = "验证图片没有拿到：" + speecherError(r.err)
				continue
			}
			a.checkObj = r.ch
			a.checkErr = ""
			bmp, derr := ui.DecodeBitmap(r.ch.Image)
			if derr != nil {
				a.checkBmp = nil
				a.checkErr = "验证图片解不开，重新取一张。"
				continue
			}
			a.checkBmp = bmp
			a.checkClicks = nil
			a.checkMoves = 0
			a.checkHasLast = false
			a.checkPress = false
			a.checkShownAt = time.Now()
			c.Invalidate()
		default:
			goto done
		}
	}
done:
	if a.checkOpen && (a.checkLoading || a.checkSubmitting) {
		c.After(80 * time.Millisecond)
	}
}

// beginHumanCheck opens the check page and fetches its picture.
func (a *App) beginHumanCheck(pageURL string) {
	if strings.TrimSpace(pageURL) == "" {
		return
	}
	a.checkGen++
	gen := a.checkGen
	a.checkOpen = true
	a.checkLoading = true
	a.checkSubmitting = false
	a.checkErr = ""
	a.checkObj = nil
	a.checkBmp = nil
	a.checkPage = pageURL
	a.checkClicks = nil
	a.checkMoves = 0
	a.checkHasLast = false
	a.checkPress = false
	a.checkShownAt = time.Time{}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		ch, err := speecher.BeginHumanCheck(ctx, pageURL)
		select {
		case a.checkCh <- checkResult{gen: gen, ch: ch, err: err}:
		default:
		}
	}()
}

// submitHumanCheck sends the four clicks back to the site.
func (a *App) submitHumanCheck() {
	if a.checkObj == nil || len(a.checkClicks) != 4 || a.checkSubmitting {
		return
	}
	ch := a.checkObj
	clicks := append([]speecher.HumanCheckClick(nil), a.checkClicks...)
	moves := a.checkMoves
	first := clicks[0].T
	gen := a.checkGen
	a.checkSubmitting = true
	a.checkErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		err := speecher.SubmitHumanCheck(ctx, ch, clicks, moves, first)
		select {
		case a.checkCh <- checkResult{gen: gen, submitted: true, submitErr: err}:
		default:
		}
	}()
}

// closeCheck puts the popup away and drops the pending retries.
func (a *App) closeCheck() {
	a.checkGen++
	a.checkOpen = false
	a.checkLoading = false
	a.checkSubmitting = false
	a.checkErr = ""
	a.checkObj = nil
	a.checkBmp = nil
	a.checkPage = ""
	a.checkClicks = nil
	a.checkRetries = nil
	a.checkPress = false
}
