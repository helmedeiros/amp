package music

import (
	"sort"
	"strings"
)

// Candidate is one rankable row: a Primary field (the name the user sees and
// is most likely typing) and optional Secondary fields (artist, album, member
// artists) that count for less.
type Candidate struct {
	Primary   string
	Secondary []string
}

// Scores per match level, indexed by the level* constants. A hit in the
// primary field always outranks a secondary hit of the same kind, so a playlist
// named "This Is Nirvana" beats one that merely contains a Nirvana track.
var (
	primaryScores   = [...]int{0, 45, 60, 70, 80, 90, 100}
	secondaryScores = [...]int{0, 12, 18, 24, 30, 38, 44}
)

const scoreWordsAnyOrder = 35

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
	secondary := make([]string, len(c.Secondary))
	hay := primary
	for i, s := range c.Secondary {
		secondary[i] = normalize(s)
		hay += " " + secondary[i]
	}
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return 0, false
		}
	}

	best := primaryScores[level(primary, q)]
	for _, s := range secondary {
		best = max(best, secondaryScores[level(s, q)])
	}
	if containsAll(set(strings.Fields(hay)), words) {
		best = max(best, scoreWordsAnyOrder)
	}
	return max(best, 1), true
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
