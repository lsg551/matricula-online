package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/defaults"
	"github.com/lsg551/matricula-online/internal/httpclient"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/lsg551/matricula-online/internal/util"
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
				Name:        "output",
				Aliases:     []string{"o"},
				Usage:       "output `DIRECTORY` to save church registers to",
				DefaultText: "./matricula-online/",
				TakesFile:   true,
			},
			statsFlag(),
			newParallelFlag("number of parallel downloads", 32),
			progressFlag(),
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
		outdir     = cmd.String("output")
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

	// Refuse an output location where no image can be saved before the first
	// request, so that a doomed run makes none.
	if err := checkWritable(userDirPath); err != nil {
		return cli.Exit(fmt.Errorf("cannot save images to %s: %w", userDirPath, err), 1)
	}

	if len(input) == 0 {
		if streamIsTerminal(cmd.Reader) {
			return cli.Exit("no input urls provided via arguments or stdin", 1)
		}
		stdin, err := readInput(cmd.Reader)
		if err != nil {
			return cli.Exit(err, 1)
		}
		if len(stdin) == 0 {
			return cli.Exit("no input urls provided via arguments or stdin", 1)
		}
		input = stdin
	}

	urls, duplicates, err := collectURLs(input, matricula.URLResourceRegister)
	if err != nil {
		return err
	}
	if duplicates > 0 {
		cliLogger.Warn(fmt.Sprintf("ignoring %d duplicate url%s", duplicates, ui.Plural(duplicates, "s")))
	}

	total := len(urls)
	// statusSink forwards retry updates to whichever progress renderer is
	// active for the current register
	statusSink := &progressSink{}
	client := httpclient.New(logger, httpclient.WithRetryStatus(statusSink.status))
	s := newScraper(ctx,
		matricula.WithLogger(logger),
		matricula.WithHTTPClient(client),
	)

	stats := &imageDownloadStats{
		total: total,
		start: time.Now(),
	}

	for idx, register := range urls {
		if ctx.Err() != nil {
			break
		}

		progressWriter, interactive := errWriterFromCtx(ctx)
		_, cp := colorprofilesFromCtx(ctx)
		progressSet := cmd.IsSet(progressFlagKey)
		progressOn := cmd.Bool(progressFlagKey)
		progress := ui.NewProgress(progressWriter, ui.ProgressOptions{
			// The page must be fetched before the number of images is known.
			// The total is set after ChurchRegisterSources returns.
			Total:       -1,
			Step:        idx + 1,
			Steps:       total,
			Label:       ui.FormatRegisterURL(register),
			Enabled:     !progressSet || progressOn,
			Interactive: interactive,
			Forced:      progressSet && progressOn,
			Color:       cp != colorprofile.NoTTY,
		})
		// Retry updates are transient state. Attach the sink before the page
		// fetch so a throttled register page is visible too.
		statusSink.set(progress)

		sources, err := s.ChurchRegisterSources(ctx, register.String())
		if err != nil {
			progress.Close()
			statusSink.set(nil)
			if ctx.Err() != nil {
				break // cancelled; do not report an expected error
			}
			stats.registersFailed.Add(1)
			cliLogger.Error("fetch source urls", "error", fmt.Errorf("%q: %w", register.String(), err))
			continue
		}
		totalReqs := len(sources)
		progress.SetTotal(totalReqs)
		stats.requested.Add(uint64(totalReqs))

		var wg sync.WaitGroup
		var (
			mu       sync.Mutex
			failures []error
		)

		imagesCh := s.ChurchRegisterImages(
			ctx,
			sources,
			matricula.WithConcurrency(int(concurrent)),
		)

		worker := func() {
			defer wg.Done()
			for img := range imagesCh {
				logger.Debug("worker received image result", "url", img.URL, "error", img.Error)
				err := handleImageResult(register, img, outdir, stats, logger)
				progress.Add(1)
				if err != nil {
					if ctx.Err() != nil || errors.Is(err, context.Canceled) {
						continue // user cancelled; suppress noisy expected errors
					}
					if progress.Active() {
						mu.Lock()
						failures = append(failures, err)
						mu.Unlock()
					} else {
						// Nothing is redrawing the line, so report it right away.
						cliLogger.Error("", "error", err)
					}
				}
			}
		}

		// At most one writer per image that can be in flight at the same
		// time: a register with fewer images than --parallel allows does
		// not start idle writers.
		for range min(int(concurrent), totalReqs) {
			wg.Add(1)
			go worker()
		}

		wg.Wait()
		progress.Close()
		statusSink.set(nil)

		// Report failures only now: while the progress line is live, log lines
		// would be overwritten by its redraw. Every entry here is a request
		// that failed for good; retries are invisible at this level and are
		// reported through the retry status instead.
		slices.SortFunc(failures, func(a, b error) int {
			return strings.Compare(a.Error(), b.Error())
		})
		for _, err := range failures {
			cliLogger.Error("", "error", err)
		}
	}

	stats.stop = time.Now()

	// --- print stats and result messages ---
	outcome := "completed"
	if stats.failed.Load() > 0 || stats.registersFailed.Load() > 0 {
		outcome = "completed with errors"
	}
	if ctx.Err() != nil {
		outcome = "cancelled"
	}

	fmt.Fprintf(cmd.Writer, "\nDownload of %d church register%s %s", stats.total, ui.Plural(stats.total, "s"), outcome)
	if n := stats.registersFailed.Load(); n > 0 {
		fmt.Fprintf(cmd.Writer, " (%d failed to fetch sources)", n)
	}
	fmt.Fprintln(cmd.Writer, ".")
	if printStats {
		printGetStats(stats, cmd.Writer)
	}
	if stats.succeeded.Load() > 0 {
		fmt.Fprintf(cmd.Writer, "\nImages have been saved to %s.\n", userDirPath)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	return incompleteError(stats)
}

// incompleteError reports failed downloads for the exit status, or nil if
// everything succeeded. A partial download is a failure.
func incompleteError(stats *imageDownloadStats) error {
	var problems []string
	if n := stats.registersFailed.Load(); n > 0 {
		problems = append(problems, fmt.Sprintf("%d church register%s could not be read", n, ui.Plural(n, "s")))
	}
	if n := stats.failed.Load(); n > 0 {
		problems = append(problems, fmt.Sprintf("%d image%s failed", n, ui.Plural(n, "s")))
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
	if err := img.Body.Close(); err != nil {
		logger.Error("close image response body", "error", err)
	}

	logger.Info(
		"saved image to file",
		"size", ui.HumanBytes(bytesWritten),
		"file", imgFilepath,
		"url", img.URL,
	)
	stats.succeeded.Add(1)
	stats.bytes.Add(bytesWritten)

	return nil
}

// printGetStats prints the statistics [imageDownloadStats] of the [get] command.
func printGetStats(stats *imageDownloadStats, w io.Writer) {
	fmt.Fprintf(w, "  Images requested: %d\n", stats.requested.Load())
	fmt.Fprintf(w, "  Images succeeded: %d\n", stats.succeeded.Load())
	fmt.Fprintf(w, "  Images failed:    %d\n", stats.failed.Load())
	fmt.Fprintf(w, "  Bytes downloaded: %s\n", ui.HumanBytes(stats.bytes.Load()))
	fmt.Fprintf(w, "  Elapsed time:     %s\n", stats.stop.Sub(stats.start).Truncate(time.Second))
}
