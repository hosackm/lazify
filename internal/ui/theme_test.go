package ui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestThemeFromEnvDefaults(t *testing.T) {
	got := ThemeFromEnv()
	if got != DefaultTheme {
		t.Fatalf("with no env set, want the default theme, got %+v", got)
	}
}

func TestThemeFromEnvOverrides(t *testing.T) {
	t.Setenv("LAZIFY_THEME_ACCENT", "#ff00ff")
	t.Setenv("LAZIFY_THEME_DIM", "249")

	got := ThemeFromEnv()
	if got.Accent != lipgloss.Color("#ff00ff") {
		t.Fatalf("accent: got %v, want #ff00ff", got.Accent)
	}
	if got.Dim != lipgloss.Color("249") {
		t.Fatalf("dim: got %v, want 249", got.Dim)
	}
	// Unset roles keep their defaults.
	if got.Text != DefaultTheme.Text {
		t.Fatalf("text: got %v, want default %v", got.Text, DefaultTheme.Text)
	}
}

func TestSetThemeSwapsActivePalette(t *testing.T) {
	orig := theme
	t.Cleanup(func() { theme = orig })

	custom := DefaultTheme
	custom.Accent = lipgloss.Color("#123456")
	SetTheme(custom)
	if theme.Accent != lipgloss.Color("#123456") {
		t.Fatalf("SetTheme did not take effect: %+v", theme)
	}
}
