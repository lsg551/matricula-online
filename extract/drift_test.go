//go:build drift

package extract

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/internal/util"
)

// TestDetectDrift checks the remote Matricula Online pages against the
// current extractors, WITHOUT comparing values to the committed goldens. Its
// purpose is to detect *structural* drift: did upstream change the HTML so
// that extraction now fails?
//
// This is build-tagged `drift` and is therefore NOT run by `go test ./...`.
// Run it explicitly:
//
//	go test -tags=drift ./extract -run TestDetectDrift
//
// Failures are classified into two categories:
//
//   - Transient I/O (network errors, HTTP status != 200, rate-limiting/403):
//     reported as test failures but NOT written to the report file, because
//     they say nothing about the HTML structure.
//   - Certain structural drift (page fetched fine, but extraction now fails):
//     written to build/drift-report.md, which is subsequently used in scheduled
//     workflows.
func TestDetectDrift(t *testing.T) {
	t.Parallel()

	manifest, err := loadManifest()
	if err != nil {
		t.Fatal(err)
	}

	client := util.NewHTTPClient(slog.New(slog.DiscardHandler), []int{http.StatusForbidden})
	var report []string

	for _, fx := range manifest {
		var body []byte
		resp, err := client.Get(fx.URL)
		if err != nil {
			t.Errorf("fetch %s: %v", fx.Name, err)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			// A non-200 status is either transient I/O (5xx, rate-limit) or
			// structural (a 4xx like 404/410 = page moved/removed upstream).
			// Only structural statuses result in a drift report.
			if isStructuralHTTPStatus(resp.StatusCode) {
				report = append(report, driftEntry(fx, fx.Extractor, fmt.Sprintf("http status %d", resp.StatusCode), fmt.Errorf("page responded with HTTP %d (likely moved or removed upstream)", resp.StatusCode), ""))
			}
			t.Errorf("fetch %s: http status %d", fx.Name, resp.StatusCode)
			continue
		}
		body, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Errorf("read %s: %v", fx.Name, err)
			continue
		}

		doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
		if err != nil {
			report = append(report, driftEntry(fx, "goquery parse", "parse HTML", err, ""))
			continue
		}

		if fx.Golden {
			// run the same pipeline as the golden test, but value-agnostic:
			// a non-nil error means the structure broke.
			_, err := buildGolden(t, fx, doc)
			if err != nil {
				report = append(report, driftEntry(fx, fx.Extractor, "extract", err, fx.Name+".golden.json"))
				t.Errorf("structural drift in %s: %v", fx.Name, err)
			}
			continue
		}

		// negative fixture: run its contract assertion (structure of the
		// empty / no-results page changed?)
		for _, cc := range contractCases {
			if cc.fixture != fx.Name {
				continue
			}
			err := cc.run(doc.Selection)
			if cc.wantErrAny {
				if err == nil {
					report = append(report, driftEntry(fx, cc.name, "contract "+fx.Name, fmt.Errorf("expected error, got nil"), ""))
					t.Errorf("structural drift in %s (%s): expected error, got nil", fx.Name, cc.name)
				} else if cc.wantErrNotIs != nil && errors.Is(err, cc.wantErrNotIs) {
					report = append(report, driftEntry(fx, cc.name, "contract "+fx.Name, fmt.Errorf("error matched forbidden sentinel %v", cc.wantErrNotIs), ""))
					t.Errorf("structural drift in %s (%s): %v", fx.Name, cc.name, err)
				}
			} else if !errors.Is(err, cc.wantErrIs) {
				report = append(report, driftEntry(fx, cc.name, "contract "+fx.Name, err, ""))
				t.Errorf("structural drift in %s (%s): got %v, want %v", fx.Name, cc.name, err, cc.wantErrIs)
			}
		}
	}

	if len(report) > 0 {
		if err := writeDriftReport(report); err != nil {
			t.Errorf("write drift report: %v", err)
		}
	}
}

// isStructuralHTTPStatus reports whether a non-200 HTTP status indicates
// structural drift rather than a transient I/O condition. Transient statuses
// are 5xx and rate-limit codes (403, 408, 429); everything else that is not a
// success (e.g. 404, 410, 451) usually means the page was moved or removed
// upstream (=what the drift check is supposed to detect).
func isStructuralHTTPStatus(code int) bool {
	if code == http.StatusOK {
		return false
	}
	if code >= 500 {
		return false
	}
	if code >= 400 && code < 500 {
		switch code {
		case http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests:
			return false
		}
		return true
	}
	// 3xx (redirects followed by the client) and anything else below 400
	// should not normally surface here.
	return false
}

// --- helpers for creating Markdown reports ---

// driftEntry writes one structural-drift report entry with the concrete
// fixture, extractor, failing step, root error and the corresponding golden
// file (so the issue can be debugged quickly).
func driftEntry(fx fixture, fn, step string, err error, golden string) string {
	parts := []string{
		"## " + fx.Name,
		"- URL: " + fx.URL,
	}
	if fn != "" {
		parts = append(parts, "- extractor/step: "+fn+" ("+step+")")
	}
	if err != nil {
		parts = append(parts, "- error: "+err.Error())
	}
	if golden != "" {
		parts = append(parts, "- golden: "+filepath.Join("testdata", golden))
	}
	return strings.Join(parts, "\n")
}

// writeDriftReport writes the report lines to the drift report file. The file
// only exists iff at least one *structural* drift was found; the CI workflow
// keys its issue creation on this file's presence.
//
// Tests execute with the package directory as the working directory, so the
// relative "testdata" paths above resolve correctly. The report, however, is
// written to <repo root>/build/drift-report.md (one level up from the package
// directory), where the CI workflow picks it up.
func writeDriftReport(entries []string) error {
	dir := filepath.Join("..", "build")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "drift-report.md"), []byte(strings.Join(entries, "\n\n")+"\n"), 0o644)
}
