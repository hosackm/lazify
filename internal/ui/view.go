package ui

import (
	"fmt"
	"image"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ANSI palette used across the view.
var (
	colorAccent  = lipgloss.Color("219") // warm pink
	colorDim     = lipgloss.Color("241")
	colorText    = lipgloss.Color("252")
	colorOk      = lipgloss.Color("46")
	colorWarn    = lipgloss.Color("214")
	colorErr     = lipgloss.Color("196")
	colorBoxEdge = lipgloss.Color("238")
)

// halfBlock is the upper half block character used for the artwork:
// each cell paints two vertical pixels (foreground = top, background = bottom).
const halfBlock = "▀"

// renderHalfBlocks converts an image into terminal cells using truecolor
// upper half blocks. This works in any truecolor terminal, including
// Neovim's :terminal.
func renderHalfBlocks(img image.Image, cellCols, cellRows int) string {
	pw, ph := cellCols, cellRows*2
	img = scaleImage(img, pw, ph)

	var b strings.Builder
	for y := 0; y < ph; y += 2 {
		var line strings.Builder
		for x := 0; x < pw; x++ {
			r1, g1, b1, _ := img.At(x, y).RGBA()
			r2, g2, b2, _ := img.At(x, y+1).RGBA()
			line.WriteString(fmt.Sprintf(
				"\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm%s",
				r1>>8, g1>>8, b1>>8,
				r2>>8, g2>>8, b2>>8,
				halfBlock,
			))
		}
		line.WriteString("\x1b[0m")
		b.WriteString(line.String())
		if y+2 < ph {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// placeholderArtwork renders a soft box with a note when no artwork is
// available or the image has not been fetched yet.
func placeholderArtwork(cellCols, cellRows int, label string) string {
	rows := make([]string, cellRows)
	for i := range rows {
		rows[i] = strings.Repeat(" ", cellCols)
	}
	mid := cellRows / 2
	msg := []rune(label)
	start := mid - len(msg)/2
	if start < 1 {
		start = 1
	}
	if start < cellRows {
		runes := []rune(rows[start])
		for i, ch := range msg {
			if 1+i < cellCols-1 {
				runes[1+i] = ch
			}
		}
		rows[start] = string(runes)
	}
	style := lipgloss.NewStyle().Foreground(colorDim)
	boxed := []string{
		strings.Repeat("─", cellCols+2),
	}
	for _, r := range rows {
		boxed = append(boxed, style.Render("│")+r+style.Render("│"))
	}
	boxed = append(boxed, style.Render(strings.Repeat("─", cellCols+2)))
	return strings.Join(boxed, "\n")
}

// formatTime renders milliseconds as m:ss.
func formatTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	total := ms / 1000
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// progressBar renders `1:24 ━━━━━━●━━━━ 4:12`.
func progressBar(pos, dur int64, width int) string {
	if width < 8 {
		width = 8
	}
	frac := 0.0
	if dur > 0 {
		frac = float64(pos) / float64(dur)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	filled := int(frac * float64(width))
	if filled > width {
		filled = width
	}
	if filled == width && width > 0 {
		filled = width - 1
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(colorAccent).Render(strings.Repeat("━", filled)))
	b.WriteString(lipgloss.NewStyle().Foreground(colorAccent).Render("●"))
	b.WriteString(lipgloss.NewStyle().Foreground(colorDim).Render(strings.Repeat("━", width-filled)))
	return b.String()
}

// statusLine renders PLAYING / PAUSED / STOPPED plus any error text.
func statusLine(m *Model) string {
	var label string
	var style lipgloss.Color
	switch {
	case m.st.Error != "":
		return lipgloss.NewStyle().Foreground(colorErr).Render("ERROR: " + m.st.Error)
	case m.st.IsPlaying:
		label, style = "▶ PLAYING", colorOk
	case m.st.IsPaused:
		label, style = "⏸ PAUSED", colorWarn
	case m.st.IsStopped:
		label, style = "⏹ STOPPED", colorDim
	default:
		label, style = "IDLE", colorDim
	}
	return lipgloss.NewStyle().Foreground(style).Bold(true).Render(label)
}

// View renders the whole player screen.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "loading…"
	}

	title := lipgloss.NewStyle().Foreground(colorText).Bold(true)
	artist := lipgloss.NewStyle().Foreground(colorDim)

	// Decide the artwork box from the terminal size.
	chromeRows := 8 // title, artist, gap, bar, status, hint, margins
	artRows := (m.height - chromeRows) / 1
	if artRows > 28 {
		artRows = 28
	}
	if artRows < 6 {
		artRows = 6
	}
	artCols := artRows * 2
	maxCols := m.width - 4
	if artCols > maxCols {
		artCols = maxCols
		if artCols < 10 {
			artCols = 10
		}
		artRows = artCols / 2
		if artRows < 4 {
			artRows = 4
		}
	}

	var art string
	if img := m.artworkImage(); img != nil && !m.noArtwork {
		art = renderHalfBlocks(img, artCols, artRows)
	} else {
		label := "♪"
		switch {
		case m.artErr != "":
			label = m.artErr
		case m.st.AlbumCoverURL != "" && m.artLoading != "":
			label = "loading artwork…"
		}
		art = placeholderArtwork(artCols, artRows, label)
	}

	var body []string
	if m.st.Title == "" && !m.st.Synced() {
		body = append(body, artist.Render("connecting to go-librespot…"))
	} else if m.st.Title == "" {
		body = append(body, artist.Render("nothing playing"))
	} else {
		body = append(body, title.Render(m.st.Title))
		if len(m.st.Artists) > 0 {
			body = append(body, artist.Render(strings.Join(m.st.Artists, ", ")+" — "+m.st.Album))
		}
	}

	sections := []string{art, ""}
	body = append(sections, body...)

	if m.st.Duration > 0 {
		bar := progressBar(m.st.DisplayedPosition(timeNow()), m.st.Duration, min(44, m.width-16))
		line := fmt.Sprintf("%s  %s  %s",
			lipgloss.NewStyle().Foreground(colorDim).Render(formatTime(m.st.DisplayedPosition(timeNow()))),
			bar,
			lipgloss.NewStyle().Foreground(colorDim).Render(formatTime(m.st.Duration)),
		)
		body = append(body, "", line)
	}
	body = append(body, "", statusLine(&m))
	hint := lipgloss.NewStyle().Foreground(colorDim).Render("space play/pause · q quit")
	body = append(body, "", hint)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.JoinVertical(lipgloss.Center, body...))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
