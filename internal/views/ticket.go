package views

import (
	"bytes"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
)

// The share card is a drawn keepsake, not a panel: a cream ticket with a
// wobbly hand-inked frame, a speedometer, stars for the pace, a ribbon for
// the mood of the round and a round stamp pressed over the corner. The whole
// card is one SVG, so the picture on screen and the PNG a learner saves are
// the same drawing at any size.
//
// The SVG is rebuilt only when the round's numbers change and cached on the
// app, so the open card costs one image lookup per frame and the save action
// encodes exactly what was on screen.

const (
	ticketCardW = 520
	ticketCardH = 660
)

// The share card is printed on one cream, in both appearances: a ticket is
// an object a learner keeps, not a panel that follows the theme.
var (
	ticketPaper = ui.RGB(0xF7, 0xEF, 0xDF)
	ticketInk   = ui.RGB(0x2C, 0x25, 0x1B)
	ticketMuted = ui.RGB(0x8B, 0x7B, 0x62)
	ticketLine  = ui.RGB(0xDB, 0xCA, 0xA7)
	ticketStamp = ui.RGB(0xB4, 0x46, 0x2F)
)

const (
	tkPaperC = "#F7EFDF"
	tkCreamC = "#FBF6EA"
	tkInkC   = "#2C251B"
	tkMutedC = "#8B7B62"
	tkLineC  = "#DBCAA7"
	tkStampC = "#B4462F"
	tkGoldC  = "#D9A441"
	tkRibC   = "#F4E6CB"
	tkWingC  = "#E6D4B2"
	tkFoldC  = "#D6BF96"
	tkSans   = "-apple-system, 'PingFang SC', 'Helvetica Neue', sans-serif"
	tkSerif  = "Georgia, 'Times New Roman', serif"
)

// ticketData is everything printed on one ticket.
type ticketData struct {
	Serial       int
	WPM, Acc     int
	Chars, Words int
	Spent        string
	Date, Mode   string
	Source       string
	Best         bool
	Rating       int
	Motto        string
	key          string
}

// ticketSaveResult is the save dialog's answer coming back to the drawing
// thread, the same way the settings page takes its export answer.
type ticketSaveResult struct {
	path string
	err  error
}

// ticketRating turns a speed into a five-star hand feel. The thresholds are
// generous on purpose: a beginner typing at twenty words a minute has earned
// a star, not a verdict.
func ticketRating(wpm float64) int {
	switch {
	case wpm >= 70:
		return 5
	case wpm >= 55:
		return 4
	case wpm >= 40:
		return 3
	case wpm >= 25:
		return 2
	default:
		return 1
	}
}

// ticketMotto is the ribbon's line: the mood of the round in four characters.
func ticketMotto(wpm float64) string {
	switch ticketRating(wpm) {
	case 5:
		return "炉火纯青"
	case 4:
		return "行云流水"
	case 3:
		return "渐入佳境"
	case 2:
		return "稳扎稳打"
	default:
		return "初露锋芒"
	}
}

// ticketDataNow reads the result that is on screen.
func (a *App) ticketDataNow() ticketData {
	at := a.typingCardAt
	if at.IsZero() {
		at = time.Now()
	}
	mode := ""
	if a.typingMode >= 0 && a.typingMode < len(typingModeTitles) {
		mode = typingModeTitles[a.typingMode]
	}
	source := ""
	if a.typingSource >= 0 && a.typingSource < len(typingSourceTitles) {
		source = typingSourceTitles[a.typingSource]
	}
	wpm := a.typingRunWPM
	d := ticketData{
		Serial: len(a.Prog.TypingRuns()),
		WPM:    int(math.Round(wpm)),
		Acc:    int(math.Round(a.typingRunAcc)),
		Chars:  a.typingRunChars,
		Words:  a.typingIdx,
		Spent:  clockSpan(time.Duration(a.typingRunSecs * float64(time.Second))),
		Date:   at.Format("2006.01.02  15:04"),
		Mode:   mode,
		Source: source,
		Best:   wpm >= a.Prog.TypingBestWPM()-0.01 && len(a.Prog.TypingRuns()) > 1,
		Rating: ticketRating(wpm),
		Motto:  ticketMotto(wpm),
	}
	d.key = fmt.Sprintf("%d|%d|%d|%d|%d|%s|%s|%s|%s|%v|%d|%s",
		d.Serial, d.WPM, d.Acc, d.Chars, d.Words, d.Spent, d.Date, d.Mode, d.Source,
		d.Best, d.Rating, d.Motto)
	return d
}

// ticketArt is the parsed SVG for the current round, built once.
func (a *App) ticketArt() *ui.SVG {
	d := a.ticketDataNow()
	if a.ticketSVG != nil && a.ticketKey == d.key {
		return a.ticketSVG
	}
	a.ticketKey = d.key
	a.ticketSVG = ui.MustParseSVG([]byte(ticketSVGString(d)))
	return a.ticketSVG
}

// ---------------------------------------------------------------- geometry

// pt is one point of a hand-drawn stroke.
type pt struct{ x, y float64 }

// unit is a deterministic number in [0,1) for a seed, used for the paper
// specks so the same ticket always looks the same.
func unit(seed float64) float64 {
	v := math.Sin(seed*12.9898+4.1414) * 43758.5453
	return v - math.Floor(v)
}

// tj jitters a point a little, deterministically: the wobble of a pen that
// is sure of where it is going but not of the exact pixel.
func tj(x, y, amp float64) (float64, float64) {
	h := math.Sin(x*12.9898+y*78.233+1.7) * 43758.5453
	v := h - math.Floor(h)
	k := math.Sin(x*39.346+y*11.135+4.2) * 24634.6345
	w := k - math.Floor(k)
	return (v - 0.5) * 2 * amp, (w - 0.5) * 2 * amp
}

// smoothD is a smooth path through jittered points: quadratic curves
// through the midpoints, the way a wrist rounds a corner.
func smoothD(pts []pt, closed bool, amp float64) string {
	if len(pts) == 0 {
		return ""
	}
	j := make([]pt, len(pts))
	for i, p := range pts {
		dx, dy := tj(p.x, p.y, amp)
		j[i] = pt{p.x + dx, p.y + dy}
	}
	var b strings.Builder
	if closed {
		mid := pt{(j[len(j)-1].x + j[0].x) / 2, (j[len(j)-1].y + j[0].y) / 2}
		fmt.Fprintf(&b, "M%.2f %.2f", mid.x, mid.y)
		for i := range j {
			nx := j[(i+1)%len(j)]
			m := pt{(j[i].x + nx.x) / 2, (j[i].y + nx.y) / 2}
			fmt.Fprintf(&b, "Q%.2f %.2f %.2f %.2f", j[i].x, j[i].y, m.x, m.y)
		}
		b.WriteString("Z")
		return b.String()
	}
	fmt.Fprintf(&b, "M%.2f %.2f", j[0].x, j[0].y)
	if len(j) == 2 {
		fmt.Fprintf(&b, "L%.2f %.2f", j[1].x, j[1].y)
		return b.String()
	}
	for i := 1; i < len(j)-1; i++ {
		m := pt{(j[i].x + j[i+1].x) / 2, (j[i].y + j[i+1].y) / 2}
		fmt.Fprintf(&b, "Q%.2f %.2f %.2f %.2f", j[i].x, j[i].y, m.x, m.y)
	}
	fmt.Fprintf(&b, "L%.2f %.2f", j[len(j)-1].x, j[len(j)-1].y)
	return b.String()
}

// handPoly is a straight-edged polygon through jittered corners.
func handPoly(pts []pt, amp float64, closed bool) string {
	var b strings.Builder
	for i, p := range pts {
		dx, dy := tj(p.x, p.y, amp)
		if i == 0 {
			fmt.Fprintf(&b, "M%.2f %.2f", p.x+dx, p.y+dy)
		} else {
			fmt.Fprintf(&b, "L%.2f %.2f", p.x+dx, p.y+dy)
		}
	}
	if closed {
		b.WriteString("Z")
	}
	return b.String()
}

// rectPts samples a rounded rectangle's outline, corners rounded and edges
// stepped, so smoothD can turn the samples into a wobbly frame.
func rectPts(x, y, w, h, r, step float64) []pt {
	var pts []pt
	arc := func(cx, cy, a0, a1 float64, n int) {
		for i := 0; i <= n; i++ {
			a := (a0 + (a1-a0)*float64(i)/float64(n)) * math.Pi / 180
			pts = append(pts, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
		}
	}
	edge := func(x1, y1, x2, y2 float64) {
		d := math.Hypot(x2-x1, y2-y1)
		n := int(math.Max(1, math.Round(d/step)))
		for i := 1; i < n; i++ {
			t := float64(i) / float64(n)
			pts = append(pts, pt{x1 + (x2-x1)*t, y1 + (y2-y1)*t})
		}
	}
	arc(x+r, y+r, 180, 270, 3)
	edge(x+r, y, x+w-r, y)
	arc(x+w-r, y+r, 270, 360, 3)
	edge(x+w, y+r, x+w, y+h-r)
	arc(x+w-r, y+h-r, 0, 90, 3)
	edge(x+w-r, y+h, x+r, y+h)
	arc(x+r, y+h-r, 90, 180, 3)
	edge(x, y+h-r, x, y+r)
	return pts
}

func handRect(x, y, w, h, r, amp float64) string {
	return smoothD(rectPts(x, y, w, h, r, 44), true, amp)
}

func arcPts(cx, cy, r, a0, a1 float64, n int) []pt {
	if n < 3 {
		n = 3
	}
	out := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		a := (a0 + (a1-a0)*float64(i)/float64(n)) * math.Pi / 180
		out = append(out, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
	}
	return out
}

func handCircle(cx, cy, r, amp float64, n int) string {
	if n < 8 {
		n = 8
	}
	pts := make([]pt, 0, n)
	for i := 0; i < n; i++ {
		a := float64(i) / float64(n) * 2 * math.Pi
		pts = append(pts, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
	}
	return smoothD(pts, true, amp)
}

// starD draws one hand-inked star. The tilt leans its top point a little.
func starD(cx, cy, ro, ri, tilt, amp float64, round bool) string {
	pts := make([]pt, 0, 10)
	for i := 0; i < 10; i++ {
		r := ro
		if i%2 == 1 {
			r = ri
		}
		a := (-90 + tilt + float64(i)*36) * math.Pi / 180
		pts = append(pts, pt{cx + r*math.Cos(a), cy + r*math.Sin(a)})
	}
	if round {
		return smoothD(pts, true, amp)
	}
	return handPoly(pts, amp, true)
}

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// svgText writes one line of text. Sizes are in viewBox units.
func svgText(x, y float64, anchor string, size float64, weight int, family, fill string, ls float64, body string) string {
	return fmt.Sprintf(
		`<text x="%.1f" y="%.1f" text-anchor="%s" font-family="%s" font-size="%.1f" font-weight="%d" letter-spacing="%.2f" fill="%s">%s</text>`,
		x, y, anchor, family, size, weight, ls, fill, xmlEsc(body))
}

// ticketSVGString draws the whole card. Coordinates are laid out in a fixed
// 520 x 660 box: header, speed and gauge, stars, tear line, four stat cells,
// ribbon, footer and stamp. Every stroke is jittered a little so nothing
// looks ruled by a machine.
func ticketSVGString(d ticketData) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f">`, float64(ticketCardW), float64(ticketCardH))
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%d" height="%d" fill="%s"/>`, ticketCardW, ticketCardH, tkPaperC)

	// Paper specks: a few darker fibres so the cream does not read flat.
	for i := 0; i < 26; i++ {
		x := 24 + unit(float64(i)+1.3)*472
		y := 24 + unit(float64(i)*1.7+9.1)*612
		r := 0.7 + unit(float64(i)*2.3+0.4)*0.9
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.2f" fill="#E3D4B5" opacity="0.55"/>`, x, y, r)
	}

	// The frame: one firm stroke, then a lighter second pass slightly off
	// it, the way a pen goes round twice to close a box.
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>`,
		handRect(16, 16, 488, 628, 16, 1.3), tkInkC)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="0.8" stroke-linecap="round" opacity="0.28" transform="translate(1.5,1.3)"/>`,
		handRect(16, 16, 488, 628, 16, 1.9), tkInkC)

	// Perforated edges along the top and bottom.
	for _, y := range []float64{30, 630} {
		for x := 34.0; x <= 486.1; x += 11.3 {
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="1.4" fill="%s"/>`, x, y, tkLineC)
		}
	}

	// Header: a small six-ray mark, the wordmark, and the serial boxed and
	// tilted like something stamped at the counter.
	var mark strings.Builder
	for i := 0; i < 6; i++ {
		a := float64(i)*math.Pi/3 + 0.2
		fmt.Fprintf(&mark, "M%.2f %.2f L%.2f %.2f ", 44+3.2*math.Cos(a), 64+3.2*math.Sin(a), 44+9*math.Cos(a), 64+9*math.Sin(a))
	}
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round"/>`, mark.String(), tkStampC)
	fmt.Fprintf(&b, `<circle cx="44" cy="64" r="1.9" fill="%s"/>`, tkStampC)
	b.WriteString(svgText(58, 71, "start", 18, 700, tkSans, tkInkC, 3.2, "LILT"))
	b.WriteString(svgText(126, 71, "start", 12, 600, tkSans, tkMutedC, 3, "打 字 票"))
	b.WriteString(svgText(59, 85, "start", 7.5, 600, tkSans, tkMutedC, 2.2, "TYPING TICKET"))

	fmt.Fprintf(&b, `<g transform="translate(430,66) rotate(-2.5)">`)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.3" stroke-linecap="round"/>`, handRect(-46, -15, 92, 30, 7, 1.0), tkInkC)
	b.WriteString(svgText(0, 4, "middle", 11.5, 700, tkSerif, tkInkC, 1.2, fmt.Sprintf("NO. %04d", d.Serial)))
	b.WriteString(`</g>`)

	// The rule under the header, drawn as one wavy stroke.
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round"/>`,
		smoothD([]pt{{38, 101}, {150, 99.5}, {268, 101.5}, {380, 99.5}, {482, 101}}, false, 0.7), tkLineC)

	// Speed: the large numeral right-aligned toward the gauge, a swash
	// under it, and the caption below.
	b.WriteString(svgText(296, 236, "end", 104, 700, tkSerif, tkInkC, 0, itoa(d.WPM)))
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="2.4" stroke-linecap="round"/>`,
		smoothD([]pt{{46, 252}, {122, 247}, {206, 254}, {298, 248}}, false, 1.2), tkInkC)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round" opacity="0.7"/>`,
		smoothD([]pt{{262, 253}, {282, 251}, {306, 243}}, false, 0.6), tkInkC)
	b.WriteString(svgText(46, 271, "start", 11.5, 600, tkSans, tkMutedC, 1.2, "WPM · 每分钟词数"))

	// A new record is a small tilted tag beside the numeral.
	if d.Best {
		b.WriteString(`<g transform="translate(322,128) rotate(7)">`)
		fmt.Fprintf(&b, `<path d="%s" fill="#F3E3C6" stroke="%s" stroke-width="1.6" stroke-linejoin="round"/>`,
			handRect(-46, -14, 92, 28, 8, 0.9), tkStampC)
		fmt.Fprintf(&b, `<path d="M-27 -5 L-24.5 0 L-27 5 L-29.5 0 Z" fill="%s"/>`, tkStampC)
		b.WriteString(svgText(8, 4.5, "middle", 12, 700, tkSans, tkStampC, 1.5, "新纪录"))
		b.WriteString(`</g>`)
	}

	// Speedometer: an open arc from lower-left over the top to lower-right,
	// the travelled part in vermilion, ticks inside, and a needle that rests
	// where the speed sits between 0 and 120.
	const gx, gy, gr = 410.0, 184.0, 54.0
	const ga0, ga1 = 150.0, 390.0
	ratio := math.Min(1, math.Max(0.04, float64(d.WPM)/120))
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round"/>`,
		smoothD(arcPts(gx, gy, gr, ga0, ga1, 14), false, 0.6), tkLineC)
	ang := ga0 + (ga1-ga0)*ratio
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="5" stroke-linecap="round"/>`,
		smoothD(arcPts(gx, gy, gr, ga0, ang, max(2, int(math.Round(14*ratio)))), false, 0.4), tkStampC)
	for k := 0; k <= 8; k++ {
		ta := (ga0 + (ga1-ga0)*float64(k)/8) * math.Pi / 180
		r1, r2 := 48.0, 42.0
		if k%2 == 1 {
			r2 = 44.5
		}
		fmt.Fprintf(&b, `<path d="M%.2f %.2f L%.2f %.2f" stroke="%s" stroke-width="1.5" stroke-linecap="round" opacity="0.8"/>`,
			gx+r1*math.Cos(ta), gy+r1*math.Sin(ta), gx+r2*math.Cos(ta), gy+r2*math.Sin(ta), tkMutedC)
	}
	na := ang * math.Pi / 180
	fmt.Fprintf(&b, `<path d="M%.2f %.2f L%.2f %.2f" stroke="%s" stroke-width="2.4" stroke-linecap="round"/>`,
		gx-7*math.Cos(na), gy-7*math.Sin(na), gx+42*math.Cos(na), gy+42*math.Sin(na), tkInkC)
	fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="5.5" fill="%s"/>`, gx, gy, tkInkC)
	fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="2" fill="%s"/>`, gx, gy, tkPaperC)
	b.WriteString(svgText(gx, 236, "middle", 10, 600, tkSans, tkMutedC, 1.4, "速度表"))
	b.WriteString(svgText(gx, 250, "middle", 8.5, 500, tkSans, tkMutedC, 1, "0 — 120 WPM"))

	// Stars for the pace, then the rating phrase beside them.
	for i := 0; i < 5; i++ {
		cx := 60.0 + float64(i)*28
		tilt := float64(i-2) * 2.2
		path := starD(cx, 300, 11.5, 5.1, tilt, 0.8, true)
		if i < d.Rating {
			fmt.Fprintf(&b, `<path d="%s" fill="%s" stroke="%s" stroke-width="1.6" stroke-linejoin="round"/>`, path, tkGoldC, tkInkC)
		} else {
			fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.8" stroke-linejoin="round"/>`, path, tkLineC)
		}
	}
	b.WriteString(svgText(198, 294, "start", 9.5, 600, tkSans, tkMutedC, 1, "手感评级"))
	b.WriteString(svgText(198, 313, "start", 15, 700, tkSans, tkInkC, 2.2, d.Motto))

	// The tear line: a little pair of scissors, then the dotted cut.
	fmt.Fprintf(&b, `<circle cx="41" cy="335" r="3.6" fill="none" stroke="%s" stroke-width="1.3"/>`, tkMutedC)
	fmt.Fprintf(&b, `<circle cx="41" cy="345" r="3.6" fill="none" stroke="%s" stroke-width="1.3"/>`, tkMutedC)
	fmt.Fprintf(&b, `<path d="M45 336.5 L70 344 M45 343.5 L70 336" fill="none" stroke="%s" stroke-width="1.4" stroke-linecap="round"/>`, tkMutedC)
	fmt.Fprintf(&b, `<line x1="82" y1="340" x2="484" y2="340" stroke="%s" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="2 8"/>`, tkLineC)
	b.WriteString(svgText(484, 328, "end", 8.5, 500, tkSans, tkMutedC, 1.2, "沿 虚 线 撕 开"))

	// Four stat cells, each a small hand-boxed slip.
	cells := []struct {
		label, value, icon string
	}{
		{"首次正确率", itoa(d.Acc) + "%", "check"},
		{"字符", itoa(d.Chars), "hash"},
		{"词数", itoa(d.Words), "aa"},
		{"用时", d.Spent, "clock"},
	}
	for i, cell := range cells {
		x := 36.0 + float64(i)*116
		fmt.Fprintf(&b, `<path d="%s" fill="%s" stroke="%s" stroke-width="1.3" stroke-linejoin="round"/>`,
			handRect(x, 356, 100, 76, 9, 0.8), tkCreamC, tkLineC)
		b.WriteString(svgText(x+11, 381, "start", 9.5, 600, tkSans, tkMutedC, 0.4, cell.label))
		b.WriteString(svgText(x+11, 414, "start", 23, 700, tkSerif, tkInkC, 0.2, cell.value))
		ix, iy := x+82, 374.0
		switch cell.icon {
		case "check":
			fmt.Fprintf(&b, `<path d="M%.1f %.1f l3 3 l5.5 -6.5" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>`, ix-4, iy, tkMutedC)
		case "hash":
			b.WriteString(svgText(ix, iy+3.5, "middle", 10.5, 600, tkSerif, tkMutedC, 0, "#"))
		case "aa":
			b.WriteString(svgText(ix, iy+3.5, "middle", 9.5, 600, tkSerif, tkMutedC, 0, "Aa"))
		case "clock":
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="4.6" fill="none" stroke="%s" stroke-width="1.3"/>`, ix, iy, tkMutedC)
			fmt.Fprintf(&b, `<path d="M%.1f %.1f V%.1f L%.1f %.1f" fill="none" stroke="%s" stroke-width="1.3" stroke-linecap="round"/>`, ix, iy-2.6, iy, ix+2.2, iy+1, tkMutedC)
		}
	}

	// Ribbon banner with folded wings.
	b.WriteString(`<g transform="translate(260,486) rotate(-1)">`)
	fmt.Fprintf(&b, `<path d="M-142 -17 L-182 -17 L-167 0 L-182 17 L-142 17 Z" fill="%s" stroke="%s" stroke-width="1.4" stroke-linejoin="round"/>`, tkWingC, tkInkC)
	fmt.Fprintf(&b, `<path d="M142 -17 L182 -17 L167 0 L182 17 L142 17 Z" fill="%s" stroke="%s" stroke-width="1.4" stroke-linejoin="round"/>`, tkWingC, tkInkC)
	fmt.Fprintf(&b, `<path d="M-142 -17 L-154 -29 L-154 -17 Z M142 -17 L154 -29 L154 -17 Z" fill="%s" stroke="%s" stroke-width="1.2" stroke-linejoin="round"/>`, tkFoldC, tkInkC)
	fmt.Fprintf(&b, `<path d="%s" fill="%s" stroke="%s" stroke-width="1.6" stroke-linejoin="round"/>`, handRect(-142, -17, 284, 34, 6, 0.9), tkRibC, tkInkC)
	fmt.Fprintf(&b, `<path d="M-112 -5 L-108.5 0 L-112 5 L-115.5 0 Z M112 -5 L115.5 0 L112 5 L108.5 0 Z" fill="%s"/>`, tkStampC)
	b.WriteString(svgText(0, 6, "middle", 16, 700, tkSans, tkInkC, 4, d.Motto))
	b.WriteString(`</g>`)

	// Footer: when, what, and the promise printed on every ticket.
	b.WriteString(svgText(44, 556, "start", 11.5, 600, tkSerif, tkMutedC, 1.0, d.Date))
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1.2" stroke-linecap="round" opacity="0.8"/>`,
		smoothD([]pt{{44, 562}, {100, 563}, {164, 561}}, false, 0.5), tkLineC)
	b.WriteString(svgText(44, 582, "start", 11.5, 600, tkSans, tkMutedC, 1.2, d.Mode+"  ·  "+d.Source))
	b.WriteString(svgText(44, 604, "start", 10.5, 400, tkSans, tkMutedC, 0.4, "凭此票，向明天的自己兑换更快的十指。"))
	fmt.Fprintf(&b, `<path d="M44 616 L64 616 M48 620 L60 620 M52 624 L56 624" stroke="%s" stroke-width="1.3" stroke-linecap="round" opacity="0.8"/>`, tkLineC)

	// The stamp, pressed a little off the square and hanging over the frame.
	b.WriteString(`<g transform="translate(438,570) rotate(-11)" opacity="0.88">`)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="2.4"/>`, handCircle(0, 0, 42, 1.3, 16), tkStampC)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1" opacity="0.8"/>`, handCircle(0, 0, 34.5, 0.9, 14), tkStampC)
	fmt.Fprintf(&b, `<path d="%s" fill="%s"/>`, starD(0, -19, 5, 2.1, 3, 0.4, false), tkStampC)
	b.WriteString(svgText(0, 4, "middle", 12.5, 700, tkSans, tkStampC, 1.6, "LILT"))
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="1" stroke-linecap="round"/>`,
		smoothD([]pt{{-15, 10}, {0, 10.6}, {15, 10}}, false, 0.4), tkStampC)
	b.WriteString(svgText(0, 24, "middle", 10.5, 600, tkSans, tkStampC, 2, "已 练"))
	b.WriteString(`</g>`)

	b.WriteString(`</svg>`)
	return b.String()
}

// ---------------------------------------------------------------- the view

// typingTicket raises the round's share card. The card is the SVG above; the
// strip under it carries the one action beyond reading — saving the card as
// a 2x PNG through the system save dialog — and the way out.
func (a *App) typingTicket(c *ui.Context, tk design.Palette) {
	ui.DialogBase(c, &a.typingCardOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .48))
		k := windowIn(a.typingCardAt, time.Time{}, false)
		panel.Width(ticketCardW+20).Radius(24).
			Background(ticketPaper).Border(1, withAlpha(ticketLine, .7)).
			Shadow(0, 30, 80, -20, ui.RGBA(0, 0, 0, .45)).
			Opacity(k).
			Translate(0, 18*(1-k)).
			Scale(.96+.04*k, .96+.04*k)
		panel.Transition(design.ExitTransition(design.CardPose))
		if k < 1 {
			c.Invalidate()
		}
		panel.Children(func() {
			a.typingTicketBody(c, tk)
		})
	})
}

// typingTicketBody lays the artwork over the action strip.
func (a *App) typingTicketBody(c *ui.Context, tk design.Palette) {
	art := a.ticketArt()
	ui.Column(c).FillWidth().Padding(10, 10, 8, 10).Gap(8).Children(func() {
		cardBox := ui.Box(c).Width(ticketCardW).Height(ticketCardH).Radius(16).Clip().
			Background(ticketPaper).Shadow(0, 10, 24, -12, ui.RGBA(0, 0, 0, .28))
		cardBox.Children(func() {
			ui.Image(c, art).Size(ticketCardW, ticketCardH).IgnoreInput(true)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(2, 4, 4, 4).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				if a.ticketNote != "" && time.Since(a.ticketNoteAt) < 4*time.Second {
					c.AnimationFrame()
					text(c, a.ticketNote, design.SizeMicro, 500, ticketInk).
						SingleLine().MaxLines(1).Ellipsis("…")
				} else {
					text(c, "2× 高清 PNG · 保存后可发给朋友", design.SizeMicro, 400, ticketMuted)
				}
			})
			closeBtn := ui.ButtonBase(c).Key("ticket-close").Height(36).PaddingX(14).
				Radius(18).Row().AlignItems(ui.Center).Cursor(ui.CursorPointer)
			closeBtn.Label("关闭分享卡")
			closeBtn.Background(ticketPaper).Border(1, withAlpha(ticketLine, .9))
			pressPose(closeBtn)
			closeBtn.Children(func() {
				text(c, "关闭", design.SizeCallout, 600, ticketInk)
			})
			if closeBtn.Clicked() {
				a.typingCardOpen = false
				c.Invalidate()
			}
			save := ui.ButtonBase(c).Key("ticket-save").Height(36).PaddingX(14).
				Radius(18).Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			save.Label("保存图片")
			save.Background(ticketInk)
			if a.ticketSaving {
				save.Opacity(0.6)
			}
			pressPose(save)
			save.Children(func() {
				ui.Icon(c, lucide.ImageDown()).FontSize(14).TextColor(ticketPaper)
				text(c, "保存图片", design.SizeCallout, 650, ticketPaper)
			})
			if save.Clicked() && !a.ticketSaving {
				a.startTicketSave(art)
				c.Invalidate()
			}
		})
	})
}

// startTicketSave encodes the card at 2x and asks the system where to put
// it. The dialog blocks, so it runs on its own goroutine and the answer
// comes back through a channel polled on the drawing thread.
func (a *App) startTicketSave(art *ui.SVG) {
	if a.ticketSaving || art == nil {
		return
	}
	ch := make(chan ticketSaveResult, 1)
	a.ticketSaveCh = ch
	a.ticketSaving = true
	a.ticketNote, a.ticketNoteAt = "", time.Time{}
	dir := ""
	if a.SavePath != "" {
		dir = filepath.Dir(a.SavePath)
	}
	name := "Lilt 打字票 " + time.Now().Format("2006-01-02 1504") + ".png"
	// The artwork is rasterized here, on the drawing thread, for two
	// reasons: the SVG is not shared with the frame painter, and encoding
	// happens once while the learner is already waiting on the dialog.
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, art.Image(ticketCardW*2, ticketCardH*2, nil)); err != nil {
		a.ticketSaving = false
		a.ticketNote, a.ticketNoteAt = "没有保存："+err.Error(), time.Now()
		a.ticketSaveCh = nil
		return
	}
	data := buf.Bytes()
	go func() {
		opts := mygo.SaveDialogOptions{
			Title:       "保存打字票",
			DefaultPath: name,
			ButtonLabel: "保存",
			Filters:     []mygo.FileFilter{{Name: "PNG 图片", Extensions: []string{"png"}}},
		}
		if dir != "" {
			opts.DefaultPath = filepath.Join(dir, name)
		}
		path, err := mygo.Dialog.Save(opts)
		if err != nil {
			ch <- ticketSaveResult{err: err}
			return
		}
		if path == "" {
			ch <- ticketSaveResult{}
			return
		}
		if !strings.EqualFold(filepath.Ext(path), ".png") {
			path += ".png"
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			ch <- ticketSaveResult{err: err}
			return
		}
		ch <- ticketSaveResult{path: path}
	}()
}

// pollTicketSave takes the save dialog's answer when it lands, and keeps the
// page awake while the dialog is up.
func (a *App) pollTicketSave(c *ui.Context) {
	if a.ticketSaveCh == nil {
		return
	}
	select {
	case res := <-a.ticketSaveCh:
		a.ticketSaving = false
		a.ticketSaveCh = nil
		a.ticketNoteAt = time.Now()
		switch {
		case res.err != nil:
			a.ticketNote = "没有保存：" + res.err.Error()
		case res.path == "":
			a.ticketNote = ""
		default:
			a.ticketNote = "已保存到 " + filepath.Base(res.path)
		}
		c.Invalidate()
	default:
		if a.ticketSaving {
			c.After(70 * time.Millisecond)
		}
	}
}

// DebugTicket raises the share card on the result that is showing, for the
// screenshot harness.
func (a *App) DebugTicket() {
	if a.typingView == 2 {
		a.typingCardAt = time.Now()
		a.typingCardOpen = true
	}
}
