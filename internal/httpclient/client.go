// Package httpclient builds a customised HTTP client used for scraping
// Matricula Online. This includes retrying behaviour and a client tuned for
// concurrent and nested requests, with support for observing retries.
package httpclient

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"golang.org/x/net/publicsuffix"
)

// Option configures [New].
type Option func(*clientConfig)

type clientConfig struct {
	retryStatus  RetryStatusFunc
	retryWaitMin time.Duration
	retryWaitMax time.Duration
	retryMax     int
}

// WithRetryStatus reports requests that are backing off before a retry. The
// callback receives the current retry state and is only called when that state
// changes.
func WithRetryStatus(f RetryStatusFunc) Option {
	return func(c *clientConfig) { c.retryStatus = f }
}

// WithRetryBackoff overrides the retry policy (maximum number of retries and
// the wait bounds). It exists mainly for tests, which should not wait seconds.
func WithRetryBackoff(retries int, minWait, maxWait time.Duration) Option {
	return func(c *clientConfig) {
		c.retryMax = retries
		c.retryWaitMin = minWait
		c.retryWaitMax = maxWait
	}
}

// defaultRetryCodes are retried in addition to connection errors and 5xx.
// Matricula Online seems to use 403 instead of 429 for rate limiting.
var defaultRetryCodes = []int{http.StatusForbidden}

// New creates a new [http.Client] with the scraper's defaults: a
// retryable client that also retries the [defaultRetryCodes], a transport tuned
// for concurrent and nested requests, and a cookie jar.
func New(logger *slog.Logger, opts ...Option) *http.Client {
	var cfg clientConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	var tracker *retryTracker
	if cfg.retryStatus != nil {
		tracker = &retryTracker{notify: cfg.retryStatus}
	}

	c := retryablehttp.NewClient()
	c.Logger = logger
	c.RetryMax = 10
	c.RetryWaitMin = 5 * time.Second
	c.RetryWaitMax = 3 * time.Minute
	if cfg.retryMax > 0 {
		c.RetryMax = cfg.retryMax
	}
	if cfg.retryWaitMin > 0 {
		c.RetryWaitMin = cfg.retryWaitMin
	}
	if cfg.retryWaitMax > 0 {
		c.RetryWaitMax = cfg.retryWaitMax
	}
	c.Backoff = retryablehttp.RateLimitLinearJitterBackoff
	c.CheckRetry = func(ctx context.Context, resp *http.Response, err error) (bool, error) {
		// run the default first, handles connection errors, 5xx, etc.
		shouldRetry, retryErr := retryablehttp.DefaultRetryPolicy(ctx, resp, err)
		if !shouldRetry {
			shouldRetry = resp != nil && slices.Contains(defaultRetryCodes, resp.StatusCode)
		}
		if shouldRetry && tracker != nil {
			// statusTransport tagged the request with an id, which survives all
			// retry attempts and redirects.
			if id, ok := ctx.Value(retryIDKey{}).(retryID); ok {
				tracker.start(id, retryReason(resp, err))
			}
		}
		return shouldRetry, retryErr
	}

	// Fetching the first search page presumably causes the server to load
	// the entire search index, which may take a few seconds to complete.
	// Without an increased timeout, the scraper sometimes times out.
	// Images are also slow, like *really* slow.
	c.HTTPClient.Timeout = time.Duration(60) * time.Second

	// tweak the underlying transport *before* StandardClient wraps it.
	if tr, ok := c.HTTPClient.Transport.(*http.Transport); ok {
		clone := tr.Clone()

		// Settings for concurrent connections.
		//
		// The scraper's methods may run many concurrent requests. These also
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

		c.HTTPClient.Transport = clone
	} else {
		logger.Error("get http transport")
	}

	// --- cookie handling ---
	jar, err := cookiejar.New(&cookiejar.Options{
		PublicSuffixList: publicsuffix.List,
	})
	if err != nil {
		panic(err)
	}
	c.HTTPClient.Jar = jar

	client := c.StandardClient()
	if tracker != nil {
		// WithRetryStatus wraps the *retryable* transport, so one RoundTrip
		// covers all attempts of a logical request.
		client.Transport = &statusTransport{next: client.Transport, tracker: tracker}
	}
	client.Transport = &userAgentTransport{next: client.Transport, userAgent: defaultUserAgent()}
	return client
}
