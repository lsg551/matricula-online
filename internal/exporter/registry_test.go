package exporter

import (
	"reflect"
	"testing"
)

func TestRegistry_Suffixes(t *testing.T) {
	t.Parallel()

	r := Registry{
		"jsonl": JSONLines{},
		"csv":   CSVExporter{},
		"json":  JSONLines{},
	}

	got := r.Suffixes()
	want := []string{"csv", "json", "jsonl"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Suffixes() = %v, want %v", got, want)
	}
}

func TestRegistry_ExporterBySuffix(t *testing.T) {
	t.Parallel()

	r := Registry{"csv": CSVExporter{}}

	if _, ok := r.ExporterBySuffix("csv"); !ok {
		t.Errorf("expected an exporter for suffix %q", "csv")
	}
	if _, ok := r.ExporterBySuffix("xml"); ok {
		t.Errorf("unexpected exporter for suffix %q", "xml")
	}
}
