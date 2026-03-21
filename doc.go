// Package matricula is a library for scraping [data.matricula-online.eu].
//
// This includes 3-4 crucial methods:
//  1. Exploring and searching all (or with search criteria) parishes on
//     Matricula Online via [Scraper.SearchResults]. This scrapes the HTML
//     of the ["Search for Places"] webpage when populated with a search
//     query.
//  2. Scraping metadata about a parish and its church registers via
//     [Scraper.Parish]. This effectively gives a list of the church registers
//     a parish has listed on its webpage.
//  3. Downloading actual images of a church register via
//     [Scraper.ChurchRegisterImages] (and scraping the image urls in a church
//     register via [Scraper.ChurchRegisterSources]).
//
// All these can be combined, primarily by linking URLs, to achieve greater
// tasks. For example, first searching for parishes in a user-specified diocese
// (1), then scraping the metadata (including lists of church registers) of
// those parishes (2), to finally download the images (3).
//
// Package [types] declares central data structures and models for Matricula
// Online. Package [extract] includes low-level HTML extraction functions
// for Matricula Online.
//
// # Example
//
// All highlighted scraping functionalities are methods of [Scraper]. Create
// a new one via [NewScraper]:
//
//	scraper := matricula.NewScraper()
//
// User-provided URLs must be wrapped by [URL] for validation. Create a new
// one via [NewURL]:
//
//	url, err := matricula.NewURL("https://data.matricula-online.eu/en/slovenia/maribor/krizevci-pri-ljutomeru/")
//
// Then, for example, scrape the parish metadata:
//
//	parish, err := scraper.Parish(context.Background(), url)
//
// [data.matricula-online.eu]: https://data.matricula-online.eu/en/
// ["Search for Places"]: https://data.matricula-online.eu/en/suchen/
package matricula
