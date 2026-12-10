// Package config loads the lazify configuration file: a YAML document
// mirroring the environment variables, at
// $XDG_CONFIG_HOME/lazify/config.yml (default ~/.config/lazify/config.yml).
//
// Precedence: command-line flags > environment variables > config file >
// built-in defaults. The environment wins over the file so existing
// setups (shell exports, the Neovim plugin's passthrough) keep working
// unchanged.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the parsed configuration file. Zero values mean "not set";
// callers fall back to environment variables and then defaults.
type Config struct {
	URL   string            `yaml:"url"`
	Token string            `yaml:"token"`
	Cache Cache             `yaml:"cache"`
	Theme map[string]string `yaml:"theme"` // role -> color, e.g. accent: "#f5c2e7"
}

// Cache holds the artwork cache settings.
type Cache struct {
	// Dir is the on-disk cover cache directory (~ expanded).
	Dir string `yaml:"dir"`
	// Size is the disk eviction limit: bytes or B/KB/MB/GB ("100MB");
	// 0 disables eviction. Mirrors LAZIFY_CACHE_SIZE.
	Size string `yaml:"size"`
	// Images is how many decoded covers to keep in memory (default 16).
	Images *int `yaml:"images"`
}

// Path returns the config file location: $LAZIFY_CONFIG if set, else
// $XDG_CONFIG_HOME/lazify/config.yml, defaulting to
// ~/.config/lazify/config.yml. (Intentionally not os.UserConfigDir: on
// macOS that is ~/Library/Application Support, and the XDG location is
// what TUI conventions — and this project — use.)
func Path() (string, error) {
	if p := os.Getenv("LAZIFY_CONFIG"); p != "" {
		return p, nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "lazify", "config.yml"), nil
}

// Load reads the config file. A missing file returns a zero Config and
// no error (everything falls back to defaults). An unreadable or
// malformed file is an error: a typo in the file should not be silently
// ignored.
func Load() (Config, error) {
	var cfg Config
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

// ExpandPath resolves a leading ~ to the user's home directory.
func ExpandPath(p string) (string, error) {
	if p == "" || p[0] != '~' {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~")), nil
}
