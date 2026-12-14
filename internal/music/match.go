package music

import (
	"sort"
	"strings"
)

// Candidate is one rankable row: a Primary field (the name the user sees and
// is most likely typing), Also fields that are just as likely to be typed (a
// track's artist, which people search by as often as by title), and Secondary
// fields (album, member artists) that count for less.
type Candidate struct {
	Primary   string
	Also      []string
	Secondary []string
}

// Scores per match level, indexed by the level* constants. A hit in the
// primary field always outranks a secondary hit of the same kind, so a playlist
// named "This Is Nirvana" beats one that merely contains a Nirvana track.
var (
	primaryScores   = [...]int{0, 45, 60, 70, 80, 90, 100}
	secondaryScores = [...]int{0, 12, 18, 24, 30, 38, 44}
)

const (
	scoreWordsAnyOrder = 35
	scoreAcronym       = 14
	scoreTypo          = 8

	minFuzzyLen   = 4 // shorter words are too ambiguous to guess at
	minAcronymLen = 3
)

// Match scores how well query matches c. Every query word must appear
// somewhere in the candidate (any order); the score is the best of the
// whole-query match in the primary field, in a secondary field, or the
// any-order word match. ok is false when the candidate does not match.
func Match(query string, c Candidate) (score int, ok bool) {
	q := normalize(query)
	words := strings.Fields(q)
	if len(words) == 0 {
		return 0, true
	}

	primary := normalize(c.Primary)
	also := make([]string, len(c.Also))
	secondary := make([]string, len(c.Secondary))
	hay := primary
	for i, a := range c.Also {
		also[i] = normalize(a)
		hay += " " + also[i]
	}
	for i, s := range c.Secondary {
		secondary[i] = normalize(s)
		hay += " " + secondary[i]
	}
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return fuzzyMatch(words, primary, hay)
		}
	}

	best := primaryScores[level(primary, q)]
	for _, a := range also {
		best = max(best, primaryScores[level(a, q)])
	}
	for _, s := range secondary {
		best = max(best, secondaryScores[level(s, q)])
	}
	if containsAll(set(strings.Fields(hay)), words) {
		best = max(best, scoreWordsAnyOrder)
	}
	return max(best, 1), true
}

// fuzzyMatch is the fallback when a query word is not found verbatim: the whole
// query may be the initials of the primary name ("qotsa"), or every word may be
// within a typo of a word in the candidate. Both score below any literal match.
func fuzzyMatch(words []string, primary, hay string) (int, bool) {
	if len(words) == 1 && len(words[0]) >= minAcronymLen && words[0] == initials(primary) {
		return scoreAcronym, true
	}
	hayWords := strings.Fields(hay)
	for _, w := range words {
		if !strings.Contains(hay, w) && !nearAny(w, hayWords) {
			return 0, false
		}
	}
	return scoreTypo, true
}

func initials(s string) string {
	var b strings.Builder
	for _, w := range strings.Fields(s) {
		b.WriteByte(w[0])
	}
	return b.String()
}

// nearAny reports whether w is within one edit of a candidate word (two for
// long words); words under minFuzzyLen only ever match exactly.
func nearAny(w string, hayWords []string) bool {
	if len(w) < minFuzzyLen {
		return false
	}
	tolerance := 1
	if len(w) >= 8 {
		tolerance = 2
	}
	for _, h := range hayWords {
		if abs(len(h)-len(w)) <= tolerance && editDistance(w, h) <= tolerance {
			return true
		}
	}
	return false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Rank returns the indices of items that match query, best match first. Ties
// favour the shorter primary field, then the original order. An empty query
// matches everything in its original order.
func Rank[T any](query string, items []T, cand func(T) Candidate) []int {
	type hit struct{ idx, score, size int }
	hits := make([]hit, 0, len(items))
	for i, it := range items {
		c := cand(it)
		if s, ok := Match(query, c); ok {
			hits = append(hits, hit{i, s, len(normalize(c.Primary))})
		}
	}
	if len(strings.Fields(normalize(query))) > 0 {
		sort.SliceStable(hits, func(a, b int) bool {
			if hits[a].score != hits[b].score {
				return hits[a].score > hits[b].score
			}
			return hits[a].size < hits[b].size
		})
	}
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.idx
	}
	return out
}
