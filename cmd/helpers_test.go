package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/internal/exporter"
)

// withStdin temporarily replaces [os.Stdin] with a pipe that provides the given
// input string. The original [os.Stdin] is restored after the test finishes.
func withStdin(t *testing.T, input string) {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}

	_, _ = io.WriteString(w, input)
	_ = w.Close() // send EOF to reader

	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = old
		_ = r.Close()
	})
}

type mockExporter struct {
	name   string
	suffix string
}

func (e mockExporter) Name() string   { return e.name }
func (e mockExporter) Suffix() string { return e.suffix }
func (e mockExporter) TagKey() string { return e.suffix }
func (e mockExporter) Export(w io.Writer, data any) error {
	return nil
}

func newMockExporter(name, suffix string) exporter.Exporter {
	return mockExporter{name, suffix}
}

// =============================================================================
// Helper functions for testing command output streams (stdout and stderr).
// =============================================================================

// streamTestFn is a function type for validating the contents of an output
// stream (e.g., stdout or stderr) in tests. It takes a [testing.T] and an
// [io.Reader] for the stream, and returns an error if the validation fails.
type streamTestFn func(t *testing.T, r io.Reader) error

// chain chains multiple [streamTestFn]s into a single function that runs them
// sequentially. If any of the chained functions returns an error, the chain is
// aborted and the error is returned.
func chain(fns ...streamTestFn) streamTestFn {
	return func(t *testing.T, r io.Reader) error {
		for _, fn := range fns {
			if err := fn(t, r); err != nil {
				return err
			}
		}
		return nil
	}
}

// contains returns a [streamTestFn] that checks if the stream contains all of
// the specified substrings. If any substring is not found, an error is returned.
func contains(substrs ...string) streamTestFn {
	if len(substrs) == 0 {
		panic("contains: at least one substring must be provided")
	}
	return func(t *testing.T, r io.Reader) error {
		t.Helper()
		s, err := io.ReadAll(r)
		if err != nil {
			return fmt.Errorf("read stream: %w", err)
		}
		lower := []byte(strings.ToLower(string(s)))
		for _, substr := range substrs {
			if !bytes.Contains(lower, []byte(strings.ToLower(substr))) {
				return fmt.Errorf("expected output to contain %q, got %q", substr, string(s))
			}
		}

		return nil
	}
}

func containsNot(substrs ...string) streamTestFn {
	if len(substrs) == 0 {
		panic("containsNot: at least one substring must be provided")
	}
	return func(t *testing.T, r io.Reader) error {
		t.Helper()
		s, err := io.ReadAll(r)
		if err != nil {
			return fmt.Errorf("read stream: %w", err)
		}
		lower := []byte(strings.ToLower(string(s)))
		for _, substr := range substrs {
			if bytes.Contains(lower, []byte(strings.ToLower(substr))) {
				return fmt.Errorf("expected output to not contain %q, got %q", substr, string(s))
			}
		}

		return nil
	}
}

// isEmpty checks that the reader is empty and returns an error if it is not.
func isEmpty(t *testing.T, r io.Reader) error {
	t.Helper()
	s, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read stream: %w", err)
	}
	if len(s) != 0 {
		return fmt.Errorf("expected empty string, got %q", string(s))
	}
	return nil
}

// isNotEmpty checks that the reader is not empty and returns an error if it is.
func isNotEmpty(t *testing.T, r io.Reader) error {
	t.Helper()
	s, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read stream: %w", err)
	}
	if len(s) == 0 {
		return fmt.Errorf("expected non-empty string, got empty string")
	}
	return nil
}

// =============================================================================
// Helper functions for testing errors
// =============================================================================

// errTestFn is a function type for validating errors in tests. It takes a
// [testing.T] and an error, and returns another error describing the failure.
type errTestFn func(t *testing.T, err error) error

func noErr(t *testing.T, err error) error {
	if err != nil {
		return fmt.Errorf("expected no error, got %w", err)
	}
	return nil
}

func errContains(substrs ...string) errTestFn {
	if len(substrs) == 0 {
		panic("errContains: at least one substring must be provided")
	}
	return func(t *testing.T, err error) error {
		if err == nil {
			return fmt.Errorf("expected error, got none")
		}
		lower := strings.ToLower(err.Error())
		for _, substr := range substrs {
			if !strings.Contains(lower, strings.ToLower(substr)) {
				return fmt.Errorf("expected error to contain %q, got %q", substr, err.Error())
			}
		}
		return nil
	}
}
