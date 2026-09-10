package backup

import (
	"context"
	"fmt"

	"github.com/lsg551/matricula-online"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
)

// BUG (2026-03-05): when the user interrupts mid a parish, this parish should
// be aborted and not written to the database? Or only calculated from ground
// truth but then later not skipped because it's "already cached"?

// TODO: refactor this, skipping early steps will obviously results
// in subsequent data never being fetched in the first place...

// Description
// ===========
//
// The backup consists of two parts: (a) the actual images and (b) metadata
// cache. It works similiar to apt, where a local copy of the remote state is
// kept (apt update) and then the local state can be synchronized with the
// remote (apt upgrade).
//
// This cache must be updated regularly via `matricula backup update` so that
// `matriculy backup sync` knows what to download.
//
// Updating the cache is a multi-step process involving:
//  1. Scraping the search results page (via [matricula.Scraper.SearchResults])
//     to know which parishes are there in the first place. This data does not
//     carry much information except the parish's URL and name, so …
//  2. The actual parish metadata must be scraped via ([matricula.Scraper.Parish])
//     and stored in the cachew.
//  3. [matricula.Scraper.ChurchRegisterSources] calls [Backup.updateImageCache]

type UpdateCacheOptions struct {
	ConcurrentTasks uint8 // number
}

// UpdateCache updates the local cache of parishes and church registers to the
// remote state. Initialization errors are returned immediately, processing
// errors are sent via the returned channel as [CacheUpdateEventError]s.
func (b *Backup) UpdateCache(ctx context.Context) (<-chan CacheUpdateEvent, error) {
	if !b.initialized {
		return nil, ErrNotInitialized
	}

	s := matricula.NewScraper(matricula.WithLogger(b.log))
	db, err := gorm.Open(sqlite.Open(b.dbPath), &gorm.Config{
		Logger:          logger.Default.LogMode(logger.Silent),
		CreateBatchSize: 100,
	})
	if err != nil {
		return nil, err
	}

	eventCh := make(chan CacheUpdateEvent, 10)

	go func() {
		defer close(eventCh)

		resultCh := s.SearchResults(ctx)
		var (
			total            int
			hasSearchResults bool
		)

		for resultCh != nil {
			select {
			case <-ctx.Done():
				return

			case item, ok := <-resultCh:
				if !ok {
					resultCh = nil
					continue
				}

				if item.Error != nil {
					eventCh <- CacheUpdateEventError{
						Error: fmt.Errorf("fetch search results: %w", item.Error),
					}
					continue
				}

				hasSearchResults = true

				if total == 0 {
					total = item.Total
					eventCh <- CacheUpdateEventTotalKnown{Total: total}
				}

				if exists, err := isParishCached(ctx, db, item.Result.URL); err != nil {
					eventCh <- CacheUpdateEventError{
						Error: fmt.Errorf("check if parish %s is cached: %w", item.Result.URL, err),
					}
					continue
				} else if exists {
					eventCh <- CacheUpdateEventRediscovered{
						ParishURL: item.Result.URL,
					}
					continue
				}

				eventCh <- CacheUpdateEventNewParish{
					ParishURL: item.Result.URL,
				}

				// NOTE: from now on, [CacheUpdateEventFinished] must be emitted once

				processSearchResult(ctx, db, s, item.Result.URL, eventCh)
			}
		}

		//nolint:staticcheck // SA9003: dead branch kept intentionally, open TODO
		if !hasSearchResults {
			// TODO: an empty SearchResults stream should be propagated to the caller —
		}
	}()

	return eventCh, nil
}

// isParishCached checks if a parish with the given URL already exists
// in the databse.
func isParishCached(ctx context.Context, db *gorm.DB, url string) (bool, error) {
	count, err := gorm.G[parish](db).Where("url = ?", url).Count(ctx, "*")
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// handleSearchResults processes a single search result item, fetches the
// parish metadata and the image source URLs within its church registers.
// It saves everything to the database. If a parish is already in the,
// subsequent steps are skipped.
func processSearchResult(
	ctx context.Context,
	db *gorm.DB,
	s *matricula.Scraper,
	parishURL string,
	eventCh chan<- CacheUpdateEvent,
) {
	p, err := fetchRegisters(ctx, parishURL, s)
	if err != nil {
		eventCh <- CacheUpdateEventFinished{
			ParishURL: parishURL,
			Error:     fmt.Errorf("fetch parish: %w", err),
		}
		return
	}

	// if the parish is reference-only, there won't be any church registers to
	// fetch image source urls for, so dump to db and proceed with the next
	// search result
	if p.ExternalReference != nil {
		if err := gorm.G[parish](db).Create(ctx, p); err != nil {
			eventCh <- CacheUpdateEventFinished{
				ParishURL: parishURL,
				Error:     fmt.Errorf("save reference-only parish: %w", err),
			}
		} else {
			eventCh <- CacheUpdateEventProgress{
				ParishURL:     parishURL,
				ReferenceOnly: true,
			}
			eventCh <- CacheUpdateEventFinished{parishURL, nil}
		}
		return
	}

	var (
		numRegisters    int
		numPlaceholders int
		numSources      int
		bytesCumulative int64
	)

	// just for counting,
	// send partial updates for better UI responsiveness
	for i, register := range p.Registers {
		if register.IsPlaceholder {
			numPlaceholders++
			eventCh <- CacheUpdateEventProgress{
				ParishURL:       parishURL,
				NumPlaceholders: numPlaceholders,
				BytesCumulative: bytesCumulative,
			}
			continue
		} else {
			numRegisters++
			eventCh <- CacheUpdateEventProgress{
				ParishURL:       parishURL,
				NumRegisters:    numRegisters,
				BytesCumulative: bytesCumulative,
			}
		}

		images, err := fetchImageSources(ctx, *register.URL, s)
		if err != nil {
			eventCh <- CacheUpdateEventFinished{
				ParishURL: parishURL,
				Error:     fmt.Errorf("fetch image sources for register %q: %w", *register.URL, err),
			}
			return
		}
		p.Registers[i].Images = images
		p.Registers[i].NumImages = len(images)
		numSources += len(images)
		for _, img := range images {
			bytesCumulative += img.ContentLength
		}

		eventCh <- CacheUpdateEventProgress{
			ParishURL:       parishURL,
			NumRegisters:    numRegisters,
			NumPlaceholders: numPlaceholders,
			NumSources:      numSources,
			BytesCumulative: bytesCumulative,
		}
	}

	err = gorm.G[parish](db).Create(ctx, p)

	eventCh <- CacheUpdateEventFinished{
		ParishURL: parishURL,
		Error:     err, // may be nil if no error
	}
}

// fetchRegisters fetches the parish url via the given scraper and returns a
// [parish] instance populated with the data and [register] instance.
// Note that the [image] instances in the registers are not populated at this
// point.
func fetchRegisters(
	ctx context.Context,
	url string,
	s *matricula.Scraper,
) (*parish, error) {
	p, err := s.Parish(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("fetch parish data: %w", err)
	}

	var registers []register // may be empty (if reference-only)
	for _, r := range p.ChurchRegisters {
		registers = append(registers, register{
			ChurchRegister: r,
			// NumImages: ,  // populate later
			// Images: ,     // populate later
		})
	}
	parishObj := parish{
		ParishMetadata:    p.ParishMetadata,
		URL:               p.URL,
		Coordinates:       p.Coordinates,
		ExternalReference: p.ExternalReference,
		Registers:         registers,
	}

	return &parishObj, nil
}

// TODO: the process may interrupt, which could cause to issues:
// 	1. the process can't write the updated stats to the database
//  2. a parish

// fetchImageSources fetches the image source URLs for a given church register
// URL via the given scraper and returns a slice of [image] instances with the
// URL and label populated.
func fetchImageSources(
	ctx context.Context,
	url string,
	s *matricula.Scraper,
) ([]image, error) {
	sources, err := s.ChurchRegisterSources(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("fetch church register sources: %w", err)
	}

	// pre-allocate the slice with the known length to avoid using a mutex
	images := make([]image, len(sources))
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(-1)

	for i, source := range sources {
		g.Go(func() error {
			head, err := s.ImageMetadata(ctx, source.URL)
			if err != nil {
				return fmt.Errorf("fetch image metadata for %q: %w", source.URL, err)
			}
			images[i] = image{
				URL:           source.URL,
				Label:         source.Label,
				ImageMetadata: head,
				// ... populate missing fields later during sync
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return images, nil
}
