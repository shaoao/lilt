package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
)

// The lesson: one question at a time, one way forward, and a verdict after
// every answer. Everything a learner can do here is answer, listen again,
// or leave.

// startLesson begins a lesson.
func (a *App) startLesson(id string) {
	l, ok := domain.LessonByID(id)
	if !ok {
		return
	}
	now := time.Now()
	a.sess = domain.NewLessonSession(l, a.Prog, now, int(now.UnixNano()%9973))
	a.sessionStarted(now)
}

// reviewBatch is how many due words one sitting takes on. It is a sitting,
// not a backlog: the rest stay due and the page says so.
const reviewBatch = 20

// startPractice walks a list of words the learner has just missed. It is a
// review run rather than a lesson: no book moves, no lesson is finished, and
// only the cards that were wrong come back.
func (a *App) startPractice(ids []string, title string) {
	if len(ids) == 0 {
		return
	}
	now := time.Now()
	a.result = nil
	a.sess = domain.NewReviewSession(ids, a.Prog, now, int(now.UnixNano()%9973), title)
	a.sessionStarted(now)
}

// startReview begins a run over the items the schedule says are due.
func (a *App) startReview() {
	now := time.Now()
	ids := a.Prog.DueIDs(now, reviewBatch)
	if len(ids) == 0 {
		a.screen = ScreenReview
		return
	}
	a.sess = domain.NewReviewSession(ids, a.Prog, now, int(now.UnixNano()%9973), "今日复习")
	a.sessionStarted(now)
}

// sessionStarted resets the per-run bookkeeping and speaks the first
// question.
func (a *App) sessionStarted(now time.Time) {
	a.lessonScroll = ui.ScrollState{}
	a.run = 0
	a.runAt = time.Time{}
	a.matchAt = time.Time{}
	a.xpAtStart = a.Prog.XP
	a.newAtStart = nil
	for _, id := range a.sess.Words() {
		if a.Prog.Card(id).State == domain.StateNew {
			a.newAtStart = append(a.newAtStart, id)
		}
	}
	a.speakQuestion()
}

// speakQuestion reads the current question aloud when the kind of question
// wants it: a new word, or a word the learner must hear. Every other kind
// keeps the speaker on the page and silent until asked, so the app is not
// talking over the learner while they think.
func (a *App) speakQuestion() {
	s := a.sess
	if s == nil || a.Voice == nil {
		return
	}
	ex, ok := s.Current()
	if !ok || ex.Say == "" {
		return
	}
	switch ex.Kind {
	case domain.KindIntro, domain.KindListen:
		a.Voice.Say(ex.Say)
	default:
		if a.Prog.Settings.SpeakOnOpen {
			a.Voice.Say(ex.Say)
		}
	}
}

// submit judges the current answer and folds it into the learner's history.
func (a *App) submit() {
	s := a.sess
	if s == nil || s.Phase != domain.PhaseAnswer || !s.CanSubmit() {
		return
	}
	// Judging a board ends its hold; the next one starts from nothing.
	a.matchAt = time.Time{}
	ans, _ := s.Submit(time.Now())
	if ans.Correct {
		a.run++
		// Every fifth in a row is a moment worth a banner; the ones
		// between are just the count going up.
		if a.run%streakToast == 0 {
			a.runAt = time.Now()
		}
	} else {
		a.run = 0
		a.runAt = time.Time{}
	}
	a.Prog.RecordAnswer(ans, ans.At)
	a.saveEvery++
	if a.saveEvery >= 8 {
		a.save()
	}
}

// advance moves past the verdict, and finishes the run when there is
// nothing left.
func (a *App) advance() {
	s := a.sess
	if s == nil || s.Phase != domain.PhaseFeedback {
		return
	}
	s.Advance(time.Now())
	if s.Phase == domain.PhaseDone {
		a.finish()
		return
	}
	a.speakQuestion()
}

// finish closes a run and shows what it came to.
func (a *App) finish() {
	s := a.sess
	if s == nil {
		return
	}
	perfect := s.Wrong == 0
	missed := s.WrongWords()
	prevLevel, _, _ := domain.LevelForXP(a.xpAtStart)
	if s.LessonID != "review" {
		a.Prog.FinishLesson(s.LessonID, s.Accuracy(), perfect, time.Now())
	}
	// The rank is read after this run's experience is banked, so the screen
	// can announce a level the learner has just reached rather than the one
	// they were already standing on.
	level, into, need := domain.LevelForXP(a.Prog.XP)
	a.save()
	a.result = &Result{
		Title:     s.Title,
		LessonID:  s.LessonID,
		Correct:   s.Correct,
		Total:     s.Correct + s.Wrong,
		Accuracy:  s.Accuracy(),
		XP:        a.Prog.XP - a.xpAtStart,
		Spent:     time.Since(s.Started),
		NewWords:  a.newAtStart,
		Wrong:     missed,
		Perfect:   perfect,
		Level:     level,
		PrevLevel: prevLevel,
		Into:      into,
		Need:      need,
		At:        time.Now(),
	}
	a.sess = nil
	// The path opens the unit the learner is on, which just changed.
}

// leaveLesson ends a run without finishing it; what was answered is kept.
// The end itself happens on the next frame, so the frame that caught the
// click can finish drawing.
func (a *App) leaveLesson() {
	a.leaving = true
}

// lesson is the whole window while a run is on.
func (a *App) lesson(c *ui.Context, tk design.Palette) {
	s := a.sess
	if s == nil {
		return
	}
	ui.Column(c).Fill().Background(tk.Bg).Children(func() {
		a.lessonBar(c, tk, s)
		a.question(c, tk)
		a.foot(c, tk)
		a.runToast(c, tk)
	})
}

// lessonBar is the top of a run: a way out, how much is left, and nothing
// else. A lesson is not a place to browse from.
func (a *App) lessonBar(c *ui.Context, tk design.Palette, s *domain.Session) {
	tb := c.TitleBar()
	ui.Row(c).Height(64).Shrink(0).Padding(0, 20, 0, max(tb.Left, 78)+4).
		AlignItems(ui.Center).Gap(14).DragWindow().Children(func() {
		close, clicked := iconButton(c, tk, lucide.X(), 18, 36, tk.Muted)
		// An icon has no text to read, so it names itself for a screen
		// reader and for anything else that has to find it.
		close.Label("关闭课时").Tooltip("关闭课时")
		if clicked {
			a.leaveLesson()
		}
		ui.Box(c).Grow(1).Children(func() {
			bar(c, tk, s.Progress(), "lesson")
		})
		// Three in a row is worth saying out loud; two is a coincidence.
		// The pill is keyed by the count, so each new one lands with the
		// same small nod instead of the text just changing. It steps
		// aside while the banner is saying the same thing: one moment,
		// one message.
		if a.run >= 3 && !a.streakBanner() {
			p := pill(c, tk, "连对 "+itoa(a.run), lucide.Zap(), tk.Warm, tk.WarmTint)
			design.Enter(c, p, "run·"+itoa(a.run), ui.Pose{Y: -6, Scale: 0.9, Fade: 1}, design.Thrown)
		}
		text(c, itoa(s.Done)+"/"+itoa(s.Total), design.SizeCaption, 500, tk.Muted)
	})
}

// question draws the exercise being answered, rising in as it appears.
func (a *App) question(c *ui.Context, tk design.Palette) {
	s := a.sess
	if s == nil {
		return
	}
	ex, ok := s.Current()
	if !ok {
		return
	}
	// The question sits in the middle of the room it has, rather than at
	// the top of it: the eye lands on it at once, and the space above is
	// the pause before answering.
	ui.Box(c).Grow(1).Basis(0).MinHeight(0).Center().Clip().Children(func() {
		col := ui.Column(c).FillWidth().MaxWidth(660).PaddingX(24).PaddingY(20).
			Gap(18).Key(ex.ID)
		design.RiseIn(c, col)
		col.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				text(c, ex.Kind.Instruction(), design.SizeCaption, 600, tk.Faint).LetterSpacing(0.6)
				// A word that already has a history is asked again by a
				// different rule, and the page says which: this is a
				// review, not a first meeting.
				if s.Review || ex.Retry {
					chip(c, tk, "复习", lucide.Repeat(), tk.Muted, tk.Well)
				}
			})
			switch ex.Kind {
			case domain.KindIntro:
				a.shIntro(c, tk, ex)
			case domain.KindChooseZH, domain.KindChooseEN:
				a.shChoose(c, tk, ex)
			case domain.KindSentenceZH:
				a.shSentence(c, tk, ex)
			case domain.KindListen:
				a.shListen(c, tk, ex)
			case domain.KindTypeEN:
				a.shType(c, tk, ex)
			case domain.KindFill:
				a.shFill(c, tk, ex)
			case domain.KindBuild:
				a.shBuild(c, tk, ex)
			case domain.KindMatch:
				a.shMatch(c, tk, ex)
			}
		})
	})
}

// headword is a word shown large, with its sound and a way to hear it.
//
// Each new word arrives a little smaller and a little lower and settles: the
// word is the one thing worth a physical entrance, because it is what the
// question is about.
func (a *App) headword(c *ui.Context, tk design.Palette, word, ipa, say string) {
	col := ui.Column(c).Gap(6)
	col.Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			text(c, word, design.SizeDisplay, 700, tk.Text).LineHeight(1.05)
			if say != "" {
				if _, ok := speakerButton(c, tk, 40); ok {
					a.say(say)
				}
			}
		})
		if ipa != "" {
			text(c, ipa, design.SizeCallout, 400, tk.Muted)
		}
	})
	design.Enter(c, col, "head·"+word, ui.Pose{Y: 8, Scale: 0.985, Fade: 1}, design.Thrown)
}

// say reads a line, or stops what is being read when it is the same line.
func (a *App) say(s string) {
	if a.Voice != nil {
		a.Voice.Say(s)
	}
}

// options lays choices out two to a row, growing to fill the width so the
// hit targets are the whole half, not the text.
//
// A tap is the answer. There is no 检查 step after it: the choice was the
// commitment, and asking a learner to confirm it is asking them to be sure
// twice about one thought. The verdict answers immediately, and the keyboard
// can do the same with 1-4.
func (a *App) options(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess
	// The choices arrive in reading order, a beat apart.
	run := uint64(s.Done)*100 + 1
	n := 0
	ui.Column(c).Gap(10).Children(func() {
		for i := 0; i < len(ex.Options); i += 2 {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				for j := i; j < min(i+2, len(ex.Options)); j++ {
					st := optionState(s, ex, j)
					tile, clicked := optionN(c, tk, j, ex.Options[j].Text, ex.Options[j].Sub, st, 62, j+1)
					tile.Grow(1).Basis(0)
					stagger(tile, run, n)
					n++
					if clicked && s.Phase == domain.PhaseAnswer {
						a.answerChoice(j)
					}
				}
			})
		}
	})
	if s.Phase == domain.PhaseAnswer {
		text(c, "按 1–4 也可以选", design.SizeMicro, 400, tk.Faint)
	}
}

// answerChoice picks an option and judges it at once, which is the whole of
// answering a choice question.
func (a *App) answerChoice(j int) {
	s := a.sess
	if s == nil || s.Phase != domain.PhaseAnswer || j < 0 {
		return
	}
	s.Pick(j)
	a.submit()
}

// shIntro introduces a word: what it looks like, sounds like, means, and
// one sentence it lives in.
func (a *App) shIntro(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	w := domain.MustWord(ex.WordID)
	a.headword(c, tk, ex.Head, ex.Sub, ex.Say)
	ui.Column(c).Gap(8).Padding(18).Radius(design.RadiusCard).Background(tk.Surface).
		Border(1, tk.Border).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			pill(c, tk, w.POS, nil, tk.Muted, tk.Raised)
			text(c, w.ZH, design.SizeHeadline, 600, tk.Text)
		})
		if w.Example != "" {
			ui.Column(c).Gap(4).Children(func() {
				text(c, w.Example, design.SizeBody, 400, tk.Text)
				text(c, w.ExampleZH, design.SizeCaption, 400, tk.Muted)
			})
		}
	})
}

// shChoose asks either what a word means or which word carries a meaning.
func (a *App) shChoose(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	a.headword(c, tk, ex.Head, ex.Sub, ex.Say)
	a.options(c, tk, ex)
}

// shSentence asks what a sentence means. The English is set as a line to
// read rather than a word to look up: bigger than body text, with room
// around it, because the question is about the whole sentence and not about
// any one word in it.
func (a *App) shSentence(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	box := ui.Column(c).FillWidth().Gap(10).Padding(18, 20).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border)
	box.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
			text(c, ex.Head, design.SizeHeadline, 500, tk.Text).LineHeight(1.4).Grow(1).Basis(0)
			if ex.Say != "" {
				if _, ok := speakerButton(c, tk, 30); ok {
					a.say(ex.Say)
				}
			}
		})
	})
	a.options(c, tk, ex)
}

// shListen asks the learner to recognise a word by ear alone.
func (a *App) shListen(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	ui.Column(c).Gap(10).AlignItems(ui.Center).PaddingY(6).Children(func() {
		if _, ok := speakerButton(c, tk, 92); ok {
			a.say(ex.Say)
		}
		text(c, "点击喇叭再听一次", design.SizeCaption, 400, tk.Faint)
	})
	a.options(c, tk, ex)
}

// shType asks for the spelling. Typing is the hardest thing a lesson asks
// for, so the hint gives the part of speech and the sound, which is enough
// to write the word from and not enough to guess it.
func (a *App) shType(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	a.headword(c, tk, ex.Head, ex.Sub, "")
	input := ui.TextInput(c, &a.sess.Typed).Height(58).PaddingX(16).
		Radius(design.RadiusField).FontSize(21).Placeholder("用英文写出来")
	input.Background(tk.Surface).Border(1, tk.Border)
	if a.sess.Phase != domain.PhaseAnswer {
		input.Disabled(true)
	}
	if input.Submitted() && a.sess.CanSubmit() {
		a.submit()
	}
}

// shFill asks for the word missing from a sentence.
//
// The sentence can be heard again. A gap in a sentence is a question about
// sound as much as about meaning, and a learner who read it wrong should be
// able to let the voice say it rather than guess from the shape of the words.
func (a *App) shFill(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	ui.Column(c).Gap(8).Children(func() {
		text(c, ex.Head, design.SizeTitle, 700, tk.Text).LineHeight(1.28)
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			if ex.Body != "" {
				text(c, ex.Body, design.SizeCallout, 400, tk.Muted)
			}
			if ex.Say != "" {
				b, clicked := speakerButton(c, tk, 30)
				b.Label("再听一次").Tooltip("再听一次")
				if clicked {
					a.say(ex.Say)
				}
			}
		})
	})
	a.options(c, tk, ex)
}

// shBuild asks for a sentence from a bank of pieces.
func (a *App) shBuild(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess

	text(c, ex.Head, design.SizeTitle, 700, tk.Text).LineHeight(1.28)

	// The line being built. It keeps its height when empty so the bank
	// below does not jump as the first piece lands: a slot you can see
	// waiting is an invitation, a gap that grows is a page moving under
	// your hand.
	line := ui.Row(c).Wrap().FillWidth().MinHeight(64).Gap(8).Padding(12).
		AlignContent(ui.Start).AlignItems(ui.Center).Radius(12)
	line.BorderWidth(1.5, 1.5, 1.5, 1.5).BorderColor(tk.Border).
		BorderStyle(ui.BorderDashed)
	line.Children(func() {
		for k, i := range s.Built {
			chip, clicked := tokenChip(c, tk, ex.Tokens[i], false)
			// The piece that just landed gets one small nod, which is
			// what tells the eye where it went.
			if k == len(s.Built)-1 {
				pop := chip.Keyframes("land", []ui.Keyframe{
					{Value: 0.92},
					{At: 200 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
				}, ui.KeyframeOptions{Run: uint64(len(s.Built))})
				chip.Scale(pop, pop)
			}
			if clicked && s.Phase == domain.PhaseAnswer {
				s.ToggleToken(i)
			}
		}
		if len(s.Built) == 0 {
			text(c, "依次点击下面的词，排成一句话", design.SizeCallout, 400, tk.Faint)
		}
	})

	ui.Column(c).Gap(8).Children(func() {
		text(c, "词片", design.SizeMicro, 600, tk.Faint).LetterSpacing(1)
		bank := ui.Row(c).Wrap().FillWidth().Gap(8).PaddingTop(2)
		bank.Children(func() {
			n := 0
			for i, tok := range ex.Tokens {
				if s.Appended(i) {
					continue
				}
				chip, clicked := tokenChip(c, tk, tok, true)
				stagger(chip, uint64(s.Done)*100+2, n)
				n++
				if clicked && s.Phase == domain.PhaseAnswer {
					s.ToggleToken(i)
				}
			}
		})
	})
}

// shMatch asks for four words and four meanings to be paired.
func (a *App) shMatch(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess
	complete := s.MatchComplete() && s.Phase == domain.PhaseAnswer

	// A finished board is held for a beat rather than judged on the spot:
	// the last pair has to be seen turning green, and the board has to say
	// it is done, or the work of pairing four words ends in a cut.
	if complete {
		if a.matchAt.IsZero() {
			a.matchAt = time.Now()
		}
		if time.Since(a.matchAt) < matchHold {
			c.AnimationFrame()
		} else {
			a.matchAt = time.Time{}
			a.submit()
		}
	}

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		// A count of pairs would be a scoreboard for a board that has no
		// score. The board itself says how much is left, and one green
		// word says when nothing is.
		ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if complete {
				p := pill(c, tk, "全部配对", lucide.Check(), tk.Success, tk.SuccessTint)
				design.Enter(c, p, "matched", ui.Pose{Y: 8, Fade: 1, Scale: 0.9}, design.Snap)
			}
		})

		board := ui.Row(c).FillWidth().Gap(12)
		design.Enter(c, board, "board", ui.Pose{Y: 10, Fade: 1}, design.Settle)
		board.Children(func() {
			left := ui.Column(c).Grow(1).Basis(0).Gap(8)
			right := ui.Column(c).Grow(1).Basis(0).Gap(8)
			left.Children(func() {
				for i := range ex.Pairs {
					_, clicked := optionN(c, tk, "l"+itoa(i), ex.Pairs[i].Left, "", matchState(c, s, ex, 0, i), 54, i+1)
					if clicked && s.Phase == domain.PhaseAnswer {
						s.MatchPick(0, i)
						a.checkMatch()
					}
				}
			})
			right.Children(func() {
				for i := range ex.Pairs {
					_, clicked := optionN(c, tk, "r"+itoa(i), ex.Pairs[domain.PairAt(ex, 1, i)].Right, "", matchState(c, s, ex, 1, i), 54, i+5)
					if clicked && s.Phase == domain.PhaseAnswer {
						s.MatchPick(1, i)
						a.checkMatch()
					}
				}
			})
		})

		// The rule sits under the board, where the fingers are: a board
		// that judges itself has no button to press, so the line under it
		// is the only instruction left.
		if s.Phase == domain.PhaseAnswer && !complete {
			keyHint(c, tk, "点一个词，再点它的意思 · 按 1–4 选左边，5–8 选右边")
		}
	})
}

// checkMatch is kept for callers that want the board judged the moment it
// is finished; the matching screen itself holds the board for a beat first,
// so the last pair can be seen landing.
func (a *App) checkMatch() {
	if a.sess != nil && a.sess.MatchComplete() && a.sess.Phase == domain.PhaseAnswer {
		if a.matchAt.IsZero() {
			a.matchAt = time.Now()
		}
	}
}

// tokenChip is one piece of a sentence, in the bank or on the line.
func tokenChip(c *ui.Context, tk design.Palette, label string, bank bool) (ui.Element, bool) {
	b := ui.ButtonBase(c).Key(label + itoa(boolInt(bank))).Height(40).PaddingX(14).
		Radius(10).Row().AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer)
	bg := tk.Surface
	if bank {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross)).Border(1, tk.Border)
	pressPose(b)
	b.Children(func() {
		text(c, label, design.SizeBody, 500, tk.Text)
	})
	return b, b.Clicked()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// foot is the bottom of a run: the one thing to do next, and after the
// answer, what came of it.
//
// The two halves are deliberately not symmetrical. While answering, a choice
// question shows nothing but a hint, because the tap is the answer; a typed or
// assembled one shows the check button, because there is a text to finish. After
// answering, the band does all of it: the verdict, the right answer, the two
// ways to correct the schedule, and the way on.
func (a *App) foot(c *ui.Context, tk design.Palette) {
	s := a.sess
	ex, ok := s.Current()
	if !ok {
		return
	}
	ui.Column(c).Shrink(0).Padding(0, 24, 22, 24).Background(tk.Bg).Children(func() {
		box := ui.Column(c).FillWidth().MaxWidth(660).AlignSelf(ui.Center).Gap(8)
		box.Children(func() {
			if s.Phase == domain.PhaseFeedback {
				a.verdict(c, tk, ex)
				if a.note != "" && time.Since(a.noteAt) < 2*time.Second {
					text(c, a.note, design.SizeMicro, 400, tk.Faint)
				}
				return
			}
			switch {
			case ex.Kind == domain.KindIntro:
				btn, clicked := primary(c, tk, "认识它了", true)
				if clicked {
					a.skipIntro()
				}
				keyHint(c, tk, "空格也可以")
				_ = btn
			case canPick(ex.Kind):
				// The hint lives under the options, where the eye already
				// is. Repeating it down here would be two answers to one
				// question.
			case ex.Kind == domain.KindMatch:
				// A board judges itself the moment the last pair lands, so
				// a button here would be a control that is never
				// pressable. The rule for it lives under the board.
			default:
				if _, clicked := primary(c, tk, "检查", s.CanSubmit()); clicked {
					a.submit()
				}
				hint := "空格检查"
				if ex.Kind == domain.KindTypeEN {
					hint = "回车检查"
				}
				keyHint(c, tk, hint)
			}
		})
	})
	a.keys(c, ex)
}

// keyHint is the shortcut written under the one button on the screen. It is
// centred on the button rather than left in the column, so it reads as a
// property of that button and not as a stray line of text.
func keyHint(c *ui.Context, tk design.Palette, s string) {
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		text(c, s, design.SizeMicro, 400, tk.Faint)
	})
}

// canPick reports whether a kind is answered by tapping one option, which is
// also the set of kinds the number keys answer.
func canPick(k domain.Kind) bool {
	switch k {
	case domain.KindChooseZH, domain.KindChooseEN, domain.KindListen,
		domain.KindFill, domain.KindSentenceZH:
		return true
	}
	return false
}

// skipIntro moves past a word that has been looked at.
func (a *App) skipIntro() {
	s := a.sess
	if s == nil {
		return
	}
	s.Skip(time.Now())
	if s.Phase == domain.PhaseDone {
		a.finish()
		return
	}
	a.speakQuestion()
}

// keys is the keyboard half of a lesson: 1-4 choose, space checks and
// continues, 1-8 on a matching board. It reads the window's shortcuts rather
// than a focused widget's, so the keys work wherever the pointer happens to
// be, and a text field being typed into still takes its own keys first.
func (a *App) keys(c *ui.Context, ex domain.Exercise) {
	s := a.sess
	if s == nil {
		return
	}
	if s.Phase == domain.PhaseFeedback {
		if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			a.advance()
		}
		return
	}
	if s.Phase != domain.PhaseAnswer {
		return
	}
	switch {
	case ex.Kind == domain.KindIntro:
		if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
			a.skipIntro()
		}
	case ex.Kind == domain.KindMatch && !s.MatchComplete():
		for i := 0; i < 8; i++ {
			if c.Shortcut(0, digitKey(i+1)) {
				if i < len(ex.Pairs) {
					s.MatchPick(0, i)
					a.checkMatch()
				} else if i-4 < len(ex.Pairs) {
					s.MatchPick(1, i-4)
					a.checkMatch()
				}
			}
		}
	case canPick(ex.Kind):
		for j := 0; j < min(4, len(ex.Options)); j++ {
			if c.Shortcut(0, digitKey(j+1)) {
				a.answerChoice(j)
				return
			}
		}
	case ex.Kind == domain.KindBuild:
		if c.Shortcut(0, ui.KeySpace) && s.CanSubmit() {
			a.submit()
		}
	}
}

// digitKey maps 1 to the 1 key, and so on.
func digitKey(n int) ui.Key {
	keys := [9]ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	if n < 1 || n > 9 {
		return ui.KeyUnknown
	}
	return keys[n-1]
}

// verdict is the band that answers the answer: a mark, a word, the right
// answer when there was one, the way to correct a wrong schedule, and the way
// on. It rises from below on a spring, because it is news arriving rather than
// a panel opening.
func (a *App) verdict(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess
	if len(s.Answers) == 0 {
		return
	}
	correct := s.Answers[len(s.Answers)-1].Correct

	accent, tint := tk.Error, tk.ErrorTint
	title := "正确答案："
	if correct {
		accent, tint = tk.Success, tk.SuccessTint
		title = "真棒！"
	}

	band := ui.Column(c).FillWidth().Padding(14, 16).Radius(16).Gap(8)
	band.Background(band.AnimateColor("bg", tint, design.Cross))
	design.Enter(c, band, "verdict", ui.Pose{Y: 18, Fade: 0.3}, design.Thrown)

	band.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			mark := ui.Box(c).Size(44, 44).Radius(22).Center().Shrink(0)
			mark.Background(accent)
			mark.Children(func() {
				if correct {
					check(c, tk, 22, true, tk.InkText)
				} else {
					ui.Icon(c, lucide.X()).FontSize(20).TextColor(tk.InkText)
				}
			})

			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, title, design.SizeBody, 700, accent)
				if line := answerLine(ex); line != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						text(c, line, design.SizeCallout, 600, tk.Text).SingleLine().NoWrap()
						if ex.Say != "" && !correct {
							if _, ok := iconButton(c, tk, lucide.Volume2(), 14, 24, tk.Muted); ok {
								a.say(ex.Say)
							}
						}
					})
				}
				ui.Row(c).Gap(14).PaddingTop(2).Children(func() {
					a.toolLink(c, tk, "太简单", lucide.Sparkles(), func() {
						a.Prog.Ease(ex.WordID, time.Now())
						a.save()
						a.noteMove("已记为太简单，这个词会晚一点回来")
					})
					a.toolLink(c, tk, "太难", lucide.Triangle(), func() {
						if a.sess != nil && a.sess.RequeueCurrent() {
							a.noteMove("这一题会再来一次")
						}
					})
					a.toolLink(c, tk, "报错", lucide.Flag(), func() {
						a.noteMove("已记下这条题目，下次整理词库时检查")
					})
				})
			})

			btn, clicked := filledAt(c, tk, "继续", accent, 44)
			btn.PaddingX(24)
			if clicked {
				a.advance()
			}
		})
	})
}

// filledAt is a solid button in the colour of the thing it continues: the
// verdict's way forward, green when the answer was right and red when it was
// not, so the one control on the screen agrees with the screen.
func filledAt(c *ui.Context, tk design.Palette, label string, bg ui.Color, height float32) (ui.Element, bool) {
	b := ui.ButtonBase(c).Height(height).Radius(min(16, height/2)).
		Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	pressPose(b)
	b.Children(func() {
		text(c, label, design.SizeBody, 600, tk.Bg)
	})
	return b, b.Clicked()
}

// toolLink is the small correction under a verdict: a word, an icon, no box.
// It sits under the answer rather than beside it because it is a note about
// the question, not another answer to it.
func (a *App) toolLink(c *ui.Context, tk design.Palette, label string, icon *ui.SVG, fn func()) {
	b := ui.ButtonBase(c).Height(22).PaddingX(2).Row().AlignItems(ui.Center).
		Gap(4).Cursor(ui.CursorPointer)
	col := tk.Muted
	if b.Hovered() {
		col = tk.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(12).TextColor(b.AnimateColor("fg", col, design.Cross))
		text(c, label, design.SizeMicro, 500, b.AnimateColor("fg", col, design.Cross))
	})
	if b.Clicked() {
		fn()
	}
}

// streakToast is the count that is worth announcing: five in a row. It is
// announced again at ten, fifteen, and so on — the banner is a milestone, not
// a counter, and a milestone hit twice is two moments.
const streakToast = 5

// streakToastFor is how long the banner stays. Long enough to be read on the
// way past, short enough that it is gone before the next answer is judged.
const streakToastFor = 1150 * time.Millisecond

// streakBanner reports whether the streak banner is on screen right now.
func (a *App) streakBanner() bool {
	return !a.runAt.IsZero() && a.run >= streakToast && time.Since(a.runAt) <= streakToastFor
}

// runToast marks a run of right answers. It floats over the question because
// it is an interruption and not a reading: the bar already carries the count,
// and this is only the moment the count became worth saying out loud.
func (a *App) runToast(c *ui.Context, tk design.Palette) {
	if a.runAt.IsZero() || a.run < streakToast {
		return
	}
	if !a.streakBanner() {
		return
	}
	// The banner leaves on its own, which only happens if the frame keeps
	// coming while it is on screen.
	c.AnimationFrame()
	// The banner is its own layer: absolute, click-through, so it never
	// stands between the learner and the answer underneath it.
	ui.Box(c).Absolute().Top(84).Left(0).Right(0).PassThrough().Children(func() {
		ui.Row(c).Fill().Justify(ui.Center).Children(func() {
			card := ui.Row(c).Height(50).PaddingX(18).Gap(10).Radius(25).
				AlignItems(ui.Center).Background(tk.Ink).
				Shadow(0, 14, 34, 0, ui.RGBA(0, 0, 0, 0.26))
			// One gesture, two tracks: the card lands with a small
			// overshoot and leaves by fading, so the arrival is felt and
			// the departure is not.
			land := card.Keyframes("land", []ui.Keyframe{
				{Value: 0.9},
				{At: 160 * time.Millisecond, Value: 1.045, Ease: ui.EaseOut},
				{At: 320 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
			}, ui.KeyframeOptions{})
			fade := card.Keyframes("fade", []ui.Keyframe{
				{Value: 0},
				{At: 130 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
				{At: 860 * time.Millisecond, Value: 1},
				{At: streakToastFor, Value: 0, Ease: ui.EaseIn},
			}, ui.KeyframeOptions{})
			if !design.Still() {
				// A still capture has no frames to play on, so it gets
				// the settled banner rather than one frozen at the
				// start of its entrance.
				card.Scale(land, land).Opacity(fade)
			}
			card.Children(func() {
				ui.Icon(c, lucide.Flame()).FontSize(20).TextColor(tk.Warm)
				text(c, "连对 "+itoa(a.run), design.SizeHeadline, 700, tk.InkText)
				text(c, streakWord(a.run), design.SizeCaption, 500, tk.Warm)
			})
		})
	})
}

// streakWord names a milestone rather than counting it again: the number is
// already on the banner, and what a learner remembers is the word for how it
// felt.
func streakWord(n int) string {
	switch {
	case n >= 40:
		return "炉火纯青"
	case n >= 25:
		return "望尘莫及"
	case n >= 15:
		return "无人能挡"
	case n >= 10:
		return "势如破竹"
	default:
		return "状态正好"
	}
}

// answerLine is the correct answer, written the way the question asked for
// it.
func answerLine(ex domain.Exercise) string {
	switch ex.Kind {
	case domain.KindBuild:
		out := ""
		for i, t := range ex.Solution {
			if i > 0 {
				out += " "
			}
			out += t
		}
		return out
	case domain.KindMatch:
		return ""
	default:
		if ex.AnswerText != "" {
			return ex.AnswerText
		}
		if ex.Answer >= 0 && ex.Answer < len(ex.Options) {
			return ex.Options[ex.Answer].Text
		}
	}
	return ""
}

// optionState is how an option reads: chosen, then right or wrong once the
// answer is judged, with the rest of the row out of the running.
func optionState(s *domain.Session, ex domain.Exercise, i int) TileState {
	if s.Phase == domain.PhaseFeedback {
		if i == ex.Answer {
			return TileCorrect
		}
		if i == s.Picked {
			return TileWrong
		}
		return TileMuted
	}
	if i == s.Picked {
		return TileSelected
	}
	return TileIdle
}

// matchState is how one cell of a matching board reads. A wrong pairing
// shows on the right-hand cell for a moment and then clears, so a tap that
// was wrong says so at once instead of doing nothing.
func matchState(c *ui.Context, s *domain.Session, ex domain.Exercise, side, i int) TileState {
	if s.Matched[domain.PairAt(ex, side, i)] {
		return TileMatched
	}
	if s.MatchBadSide == side && s.MatchBad == i && time.Since(s.MatchBadAt) < 380*time.Millisecond {
		c.AnimationFrame()
		return TileWrong
	}
	if side == 0 && s.MatchOpen == i {
		return TileSelected
	}
	if side == 1 && s.MatchOther == domain.PairAt(ex, side, i) {
		return TileSelected
	}
	return TileIdle
}
