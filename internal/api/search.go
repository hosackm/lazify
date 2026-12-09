package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// SuggestionTrack is a track result from /search/suggestions.
type SuggestionTrack struct {
	URI           string   `json:"uri"`
	Name          string   `json:"name"`
	ArtistNames   []string `json:"artist_names"`
	AlbumName     string   `json:"album_name"`
	AlbumURI      string   `json:"album_uri"`
	AlbumCoverURL string   `json:"album_cover_url"`
	Duration      int64    `json:"duration"`
}

// SuggestionAlbum is an album result from /search/suggestions.
type SuggestionAlbum struct {
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	ArtistNames []string `json:"artist_names"`
	ImageURL    string   `json:"image_url"`
	Year        int      `json:"year"`
}

// SuggestionArtist is an artist result from /search/suggestions.
type SuggestionArtist struct {
	URI      string `json:"uri"`
	Name     string `json:"name"`
	ImageURL string `json:"image_url"`
}

// SuggestionPlaylist is a playlist result from /search/suggestions.
type SuggestionPlaylist struct {
	URI         string   `json:"uri"`
	Name        string   `json:"name"`
	OwnerName   string   `json:"owner_name"`
	Description string   `json:"description"`
	ImageURL    string   `json:"image_url"`
	ArtistNames []string `json:"artist_names"`
}

// Suggestions is the response of GET /search/suggestions?q=... All
// categories are returned in a single response; the UI decides which
// one to display.
type Suggestions struct {
	Tracks    []SuggestionTrack    `json:"tracks"`
	Albums    []SuggestionAlbum    `json:"albums"`
	Artists   []SuggestionArtist   `json:"artists"`
	Playlists []SuggestionPlaylist `json:"playlists"`
	Queries   []string             `json:"queries"`
}

// Suggestions queries the daemon's search suggestions endpoint.
func (c *Client) Suggestions(ctx context.Context, q string) (*Suggestions, error) {
	u := c.base + "/search/suggestions?q=" + url.QueryEscape(q)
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
		return nil, fmt.Errorf("GET /search/suggestions: %s", resp.Status)
	}
	s := &Suggestions{}
	if err := json.NewDecoder(resp.Body).Decode(s); err != nil {
		return nil, fmt.Errorf("decode suggestions: %w", err)
	}
	return s, nil
}

// Play starts playback of the given Spotify URI (track, album, artist
// or playlist) via POST /player/play.
func (c *Client) Play(ctx context.Context, uri string) error {
	body, err := json.Marshal(map[string]string{"uri": uri})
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
