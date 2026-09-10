package util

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

// NewHTTPClient creates a new [http.Client] with the specified retry codes and
// capabilities. It is the client used by the [matricula.Scraper] by default.
//
// It configures a retryable client that retries connection errors and 5xx,
// additionally retrying HTTP status codes given in retryCodes (e.g. 403,
// which matricula-online.eu seems to use instead of 429). The transport is
// tuned for the scraper's concurrent and nested requests, and a cookie jar is
// installed.
func NewHTTPClient(logger *slog.Logger, retryCodes []int) *http.Client {
	c := retryablehttp.NewClient()
	c.Logger = logger
	c.RetryMax = 10
	c.RetryWaitMin = 5 * time.Second
	c.RetryWaitMax = 3 * time.Minute
	c.Backoff = retryablehttp.RateLimitLinearJitterBackoff
	c.CheckRetry = func(ctx context.Context, resp *http.Response, err error) (bool, error) {
		// run the default first, handles connection errors, 5xx, etc.
		shouldRetry, retryErr := retryablehttp.DefaultRetryPolicy(ctx, resp, err)
		if shouldRetry {
			return true, retryErr
		}
		if resp != nil && slices.Contains(retryCodes, resp.StatusCode) {
			return true, nil
		}
		return false, retryErr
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

	return c.StandardClient()
}
