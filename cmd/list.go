package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/urfave/cli/v3"
	"golang.org/x/sync/errgroup"
)

// Number of concurrent goroutines to request and parse parish registers by
// default. Also the maximum concurrency level if the user does not specify
// one explicitly and.
const listCmdDefaultConcurrency = 10

var listCmd = &cli.Command{
	Name:   "list",
	Action: handleListCmd,
	Usage:  "list church registers of a parish",
	Description: `List all church registers available for the specified parish URL(s). Or leave
empty to read from STDIN (separated by newline). Output is written to STDOUT by
default unless --output is specified.
	
Example:
	matricula list https://data.matricula-online.eu/de/deutschland/dresden/chemnitz/

This will list all church registers, including any metadata available (like time
span, type, etc.), for the parish of Chemnitz, Germany.`,
	Suggest: true,
	Arguments: []cli.Argument{
		&cli.StringArgs{
			Name:      "url",
			Min:       0,
			Max:       -1,
			UsageText: "church register URL(s) to list church registers for",
		},
	},
	Flags: []cli.Flag{
		formatFlag,
		outputFlag,
		parallelFlag,
		// TODO: optionally add --progress that show a progress bar (tty)
		// or prints messages (non-tty) to stderr; could be useful if a lot
		// of parish urls are provided
	},
}

// handleListCmd takes care of [listCmd], specifically parsing and validating
// arguments and flags, before delegating the actual work to [listChurchRegisters].
func handleListCmd(ctx context.Context, cmd *cli.Command) error {

	var (
		input      = cmd.StringArgs("url")
		urls       []matricula.URL
		concurrent = cmd.Uint8(parallelFlagKey)
		logger     = loggerFromCtx(ctx)
	)

	outWriter, exp, err := validateOutputAndFormat(
		cmd.String(outputFlagKey),
		cmd.String(formatFlagKey),
		cmd.Writer,
		cmd,
	)
	if err != nil {
		return cli.Exit(err, 1)
	}
	defer outWriter.Close()
	logger.Debug(
		"set output medium",
		"output", cmd.String(outputFlagKey),
		"output_type", fmt.Sprintf("%T", outWriter),
		"exporter", exp.Name(),
	)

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
	logger.Debug("collected input urls", "count", len(input))

	for i, u := range input {
		url, err := validateUrl(u, matricula.UrlResourceParish)
		if err != nil && errors.Is(err, matricula.ErrInvalidURL) {
			return cli.Exit(fmt.Sprintf("invalid matricula url (#%d): %s", i+1, u), 1)
		}
		if err != nil && errors.Is(err, matricula.ErrUnknownResource) {
			return cli.Exit(fmt.Sprintf("url not a parish (#%d): %s", i+1, u), 1)
		}
		if err != nil {
			return cli.Exit(fmt.Errorf("parsing url (#%d): %s: %w", i+1, u, err), 1)
		}
		urls = append(urls, url)
	}

	if !cmd.IsSet(parallelFlagKey) {
		concurrent = uint8(min(len(urls), listCmdDefaultConcurrency))
		logger.Debug("auto-set concurrency level", "concurrency", concurrent)
	}

	if err := listChurchRegisters(ctx, urls, outWriter, exp, concurrent, logger); err != nil {
		return err
	}

	return nil
}

// listChurchRegisters takes a slice of parish URLs and lists all church
// registers for each parish, writing the output to the provided [io.Writer]
// using the provided [exporter.Exporter] to format the output. The function
// fails fast in case of any error.
func listChurchRegisters(
	ctx context.Context,
	urls []matricula.URL,
	w io.Writer,
	exp exporter.Exporter,
	concurrentReqs uint8,
	logger *slog.Logger,
) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(int(concurrentReqs))
	s := matricula.NewScraper(matricula.WithLogger(logger))
	logger.Debug("created errgroup", "concurrency", concurrentReqs)

	for _, u := range urls {

		g.Go(func() error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				default:
					logger.Debug("requested parish register", "url", u.String())
					parish, err := s.Parish(ctx, u)
					if err != nil {
						return fmt.Errorf("scraping parish %q: %w", u, err)
					}
					if err := exp.Export(w, *parish); err != nil {
						return fmt.Errorf("exporting parish %q: %w", u, err)
					}
					logger.Info("scraped parish register", "url", u.String(), "registers_count", len(parish.ChurchRegisters))
					return nil
				}
			}
		})

	}

	if err := g.Wait(); err != nil {
		return err
	}
	logger.Info("all parish registers scraped")

	return nil
}
