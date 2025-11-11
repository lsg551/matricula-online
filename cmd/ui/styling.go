package ui

import "github.com/charmbracelet/lipgloss"

// --- colors ---
var (
	textMuted = lipgloss.Color("241")
)

var (
	currentDownloadNameStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("211"))
	doneStyle                = lipgloss.NewStyle().Margin(1, 2)
	checkMark                = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).SetString("✓")
	crossMark                = lipgloss.NewStyle().Foreground(lipgloss.Color("160")).SetString("✗")
	warnMark                 = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).SetString("⚠")
)
