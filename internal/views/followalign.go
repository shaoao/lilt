package views

import (
	"bytes"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/audio"

	"lilt/internal/listening"
)

// The follow-reading timeline answers one question for the player: when is
// each word of the text being said? Spreading the text evenly over the
// recording drifts by every sentence that is read a little faster or slower
// than average. This file measures the recording's loudness envelope, finds
// its silences, matches sentence ends to pauses by the local speaking rate
// (the same sentence player the site uses), and then lays each sentence's
// words over the voiced time it really takes.

const followHopMS = 10

// followSpan is when one word starts and ends in the recording.
type followSpan struct {
	Start time.Duration
	End   time.Duration
}

// followTimeline maps every spoken word of a text to its time range. Words
// run consecutively across lines; LineStarts gives the first word of each
// line plus a sentinel at the end.
type followTimeline struct {
	Words      []followSpan
	LineStarts []int
	Duration   time.Duration
}

// line returns the word index range of line i.
func (t *followTimeline) line(i int) (int, int, bool) {
	if t == nil || i < 0 || i+1 >= len(t.LineStarts) {
		return 0, 0, false
	}
	a, b := t.LineStarts[i], t.LineStarts[i+1]
	if a < 0 || b < a || b > len(t.Words) {
		return 0, 0, false
	}
	return a, b, true
}

// span returns the time of word w in line i.
func (t *followTimeline) span(i, w int) (followSpan, bool) {
	a, b, ok := t.line(i)
	if !ok || a+w < a || a+w >= b {
		return followSpan{}, false
	}
	return t.Words[a+w], true
}

// lit returns how much of word w in line i has been spoken at pos, 0..1.
func (t *followTimeline) lit(i, w int, pos time.Duration) float32 {
	sp, ok := t.span(i, w)
	if !ok {
		return 0
	}
	return sp.litAt(pos)
}

// litAt returns how much of the span has been spoken at pos, 0..1.
func (s followSpan) litAt(pos time.Duration) float32 {
	if s.End <= s.Start {
		if pos >= s.Start {
			return 1
		}
		return 0
	}
	if pos <= s.Start {
		return 0
	}
	if pos >= s.End {
		return 1
	}
	return float32(pos-s.Start) / float32(s.End-s.Start)
}

// litFlat returns how much of the flat word gi has been spoken at pos.
func (t *followTimeline) litFlat(gi int, pos time.Duration) float32 {
	if t == nil || gi < 0 || gi >= len(t.Words) {
		return 0
	}
	return t.Words[gi].litAt(pos)
}

// timelineLineAt is the line being spoken at pos, or -1 when the recording
// is still in silence before the first line (or before any text).
func (t *followTimeline) timelineLineAt(pos time.Duration) int {
	if t == nil || len(t.LineStarts) < 2 || len(t.Words) == 0 {
		return -1
	}
	line := -1
	for i := 0; i+1 < len(t.LineStarts); i++ {
		a, b := t.LineStarts[i], t.LineStarts[i+1]
		if a >= b {
			continue
		}
		if t.Words[a].Start <= pos {
			line = i
		}
		if t.Words[b-1].End > pos {
			break
		}
	}
	return line
}

// speechEnvelope decodes compressed audio once and returns its RMS loudness
// every 20 ms. Only the envelope is kept: a minute of speech costs a few
// kilobytes instead of megabytes of PCM.
func speechEnvelope(data []byte) []float32 {
	if len(data) == 0 {
		return nil
	}
	d, _, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	rate, ch := d.SampleRate(), d.Channels()
	if rate <= 0 || ch <= 0 {
		return nil
	}
	hop := max(1, rate*followHopMS/1000)
	frame := hop * ch
	if frame <= 0 || frame > 1<<18 {
		return nil
	}
	tmp := make([]float32, max(frame*8, 4096))
	pending := make([]float32, 0, frame*2)
	env := make([]float32, 0, 4096)
	for {
		n, err := d.Read(tmp)
		n -= n % ch
		if n > 0 {
			pending = append(pending, tmp[:n]...)
			for len(pending) >= frame {
				var peak float32
				for _, v := range pending[:frame] {
					if v < 0 {
						v = -v
					}
					if v > peak {
						peak = v
					}
				}
				env = append(env, peak)
				pending = pending[frame:]
			}
		}
		if err != nil || n == 0 {
			break
		}
	}
	if len(env) < 4 {
		return nil
	}
	return env
}

// speechWeight estimates how long a word takes to say: its syllables plus a
// little for its consonants, which keeps long words like "neighbours"
// slower than "a" without needing a dictionary.
func speechWeight(word string) float32 {
	letters := make([]rune, 0, len(word))
	for _, r := range word {
		if unicode.IsLetter(r) {
			letters = append(letters, unicode.ToLower(r))
		}
	}
	if len(letters) == 0 {
		return 0
	}
	syl, inVowel := 0, false
	for _, r := range letters {
		v := false
		switch r {
		case 'a', 'e', 'i', 'o', 'u', 'y':
			v = true
		}
		if v && !inVowel {
			syl++
		}
		inVowel = v
	}
	if syl == 0 {
		syl = 1
	}
	return float32(syl) + 0.12*float32(min(len(letters), 8))
}

// speechLetters is the letter/digit count used for matching sentences to
// pauses by speaking rate: a synthesised voice reads letters at a steady
// pace, so a sentence assigned too little time looks wrongly fast.
func speechLetters(word string) float32 {
	n := 0
	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	if n == 0 {
		return 0.3
	}
	return float32(n)
}

// followOffset is one word laid out on the timeline: its index in the flat
// word list and its speaking weight.
type followOffset struct {
	word   string
	weight float32
}

// followPlan is the word layout of a recording: every line's words in order.
type followPlan struct {
	flat  []followOffset
	lines []int // first flat index of each line, plus sentinel
}

func makeFollowPlan(texts []string) followPlan {
	var p followPlan
	p.lines = make([]int, len(texts)+1)
	for i, s := range texts {
		p.lines[i] = len(p.flat)
		for _, w := range strings.Fields(s) {
			wt := speechWeight(w)
			if wt <= 0 {
				wt = 0.2
			}
			p.flat = append(p.flat, followOffset{word: w, weight: wt})
		}
	}
	p.lines[len(texts)] = len(p.flat)
	return p
}

// followSilence is a silent run [a, b) of envelope frames.
type followSilence struct {
	a, b int
}

// envelopeGaps lists silent runs of at least minFrames inside [f0, f1).
func envelopeGaps(env []float32, thr float32, f0, f1, minFrames int) []followSilence {
	var gaps []followSilence
	for i := max(0, f0); i < min(f1, len(env)); {
		if env[i] >= thr {
			i++
			continue
		}
		j := i
		for j < min(f1, len(env)) && env[j] < thr {
			j++
		}
		if j-i >= minFrames {
			gaps = append(gaps, followSilence{a: i, b: j})
		}
		i = j
	}
	return gaps
}

// mergeFollowGaps joins two silences separated by a speech burst shorter
// than maxVoiced frames: such a burst is a click at a seam, not a syllable,
// and splitting one pause in two would misplace a sentence boundary.
func mergeFollowGaps(gaps []followSilence, maxVoiced int) []followSilence {
	out := make([]followSilence, 0, len(gaps))
	for _, g := range gaps {
		if n := len(out); n > 0 && g.a-out[n-1].b < maxVoiced {
			out[n-1].b = g.b
			continue
		}
		out = append(out, g)
	}
	return out
}

// followEnvelope holds the envelope's threshold and cumulative voiced time.
type followEnvelope struct {
	env []float32
	thr float32
	hop time.Duration
	cum []float64 // voiced seconds before frame i
}

func newFollowEnvelope(env []float32) *followEnvelope {
	if len(env) == 0 {
		return nil
	}
	peak := float32(0)
	for _, v := range env {
		if v > peak {
			peak = v
		}
	}
	if peak < 1e-4 {
		return nil
	}
	hop := time.Duration(followHopMS) * time.Millisecond
	fe := &followEnvelope{
		env: env,
		thr: max(float32(0.008), peak*0.02),
		hop: hop,
		cum: make([]float64, len(env)+1),
	}
	for i, v := range env {
		fe.cum[i+1] = fe.cum[i]
		if v >= fe.thr {
			fe.cum[i+1] += hop.Seconds()
		}
	}
	return fe
}

func (fe *followEnvelope) timeAtFrame(f int) time.Duration {
	return time.Duration(f) * fe.hop
}

// timeAt converts a cumulative voiced second inside [f0, f1] to a time.
// The word never lands in the silence between frames where voiced time does
// not grow: a target at the end of the range returns the end of the speech.
func (fe *followEnvelope) timeAt(f0, f1 int, target float64) time.Duration {
	if f1 < f0 {
		f1 = f0
	}
	if target <= fe.cum[f0] {
		return fe.timeAtFrame(f0)
	}
	if target >= fe.cum[f1] {
		return fe.timeAtFrame(f1)
	}
	i := sort.Search(f1-f0, func(k int) bool { return fe.cum[f0+k] >= target })
	return fe.timeAtFrame(f0 + max(0, i-1))
}

// alignFollowPlan allocates a time span for every flat word.
func alignFollowPlan(plan followPlan, env []float32, dur time.Duration) []followSpan {
	total := len(plan.flat)
	if total == 0 {
		return nil
	}
	if len(plan.lines) < 2 {
		return alignLinear(plan, dur)
	}
	fe := newFollowEnvelope(env)
	if fe == nil || fe.cum[len(env)] < 0.05 {
		return alignLinear(plan, dur)
	}
	n := len(env)
	hop := fe.hop
	// Trim the silence before the first word and after the last one: a
	// recording rarely starts and ends on the exact frame of speech, and the
	// words should not be stretched over that dead air.
	firstV, endFrame := 0, n-1
	for firstV < n && env[firstV] < fe.thr {
		firstV++
	}
	if firstV >= n {
		return alignLinear(plan, dur)
	}
	for endFrame > firstV && env[endFrame] < fe.thr {
		endFrame--
	}
	endFrame++

	gaps := mergeFollowGaps(envelopeGaps(env, fe.thr, firstV, endFrame, 15),
		int(200*time.Millisecond)/int(hop))

	// A recording goes straight into the first sentence: the title is on
	// screen, not read aloud, so the body starts at the first voiced frame.
	bodyStart := firstV
	spans := make([]followSpan, total)
	fillRange := func(from, to, f0, f1 int) {
		if from >= to {
			return
		}
		if f1 < f0 {
			f1 = f0
		}
		v0, v1 := fe.cum[f0], fe.cum[f1]
		wSum := float64(0)
		for k := from; k < to; k++ {
			wSum += float64(plan.flat[k].weight)
		}
		if wSum <= 0 {
			return
		}
		if v1-v0 <= 1e-6 {
			// Nothing was voiced in the range: spread plainly over it.
			t0 := fe.timeAtFrame(f0)
			t1 := fe.timeAtFrame(max(f1, f0+1))
			acc := 0.0
			for k := from; k < to; k++ {
				a := acc / wSum
				acc += float64(plan.flat[k].weight)
				b := acc / wSum
				spans[k] = followSpan{
					Start: t0 + time.Duration(float64(t1-t0)*a),
					End:   t0 + time.Duration(float64(t1-t0)*b),
				}
			}
			return
		}
		acc := 0.0
		for k := from; k < to; k++ {
			a := v0 + (v1-v0)*(acc/wSum)
			acc += float64(plan.flat[k].weight)
			b := v0 + (v1-v0)*(acc/wSum)
			spans[k] = followSpan{
				Start: fe.timeAt(f0, f1, a),
				End:   fe.timeAt(f0, f1, b),
			}
		}
	}

	lineCount := len(plan.lines) - 1
	bodyFrom := plan.lines[0]
	if bodyFrom >= total {
		return spans
	}
	// Sentence boundaries by speaking rate, like the site's own sentence
	// player: a synthesised voice reads letters at a steady pace, so every
	// sentence matched to its pause should sit near the text's average pace.
	// Matching a sentence one pause early or late leaves one neighbour too
	// fast and the other too slow; the local rate is what the cost sees.
	bodyGaps := make([]followSilence, 0, len(gaps))
	for _, g := range gaps {
		if g.a > bodyStart && g.b < endFrame {
			bodyGaps = append(bodyGaps, g)
		}
	}
	lineBounds, ok := matchLineBoundaries(plan, fe, bodyGaps, bodyStart, endFrame)
	if !ok || len(lineBounds) != lineCount-1 {
		// No clear matches: spread the body's words over its voiced time as
		// one block, skipping its pauses.
		fillRange(bodyFrom, total, bodyStart, endFrame)
	} else {
		first := 0
		startF := bodyStart
		for j, bound := range lineBounds {
			if bound < 0 || bound >= len(bodyGaps) {
				// The line merges into the next one: no pause here.
				continue
			}
			g := bodyGaps[bound]
			fillRange(plan.lines[first], plan.lines[j+1], startF, g.a)
			first = j + 1
			startF = g.b
		}
		fillRange(plan.lines[first], plan.lines[lineCount], startF, endFrame)
	}

	// Keep spans ordered and inside the clip.
	prev := time.Duration(0)
	for i := range spans {
		if spans[i].Start < prev {
			spans[i].Start = prev
		}
		if spans[i].End < spans[i].Start {
			spans[i].End = spans[i].Start
		}
		if spans[i].End > dur {
			spans[i].End = dur
		}
		prev = spans[i].End
	}
	return spans
}

// matchLineBoundaries returns, for every line end that matches a pause, the
// index of that pause in gaps; merged lines get -1. It is the site's own
// sentence matching: dynamic programming over (line end, pause) pairs where
// the cost is the log deviation of each unit's letters-per-second from the
// recording's own pace.
func matchLineBoundaries(plan followPlan, fe *followEnvelope, gaps []followSilence, bodyStart, endFrame int) ([]int, bool) {
	lineCount := len(plan.lines) - 1
	m := lineCount - 1 // number of ends between lines
	if m < 1 || len(gaps) == 0 {
		return nil, false
	}
	// Weights by letters/digits for the pace check.
	w := make([]float64, lineCount)
	total := 0.0
	for i := 0; i < lineCount; i++ {
		a, b := plan.lines[i], plan.lines[i+1]
		for k := a; k < b; k++ {
			w[i] += float64(speechLetters(plan.flat[k].word))
		}
		if w[i] <= 0 {
			w[i] = 0.5
		}
		total += w[i]
	}
	// Gap lengths in seconds and the typical sentence pause.
	lenAll := make([]float64, len(gaps))
	for i, g := range gaps {
		lenAll[i] = float64(g.b-g.a) * fe.hop.Seconds()
	}
	top := append([]float64(nil), lenAll...)
	sort.Sort(sort.Reverse(sort.Float64Slice(top)))
	top = top[:min(m, len(top))]
	lref := 0.5
	if len(top) > 0 {
		lref = top[len(top)/2]
	}
	minGap := max(0.2, 0.25*lref)
	var cand []followSilence
	var candIdx []int
	for i, g := range gaps {
		if lenAll[i] >= minGap {
			cand = append(cand, g)
			candIdx = append(candIdx, i)
		}
	}
	if len(cand) == 0 {
		return nil, false
	}
	C := len(cand)
	baseTop := 0.0
	for _, l := range top {
		baseTop += l
	}
	span := fe.timeAtFrame(endFrame).Seconds() - fe.timeAtFrame(bodyStart).Seconds()
	R := total / max(1.0, span-baseTop)
	pre := make([]float64, lineCount+1)
	for i := 0; i < lineCount; i++ {
		pre[i+1] = pre[i] + w[i]
	}
	W := func(a, b int) float64 { return pre[b+1] - pre[a] }
	bigPre := make([]int, C+1)
	for i, g := range cand {
		bigPre[i+1] = bigPre[i]
		if float64(g.b-g.a)*fe.hop.Seconds() >= 0.75*lref {
			bigPre[i+1]++
		}
	}
	inner := func(c0, c1 int) int { return bigPre[c1] - bigPre[c0+1] }
	cost := func(a, b int, t0, t1 float64) float64 {
		l := math.Log(W(a, b) / max(0.25, t1-t0) / R)
		return l * l
	}
	const mergeCost, innerCost, shortCost = 0.6, 0.5, 0.6
	shortOf := func(c int) float64 {
		return shortCost * math.Max(0, 1-float64(cand[c].b-cand[c].a)*fe.hop.Seconds()/lref)
	}
	maxJ := max(5, int(math.Ceil(2.5*float64(m+1)/float64(C+1))))
	maxC := 24
	inf := math.MaxFloat32
	f := make([][]float64, m)
	bj := make([][]int, m)
	bc := make([][]int, m)
	for j := 0; j < m; j++ {
		f[j] = make([]float64, C)
		bj[j] = make([]int, C)
		bc[j] = make([]int, C)
		for c := 0; c < C; c++ {
			f[j][c] = inf
			bj[j][c], bc[j][c] = -2, -2
		}
	}
	t0 := fe.timeAtFrame(bodyStart).Seconds()
	tEnd := fe.timeAtFrame(endFrame).Seconds()
	gapA := func(c int) float64 { return fe.timeAtFrame(cand[c].a).Seconds() }
	gapB := func(c int) float64 { return fe.timeAtFrame(cand[c].b).Seconds() }
	for j := 0; j < m; j++ {
		for c := 0; c < C; c++ {
			if j < maxJ && c < maxC {
				v := cost(0, j, t0, gapA(c)) + mergeCost*float64(j) + innerCost*float64(inner(-1, c)) + shortOf(c)
				if v < f[j][c] {
					f[j][c] = v
					bj[j][c], bc[j][c] = -1, -1
				}
			}
			for j0 := max(0, j-maxJ); j0 < j; j0++ {
				for c0 := max(0, c-maxC); c0 < c; c0++ {
					p := f[j0][c0]
					if p >= inf {
						continue
					}
					v := p + cost(j0+1, j, gapB(c0), gapA(c)) +
						mergeCost*float64(j-j0-1) + innerCost*float64(inner(c0, c)) + shortOf(c)
					if v < f[j][c] {
						f[j][c] = v
						bj[j][c], bc[j][c] = j0, c0
					}
				}
			}
		}
	}
	// Everything as one unit is the floor.
	best := cost(0, m, t0, tEnd) + mergeCost*float64(m) + innerCost*float64(inner(-1, C))
	ej, ec := -1, -1
	for j := max(0, m-maxJ); j < m; j++ {
		for c := max(0, C-maxC); c < C; c++ {
			if f[j][c] >= inf {
				continue
			}
			v := f[j][c] + cost(j+1, m, gapB(c), tEnd) +
				mergeCost*float64(m-j-1) + innerCost*float64(inner(c, C))
			if v < best {
				best, ej, ec = v, j, c
			}
		}
	}
	pick := make([]int, m)
	for i := range pick {
		pick[i] = -1
	}
	for j, c := ej, ec; j >= 0; {
		pick[j] = candIdx[c]
		pj, pc := bj[j][c], bc[j][c]
		j, c = pj, pc
	}
	return pick, true
}

// alignLinear spreads words over the whole duration by weight. It is the
// fallback when no envelope can be decoded.
func alignLinear(plan followPlan, dur time.Duration) []followSpan {
	total := len(plan.flat)
	if total == 0 {
		return nil
	}
	sum := float32(0)
	for _, w := range plan.flat {
		sum += w.weight
	}
	if sum <= 0 {
		sum = 1
	}
	out := make([]followSpan, total)
	acc := float32(0)
	for i, w := range plan.flat {
		a := acc / sum
		acc += w.weight
		b := acc / sum
		out[i] = followSpan{
			Start: time.Duration(float64(dur) * float64(a)),
			End:   time.Duration(float64(dur) * float64(b)),
		}
	}
	return out
}

// buildFollowTimeline aligns the text of a recording with its envelope. It
// returns nil when there is nothing to align. When env is nil the words are
// spread over dur by their weights.
func buildFollowTimeline(texts []string, env []float32, dur time.Duration) *followTimeline {
	if dur <= 0 {
		return nil
	}
	plan := makeFollowPlan(texts)
	if len(plan.flat) == 0 {
		return nil
	}
	spans := alignFollowPlan(plan, env, dur)
	if spans == nil {
		return nil
	}
	out := &followTimeline{
		Words:      spans,
		LineStarts: make([]int, len(texts)+1),
		Duration:   dur,
	}
	for i := range texts {
		out.LineStarts[i] = plan.lines[i]
	}
	out.LineStarts[len(texts)] = len(out.Words)
	return out
}

// buildLineTimeline turns subtitle lines that already carry start times (an
// LRC lesson) into a word timeline. Each line's words fill the time up to
// the next line in proportion to their spoken weight.
func buildLineTimeline(lines []listening.Line, dur time.Duration) *followTimeline {
	return buildLineTimelineEnv(lines, nil, dur)
}

// buildLineTimelineEnv is buildLineTimeline with an envelope: each line's
// words are laid over the voiced time inside that line's LRC slot, so the
// wash does not run through a pause inside the sentence.
func buildLineTimelineEnv(lines []listening.Line, env []float32, dur time.Duration) *followTimeline {
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.Text
	}
	plan := makeFollowPlan(texts)
	if len(plan.flat) == 0 || dur <= 0 {
		return nil
	}
	spans := make([]followSpan, len(plan.flat))
	fe := newFollowEnvelope(env)
	hop := time.Duration(followHopMS) * time.Millisecond
	for i := range lines {
		a, b := plan.lines[i], plan.lines[i+1]
		if a >= b {
			continue
		}
		start := lines[i].At
		end := dur
		if i+1 < len(lines) && lines[i+1].At > start {
			end = lines[i+1].At
		}
		if start < 0 {
			start = 0
		}
		if end > dur {
			end = dur
		}
		if end < start {
			end = start
		}
		if i+1 < len(lines) {
			end -= min(180*time.Millisecond, (end-start)/6)
		}
		if fe != nil {
			n := len(env)
			f0 := min(n, max(0, int(start/hop)))
			f1 := min(n, max(f0, int(end/hop)))
			if f1 > f0 && fe.cum[f1]-fe.cum[f0] > 1e-6 {
				v0, v1 := fe.cum[f0], fe.cum[f1]
				wSum := float64(0)
				for k := a; k < b; k++ {
					wSum += float64(plan.flat[k].weight)
				}
				if wSum > 0 {
					acc := 0.0
					for k := a; k < b; k++ {
						ta := v0 + (v1-v0)*(acc/wSum)
						acc += float64(plan.flat[k].weight)
						tb := v0 + (v1-v0)*(acc/wSum)
						spans[k] = followSpan{Start: fe.timeAt(f0, f1, ta), End: fe.timeAt(f0, f1, tb)}
					}
					continue
				}
			}
		}
		fillSpans(plan.flat[a:b], spans[a:b], start, end)
	}
	return &followTimeline{Words: spans, LineStarts: plan.lines, Duration: dur}
}

func fillSpans(ws []followOffset, out []followSpan, start, end time.Duration) {
	if len(ws) == 0 || end <= start {
		return
	}
	sum := float32(0)
	for _, w := range ws {
		sum += w.weight
	}
	if sum <= 0 {
		sum = float32(len(ws))
	}
	acc := float32(0)
	for i, w := range ws {
		a := acc / sum
		acc += w.weight
		b := acc / sum
		out[i] = followSpan{
			Start: start + time.Duration(float64(end-start)*float64(a)),
			End:   start + time.Duration(float64(end-start)*float64(b)),
		}
	}
}
