package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"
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
	style := lipgloss.NewStyle().Foreground(theme.Dim)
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
	b.WriteString(lipgloss.NewStyle().Foreground(theme.Accent).Render(strings.Repeat("━", filled)))
	b.WriteString(lipgloss.NewStyle().Foreground(theme.Accent).Render("●"))
	b.WriteString(lipgloss.NewStyle().Foreground(theme.Dim).Render(strings.Repeat("━", width-filled)))
	return b.String()
}

// hintLine renders a hint bar where keys are visually distinct from
// their descriptions: keys in bold accent, descriptions in dim, pairs
// separated by dim dots. hintLine("tab", "search type", ...) →
// "tab search type · ..." with the contrast you'd expect.
func hintLine(pairs ...[2]string) string {
	keyStyle := lipgloss.NewStyle().Foreground(theme.Accent).Bold(true)
	descStyle := lipgloss.NewStyle().Foreground(theme.Dim)
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, keyStyle.Render(p[0])+" "+descStyle.Render(p[1]))
	}
	return strings.Join(parts, descStyle.Render(" · "))
}

// statusLine renders PLAYING / PAUSED / STOPPED plus any error text.
func statusLine(m *Model) string {
	var label string
	var style color.Color
	switch {
	case m.st.Error != "":
		return lipgloss.NewStyle().Foreground(theme.Err).Render("ERROR: " + m.st.Error)
	case m.st.IsPlaying:
		label, style = "▶ PLAYING", theme.Ok
	case m.st.IsPaused:
		label, style = "⏸ PAUSED", theme.Warn
	case m.st.IsStopped:
		label, style = "⏹ STOPPED", theme.Dim
	default:
		label, style = "IDLE", theme.Dim
	}
	return lipgloss.NewStyle().Foreground(style).Bold(true).Render(label)
}

// View renders the whole player screen.
func (m Model) View() tea.View {
	if m.width == 0 || m.height == 0 {
		return tea.NewView("loading…")
	}

	title := lipgloss.NewStyle().Foreground(theme.Text).Bold(true)
	artist := lipgloss.NewStyle().Foreground(theme.Dim)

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
	var artImg image.Image // non-nil: the art block is left blank for a native image
	if img := m.artworkImage(); img != nil && !m.noArtwork {
		if m.nativeImages() {
			// True-pixel artwork: the art block stays empty in the text
			// layer and the picture is placed via the graphics protocol.
			// No text border: the image tiles are placeholder glyphs whose
			// rendered width is up to the host terminal, so text drawn
			// beside them misaligns (observed in rex/libghostty). The
			// block must keep the bordered box's full geometry (one blank
			// line per row) or the rest of the layout collapses into it.
			blank := strings.Repeat(" ", artCols+2)
			art = blank + strings.Repeat("\n"+blank, artRows+1)
			artImg = img
		} else {
			art = renderHalfBlocks(img, artCols, artRows)
		}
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
			lipgloss.NewStyle().Foreground(theme.Dim).Render(formatTime(m.st.DisplayedPosition(timeNow()))),
			bar,
			lipgloss.NewStyle().Foreground(theme.Dim).Render(formatTime(m.st.Duration)),
		)
		body = append(body, "", line)
	}
	body = append(body, "", statusLine(&m))
	hint := hintLine([2]string{"space", "play/pause"}, [2]string{"/", "search"}, [2]string{"q", "quit"})
	body = append(body, "", hint)

	joined := lipgloss.JoinVertical(lipgloss.Center, body...)
	base := lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, joined)

	// Float the active pane's box over the player. Covering the artwork
	// while navigating is fine; the player view is fully re-rendered
	// underneath.
	content := base
	v := tea.NewView(content)
	v.AltScreen = true

	// True-pixel artwork: place the picture over the blank art block.
	// The block is the first (and usually widest) line of the centered
	// body; mirror lipgloss's centering math to find its top-left cell.
	// Only shown while the player pane is on top — search/list boxes
	// draw over this region.
	if artImg != nil && len(m.panes) == 1 {
		contentW, contentH := lipgloss.Width(joined), lipgloss.Height(joined)
		artW := artCols + 2
		x0 := (m.width - contentW) / 2
		y0 := (m.height - contentH) / 2
		v.Images = []tea.Image{{
			Image:  artImg,
			Key:    m.st.ArtworkURL,
			X:      x0 + (contentW-artW)/2,
			Y:      y0,
			Width:  artCols + 2,
			Height: artRows + 2,
			Fit:    tea.FitContain,
		}}
	}
	if len(m.panes) > 1 {
		var box string
		switch m.panes[len(m.panes)-1] {
		case paneSearch:
			box = m.searchView()
		case paneList:
			box = m.listView()
		default:
			box = ""
		}
		if box != "" {
			v.Content = overlay(base, box, centerRow(m.height, box), centerCol(m.width, box))
		}
	}
	return v
}

// centerRow returns the row that vertically centers a rendered block of
// the given number of lines in a screen of height h.
func centerRow(h int, block string) int {
	n := strings.Count(block, "\n") + 1
	r := (h - n) / 2
	if r < 0 {
		return 0
	}
	return r
}

// centerCol returns the column that horizontally centers a rendered
// block (ANSI-aware width) in a screen of width w.
func centerCol(w int, block string) int {
	bw := lipgloss.Width(block)
	c := (w - bw) / 2
	if c < 0 {
		return 0
	}
	return c
}

// overlay splices a box into a rendered screen at the given row and
// visible column, ANSI-aware: escape sequences do not count toward the
// column math. Lines that the box covers keep their leading content;
// trailing content that survives the splice still carries its own color
// codes (the view emits per-segment resets, and artwork cells are
// self-colored), so at the top of the screen — where this box lives —
// the splice lands on plain margin space.
func overlay(base, box string, row, col int) string {
	baseLines := strings.Split(base, "\n")
	boxLines := strings.Split(box, "\n")
	for i, bl := range boxLines {
		target := row + i
		if target >= len(baseLines) {
			baseLines = append(baseLines, strings.Repeat(" ", col)+bl)
			continue
		}
		baseLines[target] = spliceLine(baseLines[target], bl, col)
	}
	return strings.Join(baseLines, "\n")
}

// spliceLine replaces the region of line starting at visible column col
// with ins, leaving everything before col and after col+width(ins) intact.
func spliceLine(line, ins string, col int) string {
	var pre, post strings.Builder
	vis := 0
	inEsc := false

	// Everything before the target column, escape codes preserved.
	r := []rune(line)
	i := 0
	for ; i < len(r) && vis < col; i++ {
		if inEsc {
			pre.WriteRune(r[i])
			if r[i] == 'm' {
				inEsc = false
			}
			continue
		}
		if r[i] == 0x1b {
			inEsc = true
			pre.WriteRune(r[i])
			continue
		}
		pre.WriteRune(r[i])
		vis += runewidth.RuneWidth(r[i])
	}
	// Pad if the line is shorter than the target column.
	for ; vis < col; vis++ {
		pre.WriteRune(' ')
	}

	// Skip the covered region (runes and their escape codes are dropped).
	covered := col + runewidth.StringWidth(ins)
	for ; i < len(r) && vis < covered; i++ {
		if inEsc {
			if r[i] == 'm' {
				inEsc = false
			}
			continue
		}
		if r[i] == 0x1b {
			inEsc = true
			continue
		}
		vis += runewidth.RuneWidth(r[i])
	}
	// Escape code still open? Close it out.
	if inEsc {
		post.WriteString("\x1b[0m")
	}

	// The remainder keeps whatever escape codes it carries.
	post.WriteString(string(r[i:]))

	return pre.String() + ins + "\x1b[0m" + post.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
