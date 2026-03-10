package exporter

type Registry map[string]Exporter

func (r Registry) Suffixes() []string {
	suffixes := make([]string, 0, len(r))
	for suffix := range r {
		suffixes = append(suffixes, suffix)
	}
	return suffixes
}

func (r Registry) ExporterBySuffix(s string) (Exporter, bool) {
	e, ok := r[s]
	return e, ok
}
