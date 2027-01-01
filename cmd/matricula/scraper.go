package main

import (
	"context"

	"github.com/lsg551/matricula-online"
)

// NOTE: This is only needed for injecting testing dependencies...

// scraperFactoryKey is the context key under which a scraper factory can be
// installed (see [newScraper]).
type scraperFactoryKey struct{}

// scraperFactory is the signature of a scraper constructor, matching
// [matricula.NewScraper].
type scraperFactory func(...matricula.ScraperOption) *matricula.Scraper

// newScraper creates a [matricula.Scraper] used by command handlers. If a
// [scraperFactory] is present in ctx it is used instead.
func newScraper(ctx context.Context, opts ...matricula.ScraperOption) *matricula.Scraper {
	if v := ctx.Value(scraperFactoryKey{}); v != nil {
		if f, ok := v.(scraperFactory); ok && f != nil {
			return f(opts...)
		}
	}
	return matricula.NewScraper(opts...)
}
