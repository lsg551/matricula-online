package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	v "github.com/lsg551/matricula-online/internal/validators"
	"github.com/lsg551/matricula-online/types"

	"github.com/urfave/cli/v3"
)

var findCmd = &cli.Command{
	Name:   "find",
	Action: findParishes,
	Usage:  "list parishes matching the search criteria",
	Description: `Find parishes matching the search criteria, or just list all parishes known to
Matricula Online if no search criteria is provided. This command scrapes the
search results page at https://data.matricula-online.eu/en/suchen/.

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
		// &cli.BoolFlag{
		// 	Name:  "cooordinates",
		// 	Usage: "include coordinates for each parish (doubles http requests)",
		// },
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

	outWriter, exp, err := validateOutputAndFormat(cmd.String(outputFlagKey), cmd.String(formatFlagKey))
	if err != nil {
		return cli.Exit(err, 1)
	}
	defer outWriter.Close()

	var (
		// TODO: implement flag
		// includeCoords = cmd.Bool("coordinates")

		// --- filters ---
		filterPlace     = cmd.String("place")
		filterDiocese   = cmd.Int("diocese")
		filterStartYear = cmd.Int("year-start")
		filterEndYear   = cmd.Int("year-end")
	)

	scraper := matricula.NewScraper(&matricula.ScraperOptions{})
	statusCh, resultsCh, errsCh := scraper.SearchResults(ctx, types.SearchOptions{
		Place:      filterPlace,
		Diocese:    filterDiocese,
		DateFilter: filterStartYear != 0 || filterEndYear != 0,
		DateRange:  [2]int{filterStartYear, filterEndYear},
	})

	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				fmt.Fprintf(os.Stderr, "operation canceled by user\n")
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				fmt.Fprintf(os.Stderr, "operation timed out\n")
			}
			return nil // exit gracefully

		case status, ok := <-statusCh:
			if !ok {
				statusCh = nil
				continue
			}
			slog.Debug("Found", "search_result", fmt.Sprintf("%#v\n", status))

		case result, ok := <-resultsCh:
			if !ok {
				resultsCh = nil
				continue
			}

			if err := exp.Export(outWriter, result); err != nil {
				return cli.Exit(fmt.Errorf("exporting result %q: %w", result.URL, err), 1)
			}

		case err, ok := <-errsCh:
			if !ok {
				errsCh = nil
				continue
			}
			if err == extract.ErrEndOfPagination {
				fmt.Printf("end of pagination reached\n")
			} else {
				fmt.Printf("Error: %v\n", err)
			}
		}

		if statusCh == nil && resultsCh == nil && errsCh == nil {
			break
		}
	}

	return nil
}
