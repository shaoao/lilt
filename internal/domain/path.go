package domain

import (
	"sort"
	"strings"
)

// The study path decides what a learner meets first.
//
// A book file is an alphabetical or source-ordered list; walking it front to
// back mixes "the" with "ubiquitous" and makes every sitting a lottery. The
// path below sorts a book by how hard its words actually are, then deals them
// into lessons with a fixed rhythm: mostly what is within reach, a few in the
// middle, and only a little that stretches. Because the easy words run out
// first, the second half of a book is naturally harder than the first — which
// is the order a course should have, without any lesson being a wall.
//
// The order is deterministic (a hash of the word, never the clock), so a book
// looks the same on every launch: progress and the lesson a learner stopped in
// keep their meaning. The variety a learner feels comes from the session, not
// from the shelf — plan() shuffles the questions and the ladder below puts the
// short sentences first.

// WordDifficulty is how hard one word is to meet, from 0 (water) to 1
// (a rare phrase). The book's level carries most of it, because that is the
// shelf's own judgement of who a word is for; length and a long example add
// the rest, which is what separates two words a book files on the same shelf.
func WordDifficulty(w Word) float64 {
	level := float64(clampLevel(w.Level)-1) / 5
	d := 0.68 * level
	letters := len(strings.ReplaceAll(w.EN, " ", ""))
	switch {
	case letters >= 10:
		d += 0.16
	case letters >= 8:
		d += 0.10
	case letters >= 6:
		d += 0.04
	}
	if strings.Contains(w.EN, " ") {
		d += 0.08
	}
	switch n := len(Tokens(w.Example)); {
	case n >= 10:
		d += 0.10
	case n >= 7:
		d += 0.05
	}
	return clamp(d, 0, 1)
}

// StudyOrder is a book's words in the order its lessons should teach them.
//
// The split is the book's own: its easiest 55% is what a sitting can lean on,
// the next 30% is what stretches it, and the hardest 15% is met sparingly.
// Setting the cuts by rank rather than by a fixed score is what makes the
// rhythm work for every book — a GRE list and a 中考 list both have their own
// easy end, and neither should be dealt as if it were the other.
//
// Each band is then shuffled by its own hash, so the path is not the
// alphabetical list wearing a difficulty score, and the bands are dealt in
// cycles of seven: four easy words, two in the middle, one hard. A window of
// any seven words holds a majority a learner can carry and a minority that
// asks something; as the easy band empties the same rhythm runs on the harder
// ones, so the book gets harder sitting by sitting.
func StudyOrder(ids []string, salt string) []string {
	n := len(ids)
	if n < 2 {
		return append([]string(nil), ids...)
	}
	// Rank the book by difficulty. The hash only breaks ties, which is what
	// keeps two words of the same level from always arriving in file order.
	ranked := append([]string(nil), ids...)
	sort.SliceStable(ranked, func(a, b int) bool {
		sa, sb := WordDifficulty(MustWord(ranked[a])), WordDifficulty(MustWord(ranked[b]))
		if sa != sb {
			return sa < sb
		}
		return pathHash(salt+"|"+ranked[a]) < pathHash(salt+"|"+ranked[b])
	})

	// Three bands by rank: 55% within reach, 30% a stretch, 15% hard. Every
	// band keeps at least one word when the book has three.
	easyN := max(1, n*55/100)
	midN := max(1, n*30/100)
	if n >= 3 {
		easyN = min(easyN, n-2)
		midN = min(midN, n-easyN-1)
	} else {
		easyN, midN = 1, 1
	}
	buckets := [3][]string{
		append([]string(nil), ranked[:easyN]...),
		append([]string(nil), ranked[easyN:easyN+midN]...),
		append([]string(nil), ranked[easyN+midN:]...),
	}
	for i := range buckets {
		// Sorting by a word's own hash is a shuffle that does not need a
		// generator and always comes out the same: the path is varied between
		// words, not between launches.
		sort.SliceStable(buckets[i], func(a, b int) bool {
			return pathHash(salt+"|"+buckets[i][a]) < pathHash(salt+"|"+buckets[i][b])
		})
	}

	out := make([]string, 0, n)
	for len(out) < n {
		moved := false
		for _, want := range []struct{ band, take int }{{0, 4}, {1, 2}, {2, 1}} {
			for k := 0; k < want.take && len(buckets[want.band]) > 0; k++ {
				out = append(out, buckets[want.band][0])
				buckets[want.band] = buckets[want.band][1:]
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	return out
}

// warmUpWords puts the easiest word of a sitting first and the hardest last.
// The deal already trends that way; this makes it true of every lesson, so a
// learner always starts a sitting with a word they can say.
func warmUpWords(chunk []string) []string {
	if len(chunk) < 3 {
		return chunk
	}
	out := append([]string(nil), chunk...)
	easiest, hardest := 0, 0
	for i := range out {
		if WordDifficulty(MustWord(out[i])) < WordDifficulty(MustWord(out[easiest])) {
			easiest = i
		}
		if WordDifficulty(MustWord(out[i])) > WordDifficulty(MustWord(out[hardest])) {
			hardest = i
		}
	}
	if easiest != 0 {
		out[0], out[easiest] = out[easiest], out[0]
		if hardest == 0 {
			hardest = easiest
		}
	}
	if last := len(out) - 1; hardest != last {
		out[last], out[hardest] = out[hardest], out[last]
	}
	return out
}

// pathHash is FNV-1a over a book-and-word key. It only has to be stable and
// well spread; nothing reads it as a checksum.
func pathHash(s string) uint64 {
	const (
		offset = 1469598103934665603
		prime  = 1099511628211
	)
	h := uint64(offset)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}
