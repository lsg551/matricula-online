package matricula

import (
	"net/url"
	"testing"

	"github.com/lsg551/matricula-online/pkg/matricula/types"
)

var pos = []string{
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001/?pg=1",
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001/",
	"https://data.matricula-online.eu/en/deutschland/aachen/aachen-hl-kreuz/KB+001",
}

func TestIsChurchRegister(t *testing.T) {
	for _, u := range pos {
		url, err := NewURL(u)
		if err != nil {
			t.Errorf("expected %v to be a valid Matricula URL, got error: %v", u, err)
			continue
		}
		if !url.IsChurchRegister() {
			t.Errorf("expected %v to be a parish register URL", u)
		}
	}
}

// eqParams checks whether two url.Values are equal.
func eqParams(a, b url.Values) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		if len(va) != len(vb) {
			return false
		}
		for i := range va {
			if va[i] != vb[i] {
				return false
			}
		}
	}
	return true
}

// TestSeaerchURL tests the [NewSearchURL] function and its options.
func TestSearchURL(t *testing.T) {

	// NOTE: this test is obviously not tolerant against position changes of
	// URL parameters, and white-box-tests the function's implementation.

	tests := []struct {
		options  []types.SearchOptions
		expected string
	}{
		{
			options:  nil,
			expected: SEARCH_URL,
		},
		{
			options:  []types.SearchOptions{types.WithPlace("Aachen")},
			expected: SEARCH_URL + "?place=Aachen",
		},
		{
			options:  []types.SearchOptions{types.WithDiocese(4)},
			expected: SEARCH_URL + "?diocese=4",
		},
		{
			options:  []types.SearchOptions{types.WithDateFilter([2]int{1800, 1900})},
			expected: SEARCH_URL + "?date_filter=on&date_range=1800%2C1900",
		},
		{
			options:  []types.SearchOptions{types.WithPlace("Aachen"), types.WithDiocese(4), types.WithDateFilter([2]int{1800, 1900})},
			expected: SEARCH_URL + "?place=Aachen&diocese=4&date_filter=on&date_range=1800%2C1900",
		},
	}

	for _, test := range tests {
		result := NewSearchURL(test.options...)
		resultUrl, err := url.Parse(result)
		if err != nil {
			t.Fatalf("could not parse generated URL %q: %v", result, err)
		}
		resultParams := resultUrl.Query()

		expectedUrl, err := url.Parse(test.expected)
		if err != nil {
			t.Fatalf("could not parse expected URL %q: %v", test.expected, err)
		}
		expectedParams := expectedUrl.Query()

		if !eqParams(resultParams, expectedParams) {
			t.Errorf("for options %v, expected URL parameters %v, got %v", test.options, expectedParams, resultParams)
		}

	}
}

// TestParts tests the [URL.Parts] method.
func TestParts(t *testing.T) {
	u, err := NewURL("https://data.matricula-online.eu/en/deutschland/eichstaett/batzhausen/1-01/?pg=1")
	if err != nil {
		t.Fatalf("could not parse URL: %v", err)
	}
	parts := u.Parts()
	if parts.locale != "en" {
		t.Errorf("expected locale 'en', got %q", parts.locale)
	}
	if parts.country != "deutschland" {
		t.Errorf("expected country 'deutschland', got %q", parts.country)
	}
	if parts.diocese != "eichstaett" {
		t.Errorf("expected diocese 'eichstaett', got %q", parts.diocese)
	}
	if parts.parish != "batzhausen" {
		t.Errorf("expected parish 'batzhausen', got %q", parts.parish)
	}
	if parts.churchRegister != "1-01" {
		t.Errorf("expected church register '1-01', got %q", parts.churchRegister)
	}
	if parts.churchRegisterPage != "1" {
		t.Errorf("expected church register page '1', got %q", parts.churchRegisterPage)
	}
}
