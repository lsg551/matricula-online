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
		Desc:        "1/1 /path/",
		Enabled:     false,
		Interactive: true,
		Forced:      true,
	})
	p.Add(2)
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
		Desc:        "1/1 /path/",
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
		Desc:    "1/1 /path/",
		Enabled: true,
		Forced:  true,
	})
	p.Add(2)
	p.Close()

	got := buf.String()
	for _, want := range []string{"1/1 /path/", "(3 images)", "2/3 downloaded"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not contain %q", got, want)
		}
	}
	// plain output must be safe for logs and pipes
	if strings.ContainsAny(got, "\r\x1b") {
		t.Errorf("plain output contains carriage returns or ANSI escapes: %q", got)
	}
}

func TestNewProgress_forcedSingular(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	p := NewProgress(&buf, ProgressOptions{Total: 1, Desc: "x", Enabled: true, Forced: true})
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
		Desc:        "1/1 /path/",
		Enabled:     true,
		Interactive: true,
	})
	p.Add(3)
	p.Close()

	got := buf.String()
	if got == "" {
		t.Fatal("interactive progress wrote nothing")
	}
	if !strings.Contains(got, "1/1 /path/") {
		t.Errorf("interactive output %q does not contain the description", got)
	}
	// the bar renders markup itself; without colour it must not emit literal
	// [green]/[reset] colour codes (the bug this replaces printed them raw)
	if strings.Contains(got, "[green]") || strings.Contains(got, "[reset]") {
		t.Errorf("interactive output contains raw colour markup: %q", got)
	}

	// frames must erase the line with ANSI instead of blanking the whole row
	// with spaces first (which made every redraw flash)
	if runtime.GOOS != "windows" && !strings.Contains(got, "\x1b[") {
		t.Errorf("interactive output is not using ANSI line clearing: %q", got)
	}
}
