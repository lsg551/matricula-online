package extract

import (
	"errors"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// contractCase describes a sentinel-error contract test: the fixture in
// testdata/ is loaded and run is *expected to fail* with wantErrIs (or with
// any error at all if wantErrAny is set).
//
// Positive extraction results are covered by the golden files (see
// golden_test.go); these tests assert the sentinel errors that a golden file
// cannot express.
type contractCase struct {
	name         string
	fixture      string                         // HTML fixture in testdata/
	run          func(*goquery.Selection) error // extractor that returns only the error
	wantErrIs    error                          // sentinel error matched via [errors.Is]
	wantErrNotIs error                          // sentinel error that must NOT match
	wantErrAny   bool                           // true: any non-nil error is expected
}

// contractCases lists every sentinel/negative extraction contract. Each
// fixture referenced here must also exist in testdata/manifest.json (see
// TestFixtureManifestCoverage).
var contractCases = []contractCase{
	{
		name: "coordinates are absent on virtual parish",
		// Why? This is '0_Status Animarum' (see manifest.json), which is a virtual
		// "parish" / archive. It has no physical location and therefore no coordinates.
		fixture: "parish-paginated-table.html",
		// misleading name; pagination has nothing to do with this
		run: func(s *goquery.Selection) error {
			_, err := Coordinates(s)
			return err
		},
		wantErrIs: ErrNoCoordinates,
	},
	{
		name: "parish with church registers has no external reference",
		// Why? Reminder: "external reference" means 'parish==placeholder' with an
		// external link. So a normal parish should fail when trying to get this
		// (non-existent) link.
		fixture: "parish.html",
		run: func(s *goquery.Selection) error {
			_, err := ExternalRef(s)
			return err
		},
		wantErrAny: true,
	},
	{
		name: "reference-only parish has no church registers table",
		// Why? See above, similar but opposite story...
		fixture: "parish-reference-only.html",
		run: func(s *goquery.Selection) error {
			_, err := ChurchRegisters(s)
			return err
		},
		wantErrIs: ErrNoChurchRegisters,
	},
	{
		name: "empty search page yields no search results",
		// The landing page shows the search form but no search has been
		// performed yet, which is NOT the same as a performed search with
		// zero hits ([ErrNoSearchResults]). It must error, just not with
		// that sentinel.
		fixture: "search-empty.html",
		run: func(s *goquery.Selection) error {
			_, errs := SearchResults(s)
			return firstErr(errs)
		},
		wantErrAny:   true,
		wantErrNotIs: ErrNoSearchResults,
	},
	{
		name:    "empty search page has no pagination",
		fixture: "search-empty.html",
		run: func(s *goquery.Selection) error {
			_, err := SearchPagination(s)
			return err
		},
		wantErrIs: ErrNoPagination,
	},
	{
		name: "unsuccessful search yields no search results",
		// Why? This specific (likely free-text) search simply did not retrieve any
		// results
		fixture: "search-no-results.html",
		run: func(s *goquery.Selection) error {
			_, errs := SearchResults(s)
			return firstErr(errs)
		},
		wantErrIs: ErrNoSearchResults,
	},
}

// TestExtractContracts runs all sentinel-error contract tests.
func TestExtractContracts(t *testing.T) {
	t.Parallel()

	for _, tt := range contractCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.run(loadFixture(t, tt.fixture).Selection)

			if tt.wantErrAny {
				if err == nil {
					t.Fatalf("%s: expected an error, got nil", tt.fixture)
				}
				if tt.wantErrNotIs != nil && errors.Is(err, tt.wantErrNotIs) {
					t.Fatalf("%s: got error %v, must not match %v", tt.fixture, err, tt.wantErrNotIs)
				}
				return
			}
			if !errors.Is(err, tt.wantErrIs) {
				t.Fatalf("%s: got error %v, want %v", tt.fixture, err, tt.wantErrIs)
			}
		})
	}
}
