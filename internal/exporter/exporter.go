package exporter

import "io"

// TODO: maybe omit the idea of being only limited struct tags;
// then add exporters for "human readable output"

// Exporter is the interface that wraps methods for exporting data in various
// formats. It uses struct tags to control the output format.
type Exporter interface {
	Name() string   // human-readable name
	Suffix() string // file extension, e.g. "json" (without dot)
	TagKey() string // struct tag key, e.g. "json"
	// Export writes the provided data to the given writer in the exporter's format.
	// It expects data to be a struct with appropriate struct tags.
	Export(w io.Writer, data any) error
}
