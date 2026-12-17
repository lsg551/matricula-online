package main

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

// testLogValuer is a LogValuer whose hidden field must never be printed; only
// its resolved value ("redacted") may appear.
type testLogValuer struct{ secret string }

func (testLogValuer) LogValue() slog.Value { return slog.StringValue("redacted") }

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

// TestPrintfHandlerWithAttrs renders attributes added via WithAttrs.
func TestPrintfHandlerWithAttrs(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h).With("url", "https://example.test/")
	logger.Info("scraped parish")

	want := "scraped parish url=https://example.test/\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerWithAttrsError checks that an "error" attribute added via
// WithAttrs is interpolated into an error line like a record attribute.
func TestPrintfHandlerWithAttrsError(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h).With("error", errors.New("boom"))
	logger.Error("")

	want := "error: boom\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerWithGroup checks that WithGroup prefixes attributes added
// afterwards, and does not modify attributes added before the group.
func TestPrintfHandlerWithGroup(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h).WithGroup("g").With("k", "v")
	logger.Info("msg")

	want := "msg g.k=v\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}

	b.Reset()
	logger = slog.New(newPrintfHandler(&b, slog.LevelDebug, false)).
		With("a", "1").WithGroup("g")
	logger.Info("msg", "b", "2")

	want = "msg a=1 g.b=2\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerConcurrentWithAttrs checks that handlers derived via
// WithAttrs share the parent's write mutex, so concurrent loggers do not
// interleave lines (the race detector also guards the shared writer).
func TestPrintfHandlerConcurrentWithAttrs(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	base := slog.New(newPrintfHandler(&b, slog.LevelDebug, false))
	const n = 50

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			base.With("worker", i).Info("line")
		})
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), n, b.String())
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "line worker=") {
			t.Errorf("malformed or interleaved line %q", line)
		}
	}
}

// TestPrintfHandlerLogValuer checks that LogValuer values are resolved before
// rendering, both on records and on attributes set via With.
func TestPrintfHandlerLogValuer(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	logger := slog.New(h).With("cfg", testLogValuer{secret: "hunter2"})
	logger.Info("loaded", "pw", testLogValuer{secret: "hunter2"})

	want := "loaded cfg=redacted pw=redacted\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
	if strings.Contains(b.String(), "hunter2") {
		t.Errorf("LogValuer secret leaked into output: %q", b.String())
	}
}

// TestPrintfHandlerEmptyKeyGroup checks empty-key groups are inlined, keeping
// the active group prefix and treating an inlined "error" as top-level.
func TestPrintfHandlerEmptyKeyGroup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		log  func(*slog.Logger)
		want string
	}{
		{
			name: "nested empty-key group",
			log: func(l *slog.Logger) {
				l.Info("", slog.Group("a", slog.Group("", slog.String("b", "1"))))
			},
			want: "a.b=1\n",
		},
		{
			name: "record group under WithGroup keeps prefix",
			log: func(l *slog.Logger) {
				l.WithGroup("g").Info("msg", slog.Group("", slog.String("a", "1")))
			},
			want: "msg g.a=1\n",
		},
		{
			name: "With group under WithGroup keeps prefix",
			log: func(l *slog.Logger) {
				l.WithGroup("g").With(slog.Group("", slog.String("a", "1"))).Info("msg")
			},
			want: "msg g.a=1\n",
		},
		{
			name: "inlined error is interpolated",
			log: func(l *slog.Logger) {
				l.Error("m", slog.Group("", slog.String("error", "boom")))
			},
			want: "error: m: boom\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			logger := slog.New(newPrintfHandler(&b, slog.LevelDebug, false))
			tt.log(logger)
			if got := b.String(); got != tt.want {
				t.Errorf("printf handler output = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestPrintfHandlerZeroAttr checks zero attributes and empty groups are elided
// on records and on attributes set via With.
func TestPrintfHandlerZeroAttr(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	logger := slog.New(newPrintfHandler(&b, slog.LevelDebug, false)).With(slog.Attr{})
	logger.Info("msg", slog.Attr{})
	logger.Info("msg", "k", "v")

	want := "msg\nmsg k=v\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerErrorWithoutValue checks an error-level record without an
// error attribute does not end in a dangling colon.
func TestPrintfHandlerErrorWithoutValue(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	logger := slog.New(newPrintfHandler(&b, slog.LevelDebug, false))
	logger.Error("oops")
	logger.Error("oops", "error", errors.New(""))
	logger.Error("oops", "error", errors.New("boom"))

	want := "error: oops\nerror: oops\nerror: oops: boom\n"
	if got := b.String(); got != want {
		t.Errorf("printf handler output = %q, want %q", got, want)
	}
}

// TestPrintfHandlerWithGroupEmptyName checks WithGroup("") returns the
// receiver, as the slog.Handler contract specifies.
func TestPrintfHandlerWithGroupEmptyName(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	h := newPrintfHandler(&b, slog.LevelDebug, false)
	if got := h.WithGroup(""); got != h {
		t.Errorf("WithGroup(\"\") returned a different handler: %v", got)
	}
}
