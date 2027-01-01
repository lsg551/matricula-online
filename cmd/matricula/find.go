package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/internal/exporter"
	"github.com/lsg551/matricula-online/internal/ui"

	"github.com/urfave/cli/v3"
)

var findCmdRegistry = exporter.Registry{
	"jsonl": exporter.JSONLines{},
	"csv":   exporter.CSVExporter{},
}

func findCmd() *cli.Command {
	return &cli.Command{
		Name:   "find",
		Action: findParishes,
		Usage:  "list parishes matching the search criteria",
		Description: `Find parishes matching the search criteria, or just list all parishes known to
Matricula Online if no search criteria is provided. This command scrapes the
search results page at https://data.matricula-online.eu/en/suchen/. Output is
written to STDOUT by default unless --output is specified.

Example:
	matricula find --place "Chemnitz" --year-end 1871
	
This searches for "Chemnitz" and limits the results to church registers from
the years 1500 to 1871. When only --year-end is given, 1500 is the start year
Matricula Online uses by default.

	matricula find

Provide no flags to list all parishes. This may take a while to complete.

Note that this command just uses the native search functionality of Matricula
Online (see the "Search" section at the url mentioned above), and available
filters may not be accurate or result in undefined behaviour.`,
		Suggest: true,
		Flags: []cli.Flag{
			newFormatFlag(findCmdRegistry),
			outputFlag(),
			// TODO: implement the --parallel flag for this command.
			// Prerequisite: the scraper needs to support this, because it returns
			// an iterator of results... Ideally, implement this in the scraper's
			// http client
			// newParallelFlag("number of pages fetched at once", 1),
			&cli.BoolFlag{
				Name:   "diocese-ids",
				Usage:  "show available diocese IDs for filtering and exit",
				Action: showDioceseIDs,
			},
			&cli.StringFlag{
				Name:     "place",
				Usage:    "filter by free text search (very broad, may return many results)",
				Category: "filter",
			},
			&cli.IntFlag{
				Name:        "diocese",
				Usage:       "filter by diocese ID",
				Category:    "filter",
				HideDefault: true,
			},
			&cli.IntFlag{
				Name:        "year-start",
				Usage:       "filter by start year of available church books",
				Category:    "filter",
				HideDefault: true,
				Validator:   validateYear,
			},
			&cli.IntFlag{
				Name:        "year-end",
				Usage:       "filter by end year of available church books",
				Category:    "filter",
				HideDefault: true,
				Validator:   validateYear,
			},
		},
	}
}

func findParishes(ctx context.Context, cmd *cli.Command) (err error) {
	var (
		logger    = slog.Default()
		cliLogger = cliLoggerFromCtx(ctx)

		// --- filters ---
		filterPlace     = cmd.String("place")
		filterDiocese   = cmd.Int("diocese")
		filterStartYear = cmd.Int("year-start")
		filterEndYear   = cmd.Int("year-end")
	)

	if filterEndYear != 0 && filterStartYear > filterEndYear {
		return usageError{fmt.Errorf(
			"--year-start (%d) must not be after --year-end (%d)",
			filterStartYear, filterEndYear,
		)}
	}

	sink, err := newOutputSink(cmd, findCmdRegistry, cmd.Writer, cliLogger)
	if err != nil {
		return cli.Exit(err, 1)
	}
	defer func() { err = finishSink(sink, err) }()
	logger.Debug(
		"set output medium",
		"output", cmd.String(outputFlagKey),
		"exporter", sink.Exporter().Name(),
	)

	scraper := newScraper(ctx, matricula.WithLogger(logger))
	searchOptions := []matricula.SearchOption{
		matricula.WithPlace(filterPlace),
		matricula.WithDiocese(filterDiocese),
	}
	if filterStartYear != 0 || filterEndYear != 0 {
		searchOptions = append(searchOptions, matricula.WithDateFilter(filterStartYear, filterEndYear))
	}
	results := scraper.SearchResults(ctx, searchOptions...)
	logger.Debug(
		"applied search filters",
		"place", filterPlace,
		"diocese", filterDiocese,
		"start_year", filterStartYear,
		"end_year", filterEndYear,
		"date_filter_active", filterStartYear != 0 || filterEndYear != 0,
	)

	n := 0
	failures := 0
	for item := range results {
		if item.Error != nil {
			failures++
			cliLogger.Error("", "error", item.Error)
			continue
		}
		n++
		if err := sink.Export(*item.Result); err != nil {
			return cli.Exit(fmt.Errorf("export result %q: %w", item.Result.URL, err), 1)
		}
	}
	if err := ctx.Err(); err != nil {
		return err // bubble context up to main
	}
	if failures > 0 {
		return cli.Exit(fmt.Errorf("search failed: %d error%s", failures, ui.Plural(failures, "s")), 1)
	}
	if n == 0 {
		cliLogger.Info("no search results found")
	}

	return nil
}

// validateYear validates the 4-digit year filter flags.
func validateYear(i int) error {
	if i < 1000 || i > 2999 {
		return fmt.Errorf("year must be between 1000 and 2999: %d", i)
	}
	return nil
}
