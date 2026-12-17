package domain

import (
	"sort"
	"time"
)

// The pages do not ask about one card; they ask about all of them. A shelf
// row wants to know how many of a book's words are known, the review page
// wants every due word in order, the profile wants the four stage counts and
// the average hold, and all of that was being recomputed from thousands of
// cards on every frame, which is what made a large library crawl.
//
// A snapshot is that answer, kept until the record changes. It is built in one
// walk of the cards, so the nine books share it instead of each walking the
// cards again, and it is thrown away by the next answer rather than by the
// next frame.

// snapshot is the derived view of a record at one moment.
type snapshot struct {
	rev uint64
	day string

	// due is every word waiting for review, most overdue first, and dueN is
	// how many there are: the list is what a page shows, the count is what
	// the badge says, and they must agree.
	due  []string
	dueN int
	// nextDue is the earliest moment one of the waiting words comes due, so
	// the due part can be known stale without walking the cards.
	nextDue int64
	// dueAt is when the due part was last walked, so a word that has just
	// become overdue shows within a minute even if none was expected.
	dueAt time.Time

	buckets [3]int
	known   int
	stages  [4]int

	// learned is every word met, weakest first.
	learned []string
	// forecast counts the next weeks, today first.
	forecast []int
	avg      float32
	// retention is the projected average recall over the next 30 days if
	// nothing is reviewed (today first), and retBuckets counts learned
	// words by how well they are held now: solid, slipping, at risk. They
	// are worked out on first ask for a revision and day, not on every
	// frame, because a card's power curve is not free to repeat.
	retention  []float32
	retBuckets [3]int
	retReady   bool
	retRev     uint64
	retDay     string
	// dicts is done, total and known for each book, by book id.
	dicts map[string][3]int
	// smart caches a review queue by size. The queue is asked for three
	// sizes on one page (the deck, the sitting, and the count), and each
	// answer walks the learned list in risk order.
	smart map[int][]string
}

// forecastDays is how far ahead the page draws its wave. It is the longest
// span asked for; a shorter one is a slice of it.
const forecastDays = 31

// ensure returns the snapshot for this moment, rebuilding what has gone
// stale. The heavy part — the walk and the two sorts — is keyed to the record
// and the day; the due part is keyed to the clock as well, because a word
// comes due while the window is open.
func (p *Progress) ensure(now time.Time) *snapshot {
	day := DayKey(now)
	s := p.snap
	if s == nil || s.rev != p.rev || s.day != day {
		s = &snapshot{rev: p.rev, day: day}
		p.build(s, now)
		p.snap = s
		return s
	}
	if (s.nextDue != 0 && now.Unix() >= s.nextDue) || now.Sub(s.dueAt) >= time.Minute {
		p.fillDue(s, now)
	}
	return s
}

// build fills a snapshot from the whole record in one walk.
func (p *Progress) build(s *snapshot, now time.Time) {
	s.dicts = make(map[string][3]int, len(Dicts())+1)
	s.smart = map[int][]string{}
	s.forecast = make([]int, forecastDays)

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	learned := make([]string, 0, len(p.Cards))
	sum := 0.0

	for id, c := range p.Cards {
		if c.State == StateNew {
			continue
		}
		s.known++
		sum += c.RetrievabilityAt(now)

		// A card can outlive its word when a book is edited; counting it
		// would make the buckets disagree with the shelf they describe.
		if _, ok := Lookup(id); ok {
			s.stages[c.Stage(now)]++
			learned = append(learned, id)
		}
		if idx, ok := byID[id]; ok {
			for bi, b := range bookIDs {
				if bi < 64 {
					if wordBookMask[idx]&(1<<uint(bi)) != 0 {
						e := s.dicts[b]
						e[2]++
						s.dicts[b] = e
					}
					continue
				}
				if bookTeaches(b, idx) {
					e := s.dicts[b]
					e[2]++
					s.dicts[b] = e
				}
			}
		}

		if c.Due == 0 {
			continue
		}
		at := time.Unix(c.Due, 0).In(today.Location())
		day := int(time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location()).Sub(today).Hours() / 24)
		if day < 0 {
			day = 0
		}
		if day < len(s.forecast) {
			s.forecast[day]++
		}
	}

	if s.known > 0 {
		s.avg = float32(sum / float64(s.known))
	}

	sort.SliceStable(learned, func(i, j int) bool {
		a, b := p.Cards[learned[i]], p.Cards[learned[j]]
		sa, sb := a.RetrievabilityAt(now), b.RetrievabilityAt(now)
		if sa != sb {
			return sa < sb
		}
		return learned[i] < learned[j]
	})
	s.learned = learned

	p.fillDue(s, now)
	p.fillDicts(s)
}

// fillDue rebuilds the due part: the queue, the count, the buckets and the
// cached review queues. It walks the cards, but it is a scan of a map, not a
// sort of the vocabulary, and it is the only part that has to follow the
// clock.
func (p *Progress) fillDue(s *snapshot, now time.Time) {
	type entry struct {
		id   string
		lack time.Duration
	}
	due := make([]entry, 0, 64)
	var buckets [3]int
	var next int64
	for id, c := range p.Cards {
		if c.State == StateNew || c.Due == 0 {
			continue
		}
		over, by := c.Overdue(now)
		if !over {
			buckets[2]++
			if next == 0 || c.Due < next {
				next = c.Due
			}
			continue
		}
		if by >= 24*time.Hour {
			buckets[0]++
		} else {
			buckets[1]++
		}
		due = append(due, entry{id, by})
	}
	// Equal overdue times are common: words learned in one sitting come due
	// together. Without a second key the order of those words follows the
	// map's iteration and the list reshuffles on every frame it is drawn.
	sort.Slice(due, func(i, j int) bool {
		if due[i].lack != due[j].lack {
			return due[i].lack > due[j].lack
		}
		return due[i].id < due[j].id
	})
	s.due = make([]string, len(due))
	for i, e := range due {
		s.due[i] = e.id
	}
	s.dueN = len(s.due)
	s.buckets = buckets
	s.nextDue = next
	s.dueAt = now
	// The queues were built from the due list that has just been replaced.
	s.smart = map[int][]string{}
}

// fillDicts counts the lessons finished in each book. Lessons are few
// compared with words, so this is cheap enough to do whenever the snapshot is
// rebuilt.
func (p *Progress) fillDicts(s *snapshot) {
	for _, d := range Dicts() {
		lessons := LessonsIn(d.ID)
		e := s.dicts[d.ID]
		e[1] = len(lessons)
		done := 0
		for _, l := range lessons {
			if p.LessonDone(l.ID) {
				done++
			}
		}
		e[0] = done
		s.dicts[d.ID] = e
	}
	// The opening's words are hand-written, so they are not in a dictionary
	// index: count them where they are taught.
	if _, ok := s.dicts[BookIntro]; ok {
		known := 0
		for _, l := range LessonsIn(BookIntro) {
			for _, id := range l.Words {
				if p.Card(id).State != StateNew {
					known++
				}
			}
		}
		e := s.dicts[BookIntro]
		e[2] = known
		s.dicts[BookIntro] = e
	}
}
