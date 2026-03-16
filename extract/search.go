package extract

// This file contains functions to extracts various pieces of information from
// the *search page*, i.e. https://data.matricula-online.eu/en/suchen

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lsg551/matricula-online/internal/util"
	"github.com/lsg551/matricula-online/types"

	"github.com/PuerkitoBio/goquery"
)

var (
	// ErrEndOfPagination is returned when no further pagination
	// page could be found.
	ErrEndOfPagination = errors.New("end of pagination reached")
	// ErrNoPagination is returnedwhen the page does not contain
	// any pagination in the first place.
	ErrNoPagination    = errors.New("no pagination found")
	ErrNoSearchResults = errors.New("no search results found")
)

// SearchMetadata extracts metadata about the search results from the given
// goquery selection, which should point to the main content of the search
// results page.
func SearchMetadata(s *goquery.Selection) (types.SearchYield, error) {
	var meta types.SearchYield

	headline := s.Find("div.search h4")
	if headline.Length() != 1 {
		return meta, fmt.Errorf("expected exactly one headline in the search, found %d", headline.Length())
	}

	resultsStr := util.DirectText(headline)
	numResults, err := util.SanitizeInt(resultsStr)
	if err != nil {
		return meta, fmt.Errorf("parse number of results from headline %q: %w", resultsStr, err)
	}
	meta.Results = numResults

	pagination := s.Find("div.search ul.pagination li")
	// The last page number is in the second last <li>
	lastPageLi := pagination.Eq(pagination.Length() - 2)
	pagesStr := lastPageLi.First().Text()
	if pagesStr == "" {
		return meta, fmt.Errorf("extract number of pages from pagination: %q", pagination.Text())
	}
	numPages, err := util.SanitizeInt(pagesStr)
	if err != nil {
		return meta, fmt.Errorf("parse number of pages from pagination %q: %w", pagesStr, err)
	}
	meta.Pages = numPages

	return meta, nil
}

// parseSearchResult extracts a single search result from the given anchor
// element, the current index of the result in the page and the base url.
// It returns the extracted search result, or an error if the extraction failed.
func parseSearchResult(anchor *goquery.Selection, i int) (*types.SearchResult, error) {
	baseUrl, _ := url.Parse("https://data.matricula-online.eu")
	var result types.SearchResult

	href, exists := anchor.Attr("href")
	if !exists || href == "" {
		return nil, fmt.Errorf("search result %d has no href attribute", i+1)
	} else {
		url, err := baseUrl.Parse(href)
		if err != nil {
			return nil, fmt.Errorf("parse URL %q for search result %d: %w", href, i+1, err)
		}
		result.URL = baseUrl.JoinPath(url.Path).String()
	}

	idx := anchor.Children().Eq(0).Text()
	if idx == "" {
		return nil, fmt.Errorf("search result %d has no index number", i+1)
	} else {
		numIdx, err := util.SanitizeInt(idx)
		if err != nil {
			return nil, fmt.Errorf("parse index number %q for search result %d: %w", idx, i+1, err)
		}
		result.Index = numIdx
	}

	name := anchor.Children().Eq(1).Text()
	if name == "" {
		return nil, fmt.Errorf("search result %d has no name", i+1)
	}
	result.Name = name

	location := anchor.Children().Eq(3).Text()
	if location == "" {
		return nil, fmt.Errorf("search result %d has no location", i+1)
	}
	result.Location = location

	return &result, nil
}

// SearchResults extracts the list of search results from the given goquery
// selection, which should point to the main content of the search results page.
// Each search result page must be parsed separately, as the results are
// paginated.
//
// If no search results could be found, it returns [ErrNoSearchResults]. (Note
// that this could also indicate some other issue with the loading of the page.)
// Other errors for parsing etc. may be returned as well.
func SearchResults(s *goquery.Selection) ([]*types.SearchResult, error) {
	h3 := s.Find("div.search h3")
	resultsElement := s.Find("div.search dev.results")
	if h3.Length() > 0 && resultsElement.Length() == 0 {
		// If no results were found, it returns a localized message like "Search
		// not successful"; because it's not guaranteed to be in English, we
		// just check if there's an <h3> element AND the results div is not
		// present...
		return nil, ErrNoSearchResults
	}

	table := resultsElement.Find("a")
	if table.Length() == 0 {
		return nil, fmt.Errorf("no search results found in selection %q", s.Text())
	}

	var rows []*goquery.Selection
	table.Each(func(i int, anchor *goquery.Selection) {
		rows = append(rows, anchor)
	})

	var results []*types.SearchResult
	for i, anchor := range rows {
		result, err := parseSearchResult(anchor, i)
		if err != nil {
			return nil, fmt.Errorf("parse search result %d: %w", i+1, err)
		}
		results = append(results, result)
	}

	return results, nil
}

// SearchPagination extracts the URL of the next page of search results from
// the given goquery selection, which should point to whole page.
// If the page does not contain any pagination, it returns [ErrNoPagination].
// If no further page could be found, it returns [ErrEndOfPagination].
// Other errors are returned as well, if the extraction could not be completed.
//
// Note:
//   - The returned URL is relative, as found in the pagination link's `href`
//
// Example output:
//
//	"?place=&amp;diocese=&amp;date_range=1500%2C2000&amp;page=2"
func SearchPagination(s *goquery.Selection) (string, error) {
	active := s.Find("ul.pagination li.page-item.active")
	if active.Length() == 0 {
		return "", ErrNoPagination
	}

	next := active.Next()
	if next.Length() == 0 {
		return "", ErrEndOfPagination
	}

	anchor := next.Find("a.page-link")
	if anchor.Length() == 0 {
		return "", fmt.Errorf("no anchor found in next pagination item")
	}

	href, exists := anchor.Attr("href")
	if !exists || href == "" {
		return "", fmt.Errorf("no href attribute found in next pagination anchor")
	}

	return href, nil
}

// SearchDioceseMap extracts a mapping of diocese IDs to their names from the
// given goquery selection, which should point to the main content of the search
// results page. This "enum" is required for search filters, because the search
// URL uses diocese IDs, but users see diocese names in the dropdown.
func SearchDioceseMap(s *goquery.Selection) (map[int]string, error) {
	options := s.Find("#id_diocese option")

	mapping := make(map[int]string)

	for _, option := range options.EachIter() {
		name := strings.TrimSpace(option.Text())
		if name == "" {
			// this should not happen
			return nil, fmt.Errorf("empty diocese name: %v", name)
		}
		idStr, exists := option.Attr("value")
		if !exists {
			// should not happen, although the "Any" option has an
			// empty string value
			return nil, fmt.Errorf("diocese %q has no value attribute", name)
		}
		if idStr == "" {
			// this is the "Any" option
			continue
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return nil, fmt.Errorf("invalid diocese ID %q for name %q: %w", idStr, name, err)
		}

		mapping[id] = name
	}

	return mapping, nil
}
