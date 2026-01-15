package matricula

import (
	"log/slog"
)

type ScraperOptions struct {
	Logger *slog.Logger
}

type Scraper struct {
	log *slog.Logger
}

func NewScraper(options *ScraperOptions) *Scraper {
	var logger *slog.Logger
	if options != nil && options.Logger != nil {
		logger = options.Logger
	} else {
		logger = slog.Default()
	}

	return &Scraper{
		log: logger,
	}
}
