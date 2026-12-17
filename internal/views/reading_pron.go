package views

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/record"
	"lilt/internal/speecher"
)

// The reading page's pronunciation check is the same feature the site
// serves under 检查发音: the learner reads the whole passage aloud while the
// recording is cut at natural pauses and sent for streaming checks, then the
// complete recording goes through one full alignment that grades every word
// and gives the time each word was spoken so it can be played back. When the
// full pass is unavailable the streaming result still lists what needs work.

const (
	// Minimum and maximum length of one streaming chunk, in seconds. Short
	// chunks cut words in half at their edges; the ceiling bounds waiting
	// when the reader runs on without pausing.
	pronMinSec = 2.2
	pronMaxSec = 6.0
	// Silence thresholds: RMS is compared with a fraction of recent peak so
	// both quiet and loud microphones cut at pauses instead of by the ceiling.
	pronHushFloor    = 0.006
	pronHushRel      = 0.15
	pronHushBlocks   = 3
	pronPeakDecay    = 0.995
	pronBlockSamples = 4096
	// Auto-stop waits: after the last word of the text has been recognised a
	// short silence ends the take; otherwise a long silence does.
	pronDoneHushSec = 1.5
	pronHushStopSec = 8.0
	// Only the most recent 200 seconds are kept for replay and for the full
	// pass; a longer take falls back to the streaming verdict.
	pronKeepSec = 200.0
	// Padding around a word when replaying the learner's own voice, so the
	// consonant at either end is not clipped off.
	pronWordPadSec = 0.5
	// Full-pass queue: how long to wait for the single alignment slot.
	pronQueueMax   = 5 * time.Minute
	pronQueueProbe = 3 * time.Second
	pronQueueBlind = 15 * time.Second

	pronBytesPerSec = record.SampleRate * record.BytesPerFrame
)

const (
	pronPhaseIdle = iota
	pronPhasePreparing
	pronPhaseRecording
	pronPhaseChecking
	pronPhaseFinishing
	pronPhaseDone
	pronPhaseFailed
)

const (
	pronEvAuth = iota + 1
	pronEvCheck
	pronEvStage
	pronEvStatus
	pronEvDone
	pronEvFail
	pronEvTokens
	pronEvTimes
	pronEvRate
	pronEvAudio
)

// pronMark is the verdict painted on one word of the text. Only a successful
// full pass paints marks; the streaming fallback lists mistakes without
// colouring words.
type pronMark struct {
	kind byte // 'o' ok/variant, 'w' wrong, 'm' miss
	got  string
}

// pronTake is one cut piece of the recording, by its place in the take and
// the range of text words it covers. to is -1 until an answer fixes how far
// the recogniser had followed when the piece was checked.
type pronTake struct {
	start float64
	dur   float64
	from  int
	to    int
}

// readPronState is everything the page keeps about the current attempt.
type readPronState struct {
	phase int
	gen   int

	tokenGen int
	tokens   []string

	text    string
	path    string
	session *record.Session
	ctrl    *pronControl
	started time.Time

	ops       []speecher.PronOp
	marks     []pronMark
	res       speecher.PronResult
	hasRes    bool
	hasScore  bool
	said      string
	reached   int
	times     map[int][2]float64
	takes     []pronTake
	takeSec   float64
	dropped   bool
	refining  bool
	checkFail bool

	err       string
	status    string
	rateUntil time.Time

	audio    *audio.Player
	audioGen int
}

// pronAuthorize and pronStartRecord are the recorder seam; tests swap them
// so a click on 检查发音 can be exercised without a real microphone.
var (
	pronAuthorize   = record.Authorize
	pronStartRecord = record.Begin
)

// pronControl hands stop and discard signals to one attempt's worker without
// letting a stale worker see the next attempt's signals.
type pronControl struct {
	stopCh    chan struct{}
	discardCh chan struct{}
	stopOnce  sync.Once
	discOnce  sync.Once
}

func (c *pronControl) finish() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() { close(c.stopCh) })
}

func (c *pronControl) discard() {
	if c == nil {
		return
	}
	c.discOnce.Do(func() { close(c.discardCh) })
}

// pronEvent is one update from the recording/checking worker to the page.
type pronEvent struct {
	kind       int
	gen        int
	audioGen   int
	phase      int
	res        speecher.PronResult
	hasRes     bool
	full       bool
	said       string
	reached    int
	tokens     []string
	times      map[int][2]float64
	timeList   []speecher.WordTime
	takes      []pronTake
	takeSec    float64
	dropped    bool
	checkFail  bool
	removed    bool
	session    *record.Session
	path       string
	msg        string
	err        error
	rate       *speecher.RateLimitError
	until      time.Time
	player     *audio.Player
	refineDone bool
}

func cloneTimes(m map[int][2]float64) map[int][2]float64 {
	out := make(map[int][2]float64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneTakes(ts []pronTake) []pronTake {
	if len(ts) == 0 {
		return nil
	}
	return append([]pronTake(nil), ts...)
}

func buildPronMarks(ops []speecher.PronOp) []pronMark {
	marks := make([]pronMark, 0, len(ops))
	for _, op := range ops {
		if op.Want == "" {
			continue
		}
		m := pronMark{}
		switch op.T {
		case "ok", "variant":
			m.kind = 'o'
		case "miss":
			m.kind = 'm'
		default:
			m.kind = 'w'
			m.got = op.Got
		}
		marks = append(marks, m)
	}
	return marks
}

// readPronReferer is the article page the site's own requests come from.
func (a *App) readPronReferer() string {
	if a.readSlug != "" {
		return "https://speecher.org/zh/english/reading/" + a.readSlug
	}
	return ""
}

// postPronEvent sends an update from a background task with a bounded wait so
// a closed page never leaves the goroutine hanging.
func (a *App) postPronEvent(ev pronEvent) bool {
	select {
	case a.readPronCh <- ev:
		return true
	case <-time.After(3 * time.Second):
		return false
	}
}

// readPronDiscard abandons the current attempt and releases its temporary
// recording and playback. It is used when leaving the article or opening
// another one.
func (a *App) readPronDiscard() {
	p := &a.readPron
	gen := p.gen + 1
	tok := p.tokenGen + 1
	if p.ctrl != nil {
		p.ctrl.discard()
	}
	if p.session != nil {
		p.session.Remove()
	}
	if p.audio != nil {
		p.audio.Close()
	}
	rate := p.rateUntil
	*p = readPronState{gen: gen, tokenGen: tok, rateUntil: rate}
}

// readPronQuiet stops replay audio without touching the recording.
func (a *App) readPronQuiet() {
	p := &a.readPron
	p.audioGen++
	if p.audio != nil {
		p.audio.Close()
		p.audio = nil
	}
}

// ensureReadTokens cuts the passage into the site's tokens, with the local
// whitespace split standing in until the server answers (and forever when
// the server cannot be reached).
func (a *App) ensureReadTokens(body string) {
	p := &a.readPron
	p.tokens = strings.Fields(body)
	p.tokenGen++
	gen := p.tokenGen
	if strings.TrimSpace(body) == "" {
		return
	}
	referer := a.readPronReferer()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		toks, err := speecher.ReadTokens(ctx, body, "en", referer)
		if err != nil || len(toks) == 0 {
			return
		}
		a.postPronEvent(pronEvent{kind: pronEvTokens, gen: gen, tokens: toks})
	}()
}

// readPronRateMessage is the line shown while the shared hourly reading
// check budget is exhausted: it names the clock time the site says checks
// open again, rounded up to the minute the way the site rounds it.
func (a *App) readPronRateMessage(until time.Time) string {
	if until.IsZero() || !until.After(time.Now()) {
		return "朗读检查的次数已达上限，请稍后再试"
	}
	at := until.Truncate(time.Minute)
	if at.Before(until) {
		at = at.Add(time.Minute)
	}
	return "朗读检查的次数已达上限，可在 " + fmt.Sprintf("%02d:%02d", at.Hour(), at.Minute()) + " 后重试"
}

// readTogglePron is the 检查发音 button: it starts a recording, stops one in
// progress (which starts the check on its own), and ignores presses while
// the check is already under way.
func (a *App) readTogglePron(c *ui.Context) {
	p := &a.readPron
	switch p.phase {
	case pronPhasePreparing, pronPhaseChecking, pronPhaseFinishing:
		return
	case pronPhaseRecording:
		p.phase = pronPhaseChecking
		p.err = ""
		p.status = ""
		if p.ctrl != nil {
			p.ctrl.finish()
		}
		c.Invalidate()
		return
	}
	if p.rateUntil.After(time.Now()) {
		p.err = a.readPronRateMessage(p.rateUntil)
		c.Invalidate()
		return
	}
	a.readPronBegin(c)
}

func (a *App) readPronBegin(c *ui.Context) {
	p := &a.readPron
	if len(p.tokens) == 0 {
		p.tokens = strings.Fields(a.readLesson.Body)
	}
	if len(p.tokens) == 0 {
		return
	}
	if p.ctrl != nil {
		p.ctrl.discard()
	}
	if p.session != nil {
		p.session.Remove()
	}
	if p.audio != nil {
		p.audio.Close()
		p.audio = nil
	}
	p.audioGen++
	p.gen++
	p.phase = pronPhasePreparing
	p.text = a.readLesson.Body
	p.session = nil
	p.path = ""
	p.ops = nil
	p.marks = nil
	p.res = speecher.PronResult{}
	p.hasRes = false
	p.hasScore = false
	p.said = ""
	p.reached = 0
	p.times = nil
	p.takes = nil
	p.takeSec = 0
	p.dropped = false
	p.refining = false
	p.checkFail = false
	p.err = ""
	p.status = ""
	p.started = time.Time{}
	gen := p.gen
	ctrl := &pronControl{stopCh: make(chan struct{}), discardCh: make(chan struct{})}
	p.ctrl = ctrl
	go func() {
		err := pronAuthorize()
		select {
		case a.readPronCh <- pronEvent{kind: pronEvAuth, gen: gen, err: err}:
		case <-ctrl.discardCh:
		}
	}()
	c.Invalidate()
}

// readPronAuthDone runs on the frame loop when the microphone permission is
// settled: it starts the system recorder and its worker.
func (a *App) readPronAuthDone(ev pronEvent) {
	p := &a.readPron
	if ev.gen != p.gen {
		return
	}
	if ev.err != nil {
		p.phase = pronPhaseFailed
		p.err = ev.err.Error()
		p.ctrl = nil
		return
	}
	session, err := pronStartRecord()
	if err != nil {
		p.phase = pronPhaseFailed
		p.err = err.Error()
		p.ctrl = nil
		return
	}
	select {
	case <-p.ctrl.discardCh:
		session.Remove()
		return
	default:
	}
	p.session = session
	p.path = session.Path()
	p.phase = pronPhaseRecording
	p.started = time.Now()
	tokens := append([]string(nil), p.tokens...)
	text := p.text
	referer := a.readPronReferer()
	ctrl := p.ctrl
	gen := ev.gen
	go a.readPronRun(gen, ctrl, session, text, tokens, referer)
}

// readPronRetryFull repeats the full alignment on the recording already in
// hand after the first attempt failed to re-check it.
func (a *App) readPronRetryFull(c *ui.Context) {
	p := &a.readPron
	if p.phase != pronPhaseDone || !p.checkFail || p.path == "" || len(p.takes) == 0 || p.dropped {
		return
	}
	if p.rateUntil.After(time.Now()) {
		p.err = a.readPronRateMessage(p.rateUntil)
		c.Invalidate()
		return
	}
	p.checkFail = false
	p.phase = pronPhaseFinishing
	p.err = ""
	p.status = ""
	gen := p.gen
	path, text, referer := p.path, p.text, a.readPronReferer()
	lastRes := p.res
	hasRes := p.hasRes
	times := cloneTimes(p.times)
	takes := cloneTakes(p.takes)
	takeSec := p.takeSec
	dropped := p.dropped
	c.Invalidate()
	go func() {
		post := func(e pronEvent) {
			e.gen = gen
			a.postPronEvent(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		res, ok, err := a.readPronFullPass(ctx, path, text, referer, post)
		if err != nil || !ok {
			post(pronEvent{kind: pronEvDone, hasRes: hasRes, res: lastRes, times: times,
				takes: takes, takeSec: takeSec, dropped: dropped, full: false,
				checkFail: true, msg: pronFullFailMsg})
			return
		}
		fullTimes := map[int][2]float64{}
		for _, wt := range speecher.ParseTimes(res.Times) {
			fullTimes[wt.Index] = [2]float64{wt.Start, wt.End}
		}
		post(pronEvent{kind: pronEvDone, hasRes: true, res: res, times: fullTimes,
			takes: takes, takeSec: takeSec, dropped: dropped, full: true})
	}()
}

const pronFullFailMsg = "未能整体复查整段录音，先显示边读边查的结果"

// ---- recorder monitor ------------------------------------------------------

// pronRec tails the growing WAV file the system recorder writes, cuts chunks
// on pauses and keeps the timeline of takes the same way the site does.
type pronRec struct {
	path       string
	pcmRead    int64
	carry      []byte
	buf        []byte
	bufSamples int
	quiet      int
	peak       float64
	hushSec    float64
	reached    int
	doneAt     time.Time
	tokenCount int
	takes      []pronTake
	takeSec    float64
	dropped    bool
	onCut      func(start float64, pcm []byte)
}

func pcmRMS(block []byte) float64 {
	n := len(block) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		s := float64(int16(uint16(block[2*i])|uint16(block[2*i+1])<<8)) / 32768
		sum += s * s
	}
	return math.Sqrt(sum / float64(n))
}

// poll reads whatever the recorder has appended since the last call and feeds
// complete 4096-sample blocks through the pause detector. It reports whether
// the take should stop on silence.
func (r *pronRec) poll() bool {
	_, n, err := record.WaveInfo(r.path)
	if err != nil || n <= r.pcmRead {
		return false
	}
	pcm, err := record.ReadPCMRange(r.path, r.pcmRead, n)
	if err != nil || len(pcm) == 0 {
		return false
	}
	r.pcmRead += int64(len(pcm))
	data := append(r.carry, pcm...)
	const blockBytes = pronBlockSamples * record.BytesPerFrame
	auto := false
	for len(data) >= blockBytes {
		blk := data[:blockBytes]
		if r.block(blk) {
			auto = true
		}
		data = data[blockBytes:]
	}
	r.carry = append(r.carry[:0], data...)
	return auto
}

// block processes one 4096-sample block: it appends it to the open chunk,
// updates the pause detector and reports whether silence has lasted long
// enough to stop recording.
func (r *pronRec) block(block []byte) bool {
	rms := pcmRMS(block)
	r.buf = append(r.buf, block...)
	r.bufSamples += len(block) / 2

	r.peak = max(rms, r.peak*pronPeakDecay)
	hush := max(pronHushFloor, r.peak*pronHushRel)
	sec := float64(r.bufSamples) / float64(record.SampleRate)
	cut := false
	if sec >= pronMaxSec {
		cut = true
	} else if sec < pronMinSec {
		if rms >= hush {
			r.quiet = 0
		}
	} else {
		if rms < hush {
			r.quiet++
		} else {
			r.quiet = 0
		}
		cut = r.quiet >= pronHushBlocks
	}

	if rms < hush {
		r.hushSec += float64(len(block)/2) / float64(record.SampleRate)
	} else {
		r.hushSec = 0
	}
	stopAfter := pronHushStopSec
	if !r.doneAt.IsZero() {
		stopAfter = pronDoneHushSec
	}
	auto := r.hushSec >= stopAfter

	if cut {
		if pcm, start := r.flushKeep(); pcm != nil && r.onCut != nil {
			r.onCut(start, pcm)
		}
	}
	return auto
}

// flushKeep closes the open chunk and records its place in the take. The
// returned bytes are the chunk's PCM; start is its offset in seconds.
func (r *pronRec) flushKeep() ([]byte, float64) {
	if len(r.buf) == 0 {
		return nil, r.takeSec
	}
	pcm := r.buf
	r.buf = nil
	r.bufSamples = 0
	r.quiet = 0
	start := r.takeSec
	dur := float64(len(pcm)) / float64(pronBytesPerSec)
	r.takes = append(r.takes, pronTake{start: start, dur: dur, from: r.reached, to: -1})
	r.takeSec += dur
	for r.takeSec-r.takes[0].start > pronKeepSec && len(r.takes) > 1 {
		r.takes = r.takes[1:]
		r.dropped = true
	}
	return pcm, start
}

// finalize drains the recording after the recorder stopped and returns the
// final partial chunk with its start time.
func (r *pronRec) finalize() ([]byte, float64) {
	r.poll()
	if len(r.carry) > 0 {
		r.buf = append(r.buf, r.carry...)
		r.bufSamples += len(r.carry) / 2
		r.carry = nil
	}
	restAt := r.takeSec
	pcm, _ := r.flushKeep()
	return pcm, restAt
}

type pronChunk struct {
	start float64
	pcm   []byte
}

type pronCheckResp struct {
	res  speecher.PronResult
	err  error
	base float64
}

// ---- attempt worker --------------------------------------------------------

func (a *App) readPronRun(gen int, ctrl *pronControl, session *record.Session,
	text string, tokens []string, referer string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-ctrl.discardCh:
			cancel()
		case <-ctx.Done():
		}
	}()
	path := session.Path()
	post := func(ev pronEvent) {
		ev.gen = gen
		select {
		case a.readPronCh <- ev:
		case <-ctrl.discardCh:
		}
	}

	var (
		pending  []pronChunk
		sending  bool
		inflight int
		said     string
		times    = map[int][2]float64{}
		lastRes  speecher.PronResult
		hasRes   bool
		fatal    bool
	)
	respCh := make(chan pronCheckResp, 4)

	rec := &pronRec{path: path, tokenCount: len(tokens)}
	rec.onCut = func(start float64, pcm []byte) {
		pending = append(pending, pronChunk{start: start, pcm: pcm})
	}

	sendPending := func() {
		if sending || len(pending) == 0 || ctx.Err() != nil {
			return
		}
		base := pending[0].start
		total := 0
		for _, c := range pending {
			total += len(c.pcm)
		}
		pcm := make([]byte, 0, total)
		for _, c := range pending {
			pcm = append(pcm, c.pcm...)
		}
		pending = nil
		prev := said
		sending = true
		inflight++
		audio := record.WrapPCM(pcm)
		go func(base float64, audio []byte, prev string) {
			rctx, rcancel := context.WithTimeout(ctx, 95*time.Second)
			defer rcancel()
			res, err := speecher.ReadCheck(rctx, audio, "en", text, prev, referer)
			select {
			case respCh <- pronCheckResp{res: res, err: err, base: base}:
			case <-ctx.Done():
			}
		}(base, audio, prev)
	}

	handleResp := func(r pronCheckResp) {
		sending = false
		inflight--
		if ctx.Err() != nil {
			return
		}
		if r.err != nil {
			var rl *speecher.RateLimitError
			if errors.As(r.err, &rl) {
				post(pronEvent{kind: pronEvFail, err: r.err, rate: rl})
				fatal = true
				return
			}
			var hc *speecher.HumanCheckError
			if errors.As(r.err, &hc) {
				post(pronEvent{kind: pronEvFail, err: r.err})
				fatal = true
				return
			}
			var he *speecher.HTTPError
			if errors.As(r.err, &he) && he.Status == 503 {
				post(pronEvent{kind: pronEvStatus, msg: "识别服务比较忙，请稍后再试"})
			} else {
				post(pronEvent{kind: pronEvStatus, msg: "这次没能完成朗读检查，请再试一次"})
			}
			return
		}
		rec.reached = r.res.Reached
		said = r.res.Said
		lastRes = r.res
		hasRes = true
		for i := range rec.takes {
			if rec.takes[i].to < 0 {
				rec.takes[i].to = r.res.Reached
			}
		}
		if len(r.res.Times) > 0 {
			for _, wt := range speecher.ParseTimes(r.res.Times) {
				times[wt.Index] = [2]float64{wt.Start + r.base, wt.End + r.base}
			}
		}
		if rec.doneAt.IsZero() && len(tokens) > 0 && r.res.Reached >= len(tokens) {
			rec.doneAt = time.Now()
		}
		post(pronEvent{kind: pronEvCheck, res: r.res, said: said, reached: r.res.Reached})
	}

	// Recording loop.
	ticker := time.NewTicker(50 * time.Millisecond)
	stopping := false
	for !stopping && !fatal {
		select {
		case <-ctx.Done():
			ticker.Stop()
			session.Remove()
			return
		case <-ctrl.stopCh:
			stopping = true
		case r := <-respCh:
			handleResp(r)
		case <-ticker.C:
			if rec.poll() {
				stopping = true
			}
		}
		if !sending && len(pending) > 0 {
			sendPending()
		}
	}
	ticker.Stop()
	if fatal {
		session.Remove()
		return
	}
	if ctx.Err() != nil {
		session.Remove()
		return
	}

	// Stop the recorder first so the WAV header is finalised, then take the
	// last partial chunk.
	session.Stop()
	tailPCM, restAt := rec.finalize()
	const tailMin = pronBytesPerSec * 3 / 10
	if len(tailPCM) >= tailMin {
		pending = append(pending, pronChunk{start: restAt, pcm: tailPCM})
	} else if said != "" {
		silence := make([]byte, record.SampleRate/20*record.BytesPerFrame)
		pending = append(pending, pronChunk{start: restAt, pcm: silence})
	}
	post(pronEvent{kind: pronEvStage, phase: pronPhaseChecking})

	// Wait for every streaming check to return.
	for {
		if !sending && len(pending) > 0 {
			sendPending()
		}
		if inflight == 0 && !sending && len(pending) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			session.Remove()
			return
		case r := <-respCh:
			handleResp(r)
			if fatal {
				session.Remove()
				return
			}
		case <-ctrl.discardCh:
			session.Remove()
			return
		}
	}

	if len(rec.takes) == 0 && !hasRes {
		session.Remove()
		post(pronEvent{kind: pronEvDone, hasRes: false, removed: true})
		return
	}
	if len(rec.takes) == 0 || rec.dropped {
		post(pronEvent{kind: pronEvDone, hasRes: hasRes, res: lastRes, times: cloneTimes(times),
			takes: cloneTakes(rec.takes), takeSec: rec.takeSec, dropped: rec.dropped, full: false})
		return
	}

	post(pronEvent{kind: pronEvStage, phase: pronPhaseFinishing})
	res, ok, err := a.readPronFullPass(ctx, path, text, referer, post)
	if ctx.Err() != nil {
		session.Remove()
		return
	}
	if err != nil || !ok {
		post(pronEvent{kind: pronEvDone, hasRes: hasRes, res: lastRes, times: cloneTimes(times),
			takes: cloneTakes(rec.takes), takeSec: rec.takeSec, dropped: rec.dropped, full: false,
			checkFail: true, msg: pronFullFailMsg})
		return
	}
	fullTimes := map[int][2]float64{}
	for _, wt := range speecher.ParseTimes(res.Times) {
		fullTimes[wt.Index] = [2]float64{wt.Start, wt.End}
	}
	post(pronEvent{kind: pronEvDone, hasRes: true, res: res, times: fullTimes,
		takes: cloneTakes(rec.takes), takeSec: rec.takeSec, dropped: rec.dropped, full: true})
}

// readPronFullPass sends the whole take for one full alignment, queueing on
// the site's busy answer until a slot opens or the wait limit passes.
func (a *App) readPronFullPass(ctx context.Context, path, text, referer string,
	post func(pronEvent)) (speecher.PronResult, bool, error) {
	audio, err := record.ReadAllWAV(path, 0)
	if err != nil {
		return speecher.PronResult{}, false, err
	}
	qStart := time.Now()
	lost := 0
	afterFree := false
	for {
		if ctx.Err() != nil {
			return speecher.PronResult{}, false, ctx.Err()
		}
		sent := time.Now()
		res, err := speecher.ReadFull(ctx, audio, "en", text, referer)
		if err == nil {
			return res, true, nil
		}
		if ctx.Err() != nil {
			return speecher.PronResult{}, false, ctx.Err()
		}
		var rl *speecher.RateLimitError
		if errors.As(err, &rl) {
			if rl.Locked && rl.RetryAfter > 0 {
				post(pronEvent{kind: pronEvRate, until: time.Now().Add(rl.RetryAfter)})
			}
			return speecher.PronResult{}, false, err
		}
		if !errors.Is(err, speecher.ErrBusy) || time.Since(qStart) > pronQueueMax {
			return speecher.PronResult{}, false, err
		}
		if afterFree {
			lost++
		}
		afterFree = false
		post(pronEvent{kind: pronEvStatus, msg: "服务器比较忙，正在排队检查…"})
		retry := false
		for !retry {
			wait := pronQueueProbe + time.Duration(time.Now().UnixNano()%int64(2*time.Second))
			select {
			case <-ctx.Done():
				return speecher.PronResult{}, false, ctx.Err()
			case <-time.After(wait):
			}
			if time.Since(qStart) > pronQueueMax {
				return speecher.PronResult{}, false, speecher.ErrBusy
			}
			fctx, fcancel := context.WithTimeout(ctx, 15*time.Second)
			free, ferr := speecher.ReadFullFree(fctx, referer)
			fcancel()
			if ctx.Err() != nil {
				return speecher.PronResult{}, false, ctx.Err()
			}
			since := time.Since(sent)
			if ferr == nil {
				backoff := time.Duration(0)
				if lost > 0 {
					n := min(lost, 4)
					backoff = min(time.Minute, 5*time.Second*time.Duration(1<<n))
				}
				if free && since >= backoff {
					afterFree = true
					retry = true
				}
			} else if since >= pronQueueBlind {
				retry = true
			}
		}
	}
}

// ---- results and replay ----------------------------------------------------

// pronWhereWord is where word idx was spoken in the recording: its exact
// alignment time when known, otherwise the whole chunk that covered it.
func (p *readPronState) pronWhereWord(idx int) (float64, float64, bool) {
	if t, ok := p.times[idx]; ok {
		return max(0.0, t[0]-pronWordPadSec), t[1] + pronWordPadSec, true
	}
	for _, tk := range p.takes {
		if tk.to >= 0 && idx >= tk.from && idx < tk.to {
			return tk.start, tk.start + tk.dur, true
		}
	}
	if n := len(p.takes); n > 0 {
		return p.takes[n-1].start, p.takeSec, true
	}
	return 0, 0, false
}

func pronBareWord(w string) string {
	return strings.TrimFunc(w, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
}

func (a *App) readPronSpeakWord(want string) {
	bare := pronBareWord(want)
	if bare == "" {
		return
	}
	a.readPronQuiet()
	gen := a.readPron.audioGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		data, err := speecher.TTSAudioData(ctx, bare, "en-us")
		if err != nil {
			a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen, err: err})
			return
		}
		pl, err := openListenAudioBytes(data)
		if err != nil {
			a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen,
				err: fmt.Errorf("发音播放失败：%v", err)})
			return
		}
		if !a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen, player: pl}) {
			pl.Close()
		}
	}()
}

func (a *App) readPronPlayOwn(idx int) {
	p := &a.readPron
	if p.path == "" {
		return
	}
	start, end, ok := p.pronWhereWord(idx)
	if !ok || end <= start {
		return
	}
	path := p.path
	a.readPronQuiet()
	gen := a.readPron.audioGen
	go func() {
		data, err := record.ExtractWAV(path, start, end)
		if err != nil {
			a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen,
				err: fmt.Errorf("这段录音已经不可用了：%v", err)})
			return
		}
		data = record.BoostWAV(data, 0.14, 10)
		pl, err := openListenAudioBytes(data)
		if err != nil {
			a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen,
				err: fmt.Errorf("发音播放失败：%v", err)})
			return
		}
		if !a.postPronEvent(pronEvent{kind: pronEvAudio, audioGen: gen, player: pl}) {
			pl.Close()
		}
	}()
}

// readPronStartRefine finds exact word times for wrong words lacking them by
// re-checking just the chunks that contain those words.
func (a *App) readPronStartRefine(gen int) {
	p := &a.readPron
	p.refining = false
	if !p.hasRes || len(p.takes) == 0 || len(p.ops) == 0 {
		return
	}
	need := make([]int, 0, 8)
	i := 0
	for _, op := range p.ops {
		if op.Want == "" {
			continue
		}
		if op.T == "wrong" {
			if _, ok := p.times[i]; !ok {
				need = append(need, i)
			}
		}
		i++
	}
	if len(need) == 0 {
		return
	}
	keysSet := map[int]bool{}
	for _, idx := range need {
		for k, tk := range p.takes {
			if tk.to >= 0 && idx >= tk.from && idx < tk.to {
				keysSet[k] = true
				break
			}
		}
	}
	if len(keysSet) == 0 {
		return
	}
	keys := make([]int, 0, len(keysSet))
	for k := range keysSet {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	p.refining = true
	path := p.path
	tokens := append([]string(nil), p.tokens...)
	takes := cloneTakes(p.takes)
	referer := a.readPronReferer()
	go func() {
		for _, k := range keys {
			tk := takes[k]
			if tk.from < 0 || tk.to <= tk.from || tk.to > len(tokens) {
				continue
			}
			frag := strings.Join(tokens[tk.from:tk.to], " ")
			if frag == "" {
				continue
			}
			pcm, err := record.ReadPCMRange(path, record.BytesForSeconds(tk.start),
				record.BytesForSeconds(tk.start+tk.dur))
			if err != nil || len(pcm) == 0 {
				continue
			}
			audio := record.WrapPCM(pcm)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			list, err := speecher.ReadSlice(ctx, audio, "en", frag, referer)
			cancel()
			if err != nil {
				var rl *speecher.RateLimitError
				if errors.As(err, &rl) {
					if rl.Locked && rl.RetryAfter > 0 {
						a.postPronEvent(pronEvent{kind: pronEvRate, gen: gen,
							until: time.Now().Add(rl.RetryAfter)})
					}
					break
				}
				continue
			}
			abs := make([]speecher.WordTime, 0, len(list))
			for _, wt := range list {
				abs = append(abs, speecher.WordTime{
					Index: tk.from + wt.Index,
					Start: tk.start + wt.Start,
					End:   tk.start + wt.End,
				})
			}
			if len(abs) > 0 {
				a.postPronEvent(pronEvent{kind: pronEvTimes, gen: gen, timeList: abs})
			}
		}
		a.postPronEvent(pronEvent{kind: pronEvTimes, gen: gen, refineDone: true})
	}()
}

// ---- event pump ------------------------------------------------------------

// pollPron drains the pronunciation check events on the frame loop.
func (a *App) pollPron(c *ui.Context) {
	for n := 0; n < 16; n++ {
		select {
		case ev := <-a.readPronCh:
			a.readPronApplyEvent(ev)
		default:
			n = 16
		}
	}
	if a.readPron.phase == pronPhasePreparing || a.readPron.phase == pronPhaseRecording ||
		a.readPron.phase == pronPhaseChecking || a.readPron.phase == pronPhaseFinishing {
		c.After(80 * time.Millisecond)
	}
}

func (a *App) readPronHumanRetry(err error, gen int) {
	var hc *speecher.HumanCheckError
	if !errors.As(err, &hc) {
		return
	}
	a.addCheckRetry(err, func() {
		if a.readPron.gen != gen {
			return
		}
		a.readPron.err = ""
		if a.readPron.phase == pronPhaseFailed {
			a.readPron.phase = pronPhaseIdle
		}
	})
}

func (a *App) readPronApplyEvent(ev pronEvent) {
	p := &a.readPron
	switch ev.kind {
	case pronEvTokens:
		if ev.gen != p.tokenGen || len(ev.tokens) == 0 {
			return
		}
		p.tokens = ev.tokens
	case pronEvAuth:
		a.readPronAuthDone(ev)
	case pronEvCheck:
		if ev.gen != p.gen {
			return
		}
		p.res = ev.res
		p.hasRes = true
		p.hasScore = true
		p.said = ev.said
		p.reached = ev.reached
		p.err = ""
	case pronEvStage:
		if ev.gen != p.gen {
			return
		}
		p.phase = ev.phase
		if ev.phase == pronPhaseChecking {
			p.status = ""
		}
	case pronEvStatus:
		if ev.gen != p.gen {
			return
		}
		if ev.err != nil {
			p.err = a.speecherError(ev.err)
			a.readPronHumanRetry(ev.err, ev.gen)
		} else if ev.msg != "" {
			p.status = ev.msg
		}
	case pronEvRate:
		if ev.gen != p.gen {
			return
		}
		if ev.until.After(p.rateUntil) {
			p.rateUntil = ev.until
		}
	case pronEvDone:
		if ev.gen != p.gen {
			return
		}
		p.phase = pronPhaseDone
		p.hasRes = ev.hasRes
		if ev.hasRes {
			p.res = ev.res
			p.hasScore = true
			p.ops = ev.res.Ops
		} else {
			p.res = speecher.PronResult{}
			p.hasScore = false
			p.ops = nil
		}
		p.takes = ev.takes
		p.takeSec = ev.takeSec
		p.dropped = ev.dropped
		if ev.times != nil {
			p.times = ev.times
		} else {
			p.times = map[int][2]float64{}
		}
		p.checkFail = ev.checkFail
		p.err = ev.msg
		p.status = ""
		if ev.full {
			p.marks = buildPronMarks(ev.res.Ops)
		} else {
			p.marks = nil
		}
		if ev.removed {
			p.session = nil
			p.path = ""
		}
		if ev.hasRes {
			a.readPronStartRefine(ev.gen)
		}
	case pronEvFail:
		if ev.gen != p.gen {
			return
		}
		p.phase = pronPhaseFailed
		p.marks = nil
		p.checkFail = false
		p.refining = false
		p.session = nil
		p.path = ""
		p.ctrl = nil
		switch {
		case ev.rate != nil:
			if ev.rate.Locked && ev.rate.RetryAfter > 0 {
				p.rateUntil = time.Now().Add(ev.rate.RetryAfter)
				p.err = a.readPronRateMessage(p.rateUntil)
			} else {
				p.err = "这次检查暂时被限流，稍后再试"
			}
		case ev.err != nil:
			p.err = a.speecherError(ev.err)
			a.readPronHumanRetry(ev.err, ev.gen)
		default:
			p.err = ev.msg
		}
	case pronEvTimes:
		if ev.gen != p.gen {
			return
		}
		if p.times == nil {
			p.times = map[int][2]float64{}
		}
		for _, wt := range ev.timeList {
			p.times[wt.Index] = [2]float64{wt.Start, wt.End}
		}
		if ev.refineDone {
			p.refining = false
		}
	case pronEvAudio:
		if ev.audioGen != p.audioGen {
			if ev.player != nil {
				ev.player.Close()
			}
			return
		}
		if ev.err != nil {
			p.err = a.speecherError(ev.err)
			return
		}
		if p.audio != nil {
			p.audio.Close()
			p.audio = nil
		}
		p.audio = ev.player
		if p.audio != nil {
			p.audio.Play()
		}
	}
}

// ---- UI --------------------------------------------------------------------

// readPronButton is the 检查发音 / 停止 control in the article's toolbar.
func (a *App) readPronButton(c *ui.Context, tk design.Palette, ink listenInk) {
	p := &a.readPron
	recording := p.phase == pronPhaseRecording
	busy := p.phase == pronPhasePreparing || p.phase == pronPhaseChecking || p.phase == pronPhaseFinishing
	label := "检查发音"
	ic := lucide.Mic()
	switch {
	case recording:
		label = "停止"
		ic = lucide.Square()
	case p.phase == pronPhasePreparing:
		label = "准备录音…"
	case busy:
		label = "检查中…"
	}
	b := tap(c).Key("read-pron").Height(36).PaddingX(12).Radius(10).Row().
		AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
	bg := tk.Well
	fg := tk.Muted
	if recording {
		bg = ui.RGB(220, 58, 82)
		if tk.Dark {
			bg = ui.RGB(255, 77, 106)
		}
		fg = ui.RGB(255, 255, 255)
		if tk.Dark {
			fg = ui.RGB(22, 22, 28)
		}
	} else if busy {
		bg = ink.tint
		fg = ink.text(tk)
	} else if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	b.Label(label)
	if busy {
		b.Opacity(0.72)
	}
	if tk.Sketch {
		outline := withAlpha(tk.Ink, 0.45)
		if recording {
			outline = withAlpha(ui.RGB(170, 40, 55), 0.7)
		} else if busy {
			outline = withAlpha(ink.bright, 0.62)
		}
		skOutline(b, 9, outline, 1.35, skSeed("read-pron"))
	}
	pressPose(b)
	b.Children(func() {
		if busy {
			spinner(c, tk, fg, 12)
		} else {
			ui.Icon(c, ic).FontSize(13).TextColor(fg)
		}
		text(c, label, design.SizeCaption, 600, fg)
	})
	if b.Clicked() {
		a.readTogglePron(c)
	}
}

// readPronStatusRow shows what the check is doing, its progress score, its
// errors and the retry for a failed full re-check. The score lives here
// beside the recording state instead of in the toolbar, so it only appears
// while a check is running (or has just finished).
func (a *App) readPronStatusRow(c *ui.Context, tk design.Palette, ink listenInk) {
	p := &a.readPron
	if p.err != "" {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Icon(c, lucide.AlertCircle()).FontSize(13).TextColor(tk.Error)
			text(c, p.err, design.SizeCaption, 500, tk.Error)
			if p.checkFail && p.phase == pronPhaseDone && p.path != "" && len(p.takes) > 0 && !p.dropped {
				btn, clicked := tagButton(c, tk, "read-pron-retry", "重新复查", lucide.RotateCw())
				_ = btn
				if clicked {
					a.readPronRetryFull(c)
				}
			}
		})
	}
	active := p.phase == pronPhasePreparing || p.phase == pronPhaseRecording ||
		p.phase == pronPhaseChecking || p.phase == pronPhaseFinishing
	if active {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			spinner(c, tk, ink.text(tk), 12)
			msg := ""
			switch p.phase {
			case pronPhasePreparing:
				msg = "正在准备麦克风…"
			case pronPhaseRecording:
				msg = "正在录音…"
				if !p.started.IsZero() {
					msg += " " + clockOf(time.Since(p.started))
				}
			case pronPhaseChecking:
				msg = "正在检查你的朗读…"
			case pronPhaseFinishing:
				msg = p.status
				if msg == "" {
					msg = "正在复查整段录音…"
				}
			}
			text(c, msg, design.SizeCaption, 500, tk.Muted)
			if p.hasScore && p.res.Total > 0 {
				a.readPronScorePill(c, tk, ink)
			}
		})
		return
	}
	if p.phase == pronPhaseDone && p.hasScore && p.res.Total > 0 {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.CircleCheck()).FontSize(13).TextColor(tk.Success)
			text(c, "检查完成", design.SizeCaption, 500, tk.Muted)
			a.readPronScorePill(c, tk, ink)
		})
	}
}

// readPronScorePill is the "correct / total" capsule, arriving with a small
// spring when the first checked words come back.
func (a *App) readPronScorePill(c *ui.Context, tk design.Palette, ink listenInk) {
	p := &a.readPron
	if !p.hasScore || p.res.Total <= 0 {
		return
	}
	pl := pill(c, tk, itoa(p.res.Correct)+" / "+itoa(p.res.Total), nil, ink.text(tk), ink.tint)
	design.Enter(c, pl, "pron-score", ui.Pose{Y: 3, Scale: 0.86, Fade: 1}, design.Settle)
}

// readPronMistake is one word to work on, with the word's index in the text.
type readPronMistake struct {
	idx  int
	kind string
	want string
	got  string
}

func readPronMistakesOf(ops []speecher.PronOp) []readPronMistake {
	var out []readPronMistake
	i := 0
	for _, op := range ops {
		if op.Want == "" {
			continue
		}
		if op.T == "wrong" || op.T == "miss" {
			out = append(out, readPronMistake{idx: i, kind: op.T, want: op.Want, got: op.Got})
		}
		i++
	}
	return out
}

// readPronMistakes renders the 待改进的单词 list below the passage as a
// two-column grid of word cards. Each card holds the word, what was heard,
// and the two replay actions; the grid fills the width so no half of the
// card is left empty, and cards deal in one after another.
func (a *App) readPronMistakes(c *ui.Context, tk design.Palette, ink listenInk) {
	p := &a.readPron
	if p.phase != pronPhaseDone || !p.hasRes || len(p.ops) == 0 {
		return
	}
	list := readPronMistakesOf(p.ops)
	if len(list) == 0 {
		return
	}
	red := ui.RGB(194, 33, 60)
	if tk.Dark {
		red = ui.RGB(255, 77, 106)
	}
	run := uint64(p.gen)*7 + uint64(len(list))
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			text(c, "待改进的单词", design.SizeHeadline, 650, tk.Text)
			chip(c, tk, itoa(len(list))+" 个", nil, red, withAlpha(red, 0.12))
			ui.Spacer(c).Grow(1)
			if p.refining {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					spinner(c, tk, tk.Faint, 10)
					text(c, "正在定位具体单词…", design.SizeMicro, 400, tk.Faint)
				})
			}
		})
		card(c, tk).FillWidth().Padding(12).Children(func() {
			ui.Grid(c).FillWidth().Columns(2).Gap(8).Children(func() {
				for n, m := range list {
					n, m := n, m
					a.readPronMistakeTile(c, tk, ink, m, n, list, red, run)
				}
			})
		})
	})
}

// readPronMistakeTile is one word card of 待改进的单词: the word in red, the
// small tag saying whether it was misread or skipped, what the recogniser
// heard (if anything), and the two replay buttons.
func (a *App) readPronMistakeTile(c *ui.Context, tk design.Palette, ink listenInk,
	m readPronMistake, n int, list []readPronMistake, red ui.Color, run uint64) {
	p := &a.readPron
	tile := ui.Column(c).FillWidth().Padding(10, 12).Radius(11).Gap(6).Key("pron-tile:" + itoa(n))
	bg := tk.Well
	if tile.Hovered() {
		bg = hoverWash(tk)
	}
	tile.Background(tile.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		skOutline(tile, 10, withAlpha(tk.Ink, 0.32), 1.25, skSeed("pron-tile:"+itoa(n))+0.7)
	}
	tile.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			text(c, m.want, design.SizeCallout, 700, red).Grow(1).Basis(0).
				MaxLines(1).Ellipsis("…")
			kind := "读错"
			kindCol := red
			if m.kind == "miss" {
				kind = "漏读"
				kindCol = tk.Faint
			}
			chip(c, tk, kind, nil, kindCol, withAlpha(kindCol, 0.10))
		})
		if m.got != "" {
			text(c, "听到的是："+m.got, design.SizeMicro, 400, tk.Faint).
				Italic().MaxLines(1).Ellipsis("…")
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			// 正确: the site's TTS pronounces the word.
			ref := ui.ButtonBase(c).Key("read-pron-ref:" + itoa(n)).Height(28).PaddingX(9).
				Radius(8).Row().AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer)
			refBg := tk.Surface
			if ref.Hovered() {
				refBg = hoverWash(tk)
			}
			ref.Background(ref.AnimateColor("bg", refBg, design.Cross))
			if tk.Sketch {
				skOutline(ref, 8, withAlpha(tk.Ink, 0.42), 1.25, skSeed("pron-ref")+float32(n)*0.7)
			}
			pressPose(ref)
			ref.Children(func() {
				ui.Icon(c, lucide.Volume2()).FontSize(12).TextColor(ink.text(tk))
				text(c, "正确", design.SizeMicro, 600, tk.Text)
			})
			if ref.Clicked() {
				a.readPronSpeakWord(m.want)
			}
			if m.kind == "wrong" {
				if _, _, ok := p.pronWhereWord(m.idx); ok {
					mine := ui.ButtonBase(c).Key("read-pron-mine:" + itoa(n)).Height(28).PaddingX(9).
						Radius(8).Row().AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer)
					mBg := tk.Surface
					if mine.Hovered() {
						mBg = hoverWash(tk)
					}
					mine.Background(mine.AnimateColor("bg", mBg, design.Cross))
					if tk.Sketch {
						skOutline(mine, 8, withAlpha(ink.bright, 0.55), 1.25, skSeed("pron-mine")+float32(n)*0.9)
					}
					pressPose(mine)
					mine.Children(func() {
						ui.Icon(c, lucide.Mic()).FontSize(12).TextColor(ink.text(tk))
						text(c, "我的发音", design.SizeMicro, 600, tk.Text)
					})
					if mine.Clicked() {
						a.readPronPlayOwn(m.idx)
					}
				}
			}
		})
	})
	// A short deal-in, staggered across the grid, so the list arrives as
	// something handed to the reader rather than popping in all at once.
	if n < 12 {
		stagger(tile, run, n)
	}
}
