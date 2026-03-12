package matricula

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/PuerkitoBio/goquery"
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
	// Optional timeout for HTTP requests.
	// If zero, a default timeout will be used.
	HTTPClientTimeout time.Duration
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
			Logger:  logger,
			Timeout: options.HTTPClientTimeout,
		}),
	}
}

type httpClientOptions struct {
	Logger  *slog.Logger  // Logger will be used by the http client.
	Timeout time.Duration // Timeout for HTTP requests. If zero, a default timeout will be used.
}

// defaultHttpClient creates a new [http.Client] with retry capabilities and the
// specified options [httpClientOptions].
func defaultHttpClient(options *httpClientOptions) *http.Client {
	client := retryablehttp.NewClient()

	if options.Logger != nil {
		client.Logger = options.Logger
	}
	if options.Timeout != 0 {
		client.HTTPClient.Timeout = options.Timeout
	}

	// Tweak the underlying transport before StandardClient wraps it.
	if tr, ok := client.HTTPClient.Transport.(*http.Transport); ok {
		clone := tr.Clone()

		// Settings for concurrent connections.
		//
		// The scraper's methods may run many concurrent requests. Thes also
		// may be nested and looped, causing hard to control and intransparent
		// concurrency. These settings set a hard cap in the underlying shared
		// HTTP client's transport.
		//
		// Although it seems like all scraper methods connect to the same host
		// (matricula-online.eu), some images are actually stored on third-party
		// hosts, so account for that as well.

		// TODO: these settings may need to be tweaked further or made configurable

		clone.MaxConnsPerHost = 50
		clone.MaxIdleConnsPerHost = 20
		clone.MaxIdleConns = 100

		client.HTTPClient.Transport = clone
	} else {
		options.Logger.Error("get http transport")
	}

	return client.StandardClient()
}

// fetchHTML fetches the page at the given URL and returns it as a
// [goquery.Document].
func (s *Scraper) fetchHTML(ctx context.Context, url string) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	html, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	return html, nil
}
