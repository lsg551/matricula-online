package main

import (
	"bytes"
	"encoding/json"
	"reflect"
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
