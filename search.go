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

// an entire page failed containing multiple lost [types.SearchResult]s
type FailedSearchResultsPageError struct {
	Url string
	err error
}

func (e *FailedSearchResultsPageError) Error() string { return e.err.Error() }

type SearchOption func(*types.SearchOptions)

func WithPlace(p string) SearchOption {
	return func(o *types.SearchOptions) {
		o.Place = p
	}
}
func WithDiocese(d int) SearchOption {
	return func(o *types.SearchOptions) {
		o.Diocese = d
	}
}
func WithDateFilter(start, end int) SearchOption {
	return func(o *types.SearchOptions) {
		o.DateFilter = true
		o.DateRange = [2]int{start, end}
	}
}

// SearchResult is an individual search result yielded by [Scraper.SearchResults].
// The entity might also only carry an error (check the Error field is non-nil).
type SearchResult struct {
	// Error is non-nil if an error was encountered while scraping or
	// post -processing the search result. The error may be
	// [extract.ErrEndOfPagination] to indicate that the end of pagination
	// was reached.
	Error error
	// Total is the number of search results.
	Total int
	// Result is the actual search result, if no error occurred.
	Result *types.SearchResult
}

// SearchResults scrapes Matricula Online's search results page with optional
// search criteria (see [types.SearchOptions]). If no search criteria are
// provided, the search results will include all known results, which is
// identical to listing all parishes/locations hosted on Matricula Online.
//
// A channel of [SearchResult] is returned, which will yield individual search
// results one by one, except an error is encountered during scraping or post-
// processing, in which case the Error field of [SearchResult] will be non-nil.
//
// If an entire search results page (e.g., [FailedSearchResultsPageError]),
// multiple search results will be lost. The total number of results is included
// in [SearchResult] and the individual index of each result can be obtained from
// the Index field of [types.SearchResult].
func (s *Scraper) SearchResults(ctx context.Context, opts ...SearchOption) <-chan SearchResult {
	// TODO: remove colly, use go-retryable by default, use an errgroup instead

	resultCh := make(chan SearchResult, 100) // buffer a few pages of results

	go func() {
		defer close(resultCh)

		var (
			total int // number of results in total (length of types.SearchResult)
		)

		c := colly.NewCollector(colly.StdlibContext(ctx))
		c.WithTransport(s.client.Transport)

		c.OnRequest(func(r *colly.Request) {
			// if the context is cancelled, stop the request
			if ctx.Err() != nil {
				r.Abort()
			}
		})
		c.OnError(func(r *colly.Response, err error) {
			// http errors: because entire pages of results are scraped
			// multiple results might fail
			// TODO: how to handle this better?
			resultCh <- SearchResult{
				Error: &FailedSearchResultsPageError{
					Url: r.Request.URL.String(),
					err: err,
				},
			}
		})
		c.OnHTML("html", func(e *colly.HTMLElement) {
			if ctx.Err() != nil {
				// exit early if the context was canceled before parsing this page
				return
			}
			if total == 0 {
				if yield, err := extract.SearchMetadata(e.DOM); err != nil {
					s.log.Error("extract search yield", "error", err)
				} else {
					total = yield.Results
				}
			}

			results, err := extract.SearchResults(e.DOM)
			if err != nil {
				if ctx.Err() == nil {
					resultCh <- SearchResult{
						Error: fmt.Errorf("extract search results: %w", err),
					}
				}
				return
			}
			// send each result/row as a single [SearchResult]
			for _, r := range results {
				if ctx.Err() == nil {
					resultCh <- SearchResult{
						Total:  total,
						Result: r,
					}
				}
			}

			// BUG: some search pages only have one page == no pagination...

			nextUrlQueryParams, err := extract.SearchPagination(e.DOM)
			if err != nil {
				if errors.Is(err, extract.ErrNoPagination) {
					// report that the pagination ended instead of treating it as an error;
					resultCh <- SearchResult{Error: extract.ErrEndOfPagination}
					s.log.Debug("search results page has no pagination")
				} else if errors.Is(err, extract.ErrEndOfPagination) {
					// return as is so upstream caller can report accordingly
					resultCh <- SearchResult{Error: err}
					s.log.Info("end of pagination reached")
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
