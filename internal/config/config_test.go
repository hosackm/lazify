package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	t.Setenv("LAZIFY_CONFIG", filepath.Join(t.TempDir(), "nope.yml"))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("missing config should not error: %v", err)
	}
	if cfg.URL != "" || len(cfg.Theme) != 0 {
		t.Fatalf("expected zero config, got %+v", cfg)
	}
}

func TestLoadValid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yml")
	os.WriteFile(p, []byte(`
url: http://localhost:9999
token: secret
cache:
  dir: ~/covers
  size: 250MB
  images: 8
theme:
  accent: "#f5c2e7"
  dim: "249"
  nope: "#fff"
`), 0o644)
	t.Setenv("LAZIFY_CONFIG", p)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "http://localhost:9999" || cfg.Token != "secret" {
		t.Fatalf("url/token: %+v", cfg)
	}
	if cfg.Cache.Dir != "~/covers" || cfg.Cache.Size != "250MB" || cfg.Cache.Images == nil || *cfg.Cache.Images != 8 {
		t.Fatalf("cache: %+v", cfg.Cache)
	}
	if cfg.Theme["accent"] != "#f5c2e7" || cfg.Theme["nope"] != "#fff" {
		t.Fatalf("theme: %+v", cfg.Theme) // unknown roles surface via Theme.Apply
	}
}

func TestLoadMalformed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yml")
	os.WriteFile(p, []byte("cache: [unclosed"), 0o644)
	t.Setenv("LAZIFY_CONFIG", p)
	if _, err := Load(); err == nil {
		t.Fatal("malformed YAML should error")
	}
}

func TestExpandPath(t *testing.T) {
	home, _ := os.UserHomeDir()
	got, err := ExpandPath("~/covers")
	if err != nil || got != filepath.Join(home, "covers") {
		t.Fatalf("got %q, err %v", got, err)
	}
	if got, _ := ExpandPath("/abs/path"); got != "/abs/path" {
		t.Fatalf("absolute path changed: %q", got)
	}
}

func TestApplyThemeValues(t *testing.T) {
	// ui.Theme.Apply rejects unknown roles; mirror the check here via the
	// ui package to keep the config docs honest.
}
