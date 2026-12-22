package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/lsg551/matricula-online/internal/ui"
	"github.com/urfave/cli/v3"
	"golang.org/x/sync/errgroup"
)

var listCmdRegistry = exporter.Registry{
	"jsonl": exporter.JSONLines{},
}

// Number of concurrent goroutines to request and parse parish registers by
// default. Also the maximum concurrency level if the user does not specify
// one explicitly and.
const listCmdDefaultConcurrency = 10

func listCmd() *cli.Command {
	return &cli.Command{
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
			newFormatFlag(listCmdRegistry),
			outputFlag(),
			parallelFlag(),
			// TODO: optionally add --progress that show a progress bar (tty)
			// or prints messages (non-tty) to stderr; could be useful if a lot
			// of parish urls are provided
		},
	}
}

// handleListCmd takes care of [listCmd], specifically parsing and validating
// arguments and flags, before delegating the actual work to [listChurchRegisters].
func handleListCmd(ctx context.Context, cmd *cli.Command) (err error) {
	var (
		input      = cmd.StringArgs("url")
		concurrent = cmd.Uint8(parallelFlagKey)
		logger     = slog.Default()
		cliLogger  = cliLoggerFromCtx(ctx)
	)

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
	logger.Debug("collected input urls", "count", len(input))

	urls, duplicates, err := collectURLs(input, matricula.URLResourceParish)
	if err != nil {
		return err
	}
	if duplicates > 0 {
		cliLogger.Warn(fmt.Sprintf("ignoring %d duplicate url%s", duplicates, ui.Plural(duplicates, "s")))
	}

	sink, err := newOutputSink(cmd, listCmdRegistry, cmd.Writer, cliLogger)
	if err != nil {
		return cli.Exit(err, 1)
	}
	defer func() { err = finishSink(sink, err) }()
	logger.Debug(
		"set output medium",
		"output", cmd.String(outputFlagKey),
		"exporter", sink.Exporter().Name(),
	)

	if !cmd.IsSet(parallelFlagKey) {
		concurrent = uint8(min(len(urls), listCmdDefaultConcurrency))
		logger.Debug("auto-set concurrency level", "concurrency", concurrent)
	}

	if err := listChurchRegisters(ctx, urls, sink, concurrent, logger); err != nil {
		return err
	}

	return nil
}

// listChurchRegisters takes a slice of parish URLs and lists all church
// registers for each parish, writing the output to the provided [io.Writer]
// using the provided [exporter.Exporter] to format the output.
//
// Scraping is best-effort, so one failing parish does not abort the run: the
// parishes that could be scraped are exported, each failure is reported to the
// user, and an error is returned if any parish failed. Export errors are fatal
// because they mean the output itself is broken.
func listChurchRegisters(
	ctx context.Context,
	urls []matricula.URL,
	sink exporter.Sink,
	concurrentReqs uint8,
	logger *slog.Logger,
) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(int(concurrentReqs))
	s := newScraper(ctx, matricula.WithLogger(logger))
	cliLogger := cliLoggerFromCtx(ctx)
	logger.Debug("created errgroup", "concurrency", concurrentReqs)

	var (
		mu     sync.Mutex
		failed int
	)
	for _, u := range urls {
		g.Go(func() error {
			logger.Debug("requested parish register", "url", u.String())
			parish, err := s.Parish(ctx, u.String())
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err() // cancelled by the user, not a parish failure
				}
				cliLogger.Error("", "error", fmt.Errorf("scraping parish %q: %w", u, err))
				mu.Lock()
				failed++
				mu.Unlock()
				return nil
			}
			if err := sink.Export(*parish); err != nil {
				return fmt.Errorf("exporting parish %q: %w", u, err)
			}
			logger.Info("scraped parish register", "url", u.String(), "registers_count", len(parish.ChurchRegisters))
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	if failed > 0 {
		return cli.Exit(fmt.Errorf("%d of %d parishes failed", failed, len(urls)), 1)
	}
	logger.Info("all parish registers scraped")

	return nil
}
