package matricula

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/PuerkitoBio/goquery"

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

// searchPage is a single page of search results.
type searchPage struct {
	// Results is the list of extracted results on the page (may be empty).
	Results []*types.SearchResult
	Errors  []error // Best-effort failures.
	Total   int     // Total is the number of search results.
	Next    string  // Next page's URLe, mpty when the search is done.
	Done    bool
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

		var total int // number of results in total
		nextURL := NewSearchURL(opts...)

		for ctx.Err() == nil {
			page, err := s.fetchSearchPage(ctx, nextURL)
			if err != nil {
				if ctx.Err() == nil {
					resultCh <- SearchResult{Error: fmt.Errorf("search page: %w", err)}
				}
				return
			}

			if total == 0 {
				total = page.Total
			}
			for _, err := range page.Errors {
				resultCh <- SearchResult{Error: err}
			}
			for _, r := range page.Results {
				resultCh <- SearchResult{Total: total, Result: r}
			}
			if page.Done {
				return
			}
			nextURL = page.Next
		}
	}()

	return resultCh
}

// fetchSearchPage fetches and parses a single page of search results.
func (s *Scraper) fetchSearchPage(ctx context.Context, url string) (searchPage, error) {
	s.log.Debug("fetch search results page", "url", url)

	html, err := s.fetchHTML(ctx, url)
	if err != nil {
		return searchPage{}, err
	}

	page, err := s.parseSearchPage(url, html.Selection)
	if err != nil {
		return searchPage{}, err
	}
	return page, nil
}

// parseSearchPage extracts the search results, total, and next-page URL from a
// single page, resolving the pagination href against baseURL.
func (s *Scraper) parseSearchPage(baseURL string, page *goquery.Selection) (searchPage, error) {
	results, errs := extract.SearchResults(page)
	// a page with no results at all is signalled to the caller
	if len(errs) == 1 && errors.Is(errs[0], extract.ErrNoSearchResults) {
		return searchPage{}, errs[0]
	}

	var total int
	yield, err := extract.SearchMetadata(page)
	if err != nil {
		s.log.Error("extract search yield", "error", err)
	} else {
		total = yield.Results
		s.log.Debug("extract search yield", "total", total)
	}

	pagination, err := extract.SearchPagination(page)
	if err != nil {
		if errors.Is(err, extract.ErrEndOfPagination) || errors.Is(err, extract.ErrNoPagination) {
			s.log.Info(err.Error())
			return searchPage{Results: results, Errors: errs, Total: total, Done: true}, nil
		}
		return searchPage{}, err
	}

	next, err := s.resolveRelativeURL(baseURL, pagination)
	if err != nil {
		return searchPage{}, err
	}
	return searchPage{Results: results, Errors: errs, Total: total, Next: next}, nil
}

// resolveRelativeURL resolves the (relative) next-page href against baseURL.
func (s *Scraper) resolveRelativeURL(baseURL, href string) (string, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parse page url %s: %w", baseURL, err)
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", fmt.Errorf("parse next page href %s: %w", href, err)
	}
	return base.ResolveReference(ref).String(), nil
}
