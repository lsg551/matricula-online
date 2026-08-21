package extract

import (
	"errors"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/types"
)

// TestCoordinates tests the [Coordinates] function.
func TestCoordinates(t *testing.T) {
	t.Parallel()

	t.Run("contains coordinates", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishHTML)
		coords, err := Coordinates(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		c := types.Coordinates{Latitude: 46.28843243680573, Longitude: 15.03993971695533}
		if coords != c {
			t.Errorf("expected coordinates %v, got %v", c, coords)
		}
	})

	t.Run("contains no coordinates", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishWithoutDataHTML)
		_, err := Coordinates(html)
		if errors.Is(err, ErrNoCoordinates) {
			t.Errorf("expected ErrNoCoordinates, got %v", err)
		}
	})

}

// TestExternalRef tests the [ExternalRef] function.
func TestExternalRef(t *testing.T) {
	t.Parallel()

	t.Run("actual reference-only", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishWithoutDataHTML)
		ref, err := ExternalRef(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		// NOTE the reference-only page points to this url
		var reference = "http://digitales-archiv.erzbistum-muenchen.de/actaproweb/document/Klas_fc189321-f1bc-4a7e-af7c-c2a0553bb9a2"
		if ref != reference {
			t.Errorf("expected external ref %q, got %q", reference, ref)
		}
	})

	t.Run("no reference-only", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishHTML)
		_, err := ExternalRef(html)
		if err == nil {
			t.Errorf("expected error for parish with data, got none")
		}
	})
}

// TestChurchRegisters tests the [ChurchRegisters] function.
func TestChurchRegisters(t *testing.T) {
	t.Parallel()

	t.Run("normal parish", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishHTML)

		registers, err := ChurchRegisters(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Braslovče has 39 registers (00092-00130)
		if len(registers) != 39 {
			t.Errorf("expected 39 registers, got %d", len(registers))
		}

		first := registers[0]
		if first.IsPlaceholder {
			t.Errorf("expected first register to not be a placeholder")
		}
		if first.URL != "https://data.matricula-online.eu/en/slovenia/maribor/braslovce/00092/" {
			t.Errorf("expected URL %q, got %q", "https://data.matricula-online.eu/en/slovenia/maribor/braslovce/00092/", first.URL)
		}
		if first.ArchivalID != "00092" {
			t.Errorf("expected ArchivalID %q, got %q", "00092", first.ArchivalID)
		}
		if first.Type != "Krstna knjiga / Taufbuch" {
			t.Errorf("expected Type %q, got %q", "Krstna knjiga / Taufbuch", first.Type)
		}
		if first.Date != "1632-1639" {
			t.Errorf("expected Date %q, got %q", "1632-1639", first.Date)
		}

		// Notes are rendered from a map, so only check for contained entries
		if first.Notes == "" {
			t.Errorf("expected non-empty Notes")
		}
		if !strings.Contains(first.Notes, "Date range start=\"Jan. 1, 1632\"") {
			t.Errorf("expected Notes to contain date range start, got %q", first.Notes)
		}
	})

	t.Run("with placeholder rows", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishPlaceholders)

		registers, err := ChurchRegisters(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Schottenfeld, Wien has 50 registers, of which 11 are placeholders
		if len(registers) != 50 {
			t.Errorf("expected 50 registers, got %d", len(registers))
		}

		numPlaceholders := 0
		for _, reg := range registers {
			if reg.IsPlaceholder {
				numPlaceholders++
				if reg.URL != "" {
					t.Errorf("expected placeholder register to have an empty URL, got %q", reg.URL)
				}
			}
		}
		if numPlaceholders != 11 {
			t.Errorf("expected 11 placeholders, got %d", numPlaceholders)
		}

		first := registers[0]
		if first.IsPlaceholder {
			t.Errorf("expected first register to not be a placeholder")
		}
		if first.URL != "https://data.matricula-online.eu/de/oesterreich/wien/07-schottenfeld/01-001/" {
			t.Errorf("expected URL %q, got %q", "https://data.matricula-online.eu/de/oesterreich/wien/07-schottenfeld/01-001/", first.URL)
		}
		if first.ArchivalID != "01-001" {
			t.Errorf("expected ArchivalID %q, got %q", "01-001", first.ArchivalID)
		}
		if first.Type != "Taufbuch" {
			t.Errorf("expected Type %q, got %q", "Taufbuch", first.Type)
		}
		if first.Date != "1786-1789" {
			t.Errorf("expected Date %q, got %q", "1786-1789", first.Date)
		}

		placeholder := registers[8]
		if !placeholder.IsPlaceholder {
			t.Errorf("expected register 8 to be a placeholder")
		}
		if placeholder.URL != "" {
			t.Errorf("expected placeholder register to have an empty URL, got %q", placeholder.URL)
		}
		if placeholder.ArchivalID != "01-009" {
			t.Errorf("expected ArchivalID %q, got %q", "01-009", placeholder.ArchivalID)
		}
		if placeholder.Type != "Taufbuch Duplikat" {
			t.Errorf("expected Type %q, got %q", "Taufbuch Duplikat", placeholder.Type)
		}
		if placeholder.Date != "1809-1812" {
			t.Errorf("expected Date %q, got %q", "1809-1812", placeholder.Date)
		}
	})
}

// TestChurchRegisters_NoTable tests the [ChurchRegisters] function,
// with a negative case (= parish without registers).
// func TestChurchRegisters_NoTable(t *testing.T) {
// }

// TestParishDescription tests the [ParishDescription] function.
// func TestParishDescription(t *testing.T) {
// 	// both pos and neg should pass
// }

// TestParishMetadata tests the [ParishMetadata] function.
func TestParishMetadata(t *testing.T) {
	t.Parallel()
	html := loadTestHTML(t, parishHTML)

	metadata, err := ParishMetadata(html)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	expected := types.ParishMetadata{
		Name:    "009 Braslovče",
		Country: "Slovenia",
		Diocese: "Nadškofija Maribor",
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

}

// TestChurchRegisterPagination tests the [ChurchRegisterPagination] function.
func TestChurchRegisterPagination(t *testing.T) {
	t.Parallel()

	t.Run("with pagination", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishPaginatedHTML)
		num, ok, err := ChurchRegisterPagination(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if !ok {
			t.Errorf("expected pagination, got none")
		}
		var expected = 5 // Status Animarum has 5 pages of pagination
		if num != expected {
			t.Errorf("expected pagination num %d, got %d", expected, num)
		}
	})

	t.Run("without pagination", func(t *testing.T) {
		t.Parallel()
		html := loadTestHTML(t, parishHTML)
		_, ok, err := ChurchRegisterPagination(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if ok {
			t.Errorf("expected no pagination, got pagination")
		}
	})
}
