package matricula

type searchOptions struct {
	Place      string // free text search for place names
	Diocese    int    // dropdown selection of diocese ID
	DateFilter bool   // must be true to enable date range filtering
	DateRange  [2]int // (from, to) based filtering for years
}

// SearchOption sets options for Matricula's search functionality. It mirrors
// the options available via the UI.
type SearchOption func(*searchOptions)

// WithPlace sets the free-text search for place names.
//
// Use this with caution, as Matricula's free-text search implementation tends
// to be broad and including many false-positives.
func WithPlace(p string) SearchOption {
	return func(o *searchOptions) {
		o.Place = p
	}
}

// WithDiocese limits search results to a specified diocese.
//
// Matricula Online expects an integer – a enum key that maps to the diocese name.
// To get this mapping, either inspect the "Diocese" field in the HTML of the
// [Search for Places] website; or use `matricula find --diocese-ids` in the
// terminal to see available options (which does exactly the former).
//
// [Search for Places]: https://data.matricula-online.eu/en/suchen/
func WithDiocese(d int) SearchOption {
	return func(o *searchOptions) {
		o.Diocese = d
	}
}

// WithDateFilter limits search results to a specific period of time
// (YYYY, YYYY). Both start and end should be 4-digit integers. A zero bound
// means unbounded and falls back to the default range shown by Matricula Online
// (1500 for start, 2000 for end).
func WithDateFilter(start, end int) SearchOption {
	return func(o *searchOptions) {
		o.DateFilter = true
		o.DateRange = [2]int{start, end}
	}
}
