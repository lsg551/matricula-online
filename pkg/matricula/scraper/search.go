package scraper

import (
	"context"

	"github.com/lsg551/matricula-online/pkg/matricula/extract"
	"github.com/lsg551/matricula-online/pkg/matricula/types"

	"github.com/gocolly/colly/v2"
)

// BASE_PATH is the base URL for search queries. It does not yield any results.
const BASE_PATH = "https://data.matricula-online.eu/de/suchen/"

// ALL_SEARCH_URL is a search URL that returns all parishes and church registers.
// It might take a few seconds to load.
const ALL_SEARCH_URL = BASE_PATH + "?place=&diocese=&date_range=1500%2C2000"

func applySearchOptions(options types.SearchOptions) string {

	// TODO: Merge ALL_SEARCH_URL and the options into a single URL construction

	return ALL_SEARCH_URL
}

// SearchResults scrapes the search results page at the given URL (including
// paginated results) and returns channels for status, results, and errors.
//
//   - [types.SearchYield] is returned once via a channel after the first page
//     has been downloaded and parsed. It contains the approximate total of the
//     scrape and should be used for progress reporting.
//   - [types.SearchResult] are returned via a buffered channel as they arrive.
//     The channel will be closed once all results have been scraped.
//   - errors are returned via a buffered channel as they occur. The channel
//     will be closed once the scrape is complete.
func (s *Scraper) SearchResults(ctx context.Context, options types.SearchOptions) (<-chan types.SearchYield, <-chan types.SearchResult, <-chan error) {

	// TODO: make the status channel an actual status channel with frequent
	// updates so that downstream functions don't have to count results;
	// maybe include an estimate and time tracking

	status := make(chan types.SearchYield, 1)
	results := make(chan types.SearchResult, 100)
	errs := make(chan error, 10)

	go func() {
		defer close(status)
		defer close(results)
		defer close(errs)

		var statusSent bool

		c := colly.NewCollector(colly.StdlibContext(ctx))

		// If the context is canceled, abort any in-flight requests.
		// Colly uses the stdlib Context for HTTP requests, but this also
		// aborts early here to avoid handler work.
		c.OnRequest(func(r *colly.Request) {
			if ctx.Err() != nil {
				r.Abort()
			}
		})

		c.OnError(func(r *colly.Response, err error) {
			errs <- err
		})

		c.OnHTML("html", func(e *colly.HTMLElement) {
			// Exit early if the context was canceled before parsing this page.
			if ctx.Err() != nil {
				return
			}

			// send metadata for progress reporting once
			if !statusSent {
				s, err := extract.SearchMetadata(e.DOM)
				if err != nil {
					errs <- err
					return
				}
				status <- s
				statusSent = true
			}

			pageResults, parseErrs := extract.SearchResults(e.DOM)
			if len(parseErrs) > 0 {
				for _, e := range parseErrs {
					if ctx.Err() != nil {
						return
					}
					errs <- e
				}
			}

			for _, r := range pageResults {
				if ctx.Err() != nil {
					return
				}
				results <- *r
			}

			nextPageURL, parseErr := extract.SearchPagination(e.DOM)
			if parseErr != nil {
				if parseErr != extract.ErrEndOfPagination {
					errs <- parseErr
				}
				return
			}

			// guard: respect cancellation before visiting next page
			select {
			case <-ctx.Done():
				return
			default:
				// visit next page
				if err := c.Visit(BASE_PATH + nextPageURL); err != nil && ctx.Err() == nil {
					errs <- err
				}
			}

		})

		searchUrl := applySearchOptions(options)

		if ctx.Err() == nil {
			if err := c.Visit(searchUrl); err != nil && ctx.Err() == nil {
				errs <- err
			}
		}
	}()

	return status, results, errs
}
