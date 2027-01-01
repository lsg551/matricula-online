package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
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
	return &printfHandler{mu: &sync.Mutex{}, writer: w, level: level, color: color}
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
	// It is a shared pointer so handlers derived via WithAttrs/WithGroup still
	// serialise with their parent.
	mu     *sync.Mutex
	writer io.Writer
	level  slog.Level
	color  bool
	// attrs are attributes added via WithAttrs, already resolved and qualified
	// by the groups that were active at the time.
	attrs []flatAttr
	// groupPrefix is the dotted prefix built by WithGroup; it qualifies record
	// attributes and attributes added by later WithAttrs calls.
	groupPrefix string
}

// flatAttr is a fully resolved attribute ready to render as key=value.
type flatAttr struct {
	key   string
	value string
}

func (h *printfHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *printfHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	attrs := make([]flatAttr, 0, len(h.attrs)+r.NumAttrs())
	attrs = append(attrs, h.attrs...)
	r.Attrs(func(a slog.Attr) bool {
		attrs = appendFlattened(attrs, a, h.groupPrefix)
		return true
	})

	errorLevel := r.Level >= slog.LevelError
	var (
		errVal string
		hasErr bool
		rest   []string
	)
	for _, a := range attrs {
		if a.key == slogErrorKey {
			if !hasErr {
				errVal, hasErr = a.value, true
			}
			if errorLevel {
				continue // interpolated into the error line below
			}
		}
		rest = append(rest, a.key+"="+a.value)
	}

	var line string
	switch {
	case errorLevel:
		line = "error:"
		if h.color {
			line = printErrorStyle("error:")
		}
		if r.Message != "" {
			line += " " + r.Message
		}
		if hasErr && errVal != "" {
			if r.Message != "" {
				line += ":"
			}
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

	if len(rest) > 0 {
		if line != "" {
			line += " "
		}
		line += strings.Join(rest, " ")
	}

	_, err := fmt.Fprintln(h.writer, line)
	return err
}

// WithAttrs returns a new handler with the given attributes appended. The
// attributes are resolved and qualified by the groups active on this handler,
// and the receiver is left unchanged, matching the [slog.Handler] contract.
func (h *printfHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	nh := *h
	nh.attrs = slices.Clone(h.attrs)
	for _, a := range attrs {
		nh.attrs = appendFlattened(nh.attrs, a, h.groupPrefix)
	}
	if len(nh.attrs) == len(h.attrs) {
		return h // all attributes were empty
	}
	return &nh
}

// WithGroup returns a new handler with the given group appended. An empty name
// returns the receiver, as the [slog.Handler] contract specifies.
func (h *printfHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	nh := *h
	nh.groupPrefix = joinKey(h.groupPrefix, name)
	return &nh
}

// appendFlattened resolves a and appends its flattened key/value pairs to out,
// qualified by prefix. An empty group key is inlined: its children keep the
// current prefix. Zero attributes and groups that contain no attributes are
// elided, as the [slog.Handler] contract requires.
func appendFlattened(out []flatAttr, a slog.Attr, prefix string) []flatAttr {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return out
	}
	if a.Value.Kind() == slog.KindGroup {
		childPrefix := prefix
		if a.Key != "" {
			childPrefix = joinKey(prefix, a.Key)
		}
		for _, sub := range a.Value.Group() {
			out = appendFlattened(out, sub, childPrefix)
		}
		return out
	}
	return append(out, flatAttr{key: joinKey(prefix, a.Key), value: a.Value.String()})
}

// joinKey joins a dotted prefix and a key, avoiding empty path components.
func joinKey(prefix, key string) string {
	if prefix == "" {
		return key
	}
	if key == "" {
		return prefix
	}
	return prefix + "." + key
}
