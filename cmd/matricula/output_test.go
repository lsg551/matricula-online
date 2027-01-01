package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/internal/exporter"
)

var xmlMockExporter = newMockExporter("XML", "xml")

var mockRegistry = exporter.Registry{
	"jsonl": exporter.JSONLines{},
	"csv":   exporter.CSVExporter{},
	"mock":  newMockExporter("Mock Format", "mock"),
	"xml":   xmlMockExporter,
}

// Test_inferFormat tests the [inferFormat] function.
func Test_inferFormat(t *testing.T) {
	t.Parallel()

	type inferFormatTest struct {
		name           string
		path           string // user-provided value, usually --output <path>
		want           string // expected exporter key
		wantErr        bool
		wantErrIs      error
		wantErrContain string
	}

	tests := []inferFormatTest{
		// --- positive test cases ---
		{
			// assume case-insensitivity
			name: "valid extension case insensitive",
			path: "output.JSonL",
			want: "jsonl",
		},
		{
			name: "valid extension with absolute path",
			path: "/my-path/to/output.csv",
			want: "csv",
		},
		{
			name: "valid extension with relative path",
			path: "my-rel-path/to/output.xml",
			want: "xml",
		},
		{
			name: "valid extension with relative path",
			path: "./my-rel-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with relative path",
			path: "../my-rel-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with Windows-style path",
			path: "C:\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with Windows-style relative path",
			path: "my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with Windows-style relative path",
			path: ".\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with Windows-style network path",
			path: "\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid extension with Windows-style path extended-length",
			path: "\\\\?\\C:\\Very\\Long\\Path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "hidden file with name being a valid exporter",
			path: ".csv.jsonl",
			want: "jsonl",
		},
		// --- negative test cases ---
		{
			name:           "json instead of jsonl suffix",
			path:           "output.json",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"output.json" (valid formats: csv, jsonl, mock, xml)`,
		},
		{
			name:           "hidden file with no extension but name==format",
			path:           "test/.jsonl",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"test/.jsonl" has no format extension`,
		},
		{
			name:           "hidden file with no extension but name==format",
			path:           ".csv",
			want:           "",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `".csv" has no format extension`,
		},
		{
			name:           "invalid .xlsx extension",
			path:           "output.xlsx",
			want:           "",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"output.xlsx" (valid formats: csv, jsonl, mock, xml)`,
		},
		{
			name:           "no extension",
			path:           "output",
			want:           "",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"output" has no format extension (valid formats: csv, jsonl, mock, xml)`,
		},
	}

	// for each extension, just a simple test...
	for suffix := range mockRegistry {
		tests = append(tests, inferFormatTest{
			name: fmt.Sprintf("valid %s file", suffix),
			path: "test." + suffix,
			want: suffix,
		})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := inferFormat(tt.path, mockRegistry)
			if (gotErr != nil) != tt.wantErr {
				t.Fatalf("inferFormat() error = %v, wantErr %v, err=%v", gotErr != nil, tt.wantErr, gotErr)
			}
			if tt.wantErrIs != nil && !errors.Is(gotErr, tt.wantErrIs) {
				t.Fatalf("inferFormat() error = %v, wantErrIs %v", gotErr, tt.wantErrIs)
			}
			if tt.wantErrContain != "" && (gotErr == nil || !strings.Contains(gotErr.Error(), tt.wantErrContain)) {
				t.Fatalf("inferFormat() error = %v, want it to contain %q", gotErr, tt.wantErrContain)
			}
			if gotErr == nil && got.Suffix() != tt.want {
				t.Fatalf("inferFormat() got = %v, want %v", got.Suffix(), tt.want)
			}
		})
	}
}

// Test_resolveExportFormat tests the [resolveExportFormat] function.
//
// --format is the source of truth: if explicitly set, it always wins over the
// format inferred from --output. Otherwise the format is inferred from the
// --output file extension, or falls back to [formatFlagDefault] for standard
// output.
func Test_resolveExportFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		output         string // --output value
		setFormat      bool   // whether --format was explicitly set
		format         string // --format value (only used if setFormat)
		want           string // expected resolved format
		wantErr        bool
		wantErrIs      error
		wantErrContain string
	}{
		{
			name:      "--format set wins over --output extension",
			output:    "out.csv",
			setFormat: true,
			format:    "jsonl",
			want:      "jsonl",
		},
		{
			name:      "--format set together with standard output",
			output:    outputStdout,
			setFormat: true,
			format:    "mock",
			want:      "mock",
		},
		{
			name:   "unset format and standard output falls back to default",
			output: outputStdout,
			want:   formatFlagDefault,
		},
		{
			name:   "unset format infers from output extension",
			output: "out.mock",
			want:   "mock",
		},
		{
			name:           "unset format and unknown output extension errors",
			output:         "out.xlsx",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"out.xlsx" (valid formats: csv, jsonl, mock, xml)`,
		},
		{
			name:           "unset format and output without extension errors",
			output:         "out",
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"out" has no format extension`,
		},
		{
			name:           "--format set but not in registry errors",
			output:         "out.csv",
			setFormat:      true,
			format:         "nope", // not in mockRegistry
			wantErr:        true,
			wantErrIs:      ErrInvalidExportFormat,
			wantErrContain: `"nope" (valid formats: csv, jsonl, mock, xml)`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			format := formatFlagDefault
			if tt.setFormat {
				format = tt.format
			}
			cmd := newMockCmd(
				map[string]string{"output": tt.output, "format": format},
				map[string]bool{"format": tt.setFormat},
			)
			got, gotErr := resolveExportFormat(cmd, mockRegistry, tt.output, format)
			if (gotErr != nil) != tt.wantErr {
				t.Fatalf("resolveExportFormat() error = %v, wantErr %v, err=%v", gotErr != nil, tt.wantErr, gotErr)
			}
			if tt.wantErrIs != nil && !errors.Is(gotErr, tt.wantErrIs) {
				t.Fatalf("resolveExportFormat() error = %v, wantErrIs %v", gotErr, tt.wantErrIs)
			}
			if tt.wantErrContain != "" && (gotErr == nil || !strings.Contains(gotErr.Error(), tt.wantErrContain)) {
				t.Fatalf("resolveExportFormat() error = %v, want it to contain %q", gotErr, tt.wantErrContain)
			}
			if gotErr == nil && got.Suffix() != tt.want {
				t.Fatalf("resolveExportFormat() got = %v, want %v", got.Suffix(), tt.want)
			}
		})
	}
}

// Test_newFormatFlag_unknownFormat checks that the validator of the --format
// flag rejects a format the registry does not provide: the error matches
// [ErrInvalidExportFormat], like the errors for an unknown output extension,
// and names the valid formats.
func Test_newFormatFlag_unknownFormat(t *testing.T) {
	t.Parallel()

	err := newFormatFlag(mockRegistry).Validator("nope")
	if !errors.Is(err, ErrInvalidExportFormat) {
		t.Fatalf("Validator() error = %v, want it to match ErrInvalidExportFormat", err)
	}
	if want := `invalid export format: "nope" (valid formats: csv, jsonl, mock, xml)`; err.Error() != want {
		t.Errorf("Validator() error = %q, want %q", err, want)
	}
}

// mockCmd is a lightweight mock for the [cli.Command] struct, implementing the
// [flagState] interface.
type mockCmd struct {
	isSet      map[string]bool
	flagValues map[string]string
}

func newMockCmd(values map[string]string, set map[string]bool) mockCmd {
	return mockCmd{
		isSet:      set,
		flagValues: values,
	}
}

// IsSet mocks [cli.Command.IsSet].
func (m mockCmd) IsSet(name string) bool {
	return m.isSet[name]
}

// String mocks [cli.Command.String].
func (m mockCmd) String(name string) string {
	v, ok := m.flagValues[name]
	if !ok {
		return ""
	}
	return v
}

// Test_newOutputSink tests the [newOutputSink] function.
//
// --format is the source of truth over --output. An unset --format keeps
// its default value ([formatFlagDefault]) but IsSet("format") is false, so
// the format gets inferred from --output (or stays at the default for
// standard output).
//
// Permutations to test:
// 1.  defaults for -o ("-") and unset -f (should fall back to [formatFlagDefault])
// 2.  -o=<PATH> and unset -f (should infer format from path)
// 3.  -o is default and -f=<FORMAT> (explicit)
// 4.1 -o=<PATH> and -f=<FORMAT> (match)
// 4.2 -o=<PATH> and -f=<FORMAT> (mismatch => --format wins)
//
// Each case also asserts the destination: bytes written to the sink must land
// in the default output (stdout) or in the --output file, respectively.
func Test_newOutputSink(t *testing.T) {
	t.Parallel()

	body := []byte("test")

	tests := []struct {
		name       string
		output     string // --output value (file name without dir)
		outputSet  bool   // whether --output was explicitly set
		setFormat  bool   // whether --format was explicitly set
		format     string // --format value (ignored if setFormat is false)
		toStdout   bool   // whether the destination is standard output
		wantSuffix string // expected exporter suffix
	}{
		{
			name:       "#1 default output and unset format",
			output:     outputFlagDefault,
			format:     formatFlagDefault,
			toStdout:   true,
			wantSuffix: formatFlagDefault,
		},
		{
			name:       "#2 custom output and unset format",
			output:     "out.mock",
			outputSet:  true,
			format:     formatFlagDefault,
			wantSuffix: "mock",
		},
		{
			name:       "#3 default output and custom format",
			output:     outputFlagDefault,
			setFormat:  true,
			format:     "mock",
			toStdout:   true,
			wantSuffix: "mock",
		},
		{
			name:       "#4.1 custom output and custom format (match)",
			output:     "out.mock",
			outputSet:  true,
			setFormat:  true,
			format:     "mock",
			wantSuffix: "mock",
		},
		{
			name:       "#4.2 custom output and custom format (--format wins)",
			output:     "out.mock",
			outputSet:  true,
			setFormat:  true,
			format:     "csv", // --format is the source of truth
			wantSuffix: "csv",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			output := tt.output
			if !tt.toStdout {
				output = filepath.Join(t.TempDir(), tt.output)
			}
			format := formatFlagDefault
			if tt.setFormat {
				format = tt.format
			}
			stdout := &bytes.Buffer{}
			cmd := newMockCmd(
				map[string]string{"output": output, "format": format},
				map[string]bool{"output": tt.outputSet, "format": tt.setFormat},
			)

			gotSink, gotErr := newOutputSink(cmd, mockRegistry, stdout, nil)
			if gotErr != nil {
				t.Fatalf("newOutputSink() failed unexpectedly: %v", gotErr)
			}
			if s := gotSink.Exporter().Suffix(); s != tt.wantSuffix {
				t.Fatalf("newOutputSink() suffix = %v, want %v", s, tt.wantSuffix)
			}

			if _, err := gotSink.Write(body); err != nil {
				t.Fatalf("newOutputSink() write: %v", err)
			}
			if err := gotSink.Close(); err != nil {
				t.Fatalf("newOutputSink() close: %v", err)
			}

			if tt.toStdout {
				if got := stdout.String(); got != string(body) {
					t.Fatalf("destination = stdout, got %q, want %q", got, body)
				}
			} else {
				data, err := os.ReadFile(output)
				if err != nil {
					t.Fatalf("expected output file to be created: %v", err)
				}
				if got := string(data); got != string(body) {
					t.Fatalf("file content = %q, want %q", got, body)
				}
			}
		})
	}
}

// closeFunc adapts a function to [io.Closer].
type closeFunc func() error

func (f closeFunc) Close() error { return f() }

// Test_finishSink checks that a failed close is surfaced only when the run
// itself did not already fail.
func Test_finishSink(t *testing.T) {
	t.Parallel()

	prior := errors.New("prior failure")
	closeErr := errors.New("disk full")
	ok := closeFunc(func() error { return nil })
	failing := closeFunc(func() error { return closeErr })

	tests := []struct {
		name      string
		sink      io.Closer
		runErr    error
		wantNil   bool
		wantIs    error
		wantPrior bool
	}{
		{name: "close ok, no run error", sink: ok, wantNil: true},
		{name: "close ok, prior error", sink: ok, runErr: prior, wantPrior: true},
		{name: "close fails, no run error", sink: failing, wantIs: closeErr},
		{name: "close fails, prior error wins", sink: failing, runErr: prior, wantPrior: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := finishSink(tt.sink, tt.runErr)
			switch {
			case tt.wantNil:
				if got != nil {
					t.Errorf("finishSink() = %v, want nil", got)
				}
			case tt.wantPrior:
				if !errors.Is(got, prior) {
					t.Errorf("finishSink() = %v, want the prior error %v", got, prior)
				}
			default:
				if !errors.Is(got, tt.wantIs) {
					t.Errorf("finishSink() = %v, want errors.Is %v", got, tt.wantIs)
				}
				if !strings.Contains(got.Error(), "close output") {
					t.Errorf("finishSink() error = %v, want it to mention closing output", got)
				}
			}
		})
	}
}

// Test_newOutputSink_errors tests the error paths of [newOutputSink].
func Test_newOutputSink_errors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dirCmd := newMockCmd(
		map[string]string{"output": dir, "format": "jsonl"},
		map[string]bool{"output": true, "format": true},
	)

	tests := []struct {
		name       string
		cmd        flagState
		defaultOut io.Writer
	}{
		{
			name:       "nil defaultOut",
			cmd:        newMockCmd(map[string]string{}, map[string]bool{}),
			defaultOut: nil,
		},
		{
			name:       "nil command",
			cmd:        nil,
			defaultOut: &bytes.Buffer{},
		},
		{
			// --format is set explicitly so [resolveExportFormat] returns early
			// without inferring from the (directory) path, letting os.OpenFile
			// fail with "is a directory".
			name:       "output is a directory",
			cmd:        dirCmd,
			defaultOut: &bytes.Buffer{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sink, err := newOutputSink(tt.cmd, mockRegistry, tt.defaultOut, nil)
			if err == nil {
				t.Fatal("newOutputSink() succeeded unexpectedly")
			}
			if sink != nil {
				t.Fatalf("newOutputSink() returned a sink on error: %v", sink)
			}
		})
	}
}

// compile-time assertion that mockCmd satisfies flagState.
var _ flagState = mockCmd{}
