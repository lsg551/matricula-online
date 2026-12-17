package extract

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestSearchMetadata exercises [SearchMetadata] directly for the invariants
// that the golden files cannot express.
//
// It does not hard-code the exact result totals (those live in the goldens and
// change when upstream changes); instead it locks in the *shape* of the
// metadata:
//
//   - a multi-page search reports a page count > 1,
//   - a single-page search (no pagination bar) reports exactly one page,
//   - and neither may error.
func TestSearchMetadata(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		fx           string
		wantPagesGT1 bool // true: more than one page expected
	}{
		{
			name:         "multi-page search",
			fx:           "search.html",
			wantPagesGT1: true,
		},
		{
			name:         "second page of a multi-page search",
			fx:           "search-page-2.html",
			wantPagesGT1: true,
		},
		{
			name: "single-page search has no pagination bar but a result count",
			fx:   "search-by-place.html",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := SearchMetadata(loadFixture(t, tt.fx).Selection)
			if err != nil {
				t.Fatalf("SearchMetadata(%s) error: %v", tt.fx, err)
			}
			if got.Results <= 0 {
				t.Errorf("SearchMetadata(%s).Results = %d, want > 0", tt.fx, got.Results)
			}
			if tt.wantPagesGT1 {
				if got.Pages <= 1 {
					t.Errorf("SearchMetadata(%s).Pages = %d, want > 1", tt.fx, got.Pages)
				}
			} else if got.Pages != 1 {
				t.Errorf("SearchMetadata(%s).Pages = %d, want 1 (single-page search)", tt.fx, got.Pages)
			}
		})
	}
}

// TestSearchMetadata_lastPage checks that the last page of a result set,
// which has no next chevron in its pagination bar, still reports the real
// total page count. Regression test: the last page number used to be read as
// the second-to-last <li>, which is the previous page when the next chevron is
// absent.
//
// The pagination markup mirrors the live page: previous chevron, "1",
// ellipsis, ..., active last page (the fixture route is not used because the
// last page number changes as upstream grows, which would make a recorded
// fixture stale).
func TestSearchMetadata_lastPage(t *testing.T) {
	t.Parallel()

	const html = `<html><body><div class="search">
		<h4>13514 hits</h4>
		<ul class="pagination">
			<li class="page-item d-none"><a class="page-link" href="?page=135"><span class="fa fa-chevron-left"></span></a></li>
			<li class="page-item"><a class="page-link" href="?page=1">1</a></li>
			<li class="page-item disabled"><span class="page-link border-0">...</span></li>
			<li class="page-item"><a class="page-link" href="?page=133">133</a></li>
			<li class="page-item"><a class="page-link" href="?page=134">134</a></li>
			<li class="page-item"><a class="page-link" href="?page=135">135</a></li>
			<li class="page-item active"><span class="page-link">136</span></li>
		</ul>
	</div></body></html>`

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	got, err := SearchMetadata(doc.Selection)
	if err != nil {
		t.Fatalf("SearchMetadata error: %v", err)
	}
	if got.Results != 13514 {
		t.Errorf("Results = %d, want 13514", got.Results)
	}
	if got.Pages != 136 {
		t.Errorf("Pages = %d, want 136", got.Pages)
	}
}
