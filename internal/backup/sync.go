package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/config"
	"github.com/lsg551/matricula-online/internal/defaults"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Partial update for [info] after sync is done.
type infoAfterSync struct {
	newDownloads int   // number of *newly* downloaded images
	newBytes     int64 // number of *newly* downloaded bytes
}

func (b *Backup) Sync(ctx context.Context) (<-chan SyncEvent, int64, error) {
	if !b.IsInitialized() {
		return nil, 0, ErrNotInitialized
	}

	db, err := gorm.Open(sqlite.Open(b.dbPath))
	if err != nil {
		return nil, 0, err
	}

	total, err := gorm.G[image](db).Where("downloaded = ?", false).Count(ctx, "*")
	if err != nil {
		return nil, 0, fmt.Errorf("count undownloaded images: %w", err)
	}

	eventCh := make(chan SyncEvent)

	go func() {
		defer close(eventCh)

		const batchSize = 10
		offset := 0

		var (
			bytesDownloaded  atomic.Uint64
			imagesDownloaded atomic.Uint64
		)

		defer func() {
			dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := updateInfoAfterSync(dbCtx, db, &b.info, &infoAfterSync{
				newDownloads: int(imagesDownloaded.Load()),
				newBytes:     int64(bytesDownloaded.Load()),
			}); err != nil {
				eventCh <- SyncEventError{
					Error: fmt.Errorf("update backup info after cache update: %w", err),
				}
			}
		}()

		for { // batch loop
			sources, err := gorm.G[image](db).Where("downloaded = ?", false).Limit(batchSize).Offset(offset).Find(ctx)
			if err != nil {
				if ctx.Err() != nil {
					// gorm somehow returns context cancellations as errors
					return
				}
				eventCh <- SyncEventError{
					Error: fmt.Errorf("query batch of undownloaded image sources: %w", err),
				}
				continue
			}
			if len(sources) == 0 {
				break
			}

			var urls []extract.ImageSource
			for _, source := range sources {
				urls = append(urls, extract.ImageSource{
					URL:   source.Url,
					Label: source.Label,
				})
			}

			s := matricula.NewScraper(&matricula.ScraperOptions{})
			imgCh, errCh := s.ChurchRegisterImages(ctx, urls)
			ch := forwardAsSyncEvents(ctx, imgCh, errCh, eventCh, &bytesDownloaded, &imagesDownloaded)

			for img := range ch {
				path, err := saveImg(ctx, b.info.DataStoreRoot, db, &img)
				if err != nil {
					eventCh <- SyncEventError{
						Error: fmt.Errorf("save image to disk: %w", err),
					}
					continue
				}
				// mark image as downloaded in the database
				if _, err := gorm.G[image](db).Where("url = ?", img.Url).Updates(ctx, image{
					// Url and Label are already set...
					Downloaded: true,
					Path:       path,
					Size:       int64(len(img.Data)),
				}); err != nil {
					eventCh <- SyncEventError{
						Error: fmt.Errorf("mark image as downloaded: %w", err),
					}
					continue
				}
			}

			if len(sources) < batchSize {
				break
			}
			offset += batchSize
		}

		eventCh <- SyncEventStop{}
	}()

	return eventCh, total, nil
}

func saveImg(
	ctx context.Context,
	root string,
	db *gorm.DB,
	img *matricula.Image,
) (string, error) {
	var reg register
	err := db.WithContext(ctx).
		Joins("JOIN images ON images.register_id = registers.id").
		Where("images.url = ?", img.Url).
		First(&reg).
		Error
	if err != nil {
		return "", fmt.Errorf("find register for image url %q: %w", img.Url, err)
	}

	registerUrl, _ := matricula.NewURL(reg.URL)

	subdirs, err := defaults.ImageSubdirectory(registerUrl)
	if err != nil {
		return "", fmt.Errorf("determine subdirectory for register url %q: %w", reg.URL, err)
	}

	filename, err := defaults.ImageFilename(img)
	if err != nil {
		return "", fmt.Errorf("determine filename for image url %q: %w", img.Url, err)
	}

	dest := filepath.Join(root, subdirs, filename)

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create directories for image url %q: %w", img.Url, err)
	}

	if err := os.WriteFile(dest, img.Data, 0o644); err != nil {
		return "", fmt.Errorf("write image data to disk for url %q: %w", img.Url, err)
	}

	return dest, nil
}

// forwardAsSyncEvents forwards images and errors from the scraper channels as
// SyncEvents to the given event channel. It also updates the given counters
// for downloaded bytes and images. It returns a channel that emits the same
// images as imgCh, so the caller can still consume the downloaded images.
func forwardAsSyncEvents(
	ctx context.Context,
	imgCh <-chan matricula.Image,
	errCh <-chan matricula.ImageErr,
	eventCh chan<- SyncEvent,
	bytesDownloaded *atomic.Uint64,
	imagesDownloaded *atomic.Uint64,
) <-chan matricula.Image {
	returnCh := make(chan matricula.Image)

	go func() {
		defer close(returnCh)
		for {
			if imgCh == nil && errCh == nil {
				break
			}

			select {
			case <-ctx.Done():
				return

			case img, ok := <-imgCh:
				if !ok {
					imgCh = nil
					continue
				}

				bytes := uint64(len(img.Data))
				eventCh <- SyncEventProgress{
					Current:         imagesDownloaded.Add(1),
					BytesDownloaded: bytesDownloaded.Add(bytes),
				}

				returnCh <- img

			case err, ok := <-errCh:
				if !ok {
					errCh = nil
					continue
				}
				eventCh <- SyncEventError{
					Error: fmt.Errorf("download image: %w", err),
				}
			}
		}
	}()

	return returnCh
}

// updateInfoAfterSync updates the [info] instance with the latest stats
// after the sync is done and writes it to the database.
func updateInfoAfterSync(
	ctx context.Context,
	db *gorm.DB,
	info *info,
	update *infoAfterSync,
) error {
	info.LastSync = time.Now()
	info.VersionWhenUpdated = config.Version
	info.NumDownloads += update.newDownloads
	info.TotalDiskSize += update.newBytes

	if result := db.WithContext(ctx).Save(&info); result.Error != nil {
		return result.Statement.Error
	}

	return nil
}
