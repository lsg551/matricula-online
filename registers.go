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
// not point to a church register, an error matching [ErrUnexpectedResource] is
// returned. Other errors may be returned for various network or parsing
// issues.
func (s *Scraper) ChurchRegisterSources(ctx context.Context, url string) ([]ImageSource, error) {
	u, err := NewURL(url)
	if err != nil {
		return nil, err
	}
	if r, err := u.Resource(); err != nil {
		return nil, err
	} else if r != URLResourceRegister {
		return nil, fmt.Errorf("invalid url: %w", &UnexpectedResourceError{Expected: URLResourceRegister, Got: r})
	}

	req, err := s.newRequest(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode}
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
// Check that Error is nil before accessing any other field (except URL).
// The caller is responsible for closing the body [io.ReadCloser] if no error
// is returned!
type Image struct {
	// URL of the image resource on the server. It is not necessarily hosted on
	// a Matricula Online server but could also be a third party, e.g., a
	// diocesan archive. This property is never empty.
	URL string
	// Error is non-nil if the image could not be downloaded. In this case,
	// all other fields except URL will be nil or zero. If Error is nil,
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

// WithConcurrency controls how many download connections are allowed to exist
// at the same time before new ones can be made. The concurrency is end-to-end,
// meaning a "download connection" starts with the HTTP request and ends when
// the response body is fully read and closed. [Scraper.ChurchRegisterImages]
// therefore never holds more than this many requests and response bodies at
// once, and starts no more download goroutines than that.
//
// Read and close [Image.Body] promptly: the timeout of the HTTP client also
// applies to reading the body.
//
// If not set, the default value is 1.
func WithConcurrency(concurrent int) ScrapeChurchRegisterImagesOption {
	return func(o *scrapeChurchRegisterImagesOptions) {
		o.concurrent = max(1, concurrent)
	}
}

// ChurchRegisterImages downloads the given image urls and yields the images
// over a channel. Use [Scraper.ChurchRegisterSources] first to obtain the
// image urls ([ImageSource]).
//
// Up to [WithConcurrency] images are downloaded at the same time. The channel
// is closed once every url has been handled.
//
// Example:
//
//	imgCh := scraper.ChurchRegisterImages(context.Background(), urls)
//
//	for img := range imgCh {
//	    if img.Error != nil {
//	        // handle error
//	        continue
//	    }
//	    if err := io.Copy(file, img.Body); err != nil {
//			img.Body.Close()
//			continue
//	    }
//	    img.Body.Close()
//	}
//
// Callers must keep receiving from the channel until it is closed, or cancel
// ctx. A worker that has downloaded an image waits for a receiver before it
// starts another download, so a caller that stops receiving without cancelling
// stalls the download. Once ctx is cancelled, the channel is closed and every
// body that was not handed over is closed by the scraper; a handed over
// [Image] remains the caller's to close.
//
// Note that a new request is only made after a previous response body has
// been read from [Image.Body] and been closed.
func (s *Scraper) ChurchRegisterImages(
	ctx context.Context,
	urls []ImageSource,
	opts ...ScrapeChurchRegisterImagesOption,
) <-chan Image {
	options := scrapeChurchRegisterImagesOptions{
		concurrent: 1,
	}
	for _, opt := range opts {
		opt(&options)
	}
	s.log.Debug("set concurrency level", "concurrent", options.concurrent)

	var (
		wg    sync.WaitGroup
		sem   = semaphore.NewWeighted(int64(options.concurrent))
		outCh = make(chan Image)
		// jobs holds the index of every image that still needs to be
		// downloaded.
		jobs = make(chan int, len(urls))
	)
	for index := range urls {
		jobs <- index
	}
	close(jobs)

	for range min(options.concurrent, len(urls)) {
		wg.Go(func() {
			for index := range jobs {
				if err := sem.Acquire(ctx, 1); err != nil {
					return // only errors if the context is cancelled
				}

				img := s.fetchImage(ctx, urls[index], index, func() { sem.Release(1) })

				select {
				case outCh <- img:
					// Handed over: from now on, the caller is responsible
					// for closing the body.
				case <-ctx.Done():
					// Nobody will receive this image.
					if img.Body != nil {
						_ = img.Body.Close()
					}
					return
				}
			}
		})
	}

	go func() {
		wg.Wait()
		close(outCh)
	}()

	return outCh
}

// fetchImage downloads the image at the given index of the register. The
// caller must hold a download slot and pass release, which gives the slot
// back: right away if the download failed, otherwise not before the body of
// the returned [Image] is closed.
func (s *Scraper) fetchImage(ctx context.Context, source ImageSource, index int, release func()) Image {
	req, err := s.newRequest(
		ctx,
		http.MethodGet,
		source.URL,
		nil,
	)
	if err != nil {
		release()
		return Image{URL: source.URL, Error: fmt.Errorf("create request: %w", err)}
	}

	resp, err := s.client.Do(req)
	if err != nil {
		release()
		return Image{URL: source.URL, Error: fmt.Errorf("fetch image: %w", err)}
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		release()
		return Image{URL: source.URL, Error: &HTTPStatusError{StatusCode: resp.StatusCode}}
	}

	return Image{
		Name:            source.Label,
		URL:             source.URL,
		Index:           index,
		ResponseHeaders: resp.Header,
		ContentLength:   resp.ContentLength,
		Body:            newReleasingReadCloser(resp.Body, release),
	}
}
