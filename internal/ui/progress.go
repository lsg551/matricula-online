package ui

import (
	"fmt"
	"io"
	"runtime"
	"time"

	"github.com/schollz/progressbar/v3"
)

// Progress reports the progress of a long-running, sequential operation.
// Callers only add completed units and close the progress when done; how (and
// whether) progress is rendered is decided by [NewProgress].
type Progress interface {
	// Add records n more completed units.
	Add(n int)
	// Close finishes the rendering and releases the terminal.
	Close()
}

// ProgressOptions configures [NewProgress].
type ProgressOptions struct {
	Total int    // total number of units
	Desc  string // label, e.g. "1/2 /deutschland/dresden/chemnitz/02/"

	// Enabled is false when progress output was explicitly disabled.
	Enabled bool
	// Interactive animates an in-place bar; requires a terminal.
	Interactive bool
	// Forced asks for plain, line-oriented output when not interactive
	// (e.g. an explicit --progress in a pipeline). Without it, a
	// non-interactive run stays silent and only failures are reported.
	Forced bool
	// Color enables ANSI colour in the bar.
	Color bool
}

// nopProgress renders nothing.
type nopProgress struct{}

func (nopProgress) Add(int) {}
func (nopProgress) Close()  {}

// lineProgress renders one line when a unit of work starts and one when it
// ends. It never emits carriage returns or ANSI escapes, so it is safe for
// logs and pipes.
type lineProgress struct {
	w     io.Writer
	desc  string
	total int
	done  int
}

func newLineProgress(w io.Writer, o ProgressOptions) *lineProgress {
	fmt.Fprintf(w, "%s (%d image%s)\n", o.Desc, o.Total, Plural(o.Total, "s"))
	return &lineProgress{w: w, desc: o.Desc, total: o.Total}
}

func (p *lineProgress) Add(n int) { p.done += n }
func (p *lineProgress) Close() {
	fmt.Fprintf(p.w, "%s: %d/%d downloaded\n", p.desc, p.done, p.total)
}

// barProgress renders an animated, in-place progress bar.
type barProgress struct {
	*progressbar.ProgressBar
	w io.Writer
}

func newBarProgress(w io.Writer, o ProgressOptions) *barProgress {
	theme := progressbar.Theme{
		Saucer:        "=",
		SaucerHead:    ">",
		SaucerPadding: " ",
		BarStart:      "[",
		BarEnd:        "]",
	}
	if o.Color {
		theme.Saucer = "[green]=[reset]"
		theme.SaucerHead = "[green]>[reset]"
	}
	return &barProgress{
		w: w,
		ProgressBar: progressbar.NewOptions(
			o.Total,
			progressbar.OptionSetWriter(w),
			progressbar.OptionEnableColorCodes(o.Color),
			progressbar.OptionSetDescription(o.Desc),
			progressbar.OptionSetRenderBlankState(true),
			progressbar.OptionShowCount(),
			progressbar.OptionShowElapsedTimeOnFinish(),
			progressbar.OptionFullWidth(),
			progressbar.OptionSetTheme(theme),
			// Erase with a single ANSI "clear line" instead of blanking the
			// whole row with spaces before every redraw (that flashes). Windows
			// consoles are not guaranteed to have VT processing enabled by Go,
			// and progressbar has a dedicated non-ANSI path there.
			progressbar.OptionUseANSICodes(runtime.GOOS != "windows"),
			// Coalesce bursty completions (many parallel downloads) into a
			// steady redraw cadence; this is what the library's own defaults use.
			progressbar.OptionThrottle(65*time.Millisecond),
		),
	}
}

func (p *barProgress) Add(n int) {
	_ = p.ProgressBar.Add(n)
}

func (p *barProgress) Close() {
	p.Exit()
	fmt.Fprintln(p.w)
}

// NewProgress returns the [Progress] implementation matching the options:
// nothing when disabled or when a non-interactive run was not explicitly
// asked for progress, an animated bar on a terminal, and plain lines
// otherwise.
func NewProgress(w io.Writer, o ProgressOptions) Progress {
	switch {
	case !o.Enabled:
		return nopProgress{}
	case o.Interactive:
		return newBarProgress(w, o)
	case o.Forced:
		return newLineProgress(w, o)
	default:
		return nopProgress{}
	}
}
