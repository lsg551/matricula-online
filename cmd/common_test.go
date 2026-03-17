package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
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

// Test_inferFormat tests the [inferFormat] function.
func Test_inferFormat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		path      string // user-provided value, usually --output <path>
		want      string // expected exporter key
		wantErr   bool
		wantErrIs error
	}{
		// --- positive test cases ---
		{
			name: "valid .jsonl extension",
			path: "output.jsonl",
			want: "jsonl",
		},
		{
			// assume case-insensitivity
			name: "valid .jsonl extension case insensitive",
			path: "output.JSonL",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with absolute path",
			path: "/my-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with relative path",
			path: "my-rel-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with relative path",
			path: "./my-rel-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with relative path",
			path: "../my-rel-path/to/output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with Windows-style path",
			path: "C:\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with Windows-style relative path",
			path: "my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with Windows-style relative path",
			path: ".\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with Windows-style network path",
			path: "\\my-path\\to\\output.jsonl",
			want: "jsonl",
		},
		{
			name: "valid .jsonl extension with Windows-style path extended-length",
			path: "\\\\?\\C:\\Very\\Long\\Path\\to\\output.jsonl",
			want: "jsonl",
		},
		// {
		// 	// TODO: add X, which should also be a valid exporter;
		// 	name:    "hidden file with no extension but name==format",
		// 	path:    ".X.jsonl",
		// 	want:    "",
		// 	wantErr: true,
		// },
		// --- negative test cases ---
		{
			name:    "hidden file with no extension but name==format",
			path:    "test/.jsonl",
			want:    "",
			wantErr: true,
		},
		{
			// NOTE:
			name:    "hidden file with no extension but name==format",
			path:    ".jsonl",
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
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := inferFormat(tt.path)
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
	isSet map[string]bool
}

// newMockCmd creates a new [mockCmd] with the specified flags set to true.
// [mockCmd.IsSet] will return true for any flag name in flags.
func newMockCmd(flags ...string) mockCmd {
	isSet := make(map[string]bool)
	for _, f := range flags {
		isSet[f] = true
	}
	return mockCmd{isSet: isSet}
}

// IsSet mocks [cli.Command.IsSet].
func (m mockCmd) IsSet(name string) bool {
	return m.isSet[name]
}

// Test_validateOutputAndFormat tests the [validateOutputAndFormat] function.
func Test_validateOutputAndFormat(t *testing.T) {
	t.Parallel()

	stdout := &bytes.Buffer{}
	outPath := t.TempDir() + "/output.jsonl"

	tests := []struct {
		name         string
		out          string
		format       string
		cmd          mockCmd
		wantErr      bool
		wantExporter exporter.Exporter
		writerAssert func(t *testing.T, w io.WriteCloser) error
	}{
		// NOTE: the behaviour depends on the two flags [formatFlag] and
		// [outputFlag] and their default values as well as the inter-play
		// in [validateOutputAndFormat]
		//
		// Permutations to test:
		// 1.  defaults for -o ("-") and -f ([formatFlagDefault])
		// 2   -o=<PATH> and -f is default (should infer format from path)
		// 3.  -o is default and -f=<FORMAT>
		// 4.1 -o=<PATH> and -f=<FORMAT> (matching)
		// 4.2 -o=<PATH> and -f=<FORMAT> (mismatch)
		{
			name:         "output and format defaults",
			out:          outputFlagDefault,
			format:       formatFlagDefault,
			cmd:          newMockCmd(),
			wantExporter: exporters[formatFlagDefault],
			writerAssert: func(t *testing.T, w io.WriteCloser) error {
				t.Helper()
				// whitebox-knowledge: the function wraps the defaultOut io.Writer
				// in a nopCloser and only that, so defaultOut==nopCloser
				nc, ok := w.(nopCloser)
				if !ok {
					return fmt.Errorf("expected nopCloser, got %T", w)
				}
				if nc.Writer != stdout {
					return fmt.Errorf("expected nopCloser to wrap defaultOut")
				}
				return nil
			},
		},
		{
			name: "output set to a path, format default",
			// TODO: use a different extension than the default .jsonl once more
			// exporters are added to avoid false negatives
			out:          outPath,
			format:       "",
			cmd:          mockCmd{isSet: map[string]bool{}},
			wantExporter: exporters[formatFlagDefault],
			writerAssert: func(t *testing.T, w io.WriteCloser) error {
				t.Helper()
				f, ok := w.(*os.File)
				if !ok {
					return fmt.Errorf("expected *os.File, got %T", w)
				}
				if f.Name() != outPath {
					return fmt.Errorf("unexpected file path: got %q want %q", f.Name(), outPath)
				}
				if err := f.Close(); err != nil {
					return fmt.Errorf("close output file: %w", err)
				}
				return nil
			},
		},
		// TODO: add more test cases, but implement more exporters first and
		// make the registry a parameter of the function
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotWriter, gotExporter, gotErr := validateOutputAndFormat(tt.out, tt.format, stdout, tt.cmd)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("validateOutputAndFormat() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("validateOutputAndFormat() succeeded unexpectedly")
			}
			if tt.writerAssert != nil {
				if err := tt.writerAssert(t, gotWriter); err != nil {
					t.Fatalf("validateOutputAndFormat() writer assertion failed: %v", err)
				}
			}
			if gotExporter.Suffix() != tt.wantExporter.Suffix() {
				t.Fatalf("validateOutputAndFormat() exporter suffix = %q, want %q", gotExporter.Suffix(), tt.wantExporter.Suffix())
			}
		})
	}
}
