package matricula

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/replay"
)

func TestScraper_Parish(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	url := "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/"
	want, err := extract.Parish(url, document(t, url))
	if err != nil {
		t.Fatalf("extract parish: %v", err)
	}

	got, err := s.Parish(context.Background(), url)
	if err != nil {
		t.Fatalf("Parish() failed: %v", err)
	}

	if n := len(srv.Requests()); n != 1 {
		t.Errorf("expected 1 request, got %d: %v", n, srv.Requests())
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parish() = %+v, want %+v", got, want)
	}
}

func TestScraper_Parish_paginated(t *testing.T) {
	t.Parallel()
	srv := replay.New(t)
	s := testScraper(srv)

	url := "https://data.matricula-online.eu/de/oesterreich/wien/01-st-michael/"
	want, err := extract.Parish(url, document(t, url), document(t, url+"?page=2"))
	if err != nil {
		t.Fatalf("extract parish: %v", err)
	}

	got, err := s.Parish(context.Background(), url)
	if err != nil {
		t.Fatalf("Parish() failed: %v", err)
	}

	if n := len(srv.Requests()); n != 2 {
		t.Errorf("expected 2 requests, got %d: %v", n, srv.Requests())
	}
	if reqs := srv.Requests(); !strings.Contains(strings.Join(reqs, " "), "?page=2") {
		t.Errorf("expected a request for the second page, got %v", reqs)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parish() merged pages do not match extract.Parish()")
	}
}

// TestParishPaginationURLs_invertedRange checks that an inverted page range
// yields no URLs instead of panicking.
func TestParishPaginationURLs_invertedRange(t *testing.T) {
	t.Parallel()

	u, err := NewURL("https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/")
	if err != nil {
		t.Fatalf("NewURL: %v", err)
	}
	urls, err := parishPaginationURLs(u, 2, 0)
	if err != nil {
		t.Fatalf("parishPaginationURLs error: %v", err)
	}
	if len(urls) != 0 {
		t.Errorf("parishPaginationURLs() = %v, want no URLs", urls)
	}
}

func TestScraper_Parish_errors(t *testing.T) {
	t.Parallel()

	tests := []errCase{
		{
			name:    "invalid url host",
			url:     "https://example.com/sl/slovenia/maribor/braslovce/",
			wantErr: ErrInvalidURL,
			notErr:  ErrUnexpectedResource,
		},
		{
			name:    "wrong resource level",
			url:     "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/",
			wantErr: ErrUnexpectedResource,
			wantSub: "expected parish",
		},
		{
			name:    "unlisted url",
			url:     "https://data.matricula-online.eu/sl/slovenia/maribor/nonexistent/",
			wantErr: ErrHTTPStatus,
		},
		{
			name:    "upstream error",
			url:     "https://data.matricula-online.eu/error500/slovenia/maribor/braslovce/",
			wantErr: ErrHTTPStatus,
		},
		{
			name:    "malformed document",
			url:     "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce-bad/",
			wantSub: "extract parish",
		},
	}

	runErrCases(t, tests, func(t *testing.T, url string) error {
		parish, err := testScraper(replay.New(t)).Parish(context.Background(), url)
		if parish != nil {
			t.Errorf("Parish() returned non-nil parish on error: %+v", parish)
		}
		return err
	})
}

func TestScraper_Parish_contextCanceled(t *testing.T) {
	t.Parallel()
	s := testScraper(replay.New(t))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	parish, err := s.Parish(ctx, "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Parish() error = %v, want context.Canceled", err)
	}
	if parish != nil {
		t.Errorf("Parish() returned non-nil parish on cancelled context: %+v", parish)
	}
}
