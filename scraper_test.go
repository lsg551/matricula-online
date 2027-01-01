package matricula

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/internal/replay"
)

// The scraper is tested black-box against recorded upstream responses
// ("cassettes") served by [replay]. Expected values are computed with the
// public extract functions, so these tests cover the scraper layer (fetching,
// URL validation, pagination orchestration), not parsing.
//
// Refresh the recorded responses with:
//
//	go test . -update         # HTML cassettes
//	go test . -update-images  # image cassettes (downscaled)

const imageURL = "http://hosted-images.matricula-online.eu/images/matricula/NAS_Matricula_Online/Hoebersdorf/Hoebersdorf_01-01/Hoebersdorf_01-01_1784_1807_9936_01-Einband_0001.jpg"

var (
	updateHTML   = flag.Bool("update", false, "re-fetch HTML cassette bodies from upstream")
	updateImages = flag.Bool("update-images", false, "re-fetch and downscale image cassette bodies")
)

func TestMain(m *testing.M) {
	flag.Parse()
	if *updateHTML {
		if err := replay.Update(); err != nil {
			fmt.Fprintln(os.Stderr, "update cassettes:", err)
			os.Exit(1)
		}
	}
	if *updateImages {
		if err := replay.UpdateImages(); err != nil {
			fmt.Fprintln(os.Stderr, "update image cassettes:", err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// testScraper returns a scraper whose requests are served by the replay server.
func testScraper(srv *replay.Server) *Scraper {
	return NewScraper(
		WithBaseURL(srv.URL),
		WithHTTPClient(srv.Client()),
	)
}

// TestWithHTTPClient checks that a custom client is installed and that a nil
// client leaves the default one in place.
func TestWithHTTPClient(t *testing.T) {
	t.Parallel()

	custom := &http.Client{}
	if got := NewScraper(WithHTTPClient(custom)); got.client != custom {
		t.Error("NewScraper(WithHTTPClient(custom)) did not install the custom client")
	}

	def := NewScraper(WithHTTPClient(nil))
	if def.client == nil {
		t.Fatal("NewScraper(WithHTTPClient(nil)) left the scraper without an HTTP client")
	}
	if def.client == custom {
		t.Error("NewScraper(WithHTTPClient(nil)) installed a custom client")
	}
}

// statusTransport is an [http.RoundTripper] that answers every request with
// the same status code and an empty body.
type statusTransport struct {
	status int
}

func (tr statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: tr.status,
		Header:     make(http.Header),
		Body:       http.NoBody,
		Request:    req,
	}, nil
}

// TestScraper_fetchHTML_status checks that only HTTP 200 counts as a page.
// Every other status, also a 2xx or 3xx one, must be reported as
// [ErrHTTPStatus] instead of being parsed as an empty page.
func TestScraper_fetchHTML_status(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		ok     bool
	}{
		{name: "ok", status: http.StatusOK, ok: true},
		{name: "no content", status: http.StatusNoContent},
		{name: "partial content", status: http.StatusPartialContent},
		{name: "redirect without target", status: http.StatusFound},
		{name: "not found", status: http.StatusNotFound},
		{name: "server error", status: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := &http.Client{Transport: statusTransport{status: tt.status}}
			doc, err := NewScraper(WithHTTPClient(client)).fetchHTML(context.Background(), registerURL)

			if tt.ok {
				if err != nil {
					t.Fatalf("fetchHTML() failed: %v", err)
				}
				if doc == nil {
					t.Fatal("fetchHTML() returned no document")
				}
				return
			}

			if !errors.Is(err, ErrHTTPStatus) {
				t.Fatalf("fetchHTML() error = %v, want errors.Is %v", err, ErrHTTPStatus)
			}
			var statusErr *HTTPStatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("fetchHTML() error = %v, want a *HTTPStatusError", err)
			}
			if statusErr.StatusCode != tt.status {
				t.Errorf("HTTPStatusError.StatusCode = %d, want %d", statusErr.StatusCode, tt.status)
			}
			if doc != nil {
				t.Error("fetchHTML() returned a document together with an error")
			}
		})
	}
}

// document parses the recorded response body for the given URL.
func document(t *testing.T, url string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(replay.Body(t, url)))
	if err != nil {
		t.Fatalf("parse cassette body for %s: %v", url, err)
	}
	return doc
}

// errCase is a row in a method's error-path table.
type errCase struct {
	name    string
	url     string
	wantErr error  // matched with errors.Is, when set
	wantSub string // matched as a substring, when set
	notErr  error  // must not match with errors.Is, when set
}

// runErrCases runs each case and asserts the shared error contract: fn must
// return an error matching wantErr/wantSub and not matching notErr. fn is
// called with the subtest's *testing.T so it can create its own replay server
// and assert on the result.
func runErrCases(t *testing.T, cases []errCase, fn func(t *testing.T, url string) error) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := fn(t, tt.url)
			if err == nil {
				t.Fatal("expected an error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want errors.Is %v", err, tt.wantErr)
			}
			if tt.wantSub != "" && !strings.Contains(err.Error(), tt.wantSub) {
				t.Errorf("error = %v, want substring %q", err, tt.wantSub)
			}
			if tt.notErr != nil && errors.Is(err, tt.notErr) {
				t.Errorf("error = %v, must not match %v", err, tt.notErr)
			}
		})
	}
}
