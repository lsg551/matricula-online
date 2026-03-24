package matricula

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/hashicorp/go-retryablehttp"
)

type ScraperOption func(*Scraper)

// WithLogger allows users to provide a logger for the [Scraper].
// If not provided, a no-op logger [slog.DiscardHandler] is used instead.
func WithLogger(l *slog.Logger) ScraperOption {
	return func(s *Scraper) {
		s.log = l
	}
}

// WithHTTPClient sets a custom [http.Client] used by the [Scraper].
//
// This is generally not necessary, as [Scraper] already uses a fine-tuned
// retryable client. Setting a custom one overrides the default one.
func WithHTTPClient(c http.Client) ScraperOption {
	return func(s *Scraper) {
		s.client = &c
	}
}

// Scraper is the central entity for scraping operations.
type Scraper struct {
	log *slog.Logger
	// client is the http client used for making requests.
	client *http.Client
}

// NewScraper creates a new [Scraper] with the given options.
func NewScraper(opts ...ScraperOption) *Scraper {
	s := &Scraper{}
	for _, opt := range opts {
		opt(s)
	}

	// supply defaults
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	s.log = s.log.With("component", "scraper")
	if s.client == nil {
		s.client = defaultHttpClient(s.log)
	}

	return s
}

// defaultHttpClient creates a new [http.Client] with retry capabilities and the
// specified options [httpClientOptions].
func defaultHttpClient(logger *slog.Logger) *http.Client {
	client := retryablehttp.NewClient()
	client.Logger = logger

	// client.RequestLogHook = // internally already has a log for this

	client.ResponseLogHook = func(l retryablehttp.Logger, r *http.Response) {
		if r.StatusCode >= 400 && r.StatusCode < 600 {
			logger.Error("received response",
				"url", r.Request.URL.String(),
				"status", r.StatusCode,
			)
		} else {
			logger.Debug("received response",
				"url", r.Request.URL.String(),
				"status", r.StatusCode,
				"content_length", r.ContentLength,
			)
		}
	}

	// NOTE: Fetching the first search page presumably causes the server to load
	// the entire search index, which may take a few seconds to complete.
	// Without an increased timeout, the scraper sometimes times out.
	// Images are also slow.
	client.HTTPClient.Timeout = time.Duration(60) * time.Second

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
		logger.Error("get http transport")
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
