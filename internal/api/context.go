package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// TrackRef is the metadata of a single track as returned by the context
// listing.
type TrackRef struct {
	Name          string   `json:"name"`
	ArtistNames   []string `json:"artist_names"`
	ArtistUris    []string `json:"artist_uris"`
	AlbumName     string   `json:"album_name"`
	AlbumURI      string   `json:"album_uri"`
	AlbumCoverURL *string  `json:"album_cover_url"`
	Duration      int64    `json:"duration"`
}

// ContextTrack is one entry of a context listing. Track may be nil while
// the daemon's background sweep has not resolved the entry yet; URI is
// always present.
type ContextTrack struct {
	URI   string    `json:"uri"`
	Track *TrackRef `json:"track"`
}

// ContextTracks is the response of GET /context/tracks. The daemon
// enumerates contexts lazily: an initial response may have Ready=false
// and an empty track list; poll until Ready (and Cached == Length).
type ContextTracks struct {
	URI    string         `json:"uri"`
	Ready  bool           `json:"ready"`
	Length int            `json:"length"`
	Cached int            `json:"cached"`
	Tracks []ContextTrack `json:"tracks"`
}

// ContextTracks lists the tracks of a Spotify context (album, playlist,
// artist, show or collection).
func (c *Client) ContextTracks(ctx context.Context, uri string) (*ContextTracks, error) {
	u := c.base + "/context/tracks?uri=" + url.QueryEscape(uri)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /context/tracks: %s", resp.Status)
	}
	ct := &ContextTracks{}
	if err := json.NewDecoder(resp.Body).Decode(ct); err != nil {
		return nil, fmt.Errorf("decode context tracks: %w", err)
	}
	return ct, nil
}

// SearchAlbums queries the daemon's album search (GET /search/albums).
// Used to approximate an artist's discography: searching by artist name
// returns their albums (fuzzy, but ordered and complete in practice).
func (c *Client) SearchAlbums(ctx context.Context, q string, limit int) ([]SuggestionAlbum, error) {
	u := fmt.Sprintf("%s/search/albums?q=%s&limit=%d", c.base, url.QueryEscape(q), limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /search/albums: %s", resp.Status)
	}
	var page struct {
		Items []SuggestionAlbum `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, fmt.Errorf("decode album search: %w", err)
	}
	return page.Items, nil
}

// PlayInContext starts playback of the given context (album, playlist,
// artist) at trackURI, so subsequent tracks continue within that
// context. Implemented via POST /player/play with uri = context and
// skip_to_uri = track.
func (c *Client) PlayInContext(ctx context.Context, contextURI, trackURI string) error {
	body, err := json.Marshal(map[string]string{"uri": contextURI, "skip_to_uri": trackURI})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/player/play", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("POST /player/play: %s", resp.Status)
	}
	return nil
}
