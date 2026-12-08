package ui

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/hosackm/lazify/internal/api"
)

// Update routes messages. It is deliberately small: state transitions live
// in internal/player, rendering in view.go and artwork.go.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		return m, tick()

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

	case tea.KeyMsg:
		switch msg.String() {
		case " ":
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
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		}
		return m, nil
	}
	return m, nil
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
