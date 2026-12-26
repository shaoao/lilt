// Package domain holds Lilt's learning model: the vocabulary, the courses,
// the spaced-repetition scheduler and the state of a running lesson. It has
// no dependency on the user interface, so it builds and tests on every
// platform Lilt targets.
package domain

import (
	"math"
	"time"
)

// Rating is how well a learner recalled an item, in the four grades spaced
// repetition uses.
type Rating int

// The four grades, worst first.
const (
	Again Rating = 1 + iota
	Hard
	Good
	Easy
)

// CardState is where an item stands in its learning life.
type CardState int

// The states of a card.
const (
	// StateNew is an item never answered.
	StateNew CardState = iota
	// StateLearning is an item answered, but not yet at a review interval
	// it can be trusted to hold.
	StateLearning
	// StateReview is an item on the day schedule.
	StateReview
	// StateRelearning is an item that lapsed and is climbing back.
	StateRelearning
)

// String names the state for the interface.
func (s CardState) String() string {
	switch s {
	case StateNew:
		return "new"
	case StateLearning:
		return "learning"
	case StateReview:
		return "review"
	default:
		return "relearning"
	}
}

// fsrsWeights are the published default parameters of FSRS-4.5, the memory
// model Lilt schedules with. They were fitted on a large corpus of real
// review logs, so an app with no data of its own still gets a sane curve.
//
// Only the request-retention target below is ours: it is the probability of
// recall the schedule aims for when an item comes back.
var fsrsWeights = [17]float64{
	0.4872,  // w0  initial stability, Again
	1.4003,  // w1  initial stability, Hard
	3.7145,  // w2  initial stability, Good
	13.8206, // w3  initial stability, Easy
	5.1618,  // w4  initial difficulty base
	1.2298,  // w5  initial difficulty slope
	0.8975,  // w6  difficulty change per grade
	0.0310,  // w7  difficulty mean reversion toward the easy anchor
	1.6474,  // w8  stability growth base
	0.1367,  // w9  stability growth exponent
	1.0461,  // w10 recall effect on stability
	2.1072,  // w11 stability after a lapse
	0.0793,  // w12 difficulty effect on a lapse
	0.3246,  // w13 stability effect on a lapse
	1.5870,  // w14 recall effect on a lapse
	0.2272,  // w15 penalty for answering Hard
	2.4667,  // w16 bonus for answering Easy
}

const (
	// fsrsFactor and fsrsDecay shape the forgetting curve
	// R(t, S) = (1 + factor·t/S)^decay. They are chosen so that an item of
	// stability S has a 90% chance of recall exactly S days later, which
	// makes stability and interval the same number at the target retention.
	fsrsFactor = 19.0 / 81.0
	fsrsDecay  = -0.5

	// TargetRetention is the recall probability a review aims for.
	TargetRetention = 0.90

	// maxIntervalDays keeps a schedule inside a year, past which a
	// vocabulary app gains nothing by waiting longer.
	maxIntervalDays = 365

	// beginnerRamp caps the first intervals. FSRS is fitted on learners
	// who already know the material; a beginner meeting "water" for the
	// first time should not wait four days to see it again. The cap lifts
	// as the item's review count grows.
	minIntervalFloor = 1.0
)

// Card is the scheduler's memory of one item for one learner.
type Card struct {
	// Stability is how many days it takes recall to fall to 90%, in the
	// model's terms: the larger, the better known.
	Stability float64 `json:"s"`
	// Difficulty runs from 1 (easy for this learner) to 10 (hard).
	Difficulty float64 `json:"d"`
	// Reps counts every answer given to the item.
	Reps int `json:"reps"`
	// Lapses counts the answers that were failures.
	Lapses int `json:"lapses"`
	// State is where the item stands.
	State CardState `json:"state"`
	// Due is when the item should come back, in Unix seconds.
	Due int64 `json:"due"`
	// Last is when it was last answered, in Unix seconds.
	Last int64 `json:"last"`
	// Interval is the scheduled gap in days, kept for the interface.
	Interval float64 `json:"ivl"`
}

// NewCard is a card for an item the learner has not met.
func NewCard() Card { return Card{State: StateNew} }

// Retrievability is the modelled probability that the learner still
// remembers the item after elapsed days at the card's stability.
func (c Card) Retrievability(elapsedDays float64) float64 {
	if c.Stability <= 0 {
		return 0
	}
	if elapsedDays < 0 {
		elapsedDays = 0
	}
	return math.Pow(1+fsrsFactor*elapsedDays/c.Stability, fsrsDecay)
}

// RetrievabilityAt is Retrievability at a moment.
func (c Card) RetrievabilityAt(now time.Time) float64 {
	if c.Last == 0 {
		return 0
	}
	return c.Retrievability(now.Sub(time.Unix(c.Last, 0)).Hours() / 24)
}

// Strength is how well the item is known, from 0 to 1, for the interface
// to show as a bar. It blends stability with the beginner ramp, so a word
// just met reads near zero and a settled one near one.
func (c Card) Strength() float32 {
	if c.State == StateNew {
		return 0
	}
	// 0 at a stability of a day, 1 at a year; a log scale keeps the early
	// progress visible, which is where a beginner spends their time.
	if c.Stability <= minIntervalFloor {
		return 0.08
	}
	v := math.Log(1+c.Stability) / math.Log(1+maxIntervalDays)
	return float32(math.Min(1, 0.08+v*0.92))
}

// Overdue reports whether the item is due at now, and by how much.
func (c Card) Overdue(now time.Time) (bool, time.Duration) {
	if c.State == StateNew || c.Due == 0 {
		return false, 0
	}
	d := now.Sub(time.Unix(c.Due, 0))
	return d >= 0, d
}

// StageNames are the four buckets a learned word is counted in, from the
// one most at risk to the one most settled.
var StageNames = [4]string{"待加固", "初识", "熟练", "稳固"}

// Stage is how well a card is held, as one of the four buckets. It looks
// at what the memory model already knows rather than at a second score:
// recall below the target is 待加固, a word still early in its reviews is
// 初识, one with a month of stability 稳固, and the rest 熟练.
func (c Card) Stage(now time.Time) int {
	if c.State == StateNew {
		return 0
	}
	switch {
	case c.RetrievabilityAt(now) < 0.6:
		return 0
	case c.Reps < 3:
		return 1
	case c.Stability < 14:
		return 2
	default:
		return 3
	}
}

// initialDifficulty is FSRS's D0 for a first grade.
func initialDifficulty(g Rating) float64 {
	d := fsrsWeights[4] - math.Exp(fsrsWeights[5]*(float64(g)-1)) + 1
	return clamp(d, 1, 10)
}

// initialStability is FSRS's S0 for a first grade.
func initialStability(g Rating) float64 {
	return math.Max(0.1, fsrsWeights[int(g)-1])
}

// Review applies a grade at a moment and returns the updated card and the
// gap in days until it should come back.
//
// The formulas are FSRS-4.5's: a successful recall grows stability by an
// amount that falls as difficulty rises and as the item was better
// remembered at review; a lapse replaces stability with a much smaller
// value that still keeps some of the item's history, so a well-known word
// does not drop to zero.
func (c Card) Review(g Rating, now time.Time) (Card, float64) {
	prev := c
	if c.State == StateNew {
		c.State = StateLearning
		c.Stability = initialStability(g)
		c.Difficulty = initialDifficulty(g)
	} else {
		elapsed := now.Sub(time.Unix(c.Last, 0)).Hours() / 24
		r := prev.Retrievability(elapsed)

		// Difficulty drifts toward the easy anchor a little on each
		// answer, which stops a run of hard grades from pinning an item
		// at 10 forever.
		d := prev.Difficulty - fsrsWeights[6]*(float64(g)-3)
		d = fsrsWeights[7]*initialDifficulty(Easy) + (1-fsrsWeights[7])*d
		c.Difficulty = clamp(d, 1, 10)

		if g == Again {
			c.Lapses++
			c.State = StateRelearning
			s := fsrsWeights[11] *
				math.Pow(prev.Difficulty, -fsrsWeights[12]) *
				(math.Pow(prev.Stability+1, fsrsWeights[13]) - 1) *
				math.Exp(fsrsWeights[14]*(1-r))
			c.Stability = math.Max(0.1, s)
		} else {
			c.State = StateReview
			hard, easy := 1.0, 1.0
			if g == Hard {
				hard = fsrsWeights[15]
			}
			if g == Easy {
				easy = fsrsWeights[16]
			}
			growth := 1 + math.Exp(fsrsWeights[8])*
				(11-prev.Difficulty)*
				math.Pow(prev.Stability, -fsrsWeights[9])*
				(math.Exp(fsrsWeights[10]*(1-r))-1)*hard*easy
			c.Stability = math.Max(0.1, prev.Stability*growth)
		}
	}

	c.Reps++
	c.Last = now.Unix()
	ivl := c.NextInterval()
	c.Interval = ivl
	c.Due = now.Add(time.Duration(ivl * 24 * float64(time.Hour))).Unix()
	return c, ivl
}

// NextInterval is the gap in days the card's stability implies at the
// target retention, held inside the beginner ramp and the year cap.
func (c Card) NextInterval() float64 {
	// At the target retention the gap is the stability itself, which is
	// what the constants above were chosen for.
	ivl := c.Stability
	ivl = math.Max(ivl, minIntervalFloor)
	ivl = math.Min(ivl, beginnerCap(c.Reps))
	ivl = math.Min(ivl, maxIntervalDays)
	// A small deterministic jitter keeps two items learned on the same day
	// from landing together forever. It is derived from the card's own
	// history, so the same card always gets the same schedule, and it only
	// applies after the beginner ramp, where the cap already decides.
	if c.State == StateReview && c.Reps > 4 {
		h := uint64(c.Last)*0x9e3779b97f4a7c15 ^ uint64(c.Reps)*0xbf58476d1ce4e5b9 ^ math.Float64bits(c.Stability)
		h ^= h >> 30
		h *= 0xbf58476d1ce4e5b9
		h ^= h >> 27
		frac := float64(h%1000) / 1000.0
		ivl *= 0.96 + 0.08*frac
		// A successful review never schedules an item sooner than the gap
		// it just served; the jitter only spreads the growth around.
		if c.Interval > 0 && ivl < c.Interval {
			ivl = c.Interval
		}
		ivl = math.Min(ivl, maxIntervalDays)
	}
	return math.Round(ivl)
}

// beginnerCap holds the first intervals short, then lets go.
func beginnerCap(reps int) float64 {
	switch {
	case reps <= 1:
		return 1
	case reps == 2:
		return 3
	case reps == 3:
		return 7
	case reps == 4:
		return 16
	default:
		return maxIntervalDays
	}
}

// GradeFor turns one answer into a grade. Time is part of the judgement:
// instant recall is Easy, a laboured one is Hard, a miss is Again. This is
// what lets a lesson feed the scheduler without asking the learner to rate
// themselves, which beginners cannot do reliably.
func GradeFor(correct bool, elapsed, expected time.Duration, firstTry bool) Rating {
	if !correct {
		return Again
	}
	if !firstTry {
		return Hard
	}
	switch {
	case expected <= 0:
		return Good
	case elapsed <= expected*2/3:
		return Easy
	case elapsed <= expected*2:
		return Good
	default:
		return Hard
	}
}

// clamp holds v inside [lo, hi].
func clamp(v, lo, hi float64) float64 {
	return math.Min(math.Max(v, lo), hi)
}
