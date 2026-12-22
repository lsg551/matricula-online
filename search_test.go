package matricula

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

// htmlScraper returns a scraper whose requests all receive the given HTML page.
func htmlScraper(t *testing.T, page string) *Scraper {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, page)
	}))
	t.Cleanup(srv.Close)
	return NewScraper(WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
}

const (
	// searchURL and searchURL2 are the query the scraper builds for a search
	// without options and its second page (see [NewSearchURL]).
	searchURL  = "https://data.matricula-online.eu/en/suchen/?date_range=1500%2C2000&diocese=&place="
	searchURL2 = "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000&page=2"
)

func TestScraper_SearchResults(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	res1, errs1 := extract.SearchResults(document(t, searchURL).Selection)
	res2, errs2 := extract.SearchResults(document(t, searchURL2).Selection)
	if len(errs1)+len(errs2) > 0 {
		t.Fatalf("unexpected extraction errors: %v, %v", errs1, errs2)
	}
	yield, err := extract.SearchMetadata(document(t, searchURL).Selection)
	if err != nil {
		t.Fatalf("extract search metadata: %v", err)
	}

	want := make([]SearchEntry, 0, len(res1)+len(res2))
	for _, e := range append(res1, res2...) {
		want = append(want, *e)
	}

	var (
		got    []SearchEntry
		gotErr error
	)
	for res := range s.SearchResults(context.Background()) {
		if res.Error != nil {
			gotErr = res.Error
			continue
		}
		if res.Total != yield.Results {
			t.Errorf("result Total = %d, want %d", res.Total, yield.Results)
		}
		got = append(got, *res.Result)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("results do not match extract.SearchResults() (got %d, want %d)", len(got), len(want))
	}
	// page 3 is not recorded: the walk must terminate with an HTTP error
	if !errors.Is(gotErr, ErrHTTPStatus) {
		t.Errorf("terminating error = %v, want errors.Is %v", gotErr, ErrHTTPStatus)
	}
}

func TestScraper_SearchResults_noResults(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	var got []SearchResult
	for res := range s.SearchResults(context.Background(), WithPlace("abcdefg")) {
		got = append(got, res)
	}
	if len(got) != 0 {
		t.Errorf("results = %+v, want none for an empty search", got)
	}
}

// TestScraper_SearchResults_metadataError checks that an unreadable search
// page headline yields one ErrSearchPage error item while the results on that
// page are still yielded (the total is simply unknown).
func TestScraper_SearchResults_metadataError(t *testing.T) {
	t.Parallel()

	const resultRow = `<a href="/en/deutschland/muenster/alpen-st-ulrich/">
		<strong>1</strong>
		<span class="text-primary">Alpen</span>
		<span class="text-muted">Deutschland • Münster</span>
	</a>`
	// The headline div.search h4 is missing, but the result rows are valid.
	page := `<html><body><div class="results">` + resultRow + `</div></body></html>`
	s := htmlScraper(t, page)

	var (
		got  []*SearchEntry
		errs []error
	)
	for res := range s.SearchResults(context.Background()) {
		if res.Error != nil {
			errs = append(errs, res.Error)
			continue
		}
		got = append(got, res.Result)
	}
	if len(errs) != 1 || !errors.Is(errs[0], ErrSearchPage) {
		t.Errorf("errors = %v, want exactly one matching ErrSearchPage", errs)
	}
	if len(got) != 1 || got[0].Name != "Alpen" {
		t.Errorf("results = %+v, want the parsed result despite the metadata error", got)
	}
}

// TestScraper_SearchResults_driftIsNotNoResults checks that a page whose
// headline reports hits but whose result rows cannot be extracted yields
// ErrSearchPage instead of being reported as an empty search.
func TestScraper_SearchResults_driftIsNotNoResults(t *testing.T) {
	t.Parallel()

	// extract.SearchResults sees an <h3> but no result rows and returns its
	// "no results" sentinel; the headline still says there are 42 hits.
	const page = `<html><body><div class="search"><h3>Search not successful</h3><h4>42 hits</h4></div></body></html>`
	s := htmlScraper(t, page)

	var items []SearchResult
	for res := range s.SearchResults(context.Background()) {
		items = append(items, res)
	}
	if len(items) != 1 {
		t.Fatalf("results = %+v, want exactly one error item", items)
	}
	if !errors.Is(items[0].Error, ErrSearchPage) {
		t.Errorf("error = %v, want errors.Is %v", items[0].Error, ErrSearchPage)
	}
	if items[0].Result != nil {
		t.Errorf("error item carries a result: %+v", items[0].Result)
	}
}

func TestScraper_SearchResults_error(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	var gotErr error
	for res := range s.SearchResults(context.Background(), WithPlace("zzz-unlisted")) {
		if res.Error != nil {
			gotErr = res.Error
		}
	}
	if !errors.Is(gotErr, ErrHTTPStatus) {
		t.Errorf("error = %v, want errors.Is %v", gotErr, ErrHTTPStatus)
	}
}

func TestScraper_SearchResults_contextCanceled(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var results []SearchResult
	for res := range s.SearchResults(ctx) {
		results = append(results, res)
	}
	if len(results) != 0 {
		t.Errorf("results = %+v, want none on a cancelled context", results)
	}
	if got := len(srv.Requests()); got != 0 {
		t.Errorf("requests = %d, want 0 on a cancelled context", got)
	}
}

// TestScraper_SearchResults_cancelMidPage checks that cancelling while
// consuming results stops the iteration promptly, without draining the rest of
// the current page.
func TestScraper_SearchResults_cancelMidPage(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	for range s.SearchResults(ctx) {
		n++
		cancel() // cancel from inside the consumer
	}
	if n != 1 {
		t.Errorf("consumed %d results after cancellation, want 1", n)
	}
}

// TestScraper_SearchResults_earlyBreak checks that breaking out of the range
// loop stops the lazy iterator without fetching the next page.
func TestScraper_SearchResults_earlyBreak(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	var first SearchResult
	found := false
	for res := range s.SearchResults(context.Background()) {
		first = res
		found = true
		break
	}
	if !found || first.Error != nil {
		t.Fatalf("first result = %+v, want a search entry", first)
	}
	if got := len(srv.Requests()); got != 1 {
		t.Errorf("requests = %d, want 1 (only the first page was fetched)", got)
	}
}
