package extract

import (
	"os"
	"reflect"
	"testing"

	"github.com/lsg551/matricula-online/pkg/matricula/types"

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

// TestSearchDioceseMap tests the [SearchDioceseMap] function.
func TestSearchDioceseMap(t *testing.T) {
	f, err := os.Open(mockSearch)
	if err != nil {
		t.Fatalf("open mock file %q: %v", mockSearch, err)
	}
	defer f.Close()

	s, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatalf("parse mock file %q: %v", mockSearch, err)
	}

	dioceseMap, err := SearchDioceseMap(s.Selection)
	if err != nil {
		t.Fatalf("unexpected errors extracting diocese map: %v", err)
	}

	// manually extracted from the mock HTML file
	expected := map[int]string{
		76:  "Aachen, rk. Bistum | Deutschland",
		439: "Altösterreich (evangelisch) | Österreich",
		406: "Arhiv Vojvodine / Делатност Архива Војводине | Serbien",
		31:  "Augsburg, rk. Bistum | Deutschland",
		142: "Bamberg, rk. Erzbistum | Deutschland",
		23:  "Banja Luka, rk biskupija | Bosnien und Herzegowina",
		29:  "Berlin, Archiv des Katholischen Militärbischofs | Deutschland",
		6:   "Breslau/Wroclaw, Staatsarchiv | Polen",
		340: "Burgenland: Ev. Kirchen A.B. und H.B. | Österreich",
		24:  "Burgenland: Rk. Pfarren | Österreich",
		18:  "Diözesanarchiv Luxemburg / Archives diocésaines Luxembourg | Luxemburg/Luxembourg",
		42:  "Dresden-Meißen, rk Bistum | Deutschland",
		143: "Eichstätt, rk Bistum | Deutschland",
		472: "Erfurt, rk. Bistum | Deutschland",
		373: "Essen, r.k. Bistum | Deutschland",
		307: "Freiburg. rk. Bistum | Deutschland",
		46:  "Fulda, r.k. Bistum | Deutschland",
		44:  "Geheimes Staatsarchiv Preußischer Kulturbesitz | Deutschland",
		10:  "Hildesheim, rk. Bistum | Deutschland",
		35:  "Kärnten: Ev. Kirche A.B | Österreich",
		4:   "Kärnten: Rk. Diözese Gurk | Österreich",
		178: "Landesarchiv Baden-Württemberg | Deutschland",
		109: "Limburg, r.k. Bistum | Deutschland",
		17:  "Magdeburg, rk Bistum | Deutschland",
		177: "Matrikenabschriften: Archiv Delussu | Privatarchiv",
		43:  "Metropolis von Austria, griech.-orth. Kirche | Österreich",
		34:  "München und Freising, rk. Erzbistum | Deutschland",
		15:  "Münster, rk. Bistum | Deutschland",
		40:  "Nadškofija Maribor | Slovenia",
		48:  "Nadškofijski arhiv Ljubljana | Slovenia",
		26:  "Niederösterreich: Ev. Kirche A.B. | Österreich",
		33:  "Niederösterreich: NÖ Landesarchiv | Österreich",
		3:   "Niederösterreich (Westen): Rk. Diözese St. Pölten | Österreich",
		39:  "Oberösterreich: Ev. Kirche A.B | Österreich",
		7:   "Oberösterreich: Rk. Diözese Linz | Österreich",
		30:  "Osnabrück, rk. Bistum | Deutschland",
		20:  "Paderborn, rk Erzbistum | Deutschland",
		1:   "Passau, rk. Bistum | Deutschland",
		32:  "Privatbesitz | Polen",
		41:  "Privatbestitz | Bosnien und Herzegowina",
		274: "Regensburg, rk. Bistum | Deutschland",
		25:  "Rheinland, ev. Archiv - Archivstelle Boppard | Deutschland",
		308: "Rottenburg-Stuttgart, r.-k. Diözese | Deutschland",
		9:   "Salzburg: Rk. Erzdiözese Salzburg | Österreich",
		179: "Škofijski arhiv Koper | Slovenia",
		176: "Speyer, rk. Bistum | Deutschland",
		12:  "Státní oblastní archiv v Zámrsku | Tschechien",
		38:  "Steiermark: Ev. Kirche A.B | Österreich",
		8:   "Steiermark: Rk. Diözese Graz-Seckau | Österreich",
		11:  "Subotica (Суботица), Istorijski arhiv | Serbien",
		208: "Südtirol: r.k. Diözese Bozen-Brixen | Italien",
		13:  "Tirol: Matriken Tirol Online (Tiroler Landesarchiv) | Österreich",
		27:  "Vechta, r.k. Offizialatsarchiv | Deutschland",
		5:   "Vorarlberg: Matriken (Land Vorarlberg) | Österreich",
		47:  "Wien, Diözesanarchiv | Österreich",
		14:  "Wien: Ev. Kirche A.B. | Österreich",
		19:  "Wien: Ev. Kirche H.B. | Österreich",
		2:   "Wien/Niederösterreich (Osten): Rk. Erzdiözese Wien | Österreich",
		241: "Würzburg, rk. Bistum | Deutschland",
	}

	for id, name := range dioceseMap {
		expectedName, exists := expected[id]
		if !exists {
			t.Errorf("unexpected diocese ID %d with name %q", id, name)
			continue
		}
		if name != expectedName {
			t.Errorf("unexpected name for diocese ID %d: got %q, want %q", id, name, expectedName)
		}
	}
}
