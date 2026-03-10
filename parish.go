package matricula

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/PuerkitoBio/goquery"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
)

// BUG: some parishes, like Status Animarum, have PAGINATED TABLES TOO,
// see https://data.matricula-online.eu/de//deutschland/muenster/0-status-animarum/?page=1
// this is not yet supported

// Parish scrapes a parish page by its URL and returns the parish metadata,
// its church registers, its coordinates etc. (see [Parish] for details).
// Example: https://data.matricula-online.eu/en/slovenia/maribor/krizevci-pri-ljutomeru/
func (s *Scraper) Parish(ctx context.Context, url URL) (*types.Parish, error) {

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		url.String(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch parish: %w", err)
	}
	defer resp.Body.Close()

	html, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read parish html: %w", err)
	}

	// --- extract data ---

	meta, err := extract.ParishMetadata(html.Selection)
	if err != nil {
		return nil, fmt.Errorf("extract metadata: %w", err)
	}

	result := types.Parish{
		Metadata: meta,
	}
	result.Metadata.URL = url.String()

	coord, err := extract.Coordinates(html.Selection)
	if err != nil && !errors.Is(err, extract.ErrNoCoordinates) {
		return nil, fmt.Errorf("extract coordinates: %w", err)
	}
	result.Coordinates = coord

	registers, err := extract.ChurchRegisters(html.Selection)
	if err != nil {
		if errors.Is(err, extract.ErrNoChurchRegisters) {
			ref, err := extract.ExternalRef(html.Selection)
			if err != nil {
				return nil, fmt.Errorf("extract external reference: %w", err)

			}
			result.Metadata.IsReferenceOnly = true
			result.ExternalReference = ref
		} else {
			return nil, fmt.Errorf("extract church registers: %w", err)
		}
	}
	result.ChurchRegisters = registers

	return &result, nil
}
