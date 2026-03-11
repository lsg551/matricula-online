package ui

import "charm.land/lipgloss/v2"

var (
	SuccessColor  = lipgloss.ANSIColor(2)
	SuccessText   = lipgloss.NewStyle().Foreground(SuccessColor).Render
	SuccessSymbol = SuccessText("✔")
	WarnColor     = lipgloss.ANSIColor(3)
	WarnText      = lipgloss.NewStyle().Foreground(WarnColor).Render
	ErrorColor    = lipgloss.ANSIColor(1)
	ErrorText     = lipgloss.NewStyle().Foreground(ErrorColor).Render
	CyanColor     = lipgloss.ANSIColor(6)
	CyanText      = lipgloss.NewStyle().Foreground(CyanColor).Render
	AppStyle      = lipgloss.NewStyle().Margin(0, BorderMargin, 0, BorderMargin)
	BorderMargin  = 2
)
