package main

import (
	"context"
	"fmt"
	"os"

	"github.com/lsg551/matricula-online/internal/backup"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
)

var backupCmd = &cli.Command{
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
		// TODO: maybe add a flag --import that reverses this operation
	},
}

// showBackupInfo shows basic information about the backup. Basically, it only
// lists the information from [backup.info], the backup metadata.
func showBackupInfo(ctx context.Context, cmd *cli.Command) error {
	log := loggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{Logger: log})
	if err != nil {
		return cli.Exit(fmt.Errorf("load backup info: %w", err), 1)
	}

	if !b.IsInitialized() {
		return cli.Exit(fmt.Sprintln(
			"No backup created yet.",
			"Run `matricula backup init` to create a new one.",
		), 1)
	}

	w := os.Stderr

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
	fmt.Fprintf(w, "   └─ Size           :  %s\n", ui.HumanBytes(uint64(info.EstimatedSize)))
	fmt.Fprintf(w, "Downloaded\n")
	fmt.Fprintf(w, "└─ Images            :  %d (%.1f%%)\n",
		info.NumDownloads, percentImagesDownloaded*100,
	)
	fmt.Fprintf(w, "   └─ Size           :  %s (%.1f%%)\n",
		ui.HumanBytes(uint64(info.TotalDiskSize)),
		percentBytesDownloaded*100,
	)

	return nil
}

// initBackup calls [backup.Backup.Init] to initialize a new backup.
func initBackup(ctx context.Context, cmd *cli.Command) error {
	log := loggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}

	if b.IsInitialized() {
		return cli.Exit(fmt.Sprintln("Backup already initialized."), 1)
	}

	if err := b.Init(ctx, backup.InitializationOptions{
		DataStoreRoot: cmd.StringArg("storage"),
	}); err != nil {
		return cli.Exit(fmt.Errorf("initialize backup: %w", err), 1)
	}

	fmt.Println("Backup initialized successfully.")
	return nil
}

// TODO: show a dynamic TUI with
// - progress bar for search results (=parishes)
// - counters for
//    - parishes
//    - church registers
//    - image sources
//    - skipped entities
//    - missing entities

func updateBackupCache(ctx context.Context, cmd *cli.Command) error {
	log := loggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}

	info, err := b.Info()
	if err != nil {
		return cli.Exit(fmt.Errorf("get backup info: %w", err), 1)
	}

	lastCacheUpdateStr := "never"
	if !info.LastCacheUpdate.IsZero() {
		lastCacheUpdateStr = info.LastCacheUpdate.Format("2006-01-02 15:04:05")
	}
	fmt.Printf("Last cache update: %s\n", lastCacheUpdateStr)

	statusCh, err := b.UpdateCache(ctx)
	if err != nil {
		return cli.Exit(fmt.Errorf("update backup cache: %w", err), 1)
	}

	if err := ui.RenderCacheUpdate(ctx, statusCh, os.Stdout); err != nil {
		if !printCtxErr(ctx) {
			return cli.Exit(fmt.Errorf("render cache update status: %w", err), 1)
		}
	} else {
		fmt.Println("Cache update completed.")
	}

	return nil
}

func syncBackup(ctx context.Context, cmd *cli.Command) error {
	log := loggerFromCtx(ctx)
	b, err := backup.New(ctx, backup.NewBackupOptions{
		Logger:       log,
		DatabasePath: cmd.String("database"),
	})
	if err != nil {
		return cli.Exit(fmt.Errorf("create backup instance: %w", err), 1)
	}

	info, err := b.Info()
	if err != nil {
		return cli.Exit(fmt.Errorf("get backup info: %w", err), 1)
	}

	lastSyncStr := "never"
	if !info.LastSync.IsZero() {
		lastSyncStr = info.LastSync.Format("2006-01-02 15:04:05")
	}
	fmt.Printf("Last synchronization: %s\n", lastSyncStr)

	eventCh, total, err := b.Sync(ctx)
	if err != nil {
		return cli.Exit(fmt.Errorf("sync backup: %w", err), 1)
	}

	// TODO: maybe set current=already-downloaded
	bar := progressbar.NewOptions(
		int(total),
		progressbar.OptionSetWriter(os.Stdout),
		progressbar.OptionEnableColorCodes(true), // TODO: disable dynamically via isatty?
		progressbar.OptionSetDescription("downloading images (0 B)"),
		progressbar.OptionSetRenderBlankState(true),
		progressbar.OptionShowCount(),
		progressbar.OptionShowElapsedTimeOnFinish(),
		progressbar.OptionFullWidth(),
		progressbar.OptionSetTheme(progressbar.Theme{
			Saucer:        "[green]=[reset]",
			SaucerHead:    "[green]>[reset]",
			SaucerPadding: " ",
			BarStart:      "[",
			BarEnd:        "]",
		}),
	)

	for {
		if eventCh == nil {
			break
		}

		select {
		case <-ctx.Done():
			// drain synchronously so producer goroutine can finish
			// its deferred DB write before the process exits
			for range eventCh {
			}

			printCtxErr(ctx)
			return nil

		case event, ok := <-eventCh:
			if !ok {
				return nil // channel closed, we're done
			}

			switch e := event.(type) {
			case backup.SyncEventProgress:
				bar.Describe(fmt.Sprintf("downloading images (%s)", ui.HumanBytes(e.BytesDownloaded)))
				bar.Set(int(e.Current))

			case backup.SyncEventError:
				fmt.Fprintf(os.Stderr, "Error: %v\n", e.Error)

			case backup.SyncEventStop:
				fmt.Fprintf(os.Stderr, "Stopping synchronization.\n")
				return nil
			}
		}
	}

	fmt.Println("\nSynchronization completed.")

	return nil
}
