package main

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// TestPrintfHandlerError renders a record with an "error" attribute as a
// plain "error:" line, omitting timestamp and level.
func TestPrintfHandlerError(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h)
	logger.Error("", "error", errors.New("boom"))

	want := "error: boom\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerErrorColor renders the "error:" prefix bold red when
// colour is enabled.
func TestPrintfHandlerErrorColor(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, true)
	logger := slog.New(h)
	logger.Error("", "error", errors.New("boom"))

	rendered := b.String()
	if !strings.Contains(rendered, "\x1b[") {
		t.Errorf("expected ANSI colour codes in output, got %q", rendered)
	}
	if !strings.Contains(rendered, "error:") {
		t.Errorf("expected 'error:' prefix in output, got %q", rendered)
	}
}

// TestPrintfHandlerMessage renders a record without an "error" attribute as
// its plain message.
func TestPrintfHandlerMessage(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h)
	logger.Info("scraped parish", "url", "https://example.test/")

	want := "scraped parish url=https://example.test/\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerErrorAttrNonError renders a record below slog.LevelError
// that happens to carry an "error" attribute without an "error:" prefix; the
// attribute is shown as a regular "error=<value>" attr.
func TestPrintfHandlerErrorAttrNonError(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h)
	logger.Info("worker finished", "error", errors.New("boom"))

	if got := b.String(); strings.Contains(got, "error:") {
		t.Errorf("expected no 'error:' prefix for a non-error level, got %q", got)
		return
	}
	if got := b.String(); !strings.Contains(got, "error=boom") {
		t.Errorf("expected 'error=boom' attribute, got %q", got)
	}
}

// TestPrintfHandlerNestedGroup renders nested attribute groups as dotted
// keys, e.g. "key1.key2=value".
func TestPrintfHandlerNestedGroup(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h)
	logger.Info("", slog.Group("a",
		slog.Group("b", slog.String("c", "1"), slog.String("d", "2")),
	))

	want := "a.b.c=1 a.b.d=2\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerWarn renders a slog.LevelWarn record with a "warning:"
// prefix, without interpolating any "error" attribute.
func TestPrintfHandlerWarn(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h)
	logger.Warn("cache might be stale")

	want := "warning: cache might be stale\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerWarnColor renders the "warning:" prefix with colour when
// colour is enabled.
func TestPrintfHandlerWarnColor(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, true)
	logger := slog.New(h)
	logger.Warn("cache might be stale")

	rendered := b.String()
	if !strings.Contains(rendered, "\x1b[") {
		t.Errorf("expected ANSI colour codes in output, got %q", rendered)
	}
	if !strings.Contains(rendered, "warning:") {
		t.Errorf("expected 'warning:' prefix in output, got %q", rendered)
	}
}
