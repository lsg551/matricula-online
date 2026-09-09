package extract

import (
	"reflect"
	"testing"
)

// Multi-document tests for [Parish]
// =================================
//
// The golden tests (see golden_test.go) cover the single-document case: each
// fixture parses into one golden. What a golden cannot express is the
// *merge* behaviour of [Parish], which accepts one or more documents of the
// same parish (a paginated church register listing), and the URL population
// of the metadata.
//
// NOTE: keep urls/paths in sync
//

// TestParish_SingleDocument checks that [Parish] populates
// [Parish.Metadata.URL], which [ParishMetadata] does not set (it has no access
// to the request url). The golden files cover the parsed metadata and registers
// values.
func TestParish_SingleDocument(t *testing.T) {
	t.Parallel()

	url := "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/"
	doc := loadFixture(t, "parish.html")

	p, err := Parish(url, doc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if p.Metadata.URL != url {
		t.Errorf("Metadata.URL = %q, want %q", p.Metadata.URL, url)
	}
}

// TestParish_MergesPages checks that [Parish] appends the church registers of
// all provided documents, while metadata comes from the first document only.
// It uses the real two pages of the paginated Status Animarum fixture.
func TestParish_MergesPages(t *testing.T) {
	t.Parallel()

	url := "https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/"
	page1 := loadFixture(t, "parish-paginated-table.html")
	page2 := loadFixture(t, "parish-paginated-table-2.html")

	regs1, err := ChurchRegisters(page1.Selection)
	if err != nil {
		t.Fatalf("extract page 1 registers: %v", err)
	}
	regs2, err := ChurchRegisters(page2.Selection)
	if err != nil {
		t.Fatalf("extract page 2 registers: %v", err)
	}
	meta1, err := ParishMetadata(page1.Selection)
	if err != nil {
		t.Fatalf("extract page 1 metadata: %v", err)
	}

	merged, err := Parish(url, page1, page2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(merged.ChurchRegisters) != len(regs1)+len(regs2) {
		t.Fatalf("merged registers = %d, want %d+%d", len(merged.ChurchRegisters), len(regs1), len(regs2))
	}

	// registers are appended in document order: page 1 first, then page 2
	for i := range regs1 {
		if merged.ChurchRegisters[i] != regs1[i] {
			t.Errorf("register %d: expected page-1 register, got a page-2 one", i)
			break
		}
	}
	for j := range regs2 {
		if merged.ChurchRegisters[len(regs1)+j] != regs2[j] {
			t.Errorf("register %d: expected page-2 register, got a page-1 one", len(regs1)+j)
			break
		}
	}

	// metadata comes from the first page only; [Parish] fills in
	// Metadata.URL, mirror [ParishMetadata] with it for comparison
	meta1.URL = url
	if !reflect.DeepEqual(merged.Metadata, meta1) {
		t.Errorf("metadata should be taken from the first page")
	}
}

// TestParish_NoDocuments checks that [Parish] errors when called without any
// document.
func TestParish_NoDocuments(t *testing.T) {
	t.Parallel()

	if _, err := Parish("https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/"); err == nil {
		t.Errorf("expected error for no documents, got none")
	}
}

// TestParish_MalformedDocument checks that a malformed first document is
// surfaced (registers table missing and no external reference either).
func TestParish_MalformedDocument(t *testing.T) {
	t.Parallel()

	doc := loadFixture(t, "search-empty.html")
	_, err := Parish("https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/", doc)
	if err == nil {
		t.Errorf("expected error for malformed parish document, got none")
	}
}
