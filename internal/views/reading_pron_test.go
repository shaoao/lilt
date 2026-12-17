package views

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"lilt/internal/record"
	"lilt/internal/speecher"
)

func TestPronBlockCutsOnPauseAndCeiling(t *testing.T) {
	loud := make([]byte, pronBlockSamples*recordBytesPerFrame)
	quiet := make([]byte, pronBlockSamples*recordBytesPerFrame)
	for i := 0; i < pronBlockSamples; i++ {
		binary.LittleEndian.PutUint16(loud[2*i:], uint16(int16(9830)))
	}

	// Speech followed by a pause: the first chunk is cut after the minimum
	// length plus three quiet blocks, not by the ceiling.
	var cuts []int
	rec := &pronRec{onCut: func(start float64, pcm []byte) { cuts = append(cuts, len(pcm)) }}
	for i := 0; i < 9; i++ {
		if rec.block(loud) {
			t.Fatal("auto stop fired while speaking")
		}
	}
	if len(cuts) != 0 {
		t.Fatalf("cut before the minimum chunk length: %d cuts", len(cuts))
	}
	auto := false
	for i := 0; i < 3; i++ {
		auto = rec.block(quiet)
	}
	if len(cuts) != 1 {
		t.Fatalf("pause did not cut the chunk: %d cuts", len(cuts))
	}
	if auto {
		t.Fatal("three quiet blocks stopped the take on their own")
	}
	if cuts[0] != 12*len(loud) {
		t.Fatalf("chunk is %d bytes, want %d", cuts[0], 12*len(loud))
	}
	if len(rec.takes) != 1 || rec.takes[0].dur <= pronMinSec {
		t.Fatalf("take not recorded: %+v", rec.takes)
	}

	// Speaking without pauses cuts at the maximum length.
	cuts = nil
	rec2 := &pronRec{onCut: func(start float64, pcm []byte) { cuts = append(cuts, len(pcm)) }}
	blocks := 0
	for i := 0; i < 30 && len(cuts) == 0; i++ {
		rec2.block(loud)
		blocks++
	}
	if len(cuts) != 1 {
		t.Fatalf("ceiling did not cut: %d cuts after %d blocks", len(cuts), blocks)
	}
	if blocks != 24 {
		t.Fatalf("ceiling cut after %d blocks, want 24 (6.1s)", blocks)
	}

	// Eight seconds of silence stops recording; once the whole text has
	// been recognised, one and a half seconds is enough.
	rec3 := &pronRec{}
	for i := 0; i < 31; i++ {
		if rec3.block(quiet) {
			t.Fatalf("auto stop after %d silent blocks", i+1)
		}
	}
	if !rec3.block(quiet) {
		t.Fatal("eight seconds of silence did not stop recording")
	}
	rec4 := &pronRec{doneAt: time.Now()}
	stoppedAt := 0
	for i := 0; i < 10; i++ {
		if rec4.block(quiet) {
			stoppedAt = i + 1
			break
		}
	}
	if stoppedAt != 6 {
		t.Fatalf("done take stopped after %d blocks, want 6 (1.5s)", stoppedAt)
	}
}

func TestPronMarksAndMistakes(t *testing.T) {
	ops := []speecher.PronOp{
		{T: "ok", Want: "I", Got: "I"},
		{T: "variant", Want: "a", Got: "uh"},
		{T: "wrong", Want: "block", Got: "black"},
		{T: "miss", Want: "Swansea."},
		{T: "extra", Got: "um"},
	}
	marks := buildPronMarks(ops)
	if len(marks) != 4 {
		t.Fatalf("marks = %d, want 4", len(marks))
	}
	if marks[0].kind != 'o' || marks[1].kind != 'o' || marks[2].kind != 'w' || marks[3].kind != 'm' {
		t.Fatalf("mark kinds = %+v", marks)
	}
	if marks[2].got != "black" {
		t.Fatalf("wrong mark got %q", marks[2].got)
	}
	list := readPronMistakesOf(ops)
	if len(list) != 2 {
		t.Fatalf("mistakes = %+v", list)
	}
	if list[0].idx != 2 || list[0].kind != "wrong" || list[0].want != "block" || list[0].got != "black" {
		t.Fatalf("first mistake = %+v", list[0])
	}
	if list[1].idx != 3 || list[1].kind != "miss" || list[1].want != "Swansea." || list[1].got != "" {
		t.Fatalf("second mistake = %+v", list[1])
	}
}

func TestPronWhereWord(t *testing.T) {
	p := readPronState{
		times:   map[int][2]float64{2: {3.0, 3.4}, 5: {0.1, 0.2}},
		takes:   []pronTake{{start: 0, dur: 2.5, from: 0, to: 4}, {start: 2.5, dur: 3, from: 4, to: 8}},
		takeSec: 5.5,
	}
	if s, e, ok := p.pronWhereWord(2); !ok || s != 2.5 || e != 3.9 {
		t.Fatalf("timed word = %v %v %v", s, e, ok)
	}
	if s, e, ok := p.pronWhereWord(5); !ok || s != 0 || e != 0.7 {
		t.Fatalf("padded word start clamp = %v %v %v", s, e, ok)
	}
	if s, e, ok := p.pronWhereWord(6); !ok || s != 2.5 || e != 5.5 {
		t.Fatalf("take fallback = %v %v %v", s, e, ok)
	}
	if s, e, ok := p.pronWhereWord(9); !ok || s != 2.5 || e != 5.5 {
		t.Fatalf("last take fallback = %v %v %v", s, e, ok)
	}
	var empty readPronState
	if _, _, ok := empty.pronWhereWord(0); ok {
		t.Fatal("empty take reported a word")
	}
}

func TestPronDoneEventRendersAndRetries(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea. Behind the block there is a yard.",
	})
	tt.Frame()
	ops := []speecher.PronOp{
		{T: "ok", Want: "I", Got: "I"},
		{T: "ok", Want: "live", Got: "live"},
		{T: "ok", Want: "in", Got: "in"},
		{T: "wrong", Want: "a", Got: "the"},
		{T: "ok", Want: "block", Got: "block"},
		{T: "miss", Want: "Swansea."},
	}
	res := speecher.PronResult{Total: 6, Correct: 4, Wrong: 1, Missing: 1, Ops: ops}
	takes := []pronTake{{start: 0, dur: 4, from: 0, to: 6}}

	// Streaming fallback: list shown, no colouring on the passage.
	a.readPronApplyEvent(pronEvent{kind: pronEvDone, gen: a.readPron.gen, hasRes: true,
		res: res, takes: takes, takeSec: 4, times: map[int][2]float64{3: {1.2, 1.5}}, full: false})
	tt.Frame()
	if len(a.readPron.marks) != 0 {
		t.Fatal("fallback painted marks")
	}
	for _, want := range []string{"待改进的单词", "a", "Swansea.", "正确", "我的发音", "听到的是：the", "4 / 6"} {
		if !tt.HasText(want) {
			t.Fatalf("result missing %q", want)
		}
	}

	// Successful full pass paints every word.
	a.readPronApplyEvent(pronEvent{kind: pronEvDone, gen: a.readPron.gen, hasRes: true,
		res: res, takes: takes, takeSec: 4, times: map[int][2]float64{3: {1.2, 1.5}}, full: true})
	tt.Frame()
	if len(a.readPron.marks) != len(ops) {
		t.Fatalf("marks = %d, want %d", len(a.readPron.marks), len(ops))
	}
	if !tt.HasText("Swansea.") {
		t.Fatal("painted passage lost a word")
	}

	// Failed full pass offers a retry; while the hourly budget is spent the
	// retry explains when checks open again.
	a.readPron.path = "/nonexistent/take.wav"
	a.readPronApplyEvent(pronEvent{kind: pronEvDone, gen: a.readPron.gen, hasRes: true,
		res: res, takes: takes, takeSec: 4, full: false, checkFail: true, msg: pronFullFailMsg})
	tt.Frame()
	if !tt.HasText("重新复查") || !tt.HasText(pronFullFailMsg) {
		t.Fatal("full-pass failure did not offer a retry")
	}
	a.readPron.rateUntil = time.Now().Add(time.Hour)
	if err := tt.Click("重新复查"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	tt.Frame()
	if a.readPron.phase != pronPhaseDone {
		t.Fatalf("rate-limited retry changed phase to %d", a.readPron.phase)
	}
	if !tt.HasText("朗读检查的次数已达上限") {
		t.Fatal("rate-limited retry did not explain the wait")
	}
}

func TestPronCheckButtonReportsRecorderError(t *testing.T) {
	origAuth, origStart := pronAuthorize, pronStartRecord
	t.Cleanup(func() { pronAuthorize, pronStartRecord = origAuth, origStart })
	pronAuthorize = func() error { return nil }
	pronStartRecord = func() (*record.Session, error) { return nil, errors.New("麦克风没有启动") }

	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea.",
	})
	tt.Frame()
	if !tt.HasText("检查发音") {
		t.Fatal("check button missing")
	}
	if err := tt.Click("检查发音"); err != nil {
		t.Fatalf("click check: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.readPron.phase != pronPhaseFailed {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if a.readPron.phase != pronPhaseFailed {
		t.Fatalf("check phase = %d, err = %q", a.readPron.phase, a.readPron.err)
	}
	if !strings.Contains(a.readPron.err, "麦克风没有启动") {
		t.Fatalf("error = %q", a.readPron.err)
	}
	tt.Frame()
	if !tt.HasText("麦克风没有启动") {
		t.Fatal("recorder error not shown")
	}
}

func TestPronRateLimitBlocksStart(t *testing.T) {
	setExtraCache(t)
	a, tt := newTestApp(t)
	a.screen = ScreenReading
	a.readView = 1
	a.readSlug = "a-bench-in-the-yard"
	a.applyReadLesson(speecher.Lesson{
		Slug: "a-bench-in-the-yard", Level: "a1", Title: "A Bench in the Yard",
		Body: "I live in a block of flats in Swansea.",
	})
	a.readPron.rateUntil = time.Now().Add(30 * time.Minute)
	tt.Frame()
	if err := tt.Click("检查发音"); err != nil {
		t.Fatalf("click check: %v", err)
	}
	tt.Frame()
	if a.readPron.phase != pronPhaseIdle {
		t.Fatalf("rate-limited click changed phase to %d", a.readPron.phase)
	}
	if !tt.HasText("朗读检查的次数已达上限") {
		t.Fatal("rate limit message not shown")
	}
	msg := a.readPronRateMessage(time.Date(2030, 1, 2, 14, 30, 30, 0, time.Local))
	if !strings.Contains(msg, "14:31") {
		t.Fatalf("rate message does not round up to the minute: %q", msg)
	}
}

const recordBytesPerFrame = 2
