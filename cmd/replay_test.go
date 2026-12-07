package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/replay"
)

// The command tests drive the real CLI via [run] against the recorded responses
// in [replay], with the scraper pointed at the replay server through
// [scraperFactoryKey].

const (
	registerURL = "https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/?pg=1"
	parishURL   = "https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/"
	imageURL    = "http://hosted-images.matricula-online.eu/images/matricula/NAS_Matricula_Online/Hoebersdorf/Hoebersdorf_01-01/Hoebersdorf_01-01_1784_1807_9936_01-Einband_0001.jpg"
	searchURL   = "https://data.matricula-online.eu/en/suchen/?date_range=1500%2C2000&diocese=&place="
	searchURL2  = "https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000&page=2"
)

// withReplayScraper returns ctx carrying a scraper factory that points the
// scraper at the replay server.
func withReplayScraper(ctx context.Context, srv *replay.Server) context.Context {
	factory := scraperFactory(func(opts ...matricula.ScraperOption) *matricula.Scraper {
		opts = append(opts,
			matricula.WithBaseURL(srv.URL),
			matricula.WithHTTPClient(*srv.Client()),
		)
		return matricula.NewScraper(opts...)
	})
	return context.WithValue(ctx, scraperFactoryKey{}, factory)
}

// fixtureDoc parses the recorded response body for the given URL.
func fixtureDoc(t *testing.T, url string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(replay.Body(t, url)))
	if err != nil {
		t.Fatalf("parse cassette body for %s: %v", url, err)
	}
	return doc
}
