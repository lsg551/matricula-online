package main

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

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
