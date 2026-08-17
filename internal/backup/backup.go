package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
	"github.com/lsg551/matricula-online/internal/config"
	"golang.org/x/mod/semver"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	sqlite "github.com/ncruces/go-sqlite3/gormlite"
)

var (
	// ErrNotInitialized is returned when an operation that requires an
	// initialized backup is attempted on a non-initialized backup.
	ErrNotInitialized = errors.New("backup not initialized")
	// ErrVersionConflict is returned when the major version of matricula that
	// created/updated the backup differs from the major version of the
	// currently running matricula.
	ErrVersionConflict = errors.New("version conflict between database and matricula version")

	// DefaultDataStoreRoot is the default directory in which (or in whose subdirs)
	// images will be stored.
	DefaultDataStoreRoot = filepath.Join(xdg.DataHome, "matricula", "images")
	// DefaultDatabasePath is the default path to the database file.
	DefaultDatabasePath = filepath.Join(xdg.DataHome, "matricula", "backup.db")
)

type Backup struct {
	log         *slog.Logger
	initialized bool   // whether the backup database has been initialized
	dbPath      string // path to the backup database file (may not exist yet)

	// BUG: this may be stale if another method updated the database meanwhile
	info info // cached info about the backup (if initialized)
}

type NewBackupOptions struct {
	// optional path to the database on disk instead of a default one
	DatabasePath string
	// optional logger instead of [slog.DiscardHandler]
	Logger *slog.Logger
}

// New creates a new [Backup] instance with optional options [NewBackupOptions].
func New(ctx context.Context, options NewBackupOptions) (*Backup, error) {
	var (
		log         slog.Logger
		dbPath      string
		initialized bool
		infoObj     info
	)

	if options.Logger != nil {
		log = *options.Logger
	} else {
		log = *slog.New(slog.DiscardHandler)
	}

	if options.DatabasePath != "" {
		if _, err := os.Stat(options.DatabasePath); err == nil {
			initialized = true
		}
		dbPath = options.DatabasePath
	} else {
		if _, err := os.Stat(DefaultDatabasePath); err == nil {
			initialized = true
		}
		dbPath = DefaultDatabasePath
	}

	if initialized {

		db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Silent),
		})
		if err != nil {
			return nil, err
		}
		if i, err := gorm.G[info](db).First(ctx); err != nil {
			return nil, err
		} else {
			infoObj = i
		}
	}

	return &Backup{
		log:         &log,
		dbPath:      dbPath,
		initialized: initialized,
		info:        infoObj,
	}, nil
}

// IsInitialized checks if the backup database has been initialized. If not,
// [Backup.Init] should be called to create and initialize the database before
// any other operations.
func (b *Backup) IsInitialized() bool {
	return b.initialized
}

type InitializationOptions struct {
	// optional path to the root directory where images will be stored,
	// instead of a default one
	DataStoreRoot string
}

// Init initializes the backup database with the options [InitialisationOptions].
// It creates the database, migrates the schema and creates metadata entries.
func (b *Backup) Init(ctx context.Context, options InitializationOptions) error {
	if b.initialized {
		return nil
	}

	var dataStoreRoot string

	if options.DataStoreRoot != "" {
		dataStoreRoot = options.DataStoreRoot
	} else {
		dataStoreRoot = DefaultDataStoreRoot
	}
	b.log.Debug("set data store root path", "data_store_root", dataStoreRoot)

	if err := os.MkdirAll(dataStoreRoot, 0o750); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}

	db, err := gorm.Open(sqlite.Open(b.dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return err
	}
	b.log.Debug("created database file", "db_path", b.dbPath)

	if err := db.AutoMigrate(
		&info{},
		&parish{},
		&register{},
		&image{},
	); err != nil {
		return err
	}
	b.log.Debug("migrated database schema")

	infoObj := info{
		VersionWhenCreated: config.Version,
		VersionWhenUpdated: config.Version,
		DataStoreRoot:      dataStoreRoot,
	}
	if err := gorm.G[info](db).Create(ctx, &infoObj); err != nil {
		return err
	}
	b.info = infoObj
	b.log.Debug("created backup metadata", "info", infoObj)

	b.initialized = true
	b.log.Info("backup initialized successfully")
	return nil
}

// IsCompatibleVersion checks if the major version of matricula that created or
// last updated the backup matches the major version of the currently running
// matricula.
//
// FIXME: this may not necessarily be true for v0.x.x versions and minor version
// upgrades. Research how other applications handle this. Maybe bake a compatibility
// matrix into the binary to check against and provide db migration scripts for
// incompatible versions?
func (b *Backup) IsCompatibleVersion() (bool, error) {
	if !b.IsInitialized() {
		return false, ErrNotInitialized
	}

	dbVersion := b.info.VersionWhenUpdated
	selfVersion := config.Version

	if semver.Major(dbVersion) == "" {
		return false, fmt.Errorf("invalid semver version of database: %q", dbVersion)
	}
	if semver.Major(selfVersion) == "" {
		return false, fmt.Errorf("invalid semver version of matricula: %q", selfVersion)
	}

	return semver.Major(dbVersion) == semver.Major(selfVersion), nil
}
