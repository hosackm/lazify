package ui

import (
	"fmt"
	"image/color"
	"os"

	"charm.land/lipgloss/v2"
)

// Theme holds every color the UI uses. Rendering reads the active theme
// at render time, so customization is a matter of replacing entries and
// calling SetTheme — no view code changes.
//
// To customize (once config support lands): build a Theme from the
// default, override fields, and SetTheme it before the program starts.
// Values may be ANSI 0–255 ("249") or hex ("#c0c0c0").
type Theme struct {
	// Text is the primary foreground color (track titles, the query).
	Text color.Color
	// Dim is secondary text (artists, hints, timestamps). Keep it light
	// enough to read on dark terminals.
	Dim color.Color
	// Accent drives the progress bar.
	Accent color.Color
	// State colors for the status line.
	Ok, Warn, Err color.Color
	// BoxEdge draws borders (artwork placeholder, search box).
	BoxEdge color.Color
}

// DefaultTheme is the shipped palette. The grays sit deliberately light:
// darker "subtle" grays proved illegible on real terminals.
var DefaultTheme = Theme{
	Text:    lipgloss.Color("253"),
	Dim:     lipgloss.Color("250"),
	Accent:  lipgloss.Color("219"), // warm pink
	Ok:      lipgloss.Color("46"),
	Warn:    lipgloss.Color("214"),
	Err:     lipgloss.Color("196"),
	BoxEdge: lipgloss.Color("243"),
}

// theme is the active palette. Package-level so view helpers without
// model access (progressBar, statusLine) can use it too.
var theme = DefaultTheme

// SetTheme swaps the active palette. Call before the program starts.
func SetTheme(t Theme) { theme = t }

// Apply overrides theme roles from role->color strings, e.g.
// {"accent": "#f5c2e7", "dim": "249"}. Roles: text, dim, accent, ok,
// warn, err, box_edge. Unknown roles are rejected.
func (t Theme) Apply(values map[string]string) (Theme, error) {
	roles := map[string]*color.Color{
		"text": &t.Text, "dim": &t.Dim, "accent": &t.Accent,
		"ok": &t.Ok, "warn": &t.Warn, "err": &t.Err,
		"box_edge": &t.BoxEdge,
	}
	for role, v := range values {
		dst, ok := roles[role]
		if !ok {
			return t, fmt.Errorf("unknown theme role %q (want one of: text, dim, accent, ok, warn, err, box_edge)", role)
		}
		*dst = lipgloss.Color(v)
	}
	return t, nil
}

// ThemeFromEnv builds the active theme from LAZIFY_THEME_* environment
// variables overlaid on the default palette. Values may be hex ("#c0caf5")
// or ANSI 0–255 ("249").
func ThemeFromEnv() Theme {
	return ThemeFromEnvOver(DefaultTheme)
}

// ThemeFromEnvOver is ThemeFromEnv with base as the starting palette —
// used to layer environment overrides on top of config-file values.
func ThemeFromEnvOver(base Theme) Theme {
	t := base
	apply := func(env string, dst *color.Color) {
		if v := os.Getenv(env); v != "" {
			*dst = lipgloss.Color(v)
		}
	}
	apply("LAZIFY_THEME_TEXT", &t.Text)
	apply("LAZIFY_THEME_DIM", &t.Dim)
	apply("LAZIFY_THEME_ACCENT", &t.Accent)
	apply("LAZIFY_THEME_OK", &t.Ok)
	apply("LAZIFY_THEME_WARN", &t.Warn)
	apply("LAZIFY_THEME_ERR", &t.Err)
	apply("LAZIFY_THEME_BOX_EDGE", &t.BoxEdge)
	return t
}
