package backupui

import (
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/lsg551/matricula-online/internal/ui"
)

func defaultSyncProgressBar() progress.Model {
	p := progress.New(
		progress.WithWidth(12),
		progress.WithFillCharacters('=', '_'),
		progress.WithoutPercentage(),
		progress.WithColors(ui.SuccessColor),
	)
	return p
}

func defaultUpdateProgressBar() progress.Model {
	p := progress.New(
		progress.WithWidth(20),
		progress.WithFillCharacters('=', '.'),
		progress.WithoutPercentage(),
		// progress.WithColors(ui.SuccessColor),
	)
	return p
}

func defaultSpinner() spinner.Model {
	s := spinner.New(
		spinner.WithStyle(lipgloss.NewStyle().Foreground(ui.CyanColor)),
	)
	s.Spinner = spinner.Dot
	return s
}

// RenderOptions are common options for rendering CLI output to the terminal.
type RenderOptions struct {
	Logger       *slog.Logger         // Logger for debug/info/warning messages.
	Writer       io.Writer            // Destination for the rendered output.
	Colorprofile colorprofile.Profile // Use colored output.
	Interactive  bool                 // Dynamic (tty) vs static (non-tty) output.
}

func fmtIndex(i, total int) string {
	maxWidth := lipgloss.Width(strconv.Itoa(total))
	filling := strings.Repeat("0", maxWidth-lipgloss.Width(strconv.Itoa(i)))
	return fmt.Sprintf("[%s%d]", filling, i)
}

func fmtDuration(d time.Duration) string {
	return lipgloss.NewStyle().Faint(true).Render(
		fmt.Sprintf("%s", d.Round(time.Second)),
	)
}
