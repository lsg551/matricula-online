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
	"github.com/lsg551/matricula-online/internal/util"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
)

// SyncTarget is metadata returned by [Backup.Sync] about the targets of the
// synchronization process, i.e. the total number of images to download and
// their cumulative size in bytes etc.
type SyncTarget struct {
	ImagesDownloaded     int   // number of images downloaded so far
	ImagesDownloadedSize int64 // size of downloaded images in bytes so far // TODO: rename to `BytesDownloaded`

	// TODO: rename `TotalImages` and `TotalBytes`
	ImagesToDownload     int   // total number of images to download
	ImagesToDownloadSize int64 // total size of images to download in bytes

	// Number of parishes where at least one image is not downloaded yet.
	NumParishes int
}

// Sync starts the synchronization process of the backup, which downloads all
// images that are tracked in the local database but not yet downloaded. It
// returns a result channel, the a struct with information about the target
// state, and it may return an initialization error.
func (b *Backup) Sync(ctx context.Context) (<-chan SyncEvent, SyncTarget, error) {

	if !b.initialized {
		return nil, SyncTarget{}, ErrNotInitialized
	}

	// TODO: depending on the own logger, set the log level of gorm to Silent
	// when it's a discard handler,

	db, err := gorm.Open(sqlite.Open(b.dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, SyncTarget{}, err
	}

	var target = SyncTarget{
		ImagesDownloaded:     b.info.NumDownloads,
		ImagesDownloadedSize: b.info.TotalDiskSize,
		ImagesToDownload:     b.info.NumImages - b.info.NumDownloads,
		ImagesToDownloadSize: b.info.EstimatedSize - b.info.TotalDiskSize,
	}

	if target.ImagesToDownload == 0 {
		// nothing to do, return immediately
		return nil, target, nil
	}

	var parishIDs []uint
	if err := db.WithContext(ctx).Model(&parish{}).
		Joins("JOIN registers r ON r.parish_id = parishes.id").
		Joins("JOIN images i ON i.register_id = r.id").
		Where("i.downloaded = ?", false).
		Distinct("parishes.id").
		Order("parishes.id").
		Pluck("parishes.id", &parishIDs).
		Error; err != nil {

		return nil, target, fmt.Errorf("query parishes to sync: %w", err)

	}
	target.NumParishes = len(parishIDs)
	b.log.Debug("synchronization target", "target", target)

	eventCh := make(chan SyncEvent)

	go func() {
		defer close(eventCh)

		var (
			s = matricula.NewScraper(matricula.WithLogger(b.log))
		)

		// ensure the backup's [backup.info] object is updated
		defer func() {
			dbCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			updatedInfo, err := updateDbSyncingStats(dbCtx, db, &b.info)
			if err != nil {
				eventCh <- SyncEventError{
					Error: fmt.Errorf("update backup info after cache update: %w", err),
				}
				return
			}
			b.info = updatedInfo
		}()

		// NOTE: There's no reason not to just loop over all undownloaded images in
		// batches. Instead, these are grouped by parishes because it's better for
		// the user experience to see progress per parish.

		for _, id := range parishIDs {
			syncParish(ctx, id, s, eventCh, db, &b.info)
		}

	}()

	return eventCh, target, nil
}

func syncParish(
	ctx context.Context,
	parishID uint,
	s *matricula.Scraper,
	eventCh chan<- SyncEvent,
	db *gorm.DB,
	info *info,
) {
	var parishUrl string
	if err := db.WithContext(ctx).Model(&parish{}).
		Where("id = ?", parishID).
		Pluck("url", &parishUrl).
		Error; err != nil {

		eventCh <- SyncEventError{
			Error: fmt.Errorf("query parish url (id=%d): %w", parishID, err),
		}
		return
	}

	var sources []image
	if err := db.WithContext(ctx).
		Model(&image{}).
		Joins("JOIN registers r ON r.id = images.register_id").
		Where("r.parish_id = ?", parishID).
		Where("images.downloaded = ?", false).
		Order("images.id").
		Find(&sources).Error; err != nil {

		eventCh <- SyncEventError{
			Error: fmt.Errorf("query undownloaded images of parish (id=%d): %w", parishID, err),
		}
		return
	}

	var (
		bytesTarget int64 // size of images to download in bytes
		urls        []extract.ImageSource

		bytesDownloaded  atomic.Int64 // number of bytes downloaded so far
		imagesDownloaded atomic.Int64 // number of images downloaded so far
	)

	for _, source := range sources {
		// Image.Size is only set for already-downloaded images; for undownloaded
		// images, use the tracked Content-Length estimate.
		if source.ContentLength > 0 {
			bytesTarget += source.ContentLength
		}

		urls = append(urls, extract.ImageSource{
			URL:   source.Url,
			Label: source.Label,
		})
	}

	eventCh <- SyncEventStartDownload{parishUrl, len(sources), bytesTarget}

	// NOTE: afer the [SyncEventStartDownload] has been emitted,
	// [SyncEventFinishDownload] should be emitted for a fatal error that
	// prevents the synchronization of the whole parish

	imgCh := s.ChurchRegisterImages(ctx, urls)

	for {
		if imgCh == nil {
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

			if img.Error != nil {
				eventCh <- SyncEventError{
					ParishUrl: parishUrl,
					Error:     fmt.Errorf("download image %s: %w", img.Url, img.Error),
				}
				continue
			}
			// From now on, we own img.Body, so make sure to close it...

			path, bytesWritten, err := saveImg(ctx, info.DataStoreRoot, db, &img)
			if err != nil {
				img.Body.Close()
				eventCh <- SyncEventError{
					ParishUrl: parishUrl,
					Error:     fmt.Errorf("save image to disk: %w", err),
				}
				continue
			}
			img.Body.Close() // close the body finally after saving the image to disk

			// mark image as downloaded in the database
			if _, err := gorm.G[image](db).Where("url = ?", img.Url).Updates(ctx, image{
				// Url and Label are already set...
				Downloaded: true,
				Path:       path,
				Size:       bytesWritten,
			}); err != nil {
				eventCh <- SyncEventError{
					ParishUrl: parishUrl,
					Error:     fmt.Errorf("mark image as downloaded: %w", err),
				}
				continue
			}

			eventCh <- SyncEventProgress{
				ParishUrl:      parishUrl,
				NumDone:        int(imagesDownloaded.Add(1)),
				SizeDownloaded: bytesDownloaded.Add(bytesWritten),
			}
		}
	}

	eventCh <- SyncEventFinishDownload{parishUrl, nil}
}

// saveImg saves the given image to disk and returns the path where it was saved
// relative to the backup's [info.DataStoreRoot], the number of bytes written,
// and an error if any.
func saveImg(
	ctx context.Context,
	root string,
	db *gorm.DB,
	img *matricula.Image,
) (string, int64, error) {
	var reg register
	err := db.WithContext(ctx).
		Joins("JOIN images ON images.register_id = registers.id").
		Where("images.url = ?", img.Url).
		First(&reg).
		Error
	if err != nil {
		return "", 0, fmt.Errorf("find register for image url %q: %w", img.Url, err)
	}

	registerUrl, _ := matricula.NewURL(reg.URL)

	subdirs, err := defaults.ImageSubdirectory(registerUrl)
	if err != nil {
		return "", 0, fmt.Errorf("determine subdirectory for register url %q: %w", reg.URL, err)
	}

	filename, err := defaults.ImageFilename(img)
	if err != nil {
		return "", 0, fmt.Errorf("determine filename for image url %q: %w", img.Url, err)
	}

	dest := filepath.Join(root, subdirs, filename)

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", 0, fmt.Errorf("create directories for image url %q: %w", img.Url, err)
	}

	bytesWritten, err := util.WriteImage(img.Body, dest)
	if err != nil {
		return "", 0, fmt.Errorf("save image %q to disk: %w", img.Url, err)
	}

	// NOTE: Do not store the absolute path, just relative to DataStoreRoot in [info].
	return filepath.Join(subdirs, filename), bytesWritten, nil
}

// updateDbSyncingStats updates the [info] instance with the latest stats
// after the sync is done and writes it to the database.
func updateDbSyncingStats(
	ctx context.Context,
	db *gorm.DB,
	stale *info,
) (info, error) {
	updatedInfo := *stale

	var syncStats struct {
		NumDownloads  int64
		TotalDiskSize int64
	}

	if result := db.WithContext(ctx).
		Model(&image{}).
		Select("COUNT(*) AS num_downloads, COALESCE(SUM(size), 0) AS total_disk_size").
		Where("downloaded = ?", true).
		Scan(&syncStats); result.Error != nil {

		return info{}, result.Error
	}

	updatedInfo.LastSync = time.Now()
	updatedInfo.VersionWhenUpdated = config.Version
	updatedInfo.NumDownloads = int(syncStats.NumDownloads)
	updatedInfo.TotalDiskSize = syncStats.TotalDiskSize

	if result := db.WithContext(ctx).Save(&updatedInfo); result.Error != nil {
		return info{}, result.Statement.Error
	}

	return updatedInfo, nil
}
