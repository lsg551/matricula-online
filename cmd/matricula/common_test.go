package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/replay"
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

// errMustNotRead fails a read from a reader that stands for a standard input
// that must not be read.
var errMustNotRead = errors.New("standard input was read")

// mustNotRead is an [io.Reader] that fails on every read.
type mustNotRead struct{}

func (mustNotRead) Read([]byte) (int, error) { return 0, errMustNotRead }

// Test_inputURLs covers how [inputURLs] turns arguments and standard input
// into urls: urls given as arguments only, "-" in every position, and the
// cases that leave no url at all.
func Test_inputURLs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		// stdin is what the reader provides. With noRead, the reader fails
		// on every read instead: standard input must not be read at all.
		stdin  string
		noRead bool
		want   []string
		// wantErr is text the error must contain; empty: no error.
		wantErr string
	}{
		{
			name:   "urls as arguments only",
			args:   []string{"a", "b"},
			noRead: true,
			want:   []string{"a", "b"},
		},
		{
			name:  "no arguments",
			stdin: "a\nb\n",
			want:  []string{"a", "b"},
		},
		{
			name:  "no arguments, blank lines and spaces",
			stdin: " a \n\n\t\nb",
			want:  []string{"a", "b"},
		},
		{
			name:  `"-" alone`,
			args:  []string{"-"},
			stdin: "a\nb\n",
			want:  []string{"a", "b"},
		},
		{
			name:  `"-" after a url`,
			args:  []string{"a", "-"},
			stdin: "b\nc\n",
			want:  []string{"a", "b", "c"},
		},
		{
			name:  `"-" before a url`,
			args:  []string{"-", "a"},
			stdin: "b\n",
			want:  []string{"b", "a"},
		},
		{
			name:  `"-" between urls`,
			args:  []string{"a", "-", "b"},
			stdin: "c\n",
			want:  []string{"a", "c", "b"},
		},
		{
			name:  `"-" twice`,
			args:  []string{"-", "-"},
			stdin: "a\n",
			want:  []string{"a", "a"},
		},
		{
			name:    `"-" without urls on standard input`,
			args:    []string{"-"},
			wantErr: "no input urls provided via arguments or stdin",
		},
		{
			name: `"-" without urls on standard input, next to a url`,
			args: []string{"a", "-"},
			want: []string{"a"},
		},
		{
			name:    "no arguments and no urls on standard input",
			wantErr: "no input urls provided via arguments or stdin",
		},
		{
			name:    `"-" and a reader that fails`,
			args:    []string{"-"},
			noRead:  true,
			wantErr: errMustNotRead.Error(),
		},
		{
			name:    "no arguments and a reader that fails",
			noRead:  true,
			wantErr: errMustNotRead.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var r io.Reader = strings.NewReader(tt.stdin)
			if tt.noRead {
				r = mustNotRead{}
			}
			got, err := inputURLs(tt.args, r)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("inputURLs() error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("inputURLs() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("inputURLs() = %q, want %q", got, tt.want)
			}
		})
	}
}

// Test_stdinIsTerminal checks that get and list do not read from a terminal:
// with "-" they say that they cannot, and without any url argument they keep
// saying that no url was given. Both stop before their first request. The
// test runners on CI have no terminal, so [isTerminal] reports one for this
// test. Standard input is a reader that fails on every read, so a run that
// reads it anyway fails the test instead of looking stopped.
//
//nolint:paralleltest // changes the package variable isTerminal; run() uses process-wide CLI writers
func Test_stdinIsTerminal(t *testing.T) {
	saved := isTerminal
	isTerminal = func(any) bool { return true }
	t.Cleanup(func() { isTerminal = saved })

	tests := []struct {
		name    string
		command string
		args    []string // url arguments of the command
		wantErr string
	}{
		{
			name:    `get with "-"`,
			command: "get",
			args:    []string{"-"},
			wantErr: "cannot read urls from standard input because it is a terminal",
		},
		{
			name:    "get without arguments",
			command: "get",
			wantErr: "no input urls provided via arguments or stdin",
		},
		{
			name:    `list with "-"`,
			command: "list",
			args:    []string{"-"},
			wantErr: "cannot read urls from standard input because it is a terminal",
		},
		{
			name:    "list without arguments",
			command: "list",
			wantErr: "no input urls provided via arguments or stdin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			args := []string{"matricula", tt.command}
			if tt.command == "get" {
				// get tests its output location first; keep that test out of
				// the repository directory.
				args = append(args, "-o", t.TempDir())
			}
			args = append(args, tt.args...)
			var stdout, stderr bytes.Buffer
			exit, err := run(ctx, args, mustNotRead{}, &stdout, &stderr)

			if exit != 1 {
				t.Errorf("run() exit = %d, want 1", exit)
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("run() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if got := stdout.String(); got != "" {
				t.Errorf("run() printed output although no url was given:\n%s", got)
			}
			if requests := srv.Requests(); len(requests) != 0 {
				t.Errorf("run() made %d request(s), although no url was given:\n%s",
					len(requests), strings.Join(requests, "\n"))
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

// Test_helpText checks what the help tells the user about --parallel, about
// the arguments of list and about reading urls from STDIN: each command must
// state the limit it really uses instead of "auto", list must ask for the
// parish URLs it accepts, and get and list must say how their URLs can be read
// from STDIN. The example of find must leave no open question.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_helpText(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string // expected text; line breaks and padding are normalised away
		// notWant is text the help must not contain; empty: nothing.
		notWant string
	}{
		{
			name: "get states its limit",
			args: []string{"matricula", "get", "--help"},
			want: "--parallel int, -p int number of parallel downloads (default: 32)",
		},
		{
			name: "list states its limit",
			args: []string{"matricula", "list", "--help"},
			want: "--parallel int, -p int number of parishes fetched at once (default: 10)",
		},
		{
			name: "list asks for parish URLs",
			args: []string{"matricula", "list", "--help"},
			want: "matricula list [options] parish URL(s) to list church registers for",
		},
		{
			name: "get says how urls are read from STDIN",
			args: []string{"matricula", "get", "--help"},
			want: `read from STDIN, one per line: give no argument, or "-" in place of a URL`,
		},
		{
			name: "list says how urls are read from STDIN",
			args: []string{"matricula", "list", "--help"},
			want: `read from STDIN, one per line: give no argument, or "-" in place of a URL`,
		},
		{
			name:    "find explains its example without an open question",
			args:    []string{"matricula", "find", "--help"},
			want:    "When only --year-end is given, 1500 is the start year Matricula Online uses by default",
			notWant: "(?)",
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
			if tt.notWant != "" && strings.Contains(help, tt.notWant) {
				t.Errorf("help contains %q:\n%s", tt.notWant, help)
			}
		})
	}
}

// Test_parallelRange checks that get and list reject a --parallel value
// outside 1 to 255 with a message that states the range, before any request.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_parallelRange(t *testing.T) {
	tests := []struct {
		command string
		value   string // the value given to --parallel
	}{
		{command: "get", value: "0"},
		{command: "get", value: "300"},
		{command: "list", value: "0"},
		{command: "list", value: "300"},
	}

	for _, tt := range tests {
		t.Run(tt.command+" -p "+tt.value, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			args := []string{"matricula", tt.command}
			if tt.command == "get" {
				// get tests its output location first; keep that test out of
				// the repository directory.
				args = append(args, "-o", t.TempDir())
			}
			args = append(args, "-p", tt.value)
			var stdin, stdout, stderr bytes.Buffer
			exit, err := run(ctx, args, &stdin, &stdout, &stderr)

			wantErr := "'parallel' must be between 1 and 255: " + tt.value
			if exit != 1 {
				t.Errorf("run() exit = %d, want 1", exit)
			}
			if err == nil || !strings.Contains(err.Error(), wantErr) {
				t.Errorf("run() error = %v, want it to contain %q", err, wantErr)
			}
			if got := stdout.String(); got != "" {
				t.Errorf("run() printed output although the value was rejected:\n%s", got)
			}
			if requests := srv.Requests(); len(requests) != 0 {
				t.Errorf("run() made %d request(s), although the value was rejected:\n%s",
					len(requests), strings.Join(requests, "\n"))
			}
		})
	}
}
