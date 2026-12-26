package views

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/dictionary"
	"lilt/internal/domain"
	"lilt/internal/inputmethod"
	"lilt/internal/listening"
	"lilt/internal/online"
	"lilt/internal/sfx"
	"lilt/internal/speech"
	"lilt/internal/speecher"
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
	// ScreenBooks is the shelf: every word book the app carries.
	ScreenBooks
	// ScreenDict is one book's own page: what it holds, and the way in.
	ScreenDict
	// ScreenWords is every word the learner has met: the page the 统计
	// count opens, where the vocabulary can be searched and reviewed.
	ScreenWords
	// ScreenLab is the question-kind test bench: every shape in one place,
	// so a new one can be looked at without hunting through lessons.
	ScreenLab
	// ScreenListening is the New Concept English shelf: a second app inside
	// the same window, reached from the switcher at the top left.
	ScreenListening
	// ScreenTyping is the keyboard app: words and sentences from the
	// learner's own books, typed for speed and fluency.
	ScreenTyping
	// ScreenOnline is the whole online library: a page of its own rather than
	// a sheet over the shelf, because browsing it is a place a learner stays.
	ScreenOnline
	// ScreenReading is the reading app: graded English passages with
	// comprehension questions and read-aloud speech.
	ScreenReading
	// ScreenCourse is the grammar course: 180 lessons from A1 to C1 with
	// explanations, pronunciation, dialogues and exercises.
	ScreenCourse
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
	// Wrong is the words this run got wrong, in the order they were
	// missed. The screen offers them back as a short run of their own,
	// because the words a learner just failed are the ones worth ten more
	// minutes.
	Wrong   []string
	Perfect bool
	// Level is the rank after this run and PrevLevel before it, so the
	// screen can say when one was earned.
	Level     int
	PrevLevel int
	// Into and Need are the experience inside the current rank.
	Into, Need int

	// Jump marks the result of a placement test. Note is the sentence the
	// screen shows instead of a lesson's usual line, and Unit/Book are
	// where a pass lands the learner.
	Jump     bool
	JumpPass bool
	Note     string
	Unit     int
	Book     string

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

	// listenCtx marks a shared page — 我的, 设置 — as reached from 听力
	// rather than from the word path. The top bar then keeps the listening
	// name where the word-book tabs would be, so a learner can tell which
	// app the page belongs to and the way back leads there.
	listenCtx bool
	// typeCtx is the same idea for 打字.
	typeCtx bool
	// readCtx is the same idea for 阅读.
	readCtx bool
	// courseCtx is the same idea for 课程.
	courseCtx bool

	// IMEAuto lets a focused text field switch the system keyboard to an
	// English layout and put the previous source back on the way out. It is
	// off in tests and in the screenshot harness, where the window is never
	// typed into and the machine's input source is not ours to change.
	IMEAuto bool
	// imeWanted is set during a frame by a focused field; imeActive says
	// English was switched on and still has to be restored.
	imeWanted bool
	imeActive bool

	// The typing app: its page (0 shelf, 1 round, 2 result), the choices the
	// next round uses, and the live state of the round on screen.
	typingView        int
	typingMode        int
	typingSource      int
	typingCount       int
	typingCountText   string
	countFieldFocused bool
	// typingRoundLesson is the lesson a 本课 round was drawn from. It is
	// fixed when the round begins: only this source finishes a lesson.
	typingRoundLesson string
	// typingRoundBook and typingRoundGroup are the whole-book source a round
	// was drawn from. Both are pinned at the start so a later book change can
	// never write the group into the wrong book.
	typingRoundBook  string
	typingRoundGroup int
	typingRoundSize  int
	typingScroll     ui.ScrollState
	typingQueue      []typingItem
	typingIdx        int
	typingTyped      string
	typingSeen       string
	// typingPass is which repetition of the current word is being written;
	// the settings can ask for a word three times, five times, or forever.
	typingPass int
	// typingSetOpen is the small settings popover on the typing page.
	typingSetOpen bool
	typingSetAt   time.Time
	// typingBookOpen is the book shelf of the typing app: a small page for
	// choosing which word list the hands practise, kept apart from the book
	// the path is studying.
	typingBookOpen     bool
	typingBookAt       time.Time
	typingBookQuery    string
	typingBookScroll   ui.ScrollState
	typingBookScrolled bool
	// typingCardOpen is the result's share card: a ticket of the round,
	// raised over the page.
	typingCardOpen bool
	typingCardAt   time.Time
	// typingResultAt is when the result page arrived; the hero figures and
	// stat cards count and deal themselves in from that instant.
	typingResultAt  time.Time
	typingResultRun uint64
	// burstPieces are the paper scraps of the current settlement. They are
	// tossed once when the result lands, from a fresh seed every round, and
	// painted by one draw callback: no element per scrap, no keyframes.
	burstPieces []confettiPiece
	burstSeed   uint64
	// The share card's artwork is built once per round and kept until the
	// numbers change, so drawing the card costs one image lookup per frame
	// and saving it encodes the same artwork the learner just saw.
	ticketSVG    *ui.SVG
	ticketKey    string
	ticketSaveCh chan ticketSaveResult
	ticketSaving bool
	ticketNote   string
	ticketNoteAt time.Time
	// typingShakeAt and typingClearAt are one mistake's two beats: the word
	// gives a short shake, then the line is emptied so it can be written
	// again from its first letter.
	typingShakeAt   time.Time
	typingClearAt   time.Time
	typingFocus     bool
	typingStarted   time.Time
	typingAdvanceAt time.Time
	typingRunKeys   map[string]domain.TypingKey
	// typingReviewed is the words this round has already folded into the
	// memory schedule, so a word walked back to and typed again counts once.
	typingReviewed map[string]bool
	// typingListOpen is the round's word list: a sheet of every word in this
	// sitting, with its own entrance and retreat. The retreat keeps the sheet
	// on screen for its own duration, so the close is a motion, not a cut.
	typingListOpen    bool
	typingListClosing bool
	// typingListScrolled says the list has already found the current word;
	// it is set on the first frame the sheet draws.
	typingListScrolled bool
	typingListAt       time.Time
	typingListCloseAt  time.Time
	// typingListFrames counts the frames the retreat has been drawn for. A
	// frame that takes longer than the retreat itself must not skip it.
	typingListFrames int
	typingListScroll ui.ScrollState
	// typingHint is the one line the footer borrows for a moment after a
	// submission that did not match, so a wrong Enter says something back.
	typingHint   string
	typingHintAt time.Time
	// typingRunWords is the same record by word, so the words that were
	// missed can be offered again; typingRunWrong keeps this round's misses
	// in the order they happened, for the result page.
	typingRunWords  map[string]domain.TypingWord
	typingRunWrong  []string
	typingAttempts  int
	typingCorrect   int
	typingErrors    int
	typingCombo     int
	typingBestCombo int
	typingItemErr   bool
	typingRunWPM    float64
	typingRunAcc    float64
	typingRunSecs   float64
	typingRunChars  int
	// typingAuto types each prompt by itself, for the screenshot harness: it
	// walks a whole round to the result without a keyboard.
	typingAuto bool

	sess   *domain.Session
	result *Result

	// knowAt is the two-beat exit for a word the learner already owns: the
	// card settles, a check lands on it, and only then does the lesson move
	// on. knowWord and knowHead remember what the check is about while the
	// introduction is still under it.
	knowAt   time.Time
	knowWord string
	knowHead string

	homeScroll     ui.ScrollState
	reviewScroll   ui.ScrollState
	statsScroll    ui.ScrollState
	settingsScroll ui.ScrollState
	lessonScroll   ui.ScrollState
	dictScroll     ui.ScrollState
	unitScroll     ui.ScrollState
	booksScroll    ui.ScrollState

	// unitOpen is the unit whose page is showing, and going back returns to
	// the path where the learner left it.
	unitOpen int

	// dictOpen is the word book whose page is showing.
	dictOpen string

	// dictAll is the book's whole word list, open over its page, with the
	// query typed into it and the place its list was left at.
	dictAll bool
	// The whole-word-list sheet, kept for the length of its retreat.
	allClosing bool
	allCloseAt time.Time
	dictQuery  string
	dictAllAt  ui.ListState

	// The update panel: open over the settings page, searchable and
	// filtered by the part of the app a release touched.
	relOpen bool
	// A sheet on its way out keeps its state until its retreat has played;
	// these two say when it started.
	relClosing  bool
	relCloseAt  time.Time
	exitClosing bool
	// exitCloseFrames counts the frames the retreat has been drawn for. A
	// frame that takes longer than the retreat itself must not skip it: the
	// sheet is on screen the moment it starts leaving, and it goes after it
	// has been seen leaving.
	exitCloseFrames int
	exitCloseAt     time.Time
	relQuery        string
	relFilter       int
	// The changelog is long and mostly history: it is built a batch at a
	// time, and another batch arrives as the list nears its end. relKey is
	// the query and filter the batch count belongs to.
	relScroll ui.ScrollState
	relShown  int
	relKey    string

	// navDir is which way the last page turn went: 1 forward, -1 back, 0
	// for a tab or a return home. The page entrance reads it, so the
	// direction a learner moved is legible in the first frame.
	navDir int

	// The learned-words page: its query, its filter, the row whose details
	// are open, and the place the list was left at.
	wordsScroll ui.ScrollState
	wordsQuery  string
	wordsFilter int
	wordsOpen   string
	wordsAt     ui.ListState

	// The lookup window: a small panel over whatever page is showing, for
	// looking a word up by spelling or by meaning. findKey is the query its
	// results were computed for, so the dictionary is searched when the
	// query changes rather than on every frame.
	findOpen   bool
	findAt     time.Time
	findQuery  string
	findKey    string
	findHits   []domain.Word
	findSel    int
	findFocus  bool
	findScroll ui.ScrollState
	// A word the shelf does not hold is looked up online, in both languages.
	// findTypedAt debounces a request while a word is still being typed, and
	// findCh carries the answer back to the drawing thread.
	findWeb        *dictionary.Result
	findWebErr     string
	findWebLoading bool
	findTypedAt    time.Time
	findPulseAt    time.Time
	findDetailAt   time.Time
	findCh         chan findWebOutcome
	// findWords is the shelf's reading of a line that was looked up as a
	// whole: each word or collocation it knows, in the order it is said.
	// It is worked out once, when the answer arrives, not per frame.
	findWords []domain.Word

	// The lookup's small memory: queries answered this sitting are kept so
	// going back to a word, or deleting a letter to a prefix already
	// searched, is answered without touching the shelf again. Both maps are
	// bounded and dropped when they grow past their cap, so the lookup
	// never becomes a second library in memory.
	findCache    map[string][]domain.Word
	findWebCache map[string]cachedFindWeb
	// findRun counts queries, so each new set of matches deals itself in
	// again rather than inheriting the previous list's settled poses.
	findRun      uint64
	findResultAt time.Time
	// findCopiedAt is when the translation was last put on the clipboard;
	// the copy button reads "已复制" for a moment after.
	findCopiedAt time.Time
	// findCopied remembers, per copied value, when its button last said
	// "已复制", so each result's button animates on its own.
	findCopied map[string]time.Time
	// skSelScrolls keeps each hand-drawn drop-down's list scrolled place.
	skSelScrolls map[string]*ui.ScrollState

	// hoverSaid is the word a lookup card last read aloud, so resting on a
	// word says it once rather than on every frame the card is drawn.
	// hoverKey and hoverAt give the pointer an intent period: passing over a
	// word on the way somewhere else must not make the app talk.
	hoverSaid string
	hoverKey  string
	hoverAt   time.Time

	// frameAt is when the frame being drawn began. The key that submits a
	// typed answer and the key that continues past the verdict can be the
	// same Enter; an answer given during this frame must not also be
	// skipped past in it.
	frameAt time.Time
	// dayKey is the calendar day the current frame belongs to, so a window
	// left open across midnight still notices a broken streak.
	dayKey string
	// prewarmAsked is set by the startup timer and consumed on the drawing
	// thread; readPrewarmAt delays the second catalogue so the two large
	// pages never decode at the same time.
	prewarmAsked  atomic.Bool
	readPrewarmAt time.Time

	// advanceHeld is whether Space or Enter was held in the last frame.
	// Continue waits for a fresh press: the hold that submitted an answer
	// must not also skip its verdict.
	advanceHeld bool

	// speakAt is when the first question of a run may be spoken. The voice
	// waits for the lesson page to arrive instead of talking over its
	// entrance.
	speakAt time.Time

	// The lookup card: the entry it is showing, the word it is anchored
	// to, and the moment it may close. It lives at window level so it is
	// not clipped by the sentence's card and can be entered by the
	// pointer, which a tooltip cannot be.
	lookupOn bool
	// lookupClick marks a card opened by a tap on a word in a long article.
	// Those cards stay put until the reader taps elsewhere: hovering while
	// reading a whole passage must never flash a card under the pointer.
	lookupClick bool
	lookupHit   domain.Hit
	// lookupKey is the one occurrence the card belongs to. A sentence with
	// the same word twice must mark only the word under the pointer.
	lookupKey    string
	lookupAnchor ui.Rect
	lookupUntil  time.Time
	lookupH      float32

	// The build exercise's moving pieces: the rects the line left the chips
	// at, and the chip being dragged. chipRun is the per-token animation
	// count: tapping a piece replays its landing, and only that piece's.
	chipRun    map[int]uint64
	buildKey   string
	buildEnter uint64
	// bankRects is where each token's cell sat last frame, in the bank or as
	// its empty slot. A piece put back flies to that place; a piece taken out
	// flies from where it was standing. flyFrom is where a piece that is in
	// the air started.
	bankRects []ui.Rect
	flyFrom   map[int]ui.Rect
	// flyWait marks a piece that has been placed but not yet measured in the
	// line, so the bank keeps drawing it for the one frame in between. land*
	// is a piece that was just dropped: how far it still has to travel to
	// the slot it landed in, and which play of it this is.
	flyWait map[int]bool
	// flying is every piece in the air, by token: a flight is a state the
	// frame paints each time, not a one-off pose.
	flying    map[int]*flight
	landToken int
	landDX    float32
	landDY    float32
	landRun   uint64
	// typeFocus makes the next spelling field take the keyboard. A typing
	// question sets it as it arrives; typeAsked is the question it was set
	// for, so the field is focused once rather than reclaimed every frame.
	typeFocus  bool
	typeAsked  string
	builtRects []ui.Rect
	dragRects  []ui.Rect
	dragActive bool
	dragIndex  int
	dragKey    int
	// dropAt is the slot the piece in hand is over, live while it is held,
	// so the pieces around it can step aside before it is let go.
	dropAt int
	dragDX float32
	dragDY float32
	// dragBuiltX and dragBuiltY are the translation the last frame painted,
	// as opposed to dragDX and dragDY, which the newest pointer event set.
	// The pointer's local position is measured after the painted one, so a
	// burst of events before a frame must add back that one, not each
	// other's.
	dragBuiltX float32
	dragBuiltY float32
	dragMoved  bool
	dragFrom   int
	dragTo     int
	pressKey   int
	pressSet   bool
	pressX     float32
	pressY     float32
	// pendingToggle is a piece taken out of the line by a click, applied
	// after the line has been walked. Changing the built slice during the
	// walk would leave the loop reading a slot that the removal moved.
	pendingToggle int

	// A piece can be pulled straight from the word bank into any slot of the
	// line: bankPress is the pointer on a bank chip, bankActive says it has
	// moved far enough to be a drag, and bankDrop is the slot it would land
	// in, or -1 when it is not over the line. The paint offsets are what the
	// last frame translated the dragged chip by.
	bankPress      bool
	bankKey        int
	bankActive     bool
	bankDrop       int
	bankX, bankY   float32
	bankDX, bankDY float32
	bankPaintX     float32
	bankPaintY     float32
	bankMoved      bool
	// bankAbs is where the press landed on the window, so the insertion slot
	// can be found from where the piece is now rather than from the chip's
	// own small coordinate space.
	bankAbsX float32
	bankAbsY float32
	// lineRect is the line being built, as the last frame laid it out. A
	// drop above it or below it is not a drop into it.
	lineRect ui.Rect
	// reflow carries the pieces that had to move over when one was taken
	// back out. The click happens before the next layout, so the distance
	// each piece will travel is known then, and the next frame can start
	// from the old place instead of jumping to the new one.
	reflow map[int]*chipMove
	// reflowNext holds the moves decided during a frame; they join reflow at
	// the end of it, so the frame that still draws the leaving piece is not
	// also drawn with the gap already open.
	reflowNext map[int]*chipMove

	// flameLost is a streak a missed day put out while the app was closed,
	// and when the notice about it appeared. It stays for one short beat.
	flameLost   int
	flameLostAt time.Time

	// appearance is "system", "light" or "dark", mirrored from the
	// settings so the top bar can flip it without a page turn.
	appearance string

	// note is a short line shown after an action that has no other
	// visible result.
	note   string
	noteAt time.Time

	// dataJob is an export or import running off the drawing thread. The
	// native panel runs on its own goroutine; the settings page polls the
	// channel so no frame ever waits on a modal.
	dataKind int
	dataCh   chan dataResult

	// xpAtStart and newAtStart are what the running session found, so the
	// result can say what it earned rather than what the total happens to
	// be.
	xpAtStart  int
	newAtStart []string

	// confirmReset arms the one destructive action, for a few seconds.
	confirmReset bool
	confirmAt    time.Time

	// profileScroll keeps the profile where the learner left it.
	profileScroll ui.ScrollState

	// hist is the pages behind this one, newest last. The top bar's arrow
	// walks back through it; it is the same idea as a browser's back, and
	// it is capped because a habit of pushing should not become a leak.
	hist []Screen

	// finishNext is the same idea for a completed run: the last answer is
	// drawn once, and the result takes over on the next frame, so the page
	// does not appear to reload itself.
	finishNext bool
	// exitAsk is the confirmation sheet shown when a lesson is closed
	// before it is finished.
	exitAsk bool
	// exiting is the contraction a lesson plays as it is closed: the page
	// shrinks towards its middle and fades, then the session ends.
	exiting bool
	exitAt  time.Time
	// jump is the placement test in progress, if any.
	jump *jumpTarget
	// jumpHintAt is when a locked lesson was tapped: the placement block on
	// the unit page nudges itself so the learner sees the way forward.
	jumpHintAt time.Time
	// saveAt is when a write asked for by saveSoon falls due.
	saveAt time.Time

	// studyMark is when the running session last banked its minutes, and
	// studySpent is how much of this sitting has been banked, so a window
	// left open cannot bank three hours over and over.
	studyMark  time.Time
	studySpent time.Duration

	// The reading and course apps keep their own clock. liveKind says which
	// app is being timed (0 none, 1 阅读, 2 课程), liveMark is the last
	// checkpoint, liveSpent is the sitting's total and liveTouch is the last
	// moment the learner actually moved through the page. A page left open
	// on a shelf, or a window behind another window, banks nothing.
	liveKind  int
	liveMark  time.Time
	liveSpent time.Duration
	liveTouch time.Time
	liveY     float32

	// returnTo is the page a sitting was started from, so its result can
	// lead back there rather than to a page the learner never came from.
	returnTo Screen

	// wordsKey and wordsIDs are the filter's last answer, so the shelf is
	// filtered when the query or the bucket changes rather than per frame.
	wordsKey string
	wordsIDs []string

	// labScroll keeps the kind test bench where it was left.
	labScroll ui.ScrollState
	// accentPop is the colour picker, and accentPopAt is the control it
	// opened under. It is drawn at window level so the scroll cannot clip
	// it.
	accentPop   bool
	accentPopAt ui.Rect
	// avatarPickOpen is the profile's avatar chooser, now a modal sheet
	// over the page rather than a panel folded into the identity card.
	// avatarPickClosing holds the sheet for the length of its retreat so
	// the compositor can play the exit; avatarPickAt / avatarPickCloseAt
	// time the entrance and exit. avatarPickTab is its family tab (0
	// Doodle, 1 Ink) and avatarPickSex its symbol filter (0 all, 1 ♂, 2 ♀).
	// avatarPickLoading spins the tapped face's ring for avatarPickLoad
	// before avatarPickChoice lands.
	avatarPickOpen    bool
	avatarPickClosing bool
	avatarPickTab     int
	avatarPickSex     int
	avatarPickLoading bool
	avatarPickChoice  string
	avatarPickAt      time.Time
	avatarPickLoadAt  time.Time
	avatarPickCloseAt time.Time

	// viewNano is the wall time of the last View, read by the idle
	// housekeeper to return freed pages when nothing is moving.
	viewNano atomic.Int64

	// matchAt is when the last pair of a matching board was made. The
	// board is held for a beat after it, so the four pairs are seen
	// turning green together instead of being judged the instant the last
	// meaning lands.
	matchAt time.Time

	// run is how many answers in a row have been right in this sitting.
	// It is not a record, it is a pulse: it says the lesson is going well
	// while it is going well, and says nothing at all otherwise.
	run int

	// runAt is when the count last reached a milestone, so the banner can
	// show for a moment and then leave without needing a timer of its own.
	runAt time.Time

	// The review deck: a small stack of the words about to come, browsed
	// in silence. deckIdx is the top card; deckPhase 1 is the card leaving;
	// deckPrevStage walks a card back in from the left.
	deckIdx       int
	deckLen       int
	deckIDs       []string
	deckAt        time.Time
	deckFlyAt     time.Time
	deckPhase     int
	deckPrevAt    time.Time
	deckPrevStage int
	deckPress     bool
	deckDrag      bool
	deckPressX    float32
	deckDX        float32
	deckVX        float32
	deckLastAt    time.Time
	deckPressAt   time.Time
	// The release of a drag is animated here rather than by a pose channel:
	// a thrown card keeps its hand's offset, direction and lean, and a card
	// let go short of the threshold springs back from exactly where it was.
	deckFlyX        float32
	deckFlyDir      float32
	deckFlyLift     float32
	deckFlyStage    int
	deckSettleAt    time.Time
	deckSettleDX    float32
	deckSettleLift  float32
	deckSettleStage int

	// forecastCurveHover and forecastLoadHover are the day (plus one) the
	// pointer is resting on in the two memory charts, zero when it is
	// elsewhere. forecastHoverAt is when the hovered day last changed, so
	// the floating readout springs in instead of blinking.
	forecastCurveHover int
	forecastLoadHover  int
	forecastHoverAt    time.Time

	// The weekly report sheet: the week it is showing relative to this
	// one, the scroll inside it, and the same open/close times every other
	// sheet keeps so it arrives and leaves on the shared motion.
	weeklyOpen    bool
	weeklyAt      time.Time
	weeklyClosing bool
	weeklyCloseAt time.Time
	weeklyOffset  int
	weeklyScroll  ui.ScrollState

	// The online shelf: the list of books the network has, fetched once and
	// kept, the query and category filtering it, and the book being read or
	// downloaded. The fetch runs off the frame and comes back on a channel;
	// nothing built from a frame is touched by another goroutine.
	onlineQuery string
	onlineCat   string
	onlineTag   string
	onlineAt    ui.ListState

	onlineShelf   online.Index
	onlineReady   bool
	onlineLoading bool
	// onlineShownAt is when the panel last opened. The shelf fades in over
	// the first fraction of a second even when its list is already in
	// memory: a panel that snaps its contents into place reads as if
	// nothing was fetched at all.
	onlineShownAt time.Time
	// allShownAt, relShownAt, exitShownAt and accentShownAt are the same
	// moment for the other windows: the frame they opened is the frame their
	// entrance counts from.
	allShownAt    time.Time
	relShownAt    time.Time
	exitShownAt   time.Time
	accentShownAt time.Time
	onlineErr     string
	onlineIdxCh   chan onlineIndexResult
	onlineBookCh  chan onlineBookResult

	// The filter sheet, anchored to the control that opened it. The shelf
	// itself has no row menu: a row's few actions are icons that say what
	// they do, and removing a book lives on the management page.
	onlineFilterOpen bool
	onlineFilterAt   ui.Rect

	// The management page inside the online panel, and which of its two
	// pages is showing: the books being studied, or the ones kept offline.
	onlineManage    bool
	onlineManageAt  ui.ScrollState
	onlineManageTab int
	manageTabAt     time.Time
	manageTabFrom   float32

	// Removing a kept book is a short, visible act: the row comes apart
	// before the copy is let go, so a delete is something seen rather than
	// something that just happened.
	onlineRemoving string
	onlineRemoveAt time.Time

	// A page change inside the panel slides the page that arrives in from
	// the side it came from: the management page and a word list from the
	// right, the shelf from the left on the way back.
	onlinePageAt   time.Time
	onlinePageFrom float32

	// A book's word list, open over the shelf: which book, its words, and
	// the query the list is narrowed to.
	onlinePreview     string
	onlinePreviewName string
	onlinePreviewWord []online.Word
	onlinePreviewQ    string
	onlinePreviewAt   ui.ListState
	onlinePreviewErr  string
	// onlinePreviewFromManage remembers where a word list was opened from,
	// so going back returns there instead of always landing on the shelf.
	onlinePreviewFromManage bool

	// onlineBusy is the book being fetched for a tap, and onlineAction is
	// what the tap asked for: "learn" opens it, "download" keeps it,
	// "preview" shows its words.
	onlineBusy   string
	onlineAction string
	onlineNote   string
	onlineNoteAt time.Time
	onlineNoteOK bool
	// onlineSpin counts taps on refresh. The icon's angle is the count in
	// full turns, so every tap adds exactly one turn instead of restarting
	// an animation from its own end.
	onlineSpin uint64
	// onlineRefreshing is set by a refresh tap, so the result can say the
	// list was read again rather than quietly redraw it.
	onlineRefreshing bool

	// How much of the book being fetched has arrived, read by the row that
	// asked for it. Atomics because the fetch fills them from its own
	// goroutine and the frame only reads them.
	onlineProgDone  atomic.Int64
	onlineProgTotal atomic.Int64

	// The app switcher at the top left: the popover's open state, the rect
	// of the control that opened it, and when it opened.
	appPop     bool
	appPopAt   ui.Rect
	appShownAt time.Time

	// 听力: the shelf's place in its own little stack (0 shelf, 1 book,
	// 2 player), the book and lesson showing, and the player.
	listenView   int
	listenBook   int
	listenLesson int
	// listenDir is which way the last move inside the app went, so the page
	// that arrives comes from the side the learner moved towards.
	listenDir int

	// player is the one audio stream. It is nil until a lesson has been
	// fetched and decoded, and it is replaced (and closed) on every lesson
	// change. Only the frame touches this value; the fetch hands its result
	// over on a channel.
	listenPlayer  *audio.Player
	listenLoading bool
	listenErr     string
	// listenStudyAt is when the current stretch of audible playback began
	// counting, and listenStudy is what that stretch has added up to. Time
	// is banked into the record separately from lessons, so the two sources
	// stay distinguishable even though the profile shows one total.
	listenStudyAt time.Time
	listenStudy   time.Duration
	// The vocabulary layer: the lesson's words cut into segments once, and
	// whether the sentence's word panel is showing. The panel keeps its
	// state across lessons; listenWordsInit is what lets the first lesson
	// with the feature on open it without reopening it after a hide.
	listenSegs      [][]domain.Segment
	listenSegsFor   int
	listenWordsOpen bool
	listenWordsInit bool
	// listenFollowTL maps the current lesson's words to the recording's
	// clock, so 朗读跟随 stays in step with the voice.
	listenFollowTL     *followTimeline
	listenHoldFollowTL *followTimeline
	// listenResume says a lesson was open when the learner left for another
	// Lilt page, and listenResumePos is where the audio was. Coming back
	// reopens the same lesson at the same place instead of leaving an empty
	// player behind; listenResumeApply is the seek waiting for the audio.
	listenResume      bool
	listenResumePos   time.Duration
	listenResumeApply time.Duration
	// listenWaitText is true between the audio arriving and the subtitle
	// answer arriving. A lesson opened paused has no playback frames to
	// carry the second half of the fetch in, so the page must keep asking
	// until the subtitle message lands.
	listenWaitText bool
	listenLines    []listening.Line
	listenDuration time.Duration
	listenPos      time.Duration
	listenSpeed    float64
	// listenMode is how playback behaves: default, click-to-read, follow,
	// one sentence, one lesson or the whole book. listenText is which side
	// of the subtitles is shown.
	listenMode int
	listenText int
	// A subtitle mode change is one short dip: the block fades where it is,
	// the new mode takes its place, and it fades back in.
	listenTextShown int
	listenTextAt    time.Time
	// listenSwapAt is the short fade a new lesson makes when the learner
	// steps to it with 上一课 / 下一课: the old lesson dims away, the new one
	// comes up in its place. In says the new lesson has not landed yet, so
	// the header can leave the download card out of the way.
	listenSwapAt   time.Time
	listenSwapIn   bool
	listenSwapHold time.Time
	// While the fade runs, the lesson being left is still what the page
	// draws. These hold its header and the wording that replaces it, so the
	// change happens at the bottom of the fade rather than on the press.
	listenSwapFromBook   int
	listenSwapFromLesson int
	listenHoldPending    bool
	listenHoldLines      []listening.Line
	listenHoldLocked     int
	listenHoldFollow     int
	// listenPlayerFrom is the page the player was opened from — a volume or
	// the offline library — so 返回 always retraces that one step.
	listenPlayerFrom int
	// listenLocked is the sentence 点读 and 单句循环 are held on.
	listenLocked int
	// listenHoldUntil is when a follow-reading pause ends; the player is
	// waiting for the learner to say the sentence back.
	listenHoldUntil time.Time
	// listenHoldLine is the line that just played, so a repeat starts there
	// rather than at the next line.
	listenHoldLine int
	// listenFollowLine is the sentence follow-reading is walking. It is set
	// by a click on a line and advanced when a pause ends.
	listenFollowLine int
	// The three menus over the player: which is open, where its button is,
	// and when it opened.
	listenMenu    int
	listenMenuAt  ui.Rect
	listenMenuAt0 time.Time
	// listenScrollLine is the sentence the lyric list last scrolled to, so
	// the list follows the playhead without fighting the learner's scroll
	// on every frame.
	listenScrollLine int
	listenLyricRects []ui.Rect
	listenLyricBox   ui.Rect
	// listenHiY and listenHiH are the current sentence's box, measured last
	// frame relative to the subtitle list. The spring reads them a frame
	// behind, which is what lets the box travel between two rows instead of
	// blinking from one to the next.
	listenHiY float32
	listenHiH float32
	// listenGen tags a fetch: a result that is no longer wanted is closed
	// rather than played.
	listenGen    int
	listenLoadCh chan listenLoaded
	listenEnded  atomic.Bool
	// listenAuto starts the lesson being opened without a press. 本书循环
	// uses it to keep a volume running past the end of each course.
	listenAuto      bool
	listenProgDone  atomic.Int64
	listenProgTotal atomic.Int64
	// The whole-volume download: which volume is running (0 is none), which
	// lesson it is on (+1, so zero means none), and how many files have been
	// written. Atomics because the download runs off the frame.
	listenDlBook   atomic.Int32
	listenDlLesson atomic.Int32
	listenDlDone   atomic.Int64
	listenDlTotal  atomic.Int64
	// listenDlGen makes an old download's finish not clear a newer one.
	listenDlGen atomic.Int32
	// listenDlCancel stops the request in flight. Only the frame touches it.
	listenDlCancel           context.CancelFunc
	listenShelfScroll        ui.ScrollState
	listenBookScroll         ui.ScrollState
	listenLyricScroll        ui.ScrollState
	listenOfflineScroll      ui.ScrollState
	listenOfflineBookAbs     map[int]float32
	listenOfflineImportsAbs  float32
	listenOfflineTop         float32
	listenOfflineGoto        int
	listenOfflineGotoImports bool
	listenOfflineFocus       int
	listenOfflineFocusAt     time.Time
	// A volume shows twelve lessons at a time and the rest arrive on demand.
	// expanded says which volumes asked for the rest; the two reveal fields
	// stagger those rows in so the card grows instead of jumping.
	listenExpanded   map[int]bool
	listenRevealAt   time.Time
	listenRevealFrom int
	listenRevealBook int
	// listenPickScroll keeps the lesson picker where it was left, so the
	// lesson after the one playing is one wheel away.
	listenPickScroll ui.ScrollState
	// listenOfflineFrom is the page the offline library was opened from, so
	// going back returns there rather than always to the shelf.
	listenOfflineFrom int
	// listenSpace is the disk picture of the library, recomputed when the
	// page opens and while a download is running.
	listenSpace      listenSpace
	listenSpaceReady bool
	listenSpaceDone  int64
	listenDel        listenDelete
	// listenArmKey is the delete button that has been pressed once and is
	// waiting for the second press. Time is what lets it cool off.
	listenArmKey string
	listenArmAt  time.Time
	// listenPrefetch remembers which lesson is already being fetched ahead,
	// so replaying a lesson does not start the same download twice.
	listenPrefetch atomic.Int64

	// 听力 extras: the imported articles and the online listening library
	// live in the same player as the four NCE volumes, under virtual book
	// numbers 5 and 6. listenAccent picks the online recording's accent.
	listenAccent       string
	listenAccentBusy   bool
	listenAccentGen    int
	listenAccentCh     chan listenAccentResult
	listenImports      []listening.Imported
	listenImportsReady bool
	listenImportOpen   bool
	listenImportAt     time.Time
	listenImportTitle  string
	listenImportBody   string
	listenImportErr    string
	listenImportFocus  bool
	// File import for articles: the source file of the form, a short hint
	// shown after a file is read, the title an earlier file filled so a
	// second file replaces it, and the native picker's pending answer.
	listenImportSource      string
	listenImportHint        string
	listenImportAuto        string
	listenImportLoadedAt    time.Time
	listenFilePicking       bool
	listenFileCh            chan listenFilePickResult
	listenImportScrolled    bool
	listenImportArm         string
	listenImportArmAt       time.Time
	listenOnlineLimit       int
	listenOnlineAll         map[string]bool
	listenOnline            []speecher.ListeningLesson
	listenOnlineLoaded      bool
	listenOnlineLoading     bool
	listenOnlineErr         string
	listenOnlineLevel       string
	listenOnlineScroll      ui.ScrollState
	listenOnlineCh          chan listenOnlineResult
	listenQuiz              []speecher.Question
	listenQuizSel           []int
	listenQuizChecked       bool
	listenQuizCheckedAt     time.Time
	listenPlayScroll        ui.ScrollState
	listenPlayBox           ui.Rect
	listenFullScroll        ui.ScrollState
	listenQuizY             float32
	listenProgAnim          float32
	listenProgAt            time.Time
	listenImportAll         bool
	listenImportOfflineAll  bool
	listenOfflineImportsAll bool
	listenImportCount       int
	listenImportBytes       int64
	listenImpQuery          string
	listenImpSort           int
	listenImpSortOpen       bool
	listenImpSortAt         time.Time
	listenImpSortAnchor     ui.Rect
	listenQuery             string
	listenTopic             string
	listenOnlineKey         string
	listenFinishAt          time.Time

	// 阅读: its own little stack (0 shelf, 1 article) with a catalogue
	// fetched once and cached, the open article, quiz answers, read-aloud
	// speech and the article's natural recording.
	readView          int
	readDir           int
	readPageKey       int
	readCatalog       []speecher.ReadingLesson
	readCatalogLoaded bool
	readCatalogBusy   bool
	readCatalogErr    string
	readCatalogCh     chan readCatalogResult
	readLevel         string
	readQuery         string
	readScroll        ui.ScrollState
	readLimit         int
	readSlug          string
	readLesson        speecher.Lesson
	readParas         []string
	readLessonLoaded  bool
	readLessonBusy    bool
	readLessonErr     string
	readLessonCh      chan readLessonResult
	readGen           int
	readDetailScroll  ui.ScrollState
	// The passage's recorded place: a fraction of its scroll waiting to be
	// applied once the body has a height, and the last fraction written, so
	// a still page does not write the record every frame.
	readResumeRatio float32
	readResumeTry   int
	readResumeDone  bool
	readSavedRatio  float32
	readSaveAt      time.Time
	readAnswers     []int
	readChecked     bool
	readCheckedAt   time.Time
	readFont        int
	readShowZH      bool
	readZHBusy      bool
	readZH          []string
	readZHGen       int
	readZHCh        chan readZHResult
	readAudioAccent string
	readAudioSpeed  float64
	readSpeedOpen   bool
	readSpeedAt     ui.Rect
	readSpeedAt0    time.Time
	readAudioBusy   bool
	readAudioErr    string
	readAudioPlayer *audio.Player
	readAudioPos    time.Duration
	readAudioDur    time.Duration
	readAudioGen    int
	readAudioLoadCh chan readAudioLoaded
	readFollowTL    *followTimeline
	readPron        readPronState
	readPronCh      chan pronEvent
	readShelfAt     time.Time
	readShelfKey    string
	// readLevelAll tracks which level groups in 全部 have had their hidden
	// rows revealed, so each group can offer its own 加载剩余 button.
	readLevelAll map[string]bool
	readTopic    string

	// 课程: the 180-lesson grammar course. The shelf is a catalogue with a
	// search and a level filter; one lesson is a stack of steps — grammar,
	// errors, pronunciation, a dialogue and exercises — parsed by the
	// speecher package into blocks the page lays out in its own type.
	courseView          int
	courseDir           int
	coursePageKey       int
	courseCatalog       *speecher.CourseCatalog
	courseCatalogLoaded bool
	courseCatalogBusy   bool
	courseCatalogErr    string
	courseCatalogCh     chan courseCatalogResult
	courseLevel         string
	courseQuery         string
	courseScroll        ui.ScrollState
	courseExpanded      map[string]bool
	courseSlug          string
	courseLesson        speecher.CourseLesson
	courseLessonLoaded  bool
	courseLessonBusy    bool
	courseLessonErr     string
	courseLessonCh      chan courseLessonResult
	courseGen           int
	courseDetailScroll  ui.ScrollState
	// courseStepAbs is where each step's section sat last frame, in the
	// scroll content's own coordinates, so the rail and the outline can
	// scroll the page straight to it.
	courseStepAbs map[string]float32
	courseCurrent int
	// courseChecked, courseScores and courseReveal are one task's verdicts
	// and its answer key, keyed by the lesson slug and task number.
	courseChecked map[string]bool
	courseScores  map[string][2]int
	courseReveal  map[string]bool
	// Inputs, picks and order runs are kept per item: a value lives here
	// rather than in a widget, so a redraw never loses what was typed.
	courseInputs map[string]*string
	coursePicks  map[string]int
	courseSel    map[string]*string
	courseOrder  map[string][]int
	courseRun    uint64
	// The lesson's audio: one TTS recording at a time, shared by the
	// dialogue's 听 button and every word or line's speaker.
	courseAudioKey    string
	courseAudioText   string
	courseAudioBusy   bool
	courseAudioErr    string
	courseAudioPlayer *audio.Player
	courseAudioGen    int
	courseAudioCh     chan courseAudioLoaded

	// The lesson's finish marks. courseDone holds the step keys finished in
	// this lesson, loaded from the record on open and written back as the
	// reader moves. courseDoneN is kept in step with it so the page never
	// has to walk every step just to count them, and courseTaskStamp is
	// bumped when a verdict changes so the task scan runs on a change, not
	// on every frame.
	courseDone         map[string]bool
	courseDoneN        int
	courseComplete     bool
	courseTaskStamp    int
	courseTaskSeen     int
	courseResumeAsk    bool
	courseStepEnter    time.Time
	courseStepEnterIdx int
	courseSaveAt       time.Time
	courseSaveDiskAt   time.Time
	// A jump asked for by the rail, the outline or the resume prompt. The
	// target is fixed once when the jump is armed — the saved viewport for a
	// resume, the step's own heading for a jump — so the glide never chases
	// a number that a landing frame moved.
	courseJump     string
	courseJumpTry  int
	courseJumpY    float32
	courseJumpUseY bool
	// courseScrollTop is the window y of the lesson's scroll viewport, read
	// each frame so a step's place in the lesson can be worked out from its
	// window bounds: the bar above it must not become part of the offset.
	courseScrollTop float32
	// The outline is a column beside the lesson, not an overlay: it takes
	// its own width in the page, opens and closes on the header button or
	// its own close mark, and puts itself away when the window is too
	// narrow to seat it beside the text and comes back when there is room.
	// courseSideAt is when the last open or close began; From and To are the
	// openness it moves between, as 0 shut and 1 open.
	courseSidePinned   bool
	courseSideFit      bool
	courseSideAt       time.Time
	courseSideFrom     float32
	courseSideTo       float32
	courseSideScroll   ui.ScrollState
	courseResumeOut    time.Time
	courseResumeH      float32
	courseFilterOpen   bool
	courseFilterAt     time.Time
	courseFilterAnchor ui.Rect
	courseHideDone     bool
	courseOnlyReview   bool
	// courseProseCache keeps each paragraph's typography plan between frames,
	// so scrolling does not re-split every sentence on every draw.
	courseProseCache map[string]courseProseCacheEntry
	// courseStepH map holds each step's measured height, and courseStepW the
	// lesson width it was measured at. Off-screen steps are drawn as
	// placeholders of that height while scrolling, then filled back in before
	// they enter the viewport, which is what keeps a long lesson at frame rate.
	courseStepH   map[string]float32
	courseStepW   float32
	courseStepKey string

	// Course highlights and notes. A sentence line is selected by clicking
	// it; the floating bar edits that sentence's highlight colour and note.
	// The drawer lists every mark in the open lesson and jumps back to its
	// line. All times are kept so each state change can play its own
	// transition without a frame ever jumping straight to the end.
	courseSelLine      string
	courseSelAt        time.Time
	courseSelClosing   bool
	courseSelCloseAt   time.Time
	courseClearArm     string
	courseClearArmAt   time.Time
	courseNoteLine     string
	courseNoteOpen     bool
	courseNoteAt       time.Time
	courseNoteDraft    string
	courseNoteFocus    bool
	courseNotePending  string
	courseNoteClosing  bool
	courseNoteCloseAt  time.Time
	courseNoteArm      string
	courseNoteArmAt    time.Time
	courseMarksOpen    bool
	courseMarksAt      time.Time
	courseMarksClosing bool
	courseMarksCloseAt time.Time
	courseMarksFilter  int
	courseMarksArm     string
	courseMarksArmAt   time.Time
	courseMarksScroll  ui.ScrollState
	courseLineMeta     map[string]courseLineMeta
	courseLineAbs      map[string]float32
	courseNoteJump     string
	courseNoteJumpY    float32
	courseNoteJumpAt   time.Time
	courseFlashLine    string
	courseFlashAt      time.Time

	// 主题筛选面板 (1 在线精听, 2 阅读): the site's subject chips, and the
	// clock for its entrance. moreAt staggers rows revealed by 加载剩余 N 条.
	topicOpen   int
	topicAt     time.Time
	topicAnchor ui.Rect
	moreAt      time.Time

	// 人机验证: speecher.org sometimes puts a picture check in front of its
	// library. The popup shows the picture, takes four clicks in order and
	// saves the cookie the site gives back; pending loads retry afterwards.
	checkOpen       bool
	checkLoading    bool
	checkSubmitting bool
	checkErr        string
	checkObj        *speecher.HumanCheck
	checkBmp        *ui.Bitmap
	checkPage       string
	checkGen        int
	checkShownAt    time.Time
	checkClicks     []speecher.HumanCheckClick
	checkMoves      int
	checkLastX      float32
	checkLastY      float32
	checkHasLast    bool
	checkPress      bool
	checkRetries    []func()
	checkAskCh      chan checkAsk
	checkCh         chan checkResult
}

// cachedFindWeb is one online answer kept for the sitting, with the shelf's
// reading of a sentence already worked out.
type cachedFindWeb struct {
	res   dictionary.Result
	words []domain.Word
	at    time.Time
}

// onlineIndexResult is the shelf list coming back from the network.
type onlineIndexResult struct {
	idx online.Index
	err string
}

// onlineBookResult is one book coming back from the network: the file on
// success, a sentence to show on failure, and which tap asked for it.
type onlineBookResult struct {
	id     string
	action string
	body   []byte
	err    string
}

// listenLoaded is one lesson coming back from the fetch: a player paused at
// the start, its lyrics, and which open asked for it.
type listenLoaded struct {
	gen    int
	player *audio.Player
	lines  []listening.Line
	// follow is the word-by-word clock of the recording, aligned with the
	// loudness envelope so the title and pauses do not push it ahead.
	follow *followTimeline
	// textDone marks the subtitle answer, even when the lesson has no
	// subtitles at all: it is how the page knows to stop waiting.
	textDone bool
	duration time.Duration
	// quiz carries an online listening lesson's questions with its text.
	quiz []speecher.Question
	// translationUpdate replaces the Chinese lines of a lesson whose
	// English subtitles are already on screen. It never moves the playhead
	// or the reader's scroll, so translating stays a silent background job.
	translationUpdate bool
	err               string
}

// listenOnlineResult is the online listening catalogue coming back.
type listenOnlineResult struct {
	list []speecher.ListeningLesson
	err  error
	// refresh marks a newer copy fetched in the background after the shelf
	// was already painted from the local cache. A refresh never interrupts
	// the page with a check popup or an error line.
	refresh bool
}

// readCatalogResult is the reading catalogue coming back.
type readCatalogResult struct {
	cat *speecher.ReadingCatalog
	err error
	// refresh marks a background refresh of an already painted shelf.
	refresh bool
}

// readLessonResult is one article coming back.
type readLessonResult struct {
	gen    int
	lesson speecher.Lesson
	err    error
}

// readZHResult is the Chinese paragraphs of the open article.
type readZHResult struct {
	gen int
	zh  []string
}

// listenAccentResult is a recording fetched for the other accent while the
// page keeps its subtitles and quiz in place.
type listenAccentResult struct {
	gen      int
	accent   string
	player   *audio.Player
	duration time.Duration
	follow   *followTimeline
	pos      time.Duration
	play     bool
	err      string
}

// readAudioLoaded is the article's natural recording arriving. A swap
// replaces the audio of the open page without rebuilding its text.
type readAudioLoaded struct {
	gen      int
	player   *audio.Player
	duration time.Duration
	follow   *followTimeline
	err      string
	swap     bool
	pos      time.Duration
	play     bool
	accent   string
	prev     string
}

// courseCatalogResult is the course shelf coming back.
type courseCatalogResult struct {
	cat     *speecher.CourseCatalog
	err     error
	refresh bool
}

// courseLessonResult is one course lesson coming back, already parsed.
type courseLessonResult struct {
	gen    int
	lesson speecher.CourseLesson
	err    error
}

// courseAudioLoaded is a TTS recording arriving for the course page.
type courseAudioLoaded struct {
	gen    int
	player *audio.Player
	err    error
}

// matchHold is how long a finished matching board stays on screen before it
// is judged.
const matchHold = 680 * time.Millisecond

// New builds the app around a learner's history.
func New(prog *domain.Progress, path string, voices []speech.Voice, sp *speech.Speaker) *App {
	a := &App{
		Prog:            prog,
		Voice:           sp,
		Voices:          voices,
		SavePath:        path,
		appearance:      prog.Settings.Appearance,
		onlineIdxCh:     make(chan onlineIndexResult, 1),
		onlineBookCh:    make(chan onlineBookResult, 1),
		listenLoadCh:    make(chan listenLoaded, 4),
		listenOnlineCh:  make(chan listenOnlineResult, 4),
		listenAccentCh:  make(chan listenAccentResult, 1),
		readCatalogCh:   make(chan readCatalogResult, 4),
		readLessonCh:    make(chan readLessonResult, 1),
		readZHCh:        make(chan readZHResult, 1),
		readAudioLoadCh: make(chan readAudioLoaded, 1),
		readPronCh:      make(chan pronEvent, 24),
		courseCatalogCh: make(chan courseCatalogResult, 4),
		courseLessonCh:  make(chan courseLessonResult, 1),
		courseAudioCh:   make(chan courseAudioLoaded, 1),
		checkAskCh:      make(chan checkAsk, 8),
		checkCh:         make(chan checkResult, 4),
		listenSpeed:     1,
		listenAccent:    "gb",
		readAudioAccent: "gb",
		readAudioSpeed:  1,
		readLevel:       "a1",
		readFont:        0,
		listenMode:      prog.Settings.ListenMode,
		listenText:      prog.Settings.ListenText,
		typingMode:      prog.Settings.TypingMode,
		typingSource:    prog.Settings.TypingSource,
		typingCount:     prog.Settings.TypingCount,
	}
	if a.typingMode < 0 || a.typingMode >= len(typingModeNames) {
		a.typingMode = 0
	}
	if a.typingSource < 0 || a.typingSource >= len(typingSourceNames) {
		a.typingSource = 1
	}
	// A record from before the app defaulted the source has a zero here that
	// was never chosen; start those on the whole book, not on a lesson that
	// barely fills a third of a round.
	if !prog.Settings.TypingSourceSet && prog.Settings.TypingSource == 0 {
		a.typingSource = 1
	}
	if a.typingCount <= 0 {
		a.typingCount = 10
	}
	a.typingCountText = itoa(a.typingCount)
	// A round that is not a 本课 or whole-book group starts with no lesson
	// and no group to finish (the weak-word retry).
	a.typingRoundGroup, a.typingRoundBook, a.typingRoundSize = -1, "", 0
	// A stored speed of zero is a setting from before speeds existed, not
	// the fastest possible reading: only a real choice is restored.
	if prog.Settings.ListenSpeed >= 0.5 {
		a.listenSpeed = prog.Settings.ListenSpeed
	}
	if a.listenMode < 0 || a.listenMode >= len(listenModeLabels) {
		a.listenMode = listenModeDefault
	}
	// A fresh profile (and a profile saved before this preference existed)
	// opens on English subtitles. Once a mode has actually been chosen the
	// stored value is authoritative, as it always was.
	if !prog.Settings.ListenTextSet {
		a.listenText = listenTextEnglish
		prog.Settings.ListenText = listenTextEnglish
	}
	if a.listenText < 0 || a.listenText >= len(listenTextLabels) {
		a.listenText = listenTextEnglish
	}
	if !validSpeed(a.listenSpeed) {
		a.listenSpeed = 1
	}
	a.listenLocked = -1
	a.listenFollowLine = -1
	a.listenScrollLine = -1
	if prog.Settings.Voice == "" {
		// `say` with no voice uses whatever the system is set to, which
		// on a Chinese Mac is a Chinese voice reading English words. A
		// lesson needs an English voice, so pick a good one and let the
		// learner change it.
		prog.Settings.Voice = speech.DefaultVoice()
	}
	sp.SetVoice(prog.Settings.Voice)
	sp.SetRate(prog.Settings.Rate)
	// Restore the app first: the save below writes LastScreen, and writing
	// it before the restore would overwrite the very value being restored.
	a.restoreLastScreen()
	a.dayKey = domain.DayKey(time.Now())
	// The flame is read once, on opening: a missed day puts it out, and the
	// notice says so before the learner has settled into the page.
	if lost := prog.CheckStreak(time.Now()); lost > 0 {
		a.flameLost = lost
		a.flameLostAt = time.Now()
		a.save()
	}
	return a
}

// View is the root of the window.
func (a *App) View(c *ui.Context) {
	// A field asks for English in the frame it is focused; a frame without
	// one puts the source the learner was using back, even when the field
	// disappeared with its page.
	a.imeWanted = false
	defer a.restoreInputMethod()
	a.frameAt = time.Now()
	a.viewNano.Store(a.frameAt.UnixNano())
	// A window left open across midnight still notices a missed day.
	if day := domain.DayKey(a.frameAt); day != a.dayKey {
		a.dayKey = day
		if lost := a.Prog.CheckStreak(a.frameAt); lost > 0 {
			a.flameLost = lost
			a.flameLostAt = a.frameAt
			a.save()
		}
	}
	// The startup timer only raises a flag; the catalogues are opened here
	// on the drawing thread so no background goroutine touches App state.
	if a.prewarmAsked.Swap(false) {
		a.ensureOnline()
		a.readPrewarmAt = a.frameAt.Add(1500 * time.Millisecond)
	}
	if !a.readPrewarmAt.IsZero() {
		if a.frameAt.Before(a.readPrewarmAt) {
			c.After(time.Until(a.readPrewarmAt))
		} else {
			a.readPrewarmAt = time.Time{}
			a.ensureReadingCatalog()
		}
	}
	// The answer clock stops while the window is not in front: a phone
	// call must not turn a quick recall into a slow one.
	if a.sess != nil {
		if !c.WindowActive() || c.WindowHidden() {
			a.sess.Pause(a.frameAt)
		} else {
			a.sess.Resume(a.frameAt)
		}
	}
	sfx.SetEnabled(a.Prog.Settings.Sound)
	sfx.SetKeyEnabled(a.Prog.Settings.TypingKeyOn())
	sfx.SetKeyChoice(a.Prog.Settings.TypingKey)
	tk := a.palette(c)
	c.SetTheme(tk.Theme())

	// A run that has answered everything waits one frame before its result
	// takes over. Finishing inside the frame that drew the last answer made
	// the completion page look as if it loaded twice.
	if !a.saveAt.IsZero() && time.Now().After(a.saveAt) {
		a.saveAt = time.Time{}
		a.save()
	}
	if a.finishNext {
		a.finishNext = false
		a.finish()
	} else if a.sess != nil && a.sess.Phase == domain.PhaseDone {
		a.finish()
	}

	// A closing lesson shrinks away first. The session is kept until the
	// contraction has played, so every frame of the exit still has a page
	// to draw and its pose stays applied.
	if a.exiting {
		if time.Since(a.exitAt) < 170*time.Millisecond {
			// The contraction is a pose the compositor runs; rebuilding
			// the page on every frame of it only made leaving slow.
			a.lesson(c, tk)
			a.lookupLayer(c, tk)
			return
		}
		// The contraction has played. The run ends and the page beneath is
		// drawn in this same frame: ending on a frame that only cleared
		// the session left the window on the blank background until the
		// next event, which is the white screen a learned saw on the way
		// out of a review.
		a.endRun()
	}

	if a.sess != nil {
		a.lesson(c, tk)
		a.lookupLayer(c, tk)
		return
	}
	if a.result != nil {
		a.resultView(c, tk)
		return
	}
	a.chrome(c, tk)
	a.lookupLayer(c, tk)
}

// wantEnglish is called by a focused text field. The switch happens on the
// frame the field is focused, not on every frame it stays focused, and the
// source is remembered by the input method package.
func (a *App) wantEnglish(on bool) {
	if !on || !a.IMEAuto {
		return
	}
	a.imeWanted = true
	if !a.imeActive {
		inputmethod.English()
		a.imeActive = true
	}
}

// restoreInputMethod puts the learner's own input source back once no field
// in the frame asked for English.
func (a *App) restoreInputMethod() {
	if !a.imeActive || a.imeWanted {
		return
	}
	inputmethod.Restore()
	a.imeActive = false
}

// ReleaseInput puts the learner's own input source back when the window stops
// being the one in front, or when the app quits with a field still focused.
// The next frame with a focused field asks for English again.
func (a *App) ReleaseInput() {
	inputmethod.Restore()
	a.imeActive = false
	a.imeWanted = false
}

// releasePage lets go of what the page being left was holding: the rects a
// lesson rebuilt every frame, the list the word page cached, the word a
// lookup was showing. None of it means anything on the page arriving, and
// keeping it is memory held for a page nobody is looking at.
func (a *App) releasePage() {
	a.bankRects = a.bankRects[:0]
	a.builtRects = a.builtRects[:0]
	a.dragRects = a.dragRects[:0]
	a.wordsIDs = nil
	a.wordsKey = ""
	a.lookupOn = false
	a.hoverKey, a.hoverSaid = "", ""
	a.avatarPickOpen, a.avatarPickClosing = false, false
	a.avatarPickTab, a.avatarPickSex = 0, 0
	a.avatarPickLoading, a.avatarPickChoice = false, ""
	trimAvatarCache("")
	a.chipRun = nil
	a.bankPress, a.bankActive = false, false
	a.bankKey, a.bankDrop = -1, -1
	a.lineRect = ui.Rect{}
}

// endRun closes a sitting: the minutes are banked, the session goes, and the
// deck is put back so the page it came from is rebuilt from the record rather
// than from the run that just ended.
func (a *App) endRun() {
	if a.sess != nil {
		a.bankStudy()
		a.studyMark = time.Time{}
		a.studySpent = 0
		a.sess = nil
	}
	a.exitAsk = false
	a.exiting = false
	a.jump = nil
	a.finishNext = false
	a.resetDeck()
	a.releasePage()
	a.flying = nil
	a.flyWait = nil
	a.save()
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
	case "christmas":
		// The festival look keeps its own clock rather than the system's:
		// day runs from seven to six, and the window turns to the evergreen
		// night after that, whatever the Mac's appearance is set to.
		hour := time.Now().Hour()
		return design.Christmas(hour < 7 || hour >= 18)
	case "sketch":
		// The hand-drawn theme's terracotta accent is part of its paper and
		// ink, not a preference: like the Christmas palette it stays fixed.
		return design.Sketch()
	}
	return design.WithAccent(design.For(dark), a.Prog.Settings.Accent)
}

// chrome is the window's frame around a page.
func (a *App) chrome(c *ui.Context, tk design.Palette) {
	shell(c, tk, func() { a.topBar(c, tk) }, func() {
		// A page turn has a direction: forward comes in from the right,
		// back from the left, a tab from below, so the way a learner moved
		// is legible in the first frame of the new page.
		page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key(a.screen)
		design.PageIn(c, page, a.navDir, int(a.screen))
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
			case ScreenDict:
				a.dictPage(c, tk)
			case ScreenWords:
				a.wordsPage(c, tk)
			case ScreenLab:
				a.labPage(c, tk)
			case ScreenSettings:
				a.settingsPage(c, tk)
			case ScreenListening:
				a.listeningPage(c, tk)
			case ScreenTyping:
				a.typingPage(c, tk)
			case ScreenOnline:
				a.onlinePage(c, tk)
			case ScreenReading:
				a.readingPage(c, tk)
			case ScreenCourse:
				a.coursePage(c, tk)
			}
		})
	})
	// The switcher sits above the page, not in the bar: its popover must
	// not be clipped by the bar's drag region.
	a.appSwitcher(c, tk)
	a.flameLostNotice(c, tk)
	a.findPanel(c, tk)
	a.weeklyPanel(c, tk)
	a.avatarPickerPanel(c, tk)
	a.humanCheckLayer(c, tk)
}

// flameLostNotice says, once, that the flame went out: a missed day broke
// the run while the app was closed. It stays for three seconds, fades in and
// out on its own, and never takes a click away from the page.
func (a *App) flameLostNotice(c *ui.Context, tk design.Palette) {
	if a.flameLost <= 0 {
		return
	}
	p := time.Since(a.flameLostAt)
	if p >= 3*time.Second {
		a.flameLost = 0
		return
	}
	fade := float32(1)
	if p < 240*time.Millisecond {
		t := float32(p) / float32(240*time.Millisecond)
		fade = t * (2 - t)
	} else if p > 2600*time.Millisecond {
		t := float32(p-2600*time.Millisecond) / float32(400*time.Millisecond)
		fade = max(0, 1-t)
	}
	ui.Overlay(c, func() {
		winW, _ := c.Size()
		w := min(360, winW-40)
		card := ui.Column(c).Absolute().Left((winW-w)/2).Top(72).Width(w).
			Padding(14).Radius(16).Row().AlignItems(ui.Center).Gap(12).
			Background(tk.Surface).Border(1, tk.Border).
			Shadow(0, 16, 36, -12, ui.RGBA(0, 0, 0, 0.28)).
			Opacity(fade).Translate(0, -8*(1-fade)).PassThrough()
		if tk.Sketch {
			card = skFrame(card, tk, 14)
		}
		card.Children(func() {
			glow := ui.Box(c).Size(40, 40).Radius(13).Center().Shrink(0).
				Background(tk.WarmTint).PassThrough()
			glow.Shadow(0, 0, 18, 0, withAlpha(tk.Warm, 0.20))
			glow.Children(func() {
				ui.Icon(c, lucide.Flame()).FontSize(21).TextColor(
					withAlpha(tk.Warm, 0.65))
			})
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				text(c, "连续 "+itoa(a.flameLost)+" 天，火苗熄灭了",
					design.SizeCallout, 650, tk.Text).SingleLine().NoWrap()
				text(c, "完成 "+itoa(domain.RestoreSessions)+" 次完整学习就能恢复",
					design.SizeMicro, 400, tk.Faint).SingleLine().Ellipsis("…")
			})
		})
	})
	c.AnimationFrame()
}

// topBar holds the way back, the three pages a learner moves between, and
// the two doors at the far right: the learner, and the settings.
//
// There is no wordmark. A window that is already open on the learner's own
// work does not need to introduce itself, and a name in the corner is space
// taken from the only row that is always on screen.
func (a *App) topBar(c *ui.Context, tk design.Palette) {
	a.cornerButton(c, tk)
	a.courseOutlineButton(c, tk)

	ui.Spacer(c).Grow(1)

	if a.screen != ScreenTyping && a.screen != ScreenListening &&
		a.screen != ScreenReading && a.screen != ScreenCourse &&
		!a.listenCtx && !a.typeCtx && !a.readCtx && !a.courseCtx {
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
			a.navItem(c, tk, "学习", ScreenHome, 0)
			a.navItem(c, tk, "词库", ScreenBooks, 0)
			a.navItem(c, tk, "复习", ScreenReview, a.Prog.DueCount(time.Now()))
			a.navItem(c, tk, "统计", ScreenStats, 0)
		})
	}

	ui.Spacer(c).Grow(1)

	ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
		if a.Prog.Streak > 0 {
			pill(c, tk, itoa(a.Prog.Streak), lucide.Flame(), tk.Warm, tk.WarmTint)
		}
		// The festival look is chosen once and lived in; a sun/moon toggle
		// would quietly take it away, so the control is not offered while
		// it is on. The settings page still holds the way out.
		if !tk.Festive && !tk.Sketch {
			if _, ok := iconButton(c, tk, appearanceIcon(tk.Dark), 16, 32, tk.Muted); ok {
				a.flipAppearance(tk.Dark)
			}
		}
		// The dictionary is one tap from every page: a word met while
		// reading should not need a page turn to be looked up.
		find, findClicked := iconButton(c, tk, lucide.Search(), 16, 32, tk.Muted)
		smallTip(c, tk, find, "查词")
		if findClicked {
			a.openFind()
		}
		a.avatarButton(c, tk)
		a.gearButton(c, tk)
	})
}

// cornerCan reports whether the corner control is a way back rather than the
// app switcher. It is a method of its own so this rule can be tested: the
// online shelf is a page over 词库 and must keep its arrow even though its
// own two steps are closed.
func (a *App) cornerCan() bool {
	if a.screen == ScreenListening {
		return a.listenView > 0
	}
	if a.screen == ScreenTyping {
		return a.typingView > 0
	}
	if a.screen == ScreenOnline {
		return len(a.hist) > 0 || a.onlinePreview != "" || a.onlineManage
	}
	if a.screen == ScreenReading {
		return a.readView > 0
	}
	if a.screen == ScreenCourse {
		return a.courseView > 0
	}
	return len(a.hist) > 0
}

// cornerButton is the one control at the top left, and it changes meaning
// with the learner's place: a switcher when there is nowhere to go back to,
// an arrow when a page is behind this one. The change is a morph rather
// than a swap — both icons are drawn, and the same animated value carries
// the arrow in while the grid leaves — so the control never blinks.
func (a *App) cornerButton(c *ui.Context, tk design.Palette) {
	// The corner is one control that never changes identity: the switcher
	// when there is nowhere to go back to, the arrow when there is. Inside
	// 听力 its own stack is the only history the arrow walks — the shelf
	// always shows the switcher, because leaving the app is a switch, not
	// a step back.
	can := a.cornerCan()
	b := ui.ButtonBase(c).Key("corner").Size(32, 32).Radius(10).Center().
		Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() {
		bg = hoverFill(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(pickTernary("切换应用", "返回", can))
	smallTip(c, tk, b, pickTernary("切换应用", "返回上一页", can))
	pressPose(b)
	// 0 is the switcher, 1 the arrow. The first frame reads the target as
	// its value, so the control arrives already in the right shape.
	morph := b.AnimateTo("morph", pickFloat(0, 1, can), design.Settle)
	b.Children(func() {
		ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Opacity(morph).Translate(-5*(1-morph), 0).Children(func() {
			cv := 0.86 + 0.14*morph
			ui.Icon(c, lucide.ChevronLeft()).FontSize(18).TextColor(tk.Text).Scale(cv, cv)
		})
		ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
			Opacity(1-morph).Translate(5*morph, 0).Children(func() {
			gv := 1 - 0.14*morph
			ui.Icon(c, iconApps).FontSize(16).TextColor(tk.Muted).Scale(gv, gv)
		})
	})
	if !b.Clicked() {
		return
	}
	if can {
		if a.screen == ScreenListening && a.listenView > 0 {
			a.listenBack()
			return
		}
		if a.screen == ScreenTyping && a.typingView > 0 {
			a.typingBack()
			return
		}
		if a.screen == ScreenOnline {
			a.onlineBack()
			return
		}
		if a.screen == ScreenReading && a.readView > 0 {
			a.readBack()
			return
		}
		if a.screen == ScreenCourse && a.courseView > 0 {
			a.courseBack()
			return
		}
		a.back()
		return
	}
	a.appPop = !a.appPop
	if a.appPop {
		a.appPopAt = b.Bounds()
		a.appShownAt = time.Now()
	}
}

// courseOutlineButton is the lesson's outline, one tap away from the bar it
// shares with the way back: the same quiet hover and the panel icon every Mac
// app uses for a sidebar. It is absent on the shelf, and in a window too
// narrow to seat the outline beside the text.
func (a *App) courseOutlineButton(c *ui.Context, tk design.Palette) {
	if a.screen != ScreenCourse || a.courseView != 1 || !a.courseLessonLoaded ||
		len(a.courseLesson.Steps) < 2 || !a.courseSideFit {
		return
	}
	icon := lucide.PanelLeftOpen()
	if a.courseSidePinned {
		icon = lucide.PanelLeftClose()
	}
	tip := pickTernary("打开目录", "收起目录", a.courseSidePinned)
	b := ui.ButtonBase(c).Key("course-outline").Size(32, 32).Radius(10).Center().
		Cursor(ui.CursorPointer)
	bg := ui.Transparent
	if b.Hovered() {
		bg = hoverFill(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(tip)
	smallTip(c, tk, b, tip)
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(pick(tk.Muted, tk.Text, a.courseSidePinned))
	})
	if !b.Clicked() {
		return
	}
	a.courseSidePinned = !a.courseSidePinned
	if a.courseSidePinned {
		// Open on the reader's own step rather than at the top of a long
		// outline.
		a.courseSideScroll.Y = max(0, float32(a.courseCurrent-2)*courseSideSteps)
	}
	a.courseSideWake(c)
	c.Invalidate()
}

// appSwitcher is the little card the corner button opens: the other app in
// this window, and the way back to the word path. It is anchored under the
// control that opened it, so the card reads as coming out of that corner.
func (a *App) appSwitcher(c *ui.Context, tk design.Palette) {
	if !a.appPop {
		return
	}
	winW, winH := c.Size()
	const pw, ph = float32(244), float32(304)
	x := min(max(a.appPopAt.X, 12), max(12, winW-pw-12))
	y := a.appPopAt.Y + a.appPopAt.H + 8
	if y+ph > winH-12 {
		y = max(12, winH-ph-12)
	}

	sheetScrim(c, tk, false, false, func() { a.appPop = false })
	ui.Overlay(c, func() {
		k := windowIn(a.appShownAt, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		panel.Transition(design.ExitTransition(design.CardPose))
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Padding(8).Gap(2).Children(func() {
				text(c, "切换应用", design.SizeMicro, 600, tk.Faint).PaddingX(8).PaddingBottom(4)
				learnActive := a.screen != ScreenListening && a.screen != ScreenTyping &&
					a.screen != ScreenReading && a.screen != ScreenCourse &&
					!a.listenCtx && !a.typeCtx && !a.readCtx && !a.courseCtx
				a.appRow(c, tk, "learn", "学习", "Lilt 的单词与复习",
					appIcon("learn"), learnActive, func() {
						a.appPop = false
						if learnActive {
							return
						}
						a.leaveToLearning()
					})
				a.appRow(c, tk, "listen", "听力", "新概念英语 · 全四册",
					appIcon("listen"), a.screen == ScreenListening, func() {
						a.appPop = false
						if a.screen == ScreenListening {
							if a.listenView != 0 {
								// Going home inside 听力 leaves no page
								// with controls, so the audio stops with it.
								if a.listenView == 2 {
									a.listenStopPlayer()
								}
								a.listenResume = false
								a.listenResumePos = 0
								a.listenResumeApply = 0
								a.listenMenu = listenMenuNone
								a.listenView = 0
								a.listenDir = -1
							}
							return
						}
						a.goTo(ScreenListening)
					})
				a.appRow(c, tk, "type", "打字", "键盘上的英语 · 与词库联动",
					appIcon("type"), a.screen == ScreenTyping, func() {
						a.appPop = false
						if a.screen == ScreenTyping {
							if a.typingView != 0 {
								a.typingBack()
							}
							return
						}
						a.leaveListening(ScreenTyping)
						a.goTo(ScreenTyping)
					})
				a.appRow(c, tk, "read", "阅读", "英语分级阅读 · A1–C1",
					appIcon("read"), a.screen == ScreenReading, func() {
						a.appPop = false
						if a.screen == ScreenReading {
							if a.readView != 0 {
								a.readBack()
							}
							return
						}
						a.leaveListening(ScreenReading)
						a.goTo(ScreenReading)
					})
				a.appRow(c, tk, "course", "课程", "系统语法课 · A1–C1 · 180 课",
					appIcon("course"), a.screen == ScreenCourse, func() {
						a.appPop = false
						if a.screen == ScreenCourse {
							if a.courseView != 0 {
								a.courseBack()
							}
							return
						}
						a.leaveListening(ScreenCourse)
						a.goTo(ScreenCourse)
					})
			})
		})
	})
}

// appRow is one app in the switcher: its small illustrated face, the name,
// and a line saying what it is. The one showing carries a check.
func (a *App) appRow(c *ui.Context, tk design.Palette, key, title, note string,
	icon *ui.SVG, active bool, choose func()) {
	row := ui.ButtonBase(c).Key("app:" + key).FillWidth().Height(52).PaddingX(8).
		Radius(9).Row().AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
	rowBG := ui.Transparent
	if row.Hovered() {
		rowBG = tk.Well
	}
	row.Background(row.AnimateColor("bg", rowBG, design.Cross))
	pressPose(row)
	row.Children(func() {
		if icon != nil {
			ui.Box(c).Size(34, 34).Radius(9).ClipInset(0, 0, 0, 0, 9).Shrink(0).
				Children(func() {
					ui.Image(c, icon).Size(34, 34).IgnoreInput(true)
				})
		}
		ui.Column(c).Grow(1).Basis(0).Gap(1).AlignItems(ui.Start).Children(func() {
			text(c, title, design.SizeBody, 600, tk.Text)
			text(c, note, design.SizeMicro, 400, tk.Faint)
		})
		if active {
			ui.Box(c).Size(20, 20).Radius(10).Center().Background(tk.Accent).Shrink(0).
				Children(func() {
					ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.AccentText)
				})
		}
	})
	if row.Clicked() {
		choose()
		c.Invalidate()
	}
}

// pickTernary chooses between two strings.
func pickTernary(off, on string, second bool) string {
	if second {
		return on
	}
	return off
}

// pickFloat chooses between two numbers.
func pickFloat(off, on float32, second bool) float32 {
	if second {
		return on
	}
	return off
}

// pickIcon chooses between two icons.
func pickIcon(off, on *ui.SVG, second bool) *ui.SVG {
	if second {
		return on
	}
	return off
}

// avatarButton is the way into the profile: the learner's own monogram, in
// the page's ink, at the far right where a person looks for themselves. A
// ring marks the page while it is open, so the two ends of the window agree
// on where the learner is.
func (a *App) avatarButton(c *ui.Context, tk design.Palette) {
	active := a.screen == ScreenProfile
	// The antlers are a sibling of the button, drawn behind it, rather than
	// a child: the button's press scale and its active ring then cannot
	// move them off the rim.
	ui.Box(c).Size(28, 28).Shrink(0).Children(func() {
		if tk.Festive {
			ui.Image(c, festiveAntlers).Size(32, 22.4).
				Absolute().Left(-2).Top(-12).
				TextColor(ui.RGB(239, 231, 214)).Opacity(0.95).IgnoreInput(true)
		}
		b := ui.ButtonBase(c).Key("avatar").Size(28, 28).Radius(14).Center().
			Cursor(ui.CursorPointer)
		b.Background(tk.Accent)
		if active {
			b.Border(2, tk.BorderStrong)
		}
		b.Label("我的")
		smallTip(c, tk, b, "我的")
		pressPose(b)
		b.Children(func() {
			if svg := a.avatarFor(); svg != nil {
				avatarImage(c, svg, 26)
			} else {
				text(c, initial(a.Prog.Settings.Name), 12, 700, tk.AccentText)
			}
		})
		if b.Clicked() {
			if a.screen == ScreenProfile {
				a.toggleAvatarPicker(c)
			} else {
				a.openShared(ScreenProfile)
			}
		}
	})
}

// gearButton is the way into settings, one step right of the profile, and
// the only piece of chrome that never changes shape: it turns a quarter on
// hover, which is the whole animation it gets.
func (a *App) gearButton(c *ui.Context, tk design.Palette) {
	active := a.screen == ScreenSettings
	b := ui.ButtonBase(c).Key("gear").Size(32, 32).Radius(10).Center().
		Cursor(ui.CursorPointer)
	b.Background(ui.Transparent)
	if active {
		b.Background(b.AnimateColor("bg", hoverFill(tk), design.Cross))
	} else if b.Hovered() {
		b.Background(b.AnimateColor("bg", hoverFill(tk), design.Cross))
	}
	b.Label("设置")
	smallTip(c, tk, b, "设置")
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
		a.openShared(ScreenSettings)
	}
}

// openShared opens 我的 or 设置 from wherever the learner is, remembering
// which app the page belongs to: entered from 听力, the top bar keeps the
// listening name and the way back; entered from the word path, it keeps the
// four tabs.
func (a *App) openShared(s Screen) {
	fromListening := a.screen == ScreenListening
	fromTyping := a.screen == ScreenTyping
	fromReading := a.screen == ScreenReading
	fromCourse := a.screen == ScreenCourse
	fromShared := a.screen == ScreenProfile || a.screen == ScreenSettings
	switch {
	case fromListening:
		a.listenCtx = true
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = false
	case fromTyping:
		a.listenCtx = false
		a.typeCtx = true
		a.readCtx = false
		a.courseCtx = false
	case fromReading:
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = true
		a.courseCtx = false
	case fromCourse:
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = true
	case fromShared:
		// Keep whichever app the shared page already belongs to.
	default:
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = false
	}
	a.goTo(s)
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
	// The hover here is the same ground every quiet control takes, so the
	// tabs, the corner and the round icons all answer the pointer alike in
	// both appearances.
	hot := b.Hovered()
	if hot && !active {
		bg = hoverFill(tk)
	}
	if active && !tk.Sketch {
		bg = tk.Raised
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		// The chosen tab is marked with a terracotta marker stroke under its
		// name instead of a raised pill; an unhovered neighbour is left bare,
		// and the pointer draws a light pencil box around it. The hover is
		// read at build time because a Draw callback may replay later.
		seed := skSeed(label)
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			if active {
				y := r.Y + r.H - 5.5
				x0, x1 := r.X+9, r.X+r.W-9
				skLineStroke(p, x0, y, x1+2, y-0.8, 1.4, seed, 3.2,
					skOpaque(tk.Surface, tk.Accent, 0.88))
				skLineStroke(p, x0+5, y+2.8, x1-7, y+2.1, 1.1, seed+4.2, 1.0,
					skOpaque(tk.Surface, tk.Ink, 0.34))
			} else if hot {
				rr := ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}
				skWobbleStroke(p, rr, 8, 0.9, seed, 1.3, skOpaque(tk.Surface, tk.Ink, 0.30))
			}
		})
	}
	b.Children(func() {
		text(c, label, design.SizeCaption, weight, b.AnimateColor("fg", col, design.Cross))
		if badge > 0 {
			ui.Box(c).Size(6, 6).Radius(3).Background(tk.Warm)
		}
	})
	if b.Clicked() {
		a.tabTo(s)
	}
}

// navActive reports whether a nav item is the place the learner is. A page
// one level down belongs to the tab above it: a unit page is 学习, a book's
// page is 词库.
func (a *App) navActive(s Screen) bool {
	if a.screen == s {
		return true
	}
	switch s {
	case ScreenHome:
		return a.screen == ScreenUnit
	case ScreenBooks:
		return a.screen == ScreenDict || a.screen == ScreenOnline
	case ScreenStats:
		return a.screen == ScreenWords
	}
	return false
}

// flipAppearance toggles between the two looks, and records the choice so
// the next launch opens the same way. It turns away from the look that is
// showing rather than from the name of the preference: a window following
// the system is already dark or already light, and turning "system" into
// "dark" is a press that changes nothing on screen.
func (a *App) flipAppearance(dark bool) {
	if dark {
		a.appearance = "light"
	} else {
		a.appearance = "dark"
	}
	a.Prog.Settings.Appearance = a.appearance
	a.save()
}

// tabTo moves between the four places a learner can always reach. They are
// siblings, not a stack: a tab has no "previous tab", so moving to one clears
// the trail rather than pushing onto it, and the arrow stays quiet on the
// page it lands on.
func (a *App) tabTo(s Screen) {
	if a.screen == s {
		return
	}
	a.leaveListening(s)
	a.leaveReading(s)
	a.leaveCourse(s)
	a.screen = s
	a.hist = nil
	a.navDir = 0
	a.listenCtx = false
	a.typeCtx = false
	a.readCtx = false
	a.courseCtx = false
	a.releasePage()
}

// goTo moves to a page, keeping the one left behind so the arrow can come
// back to it.
func (a *App) goTo(s Screen) {
	if a.screen == s {
		return
	}
	a.leaveListening(s)
	a.leaveReading(s)
	a.leaveCourse(s)
	a.lookupOn = false
	a.resetDeck()
	a.hist = append(a.hist, a.screen)
	if len(a.hist) > 24 {
		a.hist = a.hist[len(a.hist)-24:]
	}
	a.screen = s
	a.navDir = 1
	if s != ScreenProfile && s != ScreenSettings {
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = false
	}
	if s == ScreenReading {
		a.readView = 0
		a.readDir = 1
	}
	a.releasePage()
	if s == ScreenCourse {
		a.courseView = 0
		a.courseDir = 1
	}
	if s == ScreenTyping && a.typingView == 1 {
		// Returning to a round in progress must put the keyboard back in the
		// word: the settings page took the focus away, and a typing page that
		// no longer takes keys is a still image.
		a.typingFocus = true
	}
	if s == ScreenListening {
		a.listenView = 0
		a.listenDir = 1
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = false
	}
}

// back returns to the page before this one.
func (a *App) back() {
	if len(a.hist) == 0 {
		return
	}
	a.leaveListening(a.hist[len(a.hist)-1])
	a.leaveReading(a.hist[len(a.hist)-1])
	a.leaveCourse(a.hist[len(a.hist)-1])
	a.lookupOn = false
	a.resetDeck()
	a.screen = a.hist[len(a.hist)-1]
	a.hist = a.hist[:len(a.hist)-1]
	a.navDir = -1
	if a.screen != ScreenProfile && a.screen != ScreenSettings {
		a.listenCtx = false
		a.typeCtx = false
		a.readCtx = false
		a.courseCtx = false
	}
	a.releasePage()
	if a.screen == ScreenTyping && a.typingView == 1 {
		a.typingFocus = true
	}
}

// leaveToLearning is the switcher's 学习 door when another app, or a shared
// page opened from one, is on screen. It walks back to the first page that is
// not 听力 or 打字, so the learner lands where the learning app was left
// rather than on a page that still belongs to the app they are leaving.
func (a *App) leaveToLearning() {
	a.typeCtx = false
	a.listenCtx = false
	a.readCtx = false
	a.courseCtx = false
	for len(a.hist) > 0 {
		s := a.hist[len(a.hist)-1]
		a.hist = a.hist[:len(a.hist)-1]
		if s == ScreenTyping || s == ScreenListening || s == ScreenReading || s == ScreenCourse {
			continue
		}
		a.leaveListening(s)
		a.leaveReading(s)
		a.leaveCourse(s)
		a.screen = s
		a.navDir = -1
		a.resetDeck()
		a.releasePage()
		return
	}
	a.goHome()
}

// goHome is where every page's way out leads: the path, with nothing behind
// it. Finishing a lesson or switching a book is not a page turn to come back
// from, so it clears the trail rather than adding to it.
func (a *App) goHome() {
	a.leaveListening(ScreenHome)
	a.leaveReading(ScreenHome)
	a.leaveCourse(ScreenHome)
	a.screen = ScreenHome
	a.hist = nil
	a.navDir = 0
	a.listenCtx = false
	a.typeCtx = false
	a.readCtx = false
	a.courseCtx = false
	a.resetDeck()
	a.releasePage()
}

// screenName is the app a screen belongs to: 听力 is a world of its own,
// everything else is 学习. That is the only thing the record keeps, because
// each app has one first page to come back to.
func screenName(s Screen) string {
	if s == ScreenListening {
		return "listening"
	}
	if s == ScreenTyping {
		return "typing"
	}
	if s == ScreenReading {
		return "reading"
	}
	if s == ScreenCourse {
		return "course"
	}
	return "study"
}

// restoreLastScreen opens the app the learner was in, on that app's first
// page: 学习 on its path, 听力 on its shelf.
func (a *App) restoreLastScreen() {
	if a.Prog.Settings.LastScreen == "listening" {
		a.screen = ScreenListening
		a.listenView = 0
		a.listenBook = 0
	}
	if a.Prog.Settings.LastScreen == "typing" {
		a.screen = ScreenTyping
		a.typingView = 0
	}
	switch a.Prog.Settings.LastScreen {
	case "reading":
		a.screen = ScreenReading
		a.readView = 0
	case "course":
		a.screen = ScreenCourse
		a.courseView = 0
	}
}

// save writes the learner's history.
func (a *App) save() error {
	if a.Prog == nil || a.SavePath == "" {
		return nil
	}
	// Which app was open is remembered; the page inside it is not. Coming
	// back to 学习's path or 听力's shelf is what opening the app means.
	a.Prog.Settings.LastScreen = screenName(a.screen)
	// Time spent in an open lesson or a playing listening lesson is banked at
	// every write, so a crash or a quit costs no minutes. The two are kept
	// apart in the record.
	a.bankStudy()
	a.bankListen()
	a.bankLiveClock()
	// The lesson's place is written at whatever frame the app last drew, so
	// closing the window keeps the exact viewport, not the last autosave.
	if a.screen == ScreenCourse && a.courseLessonLoaded {
		a.courseStoreSpot(time.Now())
	}
	err := a.Prog.Save(a.SavePath)
	a.saveEvery = 0
	if err != nil {
		log.Printf("lilt: save: %v", err)
		if a.noteAt.IsZero() || time.Since(a.noteAt) > 10*time.Second {
			a.noteNow("保存失败：" + err.Error())
		}
	}
	return err
}

// saveSoon writes the record after a short quiet, for a control that changes
// on every frame while it is being dragged.
func (a *App) saveSoon(c *ui.Context) {
	a.saveAt = time.Now().Add(350 * time.Millisecond)
	c.After(400 * time.Millisecond)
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
func (a *App) Save() { _ = a.save() }

// PauseSession stops the answer clock when the window loses focus.
func (a *App) PauseSession() {
	if a.sess != nil {
		a.sess.Pause(time.Now())
	}
}

// ResumeSession restarts the answer clock when the window comes back.
func (a *App) ResumeSession() {
	if a.sess != nil {
		a.sess.Resume(time.Now())
	}
}

// DebugBook switches the path to a word list, for the screenshot harness.
func (a *App) DebugBook(id string) {
	if _, ok := domain.DictByID(id); ok {
		a.Prog.Settings.Book = id
	}
}

// DebugExitAsk opens the exit sheet on the running lesson, for the
// screenshot harness: the sheet only appears after a click otherwise.
func (a *App) DebugExitAsk() {
	a.exitAsk = true
	a.exitShownAt = time.Now()
}

// DebugStreak puts the streak banner on screen, for the screenshot harness:
// the real one only appears between two answers, which a still frame cannot
// catch.
func (a *App) DebugStreak(n int) {
	a.run = n
	a.runAt = time.Now()
}

// DebugFlameLost shows the notice that a missed day put the flame out, for
// the screenshot harness: it normally appears only on the launch after the
// miss.
func (a *App) DebugFlameLost(n int) {
	a.flameLost = n
	a.flameLostAt = time.Now()
}

// DebugRestore shows the profile's way back for a broken streak.
func (a *App) DebugRestore(n int) {
	a.Prog.LostStreak = n
	a.Prog.RestoreCount = 1
	a.screen = ScreenProfile
}

// DebugDict opens a book's own page, for the screenshot harness.
func (a *App) DebugDict(id string) {
	if _, ok := domain.DictByID(id); ok {
		a.openDict(id)
	}
}

// openDebugDict opens the book the record names, or the first book when the
// record names one that is no longer on the shelf.
func (a *App) openDebugDict() {
	book := a.Prog.Settings.Book
	if _, ok := domain.DictByID(book); !ok {
		book = domain.BookIntro
	}
	a.openDict(book)
}

// DebugAppSwitch opens the app switcher, for the screenshot harness: the
// popover otherwise needs a click on the corner control.
func (a *App) DebugAppSwitch() {
	a.appPop = true
	a.appShownAt = time.Now()
	a.appPopAt = ui.Rect{X: 84, Y: 58, W: 32, H: 32}
}

// DebugListen opens a real lesson, for the screenshot harness and for a
// check that the fetch, decode and subtitle path all work.
func (a *App) DebugListen(book, idx int) {
	a.screen = ScreenListening
	a.listenOpen(book, idx)
}

// DebugListenAt starts the lesson being opened at a playhead, for a capture
// that needs a later sentence on screen.
func (a *App) DebugListenAt(ms int) {
	a.listenResumeApply = time.Duration(ms) * time.Millisecond
}

// DebugListenOffline opens the offline library for a capture.
func (a *App) DebugListenOffline() {
	a.screen = ScreenListening
	a.listenView = 3
	a.listenSpaceReady = false
}

// DebugListenAskDelete arms a delete control for a capture: the red, shaking
// second-press state that replaced the confirmation sheet.
func (a *App) DebugListenAskDelete() {
	a.DebugListenOffline()
	a.listenRefreshSpace()
	lesson := -1
	if bs := a.listenSpace.Books[1]; bs != nil && bs.Count > 0 {
		for i, have := range bs.Have {
			if have {
				lesson = i
				break
			}
		}
	}
	if lesson >= 0 {
		a.listenArmKey = "lesson:1:" + itoa(lesson)
	} else {
		a.listenArmKey = "book:1"
	}
	a.listenArmAt = time.Now()
}

// DebugListenMenu opens one of the player's menus for a screenshot.
func (a *App) DebugListenMenu(menu int) {
	a.listenMenu = menu
	a.listenMenuAt = ui.Rect{X: 430, Y: 340, W: 96, H: 30}
	a.listenMenuAt0 = time.Now()
}

// DebugListenText chooses how the subtitles show, for a screenshot.
func (a *App) DebugListenText(mode int) {
	if mode >= 0 && mode < len(listenTextLabels) {
		a.listenText = mode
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
	case "weekly":
		a.screen = ScreenStats
		a.openWeekly()
	case "profile":
		a.screen = ScreenProfile
	case "books":
		a.screen = ScreenBooks
	case "online":
		// Entered from 词库, so the corner has somewhere to go back to —
		// exactly the history the real button leaves behind.
		a.hist = append(a.hist, ScreenBooks)
		a.screen = ScreenOnline
		a.onlineShownAt = time.Now()
	case "online-manage":
		a.hist = append(a.hist, ScreenBooks)
		a.screen = ScreenOnline
		a.onlineShownAt = time.Now()
		a.onlineManage = true
	case "dict":
		a.openDebugDict()
	case "dictall":
		a.openDebugDict()
		a.dictAll = true
		a.allClosing = false
		a.allShownAt = time.Now()
	case "words":
		a.screen = ScreenWords
	case "lab":
		a.screen = ScreenLab
	case "unit":
		if id := a.Prog.NextLessonID(); id != "" {
			if l, ok := domain.LessonByID(id); ok {
				a.unitOpen = l.Unit
				a.screen = ScreenUnit
			}
		}
	case "settings":
		a.screen = ScreenSettings
	case "listen":
		a.screen = ScreenListening
		a.listenView = 0
	case "listen-book":
		a.screen = ScreenListening
		a.listenView = 1
		a.listenBook = 1
	case "listen-online":
		a.screen = ScreenListening
		a.listenView = 1
		a.listenBook = listenBookOnline
		a.debugLoadOnline()
	case "listen-topic":
		a.screen = ScreenListening
		a.listenView = 1
		a.listenBook = listenBookOnline
		a.debugLoadOnline()
		a.topicOpen = 1
		a.topicAt = time.Now()
		a.topicAnchor = ui.Rect{X: 900, Y: 143, W: 62, H: 30}
	case "reading-topic":
		a.screen = ScreenReading
		a.readView = 0
		a.debugLoadReadingCatalog()
		a.topicOpen = 2
		a.topicAt = time.Now()
		a.topicAnchor = ui.Rect{X: 900, Y: 155, W: 62, H: 30}
	case "listen-online-quiz":
		a.screen = ScreenListening
		a.listenView = 2
		a.listenBook = listenBookOnline
		a.listenLesson = 0
		a.listenLoading = true
		a.debugLoadQuiz()
		a.listenBook = listenBookOnline
		a.listenView = 2
	case "listen-full":
		a.screen = ScreenListening
		a.debugListenPlay()
		a.listenText = listenTextAll
		a.listenWordsOpen = false
	case "listen-imports":
		a.screen = ScreenListening
		a.listenView = 1
		a.listenBook = listenBookImports
		a.refreshImports()
	case "listen-import-sheet":
		a.screen = ScreenListening
		a.listenView = 1
		a.listenBook = listenBookImports
		a.refreshImports()
		a.listenImportOpen = true
		a.listenImportAt = time.Now()
		a.listenImportFocus = true
		a.listenImportTitle = "A Walk by the River"
		a.listenImportBody = "Last Sunday I walked by the river near my home. The sun was warm and the water was quiet. I saw two boats and a family having a picnic."
	case "listen-play":
		a.screen = ScreenListening
		a.debugListenPlay()
	case "reading":
		a.screen = ScreenReading
		a.readView = 0
		a.debugLoadReadingCatalog()
	case "reading-all":
		a.screen = ScreenReading
		a.readView = 0
		a.debugLoadReadingCatalog()
		a.readLevel = ""
	case "reading-article":
		a.screen = ScreenReading
		a.readView = 0
		a.debugOpenReading()
	case "reading-speak":
		a.screen = ScreenReading
		a.readView = 0
		a.debugOpenReadingPron()
	case "reading-follow":
		a.screen = ScreenReading
		a.readView = 0
		a.debugOpenReading()
		a.Prog.Settings.ListenFollow = true
		a.readAudioDur = 60 * time.Second
		a.readAudioPos = 24 * time.Second
	case "course":
		a.screen = ScreenCourse
		a.courseView = 0
		a.ensureCourseCatalog()
	case "course-all":
		a.screen = ScreenCourse
		a.courseView = 0
		a.courseLevel = ""
		a.ensureCourseCatalog()
	case "course-lesson":
		a.screen = ScreenCourse
		a.courseView = 0
		a.ensureCourseCatalog()
		a.debugOpenCourse("a1-01")
	case "typing":
		a.screen = ScreenTyping
		a.typingView = 0
	case "typing-round":
		a.screen = ScreenTyping
		a.typingView = 0
		a.typingStart()
	case "typing-result":
		a.screen = ScreenTyping
		a.typingView = 0
		a.typingStart()
		if a.typingView == 1 {
			// Give the result page a plausible run rather than zeros.
			a.typingRunChars = 420
			a.typingAttempts, a.typingCorrect, a.typingErrors = 424, 414, 10
			a.typingBestCombo = 37
			a.typingStarted = time.Now().Add(-95 * time.Second)
			a.typingFinish()
			// The retry button needs something to offer on the debug page.
			for i, item := range a.typingQueue {
				if i >= 2 {
					break
				}
				a.typingRunWrong = append(a.typingRunWrong, item.Word)
			}
		}
	case "releases":
		a.screen = ScreenSettings
		a.relOpen = true
		a.relShownAt = time.Now()
		a.relClosing = false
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
		// The run is played rather than faked: a result page built from
		// numbers alone cannot show the words that were missed, and those
		// words are half of what the page is for.
		a.playThrough()
		if a.result == nil {
			// Nothing was playable; say so with the shape of a lesson
			// rather than an empty screen.
			a.sess.Done = len(a.sess.Queue)
			a.sess.Correct = 12
			a.sess.Wrong = 1
			a.finish()
		}
	}
}

// DebugResultAt shows a result page for a run that earned the given amount
// of experience, for the rank tests. The page is built without playing
// anything, so the numbers it announces are the ones asked for and not the
// ones a particular lesson happens to pay.
func (a *App) DebugResultAt(xp int) {
	a.sess = nil
	id := a.Prog.NextLessonID()
	l, ok := domain.LessonByID(id)
	if !ok {
		all := domain.AllLessons()
		if len(all) == 0 {
			return
		}
		l = all[0]
	}
	a.Prog.XP = xp + 20
	prev, _, _ := domain.LevelForXP(xp)
	level, into, need := domain.LevelForXP(a.Prog.XP)
	a.xpAtStart = xp
	a.result = &Result{
		Title:     l.Title,
		LessonID:  l.ID,
		Correct:   12,
		Total:     13,
		Accuracy:  12.0 / 13,
		XP:        20,
		Level:     level,
		PrevLevel: prev,
		Into:      into,
		Need:      need,
		At:        time.Now(),
	}
}

// playThrough answers the running lesson: the first answer wrong, the rest
// right. It is the harness's way of reaching a result page that has a miss
// on it.
func (a *App) playThrough() {
	wrong := false
	for guard := 0; a.sess != nil && guard < 400; guard++ {
		s := a.sess
		ex, ok := s.Current()
		if !ok {
			if s.Phase == domain.PhaseDone {
				a.finish()
			}
			return
		}
		switch ex.Kind {
		case domain.KindIntro:
			s.Skip(time.Now())
		case domain.KindMatch:
			s.SolveMatch()
			if !wrong {
				s.MatchMiss = 1
				wrong = true
			}
			a.submit()
		case domain.KindTypeEN:
			if wrong {
				s.Typed = ex.AnswerText
			} else {
				s.Typed = "wrong"
				wrong = true
			}
			a.submit()
		case domain.KindBuild:
			s.Built = nil
			for _, want := range ex.Solution {
				for j, tok := range ex.Tokens {
					if tok == want && !s.Appended(j) {
						s.ToggleToken(j)
						break
					}
				}
			}
			if !wrong && len(s.Built) > 1 {
				s.ToggleToken(s.Built[0])
				wrong = true
			}
			a.submit()
		default:
			if len(ex.Options) < 2 {
				s.Skip(time.Now())
				continue
			}
			pick := ex.Answer
			if !wrong {
				pick = (ex.Answer + 1) % len(ex.Options)
				wrong = true
			}
			s.Pick(pick)
			a.submit()
		}
		// Every arm leaves the session waiting for the next question; this
		// is the one place that moves it on, whichever arm ran.
		if a.sess != nil && a.sess.Phase == domain.PhaseFeedback {
			a.advance()
		}
	}
}

// DebugAccent sets the emphasis colour for the screenshot harness.
func (a *App) DebugAccent(key string) {
	a.Prog.Settings.Accent = key
}

// DebugAvatar picks one of the built-in doodle avatars for the screenshot
// harness, and DebugAvatarPick opens the chooser on the profile page.
func (a *App) DebugAvatar(key string) {
	if avatarByKey(key) != nil {
		a.Prog.Settings.Avatar = key
	}
}

func (a *App) DebugAvatarPick() {
	a.avatarPickOpen = true
	a.avatarPickClosing = false
	a.avatarPickAt = time.Now()
	a.avatarPickLoading = false
}

// DebugAvatarTab picks the chooser's family tab and DebugAvatarSex its
// symbol filter for a capture.
func (a *App) DebugAvatarTab(style string) {
	if style == styleInk {
		a.avatarPickTab = 1
	} else {
		a.avatarPickTab = 0
	}
}

func (a *App) DebugAvatarSex(sex string) {
	switch sex {
	case "m":
		a.avatarPickSex = avatarSexMale
	case "f":
		a.avatarPickSex = avatarSexFemale
	default:
		a.avatarPickSex = avatarSexAll
	}
}

// DebugReadingCurrent marks an article as the one being read, for a capture
// of the shelf row that carries the check.
func (a *App) DebugReadingCurrent(slug string) {
	a.readSlug = slug
}

// DebugType fills a spelling answer and asks its field to take the keyboard,
// so a capture can show the caret.
func (a *App) DebugType(typed string) {
	if a.sess == nil {
		return
	}
	a.sess.Typed = typed
	a.typeFocus = true
}

// DebugBuilt places the first few pieces of a build exercise, for the
// screenshot harness: fixed slots only show once something has been taken.
func (a *App) DebugBuilt(n int) {
	s := a.sess
	if s == nil {
		return
	}
	ex, ok := s.Current()
	if !ok || len(ex.Tokens) == 0 {
		return
	}
	s.Built = nil
	for i := 0; i < n && i < len(ex.Tokens); i++ {
		s.Built = append(s.Built, i)
	}
}

// DebugUnit opens a unit by index for the screenshot harness.
func (a *App) DebugUnit(i int) {
	a.unitOpen = i
	a.screen = ScreenUnit
}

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
		"sentence":  domain.KindSentenceZH,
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
	a.Prog.Touch()
}

// DebugWarm gives the words of the next lesson a few successful reviews, so
// the harness can reach the questions a half-known word is asked instead of
// only the ones a brand new word is asked.
func (a *App) DebugWarm(n int) {
	id := a.Prog.NextLessonID()
	l, ok := domain.LessonByID(id)
	if !ok {
		return
	}
	now := time.Now()
	for _, w := range l.Words {
		c := a.Prog.Card(w)
		for i := 0; i < n; i++ {
			c, _ = c.Review(domain.Good, now.Add(-time.Duration(n-i)*time.Minute))
		}
		a.Prog.Cards[w] = c
	}
	a.Prog.Touch()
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
	case "light", "dark", "system", "christmas", "sketch":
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
	a.Prog.Touch()
}

// IdleFor is how long since the window last built a frame, for the idle
// housekeeper in main.
func (a *App) IdleFor() time.Duration {
	ns := a.viewNano.Load()
	if ns == 0 {
		return 0
	}
	return time.Since(time.Unix(0, ns))
}

// ViewStamp is the time the window last drew, as a Unix nanosecond count:
// a housekeeper compares it to skip trimming a window that is already still.
func (a *App) ViewStamp() int64 {
	return a.viewNano.Load()
}
