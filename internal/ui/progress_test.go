package ui

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

func TestNewProgress_disabled(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total:       3,
		Step:        1,
		Steps:       1,
		Label:       "/path/",
		Enabled:     false,
		Interactive: true,
		Forced:      true,
	})
	p.Add(2)
	p.Status("retrying (rate limited)")
	p.Close()

	if buf.Len() != 0 {
		t.Errorf("disabled progress wrote %q, want nothing", buf.String())
	}
}

func TestNewProgress_autoNonInteractiveIsSilent(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total:       3,
		Step:        1,
		Steps:       1,
		Label:       "/path/",
		Enabled:     true,
		Interactive: false, // no terminal, not forced
	})
	p.Add(2)
	p.Close()

	if buf.Len() != 0 {
		t.Errorf("auto progress on a non-tty wrote %q, want nothing", buf.String())
	}
}

func TestNewProgress_forcedWritesPlainLines(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total:   3,
		Step:    1,
		Steps:   1,
		Label:   "/path/",
		Enabled: true,
		Forced:  true,
	})
	p.Add(2)
	p.Close()

	got := buf.String()
	for _, want := range []string{"[1/1] /path/", "(3 images)", "2/3 processed"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not contain %q", got, want)
		}
	}
	// plain output must be safe for logs and pipes
	if strings.ContainsAny(got, "\r\x1b") {
		t.Errorf("plain output contains carriage returns or ANSI escapes: %q", got)
	}
	// and it must not contain progressbar's colour markup
	if strings.Contains(got, "[cyan]") || strings.Contains(got, "[reset]") {
		t.Errorf("plain output contains colour markup: %q", got)
	}
}

func TestNewProgress_forcedSingular(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{Total: 1, Step: 1, Steps: 1, Label: "x", Enabled: true, Forced: true})
	p.Add(1)
	p.Close()

	got := buf.String()
	if !strings.Contains(got, "(1 image)") {
		t.Errorf("output %q should use the singular", got)
	}
}

func TestNewProgress_interactive(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total:       3,
		Step:        2,
		Steps:       4,
		Label:       "/path/",
		Enabled:     true,
		Interactive: true,
	})
	p.Add(3)
	p.Close()

	got := buf.String()
	if got == "" {
		t.Fatal("interactive progress wrote nothing")
	}
	if !strings.Contains(got, "[2/4] /path/") {
		t.Errorf("interactive output %q does not contain the description", got)
	}
	// without colour, the markup progressbar would print verbatim must be absent
	if strings.Contains(got, "[cyan]") || strings.Contains(got, "[reset]") {
		t.Errorf("interactive output contains raw colour markup: %q", got)
	}
	// frames must erase the line with ANSI instead of blanking the whole row
	// with spaces first (which made every redraw flash)
	if runtime.GOOS != "windows" && !strings.Contains(got, "\x1b[") {
		t.Errorf("interactive output is not using ANSI line clearing: %q", got)
	}
	// a finished bar ends with exactly one newline; no reserved detail rows
	if strings.Count(got, "\n") != 1 {
		t.Errorf("finished bar should end with exactly one newline, got %q", got)
	}
}

func TestNewProgress_interactiveStatus(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total: 3, Step: 1, Steps: 1, Label: "/path/",
		Enabled: true, Interactive: true,
	})

	p.Add(1)
	p.Status("retrying (rate limited)")
	p.Status("")
	p.Close()

	got := buf.String()
	if !strings.Contains(got, "retrying (rate limited)") {
		t.Errorf("interactive status not rendered:\n%q", got)
	}
	// the last frame must be back to the plain description
	last := got[strings.LastIndex(got, "\r"):]
	if strings.Contains(last, "retrying") {
		t.Errorf("status was not cleared:\n%q", last)
	}
}

func TestNewProgress_interactiveStatusColor(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total: 3, Step: 1, Steps: 1, Label: "/path/",
		Enabled: true, Interactive: true, Color: true,
	})
	p.Add(1)
	p.Status("retrying (rate limited)")
	p.Close()

	// red: 31
	if got := buf.String(); !strings.Contains(got, "\x1b[31mretrying (rate limited)\x1b[0m") {
		t.Errorf("status is not red with colour enabled:\n%q", got)
	}
}

func TestNewProgress_forcedStatusLines(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{Total: 3, Step: 1, Steps: 1, Label: "x", Enabled: true, Forced: true})

	p.Status("retrying (rate limited)")
	p.Close()

	// transient state is not logged in plain mode; only start/end lines
	if got := buf.String(); strings.Contains(got, "retrying") {
		t.Errorf("plain mode printed a transient status:\n%s", got)
	}
}

func TestProgressOptions_description(t *testing.T) {
	t.Parallel()

	plain := ProgressOptions{Step: 1, Steps: 2, Label: "/p/"}
	if got, want := plain.description(false), "[1/2] /p/"; got != want {
		t.Errorf("description(false) = %q, want %q", got, want)
	}

	colored := plain.description(true)
	if !strings.Contains(colored, "[cyan]1/2[reset]") {
		t.Errorf("description(true) = %q, want cyan markup", colored)
	}
	// the leading bracket is literal text, the tag follows it
	if !strings.HasPrefix(colored, "[[cyan]1/2") {
		t.Errorf("description(true) = %q, want a literal bracket before the tag", colored)
	}
}

// TestNewProgress_pendingTotalLine checks that a progress created before the
// total is known (negative Total) prints its start line only after SetTotal,
// and prints nothing when it is closed before the work starts.
func TestNewProgress_pendingTotalLine(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total: -1, Step: 1, Steps: 1, Label: "/path/", Enabled: true, Forced: true,
	})
	if buf.Len() != 0 {
		t.Fatalf("pending progress printed before the total was set: %q", buf.String())
	}

	p.SetTotal(2)
	if got := buf.String(); !strings.Contains(got, "(2 images)") {
		t.Errorf("start line missing after SetTotal: %q", got)
	}

	p.Add(2)
	p.Close()
	if got := buf.String(); !strings.Contains(got, "2/2 processed") {
		t.Errorf("close line missing after SetTotal: %q", got)
	}
}

func TestNewProgress_pendingClosedWithoutTotal(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total: -1, Step: 1, Steps: 1, Label: "/path/", Enabled: true, Forced: true,
	})
	p.Close()

	if buf.Len() != 0 {
		t.Errorf("pending progress printed %q after closing without a total", buf.String())
	}
}

// TestNewProgress_pendingTotalBar checks that the bar is visible before the
// total is known and resized by SetTotal.
func TestNewProgress_pendingTotalBar(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{
		Total: -1, Step: 1, Steps: 2, Label: "/path/", Enabled: true, Interactive: true,
	})
	// The bar must already exist so a retry of the register page can be shown.
	if got := buf.String(); !strings.Contains(got, "/path/") {
		t.Fatalf("pending bar is not visible before the total is set: %q", got)
	}

	p.SetTotal(3)
	p.Add(3)
	p.Close()
	if got := buf.String(); !strings.Contains(got, "3/3") {
		t.Errorf("bar was not resized to the new total: %q", got)
	}
}
