package music_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/helmedeiros/amp/internal/music"
)

type row struct {
	name string
	sec  []string
}

func rankNames(q string, rows []row) []string {
	order := music.Rank(q, rows, func(r row) music.Candidate {
		return music.Candidate{Primary: r.name, Secondary: r.sec}
	})
	out := make([]string, len(order))
	for i, idx := range order {
		out[i] = rows[idx].name
	}
	return out
}

func TestRankPutsNameMatchBeforeArtistOnlyMatch(t *testing.T) {
	t.Parallel()

	rows := []row{
		{"Favourite Songs", []string{"Nirvana", "Queen"}},
		{"Hits Globais", []string{"nirvana"}},
		{"This Is Nirvana", []string{"Nirvana"}},
		{"Smash Pumpkins", nil},
	}

	assert.Equal(t, []string{"This Is Nirvana", "Hits Globais", "Favourite Songs"}, rankNames("nirvana", rows))
}

func TestRankTreatsAlsoFieldsAsStronglyAsThePrimary(t *testing.T) {
	t.Parallel()

	rows := []struct {
		name string
		c    music.Candidate
	}{
		{"album only", music.Candidate{Primary: "Smells Like Teen Spirit", Secondary: []string{"Nirvana Tribute"}}},
		{"artist", music.Candidate{Primary: "Come as You Are", Also: []string{"Nirvana"}}},
	}

	order := music.Rank("nirvana", rows, func(r struct {
		name string
		c    music.Candidate
	},
	) music.Candidate {
		return r.c
	})

	require.Len(t, order, 2)
	assert.Equal(t, "artist", rows[order[0]].name, "an Also hit outranks a secondary hit")
}

func TestRankPrefersExactThenPrefixThenWordThenSubstring(t *testing.T) {
	t.Parallel()

	rows := []row{
		{"The Three Queens", nil},
		{"Queens of the Stone Age", nil},
		{"Queens", nil},
		{"Requeensland", nil},
	}

	assert.Equal(t, []string{"Queens", "Queens of the Stone Age", "The Three Queens", "Requeensland"}, rankNames("queens", rows))
}

func TestRankMatchesWordsInAnyOrder(t *testing.T) {
	t.Parallel()

	rows := []row{{"Stone Age Queens", nil}, {"Age", nil}}

	assert.Equal(t, []string{"Stone Age Queens"}, rankNames("queens stone", rows))
}

func TestRankTiesFavourShorterThenOriginalOrder(t *testing.T) {
	t.Parallel()

	rows := []row{{"Nirvana Live at Reading", nil}, {"Nirvana Unplugged", nil}, {"Nirvana MTV", nil}}

	assert.Equal(t, []string{"Nirvana MTV", "Nirvana Unplugged", "Nirvana Live at Reading"}, rankNames("nirvana", rows))
}

func TestRankIsDiacriticAndPunctuationInsensitive(t *testing.T) {
	t.Parallel()

	rows := []row{{"Beyoncé", nil}, {"Guns N' Roses", nil}, {"Simon & Garfunkel", nil}}

	assert.Equal(t, []string{"Beyoncé"}, rankNames("beyonce", rows))
	assert.Equal(t, []string{"Guns N' Roses"}, rankNames("guns n roses", rows))
	assert.Equal(t, []string{"Simon & Garfunkel"}, rankNames("simon and garfunkel", rows))
}

func TestRankEmptyQueryKeepsOriginalOrder(t *testing.T) {
	t.Parallel()

	rows := []row{{"B", nil}, {"A", nil}}

	assert.Equal(t, []string{"B", "A"}, rankNames("  ", rows))
}

func TestMatchReportsNoMatch(t *testing.T) {
	t.Parallel()

	_, ok := music.Match("zzz", music.Candidate{Primary: "Nirvana"})

	assert.False(t, ok)
}

func TestRankToleratesATypo(t *testing.T) {
	t.Parallel()

	rows := []row{{"This Is Nirvana", nil}, {"Smash Pumpkins", nil}}

	assert.Equal(t, []string{"This Is Nirvana"}, rankNames("nirvna", rows))
	assert.Equal(t, []string{"Smash Pumpkins"}, rankNames("pumpkns", rows))
}

func TestRankMatchesAnAcronymOfTheName(t *testing.T) {
	t.Parallel()

	rows := []row{{"Queens of the Stone Age", nil}, {"Quiet Riot", nil}}

	assert.Equal(t, []string{"Queens of the Stone Age"}, rankNames("qotsa", rows))
}

func TestRankPutsExactHitsAboveFuzzyOnes(t *testing.T) {
	t.Parallel()

	rows := []row{{"Nirvna Tribute", nil}, {"Nirvana", nil}}

	assert.Equal(t, []string{"Nirvana", "Nirvna Tribute"}, rankNames("nirvana", rows))
}

func TestRankDoesNotFuzzyMatchShortOrUnrelatedWords(t *testing.T) {
	t.Parallel()

	rows := []row{{"Cat", nil}, {"Queens", nil}, {"Radiohead", nil}}

	assert.Empty(t, rankNames("cot", rows), "three letters is too short to guess at")
	assert.Empty(t, rankNames("zebra", rows))
}
