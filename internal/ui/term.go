package ui

import (
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

const (
	defaultTermWidth = 80
)

func termWidth(fallback int) int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		return fallback
	}
	return w
}

func renderLine(left, right string, minGap int) string {
	if minGap < 1 {
		minGap = 1
	}

	w := termWidth(defaultTermWidth)

	// If you style left/right with lipgloss, pass the styled strings in here.
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)

	// spaces = remaining width between left and right, but at least minGap
	spaces := w - lw - rw
	if spaces < minGap {
		spaces = minGap
	}

	return left + strings.Repeat(" ", spaces) + right
}
