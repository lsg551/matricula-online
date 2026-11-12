package matricula

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// ImageMetadata contains metadata about a single scraped image.
//
// NOTE: The data is acquired by sending a HEAD request to the image url,
// Therefore not necessarily all fields are populated, depending on the
// server's response.
type ImageMetadata struct {
	LastModified  time.Time // Last-Modified HTTP header
	ETag          string    // ETag HTTP header
	ContentLength int64     // Content-Length HTTP header
}

// ImageMetadata sends a HEAD request to the church register's image to gather
// metadata [ImageMetadata] about the image, for example,
// its size (Content-Length).
func (s *Scraper) ImageMetadata(ctx context.Context, url string) (ImageMetadata, error) {
	// NOTE: image urls might be hosted on other servers than Matricula Online,
	// i.e., the host will be different – URL validation would fail...

	req, err := s.newRequest(ctx, http.MethodHead, url, nil)
	if err != nil {
		return ImageMetadata{}, fmt.Errorf("create HTTP request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return ImageMetadata{}, fmt.Errorf("request HEAD image data: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ImageMetadata{}, &HTTPStatusError{StatusCode: resp.StatusCode}
	}

	var meta ImageMetadata

	// try to parse the Last-Modified header, do not fail if that failed
	if lm := resp.Header.Get("Last-Modified"); lm != "" {
		if t, err := time.Parse(http.TimeFormat, lm); err != nil {
			s.log.Error("parse Last-Modified header", "value", lm, "url", url, "error", err)
		} else {
			meta.LastModified = t
		}
	} else {
		s.log.Warn("missing Last-Modified header", "url", url)
	}

	if etag := resp.Header.Get("ETag"); etag != "" {
		meta.ETag = etag
	} else {
		s.log.Warn("missing ETag header", "url", url)
	}

	if cl := resp.Header.Get("Content-Length"); cl != "" {
		var err error
		meta.ContentLength, err = strconv.ParseInt(cl, 10, 64)
		if err != nil {
			s.log.Error("parse Content-Length header", "value", cl, "url", url, "error", err)
		}
	} else {
		s.log.Warn("missing Content-Length header", "url", url)
	}

	return meta, nil
}
