package views

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speech"
)

// Screen is the page the window shows when no lesson is running.
type Screen int

// The pages of the app.
const (
	ScreenHome Screen = iota
	ScreenReview
	ScreenStats
	ScreenProfile
	ScreenSettings
	// ScreenUnit is one unit's own page: the second level of the course.
	ScreenUnit
	// ScreenBooks chooses which word list the path shows.
	ScreenBooks
)

// Result is what a finished session came to.
type Result struct {
	Title    string
	LessonID string
	Correct  int
	Total    int
	Accuracy float32
	XP       int
	Spent    time.Duration
	NewWords []string
	Perfect  bool
	// Level is the rank after this run and PrevLevel before it, so the
	// screen can say when one was earned.
	Level     int
	PrevLevel int
	// Into and Need are the experience inside the current rank.
	Into, Need int

	// At is when the result appeared, which the confetti burst and the
	// entrance both key off.
	At time.Time
}

// App is the whole of Lilt's interface state: the learner's history, the
// running session, where they are, and the few pieces of view state that
// have to outlive a frame.
//
// The view is a function of this value and nothing else. Nothing here is
// generated while drawing: a random distractor, a shuffled sentence and a
// new session are all decided before the first frame that shows them, which
// is what lets every frame stay cheap enough to be a frame.
type App struct {
	Prog   *domain.Progress
	Voice  *speech.Speaker
	Voices []speech.Voice

	// SavePath is where the learner's history is written.
	SavePath string
	// saveEvery counts answers between writes, so a crash costs a few
	// answers rather than a lesson.
	saveEvery int

	screen Screen

	sess   *domain.Session
	result *Result

	homeScroll     ui.ScrollState
	reviewScroll   ui.ScrollState
	statsScroll    ui.ScrollState
	settingsScroll ui.ScrollState
	lessonScroll   ui.ScrollState
	unitScroll     ui.ScrollState
	booksScroll    ui.ScrollState

	// unitOpen is the unit whose page is showing, and going back returns to
	// the path where the learner left it.
	unitOpen int

	// appearance is "system", "light" or "dark", mirrored from the
	// settings so the top bar can flip it without a page turn.
	appearance string

	// note is a short line shown after an action that has no other
	// visible result.
	note   string
	noteAt time.Time

	// xpAtStart and newAtStart are what the running session found, so the
	// result can say what it earned rather than what the total happens to
	// be.
	xpAtStart  int
	newAtStart []string

	// confirmReset arms the one destructive action, for a few seconds.
	confirmReset bool
	confirmAt    time.Time

	// openUnit is the unit whose lessons the path shows: 0 follows the
	// learner, -1 shows none, anything else is that unit.
	openUnit int
	// profileScroll keeps the profile where the learner left it.
	profileScroll ui.ScrollState
	// showHistory opens the units behind the learner, which are folded
	// into a single line above the path.
	showHistory bool

	// leaving defers the end of a run by one frame. Closing a lesson
	// happens in the middle of building the lesson's own frame; clearing
	// the session there would leave the rest of that frame drawing from
	// nothing.
	leaving bool

	// matchAt is when the last pair of a matching board was made. The
	// board is held for a beat after it, so the four pairs are seen
	// turning green together instead of being judged the instant the last
	// meaning lands.
	matchAt time.Time

	// run is how many answers in a row have been right in this sitting.
	// It is not a record, it is a pulse: it says the lesson is going well
	// while it is going well, and says nothing at all otherwise.
	run int
}

// matchHold is how long a finished matching board stays on screen before it
// is judged.
const matchHold = 480 * time.Millisecond

// New builds the app around a learner's history.
func New(prog *domain.Progress, path string, voices []speech.Voice, sp *speech.Speaker) *App {
	a := &App{
		Prog:       prog,
		Voice:      sp,
		Voices:     voices,
		SavePath:   path,
		appearance: prog.Settings.Appearance,
	}
	if prog.Settings.Voice == "" {
		// `say` with no voice uses whatever the system is set to, which
		// on a Chinese Mac is a Chinese voice reading English words. A
		// lesson needs an English voice, so pick a good one and let the
		// learner change it.
		prog.Settings.Voice = speech.DefaultVoice()
	}
	sp.SetVoice(prog.Settings.Voice)
	sp.SetRate(prog.Settings.Rate)
	return a
}

// View is the root of the window.
func (a *App) View(c *ui.Context) {
	tk := a.palette(c)
	c.SetTheme(tk.Theme())

	// The transition out of a run is applied here, at the top of a frame,
	// and never inside the frame that asked for it.
	if a.leaving {
		a.leaving = false
		a.sess = nil
		a.save()
	}

	if a.sess != nil {
		a.lesson(c, tk)
		return
	}
	if a.result != nil {
		a.resultView(c, tk)
		return
	}
	a.chrome(c, tk)
}

// palette resolves the appearance the window should draw in, honouring an
// explicit choice over the system's.
func (a *App) palette(c *ui.Context) design.Palette {
	dark := c.Theme().Dark
	switch a.appearance {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	return design.For(dark)
}

// chrome is the window's frame around a page.
func (a *App) chrome(c *ui.Context, tk design.Palette) {
	shell(c, tk, func() { a.topBar(c, tk) }, func() {
		page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key(a.screen)
		design.RiseIn(c, page)
		page.Children(func() {
			switch a.screen {
			case ScreenHome:
				a.home(c, tk)
			case ScreenReview:
				a.review(c, tk)
			case ScreenStats:
				a.stats(c, tk)
			case ScreenProfile:
				a.profile(c, tk)
			case ScreenUnit:
				a.unitPage(c, tk)
			case ScreenBooks:
				a.booksPage(c, tk)
			case ScreenSettings:
				a.settingsPage(c, tk)
			}
		})
	})
}

// topBar holds the name, the three pages a learner moves between, and the
// two numbers worth keeping in sight at all times.
func (a *App) topBar(c *ui.Context, tk design.Palette) {
	// The wordmark: set tight and heavy, the only piece of branding in the
	// window.
	ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
		text(c, "Lilt", 19, 700, tk.Text).LetterSpacing(-0.4)
	})

	ui.Spacer(c).Grow(1)

	ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
		a.navItem(c, tk, "学习", ScreenHome, 0)
		a.navItem(c, tk, "复习", ScreenReview, a.Prog.DueCount(time.Now()))
		a.navItem(c, tk, "统计", ScreenStats, 0)
	})

	ui.Spacer(c).Grow(1)

	ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
		if a.Prog.Streak > 0 {
			pill(c, tk, itoa(a.Prog.Streak), lucide.Flame(), tk.Warm, tk.WarmTint)
		}
		pill(c, tk, itoa(a.Prog.XP)+" XP", nil, tk.Muted, tk.Raised)
		if _, ok := iconButton(c, tk, appearanceIcon(tk.Dark), 16, 34, tk.Muted); ok {
			a.flipAppearance()
		}
		a.avatarButton(c, tk)
		a.gearButton(c, tk)
	})
}

// avatarButton is the way into the profile: the learner's own monogram, in
// the page's ink, at the far right where a person looks for themselves. A
// ring marks the page while it is open, so the two ends of the window agree
// on where the learner is.
func (a *App) avatarButton(c *ui.Context, tk design.Palette) {
	active := a.screen == ScreenProfile
	b := ui.ButtonBase(c).Key("avatar").Size(32, 32).Radius(16).Center().
		Cursor(ui.CursorPointer)
	b.Background(tk.Ink)
	if active {
		b.Border(2, tk.BorderStrong)
	}
	b.Tooltip("我的")
	b.Label("我的")
	pressPose(b)
	b.Children(func() {
		text(c, initial(a.Prog.Settings.Name), 14, 700, tk.InkText)
	})
	if b.Clicked() {
		a.goTo(ScreenProfile)
	}
}

// gearButton is the way into settings, one step right of the profile, and
// the only piece of chrome that never changes shape: it turns a quarter on
// hover, which is the whole animation it gets.
func (a *App) gearButton(c *ui.Context, tk design.Palette) {
	active := a.screen == ScreenSettings
	b := ui.ButtonBase(c).Key("gear").Size(32, 32).Radius(16).Center().
		Cursor(ui.CursorPointer)
	b.Background(ui.Transparent)
	if active {
		b.Background(b.AnimateColor("bg", tk.Raised, design.Cross))
	} else if b.Hovered() {
		b.Background(b.AnimateColor("bg", tk.Surface, design.Cross))
	}
	b.Tooltip("设置")
	b.Label("设置")
	pressPose(b)
	b.Children(func() {
		g := ui.Icon(c, lucide.Settings()).FontSize(16).TextColor(tk.Muted)
		turn := float32(0)
		if b.Hovered() {
			turn = 30
		}
		g.Rotate(g.AnimateTo("turn", turn, design.Snap))
	})
	if b.Clicked() {
		a.goTo(ScreenSettings)
	}
}

// navItem is one page's name. The chosen one is ink and heavier, with a
// small dot beneath it; the rest are quiet.
func (a *App) navItem(c *ui.Context, tk design.Palette, label string, s Screen, badge int) {
	active := a.navActive(s)
	b := ui.ButtonBase(c).Key(s).Height(34).PaddingX(14).Radius(10).
		Row().AlignItems(ui.Center).Justify(ui.Center).Gap(6).
		Cursor(ui.CursorPointer)
	col, weight := tk.Muted, 500
	if active {
		col, weight = tk.Text, 600
	}
	bg := ui.Transparent
	if b.Hovered() && !active {
		bg = tk.Surface
	}
	if active {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Children(func() {
		text(c, label, design.SizeCaption, weight, b.AnimateColor("fg", col, design.Cross))
		if badge > 0 {
			ui.Box(c).Size(6, 6).Radius(3).Background(tk.Warm)
		}
	})
	if b.Clicked() {
		a.goTo(s)
	}
}

// navActive reports whether a nav item is the page the learner is on. The
// two levels below the path belong to it, so a learner who opened a unit
// still sees 学习 as the place they are.
func (a *App) navActive(s Screen) bool {
	if a.screen == s {
		return true
	}
	if s == ScreenHome {
		return a.screen == ScreenUnit || a.screen == ScreenBooks
	}
	return false
}

// flipAppearance toggles between the two looks, and records the choice so
// the next launch opens the same way.
func (a *App) flipAppearance() {
	if a.appearance == "dark" {
		a.appearance = "light"
	} else {
		a.appearance = "dark"
	}
	a.Prog.Settings.Appearance = a.appearance
	a.save()
}

// goTo moves to a page, quietly.
func (a *App) goTo(s Screen) {
	if a.screen == s {
		return
	}
	a.screen = s
}

// save writes the learner's history.
func (a *App) save() {
	if a.Prog == nil || a.SavePath == "" {
		return
	}
	_ = a.Prog.Save(a.SavePath)
	a.saveEvery = 0
}

// note shows a short line for a while.
func (a *App) noteNow(s string) {
	a.note = s
	a.noteAt = time.Now()
}

// itoa formats a count without importing strconv into every file.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func appearanceIcon(dark bool) *ui.SVG {
	if dark {
		return lucide.Sun()
	}
	return lucide.Moon()
}

// Save writes the learner's history now, for the app's quit hook.
func (a *App) Save() { a.save() }

// DebugBook switches the path to a word list, for the screenshot harness.
func (a *App) DebugBook(id string) {
	if _, ok := domain.BookByID(id); ok {
		a.Prog.Settings.Book = id
	}
}

// DebugShow jumps to a page by name, for the screenshot harness.
func (a *App) DebugShow(name string) {
	switch name {
	case "home":
		a.screen = ScreenHome
	case "review":
		a.screen = ScreenReview
	case "stats":
		a.screen = ScreenStats
	case "profile":
		a.screen = ScreenProfile
	case "books":
		a.screen = ScreenBooks
	case "unit":
		if id := a.Prog.NextLessonID(); id != "" {
			if l, ok := domain.LessonByID(id); ok {
				a.unitOpen = l.Unit
				a.screen = ScreenUnit
			}
		}
	case "settings":
		a.screen = ScreenSettings
	case "lesson":
		if id := a.Prog.NextLessonID(); id != "" {
			a.startLesson(id)
		}
	case "review-run":
		a.startReview()
	case "result":
		id := a.Prog.NextLessonID()
		if id == "" {
			if all := domain.AllLessons(); len(all) > 0 {
				id = all[0].ID
			}
		}
		l, _ := domain.LessonByID(id)
		now := time.Now()
		a.sess = domain.NewLessonSession(l, a.Prog, now, 3)
		a.sessionStarted(now)
		a.sess.Done = len(a.sess.Queue)
		a.sess.Correct = 12
		a.sess.Wrong = 1
		a.finish()
	}
}

// DebugExercise advances a running session to the first exercise of a
// kind, for the screenshot harness.
func (a *App) DebugExercise(kind string) {
	want := map[string]domain.Kind{
		"intro":     domain.KindIntro,
		"choose-zh": domain.KindChooseZH,
		"choose-en": domain.KindChooseEN,
		"listen":    domain.KindListen,
		"type":      domain.KindTypeEN,
		"fill":      domain.KindFill,
		"build":     domain.KindBuild,
		"match":     domain.KindMatch,
	}
	k, ok := want[kind]
	if !ok || a.sess == nil {
		return
	}
	for i := 0; i < 60 && a.sess != nil; i++ {
		ex, ok := a.sess.Current()
		if !ok {
			return
		}
		if ex.Kind == k {
			return
		}
		switch ex.Kind {
		case domain.KindIntro:
			a.sess.Skip(time.Now())
		case domain.KindTypeEN:
			a.sess.Typed = ex.AnswerText
			a.submit()
			a.advance()
		case domain.KindMatch:
			a.sess.SolveMatch()
			a.submit()
			a.advance()
		default:
			if len(ex.Options) > 0 {
				a.sess.Pick(ex.Answer)
				a.submit()
				a.advance()
			} else {
				a.sess.Skip(time.Now())
			}
		}
	}
}

// DebugAnswer answers the current question, right or wrong, so the verdict
// band can be looked at.
func (a *App) DebugAnswer(right bool) {
	if a.sess == nil || a.sess.Phase != domain.PhaseAnswer {
		return
	}
	ex, ok := a.sess.Current()
	if !ok {
		return
	}
	switch ex.Kind {
	case domain.KindTypeEN:
		if right {
			a.sess.Typed = ex.AnswerText
		} else {
			a.sess.Typed = "wrong"
		}
	case domain.KindBuild:
		a.sess.Built = nil
		for j := range ex.Tokens {
			if !right && j == 0 {
				continue
			}
			a.sess.ToggleToken(j)
		}
	default:
		if len(ex.Options) == 0 {
			return
		}
		if right {
			a.sess.Pick(ex.Answer)
		} else {
			a.sess.Pick((ex.Answer + 1) % len(ex.Options))
		}
	}
	a.submit()
}

// DebugMatchMiss makes one wrong pairing in a matching exercise, so the
// harness can catch the red flash while it is still on screen.
func (a *App) DebugMatchMiss() {
	if a.sess == nil || a.sess.Phase != domain.PhaseAnswer {
		return
	}
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindMatch {
		return
	}
	left := -1
	for i := range ex.Pairs {
		if !a.sess.Matched[i] {
			left = i
			break
		}
	}
	if left < 0 {
		return
	}
	// Pick a meaning that does not belong to the word, wherever it is
	// dealt: the row it sits in has nothing to do with the pair.
	cell := -1
	for k := range ex.Shuffle {
		if domain.PairAt(ex, 1, k) != left {
			cell = k
			break
		}
	}
	if cell < 0 {
		return
	}
	a.sess.MatchPick(0, left)
	a.sess.MatchPick(1, cell)
}

// DebugMatchOne makes one correct pairing, so the harness can look at a
// board the learner has started rather than an untouched one.
func (a *App) DebugMatchOne() {
	if a.sess == nil || a.sess.Phase != domain.PhaseAnswer {
		return
	}
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindMatch {
		return
	}
	left := -1
	for i := range ex.Pairs {
		if !a.sess.Matched[i] {
			left = i
			break
		}
	}
	if left < 0 {
		return
	}
	cell := -1
	for k := range ex.Shuffle {
		if domain.PairAt(ex, 1, k) == left {
			cell = k
		}
	}
	if cell < 0 {
		return
	}
	a.sess.MatchPick(0, left)
	a.sess.MatchPick(1, cell)
}

// DebugMatchAll finishes a matching board, so the harness can look at the
// moment every pair is green and before the board is judged.
func (a *App) DebugMatchAll() {
	if a.sess == nil || a.sess.Phase != domain.PhaseAnswer {
		return
	}
	ex, ok := a.sess.Current()
	if !ok || ex.Kind != domain.KindMatch {
		return
	}
	a.sess.SolveMatch()
}

// DebugSeedHistory gives the app a plausible three weeks of practice, so a
// screenshot shows what a learner with a past sees rather than an empty
// record: a streak, a filled heatmap, four lessons behind them.
func (a *App) DebugSeedHistory() {
	now := time.Now()
	lessons := domain.AllLessons()
	const finished = 5
	for i := 0; i < finished && i < len(lessons); i++ {
		l := lessons[i]
		at := now.AddDate(0, 0, -(finished - i))
		a.Prog.Lessons[l.ID] = domain.LessonRecord{Done: 1, Best: 1, LastAt: at.Unix(), Perfect: i%3 != 0}
		for _, id := range l.Words {
			c := a.Prog.Card(id)
			for k := 0; k < 2+i%3; k++ {
				c, _ = c.Review(domain.Good, at.Add(-time.Duration(k)*time.Minute))
			}
			a.Prog.Cards[id] = c
		}
	}
	for d := 20; d >= 1; d-- {
		// Two rest days, because a record with no gaps is a record of
		// something other than a person.
		if d == 9 || d == 16 {
			continue
		}
		day := now.AddDate(0, 0, -d)
		n := 7 + (d*11)%14
		a.Prog.Days[domain.DayKey(day)] = domain.DayStat{
			Reviews: n, New: 4 + d%5, Correct: n * 9 / 10, XP: 10 + n,
		}
	}
	today := now.AddDate(0, 0, 0)
	a.Prog.Days[domain.DayKey(today)] = domain.DayStat{Reviews: 6, New: 2, Correct: 5, XP: 14}
	a.Prog.Streak = 4
	a.Prog.BestStreak = 9
	a.Prog.LastDay = domain.DayKey(today)
	a.Prog.XP = 628
}

// DebugXP sets the record's experience, for reaching a rank boundary in a
// screenshot run.
func (a *App) DebugXP(xp int) {
	if xp >= 0 {
		a.Prog.XP = xp
	}
}

// DebugAppearance forces one look, so the harness can shoot both sides of
// the theme without touching the system setting.
func (a *App) DebugAppearance(name string) {
	switch name {
	case "light", "dark", "system":
		a.appearance = name
	}
}

// DebugKnowEverything settles the whole vocabulary, so the harness can
// reach the questions only a returning learner is asked.
func (a *App) DebugKnowEverything() {
	now := time.Now()
	for _, w := range domain.AllLessons() {
		for _, id := range w.Words {
			c := a.Prog.Card(id)
			for i := 0; i < 5; i++ {
				c, _ = c.Review(domain.Good, now.Add(time.Duration(i)*24*time.Hour))
			}
			a.Prog.Cards[id] = c
		}
	}
}
