package views

import (
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The vocabulary layer of the listening player. Turning 词库分级 on gives
// every word of the sentence being heard a quiet background in the colour of
// the book that would teach it, and shows that sentence's words in a panel
// beside the lesson, grouped by level. It is a reading aid, not a second
// course: the text keeps its own colour, the panel follows the line, and
// turning the feature off returns the subtitles to plain type with nothing
// left behind.

// The eight colours, in the order of the levels. Green marks the first books,
// then teal, blue, violet, orange, red, magenta, and grey for what no book
// holds, so the ladder reads from easy to hard without a legend. The light
// set is deep enough to read as a dot; the dark set is the same hues lifted
// for a black page.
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

// levelTint is the background a word wears: the level's colour at the weight

func levelTint(tk design.Palette, level int) ui.Color {
	return withAlpha(levelColor(tk, level), pickFloat(0.15, 0.22, tk.Dark))
}

func levelName(level int) string {
	if level < 0 || level >= len(domain.LevelNames) {
		return ""
	}
	return domain.LevelNames[level]
}

// listenLevelOn reports whether the level's words are shown. The setting keeps
// what is off as a bitmask, so the choice survives a restart with one byte.
func (a *App) listenLevelOn(level int) bool {
	if level < 0 || level >= len(domain.LevelNames) {
		return false
	}
	return a.Prog.Settings.ListenOffLevels&(1<<uint(level)) == 0
}

func (a *App) listenToggleLevel(level int) {
	if level < 0 || level >= len(domain.LevelNames) {
		return
	}
	bit := uint8(1) << uint(level)
	a.Prog.Settings.ListenOffLevels ^= bit
	a.save()
}

// listenSegments cuts the current lesson's lines once and keeps the result.
// Every frame of a reading lesson asks for the same words; cutting them per
// frame would allocate a line's worth of substrings sixty times a second for
// no change at all.
func (a *App) listenSegments() [][]domain.Segment {
	if (!a.Prog.Settings.ListenLevels && !a.Prog.Settings.ListenFollow) || len(a.listenLines) == 0 {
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

// listenWordsReset drops the cut of the text, which a lesson change needs so
// the next lesson is cut from its own lines.
func (a *App) listenWordsReset() {
	a.listenSegs = nil
	a.listenSegsFor = 0
	a.listenFollowTL = nil
}

// listenTimeline returns the current lesson's word clock. Online lessons
// arrive with an envelope-aligned timeline; local lessons with an LRC file
// have exact line times and fill each line by word weight.
func (a *App) listenTimeline() *followTimeline {
	if a.listenFollowTL != nil {
		return a.listenFollowTL
	}
	if len(a.listenLines) == 0 || a.listenDuration <= 0 {
		return nil
	}
	timed := false
	for _, l := range a.listenLines {
		if l.At > 0 {
			timed = true
			break
		}
	}
	if timed {
		a.listenFollowTL = buildLineTimeline(a.listenLines, a.listenDuration)
	} else {
		texts := make([]string, len(a.listenLines))
		for i, l := range a.listenLines {
			texts[i] = l.Text
		}
		a.listenFollowTL = buildFollowTimeline(texts, nil, a.listenDuration)
	}
	return a.listenFollowTL
}

// listenLevelLine draws one subtitle line as words. The words of the line
// being heard carry a background in their level's colour; the text itself is
// exactly the colour it would have in plain type. Spaces and punctuation stay
// where they were: the word elements and the quiet runs are laid end to end
// with no gap of their own.
func (a *App) listenLevelLine(c *ui.Context, tk design.Palette, line string, size float32, weight int, col ui.Color, key string, index int, on bool) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).Gap(0)
	var segs []domain.Segment
	if all := a.listenSegments(); index >= 0 && index < len(all) {
		segs = all[index]
	} else {
		// The line has not been cached yet (it arrived this frame); cut just
		// this one rather than losing the layer for a frame.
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
			// A word sits on its colour with room above and below it, so a
			// sentence that wraps to a second line keeps the two rows of
			// blocks apart instead of letting them touch.
			w := ui.Box(c).Padding(2.5, 4).MarginBottom(2).Radius(5).
				Key(key + ":fw" + itoa(i))
			bg := ui.Transparent
			if on && a.listenLevelOn(seg.Level) {
				bg = levelTint(tk, seg.Level)
			}
			w.Background(w.AnimateColor("bg", bg, design.Cross))
			w.Children(func() {
				text(c, seg.Text, size, weight, col)
			})
			if a.Prog.Settings.ListenLookup && a.listenText != listenTextBlur {
				a.hoverWord(c, tk, seg.Text, key+":w"+itoa(i), w)
			}
		}
	})
	return row
}

// listenWordCard is one word of the sentence as the panel shows it: the
// headword, the whole of its meaning, and what the learning record already
// knows about it, so the lesson and the word book tell one story.
type listenWordCard struct {
	Word string
	Def  string
	// Stage is how well the word is held, once it has been studied at all.
	// Learned says whether to show it: a word never met is simply new here.
	Stage   int
	Learned bool
}

type listenWordGroup struct {
	Level int
	Words []listenWordCard
}

// listenSentenceWords collects the current sentence's words into their levels,
// keeping the order they are read in and saying each word once. A level that
// is switched off is left out entirely, both here and in the subtitles.
func (a *App) listenSentenceWords() []listenWordGroup {
	line := a.listenDisplayLine()
	all := a.listenSegments()
	if line < 0 || line >= len(all) {
		return nil
	}
	groups := make([]listenWordGroup, len(domain.LevelNames))
	seen := make(map[string]bool, 16)
	for _, seg := range all[line] {
		if !seg.Wordish() || !a.listenLevelOn(seg.Level) {
			continue
		}
		id := strings.ToLower(seg.Word)
		if id == "" {
			id = "~" + strings.ToLower(strings.Trim(seg.Text, "'"))
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		card := listenWordCard{Word: strings.Trim(seg.Text, "'")}
		if seg.Word != "" {
			if entry := domain.MustWord(seg.Word); entry.EN != "" {
				card.Word = entry.EN
				card.Def = strings.TrimSpace(entry.POS + " " + entry.ZH)
				// The word book already knows this word, if the learner has
				// met it: say how well it is held rather than starting over.
				if known := a.Prog.Card(entry.EN); known.State != domain.StateNew {
					card.Learned = true
					card.Stage = known.Stage(time.Now())
				}
			}
		}
		if card.Def == "" {
			card.Def = "词库未收录"
		}
		groups[seg.Level].Words = append(groups[seg.Level].Words, card)
	}
	return groups
}

// listenWordsPanel is the sentence's words, as a trailing inspector. It is a
// drawer rather than a page: its width and opacity follow one spring, so it
// opens and closes with the same motion, and the lesson makes room for it as
// it arrives instead of being covered.
func (a *App) listenWordsPanel(c *ui.Context, tk design.Palette) {
	if !a.Prog.Settings.ListenLevels || a.listenView != 2 || a.listenText == listenTextAll {
		return
	}
	const width = float32(304)
	target := float32(0)
	if a.listenWordsOpen {
		target = 1
	}
	// The panel is built whether it is open or not: the animated value lives
	// on the element, so keeping the element lets the drawer retreat instead
	// of vanishing, and reopening starts from wherever it came to rest.
	outer := ui.Row(c).Shrink(0).AlignSelf(ui.Stretch).Justify(ui.End).
		ClipInset(0, 0, 0, 0, 18).Key("listen-words")
	k := outer.AnimateTo("k", target, design.Settle)
	if k < 0.002 {
		k = 0
	}
	if k > 1 {
		k = 1
	}
	outer.Width(width * k).Opacity(k)
	if k > 0 {
		outer.Background(tk.Surface)
		if !tk.Dark {
			outer.Shadow(0, 12, 32, -10, ui.RGBA(0, 0, 0, 0.20))
		}
		if tk.Sketch {
			// The word drawer is a pinned sheet too: wobbly double edge,
			// hard pencil shadow, no soft blur.
			outer = skFrame(outer, tk, 16)
		}
	}
	if k == 0 {
		return
	}
	outer.Children(func() {
		inner := ui.Column(c).Width(width).AlignSelf(ui.Stretch).
			Padding(14).Gap(12)
		groups := a.listenSentenceWords()
		inner.Children(func() {
			a.listenWordsHeader(c, tk, groups)
			a.listenLevelChips(c, tk)
			a.listenWordsList(c, tk, groups)
		})
	})
}

// listenWordsHeader names the panel and says how many words the sentence
// holds across the levels that are on.
func (a *App) listenWordsHeader(c *ui.Context, tk design.Palette, groups []listenWordGroup) {
	total := 0
	for _, g := range groups {
		total += len(g.Words)
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		text(c, "生词", design.SizeCaption, 600, tk.Muted).LetterSpacing(0.6)
		if total > 0 {
			text(c, itoa(total), design.SizeMicro, 600, tk.Faint)
		}
		ui.Spacer(c).Grow(1)
		text(c, "本句", design.SizeMicro, 400, tk.Faint)
	})
}

// listenLevelChips is the legend and the filter in one place: every level is
// a chip, a lit chip is shown, a dim one is not. It sits at the head of the
// panel so the sentence above and the list below are read with the same key.
func (a *App) listenLevelChips(c *ui.Context, tk design.Palette) {
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for lv := 0; lv < len(domain.LevelNames); lv++ {
			lv := lv
			on := a.listenLevelOn(lv)
			b := ui.ButtonBase(c).Key("lvchip:" + itoa(lv)).Height(25).PaddingX(8).
				Radius(12.5).Row().AlignItems(ui.Center).Gap(5).
				Cursor(ui.CursorPointer)
			bg := ui.Transparent
			if on {
				bg = levelTint(tk, lv)
			} else if b.Hovered() || b.Pressed() {
				bg = hoverFill(tk)
			}
			b.Background(b.AnimateColor("bg", bg, design.Cross))
			if tk.Sketch {
				col := withAlpha(tk.Ink, 0.32)
				if on {
					col = withAlpha(levelColor(tk, lv), 0.72)
				}
				skOutline(b, 12, col, 1.35, skSeed(levelName(lv))+float32(lv)*1.7+2.2)
			}
			pressPose(b)
			b.Label(levelName(lv))
			b.Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).
					Background(pick(levelColor(tk, lv), tk.Faint, on))
				text(c, levelName(lv), design.SizeMicro, 600,
					pick(tk.Text, tk.Faint, on))
			})
			if b.Clicked() {
				a.listenToggleLevel(lv)
			}
		}
	})
}

// listenWordsList is the grouped words, scrolling if a sentence is generous.
func (a *App) listenWordsList(c *ui.Context, tk design.Palette, groups []listenWordGroup) {
	any := false
	for _, g := range groups {
		if len(g.Words) > 0 {
			any = true
			break
		}
	}
	if !any {
		msg := "这一句没有分级词汇"
		allOff := true
		for lv := 0; lv < len(domain.LevelNames); lv++ {
			if a.listenLevelOn(lv) {
				allOff = false
				break
			}
		}
		if allOff {
			msg = "点上面的级别，选择要看的词"
		}
		ui.Box(c).FillWidth().Padding(8, 4).Children(func() {
			text(c, msg, design.SizeCaption, 400, tk.Faint)
		})
		return
	}
	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Gap(10).PaddingBottom(4).Children(func() {
			for lv := 0; lv < len(domain.LevelNames); lv++ {
				g := groups[lv]
				if len(g.Words) == 0 {
					continue
				}
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(levelColor(tk, lv))
						text(c, levelName(lv), design.SizeMicro, 600, levelColor(tk, lv))
						text(c, itoa(len(g.Words)), design.SizeMicro, 500, tk.Faint)
					})
					for _, w := range g.Words {
						a.listenWordTile(c, tk, w)
					}
				})
			}
		})
	})
}

// listenWordTile is one word: its headword with a way to hear it, how well it
// is already held, and the whole of its meaning under it. The definition
// wraps to as many lines as it needs and the card grows with it, because a
// meaning cut off halfway is worse than a tall card.
func (a *App) listenWordTile(c *ui.Context, tk design.Palette, w listenWordCard) {
	box := ui.Column(c).FillWidth().Padding(10, 11).Radius(10).Gap(3).
		Background(tk.Well)
	if tk.Sketch {
		box = skFrame(box, tk, 10)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
			text(c, w.Word, design.SizeCallout, 650, tk.Text)
			if _, clicked := speakerButton(c, tk, 20); clicked {
				a.say(w.Word)
			}
			ui.Spacer(c).Grow(1)
			if w.Learned {
				chip(c, tk, domain.StageNames[w.Stage], nil,
					design.StageColor(tk.Dark, w.Stage), design.StageTint(tk.Dark, w.Stage))
			}
		})
		if w.Def != "" {
			text(c, w.Def, design.SizeCaption, 400, tk.Muted).FillWidth()
		}
	})
}

// listenFollowChip toggles 朗读跟随 in the player's chip well: while the
// recording plays, every word lights with an animated background as the
// voice reaches it, and heard words keep a soft wash behind them. It is a
// quiet reading aid the learner switches on for a lesson, never a mode that
// rearranges the page.
func (a *App) listenFollowChip(c *ui.Context, tk design.Palette, ink listenInk) {
	on := a.Prog.Settings.ListenFollow
	b := tap(c).Key("lmenu:follow").Height(26).PaddingX(9).Radius(9).
		Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	bg := ui.Transparent
	fg := tk.Muted
	if on {
		bg, fg = ink.tint, ink.text(tk)
	} else if b.Hovered() {
		bg = withAlpha(tk.Ink, 0.05)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if on && tk.Sketch {
		skOutline(b, 8, withAlpha(ink.text(tk), 0.58), 1.3, skSeed("listen-follow")+2.6)
	}
	b.Label("朗读跟随")
	smallTip(c, tk, b, "朗读跟随：录音读到哪个词，哪个词就亮起来")
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, lucide.Highlighter()).FontSize(12).TextColor(fg)
		text(c, "朗读跟随", design.SizeMicro, 600, fg)
	})
	if b.Clicked() {
		a.Prog.Settings.ListenFollow = !on
		a.save()
		c.Invalidate()
	}
}

// listenFollowWords draws one sentence's words with the follow wash. The
// line under the playhead fills word by word in proportion to its share of
// the recording's timeline; lines already heard keep the full soft wash and
// lines still ahead stay plain. The per-word colour animates with the same
// crossfade the rest of the player uses, so a word arrives instead of
// blinking on.
func (a *App) listenFollowWords(c *ui.Context, tk design.Palette, ink listenInk, line string, size float32, weight int, col ui.Color, key string, index int, on bool) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).Gap(0)
	var segs []domain.Segment
	if all := a.listenSegments(); index >= 0 && index < len(all) {
		segs = all[index]
	} else {
		segs = domain.Segments(line)
	}
	total := 0
	for _, seg := range segs {
		if seg.Wordish() {
			total++
		}
	}
	cur := a.listenDisplayLine()
	now := a.listenNow()
	tl := a.listenTimeline()
	lit := float32(0)
	if tl == nil {
		// No clock yet: fall back to the line's share of its span.
		if index >= 0 && index < cur {
			lit = float32(total)
		} else if index == cur && total > 0 {
			start := a.listenLines[index].At
			end := a.listenDuration
			if index+1 < len(a.listenLines) && a.listenLines[index+1].At > start {
				end = a.listenLines[index+1].At
			}
			if end > start && a.listenDuration > 0 {
				p := float32(now-start) / float32(end-start)
				lit = min(1, max(0, p)) * float32(total)
			} else if now >= start {
				lit = float32(total)
			}
		}
	}
	wordi := -1
	inField := false
	row.Children(func() {
		for i, seg := range segs {
			if !seg.Wordish() {
				plain := strings.ReplaceAll(seg.Text, " ", "\u00A0")
				text(c, plain, size, weight, col)
				for _, r := range seg.Text {
					if unicode.IsSpace(r) {
						inField = false
					} else if !inField {
						inField = true
						wordi++
					}
				}
				continue
			}
			if !inField {
				inField = true
				wordi++
			}
			var litP float32
			if tl != nil {
				switch {
				case index >= 0 && index < cur:
					litP = 1
				case index == cur:
					litP = tl.lit(index, wordi, now)
				}
			} else {
				litP = min(1, max(0, lit-float32(wordi)))
			}
			base := ui.Transparent
			if on && a.Prog.Settings.ListenLevels && a.listenLevelOn(seg.Level) {
				base = levelTint(tk, seg.Level)
			}
			bg := base
			if litP > 0 {
				bg = withAlpha(ink.bright, 0.30*litP)
				if litP >= 1 {
					bg = withAlpha(ink.bright, 0.30)
				} else if base.A > 0 {
					// Keep a little of the level's colour as the word lights.
					bg = withAlpha(ink.bright, min(0.30, 0.30*litP+0.12))
				}
			}
			w := ui.Box(c).Padding(2.5, 4).MarginBottom(2).Radius(5).
				Key(key + ":fw" + itoa(i))
			w = w.Background(w.AnimateColor("bg", bg, design.Cross))
			w.Children(func() {
				t := text(c, seg.Text, size, weight, col)
				if a.Prog.Settings.ListenLookup && a.listenText != listenTextBlur {
					a.hoverWord(c, tk, seg.Text, key+":w"+itoa(i), t)
				}
			})
		}
	})
	return row
}
