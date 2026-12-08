package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/defaults"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/lsg551/matricula-online/internal/util"
	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
)

func getCmd() *cli.Command {
	return &cli.Command{
		Name:  "get",
		Usage: "download a church register",
		Description: `Download one or more church registers. Provide the URL(s) of a church register
as an argument(s) or leave empty to read from STDIN (separated by newline). The
images will be saved to disk.

Example:
  matricula get https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/02/

This will download all images of the specified church register called "02" from
Chemnitz, Germany. Note that the url parameter '?pg=1' is optional.`,
		Suggest: true,
		Action:  get,
		Arguments: []cli.Argument{
			&cli.StringArgs{
				Name:      "url",
				Min:       0,
				Max:       -1,
				UsageText: "url(s) of church register(s) to download",
			},
		},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "output-dir",
				Aliases:     []string{"o"},
				Usage:       "output directory to save church registers to",
				DefaultText: "./matricula-online/",
			},
			statsFlag,
			newParallelFlag("number of parallel downloads", 32),
		},
	}
}

type imageDownloadStats struct {
	total     int           // total number of church registers to download
	start     time.Time     // time of first request
	stop      time.Time     // time of last completed request
	requested atomic.Uint64 // number of requested images
	succeeded atomic.Uint64 // number of successfully downloaded images
	failed    atomic.Uint64 // number of failed downloads
	// registersFailed counts church registers whose image sources could not be
	// fetched (so none of their images could even be requested).
	registersFailed atomic.Uint64
	bytes           atomic.Int64 // total bytes downloaded
}

// get is a subcommand that scrapes a church register page by its URL.
// For simplicity, it expects either a single URL as an argument or '-' to read
// multiple URLs from STDIN (one URL per line).
func get(ctx context.Context, cmd *cli.Command) error {
	var (
		input      = cmd.StringArgs("url")
		outdir     = cmd.String("output-dir")
		logger     = slog.Default()
		cliLogger  = cliLoggerFromCtx(ctx)
		printStats = cmd.Bool(statsFlagKey)
		concurrent = cmd.Uint8(parallelFlagKey)
		// used to guide the user to their final output location
		userDirPath string
	)

	if outdir != "" {
		p, err := filepath.Abs(outdir)
		if err != nil {
			return cli.Exit(fmt.Errorf("get absolute path %q: %w", outdir, err), 1)
		}
		userDirPath = p
	} else {
		defaultDir := filepath.Join(".", "matricula-online")
		p, err := filepath.Abs(defaultDir)
		if err != nil {
			return cli.Exit(fmt.Errorf("get absolute path %q: %w", defaultDir, err), 1)
		}
		userDirPath = p
	}

	if len(input) == 0 {
		if streamIsTerminal(cmd.Reader) {
			return cli.Exit("no input urls provided via arguments or stdin", 1)
		}
		stdin, err := readStdin(cmd.Reader)
		if err != nil {
			return cli.Exit(err, 1)
		}
		if len(stdin) == 0 {
			return cli.Exit("no input urls provided via arguments or stdin", 1)
		}
		input = stdin
	}

	urls, err := collectURLs(input, matricula.URLResourceRegister)
	if err != nil {
		return err
	}

	total := len(urls)
	s := newScraper(ctx, matricula.WithLogger(logger))

	stats := &imageDownloadStats{
		total: total,
		start: time.Now(),
	}

	// TODO: split this massive function into smaller ones

	for idx, register := range urls {

		sources, err := s.ChurchRegisterSources(ctx, register.String())
		if err != nil {
			stats.registersFailed.Add(1)
			cliLogger.Error("fetch source urls", "error", fmt.Errorf("%q: %w", register.String(), err))
			continue
		}
		totalReqs := len(sources)
		stats.requested.Add(uint64(totalReqs))

		// TODO: make the progressbar the dynamic one, support a static rendering
		// force static if logging is enabled
		//
		// TODO: use bubbletea's one for consistency

		// FIXME: setting --no-color works – but it prints the colour codes as raw text...

		_, cp := colorprofilesFromCtx(ctx)
		bar := progressbar.NewOptions(
			totalReqs,
			progressbar.OptionSetWriter(cmd.ErrWriter),
			progressbar.OptionEnableColorCodes(cp != colorprofile.NoTTY), // TODO: disable dynamically via isatty?
			progressbar.OptionSetDescription(
				fmt.Sprintf("[[cyan]%d/%d[reset]] %s", idx+1, total, ui.FormatRegisterURL(register)),
			),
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

		var wg sync.WaitGroup

		imagesCh := s.ChurchRegisterImages(
			ctx,
			sources,
			matricula.WithConcurrency(int(concurrent)),
		)

		worker := func() {
			defer wg.Done()
			for img := range imagesCh {
				logger.Debug("worker received image result", "url", img.URL, "error", img.Error)
				err := handleImageResult(register, img, outdir, stats, bar, logger)
				if err != nil {
					if ctx.Err() != nil || errors.Is(err, context.Canceled) {
						continue // user cancelled; suppress noisy expected errors
					}
					cliLogger.Error("", "error", err)
				}
			}
		}

		for range concurrent {
			wg.Add(1)
			go worker()
		}

		wg.Wait()
		bar.Exit()
		fmt.Fprintln(cmd.ErrWriter)
	}

	stats.stop = time.Now()
	if printStats {
		printGetStats(stats, userDirPath, cmd.Writer)
	}

	if err := ctx.Err(); err != nil {
		return err // cancelled or timed out
	}
	return incompleteError(stats)
}

// incompleteError reports failed downloads for the exit status, or nil if
// everything succeeded. A partial download is a failure.
func incompleteError(stats *imageDownloadStats) error {
	var problems []string
	if n := stats.registersFailed.Load(); n > 0 {
		problems = append(problems, fmt.Sprintf("%d church register%s could not be read", n, ui.Plural(int(n), "s")))
	}
	if n := stats.failed.Load(); n > 0 {
		problems = append(problems, fmt.Sprintf("%d image%s failed", n, ui.Plural(int(n), "s")))
	}
	if len(problems) == 0 {
		return nil
	}
	return cli.Exit(fmt.Errorf("download incomplete: %s", strings.Join(problems, ", ")), 1)
}

func handleImageResult(
	register matricula.URL,
	img matricula.Image,
	outdir string,
	stats *imageDownloadStats,
	bar *progressbar.ProgressBar,
	logger *slog.Logger,
) error {
	if img.Error != nil {
		stats.failed.Add(1)
		return fmt.Errorf("download image %q: %w", img.URL, img.Error)
	}
	// From now on, we own img.Body, so make sure to close it...

	var imgFilepath string // absolute path where the image will be saved

	fail := func() {
		if err := img.Body.Close(); err != nil {
			logger.Error("close image response body", "error", err)
		}
		stats.failed.Add(1)
	}

	// The output directory is a root prefix: the register hierarchy
	// (country/diocese/parish/register) is always kept, so registers with equal
	// image basenames cannot overwrite each other.
	prefix := outdir
	if prefix == "" {
		prefix = "matricula-online"
	}
	imgFilepath, err := defaults.ImageStorageLocation(register, &img, prefix)
	if err != nil {
		fail()
		return fmt.Errorf("determine path for image %q: %w", img.URL, err)
	}

	if err := os.MkdirAll(filepath.Dir(imgFilepath), 0o750); err != nil {
		fail()
		return fmt.Errorf("create directories for image %q: %w", img.URL, err)
	}

	bytesWritten, err := util.WriteImage(img.Body, imgFilepath)
	if err != nil {
		// ownership of img.Body is NOT transferred to writeImage,
		// so still need to close it
		fail()
		return fmt.Errorf("save image %q: %w", img.URL, err)
	}
	// close the body after successful download
	if err := img.Body.Close(); err != nil {
		logger.Error("close image response body", "error", err)
	}

	if img.ContentLength >= 0 && bytesWritten != img.ContentLength {
		logger.Error("ContentLength unequal bytes written",
			"content_length", img.ContentLength,
			"bytes_written", bytesWritten,
		)
	}

	logger.Info(
		"saved image to file",
		"size", ui.HumanBytes(bytesWritten),
		"file", imgFilepath,
		"url", img.URL,
	)
	bar.Add(1)
	stats.succeeded.Add(1)
	stats.bytes.Add(bytesWritten)

	return nil
}

// printGetStats prints the statistics [imageDownloadStats] of the [get] command.
func printGetStats(stats *imageDownloadStats, finalDirPath string, w io.Writer) {
	fmt.Fprintf(w, "\nDownload of %d church register%s completed", stats.total, ui.Plural(stats.total, "s"))
	if n := stats.registersFailed.Load(); n > 0 {
		fmt.Fprintf(w, " (%d failed to fetch sources)", n)
	}
	fmt.Fprintln(w, ".")
	fmt.Fprintf(w, "  Images requested: %d\n", stats.requested.Load())
	fmt.Fprintf(w, "  Images succeeded: %d\n", stats.succeeded.Load())
	fmt.Fprintf(w, "  Images failed:    %d\n", stats.failed.Load())
	fmt.Fprintf(w, "  Bytes downloaded: %s\n", ui.HumanBytes(stats.bytes.Load()))
	fmt.Fprintf(w, "  Time taken:       %s\n", stats.stop.Sub(stats.start).Truncate(time.Second))
	if stats.succeeded.Load() > 0 {
		fmt.Fprintf(w, "\nImages have been saved to %s.\n", finalDirPath)
	}
}
