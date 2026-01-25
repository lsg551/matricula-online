package matricula

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gocolly/colly/v2"
	"github.com/lsg551/matricula-online/internal/config"
	"github.com/lsg551/matricula-online/internal/scraper"
)

// ScraperOptions allows users to customize the behavior of the [Scraper].
// Use [NewScraper] to create a new [Scraper] with the desired options.
type ScraperOptions struct {
	Logger           *slog.Logger            // Optional custom logger. If nil, logs are discarded.
	DefaultCollector func() *colly.Collector // Optional function to customize the default Colly collector.
}

// Scraper is the central entity for scraping operations.
type Scraper struct {
	log              *slog.Logger
	userCollyFactory func() *colly.Collector
	client           *http.Client
}

// Create a new [Scraper] with the given options.
func NewScraper(options *ScraperOptions) *Scraper {
	var logger *slog.Logger
	if options != nil && options.Logger != nil {
		logger = options.Logger
	} else {
		logger = slog.New(slog.DiscardHandler)
	}

	return &Scraper{
		log:              logger,
		userCollyFactory: options.DefaultCollector,
		client: scraper.NewClient(&scraper.ClientOptions{
			Logger: logger,
		}),
	}
}

func (s *Scraper) newDefaultCollector() *colly.Collector {
	if s.userCollyFactory != nil {
		return s.userCollyFactory()
	}

	c := colly.NewCollector(
		colly.Async(true),
	)
	c.UserAgent = fmt.Sprintf("matricula-online-scraper/%s", config.Version)
	c.Limit(&colly.LimitRule{DomainGlob: "*", Parallelism: 4})
	return c
}
