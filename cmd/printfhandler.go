package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"

	"github.com/lsg551/matricula-online/internal/ui"

	"charm.land/lipgloss/v2"
)

// slogErrorKey is the conventional attribute key slog uses for error values.
// These may be rendered/handles specially.
const slogErrorKey = "error"

// printErrorStyle renders the "error:" prefix of CLI error lines bold red.
var printErrorStyle = lipgloss.NewStyle().
	Bold(true).
	Foreground(ui.ErrorColor).
	Render

// printWarnStyle renders the "warning:" prefix of CLI warning lines bold
// orange/yellow.
var printWarnStyle = lipgloss.NewStyle().
	Bold(true).
	Foreground(ui.WarnColor).
	Render

// newPrintfHandler returns a [slog.Handler] that formats records like plain
// printf output, omitting the timestamp and level.
func newPrintfHandler(w io.Writer, level slog.Level, color bool) slog.Handler {
	return &printfHandler{writer: w, level: level, color: color}
}

// printfHandler is a minimal [slog.Handler] that writes flat lines to its
// writer. The CLI relies solely on the slog interface for both diagnostic
// logging and user-facing messages; printfHandler is the default backend for
// the user-facing channel, and can be swapped for a real [slog.Handler]
// without touching any call sites. Two reasons it must stay separated from the
// structured logger: a TUI (e.g. `backup`) breaks if anything else is printed
// to its terminal, and interleaving structured log lines with printf-style
// text in the same terminal is ugly.
//
// Records at or above [slog.LevelError] are rendered with a bold red "error:"
// prefix (when colour is enabled), followed by the message and the value of the
// "error" attribute, e.g.
//
//	error: search page: parse search result 2: ...
//
// Records at [slog.LevelWarn] are rendered with a bold orange "warning:" prefix.
// Records below slog.LevelWarn render their message plus any remaining
// attributes as " key=value" (or "key1.key2=value" for nested groups).
type printfHandler struct {
	// mu serialises writes: slog handlers may be called concurrently (e.g. by
	// the concurrent image download workers), and a line must not interleave.
	mu     sync.Mutex
	writer io.Writer
	level  slog.Level
	color  bool
}

func (h *printfHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *printfHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	var line string

	switch {
	case r.Level >= slog.LevelError:
		line = "error:"
		if h.color {
			line = printErrorStyle("error:")
		}
		if r.Message != "" {
			line += " " + r.Message + ":"
		}
		if errVal, ok := errorValue(r); ok && errVal != "" {
			line += " " + errVal
		}
	case r.Level >= slog.LevelWarn:
		line = "warning:"
		if h.color {
			line = printWarnStyle("warning:")
		}
		if r.Message != "" {
			line += " " + r.Message
		}
	default:
		line = r.Message
	}

	if rest := remainingAttrs(r, r.Level >= slog.LevelError); len(rest) > 0 {
		if line != "" {
			line += " "
		}
		line += strings.Join(rest, " ")
	}

	_, err := fmt.Fprintln(h.writer, line)
	return err
}

func (h *printfHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h
}

func (h *printfHandler) WithGroup(name string) slog.Handler {
	return h
}

// errorValue returns the value of the record's "error" attribute, if present.
func errorValue(r slog.Record) (string, bool) {
	var val string
	var found bool
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == slogErrorKey {
			val = a.Value.String()
			found = true
			return false
		}
		return true
	})
	return val, found
}

// remainingAttrs returns the record's attributes as " key=value" strings. When
// errorLevel is true (the record is at or above slog.LevelError) the "error"
// attribute is excluded, since it is interpolated into the line already;
// otherwise it renders as a regular "error=<value>" attribute. Nested groups
// are flattened into dotted keys, e.g. "group.key=value".
func remainingAttrs(r slog.Record, errorLevel bool) []string {
	var rest []string
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == slogErrorKey && errorLevel {
			return true
		}
		rest = append(rest, flattenAttr(a, a.Key)...)
		return true
	})
	return rest
}

// flattenAttr renders an attribute as " key=value", descending into groups and
// joining nested keys with ".".
func flattenAttr(a slog.Attr, prefix string) []string {
	if a.Value.Kind() == slog.KindGroup {
		var out []string
		for _, sub := range a.Value.Group() {
			key := sub.Key
			if prefix != "" {
				key = prefix + "." + sub.Key
			}
			if sub.Value.Kind() == slog.KindGroup {
				out = append(out, flattenAttr(sub, key)...)
			} else {
				out = append(out, key+"="+sub.Value.String())
			}
		}
		return out
	}
	return []string{prefix + "=" + a.Value.String()}
}
