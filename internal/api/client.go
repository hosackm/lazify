package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client is a small HTTP client for the go-librespot web API.
type Client struct {
	base string
	hc   *http.Client
}

// NewClient creates a client for a base URL such as http://localhost:3678.
func NewClient(base string) *Client {
	return &Client{
		base: base,
		hc:   &http.Client{Timeout: 5 * time.Second},
	}
}

// Status fetches the current player state.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/status", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /status: %s", resp.Status)
	}
	st := &Status{}
	if err := json.NewDecoder(resp.Body).Decode(st); err != nil {
		return nil, fmt.Errorf("decode status: %w", err)
	}
	return st, nil
}

// PlayPause toggles playback via POST /player/playpause.
func (c *Client) PlayPause(ctx context.Context) error {
	return c.post(ctx, "/player/playpause")
}

// Next skips to the next track via POST /player/next.
func (c *Client) Next(ctx context.Context) error {
	return c.post(ctx, "/player/next")
}

// Previous skips back to the previous track via POST /player/previous.
func (c *Client) Previous(ctx context.Context) error {
	return c.post(ctx, "/player/prev")
}

// post issues an empty-body POST and treats any status >= 300 as an error.
func (c *Client) post(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("POST %s: %s", path, resp.Status)
	}
	return nil
}
