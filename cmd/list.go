package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"matricula-online/internal/exporter"
	"matricula-online/internal/util"
	v "matricula-online/internal/validators"
	"matricula-online/pkg/matricula/extract"
	"matricula-online/pkg/matricula/scraper"
	"matricula-online/pkg/matricula/types"
	"strings"

	"github.com/urfave/cli/v3"
)

var listCmd = &cli.Command{
	Name:    "list",
	Aliases: []string{"ls"},
	Action:  list,
	Usage:   "list all available parishes and their church registers",
	Description: `Matricula Online has many thousands of parishes across Europe, where each parish
may have multiple church registers (e.g., birth, marriage, death records). This
command allows to list all (or a filtered subset of) parishes and their
available church registers.

Listing all parished AND church registers may take a long time, because the API
is rate limited and the data needs to be scraped from multiple pages. For this
reason, the --all flag must be explicitly set.

Use any other filter to get a smaller subset of parishes or to search for
specific things. Use --url to list specific parishes by their URL.`,
	MutuallyExclusiveFlags: []cli.MutuallyExclusiveFlags{
		{
			// --- filters ---
			Required: true,
			Category: "filter",
			Flags: [][]cli.Flag{
				// group 1
				{
					&cli.StringFlag{
						Name:  "place",
						Usage: "filter by free text search (very broad, may return many results)",
					},
					&cli.IntFlag{
						Name:        "diocese",
						Usage:       "filter by diocese ID (see --show-filter-options for IDs)",
						HideDefault: true,
					},
					&cli.StringFlag{
						Name:  "country",
						Usage: "filter by country (only filters after scraping all data)",
					},
					&cli.IntFlag{
						Name:        "start-year",
						Usage:       "filter by start year of available church books",
						HideDefault: true,
						Validator:   v.WrapExit(v.ValidateYear, 1),
					},
					&cli.IntFlag{
						Name:        "end-year",
						Usage:       "filter by end year of available church books",
						HideDefault: true,
						Validator:   v.WrapExit(v.ValidateYear, 1),
					},
				},
				// group 2
				{
					&cli.BoolFlag{
						Name:  "all",
						Usage: "ignore filters and list all available entities",
					},
				},
				// group 3
				{
					&cli.StringSliceFlag{
						Name:      "url",
						Usage:     "download a specific parish by its exact URL",
						Validator: v.WrapExit(v.Range(v.ValidateURL), 1),
					},
				},
			},
		},
	},
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:      "output",
			Aliases:   []string{"o"},
			Usage:     "output file; use '-' to write to STDOUT",
			TakesFile: true,
			Value:     "-",
			Validator: v.WrapExit(v.Or(v.ValidateSTDIN, v.ValidateFilepath), 1),
		},
		&cli.StringFlag{
			Name:        "format",
			Aliases:     []string{"f"},
			Usage:       fmt.Sprintf("specify the output format (available: %v)", strings.Join(exporters.Suffixes(), ", ")),
			Value:       "jsonl",
			HideDefault: false,
			Validator: func(s string) error {
				if s == "" {
					return cli.Exit(fmt.Errorf("no exporter format specified: %v", s), 1)
				}
				if _, ok := exporters[s]; !ok {
					return cli.Exit(fmt.Errorf("unknown exporter format: %v", s), 1)
				}
				return nil
			},
		},
		&cli.BoolFlag{
			Name:        "filter-options",
			Usage:       "show available filter options (e.g., diocese IDs) and exit",
			HideDefault: true,
			Action:      showFilterOptions,
			Category:    "utility",
		},
	},
}

var exporters = exporter.Registry{
	"jsonl": exporter.JSONLines{},
}

func list(ctx context.Context, cmd *cli.Command) error {

	var (
		out    = cmd.String("output")
		format = cmd.String("format")

		// --- filter options ---
		filterPlace     = cmd.String("place")
		filterDiocese   = cmd.Int("diocese")
		filterCountry   = cmd.String("country")
		filterStartYear = cmd.Int("start-year")
		filterEndYear   = cmd.Int("end-year")

		filterAll  = cmd.Bool("all")
		filterURLs = cmd.StringSlice("url")
	)

	w, err := util.OutWriter(out)
	if err != nil {
		return cli.Exit(fmt.Errorf("creating output file for %q: %w", out, err), 1)
	}

	s := scraper.New(&scraper.Options{})

	// --- case 1: free search NOT restricted, i.e. all ---
	if filterAll {
		statusCh, resultsCh, errsCh := s.SearchResults(ctx, types.SearchOptions{})

		for {
			select {
			case <-ctx.Done():
				slog.Info("list command canceled, exiting early")
				return nil

			case status, ok := <-statusCh:
				if !ok {
					statusCh = nil
					continue
				}
				fmt.Printf("Found: %#v\n", status)

			case result, ok := <-resultsCh:
				if !ok {
					resultsCh = nil
					continue
				}

				// TODO: first, get the search results pages
				// then, for each result, scrape the parish details

				// do this automatically, unless the user specifies otherwise.
				// allow to perform each step manually via separate commands.

				// write the file to ~/.local/share/matricula-online/cache/parishes/
				// with a sanitized filename based on the parish name and location
				// unless the user wants it somewhere else

				// log as
				// Step 1/2: Finding parish locations... 42/1256 (3.34%)
				// Step 2/2: Scrraping parish details... 17/42 (40.48%)

				// for now, just don't offer this feature and use the file for caching
				// (maybe add a --no-cache flag to disable caching if needed)
				// also display a warning when the cache is old and a hard timeout for
				// refetching (maybe )

				// export result
				exp, ok := exporters[format]
				if !ok {
					return cli.Exit(fmt.Errorf("unknown exporter format: %v", format), 1)
				}
				if err := exp.Export(w, result); err != nil {
					return cli.Exit(fmt.Errorf("exporting result %q: %w", result.URL, err), 1)
				}

			case err, ok := <-errsCh:
				if !ok {
					errsCh = nil
					continue
				}
				if err == extract.ErrEndOfPagination {
					fmt.Printf("Reached end of pagination\n")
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

	// --- case 2: exact URLs provided ---
	if len(filterURLs) > 0 {
		for _, u := range filterURLs {
			parish, err := s.Parish(ctx, u)
			if err != nil {
				return cli.Exit(fmt.Errorf("scraping parish %q: %w", u, err), 1)
			}

			// export parish
			exp, ok := exporters[format]
			if !ok {
				return cli.Exit(fmt.Errorf("unknown exporter format: %v", format), 1)
			}
			if err := exp.Export(w, *parish); err != nil {
				return cli.Exit(fmt.Errorf("exporting parish %q: %w", u, err), 1)
			}
		}

		// Finished processing URLs; nothing else to do.
		return nil
	}

	// --- case 3: free search RESTRICTED by filters ---
	if filterPlace == "" && filterDiocese == 0 && filterCountry == "" && filterStartYear == 0 && filterEndYear == 0 {
		return cli.Exit(fmt.Errorf("no filter provided"), 1)
	}

	return cli.Exit(fmt.Errorf("not implemented"), 1)
}
