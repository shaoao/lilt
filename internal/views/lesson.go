package views

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/sfx"
)

// jumpTarget is the part of a book a placement test is trying to reach.
type jumpTarget struct {
	book  string
	unit  int
	title string
}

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
	a.result = nil
	a.jump = nil
	a.sess = domain.NewLessonSession(l, a.Prog, now, int(now.UnixNano()%9973))
	a.sessionStarted(now)
}

// reviewBatchSize is how many words one sitting takes on. The learner
// chooses it; the setting holds 1000 for "all of them".
func (a *App) reviewBatchSize() int {
	n := a.Prog.Settings.ReviewBatch
	if n <= 0 {
		return 20
	}
	return n
}

// startPractice walks a list of words the learner has just missed. It is a
// review run rather than a lesson: no book moves, no lesson is finished, and
// only the cards that were wrong come back.
func (a *App) startPractice(ids []string, title string) {
	if len(ids) == 0 {
		return
	}
	now := time.Now()
	a.result = nil
	a.jump = nil
	a.sess = domain.NewReviewSession(ids, a.Prog, now, int(now.UnixNano()%9973), title)
	a.sessionStarted(now)
}

// startReview begins a run over the words the schedule says are most at
// risk, not merely the ones that are due.
func (a *App) startReview() {
	now := time.Now()
	ids := a.Prog.SmartReviewIDs(now, a.reviewBatchSize())
	if len(ids) == 0 {
		a.screen = ScreenReview
		return
	}
	a.jump = nil
	a.sess = domain.NewReviewSession(ids, a.Prog, now, int(now.UnixNano()%9973), "智能复习")
	a.sessionStarted(now)
}

// startJumpTest tries to place the learner directly into a later unit of a
// book. The questions come from everything before that unit.
func (a *App) startJumpTest(u domain.Unit) {
	words := a.Prog.PriorWords(u.Book, u.Index)
	if len(words) == 0 {
		a.note = "这一段的上一部分还没有可以测试的词。"
		a.noteAt = time.Now()
		return
	}
	now := time.Now()
	a.jump = &jumpTarget{book: u.Book, unit: u.Index, title: u.Title}
	a.sess = domain.NewJumpSession(words, a.Prog, now, int(now.UnixNano()%9973))
	if len(a.sess.Queue) == 0 {
		a.sess, a.jump = nil, nil
		a.note = "这批词还出不了题，先把前面的课学一点吧。"
		a.noteAt = now
		return
	}
	a.sessionStarted(now)
}

// sessionStarted resets the per-run bookkeeping and speaks the first
// question.
func (a *App) sessionStarted(now time.Time) {
	a.lessonScroll = ui.ScrollState{}
	a.run = 0
	a.runAt = time.Time{}
	a.matchAt = time.Time{}
	a.lookupOn = false
	a.lookupOut = time.Time{}
	a.lookupH = 0
	a.exitAsk = false
	a.finishNext = false
	a.saveEvery = 0
	a.fly = nil
	a.buildKey = ""
	a.dragActive = false
	a.studyMark = now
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
		sfx.Correct()
		a.run++
		// Every fifth in a row is a moment worth a banner; the ones
		// between are just the count going up.
		if a.run%streakToast == 0 {
			a.runAt = time.Now()
		}
	} else {
		sfx.Wrong()
		a.run = 0
		a.runAt = time.Time{}
	}
	// A test bench run is about the shapes of questions, not about this
	// learner's words. Nothing it answers is allowed into the schedule.
	if !s.Test {
		a.Prog.RecordAnswer(ans, ans.At)
		a.saveEvery++
		if a.saveEvery >= 8 {
			a.save()
		}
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
		// The result takes over on the next frame. Finishing here would
		// clear the session in the middle of the frame that drew the last
		// answer, which is what made the completion page flash.
		a.finishNext = true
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
	now := time.Now()
	prevLevel, _, _ := domain.LevelForXP(a.xpAtStart)
	passedJump := false
	jumpNote := ""
	switch {
	case s.Jump:
		passedJump = s.Accuracy() >= 0.8
		sfx.Done()
		if a.jump != nil {
			if passedJump {
				n := a.Prog.SkipTo(a.jump.book, a.jump.unit, s.Accuracy(), now)
				jumpNote = "通过了 " + a.jump.title + " 之前的测试，" +
					itoa(n) + " 课直接算作学完。"
			} else {
				jumpNote = "正确率 " + itoa(int(math.Round(float64(s.Accuracy()*100)))) +
					"%，到 80% 就能直接跳级。"
			}
		}
	case s.Test:
		sfx.Done()
	case s.LessonID != "review":
		a.Prog.FinishLesson(s.LessonID, s.Accuracy(), perfect, now)
		sfx.Done()
	}
	// The rank is read after this run's experience is banked, so the screen
	// can announce a level the learner has just reached rather than the one
	// they were already standing on.
	level, into, need := domain.LevelForXP(a.Prog.XP)
	// Time at the desk, banked when the sitting ends: the profile's minutes
	// are minutes in a lesson, not minutes with the window open.
	a.bankStudy()
	a.studyMark = time.Time{}
	a.save()
	res := &Result{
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
		Note:      jumpNote,
		At:        now,
	}
	if s.Jump {
		res.Jump, res.JumpPass = true, passedJump
		if a.jump != nil {
			res.Book, res.Unit = a.jump.book, a.jump.unit
		}
	} else if s.Test {
		res.Title = "题型测试完成"
	}
	a.result = res
	a.sess = nil
	a.jump = nil
	a.exitAsk = false
}

// bankStudy folds the minutes since the last checkpoint into the profile.
// It is called on every save, so quitting mid-lesson loses nothing.
func (a *App) bankStudy() {
	if a.studyMark.IsZero() {
		return
	}
	if d := time.Since(a.studyMark); d > 0 {
		a.Prog.AddStudy(d)
	}
	a.studyMark = time.Now()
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
		a.flyLayer(c, tk)
		a.exitSheet(c, tk)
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
		close.Label("关闭课时")
		smallTip(c, tk, close, "关闭课时")
		if clicked {
			// Closing mid-lesson asks first. The session is not thrown
			// away until the learner says so.
			a.exitAsk = true
		}
		ui.Box(c).Grow(1).Children(func() {
			bar(c, tk, s.Progress(), "lesson")
		})
		if s.Jump {
			chip(c, tk, "跳级", lucide.TrendingUp(), tk.Warm, tk.WarmTint)
		}
		if s.Test {
			chip(c, tk, "测试", nil, tk.Muted, tk.Well)
		}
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
			case domain.KindOdd:
				a.shOdd(c, tk, ex)
			case domain.KindSpell:
				a.shSpell(c, tk, ex)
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
			head := text(c, word, design.SizeDisplay, 700, tk.Text).LineHeight(1.05)
			a.hoverWord(c, tk, word, head)
			if say != "" {
				spk, ok := speakerButton(c, tk, 40)
				spk.Label("听发音")
				smallTip(c, tk, spk, "听发音 · R")
				if ok {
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

// hoverShown reads a lookup once, when its card appears. The card is built
// on every frame it shows, so the word is remembered rather than timed:
// resting on it says it once, and moving to another word says that one.
func (a *App) hoverShown(hit domain.Hit) {
	if a.Voice == nil || !a.Prog.Settings.SpeakOnHover() {
		return
	}
	if a.hoverSaid == hit.Display {
		return
	}
	a.hoverSaid = hit.Display
	a.Voice.Say(hit.Display)
}

// hoverWord hangs a lookup off a single word, shown when the pointer rests
// on it, and reads it once. It is what lets a learner look a word up
// without leaving the sentence it lives in.
func (a *App) hoverWord(c *ui.Context, tk design.Palette, token string, e ui.Element) ui.Element {
	hit, ok := domain.Resolve(token)
	if !ok || hit.Word.EN == "" {
		return e
	}
	return a.hoverHit(c, tk, hit, e)
}

// hoverHit is hoverWord for an entry already resolved, which a phrase is:
// its card belongs to three words at once and cannot be looked up from one.
func (a *App) hoverHit(c *ui.Context, tk design.Palette, hit domain.Hit, e ui.Element) ui.Element {
	if a.sess == nil {
		return e
	}
	now := time.Now()
	if e.Hovered() {
		a.lookupOn = true
		a.lookupOut = time.Time{}
		a.lookupHit = hit
		a.lookupAnchor = e.Bounds()
		a.lookupUntil = now.Add(220 * time.Millisecond)
		a.hoverShown(hit)
		return a.emphasize(e, tk)
	}
	// The word stays marked while its card is open, so the card and the
	// word it belongs to are read as one thing even after the pointer has
	// moved down into the card.
	if a.lookupOn && a.lookupHit.Display == hit.Display && now.Before(a.lookupUntil) {
		return a.emphasize(e, tk)
	}
	return e
}

// emphasize is the mark on the word being looked up: the one warm colour
// in a sentence, underlined, so it is clear which word the card explains.
func (a *App) emphasize(e ui.Element, tk design.Palette) ui.Element {
	return e.TextColor(tk.Warm).Underline().UnderlineOffset(3)
}

// lookupLayer draws the lookup card over whatever page is showing. It is
// built below the word by default, can be entered by the pointer without
// vanishing, and closes only after the pointer has left both the word and
// the card.
func (a *App) lookupLayer(c *ui.Context, tk design.Palette) {
	// Looking a word up belongs to learning. Other pages show their words
	// without a card, and a card left over from a lesson is cleared here.
	if !a.lookupOn || a.sess == nil {
		return
	}
	now := time.Now()
	closing := false
	out := float32(0)
	if now.After(a.lookupUntil) {
		if a.lookupOut.IsZero() {
			a.lookupOut = now
			c.AnimationFrame()
		}
		out = float32(now.Sub(a.lookupOut)) / float32(160*time.Millisecond)
		if out >= 1 {
			a.lookupOn = false
			a.lookupOut = time.Time{}
			return
		}
		c.AnimationFrame()
		closing = true
	} else {
		a.lookupOut = time.Time{}
	}
	// The card keeps asking for frames while it is open. Its life is the
	// grace period, and a still pointer sends no events to notice it.
	c.AnimationFrame()

	const width = 320.0
	height := a.lookupH
	if height <= 0 {
		height = 176
	}
	winW, winH := c.Size()
	x := a.lookupAnchor.X
	x = min(max(x, 12), max(12, winW-width-12))

	y := a.lookupAnchor.Y + a.lookupAnchor.H + 10
	if y+height > winH-12 {
		// No room below: the card goes above the word, which is only a
		// fallback. The normal reading is downward.
		if above := a.lookupAnchor.Y - height - 10; above >= 12 {
			y = above
		} else {
			y = max(12, winH-height-12)
		}
	}

	ui.Overlay(c, func() {
		card := ui.Column(c).Absolute().Left(x).Top(y).Width(width).
			Padding(14).Radius(14).Background(tk.Surface)
		if !tk.Dark {
			card.Shadow(0, 18, 44, -16, ui.RGBA(0, 0, 0, 0.30))
		} else {
			card.Shadow(0, 20, 48, -14, ui.RGBA(0, 0, 0, 0.70))
		}
		// A card the pointer can enter: without its own target the window
		// would keep hit-testing the sentence underneath and the card
		// would close as the pointer crossed the gap.
		card.OnClick(func() {})
		if card.Hovered() {
			a.lookupUntil = now.Add(220 * time.Millisecond)
		}
		if h := card.Bounds().H; h > 0 {
			a.lookupH = h
		}
		// It arrives from just above its resting place, which reads as
		// coming out of the word rather than as a panel being switched on.
		// When the pointer has left, it retreats the same way rather than
		// being switched off.
		if closing {
			t := min(max(out, 0), 1)
			card.AnimatePose(ui.Pose{Y: -8 * t, Scale: 1 - 0.04*t, Fade: 1 - t}, design.Snap)
		} else {
			design.Enter(c, card, "lookup·"+a.lookupHit.Display, ui.Pose{Y: -7, Scale: 0.98, Fade: 1}, design.Settle)
		}
		card.Children(func() {
			a.lookupCard(c, tk, a.lookupHit)
		})
	})
}

// lookupCard is the inside of the lookup card: the word, how it sounds,
// the meaning a learner most wants, and what the schedule already knows
// about it.
func (a *App) lookupCard(c *ui.Context, tk design.Palette, hit domain.Hit) {
	w := hit.Word
	card := a.Prog.Card(w.EN)
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, hit.Display, design.SizeHeadline, 700, tk.Text).SingleLine().MaxLines(1).Ellipsis("…")
			if w.IPA != "" {
				text(c, w.IPA, design.SizeCaption, 400, tk.Faint).SingleLine()
			}
			ui.Spacer(c).Grow(1)
			if _, ok := speakerButton(c, tk, 26); ok {
				a.say(hit.Display)
			}
		})

		ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
			if w.POS != "" {
				chip(c, tk, w.POS, nil, tk.Muted, tk.Well)
			}
			if hit.Base != "" && hit.Base != hit.Display {
				chip(c, tk, "原形 "+hit.Base, nil, tk.Muted, tk.Well)
			}
			text(c, w.Gloss(), design.SizeCallout, 500, tk.Text).MaxLines(2).Ellipsis("…")
		})

		// What the record says, quietly: a word looked up mid-sentence
		// should tell whether it is new or nearly forgotten.
		if card.State != domain.StateNew {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				stage := card.Stage(time.Now())
				chip(c, tk, domain.StageNames[stage], nil, tk.Muted, tk.Well)
				over, _ := card.Overdue(time.Now())
				if over {
					text(c, "到期", design.SizeMicro, 500, tk.Warm)
				} else if card.Due > 0 {
					text(c, time.Unix(card.Due, 0).Format("1月2日")+" 再来",
						design.SizeMicro, 400, tk.Faint)
				}
			})
		}

		if w.Example != "" {
			ui.Box(c).FillWidth().Height(1).Background(tk.Border)
			text(c, w.Example, design.SizeCaption, 400, tk.Text).MaxLines(2).Ellipsis("…")
			if w.ExampleZH != "" {
				text(c, w.ExampleZH, design.SizeMicro, 400, tk.Muted).MaxLines(2).Ellipsis("…")
			}
		}
	})
}

// englishLine sets an English sentence as words a learner can point at:
// each word is its own piece of text, so the pointer can rest on one to
// look it up, and the line still wraps like prose. A phrase the table knows
// is set as one piece, so "look after" is one thing to learn rather than
// two words that each mean something else.
func (a *App) englishLine(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color) ui.Element {
	row := ui.Row(c).Wrap().FillWidth().AlignItems(ui.Start).
		AlignContent(ui.Start).Gap(size * 0.28)
	row.Children(func() {
		fields := strings.Fields(s)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				span := strings.Join(fields[i:i+n], " ")
				w := text(c, span, size, weight, col).LineHeight(design.Leading(size))
				a.hoverHit(c, tk, hit, w)
				i += n
				continue
			}
			w := text(c, fields[i], size, weight, col).LineHeight(design.Leading(size))
			a.hoverWord(c, tk, fields[i], w)
			i++
		}
	})
	return row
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
				a.englishLine(c, tk, w.Example, design.SizeBody, 400, tk.Text)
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
			line := a.englishLine(c, tk, ex.Head, design.SizeHeadline, 500, tk.Text)
			line.Grow(1).Basis(0)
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
		text(c, "点击喇叭再听一次，或按 R", design.SizeCaption, 400, tk.Faint)
	})
	a.options(c, tk, ex)
}

// shOdd asks which of four words is not like the other three. There is no
// headword: the question is about the set, and showing one would pick a side.
func (a *App) shOdd(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	ui.Column(c).Gap(8).Padding(16, 18).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Children(func() {
		text(c, "这些词里，哪一个和其他三个不是一类？", design.SizeBody, 500, tk.Text)
		if ex.Body != "" {
			text(c, ex.Body, design.SizeCaption, 400, tk.Muted)
		}
	})
	a.options(c, tk, ex)
}

// shSpell shows a sentence with the word cut to its first letter, and asks
// for the whole word. The sentence carries the meaning; the letter carries
// the spelling.
func (a *App) shSpell(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	ui.Column(c).Gap(10).Padding(18, 20).Radius(design.RadiusCard).
		Background(tk.Surface).Border(1, tk.Border).Children(func() {
		line := a.englishLine(c, tk, ex.Head, design.SizeHeadline, 600, tk.Text)
		_ = line
		if ex.Body != "" {
			text(c, ex.Body, design.SizeCaption, 400, tk.Muted)
		}
	})
	input := ui.TextInput(c, &a.sess.Typed).Height(58).PaddingX(16).
		Radius(design.RadiusField).FontSize(21).Placeholder("补全这个单词")
	input.Background(tk.Surface).Border(1, tk.Border)
	if a.sess.Phase != domain.PhaseAnswer {
		input.Disabled(true)
	}
	if input.Submitted() && a.sess.CanSubmit() {
		a.submit()
	}
}

// shType asks for the spelling. Typing is the hardest thing a lesson asks
// for, so the hint gives the part of speech and the sound, which is enough
// to write the word from and not enough to guess it.
func (a *App) shType(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	a.headword(c, tk, ex.Head, ex.Sub, ex.Say)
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
		line := a.englishLine(c, tk, ex.Head, design.SizeTitle, 700, tk.Text)
		_ = line
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			if ex.Body != "" {
				text(c, ex.Body, design.SizeCallout, 400, tk.Muted)
			}
			if ex.Say != "" {
				b, clicked := speakerButton(c, tk, 30)
				b.Label("再听一次")
				smallTip(c, tk, b, "再听一次 · R")
				if clicked {
					a.say(ex.Say)
				}
			}
		})
	})
	a.options(c, tk, ex)
}

// shBuild asks for a sentence from a bank of pieces.
//
// A piece does not appear in the line: it travels there. Clicking it in the
// bank throws it into its slot, clicking it in the line throws it back, and
// a piece already placed can be dragged into another place. The motion is
// the feedback: it says where the word went and that the page is a thing
// you can move.
func (a *App) shBuild(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess
	if a.buildKey != ex.ID {
		a.buildKey = ex.ID
		a.bankRects = map[string]ui.Rect{}
		a.builtRects = nil
		a.dragRects = nil
		a.dragActive = false
		a.dragFrom, a.dragTo = -1, -1
		a.fly = nil
	}

	text(c, ex.Head, design.SizeTitle, 700, tk.Text).LineHeight(1.28)

	// The line being built. It keeps its height when empty so the bank
	// below does not jump as the first piece lands: a slot you can see
	// waiting is an invitation, a gap that grows is a page moving under
	// your hand.
	line := ui.Row(c).Wrap().FillWidth().MinHeight(64).Gap(8).Padding(12).
		AlignContent(ui.Start).AlignItems(ui.Center).Radius(12)
	line.BorderWidth(1.5, 1.5, 1.5, 1.5).BorderColor(tk.Border).
		BorderStyle(ui.BorderDashed)
	a.lineRect = line.LayoutBounds()
	a.builtRects = a.builtRects[:0]

	line.Children(func() {
		for k, i := range s.Built {
			chip, clicked := tokenChip(c, tk, ex.Tokens[i], false, "built"+itoa(i))
			bounds := chip.LayoutBounds()
			a.builtRects = append(a.builtRects, bounds)

			// Dragging is read from the chip's own pointer stream. Asking
			// an element whether it is being dragged every frame makes the
			// toolkit treat every click as a drag, and the click stops
			// arriving; handling the press directly keeps both gestures
			// whole, and the click still comes from Clicked.
			chip.HandleInput(func(ev ui.InputEvent) bool {
				return a.chipInput(ev, k, i, chip)
			})
			if a.dragActive && a.dragKey == i {
				chip.Translate(a.dragDX, a.dragDY).Opacity(0.94)
			}

			// The piece that just landed gets one small nod, which is
			// what tells the eye where it went.
			if k == len(s.Built)-1 && !a.dragActive {
				pop := chip.Keyframes("land", []ui.Keyframe{
					{Value: 0.94},
					{At: 200 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
				}, ui.KeyframeOptions{Run: uint64(len(s.Built))})
				chip.Scale(pop, pop)
			}
			if clicked && s.Phase == domain.PhaseAnswer && !a.dragMoved {
				from := bounds
				to := a.bankRects["bank"+itoa(i)]
				if to.W <= 0 {
					to = ui.Rect{X: from.X, Y: from.Y + 120, W: from.W, H: from.H}
				}
				a.startFlight(ex.Tokens[i], from, to)
				s.ToggleToken(i)
			}
		}
		if len(s.Built) == 0 {
			text(c, "依次点击下面的词，排成一句话", design.SizeCallout, 400, tk.Faint)
		}
	})

	// A drag that ended this frame is applied after the line is walked,
	// so the slice is never changed under the loop that is reading it.
	// The slots it chooses from are the previous frame's, which are the
	// only ones that describe the whole line while it is being walked.
	if a.dragFrom >= 0 && a.dragTo >= 0 {
		a.applyDrag()
	}
	a.dragRects = append(a.dragRects[:0], a.builtRects...)

	ui.Column(c).Gap(8).Children(func() {
		text(c, "词片", design.SizeMicro, 600, tk.Faint).LetterSpacing(1)
		bank := ui.Row(c).Wrap().FillWidth().Gap(8).PaddingTop(2)
		bank.Children(func() {
			n := 0
			for i, tok := range ex.Tokens {
				if s.Appended(i) {
					continue
				}
				chip, clicked := tokenChip(c, tk, tok, true, "bank"+itoa(i))
				if a.bankRects == nil {
					a.bankRects = map[string]ui.Rect{}
				}
				a.bankRects["bank"+itoa(i)] = chip.LayoutBounds()
				stagger(chip, uint64(s.Done)*100+2, n)
				n++
				if clicked && s.Phase == domain.PhaseAnswer {
					from := chip.LayoutBounds()
					a.startFlight(tok, from, a.lineSlot(from))
					s.ToggleToken(i)
				}
			}
		})
	})
}

// tokenFlight is the chip crossing the page. The real chip is already in
// its place; this is the copy the eye follows, so the move reads as one
// piece being thrown rather than two pieces switching on.
type tokenFlight struct {
	Token string
	From  ui.Rect
	To    ui.Rect
	At    time.Time
}

// startFlight begins a chip's travel.
func (a *App) startFlight(token string, from, to ui.Rect) {
	if design.Still() || from.W <= 0 || to.W <= 0 {
		return
	}
	a.fly = &tokenFlight{Token: token, From: from, To: to, At: time.Now()}
}

// lineSlot is where the next piece will read in the line, from the line's
// last frame. It is an estimate, and the real chip lands under the flying
// one, so a few points of error are never seen.
func (a *App) lineSlot(from ui.Rect) ui.Rect {
	lr := a.lineRect
	if lr.W <= 0 || a.sess == nil {
		return ui.Rect{}
	}
	n := len(a.sess.Built)
	x := lr.X + 12 + float32(n)*(from.W+8)
	if maxX := lr.X + lr.W - 12 - from.W; x > maxX {
		x = maxX
	}
	y := lr.Y + (lr.H-from.H)/2
	if lr.H < from.H {
		y = lr.Y
	}
	return ui.Rect{X: x, Y: y, W: from.W, H: from.H}
}

// chipInput tracks one placed word through a press: a small movement is a
// click and leaves the word where it is, a real one is a drag and moves it
// to the slot it is let go over.
func (a *App) chipInput(ev ui.InputEvent, index, token int, chip ui.Element) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		a.pressKey = token
		a.pressX, a.pressY = ev.X, ev.Y
		a.pressSet = true
		return true
	case ui.InputPointerMove:
		if !a.pressSet || a.pressKey != token {
			return false
		}
		dx, dy := ev.X-a.pressX, ev.Y-a.pressY
		if !a.dragActive && abs32(dx)+abs32(dy) > 4 {
			a.dragActive = true
			a.dragKey = token
			a.dragIndex = index
			a.dragMoved = true
		}
		if a.dragActive && a.dragKey == token {
			a.dragDX, a.dragDY = dx, dy
		}
		return true
	case ui.InputPointerUp:
		if a.dragActive && a.dragKey == token {
			a.finishDrag()
		}
		a.pressSet = false
		a.pressKey = -1
		return true
	}
	return false
}

// finishDrag picks the slot nearest the pointer when the chip is let go.
// It works from the rects the last frame laid out: the pointer's release is
// not a frame, so the element it started on is no longer valid here.
func (a *App) finishDrag() {
	if a.dragIndex < 0 || a.dragIndex >= len(a.dragRects) {
		a.dragActive = false
		a.dragDX, a.dragDY = 0, 0
		return
	}
	home := a.dragRects[a.dragIndex]
	center := home.X + home.W/2 + a.dragDX
	best, bestDist := a.dragIndex, float32(1<<20)
	for j, r := range a.dragRects {
		if r.W <= 0 {
			continue
		}
		d := abs32(r.X + r.W/2 - center)
		if d < bestDist {
			bestDist, best = d, j
		}
	}
	a.dragFrom, a.dragTo = a.dragIndex, best
	a.dragActive = false
	a.dragDX, a.dragDY = 0, 0
}

// applyDrag moves the dragged piece to the slot it was dropped in.
func (a *App) applyDrag() {
	from, to := a.dragFrom, a.dragTo
	a.dragFrom, a.dragTo = -1, -1
	built := a.sess.Built
	if from < 0 || from >= len(built) || to < 0 || to >= len(built) || from == to {
		a.dragMoved = false
		return
	}
	tok := built[from]
	built = append(built[:from], built[from+1:]...)
	built = append(built, 0)
	copy(built[to+1:], built[to:])
	built[to] = tok
	a.sess.Built = built
	// The gesture has been spent on the move, not on taking the piece out.
	a.dragMoved = false
}

// flyLayer draws the chip in the air.
func (a *App) flyLayer(c *ui.Context, tk design.Palette) {
	f := a.fly
	if f == nil {
		return
	}
	const duration = 320 * time.Millisecond
	el := time.Since(f.At)
	if el >= duration {
		a.fly = nil
		return
	}
	c.AnimationFrame()
	t := float32(el) / float32(duration)
	// Smoothstep: the piece leaves and arrives without a visible start or
	// stop. The small arc lifts it over the page rather than sliding it.
	e := t * t * (3 - 2*t)
	x := f.From.X + (f.To.X-f.From.X)*e
	y := f.From.Y + (f.To.Y-f.From.Y)*e - 16*float32(math.Sin(math.Pi*float64(e)))
	scale := 1.04 - 0.04*e

	w, h := max(40, f.From.W), max(36, f.From.H)
	ui.Overlay(c, func() {
		box := ui.Box(c).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(10).Center().PassThrough()
		box.Background(tk.Raised).Border(1, tk.BorderStrong).Scale(scale, scale)
		box.Shadow(0, 10, 26, -8, ui.RGBA(0, 0, 0, 0.28))
		box.Children(func() {
			text(c, f.Token, design.SizeBody, 500, tk.Text)
		})
	})
}

// abs32 is a distance, unsigned.
func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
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

		// One row per pair, not two columns. Two columns stack
		// independently, so a two-line meaning on the right moves every
		// meaning below it and the two sides stop lining up; a row keeps
		// each pair on one line of the board, however long its text is.
		board := ui.Column(c).FillWidth().Gap(8)
		design.Enter(c, board, "board", ui.Pose{Y: 10, Fade: 1}, design.Settle)
		board.Children(func() {
			for i := range ex.Pairs {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
					lt, left := optionN(c, tk, "l"+itoa(i), ex.Pairs[i].Left, "", matchState(c, s, ex, 0, i), 58, i+1)
					lt.Grow(1).Basis(0)
					if left && s.Phase == domain.PhaseAnswer {
						s.MatchPick(0, i)
						a.checkMatch()
					}
					rt, right := optionN(c, tk, "r"+itoa(i), ex.Pairs[domain.PairAt(ex, 1, i)].Right, "", matchState(c, s, ex, 1, i), 58, i+5)
					rt.Grow(1).Basis(0)
					if right && s.Phase == domain.PhaseAnswer {
						s.MatchPick(1, i)
						a.checkMatch()
					}
				})
			}
		})

		// The rule sits under the board, where the fingers are: a board
		// that judges itself has no button to press, so the line under it
		// is the only instruction left.
		if s.Phase == domain.PhaseAnswer && !complete {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				text(c, "点一个词，再点它的意思", design.SizeMicro, 400, tk.Faint)
			})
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

// tokenChip is one piece of a sentence, in the bank or on the line. The key
// follows the token, not the slot, so a piece keeps its identity — and its
// movement — when the order changes under a drag.
func tokenChip(c *ui.Context, tk design.Palette, label string, bank bool, key string) (ui.Element, bool) {
	b := ui.ButtonBase(c).Key(key).Height(40).PaddingX(14).
		Radius(10).Row().AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer)
	// A button with no handler of its own is clicked but never pressed:
	// the toolkit hands the press to the nearest element that handles
	// input. The empty handler makes the chip that element, which is what
	// lets a drag follow Pressed while a click still reads Clicked.
	b.OnClick(func() {})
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
				keyHint(c, tk, []string{"空格"}, "继续")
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
				_ = btn
				keyHint(c, tk, []string{"空格"}, "继续")
			case canPick(ex.Kind):
				// The choice is the answer, so there is nothing to press
				// down here. The hint that used to live under the options
				// is gone too: the number badges on the tiles say the same
				// thing more quietly.
			case ex.Kind == domain.KindMatch:
				// A board judges itself the moment the last pair lands, so
				// a button here would be a control that is never
				// pressable. The rule for it lives under the board.
			default:
				if _, clicked := primary(c, tk, "检查", s.CanSubmit()); clicked {
					a.submit()
				}
				if ex.Kind == domain.KindTypeEN || ex.Kind == domain.KindSpell {
					keyHint(c, tk, []string{"回车"}, "检查")
				} else {
					keyHint(c, tk, []string{"空格"}, "检查")
				}
			}
		})
	})
	a.keys(c, ex)
}

// exitSheet is the pause before leaving a lesson. It says what is at stake,
// offers the way back, and makes the exit a deliberate second tap.
func (a *App) exitSheet(c *ui.Context, tk design.Palette) {
	if !a.exitAsk {
		return
	}
	ui.Overlay(c, func() {
		back := ui.Box(c).Fill().Background(ui.RGBA(0, 0, 0, 0.34))
		back.OnClick(func() { a.exitAsk = false })
	})
	ui.Overlay(c, func() {
		ui.Box(c).Fill().Center().Children(func() {
			card := ui.Column(c).Width(380).Padding(24).Gap(16).
				Radius(design.RadiusPanel).Background(tk.Surface)
			if tk.Dark {
				card.Shadow(0, 24, 60, -16, ui.RGBA(0, 0, 0, 0.8))
			} else {
				card.Shadow(0, 22, 50, -18, ui.RGBA(0, 0, 0, 0.34))
			}
			card.OnClick(func() {})
			design.Enter(c, card, "exit", ui.Pose{Y: 22, Scale: 0.92, Fade: 1}, design.Thrown)
			card.Children(func() {
				ui.Box(c).Size(52, 52).Radius(26).Center().
					Background(tk.ErrorTint).Children(func() {
					ui.Icon(c, lucide.AlertTriangle()).FontSize(24).TextColor(tk.Error)
				})
				ui.Column(c).Gap(6).Children(func() {
					text(c, "要离开这一课吗？", design.SizeHeadline, 700, tk.Text).TextAlign(ui.Center)
					text(c, "这一课还没完成，退出会丢失本课的进度。已经答过的题会留下，下次可以从头再来。",
						design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
				})
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					back, _ := quiet(c, tk, "继续学")
					back.Grow(1)
					if back.Clicked() {
						a.exitAsk = false
					}
					out, clicked := filledAt(c, tk, "退出本课", tk.Error, 44)
					out.Grow(1)
					if clicked {
						a.exitAsk = false
						sfx.Click()
						a.leaveLesson()
					}
				})
			})
		})
	})
}

// canPick reports whether a kind is answered by tapping one option, which is
// also the set of kinds the number keys answer.
func canPick(k domain.Kind) bool {
	switch k {
	case domain.KindChooseZH, domain.KindChooseEN, domain.KindListen,
		domain.KindFill, domain.KindSentenceZH, domain.KindOdd:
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
		a.finishNext = true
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
	// The exit sheet owns the keyboard while it is up. Escape goes back to
	// the lesson, which is the safe half of the choice.
	if a.exitAsk {
		if c.Shortcut(0, ui.KeyEscape) {
			a.exitAsk = false
		}
		return
	}
	// R says the question again from anywhere, the keyboard half of the
	// speaker. It steps aside while a field takes text, which is the one
	// place a letter means the letter.
	if !c.FocusTakesText() && ex.Say != "" && c.Shortcut(0, ui.KeyR) {
		a.say(ex.Say)
	}
	// A field that takes text keeps Space and Enter for itself while the
	// answer is being written. After the verdict it is disabled, and the
	// key that continues must work again: a learner who pressed Enter to
	// check should not have to reach for the mouse to go on.
	if s.Phase == domain.PhaseAnswer && c.FocusTakesText() {
		return
	}
	if s.Phase == domain.PhaseFeedback {
		// Enter both checks a typed answer and continues past a verdict.
		// When the answer landed during this very frame, the key belongs
		// to the answer: the verdict gets its frame. KeyDown is used here
		// because the text field that took the answer may still hold the
		// focus, and a focused field can swallow the shortcut that Space
		// would otherwise fire.
		answeredNow := len(s.Answers) > 0 && s.Answers[len(s.Answers)-1].At.After(a.frameAt)
		if !answeredNow && (c.KeyDown(ui.KeySpace) || c.KeyDown(ui.KeyEnter)) {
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
							if _, ok := speakerButton(c, tk, 24); ok {
								a.say(ex.Say)
							}
						}
					})
				}
				// The meaning a learner should have had in mind, in the
				// one word the dictionary leads with. It is the missing
				// piece after a miss and a small confirmation after a
				// hit, so it belongs to both verdicts.
				if g := verdictGloss(ex); g != "" {
					text(c, g, design.SizeCaption, 400, tk.Muted).SingleLine().NoWrap()
				}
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

// verdictGloss is the word's leading meaning, for the kinds whose answer
// is in English. A Chinese answer already carries the meaning, and a board
// has no single word to gloss.
func verdictGloss(ex domain.Exercise) string {
	switch ex.Kind {
	case domain.KindIntro, domain.KindChooseZH, domain.KindSentenceZH, domain.KindMatch,
		domain.KindOdd:
		return ""
	}
	if ex.WordID == "" {
		return ""
	}
	w := domain.MustWord(ex.WordID)
	if w.ZH == "" || w.ZH == answerLine(ex) {
		return ""
	}
	return w.Gloss()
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
