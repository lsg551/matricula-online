package scraper

import (
	"context"
	"errors"
	"fmt"

	"github.com/lsg551/matricula-online/pkg/matricula/extract"
	"github.com/lsg551/matricula-online/pkg/matricula/types"

	"github.com/gocolly/colly/v2"
)

// TODO: let Parish accept a channel which it reads for new input and only
// stops when the channel is closed
// add another wrapper method that has the same signature as Parish and wraps
// the above mentioned

// Parish scrapes a parish page by its URL and returns the parish metadata,
// its church registers, its coordinates etc. (see [types.Parish] for details).
// Example: https://data.matricula-online.eu/en/slovenia/maribor/krizevci-pri-ljutomeru/
func (s *Scraper) Parish(ctx context.Context, url string) (*types.Parish, error) {
	c := colly.NewCollector(colly.StdlibContext(ctx))

	var parish = types.Parish{}
	var scrapeErr error

	c.OnHTML("body", func(e *colly.HTMLElement) {

		page := e.DOM

		meta, err := extract.ParishMetadata(page)
		if err != nil {
			scrapeErr = fmt.Errorf("extracting parish metadata %q: %w", url, err)
			return
		}
		meta.URL = url
		parish.Metadata = meta

		registers, errs := extract.ChurchRegisters(page)
		// no church registers found
		if len(errs) > 0 && errors.Is(errs[0], extract.ErrNoChurchRegisters) {
			ref, err := extract.ExternalRef(page)
			if err != nil {
				scrapeErr = fmt.Errorf("extracting external reference %q: %w", url, err)
				return
			}
			parish.Metadata.IsReferenceOnly = true
			parish.ExternalReference = ref
		}
		// other errors
		if len(errs) > 0 && !errors.Is(errs[0], extract.ErrNoChurchRegisters) {
			// TODO: maybe specify explicit error types and distinguish for recoverable error types,
			// e.g. return the data anyway, but inform the user about partial data
			scrapeErr = fmt.Errorf("extracting church registers from %q: %w", url, errs[0])
			return
		}

		parish.ChurchRegisters = registers
	})

	if err := c.Visit(url); err != nil {
		return nil, fmt.Errorf("visiting parish %q: %w", url, err)
	}

	return &parish, scrapeErr
}
