package exporter

import (
	"bytes"
	"encoding/csv"
	"io"
	"reflect"
	"strings"
	"testing"
)

// nopWriteCloser wraps a buffer with a no-op Close.
type nopWriteCloser struct{ *bytes.Buffer }

func (nopWriteCloser) Close() error { return nil }

// plainExporter implements [Exporter] but not [TableExporter].
type plainExporter struct{ calls int }

func (e *plainExporter) Name() string   { return "plain" }
func (e *plainExporter) Suffix() string { return "txt" }
func (e *plainExporter) TagKey() string { return "" }
func (e *plainExporter) Export(w io.Writer, _ any) error {
	e.calls++
	_, err := io.WriteString(w, "row\n")
	return err
}

// TestSink_Export_tableWritesHeaderOnce checks that a [TableExporter] called
// through a sink writes its header only on the first export. Regression test:
// find exported one search result at a time, so the CSV exporter wrote the
// header row before every result.
func TestSink_Export_tableWritesHeaderOnce(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	s, err := NewSink(nopWriteCloser{&buf}, CSVExporter{})
	if err != nil {
		t.Fatalf("NewSink: %v", err)
	}
	for _, name := range []string{"first", "second"} {
		if err := s.Export(csvTags{Name: name}); err != nil {
			t.Fatalf("Export(%q): %v", name, err)
		}
	}

	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse csv output: %v", err)
	}
	want := [][]string{
		{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
		{"0", "false", "first", "", "0", "0", "0", "{0 0}", "", ""},
		{"0", "false", "second", "", "0", "0", "0", "{0 0}", "", ""},
	}
	if !reflect.DeepEqual(records, want) {
		t.Errorf("csv records = %v, want %v", records, want)
	}
}

// TestSink_Export_nonTableExporter checks that the standard [Exporter] path is
// still used for exporters that do not implement [TableExporter].
func TestSink_Export_nonTableExporter(t *testing.T) {
	t.Parallel()

	exp := &plainExporter{}
	var buf bytes.Buffer
	s, err := NewSink(nopWriteCloser{&buf}, exp)
	if err != nil {
		t.Fatalf("NewSink: %v", err)
	}
	for range 2 {
		if err := s.Export(struct{}{}); err != nil {
			t.Fatalf("Export: %v", err)
		}
	}

	if got, want := buf.String(), "row\nrow\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if exp.calls != 2 {
		t.Errorf("Export called %d times, want 2", exp.calls)
	}
}

// TestSink_Write_marksBegun checks that a raw write through the sink counts as
// output, so a later table export does not prepend the header.
func TestSink_Write_marksBegun(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	s, err := NewSink(nopWriteCloser{&buf}, CSVExporter{})
	if err != nil {
		t.Fatalf("NewSink: %v", err)
	}
	if _, err := s.Write([]byte("preamble\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := s.Export(csvTags{Name: "first"}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	got := buf.String()
	if !strings.HasPrefix(got, "preamble\n") {
		t.Errorf("output does not start with the raw write: %q", got)
	}
	if strings.Contains(got, "count,enabled") {
		t.Errorf("header written after a raw write: %q", got)
	}
}
