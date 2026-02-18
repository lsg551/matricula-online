package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/lsg551/matricula-online/internal/util"
	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
)

var getCmd = &cli.Command{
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
			DefaultText: ".",
		},
	},
}

// readInput reads either from the provided argument or from STDIN if the
// argument is empty. It returns a slice of validated church register URLs.
// If any URL is invalid, an error is returned.
func readInput(arg string) ([]matricula.URL, error) {
	var args []string
	if arg == "" {
		urls, err := util.StdinLines()
		if err != nil {
			return nil, err
		}
		args = urls
	} else {
		args = []string{arg}
	}

	var urls []matricula.URL
	for _, raw := range args {
		u, err := validateUrl(raw, matricula.UrlResourceRegister)
		if err != nil {
			return nil, err
		}
		urls = append(urls, u)
	}

	return urls, nil
}

// designatedOutputDir determines the output directory (minus the filename) for
// the given image. It uses the church register's url hierarchy to create a
// suitable directory structure in the current working directory.
func designatedOutputDir(churchRegister matricula.URL) (string, error) {
	segments, err := churchRegister.Parts()
	if err != nil {
		return "", err
	}
	outdir := filepath.Join(".", segments.Country, segments.Diocese, segments.Parish, segments.Register)
	return outdir, nil
}

// designatedFilename determines the filename for the given image.
//
// Heuristic:
//  1. Use the image's URL if it includes a filename
//  2. Use the Content-Disposition header if it includes a filename
//  3. Use the image's title if available
//  4. Fallback to hash + Content-Type extension
func designatedFilename(
	result *matricula.Image,
) (string, error) {

	imgUrl, err := url.Parse(result.Url)
	if err != nil {
		return "", fmt.Errorf("parse url %q: %v", result.Url, err)
	}

	u, err := util.UrlFilename(*imgUrl)
	if err != nil {
		return "", fmt.Errorf("extract filename from url %q: %v", result.Url, err)
	}

	// TODO: implement other heuristics

	return u, nil

}

func designatedPath(
	churchRegister matricula.URL,
	result *matricula.Image,
	userPreference string, // potentially empty flag
) (string, error) {
	var outdir string
	if userPreference != "" {
		outdir = userPreference
	} else {
		o, err := designatedOutputDir(churchRegister)
		if err != nil {
			return "", fmt.Errorf("determine output dir: %w", err)
		}
		outdir = o
	}
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return "", fmt.Errorf("create directory %q: %v", outdir, err)
	}
	filename, err := designatedFilename(result)
	if err != nil {
		return "", fmt.Errorf("determine filename: %w", err)
	}
	path := filepath.Join(outdir, filename)
	return path, nil
}

type imageDownloadStats struct {
	start     time.Time     // time of first request
	stop      time.Time     // time of last completed request
	requested atomic.Uint64 // number of requested images
	succeeded atomic.Uint64 // number of successfully downloaded images
	failed    atomic.Uint64 // number of failed downloads
	bytes     atomic.Uint64 // total bytes downloaded
}

// get is a subcommand that scrapes a church register page by its URL.
// For simplicity, it expects either a single URL as an argument or '-' to read
// multiple URLs from STDIN (one URL per line).
func get(ctx context.Context, cmd *cli.Command) error {
	var (
		input  = cmd.StringArgs("url")
		urls   []matricula.URL
		outdir = cmd.String("output-dir")
		logger = loggerFromCtx(ctx)

		// populate later; used to guide the user to their final output location
		finalDirPath string
	)

	if len(input) == 0 {
		stdin, err := readStdin()
		if err != nil {
			return cli.Exit(err, 1)
		}
		input = stdin
	}

	for i, u := range input {
		url, err := validateUrl(u, matricula.UrlResourceRegister)
		if err != nil && errors.Is(err, matricula.ErrInvalidURL) {
			return cli.Exit(fmt.Sprintf("invalid matricula url (#%d): %s", i+1, u), 1)
		}
		if err != nil && errors.Is(err, matricula.ErrUnknownResource) {
			return cli.Exit(fmt.Sprintf("url not a church register (#%d): %s", i+1, u), 1)
		}
		if err != nil {
			return cli.Exit(fmt.Errorf("parsing url (#%d): %s: %w", i+1, u, err), 1)
		}
		urls = append(urls, url)
	}

	total := len(urls)
	s := matricula.NewScraper(&matricula.ScraperOptions{
		Logger: logger,
	})

	stats := &imageDownloadStats{
		start: time.Now(),
	}

	for idx, register := range urls {

		sources, err := s.ChurchRegisterSources(ctx, register)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch sourcea urls for %q: %v\n", register.String(), err)
			continue
		}
		totalReqs := len(sources)
		stats.requested.Add(uint64(totalReqs))

		fmt.Printf("[%d/%d] Downloading %s\n", idx+1, total, register.String())
		bar := progressbar.Default(int64(totalReqs), "downloading")

		imagesCh, errCh := s.ChurchRegisterImages(ctx, sources)

		for {
			if imagesCh == nil && errCh == nil {
				break
			}

			select {
			case <-ctx.Done():
				if errors.Is(ctx.Err(), context.Canceled) {
					fmt.Fprintf(os.Stderr, "operation canceled by user\n")
				}
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					fmt.Fprintf(os.Stderr, "operation timed out\n")
				}
				return nil // exit gracefully

			case img, ok := <-imagesCh:
				if !ok {
					imagesCh = nil
					continue
				}
				path, err := designatedPath(register, &img, outdir)
				if err != nil {
					fmt.Fprintf(os.Stderr, "determine path for image %q: %v\n", img.Url, err)
					continue
				}
				if finalDirPath == "" {
					// TODO: handle errors
					if d, err := designatedOutputDir(register); err == nil {
						finalDirPath, _ = filepath.Abs(d)
					}
				}
				f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					fmt.Fprintf(os.Stderr, "open file %q: %v\n", path, err)
					continue
				}
				defer f.Close()
				b, err := f.Write(img.Data)
				if err != nil {
					fmt.Fprintf(os.Stderr, "write file %q: %v\n", path, err)
					continue
				}
				bar.Add(1)
				stats.succeeded.Add(1)
				stats.bytes.Add(uint64(b))

			case err, ok := <-errCh:
				if !ok {
					errCh = nil
					continue
				}
				stats.failed.Add(1)
				fmt.Fprintf(os.Stderr, "download image %q: %v\n", err.Url, err.Err)
			}
		}

		bar.Exit()
		fmt.Println()
	}

	stats.stop = time.Now()

	fmt.Printf("\nDownload of %d church registers completed.\n", total)
	fmt.Printf("  Images requested: %d\n", stats.requested.Load())
	fmt.Printf("  Images succeeded: %d\n", stats.succeeded.Load())
	fmt.Printf("  Images failed:    %d\n", stats.failed.Load())
	fmt.Printf("  Bytes downloaded: %s\n", ui.HumanBytes(stats.bytes.Load()))
	fmt.Printf("  Time taken:       %s\n", stats.stop.Sub(stats.start).Truncate(time.Second))

	fmt.Printf("\nImages have been saved to %s.\n", finalDirPath)

	return nil
}
