// Package exporter provides custom Go struct tag exporters to automatically
// export data of matricula-online into various formats
//
// For example, [CSVExporter] allows to annotate structs, which can then
// conveniently be exported to CSV via a single function invocation.
//
// Annotating the same struct in various formats allows end users to pick from
// multiple export formats.
package exporter
