package matricula

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
)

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
// If no search criteria ([SearchOption]) are configured, the search may yield
// all parishes/locations hosted on Matricula Online.
//
// A channel is returned, yielding [SearchResult]s, carrying errors or one of
// of the following signals:
//
//   - [extract.ErrNoSearchResults] if the search did not yield any results;
//     the channel will be closed afterwards.
//
// The total number of results is included in each [SearchResult] and the
// current index of each result can be obtained from [types.SearchResult.Index].
//
// [search results page]: https://data.matricula-online.eu/en/suchen/
func (s *Scraper) SearchResults(ctx context.Context, opts ...SearchOption) <-chan SearchResult {
	resultCh := make(chan SearchResult, 100) // buffer a few pages of results

	go func() {
		defer close(resultCh)

		var total int // number of results in total (length of types.SearchResult)
		nextURL := NewSearchURL(opts...)

		for ctx.Err() == nil {
			s.log.Debug("fetch search results page", "url", nextURL)

			html, err := s.fetchHTML(ctx, nextURL)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				resultCh <- SearchResult{
					Error: fmt.Errorf("fetch page %s: %w", nextURL, err),
				}
				return
			}

			results, err := extract.SearchResults(html.Selection)
			if err != nil {
				if errors.Is(err, extract.ErrNoSearchResults) {
					resultCh <- SearchResult{
						Error: extract.ErrNoSearchResults,
					}
				} else {
					resultCh <- SearchResult{
						Error: fmt.Errorf("extract search results: %w", err),
					}
				}
				return
			}
			if total == 0 {
				if yield, err := extract.SearchMetadata(html.Selection); err != nil {
					s.log.Error("extract search yield", "error", err)
				} else {
					total = yield.Results
				}
			}

			for _, r := range results {
				resultCh <- SearchResult{
					Total:  total,
					Result: r,
				}
			}

			nextURLQueryParams, err := extract.SearchPagination(html.Selection)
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

			// resolve the relative next-page href against the current page URL
			pageURL, err := url.Parse(nextURL)
			if err != nil {
				resultCh <- SearchResult{
					Error: fmt.Errorf("parse page url %s: %w", nextURL, err),
				}
				return
			}
			ref, err := url.Parse(nextURLQueryParams)
			if err != nil {
				resultCh <- SearchResult{
					Error: fmt.Errorf("parse next page href %s: %w", nextURLQueryParams, err),
				}
				return
			}
			nextURL = pageURL.ResolveReference(ref).String()
		}
	}()

	return resultCh
}
