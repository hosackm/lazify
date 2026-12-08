package ui

import (
	"image"
	_ "image/jpeg" // register JPEG decoder for Spotify covers
	_ "image/png"  // register PNG decoder

	"github.com/charmbracelet/bubbletea"
	"github.com/hosackm/lazify/internal/api"
	"golang.org/x/image/draw"
)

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
// URL, consulting the cache first.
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
	if _, ok := m.artCache[url]; ok {
		m.st.ArtworkURL = url
		return nil
	}
	if m.artLoading == url {
		return nil
	}
	m.artLoading = url
	return fetchArtwork(url)
}

func fetchArtwork(url string) tea.Cmd {
	return func() tea.Msg {
		img, err := downloadImage(url)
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
	m.artCache[msg.url] = msg.img
	if m.st.AlbumCoverURL == msg.url {
		m.st.ArtworkURL = msg.url
	}
}

// artworkImage returns the image to render, or nil for the placeholder.
func (m *Model) artworkImage() image.Image {
	if m.st.ArtworkURL == "" {
		return nil
	}
	return m.artCache[m.st.ArtworkURL]
}

// downloadImage fetches and decodes an image without blocking the update
// loop. The format is detected from the content itself; Spotify cover URLs
// are typically JPEG or PNG.
func downloadImage(url string) (image.Image, error) {
	resp, err := httpGet(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// scaleImage resizes img to exactly w x h pixels.
func scaleImage(img image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}
