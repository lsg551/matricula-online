package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/internal/replay"
)

// stubDioceseOptions replaces the network fetch used by --diocese-ids for the
// duration of the test.
func stubDioceseOptions(t *testing.T, options map[int]string) {
	t.Helper()
	prev := fetchDioceseOptions
	fetchDioceseOptions = func(context.Context) (map[int]string, error) { return options, nil }
	t.Cleanup(func() { fetchDioceseOptions = prev })
}

// Test_find_dioceseIDs ensures that --diocese-ids prints the options and exits
// WITHOUT running the search. Regression test: once, the flag action returned
// nil instead of a code-0 exit, so `find` still performed a full search.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_dioceseIDs(t *testing.T) {
	stubDioceseOptions(t, map[int]string{1: "Foo", 2: "Bar"})

	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--diocese-ids"}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Errorf("run() exit = %d, want 0", exit)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr should be empty, got:\n%s", stderr.String())
	}

	// the table is printed
	for _, want := range []string{"ID", "Diocese", "Foo", "Bar"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout does not contain %q:\n%s", want, stdout.String())
		}
	}

	// the search must NOT have run
	if reqs := srv.Requests(); len(reqs) != 0 {
		t.Errorf("expected no search requests, got %v", reqs)
	}
}

// Test_run_exitCodeZero ensures a code-0 cli.ExitCoder is reported as success.
//
//nolint:paralleltest // stubs the package-level diocese fetch
func Test_run_exitCodeZero(t *testing.T) {
	stubDioceseOptions(t, map[int]string{1: "Foo"})

	exit, err := run(t.Context(), []string{"matricula", "find", "--diocese-ids"}, &bytes.Buffer{}, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("run() returned an error for a code-0 exit: %v", err)
	}
	if exit != 0 {
		t.Errorf("run() exit = %d, want 0", exit)
	}
}
