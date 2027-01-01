package main

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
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

// Test_collectURLs_dedupe checks that duplicate urls are removed, preserving
// the first occurrence and ignoring query parameters.
func Test_collectURLs_dedupe(t *testing.T) {
	t.Parallel()

	const (
		register = "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/"
		parish   = "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/"
	)

	tests := []struct {
		name           string
		input          []string
		resource       matricula.URLResource
		want           []string
		duplicates     int
		wantErr        bool
		wantErrContain string
	}{
		{
			name:     "distinct registers keep their order",
			input:    []string{register, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/03/"},
			resource: matricula.URLResourceRegister,
			want:     []string{register, "https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/03/"},
		},
		{
			name:       "exact duplicate is removed",
			input:      []string{register, register},
			resource:   matricula.URLResourceRegister,
			want:       []string{register},
			duplicates: 1,
		},
		{
			name: "locale does not make a duplicate distinct",
			input: []string{
				"https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/",
				"https://data.matricula-online.eu/en/deutschland/dresden/chemnitz/02/",
			},
			resource:   matricula.URLResourceRegister,
			want:       []string{"https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/"},
			duplicates: 1,
		},
		{
			name:       "query parameters do not make a duplicate distinct",
			input:      []string{register, register + "?pg=1", register + "?pg=2"},
			resource:   matricula.URLResourceRegister,
			want:       []string{register},
			duplicates: 2,
		},
		{
			name:       "duplicates across parishes",
			input:      []string{parish, parish},
			resource:   matricula.URLResourceParish,
			want:       []string{parish},
			duplicates: 1,
		},
		{
			name:           "invalid url still fails",
			input:          []string{"not a url"},
			resource:       matricula.URLResourceRegister,
			wantErr:        true,
			wantErrContain: "invalid matricula url",
		},
		{
			name:           "parish url passed where a register is expected",
			input:          []string{parish},
			resource:       matricula.URLResourceRegister,
			wantErr:        true,
			wantErrContain: "is a parish URL, expected a church register",
		},
		{
			name:           "register url passed where a parish is expected",
			input:          []string{register},
			resource:       matricula.URLResourceParish,
			wantErr:        true,
			wantErrContain: "is a church register URL, expected a parish",
		},
		{
			name:           "unknown resource level fails",
			input:          []string{"https://data.matricula-online.eu/de/deutschland/"},
			resource:       matricula.URLResourceParish,
			wantErr:        true,
			wantErrContain: "cannot tell the resource level",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, duplicates, err := collectURLs(tt.input, tt.resource)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("collectURLs() succeeded unexpectedly: %v", got)
				}
				if tt.wantErrContain != "" && !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Errorf("collectURLs() error = %v, want it to contain %q", err, tt.wantErrContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("collectURLs(): %v", err)
			}
			gotStrings := make([]string, len(got))
			for i, u := range got {
				gotStrings[i] = u.String()
			}
			if !reflect.DeepEqual(gotStrings, tt.want) {
				t.Errorf("collectURLs() urls = %v, want %v", gotStrings, tt.want)
			}
			if duplicates != tt.duplicates {
				t.Errorf("collectURLs() duplicates = %d, want %d", duplicates, tt.duplicates)
			}
		})
	}
}

// Test_helpText checks what the help tells the user about --parallel and
// about the arguments of list: each command must state the limit it really
// uses instead of "auto", and list must ask for the parish URLs it accepts.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_helpText(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string // expected text; line breaks and padding are normalised away
	}{
		{
			name: "get states its limit",
			args: []string{"matricula", "get", "--help"},
			want: "--parallel uint, -p uint number of parallel downloads (default: 32)",
		},
		{
			name: "list states its limit",
			args: []string{"matricula", "list", "--help"},
			want: "--parallel uint, -p uint number of parishes fetched at once (default: 10)",
		},
		{
			name: "list asks for parish URLs",
			args: []string{"matricula", "list", "--help"},
			want: "matricula list [options] parish URL(s) to list church registers for",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdin, stdout, stderr bytes.Buffer
			exit, err := run(t.Context(), tt.args, &stdin, &stdout, &stderr)
			if err != nil || exit != 0 {
				t.Fatalf("run() exit = %d, err = %v\nstderr:\n%s", exit, err, stderr.String())
			}

			help := strings.Join(strings.Fields(stdout.String()), " ")
			if !strings.Contains(help, tt.want) {
				t.Errorf("help does not contain %q:\n%s", tt.want, help)
			}
		})
	}
}
