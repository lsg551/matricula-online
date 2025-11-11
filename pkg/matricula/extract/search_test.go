package extract

import (
	"matricula-online/pkg/matricula/types"
	"os"
	"reflect"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

var mockSearch = "testdata/search.html"
var mockEmptySearch = "testdata/search-empty.html"

// TestSearchMetadata tests the [SearchMetadata] function.
func TestSearchMetadata(t *testing.T) {
	// pos should pass, neg should fail

	tests := []struct {
		path        string
		expectError bool
		metadata    types.SearchYield
	}{
		{
			path:        mockSearch,
			expectError: false,
			metadata: types.SearchYield{
				Results: 12640,
				Pages:   127,
			},
		},
		{
			path:        mockEmptySearch,
			expectError: true,
			metadata:    types.SearchYield{},
		},
	}

	for _, test := range tests {
		f, err := os.Open(test.path)
		if err != nil {
			t.Fatalf("failed to open test file %q: %v", test.path, err)
		}
		defer f.Close()

		s, err := goquery.NewDocumentFromReader(f)
		if err != nil {
			t.Fatalf("failed to parse test file %q: %v", test.path, err)
		}

		meta, err := SearchMetadata(s.Selection)
		if test.expectError && err == nil {
			t.Errorf("expected error for file %q, got none", test.path)
		}

		if !reflect.DeepEqual(meta, test.metadata) {
			t.Errorf("unexpected metadata for file %q: got %+v, want %+v", test.path, meta, test.metadata)
		}
	}
}

// TestSearchResults tests the [SearchDioceseOptions] function.
func TestSearchDioceseOptions(t *testing.T) {
	// now, as per the function's description, both pos and neg should return
	// the same diocese options, as they are part of the search form, not the
	// results
	for _, path := range []string{mockSearch, mockEmptySearch} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("failed to open test file %q: %v", path, err)
		}
		defer f.Close()

		s, err := goquery.NewDocumentFromReader(f)
		if err != nil {
			t.Fatalf("failed to parse test file %q: %v", path, err)
		}

		_, errs := SearchDioceseOptions(s.Selection)
		if len(errs) > 0 {
			t.Errorf("file %q: unexpected errors: %v", path, errs)
		}
	}
}

// TestSearchResults tests the [SearchResults] function.
func TestSearchResults(t *testing.T) {
	// pos should pass, neg should fail
	// NOTE: this does not actually test the correctness of the results

	tests := []struct {
		path        string
		expectError bool
		count       int
	}{
		{
			path:        mockSearch,
			expectError: false,
			count:       100,
		},
		{
			path:        mockEmptySearch,
			expectError: true,
			count:       0,
		},
	}

	for _, test := range tests {
		f, err := os.Open(test.path)
		if err != nil {
			t.Fatalf("open mock file %q: %v", test.path, err)
		}
		defer f.Close()

		s, err := goquery.NewDocumentFromReader(f)
		if err != nil {
			t.Fatalf("parse mock file %q: %v", test.path, err)
		}

		results, errs := SearchResults(s.Selection)
		if test.expectError && len(errs) == 0 {
			t.Errorf("file %q: expected an error, got none", test.path)
		}
		if !test.expectError && len(errs) > 0 {
			t.Errorf("file %q: unexpected errors: %v", test.path, errs)
		}
		if len(results) != test.count {
			t.Errorf("file %q: expected %d results, got %d", test.path, len(results), test.count)
		}
	}
}

// TestSearchPagination tests the [SearchPagination] function.
func TestSearchPagination(t *testing.T) {
	f, err := os.Open(mockSearch)
	if err != nil {
		t.Fatalf("open mock file %q: %v", mockSearch, err)
	}
	defer f.Close()

	s, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatalf("parse mock file %q: %v", mockSearch, err)
	}

	nextPageURL, err := SearchPagination(s.Selection)
	if err != nil {
		t.Fatalf("unexpected error extracting pagination: %v", err)
	}

	expected := "?place=&diocese=&date_range=1500%2C2000&page=2"

	if nextPageURL != expected {
		t.Errorf("unexpected next page URL: got %q, expected %q", nextPageURL, expected)
	}
}
