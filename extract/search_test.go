package extract

import "testing"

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
