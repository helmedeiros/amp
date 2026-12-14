package music

import "sort"

// ArtistTracks returns the library tracks by exactly this artist (case,
// diacritics and punctuation ignored), ordered by album, then track number,
// then title. Unlike a text search it never pulls in tracks that merely mention
// the name in a title or album.
func ArtistTracks(artist string, lib []LibraryTrack) []LibraryTrack {
	want := normalize(artist)
	if want == "" {
		return nil
	}
	var out []LibraryTrack
	for _, t := range lib {
		if normalize(t.Artist) == want {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Album != b.Album:
			return a.Album < b.Album
		case a.TrackNumber != b.TrackNumber:
			return a.TrackNumber < b.TrackNumber
		default:
			return a.Name < b.Name
		}
	})
	return out
}
