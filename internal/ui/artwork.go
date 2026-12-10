package ui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // register JPEG decoder for Spotify covers
	_ "image/png"  // register PNG decoder
	"io"
	"net/http"

	"charm.land/bubbletea/v2"
	"github.com/hosackm/lazify/internal/api"
	"github.com/hosackm/lazify/internal/artwork"
	"golang.org/x/image/draw"
)

// DefaultCachedArtwork bounds the decoded images kept in memory when the
// configuration does not say otherwise. A decoded cover costs 0.6–1.6 MB;
// beyond the limit the least recently displayed ones are dropped and
// re-decoded from the disk cache when needed again.
const DefaultCachedArtwork = 16

// maxImageBytes caps how much a single cover download may read.
const maxImageBytes = 8 << 20

// handleEvent applies an event against the player state. Events that arrive
// before the initial status snapshot are queued (see plan.md). Returns a
// fetchStatus command when the state needs resynchronization.
func (m *Model) handleEvent(ev api.Event) tea.Cmd {
	if !m.synced {
		m.pending = append(m.pending, ev)
		return nil
	}
	needsFetch := m.st.ApplyEvent(ev, timeNow())
	var cmd tea.Cmd
	if needsFetch {
		cmd = fetchStatus(m.client)
	}
	if c := m.syncArtwork(); c != nil {
		cmd = tea.Batch(cmd, c)
	}
	return cmd
}

// syncArtwork makes sure we are loading the artwork for the current cover
// URL, consulting the caches first.
func (m *Model) syncArtwork() tea.Cmd {
	if m.noArtwork {
		return nil
	}
	url := m.st.AlbumCoverURL
	if url == "" {
		m.st.ArtworkURL = ""
		return nil
	}
	if m.st.ArtworkURL == url {
		return nil
	}
	if _, ok := m.artWork[url]; ok {
		m.touchArtwork(url)
		m.st.ArtworkURL = url
		return nil
	}
	if m.artLoading == url {
		return nil
	}
	m.artLoading = url
	return fetchArtwork(m.artStore, url)
}

// fetchArtwork loads the cover for url from the disk cache when possible
// and from the network otherwise, storing a fresh download on disk.
func fetchArtwork(store *artwork.Cache, url string) tea.Cmd {
	return func() tea.Msg {
		img, err := loadArtwork(store, url)
		return artworkMsg{url: url, img: img, err: err}
	}
}

// setArtwork stores a fetched image and marks the loading slot free.
func (m *Model) setArtwork(msg artworkMsg) {
	if msg.url == m.artLoading {
		m.artLoading = ""
	}
	if msg.err != nil || msg.img == nil {
		m.artErr = "artwork unavailable"
		return
	}
	m.artErr = ""
	m.cacheArtwork(msg.url, msg.img)
	if m.st.AlbumCoverURL == msg.url {
		m.touchArtwork(msg.url)
		m.st.ArtworkURL = msg.url
	}
}

// cacheArtwork adds a decoded image to the in-memory cache, evicting the
// least recently displayed entries beyond maxCachedArtwork.
func (m *Model) cacheArtwork(url string, img image.Image) {
	m.artWork[url] = img
	m.touchArtwork(url)
	for len(m.artOrder) > m.maxCachedArtwork {
		oldest := m.artOrder[0]
		m.artOrder = m.artOrder[1:]
		if oldest != m.st.ArtworkURL {
			delete(m.artWork, oldest)
		}
	}
}

// touchArtwork marks url as most recently used.
func (m *Model) touchArtwork(url string) {
	for i, u := range m.artOrder {
		if u == url {
			m.artOrder = append(m.artOrder[:i], m.artOrder[i+1:]...)
			break
		}
	}
	m.artOrder = append(m.artOrder, url)
}

// artworkImage returns the image to render, or nil for the placeholder.
func (m *Model) artworkImage() image.Image {
	if m.st.ArtworkURL == "" {
		return nil
	}
	return m.artWork[m.st.ArtworkURL]
}

// loadArtwork returns the decoded cover for url. The disk cache is
// consulted first; a cached file that does not decode is removed and
// treated as a miss. A fresh download is stored before it is returned so
// the next run needs no network. store may be nil.
func loadArtwork(store *artwork.Cache, url string) (image.Image, error) {
	if data, err := store.Get(url); err == nil {
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			return img, nil
		}
		_ = store.Remove(url)
	}
	data, err := downloadImage(url)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	_ = store.Put(url, data)
	return img, nil
}

// downloadImage fetches an image without blocking the update loop. The
// format is detected from the content itself; Spotify cover URLs are
// typically JPEG or PNG.
func downloadImage(url string) ([]byte, error) {
	resp, err := httpGet(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
}

// scaleImage resizes img to exactly w x h pixels.
func scaleImage(img image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}
