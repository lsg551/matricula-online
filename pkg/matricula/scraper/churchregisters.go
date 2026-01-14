package scraper

import (
	"context"
	"errors"
	"fmt"

	"github.com/lsg551/matricula-online/pkg/matricula"
	"github.com/lsg551/matricula-online/pkg/matricula/extract"

	"github.com/gocolly/colly/v2"
)

// sourceURLs is a helper function that pre-scrapes the first page of the
// church register in order to obtain a list of all image source URLs.
// There are then used to actually download the images.
func (s *Scraper) sourceURLs(url matricula.URL) (urls []extract.ImageSource, err error) {
	c := colly.NewCollector()

	c.OnHTML("body", func(element *colly.HTMLElement) {
		sources, e := extract.SourceURLs(element.DOM)
		if e != nil {
			err = e
			return
		}
		urls = append(urls, sources...)
	})

	if e := c.Visit(url.String()); e != nil {
		return nil, fmt.Errorf("could not visit the provided URL: %w", e)
	}

	if err != nil {
		return nil, fmt.Errorf("error extracting image URLs: %v", err)
	}

	return
}

// ImageResult represents the result of downloading a single image from a
// church register.
type ImageResult struct {
	Name       string        // label of the specific page in the church register
	RequestURL matricula.URL // URL of the church register
	SourceURL  string        // URL of the image
	Data       []byte        // raw image data
	Max        int           // number of images in the church register
	Current    int           // this image's number (starting at 1)
	// Error, if any. If [ErrNoSourceURLs] is sent, expect that scraping for
	// the entire church register has failed and no more data will be sent
	// for the same church register.
	Err error
}

// ErrNoSourceURLs occurs when [scraper.sourceURLs] fails, so that no source
// URLs for a church register could be obtained, and thus no images at all can
// be downloaded.
var ErrNoSourceURLs = errors.New("failed to extract source URLs for church register")

// ChurchRegisters downloads the church registers at the provided URLs.
// It returns a channel of ImageResult, which will receive results as they
// are downloaded. The channel will be closed when all downloads are complete
// or if a fatal error occurs.
func (s *Scraper) ChurchRegister(ctx context.Context, urls ...matricula.URL) <-chan ImageResult {
	resultChan := make(chan ImageResult, 128)

	go func() {
		defer close(resultChan)
		c := colly.NewCollector(colly.Async(true))

		c.OnResponse(func(r *colly.Response) {
			name := r.Ctx.Get("name")
			max := r.Ctx.GetAny("max").(int)
			current := r.Ctx.GetAny("current").(int)
			requestURL := r.Ctx.GetAny("church-register").(matricula.URL)
			url := r.Request.URL

			resultChan <- ImageResult{
				Name:       name,
				RequestURL: requestURL,
				SourceURL:  url.String(),
				Data:       r.Body,
				Max:        max,
				Current:    current,
			}
		})

		for _, url := range urls {
			// Support cancellation between church registers
			select {
			case <-ctx.Done():
				return
			default:
			}

			sources, err := s.sourceURLs(url)
			if err != nil {
				resultChan <- ImageResult{
					RequestURL: url,
					Err:        ErrNoSourceURLs,
				}
				continue // fatal, skip this church register
			}

			max := len(sources)

			for idx, source := range sources {
				// Support cancellation between requests
				select {
				case <-ctx.Done():
					return
				default:
				}

				current := idx + 1
				reqCtx := colly.NewContext()
				reqCtx.Put("name", source.Label)
				reqCtx.Put("max", max)
				reqCtx.Put("current", current)
				reqCtx.Put("church-register", url)

				if err := c.Request("GET", source.URL, nil, reqCtx, nil); err != nil {
					resultChan <- ImageResult{
						Name:       source.Label,
						RequestURL: url,
						SourceURL:  source.URL,
						Max:        max,
						Current:    current,
						Err:        fmt.Errorf("could not visit image URL: %w", err),
					}
					continue
				}
			}
		}

		// Ensure all queued requests complete before closing channel
		c.Wait()
	}()

	return resultChan
}
