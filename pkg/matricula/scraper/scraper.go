package scraper

import (
	"log/slog"
)

type Options struct {
	Logger *slog.Logger
}

type Scraper struct {
	log *slog.Logger
}

func New(options *Options) *Scraper {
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
