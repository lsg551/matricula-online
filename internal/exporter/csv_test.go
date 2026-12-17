package exporter

import (
	"bytes"
	"encoding/csv"
	"io"
	"reflect"
	"testing"

	"github.com/lsg551/matricula-online/types"
)

// csvSub is a nested struct used to exercise the stringify fallback for
// non-primitive field kinds.
type csvSub struct {
	X float64
	Y float64
}

// csvTags exercises all struct-to-CSV mapping knobs (e.g., tagged fields, tag
// values of "-" (omit), fields without a tag, tag values with parameters,
// pointer fields (non-nil and nil) and nested structs).
type csvTags struct {
	Name    string `csv:"name"`
	Omit    string `csv:"-"`
	NoTag   string
	Count   int     `csv:"count"`
	Port    uint16  `csv:"port"`
	Enabled bool    `csv:"enabled"`
	Ratio   float32 `csv:"ratio"`
	Precise float64 `csv:"precise"`
	Fnord   string  `csv:"url,lower"`
	Sub     csvSub  `csv:"sub"`
	SubPtr  *csvSub `csv:"subptr"`
	NilPtr  *csvSub `csv:"nilptr"`
}

var csvTagsRow = csvTags{
	Name:    "foo",
	Omit:    "drop me",
	NoTag:   "not exported",
	Count:   42,
	Port:    65535,
	Enabled: true,
	Ratio:   1.5,
	Precise: 3.141592653589793,
	Fnord:   "url",
	Sub:     csvSub{0, 1},
	SubPtr:  &csvSub{0, 1},
	NilPtr:  nil,
}

// csvUnexported has a marker field named "unexported" after which marshaling
// must skip non-exported fields entirely.
type csvUnexported struct {
	Name       string `csv:"name"`
	unexported string `csv:"hidden"`
	Secret     string `csv:"secret"`
}

var csvUnexportedRow = csvUnexported{"foo", "should be skipped", "bar"}

var (
	csvInt      = 42
	nilCSVPT    *csvTags
	nonStructPT *int
)

// Test_csvTags covers the struct-to-CSV mapping of [structToMap].
func Test_structToMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		data    any
		tagKey  string
		want    map[string]string
		wantErr bool
	}{
		{
			name:   "maps tagged fields",
			data:   csvTagsRow,
			tagKey: "csv",
			want: map[string]string{
				"name":    "foo",
				"count":   "42",
				"port":    "65535",
				"enabled": "true",
				"ratio":   "1.5",
				"precise": "3.141592653589793",
				"url":     "url",
				"sub":     "{0 1}",
				"subptr":  "{0 1}",
				"nilptr":  "",
			},
			wantErr: false,
		},
		{
			name:   "pointer to struct",
			data:   &csvTagsRow,
			tagKey: "csv",
			want: map[string]string{
				"name":    "foo",
				"count":   "42",
				"port":    "65535",
				"enabled": "true",
				"ratio":   "1.5",
				"precise": "3.141592653589793",
				"url":     "url",
				"sub":     "{0 1}",
				"subptr":  "{0 1}",
				"nilptr":  "",
			},
			wantErr: false,
		},
		{
			name:    "skips unexported fields",
			data:    csvUnexportedRow,
			tagKey:  "csv",
			want:    map[string]string{"name": "foo", "secret": "bar"},
			wantErr: false,
		},
		{
			name:    "unknown tag key",
			data:    csvTagsRow,
			tagKey:  "json",
			want:    map[string]string{},
			wantErr: false,
		},
		{
			name:    "non-struct value",
			data:    42,
			tagKey:  "csv",
			want:    map[string]string{},
			wantErr: true,
		},
		{
			name:    "nil pointer",
			data:    nilCSVPT,
			tagKey:  "csv",
			want:    map[string]string{},
			wantErr: true,
		},
		{
			name:    "pointer to non-struct",
			data:    &csvInt,
			tagKey:  "csv",
			want:    map[string]string{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := structToMap(tt.data, tt.tagKey)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("structToMap() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("structToMap() succeeded unexpectedly")
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("structToMap() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Test_stringify covers the primitive-to-string conversion of [stringify].
func Test_stringify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data any
		want string
	}{
		{name: "string", data: "foo", want: "foo"},
		{name: "bool true", data: true, want: "true"},
		{name: "bool false", data: false, want: "false"},
		{name: "int", data: 42, want: "42"},
		{name: "negative int", data: -7, want: "-7"},
		{name: "uint", data: uint16(65535), want: "65535"},
		{name: "float32", data: 1.5, want: "1.5"},
		{name: "float64", data: 3.25, want: "3.25"},
		{name: "non-nil pointer", data: &csvInt, want: "42"},
		{name: "struct fallback", data: csvSub{0, 1}, want: "{0 1}"},
		{name: "pointer to struct fallback", data: &csvSub{0, 1}, want: "{0 1}"},
	}

	for _, tt := range tests {
		got := stringify(reflect.ValueOf(tt.data))
		if got != tt.want {
			t.Errorf("stringify(%v) = %q, want %q", tt.data, got, tt.want)
		}
	}

	// A nil pointer dereferences to the empty string.
	if got := stringify(reflect.ValueOf(nonStructPT)); got != "" {
		t.Errorf("stringify(nil pointer) = %q, want empty string", got)
	}
}

// Test_toTable covers the row-map-to-matrix conversion of [toTable].
func Test_toTable(t *testing.T) {
	t.Parallel()

	// Empty input yields no table at all.
	if table := toTable([]map[string]string{}); table != nil {
		t.Errorf("toTable([]) = %+v, want nil", table)
	}

	// Single row: column names are sorted into the header row.
	table := toTable([]map[string]string{
		{"b": "2", "a": "1"},
	})
	want := [][]string{{"a", "b"}, {"1", "2"}}
	if !reflect.DeepEqual(table, want) {
		t.Errorf("single-row toTable() = %+v, want %+v", table, want)
	}

	// Multiple rows with disjoint keys produce the sorted union of columns;
	// missing values turn into empty cells.
	table = toTable([]map[string]string{
		{"a": "1", "b": "2"},
		{"b": "3", "c": "4"},
	})
	want = [][]string{{"a", "b", "c"}, {"1", "2", ""}, {"", "3", "4"}}
	if !reflect.DeepEqual(table, want) {
		t.Errorf("multi-row toTable() = %+v, want %+v", table, want)
	}
}

// exportRecords is a helper that runs [CSVExporter.Export] on data and decodes
// the produced CSV records back via [csv.Reader.ReadAll].
func exportRecords(t *testing.T, data any) (records [][]string, err error) {
	t.Helper()

	var buf bytes.Buffer
	w := io.Writer(&buf)

	if err := (&CSVExporter{}).Export(w, data); err != nil {
		return nil, err
	}

	r := csv.NewReader(bytes.NewReader(buf.Bytes()))
	records, err = r.ReadAll()
	return records, err
}

// TestCSVExporter_Export tests [CSVExporter.Export] end-to-end.
func TestCSVExporter_Export(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data any
		want [][]string
	}{
		{
			name: "single struct",
			data: csvTagsRow,
			want: [][]string{
				{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
			},
		},
		{
			name: "pointer to struct",
			data: &csvTagsRow,
			want: [][]string{
				{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
			},
		},
		{
			name: "slice of structs",
			data: []csvTags{csvTagsRow, csvTagsRow},
			want: [][]string{
				{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
			},
		},
		{
			name: "slice of pointers",
			data: []*csvTags{&csvTagsRow, &csvTagsRow},
			want: [][]string{
				{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
				{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"},
			},
		},
		{
			name: "empty slice writes header only",
			data: []csvTags{},
			want: [][]string{
				{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"},
			},
		},
		{
			name: "real SearchEntry type",
			data: []types.SearchEntry{
				{Name: "foo,bar", URL: "https://example.org", Location: "Foo; Bar", Index: 1},
			},
			want: [][]string{
				{"location", "name", "search_index", "url"},
				{"Foo; Bar", "foo,bar", "1", "https://example.org"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := exportRecords(t, tt.data)
			if err != nil {
				t.Fatalf("export failed: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("exported records = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCSVExporter_ExportTable covers [CSVExporter.ExportTable]: the header is
// omitted when header is false, while the rows are identical to Export.
func TestCSVExporter_ExportTable(t *testing.T) {
	t.Parallel()

	row := []string{"42", "true", "foo", "", "65535", "3.141592653589793", "1.5", "{0 1}", "{0 1}", "url"}

	tests := []struct {
		name   string
		data   any
		header bool
		want   [][]string
	}{
		{
			name:   "struct without header writes row only",
			data:   csvTagsRow,
			header: false,
			want:   [][]string{row},
		},
		{
			name:   "struct with header writes header and row",
			data:   csvTagsRow,
			header: true,
			want:   [][]string{{"count", "enabled", "name", "nilptr", "port", "precise", "ratio", "sub", "subptr", "url"}, row},
		},
		{
			name:   "slice without header writes rows only",
			data:   []csvTags{csvTagsRow, csvTagsRow},
			header: false,
			want:   [][]string{row, row},
		},
		{
			name:   "empty slice without header writes nothing",
			data:   []csvTags{},
			header: false,
			want:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			if err := (CSVExporter{}).ExportTable(&buf, tt.data, tt.header); err != nil {
				t.Fatalf("ExportTable failed: %v", err)
			}
			got, err := csv.NewReader(&buf).ReadAll()
			if err != nil {
				t.Fatalf("parse exported csv: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("exported records = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCSVExporter_Export_errors covers the error paths of [CSVExporter.Export].
func TestCSVExporter_Export_errors(t *testing.T) {
	t.Parallel()

	// nil writer
	var buf bytes.Buffer
	if err := (&CSVExporter{}).Export(nil, csvTagsRow); err == nil {
		t.Fatal("Export(nil writer) succeeded unexpectedly")
	}

	// unsupported top-level kind
	if err := (&CSVExporter{}).Export(&buf, 42); err == nil {
		t.Fatal("Export(int) succeeded unexpectedly")
	}

	// nil pointer
	var p *csvTags
	if err := (&CSVExporter{}).Export(&buf, p); err == nil {
		t.Fatal("Export(nil pointer) succeeded unexpectedly")
	}

	// empty slice of non-structs: no header can be derived
	if err := (&CSVExporter{}).Export(&buf, []int{}); err == nil {
		t.Fatal("Export([]int{}) succeeded unexpectedly")
	}
}

// TestCSVExporter_Metadata tests the metadata methods of [CSVExporter].
func TestCSVExporter_Metadata(t *testing.T) {
	t.Parallel()

	enc := CSVExporter{}
	if got := enc.Name(); got != "CSV" {
		t.Errorf("Name() = %q, want %q", got, "CSV")
	}
	if got := enc.Suffix(); got != "csv" {
		t.Errorf("Suffix() = %q, want %q", got, "csv")
	}
	if got := enc.TagKey(); got != "csv" {
		t.Errorf("TagKey() = %q, want %q", got, "csv")
	}
}
