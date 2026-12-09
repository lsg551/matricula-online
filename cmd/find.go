package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/exporter"
	v "github.com/lsg551/matricula-online/internal/validators"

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
	
Free-text search will return results broadly matching the search term "Chemnitz"
and the end year filter will try to match parishes that have church registers
available until 1871 (?).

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
			// a channel of results... Ideally, implement this in the scraper's http
			// client
			// parallelFlag,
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
				Validator:   v.WrapExit(v.ValidateYear, 1),
			},
			&cli.IntFlag{
				Name:        "year-end",
				Usage:       "filter by end year of available church books",
				Category:    "filter",
				HideDefault: true,
				Validator:   v.WrapExit(v.ValidateYear, 1),
			},
		},
	}
}

func findParishes(ctx context.Context, cmd *cli.Command) error {
	var (
		logger    = slog.Default()
		cliLogger = cliLoggerFromCtx(ctx)

		// --- filters ---
		filterPlace     = cmd.String("place")
		filterDiocese   = cmd.Int("diocese")
		filterStartYear = cmd.Int("year-start")
		filterEndYear   = cmd.Int("year-end")
	)

	sink, err := newOutputSink(cmd, findCmdRegistry, cmd.Writer, logger)
	if err != nil {
		return cli.Exit(fmt.Errorf("create sink: %w", err), 1)
	}
	defer sink.Close()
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
	resultCh := scraper.SearchResults(ctx, searchOptions...)
	logger.Debug(
		"applied search filters",
		"place", filterPlace,
		"diocese", filterDiocese,
		"start_year", filterStartYear,
		"end_year", filterEndYear,
		"date_filter_active", filterStartYear != 0 || filterEndYear != 0,
	)

	for resultCh != nil {
		select {
		case <-ctx.Done():
			// bubble context cancellation up to main
			return ctx.Err()

		case item, ok := <-resultCh:
			if !ok {
				resultCh = nil
				continue
			}
			if item.Error != nil {
				if errors.Is(item.Error, extract.ErrNoSearchResults) {
					// a search that yields no results is a normal outcome, not
					// an error
					cliLogger.Info("no search results found")
				} else {
					cliLogger.Error("", "error", item.Error)
				}
				continue
			}
			if err := sink.Export(*item.Result); err != nil {
				return cli.Exit(fmt.Errorf("export result %q: %w", item.Result.URL, err), 1)
			}
		}
	}

	return nil
}
