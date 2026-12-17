package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/replay"
)

// Test_get runs the full `get` pipeline against the replay server. Only one of
// the register's images is recorded, so this also checks that a partial
// download keeps the images that succeeded, reports the failure and exits
// non-zero.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()

	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "get", "-o", out, registerURL}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an incomplete-download error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero (partial download)", exit)
	}
	if !strings.Contains(err.Error(), "download incomplete") {
		t.Errorf("run() error = %v, want it to mention the incomplete download", err)
	}

	// the summary reports the failures that happened
	if got := stdout.String(); !strings.Contains(got, "Images failed:") || !strings.Contains(got, "Images succeeded: 1") {
		t.Errorf("summary does not report successes/failures:\n%s", got)
	}
	// no register failed to be read, so that note must be absent
	if got := stdout.String(); strings.Contains(got, "failed to fetch sources") {
		t.Errorf("summary wrongly reports unreadable registers:\n%s", got)
	}

	// --output is a root prefix: the register hierarchy is kept below it
	want := replay.Body(t, imageURL)
	path := filepath.Join(out, "oesterreich", "wien", "hoebersdorf", "01-01", filepath.Base(imageURL))
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read downloaded image %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("downloaded image does not match the recorded image")
	}

	// it must not be written flat into the output dir
	if _, err := os.Stat(filepath.Join(out, filepath.Base(imageURL))); !os.IsNotExist(err) {
		t.Errorf("image was written flat into the output dir; want it under the register hierarchy")
	}

	// stderr is not a terminal in tests: progress is silent, and in particular
	// must not leak carriage returns or raw colour markup (the old bug)
	assertNoProgressNoise(t, stderr.String())
}

// assertNoProgressNoise checks that nothing meant for a terminal ended up in a
// piped/logged stream.
func assertNoProgressNoise(t *testing.T, s string) {
	t.Helper()
	if strings.ContainsRune(s, '\r') {
		t.Errorf("stderr contains carriage returns: %q", s)
	}
	for _, markup := range []string{"[cyan]", "[reset]", "[green]"} {
		if strings.Contains(s, markup) {
			t.Errorf("stderr contains raw colour markup %q: %q", markup, s)
		}
	}
}

// Test_get_progressFlag checks the --progress / --no-progress handling on a
// non-terminal stream: forced progress is line-oriented, --no-progress is
// silent.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_progressFlag(t *testing.T) {
	tests := []struct {
		name     string
		flag     string
		wantSeen bool // progress lines expected in stderr
	}{
		{name: "forced", flag: "--progress", wantSeen: true},
		{name: "disabled", flag: "--no-progress", wantSeen: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := replay.New(t)
			ctx := withReplayScraper(t.Context(), srv)

			var stdin, stdout, stderr bytes.Buffer
			args := []string{"matricula", "get", "-o", t.TempDir(), tt.flag, registerURL}
			_, err := run(ctx, args, &stdin, &stdout, &stderr)
			// the download is partial (only one image is recorded), but flag
			// parsing itself must not fail
			if err != nil && strings.Contains(err.Error(), "cannot set both") {
				t.Fatalf("%s: flag parsing failed: %v", tt.flag, err)
			}

			assertNoProgressNoise(t, stderr.String())

			seen := strings.Contains(stderr.String(), "processed")
			if seen != tt.wantSeen {
				t.Errorf("%s: progress lines seen = %v, want %v\nstderr:\n%s", tt.flag, seen, tt.wantSeen, stderr.String())
			}
			// Failed images are still processed: the progress must reach its
			// total instead of stalling at the successful downloads.
			if tt.wantSeen && !strings.Contains(stderr.String(), "62/62 processed") {
				t.Errorf("progress does not count failed images as processed:\n%s", stderr.String())
			}
		})
	}
}

// Test_get_noStats checks that --no-stats suppresses the numbers but still
// reports completion and where the files were saved.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_noStats(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	args := []string{"matricula", "get", "-o", out, "--no-stats", registerURL}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	got := stdout.String()
	for _, want := range []string{"Download of 1 church register completed", "Images have been saved to"} {
		if !strings.Contains(got, want) {
			t.Errorf("output does not contain %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Images requested:", "Images succeeded:", "Elapsed time:"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("output contains stat %q despite --no-stats:\n%s", unwanted, got)
		}
	}
}

// Test_get_defersFailures checks that per-image failures are reported after the
// progress line has closed. While progress is live, log lines would be
// overwritten by its redraw.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_defersFailures(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	// --progress forces line mode, so progress and failures share stderr
	args := []string{"matricula", "get", "-o", t.TempDir(), "--progress", registerURL}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	got := stderr.String()
	lastProgress := strings.LastIndex(got, "processed")
	firstFailure := strings.Index(got, "download image")
	if lastProgress < 0 {
		t.Fatalf("no progress output found:\n%s", got)
	}
	if firstFailure < 0 {
		t.Fatalf("no failure output found:\n%s", got)
	}
	if firstFailure < lastProgress {
		t.Errorf("failures were printed while progress was live:\n%s", got)
	}
}

// Test_get_cancelledWording checks that an interrupted run says so in the
// summary header (not as a separate line), still prints the partial stats, and
// exits with the shell convention code for an interrupted process.
// main keeps printing its generic cancellation message.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_cancelledWording(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	runCtx, cancel := context.WithCancel(ctx)
	cancel() // cancel before the run starts

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(runCtx, []string{"matricula", "get", "-o", t.TempDir(), registerURL}, &stdin, &stdout, &stderr)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run() error = %v, want context.Canceled", err)
	}
	if exit != exitCodeInterrupted {
		t.Errorf("run() exit = %d, want %d", exit, exitCodeInterrupted)
	}

	got := stdout.String()
	if !strings.Contains(got, "church register cancelled") {
		t.Errorf("summary does not say 'cancelled':\n%s", got)
	}
	if strings.Contains(got, "completed") {
		t.Errorf("cancelled run claims completion:\n%s", got)
	}
	if !strings.Contains(got, "Images requested:") {
		t.Errorf("partial stats missing:\n%s", got)
	}
}

// Test_get_unreadableRegister covers a church register whose image sources
// cannot be fetched at all: the summary must say so and the run must fail.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_unreadableRegister(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()
	ctx := withReplayScraper(t.Context(), srv)

	// valid register URL, but no cassette exists for it (404)
	unreadable := "https://data.matricula-online.eu/sl/slovenia/maribor/nonexistent/01/"

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "get", "-o", out, unreadable}, &stdin, &stdout, &stderr)
	if err == nil {
		t.Fatal("run() succeeded unexpectedly, want an incomplete-download error")
	}
	if exit == 0 {
		t.Errorf("run() exit = %d, want non-zero", exit)
	}
	if want := "1 church register could not be read"; !strings.Contains(err.Error(), want) {
		t.Errorf("run() error = %v, want it to contain %q", err, want)
	}

	if got := stdout.String(); !strings.Contains(got, "(1 failed to fetch sources)") {
		t.Errorf("summary does not report the unreadable register:\n%s", got)
	}

	// the failure is also reported to the user as it happens
	if got := stderr.String(); !strings.Contains(got, "fetch source urls") {
		t.Errorf("stderr does not report the source-fetch failure:\n%s", got)
	}

	// nothing was written
	files, err := os.ReadDir(out)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(files) != 0 {
		t.Errorf("expected no files, got %d entries", len(files))
	}
}

// Test_incompleteError covers the exit-status decision, including the
// all-succeeded case that the replay-based tests cannot reach.
func Test_incompleteError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		registers uint64
		images    uint64
		wantSub   string // empty means no error
	}{
		{name: "all succeeded", wantSub: ""},
		{name: "one image failed", images: 1, wantSub: "1 image failed"},
		{name: "many images failed", images: 3, wantSub: "3 images failed"},
		{name: "one register unreadable", registers: 1, wantSub: "1 church register could not be read"},
		{
			name:      "both",
			registers: 2,
			images:    5,
			wantSub:   "2 church registers could not be read, 5 images failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stats := &imageDownloadStats{}
			stats.registersFailed.Store(tt.registers)
			stats.failed.Store(tt.images)

			err := incompleteError(stats)
			if tt.wantSub == "" {
				if err != nil {
					t.Fatalf("incompleteError() = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("incompleteError() = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("incompleteError() = %v, want it to contain %q", err, tt.wantSub)
			}
		})
	}
}

// Test_handleImageResult_emptyBody checks that an empty image is a failure and
// does not count as a success.
func Test_handleImageResult_emptyBody(t *testing.T) {
	t.Parallel()

	register, err := matricula.NewURL(registerURL)
	if err != nil {
		t.Fatalf("parse register url: %v", err)
	}

	img := matricula.Image{
		Name: "image.jpg",
		URL:  "https://example.com/images/image.jpg",
		Body: io.NopCloser(strings.NewReader("")),
	}
	stats := &imageDownloadStats{}

	if err := handleImageResult(register, img, t.TempDir(), stats, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("handleImageResult accepted an empty body")
	}
	if got := stats.succeeded.Load(); got != 0 {
		t.Errorf("succeeded = %d, want 0", got)
	}
	if got := stats.failed.Load(); got != 1 {
		t.Errorf("failed = %d, want 1", got)
	}
}

// Test_get_duplicateURLs checks that passing the same church register twice
// (with different query parameters) downloads it once and warns about it.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get_duplicateURLs(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	const bare = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/"

	var stdin, stdout, stderr bytes.Buffer
	args := []string{"matricula", "get", "-o", t.TempDir(), registerURL, bare}
	_, _ = run(ctx, args, &stdin, &stdout, &stderr)

	if got := stderr.String(); !strings.Contains(got, "ignoring 1 duplicate url") {
		t.Errorf("stderr does not warn about the duplicate url:\n%s", got)
	}
	if got := stdout.String(); !strings.Contains(got, "Download of 1 church register") {
		t.Errorf("summary does not use the deduplicated count:\n%s", got)
	}
}
