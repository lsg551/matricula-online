package main

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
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

// Test_readInput tests the [readInput] function.
func Test_readInput(t *testing.T) {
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
	// NOTE: do NOT use t.Parallel() when changing the global os.Stdin
	withStdin(t, "first\nsecond\n")

	got, err := readStdin()
	if err != nil {
		t.Fatalf("readStdin() err=%v", err)
	}
	want := []string{"first", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readStdin() got=%v want=%v", got, want)
	}
}
