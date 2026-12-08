package player_test

import (
	"testing"
	"time"

	"github.com/hosackm/lazify/internal/api"
	"github.com/hosackm/lazify/internal/player"
)

func TestDisplayedPosition(t *testing.T) {
	now := time.Now()

	t.Run("playing advances from anchor", func(t *testing.T) {
		s := player.State{
			Position:           60_000,
			Duration:           200_000,
			IsPlaying:          true,
			LastPositionUpdate: now.Add(-4 * time.Second),
		}
		if got := s.DisplayedPosition(now); got != 64_000 {
			t.Fatalf("got %d, want 64000", got)
		}
	})

	t.Run("paused freezes at anchor", func(t *testing.T) {
		s := player.State{
			Position:           60_000,
			Duration:           200_000,
			IsPlaying:          false,
			LastPositionUpdate: now.Add(-4 * time.Second),
		}
		if got := s.DisplayedPosition(now); got != 60_000 {
			t.Fatalf("got %d, want 60000", got)
		}
	})

	t.Run("clamped to duration", func(t *testing.T) {
		s := player.State{
			Position:           199_000,
			Duration:           200_000,
			IsPlaying:          true,
			LastPositionUpdate: now.Add(-10 * time.Second),
		}
		if got := s.DisplayedPosition(now); got != 200_000 {
			t.Fatalf("got %d, want 200000", got)
		}
	})
}

func TestApplyStatus(t *testing.T) {
	now := time.Now()
	cover := "https://i.scdn.co/image/abc"

	t.Run("snapshot anchors to track position", func(t *testing.T) {
		s := player.State{}
		s.ApplyStatus(&api.Status{
			Stopped: false,
			Paused:  false,
			Track: &api.Track{
				URI: "spotify:track:1", Name: "Song",
				ArtistNames: []string{"A"}, AlbumName: "Album",
				AlbumCoverURL: &cover, Duration: 200_000, Position: 42_000,
			},
		}, now)
		if !s.IsPlaying || s.Position != 42_000 || s.Title != "Song" {
			t.Fatalf("state after snapshot: %+v", s)
		}
		if s.AlbumCoverURL != cover {
			t.Fatalf("cover url missing")
		}
	})

	t.Run("stopped snapshot", func(t *testing.T) {
		s := player.State{}
		s.ApplyStatus(&api.Status{Stopped: true}, now)
		if !s.IsStopped || s.IsPlaying {
			t.Fatalf("state after stopped snapshot: %+v", s)
		}
	})
}

func TestEventApplication(t *testing.T) {
	now := time.Now()

	t.Run("seek resets anchor", func(t *testing.T) {
		s := player.State{IsPlaying: true, Duration: 200_000}
		fetch := s.ApplyEvent(api.Event{Type: api.EventSeek, Data: []byte(`{"position": 90000, "duration": 200000}`)}, now)
		if fetch {
			t.Fatalf("seek should not require a status refresh")
		}
		if s.Position != 90_000 {
			t.Fatalf("position = %d, want 90000", s.Position)
		}
		if !s.LastPositionUpdate.Equal(now) {
			t.Fatalf("anchor timestamp not reset")
		}
	})

	t.Run("metadata applies track fields and position", func(t *testing.T) {
		s := player.State{TrackURI: "spotify:track:old"}
		data := `{"uri":"spotify:track:new","name":"Next","artist_names":["A","B"],"album_name":"Album","album_cover_url":"https://x/y.jpg","duration":123000,"position":0}`
		fetch := s.ApplyEvent(api.Event{Type: api.EventMetadata, Data: []byte(data)}, now)
		if fetch {
			t.Fatalf("metadata should not require a status refresh")
		}
		if s.Title != "Next" || s.Album != "Album" || s.Duration != 123_000 {
			t.Fatalf("metadata not applied: %+v", s)
		}
		if s.Artists[0] != "A" || s.Artists[1] != "B" {
			t.Fatalf("artists = %v", s.Artists)
		}
		if s.Position != 0 {
			t.Fatalf("position = %d, want 0 after track change", s.Position)
		}
	})

	t.Run("playing without resume anchors at zero", func(t *testing.T) {
		s := player.State{TrackURI: "spotify:track:1"}
		fetch := s.ApplyEvent(api.Event{Type: api.EventPlaying, Data: []byte(`{"resume":false}`)}, now)
		if fetch || !s.IsPlaying || s.Position != 0 {
			t.Fatalf("after playing: fetch=%v %+v", fetch, s)
		}
	})

	t.Run("resuming playing requires status refresh", func(t *testing.T) {
		s := player.State{TrackURI: "spotify:track:1", Position: 50_000, IsPaused: true}
		fetch := s.ApplyEvent(api.Event{Type: api.EventPlaying, Data: []byte(`{"resume":true}`)}, now)
		if !fetch || !s.IsPlaying {
			t.Fatalf("after resume: fetch=%v %+v", fetch, s)
		}
	})

	t.Run("paused requires status refresh and freezes", func(t *testing.T) {
		s := player.State{TrackURI: "spotify:track:1", IsPlaying: true, LastPositionUpdate: now}
		fetch := s.ApplyEvent(api.Event{Type: api.EventPaused, Data: []byte(`{}`)}, now)
		if !fetch || s.IsPlaying || !s.IsPaused {
			t.Fatalf("after paused: fetch=%v %+v", fetch, s)
		}
	})

	t.Run("stopped clears state", func(t *testing.T) {
		s := player.State{TrackURI: "spotify:track:1", IsPlaying: true, Position: 10_000}
		s.ApplyEvent(api.Event{Type: api.EventStopped, Data: []byte(`{}`)}, now)
		if !s.IsStopped || s.IsPlaying || s.Position != 0 {
			t.Fatalf("after stopped: %+v", s)
		}
	})
}
