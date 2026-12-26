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
	a.resetDeck()
	a.run = 0
	a.runAt = time.Time{}
	a.matchAt = time.Time{}
	a.lookupOn = false
	a.lookupH = 0
	a.exitAsk = false
	a.exiting = false
	a.finishNext = false
	a.saveEvery = 0
	a.buildKey = ""
	a.pendingToggle = -1
	a.dragActive = false
	a.bankPress, a.bankActive, a.bankMoved = false, false, false
	a.bankKey, a.bankDrop = -1, -1
	a.advanceHeld = false
	a.studyMark = now
	a.studySpent = 0
	a.returnTo = a.screen
	a.xpAtStart = a.Prog.XP
	a.newAtStart = nil
	for _, id := range a.sess.Words() {
		if a.Prog.Card(id).State == domain.StateNew {
			a.newAtStart = append(a.newAtStart, id)
		}
	}
	// The first word waits for the page to arrive. Speaking it while the
	// lesson is still sliding in made the voice run ahead of the question:
	// the learner heard a word before seeing the screen it belongs to.
	a.speakAt = now.Add(300 * time.Millisecond)
}

// pumpSpeech speaks the first question of a run once its page has arrived.
// The page asks for another frame while the wait is still running, so a
// still window does not starve the voice.
func (a *App) pumpSpeech(c *ui.Context) {
	if a.speakAt.IsZero() {
		return
	}
	if now := time.Now(); now.Before(a.speakAt) {
		c.After(time.Until(a.speakAt))
		return
	}
	a.speakAt = time.Time{}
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
		// A board answers four words at once: Recorded holds one answer
		// per pair, so each of them moves its own card.
		for _, one := range s.Recorded {
			a.Prog.RecordAnswer(one, one.At)
		}
		a.saveEvery++
		if a.saveEvery >= 8 {
			a.save()
		}
	}
	_ = ans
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
	a.speakAt = time.Time{}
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
	// A finished lesson, a passed placement test or a typing set lights the
	// flame. A review is a sitting but not a new day's work, and a failed
	// placement test is not a completion, so neither counts.
	if !s.Test && s.LessonID != "review" && (!s.Jump || passedJump) {
		a.Prog.CompleteDay(now)
	}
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
		Spent:     s.Elapsed(now),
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
	a.knowAt = time.Time{}
	a.knowWord, a.knowHead = "", ""
	a.speakAt = time.Time{}
	a.jump = nil
	a.exitAsk = false
	a.resetDeck()
}

// bankStudy folds the minutes since the last checkpoint into the profile.
// It is called on every save, so quitting mid-lesson loses nothing.
func (a *App) bankStudy() {
	if a.studyMark.IsZero() {
		return
	}
	d := time.Since(a.studyMark)
	// A gap longer than five minutes is a break, not study: the clock runs
	// while a question is on screen, and a learner who walked away should
	// not come back to an hour on the board.
	d = min(d, 5*time.Minute)
	if d > 0 {
		if left := 3*time.Hour - a.studySpent; left > 0 {
			d = min(d, left)
			a.Prog.AddStudy(d)
			a.studySpent += d
		}
	}
	a.studyMark = time.Now()
}

// lesson is the whole window while a run is on.
func (a *App) lesson(c *ui.Context, tk design.Palette) {
	s := a.sess
	if s == nil {
		return
	}
	a.knownStep(c)
	a.pumpSpeech(c)
	root := ui.Column(c).Fill().Background(tk.Bg)
	if a.exiting {
		// Leaving contracts the page towards its middle, the way a sheet
		// is pulled away: two builds, so the first pose is home and the
		// second is the animation the compositor runs.
		started := ui.Local(root, "contract", func() bool { return false })
		if started != nil && !*started {
			root.AnimatePose(ui.Pose{}, design.Instant)
			*started = true
			c.Invalidate()
		} else {
			root.AnimatePose(ui.Pose{Y: -10, Scale: 0.94, Fade: 1},
				ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut})
		}
	}
	root.Children(func() {
		// A run builds its own window, so the festival layers are put on
		// here as well: the string under the bar, the snow over the page,
		// and the sheets above both.
		if tk.Festive {
			festiveGarland(c, tk, titleBarHeight(c))
		}
		a.lessonBar(c, tk, s)
		a.question(c, tk)
		a.foot(c, tk)
		if tk.Festive {
			festiveSnow(c, tk)
			festiveFrame(c)
		}
		a.runToast(c, tk)
		a.knownOverlay(c, tk)
		a.exitSheet(c, tk)
	})
}

// lessonBar is the top of a run: a way out, how much is left, and nothing
// else. A lesson is not a place to browse from.
func (a *App) lessonBar(c *ui.Context, tk design.Palette, s *domain.Session) {
	tb := c.TitleBar()
	height := titleBarHeight(c)
	ui.Row(c).Height(height).Shrink(0).Padding(0, 20, 0, max(tb.Left, 78)+4).
		AlignItems(ui.Center).Gap(14).DragWindow().Children(func() {
		close, clicked := iconButton(c, tk, lucide.X(), 18, 36, tk.Muted)
		// An icon has no text to read, so it names itself for a screen
		// reader and for anything else that has to find it.
		close.Label("关闭课时")
		smallTip(c, tk, close, "关闭课时")
		if clicked {
			// Only a learner who has already answered something has
			// progress to lose; before that, closing is just closing, and
			// the page contracts away without asking.
			if s.Correct+s.Wrong >= 3 {
				a.exitAsk = true
				a.exitShownAt = time.Now()
			} else {
				a.beginExit(c)
			}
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
	// A spelling question that just arrived takes the keyboard, so a learner
	// answering by hand never has to reach for the pointer between cards:
	// type, press 回车 for the verdict, press Space to continue, and the next
	// field is already waiting.
	if ex.Kind == domain.KindTypeEN && s.Phase == domain.PhaseAnswer {
		key := ex.ID + ":" + itoa(len(s.Answers))
		if a.typeAsked != key {
			a.typeAsked = key
			a.typeFocus = true
		}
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
			head := text(c, word, design.SizeDisplay, 700, tk.Text).LineHeight(1.05)
			if tk.Sketch {
				// The word itself is set by hand in the sketch theme.
				head = head.Font("Bradley Hand")
			}
			a.hoverWord(c, tk, word, "head:"+word, head)
			if say != "" {
				spk, ok := speakerButton(c, tk, 40)
				spk.Label("听发音")
				smallTip(c, tk, spk, "听发音 · R")
				if ok {
					a.say(say)
				}
			}
		})
		if tk.Sketch {
			// A terracotta squiggle ruled under the headword instead of a
			// straight underline.
			ui.Image(c, sketchSquiggle).Size(min(168, max(96, float32(len([]rune(word)))*26)), 15).
				TextColor(tk.Accent).Opacity(0.75).IgnoreInput(true)
		}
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
func (a *App) hoverShown(c *ui.Context, key string, hit domain.Hit) {
	if a.Voice == nil || !a.Prog.Settings.SpeakOnHover() {
		return
	}
	now := time.Now()
	if a.hoverKey != key {
		a.hoverKey, a.hoverAt, a.hoverSaid = key, now, ""
	}
	// Reading a word aloud is a response to resting on it, not to crossing
	// it. The pointer has to stay for a moment before the app speaks.
	const intent = 300 * time.Millisecond
	if now.Sub(a.hoverAt) < intent {
		c.After(time.Until(a.hoverAt.Add(intent)) + time.Millisecond)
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
func (a *App) hoverWord(c *ui.Context, tk design.Palette, token, key string, e ui.Element) ui.Element {
	hit, ok := domain.Resolve(token)
	if !ok || hit.Word.EN == "" {
		return e
	}
	return a.hoverHit(c, tk, hit, key, e)
}

// clickWord is the word target for a long article. The card opens on a tap,
// never on hover: in a passage of thousands of words a hover target under
// every word means a hit test and a scheduled speech on every pointer move,
// which is what made 全部文章 stutter. A click is deliberate, so the card
// can also stay open until the reader taps elsewhere.
func (a *App) clickWord(c *ui.Context, tk design.Palette, token, key string, e ui.Element) ui.Element {
	hit, ok := domain.Resolve(token)
	if !ok || hit.Word.EN == "" {
		return e
	}
	return a.clickHit(c, tk, hit, key, e)
}

// clickHit hangs a lookup off a word that opens when the word is clicked.
// The word first takes a soft accent wash and the hand cursor, so it reads
// as something to press before anything happens; the card itself stays
// closed until the press. In every other respect it follows hoverHit: the
// same screens can be looked up in, the same one word stays marked, and the
// same card is drawn.
func (a *App) clickHit(c *ui.Context, tk design.Palette, hit domain.Hit, key string, e ui.Element) ui.Element {
	if a.sess == nil && !a.dictAll && !a.findOpen {
		switch a.screen {
		case ScreenListening:
			if a.listenText == listenTextBlur {
				return e
			}
		case ScreenReading:
			if a.readView != 1 || !a.readLessonLoaded {
				return e
			}
		case ScreenCourse:
			if a.courseView != 1 || !a.courseLessonLoaded {
				return e
			}
		default:
			return e
		}
	}
	open := a.lookupOn && a.lookupClick && a.lookupKey == key
	wash := ui.Transparent
	if open {
		wash = withAlpha(tk.Accent, 0.24)
	} else if e.Hovered() {
		wash = withAlpha(tk.Accent, 0.14)
	}
	e = e.Cursor(ui.CursorPointer).Radius(5).
		Background(e.AnimateColor("word-wash", wash, design.Cross))
	if open {
		e = a.emphasize(e, tk)
	}
	if e.Clicked() {
		// Tapping the marked word again puts the card away.
		if a.lookupOn && a.lookupClick && a.lookupKey == key {
			a.lookupOn, a.lookupClick = false, false
			a.hoverKey, a.hoverSaid = "", ""
		} else {
			a.lookupOn, a.lookupClick = true, true
			a.lookupHit, a.lookupKey = hit, key
			a.lookupAnchor = e.Bounds()
			a.lookupUntil = time.Now().Add(6 * time.Second)
			a.hoverKey, a.hoverSaid = "", ""
			if a.Voice != nil && a.Prog.Settings.SpeakOnHover() {
				a.Voice.Say(hit.Display)
			}
		}
		c.Invalidate()
	}
	return e
}

// englishLineClickLead is the long-article line: the same wrapped prose,
// with each word a tap target rather than a hover target.
func (a *App) englishLineClickLead(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key string, leading float32) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(size * 0.28)
	row.Children(func() {
		fields := strings.Fields(s)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				span := strings.Join(fields[i:i+n], " ")
				w := text(c, span, size, weight, col).LineHeight(leading).
					Key(key + ":fw" + itoa(i))
				a.clickHit(c, tk, hit, key+":"+itoa(i), w)
				i += n
				continue
			}
			w := text(c, fields[i], size, weight, col).LineHeight(leading).
				Key(key + ":fw" + itoa(i))
			a.clickWord(c, tk, fields[i], key+":"+itoa(i), w)
			i++
		}
	})
	return row
}

// hoverHit is hoverWord for an entry already resolved, which a phrase is:
// its card belongs to three words at once and cannot be looked up from one.
func (a *App) hoverHit(c *ui.Context, tk design.Palette, hit domain.Hit, key string, e ui.Element) ui.Element {
	// Lookups belong to a lesson, to the whole word list, and to the
	// listening player while its subtitles are readable. A blurred line is
	// practice at hearing, not reading, so it is not a target.
	if a.sess == nil && !a.dictAll && !a.findOpen {
		switch a.screen {
		case ScreenListening:
			// A blurred line is practice at hearing, not reading. The whole
			// article view is plain prose with every word a target, whether
			// or not the graded word colours are switched on.
			if a.listenText == listenTextBlur {
				return e
			}
			if a.listenText != listenTextAll && !a.Prog.Settings.ListenLookup {
				return e
			}
		case ScreenReading:
			if a.readView != 1 || !a.readLessonLoaded {
				return e
			}
		case ScreenCourse:
			if a.courseView != 1 || !a.courseLessonLoaded {
				return e
			}
		default:
			return e
		}
	}
	now := time.Now()
	if e.Hovered() {
		a.lookupOn = true
		a.lookupHit = hit
		a.lookupKey = key
		a.lookupAnchor = e.Bounds()
		a.lookupUntil = now.Add(220 * time.Millisecond)
		a.hoverShown(c, key, hit)
		return a.emphasize(e, tk)
	}
	// The word stays marked while its card is open, so the card and the
	// word it belongs to are read as one thing even after the pointer has
	// moved down into the card. Only that one occurrence is marked: the
	// same word elsewhere in the sentence is a different word to point at.
	if a.lookupOn && a.lookupKey == key && now.Before(a.lookupUntil) {
		return a.emphasize(e, tk)
	}
	if a.hoverKey == key {
		a.hoverKey, a.hoverSaid = "", ""
	}
	return e
}

// emphasize is the mark on the word being looked up: the one warm colour
// in a sentence. It changes only the colour; an underline adds a second
// edge to a line of text and makes a quiet mark look like a link.
func (a *App) emphasize(e ui.Element, tk design.Palette) ui.Element {
	return e.TextColor(tk.Warm)
}

// lookupLayer draws the lookup card over whatever page is showing. It is
// built below the word by default, can be entered by the pointer without
// vanishing, and closes only after the pointer has left both the word and
// the card.
//
// The layer itself is built on every frame, even with no card in it: a card
// that is no longer asked for then leaves with its own exit transition,
// which the compositor runs as a single copy. Closing it by rebuilding a
// shrinking card every frame was what made the retreat stutter.
func (a *App) lookupLayer(c *ui.Context, tk design.Palette) {
	ui.Overlay(c, func() {
		// Looking a word up belongs to learning, and to the example
		// sentences of the whole word list. A card left over from a lesson
		// is cleared when neither is on screen.
		if !a.lookupOn || a.lookupHit.Word.EN == "" {
			return
		}
		if a.sess == nil && !a.dictAll && !a.findOpen && a.screen != ScreenListening &&
			!(a.screen == ScreenReading && a.readView == 1) &&
			!(a.screen == ScreenCourse && a.courseView == 1) {
			a.lookupOn = false
			a.hoverKey, a.hoverSaid = "", ""
			return
		}
		now := time.Now()
		if a.lookupClick && c.Shortcut(0, ui.KeyEscape) {
			a.lookupOn, a.lookupClick = false, false
			return
		}
		if !now.Before(a.lookupUntil) {
			// The pointer has left the word and the card for the whole
			// grace period. Not building the card lets its exit copy
			// retreat on its own.
			a.lookupOn = false
			a.hoverKey, a.hoverSaid = "", ""
			return
		}
		// A frame when the grace runs out, so a still pointer cannot leave
		// the card on screen: a still pointer sends no events to notice it.
		c.After(time.Until(a.lookupUntil) + time.Millisecond)

		// A click-opened card is dismissed by pressing anywhere else on the
		// page. The catcher is built only while such a card is up, and the
		// card below is drawn after it, so the card itself stays clickable.
		if a.lookupClick {
			catch := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Key("lookup-catch")
			if catch.Clicked() {
				a.lookupOn, a.lookupClick = false, false
				a.hoverKey, a.hoverSaid = "", ""
				return
			}
		}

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
		// coming out of the word rather than as a panel being switched on;
		// its exit runs the same short retreat over one compositor copy.
		card.Transition(design.ExitTransition(design.CardPose))
		design.CardEnter(c, card, "lookup·"+a.lookupHit.Display)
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
			hairline(c, tk)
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
func (a *App) englishLine(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key string) ui.Element {
	return a.englishLineAt(c, tk, s, size, weight, col, key, true)
}

// englishLineTarget is englishLine with the question's own word marked in
// the warm accent. A sentence question is about one word in a sentence, and
// seeing which word is being asked keeps the learner reading for meaning
// instead of guessing which word the question came from.
func (a *App) englishLineTarget(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key, target string) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(size * 0.28)
	row.Children(func() {
		fields := strings.Fields(s)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				span := strings.Join(fields[i:i+n], " ")
				mark := false
				for _, f := range fields[i : i+n] {
					if domain.TokenMatchesWord(f, target) {
						mark = true
						break
					}
				}
				w := text(c, span, size, weight, col).LineHeight(design.Leading(size))
				if mark {
					w = w.TextColor(tk.Warm)
				}
				a.hoverHit(c, tk, hit, key+":"+itoa(i), w)
				i += n
				continue
			}
			w := text(c, fields[i], size, weight, col).LineHeight(design.Leading(size))
			if domain.TokenMatchesWord(fields[i], target) {
				w = w.TextColor(tk.Warm)
			}
			a.hoverWord(c, tk, fields[i], key+":"+itoa(i), w)
			i++
		}
	})
	return row
}

// englishLineLead is englishLine with a chosen line height, for long
// paragraphs of prose where the measure of the lines is part of the reading.
func (a *App) englishLineLead(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key string, leading float32) ui.Element {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(size * 0.28)
	row.Children(func() {
		fields := strings.Fields(s)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				span := strings.Join(fields[i:i+n], " ")
				w := text(c, span, size, weight, col).LineHeight(leading)
				a.hoverHit(c, tk, hit, key+":"+itoa(i), w)
				i += n
				continue
			}
			w := text(c, fields[i], size, weight, col).LineHeight(leading)
			a.hoverWord(c, tk, fields[i], key+":"+itoa(i), w)
			i++
		}
	})
	return row
}

// englishLineOne is the same line cut to a single row, for a list where a
// wrapped sentence would change the height of the row it sits in. The
// words are still separate targets, so the example stays a thing to look
// words up in.
func (a *App) englishLineOne(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key string) ui.Element {
	return a.englishLineAt(c, tk, s, size, weight, col, key, false)
}

func (a *App) englishLineAt(c *ui.Context, tk design.Palette, s string, size float32, weight int, col ui.Color, key string, wrap bool) ui.Element {
	row := ui.Row(c).FillWidth().Gap(size * 0.28)
	if wrap {
		row = row.Wrap().AlignItems(ui.Start).AlignContent(ui.Start)
	} else {
		row = row.AlignItems(ui.Center).Clip()
	}
	row.Children(func() {
		fields := strings.Fields(s)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				span := strings.Join(fields[i:i+n], " ")
				w := text(c, span, size, weight, col).LineHeight(design.Leading(size))
				a.hoverHit(c, tk, hit, key+":"+itoa(i), w)
				i += n
				continue
			}
			w := text(c, fields[i], size, weight, col).LineHeight(design.Leading(size))
			a.hoverWord(c, tk, fields[i], key+":"+itoa(i), w)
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
	info := ui.Column(c).Gap(12).Padding(18).Radius(design.RadiusCard).Background(tk.Surface).
		Border(1, tk.Border)
	info = skFrame(info, tk, 15)
	info.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			pill(c, tk, w.POS, nil, tk.Muted, tk.Raised)
			text(c, w.ZH, design.SizeHeadline, 600, tk.Text)
		})
		if w.Example != "" {
			ui.Column(c).Gap(4).Children(func() {
				a.englishLine(c, tk, w.Example, design.SizeBody, 400, tk.Text, "intro:"+ex.ID)
				text(c, w.ExampleZH, design.SizeCaption, 400, tk.Muted)
			})
		}
		if a.Prog.Settings.StudyNotesOn() {
			a.studyNotes(c, tk, w, domain.StudyOf(w))
		}
	})
}

// studyNotes is the part of an introduction that goes beyond the one
// meaning: how the word is said in beats, what it is built from, its family
// and the words it is easily confused with. Every line is optional; a word
// with nothing more to say keeps the plain card. It reads as a small
// reference table under the example, so the extras are there to be taken
// when wanted and never compete with the meaning above them.
func (a *App) studyNotes(c *ui.Context, tk design.Palette, w domain.Word, st domain.Study) {
	if len(st.Syllables) <= 1 && len(st.Parts) < 2 && len(st.Family) == 0 &&
		len(st.Similar) == 0 && len(st.Phrases) == 0 {
		return
	}
	hairline(c, tk)
	ui.Column(c).Gap(8).Children(func() {
		noteRow := func(label string, body func()) {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
				ui.Column(c).Width(34).Shrink(0).PaddingTop(2).Children(func() {
					text(c, label, design.SizeMicro, 600, tk.Faint).LetterSpacing(0.6)
				})
				ui.Column(c).Grow(1).Basis(0).Children(func() {
					body()
				})
			})
		}
		chips := func(words []domain.Word, extra func(domain.Word) string) {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, x := range words {
					label := x.EN
					if g := firstGloss(x.ZH); g != "" && extra == nil {
						label += "  " + g
					} else if extra != nil {
						label = extra(x)
					}
					chip(c, tk, label, nil, tk.Muted, tk.Well)
				}
			})
		}
		if len(st.Syllables) > 1 {
			noteRow("音节", func() {
				text(c, strings.Join(st.Syllables, " · "), design.SizeCaption, 500, tk.Text)
			})
		}
		if len(st.Parts) >= 2 {
			noteRow("拆解", func() {
				ui.Row(c).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
					for i, part := range st.Parts {
						if i > 0 {
							text(c, "+", design.SizeCaption, 400, tk.Faint)
						}
						text(c, part, design.SizeBody, 600, tk.Text)
					}
				})
			})
		}
		if len(st.Family) > 0 {
			noteRow("同根", func() { chips(st.Family, nil) })
		}
		if len(st.Similar) > 0 {
			noteRow("形近", func() { chips(st.Similar, nil) })
		}
		if len(st.Phrases) > 0 {
			noteRow("短语", func() { chips(st.Phrases, nil) })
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
	box = skFrame(box, tk, 15)
	box.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
			line := a.englishLineTarget(c, tk, ex.Head, design.SizeHeadline, 500, tk.Text, "sent:"+ex.ID, ex.WordID)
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

// shType asks for the spelling. Typing is the hardest thing a lesson asks
// for, so the hint gives the part of speech and the sound, which is enough
// to write the word from and not enough to guess it.
func (a *App) shType(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	// No voice on a spelling question: the answer is the spelling, and a
	// speaker beside the meaning hands it over. It comes back on the next
	// card, where the word is being met rather than recalled.
	a.headword(c, tk, ex.Head, ex.Sub, "")
	field := ui.Box(c).FillWidth().Height(58)
	field.Children(func() {
		input := ui.TextInput(c, &a.sess.Typed).FillWidth().Height(58).PaddingX(16).
			Radius(design.RadiusField).FontSize(21).Placeholder("用英文写出来")
		input.Background(tk.Surface).Border(1, tk.Border)
		input = skField(input, tk, design.RadiusField)
		// The field's own caret is a hard blink; the one drawn under this
		// one breathes, so a learner typing sees a cursor that follows the
		// letters softly rather than a line snapping in and out.
		input.CaretWidth(0)
		if a.typeFocus {
			input.Focus()
			a.typeFocus = false
		}
		if a.sess.Phase != domain.PhaseAnswer {
			input.Disabled(true)
		}
		a.wantEnglish(input.Focused())
		if input.Submitted() && a.sess.CanSubmit() {
			a.submit()
		}
		a.typingCaret(c, tk, input, a.sess.Typed, 21, 16, 16, 26)
	})
}

// shFill asks for the word missing from a sentence.
//
// The sentence can be heard again. A gap in a sentence is a question about
// sound as much as about meaning, and a learner who read it wrong should be
// able to let the voice say it rather than guess from the shape of the words.
func (a *App) shFill(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	ui.Column(c).Gap(8).Children(func() {
		line := a.englishLine(c, tk, ex.Head, design.SizeTitle, 700, tk.Text, "fill:"+ex.ID)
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
// A tapped piece is placed at once, and settles where it will read with a
// short rise and fade: the line never reserves room for a word that has not
// been placed, and the word is never drawn somewhere it will not stay. The
// settle is keyed to the token, so only the piece that moved plays it — the
// rest of the row stands still.
func (a *App) shBuild(c *ui.Context, tk design.Palette, ex domain.Exercise) {
	s := a.sess
	if a.buildKey != ex.ID {
		a.buildKey = ex.ID
		a.buildEnter++
		a.builtRects = nil
		a.dragRects = nil
		a.dragActive = false
		a.dragFrom, a.dragTo = -1, -1
		a.pressSet, a.pressKey = false, -1
		a.pendingToggle = -1
		a.chipRun = map[int]uint64{}
		a.flyFrom = map[int]ui.Rect{}
		a.flyWait = map[int]bool{}
		a.flying = map[int]*flight{}
		a.landToken = -1
		a.bankRects = make([]ui.Rect, len(ex.Tokens))
		a.bankPress, a.bankActive, a.bankMoved = false, false, false
		a.bankKey, a.bankDrop = -1, -1
		a.bankDX, a.bankDY = 0, 0
		a.bankPaintX, a.bankPaintY = 0, 0
		a.dragMoved = false
		a.lineRect = ui.Rect{}
		a.reflow = map[int]*chipMove{}
		a.reflowNext = map[int]*chipMove{}
	}

	text(c, ex.Head, design.SizeTitle, 700, tk.Text).LineHeight(1.28)

	// The line being built: only as tall as what is in it, with no outlined
	// slot waiting for a word. Its height is kept at one chip even when
	// empty, so the bank below never jumps; an empty line is a hint, not a
	// hole.
	line := ui.Row(c).Wrap().FillWidth().MinHeight(40).Gap(8).
		AlignContent(ui.Start).AlignItems(ui.Center)
	a.builtRects = a.builtRects[:0]
	line.Children(func() {
		for k, i := range s.Built {
			tc, clicked := tokenChip(c, tk, ex.Tokens[i], false, "built"+itoa(i))
			bounds := tc.LayoutBounds()
			a.builtRects = append(a.builtRects, bounds)

			// Dragging is read from the chip's own pointer stream. Asking
			// an element whether it is being dragged every frame makes the
			// toolkit treat every click as a drag, and the click stops
			// arriving; handling the press directly keeps both gestures
			// whole, and the click still comes from Clicked.
			tc.HandleInput(func(ev ui.InputEvent) bool {
				return a.chipInput(ev, k, i)
			})
			if mv := a.reflow[i]; mv != nil && time.Since(mv.start) >= mv.dur {
				delete(a.reflow, i)
			}
			if _, pending := a.flyFrom[i]; pending {
				// A piece on its way into the line. A flight it may still be
				// in belongs to an older intent — the reader has already
				// asked for the next place — so the new one starts here.
				a.chipFly(c, tc, i, bounds)
			} else if f := a.flying[i]; f != nil {
				// A piece in the air is drawn by the frame that follows it,
				// not once by the frame that started it: the layout put it
				// at its destination, and every frame of the flight paints
				// it back along the way it came.
				a.flyPose(c, tc, i, f)
			} else if a.dragActive && a.dragKey != i {
				// The pieces between the one in hand and the slot it is over
				// step aside, so the line shows the order the drop would
				// make before the hand lets go. Each of them is one slot
				// wide, and the move is a spring rather than a jump, so the
				// row opens and closes instead of flickering.
				//
				// The same spring takes them back: when the hand returns over
				// the piece's own slot the target is zero, and the row closes
				// by easing rather than by snapping into place.
				if v := tc.AnimateTo("dragshift", a.dragShift(k), design.Snap); v != 0 {
					tc.Translate(v, 0)
				}
			} else if a.dragActive && a.dragKey == i {
				// Lift it, but do not scale it: the pointer's position
				// arrives in the chip's scaled axes, and a scale would make
				// the piece drift a little behind the hand.
				tc.Translate(a.dragDX, a.dragDY).Opacity(0.96).
					Shadow(0, 10, 24, -8, ui.RGBA(0, 0, 0, 0.35))
				a.dragBuiltX, a.dragBuiltY = a.dragDX, a.dragDY
			} else if a.landToken == i {
				// A piece that was just dropped is let down onto its slot
				// rather than teleported into it: it travels the rest of
				// the way from the pointer, which is where the hand left
				// it, and settles without a bounce, because a bounce in a
				// dense row reads as a collision.
				v := tc.Keyframes("land", []ui.Keyframe{
					{Value: 0},
					{At: 210 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
				}, ui.KeyframeOptions{Run: a.landRun})
				if v >= 1 {
					// The landing is over. Holding on to it would shadow
					// every later move of the same piece — putting it back
					// in the line would be drawn at rest instead of flying
					// up from the bank.
					a.landToken = -1
				}
				tc.Translate(a.landDX*(1-v), a.landDY*(1-v)).
					Shadow(0, 12*(1-v)+1, 26*(1-v)+6, -9,
						ui.RGBA(0, 0, 0, 0.30*(1-v)))
			} else if a.bankActive {
				// A piece dragged in from the bank makes room the same way a
				// dragged piece already in the line does: the pieces from the
				// drop onward step one slot over, so the line shows where the
				// word will land rather than tinting itself and drawing a
				// line through the words. A hand that leaves the line lets
				// the same spring close the gap again.
				target := float32(0)
				if a.bankDrop >= 0 {
					target = a.bankShift(k)
				}
				if v := tc.AnimateTo("bankshift", target, design.Snap); v != 0 {
					tc.Translate(v, 0)
				}
			} else if mv := a.reflow[i]; mv != nil && time.Since(mv.start) >= 0 {
				// The piece to the right of one just taken out steps over to
				// close the gap, starting from where it stood and easing into
				// its new place instead of appearing there.
				t := float32(time.Since(mv.start)) / float32(mv.dur)
				e := 1 - (1-t)*(1-t)*(1-t)
				tc.Translate(mv.dx*(1-e), mv.dy*(1-e))
				c.AnimationFrame()
			} else {
				// A piece flies to the place it will read in. The line lays
				// itself out around it on the first frame, so the flight
				// waits for that place rather than guessing at it; until it
				// is known the piece is simply not drawn, which is one frame
				// and reads as the piece having left the bank.
				a.chipFly(c, tc, i, bounds)
			}
			if clicked && s.Phase == domain.PhaseAnswer && !a.dragMoved && a.pendingToggle < 0 {
				// Taking a piece out changes the very slice this loop is
				// walking. The change waits until the walk is over; the
				// piece still leaves on this frame's click, from where it
				// was standing.
				a.pendingToggle = i
				if bounds.W > 0 {
					a.flySet(i, bounds)
					// The pieces after this one will close the gap on the
					// next layout; they start from where they stand now.
					a.shiftAfter(k, bounds)
				}
			}
		}
		if len(s.Built) == 0 {
			text(c, "点一下，或把词片拖进来，排成一句话", design.SizeCallout, 400, tk.Faint)
		}
	})

	// A drag that ended this frame is applied after the line is walked, so
	// the slice is never changed under the loop that is reading it. The
	// slots it chooses from are the previous frame's, which are the only
	// ones that describe the whole line while it is being walked.
	if a.dragFrom >= 0 && a.dragTo >= 0 {
		a.applyDrag()
	}
	if a.pendingToggle >= 0 {
		a.chipRun[a.pendingToggle]++
		// A piece taken back off the line is not also on its way into it.
		delete(a.flying, a.pendingToggle)
		s.ToggleToken(a.pendingToggle)
		a.pendingToggle = -1
	}
	a.dragRects = append(a.dragRects[:0], a.builtRects...)
	a.lineRect = line.LayoutBounds()

	placed := 0
	ui.Column(c).Gap(8).Children(func() {
		text(c, "词片", design.SizeMicro, 600, tk.Faint).LetterSpacing(1)
		bank := ui.Row(c).Wrap().FillWidth().Gap(8).PaddingTop(2)
		bank.Children(func() {
			for i, tok := range ex.Tokens {
				if s.Appended(i) {
					// The slot stays where it was. A word that is taken
					// leaves its place in the bank empty rather than pulling
					// every word after it forward, so the next tap lands
					// where the eye left it and putting the word back puts
					// it back where it began.
					slot := ui.Box(c).Key("slot"+itoa(i)).Height(40).PaddingX(14).
						Radius(10).Row().AlignItems(ui.Center).Justify(ui.Center).
						Border(1, ui.Transparent)
					slot.Children(func() { text(c, tok, design.SizeBody, 500, tk.Text) })
					if a.flyWait[i] {
						// The line cannot measure a piece on the frame it
						// arrives, so for that one frame the piece is still
						// drawn here, in the place it has not visibly left
						// yet. Without this the word blinked out of both
						// places for a frame before the flight began, which
						// is what made the move look cut rather than slid.
						slot.Background(tk.Raised).Border(1, tk.Border)
						slot = skFrame(slot, tk, 9)
					} else {
						slot.Opacity(0)
					}
					a.setBankRect(i, slot.LayoutBounds())
					placed++
					continue
				}
				dst := a.bankRect(i)
				tc, clicked := tokenChip(c, tk, tok, true, "bank"+itoa(i))
				// A word can be pulled off the bank without a click first:
				// the press itself starts the drag, and the piece lands in the
				// slot it is let go over. The tap still works for anyone who
				// prefers it.
				tc.HandleInput(func(ev ui.InputEvent) bool {
					return a.bankInput(ev, i)
				})
				if src, ok := a.flyFrom[i]; ok {
					// A piece coming back flies to the slot it left, which
					// is where the empty placeholder sat last frame. Both
					// ends are known here, so it leaves on this frame.
					if dst.W > 0 {
						a.flyBegin(c, i, src, dst)
					}
					delete(a.flyFrom, i)
				}
				if a.bankActive && a.bankKey == i {
					// The piece in hand is lifted from the bank and
					// follows the pointer into the line.
					tc.Translate(a.bankDX, a.bankDY).Opacity(0.96).
						Shadow(0, 10, 24, -8, ui.RGBA(0, 0, 0, 0.35))
					a.bankPaintX, a.bankPaintY = a.bankDX, a.bankDY
				} else if f := a.flying[i]; f != nil {
					a.flyPose(c, tc, i, f)
				} else if a.chipRun[i] == 0 {
					// The entrance is dealt by the token's own place, not by
					// how many pieces are still in the bank: taking one piece
					// out must not make the rest of the row deal itself again.
					stagger(tc, a.buildEnter, i)
				}
				if clicked && s.Phase == domain.PhaseAnswer && !a.bankMoved {
					src := tc.LayoutBounds()
					if src.W <= 0 {
						src = dst
					}
					a.flySet(i, src)
					a.chipRun[i]++
					s.ToggleToken(i)
				}
				a.setBankRect(i, tc.LayoutBounds())
			}
		})
		// When every piece is placed the line speaks for itself: a line of
		// advice under it only moved the bank down a row.
	})
	a.flushReflow(s)
	// A drag has already spent its gesture, and its click must not also take
	// the piece back out of the line. The flag is not cleared here: a click
	// can arrive a frame or two after the release, so it stays latched until
	// the next press on a piece starts a new gesture.
}

// flight is one piece on its way from where it was tapped to the place it
// will read in.
type flight struct {
	src, dst ui.Rect
	start    time.Time
	dur      time.Duration
}

// dragSlop is how far a press has to travel before it counts as a drag. It
// sits above the shake of a click, which is a pixel or two, and below any
// movement a hand makes on purpose: a piece that is being moved must never be
// read as a tap, because a tap puts it back in the bank.
const dragSlop = 3

// chipMove is a piece stepping over to close the gap another piece left. It
// starts at the distance the next layout will remove and eases to zero.
type chipMove struct {
	dx, dy float32
	start  time.Time
	dur    time.Duration
}

// flySet marks where a piece is coming from. A piece with a new journey is no
// longer landing, and a flight it was in the middle of is over: holding on to
// either would draw the piece at a place it has already left.
func (a *App) flySet(token int, src ui.Rect) {
	if a.flyFrom == nil {
		a.flyFrom = map[int]ui.Rect{}
	}
	if a.landToken == token {
		a.landToken = -1
	}
	delete(a.flying, token)
	a.flyFrom[token] = src
}

// chipFly sends a piece that has just been placed to its place in the line.
// The line has to be laid out once before the destination is known, so the
// first frame draws nothing and the flight begins on the next, exactly where
// the piece was standing.
func (a *App) chipFly(c *ui.Context, e ui.Element, token int, bounds ui.Rect) {
	src, ok := a.flyFrom[token]
	if !ok {
		return
	}
	if design.Still() || src.W <= 0 {
		delete(a.flyFrom, token)
		return
	}
	if bounds.W <= 0 {
		e.Opacity(0)
		a.flyWait[token] = true
		c.Invalidate()
		return
	}
	a.flyBegin(c, token, src, bounds)
	if f := a.flying[token]; f != nil {
		a.flyPose(c, e, token, f)
	}
}

// flyBegin puts a piece in the air between two places. The length of the
// flight follows the length of the move: a piece stepping one place should
// not take as long as one crossing the whole line. A nil context is a flight
// begun outside a frame, which needs no invalidation to be drawn.
func (a *App) flyBegin(c *ui.Context, token int, src, dst ui.Rect) {
	delete(a.flyFrom, token)
	delete(a.flyWait, token)
	if design.Still() || src.W <= 0 || dst.W <= 0 {
		return
	}
	dx, dy := src.X-dst.X, src.Y-dst.Y
	if abs32(dx) < 0.5 && abs32(dy) < 0.5 {
		return
	}
	if a.flying == nil {
		a.flying = map[int]*flight{}
	}
	dur := time.Duration(130+min(170, int((abs32(dx)+abs32(dy))*0.32))) * time.Millisecond
	// The clock is the wall clock, as it is for a lesson's minutes: the
	// flight is a state that ages, not a curve the toolkit keeps for us.
	a.flying[token] = &flight{src: src, dst: dst, start: time.Now(), dur: dur}
	if c != nil {
		c.Invalidate()
	}
}

// flyPose paints one frame of a flight, from the place it is coming from
// towards the place the layout already gave it, and ends the flight when it
// has landed. The pose is applied on every frame: an element only keeps a
// translation it is told about each time it is built, so a flight drawn once
// is a single frame of it and the piece then jumps to its destination.
func (a *App) flyPose(c *ui.Context, e ui.Element, token int, f *flight) {
	t := float32(time.Since(f.start)) / float32(max(f.dur, time.Millisecond))
	if t >= 1 {
		delete(a.flying, token)
		return
	}
	v := 1 - (1-t)*(1-t)*(1-t)
	dx, dy := f.src.X-f.dst.X, f.src.Y-f.dst.Y
	e.Translate(dx*(1-v), dy*(1-v)).
		Shadow(0, 14*(1-v)+2, 30*(1-v)+8, -10, ui.RGBA(0, 0, 0, 0.28*(1-v)))
	c.Invalidate()
}

// bankRect is where a token's cell sat last frame, in the bank or as the
// empty slot it left.
func (a *App) bankRect(i int) ui.Rect {
	if i < 0 || i >= len(a.bankRects) {
		return ui.Rect{}
	}
	return a.bankRects[i]
}

func (a *App) setBankRect(i int, r ui.Rect) {
	if i < 0 {
		return
	}
	for len(a.bankRects) <= i {
		a.bankRects = append(a.bankRects, ui.Rect{})
	}
	a.bankRects[i] = r
}

// chipInput tracks one placed word through a press: a small movement is a
// click and leaves the word where it is, a real one is a drag and moves it
// to the slot it is let go over.
func (a *App) chipInput(ev ui.InputEvent, index, token int) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		a.pressKey = token
		a.pressX, a.pressY = ev.X, ev.Y
		a.dragBuiltX, a.dragBuiltY = 0, 0
		a.pressSet = true
		// A new press is a new gesture: until it moves, a release is a tap.
		a.dragMoved = false
		return true
	case ui.InputPointerMove:
		if !a.pressSet || a.pressKey != token {
			return false
		}
		// The pointer's local position is measured against the chip as the
		// last frame painted it, which already moved by the drag. Adding
		// that painted move back gives the distance from where the press
		// began; using the newest move instead makes the piece run ahead
		// when several events arrive before a frame.
		gx, gy := ev.X+a.dragBuiltX, ev.Y+a.dragBuiltY
		dx, dy := gx-a.pressX, gy-a.pressY
		if !a.dragActive && abs32(dx)+abs32(dy) > dragSlop {
			a.dragActive = true
			a.dragKey = token
			a.dragIndex = index
			a.dropAt = index
			a.dragMoved = true
		}
		if a.dragActive && a.dragKey == token {
			a.dragDX, a.dragDY = dx, dy
			a.dropAt = a.dropIndex()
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

// bankInput tracks a piece pulled from the word bank. Unlike a placed piece,
// there is no slot to reorder: the piece is not in the line yet, and the
// gesture's job is to choose where it joins it.
func (a *App) bankInput(ev ui.InputEvent, token int) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		r := a.bankRect(token)
		a.bankPress = true
		a.bankKey = token
		a.bankAbsX = r.X + ev.X
		a.bankAbsY = r.Y + ev.Y
		a.bankX, a.bankY = ev.X, ev.Y
		a.bankDX, a.bankDY = 0, 0
		a.bankPaintX, a.bankPaintY = 0, 0
		a.bankMoved = false
		a.bankDrop = -1
		return true
	case ui.InputPointerMove:
		if !a.bankPress || a.bankKey != token {
			return false
		}
		// The pointer's local position is measured against the chip as the
		// last frame painted it, which already moved by the drag. Adding
		// that painted move back gives the distance from the press.
		gx, gy := ev.X+a.bankPaintX, ev.Y+a.bankPaintY
		dx, dy := gx-a.bankX, gy-a.bankY
		if !a.bankActive && abs32(dx)+abs32(dy) > dragSlop {
			a.bankActive = true
			a.bankMoved = true
		}
		if a.bankActive && a.bankKey == token {
			a.bankDX, a.bankDY = dx, dy
			a.bankDrop = a.bankInsert()
		}
		return true
	case ui.InputPointerUp:
		if a.bankActive && a.bankKey == token {
			a.bankFinish()
		}
		a.bankPress = false
		a.bankKey = -1
		return true
	}
	return false
}

// bankInsert is the slot the piece would join, measured from where the hand
// has it. A release outside the line is not a drop at all: -1 says so.
func (a *App) bankInsert() int {
	if a.lineRect.W <= 0 {
		return -1
	}
	px, py := a.bankAbsX+a.bankDX, a.bankAbsY+a.bankDY
	if py > a.lineRect.Y+a.lineRect.H+26 {
		// Below the line is where the bank is: letting go there is putting
		// the piece back, not a drop.
		return -1
	}
	if py < a.lineRect.Y {
		// Above the line still means the line; a hand that overshoots the
		// first slot gets the first slot rather than nothing.
		return 0
	}
	for i, r := range a.builtRects {
		if r.W <= 0 {
			continue
		}
		// Above the row, or on it and left of the piece's middle: the drop
		// belongs before this piece.
		if py < r.Y || (py <= r.Y+r.H && px < r.X+r.W/2) {
			return i
		}
	}
	return len(a.builtRects)
}

// bankFinish lets the piece join the line where it was let go. A drop back
// on the bank is a cancelled drag: the piece never left, so nothing changes.
func (a *App) bankFinish() {
	if a.sess != nil && a.bankDrop >= 0 {
		// The piece flies from the bank to its new slot, the same way a
		// tapped piece does, so a drag ends with the line settling rather
		// than with the word appearing.
		if src := a.bankRect(a.bankKey); src.W > 0 {
			a.flySet(a.bankKey, src)
		}
		a.chipRun[a.bankKey]++
		a.sess.InsertToken(a.bankKey, a.bankDrop)
	} else if home := a.bankRect(a.bankKey); home.W > 0 {
		// Let go away from the line, the piece goes home the way it came:
		// it was in the hand, and a cancelled drag that snaps back reads as
		// a piece that was never picked up.
		src := home
		src.X += a.bankDX
		src.Y += a.bankDY
		a.flyBegin(nil, a.bankKey, src, home)
	}
	a.bankActive = false
	a.bankDX, a.bankDY = 0, 0
	a.bankPaintX, a.bankPaintY = 0, 0
	a.bankDrop = -1
	// bankMoved stays true for the rest of the gesture, so the release does
	// not also count as a click.
}

// shiftAfter starts the pieces to the right of a removed one on their way to
// the closed-up line. The click is read before the next layout, so the
// distance is the width of the piece that is leaving plus the line's gap;
// the next frame draws them there and eases them home. A wrapped row is left
// alone: the move is not purely horizontal, and a guess would be worse than
// none.
func (a *App) shiftAfter(k int, gone ui.Rect) {
	if gone.W <= 0 || a.sess == nil || len(a.dragRects) < 2 {
		return
	}
	for _, r := range a.dragRects {
		if r.W > 0 && abs32(r.Y-gone.Y) > 1 {
			return
		}
	}
	off := gone.W + 8
	for j := k + 1; j < len(a.sess.Built) && j < len(a.dragRects); j++ {
		a.reflowNext[a.sess.Built[j]] = &chipMove{
			dx: off, start: time.Now(), dur: 180 * time.Millisecond}
	}
}

// flushReflow folds the moves decided this frame into the ones being drawn,
// and forgets the moves of pieces that are no longer in the line. A piece
// that has just left has no move of its own to forget.
func (a *App) flushReflow(s *domain.Session) {
	if a.reflow == nil {
		a.reflow = map[int]*chipMove{}
	}
	if a.reflowNext == nil {
		a.reflowNext = map[int]*chipMove{}
	}
	for tok, mv := range a.reflowNext {
		a.reflow[tok] = mv
		delete(a.reflowNext, tok)
	}
	if len(a.reflow) == 0 {
		return
	}
	var seen [16]bool
	for _, tok := range s.Built {
		if tok >= 0 && tok < len(seen) {
			seen[tok] = true
		}
	}
	for tok := range a.reflow {
		if tok < 0 || tok >= len(seen) || !seen[tok] {
			delete(a.reflow, tok)
		}
	}
}

// bankShift is how far the piece at slot k steps aside for a word being
// dragged in from the bank. Only a single row opens up; a wrapped line stays
// as it is and the drop is still decided by the pointer.
func (a *App) bankShift(k int) float32 {
	if !a.bankActive || a.bankDrop < 0 || a.bankKey < 0 || len(a.dragRects) < 1 {
		return 0
	}
	r := a.bankRect(a.bankKey)
	if r.W <= 0 {
		return 0
	}
	for _, rr := range a.dragRects {
		if rr.W > 0 && abs32(rr.Y-a.dragRects[0].Y) > 1 {
			return 0
		}
	}
	if k >= a.bankDrop {
		return r.W + 8
	}
	return 0
}

// dropIndex is the slot the piece in hand would land in, measured from where
// the pointer has it rather than from where the pointer is: the hand carries
// the centre of the piece, and the piece is what moves.
func (a *App) dropIndex() int {
	if a.dragIndex < 0 || a.dragIndex >= len(a.dragRects) {
		return max(0, a.dragIndex)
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
	return best
}

// dragShift is how far the piece at index k has to move to leave room for the
// piece in hand. A row that has wrapped is left alone: the slots no longer lie
// on one line, and a horizontal nudge there would be a lie about where the
// piece is going.
func (a *App) dragShift(k int) float32 {
	from, to := a.dragIndex, a.dropAt
	if from < 0 || from >= len(a.dragRects) || k < 0 || k >= len(a.dragRects) {
		return 0
	}
	base := a.dragRects[from]
	if base.W <= 0 {
		return 0
	}
	for _, r := range a.dragRects {
		if r.W > 0 && abs32(r.Y-base.Y) > 1 {
			return 0
		}
	}
	off := base.W + 8 // the line's own gap
	switch {
	case to > from && k > from && k <= to:
		return -off
	case to < from && k >= to && k < from:
		return off
	}
	return 0
}

// finishDrag picks the slot nearest the pointer when the chip is let go.
// It works from the rects the last frame laid out: the pointer's release is
// not a frame, so the element it started on is no longer valid here.
func (a *App) finishDrag() {
	if a.dragIndex < 0 || a.dragIndex >= len(a.dragRects) {
		a.dragActive = false
		a.dragDX, a.dragDY = 0, 0
		a.dragBuiltX, a.dragBuiltY = 0, 0
		return
	}
	home := a.dragRects[a.dragIndex]
	best := a.dropIndex()
	a.dropAt = best
	a.dragFrom, a.dragTo = a.dragIndex, best
	// Where the piece has to travel from to reach the slot it landed in:
	// the pointer's offset from its home slot, minus the slot's own move.
	tok := -1
	if a.dragIndex < len(a.sess.Built) {
		tok = a.sess.Built[a.dragIndex]
	}
	land := a.dragRects[best]
	a.landToken = tok
	a.landDX = home.X + a.dragDX - land.X
	a.landDY = home.Y + a.dragDY - land.Y
	a.landRun++
	a.dragActive = false
	a.dragDX, a.dragDY = 0, 0
	a.dragBuiltX, a.dragBuiltY = 0, 0
}

// applyDrag moves the dragged piece to the slot it was dropped in.
func (a *App) applyDrag() {
	from, to := a.dragFrom, a.dragTo
	a.dragFrom, a.dragTo = -1, -1
	// A drag stays a drag for the rest of its gesture: the release frame may
	// be followed by a click event, and that click must not take the piece
	// back out of the line. dragMoved is cleared by the next press instead.
	built := a.sess.Built
	if from < 0 || from >= len(built) || to < 0 || to >= len(built) || from == to {
		return
	}
	tok := built[from]
	built = append(built[:from], built[from+1:]...)
	built = append(built, 0)
	copy(built[to+1:], built[to:])
	built[to] = tok
	a.sess.Built = built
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
				design.Enter(c, p, "matched", ui.Pose{Y: 10, Fade: 1, Scale: 0.86}, design.Thrown)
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
				row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch)
				if complete {
					// A wave runs down the board when the last pair lands:
					// each row lifts a hair and settles, a beat after the
					// one above it, so the board reads as one finished
					// thing rather than four switches flipping at once.
					start := 55 * time.Millisecond * time.Duration(i)
					v := row.Keyframes("pair-done", []ui.Keyframe{
						{Value: 0},
						{At: start + time.Millisecond, Value: 0},
						{At: start + 150*time.Millisecond, Value: 1, Ease: ui.EaseOut},
						{At: start + 380*time.Millisecond, Value: 0, Ease: ui.EaseIn},
					}, ui.KeyframeOptions{Run: uint64(a.matchAt.UnixNano())})
					row.Scale(1+0.028*v, 1+0.028*v)
				}
				row.Children(func() {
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
	b = skFrame(b, tk, 9)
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
// question shows nothing, because the tap is the answer; a typed or assembled
// one shows the check button, with the key that presses it inside the button.
// After answering, the band does all of it: the verdict, the right answer, the
// two ways to correct the schedule, and the way on.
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
				if !a.knowAt.IsZero() {
					// The check is landing; a second control would only
					// invite a second press.
					return
				}
				btn, clicked := primaryIconAt(c, tk, "认识它了", true, spaceKey, 52)
				if clicked {
					a.skipIntro()
				}
				_ = btn
				// The other way past an introduction: the learner already
				// owns the word. It leaves the card settled rather than
				// teaching a word that needs no lesson, and the words page's
				// "再学一次" is the way back if the call was wrong.
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					if _, known := tagButton(c, tk, "intro-known", "这个词我已经认识", lucide.Check()); known {
						a.beginKnown(ex)
					}
				})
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
				// The key that checks the answer is written inside the
				// button, so the row under it is one block shorter.
				key := spaceKey
				if ex.Kind == domain.KindTypeEN {
					key = returnKey
				}
				if _, clicked := primaryIconAt(c, tk, "检查", s.CanSubmit(), key, 52); clicked {
					a.submit()
				}
			}
		})
	})
	a.keys(c, ex)
}

// exitSheet is the pause before leaving a lesson once it has been started.
// It says how much is left rather than what is lost, because the point of
// the sheet is to keep a learner in the lesson, not to scold them out of
// it.
func (a *App) exitSheet(c *ui.Context, tk design.Palette) {
	if !a.exitAsk && !a.exitClosing {
		return
	}
	if a.exitClosing {
		a.exitCloseFrames++
		if a.exitCloseFrames >= 2 && time.Since(a.exitCloseAt) >= design.SheetExit {
			a.exitClosing, a.exitAsk = false, false
			return
		}
	}
	// Closing is decided at once and drawn over the next few frames: the
	// sheet is no longer open, but it is still on screen, on its way out.
	close := func() {
		if a.exitClosing {
			return
		}
		a.exitAsk = false
		a.exitClosing, a.exitCloseAt = true, time.Now()
		a.exitCloseFrames = 0
		c.Invalidate()
	}
	// Two layers: the frost over the page, then the card on a layer of its
	// own, so the card keeps its own surface instead of being blurred by
	// the frost painted before it.
	sheetScrim(c, tk, a.exitClosing, false, close)
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().PassThrough().
			Children(func() {
				// The frost covers the page's own bar, so the sheet carries
				// the window's handle: a paused lesson is still a window.
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Height(64).DragWindow()
				k := windowIn(a.exitShownAt, a.exitCloseAt, a.exitClosing)
				card := ui.Column(c).Width(348).Padding(28, 26).Gap(18).
					Radius(design.RadiusPanel).Background(tk.Surface).
					Border(1, tk.Border).Modal()
				if tk.Sketch {
					card = skFrame(card, tk, 18)
				}
				card.Opacity(k).Translate(0, 12*(1-k))
				// The shadow is fixed: Opacity(k) fades it with the card, so
				// it arrives with the sheet rather than after it.
				if !tk.Sketch {
					if tk.Dark {
						card.Shadow(0, 30, 70, -22, ui.RGBA(0, 0, 0, 0.80))
					} else {
						card.Shadow(0, 26, 60, -24, ui.RGBA(0, 0, 0, 0.30))
					}
				}
				card.OnClick(func() {})
				if a.exitClosing {
					card.PassThrough()
				}
				if k < 1 {
					c.Invalidate()
				}
				card.Children(func() {
					ui.Box(c).Size(46, 46).Radius(23).Center().AlignSelf(ui.Center).
						Background(accentTint(tk)).Children(func() {
						ui.Icon(c, lucide.Clock3()).FontSize(22).TextColor(tk.Accent)
					})
					ui.Column(c).Gap(6).Children(func() {
						text(c, "再坚持一下", design.SizeHeadline, 700, tk.Text).TextAlign(ui.Center)
						text(c, "大约还有 "+itoa(a.remainingMinutes())+" 分钟就能完成这个课时啦。",
							design.SizeCallout, 400, tk.Muted).TextAlign(ui.Center)
					})
					back, _ := primary(c, tk, "继续努力", true)
					back.FillWidth()
					if back.Clicked() {
						close()
					}
					quit, clicked := tagButton(c, tk, "exit-now", "退出本课", nil)
					quit.AlignSelf(ui.Center)
					if clicked {
						a.beginExit(c)
					}
				})
			})
	})
}

// beginExit starts the contraction that ends a run. The session is kept
// until the animation has played, so the page is still there to shrink.
func (a *App) beginExit(c *ui.Context) {
	a.exitAsk = false
	a.exitClosing = false
	a.exiting = true
	a.exitAt = time.Now()
	a.lookupOn = false
	a.knowAt = time.Time{}
	a.knowWord, a.knowHead = "", ""
	c.Invalidate()
	c.After(200 * time.Millisecond)
}

// remainingMinutes estimates the time left in a run from how long the
// learner has actually been taking per question.
func (a *App) remainingMinutes() int {
	s := a.sess
	if s == nil {
		return 0
	}
	left := s.Total - s.Done
	if left <= 0 {
		return 0
	}
	per := 15 * time.Second
	answered := s.Correct + s.Wrong
	if answered >= 2 {
		if e := time.Since(s.Started) / time.Duration(answered); e > 5*time.Second && e < time.Minute {
			per = e
		}
	}
	m := int(math.Ceil(float64(time.Duration(left)*per) / float64(time.Minute)))
	return max(1, m)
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
		a.finishNext = true
		return
	}
	a.speakAt = time.Time{}
	a.speakQuestion()
}

const knownHold = 520 * time.Millisecond

// beginKnown marks a word the learner already owns and starts the exit. The
// advance waits for the check, so the action has a consequence the eye can
// follow instead of a card that simply vanishes.
func (a *App) beginKnown(ex domain.Exercise) {
	if a.sess == nil || !a.knowAt.IsZero() {
		return
	}
	a.knowAt = time.Now()
	a.knowWord = ex.WordID
	a.knowHead = ex.Head
	a.Prog.KnowWord(ex.WordID, a.knowAt)
	a.save()
}

// knownStep runs the second beat: once the check has landed, the intro is
// left, and the questions still queued about the word go with it.
func (a *App) knownStep(c *ui.Context) {
	if a.knowAt.IsZero() {
		return
	}
	if wait := knownHold - time.Since(a.knowAt); wait > 0 {
		// Keep drawing while the check lands; the last of these wakes the
		// frame that moves the lesson on.
		c.After(min(wait, 16*time.Millisecond))
		return
	}
	word := a.knowWord
	a.knowAt = time.Time{}
	a.knowWord, a.knowHead = "", ""
	a.skipIntro()
	if a.sess == nil {
		return
	}
	a.sess.DropWord(word)
	if a.sess.Phase == domain.PhaseDone {
		a.finishNext = true
	} else {
		a.speakQuestion()
	}
}

// knownOverlay is the check itself: the page dims, a card rises with the
// word the learner said they knew, and a green badge springs in above it.
func (a *App) knownOverlay(c *ui.Context, tk design.Palette) {
	if a.knowAt.IsZero() {
		return
	}
	dim := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
		Background(ui.RGBA(0, 0, 0, 0.42))
	design.Enter(c, dim, "knowndim", ui.Pose{Fade: 0},
		ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut})
	dim.Children(func() {
		box := ui.Column(c).Padding(26, 34).Radius(24).Gap(13).AlignItems(ui.Center).
			Background(tk.Surface).Border(1, withAlpha(tk.Success, 0.3))
		if !tk.Dark {
			box.Shadow(0, 20, 60, -22, ui.RGBA(0, 0, 0, 0.3))
		}
		design.Enter(c, box, "knownbox", ui.Pose{Y: 12, Scale: 0.9, Fade: 0}, design.Thrown)
		box.Children(func() {
			badge := ui.Box(c).Size(56, 56).Radius(28).Center().Background(tk.SuccessTint)
			design.Enter(c, badge, "knownbadge", ui.Pose{Scale: 0.5, Fade: 0}, design.Thrown)
			badge.Children(func() {
				ui.Icon(c, lucide.Check()).FontSize(27).TextColor(tk.Success)
			})
			text(c, a.knowHead, design.SizeTitle, 700, tk.Text)
			text(c, "已认识 · 三个月后再见", design.SizeCaption, 500, tk.Muted)
		})
	})
}

// keys is the keyboard half of a lesson: 1-4 choose, space checks and
// continues, 1-8 on a matching board. It reads the window's shortcuts rather
// than a focused widget's, so the keys work wherever the pointer happens to
// be, and a text field being typed into still takes its own keys first.
func (a *App) keys(c *ui.Context, ex domain.Exercise) {
	s := a.sess
	if s == nil || !a.knowAt.IsZero() || a.findOpen {
		return
	}
	// Space and Enter both check a written answer and continue past a
	// verdict, and the same press must not do both. The key is followed
	// across frames: a verdict only continues on a press that began after
	// the last one was let go. Advance from the key being held was what
	// made Enter skip the verdict the instant it submitted.
	down := c.KeyDown(ui.KeySpace) || c.KeyDown(ui.KeyEnter)
	defer func() { a.advanceHeld = down }()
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
		// would otherwise fire. The press must be a new one, never the
		// hold that submitted.
		answeredNow := len(s.Answers) > 0 && s.Answers[len(s.Answers)-1].At.After(a.frameAt)
		if down && !a.advanceHeld && !answeredNow {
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
		// The number keys place the bank pieces in order, without a visible
		// number on the piece. A piece already placed does nothing rather
		// than coming back out, because it has no number left to press.
		for i := 0; i < min(9, len(ex.Tokens)); i++ {
			if c.Shortcut(0, digitKey(i+1)) {
				if !s.Appended(i) {
					// The key is a tap in every way that matters, including
					// the piece leaving the bank and sliding into the line.
					if src := a.bankRect(i); src.W > 0 {
						a.flySet(i, src)
					}
					a.chipRun[i]++
					s.ToggleToken(i)
				}
				return
			}
		}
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
	if tk.Sketch {
		// The verdict is a torn slip from a notebook: tinted paper edged in
		// the verdict's colour, with a hand-circled tick or cross.
		band.Shadow(2.5, 3, 0, 0, ui.RGBA(43, 43, 43, 0.14))
		seed := skSeed("verdict" + title)
		band.Draw(func(p *ui.Painter, r ui.Rect) {
			skStrokeOutline(p, r, 13, withAlpha(accent, 0.82), 1.9, seed)
		})
	} else if !tk.Dark {
		// A tint alone is almost the page's own grey; a shallow shadow lifts the
		// band off it so the verdict reads as an answer arriving, not as part of
		// the question. On black a shadow would only muddy the page.
		band.Shadow(0, 2, 6, -2, ui.RGBA(0, 0, 0, 0.06)).
			Shadow(0, 10, 26, -10, ui.RGBA(0, 0, 0, 0.12))
	}
	design.Enter(c, band, "verdict", ui.Pose{Y: 18, Fade: 0.3}, design.Thrown)

	band.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			if tk.Sketch {
				// A hand-scribbled circle around the mark, in the verdict's
				// own colour, instead of a solid disc.
				mark := ui.Box(c).Size(44, 44).Center().Shrink(0)
				mark.Children(func() {
					art := sketchCheck
					if !correct {
						art = sketchCross
					}
					ui.Image(c, art).Size(44, 44).TextColor(accent).Opacity(0.95).IgnoreInput(true)
				})
			} else {
				mark := ui.Box(c).Size(44, 44).Radius(22).Center().Shrink(0)
				mark.Background(accent)
				mark.Children(func() {
					if correct {
						check(c, tk, 22, true, tk.InkText)
					} else {
						ui.Icon(c, lucide.X()).FontSize(20).TextColor(tk.InkText)
					}
				})
			}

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
				// One more thing worth knowing about the word, at the moment
				// the learner has just thought hard about it: a phrase it
				// lives in, a word sharing its root, or a look-alike to keep
				// apart from it. Only one, so the verdict stays a verdict.
				if line := verdictInsight(ex, a.Prog.Settings.StudyNotesOn()); line != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Icon(c, lucide.BookOpen()).FontSize(11).TextColor(tk.Faint)
						text(c, line, design.SizeMicro, 450, tk.Muted).SingleLine().
							MaxLines(1).Ellipsis("…")
					})
				}
				// When the word will come back, said at the moment the
				// learner is thinking about it. A run that records nothing
				// and a board that answers four words have nothing single
				// to say, so they stay quiet.
				if line := a.nextReviewLine(ex); line != "" {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Icon(c, lucide.CalendarClock()).FontSize(11).TextColor(tk.Faint)
						text(c, line, design.SizeMicro, 500, tk.Faint).SingleLine().NoWrap()
					})
				}
			})

			btn, clicked := filledAt(c, tk, "继续", spaceKey, accent, 44)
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
func filledAt(c *ui.Context, tk design.Palette, label string, icon *ui.SVG,
	bg ui.Color, height float32) (ui.Element, bool) {
	b := ui.ButtonBase(c).Height(height).Radius(min(16, height/2)).
		Row().AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		// The verdict's way forward is drawn like the primary button: a flat
		// fill, two pencil passes around it and a hard shadow on the paper.
		b.Shadow(2, 2.5, 0, 0, ui.RGBA(43, 43, 43, 0.22))
		skOutline(b, min(13, height/2-1), withAlpha(tk.Ink, 0.85), 1.9, skSeed(label))
	}
	pressPose(b)
	b.Children(func() {
		if icon != nil {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon).FontSize(16).TextColor(withAlpha(tk.Bg, 0.8))
				text(c, label, design.SizeBody, 600, tk.Bg)
			})
			return
		}
		text(c, label, design.SizeBody, 600, tk.Bg)
	})
	return b, b.Clicked()
}

// verdictGloss is the word's leading meaning, for the kinds whose answer
// is in English. A Chinese answer already carries the meaning, and a board
// has no single word to gloss.
func verdictGloss(ex domain.Exercise) string {
	switch ex.Kind {
	case domain.KindIntro, domain.KindChooseZH, domain.KindSentenceZH, domain.KindMatch:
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

// verdictInsight is the single extra fact about the word that fits under
// the meaning on a verdict. Phrases come first because they put the word in
// a sentence; then the root family; then a look-alike; then the beats of a
// long spelling. An empty string leaves the band as it was.
func verdictInsight(ex domain.Exercise, on bool) string {
	if !on {
		return ""
	}
	switch ex.Kind {
	case domain.KindIntro, domain.KindMatch:
		return ""
	}
	if ex.WordID == "" {
		return ""
	}
	w := domain.MustWord(ex.WordID)
	if w.EN == "" {
		return ""
	}
	st := domain.StudyOf(w)
	if len(st.Phrases) > 0 {
		p := st.Phrases[0]
		if g := firstGloss(p.ZH); g != "" {
			return "短语 · " + p.EN + "  " + g
		}
	}
	for _, f := range st.Family {
		if !strings.EqualFold(f.EN, w.EN) {
			if g := firstGloss(f.ZH); g != "" {
				return "同根 · " + f.EN + "  " + g
			}
		}
	}
	if len(st.Similar) > 0 {
		s := st.Similar[0]
		if g := firstGloss(s.ZH); g != "" {
			return "形近 · " + s.EN + "  " + g + "（别和 " + w.EN + " 混了）"
		}
	}
	if len(st.Syllables) > 1 {
		return "音节 · " + strings.Join(st.Syllables, " · ")
	}
	return ""
}

// nextReviewLine says when the word just answered will come back. The
// schedule is the part of the app a learner cannot see; one quiet line at
// the verdict is where it becomes something they can learn to trust.
func (a *App) nextReviewLine(ex domain.Exercise) string {
	s := a.sess
	if s == nil || s.Test || ex.WordID == "" {
		return ""
	}
	switch ex.Kind {
	case domain.KindIntro, domain.KindMatch:
		return ""
	}
	c := a.Prog.Card(ex.WordID)
	if c.Due == 0 {
		return ""
	}
	days := int(math.Ceil(time.Until(time.Unix(c.Due, 0)).Hours() / 24))
	switch {
	case days <= 1:
		return "明天再见"
	case days < 30:
		return itoa(days) + " 天后再见"
	case days < 365:
		return itoa(int(math.Round(float64(days)/30))) + " 个月后再见"
	default:
		return "一年后再见"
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

// accentTint is the accent at the weight of a background, for a badge that
// carries the learner's chosen colour without shouting it.
func accentTint(tk design.Palette) ui.Color {
	return ui.RGBA(tk.Accent.R, tk.Accent.G, tk.Accent.B, 0.15)
}
