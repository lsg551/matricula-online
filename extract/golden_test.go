package extract

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/types"
)

// fixture is a single entry of testdata/manifest.json and represents a real
// HTML page that has been snapshotted at a specific moment in time (via a
// simple download).
type fixture struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	// Golden marks this fixture as producing a golden file. Only positive
	// fixtures, i.e. those that parse into data, set it to true. Negative
	// fixtures (e.g. the empty search landing page) leave it unset and are
	// asserted via contract tests.
	Golden bool `json:"golden"`
	// Extractor selects which extractor parses this fixture: "parish",
	// "register" or "search". Only meaningful when [fixture.Golden] is set.
	Extractor string `json:"extractor"`
}

// NOTE: coverage_test.go makes sure every fixture is tested either by a
// golden or contract test...

var (
	// update re-downloads the HTML fixtures listed in testdata/manifest.json.
	// The fixtures are the *input* data parsed by the tests.
	//
	// Usage:
	//
	//	go test ./extract -update
	update = flag.Bool("update", false, "re-download the HTML fixtures from matricula-online.eu")

	// writeGoldens re-parses the HTML fixtures and rewrites the golden files
	// (testdata/*.golden.json) from the current parser output. Golden files are
	// the *expected* output of the parser.
	//
	// After running this, the golden files MUST be reviewed manually for
	// correctness against the upstream data (see testdata/README.md)!
	//
	// Usage:
	//
	//	go test ./extract -golden
	writeGoldens = flag.Bool("golden", false, "regenerate the golden files from the local HTML fixtures")
)

// TestMain downloads the fixtures first iff -update is set, so that the refresh
// happens before any test runs, then runs the test suite.
func TestMain(m *testing.M) {
	flag.Parse()

	if *update {
		if err := downloadFixtures("testdata"); err != nil {
			fmt.Fprintf(os.Stderr, "update HTML fixtures: %v\n", err)
			os.Exit(1)
		}
	}

	os.Exit(m.Run())
}

// Golden Data Structures
// ======================
//
// Each golden file (testdata/<name>.golden.json) captures the full parsed
// output of a single (positive) fixture.
//
// Negative fixtures (e.g. search-empty, search-no-results) do not have a golden
// file; they are asserted via sentinel-error contract tests instead. See
// contract_test.go

// parishGolden bundles the relevant parser output of one parish fixture:
//   - the pagination detection and
//   - the full [types.Parish] extraction.
type parishGolden struct {
	PaginationEnd int          `json:"pagination_end"`
	PaginationOK  bool         `json:"pagination_ok"`
	Parish        types.Parish `json:"parish"`
}

// searchGolden bundles the relevant parser output of one search-fixture:
//   - the extracted result entries,
//   - the yield metadata,
//   - the next-page URL (with the sentinel error name if pagination ended)
//   - and the diocese map (index-->name)
type searchGolden struct {
	Results []types.SearchEntry `json:"results"`
	Total   int                 `json:"total"`
	Pages   int                 `json:"pages"`
	Next    string              `json:"next"`
	// NextErr is the error string returned by [SearchPagination], if any
	// (e.g. "end of pagination reached"). Empty on a page with a next page.
	NextErr string         `json:"next_err,omitempty"`
	Diocese map[int]string `json:"diocese_map"`
}

// TestGolden is the golden-file test. It iterates the fixtures marked as
// golden in testdata/manifest.json, parses each one and compares the result
// against the committed golden file. If run with -golden, it writes the
// golden files instead.
func TestGolden(t *testing.T) {
	t.Parallel()

	manifest, err := loadManifest()
	if err != nil {
		t.Fatal(err)
	}

	for _, fx := range manifest {
		if !fx.Golden {
			continue
		}
		name := goldenName(fx)
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := buildGolden(t, fx, loadFixture(t, fx.Name))
			if err != nil {
				t.Fatalf("build golden: %v", err)
			}

			data, err := json.MarshalIndent(got, "", "  ")
			if err != nil {
				t.Fatalf("marshal golden: %v", err)
			}
			data = append(data, '\n')

			goldenPath := filepath.Join("testdata", name+".golden.json")
			if *writeGoldens {
				if err := os.WriteFile(goldenPath, data, 0o644); err != nil {
					t.Fatalf("write golden %s: %v", goldenPath, err)
				}
				t.Logf("wrote %s", goldenPath)
				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Errorf("golden file %s not present; run `go test ./extract -golden` to generate it", goldenPath)
				return
			}
			// Git checks out the committed LF golden files with CRLF on Windows.
			// Normalise so the byte-oracle comparison is only about the actual
			// serialised output, not line endings.
			if strings.ReplaceAll(string(want), "\r\n", "\n") != string(data) {
				t.Errorf("golden mismatch for %s:\n--- want ---\n%s\n--- got ---\n%s", name, want, data)
			}
		})
	}
}
