package matricula

import (
	"context"
	"fmt"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
	"golang.org/x/sync/errgroup"
)

// BUG: some parishes, like Status Animarum, have PAGINATED TABLES TOO,
// see https://data.matricula-online.eu/de//deutschland/muenster/0-status-animarum/?page=1
// this is not yet supported

// parishPaginationUrls generates the URLs for the paginated church register
// listing of a parish, given the start and end page numbers (both inclusive).
func parishPaginationUrls(parish URL, start, stop int) ([]string, error) {
	urls := make([]string, 0, stop-start+1)
	for page := start; page <= stop; page++ {
		u, err := NewParishPaginationUrl(parish, uint8(page))
		if err != nil {
			return nil, err
		}
		urls = append(urls, u)
	}
	return urls, nil
}

func (s *Scraper) fetchParish(ctx context.Context, urls ...string) ([]*goquery.Document, error) {
	g, ctx := errgroup.WithContext(ctx)
	docs := make([]*goquery.Document, len(urls))

	// I've seen one (!) pagination so far, with 5 pages, so in the rare case of
	// a pagination, scrape every page concurrently
	g.SetLimit(10)

	for i, url := range urls {
		g.Go(func() error {
			html, err := s.fetchHTML(ctx, url)
			if err != nil {
				return fmt.Errorf("fetch parish %s: %w", url, err)
			}
			docs[i] = html
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return docs, nil
}

// Parish scrapes a parish page by its URL and returns the parish metadata,
// its church registers, its coordinates etc. (see [Parish] for details).
// Example: https://data.matricula-online.eu/en/slovenia/maribor/krizevci-pri-ljutomeru/
func (s *Scraper) Parish(ctx context.Context, url URL) (*types.Parish, error) {
	if r, err := url.Resource(); err != nil {
		return &types.Parish{}, fmt.Errorf("invalid url: %w", err)
	} else if r != UrlResourceParish {
		return &types.Parish{}, fmt.Errorf("invalid url: expected parish, got %s", r)
	}

	html, err := s.fetchHTML(ctx, url.String())
	if err != nil {
		return nil, fmt.Errorf("fetch parish page: %w", err)
	}

	end, ok, err := extract.ChurchRegisterPagination(html.Selection)
	if err != nil {
		return nil, fmt.Errorf("check pagination: %w", err)
	}

	if ok {
		urls, err := parishPaginationUrls(url, 2, end)
		if err != nil {
			return nil, fmt.Errorf("generate pagination urls: %w", err)
		}

		pages, err := s.fetchParish(ctx, urls...)
		if err != nil {
			return nil, fmt.Errorf("fetch parish pagination: %w", err)
		}

		var htmls = make([]*goquery.Document, 0, len(pages)+1)
		htmls = append(htmls, html)
		htmls = append(htmls, pages...)

		parish, err := extract.Parish(url.String(), htmls...)
		if err != nil {
			return &types.Parish{}, fmt.Errorf("extract parish: %w", err)
		}

		return parish, nil
	}

	parish, err := extract.Parish(url.String(), html)
	if err != nil {
		return &types.Parish{}, fmt.Errorf("extract parish: %w", err)
	}

	return parish, nil
}
