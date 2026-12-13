package ui

// NOTE: This file provides abstractions over github.com/schollz/progress/v3
// to keep command handlers minimal and free of UI code.

import (
	"fmt"
	"io"
	"runtime"
	"sync/atomic"

	"github.com/schollz/progressbar/v3"
)

// Progress reports the progress of a long-running, sequential operation.
// Callers only add completed units and close the progress when done; how (and
// whether) progress is rendered is decided by [NewProgress].
type Progress interface {
	// Add records n more completed units.
	Add(n int)
	// Status shows a live, transient status (e.g. "retrying (rate limited)")
	// while work is in progress; an empty string clears it.
	Status(msg string)
	// SetTotal sets the number of units once it is known. A Progress created
	// with a negative Total is pending: line output starts only when the total
	// is set. It is a no-op for implementations that ignore the total.
	SetTotal(n int)
	// Active reports whether this implementation actually renders anything.
	Active() bool
	// Close finishes the rendering and releases the terminal.
	Close()
}

// ProgressOptions configures [NewProgress].
type ProgressOptions struct {
	Total int    // total number of units; negative means not known yet
	Step  int    // 1-based position of this unit of work, e.g. 1 of 2 registers
	Steps int    // number of units of work, e.g. 2 registers
	Label string // what the units belong to, e.g. "/deutschland/dresden/chemnitz/02/"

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

// description renders the leading "[step/steps] label" part of a progress
// line. Colour markup is only emitted when colour is enabled: progressbar
// prints its markup verbatim otherwise.
func (o ProgressOptions) description(color bool) string {
	position := fmt.Sprintf("[%d/%d]", o.Step, o.Steps)
	if color {
		// "[" followed by the cyan tag, then "]" after the reset tag.
		position = fmt.Sprintf("[[cyan]%d/%d[reset]]", o.Step, o.Steps)
	}
	if o.Label == "" {
		return position
	}
	return position + " " + o.Label
}

// nopProgress renders nothing.
type nopProgress struct{}

func (nopProgress) Add(int)       {}
func (nopProgress) Status(string) {}
func (nopProgress) SetTotal(int)  {}
func (nopProgress) Active() bool  { return false }
func (nopProgress) Close()        {}

// lineProgress renders one line when a unit of work starts and one when it
// ends. It never emits carriage returns or ANSI escapes, so it is safe for
// logs and pipes.
type lineProgress struct {
	w       io.Writer
	desc    string
	total   int
	started bool // whether the start line was printed
	// done is atomic because concurrent workers add completed units.
	done atomic.Int64
}

func newLineProgress(w io.Writer, o ProgressOptions) *lineProgress {
	p := &lineProgress{w: w, desc: o.description(false), total: o.Total}
	p.printStart()
	return p
}

func (p *lineProgress) Add(n int) { p.done.Add(int64(n)) }

// SetTotal sets the total once the work is known. With a pending progress
// (negative Total) this is where the start line is printed.
func (p *lineProgress) SetTotal(n int) {
	p.total = n
	p.printStart()
}

// printStart prints the start line once the total is known.
func (p *lineProgress) printStart() {
	if p.started || p.total < 0 {
		return
	}
	p.started = true
	fmt.Fprintf(p.w, "%s (%d image%s)\n", p.desc, p.total, Plural(p.total, "s"))
}

// Status ignores the update: a pending retry is transient state, not an event,
// and a plain line would only duplicate the bar's live indicator.
func (p *lineProgress) Status(string) {}

func (p *lineProgress) Active() bool { return true }

func (p *lineProgress) Close() {
	if !p.started {
		return // the work never started, e.g. the register page failed
	}
	fmt.Fprintf(p.w, "%s: %d/%d processed\n", p.desc, p.done.Load(), p.total)
}

// barProgress renders an animated, in-place progress bar.
type barProgress struct {
	*progressbar.ProgressBar
	w     io.Writer
	base  string // description without any transient status
	color bool   // whether markup may be emitted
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
	base := o.description(o.Color)
	total := o.Total
	if total < 0 {
		// The total is not known yet; a one-unit bar is shown while the
		// register page is fetched, then SetTotal resizes it.
		total = 1
	}
	return &barProgress{
		w:     w,
		base:  base,
		color: o.Color,
		ProgressBar: progressbar.NewOptions(
			total,
			progressbar.OptionSetWriter(w),
			progressbar.OptionEnableColorCodes(o.Color),
			progressbar.OptionSetDescription(base),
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
			// No OptionThrottle: it would also swallow Describe() calls, so a
			// retry status would not appear until the next completed download —
			// and during a backoff there is none.
		),
	}
}

func (p *barProgress) Add(n int) {
	_ = p.ProgressBar.Add(n)
}

// SetTotal resizes the bar once the number of units is known.
func (p *barProgress) SetTotal(n int) {
	if n <= 0 {
		return
	}
	p.ChangeMax(n)
}

func (p *barProgress) Active() bool { return true }

// Status renders the status inline in the bar's description, so no extra line
// is reserved; an empty status restores the plain description. With colour
// enabled the status is red, like an error line.
func (p *barProgress) Status(msg string) {
	desc := p.base
	if msg != "" {
		if p.color {
			msg = "[red]" + msg + "[reset]"
		}
		desc += " " + msg
	}
	p.Describe(desc)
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
