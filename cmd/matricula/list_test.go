package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

//nolint:paralleltest // run() uses process-wide CLI writers
func Test_list(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "list", parishURL}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Fatalf("run() exit = %d, want 0\nstderr:\n%s", exit, stderr.String())
	}

	var got matricula.Parish
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("decode output: %v\nstdout:\n%s", err, stdout.String())
	}

	want, err := extract.Parish(parishURL, fixtureDoc(t, parishURL))
	if err != nil {
		t.Fatalf("extract parish: %v", err)
	}
	if !reflect.DeepEqual(got, *want) {
		t.Errorf("list output does not match extract.Parish()")
	}
}

// Test_list_stdinArg checks that the argument "-" stands for the urls read
// from standard input: "list -" prints what "list <url>" prints, and "-" may
// stand next to url arguments. When neither side provides a url, list fails
// before its first request.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_list_stdinArg(t *testing.T) {
	// the reference: list with the url as an argument
	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(withReplayScraper(t.Context(), replay.New(t)), []string{"matricula", "list", parishURL}, &stdin, &stdout, &stderr)
	if err != nil || exit != 0 {
		t.Fatalf("list with the url as an argument: exit = %d, err = %v\nstderr:\n%s", exit, err, stderr.String())
	}
	reference := stdout.String()
	if reference == "" {
		t.Fatal("list with the url as an argument printed nothing")
	}

	tests := []struct {
		name       string
		args       []string // url arguments of list
		stdin      string
		wantErr    string // text the returned error must contain; empty: the run must succeed
		wantStderr string
	}{
		{
			name:  `"-" alone`,
			args:  []string{"-"},
			stdin: parishURL + "\n",
		},
		{
			name:       `"-" next to a url argument`,
			args:       []string{parishURL, "-"},
			stdin:      parishURL + "\n",
			wantStderr: "ignoring 1 duplicate url",
		},
		{
			name:    `"-" without urls on standard input`,
			args:    []string{"-"},
			wantErr: "no input urls provided via arguments or stdin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			stdin.WriteString(tt.stdin)
			args := append([]string{"matricula", "list"}, tt.args...)
			exit, err := run(ctx, args, &stdin, &stdout, &stderr)

			if tt.wantErr != "" {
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
				return
			}

			if err != nil || exit != 0 {
				t.Fatalf("run() exit = %d, err = %v\nstderr:\n%s", exit, err, stderr.String())
			}
			if got := stdout.String(); got != reference {
				t.Errorf("output differs from that of list with the url as an argument:\ngot:\n%s", got)
			}
			if want := tt.wantStderr; want != "" && !strings.Contains(stderr.String(), want) {
				t.Errorf("stderr does not contain %q:\n%s", want, stderr.String())
			}
		})
	}
}

// Test_list_bestEffort checks that a failing parish does not abort the whole
// run: the parish that could be scraped is still exported, and the command
// exits non-zero to report the failure.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_list_bestEffort(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	// the second parish is not recorded and thus fails with a 404
	badURL := "https://data.matricula-online.eu/sl/slovenia/maribor/nonexistent/"

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "list", parishURL, badURL}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an error for the failing parish")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}

	// the summary is concise, not a joined blob of every failure
	if want := "1 of 2 parishes failed"; err.Error() != want {
		t.Errorf("run() error = %q, want %q", err.Error(), want)
	}

	// each failure is reported to the user with the "error:" prefix
	if got := stderr.String(); !strings.Contains(got, "error:") || !strings.Contains(got, badURL) {
		t.Errorf("stderr does not report the failing parish:\n%s", got)
	}

	// the good parish must still be in the output
	var got matricula.Parish
	dec := json.NewDecoder(&stdout)
	for {
		if err := dec.Decode(&got); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			t.Fatalf("decode output: %v\nstdout:\n%s", err, stdout.String())
		}
	}
	if got.URL != parishURL {
		t.Errorf("output URL = %q, want %q (the scraped parish must still be exported)", got.URL, parishURL)
	}
}

// Test_list_invalidURLKeepsOutputFile checks that an invalid URL aborts before
// the output file is opened: the existing file must not be truncated.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_list_invalidURLKeepsOutputFile(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	out := filepath.Join(t.TempDir(), "existing.jsonl")
	const want = "{\"keep\":\"me\"}\n"
	if err := os.WriteFile(out, []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "list", "-o", out, "not-a-url"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an invalid URL error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if string(got) != want {
		t.Errorf("output file was modified: got %q, want %q", got, want)
	}
	if reqs := srv.Requests(); len(reqs) != 0 {
		t.Errorf("expected no requests, got %v", reqs)
	}
}

// Test_run_twice ensures that consecutive run() calls in one process each get
// their own output. urfave/cli keeps per-run state on the command values, so
// sharing the command instances between runs would drop the second run's output.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_run_twice(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	for i := range 2 {
		var stdin, stdout, stderr bytes.Buffer
		exit, err := run(ctx, []string{"matricula", "list", parishURL}, &stdin, &stdout, &stderr)
		if err != nil || exit != 0 {
			t.Fatalf("run #%d: exit=%d err=%v\nstderr:\n%s", i+1, exit, err, stderr.String())
		}
		if stdout.Len() == 0 {
			t.Errorf("run #%d produced no output", i+1)
		}
	}
}
