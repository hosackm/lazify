// Command player is a read-only TUI client for the go-librespot daemon.
//
// It is a prototype of the design in plan/plan.md. The TUI only observes
// playback; closing it never interrupts the daemon.
//
// It is safe to run inside Neovim's :terminal (see nvim/lazify.lua): SIGINT,
// SIGTERM and SIGHUP are caught and trigger a graceful Bubble Tea shutdown
// that restores the terminal before exiting.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/bubbletea"
	"github.com/hosackm/lazify/internal/api"
	"github.com/hosackm/lazify/internal/ui"
)

func main() {
	defaultURL := os.Getenv("LAZIFY_URL")
	if defaultURL == "" {
		defaultURL = "http://localhost:3678"
	}
	url := flag.String("url", defaultURL, "go-librespot web API base URL")
	token := flag.String("token", os.Getenv("LAZIFY_TOKEN"), "optional bearer token for the web API")
	noArtwork := flag.Bool("no-artwork", false, "disable artwork fetching")
	flag.Parse()

	if err := run(*url, *token, *noArtwork); err != nil {
		fmt.Fprintln(os.Stderr, "lazify:", err)
		os.Exit(1)
	}
}

func run(base, token string, noArtwork bool) error {
	// Colorscheme passthrough: the Neovim plugin exports LAZIFY_THEME_*
	// built from the active colorscheme; a bare terminal run keeps the
	// default palette.
	ui.SetTheme(ui.ThemeFromEnv())

	// Catch every signal a terminal host may send us: Ctrl-C inside a
	// normal terminal (SIGINT), :q / bdelete in Neovim (SIGHUP), or an
	// external kill (SIGTERM). Cancelling the context makes the Bubble Tea
	// program shut down gracefully and restore the terminal.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt, syscall.SIGTERM, syscall.SIGHUP,
	)
	defer stop()

	// Subscribe to events BEFORE fetching the initial snapshot so no
	// event can be missed in between. Events arriving before the first
	// snapshot are queued by the model.
	events, err := api.NewEvents(base, token)
	if err != nil {
		return err
	}
	go events.Run(ctx)

	client := api.NewClient(base)
	model := ui.NewModel(client, events.Events, events.Reconnected, noArtwork)

	program := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithContext(ctx),
	)

	_, err = program.Run()
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("tui: %w", err)
	}
	return nil
}
