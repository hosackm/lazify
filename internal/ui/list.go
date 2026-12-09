package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hosackm/lazify/internal/api"
)

// Messages for the context listing panes.

type contextTickMsg struct{ seq int }

type contextTracksMsg struct {
	seq  int
	resp *api.ContextTracks
	err  error
}

type artistAlbumsMsg struct {
	seq    int
	albums []api.SuggestionAlbum
	err    error
}

// list sections (artist contexts only). Albums and playlists have a
// single implicit section.
const (
	secTracks = 0
	secAlbums = 1
	secCount  = 2
)

var sectionLabels = [secCount]string{"tracks", "albums"}

// listState is a drilled-down context view (album, playlist or artist).
// Enter on a track plays it *within* the context (POST /player/play with
// uri=context, skip_to_uri=track), so Spotify continues with the rest of
// the album or playlist afterwards. Artist contexts additionally carry
// an albums section (tab cycles), and enter on one drills deeper.
type listState struct {
	title      string // e.g. "In Rainbows — Radiohead"
	contextURI string
	artistName string // non-empty for artist contexts; source for the albums search

	tracks    []api.ContextTrack
	tracksErr string

	albums    []api.SuggestionAlbum // artist contexts only
	albumsErr string

	section int    // active section (artist contexts only)
	sel     [2]int // selection cursor per section
	seq     int    // the fetch sequence this state belongs to
}

func (s *listState) isArtist() bool {
	return strings.HasPrefix(s.contextURI, "spotify:artist:")
}

// tracksPending reports whether the track listing still needs to be
// fetched or is still being enumerated by the daemon.
func (s *listState) tracksPending() bool {
	return s.tracks == nil && s.tracksErr == ""
}

// playable reports whether the track entry at i carries full metadata
// and can be played.
func (s *listState) playable(i int) bool {
	return i < len(s.tracks) && s.tracks[i].Track != nil
}

// updateList handles keys while a context listing is on top.
func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	l := m.topList()
	if l == nil {
		return m, nil
	}

	switch msg.String() {
	case "tab", "shift+tab":
		if l.isArtist() {
			if msg.String() == "tab" {
				l.section = (l.section + 1) % secCount
			} else {
				l.section = (l.section + secCount - 1) % secCount
			}
		}
		return m, nil
	case "up", "ctrl+k", "ctrl+p":
		if l.sel[l.section] > 0 {
			l.sel[l.section]--
		}
		return m, nil
	case "down", "ctrl+j", "ctrl+n":
		switch {
		case !l.isArtist() || l.section == secTracks:
			if l.sel[l.section] < len(l.tracks)-1 {
				l.sel[l.section]++
			}
		case l.section == secAlbums:
			if l.sel[l.section] < len(l.albums)-1 {
				l.sel[l.section]++
			}
		}
		return m, nil
	case "enter":
		// Artist albums drill deeper: push a listing for that album.
		if l.isArtist() && l.section == secAlbums {
			if i := l.sel[secAlbums]; i < len(l.albums) {
				a := l.albums[i]
				title := a.Name
				if a.Year > 0 {
					title += fmt.Sprintf(" (%d)", a.Year)
				}
				return m, m.openList(title, a.URI, "")
			}
			return m, nil
		}
		// Tracks play within their context and return to the player.
		if l.playable(l.sel[secTracks]) {
			trackURI := l.tracks[l.sel[secTracks]].URI
			// Play and return to the player pane, skipping intermediate
			// panes (search, artist listing, ...).
			m.panes = m.panes[:1]
			m.lists = nil
			return m, playInContext(m.client, l.contextURI, trackURI)
		}
		return m, nil
	case "esc":
		if len(m.panes) > 1 {
			m.panes = m.panes[:len(m.panes)-1]
			m.lists = m.lists[:len(m.lists)-1]
		}
		return m, nil
	}
	return m, nil
}

func fetchContextTracks(c *api.Client, uri string, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resp, err := c.ContextTracks(ctx, uri)
		return contextTracksMsg{seq: seq, resp: resp, err: err}
	}
}

// pollContext schedules the next poll of a context that is still being
// enumerated by the daemon.
func pollContext(seq int) tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
		return contextTickMsg{seq}
	})
}

// fetchArtistAlbums approximates the artist's discography with the
// daemon's album search. The Web API's /artists/{id}/albums would be the
// exact source, but the daemon's shared token is routinely rate-limited;
// search by artist name returns the same discography in practice.
func fetchArtistAlbums(c *api.Client, artistName string, seq int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		albums, err := c.SearchAlbums(ctx, artistName, 50)
		return artistAlbumsMsg{seq: seq, albums: albums, err: err}
	}
}

// playInContext plays a track within its album/playlist/artist context.
func playInContext(c *api.Client, contextURI, trackURI string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.PlayInContext(ctx, contextURI, trackURI); err != nil {
			return statusErrMsg{err}
		}
		return nil
	}
}

// openList initializes a context listing, pushes it onto the pane stack
// and returns the commands that fetch it. artistName is non-empty only
// for artist contexts, where the albums section is also fetched.
func (m *Model) openList(title, contextURI, artistName string) tea.Cmd {
	m.listSeq++
	st := listState{
		title:      title,
		contextURI: contextURI,
		artistName: artistName,
		seq:        m.listSeq,
	}
	m.lists = append(m.lists, st)
	m.panes = append(m.panes, paneList)

	cmd := fetchContextTracks(m.client, contextURI, st.seq)
	if artistName != "" {
		return tea.Batch(cmd, fetchArtistAlbums(m.client, artistName, st.seq))
	}
	return cmd
}

// topList returns the list state under the topmost paneList, or nil.
func (m *Model) topList() *listState {
	if len(m.panes) == 0 || m.panes[len(m.panes)-1] != paneList || len(m.lists) == 0 {
		return nil
	}
	return &m.lists[len(m.lists)-1]
}

// listBySeq finds the list state a fetch with the given seq belongs to.
func (m *Model) listBySeq(seq int) *listState {
	for i := range m.lists {
		if m.lists[i].seq == seq {
			return &m.lists[i]
		}
	}
	return nil
}

// scrollStart returns the first visible index of a list with n items,
// a rows-high window and the selection at sel, guaranteeing that sel is
// always within the rendered window.
func scrollStart(n, sel, rows int) int {
	if rows <= 0 || n <= rows {
		return 0
	}
	start := sel - rows + 1
	if start < 0 {
		start = 0
	}
	if max := n - rows; start > max {
		start = max
	}
	return start
}

// scrollIndicator renders the position line shown when a list has hidden
// rows above or below the window.
func scrollIndicator(start, end, n int) string {
	return lipgloss.NewStyle().Foreground(theme.Dim).Render(
		fmt.Sprintf("↑↓ %d–%d of %d", start+1, end, n))
}

// listView renders the context listing box: title, section tabs (artist
// contexts only), rows for the active section, footer.
func (m Model) listView() string {
	l := m.topList()
	if l == nil {
		return ""
	}
	width := m.width - 6
	if width < 24 {
		width = m.width - 2
	}
	if width < 16 {
		width = 16
	}

	rows := m.height - 12 // border, title, blank, tabs, hint, margins
	if rows < 3 {
		rows = 3
	}

	title := lipgloss.NewStyle().Foreground(theme.Text).Bold(true).Render(l.title)

	body := []string{title, ""}

	// Artist contexts cycle between tracks and albums with tab.
	if l.isArtist() {
		var tabs strings.Builder
		for i := 0; i < secCount; i++ {
			label := sectionLabels[i]
			if i == l.section {
				tabs.WriteString(lipgloss.NewStyle().Reverse(true).Bold(true).
					Foreground(theme.Accent).Render(" " + label + " "))
			} else {
				tabs.WriteString(lipgloss.NewStyle().Foreground(theme.Dim).Render(" " + label + " "))
			}
		}
		body = append(body, tabs.String())
	}

	// Show the album name for playlist contexts, where it carries
	// information; inside an album view it would be redundant.
	showAlbum := strings.HasPrefix(l.contextURI, "spotify:playlist:")

	var lines []string
	switch {
	case l.isArtist() && l.section == secAlbums:
		switch {
		case l.albumsErr != "":
			lines = append(lines, lipgloss.NewStyle().Foreground(theme.Err).Render(l.albumsErr))
		case l.albums == nil:
			lines = append(lines, lipgloss.NewStyle().Foreground(theme.Dim).Render("searching albums…"))
		case len(l.albums) == 0:
			lines = append(lines, lipgloss.NewStyle().Foreground(theme.Dim).Render("no albums found"))
		default:
			n := len(l.albums)
			visRows := rows
			if n > rows {
				visRows = rows - 1 // keep room for the position indicator
			}
			start := scrollStart(n, l.sel[secAlbums], visRows)
			end := min(start+visRows, n)
			for i := start; i < end; i++ {
				lines = append(lines, l.albumLine(i, width-4))
			}
			if start > 0 || end < n {
				lines = append(lines, scrollIndicator(start, end, n))
			}
		}
	case l.tracksErr != "":
		lines = append(lines, lipgloss.NewStyle().Foreground(theme.Err).Render(l.tracksErr))
	case l.tracksPending():
		lines = append(lines, lipgloss.NewStyle().Foreground(theme.Dim).Render("enumerating tracks…"))
	default:
		n := len(l.tracks)
		visRows := rows
		if n > rows {
			visRows = rows - 1 // keep room for the position indicator
		}
		start := scrollStart(n, l.sel[secTracks], visRows)
		end := min(start+visRows, n)
		for i := start; i < end; i++ {
			lines = append(lines, l.trackLine(i, width-4, showAlbum))
		}
		if start > 0 || end < n {
			lines = append(lines, scrollIndicator(start, end, n))
		}
	}

	// Pad the result area to its fixed height so the box size is stable
	// and the hint lands at the bottom as a footer.
	for len(lines) < rows {
		lines = append(lines, "")
	}

	hint := hintLine(
		[2]string{"enter", "play"},
		[2]string{"c-n/c-p", "navigate"},
		[2]string{"esc", "back"},
	)
	if l.isArtist() {
		hint = hintLine(
			[2]string{"tab", "section"},
			[2]string{"enter", "play / open"},
			[2]string{"c-n/c-p", "navigate"},
			[2]string{"esc", "back"},
		)
	}
	body = append(body, lines...)
	body = append(body, hint)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.BoxEdge).
		Width(width).
		Render(lipgloss.JoinVertical(lipgloss.Left, body...))
	return box
}

// trackLine renders one row of the context listing. The layout adapts
// to the context: information you already know from the context you
// navigated through is dropped, and the remainder is a dim suffix after
// the track name.
func (l *listState) trackLine(i, maxWidth int, showAlbum bool) string {
	if tr := l.tracks[i].Track; tr == nil {
		line := lipgloss.NewStyle().Foreground(theme.Dim).Render("(resolving track metadata…)")
		if i == l.sel[secTracks] {
			return lipgloss.NewStyle().Reverse(true).Foreground(theme.Accent).Render(" (resolving track metadata…) ")
		}
		return line
	} else {
		// Name first, in the normal text style.
		name := truncate(tr.Name, maxWidth)

		// Everything else is context-dependent, dimmed, and dropped when
		// it duplicates the context the user navigated through.
		suffix := ""
		switch {
		case l.isArtist():
			// The artist is known (we just pressed enter on them); the
			// album is the useful remainder.
			suffix = tr.AlbumName
		case showAlbum: // playlist: both artist and album carry information
			var parts []string
			if len(tr.ArtistNames) > 0 {
				parts = append(parts, strings.Join(tr.ArtistNames, ", "))
			}
			if tr.AlbumName != "" {
				parts = append(parts, tr.AlbumName)
			}
			suffix = strings.Join(parts, " · ")
		default: // album: artist is usually implied by the album context
			if len(tr.ArtistNames) > 0 {
				suffix = strings.Join(tr.ArtistNames, ", ")
			}
		}
		suffix = truncate(suffix, maxWidth)

		if i == l.sel[secTracks] {
			plain := name
			if suffix != "" {
				plain += "  " + suffix
			}
			return lipgloss.NewStyle().Reverse(true).Foreground(theme.Accent).Render(" " + plain + " ")
		}
		if suffix == "" {
			return " " + name
		}
		return " " + name + "  " + lipgloss.NewStyle().Foreground(theme.Dim).Render(suffix)
	}
}

// albumLine renders one row of an artist's albums section. The artist
// name is shown only when it differs from the artist whose listing we
// are in (covers, tributes, compilations).
func (l *listState) albumLine(i, maxWidth int) string {
	a := l.albums[i]
	line := a.Name
	if a.Year > 0 {
		line += fmt.Sprintf(" (%d)", a.Year)
	}
	var suffix string
	if len(a.ArtistNames) > 0 && strings.Join(a.ArtistNames, ", ") != l.artistName {
		suffix = strings.Join(a.ArtistNames, ", ")
	}
	line = truncate(line, maxWidth)

	if i == l.sel[secAlbums] {
		return lipgloss.NewStyle().Reverse(true).Foreground(theme.Accent).Render(" " + line + " ")
	}
	if suffix == "" {
		return " " + line
	}
	return " " + line + "  " + lipgloss.NewStyle().Foreground(theme.Dim).Render(suffix)
}
