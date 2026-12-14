package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/helmedeiros/amp/internal/app"
	"github.com/helmedeiros/amp/internal/music"
)

// fakePlayer is a hand-rolled in-memory Player for testing the service in
// isolation from any real engine.
type fakePlayer struct {
	status       music.Status
	statusErr    error
	volumeSet    *music.Volume
	shuffleSet   *bool
	repeatSet    *music.RepeatMode
	calls        []string
	artistTracks int
	setVolErr    error
	searchQuery  string
	searchLimit  int
	searchResult []music.Track
	playlists    []music.Playlist
	names        []string
	albums       []music.Album
	positionSet  float64
	playStart    int
	playedName   string
	albumCover   music.AlbumCoverage
	coverages    []music.AlbumCoverage // successive AlbumCoverage results (last repeats)
	addedFiles   []string
	existing     map[string]bool // track name -> already in library
}

// fakeSoundCloud is a stub SoundCloud importer for the import test.
type fakeSoundCloud struct {
	tracks   []music.SoundCloudTrack
	fetched  []string
	fetchErr error
}

func (f *fakeSoundCloud) List(context.Context, string) ([]music.SoundCloudTrack, error) {
	return f.tracks, nil
}

func (f *fakeSoundCloud) Fetch(_ context.Context, trackURL, destDir string, tag music.Attribution) (string, error) {
	if f.fetchErr != nil {
		return "", f.fetchErr
	}
	f.fetched = append(f.fetched, tag.Artist+"/"+tag.Album+"/"+tag.Name)
	return destDir + "/" + tag.Name + ".mp3", nil
}

// fakeCatalog records catalog calls for the auto-add tests.
type fakeCatalog struct {
	calls        []string
	resolveID    string
	resolveErr   error
	addErr       error
	artistAlbums []music.CatalogAlbum
	artistErr    error
}

func (c *fakeCatalog) ResolveAlbum(_ context.Context, _, _ string) (string, error) {
	c.calls = append(c.calls, "ResolveAlbum")
	return c.resolveID, c.resolveErr
}

func (c *fakeCatalog) AddAlbum(_ context.Context, id string) error {
	c.calls = append(c.calls, "AddAlbum:"+id)
	return c.addErr
}

func (c *fakeCatalog) ArtistAlbums(_ context.Context, _ string) ([]music.CatalogAlbum, error) {
	c.calls = append(c.calls, "ArtistAlbums")
	return c.artistAlbums, c.artistErr
}

func (f *fakePlayer) Status(context.Context) (music.Status, error) {
	f.calls = append(f.calls, "Status")
	return f.status, f.statusErr
}

func (f *fakePlayer) Open(context.Context) error { f.calls = append(f.calls, "Open"); return nil }

func (f *fakePlayer) SaveArtwork(_ context.Context, path string) error {
	f.calls = append(f.calls, "SaveArtwork")
	f.playedName = path
	return nil
}

func (f *fakePlayer) Search(_ context.Context, query string, limit int) ([]music.Track, error) {
	f.calls = append(f.calls, "Search")
	f.searchQuery, f.searchLimit = query, limit
	return f.searchResult, nil
}

func (f *fakePlayer) PlaySearch(_ context.Context, query string, limit, start int) error {
	f.calls = append(f.calls, "PlaySearch")
	f.searchQuery, f.searchLimit, f.playStart = query, limit, start
	return nil
}

func (f *fakePlayer) PlayArtist(_ context.Context, name string) (int, error) {
	f.calls = append(f.calls, "PlayArtist")
	f.playedName = name
	return f.artistTracks, nil
}

func (f *fakePlayer) PlayPlaylist(_ context.Context, name string) error {
	f.calls = append(f.calls, "PlayPlaylist")
	f.playedName = name
	return nil
}

func (f *fakePlayer) PlayAlbum(_ context.Context, name string) (music.AlbumCoverage, error) {
	f.calls = append(f.calls, "PlayAlbum")
	f.playedName = name
	return f.albumCover, nil
}

func (f *fakePlayer) AlbumCoverage(_ context.Context, _ string) (music.AlbumCoverage, error) {
	f.calls = append(f.calls, "AlbumCoverage")
	if len(f.coverages) > 0 {
		cov := f.coverages[0]
		if len(f.coverages) > 1 {
			f.coverages = f.coverages[1:]
		}
		return cov, nil
	}
	return f.albumCover, nil
}

func (f *fakePlayer) PlayQueueAt(_ context.Context, index int) error {
	f.calls = append(f.calls, "PlayQueueAt")
	f.playStart = index
	return nil
}

func (f *fakePlayer) Queue(context.Context) ([]music.Track, error) {
	f.calls = append(f.calls, "Queue")
	return f.searchResult, nil
}

func (f *fakePlayer) CurrentPlaylistTracks(context.Context) ([]music.Track, error) {
	f.calls = append(f.calls, "CurrentPlaylistTracks")
	return f.searchResult, nil
}

func (f *fakePlayer) AlbumTracks(_ context.Context, album string) ([]music.Track, error) {
	f.calls = append(f.calls, "AlbumTracks")
	f.playedName = album
	return f.searchResult, nil
}

func (f *fakePlayer) TakeOver(_ context.Context, _ music.Source, album string, start int, position float64) (int, error) {
	f.calls = append(f.calls, "TakeOver")
	f.playedName, f.playStart, f.positionSet = album, start, position
	return len(f.searchResult), nil
}

func (f *fakePlayer) QueueAdd(_ context.Context, query string, limit int) (int, error) {
	f.calls = append(f.calls, "QueueAdd")
	f.searchQuery, f.searchLimit = query, limit
	return len(f.searchResult), nil
}

func (f *fakePlayer) QueueClear(context.Context) error {
	f.calls = append(f.calls, "QueueClear")
	return nil
}

func (f *fakePlayer) Playlists(context.Context) ([]music.Playlist, error) {
	f.calls = append(f.calls, "Playlists")
	return f.playlists, nil
}

func (f *fakePlayer) LibrarySignature(context.Context) (string, error) {
	f.calls = append(f.calls, "LibrarySignature")
	return "sig", nil
}

func (f *fakePlayer) Artists(context.Context) ([]string, error) {
	f.calls = append(f.calls, "Artists")
	return f.names, nil
}

func (f *fakePlayer) Albums(context.Context) ([]music.Album, error) {
	f.calls = append(f.calls, "Albums")
	return f.albums, nil
}

func (f *fakePlayer) AddFile(_ context.Context, path, playlist string) error {
	f.calls = append(f.calls, "AddFile")
	f.addedFiles = append(f.addedFiles, path+"->"+playlist)
	return nil
}

func (f *fakePlayer) TrackExists(_ context.Context, name, _ string) (bool, error) {
	f.calls = append(f.calls, "TrackExists")
	return f.existing[name], nil
}
func (f *fakePlayer) Play(context.Context) error  { f.calls = append(f.calls, "Play"); return nil }
func (f *fakePlayer) Pause(context.Context) error { f.calls = append(f.calls, "Pause"); return nil }
func (f *fakePlayer) Stop(context.Context) error  { f.calls = append(f.calls, "Stop"); return nil }
func (f *fakePlayer) Next(context.Context) error  { f.calls = append(f.calls, "Next"); return nil }
func (f *fakePlayer) Previous(context.Context) error {
	f.calls = append(f.calls, "Previous")
	return nil
}

func (f *fakePlayer) TogglePlayPause(context.Context) error {
	f.calls = append(f.calls, "TogglePlayPause")
	return nil
}

func (f *fakePlayer) SetVolume(_ context.Context, v music.Volume) error {
	f.calls = append(f.calls, "SetVolume")
	if f.setVolErr != nil {
		return f.setVolErr
	}
	f.volumeSet = &v
	return nil
}

func (f *fakePlayer) SetPosition(_ context.Context, seconds float64) error {
	f.calls = append(f.calls, "SetPosition")
	f.positionSet = seconds
	return nil
}

func (f *fakePlayer) SetShuffle(_ context.Context, enabled bool) error {
	f.calls = append(f.calls, "SetShuffle")
	f.shuffleSet = &enabled
	return nil
}

func (f *fakePlayer) SetRepeat(_ context.Context, mode music.RepeatMode) error {
	f.calls = append(f.calls, "SetRepeat")
	f.repeatSet = &mode
	return nil
}

// memStore is an in-memory VolumeStore for tests.
type memStore struct {
	level int
	ok    bool
}

func (m *memStore) Save(level int) error {
	m.level, m.ok = level, true
	return nil
}

func (m *memStore) Load() (int, bool, error) {
	return m.level, m.ok, nil
}

func TestServiceStatusPassesThrough(t *testing.T) {
	t.Parallel()

	want := music.Status{State: music.Playing, Track: music.Track{Name: "Gorgon"}}
	fake := &fakePlayer{status: want}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.Status(context.Background())

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestServiceLibrarySignaturePassesThrough(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.LibrarySignature(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "sig", got)
	assert.Equal(t, []string{"LibrarySignature"}, fake.calls)
}

func TestServiceSearchTrimsAndDelegates(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{searchResult: []music.Track{{Name: "Gorgon"}}}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.Search(context.Background(), "  utsu  ", 10)

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "utsu", fake.searchQuery, "query is trimmed before search")
	assert.Equal(t, 10, fake.searchLimit)
}

func TestServiceSearchRejectsEmptyQuery(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	_, err := svc.Search(context.Background(), "   ", 10)

	require.Error(t, err)
	assert.NotContains(t, fake.calls, "Search")
}

func TestServicePlayQueryResumesOnEmpty(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "  ", 50)

	require.NoError(t, err)
	assert.Equal(t, "resume", res.Kind)
	assert.Equal(t, []string{"Play"}, fake.calls)
}

func TestServicePlayQueryPrefersPlaylist(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{playlists: []music.Playlist{{Name: "Chill"}}}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "chill", 50) // case-insensitive

	require.NoError(t, err)
	assert.Equal(t, "playlist", res.Kind)
	assert.Equal(t, "Chill", res.Label)
	assert.Equal(t, "Chill", fake.playedName)
	assert.Equal(t, []string{"Playlists", "PlayPlaylist"}, fake.calls)
}

func TestServicePlayQueryFallsBackToAlbum(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{albums: []music.Album{{Name: "Discovery"}}} // no playlist match; albums list
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "discovery", 50)

	require.NoError(t, err)
	assert.Equal(t, "album", res.Kind)
	assert.Equal(t, "Discovery", res.Label)
	assert.Equal(t, []string{"Playlists", "Albums", "PlayAlbum"}, fake.calls)
}

func TestServicePlayQueryReportsAlbumCoverage(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{
		albums:     []music.Album{{Name: "Discovery"}},
		albumCover: music.AlbumCoverage{Queued: 2, Total: 11},
	}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "discovery", 50)

	require.NoError(t, err)
	assert.Equal(t, music.AlbumCoverage{Queued: 2, Total: 11}, res.Album)
	assert.True(t, res.Album.Partial())
}

func TestServicePlayQueryAutoAddsPartialAlbum(t *testing.T) {
	// Partial album (2 of 11) with a catalog client: resolve, add, await the
	// sync (coverage rises to 11), then play the now-complete album.
	defer app.SetAlbumSyncTimingForTest(time.Millisecond, time.Second)()

	fake := &fakePlayer{
		albums:     []music.Album{{Name: "Franz Ferdinand", Artist: "Franz Ferdinand"}},
		albumCover: music.AlbumCoverage{Queued: 11, Total: 11},
		coverages: []music.AlbumCoverage{
			{Queued: 2, Total: 11},  // detected partial
			{Queued: 11, Total: 11}, // synced
		},
	}
	cat := &fakeCatalog{resolveID: "315843479"}
	svc := app.NewService(fake, &memStore{})
	svc.EnableCatalog(cat)

	res, err := svc.PlayQuery(context.Background(), "franz ferdinand", 50)

	require.NoError(t, err)
	assert.Equal(t, "album", res.Kind)
	assert.False(t, res.Album.Partial(), "album is complete after the add")
	assert.Equal(t, []string{"ResolveAlbum", "AddAlbum:315843479"}, cat.calls)
	assert.Contains(t, fake.calls, "PlayAlbum")
}

func TestServicePlayQueryDoesNotAddCompleteAlbum(t *testing.T) {
	// Full album (11 of 11): the catalog is left untouched.
	fake := &fakePlayer{
		albums:     []music.Album{{Name: "Franz Ferdinand", Artist: "Franz Ferdinand"}},
		albumCover: music.AlbumCoverage{Queued: 11, Total: 11},
		coverages:  []music.AlbumCoverage{{Queued: 11, Total: 11}},
	}
	cat := &fakeCatalog{resolveID: "x"}
	svc := app.NewService(fake, &memStore{})
	svc.EnableCatalog(cat)

	_, err := svc.PlayQuery(context.Background(), "franz ferdinand", 50)

	require.NoError(t, err)
	assert.Empty(t, cat.calls, "a complete album triggers no catalog calls")
}

func TestServiceArtistCatalogAlbumsFiltersOwned(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{albums: []music.Album{{Name: "Konk", Artist: "The Kooks"}}}
	cat := &fakeCatalog{artistAlbums: []music.CatalogAlbum{
		{ID: "1", Name: "Konk", TrackCount: 14},   // already owned -> filtered
		{ID: "2", Name: "Listen", TrackCount: 11}, // missing -> kept
	}}
	svc := app.NewService(fake, &memStore{})
	svc.EnableCatalog(cat)

	got, err := svc.ArtistCatalogAlbums(context.Background(), "The Kooks")

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Listen", got[0].Name)
}

func TestServiceArtistCatalogAlbumsNeedsCatalog(t *testing.T) {
	t.Parallel()

	svc := app.NewService(&fakePlayer{}, &memStore{})
	assert.False(t, svc.CatalogEnabled())

	_, err := svc.ArtistCatalogAlbums(context.Background(), "X")
	require.Error(t, err)
}

func TestServiceAddCatalogAlbums(t *testing.T) {
	t.Parallel()

	cat := &fakeCatalog{}
	svc := app.NewService(&fakePlayer{}, &memStore{})
	svc.EnableCatalog(cat)

	n, err := svc.AddCatalogAlbums(context.Background(), []string{"a", "b"})

	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, []string{"AddAlbum:a", "AddAlbum:b"}, cat.calls)
}

func TestAttribute(t *testing.T) {
	t.Parallel()

	assert.Equal(t, music.Attribution{Name: "E.U.A.", Artist: "Platoon", Album: "Platoon"},
		app.Attribute("Platoon - E.U.A.", "Solo"))
	assert.Equal(t, music.Attribution{Name: "Blue Smile", Artist: "She Can Read", Album: "She Can Read"},
		app.Attribute("She Can Read - Blue Smile", "Solo"))
	assert.Equal(t, music.Attribution{Name: "O ere", Artist: "Helio Medeiros", Album: "Helio Medeiros"},
		app.Attribute("O ere", "Helio Medeiros"))
}

func TestServiceImportSoundCloud(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{existing: map[string]bool{"Old Song": true}}
	sc := &fakeSoundCloud{tracks: []music.SoundCloudTrack{
		{URL: "u1", Title: "Platoon - E.U.A.", Uploader: "Helio Cabral"},
		{URL: "u2", Title: "O ere", Uploader: "Helio Cabral"},
		{URL: "u3", Title: "Old Song", Uploader: "Helio Cabral"}, // already in library
	}}
	svc := app.NewService(fake, &memStore{})
	svc.EnableSoundCloud(sc)

	res, err := svc.ImportSoundCloud(context.Background(), "profile", "SoundCloud", "Roberta Medeiros", "/tmp")

	require.NoError(t, err)
	assert.Len(t, res.Imported, 2)
	assert.Equal(t, 1, res.Skipped)
	assert.Equal(t, 0, res.Failed)
	// band -> band; solo -> the given solo artist
	assert.Contains(t, sc.fetched, "Platoon/Platoon/E.U.A.")
	assert.Contains(t, sc.fetched, "Roberta Medeiros/Roberta Medeiros/O ere")
}

func TestServiceImportSoundCloudFallsBackToUploader(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	sc := &fakeSoundCloud{tracks: []music.SoundCloudTrack{{URL: "u", Title: "Catedral", Uploader: "Helio Cabral"}}}
	svc := app.NewService(fake, &memStore{})
	svc.EnableSoundCloud(sc)

	_, err := svc.ImportSoundCloud(context.Background(), "p", "", "", "/tmp") // no solo artist

	require.NoError(t, err)
	assert.Contains(t, sc.fetched, "Helio Cabral/Helio Cabral/Catedral", "uploader is used when no solo artist given")
}

func TestServiceImportSoundCloudNeedsAdapter(t *testing.T) {
	t.Parallel()

	svc := app.NewService(&fakePlayer{}, &memStore{})
	_, err := svc.ImportSoundCloud(context.Background(), "p", "", "", "/tmp")
	require.Error(t, err)
}

func TestServicePlayQueryFallsBackToTrackSearch(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{searchResult: []music.Track{{Name: "Gorgon", Artist: "Utsu-P"}}}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "gorgon", 50)

	require.NoError(t, err)
	assert.Equal(t, "track", res.Kind)
	assert.Equal(t, "Utsu-P — Gorgon", res.Label)
	assert.Equal(t, []string{"Playlists", "Albums", "Artists", "Search", "PlaySearch"}, fake.calls)
	assert.Equal(t, 0, fake.playStart)
}

func TestServicePlayQueryNoMatchErrors(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{} // no playlists, albums, or tracks
	svc := app.NewService(fake, &memStore{})

	_, err := svc.PlayQuery(context.Background(), "nope", 50)

	require.Error(t, err)
	assert.NotContains(t, fake.calls, "PlaySearch")
}

func TestServicePlaySearchTrimsAndDelegates(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	require.NoError(t, svc.PlaySearch(context.Background(), "  utsu  ", 50, 3))

	assert.Equal(t, "utsu", fake.searchQuery)
	assert.Equal(t, 50, fake.searchLimit)
	assert.Equal(t, 3, fake.playStart)
}

func TestServicePlaySearchRejectsBadInput(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	require.Error(t, svc.PlaySearch(context.Background(), "   ", 50, 0))
	require.Error(t, svc.PlaySearch(context.Background(), "utsu", 50, -1))
	assert.NotContains(t, fake.calls, "PlaySearch")
}

func TestServiceQueueOps(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{searchResult: []music.Track{{Name: "Gorgon"}, {Name: "Vulgar"}}}
	svc := app.NewService(fake, &memStore{})
	ctx := context.Background()

	tracks, err := svc.Queue(ctx)
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	n, err := svc.QueueAdd(ctx, "  utsu  ", 50)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, "utsu", fake.searchQuery, "query is trimmed")

	require.NoError(t, svc.QueueClear(ctx))

	assert.Equal(t, []string{"Queue", "QueueAdd", "QueueClear"}, fake.calls)
}

func TestServiceQueueAddRejectsEmpty(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	_, err := svc.QueueAdd(context.Background(), "  ", 50)

	require.Error(t, err)
	assert.NotContains(t, fake.calls, "QueueAdd")
}

func TestServicePlaylistsDelegates(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{playlists: []music.Playlist{{Name: "Chill", Count: 42}}}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.Playlists(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "Chill", got[0].Name)
	assert.Equal(t, []string{"Playlists"}, fake.calls)
}

func TestServiceLibraryBrowsersDelegate(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{
		names:  []string{"Daft Punk"},
		albums: []music.Album{{Name: "Discovery", Artist: "Daft Punk"}},
	}
	svc := app.NewService(fake, &memStore{})

	artists, err := svc.Artists(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"Daft Punk"}, artists)

	albums, err := svc.Albums(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []music.Album{{Name: "Discovery", Artist: "Daft Punk"}}, albums)

	assert.Equal(t, []string{"Artists", "Albums"}, fake.calls)
}

func TestServiceSeekAbsolute(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	pos, err := svc.Seek(context.Background(), music.SeekAbsolute, 42)

	require.NoError(t, err)
	assert.Equal(t, 42*time.Second, pos)
	assert.InDelta(t, 42, fake.positionSet, 0.001)
	assert.NotContains(t, fake.calls, "Status", "absolute seek needs no read")
}

func TestServiceSeekRelativeReadsCurrent(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{
		Elapsed: 100 * time.Second,
		Track:   music.Track{Duration: 240 * time.Second},
	}}
	svc := app.NewService(fake, &memStore{})

	pos, err := svc.Seek(context.Background(), music.SeekRelative, -10)

	require.NoError(t, err)
	assert.Equal(t, 90*time.Second, pos)
	assert.Equal(t, []string{"Status", "SetPosition"}, fake.calls)
}

func TestServiceSeekPercent(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{Track: music.Track{Duration: 200 * time.Second}}}
	svc := app.NewService(fake, &memStore{})

	pos, err := svc.Seek(context.Background(), music.SeekPercent, 25)

	require.NoError(t, err)
	assert.Equal(t, 50*time.Second, pos)
}

func TestServiceSeekClampsToTrackBounds(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{
		Elapsed: 230 * time.Second,
		Track:   music.Track{Duration: 240 * time.Second},
	}}
	svc := app.NewService(fake, &memStore{})

	pos, err := svc.Seek(context.Background(), music.SeekRelative, 60) // 230+60 > 240

	require.NoError(t, err)
	assert.Equal(t, 240*time.Second, pos, "clamped to duration")
}

func TestServiceOpenDelegates(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	require.NoError(t, svc.Open(context.Background()))
	assert.Equal(t, []string{"Open"}, fake.calls)
}

func TestServiceTransportDelegates(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})
	ctx := context.Background()

	require.NoError(t, svc.Play(ctx))
	require.NoError(t, svc.Pause(ctx))
	require.NoError(t, svc.Toggle(ctx))
	require.NoError(t, svc.Stop(ctx))
	require.NoError(t, svc.Next(ctx))
	require.NoError(t, svc.Previous(ctx))

	assert.Equal(t,
		[]string{"Play", "Pause", "TogglePlayPause", "Stop", "Next", "Previous"},
		fake.calls,
	)
}

func TestServiceSetVolumeClamps(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.SetVolume(context.Background(), 250)

	require.NoError(t, err)
	assert.Equal(t, 100, got.Int())
	require.NotNil(t, fake.volumeSet)
	assert.Equal(t, 100, fake.volumeSet.Int())
}

func TestServiceAdjustVolumeReadsThenSets(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{Volume: music.NewVolume(95)}}
	svc := app.NewService(fake, &memStore{})

	got, err := svc.AdjustVolume(context.Background(), 10)

	require.NoError(t, err)
	assert.Equal(t, 100, got.Int(), "95 + 10 clamps to 100")
	require.NotNil(t, fake.volumeSet)
	assert.Equal(t, 100, fake.volumeSet.Int())
	assert.Equal(t, []string{"Status", "SetVolume"}, fake.calls)
}

func TestServiceAdjustVolumeSurfacesStatusError(t *testing.T) {
	t.Parallel()

	boom := errors.New("osascript failed")
	fake := &fakePlayer{statusErr: boom}
	svc := app.NewService(fake, &memStore{})

	_, err := svc.AdjustVolume(context.Background(), 10)

	require.ErrorIs(t, err, boom)
	assert.NotContains(t, fake.calls, "SetVolume", "must not set volume if read failed")
}

func TestServiceSetShuffle(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	require.NoError(t, svc.SetShuffle(context.Background(), true))

	require.NotNil(t, fake.shuffleSet)
	assert.True(t, *fake.shuffleSet)
}

func TestServiceToggleShuffleFlipsCurrent(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{Shuffle: true}}
	svc := app.NewService(fake, &memStore{})

	now, err := svc.ToggleShuffle(context.Background())

	require.NoError(t, err)
	assert.False(t, now, "true should flip to false")
	require.NotNil(t, fake.shuffleSet)
	assert.False(t, *fake.shuffleSet)
	assert.Equal(t, []string{"Status", "SetShuffle"}, fake.calls)
}

func TestServiceToggleShuffleSurfacesReadError(t *testing.T) {
	t.Parallel()

	boom := errors.New("read failed")
	fake := &fakePlayer{statusErr: boom}
	svc := app.NewService(fake, &memStore{})

	_, err := svc.ToggleShuffle(context.Background())

	require.ErrorIs(t, err, boom)
	assert.NotContains(t, fake.calls, "SetShuffle")
}

func TestServiceSetRepeat(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	require.NoError(t, svc.SetRepeat(context.Background(), music.RepeatAll))

	require.NotNil(t, fake.repeatSet)
	assert.Equal(t, music.RepeatAll, *fake.repeatSet)
}

func TestServiceMuteSavesLevelAndZeroes(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{Volume: music.NewVolume(80)}}
	store := &memStore{}
	svc := app.NewService(fake, store)

	require.NoError(t, svc.Mute(context.Background()))

	assert.Equal(t, 80, store.level, "prior level remembered")
	assert.True(t, store.ok)
	require.NotNil(t, fake.volumeSet)
	assert.Equal(t, 0, fake.volumeSet.Int())
}

func TestServiceMuteWhenAlreadySilentIsNoop(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{status: music.Status{Volume: music.NewVolume(0)}}
	store := &memStore{}
	svc := app.NewService(fake, store)

	require.NoError(t, svc.Mute(context.Background()))

	assert.False(t, store.ok, "must not overwrite remembered level when already muted")
	assert.NotContains(t, fake.calls, "SetVolume")
}

func TestServiceUnmuteRestoresSavedLevel(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	store := &memStore{level: 80, ok: true}
	svc := app.NewService(fake, store)

	got, err := svc.Unmute(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 80, got.Int())
	require.NotNil(t, fake.volumeSet)
	assert.Equal(t, 80, fake.volumeSet.Int())
}

func TestServiceUnmuteFallsBackToDefault(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{}) // nothing stored

	got, err := svc.Unmute(context.Background())

	require.NoError(t, err)
	assert.Equal(t, app.DefaultUnmuteVolume, got.Int())
}

func TestServiceSourceTracksRoutesBySource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		src       music.Source
		album     string
		wantCalls []string
		wantAlbum string
	}{
		{name: "amp queue", src: music.Source{Kind: music.SourceQueue, Name: "amp queue"}, wantCalls: []string{"Queue"}},
		{name: "unknown", src: music.Source{}, wantCalls: []string{"Queue"}},
		{name: "playlist", src: music.Source{Kind: music.SourcePlaylist, Name: "Chill"}, wantCalls: []string{"CurrentPlaylistTracks"}},
		{name: "library", src: music.Source{Kind: music.SourceLibrary}, album: "Discovery", wantCalls: []string{"AlbumTracks"}, wantAlbum: "Discovery"},
		{name: "streaming", src: music.Source{Kind: music.SourceExternal}, album: "TRON", wantCalls: []string{"AlbumTracks"}, wantAlbum: "TRON"},
		{name: "streaming without album", src: music.Source{Kind: music.SourceExternal}, album: " "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakePlayer{searchResult: []music.Track{{Name: "x"}}}
			svc := app.NewService(fake, &memStore{})

			_, err := svc.SourceTracks(context.Background(), tt.src, tt.album)

			require.NoError(t, err)
			assert.Equal(t, tt.wantCalls, fake.calls)
			assert.Equal(t, tt.wantAlbum, fake.playedName)
		})
	}
}

func TestServiceTakeOver(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{searchResult: []music.Track{{Name: "a"}, {Name: "b"}}}
	svc := app.NewService(fake, &memStore{})

	n, err := svc.TakeOver(context.Background(), music.Source{Kind: music.SourceExternal}, "TRON", 2, 90*time.Second)

	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, []string{"TakeOver"}, fake.calls)
	assert.Equal(t, "TRON", fake.playedName)
	assert.Equal(t, 2, fake.playStart)
	assert.InDelta(t, 90.0, fake.positionSet, 0.001)
}

func TestServiceTakeOverRejectsBadInput(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{}
	svc := app.NewService(fake, &memStore{})

	_, err := svc.TakeOver(context.Background(), music.Source{Kind: music.SourceQueue, Name: "amp queue"}, "", 0, 0)
	require.Error(t, err, "amp's own queue is not taken over")

	_, err = svc.TakeOver(context.Background(), music.Source{Kind: music.SourcePlaylist, Name: "Chill"}, "", -1, 0)
	require.Error(t, err)

	assert.Empty(t, fake.calls)
}

func TestServicePlayArtistPlaysTheArtistNotAMatchingAlbum(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{artistTracks: 12, albums: []music.Album{{Name: "Nirvana", Artist: "Nirvana"}}}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayArtist(context.Background(), "Nirvana")

	require.NoError(t, err)
	assert.Equal(t, "artist", res.Kind)
	assert.Equal(t, "Nirvana", res.Label)
	assert.Equal(t, []string{"PlayArtist"}, fake.calls, "no playlist/album resolution for an explicit artist")
}

func TestServicePlayArtistErrorsWhenNoTracks(t *testing.T) {
	t.Parallel()

	svc := app.NewService(&fakePlayer{}, &memStore{})

	_, err := svc.PlayArtist(context.Background(), "Nobody")

	assert.ErrorContains(t, err, `no tracks by "Nobody"`)
}

func TestServicePlayQueryResolvesAnExactArtistBeforeTextSearch(t *testing.T) {
	t.Parallel()

	fake := &fakePlayer{artistTracks: 3, names: []string{"Queens of the Stone Age"}}
	svc := app.NewService(fake, &memStore{})

	res, err := svc.PlayQuery(context.Background(), "queens of the stone age", 50)

	require.NoError(t, err)
	assert.Equal(t, "artist", res.Kind)
	assert.Equal(t, []string{"Playlists", "Albums", "Artists", "PlayArtist"}, fake.calls)
}
