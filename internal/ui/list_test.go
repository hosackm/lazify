package ui

import (
	"testing"

	"charm.land/bubbletea/v2"
	"github.com/hosackm/lazify/internal/api"
)

func topPane(m Model) pane {
	return m.panes[len(m.panes)-1]
}

// asModel asserts an Update-style return value back to Model.
func asModel(t *testing.T, m tea.Model, cmd tea.Cmd) Model {
	t.Helper()
	nm, ok := m.(Model)
	if !ok {
		t.Fatalf("returned %T, want ui.Model", m)
	}
	return nm
}

// searchModelWith builds a model sitting on the search pane with the
// given suggestion results loaded.
func searchModelWith(s *api.Suggestions) Model {
	m := NewModel(nil, nil, nil, nil, true, 16)
	m.panes = append(m.panes, paneSearch)
	m.search.results = s
	m.search.fetched = "q"
	return m
}

func pressOnSearch(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	nm, cmd := m.updateSearch(tea.KeyPressMsg{Code: tea.KeyEnter})
	return asModel(t, nm, cmd), cmd
}

func pressOnList(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	nm, cmd := m.updateList(tea.KeyPressMsg{Code: tea.KeyEnter})
	return asModel(t, nm, cmd), cmd
}

// openArtistList pushes an artist listing like search-enter would.
func openArtistList(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = pressOnSearch(t, withArtistResults(m), "enter")
	return m
}

func withArtistResults(m Model) Model {
	m.search.mod = modArtists
	m.search.results = &api.Suggestions{
		Artists: []api.SuggestionArtist{{URI: "spotify:artist:abc", Name: "Artist"}},
	}
	return m
}

func TestEnterOnAlbumPushesListPane(t *testing.T) {
	m := searchModelWith(&api.Suggestions{
		Albums: []api.SuggestionAlbum{{URI: "spotify:album:abc", Name: "Album"}},
	})
	m.search.mod = modAlbums

	gm, cmd := pressOnSearch(t, m, "enter")
	if topPane(gm) != paneList {
		t.Fatalf("enter on album: want paneList on top, panes=%v", gm.panes)
	}
	if len(gm.lists) != 1 || gm.lists[0].contextURI != "spotify:album:abc" {
		t.Fatalf("list state: %+v", gm.lists)
	}
	if cmd == nil {
		t.Fatal("expected a fetch command")
	}
}

func TestEnterOnTrackPlaysAndPops(t *testing.T) {
	m := searchModelWith(&api.Suggestions{
		Tracks: []api.SuggestionTrack{{URI: "spotify:track:xyz", Name: "T"}},
	})
	m.search.mod = modTracks

	gm, cmd := pressOnSearch(t, m, "enter")
	if topPane(gm) != panePlayer {
		t.Fatalf("enter on track: want panePlayer on top, panes=%v", gm.panes)
	}
	if cmd == nil {
		t.Fatal("expected a play command")
	}
}

func TestEscPopsListBackToSearch(t *testing.T) {
	m := searchModelWith(&api.Suggestions{
		Albums: []api.SuggestionAlbum{{URI: "spotify:album:abc", Name: "Album"}},
	})
	m.search.mod = modAlbums
	m, _ = pressOnSearch(t, m, "enter")

	nm, _ := m.updateList(tea.KeyPressMsg{Code: tea.KeyEsc})
	gm := asModel(t, nm, nil)
	if topPane(gm) != paneSearch {
		t.Fatalf("esc from listing: want paneSearch on top, panes=%v", gm.panes)
	}
	if len(gm.lists) != 0 {
		t.Fatalf("esc should pop the list state, got %d", len(gm.lists))
	}
}

func TestEnterInListPlaysWithContextAndReturnsToPlayer(t *testing.T) {
	m := searchModelWith(&api.Suggestions{
		Albums: []api.SuggestionAlbum{{URI: "spotify:album:abc", Name: "Album"}},
	})
	m.search.mod = modAlbums
	m, _ = pressOnSearch(t, m, "enter")
	m.lists[0].tracks = []api.ContextTrack{
		{URI: "spotify:track:t1", Track: &api.TrackRef{Name: "One"}},
	}

	gm, cmd := pressOnList(t, m, "enter")
	if topPane(gm) != panePlayer {
		t.Fatalf("enter in listing: want panePlayer on top, panes=%v", gm.panes)
	}
	if len(gm.lists) != 0 {
		t.Fatal("lists should be cleared after playing")
	}
	if cmd == nil {
		t.Fatal("expected a play-in-context command")
	}
}

func TestContextPollKeepsPendingUntilReady(t *testing.T) {
	m := searchModelWith(&api.Suggestions{
		Albums: []api.SuggestionAlbum{{URI: "spotify:album:abc", Name: "Album"}},
	})
	m.search.mod = modAlbums
	m, _ = pressOnSearch(t, m, "enter")

	// First response: not ready yet → must schedule a poll, not set tracks.
	nm, cmd := m.Update(contextTracksMsg{seq: m.listSeq, resp: &api.ContextTracks{Ready: false}})
	m = asModel(t, nm, cmd)
	if topPane(m) != paneList {
		t.Fatalf("pane stack changed during poll: %v", m.panes)
	}
	if m.lists[0].tracks != nil {
		t.Fatal("tracks set although listing was not ready")
	}
	if cmd == nil {
		t.Fatal("expected a poll command")
	}

	// The poll tick while the pane is open re-fetches.
	_, cmd = m.Update(contextTickMsg{seq: m.listSeq})
	if cmd == nil {
		t.Fatal("expected a re-fetch command on poll tick")
	}

	// Ready response: tracks land.
	nm, cmd = m.Update(contextTracksMsg{seq: m.listSeq, resp: &api.ContextTracks{
		Ready:  true,
		Tracks: []api.ContextTrack{{URI: "spotify:track:t1", Track: &api.TrackRef{Name: "One"}}},
	}})
	m = asModel(t, nm, cmd)
	if len(m.lists[0].tracks) != 1 || cmd != nil {
		t.Fatalf("ready response: tracks=%v cmd=%v", m.lists[0].tracks, cmd)
	}
}

func TestArtistListHasSectionsAndFetchesAlbums(t *testing.T) {
	m := searchModelWith(nil)
	m.search.mod = modArtists
	m.search.results = &api.Suggestions{
		Artists: []api.SuggestionArtist{{URI: "spotify:artist:abc", Name: "Artist"}},
	}

	gm, cmd := pressOnSearch(t, m, "enter")
	if topPane(gm) != paneList {
		t.Fatalf("enter on artist: want paneList on top, panes=%v", gm.panes)
	}
	l := &gm.lists[0]
	if !l.isArtist() {
		t.Fatalf("artist context not detected: %q", l.contextURI)
	}
	if cmd == nil {
		t.Fatal("expected batched fetch commands")
	}

	// Albums message lands in the artist's list state.
	nm, _ := gm.Update(artistAlbumsMsg{seq: l.seq, albums: []api.SuggestionAlbum{
		{URI: "spotify:album:alb1", Name: "Album One", Year: 2001},
	}})
	gm = asModel(t, nm, nil)
	if len(gm.lists[0].albums) != 1 {
		t.Fatalf("albums not stored: %+v", gm.lists[0].albums)
	}

	// Tab cycles to the albums section, enter on an album drills deeper:
	// a second list pane is pushed with the album's context.
	nm, _ = gm.updateList(tea.KeyPressMsg{Code: tea.KeyTab})
	gm = asModel(t, nm, nil)
	if gm.lists[0].section != secAlbums {
		t.Fatalf("tab did not switch to albums section: %d", gm.lists[0].section)
	}

	gm2, cmd := pressOnList(t, gm, "enter")
	if topPane(gm2) != paneList {
		t.Fatalf("enter on artist album: want paneList on top, panes=%v", gm2.panes)
	}
	if len(gm2.lists) != 2 {
		t.Fatalf("expected nested list state, have %d", len(gm2.lists))
	}
	top := gm2.lists[1]
	if top.contextURI != "spotify:album:alb1" || top.isArtist() {
		t.Fatalf("nested list state wrong: %+v", top)
	}
	if cmd == nil {
		t.Fatal("expected a fetch command for the drilled album")
	}

	// Esc pops back to the artist listing.
	nm, _ = gm2.updateList(tea.KeyPressMsg{Code: tea.KeyEsc})
	gm3 := asModel(t, nm, nil)
	if topPane(gm3) != paneList || len(gm3.lists) != 1 || !gm3.lists[0].isArtist() {
		t.Fatalf("esc from nested list: panes=%v lists=%d", gm3.panes, len(gm3.lists))
	}
}

func TestArtistEnterOnTrackPlaysInArtistContext(t *testing.T) {
	m := searchModelWith(nil)
	m.search.mod = modArtists
	m.search.results = &api.Suggestions{
		Artists: []api.SuggestionArtist{{URI: "spotify:artist:abc", Name: "Artist"}},
	}
	m, _ = pressOnSearch(t, m, "enter")
	m.lists[0].tracks = []api.ContextTrack{
		{URI: "spotify:track:t1", Track: &api.TrackRef{Name: "One"}},
	}

	gm, cmd := pressOnList(t, m, "enter")
	if topPane(gm) != panePlayer || len(gm.lists) != 0 {
		t.Fatalf("artist track play: panes=%v lists=%d", gm.panes, len(gm.lists))
	}
	if cmd == nil {
		t.Fatal("expected a play-in-context command")
	}
}

func TestScrollStartKeepsSelectionVisible(t *testing.T) {
	cases := []struct {
		n, sel, rows, want int
	}{
		{5, 0, 10, 0},    // list smaller than window
		{20, 0, 10, 0},   // top
		{20, 5, 10, 0},   // still within first window
		{20, 9, 10, 0},   // last visible in first window
		{20, 10, 10, 1},  // selection pushes window down
		{20, 15, 10, 6},  // sliding
		{20, 19, 10, 10}, // bottom clamped
		{20, 4, 10, 0},   // back up: window returns to top
	}
	for _, c := range cases {
		got := scrollStart(c.n, c.sel, c.rows)
		if got != c.want {
			t.Fatalf("scrollStart(%d, %d, %d) = %d, want %d", c.n, c.sel, c.rows, got, c.want)
		}
		// Invariant: the selection is always inside the window.
		start := got
		end := start + c.rows
		if c.n < c.rows {
			end = c.n
		}
		if c.sel < start || c.sel >= end {
			t.Fatalf("selection %d outside window [%d,%d) for n=%d rows=%d", c.sel, start, end, c.n, c.rows)
		}
	}
}
