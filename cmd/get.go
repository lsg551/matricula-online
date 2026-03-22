package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/defaults"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/lsg551/matricula-online/internal/util"
	"github.com/schollz/progressbar/v3"
	"github.com/urfave/cli/v3"
)

// BUG: when downloading a few images (~160), a lot of these erors occured:
// save image "http://hosted-images.matricula-online.eu/images/matricula/BiADM/Matricula-KB/Chemnitz/Tote%20Chemnitz/Tote%20Chemnitz%201871-1881/IMG_8175.jpg":
// write file "/home/luisschulte/Developer/personal/matricula-online/matricula-online/deutschland/dresden/chemnitz/11/IMG_8175.jpg":
// context canceled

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
			DefaultText: "./matricula-online/",
		},
		statsFlag,
	},
}

type imageDownloadStats struct {
	total     uint64        // total number of images to download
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
		input      = cmd.StringArgs("url")
		urls       []matricula.URL
		outdir     = cmd.String("output-dir")
		logger     = loggerFromCtx(ctx)
		printStats = cmd.Bool(statsFlagKey)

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
	s := matricula.NewScraper(matricula.WithLogger(logger))

	stats := &imageDownloadStats{
		total: uint64(total),
		start: time.Now(),
	}

	// TODO: split this massive function into smaller ones

	for idx, register := range urls {

		sources, err := s.ChurchRegisterSources(ctx, register.String())
		if err != nil {
			fmt.Fprintf(cmd.ErrWriter, "fetch source urls for %q: %v\n", register.String(), err)
			continue
		}
		totalReqs := len(sources)
		stats.requested.Add(uint64(totalReqs))

		// TODO: add an option for non-interactive mode where only status
		// messages are printed instead
		// TODO: use bubbletea's progress bar instead (just so I don't have to use two different libraries)

		bar := progressbar.NewOptions(
			totalReqs,
			progressbar.OptionSetWriter(cmd.ErrWriter),
			progressbar.OptionEnableColorCodes(true), // TODO: disable dynamically via isatty?
			progressbar.OptionSetDescription(
				fmt.Sprintf("[[cyan]%d/%d[reset]] %s", idx+1, total, ui.FormatRegisterUrl(register)),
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

		imagesCh := s.ChurchRegisterImages(ctx, sources)

		for imagesCh != nil {
			select {
			case <-ctx.Done():
				stats.stop = time.Now()
				if printStats {
					printGetStats(stats, userDirPath, cmd.Writer)
				}
				return ctx.Err()

			case img, ok := <-imagesCh:
				if !ok {
					imagesCh = nil
					continue
				}

				if img.Error != nil {
					stats.failed.Add(1)
					fmt.Fprintf(cmd.ErrWriter, "download image %q: %v\n", img.Url, img.Error)
					continue
				}
				// From now on, we own img.Body, so make sure to close it...

				var imgFilepath string // absolute path where the image will be saved

				fail := func() {
					img.Body.Close()
					stats.failed.Add(1)
				}

				if outdir != "" { // user provided output directory
					filename, err := defaults.ImageFilename(&img)
					if err != nil {
						fail()
						fmt.Fprintf(cmd.ErrWriter, "determine filename for image %q: %v\n", img.Url, err)
						continue
					}
					imgFilepath, err = filepath.Abs(filepath.Join(outdir, filename))
					if err != nil {
						fail()
						fmt.Fprintf(cmd.ErrWriter, "determine path for image %q: %v\n", img.Url, err)
						continue
					}
				} else { // default location
					imgFilepath, err = defaults.ImageStorageLocation(register, &img, "matricula-online")
					if err != nil {
						fail()
						fmt.Fprintf(cmd.ErrWriter, "determine path for image %q: %v\n", img.Url, err)
						continue
					}
				}

				if err := os.MkdirAll(filepath.Dir(imgFilepath), 0o755); err != nil {
					fail()
					fmt.Fprintf(cmd.ErrWriter, "create directories for image %q: %v\n", img.Url, err)
					continue
				}

				bytesWritten, err := util.WriteImage(img.Body, imgFilepath)
				if err != nil {
					// ownership of img.Body is NOT transferred to writeImage,
					// so still need to close it
					fail()
					fmt.Fprintf(cmd.ErrWriter, "save image %q: %v\n", img.Url, err)
					continue
				}
				img.Body.Close() // close the body after successful download

				bar.Add(1)
				stats.succeeded.Add(1)
				stats.bytes.Add(uint64(bytesWritten))
			}
		}

		bar.Exit()
		fmt.Fprintln(cmd.ErrWriter)
	}

	stats.stop = time.Now()
	if printStats {
		printGetStats(stats, userDirPath, cmd.Writer)
	}

	return nil
}

// printGetStats prints the statistics [imageDownloadStats] of the [get] command.
func printGetStats(stats *imageDownloadStats, finalDirPath string, w io.Writer) {
	fmt.Fprintf(w, "\nDownload of %d church register%s completed.\n", stats.total, ui.Plural(int(stats.total), "s"))
	fmt.Fprintf(w, "  Images requested: %d\n", stats.requested.Load())
	fmt.Fprintf(w, "  Images succeeded: %d\n", stats.succeeded.Load())
	fmt.Fprintf(w, "  Images failed:    %d\n", stats.failed.Load())
	fmt.Fprintf(w, "  Bytes downloaded: %s\n", ui.HumanBytes(stats.bytes.Load()))
	fmt.Fprintf(w, "  Time taken:       %s\n", stats.stop.Sub(stats.start).Truncate(time.Second))
	if stats.succeeded.Load() > 0 {
		fmt.Fprintf(w, "\nImages have been saved to %s.\n", finalDirPath)
	}
}
