//go:build experimental

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lsg551/matricula-online/internal/backup"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/lsg551/matricula-online/internal/ui/backupui"
	"github.com/urfave/cli/v3"
)

const (
	// If the last cache update was more than this value ago, warn the user.
	cacheUpdateStaleAfter = 24 * 30 * time.Hour // ~ 1 month
)

func backupCmd() *cli.Command {
	return &cli.Command{
		Name:    "backup",
		Aliases: []string{"b"},
		Usage:   "manage your local backup of Matricula Online",
		Description: `The backup commands allow to create and manage a local backup of Matricula
Online. Backing up Matricula Online consists of two steps:

	1. update: mirrors the remote state of Matricula Online in a local database
	2. sync: downloads the images that are tracked in the local database

You are not restricted to a single backup. To use multiple backups or just use
a different path, use the --database flag to specify a path.`,
		DefaultCommand: "info",
		Commands: []*cli.Command{
			{
				Name:        "init",
				Usage:       "initialize a new backup",
				Description: ``,
				Action:      initBackup,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "storage",
						Usage:       "directory where the images will be stored",
						TakesFile:   true,
						DefaultText: backup.DefaultDataStoreRoot,
					},
				},
			},
			{
				Name:        "info",
				Usage:       "show information about the backup",
				Description: ``,
				Action:      showBackupInfo,
			},
			// TODO: allow updating only specific entities:
			// - parishes (-> query search results)
			// - church registers (-> re-query known parishes)
			// - image sources (-> re-query known church registers)
			// TODO: allow updating with specific search filters:
			// - normal search filters
			// - filtering by country or region
			// - filtering by parish (via exact url)
			{
				Name:        "update",
				Usage:       "update the local cache to mirror the remote state",
				Description: ``,
				Action:      updateBackupCache,
				Flags: []cli.Flag{
					// &cli.BoolWithInverseFlag{ // TODO: implement support
					// 	Name:  "skip-rediscovered",
					// 	Usage: "skip already cached parished",
					// 	Value: true,
					// },
					&cli.BoolWithInverseFlag{
						Name:     "hide-rediscovered",
						Category: "ui-options",
						Usage:    "do not print parishes already up to date",
						Value:    false,
					},
				},
			},
			// TODO: allow to
			// - download only image sources w/ Downloded=false
			// - re-validate already downloaded images
			// - do both at the same time
			{
				Name:        "sync",
				Usage:       "download all tracked images",
				Description: ``,
				Action:      syncBackup,
			},
			// TODO: add a `stat` command that calculates various stats
			// - should have a filter that applies to the url path, so that /deutschland/dresden/*
			//   can easily be used as an effective filter to only calculate stats for a specific
			//   region; can easily be implemented with a SQL query like `WHERE url_path LIKE '/deutschland/dresden/%'`
			// - count of parishes, church registers, image sources
			// - count of downloaded images
			// - total disk size of downloaded images
			// TODO: add a command `search` that allows to query the local database
			// with the same url-style filter as well as full-text search with
			// filters to restrict search to certain fields or tables

			// TODO: add a command `revalidate`, `check-health` `sanity-check` that
			// - counts the db rows instead of loading the info object and corrects errors
			// - checks if the downloaded images are still where the database expects them
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "database",
				Aliases:     []string{"db"},
				Usage:       "database file to use",
				TakesFile:   true,
				DefaultText: backup.DefaultDatabasePath,
			},
			// TODO: add a flag --export that writes the db metadata as `metadata.json` files
			// into the folders of the actual backup
			// TODO: maybe add a flag --import (to the 'init' command) that reverses this operation
		},
	}
}

// extraCommands adds the experimental commands to the CLI.
func extraCommands() []*cli.Command {
	return []*cli.Command{backupCmd()}
}

// showBackupInfo shows basic information about the backup. Basically, it only
// lists the information from [backup.info], the backup metadata.
func showBackupInfo(ctx context.Context, cmd *cli.Command) error {
	log := slog.Default()
	b, err := backup.New(ctx, backup.NewBackupOptions{Logger: log})
	if err != nil {
		return cli.Exit(fmt.Errorf("load backup info: %w", err), 1)
	}
	if !b.IsInitialized() {
		// TODO: main prepends a "Error: " ... can this be removed?
		// BUG: somehow an extra newline is printed after the text...
		return cli.Exit(fmt.Sprintln(
			"No backup created yet.",
			"Run `matricula backup init` to create a new one.",
		), 1)
	}

	w := cmd.Writer

	dbPath, _ := b.DatabasePath() // initialized, no error expected
	info, _ := b.Info()           // initialized, no error expected

	lastCacheUpdateStr := "never"
	if !info.LastCacheUpdate.IsZero() {
		lastCacheUpdateStr = info.LastCacheUpdate.Format("2006-01-02 15:04:05")
	}
	lastSyncStr := "never"
	if !info.LastSync.IsZero() {
		lastSyncStr = info.LastSync.Format("2006-01-02 15:04:05")
	}

	percentImagesDownloaded := 0.0
	if info.NumImages > 0 {
		percentImagesDownloaded = float64(info.NumDownloads) / float64(info.NumImages) * 100
	}
	percentBytesDownloaded := 0.0
	if info.EstimatedSize > 0 {
		percentBytesDownloaded = float64(info.TotalDiskSize) / float64(info.EstimatedSize) * 100
	}

	fmt.Fprintf(w, "Database created     :  %s\n", info.CreatedAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(w, "Database version     :  %s\n", info.VersionWhenUpdated)
	fmt.Fprintf(w, "Database file        :  %s\n", dbPath)
	fmt.Fprintf(w, "Images directory     :  %s\n", info.DataStoreRoot)
	fmt.Fprintf(w, "Last cache update    :  %s\n", lastCacheUpdateStr)
	fmt.Fprintf(w, "Last synchronization :  %s\n", lastSyncStr)
	fmt.Fprintf(w, "Tracked\n")
	fmt.Fprintf(w, "├─ Parishes          :  %d\n", info.NumParishes)
	fmt.Fprintf(w, "├─ Registers         :  %d\n", info.NumChurchRegisters)
	fmt.Fprintf(w, "└─ Images            :  %d\n", info.NumImages)
	fmt.Fprintf(w, "   └─ Size           :  %s\n", ui.HumanBytes(info.EstimatedSize))
	fmt.Fprintf(w, "Downloaded\n")
	fmt.Fprintf(w, "└─ Images            :  %d (%.1f%%)\n",
		info.NumDownloads, percentImagesDownloaded*100,
	)
	fmt.Fprintf(w, "   └─ Size           :  %s (%.1f%%)\n",
		ui.HumanBytes(info.TotalDiskSize),
		percentBytesDownloaded*100,
	)

	return nil
}

// initBackup calls [backup.Backup.Init] to initialize a new backup.
func initBackup(ctx context.Context, cmd *cli.Command) error {
	log := slog.Default()
	cliLogger := cliLoggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}
	if b.IsInitialized() {
		return cli.Exit(fmt.Errorf("Backup already initialized"), 1)
	}

	if err := b.Init(ctx, backup.InitializationOptions{
		DataStoreRoot: cmd.StringArg("storage"),
	}); err != nil {
		return cli.Exit(fmt.Errorf("initialize backup: %w", err), 1)
	}

	cliLogger.Info("Backup initialized successfully.")
	return nil
}

func renderOptions(ctx context.Context, cmd *cli.Command) backupui.RenderOptions {
	_, cp := colorprofilesFromCtx(ctx)
	return backupui.RenderOptions{
		Logger:       slog.Default(),
		Writer:       cmd.ErrWriter,
		Colorprofile: cp,
		Interactive:  streamIsTerminal(cmd.ErrWriter),
	}
}

// BUG: this won't work for parishes that are not yet completed!
// The issue is not dbCleanup – but the bakckup implementation itself, which
// only writes completed parishes.
// FIXME: on context cancellation, also write incompleted parishes...
// This would require new logic though, because a parish is marked as
// completed once completely scraped...

// dbCleanup is a helper that uses [backup.Backup.UpdateStats] to update the
// database after a sync or cache update. It should always be invoked, i.e.,
// either (a) after a complete run or (b) if the user cancelled early.
//
// It creates a new signla-aware context that is caneled upon SIGINT/TERM. The
// context error will be returned in this case.
//
// NOTE: dbCleanup prints a user message via the CLI logger and returns an error
// that may bubble up; the cancellation is handled on the signal-aware context
// created here, so it bypasses [main]'s context cancellation handling.
func dbCleanup(cliLogger *slog.Logger, b *backup.Backup, opts backup.UpdateStatsOptions) error {
	cliLogger.Info("Operation cancelled. Updating database, please wait... (press Ctrl+C to abort)")
	// acquire a new signal-aware context because the previous one has
	// been cancelled / shadowed by the cache update's context
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := b.UpdateStats(sigCtx, opts); err != nil {
		return err
	}
	return nil
}

func updateBackupCache(ctx context.Context, cmd *cli.Command) error {
	log := slog.Default()
	cliLogger := cliLoggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}
	if !b.IsInitialized() {
		return cli.Exit(fmt.Sprintln(
			"No backup created yet.",
			"Run `matricula backup init` to create a new one.",
		), 1)
	}

	w := cmd.ErrWriter

	info, err := b.Info()
	if err != nil {
		return cli.Exit(fmt.Errorf("get backup info: %w", err), 1)
	}

	lastCacheUpdateStr := "never"
	if !info.LastCacheUpdate.IsZero() {
		lastCacheUpdateStr = info.LastCacheUpdate.Format("2006-01-02 15:04:05")
	}
	fmt.Fprintf(w, "Last cache update: %s\n", lastCacheUpdateStr)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	statusCh, err := b.UpdateCache(ctx)
	if err != nil {
		return cli.Exit(fmt.Errorf("update backup cache: %w", err), 1)
	}

	if err := backupui.RenderCacheUpdate(ctx, cancel, statusCh, renderOptions(ctx, cmd), backupui.RenderCacheUpdateOptions{
		HideAlreadyCached: cmd.Bool("hide-rediscovered"),
	}); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// HACK: suppress `main` context cancelation printing if dbCleanup is
			// successful; if dbCleanup is also cancelled, the information is printed
			// twice... maybe change this in the future
			return dbCleanup(cliLogger, b, backup.UpdateStatsOptions{LastCacheUpdate: time.Now()})
		} else {
			return cli.Exit(fmt.Errorf("render cache update: %w", err), 1)
		}
	} else {
		cliLogger.Info("Cache update completed.")
	}

	return dbCleanup(cliLogger, b, backup.UpdateStatsOptions{LastCacheUpdate: time.Now()})
}

func syncBackup(ctx context.Context, cmd *cli.Command) error {
	log := slog.Default()
	cliLogger := cliLoggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}
	if !b.IsInitialized() {
		return cli.Exit(fmt.Sprintln(
			"No backup created yet.",
			"Run `matricula backup init` to create a new one.",
		), 1)
	}

	w := cmd.ErrWriter

	info, err := b.Info()
	if err != nil {
		return cli.Exit(fmt.Errorf("get backup info: %w", err), 1)
	}

	// if the cache was updated more than [cacheUpdateStaleAfter] ago, warn the
	// user that the backup might be out of date, because the remote state of
	// Matricula Online might have changed since then
	if time.Since(info.LastCacheUpdate) > cacheUpdateStaleAfter {
		cliLogger.Warn(fmt.Sprintf(
			"the cache was last updated on %s (%d days ago). The cache might be stale; consider running `matricula backup update` first.",
			info.LastCacheUpdate.Format("2006-01-02"),
			int(time.Since(info.LastCacheUpdate).Hours()/24),
		))
	}

	lastSyncStr := "never"
	if !info.LastSync.IsZero() {
		lastSyncStr = info.LastSync.Format("2006-01-02 15:04:05")
	}
	fmt.Fprintf(w, "Last synchronization: %s\n", lastSyncStr)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	eventCh, target, err := b.Sync(ctx)
	if err != nil {
		return cli.Exit(fmt.Errorf("sync backup: %w", err), 1)
	}

	if target.ImagesToDownload == 0 {
		fmt.Fprintf(w,
			"All tracked %d images have already been downloaded (%s).",
			info.NumImages, ui.HumanBytes(info.TotalDiskSize),
		)
		return nil
	}

	fmt.Fprintf(w,
		"\nFrom %d tracked images (%s), %d images have been downloaded (%s).\n",
		info.NumImages, ui.HumanBytes(info.EstimatedSize),
		target.ImagesDownloaded, ui.HumanBytes(target.ImagesDownloadedSize),
	)
	fmt.Fprintf(w,
		"Downloading remaining %d images (%s)...\n",
		target.ImagesToDownload, ui.HumanBytes(target.ImagesToDownloadSize),
	)
	fmt.Fprintln(w)

	if err := backupui.RenderSync(ctx, cancel, eventCh, target, renderOptions(ctx, cmd)); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return dbCleanup(cliLogger, b, backup.UpdateStatsOptions{LastSync: time.Now()})
		} else {
			return cli.Exit(fmt.Errorf("render synchronization: %w", err), 1)
		}
	} else {
		cliLogger.Info("Synchronization completed.")
	}

	return dbCleanup(cliLogger, b, backup.UpdateStatsOptions{LastSync: time.Now()})
}
