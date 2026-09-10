package extract

import (
	"os"
	"path/filepath"
	"testing"
)

// negativeFixtures returns the unique fixtures referenced by the contract
// tests, in first-seen order.
func negativeFixtures() []string {
	seen := make(map[string]bool)
	var out []string
	for _, c := range contractCases {
		if !seen[c.fixture] {
			seen[c.fixture] = true
			out = append(out, c.fixture)
		}
	}
	return out
}

// TestFixtureManifestCoverage ensures that every fixture in
// testdata/manifest.json is referenced by either (1) a golden case OR (2) a
// contract test, and vice versa. This keeps the manifest, the fixtures and
// the two kinds of tests from silently drifting apart.
func TestFixtureManifestCoverage(t *testing.T) {
	t.Parallel()

	manifest, err := loadManifest()
	if err != nil {
		t.Fatal(err)
	}

	inManifest := make(map[string]bool)
	for _, fx := range manifest {
		inManifest[fx.Name] = true
	}

	covered := make(map[string]bool)
	for _, fx := range manifest {
		if fx.Golden {
			covered[fx.Name] = true

			// each golden fixture must also have a committed golden file, so
			// that a manifest entry without a generated golden is caught here
			// (in addition to TestGolden) even if that test is filtered out.
			// This is skipped in -golden (write) mode, where [TestGolden] may
			// legitimately be creating the files right now.
			if !*writeGoldens {
				goldenPath := filepath.Join("testdata", goldenName(fx)+".golden.json")
				if _, err := os.Stat(goldenPath); err != nil {
					t.Errorf("golden fixture %q has no golden file %s", fx.Name, goldenPath)
				}
			}
		}
	}
	for _, fx := range negativeFixtures() {
		covered[fx] = true
	}

	for name := range covered {
		if !inManifest[name] {
			t.Errorf("fixture %q is referenced by tests but missing from manifest.json", name)
		}
	}
	for name := range inManifest {
		if !covered[name] {
			t.Errorf("manifest fixture %q is not referenced by any test", name)
		}
	}
}
