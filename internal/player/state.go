package player

import (
	"time"
)

// State is the application-level playback state. It is independent of the
// Bubble Tea model so it can be constructed and tested on its own.
//
// Position is a *position anchor*: the last position (milliseconds)
// synchronized with the daemon, and LastPositionUpdate is the local time at
// which it was synchronized. The displayed position is derived, never
// incremented in place:
//
//	playing: Position + elapsed since LastPositionUpdate
//	paused/stopped: Position
type State struct {
	TrackURI      string
	Title         string
	Artists       []string
	Album         string
	AlbumCoverURL string

	Position int64 // ms, anchor
	Duration int64 // ms

	IsPlaying bool
	IsPaused  bool
	IsStopped bool

	LastPositionUpdate time.Time

	Error string

	// ArtworkURL is the artwork currently being displayed, kept separate
	// from AlbumCoverURL which is the artwork belonging to the track.
	ArtworkURL string
}

// Synced reports whether we ever applied a snapshot or metadata for the
// current track.
func (s *State) Synced() bool {
	return !s.LastPositionUpdate.IsZero()
}

// anchor sets the position anchor to pos as of now.
func (s *State) anchor(pos int64, now time.Time) {
	s.Position = pos
	s.LastPositionUpdate = now
}

// clampDuration keeps the displayed position within the track duration.
func (s *State) clampDuration(pos int64) int64 {
	if s.Duration > 0 && pos > s.Duration {
		return s.Duration
	}
	if pos < 0 {
		return 0
	}
	return pos
}

// DisplayedPosition computes the position (ms) to show at time now.
func (s *State) DisplayedPosition(now time.Time) int64 {
	if s.LastPositionUpdate.IsZero() {
		return s.clampDuration(s.Position)
	}
	if !s.IsPlaying {
		return s.clampDuration(s.Position)
	}
	elapsed := now.Sub(s.LastPositionUpdate)
	return s.clampDuration(s.Position + elapsed.Milliseconds())
}
