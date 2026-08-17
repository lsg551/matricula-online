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
	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/mattn/go-isatty"
	"github.com/urfave/cli/v3"
)

var ErrInvalidExportFormat = fmt.Errorf("invalid export format")

// inferFormat tries to infer the export format usually specified by
// [formatFlag] from a (user-provided) file path by looking up the file
// extension in the [exporter.Registry]. This key of the exporter is returned.
// If no match is found, [ErrInvalidExportFormat] is returned. Untyped errors
// may be returned as well (e.g., no valid file path).
func inferFormat(path string, r exporter.Registry) (string, error) {
	// NOTE: `.jsonl`, a hidden file with no extension but name == format,
	// is resolved by [filepath.Ext] to `jsonl` – to prevent this from being
	// misinterpreted as a valid format, the function checks that the stem of
	// the file name is not empty as well (i.e., there is actually an extension).
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" || stem == "" {
		return "", fmt.Errorf("parse output file extension: %s", path)
	}
	for suffix := range r {
		if strings.EqualFold(ext[1:], suffix) {
			return suffix, nil
		}
	}
	return "", ErrInvalidExportFormat
}

// nopCloser wraps an [io.Writer] with a no-op Close method so that
// [os.Stdout] can be used as an [io.WriteCloser] without actually closing it.
//
// NOTE: if io.WriteCloser(os.Stdout) would be used directly, downstream code
// might call Close(), not knowing it would actually close the underlying
// stdout file descriptor – the CLI would not be able to write anything else to
// stdout after that, which is not the intended behaviour.
type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// flagState abstracts a few of the methods from [cli.Command].
type flagState interface {
	IsSet(name string) bool    // tells if a user actively set --name
	String(name string) string // retrieves the value of --name
}

// TODO: rename `determineSink` or something

// validateOutputAndFormat handles validation of the [outputFlag] and
// [formatFlag]. It returns an [io.WriteCloser] to write the output to, an
// [exporter.Exporter] that specifies the data format of the written data, or
// an error if any validation fails.
//
// If the user did not specify --output or set it explicitly to "-", output is
// directed to defaultOut, which in most cases should be [os.Stdout] (this
// parameter is mostly only provided as a convenience for testing).
func validateOutputAndFormat(
	cmd flagState,
	registry exporter.Registry,
	defaultOut io.Writer,
) (exporter.Sink, error) {
	var (
		output = cmd.String(outputFlagKey)
		format = cmd.String(formatFlagKey)
	)

	if defaultOut == nil {
		return nil, fmt.Errorf("nil default defaultOut")
	}
	if cmd == nil {
		return nil, fmt.Errorf("nil command")
	}
	if output == "" || format == "" {
		return nil, fmt.Errorf("nil output or format")
	}

	var (
		w   io.WriteCloser
		exp exporter.Exporter
	)

	// Assumptions
	// ===========
	//
	// 1. --output is always set, default is "-"/stdout;
	// 2. --format is always set, default is "jsonl";
	// 3. both are guaranteed to be valid and non-empty
	//
	// Heuristics
	// ==========
	//
	// If --output is set to a valid file:
	//   a. if --format is not set, use [inferFormat] to infer it from the path
	//   b. else check that both match, and raise an error if not
	//

	// (1) handle export format
	if output != "-" {
		// if --output is set to a file, try to infer the format
		inferredFormat, err := inferFormat(output, registry)
		if err != nil {
			if errors.Is(err, ErrInvalidExportFormat) {
				// means the file extension is not recognised
				ext := filepath.Ext(output)
				return nil, fmt.Errorf("invalid inferred export format: %s", ext[1:])
			}
			return nil, fmt.Errorf("infer export format: %w", err)
		}
		if cmd.IsSet(formatFlagKey) && (format != inferredFormat) {
			// check that if --format is explicitly set, it matches the inferred
			// format, otherwise raise an error
			return nil, fmt.Errorf(
				"--format=%s and inferred --output (%s) do not match",
				format, inferredFormat,
			)
		} else {
			// otherwise it's safe to use the inferred format
			format = inferredFormat
		}
	}

	if e, ok := registry.ExporterBySuffix(format); !ok {
		return nil, fmt.Errorf("unkown exporter format: %v", format)
	} else {
		exp = e
	}

	// (2) handle output destination
	if output == "-" {
		w = nopCloser{defaultOut}
	} else {
		// #nosec G304 - `output` is a path provided by the user via the --output
		// flag
		f, err := os.OpenFile(output, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open output file: %w", err)
		}
		w = f
	}

	sink, err := exporter.NewSink(w, exp)
	if err != nil {
		return nil, fmt.Errorf("create sink: %w", err)
	}

	return sink, nil
}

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
func collectURLs(input []string, t matricula.URLResource) ([]matricula.URL, error) {
	urls := make([]matricula.URL, 0, len(input))
	for i, u := range input {
		url, err := validateURL(u, t)
		switch {
		case err != nil && errors.Is(err, matricula.ErrInvalidURL):
			return nil, cli.Exit(fmt.Sprintf("invalid matricula url (#%d): %s", i+1, u), 1)
		case err != nil && errors.Is(err, matricula.ErrUnknownResource):
			return nil, cli.Exit(fmt.Sprintf("url not a %s (#%d): %s", t.String(), i+1, u), 1)
		case err != nil:
			return nil, cli.Exit(fmt.Errorf("parsing url (#%d): %s: %w", i+1, u, err), 1)
		}
		urls = append(urls, url)
	}
	return urls, nil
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

// newFormatFlag creates a new [cli.StringFlag] for --format/-f.
//
// --format is used to explictly specify the output format. The data format
// must be supported by [exporters], otherwise an error is raised.
// Note that --format has no default value in favour of --output inference,
// but [formatFlagDefault] provides a default format when --output is not set
// (or set to '-').
func newFormatFlag(r exporter.Registry) *cli.StringFlag {
	return &cli.StringFlag{
		Name:    formatFlagKey,
		Aliases: []string{"f"},
		Usage: fmt.Sprintf(
			"specify the output `FORMAT`, available: %v",
			strings.Join(r.Suffixes(), ", "),
		),
		Value:            formatFlagDefault,
		ValidateDefaults: true,
		Validator: func(s string) error {
			if s == "" {
				return cli.Exit(fmt.Errorf("no exporter format specified: %v", s), 1)
			}
			if _, ok := r[s]; !ok {
				return cli.Exit(fmt.Errorf("unknown exporter format: %v", s), 1)
			}
			return nil
		},
	}
}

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
	formatFlagKey = "format"
	// default export format used by --format
	formatFlagDefault = "jsonl"
	// NOTE: use [newFormatFlag] instead
	// formatFlag

	outputFlagDefault = "-"
	outputFlagKey     = "output"
	// --output is a convenience flag; by default, the output is written to
	// STDOUT, and the user can redirect wherever they want. If output is set,
	// the format should be inferred (and an error raised in case of mismatch),
	// and written to the specified file instead. If the value is "–", this
	// flag may just be ignored and the output written to STDOUT as usual.
	outputFlag = &cli.StringFlag{
		Name:             outputFlagKey,
		Aliases:          []string{"o"},
		Usage:            "write to a `FILE` or stdout if \"-\"; --format is automatically inferred",
		Value:            outputFlagDefault,
		ValidateDefaults: true,
		TakesFile:        true,
		Validator: func(s string) error {
			if s == "" {
				return cli.Exit(fmt.Errorf("output file cannot be empty"), 1)
			}
			if s != "-" {
				if _, err := os.Stat(s); err != nil {
					if errors.Is(err, os.ErrNotExist) {
						// file does not exist, which is fine (it will be created)
						return nil
					}
					return cli.Exit(fmt.Errorf("invalid output file: %w", err), 1)
				}
			}
			return nil
		},
	}

	parallelFlagKey = "parallel"
	// Optionally controls concurrency of tasks; has a default value of 1,
	// which is more like a fallback. Implementing commands should determine
	// an appropriate default (e.g., > 1) if
	//
	// 	cmd.IsSet(parallelFlagKey) == false
	//
	// The default text therefore shows "auto". Note that "parallel" is used
	// synonymously with "concurrent" as a user-facing term, but most often
	// it's actually concurreny that's being controlled here.
	parallelFlag = newParallelFlag("number of parallel tasks", 1)

	statsFlagKey = "stats"
	// Specifies whether to print stats about the operation. Default is true.
	statsFlag = &cli.BoolWithInverseFlag{
		Name:  statsFlagKey,
		Usage: "print stats about the operation",
		Value: true,
	}
)
