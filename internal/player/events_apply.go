package player

import (
	"time"

	"github.com/hosackm/lazify/internal/api"
)

// ApplyStatus applies a GET /status snapshot to the state. The snapshot's
// track.position is the authoritative position anchor.
func (s *State) ApplyStatus(st *api.Status, now time.Time) {
	if st == nil {
		return
	}
	s.IsStopped = st.Stopped
	s.IsPaused = st.Paused
	s.IsPlaying = st.IsPlaying()

	if t := st.Track; t != nil {
		s.applyTrack(t.URI, t.Name, t.ArtistNames, t.AlbumName, t.CoverURL(), t.Duration, now)
		s.anchor(t.Position, now)
	} else {
		s.anchor(0, now)
	}
}

// applyTrack updates metadata, refreshing the position anchor to zero when
// the track changed. The very first sync does not re-anchor: the snapshot's
// position is already correct for a track that started before we connected.
func (s *State) applyTrack(uri, title string, artists []string, album, cover string, duration int64, now time.Time) {
	trackChanged := uri != "" && s.TrackURI != "" && uri != s.TrackURI
	s.TrackURI = uri
	s.Title = title
	s.Artists = artists
	s.Album = album
	s.AlbumCoverURL = cover
	if duration > 0 {
		s.Duration = duration
	}
	if trackChanged {
		s.anchor(0, now)
	}
}

// ApplyEvent applies a single decoded event to the state. It returns true
// when the event carries no position information and the caller should
// resynchronize from GET /status (playing/paused do not include one).
func (s *State) ApplyEvent(ev api.Event, now time.Time) bool {
	switch ev.Type {
	case api.EventMetadata:
		// The metadata payload is an ApiTrack, including position.
		var t api.Track
		if jsonUnmarshal(ev.Data, &t) {
			s.applyTrack(t.URI, t.Name, t.ArtistNames, t.AlbumName, t.CoverURL(), t.Duration, now)
			s.anchor(t.Position, now)
		}
		return false

	case api.EventWillPlay:
		// Only announces the upcoming uri; metadata follows separately.
		return false

	case api.EventPlaying:
		s.IsPlaying = true
		s.IsPaused = false
		s.IsStopped = false
		s.Error = ""
		var d api.TrackChangeData
		if jsonUnmarshal(ev.Data, &d) && !d.Resume {
			// A fresh start: position begins at zero.
			s.anchor(0, now)
		}
		// Resuming: the event carries no position, ask /status.
		return d.Resume

	case api.EventPaused:
		s.IsPlaying = false
		s.IsPaused = true
		// No position in the payload; resynchronize.
		return true

	case api.EventSeek:
		var d api.SeekData
		if jsonUnmarshal(ev.Data, &d) {
			// A seek always resets the anchor timestamp.
			s.anchor(d.Position, now)
			if d.Duration > 0 {
				s.Duration = d.Duration
			}
		}
		return false

	case api.EventNotPlaying:
		s.IsPlaying = false
		return false

	case api.EventStopped:
		s.IsStopped = true
		s.IsPlaying = false
		s.IsPaused = false
		s.anchor(0, now)
		return false

	case api.EventPlaybackError:
		var d api.PlaybackErrorData
		if jsonUnmarshal(ev.Data, &d) {
			s.Error = d.Message
		}
		return false

	default:
		// volume, shuffle_context, repeat_*, active, inactive, queue,
		// cluster, playback_ready: not rendered by the first prototype.
		return false
	}
}
