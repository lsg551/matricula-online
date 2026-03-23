package matricula

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/extract"
	"golang.org/x/sync/semaphore"
)

// ChurchRegisterSources scrapes the church register HTML and extracts the urls
// of its images via [extract.SourceURLs]. These urls point to the actual
// images on the server and can be used to download the images. (Note that the
// hosting server is not necessarily from Matricula Online, but could also be
// from a third party, e.g., a diocesan archive.)
//
// Example:
//
//	url := "https://data.matricula-online.eu/en/deutschland/dresden/chemnitz/01/"
//	srcs, err := scraper.ChurchRegisterSources(context.Background(), url)
//
// If url is not valid, [ErrInvalidURL] is returned. If url is valid but does
// not point to a church register, another untyped error is returned. Other
// errors may be returned for various network or parsing issues.
func (s *Scraper) ChurchRegisterSources(ctx context.Context, url string) ([]extract.ImageSource, error) {
	u, err := NewURL(url)
	if err != nil {
		return nil, err
	}
	if r, err := u.Resource(); err != nil {
		return nil, err
	} else if r != UrlResourceRegister {
		return nil, fmt.Errorf("invalid url: expected church register, got %s", r)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		"GET",
		u.String(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http status %d", resp.StatusCode)
	}

	html, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	sources, err := extract.SourceURLs(html.Selection)
	if err != nil {
		return nil, fmt.Errorf("extract source urls: %w", err)
	}

	return sources, nil
}

// Image is a single downloaded image from a church register. It contains the
// actual image data as well as some metadata.
//
// Check that Error is nil before accessing any other field (except Url).
type Image struct {
	// Url of the image resource on the server. Must not necessarily be a
	// Matrucula Online server, but could also be a third party, e.g.,
	// a diocesan archive. This is property is never nil.
	Url string
	// Error is non-nil if the image could not be downloaded. In this case,
	// all other fields except Url will be nil or zero. If Error is nil,
	// the image was downloaded successfully.
	Error error

	// Name is the human-readable label of the image, e.g., the title of the
	// specific page in the web viewer.
	Name string
	// Index is a zero-based index of the current image in the church register.
	Index int
	// ResponseHeaders contains the HTTP response headers for the image request;
	// may be nil if the request failed before receiving a response.
	ResponseHeaders http.Header
	// Body contains the image data. It is the caller's responsibility to close
	// this reader after consuming the data.
	Body io.ReadCloser
	// ContentLength is the size of the image in bytes, as reported by the
	// server. Note that this value may be -1 if the value is unknown.
	ContentLength int64
}

type scrapeChurchRegisterImagesOptions struct {
	concurrent int
}

type ScrapeChurchRegisterImagesOption func(*scrapeChurchRegisterImagesOptions)

func WithConcurrency(concurrent int) ScrapeChurchRegisterImagesOption {
	return func(o *scrapeChurchRegisterImagesOptions) {
		o.concurrent = max(1, concurrent)
	}
}

// ChurchRegisterImages downloads the given image urls and yields the image data
// over a channel containing [Image]s.
//
// Use [Scraper.ChurchRegisterSources] first to obtain the image urls
// [extract.ImageSource].
func (s *Scraper) ChurchRegisterImages(
	ctx context.Context,
	urls []extract.ImageSource,
	opts ...ScrapeChurchRegisterImagesOption,
) <-chan Image {
	options := scrapeChurchRegisterImagesOptions{
		concurrent: 1,
	}
	for _, opt := range opts {
		opt(&options)
	}

	// Ensure that the semaphore and the buffered channel have the same size; if
	// the size of the buffered channel is less than the semaphore, it risks
	// timeouts when the caller is slow to complete reading the responde body.
	// If that still doesn't work, use callbacks instead.
	s.log.Debug("set concurrency level", "concurrent_requests", options.concurrent)

	var (
		wg    sync.WaitGroup
		sem   = semaphore.NewWeighted(int64(options.concurrent))
		outCh = make(chan Image, options.concurrent)
	)

	for index, source := range urls {
		wg.Go(func() {
			if err := sem.Acquire(ctx, 1); err != nil {
				return // only errors if the context is cancelled
			}
			defer sem.Release(1)

			req, err := http.NewRequestWithContext(
				ctx,
				"GET",
				source.URL,
				nil,
			)
			if err != nil {
				outCh <- Image{Url: source.URL, Error: fmt.Errorf("create request: %w", err)}
				return
			}

			resp, err := s.client.Do(req)
			if err != nil {
				outCh <- Image{Url: source.URL, Error: fmt.Errorf("fetch image: %w", err)}
				return
			}

			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				outCh <- Image{Url: source.URL, Error: fmt.Errorf("http status: %d", resp.StatusCode)}
				return
			}

			outCh <- Image{
				Name:            source.Label,
				Url:             source.URL,
				Index:           index + 1,
				ResponseHeaders: resp.Header,
				ContentLength:   resp.ContentLength,
				Body:            resp.Body,
			}
		})
	}

	go func() {
		wg.Wait()
		close(outCh)
	}()

	return outCh
}
