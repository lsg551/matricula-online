// Package types declares common and shared types. This mostly includes typed
// representations of data that is scraped from Matricula Online.
//
// Users generally do NOT need to import this package. Most types are aliased
// and re-rexported via the root-level package [matricula] for a cleaner API.
package types

// ChurchRegister is described in [matricula.ChurchRegister].
type ChurchRegister struct {
	// whether the church register is a placeholder without an actual URL
	IsPlaceholder bool `json:"is_placeholder"`
	// URL to the church register webviewer on Matricula Online.
	// Nil if the church register is only a placeholder (e.g., because
	// it's missing or not yet released for the public).
	URL        *string `json:"url"`
	Notes      string  `json:"notes"`       // arbitrary notes about the church register
	ArchivalID string  `json:"archival_id"` // arbitrary, mostly internal ID
	// Type of the church register, e.g. marriages. May be empty or contain
	// a label indicating this.
	Type string `json:"type"`
	// Date range covered by the church register, e.g. "1782 - 1796". May be
	// empty or contain a dash "-" to indicate being unknown.
	Date string `json:"date"`
}

// Coordinates is described in [matricula.Coordinates].
type Coordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// ParishMetadata is the core identity data of a parish, extracted from the
// breadcrumbs and description of its page.
type ParishMetadata struct {
	Name string `json:"name"` // display name of the parish
	// Description contains the parish description as raw HTML. It is returned
	// as-is and may be empty.
	Description string `json:"description"`
	Diocese     string `json:"diocese"` // diocese or broader region the parish belongs to
	Country     string `json:"country"` // country the parish is located in
}

// Parish is described in [matricula.Parish].
type Parish struct {
	URL string `json:"url"` // url to the parish's page on Matricula Online

	ParishMetadata

	// If this parish does not list church registers directly but points to an
	// external website instead, this field contains the URL to that external
	// website. It is nil for regular parishes that list their registers
	// directly.
	ExternalReference *string          `json:"external_reference"`
	Coordinates       *Coordinates     `json:"coordinates"`      // nil iff no coordinates are provided
	ChurchRegisters   []ChurchRegister `json:"church_registers"` // zero-value iff reference-only
}

// SearchYield is described in [matricula.SearchYield].
type SearchYield struct {
	Results int `json:"results"` // how many results in total the search yielded
	Pages   int `json:"pages"`   // how many pages of results there are
}

// SearchEntry is described in [matricula.SearchEntry].
type SearchEntry struct {
	// Name is the display name of the parish.
	Name string `json:"name" csv:"name"`
	// URL to the parish's page.
	URL string `json:"url" csv:"url"`
	// Location is a combination of parish and diocese (or region).
	Location string `json:"location" csv:"location"`
	// Index is the index of the search result.
	Index int `json:"search_index" csv:"search_index"`
}
