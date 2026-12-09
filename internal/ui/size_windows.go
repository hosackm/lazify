//go:build windows

package ui

import "errors"

// terminalSize is a stub on Windows, where SIGWINCH and TIOCGWINSZ do
// not exist; bubbletea's own resize handling covers Windows.
func terminalSize() (w, h int, err error) {
	return 0, 0, errors.New("terminal size detection not supported on windows")
}
