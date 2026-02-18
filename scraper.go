package matricula

import (
	"log/slog"
	"net/http"

	"github.com/gocolly/colly/v2"
	"github.com/hashicorp/go-retryablehttp"
)

// ScraperOptions allows users to customize the behavior of the [Scraper].
// Use [NewScraper] to create a new [Scraper] with the desired options.
type ScraperOptions struct {
	// Logger is used for logging scraper activities. If nil, a no-op logger
	// [slog.DiscardHandler] is used.
	Logger *slog.Logger
	// Optional function to customize the default Colly collector.
	// Deprecated: Colly will be replaced with a custom http client.
	DefaultCollector func() *colly.Collector
}

// Scraper is the central entity for scraping operations.
type Scraper struct {
	log *slog.Logger
	// Deprecated: Colly will be replaced with a custom http client.
	userCollyFactory func() *colly.Collector
	// client is the http client used for making requests.
	client *http.Client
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
		client: defaultHttpClient(&httpClientOptions{
			Logger: logger,
		}),
	}
}

type httpClientOptions struct {
	// Logger will be used by the http client.
	Logger *slog.Logger
}

// defaultHttpClient creates a new [http.Client] with retry capabilities and the
// specified options [httpClientOptions].
func defaultHttpClient(o *httpClientOptions) *http.Client {
	c := retryablehttp.NewClient()

	if o != nil && o.Logger != nil {
		c.Logger = o.Logger
	}

	// Tweak the underlying transport before StandardClient wraps it.
	if tr, ok := c.HTTPClient.Transport.(*http.Transport); ok {
		clone := tr.Clone()
		clone.MaxIdleConnsPerHost = 100
		c.HTTPClient.Transport = clone
	} else {
		o.Logger.Error("get http transport")
	}

	client := c.StandardClient()

	return client
}
