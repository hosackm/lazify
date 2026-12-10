package ui

import (
	"context"
	"image"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/hosackm/lazify/internal/api"
	"github.com/hosackm/lazify/internal/artwork"
	"github.com/hosackm/lazify/internal/player"
)

// Messages delivered to the model.

type statusMsg struct{ status *api.Status }

type statusErrMsg struct{ err error }

type eventMsg struct{ event api.Event }

type reconnectedMsg struct{}

type eventsClosedMsg struct{}

type tickMsg time.Time

type artworkMsg struct {
	url string
	img image.Image
	err error
}

// Model is the Bubble Tea model. It holds the player state plus everything
// needed to render and refresh it.
type Model struct {
	st player.State

	client *api.Client
	events <-chan api.Event
	reconn <-chan struct{}

	// Pane history. The last element is the active pane; esc pops back
	// to the previous context (search → player). Currently the stack
	// only ever holds panePlayer at the bottom with paneSearch on top,
	// but it is a stack so deeper nesting can be added later.
	panes []pane

	// State of the search pane.
	search searchState

	// Stack of drilled-down context listings (album/playlist/artist
	// tracks), parallel to the paneList entries in panes. Nested drilling
	// (artist → album → tracks) pushes multiple entries.
	lists []listState

	// Global sequence for context fetches; each listState records the
	// seq it was opened with so stale responses are dropped.
	listSeq int

	// Events that arrive before the first status snapshot. They are held
	// back so the snapshot is always applied first (see the plan's
	// startup sequence).
	pending []api.Event
	synced  bool

	width, height int

	artWork    map[string]image.Image
	artOrder   []string       // URLs in m.artWork, least recently used first
	artStore   *artwork.Cache // on-disk cover cache; nil disables it
	artLoading string         // URL currently being fetched, "" when idle
	artErr     string         // last artwork error, shown in the placeholder
	noArtwork  bool

	// Detected image protocol (tea.ImageSupportMsg). Until the first
	// message arrives the half-block renderer is used.
	imageProto      tea.ImageProtocol
	imageProtoKnown bool

	// maxCachedArtwork bounds the decoded images kept in memory.
	maxCachedArtwork int
}

// NewModel builds the initial model. Events are delivered through the given
// channels, which are owned by the events manager started before the
// program runs. store is the on-disk artwork cache; nil disables it.
func NewModel(client *api.Client, events <-chan api.Event, reconn <-chan struct{}, store *artwork.Cache, noArtwork bool, maxCachedArtwork int) Model {
	if maxCachedArtwork <= 0 {
		maxCachedArtwork = DefaultCachedArtwork
	}
	return Model{
		client:           client,
		maxCachedArtwork: maxCachedArtwork,
		events:           events,
		reconn:           reconn,
		panes:            []pane{panePlayer},
		artWork:          map[string]image.Image{},
		artStore:         store,
		noArtwork:        noArtwork,
	}
}

// Init subscribes to the ticker and the event stream and fetches the
// initial status snapshot.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		fetchStatus(m.client),
		waitForEvent(m.events),
		waitForReconnect(m.reconn),
		tick(),
		tea.RequestImageSupport,
	)
}

func tick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func fetchStatus(c *api.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		st, err := c.Status(ctx)
		if err != nil {
			return statusErrMsg{err}
		}
		return statusMsg{st}
	}
}

func waitForEvent(events <-chan api.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-events
		if !ok {
			return eventsClosedMsg{}
		}
		return eventMsg{ev}
	}
}

func waitForReconnect(reconn <-chan struct{}) tea.Cmd {
	if reconn == nil {
		return nil
	}
	return func() tea.Msg {
		<-reconn
		return reconnectedMsg{}
	}
}

// nativeImages reports whether the terminal draws pictures with a
// true-pixel protocol (kitty, sixel, iTerm2), as opposed to half-block
// cells. Unknown until the first ImageSupportMsg arrives.
func (m Model) nativeImages() bool {
	return m.imageProtoKnown &&
		m.imageProto != tea.ImageProtocolHalfBlocks &&
		m.imageProto != tea.ImageProtocolAuto
}
