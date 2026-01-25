package matricula

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/extract"
	"golang.org/x/sync/semaphore"
)

var (
	// ErrExtractSourceURLs occurs when [scraper.sourceURLs] fails, so that no source
	// URLs for a church register could be obtained, and thus no images at all can
	// be downloaded.
	//
	// Deprecated: remove dead code
	ErrExtractSourceURLs = errors.New("extract image source urls")
)

// ChurchRegisterSources scrapes the church register HTML and extracts the urls
// of its images via [extract.SourceURLs]. These urls point to the actual
// images on the server and can be used to download the images. (Note that the
// hosting server is not necessarily from Matricula Online, but could also be
// from a third party, e.g., a diocesan archive.)
func (s *Scraper) ChurchRegisterSources(ctx context.Context, u URL) ([]extract.ImageSource, error) {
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

// Image is a single downloaded image from a church register.
type Image struct {
	Data  []byte // image data
	Name  string // label of the specific page in the church register
	Index int    // zero-based index of the current image
	Url   string // Direct URL of the image on the server
	// HTTP response headers for the image request; may be nil if the request
	// failed before receiving a response.
	ResponseHeaders http.Header
}

type ImageErr struct {
	Url string
	Err error
}

func (e ImageErr) Error() string {
	return e.Err.Error()
}

// ChurchRegisterImages downloads all images of the given urls.
func (s *Scraper) ChurchRegisterImages(ctx context.Context, urls []extract.ImageSource) (<-chan Image, <-chan ImageErr) {

	var (
		wg    sync.WaitGroup
		sem   = semaphore.NewWeighted(8) // limit concurrent requests
		out   = make(chan Image, len(urls))
		errCh = make(chan ImageErr, len(urls))
	)

	// TODO: re-queue failed downloads
	// BUG: one image failed with: download image "…": read image data: unexpected EOF

	for i, item := range urls {
		wg.Add(1)
		go func(source extract.ImageSource, index int) {
			defer wg.Done()

			select {
			case <-ctx.Done():
				return
			default:
			}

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
				errCh <- ImageErr{Url: source.URL, Err: fmt.Errorf("create request: %w", err)}
				return
			}

			resp, err := s.client.Do(req)
			if err != nil {
				errCh <- ImageErr{Url: source.URL, Err: fmt.Errorf("fetch image: %w", err)}
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				errCh <- ImageErr{Url: source.URL, Err: fmt.Errorf("http status: %d", resp.StatusCode)}
				return
			}

			data, err := io.ReadAll(resp.Body)
			if err != nil {
				errCh <- ImageErr{Url: source.URL, Err: fmt.Errorf("read image data: %w", err)}
				return
			}

			out <- Image{
				Name:            source.Label,
				Url:             source.URL,
				Index:           index + 1,
				Data:            data,
				ResponseHeaders: resp.Header,
			}
		}(item, i)
	}

	go func() {
		wg.Wait()
		close(out)
		close(errCh)
	}()

	return out, errCh
}

// This methods combines [ChurchRegisterImages] and [ChurchRegisterSources] in one call.
// func (s *Scraper) ChurchRegister(ctx context.Context, u URL) (<-chan Image, error) {}
