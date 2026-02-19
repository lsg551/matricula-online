// Package types declares common and shared types. This mostly includes
// typed representations of data that is scraped from Matricula Online.
package types

// ChurchRegister represents a single church register as listed
// on a parish page.
type ChurchRegister struct {
	URL        string `json:"url"`
	Notes      string `json:"notes"`
	ArchivalID string `json:"archival_id"`
	Type       string `json:"type"`
	Date       string `json:"date"`
}

// Coordinates can be extracted for (most?) parishes from the embedded map
// on the parish page.
type Coordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// ParishMetadata holds basic information about a parish, as extracted
// from the parish page.
type ParishMetadata struct {
	Name        string `json:"name"`        // display name of the parish
	Description string `json:"description"` // free-text description of the parish (may be empty)
	Diocese     string `json:"diocese"`     // diocese or broader region the parish belongs to
	Country     string `json:"country"`     // country the parish is located in
	URL         string `json:"url"`         // url to the parish's page on Matricula Online
	// Some parishes hosted on Matricula Online only serve as placeholders,
	// usually with a link to an external website where the actual church
	// registers are hosted. IsReferenceOnly is true for such parishes.
	IsReferenceOnly bool `json:"reference_only"`
}

// Parish represents the full information about a parish, including metadata,
// coordinates, church registers and possibly an external reference, if no
// registers are listed directly on the parish page but an external link is
// provided instead.
type Parish struct {
	Metadata        ParishMetadata   `json:"parish"`
	Coordinates     Coordinates      `json:"coordinates"`
	ChurchRegisters []ChurchRegister `json:"church_registers"`

	// If [ParishMetadata.IsReferenceOnly] is true, this field may contain the
	// URL to the external website where the actual church registers are hosted.
	ExternalReference string `json:"external_reference"`
}

// SearchOptions defines options for searching parishes via the search page.
// This basically mimics the search form on the website.
type SearchOptions struct {
	Place      string // free text search for place names
	Diocese    int    // dropdown selection of diocese ID
	DateFilter bool   // must be true to enable date range filtering
	DateRange  [2]int // (from, to) based filtering for years
}

func WithPlace(place string) SearchOptions  { return SearchOptions{Place: place} }
func WithDiocese(diocese int) SearchOptions { return SearchOptions{Diocese: diocese} }
func WithDateFilter(dateRange [2]int) SearchOptions {
	return SearchOptions{DateFilter: true, DateRange: dateRange}
}

// SearchYield contains metadata about the search results page.
// For example https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000,
// will show the results for everything, and includes metadata about how many
// results there are and how many pages of results.
type SearchYield struct {
	Results int // how many results in total the search yielded
	Pages   int // how many pages of results there are
}

// SearchResult represents a single search result entry, as shown in the list
// of results on the search results page.
type SearchResult struct {
	Name     string // name of the parish
	URL      string // URL to the parish page
	Location string // combination of parish and diocese or broader region
	Index    int    // index number of the parish in the search results
}
