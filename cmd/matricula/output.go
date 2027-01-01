package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/urfave/cli/v3"
)

// Default value of the --output flag.
const outputStdout = "-"

var (
	formatFlagKey = "format"
	// default export format used when neither --format is set nor a format can
	// be inferred from --output (i.e. when writing to standard output)
	formatFlagDefault = "jsonl"

	outputFlagKey     = "output"
	outputFlagDefault = outputStdout

	// ErrInvalidExportFormat indicates that the given export format was not found
	// in a specific registry.
	ErrInvalidExportFormat = fmt.Errorf("invalid export format")
)

// flagState abstracts a few of the methods from [cli.Command] needed to read
// the output-related flags. It keeps the sink construction decoupled from
// [cli.Command].
type flagState interface {
	IsSet(name string) bool    // tells if a user actively set --name
	String(name string) string // retrieves the value of --name
}

// nopCloser wraps an [io.Writer] with a no-op Close method so that
// [os.Stdout] can be used as an [io.WriteCloser] without actually closing it.
//
// If io.WriteCloser(os.Stdout) would be used directly, downstream code
// might call Close(), not knowing it would actually close the underlying
// stdout file descriptor – the CLI would not be able to write anything else to
// stdout after that, which is not the intended behaviour.
type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// inferFormat tries to infer [exporter.Exporter] from the given file path.
// It looks up its file extension in the provided [exporter.Registry].
// If no match is found, an error matching [ErrInvalidExportFormat] is
// returned, naming the path and the valid formats.
func inferFormat(path string, r exporter.Registry) (exporter.Exporter, error) {
	validFormats := strings.Join(r.Suffixes(), ", ")
	// Edge case: `.jsonl` (a hidden file with no extension but name == format)
	// is resolved by [filepath.Ext] to `jsonl`. To prevent this from being
	// misinterpreted as a valid format, the function checks that the stem of
	// the file name is not empty as well.
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if ext == "" || stem == "" {
		return nil, fmt.Errorf("%w: %q has no format extension (valid formats: %s)", ErrInvalidExportFormat, path, validFormats)
	}
	for suffix := range r {
		if strings.EqualFold(ext[1:], suffix) {
			return r[suffix], nil
		}
	}
	return nil, fmt.Errorf("%w: %q (valid formats: %s)", ErrInvalidExportFormat, path, validFormats)
}

// resolveExportFormat determines the effective export format for the given
// --output and --format values.
//
// --format is the source of truth: if it was explicitly set, it always has
// greater precedence regardless of what --output points to. Otherwise the
// format is inferred from the --output file extension; and if --output is
// STDOUT [formatFlagDefault] is used.
//
// The returned [exporter.Exporter] is resolved from the registry; an error is
// returned if the selected format is unknown or cannot be inferred.
func resolveExportFormat(cmd flagState, registry exporter.Registry, output, format string) (exporter.Exporter, error) {
	if cmd.IsSet(formatFlagKey) {
		// --format is the source of truth and wins over --output.
		exp, ok := registry.ExporterBySuffix(format)
		if !ok {
			return nil, fmt.Errorf("%w: %q (valid formats: %s)", ErrInvalidExportFormat, format, strings.Join(registry.Suffixes(), ", "))
		}
		return exp, nil
	}

	if output == outputStdout {
		// nothing to infer a format from, fall back to the default.
		exp, ok := registry.ExporterBySuffix(formatFlagDefault)
		if !ok {
			// FIXME: implementation issue: [formatFlagDefault] MUST be in registry
			return nil, fmt.Errorf("implementation error: format '%v' not in registry", formatFlagDefault)
		}
		return exp, nil
	}

	return inferFormat(output, registry)
}

// newOutputSink resolves the effective export format for the --output and
// --format flags, opens the output destination, and wraps both into an
// [exporter.Sink] that is ready for writing.
//
// The caller owns the returned [exporter.Sink] and is responsible for closing
// it when done.
func newOutputSink(cmd flagState, registry exporter.Registry, defaultOut io.Writer, log *slog.Logger) (exporter.Sink, error) {
	if defaultOut == nil {
		return nil, fmt.Errorf("got nil defaultOut")
	}
	if cmd == nil {
		return nil, fmt.Errorf("got nil command")
	}

	var (
		output = cmd.String(outputFlagKey)
		format = cmd.String(formatFlagKey)
	)
	explicit := cmd.IsSet(formatFlagKey)

	// (1) resolve the effective export format
	exp, err := resolveExportFormat(cmd, registry, output, format)
	if err != nil {
		return nil, err
	}

	if log != nil && explicit && output != outputStdout {
		// --format wins; warn if it overrides a format inferred from --output
		if inferred, ierr := inferFormat(output, registry); ierr == nil && inferred.Suffix() != exp.Suffix() {
			log.Warn(fmt.Sprintf(
				"--format %q overrides the format inferred from --output %q (%s)",
				exp.Suffix(), output, inferred.Suffix(),
			))
		}
	}

	// (2) open the output destination
	var w io.WriteCloser
	if output == outputStdout {
		w = nopCloser{defaultOut}
	} else {
		// #nosec G304 - `output` is a path provided by the user via the --output flag
		f, err := os.OpenFile(output, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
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

// finishSink closes sink and returns its error unless runErr already reports a
// failure. It lets command handlers defer closing the output without dropping
// a failed close (e.g. a truncated export on a full disk) when the run itself
// succeeded.
func finishSink(sink io.Closer, runErr error) error {
	if closeErr := sink.Close(); closeErr != nil && runErr == nil {
		return fmt.Errorf("close output: %w", closeErr)
	}
	return runErr
}

// =============================================================================
//   re-usable / shared output flags
// =============================================================================

// newFormatFlag creates a new [cli.StringFlag] for "-f/--format".
//
// --format is used to explicitly specify / force the output format. If not set
// explicitly, the format is inferred from --output (hence its default
// [formatFlagDefault] may be overridden.)
//
// It ensures the user-specified format is included in the given
// [exporter.Registry].
func newFormatFlag(r exporter.Registry) *cli.StringFlag {
	formats := strings.Join(r.Suffixes(), ",")

	return &cli.StringFlag{
		Name:             formatFlagKey,
		Aliases:          []string{"f"},
		Usage:            fmt.Sprintf("force an output `FORMAT` (%s); automatically inferred from --output if not used", formats),
		Value:            formatFlagDefault,
		ValidateDefaults: true,
		Validator: func(s string) error {
			if _, ok := r[s]; !ok {
				return cli.Exit(fmt.Errorf("%w: %q (valid formats: %s)",
					ErrInvalidExportFormat, s, strings.Join(r.Suffixes(), ", ")), 1)
			}
			return nil
		},
	}
}

// outputFlag returns the shared "-o/--output" flag.
//
// A fresh value is returned per call because urfave/cli stores per-run state on
// the flag.
//
// --output specifies where data should be written to; by default, the output
// is written to STDOUT, and the user can redirect wherever they want. If output
// is set, the format is inferred from the file extension (unless --format
// overrides it) and the output is written to the specified file instead. If the
// value is "-", the output is written to STDOUT as usual.
func outputFlag() *cli.StringFlag {
	return &cli.StringFlag{
		Name:             outputFlagKey,
		Aliases:          []string{"o"},
		Usage:            "output `FILE` or STDOUT if \"-\"",
		Value:            outputFlagDefault,
		ValidateDefaults: true,
		TakesFile:        true,
		Validator: func(s string) error {
			if s == "" {
				return cli.Exit(fmt.Errorf("output file cannot be empty"), 1)
			}
			if s != outputStdout {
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
}
