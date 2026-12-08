package ui

import (
	"net/http"
	"time"
)

// httpGet performs a plain GET with a small timeout.
func httpGet(url string) (*http.Response, error) {
	hc := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lazify/0.1")
	return hc.Do(req)
}

// timeNow is a variable so tests could stub the clock if needed.
var timeNow = time.Now
