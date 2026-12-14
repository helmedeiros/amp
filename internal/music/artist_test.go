package music_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/helmedeiros/amp/internal/music"
)

func ltn(name, artist, album string, n int) music.LibraryTrack {
	t := lt(name, artist, album, 0)
	t.TrackNumber = n
	return t
}

func TestArtistTracksKeepsOnlyThatArtistInAlbumOrder(t *testing.T) {
	t.Parallel()

	lib := []music.LibraryTrack{
		ltn("Make It Wit Chu", "Queens of the Stone Age", "Era Vulgaris", 2),
		ltn("Peaches", "The Presidents of the United States of America", "Peaches", 1),
		ltn("No One Knows", "Queens of the Stone Age", "Songs for the Deaf", 5),
		ltn("Sick, Sick, Sick", "Queens of the Stone Age", "Era Vulgaris", 1),
		ltn("Queens of the Stone Age", "Prism Trio", "Kings & Queens", 1),
	}

	got := music.ArtistTracks("queens of the stone age", lib)

	assert.Equal(t, []string{
		"Sick, Sick, Sick · Queens of the Stone Age",
		"Make It Wit Chu · Queens of the Stone Age",
		"No One Knows · Queens of the Stone Age",
	}, names(got))
}

func TestArtistTracksIgnoresCaseAndDiacritics(t *testing.T) {
	t.Parallel()

	lib := []music.LibraryTrack{ltn("Halo", "Beyoncé", "I Am", 1)}

	assert.Len(t, music.ArtistTracks("BEYONCE", lib), 1)
	assert.Empty(t, music.ArtistTracks("Beyonce Knowles", lib))
}
