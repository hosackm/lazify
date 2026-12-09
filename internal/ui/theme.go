package ui

import (
	"os"

	"github.com/charmbracelet/lipgloss"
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
	Text lipgloss.Color
	// Dim is secondary text (artists, hints, timestamps). Keep it light
	// enough to read on dark terminals.
	Dim lipgloss.Color
	// Accent drives the progress bar.
	Accent lipgloss.Color
	// State colors for the status line.
	Ok, Warn, Err lipgloss.Color
	// BoxEdge draws borders (artwork placeholder, search box).
	BoxEdge lipgloss.Color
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

// ThemeFromEnv builds the active theme from LAZIFY_THEME_* environment
// variables overlaid on the default palette. Values may be hex ("#c0caf5")
// or ANSI 0–255 ("249").
func ThemeFromEnv() Theme {
	t := DefaultTheme
	apply := func(env string, dst *lipgloss.Color) {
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
