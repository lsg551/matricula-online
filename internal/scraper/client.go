package scraper

import (
	"log/slog"
	"net/http"

	"github.com/hashicorp/go-retryablehttp"
)

type ClientOptions struct {
	Logger *slog.Logger
}

func NewClient(o *ClientOptions) *http.Client {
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
