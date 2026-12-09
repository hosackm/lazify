package ui

import (
	"strings"
	"testing"
)

func TestSpliceLinePlain(t *testing.T) {
	got := spliceLine("hello world", "BOX", 2)
	// "he" + "BOX" + unconditional reset + remainder after visible col 5
	if want := "heBOX\x1b[0m world"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSpliceLineShorterThanColumn(t *testing.T) {
	got := spliceLine("ab", "BOX", 4)
	if want := "ab  BOX\x1b[0m"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSpliceLineAnsiBeforeColumn(t *testing.T) {
	line := "\x1b[31mred\x1b[0m rest"
	got := spliceLine(line, "BOX", 7)
	// "red" occupies cols 0..2, space col 3, "rest" cols 4..7 → splice after col 7 drops nothing
	if !strings.Contains(got, "BOX") {
		t.Fatalf("expected BOX in %q", got)
	}
	if !strings.Contains(got, "\x1b[31m") {
		t.Fatalf("expected leading color code preserved in %q", got)
	}
}

func TestSpliceLineAnsiInCoveredRegion(t *testing.T) {
	// A colored segment partially covered by the splice: covered escape
	// codes must be dropped, not emitted.
	line := "\x1b[31mredredred\x1b[0m"
	got := spliceLine(line, "BOX", 2)
	if strings.Count(got, "\x1b[31m") != 1 {
		t.Fatalf("expected exactly one color code, got %q", got)
	}
	if !strings.HasPrefix(got, "\x1b[31mre") {
		t.Fatalf("expected preserved prefix, got %q", got)
	}
	if !strings.HasSuffix(got, "\x1b[0m") {
		t.Fatalf("expected reset after box, got %q", got)
	}
}

func TestOverlayPlacesBoxLines(t *testing.T) {
	base := strings.Repeat("0123456789\n", 4) + "0123456789"
	box := "AAAAAAAAAA\nBBBBBBBBBB"
	got := overlay(base, box, 1, 0)
	lines := strings.Split(got, "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines, got %d", len(lines))
	}
	if lines[1] != "AAAAAAAAAA\x1b[0m" || lines[2] != "BBBBBBBBBB\x1b[0m" {
		t.Fatalf("box not placed at rows 1-2: %q", got)
	}
	if lines[0] != "0123456789" {
		t.Fatalf("row 0 damaged: %q", lines[0])
	}
}
