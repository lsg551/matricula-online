package ui

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

const (
	defaultTermWidth = 80
)

// TermWidth returns the column width of the terminal.
func TermWidth() int {
	w, _, err := term.GetSize(int(os.Stderr.Fd()))
	if err != nil || w <= 0 {
		return defaultTermWidth
	}
	return w
}

func RenderLine(left, right string, minGap int) string {
	if minGap < 1 {
		minGap = 1
	}

	w := TermWidth()

	// If you style left/right with lipgloss, pass the styled strings in here.
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)

	// spaces = remaining width between left and right, but at least minGap
	spaces := max(w-lw-rw, minGap)

	return left + strings.Repeat(" ", spaces) + right + "\n"
}
