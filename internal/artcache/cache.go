// Package artcache is a small on-disk cache for album cover images keyed
// by their URL.
//
// go-librespot does not proxy or cache artwork: its API only names the
// Spotify CDN URL of a cover (https://i.scdn.co/image/<id>), so every client
// downloads the image itself. Spotify's URLs are content addressed, which
// makes them safe to cache without expiry. The raw bytes are stored as
// served; decoding stays with the caller.
//
// Files are named after the SHA-256 of the URL. When a size limit is set,
// least-recently-used entries are evicted after each write; "use" is the
// file access time, which Get refreshes explicitly so the cache behaves
// the same on noatime mounts.
package artcache

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound is returned by Get when the URL is not cached.
var ErrNotFound = errors.New("artcache: not found")

// ErrDisabled is returned by a nil *Cache, so callers can use a cache
// that failed to initialize as if caching were switched off.
var ErrDisabled = errors.New("artcache: disabled")

// DefaultSizeLimit bounds the cache unless LAZIFY_CACHE_SIZE says otherwise.
const DefaultSizeLimit = 256 << 20 // 256 MiB

// Cache stores images under Dir.
type Cache struct {
	dir   string
	limit int64 // bytes; 0 means unbounded
}

// DefaultDir returns the cache directory: $LAZIFY_CACHE_DIR if set, else
// <user cache dir>/lazify/artwork (e.g. ~/.cache/lazify/artwork on Linux,
// ~/Library/Caches/lazify/artwork on macOS).
func DefaultDir() (string, error) {
	if d := os.Getenv("LAZIFY_CACHE_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "lazify", "artwork"), nil
}

// SizeLimitFromEnv returns the configured size limit in bytes, using
// DefaultSizeLimit when LAZIFY_CACHE_SIZE is unset. Accepted values are a
// plain byte count or a number with a B, KB, MB or GB suffix (e.g. "100MB");
// "0" disables eviction. It returns -1 when the value cannot be parsed.
func SizeLimitFromEnv() (int64, error) {
	v := os.Getenv("LAZIFY_CACHE_SIZE")
	if v == "" {
		return DefaultSizeLimit, nil
	}
	n, err := ParseSize(v)
	if err != nil {
		return -1, err
	}
	return n, nil
}

// ParseSize parses a byte size such as "1048576", "10MB" or "1.5GB".
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	mult := int64(1)
	switch {
	case len(s) > 2 && (s[len(s)-2:] == "KB" || s[len(s)-2:] == "MB" || s[len(s)-2:] == "GB"):
		unit := s[len(s)-2:]
		s = s[:len(s)-2]
		switch unit {
		case "KB":
			mult = 1 << 10
		case "MB":
			mult = 1 << 20
		case "GB":
			mult = 1 << 30
		}
	case len(s) > 1 && s[len(s)-1] == 'B':
		s = s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 {
		return -1, errors.New("invalid size " + strconv.Quote(s))
	}
	return int64(f * float64(mult)), nil
}

// New opens the cache rooted at dir, creating it when missing. A limit
// greater than zero keeps the directory under that many bytes; zero or a
// negative limit disables eviction.
func New(dir string, limit int64) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Cache{dir: dir, limit: limit}, nil
}

// Dir returns the cache directory.
func (c *Cache) Dir() string { return c.dir }

// Path returns the file backing url.
func (c *Cache) Path(url string) string {
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:]))
}

// Get returns the cached bytes for url, or ErrNotFound. A nil cache
// returns ErrDisabled.
func (c *Cache) Get(url string) ([]byte, error) {
	if c == nil {
		return nil, ErrDisabled
	}
	p := c.Path(url)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	// Mark as recently used for the LRU eviction.
	_ = os.Chtimes(p, time.Now(), time.Time{})
	return data, nil
}

// Put stores data for url, written atomically (temporary file + rename) so
// an interrupted write can never leave a truncated entry behind. A nil
// cache is a no-op.
func (c *Cache) Put(url string, data []byte) error {
	if c == nil {
		return nil
	}
	tmp, err := os.CreateTemp(c.dir, "*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, c.Path(url)); err != nil {
		os.Remove(name)
		return err
	}
	if c.limit > 0 {
		c.evict()
	}
	return nil
}

// Remove deletes the entry for url, e.g. when it cannot be decoded.
func (c *Cache) Remove(url string) error {
	if c == nil {
		return nil
	}
	if err := os.Remove(c.Path(url)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// evict deletes least-recently-used files until the directory fits in the
// limit. Leftover temporary files older than an hour are swept too.
func (c *Cache) evict() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type file struct {
		path  string
		size  int64
		atime time.Time
	}
	var files []file
	var total int64
	stale := time.Now().Add(-time.Hour)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(c.dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		if filepath.Ext(e.Name()) == ".tmp" {
			if info.ModTime().Before(stale) {
				os.Remove(p)
			}
			continue
		}
		files = append(files, file{p, info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= c.limit {
		return
	}
	// os.Chtimes sets atime and mtime together, so mtime doubles as the
	// last-use stamp. Sort oldest first and drop until we fit.
	for i := 1; i < len(files); i++ {
		for j := i; j > 0 && files[j].atime.Before(files[j-1].atime); j-- {
			files[j], files[j-1] = files[j-1], files[j]
		}
	}
	for _, f := range files {
		if total <= c.limit {
			break
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
}
