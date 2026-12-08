package api

// Types mirroring the go-librespot (devgianlu) web API.
//
// GET /status returns a flat PlayerStatus document; the /events WebSocket
// streams {"type": "...", "data": {...}} envelopes.

// Status is the GET /status response.
type Status struct {
	Username   string `json:"username"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`

	Stopped   bool `json:"stopped"`
	Paused    bool `json:"paused"`
	Buffering bool `json:"buffering"`

	Track *Track `json:"track"`

	ContextURI  string `json:"context_uri"`
	ContextName string `json:"context_name"`

	ShuffleContext bool `json:"shuffle_context"`
	RepeatContext  bool `json:"repeat_context"`
	RepeatTrack    bool `json:"repeat_track"`

	Volume      int32 `json:"volume"` // percent
	VolumeSteps int32 `json:"volume_steps"`
}

// IsPlaying reports whether audio is actively playing.
func (s *Status) IsPlaying() bool {
	return s != nil && !s.Stopped && !s.Paused
}

// Track is the API track description, also used as the payload of
// metadata events. Position is the playback position in milliseconds at
// the moment the status/event was produced.
type Track struct {
	URI string `json:"uri"`

	Name        string   `json:"name"`
	ArtistNames []string `json:"artist_names"`
	ArtistUris  []string `json:"artist_uris"`

	AlbumName string `json:"album_name"`
	AlbumURI  string `json:"album_uri"`

	// AlbumCoverURL is nil-able in JSON when unknown.
	AlbumCoverURL *string `json:"album_cover_url"`

	Duration int64 `json:"duration"`
	Position int64 `json:"position"`

	Format     string `json:"format"`
	Codec      string `json:"codec"`
	Bitrate    *int   `json:"bitrate"`
	SampleRate *int   `json:"sample_rate"`
}

// CoverURL returns the album cover URL or "" when unavailable.
func (t *Track) CoverURL() string {
	if t == nil || t.AlbumCoverURL == nil {
		return ""
	}
	return *t.AlbumCoverURL
}

// Volume is the payload of volume events.
type Volume struct {
	Max   uint32 `json:"max"`
	Value uint32 `json:"value"`
}
