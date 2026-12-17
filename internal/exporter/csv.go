package exporter

import (
	"encoding/csv"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

const csvStructTagName = "csv"

type CSVExporter struct{}

func (e CSVExporter) Name() string   { return "CSV" }
func (e CSVExporter) Suffix() string { return "csv" }
func (e CSVExporter) TagKey() string { return "csv" }

func (e CSVExporter) Export(w io.Writer, data any) error {
	return e.ExportTable(w, data, true)
}

// ExportTable implements [TableExporter]. When header is false the header row
// is omitted, so a [Sink] can export one value at a time and write the header
// only once. An empty slice still writes the header when requested, and writes
// nothing otherwise.
func (e CSVExporter) ExportTable(w io.Writer, data any, header bool) error {
	if w == nil {
		return fmt.Errorf("nil writer")
	}
	table, err := csvTable(data, header)
	if err != nil {
		return err
	}

	enc := csv.NewWriter(w)
	if err := enc.WriteAll(table); err != nil {
		return err
	}
	return enc.Error()
}

// csvTable converts data into the CSV rows to write, prefixed by the header row
// when header is true. An empty slice yields only the header row (derived from
// the element type), or no rows at all when header is false.
func csvTable(data any, header bool) ([][]string, error) {
	v := reflect.ValueOf(data)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, fmt.Errorf("nil pointer")
		}
		v = v.Elem()
	}

	switch v.Kind() {
	case reflect.Struct:
		record, err := structToMap(data, csvStructTagName)
		if err != nil {
			return nil, err
		}
		return dropHeader(toTable([]map[string]string{record}), header), nil

	case reflect.Slice, reflect.Array:
		if v.Len() == 0 {
			if !header {
				return nil, nil
			}
			record, err := zeroedHeaderRecord(v.Type().Elem())
			if err != nil {
				return nil, err
			}
			table := toTable([]map[string]string{record})
			if len(table) == 0 || len(table[0]) == 0 {
				return nil, nil
			}
			return table[:1], nil
		}
		rows := make([]map[string]string, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			rec, err := structToMap(v.Index(i).Interface(), csvStructTagName)
			if err != nil {
				return nil, err
			}
			rows = append(rows, rec)
		}
		return dropHeader(toTable(rows), header), nil

	default:
		return nil, fmt.Errorf("expected struct, *struct, slice or array, got %T ", data)
	}
}

// dropHeader removes the leading header row from table unless header is wanted.
func dropHeader(table [][]string, header bool) [][]string {
	if header || len(table) == 0 {
		return table
	}
	return table[1:]
}

// toTable converts row maps to a matrix / table where column names are used
// in the first "row".
func toTable(rows []map[string]string) [][]string {
	if len(rows) == 0 {
		return nil
	}

	keySet := make(map[string]struct{})
	for i := range rows {
		for key := range rows[i] {
			keySet[key] = struct{}{}
		}
	}

	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	table := make([][]string, len(rows)+1)
	table[0] = append([]string(nil), keys...)

	for r := range rows {
		row := make([]string, len(keys))
		for c, k := range keys {
			if val, ok := rows[r][k]; ok { // #nosec G602 - false-positive
				row[c] = val
			}
		}
		table[r+1] = row
	}

	return table
}

// zeroedHeaderRecord derives the CSV columns of a slice element type from a
// zeroed struct value.
func zeroedHeaderRecord(elem reflect.Type) (map[string]string, error) {
	var v reflect.Value
	switch elem.Kind() {
	case reflect.Struct:
		v = reflect.Zero(elem)
	case reflect.Pointer:
		if elem.Elem().Kind() != reflect.Struct {
			return nil, fmt.Errorf("expected struct or *struct, got *%v", elem.Elem())
		}
		v = reflect.New(elem.Elem())
	default:
		return nil, fmt.Errorf("expected struct or *struct element type, got %v", elem)
	}
	return structToMap(v.Interface(), csvStructTagName)
}

// structToMap attempts to "marshal" a struct (or *struct) into a
// map[string]string. Only exported fields containing a struct tag named tagKey
// are marshaled. The keys of the map correspond to the first values of the
// struct tags.
//
// An error is returned if:
//   - data is not a struct or pointer to a struct
//     -
//
// Example:
//
//	type Point struct {
//		X float `csv:"x_coord"`
//		Y float `csv:"y_coord"`
//	}
//	p := Point{0.0, 1.0}
//
//	structToMap(p, "csv")
//
// Other possible struct tag values are:
//   - "-" omits the field entirely
func structToMap(data any, tagKey string) (map[string]string, error) {
	v := reflect.ValueOf(data)

	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, fmt.Errorf("nil pointer")
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, fmt.Errorf("expected struct or *struct, got %T", data)
	}

	t := v.Type()
	out := make(map[string]string, t.NumField())

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		tag := sf.Tag.Get(tagKey)
		if tag == "" || tag == "-" {
			continue
		}
		// "name,…" parsing
		column, _, ok := strings.Cut(tag, ",")
		if !ok {
			// tag is not empty but only one value
			column = tag
		}
		// else {
		// NOTE: there are currently no supported params
		//	}
		out[column] = stringify(v.Field(i))
	}

	return out, nil
}

// stringify stringifies primitve values.
func stringify(v reflect.Value) string {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(v.Uint(), 10)
	case reflect.Float32:
		return strconv.FormatFloat(v.Float(), 'f', -1, 32)
	case reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'f', -1, 64)
	default:
		return fmt.Sprint(v.Interface())
	}
}
