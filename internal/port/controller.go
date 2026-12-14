package port

import (
	"context"
	"time"

	"github.com/helmedeiros/amp/internal/music"
)

// PlayResult reports what a smart play resolved to.
type PlayResult struct {
	Kind  string // "resume", "playlist", "album", or "track"
	Label string // playlist/album name or "Artist — Title"; empty for resume

	// Album is populated for the "album" kind: how much of the album was in the
	// library. Use it to warn when only part of an album could be queued.
	Album music.AlbumCoverage
	// AlbumFilled is true when a catalog add was attempted to complete the album
	// (so the caller can distinguish "still syncing" from "not configured").
	AlbumFilled bool
}

// Controller is the driving port: the use-case surface that driving adapters
// (the CLI, later the TUI) depend on. The application's Service implements it.
type Controller interface {
	Status(ctx context.Context) (music.Status, error)

	// Open launches the music application.
	Open(ctx context.Context) error
	// SaveArtwork writes the current track's album artwork to path.
	SaveArtwork(ctx context.Context, path string) error

	// PlayQuery resumes playback when query is empty, otherwise resolves it to a
	// playlist, album, or track search and plays it.
	PlayQuery(ctx context.Context, query string, limit int) (PlayResult, error)
	// PlayArtist plays every library track by exactly this artist, without
	// resolving the name as a playlist, album or text search.
	PlayArtist(ctx context.Context, name string) (PlayResult, error)
	// Search returns library tracks matching query, up to limit (<= 0 for all).
	Search(ctx context.Context, query string, limit int) ([]music.Track, error)
	// PlaySearch plays the search results starting at the chosen index, queueing
	// the rest.
	PlaySearch(ctx context.Context, query string, limit, start int) error
	// PlayQueueAt plays the queue starting at the given index.
	PlayQueueAt(ctx context.Context, index int) error
	// Queue returns the tracks currently in the queue.
	Queue(ctx context.Context) ([]music.Track, error)
	SourceTracks(ctx context.Context, src music.Source, album string) ([]music.Track, error)
	TakeOver(ctx context.Context, src music.Source, album string, start int, position time.Duration) (int, error)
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

	// CatalogEnabled reports whether Apple Music credentials are configured, so
	// driving adapters can offer the "add albums from Apple Music" action.
	CatalogEnabled() bool
	// ArtistCatalogAlbums returns the artist's catalog albums that are not yet in
	// the library (the candidates for the per-artist add flow).
	ArtistCatalogAlbums(ctx context.Context, artist string) ([]music.CatalogAlbum, error)
	// AddCatalogAlbums adds the given catalog album IDs to the library and returns
	// how many were added.
	AddCatalogAlbums(ctx context.Context, ids []string) (int, error)

	// ImportSoundCloud imports the tracks at url into the library and a playlist,
	// crediting non-band tracks to soloArtist, and returns a summary.
	ImportSoundCloud(ctx context.Context, url, playlist, soloArtist, destDir string) (ImportResult, error)

	Play(ctx context.Context) error
	Pause(ctx context.Context) error
	Toggle(ctx context.Context) error
	Stop(ctx context.Context) error
	Next(ctx context.Context) error
	Previous(ctx context.Context) error

	// SetVolume sets an absolute level and returns the applied volume.
	SetVolume(ctx context.Context, level int) (music.Volume, error)
	// AdjustVolume shifts the level by delta and returns the new volume.
	AdjustVolume(ctx context.Context, delta int) (music.Volume, error)

	// Seek moves the player position per mode/value and returns the new position.
	Seek(ctx context.Context, mode music.SeekMode, value float64) (time.Duration, error)

	// SetShuffle enables or disables shuffle.
	SetShuffle(ctx context.Context, enabled bool) error
	// ToggleShuffle flips shuffle and returns the new value.
	ToggleShuffle(ctx context.Context) (bool, error)
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode music.RepeatMode) error

	// Mute silences playback, remembering the current level.
	Mute(ctx context.Context) error
	// Unmute restores the remembered level and returns the applied volume.
	Unmute(ctx context.Context) (music.Volume, error)
}
