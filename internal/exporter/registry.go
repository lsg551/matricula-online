package exporter

import "sort"

type Registry map[string]Exporter

// Suffixes returns the registered format suffixes, sorted for stable output.
func (r Registry) Suffixes() []string {
	suffixes := make([]string, 0, len(r))
	for suffix := range r {
		suffixes = append(suffixes, suffix)
	}
	sort.Strings(suffixes)
	return suffixes
}

func (r Registry) ExporterBySuffix(s string) (Exporter, bool) {
	e, ok := r[s]
	return e, ok
}
