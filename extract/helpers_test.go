package extract

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

const (
	// --- parishes ---
	parishHTML            = "parish.html"                   // normal parish
	parishPaginatedHTML   = "parish-paginated-table.html"   // parish with paginated table
	parishWithoutDataHTML = "parish-reference-only.html"    // reference-only parish
	parishPlaceholders    = "parish-with-placeholders.html" // parish with placeholder rows

	// --- church registers ---
	churchRegisterHTML = "church-register.html" // web view of a church register

	// --- search ---
	searchHTML          = "search.html"            // loaded search results (first page)
	searchByPlaceHTML   = "search-by-place.html"   // search results with <mark> highlights
	emptySearchHTML     = "search-empty.html"      // empty search page / uninitialized search page
	noResultsSearchHTML = "search-no-results.html" // search page with no results
)

// loadTestHTML is a fixture that loads the HTML as a [goquery.Selection] for
// the given file name in testdata/.
func loadTestHTML(t *testing.T, name string) *goquery.Selection {
	t.Helper()

	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return doc.Selection
}
