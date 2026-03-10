package ui

// This file contains tools for printing UIs for the package internal/backup,
// and is used by cmd/backup.go.

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lsg551/matricula-online/internal/backup"
)

var (
	successTxt   = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(2)).Render
	errorTxt     = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(1)).Render
	cyanTxt      = lipgloss.NewStyle().Foreground(lipgloss.ANSIColor(6)).Render
	borderMargin = 2
)

func RenderCacheUpdate(
	ctx context.Context,
	eventStream <-chan backup.CacheUpdateEvent,
	w io.Writer,
) error {

	var (
		total int
	)

	header := renderLine(
		lipgloss.NewStyle().Bold(true).MarginLeft(borderMargin).Render("Parish"),
		lipgloss.NewStyle().Bold(true).MarginRight(borderMargin).Render("Status"),
		3,
	)

	fmt.Fprintln(w, strings.Repeat("=", min(lipgloss.Width(header), termWidth(defaultTermWidth))))
	fmt.Fprintln(w, header)
	fmt.Fprintln(w, strings.Repeat("=", min(lipgloss.Width(header), termWidth(defaultTermWidth))))

	for {
		if eventStream == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			// drain synchronously so producer goroutine can finish
			// its deferred DB write before the caller exits
			for range eventStream {
			}
			return ctx.Err() // bubble up cancellation

		case event, ok := <-eventStream:
			if !ok {
				return nil
			}

			switch e := event.(type) {
			case backup.EventTotalKnown:
				total = e.Total
			case backup.EventError:
				fmt.Fprintf(w, "Error: %v\n", e.Error)
			case backup.StopEvent:
				fmt.Fprintf(w, "Stopping cache update: %v\n", e.Reason)

			case backup.EventParishUpdated:
				parishName := FormatParishUrl(e.Url)
				leftCol := lipgloss.NewStyle().MarginLeft(borderMargin).Render(cyanTxt(fmt.Sprintf("%d/%d  ", e.SearchResult.Index, total))) +
					lipgloss.NewStyle().Faint(true).Render(parishName)
				var rightCol string

				if e.Error != nil {
					rightCol = errorTxt("error: " + e.Error.Error())
				} else if e.AlreadyCached {
					rightCol = successTxt("already cached")
				} else if e.ReferenceOnly {
					rightCol = "reference-only"
				} else {
					rightCol = fmt.Sprintf(
						"%d register%s (+%d placeholder%s)  |  %d image%s",
						e.NumRegisters, Plural(e.NumRegisters, "s"),
						e.NumPlaceholders, Plural(e.NumPlaceholders, "s"),
						e.NumSources, Plural(e.NumSources, "s"),
					)
				}
				rightCol = lipgloss.NewStyle().MarginRight(borderMargin).Render(rightCol)

				fmt.Fprintln(w, renderLine(
					leftCol,
					rightCol,
					3,
				))

			default:
				fmt.Fprintf(w, "Unknown event type: %#v\n", event)
			}

		}
	}
}
