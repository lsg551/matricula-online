package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/config"
	"github.com/lsg551/matricula-online/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TODO: refactor this, skipping early steps will obviously results
// in subsequent data never being fetched in the first place...

// TODO: this code should NOT have the responsibility of a UI...
// I did that because it was easier for the start – but long term
// is should be refactored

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

// Partial update for [info] after cache update is done.
type infoAfterCacheUpdate struct {
	newParishes        int // number of *newly* discovered parishes
	newChurchRegisters int // number of *newly* discovered church registers
	newImages          int // number of *newly* discovered images
}

// UpdateCache updates the local cache of parishes and church registers to the
// remote state. Initialization errors are returned immediately, processing
// errors are sent via the returned channel as [EventError]s.
func (b *Backup) UpdateCache(ctx context.Context) (<-chan CacheUpdateEvent, error) {
	if !b.IsInitialized() {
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
		var (
			total       int
			statsUpdate infoAfterCacheUpdate
		)

		defer func() {
			dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := updateInfoAfterCacheUpdate(dbCtx, db, &b.info, &statsUpdate); err != nil {
				eventCh <- EventError{
					Error: fmt.Errorf("update backup info after cache update: %w", err),
				}
			}
		}()

		for {
			if resultCh == nil {
				break
			}

			select {
			case <-ctx.Done():
				b.log.Info("context cancelled", "reason", ctx.Err())
				return

			case item, ok := <-resultCh:
				if !ok {
					resultCh = nil
					continue
				}

				if item.Error != nil {
					if errors.Is(item.Error, extract.ErrEndOfPagination) {
						eventCh <- StopEvent{}
						return
					}
					eventCh <- EventError{
						Error: fmt.Errorf("fetch search results: %w", item.Error),
					}
					continue
				}

				parishUrl, err := matricula.NewURL(item.Result.URL)
				if err != nil {
					eventCh <- EventError{
						Error: fmt.Errorf("invalid parish url %q: %w", item.Result.URL, err),
					}
					continue
				}

				if total == 0 {
					total = item.Total
					eventCh <- EventTotalKnown{Total: total}
				}

				if exists, err := parishExistsInCache(ctx, db, item.Result.URL); err != nil {
					eventCh <- EventParishUpdated{
						Url:          parishUrl,
						SearchResult: *item.Result,
						Error:        fmt.Errorf("check if parish %s is cached: %w", item.Result.URL, err),
					}
					continue
				} else if exists {
					eventCh <- EventParishUpdated{
						Url:           parishUrl,
						SearchResult:  *item.Result,
						AlreadyCached: true,
					}
					continue
				}

				if result, err := handleSearchResult(ctx, db, s, parishUrl); err != nil {
					eventCh <- EventParishUpdated{
						Url:          parishUrl,
						SearchResult: *item.Result,
						Error:        err,
					}
				} else {
					eventCh <- EventParishUpdated{
						Url:             parishUrl,
						SearchResult:    *item.Result,
						NumRegisters:    result.numRegisters,
						NumPlaceholders: result.numPlaceholders,
						NumSources:      result.numSources,
					}
					statsUpdate.newParishes++
					statsUpdate.newChurchRegisters += result.numRegisters
					statsUpdate.newImages += result.numSources
				}
			}
		}

		eventCh <- StopEvent{} // signal completion

	}()

	return eventCh, nil
}

// updateInfoAfterCacheUpdate updates the [info] instance with the latest stats
// after the cache update is done and writes it to the database.
func updateInfoAfterCacheUpdate(
	ctx context.Context,
	db *gorm.DB,
	info *info,
	update *infoAfterCacheUpdate,
) error {
	info.LastCacheUpdate = time.Now()
	info.VersionWhenUpdated = config.Version
	info.NumParishes += update.newParishes
	info.NumChurchRegisters += update.newChurchRegisters
	info.NumImages += update.newImages

	if result := db.WithContext(ctx).Save(&info); result.Error != nil {
		return result.Statement.Error
	}

	return nil
}

// parishExistsInCache checks if a parish with the given URL already exists
// in the databse.
func parishExistsInCache(ctx context.Context, db *gorm.DB, url string) (bool, error) {
	count, err := gorm.G[parish](db).Where("url = ?", url).Count(ctx, "*")
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// fetchParish fetches the parish url via the given scraper and returns a
// [parish] instance populated with the data and [register] instance.
// Note that the [image] instances in the registers are not populated at this
// point.
func fetchParish(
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

	var images []image
	for _, source := range sources {
		images = append(images, image{
			Url:   source.URL,
			Label: source.Label,
			// ... populate missing fields later during sync
		})
	}

	return images, nil
}

// TODO: find a better name
type x struct {
	referenceOnly   bool
	numRegisters    int
	numPlaceholders int
	numSources      int
}

// handleSearchResults processes a single search result item, fetches the
// parish metadata and the image source URLs within its church registers.
// It saves everything to the database. If a parish is already in the,
// subsequent steps are skipped.
func handleSearchResult(
	ctx context.Context,
	db *gorm.DB,
	s *matricula.Scraper,
	parishUrl matricula.URL,
) (x, error) {

	p, err := fetchParish(ctx, parishUrl.String(), s)
	if err != nil {
		return x{}, fmt.Errorf("fetch parish: %w", err)
	}

	// if the parish is reference-only, there won't be any church registers to
	// fetch image source urls for, so dump to db and proceed with the next
	// search result
	if p.IsReferenceOnly {
		if err := gorm.G[parish](db).Create(ctx, p); err != nil {
			return x{}, fmt.Errorf("save parish: %w", err)
		} else {
			return x{referenceOnly: true}, nil
		}
	}

	var (
		numRegisters    int
		numPlaceholders int
		numSources      int
	)

	// just for counting
	for i, register := range p.Registers {
		if register.IsPlaceholder {
			numPlaceholders++
			continue
		}
		numRegisters++

		images, err := fetchImageSources(ctx, register.URL, s)
		if err != nil {
			return x{}, fmt.Errorf("fetch image sources for register %q: %w", register.URL, err)
		}
		p.Registers[i].Images = images
		p.Registers[i].NumImages = len(images)
		numSources += len(images)
	}

	if err := gorm.G[parish](db).Create(ctx, p); err != nil {
		return x{}, fmt.Errorf("save parish: %w", err)
	}

	return x{
		numRegisters:    numRegisters,
		numPlaceholders: numPlaceholders,
		numSources:      numSources,
	}, nil
}
