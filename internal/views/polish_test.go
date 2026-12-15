package views

import (
	"testing"
	"time"

	"lilt/internal/dictionary"
	"lilt/internal/domain"
	"lilt/internal/sfx"
)

// TestSketchSelectScrolls opens the hand-drawn drop-down of the typing
// settings and scrolls its list: the sheet is the toolkit's scroll
// container, so the wheel moves through the options and they can be
// chosen from further down, however many there are.
func TestSketchSelectScrolls(t *testing.T) {
	a, tt := newTestApp(t)
	a.appearance = "sketch"
	a.screen = ScreenTyping
	on := true
	a.Prog.Settings.TypingKeySound = &on
	a.typingStart()
	if a.typingView != 1 {
		t.Fatalf("typing round did not start (view=%d)", a.typingView)
	}
	a.typingSetOpen = true
	tt.Frame()

	names := sfx.KeyNames()
	if len(names) < 10 {
		t.Fatalf("only %d key sounds to scroll", len(names))
	}
	rect, ok := tt.Find(names[0])
	if !ok {
		t.Fatalf("no trigger showing %q", names[0])
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if !tt.HasText(names[len(names)-1]) {
		t.Fatalf("open list does not show its last option %q", names[len(names)-1])
	}
	st := a.sketchSelScroll("tskeysel")
	if st.MaxY <= 0 {
		t.Fatalf("popup list does not overflow: maxY=%.1f", st.MaxY)
	}
	// Wheel over the open sheet until it reaches the end of the list.
	x, y := rect.X+rect.W/2, rect.Y+rect.H+70
	for i := 0; i < 12 && st.Y < st.MaxY-1; i++ {
		tt.Scroll(x, y, 0, 120)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if st.Y <= 0 {
		t.Fatalf("wheel did not scroll the drop-down list (Y=%.1f MaxY=%.1f)", st.Y, st.MaxY)
	}
	// Choosing an option further down closes the list and records it.
	if err := tt.Click(names[len(names)-1]); err != nil {
		t.Fatalf("cannot click a scrolled option: %v", err)
	}
	tt.Frame()
	if a.Prog.Settings.TypingKey != len(names)-1 {
		t.Errorf("choice = %d, want %d", a.Prog.Settings.TypingKey, len(names)-1)
	}
}

// TestReviewDeckFollowsDragAndThrows drags the top card with the pointer:
// it follows the hand directly, a slow let-go springs it back in place, and
// a long drag throws it off the way the hand went while the next card comes
// up underneath.
func TestReviewDeckFollowsDragAndThrows(t *testing.T) {
	a, tt := newTestApp(t)
	now := time.Now()
	for _, id := range []string{"water", "house"} {
		c := a.Prog.Card(id)
		c, _ = c.Review(domain.Good, now.AddDate(0, 0, -2))
		a.Prog.Cards[id] = c
	}
	a.Prog.Touch()
	a.screen = ScreenReview
	tt.Frame()
	if a.deckLen != 2 {
		t.Fatalf("deck has %d cards, want 2", a.deckLen)
	}
	top := domain.MustWord(a.deckIDs[a.deckIdx]).EN
	rect, ok := tt.Find(top)
	if !ok {
		t.Fatalf("review card %q is not on screen", top)
	}
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2

	// A slow short pull: the card tracks the hand and then springs back
	// instead of turning.
	tt.Press(cx, cy)
	tt.Advance(16 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	tt.Move(cx+5, cy)
	tt.Advance(16 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	tt.Move(cx+12, cy)
	tt.Frame()
	if !a.deckDrag {
		t.Fatal("pointer drag did not start a card drag")
	}
	if abs32(a.deckDX-12) > 1 {
		t.Fatalf("card offset = %.1f, want it following the hand to 12", a.deckDX)
	}
	if a.deckPhase != 0 {
		t.Fatal("a slow pull turned the card before release")
	}
	time.Sleep(25 * time.Millisecond)
	tt.Release(cx+12, cy)
	tt.Frame()
	if a.deckPhase != 0 {
		t.Fatal("a short slow pull threw the card")
	}
	if a.deckSettleAt.IsZero() {
		t.Fatal("released card did not start springing back")
	}
	a.deckSettleAt = time.Now().Add(-2 * time.Second)
	tt.Frame()
	if !a.deckSettleAt.IsZero() {
		t.Error("card never settled back to rest")
	}
	if a.deckIdx != 0 {
		t.Errorf("card index moved to %d after springing back", a.deckIdx)
	}

	// A long pull to the right throws the top card out that way and brings
	// the next card up underneath without an empty frame.
	tt.Press(cx, cy)
	tt.Advance(8 * time.Millisecond)
	tt.Move(cx+110, cy)
	tt.Frame()
	if abs32(a.deckDX-110) > 1 {
		t.Fatalf("dragged card offset = %.1f, want 110", a.deckDX)
	}
	tt.Release(cx+110, cy)
	tt.Frame()
	if a.deckPhase != 1 || a.deckFlyDir != 1 {
		t.Fatalf("flick right: phase=%d dir=%.0f, want flying right", a.deckPhase, a.deckFlyDir)
	}
	if abs32(a.deckFlyX-110) > 1 {
		t.Errorf("flight starts at %.1f, want the release point 110", a.deckFlyX)
	}
	next := domain.MustWord(a.deckIDs[(a.deckIdx+1)%a.deckLen]).EN
	if !tt.HasText(next) {
		t.Errorf("card coming up (%q) is missing while the old one flies", next)
	}
	a.deckFlyAt = time.Now().Add(-deckFly - time.Millisecond)
	tt.Frame()
	tt.Frame()
	if a.deckPhase != 0 {
		t.Fatalf("flight never finished (phase=%d)", a.deckPhase)
	}
	if a.deckIdx != 1 {
		t.Errorf("card index = %d after throw, want 1", a.deckIdx)
	}
	if !tt.HasText(next) {
		t.Errorf("new top card %q is not shown after the throw", next)
	}
}

// TestCopyButtonAnimatesThroughStates clicks the lookup's copy button and
// checks the hand-over: the 已复制 state arrives on a spring while the old
// 复制 label is still fading out, then the control eases back to 复制 once
// the confirmation has been held.
func TestCopyButtonAnimatesThroughStates(t *testing.T) {
	a, tt := newTestApp(t)
	long := domain.Word{EN: "hello", ZH: "你好"}
	best := 0
	for _, l := range domain.LessonsIn(domain.BookIntro) {
		for _, id := range l.Words {
			w := domain.MustWord(id)
			if n := len(w.EN) + len(w.ZH); n > best {
				best, long = n, w
			}
		}
	}
	a.openFind()
	a.findQuery = long.EN
	a.refreshFind()
	tt.Frame()
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("lookup has no copy button: %v", err)
	}
	tt.Frame()
	var value string
	for k := range a.findCopied {
		value = k
	}
	if value == "" {
		t.Fatal("copy click did not record the copied value")
	}
	// Early in the spring both labels are in the tree: the incoming
	// 已复制 is scaling up while the outgoing 复制 fades away.
	a.findCopied[value] = time.Now().Add(-60 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("已复制") || !tt.HasText("复制") {
		t.Fatalf("mid-transition should show both states: %v", tt.Texts())
	}
	// After the hold, the control is easing back but is still active.
	a.findCopied[value] = time.Now().Add(-1400*time.Millisecond - 35*time.Millisecond)
	tt.Frame()
	if !tt.HasText("已复制") {
		t.Fatalf("fade-back started too abruptly: %v", tt.Texts())
	}
	// Fully settled, the control is a 复制 button again.
	a.findCopied[value] = time.Now().Add(-3 * time.Second)
	tt.Frame()
	if tt.HasText("已复制") {
		t.Fatalf("copy button never returned to 复制: %v", tt.Texts())
	}
	if !tt.HasText("复制") {
		t.Fatal("copy button lost its resting label")
	}
}

// TestWebResultsCarryCopy checks the online answers, which the shelf lacks:
// a word entry with its translation and a translated sentence both offer a
// copy button, so any answer the lookup shows can be taken away.
func TestWebResultsCarryCopy(t *testing.T) {
	a, tt := newTestApp(t)
	a.openFind()
	a.findQuery = "serendipity qzx"
	a.refreshFind()
	if len(a.findHits) != 0 {
		t.Fatalf("test word unexpectedly found on the shelf: %d", len(a.findHits))
	}
	a.findTypedAt = time.Now().Add(-time.Second)
	// A dictionary entry: headword, phonetics and its translation.
	a.findWeb = &dictionary.Result{
		Query: "serendipity", Word: "serendipity", Phonetic: "/ˌserənˈdɪpəti/",
		Translation: "意外发现珍奇事物的本领", ZH: "意外发现珍奇事物的本领",
	}
	tt.Frame()
	if !tt.HasText("意外发现珍奇事物的本领") {
		t.Fatalf("dictionary answer not shown: %v", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("dictionary answer has no copy button: %v", err)
	}
	// A whole sentence, shown as a translation hero.
	a.findWeb = &dictionary.Result{
		Query: "hello world", Word: "hello world", Sentence: true,
		Translation: "你好，世界", TranslatedTo: "zh",
	}
	a.findCopied = nil
	tt.Frame()
	if !tt.HasText("你好，世界") {
		t.Fatalf("translated sentence not shown: %v", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("translated sentence has no copy button: %v", err)
	}
	tt.Frame()
	if a.findCopied["你好，世界"].IsZero() {
		t.Errorf("sentence copy recorded %v, want the translated line", a.findCopied)
	}
}
