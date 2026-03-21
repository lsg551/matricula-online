package matricula

import (
	"context"
	"errors"
	"fmt"

	"github.com/gocolly/colly/v2"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
)

// searchBaseUrl is the base URL for search queries. It does not yield any results.
const searchBaseUrl = "https://data.matricula-online.eu/de/suchen/"

type SearchOption func(*types.SearchOptions)

// WithPlace uses the [types.SearchOptions.Place] option – a free-text search
// paramters of Matricula Online's
//
// Use this with caution, as Matricula Online's free-text search implementation
// tends to be vague.
func WithPlace(p string) SearchOption {
	return func(o *types.SearchOptions) {
		o.Place = p
	}
}

// WithDiocese uses the [types.SearchOptions.Diocese] option to limit search
// results to a specified diocese.
//
// Matricula Online expects an integer – a enum key that maps to the diocese name.
// To get this mapping, either inspect the "Diocese" field in the HTML of the
// [Search for Places] website; or use `matricula find --diocese-ids` in the
// terminal to see available options.
//
// [Search for Places]: https://data.matricula-online.eu/en/suchen/
func WithDiocese(d int) SearchOption {
	return func(o *types.SearchOptions) {
		o.Diocese = d
	}
}

// WithDateFilter uses the [types.SearchOptions.DateRange] option to limi
// search results to a specific period of time (YYYY, YYYY). Both start and
// end should be 4-digit integers.
func WithDateFilter(start, end int) SearchOption {
	return func(o *types.SearchOptions) {
		o.DateFilter = true
		o.DateRange = [2]int{start, end}
	}
}

// SearchResult is an individual search result yielded by [Scraper.SearchResults].
// The entity might only carry an error (check the Error field is non-nil).
type SearchResult struct {
	// Error is non-nil if an error was encountered while scraping or
	// post-processing the search result.
	Error error
	// Total is the number of search results.
	Total int
	// Result is the actual search result, if no error occurred.
	Result *types.SearchResult
}

// SearchResults scrapes Matricula Online's [search results page].
//
// If no search criteria [SearchOption] are configured, the search may yield all
// parishes/locations hosted on Matricula Online.
// A channel of [SearchResult]s is returned, which will yield individual search
// results one by one or carry errors. If the search does not yield any search
// results, the channel is closed without sending any non-error value.
//
// The total number of results is included in [SearchResult] and the individual
// index of each result can be obtained from the Index field of [types.SearchResult].
//
// [search results page]: https://data.matricula-online.eu/de/suchen/
func (s *Scraper) SearchResults(ctx context.Context, opts ...SearchOption) <-chan SearchResult {
	// TODO: remove colly, use go-retryable by default, use an errgroup instead

	resultCh := make(chan SearchResult, 100) // buffer a few pages of results

	go func() {
		defer close(resultCh)

		var total int // number of results in total (length of types.SearchResult)

		c := colly.NewCollector(colly.StdlibContext(ctx))
		c.WithTransport(s.client.Transport)

		c.OnRequest(func(r *colly.Request) {
			// if the context is cancelled, stop the request
			if ctx.Err() != nil {
				r.Abort()
			}
		})
		c.OnError(func(r *colly.Response, err error) {
			resultCh <- SearchResult{
				Error: fmt.Errorf("fetch page %s: %w", r.Request.URL.String(), err),
			}
		})
		c.OnHTML("html", func(e *colly.HTMLElement) {
			if ctx.Err() != nil {
				// exit early if the context was canceled before parsing this page
				return
			}
			results, err := extract.SearchResults(e.DOM)
			if err != nil {
				if errors.Is(err, extract.ErrNoSearchResults) {
					// no search results -> function returns -> channel closes
					s.log.Info(err.Error())
				} else {
					resultCh <- SearchResult{
						Error: fmt.Errorf("extract search results: %w", err),
					}
				}
				return
			}
			if total == 0 {
				// NOTE: if there are no search results, this will fail, so wait if
				// extract.SearchResults above fails...
				if yield, err := extract.SearchMetadata(e.DOM); err != nil {
					s.log.Error("extract search yield", "error", err)
				} else {
					total = yield.Results
				}
			}

			// send each result/row as a single [SearchResult]
			for _, r := range results {
				resultCh <- SearchResult{
					Total:  total,
					Result: r,
				}
			}

			nextUrlQueryParams, err := extract.SearchPagination(e.DOM)
			if err != nil {
				if errors.Is(err, extract.ErrEndOfPagination) ||
					errors.Is(err, extract.ErrNoPagination) {
					// no more next page -> function returns -> channel closes
					// do not treat this as an error
					s.log.Info(err.Error())
				} else {
					resultCh <- SearchResult{
						Error: fmt.Errorf("extract pagination: %w", err),
					}
				}
				return
			}
			// visit next page
			nextUrl := searchBaseUrl + nextUrlQueryParams
			s.log.Debug("fetch next search results page", "url", nextUrl)
			if err := c.Visit(nextUrl); err != nil && ctx.Err() == nil {
				resultCh <- SearchResult{
					Error: fmt.Errorf("vist page %s: %w", nextUrl, err),
				}
			}
		})

		searchUrl := NewSearchUrl(opts...)
		s.log.Debug("fetch initial search results page", "url", searchUrl)
		if ctx.Err() == nil {
			if err := c.Visit(searchUrl); err != nil && ctx.Err() == nil {
				resultCh <- SearchResult{
					Error: fmt.Errorf("vist page %s: %w", searchUrl, err),
				}
			}
		}
	}()

	return resultCh
}
