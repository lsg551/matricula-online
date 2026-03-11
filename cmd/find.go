package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	v "github.com/lsg551/matricula-online/internal/validators"

	"github.com/urfave/cli/v3"
)

var findCmd = &cli.Command{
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
		formatFlag,
		outputFlag,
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

func findParishes(ctx context.Context, cmd *cli.Command) error {

	var (
		logger = loggerFromCtx(ctx)

		// --- filters ---
		filterPlace     = cmd.String("place")
		filterDiocese   = cmd.Int("diocese")
		filterStartYear = cmd.Int("year-start")
		filterEndYear   = cmd.Int("year-end")
	)

	outWriter, exp, err := validateOutputAndFormat(cmd.String(outputFlagKey), cmd.String(formatFlagKey))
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

	scraper := matricula.NewScraper(&matricula.ScraperOptions{
		Logger: logger,
		// Fetching the first search page presumably causes the server to load
		// the entire search index, which may take a few seconds to complete.
		// Without an increased timeout, the scraper sometimes times out.
		HTTPClientTimeout: time.Duration(10 * time.Second),
	})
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

	for {
		if resultCh == nil {
			break
		}

		select {
		case <-ctx.Done():
			printIfCtxErr(ctx.Err())
			return nil // exit gracefully

		case item, ok := <-resultCh:
			if !ok {
				resultCh = nil
				continue
			}

			if item.Error != nil {
				if errors.Is(item.Error, extract.ErrEndOfPagination) {
					fmt.Fprintf(os.Stderr, "end of pagination reached\n")
				} else if errors.Is(item.Error, &matricula.FailedSearchResultsPageError{}) {
					fmt.Fprintf(os.Stderr, "error: fetch search results page %q: %v\n", item.Error.(*matricula.FailedSearchResultsPageError).Url, item.Error)
				} else {
					fmt.Fprintf(os.Stderr, "error: %v\n", item.Error)
				}
				continue
			}

			if err := exp.Export(outWriter, *item.Result); err != nil {
				return cli.Exit(fmt.Errorf("export result %q: %w", item.Result.URL, err), 1)
			}
		}
	}
	return nil
}
