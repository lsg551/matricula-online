package matricula

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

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
