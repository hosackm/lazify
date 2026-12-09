//go:build !windows

package ui

import (
	"os"
	"syscall"
	"unsafe"
)

type winsize struct {
	rows, cols, x, y uint16
}

// terminalSize queries the actual size of the controlling terminal via
// TIOCGWINSZ. Used as a resize fallback: SIGWINCH can be lost when the
// host (e.g. a Neovim floating window) resizes the pty in ways that
// don't reliably deliver the signal.
func terminalSize() (w, h int, err error) {
	var ws winsize
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		os.Stdout.Fd(),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&ws)),
	)
	if errno != 0 {
		return 0, 0, errno
	}
	return int(ws.cols), int(ws.rows), nil
}
