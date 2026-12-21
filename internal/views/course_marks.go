package views

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

// 高亮与笔记: every sentence of a lesson's prose is a line a learner can
// select. Selecting one raises a small floating bar with the four highlighter
// tones and a note card; marked lines keep a quiet tinted wash, a hand-drawn
// marker in the sketch theme and a gold flake in the Christmas theme. The
// notes drawer lists every mark in the lesson and glides back to its line.
// Every state change — selecting, choosing a colour, opening the note card,
// arming a delete, opening the drawer, jumping back — plays a transition.

const (
	// courseClearArm is how long a first press on 清除 / 删除 waits for the
	// confirming second press before it lets go.
	courseClearArm = 2500 * time.Millisecond
	// courseFlashDur is how long the line pulses after the drawer jumps to it.
	courseFlashDur = 850 * time.Millisecond
	// courseMarksW is the notes drawer's width.
	courseMarksW = 392
)

// courseLineMeta is what the page knows about one selectable prose line while
// it is on screen: the lesson and step it belongs to and the plain text of
// the sentence. A stored mark keeps the same three fields, so a mark can be
// listed and jumped back to even while its line is far outside the tree.
type courseLineMeta struct {
	Slug  string
	Step  string
	Quote string
}

// courseMarkEntry is one stored mark with its line id, ready for the drawer.
type courseMarkEntry struct {
	id string
	m  domain.CourseMark
}

// courseMarksResetUI clears every piece of transient selection and drawer
// state. Called when a lesson opens or unloads, never when a frame simply
// moves the page.
func (a *App) courseMarksResetUI() {
	a.courseSelLine = ""
	a.courseSelAt = time.Time{}
	a.courseSelClosing = false
	a.courseSelCloseAt = time.Time{}
	a.courseClearArm = ""
	a.courseClearArmAt = time.Time{}

	a.courseNoteLine = ""
	a.courseNoteOpen = false
	a.courseNoteAt = time.Time{}
	a.courseNoteDraft = ""
	a.courseNoteFocus = false
	a.courseNoteClosing = false
	a.courseNoteCloseAt = time.Time{}
	a.courseNoteArm = ""
	a.courseNoteArmAt = time.Time{}

	a.courseMarksOpen = false
	a.courseMarksAt = time.Time{}
	a.courseMarksClosing = false
	a.courseMarksCloseAt = time.Time{}
	a.courseMarksFilter = 0
	a.courseMarksArm = ""
	a.courseMarksArmAt = time.Time{}
	a.courseMarksScroll = ui.ScrollState{}

	a.courseLineMeta = nil
	a.courseLineAbs = nil
	a.courseNoteJump = ""
	a.courseNoteJumpY = 0
	a.courseNoteJumpAt = time.Time{}
	a.courseFlashLine = ""
	a.courseFlashAt = time.Time{}
}

// courseLineSlug is the lesson slug a prose line belongs to.
func (a *App) courseLineSlug() string {
	if a.courseLesson.Slug != "" {
		return a.courseLesson.Slug
	}
	return a.courseSlug
}

// courseLineMark reads one line's stored mark, tolerating a bare App.
func (a *App) courseLineMark(lineID string) (domain.CourseMark, bool) {
	if a.Prog == nil || lineID == "" {
		return domain.CourseMark{}, false
	}
	return a.Prog.CourseMarkOf(lineID)
}

// courseRegisterLine remembers a line's sentence text and step whenever the
// page draws it. The typography plan is cached; this is one map write per
// visible line per frame.
func (a *App) courseRegisterLine(lineID, quote string) {
	if lineID == "" {
		return
	}
	if a.courseLineMeta == nil {
		a.courseLineMeta = map[string]courseLineMeta{}
	}
	if old, ok := a.courseLineMeta[lineID]; ok && old.Quote == quote && old.Slug == a.courseLineSlug() {
		return
	}
	slug := a.courseLineSlug()
	step := ""
	for i, st := range a.courseLesson.Steps {
		k := courseStepKey(slug, st, i)
		if strings.HasPrefix(lineID, k+":") {
			step = k
			break
		}
	}
	a.courseLineMeta[lineID] = courseLineMeta{Slug: slug, Step: step, Quote: quote}
}

// courseMarkMeta resolves the lesson, step and quote of a marked line, from
// the live layout when it is on screen and from the stored mark otherwise.
func (a *App) courseMarkMeta(lineID string) courseLineMeta {
	if m, ok := a.courseLineMeta[lineID]; ok && m.Quote != "" {
		return m
	}
	if m, ok := a.courseLineMark(lineID); ok {
		meta := courseLineMeta{Slug: m.Slug, Step: m.Step, Quote: m.Quote}
		if meta.Slug == "" {
			meta.Slug = a.courseLineSlug()
		}
		return meta
	}
	return courseLineMeta{Slug: a.courseLineSlug()}
}

// courseLineStep finds the step key of a line, live or stored.
func (a *App) courseLineStep(lineID string) string {
	if lineID == "" {
		return ""
	}
	if a.courseLineMeta != nil {
		if m, ok := a.courseLineMeta[lineID]; ok && m.Step != "" {
			return m.Step
		}
	}
	if m, ok := a.courseLineMark(lineID); ok && m.Step != "" {
		return m.Step
	}
	slug := a.courseLineSlug()
	for i, st := range a.courseLesson.Steps {
		k := courseStepKey(slug, st, i)
		if strings.HasPrefix(lineID, k+":") {
			return k
		}
	}
	return ""
}

// courseNoteJumpStep is the step whose section must be built for a pending
// drawer jump, even when the step sits far outside the viewport.
func (a *App) courseNoteJumpStep() string {
	if a.courseNoteJump == "" {
		return ""
	}
	return a.courseLineStep(a.courseNoteJump)
}

// courseMarkTone returns the vivid tone and its soft wash for one of the four
// highlighters, tuned to the appearance and the two decorated themes.
func courseMarkTone(tk design.Palette, color int) (ui.Color, ui.Color) {
	switch color {
	case 1: // 黄
		if tk.Festive {
			return tk.Gold, withAlpha(tk.Gold, 0.20)
		}
		if tk.Sketch {
			return tk.Warm, withAlpha(tk.Warm, 0.28)
		}
		if tk.Dark {
			c := ui.RGB(255, 209, 102)
			return c, withAlpha(c, 0.20)
		}
		c := ui.RGB(222, 156, 24)
		return c, withAlpha(c, 0.25)
	case 2: // 绿
		if tk.Festive {
			return tk.Pine, withAlpha(tk.Pine, 0.20)
		}
		if tk.Sketch {
			return tk.Success, withAlpha(tk.Success, 0.24)
		}
		if tk.Dark {
			c := ui.RGB(102, 217, 152)
			return c, withAlpha(c, 0.18)
		}
		c := ui.RGB(46, 152, 98)
		return c, withAlpha(c, 0.20)
	case 3: // 蓝
		if tk.Dark {
			c := ui.RGB(122, 178, 255)
			return c, withAlpha(c, 0.18)
		}
		c := ui.RGB(52, 122, 224)
		return c, withAlpha(c, 0.17)
	case 4: // 粉
		if tk.Festive {
			return tk.Berry, withAlpha(tk.Berry, 0.20)
		}
		if tk.Dark {
			c := ui.RGB(255, 138, 170)
			return c, withAlpha(c, 0.18)
		}
		c := ui.RGB(214, 86, 124)
		return c, withAlpha(c, 0.18)
	}
	return tk.Accent, ui.Transparent
}

// courseMarkInk is the ink that reads on top of a highlighted dot.
func courseMarkInk(c ui.Color) ui.Color {
	l := 299*int(c.R) + 587*int(c.G) + 114*int(c.B)
	if l > 140*1000 {
		return ui.RGB(24, 24, 26)
	}
	return ui.RGB(255, 255, 255)
}

// courseSelWash is the quiet wash under a selected sentence, and
// courseSelRing its outline, in each theme.
func courseSelWash(tk design.Palette) ui.Color {
	switch {
	case tk.Festive:
		return withAlpha(tk.Gold, 0.10)
	case tk.Sketch:
		return withAlpha(tk.Ink, 0.05)
	default:
		return withAlpha(tk.Accent, 0.075)
	}
}

func courseSelRing(tk design.Palette) ui.Color {
	switch {
	case tk.Festive:
		return withAlpha(tk.Gold, 0.55)
	case tk.Sketch:
		return withAlpha(tk.Ink, 0.55)
	default:
		return withAlpha(tk.Accent, 0.36)
	}
}

// ---- stored marks ---------------------------------------------------------

// courseMarkCount is the number of marks left in one lesson.
func (a *App) courseMarkCount(slug string) int {
	if a.Prog == nil || slug == "" {
		return 0
	}
	n := 0
	for _, m := range a.Prog.CourseMarks {
		if m.Slug == slug {
			n++
		}
	}
	return n
}

// courseMarkEntries lists a lesson's marks newest first.
func (a *App) courseMarkEntries(slug string) []courseMarkEntry {
	if a.Prog == nil || slug == "" {
		return nil
	}
	out := make([]courseMarkEntry, 0, len(a.Prog.CourseMarks))
	for id, m := range a.Prog.CourseMarks {
		if m.Slug == slug {
			out = append(out, courseMarkEntry{id: id, m: m})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].m.UpAt != out[j].m.UpAt {
			return out[i].m.UpAt > out[j].m.UpAt
		}
		if out[i].m.At != out[j].m.At {
			return out[i].m.At > out[j].m.At
		}
		return out[i].id < out[j].id
	})
	return out
}

// courseSetMark writes a colour, a note or both onto a line and saves soon.
// Only the fields named by setColor / setNote change; the rest of a mark
// (its colour when a note is saved, its note when a colour changes) stays.
func (a *App) courseSetMark(c *ui.Context, lineID string, color int, note string,
	setColor, setNote bool) {
	if lineID == "" || a.Prog == nil {
		return
	}
	meta := a.courseMarkMeta(lineID)
	m, has := a.Prog.CourseMarkOf(lineID)
	if !has {
		m = domain.CourseMark{At: time.Now().Unix()}
	}
	if m.Slug == "" {
		m.Slug = meta.Slug
	}
	if m.Slug == "" {
		m.Slug = a.courseLineSlug()
	}
	if m.Step == "" {
		m.Step = meta.Step
	}
	if m.Quote == "" {
		m.Quote = meta.Quote
	}
	if setColor {
		m.Color = color
	}
	if setNote {
		m.Note = strings.TrimSpace(note)
	}
	a.Prog.PutCourseMark(lineID, m, time.Now())
	a.saveSoon(c)
}

// courseClearMark removes every highlight and note from one line.
func (a *App) courseClearMark(c *ui.Context, lineID string) {
	if a.Prog == nil || lineID == "" {
		return
	}
	a.Prog.DeleteCourseMark(lineID)
	a.saveSoon(c)
	a.courseClearArm = ""
	a.courseClearArmAt = time.Time{}
	if a.courseNoteLine == lineID && (a.courseNoteOpen || a.courseNoteClosing) {
		a.courseNoteDraft = ""
		a.closeCourseNote(c)
	}
	c.Invalidate()
}

// ---- selection and note card state ---------------------------------------

// courseFocusLine selects one sentence without toggling; a sentence already
// selected stays selected.
func (a *App) courseFocusLine(c *ui.Context, lineID string) {
	if lineID == "" {
		return
	}
	if a.courseSelLine == lineID && !a.courseSelClosing {
		c.Invalidate()
		return
	}
	if a.courseNoteOpen {
		a.closeCourseNote(c)
	}
	a.lookupOn, a.lookupClick = false, false
	a.courseSelLine = lineID
	a.courseSelAt = time.Now()
	a.courseSelClosing = false
	a.courseSelCloseAt = time.Time{}
	a.courseClearArm = ""
	a.courseClearArmAt = time.Time{}
	c.Invalidate()
}

// courseSelectLine is the click on a sentence: it selects the sentence, or
// puts the bar away when the sentence is already selected. Clicking the
// selected sentence while its note card is open folds the card first.
func (a *App) courseSelectLine(c *ui.Context, lineID string) {
	if lineID == "" {
		return
	}
	if a.courseSelLine == lineID && !a.courseSelClosing {
		if a.courseNoteOpen && a.courseNoteLine == lineID {
			a.closeCourseNote(c)
			return
		}
		a.closeCourseSelection(c)
		return
	}
	a.courseFocusLine(c, lineID)
}

// closeCourseSelection sends the floating bar away with its exit motion; it
// stays drawn until the exit ends, then cleanup drops it.
func (a *App) closeCourseSelection(c *ui.Context) {
	if a.courseSelLine == "" || a.courseSelClosing {
		return
	}
	a.courseSelClosing = true
	a.courseSelCloseAt = time.Now()
	a.courseClearArm = ""
	a.courseClearArmAt = time.Time{}
	if a.courseNoteOpen {
		a.closeCourseNote(c)
	}
	c.Invalidate()
}

// courseOpenNoteFor selects a sentence and opens its note card pre-filled
// with any note already stored on it.
func (a *App) courseOpenNoteFor(c *ui.Context, lineID string) {
	if lineID == "" {
		return
	}
	if a.courseSelLine != lineID || a.courseSelClosing {
		a.courseFocusLine(c, lineID)
	}
	if a.courseNoteLine == lineID && a.courseNoteOpen && !a.courseNoteClosing {
		a.courseNoteFocus = true
		c.Invalidate()
		return
	}
	m, _ := a.courseLineMark(lineID)
	a.courseNoteLine = lineID
	a.courseNoteOpen = true
	a.courseNoteAt = time.Now()
	a.courseNoteDraft = m.Note
	a.courseNoteFocus = true
	a.courseNoteClosing = false
	a.courseNoteCloseAt = time.Time{}
	a.courseNoteArm = ""
	a.courseNoteArmAt = time.Time{}
	c.Invalidate()
}

// closeCourseNote folds the note card with its exit motion.
func (a *App) closeCourseNote(c *ui.Context) {
	if !a.courseNoteOpen {
		return
	}
	a.courseNoteOpen = false
	a.courseNoteClosing = true
	a.courseNoteCloseAt = time.Now()
	a.courseNoteFocus = false
	a.courseNoteArm = ""
	a.courseNoteArmAt = time.Time{}
	c.Invalidate()
}

// saveCourseNote stores the draft and folds the card.
func (a *App) saveCourseNote(c *ui.Context) {
	lineID := a.courseNoteLine
	if lineID == "" || a.courseNoteClosing {
		return
	}
	a.courseSetMark(c, lineID, 0, a.courseNoteDraft, false, true)
	a.closeCourseNote(c)
}

// deleteCourseNote removes only the note, keeping any highlight colour.
func (a *App) deleteCourseNote(c *ui.Context) {
	lineID := a.courseNoteLine
	if lineID == "" || a.courseNoteClosing {
		return
	}
	a.courseSetMark(c, lineID, 0, "", false, true)
	a.courseNoteDraft = ""
	a.closeCourseNote(c)
}

// ---- drawer state ---------------------------------------------------------

func (a *App) openCourseMarks(c *ui.Context) {
	a.courseMarksOpen = true
	a.courseMarksClosing = false
	a.courseMarksAt = time.Now()
	a.courseMarksFilter = 0
	a.courseMarksArm = ""
	a.courseMarksArmAt = time.Time{}
	a.courseMarksScroll = ui.ScrollState{}
	c.Invalidate()
}

func (a *App) closeCourseMarks(c *ui.Context) {
	if !a.courseMarksOpen || a.courseMarksClosing {
		return
	}
	a.courseMarksOpen = false
	a.courseMarksClosing = true
	a.courseMarksCloseAt = time.Now()
	a.courseMarksArm = ""
	a.courseMarksArmAt = time.Time{}
	c.Invalidate()
}

// jumpToCourseMark asks the page to glide to a marked line and pulse it.
func (a *App) jumpToCourseMark(c *ui.Context, lineID string) {
	if lineID == "" {
		return
	}
	if a.courseSelLine != "" {
		a.closeCourseSelection(c)
	}
	a.courseNoteJump = lineID
	a.courseNoteJumpY = -1
	a.courseNoteJumpAt = time.Now()
	a.closeCourseMarks(c)
	c.Invalidate()
}

// deleteMarkFromDrawer removes a mark and keeps the open selection honest.
func (a *App) deleteMarkFromDrawer(c *ui.Context, lineID string) {
	if a.Prog == nil {
		return
	}
	a.Prog.DeleteCourseMark(lineID)
	a.saveSoon(c)
	a.courseMarksArm = ""
	a.courseMarksArmAt = time.Time{}
	if a.courseSelLine == lineID {
		a.closeCourseSelection(c)
	}
	if a.courseNoteLine == lineID && a.courseNoteOpen {
		a.courseNoteDraft = ""
		a.closeCourseNote(c)
	}
	c.Invalidate()
}

// courseNoteJumpScroll runs once per frame while a drawer jump is pending:
// it waits for the line's position, glides the lesson to it, and pulses the
// line on arrival.
func (a *App) courseNoteJumpScroll(c *ui.Context) {
	if a.courseNoteJump == "" {
		return
	}
	line := a.courseNoteJump
	if y, ok := a.courseLineAbs[line]; ok {
		if a.courseNoteJumpY < 0 {
			target := max(0, y-110)
			if a.courseDetailScroll.MaxY > 0 {
				target = min(target, a.courseDetailScroll.MaxY)
			}
			a.courseNoteJumpY = target
			a.courseDetailScroll.ScrollTo(0, target, design.Settle)
		}
	}
	near := a.courseNoteJumpY >= 0 && absf(a.courseDetailScroll.Y-a.courseNoteJumpY) < 3 &&
		!a.courseDetailScroll.Scrolling()
	late := !a.courseNoteJumpAt.IsZero() && time.Since(a.courseNoteJumpAt) > 1200*time.Millisecond
	if near || late {
		a.courseFlashLine = line
		a.courseFlashAt = time.Now()
		a.courseNoteJump = ""
		a.courseNoteJumpY = -1
		a.courseNoteJumpAt = time.Time{}
		c.Invalidate()
	}
}

// courseFlashDecay forgets a finished jump pulse so the line stops asking
// for frames.
func (a *App) courseFlashDecay() {
	if a.courseFlashLine != "" && time.Since(a.courseFlashAt) >= courseFlashDur {
		a.courseFlashLine = ""
		a.courseFlashAt = time.Time{}
	}
}

// ---- prose line pieces ----------------------------------------------------

// proseAtomsQuote is the plain readable sentence of one laid-out line, used
// as the mark's stored quote and in the note card and drawer.
func proseAtomsQuote(atoms []proseAtom) string {
	var b strings.Builder
	var prev rune
	prevSpace := false
	for _, at := range atoms {
		if at.ipa {
			continue
		}
		s := at.text
		if at.arrow {
			s = "→"
		} else if at.en {
			s = strings.TrimSpace(s)
		}
		if s == "" {
			continue
		}
		first := proseFirstRune(s)
		if prev != 0 && !prevSpace && !unicode.IsSpace(first) && proseNeedsGap(prev, first) {
			b.WriteByte(' ')
		}
		b.WriteString(s)
		prev = proseLastRune(s)
		prevSpace = unicode.IsSpace(proseLastRune(s))
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// courseProseGutter is the small marker in the line's left margin: a quiet
// highlighter pencil on hover, a coloured dot (or a flake at Christmas) once
// the line is marked. It sits absolute so the old text layout never moves.
func (a *App) courseProseGutter(c *ui.Context, tk design.Palette, ink listenInk,
	lineID string, mark domain.CourseMark, hasMark, selected, hovered bool) ui.Element {
	marked := hasMark && (mark.Color > 0 || strings.TrimSpace(mark.Note) != "")
	show := marked || selected || hovered
	g := ui.ButtonBase(c).Key("cmg:"+lineID).Label("高亮本句").Absolute().Left(-19).Top(3).
		Size(18, 20).Radius(6).Center().Cursor(ui.CursorPointer)
	op := float32(0)
	if show {
		op = 1
	}
	g.Opacity(g.AnimateTo("vis", op, design.Cross))
	g.IgnoreInput(!show)

	tone := tk.Muted
	if marked {
		if mark.Color > 0 {
			tone, _ = courseMarkTone(tk, mark.Color)
		} else {
			tone = ink.text(tk)
		}
	}
	bg := ui.Transparent
	if g.Hovered() && show {
		bg = hoverWash(tk)
	}
	g.Background(g.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch && marked {
		skOutline(g, 6, withAlpha(tone, 0.78), 1.2, skSeed(lineID))
	}
	pressPose(g)
	g.Children(func() {
		if !marked {
			ui.Icon(c, lucide.Highlighter()).FontSize(11).TextColor(tk.Faint)
			return
		}
		switch {
		case tk.Festive:
			ui.Image(c, festiveFlake).Size(12, 12).TextColor(tone)
		case tk.Sketch:
			ui.Box(c).Size(8, 8).Radius(4).Background(tone)
		case mark.Color > 0:
			ui.Box(c).Size(9, 9).Radius(4.5).Background(tone)
		default:
			ui.Icon(c, lucide.StickyNote()).FontSize(12).TextColor(tone)
		}
	})
	if g.Clicked() && show {
		if selected && !a.courseSelClosing {
			a.closeCourseSelection(c)
		} else {
			a.courseSelectLine(c, lineID)
		}
		c.Invalidate()
	}
	return g
}

// courseProseNoteRow is the note strip under a marked sentence. It enters
// with a small drop, tints with the theme and opens the note card on click.
func (a *App) courseProseNoteRow(c *ui.Context, tk design.Palette, ink listenInk,
	lineID string, mark domain.CourseMark) ui.Element {
	tone := ink.text(tk)
	if mark.Color > 0 {
		tone, _ = courseMarkTone(tk, mark.Color)
	}
	row := ui.Row(c).Key("cnote:"+lineID).FillWidth().Margin(0, 2, 0, 8).Padding(7, 10).
		Radius(9).AlignItems(ui.Start).Gap(7).Cursor(ui.CursorPointer)
	row.OnClick(func() {})
	bg := withAlpha(tk.Accent, 0.045)
	switch {
	case tk.Festive:
		bg = withAlpha(tk.Gold, 0.06)
	case tk.Sketch:
		bg = withAlpha(tk.Warm, 0.10)
	}
	if row.Hovered() {
		bg = hoverWash(tk)
	}
	row.Background(row.AnimateColor("note-bg", bg, design.Cross))
	if tk.Sketch {
		row = skBox(row, tk, 9, skSeed("cn"+lineID))
	}
	if tk.Festive {
		row.Border(1, withAlpha(tk.Gold, 0.22))
	}
	design.Enter(c, row, "cnote-row:"+lineID, ui.Pose{Y: -4, Fade: 1}, design.Cross)
	row.Children(func() {
		switch {
		case tk.Festive:
			ui.Image(c, festiveBulb).Size(10, 14).TextColor(tk.Gold).MarginTop(2)
		case mark.Color > 0:
			ui.Box(c).Size(3, 14).Radius(2).Background(tone).MarginTop(3).Shrink(0)
		default:
			ui.Icon(c, lucide.StickyNote()).FontSize(12).TextColor(tk.Muted).MarginTop(2).Shrink(0)
		}
		text(c, strings.TrimSpace(mark.Note), 13, 400, tk.Muted).LineHeight(1.5).Grow(1).Basis(0)
	})
	if row.Clicked() {
		a.courseOpenNoteFor(c, lineID)
		c.Invalidate()
	}
	return row
}

// ---- floating selection bar and note card ---------------------------------

// courseBarAction is one text control of the floating bar or the note card.
// solid is the dark pill of 保存笔记; danger is the red state of an armed
// delete. Every state animates its fill and ink, and it sketches its outline
// in the hand-drawn theme.
func courseBarAction(c *ui.Context, tk design.Palette, key, label string,
	icon *ui.SVG, solid, danger bool) ui.Element {
	b := ui.ButtonBase(c).Key(key).Height(30).PaddingX(10).Radius(9).Row().
		AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	b.Label(label)
	bg, fg := ui.Transparent, tk.Muted
	switch {
	case solid:
		bg, fg = tk.Ink, tk.InkText
		if b.Hovered() {
			bg = mixColor(tk.Ink, tk.Surface, 0.16)
		}
	case danger:
		fg = tk.Error
		if b.Hovered() {
			bg = withAlpha(tk.Error, 0.12)
		}
	case b.Hovered():
		bg = hoverWash(tk)
		fg = tk.Text
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		col := withAlpha(tk.Ink, 0.36)
		if solid {
			col = withAlpha(tk.Ink, 0.82)
		}
		skOutline(b, 9, col, 1.35, skSeed(key))
		if solid {
			b.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
		}
	} else if tk.Festive {
		b.Border(1, withAlpha(tk.Gold, 0.28))
	}
	pressPose(b)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(12).TextColor(b.AnimateColor("fg", fg, design.Cross))
		}
		text(c, label, design.SizeCaption, 600, b.AnimateColor("fgt", fg, design.Cross))
	})
	return b
}

// courseSelBar is the floating capsule under a selected sentence.
func (a *App) courseSelBar(c *ui.Context, tk design.Palette, ink listenInk) {
	lineID := a.courseSelLine
	mark, _ := a.courseLineMark(lineID)
	hasMark := mark.Color > 0 || strings.TrimSpace(mark.Note) != ""
	closing := a.courseSelClosing
	if a.courseClearArm != "" && time.Since(a.courseClearArmAt) >= courseClearArm {
		a.courseClearArm = ""
	}

	bar := ui.Row(c).Key("cmark-bar").Padding(7, 9).Radius(16).Gap(5).
		AlignItems(ui.Center).Background(tk.Surface)
	if tk.Sketch {
		bar = skFrameStrong(bar, tk, 16)
	} else {
		border := tk.Border
		if tk.Festive {
			border = withAlpha(tk.Gold, 0.42)
		}
		bar.Border(1, border).
			Shadow(0, 16, 38, -14, ui.RGBA(0, 0, 0, 0.36))
	}
	bar.OnClick(func() {})
	if closing {
		design.Leaving(bar, ui.Pose{Y: 16, Scale: 0.94, Fade: 1})
	} else {
		design.Enter(c, bar, "cmark-bar·"+lineID+"·"+strconv.FormatInt(a.courseSelAt.UnixMilli(), 10),
			ui.Pose{Y: 16, Scale: 0.94, Fade: 1}, design.SpringPop)
	}
	bar.Children(func() {
		if tk.Festive {
			ui.Image(c, festiveFlake).Size(12, 12).TextColor(tk.Gold).Margin(0, 2)
		} else {
			ui.Icon(c, lucide.Highlighter()).FontSize(13).TextColor(tk.Muted).Margin(0, 2)
		}
		names := []string{"黄色高亮", "绿色高亮", "蓝色高亮", "粉色高亮"}
		for i := 1; i <= 4; i++ {
			i := i
			tone, soft := courseMarkTone(tk, i)
			active := mark.Color == i
			b := ui.ButtonBase(c).Key("cm-dot:"+itoa(i)).Label(names[i-1]).
				Size(24, 24).Radius(12).Center().Cursor(ui.CursorPointer)
			bg := ui.Transparent
			if active {
				bg = soft
			} else if b.Hovered() {
				bg = withAlpha(tone, 0.12)
			}
			b.Background(b.AnimateColor("dot-bg", bg, design.Spring))
			if tk.Sketch && active {
				skOutline(b, 12, withAlpha(tk.Ink, 0.8), 1.5, skSeed("dot"+itoa(i)))
			}
			pressPose(b)
			b.Children(func() {
				dot := ui.Box(c).Size(16, 16).Radius(8).Background(tone)
				scale := float32(1)
				if active {
					scale = 1.16
				}
				dot.AnimatePose(ui.Pose{Scale: scale}, design.SpringPop)
				dot.Children(func() {
					if active {
						ui.Icon(c, lucide.Check()).FontSize(10).TextColor(courseMarkInk(tone))
					}
				})
			})
			if b.Clicked() && !closing {
				target := i
				if active {
					target = 0
				}
				a.courseSetMark(c, lineID, target, "", true, false)
				a.courseClearArm = ""
				a.courseClearArmAt = time.Time{}
				c.Invalidate()
			}
		}
		sep := ui.Box(c).Width(1).Height(20).Background(tk.Border).Margin(0, 3)
		if tk.Festive {
			sep.Background(withAlpha(tk.Gold, 0.26))
		}
		_ = sep

		hasNote := strings.TrimSpace(mark.Note) != ""
		noteLabel := "写笔记"
		if hasNote {
			noteLabel = "编辑笔记"
		}
		noteOpen := a.courseNoteOpen && a.courseNoteLine == lineID && !a.courseNoteClosing
		nb := courseBarAction(c, tk, "cm-note", noteLabel, lucide.PencilLine(), false, false)
		if noteOpen {
			nb.Background(tk.Well)
		}
		if nb.Clicked() && !closing {
			if a.courseNoteOpen && a.courseNoteLine == lineID {
				a.closeCourseNote(c)
			} else {
				a.courseOpenNoteFor(c, lineID)
			}
			c.Invalidate()
		}

		if !hasMark {
			cb := ui.Row(c).Key("cm-clear").Height(30).PaddingX(10).Radius(9).Row().
				AlignItems(ui.Center).Gap(5).Opacity(0.35)
			cb.Label("清除标记")
			cb.Children(func() {
				ui.Icon(c, lucide.Trash2()).FontSize(12).TextColor(tk.Faint)
				text(c, "清除标记", design.SizeCaption, 600, tk.Faint)
			})
		} else {
			armed := a.courseClearArm == lineID && !a.courseClearArmAt.IsZero()
			clearLabel := "清除标记"
			if armed {
				clearLabel = "再点一次清除"
			}
			cb := courseBarAction(c, tk, "cm-clear", clearLabel, lucide.Trash2(), false, armed)
			if cb.Clicked() && !closing {
				if armed {
					a.courseClearMark(c, lineID)
				} else {
					a.courseClearArm = lineID
					a.courseClearArmAt = time.Now()
					c.After(courseClearArm + 10*time.Millisecond)
				}
				c.Invalidate()
			}
		}

		xb := ui.ButtonBase(c).Key("cm-close").Label("收起高亮工具条").Size(28, 28).
			Radius(9).Center().Cursor(ui.CursorPointer)
		bg := ui.Transparent
		if xb.Hovered() {
			bg = hoverWash(tk)
		}
		xb.Background(xb.AnimateColor("bg", bg, design.Cross))
		pressPose(xb)
		xb.Children(func() {
			ui.Icon(c, lucide.X()).FontSize(13).TextColor(tk.Muted)
		})
		if xb.Clicked() && !closing {
			a.closeCourseSelection(c)
		}
	})
}

// courseNoteCard is the small editor floating above the bar: the sentence it
// belongs to, the note field, and save / delete / cancel.
func (a *App) courseNoteCard(c *ui.Context, tk design.Palette, ink listenInk) {
	lineID := a.courseNoteLine
	mark, _ := a.courseLineMark(lineID)
	meta := a.courseMarkMeta(lineID)
	quote := strings.TrimSpace(meta.Quote)
	if quote == "" {
		quote = strings.TrimSpace(mark.Quote)
	}
	if quote == "" {
		quote = strings.TrimSpace(mark.Note)
	}
	closing := a.courseNoteClosing
	hasNote := strings.TrimSpace(mark.Note) != ""

	card := ui.Column(c).Key("cnote-card").Width(460).Padding(14).Radius(16).Gap(10).
		Background(tk.Surface)
	if tk.Sketch {
		card = skFrame(card, tk, 15)
	} else {
		border := tk.Border
		if tk.Festive {
			border = withAlpha(tk.Gold, 0.36)
		}
		card.Border(1, border).
			Shadow(0, 18, 44, -16, ui.RGBA(0, 0, 0, 0.38))
	}
	card.OnClick(func() {})
	if closing {
		design.Leaving(card, ui.Pose{Y: 10, Scale: 0.97, Fade: 1})
	} else {
		design.Enter(c, card, "cnote-card·"+lineID+"·"+strconv.FormatInt(a.courseNoteAt.UnixMilli(), 10),
			ui.Pose{Y: 10, Scale: 0.97, Fade: 1}, design.Settle)
	}
	if a.courseNoteArm != "" && time.Since(a.courseNoteArmAt) >= courseClearArm {
		a.courseNoteArm = ""
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if tk.Festive {
				ui.Image(c, festiveBulb).Size(10, 15).TextColor(tk.Gold)
			} else {
				ui.Icon(c, lucide.StickyNote()).FontSize(12).TextColor(ink.text(tk))
			}
			text(c, "句子笔记", design.SizeMicro, 650, tk.Muted).LetterSpacing(0.3)
			ui.Spacer(c).Grow(1)
			text(c, "⌘↵ 保存 · Esc 收起", design.SizeMicro, 400, tk.Faint)
		})
		if quote != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
				barCol := tk.Border
				if tk.Festive {
					barCol = withAlpha(tk.Gold, 0.55)
				}
				ui.Box(c).Width(3).Height(16).Radius(2).Shrink(0).Background(barCol).MarginTop(2)
				text(c, quote, 13, 500, tk.Muted).LineHeight(1.45).Grow(1).Basis(0).
					MaxLines(2).Ellipsis("…")
			})
		}
		area := ui.TextArea(c, &a.courseNoteDraft).FillWidth().
			MinHeight(84).FontSize(14).LineHeight(1.5).Padding(10).Radius(10).
			Background(tk.Well).Border(1, tk.Border).Label("笔记内容")
		area.Placeholder("写下这句的意思、用法或自己的例句…")
		if a.courseNoteFocus && !closing {
			area.Focus()
			a.courseNoteFocus = false
		}
		area = area.OnTextKey(func(k ui.TextKey) bool {
			if closing {
				return false
			}
			if k.Key == ui.KeyEscape && k.Mods == 0 {
				a.closeCourseNote(c)
				return true
			}
			if k.Key == ui.KeyEnter && k.Mods == ui.Cmd {
				a.saveCourseNote(c)
				return true
			}
			return false
		})
		if tk.Sketch {
			area = skField(area, tk, 10)
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if hasNote {
				armed := a.courseNoteArm == lineID && !a.courseNoteArmAt.IsZero()
				label := "删除笔记"
				if armed {
					label = "再点一次删除"
				}
				db := courseBarAction(c, tk, "cnote-del", label, lucide.Trash2(), false, true)
				if db.Clicked() && !closing {
					if armed {
						a.deleteCourseNote(c)
					} else {
						a.courseNoteArm = lineID
						a.courseNoteArmAt = time.Now()
						c.After(courseClearArm + 10*time.Millisecond)
					}
					c.Invalidate()
				}
			}
			ui.Spacer(c).Grow(1)
			cancel := courseBarAction(c, tk, "cnote-cancel", "取消", nil, false, false)
			if cancel.Clicked() && !closing {
				a.closeCourseNote(c)
			}
			save := courseBarAction(c, tk, "cnote-save", "保存笔记", lucide.Check(), true, false)
			if save.Clicked() && !closing {
				a.saveCourseNote(c)
			}
		})
	})
}

// courseMarksLayer draws the floating selection bar, note card and drawer.
// It runs before the page's other sheets so the drawer layers over the bar.
func (a *App) courseMarksLayer(c *ui.Context, tk design.Palette, ink listenInk) {
	// Finish the exits that keep their element on screen for the motion.
	if a.courseSelClosing && a.courseSelLine != "" {
		if time.Since(a.courseSelCloseAt) >= design.SheetExit {
			a.courseSelClosing = false
			a.courseSelLine = ""
			a.courseClearArm = ""
			a.courseClearArmAt = time.Time{}
		} else {
			c.After(time.Until(a.courseSelCloseAt.Add(design.SheetExit)))
		}
	}
	if a.courseNoteClosing && a.courseNoteLine != "" {
		if time.Since(a.courseNoteCloseAt) >= design.SheetExit {
			a.courseNoteClosing = false
			a.courseNoteLine = ""
			a.courseNoteDraft = ""
			a.courseNoteArm = ""
			a.courseNoteArmAt = time.Time{}
		} else {
			c.After(time.Until(a.courseNoteCloseAt.Add(design.SheetExit)))
		}
	}
	if a.courseClearArm != "" && time.Since(a.courseClearArmAt) >= courseClearArm {
		a.courseClearArm = ""
	}
	if a.courseNoteArm != "" && time.Since(a.courseNoteArmAt) >= courseClearArm {
		a.courseNoteArm = ""
	}
	if a.courseMarksArm != "" && time.Since(a.courseMarksArmAt) >= courseClearArm {
		a.courseMarksArm = ""
	}

	if !a.courseMarksOpen && !a.courseMarksClosing &&
		c.KeyDown(ui.KeyEscape) && !c.FocusTakesText() {
		if a.courseNoteOpen {
			a.closeCourseNote(c)
		} else if a.courseSelLine != "" && !a.courseSelClosing {
			a.closeCourseSelection(c)
		}
	}

	showBar := a.courseSelLine != ""
	showNote := (a.courseNoteOpen || a.courseNoteClosing) && a.courseNoteLine != ""
	if showBar || showNote {
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(22).Center().PassThrough().Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(8).PassThrough().Children(func() {
				if showNote {
					a.courseNoteCard(c, tk, ink)
				}
				if showBar {
					a.courseSelBar(c, tk, ink)
				}
			})
		})
	}

	if a.courseMarksOpen || a.courseMarksClosing {
		a.courseMarksDrawer(c, tk, ink)
	}
}

// ---- notes drawer ---------------------------------------------------------

func (a *App) courseMarksDrawer(c *ui.Context, tk design.Palette, ink listenInk) {
	if a.courseMarksClosing {
		if time.Since(a.courseMarksCloseAt) >= design.SheetExit {
			a.courseMarksClosing = false
			a.courseMarksArm = ""
			a.courseMarksArmAt = time.Time{}
			a.courseMarksScroll = ui.ScrollState{}
			return
		}
		c.After(time.Until(a.courseMarksCloseAt.Add(design.SheetExit)))
	}
	close := func() { a.closeCourseMarks(c) }
	sheetScrim(c, tk, a.courseMarksClosing, true, close)
	_, winH := c.Size()
	ui.Overlay(c, func() {
		sheet := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
		sheet.Children(func() {
			panel := ui.Column(c).Absolute().Right(0).Top(0).Width(courseMarksW).Height(winH).
				Radius(18, 0, 0, 18).Modal()
			panel.OnClick(func() {})
			if a.courseMarksClosing {
				panel.PassThrough()
			}
			k := windowIn(a.courseMarksAt, a.courseMarksCloseAt, a.courseMarksClosing)
			windowLook(c, tk, panel, k, a.courseMarksClosing, func() {
				a.courseMarksBody(c, tk, ink, close)
			})
		})
		if sheet.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
	})
}

// courseMarksBody is the drawer's content: header, filter chips, the list of
// marks and a quiet footer.
func (a *App) courseMarksBody(c *ui.Context, tk design.Palette, ink listenInk, close func()) {
	slug := a.courseLineSlug()
	entries := a.courseMarkEntries(slug)
	total, highlights, notes := 0, 0, 0
	for _, e := range entries {
		total++
		if e.m.Color > 0 {
			highlights++
		}
		if strings.TrimSpace(e.m.Note) != "" {
			notes++
		}
	}

	ui.Column(c).FillWidth().Shrink(0).Padding(16, 16, 10, 16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			badge := ui.Box(c).Size(34, 34).Radius(11).Center().Shrink(0).Background(ink.tint)
			badge.Children(func() {
				if tk.Festive {
					ui.Image(c, festiveFlake).Size(16, 16).TextColor(tk.Gold)
				} else {
					ui.Icon(c, lucide.Highlighter()).FontSize(15).TextColor(ink.text(tk))
				}
			})
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
					text(c, "高亮与笔记", 16, 700, tk.Text)
					if tk.Festive {
						ui.Image(c, festiveFlake).Size(9, 9).TextColor(tk.Gold).Opacity(0.8)
					}
				})
				sub := "还没有标记 · 仅保存在本机"
				if total > 0 {
					sub = itoa(total) + " 处标记 · " + itoa(highlights) + " 处高亮 · " + itoa(notes) + " 条笔记"
				}
				text(c, sub, design.SizeMicro, 400, tk.Faint)
			})
			xb, clicked := iconButton(c, tk, lucide.X(), 14, 30, tk.Muted)
			xb.Label("关闭笔记")
			if clicked && !a.courseMarksClosing {
				close()
			}
		})
		if total > 0 {
			type filterDef struct {
				label, short string
				n            int
			}
			filters := []filterDef{
				{"全部标记", "全部", total},
				{"高亮标记", "高亮", highlights},
				{"笔记标记", "笔记", notes},
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				for i, f := range filters {
					i, f := i, f
					on := a.courseMarksFilter == i
					ch := ui.ButtonBase(c).Key("cmf:" + itoa(i)).Label(f.label).
						Height(28).PaddingX(10).Radius(9).Row().AlignItems(ui.Center).
						Gap(5).Cursor(ui.CursorPointer)
					bg, fg := tk.Well, tk.Muted
					if on {
						bg, fg = tk.Accent, tk.AccentText
					} else if ch.Hovered() {
						bg, fg = hoverWash(tk), tk.Text
					}
					if tk.Festive && on {
						bg, fg = withAlpha(tk.Gold, 0.22), tk.Text
					}
					ch.Background(ch.AnimateColor("bg", bg, design.Cross))
					if tk.Sketch {
						if on {
							ch.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.2))
							skOutline(ch, 9, withAlpha(tk.Ink, 0.82), 1.5, skSeed(f.label))
						} else {
							skOutline(ch, 9, withAlpha(tk.Ink, 0.32), 1.2, skSeed(f.label))
						}
					}
					pressPose(ch)
					ch.Children(func() {
						fgAnim := ch.AnimateColor("fg", fg, design.Cross)
						text(c, f.short, design.SizeCaption, pickN(500, 650, on), fgAnim)
						ui.Box(c).Height(16).MinWidth(16).PaddingX(4).Radius(8).Center().
							Background(withAlpha(fgAnim, 0.14)).Children(func() {
							text(c, itoa(f.n), 9, 700, fgAnim)
						})
						if on && tk.Festive {
							ui.Image(c, festiveFlake).Size(6, 6).Absolute().Right(4).Top(4).
								TextColor(tk.AccentText).Opacity(0.7).IgnoreInput(true)
						}
					})
					if ch.Clicked() && !a.courseMarksClosing {
						a.courseMarksFilter = i
						a.courseMarksArm = ""
						a.courseMarksArmAt = time.Time{}
						a.courseMarksScroll = ui.ScrollState{}
						c.Invalidate()
					}
				}
			})
		}
	})

	scroll := ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.courseMarksScroll)
	scroll.Children(func() {
		col := ui.Column(c).FillWidth().Padding(4, 14, 16, 14).Gap(8)
		col.Children(func() {
			shown := 0
			for _, e := range entries {
				if !courseMarkPasses(e.m, a.courseMarksFilter) {
					continue
				}
				shown++
				a.courseMarkItem(c, tk, ink, e)
			}
			if shown == 0 {
				a.courseMarksEmpty(c, tk, ink, total == 0)
			}
		})
	})

	ui.Box(c).Shrink(0).Padding(10, 16, 14, 16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if tk.Festive {
				ui.Image(c, festiveFlake).Size(9, 9).TextColor(tk.Gold).Opacity(0.75)
			}
			text(c, "点任意一条跳回原文；标记保存在这台电脑上。", design.SizeMicro, 400, tk.Faint)
		})
	})
}

func courseMarkPasses(m domain.CourseMark, filter int) bool {
	switch filter {
	case 1:
		return m.Color > 0
	case 2:
		return strings.TrimSpace(m.Note) != ""
	}
	return true
}

// courseMarkStepTitle finds a step's title from its key.
func (a *App) courseMarkStepTitle(stepKey string) string {
	if stepKey == "" {
		return ""
	}
	slug := a.courseLineSlug()
	for i, st := range a.courseLesson.Steps {
		if courseStepKey(slug, st, i) == stepKey {
			return st.Title
		}
	}
	return ""
}

// courseMarkWhen is a compact relative time for a mark.
func courseMarkWhen(upAt, at int64) string {
	t := upAt
	if t == 0 {
		t = at
	}
	if t <= 0 {
		return ""
	}
	d := time.Since(time.Unix(t, 0))
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + " 分钟前"
	case d < 24*time.Hour:
		return itoa(int(d/time.Hour)) + " 小时前"
	case d < 7*24*time.Hour:
		return itoa(int(d/(24*time.Hour))) + " 天前"
	}
	return time.Unix(t, 0).Format("2006-01-02")
}

// courseMarksEmpty is the drawer's friendly zero state.
func (a *App) courseMarksEmpty(c *ui.Context, tk design.Palette, ink listenInk, noMarks bool) {
	box := ui.Column(c).FillWidth().Padding(22, 18).Radius(14).Gap(8).
		AlignItems(ui.Center).Background(tk.Well)
	if tk.Sketch {
		box = skFrame(box, tk, 14)
	}
	design.Enter(c, box, "cmarks-empty", ui.Pose{Y: 8, Fade: 1}, design.Settle)
	box.Children(func() {
		ring := ui.Box(c).Size(46, 46).Radius(23).Center().Background(ink.tint)
		ring.Children(func() {
			if tk.Festive {
				ui.Image(c, festiveFlake).Size(20, 20).TextColor(tk.Gold)
			} else if tk.Sketch {
				ui.Image(c, sketchPencil).Size(30, 12).TextColor(tk.Accent)
			} else {
				ui.Icon(c, lucide.Highlighter()).FontSize(19).TextColor(ink.text(tk))
			}
		})
		title, sub := "还没有高亮或笔记", "点击任意一句正文即可选中它，再点色块高亮或写下自己的笔记。"
		if !noMarks {
			title, sub = "这个筛选下没有标记", "换一个筛选看看。"
		}
		text(c, title, design.SizeCaption, 650, tk.Text).MarginTop(2)
		text(c, sub, design.SizeMicro, 400, tk.Muted).TextAlign(ui.Center).LineHeight(1.5)
	})
}

// courseMarkItem is one mark in the drawer: its colour rail, the sentence,
// the note if any, when it was made, and jump / delete controls. It leaves
// with the app's card exit when deleted.
func (a *App) courseMarkItem(c *ui.Context, tk design.Palette, ink listenInk, e courseMarkEntry) {
	id, m := e.id, e.m
	armed := a.courseMarksArm == id && !a.courseMarksArmAt.IsZero()
	card := ui.Column(c).Key("cmark-item:"+id).FillWidth().Padding(11, 11).Radius(12).
		Gap(6).Cursor(ui.CursorPointer)
	card.OnClick(func() {})
	card.Transition(design.ExitTransition(design.CardPose))
	bg := tk.Well
	if card.Hovered() {
		bg = hoverWash(tk)
	}
	card.Background(card.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutlineHover(card, 12, withAlpha(tk.Ink, 0.34), 1.2, skSeed(id), card.Hovered())
	} else if tk.Festive {
		card.Border(1, withAlpha(tk.Gold, 0.20))
	}
	design.Enter(c, card, "cmark-in", ui.Pose{Y: 7, Fade: 1}, design.Settle)

	acted := false
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(9).Children(func() {
			railCol := tk.Faint
			if m.Color > 0 {
				tone, _ := courseMarkTone(tk, m.Color)
				railCol = tone
			}
			ui.Box(c).Width(4).Height(30).Radius(2).Background(railCol).Shrink(0).MarginTop(2)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
				quote := strings.TrimSpace(m.Quote)
				if quote == "" {
					quote = "（句子已变更）"
				}
				text(c, quote, design.SizeCaption, 600, tk.Text).LineHeight(1.45).
					MaxLines(2).Ellipsis("…")
				if strings.TrimSpace(m.Note) != "" {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(5).Children(func() {
						if tk.Festive {
							ui.Image(c, festiveBulb).Size(10, 14).TextColor(tk.Gold).MarginTop(1)
						} else {
							ui.Icon(c, lucide.StickyNote()).FontSize(11).TextColor(tk.Muted).MarginTop(2)
						}
						text(c, strings.TrimSpace(m.Note), 12.5, 400, tk.Muted).LineHeight(1.45).
							Grow(1).Basis(0).MaxLines(3).Ellipsis("…")
					})
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
					if st := a.courseMarkStepTitle(m.Step); st != "" {
						text(c, st, 10, 500, tk.Faint).MaxLines(1).Ellipsis("…")
						text(c, "·", 10, 400, tk.Faint)
					}
					if when := courseMarkWhen(m.UpAt, m.At); when != "" {
						text(c, when, 10, 400, tk.Faint)
					}
					ui.Spacer(c).Grow(1)
					if armed {
						text(c, "再点一次删除", 10, 600, tk.Error)
					}
					text(c, "跳转", 10, 600, tk.Muted)
					ui.Icon(c, lucide.ChevronRight()).FontSize(11).TextColor(tk.Muted)
					del, delClicked := iconButton(c, tk, lucide.Trash2(), 12, 26,
						pick(tk.Faint, tk.Error, armed))
					del.Label("删除标记")
					if armed {
						del.Background(withAlpha(tk.Error, 0.14))
					}
					if delClicked && !a.courseMarksClosing {
						acted = true
						if armed {
							a.deleteMarkFromDrawer(c, id)
						} else {
							a.courseMarksArm = id
							a.courseMarksArmAt = time.Now()
							c.After(courseClearArm + 10*time.Millisecond)
							c.Invalidate()
						}
					}
				})
			})
		})
	})
	if card.Clicked() && !acted && !a.courseMarksClosing {
		a.jumpToCourseMark(c, id)
	}
}

// courseMarksButton is the lesson head's single entry into the notes drawer.
func (a *App) courseMarksButton(c *ui.Context, tk design.Palette, ink listenInk, l speecher.CourseLesson) {
	n := a.courseMarkCount(l.Slug)
	b := ui.ButtonBase(c).Key("coursemarks").Label("高亮与笔记").Height(26).
		PaddingX(9).Radius(8).Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	active := a.courseMarksOpen && !a.courseMarksClosing
	bg, fg := tk.Well, tk.Muted
	if active {
		bg, fg = ink.tint, ink.text(tk)
	} else if b.Hovered() {
		bg, fg = hoverWash(tk), tk.Text
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutline(b, 8, withAlpha(tk.Ink, 0.45), 1.25, skSeed("coursemarks"))
	} else if tk.Festive {
		b.Border(1, withAlpha(tk.Gold, 0.32))
	}
	pressPose(b)
	b.Children(func() {
		fgAnim := b.AnimateColor("fg", fg, design.Cross)
		ui.Icon(c, lucide.Highlighter()).FontSize(11).TextColor(fgAnim)
		text(c, "高亮与笔记", design.SizeMicro, 600, fgAnim)
		if n > 0 {
			ui.Box(c).Height(16).MinWidth(16).PaddingX(4).Radius(8).Center().
				Background(tk.Accent).Children(func() {
				text(c, itoa(n), 9, 700, tk.AccentText)
			})
		}
	})
	if b.Clicked() {
		if a.courseMarksOpen && !a.courseMarksClosing {
			a.closeCourseMarks(c)
		} else {
			a.openCourseMarks(c)
		}
		c.Invalidate()
	}
}
