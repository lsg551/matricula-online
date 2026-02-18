package matricula

import (
	"context"

	"github.com/gocolly/colly/v2"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
)

// search_base_url is the base URL for search queries. It does not yield any results.
const search_base_url = "https://data.matricula-online.eu/de/suchen/"

// SearchResults scrapes the search results page at the given URL (including
// paginated results) and returns channels for status, results, and errors.
//
//   - [SearchYield] is returned once via a channel after the first page
//     has been downloaded and parsed. It contains the approximate total of the
//     scrape and should be used for progress reporting.
//   - [SearchResult] are returned via a buffered channel as they arrive.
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

	// TODO: remove colly, use go-retryable by default, use an errgroup instead

	go func() {
		defer close(status)
		defer close(results)
		defer close(errs)

		// statusSent is true when the initial status has been sent exactly
		// once. This is needed to avoid sending multiple statuses when scraping
		// multiple pages.
		var statusSent bool

		c := colly.NewCollector(colly.StdlibContext(ctx))

		c.OnRequest(func(r *colly.Request) {
			if ctx.Done() != nil {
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

			select {
			case <-ctx.Done():
				return
			default:
				// visit next page
				if err := c.Visit(search_base_url + nextPageURL); err != nil && ctx.Err() == nil {
					errs <- err
				}
			}

		})

		searchUrl := NewSearchUrl(options)

		if ctx.Err() == nil {
			if err := c.Visit(searchUrl); err != nil && ctx.Err() == nil {
				errs <- err
			}
		}
	}()

	return status, results, errs
}
