// Package port declares the interfaces (ports) the application depends on.
// Adapters in internal/adapter implement these; the application never imports
// an adapter directly.
package port

import (
	"context"

	"github.com/helmedeiros/amp/internal/music"
)

// Player is the driven port for controlling the music engine (Music.app).
// Implementations translate these calls into engine operations; the
// application layer depends only on this interface.
type Player interface {
	// Status reads a snapshot of the current player state.
	Status(ctx context.Context) (music.Status, error)

	// Open launches the music application.
	Open(ctx context.Context) error
	// SaveArtwork writes the current track's album artwork to path.
	SaveArtwork(ctx context.Context, path string) error

	// Search returns library tracks matching query, up to limit (<= 0 for all).
	Search(ctx context.Context, query string, limit int) ([]music.Track, error)
	// PlaySearch loads the search results into the queue rotated so the track at
	// start is first, and plays from the top.
	PlaySearch(ctx context.Context, query string, limit, start int) error
	// PlayArtist loads every library track by exactly this artist into the queue
	// (album, then track order) and plays it, returning how many were queued.
	PlayArtist(ctx context.Context, name string) (int, error)
	// PlayPlaylist plays the named user playlist.
	PlayPlaylist(ctx context.Context, name string) error
	// PlayAlbum loads the named album into the queue in track order and plays it,
	// returning how much of the album was available in the library.
	PlayAlbum(ctx context.Context, name string) (music.AlbumCoverage, error)
	// AlbumCoverage reports how much of the named album is in the library without
	// changing playback (used to detect partial albums and await library syncs).
	AlbumCoverage(ctx context.Context, name string) (music.AlbumCoverage, error)
	// PlayQueueAt plays the queue starting at the given index.
	PlayQueueAt(ctx context.Context, index int) error
	// Queue returns the tracks currently in the queue.
	Queue(ctx context.Context) ([]music.Track, error)
	CurrentPlaylistTracks(ctx context.Context) ([]music.Track, error)
	AlbumTracks(ctx context.Context, album string) ([]music.Track, error)
	TakeOver(ctx context.Context, src music.Source, album string, start int, position float64) (int, error)
	// QueueAdd appends the search results to the queue and returns how many were
	// added.
	QueueAdd(ctx context.Context, query string, limit int) (int, error)
	// QueueClear empties the queue.
	QueueClear(ctx context.Context) error
	// Playlists returns the user's playlists.
	Playlists(ctx context.Context) ([]music.Playlist, error)
	// LibrarySignature returns a cheap fingerprint of the library's shape
	// (playlist names and track total). It changes when a playlist is created,
	// renamed or deleted, or tracks are added to the library, so callers can poll
	// it instead of reloading whole lists.
	LibrarySignature(ctx context.Context) (string, error)
	// Artists returns the distinct, sorted artist names in the library.
	Artists(ctx context.Context) ([]string, error)
	// Albums returns the distinct, sorted albums in the library, each with its
	// artist (or "Various Artists" when the album's tracks disagree).
	Albums(ctx context.Context) ([]music.Album, error)

	// AddFile imports an audio file into the library and the named playlist
	// (creating the playlist when absent).
	AddFile(ctx context.Context, path, playlist string) error
	// TrackExists reports whether the library already holds a track with the
	// given name and artist (used to keep imports idempotent).
	TrackExists(ctx context.Context, name, artist string) (bool, error)

	// Play resumes or starts playback.
	Play(ctx context.Context) error
	// Pause halts playback, keeping the current track loaded.
	Pause(ctx context.Context) error
	// TogglePlayPause flips between playing and paused.
	TogglePlayPause(ctx context.Context) error
	// Stop halts playback and unloads the current track.
	Stop(ctx context.Context) error
	// Next advances to the next track.
	Next(ctx context.Context) error
	// Previous returns to the previous track.
	Previous(ctx context.Context) error

	// SetVolume sets the sound volume.
	SetVolume(ctx context.Context, v music.Volume) error
	// SetPosition moves the player to an absolute position, in seconds.
	SetPosition(ctx context.Context, seconds float64) error
	// SetShuffle enables or disables shuffle.
	SetShuffle(ctx context.Context, enabled bool) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode music.RepeatMode) error
}
