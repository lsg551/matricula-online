package extract

import (
	"os"
	"testing"

	"github.com/lsg551/matricula-online/pkg/matricula/types"

	"github.com/PuerkitoBio/goquery"
)

var mockParish = "testdata/parish.html"
var mockParishWithoutData = "testdata/parish-no-data.html"

// mockHTML loads the HTML file at the given path and
// returns it as a goquery Selection.
func mockHTML(path string) (*goquery.Selection, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return nil, err
	}
	return doc.Selection, nil
}

// TestCoordinates tests the [Coordinates] function.
func TestCoordinates(t *testing.T) {
	// both pos and neg should pass
	c := types.Coordinates{Latitude: 15.03993971695533, Longitude: 46.28843243680573}
	html, err := mockHTML(mockParish)
	if err != nil {
		t.Fatalf("failed to open test file %q: %v", mockParish, err)
	}

	coords, err := Coordinates(html)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if coords != c {
		t.Errorf("expected coordinates %v, got %v", c, coords)
	}
}

// TestExternalRef tests the [ExternalRef] function.
func TestExternalRef(t *testing.T) {

	// for 'testdata/parish-no-data.html', it's:
	var pos = "http://digitales-archiv.erzbistum-muenchen.de/actaproweb/document/Klas_fc189321-f1bc-4a7e-af7c-c2a0553bb9a2"
	html, err := mockHTML(mockParishWithoutData)
	if err != nil {
		t.Fatalf("failed to open test file %q: %v", mockParishWithoutData, err)
	}

	ref, err := ExternalRef(html)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	if ref != pos {
		t.Errorf("expected external ref %q, got %q", pos, ref)
	}

	// now, mockParish should not contain an external ref
	// (but it might catch false positives)

	html, err = mockHTML(mockParish)
	if err != nil {
		t.Fatalf("failed to open test file %q: %v", mockParish, err)
	}

	_, err = ExternalRef(html)
	if err == nil {
		t.Errorf("expected error for parish with data, got none")
	}
}

// TestChurchRegisters tests the [ChurchRegisters] function,
// with a positive case (= parish with registers).
func TestChurchRegisters(t *testing.T) {

	f, err := os.Open(mockParish)
	if err != nil {
		t.Fatalf("failed to open test file %q: %v", mockParish, err)
	}
	page, err := goquery.NewDocumentFromReader(f)

	_, errs := ChurchRegisters(page.Selection)
	if len(errs) > 0 {
		t.Errorf("unexpected errors: %v", errs)
	}

	// TODO: implement the rest of this
}

// TestChurchRegisters_NoTable tests the [ChurchRegisters] function,
// with a negative case (= parish without registers).
func TestChurchRegisters_NoTable(t *testing.T) {
}

// TestParishDescription tests the [ParishDescription] function.
func TestParishDescription(t *testing.T) {
	// both pos and neg should pass
}

// TestParishMetadata tests the [ParishMetadata] function.
func TestParishMetadata(t *testing.T) {

	f, err := os.Open(mockParish)
	if err != nil {
		t.Fatalf("failed to open test file %q: %v", mockParish, err)
	}
	page, err := goquery.NewDocumentFromReader(f)

	metadata, err := ParishMetadata(page.Selection)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	expected := types.ParishMetadata{
		Name:        "009 Braslovče",
		Country:     "Slovenia",
		Diocese:     "Nadškofija Maribor",
		Coordinates: types.Coordinates{Latitude: 46.28843243680573, Longitude: 15.03993971695533},
	}

	if metadata.Name != expected.Name {
		t.Errorf("expected Name %q, got %q", expected.Name, metadata.Name)
	}
	if metadata.Country != expected.Country {
		t.Errorf("expected Country %q, got %q", expected.Country, metadata.Country)
	}
	if metadata.Diocese != expected.Diocese {
		t.Errorf("expected Diocese %q, got %q", expected.Diocese, metadata.Diocese)
	}

	if metadata.Coordinates != expected.Coordinates {
		t.Errorf("expected Coordinates %#v, got %#v", expected.Coordinates, metadata.Coordinates)
	}
}
