package matricula

// Description
// ===========
//
// This file re-exports the types from the (also exposed) [types] package under
// the [matricula] package, so that consumers of this package only need to
// import this one package and naming stays clean.
//
// The canonical definitions and their authoritative documentation live in the
// [types] package.

import (
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
)

// ChurchRegister is a single row scraped from a parish's table listing all
// its church registers. It contains all the metadata about the church
// register, except the actual images or links to the images. The url, if not
// empty, points the webviewer of Matricula Online where the church register
// can be accessed. From there on, the actual image (sources) can be scraped.
//
// Note that the church register may be a placeholder without an actual URL.
type ChurchRegister = types.ChurchRegister

// Coordinates can be extracted for most parishes from the embedded map
// on the parish page.
type Coordinates = types.Coordinates

// ImageSource is a single image of a church register.
type ImageSource = extract.ImageSource

// Parish represents the full information about a parish, including metadata,
// coordinates, church registers and possibly an external reference, if no
// registers are listed directly on the parish page but an external link is
// provided instead.
type Parish = types.Parish

// SearchYield contains metadata about the search results page.
// For example
// https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000,
// will show the results for everything, and includes metadata about how many
// results there are and how many pages of results.
type SearchYield = types.SearchYield

// SearchEntry represents a single search result entry, as shown in the list
// of results on the search results page.
type SearchEntry = types.SearchEntry
