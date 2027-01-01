package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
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

// Test_find_csv checks that CSV output contains exactly one header row followed
// by one row per search result. Regression test: find exported one result at a
// time, so the CSV exporter wrote the header before every row.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_csv(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	_, err := run(ctx, []string{"matricula", "find", "-f", "csv"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a terminating search error")
	}

	records, err := csv.NewReader(&stdout).ReadAll()
	if err != nil {
		t.Fatalf("parse csv output: %v\nstdout:\n%s", err, stdout.String())
	}

	res1, errs1 := extract.SearchResults(fixtureDoc(t, searchURL).Selection)
	res2, errs2 := extract.SearchResults(fixtureDoc(t, searchURL2).Selection)
	if len(errs1)+len(errs2) > 0 {
		t.Fatalf("unexpected extraction errors: %v, %v", errs1, errs2)
	}
	want := [][]string{{"location", "name", "search_index", "url"}}
	for _, e := range append(res1, res2...) {
		want = append(want, []string{e.Location, e.Name, strconv.Itoa(e.Index), e.URL})
	}

	if !reflect.DeepEqual(records, want) {
		headers := 0
		for _, r := range records {
			if reflect.DeepEqual(r, want[0]) {
				headers++
			}
		}
		t.Errorf("csv output: %d records (%d header rows), want %d records (1 header + %d rows)",
			len(records), headers, len(want), len(want)-1)
	}
}

// Test_find_formatOverrideWarning checks that overriding the format inferred
// from --output is reported as a user-facing warning without verbose logging.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_formatOverrideWarning(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	out := filepath.Join(t.TempDir(), "results.csv")
	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--place", "abcdefg", "-f", "jsonl", "-o", out}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Errorf("run() exit = %d, want 0", exit)
	}
	got := stderr.String()
	for _, want := range []string{"warning:", "overrides the format inferred from --output", "jsonl"} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr does not contain %q:\n%s", want, got)
		}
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

// Test_find_unreadablePage checks that an uninterpretable search page is
// reported and exits non-zero, while the results it still contained are written.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_unreadablePage(t *testing.T) {
	const page = `<html><body><div class="results"><a href="/en/deutschland/muenster/alpen-st-ulrich/">
		<strong>1</strong>
		<span class="text-primary">Alpen</span>
		<span class="text-muted">Deutschland • Münster</span>
	</a></div></body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)

	factory := scraperFactory(func(opts ...matricula.ScraperOption) *matricula.Scraper {
		opts = append(opts,
			matricula.WithBaseURL(srv.URL),
			matricula.WithHTTPClient(srv.Client()),
		)
		return matricula.NewScraper(opts...)
	})
	ctx := context.WithValue(t.Context(), scraperFactoryKey{}, factory)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a failed search")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	if !strings.Contains(err.Error(), "search failed: 1 error") {
		t.Errorf("run() error = %v, want it to report the failed search", err)
	}
	if !strings.Contains(stderr.String(), "error:") {
		t.Errorf("stderr should report the error:\n%s", stderr.String())
	}

	var got matricula.SearchEntry
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("decode output: %v\nstdout:\n%s", err, stdout.String())
	}
	if got.Name != "Alpen" {
		t.Errorf("output result = %+v, want the parsed result to still be written", got)
	}
}

// Test_find_invertedYearRange checks that a start year after the end year is
// rejected with a usage error before any request is made.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_invertedYearRange(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--year-start", "1800", "--year-end", "1700"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a validation error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	if !errors.As(err, new(usageError)) {
		t.Errorf("run() error = %T (%v), want a usageError", err, err)
	}
	if got := err.Error(); !strings.Contains(got, "--year-start") || !strings.Contains(got, "--year-end") {
		t.Errorf("run() error = %v, want it to name both year flags", err)
	}
	if reqs := srv.Requests(); len(reqs) != 0 {
		t.Errorf("expected no requests, got %v", reqs)
	}
}

// Test_find_unknownFormat checks that a --format value find does not provide
// is rejected with an error that names the valid formats, before any request
// is made.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_find_unknownFormat(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find", "--format", "xml"}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want a validation error")
	}
	if exit != 1 {
		t.Errorf("run() exit = %d, want 1", exit)
	}
	if want := `invalid export format: "xml" (valid formats: csv, jsonl)`; !strings.Contains(err.Error(), want) {
		t.Errorf("run() error = %v, want it to contain %q", err, want)
	}
	if reqs := srv.Requests(); len(reqs) != 0 {
		t.Errorf("expected no requests, got %v", reqs)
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
