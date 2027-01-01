package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/lsg551/matricula-online"
	"github.com/mattn/go-isatty"
	"github.com/urfave/cli/v3"
)

// validateURL parses a Matricula url and determines its resource level.
// The parsed [matricula.URL] and its [matricula.URLResource] are returned if
// the url is valid, otherwise an error.
func validateURL(url string) (matricula.URL, matricula.URLResource, error) {
	u, err := matricula.NewURL(url)
	if err != nil {
		return matricula.URL{}, 0, err
	}
	r, err := u.Resource()
	if err != nil {
		return matricula.URL{}, 0, err
	}
	return u, r, nil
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
		url, resource, err := validateURL(u)
		switch {
		case errors.Is(err, matricula.ErrInvalidURL):
			return nil, 0, cli.Exit(fmt.Sprintf("invalid matricula url (#%d): %s", i+1, u), 1)
		case errors.Is(err, matricula.ErrUnknownResource):
			return nil, 0, cli.Exit(fmt.Sprintf("cannot tell the resource level of url (#%d): %s", i+1, u), 1)
		case err != nil:
			return nil, 0, cli.Exit(fmt.Errorf("parse url (#%d): %w", i+1, err), 1)
		}
		if resource != t {
			return nil, 0, cli.Exit(fmt.Sprintf("#%d: %s is a %s URL, expected a %s", i+1, u, resource, t), 1)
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

// probeFilePrefix is the name prefix of the file that [checkWritable] creates
// to test a location.
const probeFilePrefix = ".matricula-"

// checkWritable reports whether files can be created below dir. dir itself
// does not have to exist: the closest existing directory on the way to it is
// tested by creating a file there, which is removed again. No directory is
// created; [get] creates them when it saves the first image.
func checkWritable(dir string) error {
	existing := dir
	for {
		info, err := os.Stat(existing)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("%s is not a directory", existing)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// existing is missing, so a directory could be created there: the
		// test moves on to its parent.
		parent := filepath.Dir(existing)
		if parent == existing {
			return err // the root itself is missing
		}
		existing = parent
	}

	f, err := os.CreateTemp(existing, probeFilePrefix+"*")
	if err != nil {
		return fmt.Errorf("cannot create a file in %s: %w", existing, err)
	}
	err = f.Close()
	if rmErr := os.Remove(f.Name()); err == nil {
		err = rmErr
	}
	return err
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

// =============================================================================
//
//	re-usable / shared flags
//
// =============================================================================

// newParallelFlag creates a new [cli.Uint8Flag] for --parallel/-p. The flag's
// value is the maximum number of tasks a command runs at the same time, and
// the help shows it as the default: with fewer tasks than that, only as many
// run at once. Note that "parallel" is used synonymously with "concurrent"
// as a user-facing term, but it is concurrency that is being controlled.
func newParallelFlag(usage string, defaultValue uint8) *cli.Uint8Flag {
	return &cli.Uint8Flag{
		Name:             parallelFlagKey,
		Aliases:          []string{"p"},
		Usage:            usage,
		Value:            defaultValue,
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
