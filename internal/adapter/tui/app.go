package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/helmedeiros/amp/internal/music"
	"github.com/helmedeiros/amp/internal/port"
)

// tabID identifies a content tab.
type tabID int

const (
	tabQueue tabID = iota
	tabPlaylists
	tabArtists
	tabAlbums
	tabSearch
)

var tabNames = []string{"Queue", "Playlists", "Artists", "Albums", "Search"}

const searchLimit = 50

type (
	statusMsg       music.Status
	streamClosedMsg struct{}
	tabItemsMsg     struct {
		tab    tabID
		items  []string
		values []string
		keys   []string // queue identity keys (artist+album+title), see trackKey
		cands  []music.Candidate
		tracks []music.Track
		view   queueView
		err    error
	}
	actionDoneMsg  struct{}
	queuePlayedMsg struct {
		notice string // persistent one-line warning (e.g. album still partial)
		flash  string // transient success line (e.g. album completed)
	}
	actionErrMsg     struct{ err error }
	searchResultsMsg struct {
		items []string
		err   error
	}
	// workTickMsg animates the loading bar while a play/fill is in flight.
	workTickMsg struct{}
	// refreshTickMsg fires periodically to check whether the library changed.
	refreshTickMsg struct{}
	// librarySigMsg carries the library signature read by a check.
	librarySigMsg struct {
		sig string
		err error
	}
	takeOverMsg struct {
		queued int
		view   queueView
		err    error
	}
	// flashClearMsg clears the transient success line after a short delay.
	flashClearMsg struct{}
	themeSaveMsg  struct{ err error }
	// artistAlbumsMsg carries an artist's catalog albums for the add picker.
	artistAlbumsMsg struct {
		artist string
		albums []music.CatalogAlbum
		err    error
	}
	// albumsAddedMsg reports the result of adding picked albums.
	albumsAddedMsg struct {
		n   int
		err error
	}
)

// workTick schedules the next animation frame of the loading bar.
func workTick() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(time.Time) tea.Msg { return workTickMsg{} })
}

// refreshInterval is how often the library signature is checked. The check is
// cheap (and served by the daemon when it runs); the visible tab is reloaded only
// when the signature changed, so changes made outside the TUI (a new playlist, an
// added album) appear on their own without a full reload every tick.
const refreshInterval = 5 * time.Second

// checkLibrary reads the library signature off the UI goroutine.
func checkLibrary(ctx context.Context, ctrl port.Controller) tea.Cmd {
	return func() tea.Msg {
		sig, err := ctrl.LibrarySignature(ctx)
		return librarySigMsg{sig: sig, err: err}
	}
}

func refreshTick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return refreshTickMsg{} })
}

// flashDuration is how long the "album complete" confirmation stays up.
const flashDuration = 4 * time.Second

func clearFlashAfter() tea.Cmd {
	return tea.Tick(flashDuration, func(time.Time) tea.Msg { return flashClearMsg{} })
}

// app is the root TUI model: a live header plus tabbed list views.
type app struct {
	ctx    context.Context
	ctrl   port.Controller
	stream <-chan music.Status

	status    music.Status
	hasStatus bool

	active tabID
	lists  []list
	items  [][]string          // per-tab full display lines (source for filtering)
	values [][]string          // per-tab action targets (playlist/album/artist names)
	keys   [][]string          // Queue-only identity keys used to find the playing track
	cands  [][]music.Candidate // per-tab, per-row match candidates the filter ranks
	loaded []bool

	// sig is the last library signature seen; a different one means the library
	// changed outside the TUI.
	sig    string
	hasSig bool

	// filtering narrows the active tab's list locally as the user types.
	// viewMap maps each visible row back to its index in the full items slice
	// (nil = identity) so a play on a filtered row still hits the right track.
	filtering   bool
	filterQuery string
	viewMap     []int

	searchQuery   string
	searchEditing bool

	// notice is a one-line warning shown below the list (e.g. that only part of an
	// album was in the library). Cleared on the next tab switch.
	notice string
	// flash is a transient success line (e.g. an album was completed); it clears
	// itself after flashDuration.
	flash string
	// working marks that a play/fill is in flight, driving an animated bar.
	working   bool
	workFrame int
	workLabel string

	// picking is the "add albums from Apple Music" overlay for one artist.
	picking     bool
	pickArtist  string
	pickAlbums  []music.CatalogAlbum
	pickChecked []bool
	pickCursor  int

	// playingKey is the filter key of the track the status stream last reported
	// as playing. It lets the Queue follow the track: when the key changes the
	// cursor jumps to the matching row.
	playingKey string

	queue queueView

	width, height int
	quitting      bool

	// catalogOn reflects whether Apple Music is connected, shown in the header.
	catalogOn bool

	queueTracks []music.Track

	theme     theme
	themes    []theme
	themeIdx  int
	saveTheme func(string) error
	loads     *tabLoads
}

func newApp(ctx context.Context, ctrl port.Controller, stream <-chan music.Status) app {
	lists := make([]list, len(tabNames))
	for i := range lists {
		lists[i] = newList()
	}
	return app{
		ctx: ctx, ctrl: ctrl, stream: stream,
		lists:     lists,
		items:     make([][]string, len(tabNames)),
		values:    make([][]string, len(tabNames)),
		keys:      make([][]string, len(tabNames)),
		cands:     make([][]music.Candidate, len(tabNames)),
		loaded:    make([]bool, len(tabNames)),
		catalogOn: ctrl.CatalogEnabled(),
		width:     80, height: 24,
		theme: flatTheme(lipgloss.DefaultRenderer()),
		loads: newTabLoads(len(tabNames)),
	}
}

func (m app) Init() tea.Cmd {
	return tea.Batch(waitForStatus(m.stream), m.loadTab(m.active), checkLibrary(m.ctx, m.ctrl), refreshTick())
}

func waitForStatus(stream <-chan music.Status) tea.Cmd {
	return func() tea.Msg {
		s, ok := <-stream
		if !ok {
			return streamClosedMsg{}
		}
		return statusMsg(s)
	}
}

func (m app) loadTab(tab tabID) tea.Cmd {
	ctx, ctrl, view := m.loads.begin(m.ctx, tab), m.ctrl, m.queue
	return func() tea.Msg {
		if tab == tabQueue {
			ts, err := queueTracks(ctx, ctrl, view)
			return tabItemsMsg{tab: tab, items: trackLines(ts), keys: trackKeys(ts), cands: trackCandidates(ts), tracks: ts, view: view, err: err}
		}
		items, values, cands, err := fetchTab(ctx, ctrl, tab, view)
		return tabItemsMsg{tab: tab, items: items, values: values, cands: cands, view: view, err: err}
	}
}

// fetchTab returns the display lines, the per-row action targets (playlist/
// album/artist names; nil for the Queue, which acts by index), and the per-row
// match candidates. A candidate is what `/` ranks against: the name the user
// types plus weaker secondary fields — e.g. a playlist's artists — so filtering
// by an artist still finds playlists that merely contain them, below the ones
// named after it.
func queueTracks(ctx context.Context, ctrl port.Controller, view queueView) ([]music.Track, error) {
	if view.following() {
		return ctrl.SourceTracks(ctx, view.src, view.album)
	}
	return ctrl.Queue(ctx)
}

func fetchTab(ctx context.Context, ctrl port.Controller, tab tabID, view queueView) (items, values []string, cands []music.Candidate, err error) {
	switch tab {
	case tabQueue:
		ts, err := queueTracks(ctx, ctrl, view)
		return trackLines(ts), nil, trackCandidates(ts), err
	case tabPlaylists:
		ps, err := ctrl.Playlists(ctx)
		return playlistLines(ps), playlistNames(ps), playlistCandidates(ps), err
	case tabArtists:
		names, err := ctrl.Artists(ctx)
		return names, names, artistCandidates(names), err
	case tabAlbums:
		al, err := ctrl.Albums(ctx)
		return albumLines(al), albumNames(al), albumCandidates(al), err
	default:
		return nil, nil, nil, nil
	}
}

func (m app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if a, ok := next.(app); ok {
		a.resizeLists()
		return a, cmd
	}
	return next, cmd
}

func (m app) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case statusMsg:
		m.status, m.hasStatus = music.Status(msg), true
		cmd := m.followSource()
		m.syncQueue(false)
		return m, tea.Batch(waitForStatus(m.stream), cmd)

	case streamClosedMsg:
		return m, nil // header stops updating; the TUI stays usable

	case tabItemsMsg:
		if msg.tab == tabQueue && msg.view != m.queue {
			return m, nil
		}
		if msg.err == nil {
			prev, hadPrev := m.lists[msg.tab].Selected()
			m.items[msg.tab] = msg.items
			m.values[msg.tab] = msg.values
			m.keys[msg.tab] = msg.keys
			m.cands[msg.tab] = msg.cands
			m.loaded[msg.tab] = true
			if msg.tab == tabQueue {
				m.queueTracks = msg.tracks
			}
			m.refreshView(msg.tab)
			if hadPrev && msg.tab != tabQueue {
				m.reselect(msg.tab, prev)
			}
			if msg.tab == tabQueue {
				m.syncQueue(true)
			}
		} else if !errors.Is(msg.err, context.Canceled) {
			m.notice = "could not load " + tabNames[msg.tab] + ": " + msg.err.Error()
		}
		return m, nil

	case searchResultsMsg:
		if msg.err == nil {
			m.items[tabSearch] = msg.items
			m.lists[tabSearch].SetItems(msg.items)
		}
		return m, nil

	case queuePlayedMsg:
		// A play set the queue to the chosen context; show it.
		m.working = false
		m.active = tabQueue
		m.queue = queueView{}
		m.clearFilter()
		m.notice = msg.notice
		m.flash = msg.flash
		m.loaded[tabQueue] = false
		cmds := []tea.Cmd{m.loadTab(tabQueue)}
		if m.flash != "" {
			cmds = append(cmds, clearFlashAfter())
		}
		return m, tea.Batch(cmds...)

	case workTickMsg:
		if !m.working {
			return m, nil // stop animating once the play resolves
		}
		m.workFrame++
		return m, workTick()

	case refreshTickMsg:
		if !m.canAutoRefresh() {
			return m, refreshTick()
		}
		return m, tea.Batch(checkLibrary(m.ctx, m.ctrl), refreshTick())

	case librarySigMsg:
		if msg.err != nil {
			return m, nil // keep the last known signature; try again next tick
		}
		changed := m.hasSig && msg.sig != m.sig
		if changed && !m.canAutoRefresh() {
			return m, nil // keep the old signature so the change is picked up later
		}
		m.sig, m.hasSig = msg.sig, true
		if changed {
			return m, m.loadTab(m.active)
		}
		return m, nil

	case takeOverMsg:
		m.working = false
		switch {
		case msg.err != nil:
			m.notice = "take over failed: " + msg.err.Error()
			return m, nil
		case msg.queued == 0:
			m.notice = "nothing to take over: these tracks could not be copied into amp's queue"
			return m, nil
		}
		flash := fmt.Sprintf("✓ took over %d track(s) into amp's queue", msg.queued)
		if msg.view.src.Kind != music.SourcePlaylist {
			flash += " (this album's tracks in your library)"
		}
		return m.Update(queuePlayedMsg{flash: flash})

	case flashClearMsg:
		m.flash = ""
		return m, nil

	case themeSaveMsg:
		if msg.err != nil {
			m.flash = ""
			m.notice = "theme not saved: " + msg.err.Error()
		}
		return m, nil

	case artistAlbumsMsg:
		m.working = false
		if msg.err != nil {
			m.notice = "Apple Music: " + msg.err.Error()
			return m, nil
		}
		if len(msg.albums) == 0 {
			m.flash = "✓ " + msg.artist + " — all albums already in your library"
			return m, clearFlashAfter()
		}
		m.picking = true
		m.pickArtist = msg.artist
		m.pickAlbums = msg.albums
		m.pickChecked = make([]bool, len(msg.albums))
		for i := range m.pickChecked {
			m.pickChecked[i] = true // preselect every missing album; user unticks
		}
		m.pickCursor = 0
		return m, nil

	case albumsAddedMsg:
		m.working = false
		if msg.err != nil {
			m.notice = "Apple Music: " + msg.err.Error()
			return m, nil
		}
		m.flash = fmt.Sprintf("✓ added %d album(s) from Apple Music — syncing; press r to reload shortly", msg.n)
		return m, clearFlashAfter()

	case actionDoneMsg:
		return m, nil

	case actionErrMsg:
		m.working = false
		return m, nil

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m app) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.picking {
		return m.handlePickInput(msg)
	}
	if m.active == tabSearch && m.searchEditing {
		return m.handleSearchInput(msg)
	}
	if m.filtering {
		return m.handleFilterInput(msg)
	}

	n := tabID(len(tabNames))
	switch msg.String() {
	case "q", "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "tab", "l", "right":
		return m.switchTab((m.active + 1) % n)
	case "shift+tab", "h", "left":
		return m.switchTab((m.active - 1 + n) % n)
	case "1", "2", "3", "4", "5":
		return m.switchTab(tabID(msg.String()[0] - '1'))
	case "/":
		if m.active == tabSearch {
			m.searchEditing = true
		} else {
			m.filtering = true
			m.filterQuery = ""
			m.applyView()
		}
	case "esc":
		if m.active != tabSearch && m.filterQuery != "" {
			m.clearFilter()
		}
	case "j", "down":
		m.lists[m.active].MoveDown()
	case "k", "up":
		m.lists[m.active].MoveUp()
	case "enter":
		if m.active == tabQueue && m.queue.following() {
			l := &m.lists[tabQueue]
			if l.Len() == 0 {
				return m, nil
			}
			return m.takeOver(m.orig(l.Cursor()), 0)
		}
		cmd := m.playSelection()
		if cmd != nil && m.active == tabAlbums {
			// Album plays may pause to fill missing tracks from Apple Music; show
			// an animated bar until the play resolves.
			m.working, m.workFrame, m.flash = true, 0, ""
			m.workLabel = "completing album via Apple Music…"
			return m, tea.Batch(cmd, workTick())
		}
		return m, cmd
	case " ":
		return m, actionCmd(func() error { return m.ctrl.Toggle(m.ctx) })
	case "t":
		if m.active == tabQueue && m.queue.following() {
			return m.takeOverPlaying()
		}
	case "T":
		return m.nextTheme()
	case "n":
		return m, actionCmd(func() error { return m.ctrl.Next(m.ctx) })
	case "p":
		return m, actionCmd(func() error { return m.ctrl.Previous(m.ctx) })
	case "r":
		if m.active != tabSearch {
			m.loaded[m.active] = false
			return m, m.loadTab(m.active)
		}
	case "a":
		if m.active == tabArtists || m.active == tabAlbums {
			return m.startAddAlbums(m.selectedArtist())
		}
	}
	return m, nil
}

// canAutoRefresh reports whether the visible tab may be checked and reloaded in
// the background: only the library tabs, and never while the user is typing a
// filter or search, an add-albums picker is open, or a play is in flight.
func (m app) canAutoRefresh() bool {
	switch m.active {
	case tabPlaylists, tabArtists, tabAlbums:
	default:
		return false // Queue follows playback; Search is query-driven
	}
	return !m.filtering && !m.picking && !m.working
}

// selectedArtist returns the artist for the highlighted row: the row itself on
// the Artists tab, or the album's artist (parsed from its "Artist — Album" line)
// on the Albums tab. It returns "" when no artist can be determined.
func (m app) selectedArtist() string {
	l := &m.lists[m.active]
	if l.Len() == 0 {
		return ""
	}
	idx := m.orig(l.Cursor())
	switch m.active {
	case tabArtists:
		if vals := m.values[tabArtists]; idx < len(vals) {
			return vals[idx]
		}
	case tabAlbums:
		items, vals := m.items[tabAlbums], m.values[tabAlbums]
		if idx < len(items) && idx < len(vals) {
			// albumLines renders "Artist — Album"; strip the album to get the artist.
			if a := strings.TrimSuffix(items[idx], " — "+vals[idx]); a != items[idx] {
				return a
			}
		}
	}
	return ""
}

// startAddAlbums begins the "add albums from Apple Music" flow for artist: it
// fetches their catalog albums (async, with a loading bar). It no-ops with a
// hint when Apple Music is not configured or the artist is unknown.
func (m app) startAddAlbums(artist string) (tea.Model, tea.Cmd) {
	if artist == "" {
		return m, nil
	}
	if !m.ctrl.CatalogEnabled() {
		m.notice = "Apple Music not connected — run: amp auth apple-music"
		return m, nil
	}
	m.working, m.workFrame, m.workLabel, m.flash = true, 0, "fetching "+artist+"’s albums…", ""
	ctx, ctrl := m.ctx, m.ctrl
	fetch := func() tea.Msg {
		albums, err := ctrl.ArtistCatalogAlbums(ctx, artist)
		return artistAlbumsMsg{artist: artist, albums: albums, err: err}
	}
	return m, tea.Batch(fetch, workTick())
}

// handlePickInput drives the album picker overlay.
func (m app) handlePickInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "esc", "q":
		m.picking = false
	case "j", "down":
		if m.pickCursor < len(m.pickAlbums)-1 {
			m.pickCursor++
		}
	case "k", "up":
		if m.pickCursor > 0 {
			m.pickCursor--
		}
	case " ":
		m.pickChecked[m.pickCursor] = !m.pickChecked[m.pickCursor]
	case "a":
		allOn := true
		for _, c := range m.pickChecked {
			if !c {
				allOn = false
				break
			}
		}
		for i := range m.pickChecked {
			m.pickChecked[i] = !allOn // toggle all on/off
		}
	case "enter":
		return m.confirmAddAlbums()
	}
	return m, nil
}

// confirmAddAlbums adds the checked albums (async, with a loading bar) and closes
// the picker.
func (m app) confirmAddAlbums() (tea.Model, tea.Cmd) {
	var ids []string
	for i, a := range m.pickAlbums {
		if m.pickChecked[i] {
			ids = append(ids, a.ID)
		}
	}
	m.picking = false
	if len(ids) == 0 {
		return m, nil
	}
	m.working, m.workFrame, m.workLabel = true, 0, fmt.Sprintf("adding %d album(s) to your library…", len(ids))
	ctx, ctrl := m.ctx, m.ctrl
	add := func() tea.Msg {
		n, err := ctrl.AddCatalogAlbums(ctx, ids)
		return albumsAddedMsg{n: n, err: err}
	}
	return m, tea.Batch(add, workTick())
}

// handleSearchInput edits the query while the Search tab is in edit mode.
func (m app) handleSearchInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.searchEditing = false
		return m, m.runSearch()
	case tea.KeyEsc:
		m.searchEditing = false
	case tea.KeyCtrlC:
		m.quitting = true
		return m, tea.Quit
	case tea.KeyBackspace:
		if r := []rune(m.searchQuery); len(r) > 0 {
			m.searchQuery = string(r[:len(r)-1])
		}
	case tea.KeySpace:
		m.searchQuery += " "
	case tea.KeyRunes:
		m.searchQuery += string(msg.Runes)
	}
	return m, nil
}

// handleFilterInput narrows the active tab's list as the user types. Enter
// keeps the narrowed list and returns to navigation (so j/k/enter act on the
// filtered rows); Esc clears the filter and restores the full list.
func (m app) handleFilterInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEnter:
		m.filtering = false
		return m, nil
	case tea.KeyEsc:
		m.clearFilter()
		return m, nil
	case tea.KeyCtrlC:
		m.quitting = true
		return m, tea.Quit
	case tea.KeyBackspace:
		if r := []rune(m.filterQuery); len(r) > 0 {
			m.filterQuery = string(r[:len(r)-1])
		}
		m.applyView()
	case tea.KeySpace:
		m.filterQuery += " "
		m.applyView()
	case tea.KeyRunes:
		m.filterQuery += string(msg.Runes)
		m.applyView()
	}
	return m, nil
}

// clearFilter drops the active filter and restores the full list.
func (m *app) clearFilter() {
	m.filtering = false
	m.filterQuery = ""
	m.viewMap = nil
	m.applyView()
}

// refreshView updates a tab's visible list from its full items, applying the
// active filter when it is the tab on screen.
func (m *app) refreshView(tab tabID) {
	if tab == m.active {
		m.applyView()
		return
	}
	m.lists[tab].SetItems(m.items[tab])
}

// reselect puts the cursor back on the row showing line after a reload, so items
// added or removed elsewhere in the list do not move the selection. If the row is
// gone the cursor keeps whatever position the reload left it on.
func (m *app) reselect(tab tabID, line string) {
	for i, it := range m.lists[tab].items {
		if it == line {
			m.lists[tab].MoveTo(i)
			return
		}
	}
}

// applyView sets the active tab's visible rows from its full items, keeping the
// rows that match the filter query and ordering them best match first (see
// music.Rank). viewMap records the original index of each visible row so a play
// maps back correctly. The Search tab is never filtered locally (it searches
// the library instead).
func (m *app) applyView() {
	tab := m.active
	full := m.items[tab]
	q := strings.TrimSpace(m.filterQuery)
	if q == "" || tab == tabSearch {
		m.viewMap = nil
		m.lists[tab].SetItems(full)
		return
	}

	cands := m.cands[tab]
	rows := make([]int, len(full))
	for i := range rows {
		rows[i] = i
	}
	vm := music.Rank(q, rows, func(i int) music.Candidate {
		if i < len(cands) {
			return cands[i]
		}
		return music.Candidate{Primary: full[i]} // no richer candidate supplied
	})
	shown := make([]string, len(vm))
	for i, orig := range vm {
		shown[i] = full[orig]
	}
	m.viewMap = vm
	m.lists[tab].SetItems(shown)
	m.lists[tab].Top()
	if tab == tabQueue {
		m.lists[tabQueue].SetMarker(m.playingQueueRow())
	}
}

// playingQueueRow returns the visible Queue row of the currently playing track,
// or -1 when nothing is playing or the track is not in the queue. It honours the
// active filter's view mapping so the marker lands on the right visible row.
func (m app) playingQueueRow() int {
	full := m.playingQueueIndex()
	if full < 0 {
		return -1
	}
	if m.active != tabQueue || m.viewMap == nil {
		return full
	}
	for row, orig := range m.viewMap {
		if orig == full {
			return row
		}
	}
	return -1 // playing track is filtered out of view
}

func (m app) playingQueueIndex() int {
	if !m.hasStatus || !m.status.HasTrack() {
		return -1
	}
	want := trackKey(m.status.Track)
	for i, k := range m.keys[tabQueue] {
		if k == want {
			return i
		}
	}
	return -1
}

func (m app) takeOverPlaying() (tea.Model, tea.Cmd) {
	start, pos := m.playingQueueIndex(), m.status.Elapsed
	if start < 0 {
		start, pos = 0, 0
	}
	return m.takeOver(start, pos)
}

func (m app) takeOver(start int, pos time.Duration) (tea.Model, tea.Cmd) {
	if !m.loaded[tabQueue] || len(m.items[tabQueue]) == 0 {
		m.notice = "nothing to take over: none of these tracks are in your library"
		return m, nil
	}
	v := m.queue
	m.working, m.workFrame, m.workLabel, m.flash = true, 0, "taking over from Music.app…", ""
	ctx, ctrl := m.ctx, m.ctrl
	run := func() tea.Msg {
		n, err := ctrl.TakeOver(ctx, v.src, v.album, start, pos)
		return takeOverMsg{queued: n, view: v, err: err}
	}
	return m, tea.Batch(run, workTick())
}

// syncQueue refreshes the Queue's playing marker from the current status. When
// focus is set, or the playing track has just changed, it also moves the cursor
// onto that row so the Queue follows what is playing. An in-progress filter edit
// is left alone so typing does not fight the cursor.
func (m *app) syncQueue(focus bool) {
	row := m.playingQueueRow()
	m.lists[tabQueue].SetMarker(row)

	key := ""
	if m.hasStatus && m.status.HasTrack() {
		key = trackKey(m.status.Track)
	}
	if key != m.playingKey {
		focus = true // the playing track changed; jump to it
	}
	m.playingKey = key

	if focus && row >= 0 && m.active == tabQueue && !m.filtering {
		m.lists[tabQueue].MoveTo(row)
	}
}

func (m *app) followSource() tea.Cmd {
	v, ok := viewFor(m.status)
	if !ok || v == m.queue {
		return nil
	}
	m.queue = v
	m.items[tabQueue], m.keys[tabQueue], m.cands[tabQueue] = nil, nil, nil
	m.loaded[tabQueue] = false
	m.refreshView(tabQueue)
	if m.active != tabQueue {
		return nil
	}
	return m.loadTab(tabQueue)
}

// orig maps a visible row index to its index in the full item slice.
func (m app) orig(i int) int {
	if m.viewMap == nil || i < 0 || i >= len(m.viewMap) {
		return i
	}
	return m.viewMap[i]
}

func (m app) runSearch() tea.Cmd {
	ctx, ctrl, q := m.ctx, m.ctrl, strings.TrimSpace(m.searchQuery)
	return func() tea.Msg {
		if q == "" {
			return searchResultsMsg{}
		}
		tracks, err := ctrl.Search(ctx, q, searchLimit)
		return searchResultsMsg{items: trackLines(tracks), err: err}
	}
}

// playSelection plays the highlighted row: a Queue track by index, or a
// playlist/album/artist by name (routed through the smart play resolver).
func (m app) playSelection() tea.Cmd {
	l := &m.lists[m.active]
	if l.Len() == 0 {
		return nil
	}
	idx := m.orig(l.Cursor())

	switch m.active {
	case tabQueue:
		return queueCmd(func() error { return m.ctrl.PlayQueueAt(m.ctx, idx) })
	case tabSearch:
		q := m.searchQuery
		return queueCmd(func() error { return m.ctrl.PlaySearch(m.ctx, q, searchLimit, idx) })
	}

	vals := m.values[m.active]
	if idx >= len(vals) {
		return nil
	}
	name := vals[idx]
	ctx, ctrl, tab := m.ctx, m.ctrl, m.active
	return func() tea.Msg {
		var res port.PlayResult
		var err error
		if tab == tabArtists {
			res, err = ctrl.PlayArtist(ctx, name) // the row is an artist, never an album/playlist of that name
		} else {
			res, err = ctrl.PlayQuery(ctx, name, searchLimit)
		}
		if err != nil {
			return actionErrMsg{err: err}
		}
		notice, flash := albumFeedback(res)
		return queuePlayedMsg{notice: notice, flash: flash}
	}
}

// albumFeedback turns an album play result into user feedback: a transient
// success flash when the album is complete, or a persistent warning when it is
// still partial (distinguishing "still syncing" from "not configured").
func albumFeedback(res port.PlayResult) (notice, flash string) {
	if res.Kind != "album" || res.Album.Total == 0 {
		return "", ""
	}
	c := res.Album
	switch {
	case !c.Partial():
		return "", fmt.Sprintf("✓ %s — all %d tracks in your library", res.Label, c.Total)
	case res.AlbumFilled:
		return fmt.Sprintf("%d of %d tracks — the rest are still syncing from Apple Music; press r to reload", c.Queued, c.Total), ""
	default:
		return fmt.Sprintf("only %d of %d tracks of %q are in your library — run: amp auth apple-music, or add it in Music.app", c.Queued, c.Total, res.Label), ""
	}
}

// actionCmd runs an action that does not change the queue (e.g. play/pause).
func actionCmd(f func() error) tea.Cmd {
	return func() tea.Msg {
		if err := f(); err != nil {
			return actionErrMsg{err: err}
		}
		return actionDoneMsg{}
	}
}

// queueCmd runs a play that sets the queue to the selected context; on success
// the app moves to the Queue tab and refreshes it.
func queueCmd(f func() error) tea.Cmd {
	return func() tea.Msg {
		if err := f(); err != nil {
			return actionErrMsg{err: err}
		}
		return queuePlayedMsg{}
	}
}

func (m app) switchTab(to tabID) (tea.Model, tea.Cmd) {
	m.active = to
	m.filtering = false
	m.filterQuery = ""
	m.viewMap = nil
	m.notice = ""
	m.picking = false
	if to == tabSearch {
		// Land in navigation mode so number keys still switch tabs; press / to
		// start typing a query.
		return m, nil
	}
	if !m.loaded[to] {
		return m, m.loadTab(to)
	}
	m.lists[to].SetItems(m.items[to]) // clear any lingering filter view
	if to == tabQueue {
		m.syncQueue(true)
	}
	// Show the cached list straight away, but refetch so changes made outside
	// the TUI (a new playlist, an added album) appear without pressing r.
	return m, m.loadTab(to)
}

func (m *app) resizeLists() {
	h := m.height - strings.Count(m.viewTop(), "\n") - strings.Count(m.viewBottom(), "\n")
	if h < 3 {
		h = 3
	}
	for i := range m.lists {
		m.lists[i].SetHeight(h)
	}
}

func (m app) View() string {
	if m.quitting {
		return ""
	}
	if m.picking {
		return m.viewTop() + m.renderPicker() + "\n\n" +
			m.theme.dim.Render("j/k move · space toggle · a all/none · enter add · esc cancel")
	}
	return m.viewTop() + m.theme.layout.body(m.theme, m.screen(), m.lists[m.active]) + m.viewBottom()
}

func (m app) screen() screen {
	sc := screen{status: m.status, hasStatus: m.hasStatus, catalogOn: m.catalogOn, width: m.width, tab: m.active, playing: -1}
	if len(m.queueTracks) == len(m.items[tabQueue]) {
		sc.tracks, sc.playing = m.queueTracks, m.playingQueueIndex()
		if m.active == tabQueue && m.viewMap != nil {
			sc.tracks = nil
		}
	}
	return sc
}

func (m app) viewTop() string {
	var b strings.Builder
	b.WriteString(m.theme.layout.header(m.theme, m.screen()))
	b.WriteString("\n\n")
	b.WriteString(m.theme.tabBar(m.active))
	b.WriteString("\n\n")
	if m.picking {
		return b.String()
	}
	if m.active == tabSearch {
		b.WriteString(m.theme.searchPrompt(m.searchQuery, m.searchEditing))
		b.WriteString("\n\n")
	} else if m.filtering || m.filterQuery != "" {
		b.WriteString(m.theme.filterPrompt(m.filterQuery, m.filtering))
		b.WriteString("\n\n")
	}
	if m.active == tabQueue {
		if t := m.queue.title(m.loaded[tabQueue] && len(m.items[tabQueue]) == 0); t != "" {
			b.WriteString(m.theme.accent.Render(t))
			b.WriteString("\n\n")
		}
	}
	return b.String()
}

func (m app) viewBottom() string {
	var b strings.Builder
	b.WriteString("\n\n")
	switch {
	case m.working:
		label := m.workLabel
		if label == "" {
			label = "working…"
		}
		b.WriteString(m.theme.current.Render(m.theme.loadBar(m.workFrame, 24)) + "  " + m.theme.dim.Render(label))
		b.WriteString("\n\n")
	case m.flash != "":
		b.WriteString(m.theme.current.Render(m.flash))
		b.WriteString("\n\n")
	case m.notice != "":
		b.WriteString(m.theme.notice.Render(m.notice))
		b.WriteString("\n\n")
	}
	b.WriteString(m.theme.dim.Render(m.hint()))
	return b.String()
}

// renderPicker draws the "add albums from Apple Music" checklist.
func (m app) renderPicker() string {
	selected := 0
	for _, c := range m.pickChecked {
		if c {
			selected++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", m.theme.track.Render("Add "+m.pickArtist+" albums from Apple Music"))
	fmt.Fprintf(&b, "%s\n\n", m.theme.dim.Render(fmt.Sprintf("%d of %d selected · not in your library", selected, len(m.pickAlbums))))
	for i, a := range m.pickAlbums {
		box := "[ ]"
		if m.pickChecked[i] {
			box = "[x]"
		}
		line := fmt.Sprintf("%s %s  %s", box, a.Name, m.theme.dim.Render(fmt.Sprintf("%d tracks", a.TrackCount)))
		if i == m.pickCursor {
			b.WriteString(m.theme.glyphs.cursor + " " + m.theme.selected.Render(line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m app) hint() string {
	if m.active == tabSearch && m.searchEditing {
		return "type a query · enter search · esc cancel"
	}
	if m.filtering {
		return "type to filter · enter keep · esc clear"
	}
	if m.filterQuery != "" {
		h := "filtered · esc clear · j/k move · enter play · / refine"
		if m.active == tabArtists || m.active == tabAlbums {
			h += " · a add albums"
		}
		return h
	}
	find := "filter"
	if m.active == tabSearch {
		find = "search"
	}
	base := "tab/1-5 switch · j/k move · / " + find + " · enter play · space pause · n/p next/prev"
	if m.active != tabSearch {
		base += " · r reload"
	}
	if m.active == tabArtists || m.active == tabAlbums {
		base += " · a add albums"
	}
	if m.active == tabQueue && m.queue.following() {
		base += " · t take over"
	}
	if len(m.themes) > 1 {
		base += " · T theme"
	}
	return base + " · q quit"
}

func (m *app) useThemes(set themeSet, save func(string) error) {
	m.themes, m.themeIdx, m.saveTheme = set.themes, set.current, save
	m.theme = set.themes[set.current]
	m.notice = strings.Join(set.warnings, " · ")
}

func (m app) nextTheme() (tea.Model, tea.Cmd) {
	if len(m.themes) < 2 {
		return m, nil
	}
	m.themeIdx = (m.themeIdx + 1) % len(m.themes)
	m.theme = m.themes[m.themeIdx]
	m.flash = "theme: " + m.theme.name
	name, save := m.theme.name, m.saveTheme
	return m, tea.Batch(func() tea.Msg { return themeSaveMsg{err: save(name)} }, clearFlashAfter())
}

func (t theme) filterPrompt(query string, editing bool) string {
	if editing {
		return "filter: " + query + "▌"
	}
	return "filter: " + query + t.dim.Render("  (esc clear)")
}

func (t theme) searchPrompt(query string, editing bool) string {
	if editing {
		return "search: " + query + "▌"
	}
	if query == "" {
		return t.dim.Render("search: press / to type a query")
	}
	return "search: " + query
}

func (t theme) tabBar(active tabID) string {
	parts := make([]string, len(tabNames))
	for i, name := range tabNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if tabID(i) == active {
			label = t.accent.Render(label)
		} else {
			label = t.dim.Render(label)
		}
		parts[i] = label
	}
	return strings.Join(parts, "   ")
}

func trackLines(tracks []music.Track) []string {
	lines := make([]string, len(tracks))
	for i, t := range tracks {
		line := artistTitle(t)
		if t.Album != "" {
			line += " (" + t.Album + ")"
		}
		if t.Duration > 0 {
			line += "  " + clock(t.Duration)
		}
		lines[i] = line
	}
	return lines
}

func playlistLines(ps []music.Playlist) []string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = fmt.Sprintf("%s  (%d)", p.Name, p.Count)
	}
	return lines
}

func playlistNames(ps []music.Playlist) []string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.Name
	}
	return names
}

// playlistCandidates ranks a playlist by its name; the artists it contains are
// weaker secondary fields, so filtering by an artist still surfaces playlists
// that merely include them, below the ones named after it.
func playlistCandidates(ps []music.Playlist) []music.Candidate {
	cands := make([]music.Candidate, len(ps))
	for i, p := range ps {
		cands[i] = music.Candidate{Primary: p.Name, Secondary: p.Artists}
	}
	return cands
}

// albumLines renders "Artist — Album" (just the album when the artist is
// unknown) so mixed or same-named albums are distinguishable.
func albumLines(albums []music.Album) []string {
	lines := make([]string, len(albums))
	for i, a := range albums {
		if a.Artist == "" {
			lines[i] = a.Name
			continue
		}
		lines[i] = a.Artist + " — " + a.Name
	}
	return lines
}

// albumNames returns the album names used as play targets.
func albumNames(albums []music.Album) []string {
	names := make([]string, len(albums))
	for i, a := range albums {
		names[i] = a.Name
	}
	return names
}

// albumCandidates ranks an album by its name, with its artist as a weaker field.
func albumCandidates(albums []music.Album) []music.Candidate {
	cands := make([]music.Candidate, len(albums))
	for i, a := range albums {
		cands[i] = music.Candidate{Primary: a.Name, Secondary: []string{a.Artist}}
	}
	return cands
}

// artistCandidates ranks an artist by its name.
func artistCandidates(names []string) []music.Candidate {
	cands := make([]music.Candidate, len(names))
	for i, n := range names {
		cands[i] = music.Candidate{Primary: n}
	}
	return cands
}

// trackCandidates ranks a queue track by its title or artist (people filter by
// either, as in the Search tab), with the album as a weaker field.
func trackCandidates(tracks []music.Track) []music.Candidate {
	cands := make([]music.Candidate, len(tracks))
	for i, t := range tracks {
		cands[i] = music.Candidate{Primary: t.Name, Also: []string{t.Artist}, Secondary: []string{t.Album}}
	}
	return cands
}

// trackKeys builds each track's filter key from its artist, album, and title.
func trackKeys(tracks []music.Track) []string {
	keys := make([]string, len(tracks))
	for i, t := range tracks {
		keys[i] = trackKey(t)
	}
	return keys
}

// trackKey is the case-insensitive artist+album+title key used both to filter
// the queue and to locate the currently playing track within it.
func trackKey(t music.Track) string {
	return strings.ToLower(t.Artist + " " + t.Album + " " + t.Name)
}

func artistTitle(t music.Track) string {
	if t.Artist == "" {
		return t.Name
	}
	return t.Artist + " — " + t.Name
}

func clock(d time.Duration) string {
	total := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// RunApp runs the tabbed TUI until the user quits or ctx is cancelled.
func RunApp(ctx context.Context, ctrl port.Controller, stream <-chan music.Status, opts Options) error {
	set, err := resolveThemes(lipgloss.DefaultRenderer(), opts)
	if err != nil {
		return err
	}
	m := newApp(ctx, ctrl, stream)
	m.useThemes(set, func(name string) error { return saveThemeName(opts.ConfigDir, name) })
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err = p.Run()
	return err
}
