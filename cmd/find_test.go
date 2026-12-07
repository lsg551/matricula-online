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
func Test_find(t *testing.T) {
	srv := replay.New(t)
	ctx := withReplayScraper(t.Context(), srv)

	var stdin, stdout, stderr bytes.Buffer
	exit, err := run(ctx, []string{"matricula", "find"}, &stdin, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run() error: %v\nstderr:\n%s", err, stderr.String())
	}
	if exit != 0 {
		t.Fatalf("run() exit = %d, want 0\nstderr:\n%s", exit, stderr.String())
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
