package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

// Test_find runs `find` against the replay server. Only pages 1 and 2 are
// recorded, so the walk terminates with an error on page 3; the output of the
// recorded pages must still match extract.SearchResults(), but the run must
// report the failed search and exit non-zero.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a terminating search error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero\nstderr:\n%s", exit, stderr.String())
	}
	if !strings.Contains(err.Error(), "search failed") {
		t.Errorf("run() error = %v, want it to mention the failed search", err)
	}

	var got []matricula.SearchEntry
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var e matricula.SearchEntry
		if err := dec.Decode(&e); err != nil {
			t.Fatalf("decode output: %v\nstdout:\n%s", err, stdout.String())
		}
		got = append(got, e)
	}

	res1, errs1 := extract.SearchResults(fixtureDoc(t, searchURL).Selection)
	res2, errs2 := extract.SearchResults(fixtureDoc(t, searchURL2).Selection)
	if len(errs1)+len(errs2) > 0 {
		t.Fatalf("unexpected extraction errors: %v, %v", errs1, errs2)
	}
	want := make([]matricula.SearchEntry, 0, len(res1)+len(res2))
	for _, e := range append(res1, res2...) {
		want = append(want, *e)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("find output does not match extract.SearchResults() (got %d, want %d)", len(got), len(want))
	}
}

// Test_find_searchError checks that a search page failure is reported and makes
// the command exit non-zero.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_searchError(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--place", "zzz-unrecorded"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a search failure")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	if !strings.Contains(err.Error(), "search failed") {
		t.Errorf("run() error = %v, want it to mention the failed search", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty, got:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "error:") {
		t.Errorf("stderr should report the error:\n%s", stderr.String())
	}
}

// Test_find_noResults checks that a search yielding no results is not an
// error: it exits 0 and only prints the info message.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_noResults(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--place", "abcdefg"}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Errorf("run() exit = %d, want 0", exit)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty, got:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "no search results found") {
		t.Errorf("stderr should say no results were found:\n%s", stderr.String())
	}
}

// Test_find_invalidYear checks that both year filters reject out-of-range
// values, naming the flag that was actually passed, before any request is made.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_invalidYear(t *testing.T) {
	tests := []struct {
		flag string
		name string
	}{
		{flag: "--year-start", name: "year-start"},
		{flag: "--year-end", name: "year-end"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			exit, err := run(ctx, []string{"matricula", "find", tt.flag, "0"}, &stdin, &stdout, &stderr)
			if err == nil {
				t.Fatal("run() succeeded unexpectedly, want a validation error")
			}
			if exit == 0 {
				t.Errorf("run() exit = %d, want non-zero", exit)
			}
			if got := err.Error(); !strings.Contains(got, tt.name) || !strings.Contains(got, "1000 and 2999") {
				t.Errorf("run() error = %v, want it to name %s and the valid range", err, tt.name)
			}
			if reqs := srv.Requests(); len(reqs) != 0 {
				t.Errorf("expected no requests, got %v", reqs)
			}
		})
	}
}
