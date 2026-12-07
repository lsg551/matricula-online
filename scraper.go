package matricula

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/internal/util"
)

// ErrHTTPStatus indicates that the server responded with an unexpected HTTP
// status code. Use [HTTPStatusError] to access the code.
var ErrHTTPStatus = errors.New("unexpected HTTP status")

// HTTPStatusError is returned when the server responds with an unexpected HTTP
// status code. It matches [ErrHTTPStatus] via [errors.Is].
type HTTPStatusError struct{ StatusCode int }

func (e *HTTPStatusError) Error() string { return fmt.Sprintf("http status %d", e.StatusCode) }

// Is lets [errors.Is] treat this as [ErrHTTPStatus].
func (e *HTTPStatusError) Is(target error) bool { return target == ErrHTTPStatus }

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

// WithBaseURL allows to override the scheme and host of outgoing requests to
// the given base URL, instead of the default [DefaultBaseURL]. Path and query
// of the original Matricula Online URLs are preserved. It has no effect if
// [url.Parse] determines the base URL to be invalid.
func WithBaseURL(base string) ScraperOption {
	return func(s *Scraper) {
		if u, err := url.Parse(base); err == nil && u.IsAbs() && u.Host != "" {
			s.baseURL = u
		}
	}
}

// Scraper is the central entity for scraping operations.
type Scraper struct {
	log *slog.Logger
	// client is the http client used for making requests.
	client *http.Client
	// baseURL, if set, is used to rewrite the scheme and host of outgoing
	// requests (see [WithBaseURL]).
	baseURL *url.URL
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

// newRequest creates an HTTP request and, if [Scraper.baseURL] is configured,
// rewrites its scheme and host so that the request is sent to the base URL
// instead of the original target.
func (s *Scraper) newRequest(ctx context.Context, method, target string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if s.baseURL != nil {
		u := *req.URL
		u.Scheme = s.baseURL.Scheme
		u.Host = s.baseURL.Host
		req.URL = &u
	}
	return req, nil
}

// fetchHTML is a helper that fetches the page at the given URL and returns it
// as a parsed [goquery.Document]. If the request failed, including non-200
// status codes, the error is returned.
func (s *Scraper) fetchHTML(ctx context.Context, url string) (*goquery.Document, error) {
	req, err := s.newRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode}
	}

	html, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	return html, nil
}
