package ui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hosackm/lazify/internal/api"
	"github.com/mattn/go-runewidth"
)

// The pane stack. The last element is the active pane; esc pops back to
// the previous context.
type pane int

const (
	panePlayer pane = iota
	paneSearch
	paneList // drilled-down context listing (album/playlist/artist tracks)
)

// Search modalities, cycled with tab. The daemon returns every category
// in a single /search/suggestions response; the modality only chooses
// which list is displayed.
type modality int

const (
	modTracks modality = iota
	modAlbums
	modArtists
	modPlaylists
	modCount
)

var modalityLabels = [modCount]string{"tracks", "albums", "artists", "playlists"}

// Messages for the search pane.

type searchDebounceMsg struct{ seq int }

type suggestionsMsg struct {
	seq int
	s   *api.Suggestions
	err error
}

// searchState is the state of the search pane: the typed query, the
// active modality, the latest suggestion response and the per-modality
// cursor. seq guards against out-of-order responses: a reply whose seq
// does not match the current one is dropped.
type searchState struct {
	query   []rune
	mod     modality
	results *api.Suggestions
	sel     [modCount]int
	fetched string // query the current results belong to
	seq     int
	loading bool
	err     string
}

// bump records a query change and returns the command that will fire the
// (debounced) suggestions request for the new query.
func (s *searchState) bump() tea.Cmd {
	s.seq++
	return scheduleSearch(s.seq)
}

func (s *searchState) count() int {
	if s.results == nil {
		return 0
	}
	switch s.mod {
	case modTracks:
		return len(s.results.Tracks)
	case modAlbums:
		return len(s.results.Albums)
	case modArtists:
		return len(s.results.Artists)
	case modPlaylists:
		return len(s.results.Playlists)
	}
	return 0
}

// selectedURI returns the Spotify URI of the currently selected result.
func (s *searchState) selectedURI() string {
	if s.results == nil || s.count() == 0 {
		return ""
	}
	i := s.sel[s.mod]
	switch s.mod {
	case modTracks:
		return s.results.Tracks[i].URI
	case modAlbums:
		return s.results.Albums[i].URI
	case modArtists:
		return s.results.Artists[i].URI
	case modPlaylists:
		return s.results.Playlists[i].URI
	}
	return ""
}

// updateSearch handles keys while the search pane is on top.
func (m Model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := &m.search

	switch msg.String() {
	case "tab":
		s.mod = (s.mod + 1) % modCount
		return m, nil
	case "shift+tab":
		s.mod = (s.mod + modCount - 1) % modCount
		return m, nil
	case "up", "ctrl+k", "ctrl+p":
		if s.sel[s.mod] > 0 {
			s.sel[s.mod]--
		}
		return m, nil
	case "down", "ctrl+j", "ctrl+n":
		if s.sel[s.mod] < s.count()-1 {
			s.sel[s.mod]++
		}
		return m, nil
	case "enter":
		i := s.sel[s.mod]
		if s.results == nil || i >= s.count() {
			return m, nil
		}
		if s.mod == modTracks {
			// Tracks are directly playable.
			m.panes = m.panes[:len(m.panes)-1] // play and return to the player pane
			return m, playURI(m.client, s.results.Tracks[i].URI)
		}
		// Albums, artists and playlists open their context listing; only
		// the tracks inside are playable (within their context).
		switch s.mod {
		case modAlbums:
			a := s.results.Albums[i]
			title := a.Name + " — " + strings.Join(a.ArtistNames, ", ")
			return m, m.openList(title, a.URI, "")
		case modArtists:
			a := s.results.Artists[i]
			// Artist contexts also fetch the discography (albums section).
			return m, m.openList(a.Name, a.URI, a.Name)
		case modPlaylists:
			p := s.results.Playlists[i]
			title := p.Name + " — " + p.OwnerName
			return m, m.openList(title, p.URI, "")
		}
		return m, nil
	case "esc":
		if len(m.panes) > 1 {
			m.panes = m.panes[:len(m.panes)-1]
		}
		return m, nil
	case "backspace":
		if len(s.query) > 0 {
			s.query = s.query[:len(s.query)-1]
			return m, s.bump()
		}
		return m, nil
	}

	// Printable input goes into the query.
	if len(msg.Runes) > 0 {
		added := false
		for _, r := range msg.Runes {
			if unicode.IsPrint(r) {
				s.query = append(s.query, r)
				added = true
			}
		}
		if added {
			return m, s.bump()
		}
	}
	return m, nil
}

// scheduleSearch waits out a short debounce before the suggestions
// request is actually issued. The carried seq lets the handler detect
// queries that changed again while it was waiting.
func scheduleSearch(seq int) tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return searchDebounceMsg{seq}
	})
}

func fetchSuggestions(c *api.Client, q string, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s, err := c.Suggestions(ctx, q)
		return suggestionsMsg{seq: seq, s: s, err: err}
	}
}

// playURI starts playback of a Spotify URI on the daemon.
func playURI(c *api.Client, uri string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.Play(ctx, uri); err != nil {
			return statusErrMsg{err}
		}
		return nil
	}
}

// searchView renders the floating search box.
func (m Model) searchView() string {
	s := &m.search
	// Use nearly the whole terminal; the box is centered by the overlay.
	width := m.width - 6
	if width < 24 {
		width = m.width - 2
	}
	if width < 16 {
		width = 16
	}

	// Input line with an accent-colored block cursor.
	input := lipgloss.NewStyle().Foreground(theme.Text).Render("search: "+string(s.query)) +
		lipgloss.NewStyle().Foreground(theme.Accent).Render("█")

	// Modality tabs. The active one is highlighted in the accent color.
	var tabs strings.Builder
	for i := 0; i < int(modCount); i++ {
		label := modalityLabels[i]
		if modality(i) == s.mod {
			tabs.WriteString(lipgloss.NewStyle().Reverse(true).Bold(true).
				Foreground(theme.Accent).Render(" " + label + " "))
		} else {
			tabs.WriteString(lipgloss.NewStyle().Foreground(theme.Dim).Render(" " + label + " "))
		}
	}

	// Result rows. The result area is fixed at `rows` lines so the box
	// occupies the same large region whether or not results have arrived
	// yet; the hint stays pinned at the bottom as a footer.
	rows := m.height - 10
	if rows < 3 {
		rows = 3
	}

	var lines []string
	switch {
	case s.err != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(theme.Err).Render(s.err))
	default:
		if s.count() > 0 {
			n := s.count()
			visRows := rows
			if n > rows {
				visRows = rows - 1 // keep room for the position indicator
			}
			start := scrollStart(n, s.sel[s.mod], visRows)
			end := min(start+visRows, n)
			for i := start; i < end; i++ {
				lines = append(lines, s.resultLine(i, width-4))
			}
			if start > 0 || end < n {
				lines = append(lines, scrollIndicator(start, end, n))
			}
		}
		if s.loading && s.fetched != string(s.query) {
			lines = append(lines, lipgloss.NewStyle().Foreground(theme.Dim).Render("searching…"))
		}
		if s.count() == 0 && !s.loading && s.fetched != "" {
			lines = append(lines, lipgloss.NewStyle().Foreground(theme.Dim).Render("no "+modalityLabels[s.mod]+" found"))
		}
	}

	// Pad the result area to its fixed height so the box size is stable
	// and the hint lands at the bottom as a footer.
	for len(lines) < rows {
		lines = append(lines, "")
	}

	hint := hintLine(
		[2]string{"tab", "search type"},
		[2]string{"<C-n/p>", "navigate"},
		[2]string{"enter", "play"},
		[2]string{"esc", "back"},
	)
	lines = append(lines, hint)

	body := lipgloss.JoinVertical(lipgloss.Left, append([]string{input, tabs.String()}, lines...)...)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.BoxEdge).
		Width(width).
		Render(body)
}

// resultLine renders one suggestion row for the active modality, with
// the selected row highlighted in the accent color.
func (s *searchState) resultLine(i, maxWidth int) string {
	line := ""
	switch s.mod {
	case modTracks:
		t := s.results.Tracks[i]
		line = t.Name + " — " + strings.Join(t.ArtistNames, ", ") + " · " + t.AlbumName
	case modAlbums:
		a := s.results.Albums[i]
		line = a.Name
		if a.Year > 0 {
			line += fmt.Sprintf(" (%d)", a.Year)
		}
		line += " — " + strings.Join(a.ArtistNames, ", ")
	case modArtists:
		line = s.results.Artists[i].Name
	case modPlaylists:
		p := s.results.Playlists[i]
		line = p.Name + " — " + p.OwnerName
	}
	line = truncate(line, maxWidth)
	if i == s.sel[s.mod] {
		return lipgloss.NewStyle().Reverse(true).Foreground(theme.Accent).Render(" " + line + " ")
	}
	return " " + line + " "
}

func truncate(s string, w int) string {
	r := []rune(s)
	if runewidth.StringWidth(s) <= w {
		return s
	}
	for len(r) > 0 && runewidth.StringWidth(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
