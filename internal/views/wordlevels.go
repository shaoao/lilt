package views

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The vocabulary layer of the listening player. Turning 词库分级 on colours
// every word by the book that would teach it, and turns each word into a tap
// that collects into a small list. It is a reading aid, not a second course:
// the colour is quiet, the list is one tap away, and turning it off returns
// the subtitles to plain text with nothing left behind.

// pickedWord is one word the learner tapped: its headword, the rung it
// belongs to, and enough of an entry to read in the panel without looking it
// up again.
type pickedWord struct {
	Key   string
	Text  string
	Level int
	POS   string
	ZH    string
}

// The eight colours, in the order of the levels. They mirror 词光's scale —
// green for the first books, then teal, blue, violet, orange, red, magenta,
// and grey for what no book holds — so a learner who knows one reads the
// other. The light set is deep enough to read as text; the dark set is the
// same hues lifted for a black page.
var (
	levelLight = [8]ui.Color{
		ui.RGB(22, 163, 74),
		ui.RGB(8, 145, 178),
		ui.RGB(37, 99, 235),
		ui.RGB(124, 58, 237),
		ui.RGB(234, 88, 12),
		ui.RGB(220, 38, 38),
		ui.RGB(219, 39, 119),
		ui.RGB(107, 114, 128),
	}
	levelDark = [8]ui.Color{
		ui.RGB(74, 222, 128),
		ui.RGB(34, 211, 238),
		ui.RGB(96, 165, 250),
		ui.RGB(167, 139, 250),
		ui.RGB(251, 146, 60),
		ui.RGB(248, 113, 113),
		ui.RGB(244, 114, 182),
		ui.RGB(156, 163, 175),
	}
)

func levelColor(tk design.Palette, level int) ui.Color {
	if level < 0 || level >= len(domain.LevelNames) {
		return tk.Faint
	}
	if tk.Dark {
		return levelDark[level]
	}
	return levelLight[level]
}

func levelTint(tk design.Palette, level int) ui.Color {
	return withAlpha(levelColor(tk, level), pickFloat(0.16, 0.24, tk.Dark))
}

func levelName(level int) string {
	if level < 0 || level >= len(domain.LevelNames) {
		return ""
	}
	return domain.LevelNames[level]
}

// listenSegments cuts the current lesson's lines once and keeps the result.
// Every frame of a reading lesson asks for the same words; cutting them per
// frame would allocate a line's worth of substrings sixty times a second for
// no change at all.
func (a *App) listenSegments() [][]domain.Segment {
	if !a.Prog.Settings.ListenLevels || len(a.listenLines) == 0 {
		return nil
	}
	key := a.listenBook*10000 + a.listenLesson
	if a.listenSegs != nil && a.listenSegsFor == key {
		return a.listenSegs
	}
	a.listenSegs = make([][]domain.Segment, len(a.listenLines))
	for i, line := range a.listenLines {
		a.listenSegs[i] = domain.Segments(line.Text)
	}
	a.listenSegsFor = key
	return a.listenSegs
}

// listenLevelLine draws one subtitle line as words that can be coloured and
// tapped. The spaces and punctuation stay exactly where they were: the word
// elements and the quiet runs are laid end to end with no gap of their own.
func (a *App) listenLevelLine(c *ui.Context, tk design.Palette, line string, size float32, weight int, col ui.Color, key string, index int) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).Gap(0)
	var segs []domain.Segment
	if all := a.listenSegments(); index >= 0 && index < len(all) {
		segs = all[index]
	} else {
		// The line has not been cached yet (it arrived this frame); cut just
		// this one rather than losing the colour for a frame.
		segs = domain.Segments(line)
	}
	row.Children(func() {
		for i, seg := range segs {
			if !seg.Wordish() {
				// A text run that begins with a space is trimmed by the
				// shaper, which would press every word against the last. The
				// non-breaking space has a width and is part of one line, so
				// the sentence keeps its spacing without becoming unbreakable:
				// wrapping still happens between the runs, not inside one.
				plain := strings.ReplaceAll(seg.Text, " ", "\u00A0")
				text(c, plain, size, weight, col)
				continue
			}
			w := tap(c).Key(key+":w"+itoa(i)).Padding(1, 1).Radius(4).Cursor(ui.CursorPointer)
			ink := levelColor(tk, seg.Level)
			bg := ui.Transparent
			if a.listenPickSet[a.pickKey(seg)] {
				bg = levelTint(tk, seg.Level)
			} else if w.Hovered() {
				bg = hoverFill(tk)
			}
			w.Background(w.AnimateColor("bg", bg, design.Cross))
			w.Children(func() {
				text(c, seg.Text, size, weight, ink)
			})
			if a.Prog.Settings.ListenLookup && a.listenText != listenTextBlur {
				a.hoverWord(c, tk, seg.Text, key+":w"+itoa(i), w)
			}
			if w.Clicked() {
				a.listenPickWord(seg)
			}
		}
	})
	return row
}

// pickKey is the identity a selection uses: the headword when one was found,
// so "encodings" and "encoding" are one entry, and the written form for a
// word no book holds.
func (a *App) pickKey(seg domain.Segment) string {
	if seg.Word != "" {
		return strings.ToLower(seg.Word)
	}
	return "~" + strings.ToLower(strings.Trim(seg.Text, "'"))
}

func (a *App) listenPickWord(seg domain.Segment) {
	if seg.Level == domain.LevelNone {
		return
	}
	key := a.pickKey(seg)
	if a.listenPickSet == nil {
		a.listenPickSet = map[string]bool{}
	}
	if a.listenPickSet[key] {
		a.listenRemovePick(key)
		return
	}
	p := pickedWord{Key: key, Text: strings.Trim(seg.Text, "'"), Level: seg.Level, ZH: "词库未收录"}
	if seg.Word != "" {
		if w := domain.MustWord(seg.Word); w.EN != "" {
			p.Text, p.POS, p.ZH = w.EN, w.POS, w.ZH
		}
	}
	a.listenPicked = append(a.listenPicked, p)
	a.listenPickSet[key] = true
	// The list opens itself on the first word: a tap that visibly collected
	// something must show where it went, or it reads as a miss.
	a.listenWordsOpen = true
	a.listenPickFrame = true
}

func (a *App) listenRemovePick(key string) {
	delete(a.listenPickSet, key)
	for i := range a.listenPicked {
		if a.listenPicked[i].Key == key {
			a.listenPicked = append(a.listenPicked[:i], a.listenPicked[i+1:]...)
			break
		}
	}
	if len(a.listenPicked) == 0 {
		a.listenWordsOpen = false
	}
}

// listenPickClear forgets the collected words, which is what a new lesson
// asks: the previous lesson's list is not this one's.
func (a *App) listenPickClear() {
	a.listenPicked = nil
	a.listenPickSet = nil
	a.listenWordsOpen = false
	a.listenPickFrame = false
}

// listenWordsClear also drops the cached cut, which a change to the setting
// needs so the next lesson is cut with the new state.
func (a *App) listenWordsClear() {
	a.listenPickClear()
	a.listenSegs = nil
	a.listenSegsFor = 0
}

// listenWordsPanel is the collected words, as a trailing inspector: a column
// of the words grouped by the rung they belong to, each group labelled in its
// colour. It floats over the lyric margin instead of narrowing the lesson,
// because it is a place a learner visits, not a place they read in.
func (a *App) listenWordsPanel(c *ui.Context, tk design.Palette) {
	if !a.Prog.Settings.ListenLevels || !a.listenWordsOpen || a.listenView != 2 {
		return
	}
	panel := ui.Column(c).Width(286).Shrink(0).AlignSelf(ui.Stretch).
		Margin(8, 14, 14, 0).Radius(18).Background(tk.Surface).
		Padding(12).Gap(8).Clip()
	if !tk.Dark {
		panel.Shadow(0, 12, 32, -10, ui.RGBA(0, 0, 0, 0.20))
	}
	design.Enter(c, panel, "listen-words", ui.Pose{X: 22, Fade: 0.2}, design.Settle)
	panel.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.Bookmark()).FontSize(13).TextColor(tk.Muted)
			text(c, "生词", design.SizeCaption, 600, tk.Text)
			text(c, itoa(len(a.listenPicked)), design.SizeMicro, 500, tk.Faint)
			ui.Spacer(c).Grow(1)
			if len(a.listenPicked) > 0 {
				clear := tap(c).Key("listen-clear").Padding(3, 6).Radius(6).Cursor(ui.CursorPointer)
				if clear.Hovered() {
					clear.Background(hoverFill(tk))
				}
				clear.Children(func() {
					text(c, "清空", design.SizeMicro, 500, tk.Faint)
				})
				if clear.Clicked() {
					a.listenWordsClear()
				}
			}
			closeBtn, closed := iconButton(c, tk, lucide.X(), 12, 24, tk.Faint)
			closeBtn.Label("收回生词")
			smallTip(c, tk, closeBtn, "收回")
			if closed {
				a.listenWordsOpen = false
			}
		})
		if len(a.listenPicked) == 0 {
			ui.Column(c).Grow(1).Center().Gap(4).Children(func() {
				text(c, "点字幕里的单词", design.SizeCallout, 500, tk.Muted)
				text(c, "就会收进这里", design.SizeMicro, 400, tk.Faint)
			})
			return
		}
		scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0)
		scroll.Children(func() {
			for lv := 0; lv < len(domain.LevelNames); lv++ {
				var group []pickedWord
				for _, p := range a.listenPicked {
					if p.Level == lv {
						group = append(group, p)
					}
				}
				if len(group) == 0 {
					continue
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).
					PaddingTop(pickFloat(0, 6, lv > 0)).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(levelColor(tk, lv))
					text(c, levelName(lv), design.SizeMicro, 600, levelColor(tk, lv))
					text(c, itoa(len(group)), design.SizeMicro, 500, tk.Faint)
				})
				for _, p := range group {
					a.listenWordRow(c, tk, p)
				}
			}
			ui.Box(c).Height(4)
			a.listenLevelLegend(c, tk)
		})
	})
}

// listenWordRow is one collected word: the word, its part of speech and its
// meaning, with a quiet way to take it back out.
func (a *App) listenWordRow(c *ui.Context, tk design.Palette, p pickedWord) {
	row := tap(c).Key("pick:" + p.Key).FillWidth().Padding(9).Radius(10).
		Row().AlignItems(ui.Center).Gap(8)
	row.Background(row.AnimateColor("bg", pick(tk.Well, hoverWash(tk), row.Hovered()), design.Cross))
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, p.Text, design.SizeCallout, 600, tk.Text).MaxLines(1).Ellipsis("…")
			line := p.POS
			if line != "" && p.ZH != "" {
				line += " · "
			}
			line += p.ZH
			if line != "" {
				text(c, line, design.SizeMicro, 400, tk.Muted).MaxLines(1).Ellipsis("…")
			}
		})
		x := tap(c).Key("pick-x:"+p.Key).Size(20, 20).Radius(10).
			Center().Cursor(ui.CursorPointer)
		if x.Hovered() {
			x.Background(hoverFill(tk))
		}
		x.Children(func() {
			ui.Icon(c, lucide.X()).FontSize(11).TextColor(tk.Faint)
		})
		if x.Clicked() {
			a.listenRemovePick(p.Key)
			// The row also reports the click; the flag keeps it from reading
			// the word aloud as it is removed.
			a.listenPickFrame = true
		}
	})
	if row.Clicked() {
		if a.listenPickFrame {
			a.listenPickFrame = false
		} else {
			a.say(p.Text)
		}
	}
}

// listenLevelLegend is the key to the colours, kept at the foot of the list
// so a learner can decode a line without opening the settings.
func (a *App) listenLevelLegend(c *ui.Context, tk design.Palette) {
	ui.Column(c).FillWidth().Gap(4).PaddingTop(6).Children(func() {
		text(c, "颜色对应词书", design.SizeMicro, 500, tk.Faint)
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for lv := 0; lv < len(domain.LevelNames); lv++ {
				ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Box(c).Size(5, 5).Radius(2.5).Background(levelColor(tk, lv))
					text(c, levelName(lv), 9.5, 400, tk.Faint)
				})
			}
		})
	})
}
