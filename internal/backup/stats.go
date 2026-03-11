package backup

import (
	"context"
	"time"

	"github.com/lsg551/matricula-online/internal/config"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	sqlite "github.com/ncruces/go-sqlite3/gormlite"
)

type UpdateStatsOptions struct {
	LastSync        time.Time
	LastCacheUpdate time.Time
}

// UpdateStats updates the [info] singleton with the latest stats from the
// database after a sync or cache update. It re-counts all entries to ensure
// the stats are accurate / based on ground truth.
func (b *Backup) UpdateStats(ctx context.Context, opts UpdateStatsOptions) error {
	db, err := gorm.Open(sqlite.Open(b.dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return err
	}

	var stats struct {
		NumParishes        int64
		NumChurchRegisters int64
		NumImages          int64
		EstimatedSize      int64
		NumDownloads       int64
		TotalDiskSize      int64
	}

	if err := db.WithContext(ctx).Raw(`
		SELECT
			(SELECT COUNT(*) FROM parishes WHERE deleted_at IS NULL) AS num_parishes,
			(SELECT COUNT(*) FROM registers WHERE deleted_at IS NULL) AS num_church_registers,
			(SELECT COUNT(*) FROM images WHERE deleted_at IS NULL) AS num_images,
			(SELECT COALESCE(SUM(content_length), 0) FROM images WHERE deleted_at IS NULL) AS estimated_size,
			(SELECT COUNT(*) FROM images WHERE downloaded = 1 AND deleted_at IS NULL) AS num_downloads,
			(SELECT COALESCE(SUM(size), 0) FROM images WHERE downloaded = 1 AND deleted_at IS NULL) AS total_disk_size
	`).Scan(&stats).Error; err != nil {
		return err
	}

	b.info.NumParishes = int(stats.NumParishes)
	b.info.NumChurchRegisters = int(stats.NumChurchRegisters)
	b.info.NumImages = int(stats.NumImages)
	b.info.EstimatedSize = stats.EstimatedSize
	b.info.NumDownloads = int(stats.NumDownloads)
	b.info.TotalDiskSize = stats.TotalDiskSize

	if !opts.LastSync.IsZero() {
		b.info.LastSync = opts.LastSync
	}
	if !opts.LastCacheUpdate.IsZero() {
		b.info.LastCacheUpdate = opts.LastCacheUpdate
	}

	b.info.VersionWhenUpdated = config.Version
	if err := db.WithContext(ctx).Save(&b.info).Error; err != nil {
		return err
	}

	return nil
}
