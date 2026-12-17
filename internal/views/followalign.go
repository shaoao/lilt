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
// each word of the text being said? Recordings read the lesson title first,
// pause, and then read the body, so simply spreading the text over the
// recording drifts ahead by the whole title. This file measures the
// recording's loudness envelope, treats pauses as time that carries no
// words, finds the pause after the title, and lays the words over the
// voiced time in proportion to their spoken length.

const (
	followHopMS     = 20
	followTitleSlow = 2.8 // a title is read slower and with pauses
)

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
	if sp.End <= sp.Start {
		if pos >= sp.Start {
			return 1
		}
		return 0
	}
	if pos <= sp.Start {
		return 0
	}
	if pos >= sp.End {
		return 1
	}
	return float32(pos-sp.Start) / float32(sp.End-sp.Start)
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
				var sum float64
				for _, v := range pending[:frame] {
					sum += float64(v) * float64(v)
				}
				env = append(env, float32(math.Sqrt(sum/float64(frame))))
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

// followOffset is one word laid out on the timeline: its index in the flat
// word list (title words first), its weight and whether it belongs to the
// title.
type followOffset struct {
	word   string
	weight float32
	title  bool
}

// followPlan is the word layout of a recording: the title words followed by
// every line's words.
type followPlan struct {
	title int // number of words in the title
	flat  []followOffset
	lines []int // first flat index of each line, plus sentinel
}

func makeFollowPlan(title string, texts []string) followPlan {
	var p followPlan
	for _, w := range strings.Fields(title) {
		p.flat = append(p.flat, followOffset{word: w, weight: speechWeight(w) * followTitleSlow, title: true})
	}
	p.title = len(p.flat)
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

// buildFollowTimeline aligns the text of a recording with its envelope. It
// returns nil when there is nothing to align. When env is nil the words are
// spread over dur by their weights, still leaving room for the title.
func buildFollowTimeline(title string, texts []string, env []float32, dur time.Duration) *followTimeline {
	if dur <= 0 {
		return nil
	}
	plan := makeFollowPlan(title, texts)
	if len(plan.flat) == 0 {
		return nil
	}
	spans := alignFollowPlan(plan, env, dur)
	if spans == nil {
		return nil
	}
	out := &followTimeline{
		Words:      spans[plan.title:],
		LineStarts: make([]int, len(texts)+1),
		Duration:   dur,
	}
	for i := range texts {
		out.LineStarts[i] = plan.lines[i] - plan.title
	}
	out.LineStarts[len(texts)] = len(out.Words)
	return out
}

// alignFollowPlan allocates a time span for every flat word.
func alignFollowPlan(plan followPlan, env []float32, dur time.Duration) []followSpan {
	total := len(plan.flat)
	if total == 0 {
		return nil
	}
	hop := time.Duration(followHopMS) * time.Millisecond
	if len(env) == 0 {
		return alignLinear(plan, dur)
	}
	n := len(env)
	peak := float32(0)
	for _, v := range env {
		if v > peak {
			peak = v
		}
	}
	if peak < 1e-4 {
		return alignLinear(plan, dur)
	}
	thr := max(float32(0.006), peak*0.07)
	// cumulative voiced time (seconds) before frame i
	cum := make([]float64, n+1)
	for i, v := range env {
		cum[i+1] = cum[i]
		if v >= thr {
			cum[i+1] += hop.Seconds()
		}
	}
	if cum[n] < 0.05 {
		return alignLinear(plan, dur)
	}
	// Trim the silence before the first word and after the last one: a
	// recording rarely starts and ends on the exact frame of speech, and the
	// words should not be stretched over that dead air.
	firstV, lastV := 0, n-1
	for firstV < n && env[firstV] < thr {
		firstV++
	}
	for lastV > firstV && env[lastV] < thr {
		lastV--
	}
	if firstV >= n {
		return alignLinear(plan, dur)
	}
	endFrame := min(n, lastV+1)

	// regionFrames returns the frame range [f0, f1) the words occupy, and
	// the sub-range of flat words that fall in it.
	titleFrames, bodyStartFrame := 0, 0
	pauseFrames := 0
	if plan.title > 0 {
		// find the pause after the title: among the quiet gaps in the first
		// quarter of the clip, the one nearest the title's expected end.
		wTitle, wAll := float32(0), float32(0)
		for _, w := range plan.flat {
			wAll += w.weight
		}
		for i := 0; i < plan.title && i < len(plan.flat); i++ {
			wTitle += plan.flat[i].weight
		}
		expect := time.Duration(float64(dur) * float64(wTitle/wAll))
		bestGap, bestDist := -1, time.Duration(1<<62)
		gapGap := max(3, int((250*time.Millisecond)/hop)) // at least 250 ms
		limit := int(float64(n) * 0.28)
		for i := 0; i < limit && i < n; {
			if env[i] >= thr {
				i++
				continue
			}
			j := i
			for j < n && env[j] < thr {
				j++
			}
			if j-i >= gapGap && i > 0 {
				center := time.Duration(i) * hop
				dist := center - expect
				if dist < 0 {
					dist = -dist
				}
				if dist < bestDist {
					bestDist, bestGap = dist, i
					pauseFrames = j - i
				}
			}
			i = j
		}
		tol := max(900*time.Millisecond, time.Duration(float64(dur)*0.14))
		if bestGap >= 0 && bestDist <= tol {
			titleFrames = bestGap
			bodyStartFrame = bestGap + pauseFrames
		} else {
			// No clear pause: split the voiced time at the title's share.
			target := cum[n] * float64(wTitle/wAll)
			bodyStartFrame = sort.Search(n+1, func(i int) bool { return cum[i] >= target })
			titleFrames = bodyStartFrame
		}
	}

	if bodyStartFrame >= endFrame {
		bodyStartFrame = endFrame
		if bodyStartFrame > firstV {
			bodyStartFrame = endFrame - 1
		}
	}
	if titleFrames < firstV {
		titleFrames = min(firstV, bodyStartFrame)
	}
	spans := make([]followSpan, total)
	// timeAt converts a cumulative voiced second in the whole clip to a
	// time, staying inside [f0, f1].
	timeAt := func(f0, f1 int, target float64) time.Duration {
		if target <= cum[f0] {
			return time.Duration(f0) * hop
		}
		if target >= cum[f1] {
			return time.Duration(f1) * hop
		}
		i := sort.Search(f1-f0+1, func(k int) bool { return cum[f0+k] >= target })
		return time.Duration(f0+i-1) * hop
	}
	fill := func(from, to, f0, f1 int) {
		if from >= to {
			return
		}
		wSum := float64(0)
		for k := from; k < to; k++ {
			wSum += float64(plan.flat[k].weight)
		}
		if wSum <= 0 {
			return
		}
		v0, v1 := cum[f0], cum[f1]
		acc := 0.0
		for k := from; k < to; k++ {
			a := v0 + (v1-v0)*(acc/wSum)
			acc += float64(plan.flat[k].weight)
			b := v0 + (v1-v0)*(acc/wSum)
			spans[k] = followSpan{Start: timeAt(f0, f1, a), End: timeAt(f0, f1, b)}
		}
	}
	if plan.title > 0 {
		fill(0, plan.title, firstV, titleFrames)
		fill(plan.title, total, bodyStartFrame, endFrame)
	} else {
		fill(0, total, firstV, endFrame)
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

// alignLinear spreads words over the whole duration by weight, with the
// title still given its slower share. It is the fallback when no envelope
// can be decoded.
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

// buildLineTimeline turns subtitle lines that already carry start times (an
// LRC lesson) into a word timeline. Each line's words fill the time up to
// the next line in proportion to their spoken weight.
func buildLineTimeline(lines []listening.Line, dur time.Duration) *followTimeline {
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.Text
	}
	plan := makeFollowPlan("", texts)
	if len(plan.flat) == 0 || dur <= 0 {
		return nil
	}
	spans := make([]followSpan, len(plan.flat))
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
		// leave a small breath before the next line so the last word is
		// finished before the next sentence starts.
		if i+1 < len(lines) {
			end -= min(180*time.Millisecond, (end-start)/6)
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
