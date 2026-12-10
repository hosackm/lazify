package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/hosackm/lazify/internal/artwork"
)

// pngBytes encodes a tiny PNG so tests do not depend on external files.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestLoadArtworkDiskCache verifies that a cover is downloaded once and
// then served from the disk cache.
func TestLoadArtworkDiskCache(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write(pngBytes(t))
	}))
	defer srv.Close()

	store, err := artwork.New(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		img, err := loadArtwork(store, srv.URL+"/cover")
		if err != nil || img == nil {
			t.Fatalf("load #%d: img=%v err=%v", i, img, err)
		}
		if img.Bounds() != image.Rect(0, 0, 2, 2) {
			t.Fatalf("load #%d: bounds = %v", i, img.Bounds())
		}
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("cover downloaded %d times, want 1", got)
	}

	// A new process (fresh in-memory state) still gets it from disk.
	if _, err := os.Stat(store.Path(srv.URL + "/cover")); err != nil {
		t.Fatalf("cover not stored on disk: %v", err)
	}
}

// TestLoadArtworkCorruptCacheEntry verifies that a cached file that does
// not decode is dropped and fetched again.
func TestLoadArtworkCorruptCacheEntry(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write(pngBytes(t))
	}))
	defer srv.Close()
	url := srv.URL + "/cover"

	store, _ := artwork.New(t.TempDir(), 0)
	_ = store.Put(url, []byte("not an image"))

	if _, err := loadArtwork(store, url); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("cover downloaded %d times, want 1 after a corrupt entry", got)
	}
	if data, err := store.Get(url); err != nil || !bytes.Contains(data, []byte("PNG")) {
		t.Fatalf("corrupt entry not replaced: err=%v data=%q", err, data)
	}
}

// TestLoadArtworkNoCache verifies the store is optional.
func TestLoadArtworkNoCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(pngBytes(t))
	}))
	defer srv.Close()
	for i := 0; i < 2; i++ {
		if _, err := loadArtwork(nil, srv.URL+"/cover"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestArtworkMemoryCacheBounded verifies the in-memory cache evicts the
// least recently displayed covers beyond maxCachedArtwork, never the one
// on screen.
func TestArtworkMemoryCacheBounded(t *testing.T) {
	m := NewModel(nil, nil, nil, nil, false, 16)
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	urls := make([]string, m.maxCachedArtwork+5)
	for i := range urls {
		urls[i] = string(rune('a'+i)) + "cover"
	}
	for _, u := range urls {
		m.st.AlbumCoverURL = u
		m.setArtwork(artworkMsg{url: u, img: img})
	}
	if len(m.artWork) > m.maxCachedArtwork {
		t.Fatalf("memory cache holds %d images, want at most %d", len(m.artWork), m.maxCachedArtwork)
	}
	if m.artworkImage() == nil {
		t.Fatal("the cover on screen was evicted")
	}
	// The most recent entries are still there, the oldest are gone.
	for _, u := range urls[len(urls)-m.maxCachedArtwork:] {
		if _, ok := m.artWork[u]; !ok {
			t.Fatalf("recent cover %q evicted", u)
		}
	}
	if _, ok := m.artWork[urls[0]]; ok {
		t.Fatal("oldest cover was not evicted")
	}
}

// TestSyncArtworkMemoryHit verifies a known cover switches instantly
// without scheduling a fetch.
func TestSyncArtworkMemoryHit(t *testing.T) {
	m := NewModel(nil, nil, nil, nil, false, 16)
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	m.st.AlbumCoverURL = "u1"
	m.cacheArtwork("u1", img)
	m.st.AlbumCoverURL = "u2"
	m.st.AlbumCoverURL = "u1"
	if cmd := m.syncArtwork(); cmd != nil {
		t.Fatal("a memory hit scheduled a fetch")
	}
	if m.st.ArtworkURL != "u1" || m.artworkImage() == nil {
		t.Fatalf("ArtworkURL = %q, image = %v", m.st.ArtworkURL, m.artworkImage())
	}
}
