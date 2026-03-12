package extract

import (
	"errors"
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
	html := loadTestHTML(t, parishHTML)

	t.Run("with church register table", func(t *testing.T) {
		t.Parallel()

		_, err := ChurchRegisters(html)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// TODO: implement the rest of this
	})

	// TODO: add more case for pagination, no table, etc.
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
