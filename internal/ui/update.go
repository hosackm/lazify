package ui

import (
	"context"
	"fmt"
	"os"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/hosackm/lazify/internal/api"
)

// Update routes messages. It is deliberately small: state transitions live
// in internal/player, rendering in view.go and artwork.go.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.applySize(msg.Width, msg.Height)
		return m, nil

	case tea.ImageSupportMsg:
		// How the terminal draws images; true-pixel artwork is used when
		// the protocol is better than half-blocks (kitty, sixel, iTerm2).
		m.imageProto = msg.Protocol
		m.imageProtoKnown = true
		debugResize("image protocol detected: %s (cell %dx%d px)", msg.Protocol, msg.CellWidth, msg.CellHeight)
		return m, nil

	case resizeMsg:
		// Fallback resize detection: the tick poll noticed a size change
		// that SIGWINCH missed (e.g. inside a Neovim floating window).
		m.applySize(msg.width, msg.height)
		return m, nil

	case tickMsg:
		return m, tea.Batch(tick(), checkResize(m.width, m.height))

	case statusMsg:
		m.synced = true
		m.st.ApplyStatus(msg.status, timeNow())
		cmd := m.syncArtwork()
		return m, cmd

	case statusErrMsg:
		m.st.Error = msg.err.Error()
		return m, nil

	case eventMsg:
		cmd := m.handleEvent(msg.event)
		return m, tea.Batch(waitForEvent(m.events), cmd)

	case reconnectedMsg:
		// The websocket is back; resynchronize from /status.
		return m, tea.Batch(fetchStatus(m.client), waitForReconnect(m.reconn))

	case eventsClosedMsg:
		// The event manager gave up; keep rendering the last known state.
		return m, nil

	case artworkMsg:
		m.setArtwork(msg)
		return m, nil

	case searchDebounceMsg:
		// Fire the suggestions request unless the query changed again
		// while we were debouncing.
		if msg.seq == m.search.seq {
			q := string(m.search.query)
			if q != "" && q != m.search.fetched {
				m.search.fetched = q
				m.search.loading = true
				return m, fetchSuggestions(m.client, q, msg.seq)
			}
		}
		return m, nil

	case suggestionsMsg:
		if msg.seq == m.search.seq {
			m.search.loading = false
			if msg.err != nil {
				m.search.err = msg.err.Error()
			} else {
				m.search.err = ""
				m.search.results = msg.s
				for i := range m.search.sel {
					m.search.sel[i] = 0
				}
			}
		}
		return m, nil

	case contextTickMsg:
		// The daemon is still enumerating the context; poll again until
		// the listing arrives.
		if l := m.listBySeq(msg.seq); l != nil && l.tracksPending() {
			return m, fetchContextTracks(m.client, l.contextURI, msg.seq)
		}
		return m, nil

	case contextTracksMsg:
		if l := m.listBySeq(msg.seq); l != nil {
			if msg.err != nil {
				l.tracksErr = msg.err.Error()
				return m, nil
			}
			if !msg.resp.Ready {
				// Keep the state pending and poll again.
				return m, pollContext(msg.seq)
			}
			l.tracks = msg.resp.Tracks
		}
		return m, nil

	case artistAlbumsMsg:
		if l := m.listBySeq(msg.seq); l != nil {
			if msg.err != nil {
				l.albumsErr = msg.err.Error()
			} else {
				l.albums = msg.albums
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		if len(m.panes) > 0 {
			switch m.panes[len(m.panes)-1] {
			case paneList:
				return m.updateList(msg)
			case paneSearch:
				return m.updateSearch(msg)
			}
		}
		switch msg.String() {
		case " ", "space":
			// Optimistically flip the playing state so the UI reacts
			// immediately; the daemon's playing/paused event (and the
			// status refresh) corrects it moments later.
			m.st.IsPlaying = !m.st.IsPlaying
			if m.st.IsPlaying {
				m.st.IsPaused = false
			} else {
				m.st.IsPaused = true
			}
			return m, playPause(m.client)
		case "n":
			// No optimistic state flip: the metadata event for the new
			// track arrives momentarily and carries everything we need.
			return m, skip(m.client, m.client.Next)
		case "N":
			return m, skip(m.client, m.client.Previous)
		case "/":
			// Enter the search pane. If it is already open this is a no-op.
			if len(m.panes) == 0 || m.panes[len(m.panes)-1] != paneSearch {
				m.panes = append(m.panes, paneSearch)
			}
			return m, nil
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		}
		return m, nil
	}
	return m, nil
}

// resizeMsg is emitted by the tick-based size poll when the terminal
// size drifted from what the model last knew.
type resizeMsg struct {
	width, height int
}

// debugResize appends a line to $LAZIFY_DEBUG_RESIZE when set. Used to
// diagnose resize handling in hosts that deliver SIGWINCH oddly.
func debugResize(format string, args ...any) {
	p := os.Getenv("LAZIFY_DEBUG_RESIZE")
	if p == "" {
		return
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, time.Now().Format("15:04:05.000 ")+format+"\n", args...)
}

func (m *Model) applySize(w, h int) {
	debugResize("applySize %dx%d (was %dx%d)", w, h, m.width, m.height)
	m.width, m.height = w, h
}

// checkResize queries the real terminal size every tick (one cheap
// ioctl). On drift it asks bubbletea itself to re-query the size via
// tea.WindowSize(): that produces an authoritative WindowSizeMsg which
// updates not only the model but also the renderer's clipping
// dimensions — the part SIGWINCH alone would cover, but which can be
// lost when the host (e.g. a Neovim floating window) resizes the pty
// without delivering the signal. resizeMsg keeps the model correct even
// if bubbletea's own query fails.
func checkResize(curW, curH int) tea.Cmd {
	return func() tea.Msg {
		w, h, err := terminalSize()
		if err != nil || (w == curW && h == curH) {
			return nil
		}
		m := resizeMsg{width: w, height: h}
		return tea.Batch(func() tea.Msg { return tea.RequestWindowSize() },
			func() tea.Msg { return m })
	}
}

// playPause toggles playback on the daemon.
func playPause(c *api.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.PlayPause(ctx); err != nil {
			return statusErrMsg{err}
		}
		return nil
	}
}

// skip issues a skip request (next/previous) on the daemon.
func skip(c *api.Client, fn func(context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := fn(ctx); err != nil {
			return statusErrMsg{err}
		}
		return nil
	}
}
