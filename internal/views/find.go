package views

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/dictionary"
	"lilt/internal/domain"
)

// The lookup window is a small dictionary that opens over whatever is being
// read. It is deliberately not a page: a word met in a sentence should cost
// a glance and a keystroke, not a page turn. One field searches both ways —
// English spelling finds the meaning, Chinese finds the words that carry it.
//
// The shelf is searched first, because its entries carry the examples and
// the learner's own record. A word the shelf does not hold is then looked up
// online, so the window answers for any word rather than only for the words
// a course happens to teach.

// findWebOutcome is one half of an online lookup coming back to the drawing
// thread. Stage 1 is the word and its meaning, stage 2 the full entry.
type findWebOutcome struct {
	key   string
	stage int
	res   dictionary.Result
	err   error
}

// openFind puts the dictionary up with an empty field.
func (a *App) openFind() {
	a.findOpen = true
	a.findAt = time.Now()
	a.findFocus = true
	a.findQuery = ""
	a.findKey = "\x00"
	a.findHits = nil
	a.findSel = 0
	a.findScroll = ui.ScrollState{}
	a.findPulseAt = time.Time{}
	a.clearFindWeb()
}

// closeFind puts the dictionary away.
func (a *App) closeFind() {
	a.findOpen = false
	a.findFocus = false
	a.findKey = "\x00"
	a.findQuery = ""
	a.findHits = nil
	a.findSel = 0
	a.clearFindWeb()
}

// clearFindWeb drops the online answer, which belongs to the old query.
func (a *App) clearFindWeb() {
	a.findWeb = nil
	a.findWebErr = ""
	a.findWebLoading = false
	a.findDetailAt = time.Time{}
	a.findWords = nil
}

// The lookup's memory is small on purpose: a sitting's worth of recent
// queries, not a second copy of the shelf. Past the cap the map is let go
// and starts over, which bounds both maps without any bookkeeping.
const (
	findCacheCap    = 96
	findWebCacheCap = 24
)

// refreshFind searches the dictionary when the query has changed. The view
// rebuilds every frame; scanning fourteen thousand meanings per frame would
// be work for the same answer. Answers are remembered for the sitting, so
// backspacing to a prefix already searched is instant.
func (a *App) refreshFind() {
	q := strings.TrimSpace(a.findQuery)
	if q == a.findKey {
		return
	}
	a.findKey = q
	a.findSel = 0
	a.findRun++
	a.findCopiedAt = time.Time{}
	a.findCopied = nil
	a.findTypedAt = time.Now()
	a.findResultAt = a.findTypedAt
	a.clearFindWeb()
	if q == "" {
		a.findHits = nil
		return
	}
	// Every new query is one lookup in the day's record, for the weekly
	// report. It is a count only and never touches the memory schedule.
	a.findPulseAt = a.findTypedAt
	a.Prog.RecordLookup(a.findTypedAt)
	if hits, ok := a.findCache[q]; ok {
		a.findHits = hits
		return
	}
	hits := domain.Find(q, 32)
	if a.findCache == nil || len(a.findCache) >= findCacheCap {
		a.findCache = make(map[string][]domain.Word, findCacheCap)
	}
	a.findCache[q] = hits
	a.findHits = hits
}

// findPanel is the window itself: the page behind is frosted, the panel
// floats on it, and the field is already waiting for a word or a line. The
// frost and the panel live on separate layers: a blur paints over whatever
// came before it, so the panel must be stacked after it to keep its paper.
func (a *App) findPanel(c *ui.Context, tk design.Palette) {
	if !a.findOpen {
		return
	}
	if c.KeyDown(ui.KeyEscape) {
		a.closeFind()
		return
	}
	a.refreshFind()
	a.pollFindWeb(c)
	a.maybeFindWeb(c)

	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		back.Material(glass.Blur{Radius: 18})
		back.OnClick(func() { a.closeFind() })
	})
	ui.Overlay(c, func() {
		winW, winH := c.Size()
		w := min(640, winW-32)
		h := min(640, winH-100)
		x := (winW - w) / 2
		y := max(64, (winH-h)/2-14)
		k := windowIn(a.findAt, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			a.findBody(c, tk)
		})
	})
}

// pollFindWeb takes an answer that has come back, if any. An answer for a
// query the reader has already changed is dropped: it belongs to a word they
// are no longer asking about.
func (a *App) pollFindWeb(c *ui.Context) {
	if a.findCh == nil {
		return
	}
	for {
		select {
		case out := <-a.findCh:
			if out.key != a.findKey {
				continue
			}
			if out.stage == 1 {
				if out.err != nil {
					a.findWeb, a.findWebErr = nil, out.err.Error()
					a.findWebLoading = false
				} else {
					res := out.res
					a.findWeb, a.findWebErr = &res, ""
					// A line is read against the shelf once, here, so the
					// panel can list the words it already knows without
					// searching fourteen thousand entries per frame.
					if res.Sentence {
						a.findWords = sentenceMeanings(res.Word)
					}
					// The fuller entry is still on its way; the word and its
					// meaning are already on screen.
					a.findWebLoading = true
				}
			} else {
				a.findWebLoading = false
				if out.err == nil {
					res := out.res
					a.findWeb = &res
					a.findDetailAt = time.Now()
					if res.Sentence && a.findWords == nil {
						a.findWords = sentenceMeanings(res.Word)
					}
					a.rememberFindWeb(out.key, res)
				} else if a.findWeb == nil ||
					(a.findWeb.ZH == "" && len(a.findWeb.Definitions) == 0) {
					// The second half had nothing to add and the first half
					// found no meaning either: this is a word the dictionary
					// does not know, not a word still being looked up.
					a.findWeb, a.findWebErr = nil, out.err.Error()
				}
			}
			c.Invalidate()
		default:
			return
		}
	}
}

// rememberFindWeb keeps a finished online entry for the sitting, with the
// shelf's reading of a sentence already worked out. A half answer from the
// first stage is never stored: only the fuller entry is worth keeping.
func (a *App) rememberFindWeb(q string, res dictionary.Result) {
	if q == "" || (res.Word == "" && res.ZH == "" && len(res.Definitions) == 0) {
		return
	}
	if _, ok := a.findWebCache[q]; !ok && len(a.findWebCache) >= findWebCacheCap {
		a.findWebCache = make(map[string]cachedFindWeb, findWebCacheCap)
	}
	if a.findWebCache == nil {
		a.findWebCache = make(map[string]cachedFindWeb, findWebCacheCap)
	}
	var words []domain.Word
	if res.Sentence {
		words = a.findWords
	}
	a.findWebCache[q] = cachedFindWeb{res: res, words: words, at: time.Now()}
}

// maybeFindWeb starts an online lookup when the shelf has nothing for the
// query. It waits a beat after the last keystroke, so typing "serendipity"
// asks once about the word rather than once about every prefix of it.
func (a *App) maybeFindWeb(c *ui.Context) {
	q := strings.TrimSpace(a.findQuery)
	if q == "" || len(a.findHits) > 0 {
		return
	}
	if a.findWeb != nil || a.findWebLoading || a.findWebErr != "" {
		return
	}
	if hit, ok := a.findWebCache[q]; ok {
		res := hit.res
		a.findWeb = &res
		a.findWords = hit.words
		a.findWebLoading = false
		a.findDetailAt = a.findResultAt
		c.Invalidate()
		return
	}
	if wait := 240*time.Millisecond - time.Since(a.findTypedAt); wait > 0 {
		c.After(wait)
		return
	}
	a.startFindWeb(q)
}

// startFindWeb asks the general dictionary about one query, off the drawing
// thread: the window keeps its frame rate while the network answers. The
// quick answer is sent as soon as it lands, and the fuller entry follows, so
// the word and its translation are on screen long before the examples are.
func (a *App) startFindWeb(q string) {
	if a.findCh == nil {
		a.findCh = make(chan findWebOutcome, 4)
	}
	a.drainFindCh()
	a.findWebLoading = true
	a.findWebErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		quick, err := dictionary.Quick(ctx, q)
		a.sendFindWeb(findWebOutcome{key: q, stage: 1, res: quick, err: err})
		if err != nil || quick.Word == "" {
			return
		}
		// A sentence or a passage has its translation already; asking a
		// word dictionary about a whole line would only add noise.
		if quick.Sentence {
			a.sendFindWeb(findWebOutcome{key: q, stage: 2, res: quick})
			return
		}
		detail, err := dictionary.Details(ctx, quick.Word)
		if err != nil {
			a.sendFindWeb(findWebOutcome{key: q, stage: 2, err: err})
			return
		}
		if !quick.ChineseQuery || quick.ZH == "" {
			quick.ZH = detail.ZH
		}
		if detail.Word != "" {
			quick.Word = detail.Word
		}
		quick.Phonetic = detail.Phonetic
		quick.Tags = detail.Tags
		quick.Definitions = detail.Definitions
		quick.Examples = detail.Examples
		a.sendFindWeb(findWebOutcome{key: q, stage: 2, res: quick})
	}()
}

// sendFindWeb hands one half of an answer to the window without blocking the
// lookup when the reader has already moved on.
func (a *App) sendFindWeb(out findWebOutcome) {
	select {
	case a.findCh <- out:
	default:
	}
}

// drainFindCh drops answers nobody is waiting for any more.
func (a *App) drainFindCh() {
	if a.findCh == nil {
		return
	}
drain:
	for {
		select {
		case <-a.findCh:
		default:
			break drain
		}
	}
}

// findBody is the panel's inside: the title, the one field, and the results.
// It is deliberately sparse: a quiet caption, one large field that springs
// into place, a hairline, then the answer.
func (a *App) findBody(c *ui.Context, tk design.Palette) {
	ui.Column(c).FillWidth().FillHeight().Padding(18, 20, 20, 20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, lucide.Search()).FontSize(13).TextColor(tk.Faint)
			text(c, "查词", design.SizeCallout, 650, tk.Text)
			ui.Spacer(c).Grow(1)
			text(c, "中英互查 · 整句翻译", design.SizeMicro, 450, tk.Faint)
			if _, clicked := iconButton(c, tk, lucide.X(), 14, 28, tk.Muted); clicked {
				a.closeFind()
			}
		})
		// The field arrives on a spring with a little bounce, so opening
		// the lookup feels like something landing in hand rather than a
		// panel blinking on. It asks for frames only while settling.
		// Typing itself does not move the field — only the caret springs
		// with each keystroke, so long queries stay perfectly still.
		k := design.SpringIn(a.findAt, 0.42, 0.64)
		if !design.SettledSpring(a.findAt, 0.42, 0.64) {
			c.AnimationFrame()
		}
		focus := a.findFocus
		a.findFocus = false
		field := a.searchField(c, tk, &a.findQuery, "输入英文或中文，或粘贴一整句…", "查词", 46, 14, focus, true)
		s := 0.92 + 0.08*k
		field.Scale(s, s).Translate(0, 6*(1-k))
		hairline(c, tk)
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.findScroll).
			Children(func() {
				// The bar sits over the right edge of the scroll area; the
				// padding keeps the words and the speaker clear of it.
				ui.Column(c).FillWidth().PaddingRight(14).PaddingBottom(8).Gap(12).
					Children(func() {
						a.findResults(c, tk)
					})
			})
	})
}

// findResults draws the selected entry in full and the other matches under
// it, so a Chinese query that finds a dozen words still opens on the best of
// them rather than on a list of spellings.
func (a *App) findResults(c *ui.Context, tk design.Palette) {
	q := strings.TrimSpace(a.findQuery)
	if q == "" {
		a.findEmpty(c, tk)
		return
	}
	if len(a.findHits) == 0 {
		a.findWebView(c, tk, q)
		return
	}
	if a.findSel < 0 || a.findSel >= len(a.findHits) {
		a.findSel = 0
	}
	a.findDetail(c, tk, a.findHits[a.findSel])

	rest := len(a.findHits) - 1
	if rest <= 0 {
		return
	}
	hairline(c, tk)
	text(c, "其他匹配 · "+itoa(rest), design.SizeMicro, 600, tk.Faint).
		LetterSpacing(0.5)
	shown := 0
	for i, w := range a.findHits {
		if i == a.findSel {
			continue
		}
		if shown >= 24 {
			break
		}
		a.findRow(c, tk, w, shown, i)
		shown++
	}
}

// findWebView is the answer from the general dictionary: a translated line
// or passage, or the word, how it sounds in American and British English,
// its Chinese meaning, and the English senses with examples. It is what
// makes the window a dictionary and a translator in one field.
func (a *App) findWebView(c *ui.Context, tk design.Palette, q string) {
	if a.findWebErr != "" {
		ui.Column(c).FillWidth().PaddingY(24).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, lucide.BookOpen()).FontSize(24).TextColor(tk.Faint)
			text(c, a.findWebErr, design.SizeBody, 600, tk.Text).TextAlign(ui.Center)
			text(c, "词库里也没有这个词，联网后可以查词、也可以翻译整句。",
				design.SizeCaption, 400, tk.Faint).TextAlign(ui.Center)
			if _, clicked := tagButton(c, tk, "find-retry", "重试", lucide.RotateCcw()); clicked {
				a.findWebErr = ""
				a.findTypedAt = time.Now().Add(-time.Second)
				c.Invalidate()
			}
			a.findGrammarLine(c, tk, q, "")
		})
		return
	}
	if a.findWeb == nil && (a.findWebLoading || time.Since(a.findTypedAt) < 240*time.Millisecond) {
		ui.Column(c).FillWidth().PaddingY(30).AlignItems(ui.Center).Gap(6).Children(func() {
			text(c, "正在查「"+q+"」…", design.SizeCallout, 500, tk.Muted)
			text(c, "词库里没有，正在联网查词或翻译。", design.SizeMicro, 400, tk.Faint)
		})
		return
	}
	res := a.findWeb
	if res == nil {
		a.findEmpty(c, tk)
		return
	}

	heroWord := strings.TrimSpace(res.Word)
	translated := strings.TrimSpace(res.Translation)
	sameAsWord := translated != "" && strings.EqualFold(translated, heroWord)
	// A line read as a translation rather than as a dictionary entry: the
	// source sits quietly above, the translation is the large answer.
	translationHero := translated != "" && !sameAsWord &&
		(res.Sentence || res.ChineseQuery && (heroWord == "" || hasHanRunes(heroWord)))

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		if translationHero {
			lang := "英文 → 中文"
			if res.TranslatedTo == "en" {
				lang = "中文 → 英文"
			}
			ui.Column(c).FillWidth().Gap(9).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					text(c, "翻译", design.SizeCaption, 600, tk.Muted)
					chip(c, tk, lang, nil, tk.Faint, tk.Well)
					ui.Spacer(c).Grow(1)
					a.findCopyButton(c, tk, res.Translation)
				})
				text(c, res.Query, design.SizeCallout, 400, tk.Muted).LineHeight(1.5)
				hairline(c, tk)
				text(c, res.Translation, design.SizeHeadline, 600, tk.Text).LineHeight(1.4)
			})
		} else {
			// The headword wraps in full rather than truncating: a long
			// word or a phrase is the answer itself, and an ellipsis in
			// the one line a learner is reading is not a summary of it.
			// The phonetic and the two voices sit on their own row under
			// the spelling, so neither pushes the other off the panel.
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
					text(c, res.Word, design.SizeTitle, 700, tk.Text).LineHeight(1.2)
					if res.Phonetic != "" || res.Word != "" && !res.Sentence {
						ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
							if res.Phonetic != "" {
								text(c, res.Phonetic, design.SizeCaption, 400, tk.Faint)
							}
							if res.Word != "" && !res.Sentence {
								a.findVoiceButtons(c, tk, res.Word)
							}
						})
					}
				})
				if strings.TrimSpace(res.Word) != "" {
					val := res.Word
					if translated != "" && !sameAsWord {
						val += "\n" + translated
					} else if strings.TrimSpace(res.ZH) != "" {
						val += "\n" + res.ZH
					}
					a.findCopyButton(c, tk, val)
				}
			})

			ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
				switch {
				case res.ChineseQuery:
					chip(c, tk, "中文「"+res.Query+"」→ 英文", nil, tk.Muted, tk.Well)
				case res.Sentence && len(strings.Fields(res.Word)) < 4:
					chip(c, tk, "短语 · 组合查询", nil, tk.Muted, tk.Well)
				case res.Sentence:
					chip(c, tk, "整句 · 翻译", nil, tk.Muted, tk.Well)
				default:
					chip(c, tk, "通用词典", nil, tk.Muted, tk.Well)
				}
				if len(res.Definitions) > 0 {
					chip(c, tk, itoa(len(res.Definitions))+" 条英文释义", nil, tk.Faint, tk.Well)
				}
				for _, tag := range res.Tags {
					chip(c, tk, tag, nil, tk.Faint, tk.Well)
				}
			})

			// The Chinese meaning is the line a learner reads first; the
			// English senses under it are there for the shade of meaning a
			// translation cannot carry alone. A Chinese query's ZH is the
			// query itself, which the chip already shows.
			if translated != "" && !sameAsWord {
				trans := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(4)
				trans = skBox(trans, tk, 10, skSeed("find-trans:"+res.Word)+2.6)
				trans.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						text(c, "翻译", design.SizeMicro, 600, tk.Faint)
						ui.Spacer(c).Grow(1)
						a.findCopyButton(c, tk, translated)
					})
					text(c, translated, design.SizeHeadline, 600, tk.Text).LineHeight(1.4)
				})
			} else if res.ZH != "" && !res.ChineseQuery {
				text(c, res.ZH, design.SizeHeadline, 600, tk.Text).LineHeight(1.4)
			}
		}

		if len(a.findWords) > 0 && res.Sentence {
			a.findLineWords(c, tk)
		}
		a.findGrammar(c, tk, res, translated, sameAsWord)

		if len(res.Definitions) == 0 && len(res.Examples) == 0 && a.findWebLoading {
			text(c, "正在补全释义…", design.SizeMicro, 400, tk.Faint)
		}
		if len(res.Definitions) > 0 || len(res.Examples) > 0 {
			// The senses land a moment after the meaning; they fade up into
			// place rather than replacing the half-full card in one frame.
			v := design.SpringIn(a.findDetailAt, 0.34, 0.84)
			if !design.SettledSpring(a.findDetailAt, 0.34, 0.84) {
				c.AnimationFrame()
			}
			extra := ui.Column(c).FillWidth().Gap(10).Opacity(clamp01(v))
			extra.Translate(0, (1-v)*12)
			extra.Scale(0.994+0.006*clamp01(v), 0.994+0.006*clamp01(v))
			extra.Children(func() {
				if len(res.Definitions) > 0 {
					hairline(c, tk)
					text(c, "英文释义", design.SizeMicro, 600, tk.Faint).LetterSpacing(0.5)
					for i, d := range res.Definitions {
						if i >= 6 {
							break
						}
						ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
							text(c, itoa(i+1), design.SizeCaption, 600, tk.Faint)
							ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
								if d.POS != "" {
									ui.Row(c).Children(func() {
										chip(c, tk, d.POS, nil, tk.Muted, tk.Well)
									})
								}
								text(c, d.Text, design.SizeCallout, 400, tk.Text).LineHeight(1.45)
							})
						})
					}
				} else if res.ChineseQuery {
					text(c, "还没有这个词的英文释义。", design.SizeCaption, 400, tk.Muted)
				}

				if len(res.Examples) > 0 {
					hairline(c, tk)
					text(c, "例句", design.SizeMicro, 600, tk.Faint).LetterSpacing(0.5)
					for i, pair := range res.Examples {
						ex := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(4)
						ex = skBox(ex, tk, 10, skSeed("find-ex:"+res.Word+":"+itoa(i))+3.4)
						ex.Children(func() {
							a.englishLine(c, tk, pair.EN, design.SizeCallout, 400, tk.Text,
								"find-web:"+res.Word+":"+itoa(i))
							if pair.ZH != "" {
								text(c, pair.ZH, design.SizeCaption, 400, tk.Muted)
							}
						})
					}
				}
			})
		}

		if res.Sentence || translationHero {
			text(c, "有道词典 · 机器翻译", design.SizeMicro, 400, tk.Faint)
		} else {
			text(c, "有道词典 · WordNet", design.SizeMicro, 400, tk.Faint)
		}
	})
}

// findVoiceButtons are the two recorded pronunciations beside a word: 美
// for American, 英 for British. Each fetches Youdao's dictvoice clip once
// and caches it, so the second listen is immediate.
func (a *App) findVoiceButtons(c *ui.Context, tk design.Palette, word string) {
	for _, v := range []struct {
		label string
		us    bool
		tip   string
	}{{"美", true, "美式发音"}, {"英", false, "英式发音"}} {
		b := ui.ButtonBase(c).Key("voice" + v.label + ":" + word).Height(26).PaddingX(9).
			Radius(13).Row().AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer).Shrink(0)
		bg := tk.Well
		if b.Hovered() {
			bg = hoverWash(tk)
		}
		b.Background(b.AnimateColor("bg", bg, design.Cross))
		if tk.Sketch {
			b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.14))
			skOutline(b, 12, withAlpha(tk.Ink, 0.46), 1.35, skSeed("voice:"+v.label+":"+word)+1.7)
		}
		b.Label("查词发音 " + v.tip)
		smallTip(c, tk, b, v.tip)
		pressPose(b)
		b.Children(func() {
			ui.Icon(c, lucide.Volume2()).FontSize(11).TextColor(tk.Muted)
			text(c, v.label, design.SizeMicro, 600, tk.Muted)
		})
		if b.Clicked() {
			a.Voice.PlayURL(dictionary.VoiceURL(word, v.us))
		}
	}
}

// findCopyButton puts a translation on the clipboard and says so for a
// moment, so a line read here can be carried straight into another app.
//
// The copy control is an icon button with its word beside it: the icon is
// what the eye finds, the word confirms what it did, and it is drawn in the
// same hand as every other quiet control in every theme. Its two states —
// 复制 and 已复制 — cross-fade through a spring, so the change reads as a
// small acknowledgement rather than a swapped label.
func (a *App) findCopyButton(c *ui.Context, tk design.Palette, value string) {
	a.copyButton(c, tk, value, false)
}

// findCopyIcon is the compact copy control for a match row: the same two
// states and the same spring, without the word beside the icon.
func (a *App) findCopyIcon(c *ui.Context, tk design.Palette, value string) {
	a.copyButton(c, tk, value, true)
}

func (a *App) copyButton(c *ui.Context, tk design.Palette, value string, compact bool) {
	if strings.TrimSpace(value) == "" {
		return
	}
	k, active := a.copyProgress(c, value)
	raw := k
	k = clamp01(k)
	baseBg, baseFg := tk.Well, tk.Muted
	if compact {
		baseBg = ui.Transparent
	}
	b := ui.ButtonBase(c).Key("findcopy:" + value).Height(28).Radius(14).
		Row().AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Cursor(ui.CursorPointer)
	b.Label("复制")
	if compact {
		b.Width(28).PaddingX(0)
	} else {
		b.Width(72).PaddingX(0)
	}
	hot := b.Hovered() || b.Pressed()
	if hot && k < 0.5 {
		baseBg = hoverWash(tk)
		if compact {
			baseBg = withAlpha(tk.Ink, 0.06)
		}
	}
	fg := mixColor(baseFg, tk.Success, k)
	bg := mixColor(baseBg, tk.SuccessTint, k)
	b.Background(bg)
	if tk.Sketch {
		line := mixColor(withAlpha(tk.Ink, 0.55), withAlpha(tk.Success, 0.8), k)
		b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.14))
		seed := skSeed("find-copy:" + value)
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			skStrokeOutline(p, r, 13, line, 1.4, seed+2.2)
		})
	}
	pressPose(b)
	b.Children(func() {
		stage := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		stage.Children(func() {
			// The outgoing state: 复制, fading down and shrinking away.
			if !active || k < 0.999 {
				out := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
					AlignItems(ui.Center).Justify(ui.Center).Gap(5).
					Opacity(clamp01(1-k)).Scale(1-0.14*k, 1-0.14*k)
				out.Children(func() {
					if compact {
						ui.Icon(c, lucide.Copy()).FontSize(12).TextColor(fg)
					} else {
						ui.Icon(c, lucide.Copy()).FontSize(12).TextColor(fg)
						text(c, "复制", design.SizeMicro, 600, fg)
					}
				})
			}
			// The incoming state: 已复制, popping up on the spring.
			if active {
				in := ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
					AlignItems(ui.Center).Justify(ui.Center).Gap(5).
					Opacity(k).Scale(0.72+0.28*raw, 0.72+0.28*raw)
				in.Children(func() {
					if compact {
						ui.Icon(c, lucide.Check()).FontSize(12).TextColor(fg)
					} else {
						ui.Icon(c, lucide.Check()).FontSize(12).TextColor(fg)
						text(c, "已复制", design.SizeMicro, 600, fg)
					}
				})
			}
		})
	})
	if b.Clicked() {
		c.WriteClipboard(value)
		now := time.Now()
		if a.findCopied == nil {
			a.findCopied = map[string]time.Time{}
		}
		a.findCopied[value] = now
		a.findCopiedAt = now
		c.Invalidate()
		c.After(1400 * time.Millisecond)
	}
}

// copyProgress is how far a copy control has turned into 已复制: 0 while it
// is 复制, springing to 1 on a click, holding, and easing back after a
// moment. active says whether its second state is drawn at all.
func (a *App) copyProgress(c *ui.Context, value string) (k float32, active bool) {
	copiedAt := a.findCopied[value]
	if copiedAt.IsZero() {
		return 0, false
	}
	const hold = 1400 * time.Millisecond
	elapsed := time.Since(copiedAt)
	if elapsed < hold {
		k = design.SpringIn(copiedAt, 0.34, 0.78)
		if !design.SettledSpring(copiedAt, 0.34, 0.78) {
			c.AnimationFrame()
		}
		return k, true
	}
	backAt := copiedAt.Add(hold)
	back := design.SpringIn(backAt, 0.34, 0.78)
	if !design.SettledSpring(backAt, 0.34, 0.78) {
		c.AnimationFrame()
	}
	if back >= 0.999 {
		return 0, false
	}
	return 1 - back, true
}

// mixColor blends two colors in sRGB as t goes from 0 (a) to 1 (b).
func mixColor(a, b ui.Color, t float32) ui.Color {
	t = clamp01(t)
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	mix := func(x, y uint8) uint8 {
		return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5)
	}
	return ui.Color{
		R: mix(a.R, b.R),
		G: mix(a.G, b.G),
		B: mix(a.B, b.B),
		A: mix(a.A, b.A),
	}
}

// findEmpty is the page before a query: what the field is for, and a few
// examples that can be tapped to try it.
func (a *App) findEmpty(c *ui.Context, tk design.Palette) {
	ui.Column(c).FillWidth().PaddingY(26).AlignItems(ui.Center).Gap(10).Children(func() {
		if tk.Sketch {
			// A little open book with a pencil resting beside it.
			ui.Row(c).AlignItems(ui.Center).Gap(4).PaddingBottom(2).Children(func() {
				ui.Image(c, sketchBook).Size(62, 51).TextColor(tk.Muted).Opacity(0.8).Rotate(-4).IgnoreInput(true)
				ui.Image(c, sketchPencil).Size(66, 25).TextColor(tk.Accent).Opacity(0.8).Rotate(4).IgnoreInput(true)
			})
		} else {
			ui.Box(c).Size(44, 44).Radius(14).Center().Background(tk.Well).Children(func() {
				ui.Icon(c, lucide.Search()).FontSize(20).TextColor(tk.Faint)
			})
		}
		text(c, "查词，也可以翻译", design.SizeBody, 650, tk.Text)
		text(c, "英文单词、中文词语、整句或整段，输入后直接得到释义与翻译。",
			design.SizeCaption, 400, tk.Muted).TextAlign(ui.Center).MaxLines(2)
		ui.Row(c).Gap(6).Wrap().Justify(ui.Center).Children(func() {
			for _, ex := range []string{"fragile", "脆弱", "Hello, how are you?"} {
				b := ui.ButtonBase(c).Key("findex:" + ex).Height(26).PaddingX(10).Radius(13).
					Center().Cursor(ui.CursorPointer)
				b.Background(b.AnimateColor("bg", pick(tk.Well, hoverWash(tk), b.Hovered()), design.Cross))
				b.Label("试试 " + ex)
				b.Children(func() {
					text(c, ex, design.SizeMicro, 500, tk.Muted)
				})
				if b.Clicked() {
					a.findQuery = ex
					a.findKey = "\x00"
					a.findFocus = true
					a.findTypedAt = time.Now()
				}
			}
		})
	})
}

// findDetail is the whole entry: spelling, sound, part of speech, every
// sense, the sentence it lives in, and whether the learner already owns it.
func (a *App) findDetail(c *ui.Context, tk design.Palette, w domain.Word) {
	k := design.SpringIn(a.findResultAt, 0.34, 0.86)
	if !design.SettledSpring(a.findResultAt, 0.34, 0.86) {
		c.AnimationFrame()
	}
	col := ui.Column(c).FillWidth().Gap(10)
	col.Opacity(clamp01(k)).Translate(0, (1-k)*12)
	col.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				// The spelling is the answer, so it is never cut short: a long
				// word or a phrase wraps onto as many lines as it needs.
				text(c, w.EN, design.SizeTitle, 700, tk.Text).LineHeight(1.2)
				ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
					if w.IPA != "" {
						text(c, w.IPA, design.SizeCaption, 400, tk.Faint)
					}
					a.findVoiceButtons(c, tk, w.EN)
				})
			})
			if strings.TrimSpace(w.EN) != "" {
				val := w.EN
				if strings.TrimSpace(w.ZH) != "" {
					val += "\n" + w.ZH
				}
				a.findCopyButton(c, tk, val)
			}
		})

		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			if w.POS != "" {
				chip(c, tk, w.POS, nil, tk.Muted, tk.Well)
			}
			q := strings.TrimSpace(a.findQuery)
			if q != "" && !strings.EqualFold(q, w.EN) && !hasHanRunes(q) {
				chip(c, tk, "你查的是 "+q, nil, tk.Faint, tk.Well)
			}
			a.findState(c, tk, w)
		})

		// Every sense the entry holds, not the one-line gloss a verdict
		// needs: this is the page a reader comes to in order to understand.
		text(c, w.ZH, design.SizeBody, 500, tk.Text).LineHeight(1.55)

		if w.Example != "" {
			ex := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(4)
			ex = skBox(ex, tk, 10, skSeed("find-box:"+w.EN)+4.8)
			ex.Children(func() {
				a.englishLine(c, tk, w.Example, design.SizeCallout, 400, tk.Text,
					"find:"+w.EN)
				if w.ExampleZH != "" {
					text(c, w.ExampleZH, design.SizeCaption, 400, tk.Muted)
				}
			})
		}
		// Grammar follows every lookup while the reader has it switched on:
		// a single word gets its forms and usage rule, a phrase its structure.
		a.findGrammarLine(c, tk, w.EN, w.POS)
	})
}

// findState is the quiet line about the learner's own record of the word.
func (a *App) findState(c *ui.Context, tk design.Palette, w domain.Word) {
	cw := a.Prog.Card(w.EN)
	if cw.State == domain.StateNew {
		chip(c, tk, "还没学过", nil, tk.Faint, tk.Well)
		return
	}
	now := time.Now()
	stage := cw.Stage(now)
	chip(c, tk, domain.StageNames[stage], nil, tk.Muted, tk.Well)
	if over, _ := cw.Overdue(now); over {
		text(c, "到期", design.SizeMicro, 500, tk.Warm)
	} else if cw.Due > 0 {
		text(c, time.Unix(cw.Due, 0).Format("1月2日")+" 再复习",
			design.SizeMicro, 400, tk.Faint)
	}
}

// findRow is one of the other matches: the spelling and the first meaning,
// which is enough to tell two candidates apart.
func (a *App) findRow(c *ui.Context, tk design.Palette, w domain.Word, slot, i int) {
	row := tap(c).FillWidth().Padding(8, 10).Radius(10).Row().AlignItems(ui.Center).
		Gap(10)
	stagger(row, a.findRun, slot)
	hx := float32(0)
	if row.Hovered() {
		row.Background(row.AnimateColor("bg", tk.Well, design.Cross))
		hx = 3
	}
	row.Translate(row.AnimateTo("hx", hx, design.Spring), 0)
	row.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
			text(c, w.EN, design.SizeBody, 600, tk.Text).MaxLines(2).Ellipsis("…")
			text(c, w.Gloss(), design.SizeCaption, 400, tk.Muted).MaxLines(2).
				Ellipsis("…")
		})
		if w.POS != "" {
			text(c, w.POS, design.SizeMicro, 400, tk.Faint)
		}
		if compact := w.EN; strings.TrimSpace(compact) != "" {
			val := w.EN
			if strings.TrimSpace(w.ZH) != "" {
				val += "\n" + w.ZH
			}
			a.findCopyIcon(c, tk, val)
		}
	})
	if row.Clicked() {
		a.findSel = i
		a.findScroll = ui.ScrollState{}
	}
}

// grammarTone is the colour a grammar role is written in, matching the
// palette of the active theme. The tints carry the group in the background
// of a token or phrase; the ink is the same colour, strong enough to read.
func grammarTone(tk design.Palette, group string) (fg, bg ui.Color) {
	switch group {
	case domain.GramSubject:
		return tk.Accent, withAlpha(tk.Accent, 0.15)
	case domain.GramVerb:
		return tk.Warm, tk.WarmTint
	case domain.GramObject:
		return tk.Success, tk.SuccessTint
	case domain.GramComplement:
		c := mixColor(tk.Accent, tk.Error, 0.42)
		return c, withAlpha(c, 0.14)
	case domain.GramAdverbial:
		c := mixColor(tk.Success, tk.Accent, 0.52)
		return c, withAlpha(c, 0.14)
	case domain.GramModifier:
		return tk.Muted, withAlpha(tk.Muted, 0.13)
	default:
		return tk.Faint, withAlpha(tk.Faint, 0.14)
	}
}

// findGrammar shows the grammatical reading of a lookup: the sentence kind,
// its phrase pattern, a short rule to remember, its phrases by role, and the
// same line word by word. A single word gets its word-level card instead
// (forms and usage). It runs offline on the line itself, so it follows every
// lookup while the setting is on.
func (a *App) findGrammar(c *ui.Context, tk design.Palette, res *dictionary.Result,
	translated string, sameAsWord bool) {
	if res == nil || !a.Prog.Settings.GrammarOn() {
		return
	}
	translated = strings.TrimSpace(translated)
	posHint := ""
	for _, d := range res.Definitions {
		if strings.TrimSpace(d.POS) != "" {
			posHint = d.POS
			break
		}
	}
	line := ""
	switch {
	case res.ChineseQuery:
		if translated != "" && !sameAsWord && res.TranslatedTo == "en" && !hasHanRunes(translated) {
			line = translated
		} else if w := strings.TrimSpace(res.Word); w != "" && !hasHanRunes(w) {
			line = w
		}
	case res.Sentence:
		if q := strings.TrimSpace(res.Query); q != "" && !hasHanRunes(q) {
			line = q
		} else if translated != "" && !hasHanRunes(translated) && res.TranslatedTo == "en" {
			line = translated
		}
	default:
		if w := strings.TrimSpace(res.Word); w != "" && !hasHanRunes(w) {
			line = w
		} else if q := strings.TrimSpace(res.Query); q != "" && !hasHanRunes(q) {
			line = q
		}
	}
	a.findGrammarLine(c, tk, line, posHint)
}

// findGrammarLine picks the sentence reader for a line and the word reader
// for a single word. It never leaves a lookup without its card while grammar
// is on, as long as there is English text to read.
func (a *App) findGrammarLine(c *ui.Context, tk design.Palette, line, posHint string) {
	if !a.Prog.Settings.GrammarOn() {
		return
	}
	line = strings.TrimSpace(line)
	if line == "" || hasHanRunes(line) {
		return
	}
	trimmed := strings.TrimFunc(line, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' && r != '-'
	})
	if trimmed == "" {
		return
	}
	if len(strings.Fields(trimmed)) <= 1 {
		w := strings.Trim(trimmed, "'’-")
		if w != "" {
			if wg, ok := domain.AnalyzeWord(w, posHint); ok {
				a.findWordGrammarCard(c, tk, wg)
			}
		}
		return
	}
	g, ok := domain.AnalyzeEnglish(line)
	if !ok || len(g.Parts) == 0 {
		if wg, ok2 := domain.AnalyzeWord(trimmed, posHint); ok2 {
			a.findWordGrammarCard(c, tk, wg)
		}
		return
	}
	a.findGrammarCard(c, tk, g)
}

// findGrammarCard draws the sentence skeleton: kind and pattern, the rule to
// remember, the phrases by role, and each word with its part in the clause.
func (a *App) findGrammarCard(c *ui.Context, tk design.Palette, g domain.GrammarAnalysis) {
	box := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(8)
	box = skBox(box, tk, 10, skSeed("grammar:"+g.Pattern)+5.2)
	box.Children(func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.Sparkles()).FontSize(11).TextColor(tk.Faint)
			text(c, "语法分析", design.SizeMicro, 600, tk.Faint).LetterSpacing(0.5)
			kind := ui.Row(c).Height(20).PaddingX(8).Radius(10).AlignItems(ui.Center).
				Background(withAlpha(tk.Accent, 0.15)).Shrink(0)
			if tk.Sketch {
				skOutline(kind, 9, withAlpha(tk.Accent, 0.5), 1.0, skSeed(g.Kind)+3.7)
			}
			kind.Children(func() {
				text(c, g.Kind, design.SizeMicro, 650, tk.Accent).SingleLine().NoWrap()
			})
		})
		if g.Pattern != "" {
			text(c, g.Pattern, design.SizeCaption, 650, tk.Text).LineHeight(1.4)
		}
		if g.Rule != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(5).Children(func() {
				ui.Icon(c, lucide.Lightbulb()).FontSize(11).TextColor(tk.Warm)
				text(c, g.Rule, design.SizeMicro, 450, tk.Muted).LineHeight(1.45).Grow(1).Basis(0)
			})
		}

		// The line broken into its phrases, each named by the role it plays.
		text(c, "句子成分", 10, 600, tk.Faint).LetterSpacing(0.4)
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, part := range g.Parts {
				fg, bg := grammarTone(tk, part.Group)
				cell := ui.Column(c).Padding(7, 5).Radius(8).Background(bg).Gap(1).
					MaxWidth(300)
				if tk.Sketch {
					skOutline(cell, 7, withAlpha(fg, 0.42), 1.05,
						skSeed(part.Label+":"+part.Text)+1.2)
				}
				cell.Children(func() {
					text(c, part.Label, 10, 650, fg)
					text(c, part.Text, design.SizeCaption, 500, tk.Text)
				})
			}
		})

		// The same line word by word: the role sits under its word so the
		// line can be read straight through and still parsed at a glance.
		text(c, "逐词词性", 10, 600, tk.Faint).LetterSpacing(0.4)
		ui.Row(c).FillWidth().Wrap().Gap(5).Children(func() {
			for _, tok := range g.Tokens {
				fg, bg := grammarTone(tk, tok.Group)
				cell := ui.Column(c).Padding(6, 4).Radius(7).Background(bg).Gap(0).
					AlignItems(ui.Center)
				if tk.Sketch {
					skOutline(cell, 6, withAlpha(fg, 0.36), 0.95,
						skSeed(tok.Text+":"+tok.Role)+2.4)
				}
				cell.Children(func() {
					text(c, tok.Text, design.SizeCaption, 600, tk.Text)
					text(c, tok.Role, 10, 650, fg).SingleLine().NoWrap()
				})
				if tok.Note != "" {
					smallTip(c, tk, cell, tok.Text+" · "+tok.Role+" · "+tok.Note)
				}
			}
		})
	})
}

// findWordGrammarCard draws the word-level card: part of speech, inflected
// forms and the usage rule for that part of speech.
func (a *App) findWordGrammarCard(c *ui.Context, tk design.Palette, wg domain.WordGrammar) {
	box := ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(tk.Well).Gap(8)
	box = skBox(box, tk, 10, skSeed("wordgrammar:"+wg.Word)+5.6)
	box.Children(func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, lucide.SpellCheck()).FontSize(11).TextColor(tk.Faint)
			text(c, "语法分析", design.SizeMicro, 600, tk.Faint).LetterSpacing(0.5)
			badge := ui.Row(c).Height(20).PaddingX(8).Radius(10).AlignItems(ui.Center).
				Background(withAlpha(tk.Accent, 0.15)).Shrink(0)
			if tk.Sketch {
				skOutline(badge, 9, withAlpha(tk.Accent, 0.5), 1.0, skSeed(wg.Word)+1.3)
			}
			badge.Children(func() {
				text(c, wg.POSName, design.SizeMicro, 650, tk.Accent).SingleLine().NoWrap()
			})
			if wg.Base != "" && wg.Base != wg.Word {
				text(c, "原形 "+wg.Base, design.SizeMicro, 500, tk.Muted)
			}
		})
		if len(wg.Forms) > 0 {
			text(c, "词形变化", 10, 600, tk.Faint).LetterSpacing(0.4)
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, f := range wg.Forms {
					cell := ui.Row(c).Height(24).PaddingX(8).Radius(8).AlignItems(ui.Center).
						Gap(5).Background(tk.Surface).Shrink(0)
					if tk.Sketch {
						skOutline(cell, 7, withAlpha(tk.Ink, 0.3), 1.0,
							skSeed(f.Name+f.Text)+1.6)
					}
					cell.Children(func() {
						text(c, f.Name, 10, 500, tk.Faint)
						text(c, f.Text, design.SizeCaption, 600, tk.Text).SingleLine().NoWrap()
					})
				}
			})
		}
		if wg.Tip != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(5).Children(func() {
				ui.Icon(c, lucide.Lightbulb()).FontSize(11).TextColor(tk.Warm)
				text(c, wg.Tip, design.SizeMicro, 450, tk.Muted).LineHeight(1.45).Grow(1).Basis(0)
			})
		}
	})
}

// findLineWords lists the words of a looked-up line that the shelf already
// knows, so a sentence read at a glance can also be read word by word. It is
// a reading aid, not a set of results: nothing here is a target.
func (a *App) findLineWords(c *ui.Context, tk design.Palette) {
	hairline(c, tk)
	text(c, "逐词", design.SizeMicro, 600, tk.Faint).LetterSpacing(0.5)
	ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
		for _, w := range a.findWords {
			gloss := firstGloss(w.ZH)
			if gloss == "" {
				continue
			}
			chip(c, tk, w.EN+"  "+gloss, nil, tk.Muted, tk.Well)
		}
	})
}

// sentenceMeanings reads a line against the shelf, longest phrase first, so
// "look forward to" comes back as one meaning rather than as three words that
// happen to stand next to each other.
func sentenceMeanings(line string) []domain.Word {
	fields := strings.Fields(line)
	out := make([]domain.Word, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for i := 0; i < len(fields) && len(out) < 12; {
		if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok && n > 0 {
			if !seen[hit.Word.EN] && hit.Word.ZH != "" {
				seen[hit.Word.EN] = true
				out = append(out, hit.Word)
			}
			i += n
			continue
		}
		if hit, ok := domain.Resolve(fields[i]); ok && hit.Word.ZH != "" && !seen[hit.Word.EN] {
			seen[hit.Word.EN] = true
			out = append(out, hit.Word)
		}
		i++
	}
	return out
}

// firstGloss is the leading sense of a meaning, short enough for a chip. Two
// things a dictionary writes around a sense are dropped: the part of speech
// in front of it ("名词 n. 鸟"), and the parenthetical it keeps for usage
// notes — neither is the meaning.
func firstGloss(zh string) string {
	part := zh
	if r := []rune(part); len(r) > 2 {
		for i := 1; i < len(r)-1 && i <= 10; i++ {
			if r[i] == '.' && r[i+1] == ' ' {
				part = string(r[i+2:])
				break
			}
		}
	}
	if i := strings.IndexAny(part, "（("); i > 0 {
		part = part[:i]
	}
	if i := strings.IndexAny(part, "；;，,"); i > 0 {
		part = part[:i]
	}
	part = strings.TrimSpace(part)
	if r := []rune(part); len(r) > 10 {
		part = string(r[:10]) + "…"
	}
	return part
}

// hasHanRunes reports whether a string holds Chinese, which tells the detail
// whether the query was a spelling or a meaning.
func hasHanRunes(s string) bool {
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			return true
		}
	}
	return false
}

// DebugFind opens the lookup window on a query, for the screenshot harness.
func (a *App) DebugFind(q string) {
	a.openFind()
	a.findQuery = q
	a.findKey = "\x00"
	a.findFocus = false
	a.findTypedAt = time.Now().Add(-time.Second)
	a.findPulseAt = time.Time{}
}

// clamp01 keeps an overshooting spring inside the range opacity accepts.
func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
