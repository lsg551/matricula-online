package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/lsg551/matricula-online/internal/replay"
)

// Test_get runs the full `get` pipeline against the replay server: only one of
// the register's images is recorded, so this also checks that the other
// (failing) downloads do not abort the run.
//
//nolint:paralleltest // run() uses process-wide CLI writers
func Test_get(t *testing.T) {
	srv := replay.New(t)
	out := t.TempDir()

	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "get", "-o", out, registerURL}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Fatalf("run() exit = %d, want 0\nstderr:\n%s", exit, stderr.String())
	}

	// --output-dir is a root prefix: the register hierarchy is kept below it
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
}
