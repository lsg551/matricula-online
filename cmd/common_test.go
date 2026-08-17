package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/mattn/go-isatty"
)

// Test_readInput tests the [readInput] function.
func Test_readInput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		input   string // input to provide to [readInput]
		want    []string
		wantErr bool
	}{
		{
			name:    "empty input",
			input:   "",
			want:    nil,
			wantErr: false,
		},
		{
			name:    "only whitespace input",
			input:   " \t\n\r\n\t\n",
			want:    nil,
			wantErr: false,
		},
		{
			name:    "single line",
			input:   "Hello, World!\n",
			want:    []string{"Hello, World!"},
			wantErr: false,
		},
		{
			name:    "single line with extra whitespace",
			input:   "Hello, World!   \n",
			want:    []string{"Hello, World!"},
			wantErr: false,
		},
		{
			name:    "single line without newline",
			input:   "Hello, World!",
			want:    []string{"Hello, World!"},
			wantErr: false,
		},
		{
			name:    "single line with carriage return",
			input:   "Hello, World!\r\n",
			want:    []string{"Hello, World!"},
			wantErr: false,
		},
		{
			name:    "multi-line",
			input:   "Hello, World!\nThis is a test.\n",
			want:    []string{"Hello, World!", "This is a test."},
			wantErr: false,
		},
		{
			name:    "multi-line with carriage returns",
			input:   "Hello, World!\r\nThis is a test.\r\n",
			want:    []string{"Hello, World!", "This is a test."},
			wantErr: false,
		},
		{
			name:    "mixed newline styles",
			input:   "line-1\r\nline-2\nline-3\r\n",
			want:    []string{"line-1", "line-2", "line-3"},
			wantErr: false,
		},
		{
			name:    "skip blank lines",
			input:   "first\n\n\r\nsecond\n",
			want:    []string{"first", "second"},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := readInput(strings.NewReader(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("readInput() succeeded unexpectedly: got=%v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("readInput() err=%v wantErr=%v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("readInput() got=%v want=%v", got, tt.want)
			}
		})
	}
}

// Test_readStdin tests the [readStdin] function.
//
// The internal logic is outsourced to [readInput] and [Test_readInput], so
// there's not a lot to test here.
func Test_readStdin(t *testing.T) {
	t.Parallel()
	stdin := bytes.NewBufferString("first\nsecond\n")

	got, err := readStdin(stdin)
	if err != nil {
		t.Fatalf("readStdin() err=%v", err)
	}
	want := []string{"first", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readStdin() got=%v want=%v", got, want)
	}
}

// Test_streamIsTerminal tests the [streamIsTerminal] function.
func Test_streamIsTerminal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		stream     any
		want       bool
		skip       bool
		skipReason string
	}{
		{
			name:   "os.Stdin is a terminal",
			stream: os.Stdin,
			want:   true,
			// NOTE: this test will fail if run in a non-interactive environment
			skip:       !isatty.IsTerminal(os.Stdin.Fd()),
			skipReason: "skipping test that requires a terminal",
		},
		{
			name:   "os.Stdout is a terminal",
			stream: os.Stdout,
			want:   true,
			// NOTE: this test will fail if run in a non-interactive environment
			skip:       !isatty.IsTerminal(os.Stdout.Fd()),
			skipReason: "skipping test that requires a terminal",
		},
		{
			name:   "io.Discard is not a terminal",
			stream: io.Discard,
			want:   false,
		},
		{
			name:   "io.Reader is not a terminal",
			stream: strings.NewReader("test"),
			want:   false,
		},
		{
			name:   "io.Writer is not a terminal",
			stream: &bytes.Buffer{},
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.skip {
				t.Skip("skipping test that requires a terminal")
			}
			got := streamIsTerminal(tt.stream)
			if got != tt.want {
				t.Errorf("streamIsTerminal(%T) = %v, want %v", tt.stream, got, tt.want)
			}
		})
	}
}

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
		name      string
		path      string // user-provided value, usually --output <path>
		want      string // expected exporter key
		wantErr   bool
		wantErrIs error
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
			name:      "json instead of jsonl suffix",
			path:      "output.json",
			wantErr:   true,
			wantErrIs: ErrInvalidExportFormat,
		},
		{
			name:    "hidden file with no extension but name==format",
			path:    "test/.jsonl",
			wantErr: true,
		},
		{
			name:    "hidden file with no extension but name==format",
			path:    ".csv",
			want:    "",
			wantErr: true,
		},
		{
			name:      "invalid .xlsx extension",
			path:      "output.xlsx",
			want:      "",
			wantErr:   true,
			wantErrIs: ErrInvalidExportFormat,
		},
		{
			name:    "no extension",
			path:    "output",
			want:    "",
			wantErr: true,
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
			if gotErr == nil && got != tt.want {
				t.Fatalf("inferFormat() got = %v, want %v", got, tt.want)
			}
		})
	}
}

// mockCmd is a lightweight mock for the [cli.Command] struct, implementing the
// [flagState] interface.
type mockCmd struct {
	isSet      map[string]bool
	flagValues map[string]string
}

// newMockCmd creates a new [mockCmd].
//
// with the specified flag  set to true.
// [mockCmd.IsSet] will return true for any flag name in flags.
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

// Test_validateOutputAndFormat tests the [validateOutputAndFormat] function.
func Test_validateOutputAndFormat(t *testing.T) {
	t.Parallel()

	// NOTE: the behaviour depends on the two flags [formatFlag] and
	// [outputFlag] and their default values as well as the inter-play
	// in [validateOutputAndFormat]
	//
	// Permutations to test:
	// 1.  defaults for -o ("-") and -f ([formatFlagDefault])
	// 2.  -o=<PATH> and -f is default (should infer format from path)
	// 3.  -o is default and -f=<FORMAT>
	// 4.1 -o=<PATH> and -f=<FORMAT> (match)
	// 4.2 -o=<PATH> and -f=<FORMAT> (mismatch)

	stdout := &bytes.Buffer{}
	mockPath := filepath.Join(t.TempDir(), "output.mock")

	tests := []struct {
		name    string
		cmd     mockCmd
		wantErr bool
		assert  func(t *testing.T, s exporter.Sink) error
	}{
		{
			name: "#1 default output and default format",
			cmd: newMockCmd(map[string]string{
				"output": outputFlagDefault,
				"format": formatFlagDefault,
			}, map[string]bool{}),
			assert: func(t *testing.T, sink exporter.Sink) error {
				t.Helper()
				// TODO: test that the writer is stdout
				if s := sink.Exporter().Suffix(); s != formatFlagDefault {
					return fmt.Errorf("expected %s, got %s", formatFlagDefault, s)
				}
				return nil
			},
		},
		{
			name: "#2 custom output and default format",
			cmd: newMockCmd(map[string]string{
				"output": mockPath,
				"format": formatFlagDefault,
			}, map[string]bool{
				"output": true,
				// Setting `-f=<default>` should return false for IsSet("format"),
				// causing the function to infer the format from --output
			}),
			assert: func(t *testing.T, sink exporter.Sink) error {
				t.Helper()
				// TODO: test that writer is a file
				if s := sink.Exporter().Suffix(); s != "mock" {
					return fmt.Errorf("expected %s, got %s", "mock", s)
				}
				return nil
			},
		},
		{
			name: "#3 default output and custom format",
			cmd: newMockCmd(map[string]string{
				"output": outputFlagDefault,
				"format": "mock", // everything possible to stdout
			}, map[string]bool{
				"format": true,
			}),
			assert: func(t *testing.T, sink exporter.Sink) error {
				t.Helper()
				// TODO: test that writer is stdout
				if s := sink.Exporter().Suffix(); s != "mock" {
					return fmt.Errorf("expected %s, got %s", "mock", s)
				}
				return nil
			},
		},
		{
			name: "#4.1 custom output and custom format (match)",
			cmd: newMockCmd(map[string]string{
				"output": mockPath,
				"format": "mock",
			}, map[string]bool{
				"output": true,
				"format": true,
			}),
			assert: func(t *testing.T, sink exporter.Sink) error {
				t.Helper()
				// TODO: test that writer is a file
				if s := sink.Exporter().Suffix(); s != "mock" {
					return fmt.Errorf("expected %s, got %s", "mock", s)
				}
				return nil
			},
		},
		{
			name: "#4.2 custom output and custom format (mismatch)",
			cmd: newMockCmd(map[string]string{
				"output": mockPath,
				"format": "csv",
				// output~format mismatch => error
			}, map[string]bool{
				"output": true,
				"format": true,
			}),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotSink, gotErr := validateOutputAndFormat(tt.cmd, mockRegistry, stdout)
			if !tt.wantErr && gotErr != nil {
				t.Fatalf("validateOutputAndFormat() failed unexpectedly: %v", gotErr)
			}
			if tt.wantErr && gotErr == nil {
				t.Fatalf("validateOutputAndFormat() succeeded unexpectedly")
			}
			if gotErr == nil {
				t.Cleanup(func() {
					if err := gotSink.Close(); err != nil {
						t.Errorf("validateOutputAndFormat() close sink: %v", err)
					}
				})
			}
			if gotErr == nil && tt.assert != nil {
				if err := tt.assert(t, gotSink); err != nil {
					t.Fatalf("validateOutputAndFormat() assert: %v", err)
				}
			}
		})
	}
}
