package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/lsg551/matricula-online"
	"github.com/mattn/go-isatty"
	"github.com/urfave/cli/v3"
)

// validateURL checks that the url is valid and of resource type t.
// The parsed [matricula.URL] is returned if valid, otherwise an error.
func validateURL(url string, t matricula.URLResource) (matricula.URL, error) {
	u, err := matricula.NewURL(url)
	if err != nil {
		return matricula.URL{}, err
	}
	if r, err := u.Resource(); err != nil {
		return matricula.URL{}, err
	} else if r != t {
		return matricula.URL{}, fmt.Errorf("url not a %s: %s", t.String(), url)
	}
	return u, nil
}

// collectURLs validates each url string in input against the resource type t,
// returning the parsed [matricula.URL]s or an early [cli.Exit] error.
//
// Duplicate urls are removed, preserving the first occurrence. Two urls are
// duplicates when they point at the same parish or church register, regardless
// of query parameters (e.g. a register with and without "?pg=1") or the locale
// segment, which only selects the UI language. The number of removed duplicates
// is returned.
func collectURLs(input []string, t matricula.URLResource) ([]matricula.URL, int, error) {
	urls := make([]matricula.URL, 0, len(input))
	seen := make(map[matricula.URLParts]struct{}, len(input))
	duplicates := 0

	for i, u := range input {
		url, err := validateURL(u, t)
		switch {
		case err != nil && errors.Is(err, matricula.ErrInvalidURL):
			return nil, 0, cli.Exit(fmt.Sprintf("invalid matricula url (#%d): %s", i+1, u), 1)
		case err != nil && errors.Is(err, matricula.ErrUnknownResource):
			return nil, 0, cli.Exit(fmt.Sprintf("url not a %s (#%d): %s", t.String(), i+1, u), 1)
		case err != nil:
			return nil, 0, cli.Exit(fmt.Errorf("parsing url (#%d): %s: %w", i+1, u, err), 1)
		}

		parts, err := url.Parts()
		if err != nil {
			return nil, 0, cli.Exit(fmt.Errorf("parsing url (#%d): %s: %w", i+1, u, err), 1)
		}
		// The locale is the UI language, not part of the register's identity.
		// Could be false in the future.
		parts.Locale = ""
		if _, ok := seen[parts]; ok {
			duplicates++
			continue
		}
		seen[parts] = struct{}{}
		urls = append(urls, url)
	}

	return urls, duplicates, nil
}

// fdStream is implemented by streams that expose a file descriptor.
// [os.File] satisfies this interface, which allows terminal detection for both
// readers and writers.
//
// This is used in practice to tell whether a [io.Reader] or [io.Writer] is a
// wrapped [os.Stdout]/[os.Stdin]. Many functions accept [io.Reader]/[io.Writer]
// instead of [os.File] for testing purposes and abstraction, but later need to
// access a file descriptor (if any).
type fdStream interface {
	Fd() uintptr
}

// streamIsTerminal checks if a stream such as [io.Writer] or [io.Reader] is a
// tty by looking for an [os.File]-compatible file descriptor. If the entity
// can not be asserted as an [os.File] or does not have a file descriptor,
// the function returns false.
func streamIsTerminal(s any) bool {
	if f, ok := s.(fdStream); ok {
		return isatty.IsTerminal(f.Fd())
	}
	return false
}

// readInput reads lines from the [io.Reader] until EOF and returns non-empty,
// trimmed lines.
func readInput(r io.Reader) ([]string, error) {
	s := bufio.NewScanner(r)
	// increase scanner token limit so unusually long lines are handled
	// better (e.g., JSON Lines input)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lines []string
	for s.Scan() {
		if trimmed := strings.TrimSpace(s.Text()); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return lines, nil
}

// readStdin reads non-empty, trimmed lines from stdin-like input.
//
// Example:
//
//	urls, err := readStdin(os.Stdin)
//
// Note that this function should not be used when the reader/stream
// is an interactive terminal, which should be checked beforehand.
func readStdin(r io.Reader) ([]string, error) {
	return readInput(r)
}

// =============================================================================
//
//	re-usable / shared flags
//
// =============================================================================

// newParallelFlag creates a new [cli.Uint8Flag] for --parallel/-p.
//
// It's identical to the global value [parallelFlag], except it allows to set
// the usage text and the default value.
func newParallelFlag(usage string, defaultValue uint8) *cli.Uint8Flag {
	return &cli.Uint8Flag{
		Name:             parallelFlagKey,
		Aliases:          []string{"p"},
		Usage:            usage,
		Value:            defaultValue,
		DefaultText:      "auto",
		ValidateDefaults: true,
		Validator: func(u uint8) error {
			if u == 0 {
				return cli.Exit(fmt.Errorf("'parallel' must be at least 1: %d", u), 1)
			}
			return nil
		},
	}
}

var (
	parallelFlagKey = "parallel"

	statsFlagKey = "stats"

	progressFlagKey = "progress"
)

// WARNING: The flag constructors below return a fresh flag on every call:
// urfave/cli keeps per-run state (parsed value, set/unset markers) on the flag
// value, so sharing instances between runs would leak state (e.g. --progress
// followed by --no-progress in the same process).

// parallelFlag optionally controls concurrency of tasks; has a default value of
// 1, which is more like a fallback. Implementing commands should determine an
// appropriate default (e.g., > 1) if
//
//	cmd.IsSet(parallelFlagKey) == false
//
// The default text therefore shows "auto". Note that "parallel" is used
// synonymously with "concurrent" as a user-facing term, but most often it's
// actually concurreny that's being controlled here.
func parallelFlag() *cli.Uint8Flag {
	return newParallelFlag("number of parallel tasks", 1)
}

// statsFlag controls whether to print stats about the operation. Default is
// true.
func statsFlag() *cli.BoolWithInverseFlag {
	return &cli.BoolWithInverseFlag{
		Name:  statsFlagKey,
		Usage: "print stats about the operation",
		Value: true,
	}
}

// progressFlag controls progress rendering: auto (bar on a terminal, silent
// otherwise) by default, --progress forces line-oriented output when not
// interactive, --no-progress disables it.
func progressFlag() *cli.BoolWithInverseFlag {
	return &cli.BoolWithInverseFlag{
		Name:        progressFlagKey,
		Usage:       "show progress while downloading",
		DefaultText: "auto",
	}
}
