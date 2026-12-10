package artcache

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPutGet(t *testing.T) {
	c, err := New(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get("https://i.scdn.co/image/abc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get on empty cache = %v, want ErrNotFound", err)
	}
	data := []byte{0xff, 0xd8, 0xff, 1, 2, 3}
	if err := c.Put("https://i.scdn.co/image/abc", data); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get("https://i.scdn.co/image/abc")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("Get = %v, want %v", got, data)
	}
	// Distinct URLs map to distinct files.
	if err := c.Put("https://i.scdn.co/image/def", data); err != nil {
		t.Fatal(err)
	}
	if c.Path("https://i.scdn.co/image/abc") == c.Path("https://i.scdn.co/image/def") {
		t.Fatal("different URLs share a cache file")
	}
	if err := c.Remove("https://i.scdn.co/image/abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get("https://i.scdn.co/image/abc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Remove = %v, want ErrNotFound", err)
	}
	// Removing a missing entry is not an error.
	if err := c.Remove("https://i.scdn.co/image/abc"); err != nil {
		t.Fatalf("Remove of missing entry: %v", err)
	}
}

func TestNilCacheIsDisabled(t *testing.T) {
	var c *Cache
	if _, err := c.Get("x"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Get on nil cache = %v, want ErrDisabled", err)
	}
	if err := c.Put("x", nil); err != nil {
		t.Fatalf("Put on nil cache = %v, want nil", err)
	}
	if err := c.Remove("x"); err != nil {
		t.Fatalf("Remove on nil cache = %v, want nil", err)
	}
}

func TestPutOverwrites(t *testing.T) {
	c, _ := New(t.TempDir(), 0)
	_ = c.Put("u", []byte("old"))
	_ = c.Put("u", []byte("new"))
	got, err := c.Get("u")
	if err != nil || string(got) != "new" {
		t.Fatalf("Get = %q, %v; want %q", got, err, "new")
	}
	// No temporary files are left behind.
	entries, _ := os.ReadDir(c.Dir())
	if len(entries) != 1 {
		t.Fatalf("cache dir has %d entries, want 1", len(entries))
	}
}

func TestEvictLeastRecentlyUsed(t *testing.T) {
	c, _ := New(t.TempDir(), 25) // room for two 10-byte entries
	for _, u := range []string{"a", "b", "c"} {
		if err := c.Put(u, bytes.Repeat([]byte("x"), 10)); err != nil {
			t.Fatal(err)
		}
	}
	// "a" was the least recently used and must have been evicted.
	if _, err := c.Get("a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("oldest entry survived eviction (err=%v)", err)
	}
	for _, u := range []string{"b", "c"} {
		if _, err := c.Get(u); err != nil {
			t.Fatalf("entry %q evicted unexpectedly: %v", u, err)
		}
	}

	// Touching an entry keeps it: refresh "b", then add "d" so that "c"
	// becomes the least recently used and is the one evicted.
	if _, err := c.Get("b"); err != nil {
		t.Fatal(err)
	}
	// Make the touch unambiguous: chtimes has coarse resolution on some
	// filesystems, so push "b" explicitly into the future.
	_ = os.Chtimes(c.Path("b"), farFuture(), farFuture())
	if err := c.Put("d", bytes.Repeat([]byte("x"), 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get("b"); err != nil {
		t.Fatalf("recently used entry %q evicted: %v", "b", err)
	}
	if _, err := c.Get("c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("entry %q should have been evicted (err=%v)", "c", err)
	}
}

func TestEvictSweepsStaleTempFiles(t *testing.T) {
	c, _ := New(t.TempDir(), 25)
	stale := filepath.Join(c.Dir(), "leftover.tmp")
	if err := os.WriteFile(stale, []byte("half-written"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := farPast()
	_ = os.Chtimes(stale, old, old)
	_ = c.Put("a", bytes.Repeat([]byte("x"), 10))
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale temp file not swept (err=%v)", err)
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"0":       0,
		"1024":    1024,
		"1KB":     1 << 10,
		"10MB":    10 << 20,
		"1.5GB":   3 << 29,
		"100 B":   100,
		"256MiB":  -1, // not a supported suffix -> parse error
		"-5":      -1,
		"garbage": -1,
	}
	for in, want := range cases {
		got, err := ParseSize(in)
		if want == -1 {
			if err == nil {
				t.Errorf("ParseSize(%q) = %d, want error", in, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func farFuture() time.Time {
	return time.Now().Add(time.Hour)
}

func farPast() time.Time {
	return time.Now().Add(-2 * time.Hour)
}
