package domain

import (
	"sort"
	"time"
)

// The review plan is the answer to "what does today ask of me?".
//
// The schedule already knows every card's due moment; what a learner cannot
// see is how those moments add up. A plan turns the queue into one sitting:
// how many words are due, how many weak words are worth bringing forward, how
// many rounds that makes, and roughly how long it takes. It never invents
// work: the extra words are the ones the memory model already says are close
// to slipping.

// ReviewPlan is one review sitting, counted before it starts.
type ReviewPlan struct {
	// Due is how many words the schedule says are waiting.
	Due int
	// Weak is how many words not yet due are brought forward to keep the
	// sitting useful when the queue is short.
	Weak int
	// Total is what the sitting actually takes on.
	Total int
	// Rounds is how the sitting splits into pages of a dozen, so a long
	// queue is not one endless run.
	Rounds int
	// Minutes is a rough time for the sitting: about forty words an hour,
	// which is a reading pace rather than a guess.
	Minutes int
	// Retention is the average recall of everything learned, 0 to 1.
	Retention float32
	// NextDue is the next moment something comes due, when nothing is
	// waiting now.
	NextDue time.Time
	// All marks a sitting that asks for the whole record rather than a
	// batch; it is the 全部 choice in the settings.
	All bool
}

// PlanReview counts the next sitting.
//
// The batch is the learner's own ceiling. Within it, every due word goes
// first, because a due word left waiting is the one thing a review must not
// do; if room is left, up to a quarter of the sitting is filled with the
// weakest words that are not due yet, which is what keeps a short queue from
// becoming a wasted minute. A weak memory (average recall under 75%) does not
// get a longer sitting; it gets the same one, and the words it cannot carry
// come back sooner on their own.
func (p *Progress) PlanReview(now time.Time) ReviewPlan {
	s := p.ensure(now)
	batch := p.Settings.ReviewBatch
	if batch <= 0 {
		batch = 20
	}
	all := batch >= 1000
	limit := batch
	if all {
		limit = len(p.Cards)
	}

	weak := 0
	// Due words are the plan; weak ones only fill the room the due queue
	// leaves, and never more than a quarter of the sitting. The queue uses
	// the same cap, so the number the page promises is the number the
	// sitting opens.
	room := limit - s.dueN
	weakCap := min(room, max(1, limit/4))
	if weakCap > 0 {
		for _, id := range s.learned {
			if weak >= weakCap {
				break
			}
			c := p.Cards[id]
			if c.State == StateNew || c.Due == 0 {
				continue
			}
			if over, _ := c.Overdue(now); over {
				continue
			}
			// learned is weakest first, so once the strongest of them is
			// comfortably held, the rest are too.
			if c.RetrievabilityAt(now) >= 0.88 {
				break
			}
			weak++
		}
	}

	total := min(limit, s.dueN+weak)
	plan := ReviewPlan{
		Due: s.dueN, Weak: weak, Total: total,
		Retention: s.avg,
		All:       all,
	}
	if total > 0 {
		plan.Rounds = (total + 11) / 12
		plan.Minutes = max(1, (total*2+2)/3)
	}
	if s.dueN == 0 && s.nextDue != 0 {
		plan.NextDue = time.Unix(s.nextDue, 0)
	}
	return plan
}

// reviewRisk ranks a word by how much it would cost to lose it now: recall
// decides most of it, an overdue word is worth more the longer it has waited,
// and a word that has lapsed before is worth a little more than one that has
// never. The scale is not a probability; it is only used to order a queue.
func reviewRisk(c Card, now time.Time) float64 {
	risk := 1 - c.RetrievabilityAt(now)
	if over, by := c.Overdue(now); over {
		risk += 0.80 * min(1, by.Hours()/72)
	}
	risk += 0.05 * float64(min(c.Lapses, 3))
	return risk
}

// reviewQueue builds the smart queue by risk rather than by age alone. It is
// what SmartReviewIDs caches, and it is kept here so the plan and the queue
// read the same model.
func (p *Progress) reviewQueue(now time.Time, limit int) []string {
	s := p.ensure(now)
	type candidate struct {
		id   string
		risk float64
	}
	cands := make([]candidate, 0, min(limit*2, len(s.due)+len(s.learned)))
	for _, id := range s.due {
		cands = append(cands, candidate{id, reviewRisk(p.Cards[id], now)})
	}
	weakCap := max(1, limit/4)
	weak := 0
	for _, id := range s.learned {
		if len(cands) >= limit || weak >= weakCap {
			break
		}
		c := p.Cards[id]
		if c.State == StateNew || c.Due == 0 {
			continue
		}
		if over, _ := c.Overdue(now); over {
			continue
		}
		if c.RetrievabilityAt(now) >= 0.88 {
			break
		}
		cands = append(cands, candidate{id, reviewRisk(c, now)})
		weak++
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].risk != cands[j].risk {
			return cands[i].risk > cands[j].risk
		}
		return cands[i].id < cands[j].id
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.id
	}
	return out
}
