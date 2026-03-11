package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/types"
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

	s := matricula.NewScraper(&matricula.ScraperOptions{
		Logger:            b.log,
		HTTPClientTimeout: time.Duration(10 * time.Second),
	})
	db, err := gorm.Open(sqlite.Open(b.dbPath), &gorm.Config{
		Logger:          logger.Default.LogMode(logger.Error),
		CreateBatchSize: 100,
	})
	if err != nil {
		return nil, err
	}

	eventCh := make(chan CacheUpdateEvent, 10)

	go func() {
		defer close(eventCh)

		resultCh := s.SearchResults(ctx, types.SearchOptions{})
		var total int

		for {
			if resultCh == nil {
				break
			}

			select {
			case <-ctx.Done():
				return

			case item, ok := <-resultCh:
				if !ok {
					resultCh = nil
					continue
				}

				if item.Error != nil {
					if errors.Is(item.Error, extract.ErrEndOfPagination) {
						return
					}
					eventCh <- CacheUpdateEventError{
						Error: fmt.Errorf("fetch search results: %w", item.Error),
					}
					continue
				}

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
						ParishUrl: item.Result.URL,
					}
					continue
				}

				eventCh <- CacheUpdateEventNewParish{
					ParishUrl: item.Result.URL,
				}

				// NOTE: from now on, [CacheUpdateEventFinished] must be emitted once

				processSearchResult(ctx, db, s, item.Result.URL, eventCh)
			}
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
	parishUrl string,
	eventCh chan<- CacheUpdateEvent,
) {
	p, err := fetchRegisters(ctx, parishUrl, s)
	if err != nil {
		eventCh <- CacheUpdateEventFinished{
			ParishUrl: parishUrl,
			Error:     fmt.Errorf("fetch parish: %w", err),
		}
		return
	}

	// if the parish is reference-only, there won't be any church registers to
	// fetch image source urls for, so dump to db and proceed with the next
	// search result
	if p.IsReferenceOnly {
		if err := gorm.G[parish](db).Create(ctx, p); err != nil {
			eventCh <- CacheUpdateEventFinished{
				ParishUrl: parishUrl,
				Error:     fmt.Errorf("save reference-only parish: %w", err),
			}
		} else {
			eventCh <- CacheUpdateEventProgress{
				ParishUrl:     parishUrl,
				ReferenceOnly: true,
			}
			eventCh <- CacheUpdateEventFinished{parishUrl, nil}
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
				ParishUrl:       parishUrl,
				NumPlaceholders: numPlaceholders,
				BytesCumulative: bytesCumulative,
			}
			continue
		} else {
			numRegisters++
			eventCh <- CacheUpdateEventProgress{
				ParishUrl:       parishUrl,
				NumRegisters:    numRegisters,
				BytesCumulative: bytesCumulative,
			}
		}

		images, err := fetchImageSources(ctx, register.URL, s)
		if err != nil {
			eventCh <- CacheUpdateEventFinished{
				ParishUrl: parishUrl,
				Error:     fmt.Errorf("fetch image sources for register %q: %w", register.URL, err),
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
			ParishUrl:       parishUrl,
			NumRegisters:    numRegisters,
			NumPlaceholders: numPlaceholders,
			NumSources:      numSources,
			BytesCumulative: bytesCumulative,
		}
	}

	err = gorm.G[parish](db).Create(ctx, p)

	eventCh <- CacheUpdateEventFinished{
		ParishUrl: parishUrl,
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
	parishuUrl, err := matricula.NewURL(url)
	if err != nil {
		return nil, fmt.Errorf("invalid parish url: %w", err)
	}
	p, err := s.Parish(ctx, parishuUrl)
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
		ParishMetadata:    p.Metadata,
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
	registerUrl, err := matricula.NewURL(url)
	if err != nil {
		return nil, fmt.Errorf("invalid register url: %w", err)
	}
	sources, err := s.ChurchRegisterSources(ctx, registerUrl)
	if err != nil {
		return nil, fmt.Errorf("fetch church register sources: %w", err)
	}

	// pre-allocate the slice with the known length to avoid using a mutex
	var images = make([]image, len(sources))
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(-1)

	for i, source := range sources {
		g.Go(func() error {
			head, err := s.ImageMetadata(ctx, source.URL)
			if err != nil {
				return fmt.Errorf("fetch image metadata for %q: %w", source.URL, err)
			}
			images[i] = image{
				Url:           source.URL,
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
