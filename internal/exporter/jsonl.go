package exporter

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
)

// JSONLines implements the [Exporter] interface for JSON Lines format.
//
// Example:
//
//	enc := JSONLines{}
//	enc.Export(file, types.Parish{...})
type JSONLines struct{}

func (e JSONLines) Name() string   { return "JSON Lines" }
func (e JSONLines) Suffix() string { return "jsonl" }
func (e JSONLines) TagKey() string { return "jsonl" }

func (e JSONLines) Export(w io.Writer, data any) error {
	enc := json.NewEncoder(w)

	switch reflect.ValueOf(data).Kind() {
	case reflect.Slice, reflect.Array:
		// recursively export each item
		val := reflect.ValueOf(data)
		for i := 0; i < val.Len(); i++ {
			item := val.Index(i).Interface()
			if err := (&JSONLines{}).Export(w, item); err != nil {
				return err
			}
		}
	case reflect.Struct:
		if err := enc.Encode(data); err != nil {
			return fmt.Errorf("write data as JSON Lines: %w", err)
		}
	default:
		return fmt.Errorf("data must be a struct or slice/array of structs, got %T", data)
	}

	return nil
}
