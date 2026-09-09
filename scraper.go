package matricula

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/internal/util"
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
		s.client = util.NewHTTPClient(s.log, []int{
			// http.StatusTooManyRequests, // 429 - automatically handled
			http.StatusForbidden, // 403 - seems like upstream uses this instead of 429
		})
	}

	return s
}

// fetchHTML is a helper that fetches the page at the given URL and returns it
// as a parsed [goquery.Document]. If the request failed, including non-200
// status codes, the error is returned.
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

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http status %d", resp.StatusCode)
	}

	html, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	return html, nil
}
