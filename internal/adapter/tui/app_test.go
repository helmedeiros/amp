package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/helmedeiros/amp/internal/music"
	"github.com/helmedeiros/amp/internal/port"
)

// stubController implements the methods the app uses and records actions.
type stubController struct {
	port.Controller
	queue     []music.Track
	playlists []music.Playlist
	artists   []string
	albums    []music.Album

	searchResult []music.Track

	sourceTracks []music.Track
	sourceAsked  queueView

	takeOverQueued int
	takeOverPos    time.Duration

	sig string

	calls      []string
	playedName string
	playedIdx  int
	playResult port.PlayResult

	catalogEnabled bool
	artistAlbums   []music.CatalogAlbum
	addedIDs       []string
}

func (s *stubController) CatalogEnabled() bool { return s.catalogEnabled }
func (s *stubController) ArtistCatalogAlbums(_ context.Context, _ string) ([]music.CatalogAlbum, error) {
	s.calls = append(s.calls, "ArtistCatalogAlbums")
	return s.artistAlbums, nil
}

func (s *stubController) AddCatalogAlbums(_ context.Context, ids []string) (int, error) {
	s.calls = append(s.calls, "AddCatalogAlbums")
	s.addedIDs = ids
	return len(ids), nil
}

func (s *stubController) Queue(context.Context) ([]music.Track, error) { return s.queue, nil }
func (s *stubController) Playlists(context.Context) ([]music.Playlist, error) {
	return s.playlists, nil
}
func (s *stubController) LibrarySignature(context.Context) (string, error) { return s.sig, nil }
func (s *stubController) Artists(context.Context) ([]string, error)        { return s.artists, nil }
func (s *stubController) Albums(context.Context) ([]music.Album, error)    { return s.albums, nil }

func (s *stubController) PlayQueueAt(_ context.Context, index int) error {
	s.calls = append(s.calls, "PlayQueueAt")
	s.playedIdx = index
	return nil
}

func (s *stubController) PlayQuery(_ context.Context, query string, _ int) (port.PlayResult, error) {
	s.calls = append(s.calls, "PlayQuery")
	s.playedName = query
	return s.playResult, nil
}

func (s *stubController) PlayArtist(_ context.Context, name string) (port.PlayResult, error) {
	s.calls = append(s.calls, "PlayArtist")
	s.playedName = name
	return s.playResult, nil
}

func (s *stubController) SourceTracks(_ context.Context, src music.Source, album string) ([]music.Track, error) {
	s.calls = append(s.calls, "SourceTracks")
	s.sourceAsked = queueView{src: src, album: album}
	return s.sourceTracks, nil
}

func (s *stubController) TakeOver(_ context.Context, src music.Source, album string, start int, pos time.Duration) (int, error) {
	s.calls = append(s.calls, "TakeOver")
	s.sourceAsked = queueView{src: src, album: album}
	s.playedIdx, s.takeOverPos = start, pos
	return s.takeOverQueued, nil
}

func (s *stubController) Next(context.Context) error {
	s.calls = append(s.calls, "Next")
	return nil
}

func (s *stubController) Previous(context.Context) error {
	s.calls = append(s.calls, "Previous")
	return nil
}

func (s *stubController) Toggle(context.Context) error {
	s.calls = append(s.calls, "Toggle")
	return nil
}

func (s *stubController) Search(_ context.Context, query string, _ int) ([]music.Track, error) {
	s.calls = append(s.calls, "Search")
	s.playedName = query
	return s.searchResult, nil
}

func (s *stubController) PlaySearch(_ context.Context, query string, _, index int) error {
	s.calls = append(s.calls, "PlaySearch")
	s.playedName, s.playedIdx = query, index
	return nil
}

func playingStatus() music.Status {
	return music.Status{
		State:   music.Playing,
		Volume:  music.NewVolume(60),
		Elapsed: 117 * time.Second,
		Track:   music.Track{Name: "Gorgon", Artist: "Utsu-P", Album: "Unknown Album", Duration: 255 * time.Second},
	}
}

func newTestApp(ctrl port.Controller) app {
	return newApp(context.Background(), ctrl, nil)
}

func TestFetchTab(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{
		queue:     []music.Track{{Name: "Gorgon", Artist: "Utsu-P"}},
		playlists: []music.Playlist{{Name: "Chill", Count: 42, Artists: []string{"Daft Punk"}}},
		artists:   []string{"Daft Punk"},
		albums:    []music.Album{{Name: "Discovery", Artist: "Daft Punk"}},
	}

	q, _, qc, _ := fetchTab(context.Background(), ctrl, tabQueue, queueView{})
	assert.Equal(t, []string{"Utsu-P — Gorgon"}, q)
	assert.Equal(t, []music.Candidate{{Primary: "Gorgon", Also: []string{"Utsu-P"}, Secondary: []string{""}}}, qc, "queue candidate is title or artist, with the album weaker")

	p, pv, pc, _ := fetchTab(context.Background(), ctrl, tabPlaylists, queueView{})
	assert.Equal(t, []string{"Chill  (42)"}, p)
	assert.Equal(t, []string{"Chill"}, pv, "playlist action value is the name")
	assert.Equal(t, []music.Candidate{{Primary: "Chill", Secondary: []string{"Daft Punk"}}}, pc, "playlist candidate carries its artists as secondary")

	a, av, ac, _ := fetchTab(context.Background(), ctrl, tabArtists, queueView{})
	assert.Equal(t, []string{"Daft Punk"}, a)
	assert.Equal(t, []string{"Daft Punk"}, av)
	assert.Equal(t, []music.Candidate{{Primary: "Daft Punk"}}, ac)

	al, alv, alc, _ := fetchTab(context.Background(), ctrl, tabAlbums, queueView{})
	assert.Equal(t, []string{"Daft Punk — Discovery"}, al, "album line shows artist")
	assert.Equal(t, []string{"Discovery"}, alv, "album play target is the name")
	assert.Equal(t, []music.Candidate{{Primary: "Discovery", Secondary: []string{"Daft Punk"}}}, alc)
}

func TestAppEnterPlaysQueueByIndex(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl)
	next, _ := m.Update(tabItemsMsg{tab: tabQueue, items: []string{"a", "b", "c"}})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}) // cursor 1
	m = next.(app)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	assert.IsType(t, queuePlayedMsg{}, cmd())
	assert.Equal(t, []string{"PlayQueueAt"}, ctrl.calls)
	assert.Equal(t, 1, ctrl.playedIdx)
}

func TestAppPlayJumpsToQueueTab(t *testing.T) {
	t.Parallel()

	// Play a playlist from the Playlists tab...
	ctrl := &stubController{}
	m := newTestApp(ctrl)
	m.active = tabPlaylists
	next, _ := m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"Chill  (42)"}, values: []string{"Chill"}})
	m = next.(app)

	// Enter yields a queuePlayedMsg; handling it moves to the Queue tab.
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	next, reload := m.Update(cmd())
	m = next.(app)

	assert.Equal(t, tabQueue, m.active, "a play jumps to the Queue tab")
	require.NotNil(t, reload, "and refreshes the queue")
	assert.IsType(t, tabItemsMsg{}, reload())
}

func TestAppSlashFiltersTabAndPlaysMappedItem(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl)
	m.active = tabArtists
	next, _ := m.Update(tabItemsMsg{
		tab:    tabArtists,
		items:  []string{"Daft Punk", "Justice", "Daft Hands"},
		values: []string{"Daft Punk", "Justice", "Daft Hands"},
	})
	m = next.(app)

	// / starts a filter on a non-Search tab; typing narrows the list.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	require.True(t, m.filtering)
	for _, r := range "hands" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}
	assert.Equal(t, 1, m.lists[tabArtists].Len(), "only matching rows remain")
	view := m.View()
	assert.Contains(t, view, "Daft Hands")
	assert.NotContains(t, view, "Justice")

	// Enter keeps the filtered view and leaves edit mode.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(app)
	assert.False(t, m.filtering)

	// Playing the highlighted row plays the ORIGINAL item, not the filtered index.
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"PlayArtist"}, ctrl.calls)
	assert.Equal(t, "Daft Hands", ctrl.playedName)
}

func TestAppFilterQueuePlaysMappedIndex(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl) // Queue is the default active tab
	next, _ := m.Update(tabItemsMsg{tab: tabQueue, items: []string{"A song", "B song", "C tune"}})
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	for _, r := range "tune" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // keep filter
	m = next.(app)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // play highlighted
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"PlayQueueAt"}, ctrl.calls)
	assert.Equal(t, 2, ctrl.playedIdx, `"C tune" is index 2 in the full queue`)
}

func TestAppFilterPlaylistByArtist(t *testing.T) {
	t.Parallel()

	// Two playlists whose NAMES don't contain "daft", but one contains a Daft
	// Punk track. Filtering by the artist should surface that playlist.
	ctrl := &stubController{
		playlists: []music.Playlist{
			{Name: "Road Trip", Count: 10, Artists: []string{"Daft Punk", "Justice"}},
			{Name: "Focus", Count: 8, Artists: []string{"Nils Frahm"}},
		},
	}
	m := newTestApp(ctrl)
	m.active = tabPlaylists
	next, _ := m.Update(m.loadTab(tabPlaylists)())
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	for _, r := range "daft" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}

	assert.Equal(t, 1, m.lists[tabPlaylists].Len(), "only the playlist containing the artist remains")
	view := m.View()
	assert.Contains(t, view, "Road Trip")
	assert.NotContains(t, view, "Focus")

	// Enter keeps it; playing plays that playlist by name.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(app)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, "Road Trip", ctrl.playedName)
}

func TestAppFilterAlbumByArtist(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{
		albums: []music.Album{
			{Name: "Discovery", Artist: "Daft Punk"},
			{Name: "Immunity", Artist: "Jon Hopkins"},
		},
	}
	m := newTestApp(ctrl)
	m.active = tabAlbums
	next, _ := m.Update(m.loadTab(tabAlbums)())
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	for _, r := range "hopkins" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}

	assert.Equal(t, 1, m.lists[tabAlbums].Len())
	assert.Contains(t, m.View(), "Jon Hopkins — Immunity")
}

func TestAppEscClearsFilter(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	m.active = tabArtists
	next, _ := m.Update(tabItemsMsg{tab: tabArtists, items: []string{"Daft Punk", "Justice"}, values: []string{"Daft Punk", "Justice"}})
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	for _, r := range "daft" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}
	assert.Equal(t, 1, m.lists[tabArtists].Len())

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}) // esc while typing clears
	m = next.(app)
	assert.False(t, m.filtering)
	assert.Equal(t, "", m.filterQuery)
	assert.Equal(t, 2, m.lists[tabArtists].Len(), "full list restored")
}

func TestAppSwitchTabClearsFilter(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(tabItemsMsg{tab: tabQueue, items: []string{"A song", "B tune"}})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	m = next.(app)
	require.Equal(t, 1, m.lists[tabQueue].Len())
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // keep filter, exit editing
	m = next.(app)

	// Switch away and back: the filter is gone and the full list is shown.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")}) // Playlists
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")}) // back to Queue
	m = next.(app)
	assert.Equal(t, "", m.filterQuery)
	assert.Equal(t, 2, m.lists[tabQueue].Len(), "full queue restored after switching tabs")
}

func TestAppEnterOnArtistPlaysTheArtistExplicitly(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl)
	m.active = tabArtists
	next, _ := m.Update(tabItemsMsg{tab: tabArtists, items: []string{"Daft Punk"}, values: []string{"Daft Punk"}})
	m = next.(app)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"PlayArtist"}, ctrl.calls, "an Artists-tab play must not be re-resolved as playlist/album/search")
	assert.Equal(t, "Daft Punk", ctrl.playedName)
}

func TestAppSearchTabDoesNotTrapNavigation(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("5")}) // to Search
	m = next.(app)

	assert.Equal(t, tabSearch, m.active)
	assert.False(t, m.searchEditing, "switching to Search must not trap number keys")

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")}) // back to Queue
	assert.Equal(t, tabQueue, next.(app).active)
}

func TestAppSlashStartsSearchEdit(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("5")})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)

	assert.True(t, m.searchEditing, "/ enters edit mode")
	assert.Contains(t, m.hint(), "esc cancel")

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}) // esc leaves edit mode
	assert.False(t, next.(app).searchEditing)
}

func TestAppSearchTypeAndSubmit(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{searchResult: []music.Track{{Name: "Gorgon", Artist: "Utsu-P"}}}
	m := newTestApp(ctrl)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("5")}) // Search tab
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")}) // start typing
	m = next.(app)
	require.True(t, m.searchEditing)

	// type "utsu"
	for _, r := range "utsu" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}
	assert.Equal(t, "utsu", m.searchQuery)

	// submit
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(app)
	assert.False(t, m.searchEditing, "enter leaves edit mode")
	require.NotNil(t, cmd)

	// the search command populates the results
	res := cmd().(searchResultsMsg)
	assert.Equal(t, []string{"Utsu-P — Gorgon"}, res.items)
	assert.Equal(t, "utsu", ctrl.playedName)

	next, _ = m.Update(res)
	m = next.(app)
	assert.Contains(t, m.View(), "Utsu-P — Gorgon")
}

func TestAppSearchResultEnterPlaysByIndex(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl)
	m.active = tabSearch
	m.searchQuery = "utsu"
	next, _ := m.Update(searchResultsMsg{items: []string{"a", "b", "c"}})
	m = next.(app)
	// not editing anymore; move and play
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(app)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"PlaySearch"}, ctrl.calls)
	assert.Equal(t, "utsu", ctrl.playedName)
	assert.Equal(t, 1, ctrl.playedIdx)
}

func TestAppSpaceToggles(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	_, cmd := newTestApp(ctrl).Update(tea.KeyMsg{Type: tea.KeySpace})
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"Toggle"}, ctrl.calls)
}

func TestAppHeaderShowsAppleMusicConnection(t *testing.T) {
	t.Parallel()

	on := newTestApp(&stubController{catalogEnabled: true})
	next, _ := on.Update(statusMsg(playingStatus()))
	assert.Contains(t, next.(app).View(), "Apple Music ✓")

	off := newTestApp(&stubController{})
	next, _ = off.Update(statusMsg(playingStatus()))
	assert.Contains(t, next.(app).View(), "Apple Music off")
}

func TestAppHeaderUpdatesFromStatus(t *testing.T) {
	t.Parallel()

	next, _ := newTestApp(&stubController{}).Update(statusMsg(playingStatus()))
	view := next.(app).View()

	assert.Contains(t, view, "PLAYING")
	assert.Contains(t, view, "Utsu-P — Gorgon")
	assert.Contains(t, view, "01:57")
	assert.Contains(t, view, "vol 60%")
}

// drainBatch runs a (possibly batched) command and returns the messages its
// sub-commands produce, so tests can inspect an async result inside a tea.Batch.
func drainBatch(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			if c != nil {
				out = append(out, c())
			}
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestAppArtistAddAlbumsPickerFlow(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{
		artists:        []string{"The Kooks"},
		catalogEnabled: true,
		artistAlbums: []music.CatalogAlbum{
			{ID: "listen", Name: "Listen", TrackCount: 11},
			{ID: "junk", Name: "Junk of the Heart", TrackCount: 12},
		},
	}
	m := newTestApp(ctrl)
	m.active = tabArtists
	next, _ := m.Update(m.loadTab(tabArtists)())
	m = next.(app)

	// 'a' starts the fetch (loading bar) and asks the controller for albums.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = next.(app)
	require.NotNil(t, cmd)
	assert.True(t, m.working)
	msgs := drainBatch(cmd)
	var albums artistAlbumsMsg
	for _, msg := range msgs {
		if a, ok := msg.(artistAlbumsMsg); ok {
			albums = a
		}
	}
	require.Equal(t, "The Kooks", albums.artist)
	assert.Contains(t, ctrl.calls, "ArtistCatalogAlbums")

	// Delivering the albums opens the picker with everything preselected.
	next, _ = m.Update(albums)
	m = next.(app)
	require.True(t, m.picking)
	view := m.View()
	assert.Contains(t, view, "Add The Kooks albums from Apple Music")
	assert.Contains(t, view, "Listen")
	assert.Contains(t, view, "[x]")

	// Untick the first album (cursor starts at 0), then confirm.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = next.(app)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(app)
	assert.False(t, m.picking)
	assert.True(t, m.working)
	require.NotNil(t, cmd)
	drainBatch(cmd) // runs the add
	assert.Equal(t, []string{"junk"}, ctrl.addedIDs, "only the still-checked album is added")

	// The added-result message shows a self-clearing confirmation.
	next, _ = m.Update(albumsAddedMsg{n: 1})
	m = next.(app)
	assert.False(t, m.working)
	assert.Contains(t, m.View(), "added 1 album")
}

func TestAppAlbumsTabAddAlbumsUsesRowArtist(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{
		albums:         []music.Album{{Name: "Konk", Artist: "The Kooks"}},
		catalogEnabled: true,
		artistAlbums:   []music.CatalogAlbum{{ID: "listen", Name: "Listen", TrackCount: 11}},
	}
	m := newTestApp(ctrl)
	m.active = tabAlbums
	next, _ := m.Update(m.loadTab(tabAlbums)())
	m = next.(app)

	// The footer advertises the action on the Albums tab.
	assert.Contains(t, m.View(), "a add albums")

	// 'a' derives the artist from the highlighted "The Kooks — Konk" row.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = next.(app)
	require.NotNil(t, cmd)
	assert.True(t, m.working)
	var got artistAlbumsMsg
	for _, msg := range drainBatch(cmd) {
		if a, ok := msg.(artistAlbumsMsg); ok {
			got = a
		}
	}
	assert.Equal(t, "The Kooks", got.artist)
	assert.Contains(t, ctrl.calls, "ArtistCatalogAlbums")
}

func TestAppArtistAddAlbumsNeedsCatalog(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{artists: []string{"The Kooks"}, catalogEnabled: false}
	m := newTestApp(ctrl)
	m.active = tabArtists
	next, _ := m.Update(m.loadTab(tabArtists)())
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = next.(app)
	assert.False(t, m.picking)
	assert.False(t, m.working)
	assert.Contains(t, m.View(), "amp auth apple-music")
}

func TestAlbumFeedback(t *testing.T) {
	t.Parallel()

	// Complete album -> success flash, no warning.
	n, f := albumFeedback(port.PlayResult{Kind: "album", Label: "In Utero", Album: music.AlbumCoverage{Queued: 12, Total: 12}})
	assert.Empty(t, n)
	assert.Contains(t, f, "✓ In Utero — all 12 tracks")

	// Still partial after a catalog fill -> "still syncing", no flash.
	n, f = albumFeedback(port.PlayResult{Kind: "album", Label: "X", Album: music.AlbumCoverage{Queued: 2, Total: 11}, AlbumFilled: true})
	assert.Contains(t, n, "still syncing")
	assert.Empty(t, f)

	// Partial with no catalog configured -> points at amp auth.
	n, f = albumFeedback(port.PlayResult{Kind: "album", Label: "X", Album: music.AlbumCoverage{Queued: 2, Total: 11}})
	assert.Contains(t, n, "amp auth apple-music")
	assert.Empty(t, f)

	// Unknown total (or non-album) -> nothing.
	n, f = albumFeedback(port.PlayResult{Kind: "album", Album: music.AlbumCoverage{Queued: 2, Total: 0}})
	assert.Empty(t, n)
	assert.Empty(t, f)
}

func TestAppAlbumPlayShowsLoadingBarThenFlash(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{albums: []music.Album{{Name: "In Utero", Artist: "Nirvana"}}}
	m := newTestApp(ctrl)
	m.active = tabAlbums
	next, _ := m.Update(m.loadTab(tabAlbums)())
	m = next.(app)

	// Enter starts the loading bar (an animated block track) while the fill runs.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(app)
	require.NotNil(t, cmd)
	assert.True(t, m.working)
	assert.Contains(t, m.View(), "completing album via Apple Music")
	assert.Contains(t, m.View(), "▓")

	// When the play resolves complete, the bar gives way to a success flash.
	next, _ = m.Update(queuePlayedMsg{flash: "✓ In Utero — all 12 tracks in your library"})
	m = next.(app)
	assert.False(t, m.working)
	assert.Contains(t, m.View(), "all 12 tracks")

	// The flash clears itself.
	next, _ = m.Update(flashClearMsg{})
	m = next.(app)
	assert.NotContains(t, m.View(), "all 12 tracks")
}

func TestAppAlbumPartialWarningRendersAndClearsOnTabSwitch(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(queuePlayedMsg{notice: "only 1 of 13 tracks of \"X\" are in your library"})
	m = next.(app)
	assert.Contains(t, m.View(), "only 1 of 13 tracks")

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	m = next.(app)
	assert.NotContains(t, m.View(), "only 1 of 13 tracks")
}

func TestAppQueueMarksAndFollowsPlayingTrack(t *testing.T) {
	t.Parallel()

	first := music.Track{Name: "Jacqueline", Artist: "Franz Ferdinand", Album: "Franz Ferdinand"}
	second := music.Track{Name: "Take Me Out", Artist: "Franz Ferdinand", Album: "Franz Ferdinand"}
	ctrl := &stubController{queue: []music.Track{first, second}}

	m := newTestApp(ctrl) // Queue is the default active tab
	next, _ := m.Update(m.loadTab(tabQueue)())
	m = next.(app)

	// First track plays: it is marked and the cursor sits on it.
	playing := music.Status{State: music.Playing, Track: first}
	next, _ = m.Update(statusMsg(playing))
	m = next.(app)
	assert.Equal(t, 0, m.lists[tabQueue].Cursor())
	assert.Equal(t, 0, m.lists[tabQueue].marker)

	// Auto-advance to the second track moves the marker and the cursor with it,
	// even though the user never touched j/k.
	next, _ = m.Update(statusMsg(music.Status{State: music.Playing, Track: second}))
	m = next.(app)
	assert.Equal(t, 1, m.lists[tabQueue].Cursor(), "cursor follows the playing track")
	assert.Equal(t, 1, m.lists[tabQueue].marker)
	assert.Contains(t, m.View(), "♪ ")
}

func TestAppShowsTabItems(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(tabItemsMsg{tab: tabQueue, items: []string{"Utsu-P — Gorgon", "Utsu-P — Vulgar"}})
	view := next.(app).View()

	assert.Contains(t, view, "1 Queue")
	assert.Contains(t, view, "Utsu-P — Gorgon")
	assert.Contains(t, view, "Utsu-P — Vulgar")
}

func TestAppSwitchesTabsAndLoads(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = next.(app)

	assert.Equal(t, tabPlaylists, m.active)
	require.NotNil(t, cmd, "switching to an unloaded tab should load it")
	assert.IsType(t, tabItemsMsg{}, cmd(), "load command yields tab items")
}

func TestAppSwitchToLoadedTabRefetchesAndKeepsCachedItems(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{playlists: []music.Playlist{{Name: "Old"}, {Name: "New"}}}
	m := newTestApp(ctrl)
	next, _ := m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"Old"}, values: []string{"Old"}})
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	m = next.(app)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = next.(app)

	require.NotNil(t, cmd, "switching to an already-loaded tab should still refetch it")
	assert.Equal(t, 1, m.lists[tabPlaylists].Len(), "cached items stay visible while the refetch runs")

	next, _ = m.Update(cmd())
	m = next.(app)
	assert.Equal(t, 2, m.lists[tabPlaylists].Len(), "the refetched list replaces the cached one")
}

func TestAppReloadKeepsSelectedRowWhenItemsShift(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	m.active = tabPlaylists
	next, _ := m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"A", "B", "C"}, values: []string{"A", "B", "C"}})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}) // on B
	m = next.(app)

	next, _ = m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"Z", "A", "B", "C"}, values: []string{"Z", "A", "B", "C"}})
	m = next.(app)

	assert.Equal(t, 2, m.lists[tabPlaylists].Cursor(), "cursor follows B to its new row")
}

func TestAppReloadKeepsSelectedRowUnderFilter(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	m.active = tabPlaylists
	next, _ := m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"x1", "x2", "x3"}, values: []string{"x1", "x2", "x3"}})
	m = next.(app)
	for _, r := range []string{"/", "x"} {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r)})
		m = next.(app)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // keep filter
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}) // on x2
	m = next.(app)

	next, _ = m.Update(tabItemsMsg{tab: tabPlaylists, items: []string{"x0", "x1", "x2", "x3"}, values: []string{"x0", "x1", "x2", "x3"}})
	m = next.(app)

	assert.Equal(t, "x", m.filterQuery, "filter survives the reload")
	assert.Equal(t, 2, m.lists[tabPlaylists].Cursor(), "cursor stays on x2")
	assert.Equal(t, []int{0, 1, 2, 3}, m.viewMap)
}

func TestAppRefreshTickChecksLibrarySignature(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{sig: "a"}
	m := newTestApp(ctrl)
	m.active = tabPlaylists

	_, cmd := m.Update(refreshTickMsg{})
	require.NotNil(t, cmd)
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok, "a signature check and the next tick are scheduled together")
	require.Len(t, batch, 2)
	got, ok := batch[0]().(librarySigMsg)
	require.True(t, ok, "the first command reads the signature, not the whole list")
	assert.Equal(t, "a", got.sig)
}

func TestAppReloadsOnlyWhenSignatureChanges(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{playlists: []music.Playlist{{Name: "New", Count: 3}}})
	m.active = tabPlaylists

	// First signature is the baseline: no reload.
	next, cmd := m.Update(librarySigMsg{sig: "a"})
	m = next.(app)
	assert.Nil(t, cmd)

	// Same signature: still nothing.
	next, cmd = m.Update(librarySigMsg{sig: "a"})
	m = next.(app)
	assert.Nil(t, cmd)

	// A read error keeps the baseline and does not reload.
	next, cmd = m.Update(librarySigMsg{err: errors.New("osascript failed")})
	m = next.(app)
	assert.Nil(t, cmd)
	assert.Equal(t, "a", m.sig)

	// A different signature reloads the visible tab.
	next, cmd = m.Update(librarySigMsg{sig: "b"})
	m = next.(app)
	require.NotNil(t, cmd)
	got, ok := cmd().(tabItemsMsg)
	require.True(t, ok)
	assert.Equal(t, tabPlaylists, got.tab)
	assert.Equal(t, []string{"New  (3)"}, got.items)
	assert.Equal(t, "b", m.sig)
}

func TestAppSignatureChangeSkippedWhileBusy(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	m.active, m.filtering = tabPlaylists, true
	m.sig, m.hasSig = "a", true

	next, cmd := m.Update(librarySigMsg{sig: "b"})

	assert.Nil(t, cmd, "no background reload while the user is filtering")
	assert.Equal(t, "a", next.(app).sig, "the change stays pending until a reload is allowed")
}

func TestAppCanAutoRefresh(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		setup func(*app)
		want  bool
	}{
		"playlists": {func(m *app) { m.active = tabPlaylists }, true},
		"artists":   {func(m *app) { m.active = tabArtists }, true},
		"albums":    {func(m *app) { m.active = tabAlbums }, true},
		"queue":     {func(m *app) { m.active = tabQueue }, false},
		"search":    {func(m *app) { m.active = tabSearch }, false},
		"filtering": {func(m *app) { m.active, m.filtering = tabPlaylists, true }, false},
		"picking":   {func(m *app) { m.active, m.picking = tabAlbums, true }, false},
		"working":   {func(m *app) { m.active, m.working = tabAlbums, true }, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newTestApp(&stubController{})
			tc.setup(&m)
			assert.Equal(t, tc.want, m.canAutoRefresh())
		})
	}
}

func TestAppListNavigation(t *testing.T) {
	t.Parallel()

	m := newTestApp(&stubController{})
	next, _ := m.Update(tabItemsMsg{tab: tabQueue, items: []string{"a", "b", "c"}})
	m = next.(app)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(app)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(app)

	assert.Equal(t, 2, m.lists[tabQueue].Cursor())
}

func TestAppQuits(t *testing.T) {
	t.Parallel()

	next, cmd := newTestApp(&stubController{}).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	assert.True(t, next.(app).quitting)
	assert.NotNil(t, cmd)
}

func typeFilter(t *testing.T, m app, q string) app {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m = next.(app)
	for _, r := range q {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(app)
	}
	return m
}

func TestAppFilterShowsBestMatchFirstAndPlaysIt(t *testing.T) {
	t.Parallel()

	ctrl := &stubController{}
	m := newTestApp(ctrl)
	m.active = tabPlaylists
	next, _ := m.Update(tabItemsMsg{
		tab:    tabPlaylists,
		items:  []string{"Favourite Songs  (1653)", "Hits Globais  (414)", "This Is Nirvana  (40)"},
		values: []string{"Favourite Songs", "Hits Globais", "This Is Nirvana"},
		cands: []music.Candidate{
			{Primary: "Favourite Songs", Secondary: []string{"Nirvana"}},
			{Primary: "Hits Globais", Secondary: []string{"Nirvana"}},
			{Primary: "This Is Nirvana", Secondary: []string{"Nirvana"}},
		},
	})
	m = next.(app)

	m = typeFilter(t, m, "nirvana")

	require.Equal(t, 3, m.lists[tabPlaylists].Len())
	view := m.View()
	assert.Less(t, strings.Index(view, "This Is Nirvana"), strings.Index(view, "Hits Globais"), "name match is listed first")

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // keep filter
	m = next.(app)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // play highlighted
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, "This Is Nirvana", ctrl.playedName, "the best match is the highlighted, played row")
}

func filteredOrder(t *testing.T, tab tabID, items []string, cands []music.Candidate, q string) []string {
	t.Helper()
	m := newTestApp(&stubController{})
	m.active = tab
	next, _ := m.Update(tabItemsMsg{tab: tab, items: items, values: items, cands: cands})
	m = next.(app)
	m = typeFilter(t, m, q)
	return m.lists[tab].items
}

func TestAppArtistsFilterRanksPrefixBeforeMidNameWord(t *testing.T) {
	t.Parallel()

	names := []string{"The Three Queens", "Queens of the Stone Age"}
	got := filteredOrder(t, tabArtists, names, artistCandidates(names), "queens")

	assert.Equal(t, []string{"Queens of the Stone Age", "The Three Queens"}, got)
}

func TestAppAlbumsFilterRanksNamedAlbumBeforeArtistAlbums(t *testing.T) {
	t.Parallel()

	albums := []music.Album{
		{Name: "In Utero", Artist: "Nirvana"},
		{Name: "Nirvana", Artist: "Nirvana"},
		{Name: "Nevermind", Artist: "Nirvana"},
	}
	got := filteredOrder(t, tabAlbums, albumLines(albums), albumCandidates(albums), "nirvana")

	assert.Equal(t, "Nirvana — Nirvana", got[0], "album named after the query comes first")
	assert.Len(t, got, 3, "the artist's other albums still match")
}

func TestAppQueueFilterRanksArtistMatchBeforeAlbumOnlyMatch(t *testing.T) {
	t.Parallel()

	tracks := []music.Track{
		{Name: "Smells Like Teen Spirit", Artist: "Tribute Band", Album: "Nirvana Tribute"},
		{Name: "Come as You Are", Artist: "Nirvana", Album: "Nevermind"},
	}
	got := filteredOrder(t, tabQueue, trackLines(tracks), trackCandidates(tracks), "nirvana")

	assert.Equal(t, "Nirvana — Come as You Are (Nevermind)", got[0], "artist match outranks an album-only match")
}

// Every filtered tab must put the row the user most plausibly means first, for
// the same query typed on any of them.
func TestAppEveryTabListsTheBestMatchFirst(t *testing.T) {
	t.Parallel()

	playlists := []music.Playlist{
		{Name: "Favourite Songs", Artists: []string{"Nirvana"}},
		{Name: "This Is Nirvana", Artists: []string{"Nirvana"}},
	}
	artists := []string{"Nirvana Tribute", "Nirvana"}
	albums := []music.Album{{Name: "In Utero", Artist: "Nirvana"}, {Name: "Nirvana", Artist: "Nirvana"}}
	tracks := []music.Track{
		{Name: "Smells Like Teen Spirit", Artist: "Tribute Band", Album: "Nirvana Tribute"},
		{Name: "Come as You Are", Artist: "Nirvana", Album: "Nevermind"},
	}

	cases := []struct {
		name  string
		tab   tabID
		items []string
		cands []music.Candidate
		first string
	}{
		{"playlists", tabPlaylists, playlistLines(playlists), playlistCandidates(playlists), "This Is Nirvana  (0)"},
		{"artists", tabArtists, artists, artistCandidates(artists), "Nirvana"},
		{"albums", tabAlbums, albumLines(albums), albumCandidates(albums), "Nirvana — Nirvana"},
		{"queue", tabQueue, trackLines(tracks), trackCandidates(tracks), "Nirvana — Come as You Are (Nevermind)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := filteredOrder(t, c.tab, c.items, c.cands, "nirvana")
			require.NotEmpty(t, got)
			assert.Equal(t, c.first, got[0])
		})
	}
}
