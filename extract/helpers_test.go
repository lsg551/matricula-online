package extract

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/internal/util"
)

// loadManifest parses testdata/manifest.json.
func loadManifest() ([]fixture, error) {
	data, err := os.ReadFile(filepath.Join("testdata", "manifest.json"))
	if err != nil {
		return nil, err
	}
	var fixtures []fixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		return nil, err
	}
	return fixtures, nil
}

// loadFixture loads the HTML file name from testdata/ as a goquery Document.
//
// Most extractors operate on a [goquery.Selection], which can be obtained via
// the [Selection] method of the returned document. Functions that accept one
// or more whole documents (e.g. [Parish]) can use the [goquery.Document]
// directly.
func loadFixture(t *testing.T, name string) *goquery.Document {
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
	return doc
}

// downloadFixtures re-downloads every HTML fixture listed in manifest.json
// into testdata/.
func downloadFixtures(dir string) error {
	manifest, err := loadManifest()
	if err != nil {
		return fmt.Errorf("load manifest: %w", err)
	}

	client := http.Client{Timeout: 60 * time.Second}
	remaining := len(manifest)
	for _, fx := range manifest {
		fmt.Printf("[%d/%d] downloading %s <- %s\n",
			len(manifest)-remaining+1, len(manifest), fx.Name, fx.URL)
		remaining--

		resp, err := client.Get(fx.URL)
		if err != nil {
			return fmt.Errorf("download %s: %w", fx.URL, err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("download %s: http status %d", fx.URL, resp.StatusCode)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("read body of %s: %w", fx.URL, err)
		}

		path := filepath.Join(dir, fx.Name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	return nil
}

// goldenName derives the golden file name (without extension) from the
// fixture's HTML file name by dropping the ".html" suffix.
func goldenName(fx fixture) string {
	return strings.TrimSuffix(fx.Name, ".html")
}

// buildGolden parses the given [goquery.Document] with the [fixture.Extractor]
// and returns the payload to serialise (or to compare against), dispatching on
// the fixture's extractor.
func buildGolden(t *testing.T, fx fixture, doc *goquery.Document) (any, error) {
	t.Helper()

	switch fx.Extractor {
	case "parish":
		end, ok, err := ChurchRegisterPagination(doc.Selection)
		if err != nil {
			return nil, fmt.Errorf("extract pagination: %w", err)
		}
		p, err := Parish(fx.URL, doc)
		if err != nil {
			return nil, fmt.Errorf("extract parish: %w", err)
		}
		return parishGolden{PaginationEnd: end, PaginationOK: ok, Parish: *p}, nil

	case "register":
		sources, err := SourceURLs(doc.Selection)
		if err != nil {
			return nil, fmt.Errorf("extract source urls: %w", err)
		}
		return sources, nil

	case "search":
		results, errs := SearchResults(doc.Selection)
		if len(errs) > 0 {
			return nil, fmt.Errorf("extract search results: %v", errs)
		}

		yield, err := SearchMetadata(doc.Selection)
		if err != nil {
			// metadata is required; failing here would silently record a
			// misleading 0 in the golden
			return nil, fmt.Errorf("extract search metadata: %w", err)
		}

		next, nextErr := SearchPagination(doc.Selection)
		var nextErrName string
		if nextErr != nil {
			nextErrName = nextErr.Error()
		}

		diocese, err := SearchDioceseMap(doc.Selection)
		if err != nil {
			return nil, fmt.Errorf("extract diocese map: %w", err)
		}

		return searchGolden{
			Results: util.DerefSlice(results),
			Total:   yield.Results,
			Pages:   yield.Pages,
			Next:    next,
			NextErr: nextErrName,
			Diocese: diocese,
		}, nil
	}

	return nil, fmt.Errorf("unknown golden extractor %q", fx.Extractor)
}

// firstErr returns the first error of the list, or nil if the list is empty.
func firstErr(errs []error) error {
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}
