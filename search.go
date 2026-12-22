package matricula

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"github.com/lsg551/matricula-online/extract"
)

// ErrSearchPage indicates that a search results page cannot be read, usually
// because its metadata (result total and page count) is not parsable on the
// first page.
var ErrSearchPage = errors.New("search page could not be interpreted")

// SearchResult is an individual search result yielded by [Scraper.SearchResults].
// The entity might only carry an error (check the Error field is non-nil).
type SearchResult struct {
	// Error is non-nil if scraping or parsing a page or one of its results
	// failed.
	Error error
	// Total is the number of search results. It is 0 when the search yielded
	// nothing or when the total could not be determined (see [ErrSearchPage]).
	Total int
	// Result is the actual search result, if no error occurred.
	Result *SearchEntry
}

// searchPage is a single page of search results.
type searchPage struct {
	// Results is the list of extracted results on the page (may be empty).
	Results []*SearchEntry
	Errors  []error // Best-effort failures.
	// MetaErr is the failure to read the page metadata (result total and page
	// count), if any. Only the first page's total is authoritative, so it is
	// surfaced as an error item on the first page only.
	MetaErr error
	Total   int    // Total is the number of search results.
	Next    string // Next is the next page's URL; empty when the search is done.
	Done    bool
}

// SearchResults scrapes Matricula Online's [search results page] and returns an
// iterator over [SearchResult]s.
//
// If no search criteria ([SearchOption]) are configured, the search may yield
// all parishes/locations hosted on Matricula Online.
//
// The sequence is pulled lazily, one page at a time. A search that finds
// nothing yields no values and no error. Scraping or parsing failures are
// yielded as [SearchResult]s with Error set; a fatal error ends the sequence.
// A page whose metadata cannot be parsed yields [ErrSearchPage] while any
// results it did contain are still yielded anyway.
//
// The total number of results is included in [SearchResult.Total] and the
// current index of each result can be obtained from [SearchEntry.Index].
//
// [search results page]: https://data.matricula-online.eu/en/suchen/
func (s *Scraper) SearchResults(ctx context.Context, opts ...SearchOption) iter.Seq[SearchResult] {
	return func(yield func(SearchResult) bool) {
		var total int // number of results in total
		nextURL := NewSearchURL(opts...)
		first := true

		for {
			if ctx.Err() != nil {
				return
			}

			page, err := s.fetchSearchPage(ctx, nextURL)
			if err != nil {
				if ctx.Err() == nil {
					yield(SearchResult{Error: fmt.Errorf("search page: %w", err)})
				}
				return
			}

			// The result total comes from the first page. If its metadata is
			// unreadable the total is unknown: report that once, keep the
			// results.
			if first && page.MetaErr != nil {
				page.Errors = append(
					[]error{fmt.Errorf("%w: %w", ErrSearchPage, page.MetaErr)},
					page.Errors...,
				)
			}
			first = false

			if total == 0 {
				total = page.Total
			}
			if !yieldSearchPage(ctx, yield, page, total) {
				return
			}
			if page.Done {
				return
			}
			nextURL = page.Next
		}
	}
}

// yieldSearchPage yields the errors and results of a single page. It reports
// false once the consumer stopped the iteration or ctx is done.
func yieldSearchPage(ctx context.Context, yield func(SearchResult) bool, page searchPage, total int) bool {
	for _, err := range page.Errors {
		if ctx.Err() != nil {
			return false
		}
		if !yield(SearchResult{Error: err}) {
			return false
		}
	}
	for _, r := range page.Results {
		if ctx.Err() != nil {
			return false
		}
		if !yield(SearchResult{Total: total, Result: r}) {
			return false
		}
	}
	return true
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
	noResults := len(errs) == 1 && errors.Is(errs[0], extract.ErrNoSearchResults)

	var total int
	yield, metaErr := extract.SearchMetadata(page)
	if metaErr != nil {
		s.log.Error("extract search yield", "error", metaErr)
	} else {
		total = yield.Results
		s.log.Debug("extract search yield", "total", total)
	}

	if noResults {
		// An empty search renders a "no results" <h3> and no headline, so a
		// metadata error is expected there. If the headline was readable and
		// reports hits while no rows could be extracted, the page structure is
		// not what the parser expects (upstream drift).
		if metaErr == nil && total > 0 {
			return searchPage{
				Errors: []error{fmt.Errorf("%w: page reports %d results but none could be parsed", ErrSearchPage, total)},
				Total:  total,
				Done:   true,
			}, nil
		}
		return searchPage{Done: true}, nil
	}

	sp := searchPage{Results: results, Errors: errs, Total: total}
	if metaErr != nil {
		sp.MetaErr = metaErr
	} else if total > 0 && len(results) == 0 && len(errs) == 0 {
		sp.Errors = append(sp.Errors, fmt.Errorf("%w: page reports %d results but none could be parsed", ErrSearchPage, total))
		sp.Done = true
		return sp, nil
	}

	pagination, err := extract.SearchPagination(page)
	if err != nil {
		if errors.Is(err, extract.ErrEndOfPagination) || errors.Is(err, extract.ErrNoPagination) {
			s.log.Info(err.Error())
			sp.Done = true
			return sp, nil
		}
		return searchPage{}, err
	}

	next, err := s.resolveRelativeURL(baseURL, pagination)
	if err != nil {
		return searchPage{}, err
	}
	sp.Next = next
	return sp, nil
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
