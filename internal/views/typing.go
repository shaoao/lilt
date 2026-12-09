package views

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/sfx"
)

// 打字 is the third app in the window: a keyboard room rather than a lesson.
// It takes the words the learner already owns — the lesson in front of them,
// the book they chose, or the queue that is due — and asks for them at typing
// speed. Nothing here grades memory: the typing record is kept apart from
// FSRS, because fast hands and a good memory are two different skills, and a
// typing round should never quietly rewrite what the scheduler believes.
//
// The shape is the same as the other two apps: a shelf, a round, and a result.
// The shelf is where the choices are, the round is a single line of focused
// work, and the result is the one place that shows what the hands just did.

// typingModeNames are the stored names of the three modes, in order.
var typingModeNames = []string{"word", "sentence", "dictation"}

// typingModeTitles are what the shelf calls them.
var typingModeTitles = []string{"单词", "句子", "听写"}

// typingModeNotes are the one line under each mode.
var typingModeNotes = []string{
	"看中文，敲出英文",
	"照着句子打，练节奏",
	"听一句，再写下来",
}

// typingModeIcons gives each mode its mark.
var typingModeIcons = []*ui.SVG{
	lucide.Keyboard(),
	lucide.TextCursorInput(),
	lucide.Headphones(),
}

// typingSourceNames are the stored names of the three word sources.
var typingSourceNames = []string{"lesson", "book", "due"}

// typingSourceTitles are what the chips say.
var typingSourceTitles = []string{"本课", "当前词书", "到期复习"}

// typingCounts are the lengths a round offers.
var typingCounts = []int{10, 20, 30}

// typingItem is one prompt of a round. The answer is what must end up in the
// field; the prompt is what the learner is given; Say is what the voice reads
// in dictation or when a speaker is tapped.
type typingItem struct {
	Word   string
	Answer string
	Prompt string
	Sub    string
	Say    string
}

// typingPage draws whichever of the app's three pages is showing.
func (a *App) typingPage(c *ui.Context, tk design.Palette) {
	page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key("type·" + itoa(a.typingView))
	design.PageIn(c, page, 1, a.typingView)
	page.Children(func() {
		switch a.typingView {
		case 1:
			a.typingRound(c, tk)
		case 2:
			a.typingResult(c, tk)
		default:
			a.typingShelf(c, tk)
		}
	})
}

// typingShelf is the front page: choose a mode and a source, see how the hands
// have been doing, and start.
func (a *App) typingShelf(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.typingScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(860).PaddingX(28).PaddingTop(24).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "打字", design.SizeTitle, 700, tk.Text)
				text(c, "把认识的词，用键盘写出来。", design.SizeCallout, 400, tk.Muted)
			})

			a.typingHero(c, tk)
			a.typingModeRow(c, tk)
			a.typingChoices(c, tk)
			a.typingStatsRow(c, tk)
			a.typingRecent(c, tk)
		})
	})
}

// typingHero is the one card that starts a round: what the next sitting will
// be, and the button that begins it. A learner should not have to read the
// page to know what pressing it does.
func (a *App) typingHero(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(22).Row().AlignItems(ui.Center).Gap(18)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Box(c).Size(52, 52).Radius(14).Center().Background(tk.Accent).Shrink(0).
			Children(func() {
				ui.Icon(c, lucide.Keyboard()).FontSize(25).TextColor(tk.AccentText)
			})
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			text(c, "下一组", design.SizeMicro, 600, tk.Faint)
			text(c, a.typingPlanLine(), design.SizeHeadline, 700, tk.Text).
				MaxLines(2).Ellipsis("…")
			note := "不计入记忆评分，只记录手速与正确率"
			if best := a.Prog.TypingBestWPM(); best > 0 {
				note = "最佳 " + itoa(int(math.Round(best))) + " WPM · " + note
			}
			text(c, note, design.SizeCaption, 400, tk.Muted)
		})
		btn, clicked := primary(c, tk, "开始一组", true)
		btn.Height(46).PaddingX(22).Shrink(0)
		if clicked {
			a.typingStart()
		}
	})
}

// typingPlanLine says what pressing 开始 will actually use.
func (a *App) typingPlanLine() string {
	source := typingSourceTitles[a.typingSource]
	if a.typingSource == 0 {
		if l, ok := a.typingLesson(); ok {
			source = l.Title
		}
	} else if a.typingSource == 1 {
		if d, ok := domain.DictByID(a.typingBook()); ok {
			source = d.Title
		}
	} else {
		source = "到期复习 · " + itoa(a.Prog.DueCount(time.Now())) + " 个词"
	}
	return itoa(a.typingCount) + " 个 · " + typingModeTitles[a.typingMode] + " · " + source
}

// typingModeRow is three cards: the modes are different enough to deserve
// their own shape, and the chosen one is a filled card rather than a radio.
func (a *App) typingModeRow(c *ui.Context, tk design.Palette) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
		for i := range typingModeTitles {
			a.typingModeCard(c, tk, i)
		}
	})
}

func (a *App) typingModeCard(c *ui.Context, tk design.Palette, mode int) {
	on := a.typingMode == mode
	btn := ui.ButtonBase(c).Key("type-mode:" + itoa(mode)).Grow(1).Basis(0).
		Padding(16).Radius(design.RadiusCard).Column().AlignItems(ui.Start).Gap(7).
		Cursor(ui.CursorPointer)
	bg := tk.Surface
	fg := tk.Text
	note := tk.Muted
	if on {
		bg = withAlpha(tk.Accent, 0.14)
		fg = tk.Text
		note = tk.Muted
	}
	if btn.Hovered() && !on {
		bg = tk.Well
	}
	btn.Background(btn.AnimateColor("bg", bg, design.Cross))
	pressPose(btn)
	btn.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(32, 32).Radius(9).Center().Shrink(0).
				Background(pickColor(on, tk.Accent, tk.Well)).Children(func() {
				ui.Icon(c, typingModeIcons[mode]).FontSize(16).
					TextColor(pickColor(on, tk.AccentText, tk.Muted))
			})
			ui.Spacer(c).Grow(1)
			if on {
				ui.Box(c).Size(18, 18).Radius(9).Center().Background(tk.Accent).Children(func() {
					ui.Icon(c, lucide.Check()).FontSize(11).TextColor(tk.AccentText)
				})
			}
		})
		text(c, typingModeTitles[mode], design.SizeBody, 650, fg)
		text(c, typingModeNotes[mode], design.SizeCaption, 400, note)
	})
	if btn.Clicked() && !on {
		a.typingMode = mode
		a.Prog.Settings.TypingMode = mode
		a.save()
	}
}

// typingChoices is the source and the length, the two things that decide what
// a round is made of.
func (a *App) typingChoices(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(16).Gap(12)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "词从哪里来", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			for i := range typingSourceTitles {
				on := a.typingSource == i
				b, clicked := tagButton(c, tk, "type-src:"+itoa(i), typingSourceTitles[i], nil)
				if on {
					b.Background(withAlpha(tk.Accent, 0.12))
				}
				if clicked {
					a.typingSource = i
					a.Prog.Settings.TypingSource = i
					a.save()
				}
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "一组多长", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			for _, n := range typingCounts {
				on := a.typingCount == n
				b, clicked := tagButton(c, tk, "type-n:"+itoa(n), itoa(n)+" 个", nil)
				if on {
					b.Background(withAlpha(tk.Accent, 0.12))
				}
				if clicked {
					a.typingCount = n
					a.Prog.Settings.TypingCount = n
					a.save()
				}
			}
		})
		text(c, a.typingSourceNote(), design.SizeMicro, 400, tk.Faint)
	})
}

// typingSourceNote explains the source in one quiet line, including what
// happens when it is empty.
func (a *App) typingSourceNote() string {
	switch a.typingSource {
	case 1:
		if d, ok := domain.DictByID(a.typingBook()); ok {
			return "从「" + d.Title + "」里抽词，不按课的进度。"
		}
		return "从当前词书里抽词。"
	case 2:
		n := a.Prog.DueCount(time.Now())
		if n == 0 {
			return "今天没有到期词，开始时会改用已学词。"
		}
		return "用今天到期的 " + itoa(n) + " 个词热身；打字不会改变它们的复习间隔。"
	default:
		if l, ok := a.typingLesson(); ok {
			return "用「" + l.Title + "」这一课的 " + itoa(len(l.Words)) + " 个词。"
		}
		return "用当前这一课的词。"
	}
}

// typingStatsRow is the record at a glance: best, accuracy, characters, and a
// small trend of the last rounds.
func (a *App) typingStatsRow(c *ui.Context, tk design.Palette) {
	runs := a.Prog.TypingRuns()
	box := card(c, tk).FillWidth().Padding(18).Gap(14)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(18).Children(func() {
			ui.Row(c).Grow(1).Basis(0).Gap(22).Children(func() {
				a.typingStat(c, tk, "最佳", itoa(int(math.Round(a.Prog.TypingBestWPM()))), "WPM")
				a.typingStat(c, tk, "平均正确", itoa(int(math.Round(a.Prog.TypingAverageAccuracy()))), "%")
				a.typingStat(c, tk, "累计字符", itoa(a.typingTotalChars()), "")
				a.typingStat(c, tk, "今日字符", itoa(a.typingTodayChars()), "")
			})
			a.typingSpark(c, tk, runs)
		})
		if len(runs) == 0 {
			text(c, "第一次打字会从这里开始留下记录。", design.SizeCaption, 400, tk.Faint)
		}
	})
}

func (a *App) typingStat(c *ui.Context, tk design.Palette, label, value, unit string) {
	ui.Column(c).Gap(1).Children(func() {
		text(c, label, design.SizeMicro, 500, tk.Faint)
		ui.Row(c).AlignItems(ui.End).Gap(3).Children(func() {
			text(c, value, design.SizeHeadline, 700, tk.Text)
			if unit != "" {
				text(c, unit, design.SizeMicro, 500, tk.Faint)
			}
		})
	})
}

// typingSpark is a tiny bar trend of the last fourteen rounds. It is a shape,
// not a chart: no axes, just whether the hand has been getting faster.
func (a *App) typingSpark(c *ui.Context, tk design.Palette, runs []domain.TypingRun) {
	start := max(0, len(runs)-14)
	recent := runs[start:]
	if len(recent) == 0 {
		return
	}
	top := 0.0
	for _, r := range recent {
		if r.WPM > top {
			top = r.WPM
		}
	}
	if top <= 0 {
		top = 1
	}
	ui.Row(c).Shrink(0).Height(54).AlignItems(ui.End).Gap(3).Children(func() {
		for i, r := range recent {
			h := float32(6 + 40*(r.WPM/top))
			col := tk.Accent
			if i < len(recent)-1 {
				col = withAlpha(col, 0.42)
			}
			ui.Box(c).Width(5).Height(h).Radius(2.5).Background(col)
		}
	})
}

// typingRecent lists the last few rounds, enough to remember the last sitting.
func (a *App) typingRecent(c *ui.Context, tk design.Palette) {
	runs := a.Prog.TypingRuns()
	if len(runs) == 0 {
		return
	}
	box := card(c, tk).FillWidth().Padding(8).Gap(0)
	design.RiseIn(c, box)
	box.Children(func() {
		text(c, "最近", design.SizeMicro, 600, tk.Faint).Padding(8, 10, 4, 10)
		start := max(0, len(runs)-5)
		recent := runs[start:]
		for i := len(recent) - 1; i >= 0; i-- {
			r := recent[i]
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).
				Padding(8, 10).Children(func() {
				text(c, typingModeTitle(r.Mode), design.SizeCaption, 600, tk.Text).Width(40)
				text(c, itoa(r.Items)+" 个 · "+itoa(r.Chars)+" 字符",
					design.SizeCaption, 400, tk.Muted)
				ui.Spacer(c).Grow(1)
				text(c, time.Unix(r.At, 0).Format("01-02 15:04"),
					design.SizeMicro, 400, tk.Faint)
				chip(c, tk, itoa(int(math.Round(r.WPM)))+" WPM", nil, tk.Accent, withAlpha(tk.Accent, 0.12))
				chip(c, tk, itoa(int(math.Round(r.Accuracy)))+"%", nil, tk.Muted, tk.Well)
			})
		}
		ui.Box(c).Height(4)
	})
}

// typingRound is the working page: one prompt, one field, and the numbers
// that tell the hand how it is doing while it works.
func (a *App) typingRound(c *ui.Context, tk design.Palette) {
	now := time.Now()
	if !a.typingAdvanceAt.IsZero() {
		if now.Before(a.typingAdvanceAt) {
			c.After(time.Until(a.typingAdvanceAt))
		} else {
			a.typingAdvance(c)
			if a.typingView != 1 {
				return
			}
		}
	}
	if a.typingIdx >= len(a.typingQueue) {
		a.typingFinish()
		return
	}
	item := a.typingQueue[a.typingIdx]
	total := len(a.typingQueue)

	ui.Column(c).Grow(1).Basis(0).MinHeight(0).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).MaxWidth(760).FillWidth().
			PaddingX(28).PaddingTop(12).PaddingBottom(24).Gap(16).Children(func() {

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				if b, clicked := tagButton(c, tk, "type-exit", "结束", nil); clicked {
					a.typingFinish()
					return
				} else {
					_ = b
				}
				ui.Spacer(c).Grow(1)
				text(c, itoa(a.typingIdx+1)+" / "+itoa(total),
					design.SizeCaption, 600, tk.Muted)
				chip(c, tk, typingModeTitles[a.typingMode], nil, tk.Muted, tk.Well)
				if a.typingCombo >= 3 {
					chip(c, tk, "×"+itoa(a.typingCombo)+" 连击", lucide.Zap(), tk.Warm, tk.WarmTint)
				}
			})

			// The round's progress is a quiet line, not a number to watch:
			// the sentence in front of the learner is the real progress.
			outer := ui.Box(c).FillWidth().Height(5).Radius(3).Background(tk.Well).Shrink(0)
			frac := float32(a.typingIdx) / float32(max(total, 1))
			outer.Children(func() {
				ui.Box(c).Height(5).Radius(3).WidthPercent(frac * 100).
					Background(tk.Accent)
			})

			// The room breathes: the prompt sits near the optical centre
			// rather than clinging to the top of a tall window.
			ui.Spacer(c).Grow(1)

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.typingLiveStat(c, tk, "WPM", itoa(int(math.Round(a.typingWPM()))))
				acc := "—"
				if a.typingAttempts > 0 {
					acc = itoa(int(math.Round(a.typingAccuracy()))) + "%"
				}
				a.typingLiveStat(c, tk, "正确", acc)
				a.typingLiveStat(c, tk, "字符", itoa(a.typingCorrect))
				ui.Spacer(c).Grow(1)
				if a.typingStarted.IsZero() {
					text(c, "开始输入", design.SizeMicro, 400, tk.Faint)
				} else {
					text(c, clockSpan(time.Since(a.typingStarted)), design.SizeMicro, 400, tk.Faint)
				}
			})

			cardBody := card(c, tk).FillWidth().Padding(22).Gap(14).
				Background(pickColor(a.typingItemErr, tk.ErrorTint, tk.Surface))
			// A finished item gives the card a small spring of relief before
			// the next one arrives. The value is time-based, so it continues
			// even if no animation is running.
			pop := 0.0
			if !a.typingPopAt.IsZero() {
				age := time.Since(a.typingPopAt)
				if age < 320*time.Millisecond {
					pop = 1 - float64(age)/float64(320*time.Millisecond)
					c.After(16 * time.Millisecond)
				}
			}
			cardBody.Scale(1+float32(0.012*pop), 1+float32(0.012*pop))
			cardBody.Children(func() {
				a.typingPrompt(c, tk, item)
				a.typingField(c, tk, item)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					text(c, a.typingHint(item), design.SizeMicro, 400, tk.Faint)
					ui.Spacer(c).Grow(1)
					text(c, itoa(len([]rune(a.typingTyped)))+" / "+
						itoa(len([]rune(item.Answer))), design.SizeMicro, 400, tk.Faint)
				})
			})

			text(c, "打对整句会自动进入下一题 · Esc 结束", design.SizeMicro, 400, tk.Faint)
			ui.Spacer(c).Grow(1)
		})
	})
	if c.KeyDown(ui.KeyEscape) {
		a.typingFinish()
	}
}

// typingPrompt draws what the round asks for. In the sentence mode the answer
// is visible but quiet, and the part already typed comes forward; in the other
// two modes the answer stays hidden until the hands have written it.
func (a *App) typingPrompt(c *ui.Context, tk design.Palette, item typingItem) {
	switch a.typingMode {
	case 1:
		text(c, item.Prompt, design.SizeCallout, 400, tk.Muted)
		a.typingSentenceLine(c, tk, item.Answer)
	case 2:
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			if _, clicked := speakerButton(c, tk, 64); clicked {
				a.say(item.Say)
			}
			ui.Column(c).Gap(2).Children(func() {
				text(c, "听写", design.SizeCaption, 600, tk.Muted)
				text(c, "再听一次可点喇叭", design.SizeMicro, 400, tk.Faint)
			})
		})
		if item.Prompt != "" {
			text(c, item.Prompt, design.SizeCallout, 400, tk.Muted)
		}
	default:
		// No speaker here: the answer is the English word itself, and a voice
		// beside the Chinese meaning would hand the spelling over. The word is
		// said again once it has been typed.
		text(c, item.Prompt, 34, 700, tk.Text)
	}
}

// typingSentenceLine is the copy-typing target: words already written are
// solid, the word being written is the accent, and a wrong character turns
// only its own word red.
func (a *App) typingSentenceLine(c *ui.Context, tk design.Palette, answer string) {
	typed := []rune(a.typingTyped)
	target := []rune(answer)
	bad := -1
	for i := 0; i < len(typed) && i < len(target); i++ {
		if unicode.ToLower(typed[i]) != unicode.ToLower(target[i]) {
			bad = i
			break
		}
	}
	pos := 0
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(7).Children(func() {
		for _, chunk := range strings.SplitAfter(answer, " ") {
			word := strings.TrimRight(chunk, " ")
			if word == "" {
				pos++
				continue
			}
			n := len([]rune(word))
			start, end := pos, pos+n
			col := tk.Faint
			weight := 500
			if len(typed) >= end {
				col, weight = tk.Text, 650
			} else if len(typed) > start {
				col, weight = tk.Muted, 600
			}
			if bad >= start && bad < end {
				col, weight = tk.Error, 700
			}
			text(c, word, design.SizeHeadline, weight, col)
			pos = end + 1
		}
	})
}

// typingField is the real input. It is deliberately the plain platform field
// with our own breathing caret: focus, selection and IME stay native, while
// the feedback follows the hand.
func (a *App) typingField(c *ui.Context, tk design.Palette, item typingItem) {
	field := ui.Box(c).FillWidth().Height(60)
	field.Children(func() {
		input := ui.TextInput(c, &a.typingTyped).FillWidth().Height(60).PaddingX(16).
			Radius(design.RadiusField).FontSize(22)
		bg := tk.Well
		if a.typingMismatch(item.Answer) {
			bg = tk.ErrorTint
		}
		input.Background(input.AnimateColor("bg", bg, design.Cross))
		input.CaretWidth(0)
		if a.typingFocus {
			input.Focus()
			a.typingFocus = false
		}
		a.typingCaret(c, tk, input, a.typingTyped, 22, 16, 17, 26)
		a.typingFeed(item.Answer)
	})
}

// typingHint is the one line of help under the field.
func (a *App) typingHint(item typingItem) string {
	switch a.typingMode {
	case 1:
		return "空格和标点也要打出来"
	case 2:
		return "听不清可以再点喇叭，打对整句自动继续"
	default:
		if item.Sub != "" {
			return item.Sub
		}
		return "看中文，写出英文"
	}
}

// typingLiveStat is one of the three numbers above the card.
func (a *App) typingLiveStat(c *ui.Context, tk design.Palette, label, value string) {
	ui.Column(c).Gap(0).Children(func() {
		text(c, label, design.SizeMicro, 500, tk.Faint)
		text(c, value, design.SizeBody, 700, tk.Text)
	})
}

// typingResult is the page after the last prompt: what the hands did, and the
// keyboard that shows where they hesitated.
func (a *App) typingResult(c *ui.Context, tk design.Palette) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).PaddingX(28).PaddingTop(18).PaddingBottom(48).
			Gap(18).AlignSelf(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				text(c, "这一组打完了", design.SizeTitle, 700, tk.Text)
				text(c, typingModeTitles[a.typingMode]+" · "+typingSourceTitles[a.typingSource],
					design.SizeCallout, 400, tk.Muted)
			})

			hero := card(c, tk).FillWidth().Padding(22).Row().AlignItems(ui.End).Gap(18)
			design.RiseIn(c, hero)
			hero.Children(func() {
				ui.Column(c).Gap(0).Children(func() {
					text(c, itoa(int(math.Round(a.typingRunWPM))), design.SizeDisplay, 700, tk.Text)
					text(c, "WPM · 每分钟词数", design.SizeMicro, 500, tk.Faint)
				})
				ui.Spacer(c).Grow(1)
				if a.typingRunWPM >= a.Prog.TypingBestWPM()-0.01 && len(a.Prog.TypingRuns()) > 1 {
					chip(c, tk, "新纪录", lucide.Sparkles(), tk.Warm, tk.WarmTint)
				}
				ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
					text(c, itoa(int(math.Round(a.typingRunAcc)))+"%", design.SizeHeadline, 700, tk.Text)
					text(c, "首次正确率", design.SizeMicro, 500, tk.Faint)
				})
			})

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				a.typingResultStat(c, tk, "用时", clockSpan(time.Duration(a.typingRunSecs*float64(time.Second))))
				a.typingResultStat(c, tk, "字符", itoa(a.typingRunChars))
				a.typingResultStat(c, tk, "连击", itoa(a.typingBestCombo))
			})

			a.typingKeyboard(c, tk)

			ui.Row(c).FillWidth().Gap(10).Children(func() {
				btn, clicked := primary(c, tk, "再来一组", true)
				btn.Grow(1).Basis(0).Height(46)
				if clicked {
					a.typingStart()
				}
				back, clicked := tagButton(c, tk, "type-home", "回到打字", lucide.ChevronLeft())
				_ = back
				if clicked {
					a.typingView = 0
				}
			})
			text(c, "打字不会改变记忆评分；它只是把学过的词再写一遍。",
				design.SizeMicro, 400, tk.Faint)
		})
	})
}

func (a *App) typingResultStat(c *ui.Context, tk design.Palette, label, value string) {
	box := ui.Column(c).Grow(1).Basis(0).Padding(14).Radius(12).Gap(2).
		Background(tk.Well)
	box.Children(func() {
		text(c, label, design.SizeMicro, 500, tk.Faint)
		text(c, value, design.SizeBody, 650, tk.Text)
	})
}

// typingKeyboard is the small keyboard at the end of a round. Keys that were
// expected often are filled; a key that was wrong more than a few times turns
// warm and then red. It is the one picture that says where the hand lives.
func (a *App) typingKeyboard(c *ui.Context, tk design.Palette) {
	box := card(c, tk).FillWidth().Padding(18).Gap(10)
	design.RiseIn(c, box)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			text(c, "手感键盘", design.SizeCaption, 600, tk.Muted)
			ui.Spacer(c).Grow(1)
			text(c, "颜色越深，错得越多", design.SizeMicro, 400, tk.Faint)
		})
		rows := []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}
		for r, letters := range rows {
			_ = r
			ui.Row(c).FillWidth().Justify(ui.Center).Gap(5).Children(func() {
				for _, ch := range letters {
					stat := a.Prog.Typing.Keys[string(ch)]
					ratio := 0.0
					if stat.Attempts > 0 {
						ratio = float64(stat.Errors) / float64(stat.Attempts)
					}
					bg, fg := tk.Well, tk.Faint
					switch {
					case stat.Attempts == 0:
					case ratio < 0.04:
						bg, fg = tk.SuccessTint, tk.Success
					case ratio < 0.12:
						bg, fg = tk.WarmTint, tk.Warm
					default:
						bg, fg = tk.ErrorTint, tk.Error
					}
					key := ui.Box(c).Size(34, 34).Radius(8).Center().Background(bg)
					key.Children(func() {
						text(c, string(ch), 13, 600, fg)
					})
				}
			})
		}
	})
}

// openTypingDue is the door from 复习: the same due words, handed to the
// keyboard instead of to a quiz. It is a warm-up, not a replacement.
func (a *App) openTypingDue() {
	a.typingSource = 2
	a.Prog.Settings.TypingSource = 2
	a.save()
	a.leaveListening(ScreenTyping)
	a.goTo(ScreenTyping)
	a.typingView = 0
}

// DebugTypeMode sets the mode and source the next typing round uses, for the
// screenshot harness.
func (a *App) DebugTypeMode(mode, source int) {
	if mode >= 0 && mode < len(typingModeNames) {
		a.typingMode = mode
	}
	if source >= 0 && source < len(typingSourceNames) {
		a.typingSource = source
	}
}

// typingStart builds a round from the current choices and opens it.
func (a *App) typingStart() {
	items := a.typingItems()
	if len(items) == 0 {
		a.note = "这一组没有可用的内容，换一种模式或词源试试。"
		a.noteAt = time.Now()
		return
	}
	if len(items) > a.typingCount {
		items = items[:a.typingCount]
	}
	a.typingQueue = items
	a.typingIdx = 0
	a.typingTyped, a.typingSeen = "", ""
	a.typingFocus = true
	a.typingStarted = time.Time{}
	a.typingItemAt = time.Time{}
	a.typingAdvanceAt = time.Time{}
	a.typingPopAt = time.Time{}
	a.typingRunKeys = map[string]domain.TypingKey{}
	a.typingAttempts, a.typingCorrect, a.typingErrors = 0, 0, 0
	a.typingCombo, a.typingBestCombo = 0, 0
	a.typingItemErr = false
	a.typingRunChars = 0
	a.typingView = 1
	a.typingShownAt = time.Now()
	a.Prog.Settings.TypingMode = a.typingMode
	a.Prog.Settings.TypingSource = a.typingSource
	a.Prog.Settings.TypingCount = a.typingCount
	a.save()
}

// typingItems builds the round's prompts. The pool is shuffled every time, so
// the same lesson does not come back in the same order.
func (a *App) typingItems() []typingItem {
	pool := a.typingPool()
	rand.New(rand.NewSource(time.Now().UnixNano())).Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	out := make([]typingItem, 0, len(pool))
	for _, w := range pool {
		item, ok := a.typingItemFor(w)
		if ok {
			out = append(out, item)
		}
	}
	return out
}

// typingItemFor turns one word into a prompt for the chosen mode, or reports
// that this word cannot serve that mode.
func (a *App) typingItemFor(w domain.Word) (typingItem, bool) {
	if w.EN == "" {
		return typingItem{}, false
	}
	item := typingItem{Word: w.EN, Answer: w.EN, Prompt: w.ZH,
		Sub: strings.TrimSpace(w.POS + " · " + w.IPA), Say: w.EN}
	switch a.typingMode {
	case 1:
		if !domain.ExampleFits(w) {
			return typingItem{}, false
		}
		item.Answer = w.Example
		item.Prompt = w.ExampleZH
		item.Sub = w.EN
		item.Say = w.Example
	case 2:
		if domain.ExampleFits(w) {
			item.Answer = w.Example
			item.Prompt = w.ExampleZH
			item.Sub = w.EN
			item.Say = w.Example
		}
	}
	return item, true
}

// typingPool gathers the words the chosen source offers.
func (a *App) typingPool() []domain.Word {
	book := a.typingBook()
	now := time.Now()
	var ids []string
	switch a.typingSource {
	case 2:
		ids = a.Prog.DueIDs(now, 0)
		if len(ids) == 0 {
			ids = a.Prog.Learned(now)
		}
	case 1:
		for _, l := range domain.LessonsIn(book) {
			ids = append(ids, l.Words...)
		}
	default:
		if l, ok := a.typingLesson(); ok {
			ids = append(ids, l.Words...)
		}
	}
	if len(ids) == 0 {
		for _, l := range domain.LessonsIn(book) {
			ids = append(ids, l.Words...)
		}
	}
	seen := map[string]bool{}
	out := make([]domain.Word, 0, min(len(ids), 400))
	for _, id := range ids {
		w := domain.MustWord(id)
		if w.EN == "" || seen[w.EN] {
			continue
		}
		seen[w.EN] = true
		out = append(out, w)
	}
	return out
}

// typingBook is the word list the typing app draws from.
func (a *App) typingBook() string {
	if a.Prog.Settings.Book != "" {
		return a.Prog.Settings.Book
	}
	return domain.BookIntro
}

// typingLesson finds the lesson the learner is on, or the last one in the book.
func (a *App) typingLesson() (domain.Lesson, bool) {
	book := a.typingBook()
	ls := domain.LessonsIn(book)
	if len(ls) == 0 {
		return domain.Lesson{}, false
	}
	id := a.Prog.NextLessonIn(book)
	for _, l := range ls {
		if l.ID == id {
			return l, true
		}
	}
	return ls[len(ls)-1], true
}

// typingFeed reads the difference between last frame's field and this one.
// Only appended characters are judged: a backspace is a correction, not a new
// mistake. The first attempt at each position is what the record keeps.
func (a *App) typingFeed(answer string) {
	if a.typingTyped == a.typingSeen {
		return
	}
	oldR := []rune(a.typingSeen)
	newR := []rune(a.typingTyped)
	target := []rune(answer)
	if len(newR) > len(oldR) && string(newR[:len(oldR)]) == string(oldR) {
		for i := len(oldR); i < len(newR); i++ {
			a.typingAttempts++
			if a.typingStarted.IsZero() {
				a.typingStarted = time.Now()
				a.typingItemAt = a.typingStarted
			}
			if i < len(target) && unicode.ToLower(newR[i]) == unicode.ToLower(target[i]) {
				a.typingCorrect++
				a.typingCombo++
				if a.typingCombo > a.typingBestCombo {
					a.typingBestCombo = a.typingCombo
				}
			} else {
				a.typingErrors++
				a.typingCombo = 0
				if !a.typingItemErr {
					a.typingItemErr = true
					if a.Prog.Settings.Sound {
						sfx.Wrong()
					}
				}
			}
			if a.typingRunKeys == nil {
				a.typingRunKeys = map[string]domain.TypingKey{}
			}
			if i < len(target) && !unicode.IsSpace(target[i]) {
				k := strings.ToLower(string(target[i]))
				st := a.typingRunKeys[k]
				st.Attempts++
				if unicode.ToLower(newR[i]) != unicode.ToLower(target[i]) {
					st.Errors++
				}
				a.typingRunKeys[k] = st
			}
		}
	}
	a.typingSeen = a.typingTyped
	if !a.typingStarted.IsZero() && len(newR) == len(target) && strings.EqualFold(a.typingTyped, answer) {
		a.typingComplete()
	}
}

// typingComplete marks an item done and lets the card breathe for a moment
// before the next prompt arrives.
func (a *App) typingComplete() {
	if !a.typingAdvanceAt.IsZero() {
		return
	}
	a.typingAdvanceAt = time.Now().Add(240 * time.Millisecond)
	a.typingPopAt = time.Now()
	if a.Prog.Settings.Sound {
		sfx.Correct()
	}
	// Hearing the word right after writing it ties the spelling to its
	// sound, which is the part a silent typing drill would miss.
	if a.typingIdx < len(a.typingQueue) {
		a.say(a.typingQueue[a.typingIdx].Say)
	}
}

// typingAdvance moves to the next item, or closes the round.
func (a *App) typingAdvance(c *ui.Context) {
	if a.typingIdx < len(a.typingQueue) {
		a.typingRunChars += len([]rune(a.typingQueue[a.typingIdx].Answer))
	}
	a.typingIdx++
	a.typingTyped, a.typingSeen = "", ""
	a.typingFocus = true
	a.typingItemAt = time.Now()
	a.typingAdvanceAt = time.Time{}
	a.typingItemErr = false
	if a.typingIdx >= len(a.typingQueue) {
		a.typingFinish()
		return
	}
	c.Invalidate()
}

// typingFinish banks the round and shows its result. A round left before a
// single key was judged is not a run: it returns to the shelf rather than
// writing a zero into the record.
func (a *App) typingFinish() {
	if a.typingView != 1 {
		return
	}
	if a.typingAttempts == 0 {
		a.typingView = 0
		a.typingShownAt = time.Now()
		return
	}
	secs := 0.0
	if !a.typingStarted.IsZero() {
		secs = time.Since(a.typingStarted).Seconds()
	}
	wpm := 0.0
	if secs > 0 {
		wpm = float64(a.typingRunChars) / 5 / (secs / 60)
	}
	acc := 0.0
	if a.typingAttempts > 0 {
		acc = float64(a.typingCorrect) / float64(a.typingAttempts) * 100
	}
	a.typingRunWPM, a.typingRunAcc, a.typingRunSecs = wpm, acc, secs
	run := domain.TypingRun{
		At: time.Now().Unix(), Mode: typingModeNames[a.typingMode],
		Source: typingSourceNames[a.typingSource], Items: a.typingIdx,
		Chars: a.typingRunChars, Errors: a.typingErrors, Seconds: secs,
		WPM: wpm, Accuracy: acc,
	}
	a.Prog.AddTypingRun(run, a.typingRunKeys, secs)
	a.save()
	a.typingView = 2
	a.typingShownAt = time.Now()
	if a.Prog.Settings.Sound {
		sfx.Done()
	}
}

// typingBack leaves the round or the result for the shelf. The round is not
// saved: a half-typed sentence is not a sitting worth keeping.
func (a *App) typingBack() {
	if a.typingView != 0 {
		a.typingView = 0
		a.typingAdvanceAt = time.Time{}
	}
}

// typingWPM is the live speed, counted from the first keystroke and from the
// characters already accepted.
func (a *App) typingWPM() float64 {
	if a.typingStarted.IsZero() {
		return 0
	}
	secs := time.Since(a.typingStarted).Seconds()
	if secs <= 0 {
		return 0
	}
	chars := a.typingRunChars + a.typingCorrect
	return float64(chars) / 5 / (secs / 60)
}

// typingAccuracy is the share of first attempts that were right.
func (a *App) typingAccuracy() float64 {
	if a.typingAttempts == 0 {
		return 100
	}
	return float64(a.typingCorrect) / float64(a.typingAttempts) * 100
}

// typingMismatch reports whether the field has already gone wrong. It is used
// for the quiet red wash, not to block input.
func (a *App) typingMismatch(answer string) bool {
	typed := []rune(a.typingTyped)
	target := []rune(answer)
	for i := 0; i < len(typed) && i < len(target); i++ {
		if unicode.ToLower(typed[i]) != unicode.ToLower(target[i]) {
			return true
		}
	}
	return false
}

// typingTotalChars counts every character typed in finished rounds.
func (a *App) typingTotalChars() int {
	n := 0
	for _, r := range a.Prog.TypingRuns() {
		n += r.Chars
	}
	return n
}

// typingTodayChars counts the characters typed since midnight.
func (a *App) typingTodayChars() int {
	today := time.Now().Format("2006-01-02")
	n := 0
	for _, r := range a.Prog.TypingRuns() {
		if time.Unix(r.At, 0).Format("2006-01-02") == today {
			n += r.Chars
		}
	}
	return n
}

// typingModeTitle translates a stored mode name for the history list.
func typingModeTitle(mode string) string {
	for i, n := range typingModeNames {
		if n == mode {
			return typingModeTitles[i]
		}
	}
	return mode
}

// clockSpan writes a duration as m:ss, so a four-second round does not read
// as 0:04 seconds with a trailing unit.
func clockSpan(d time.Duration) string {
	secs := int(math.Round(d.Seconds()))
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// pickColor keeps a boolean choice readable at the call site.
func pickColor(on bool, yes, no ui.Color) ui.Color {
	if on {
		return yes
	}
	return no
}
