package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lsg551/matricula-online/internal/util"
	"github.com/lsg551/matricula-online/pkg/matricula/extract"

	"github.com/PuerkitoBio/goquery"
	"github.com/urfave/cli/v3"
)

// showDioceseIDs prints available diocese filter options to stdout and exits.
func showDioceseIDs(ctx context.Context, cmd *cli.Command, val bool) error {
	if !val {
		return nil
	}

	// HACK: don't start a scraper, just get the raw and *empty* search page
	res, err := http.Get("https://data.matricula-online.eu/de/suchen/")
	if err != nil {
		return cli.Exit(fmt.Errorf("could not get search page: %w", err), 1)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return cli.Exit(fmt.Errorf("could not get search page: status %d", res.StatusCode), 1)
	}

	s, err := goquery.NewDocumentFromReader(res.Body)
	if err != nil {
		return cli.Exit(fmt.Errorf("could not parse search page: %w", err), 1)
	}

	options, err := extract.SearchDioceseMap(s.Selection)
	if err != nil {
		return cli.Exit(fmt.Errorf("could not extract filter options: %w", err), 1)
	}

	fmt.Printf("\n\t ID\tDiocese\n\n")
	for _, id := range util.SortedKeys(options) {
		name := options[id]
		fmt.Printf("\t%3d\t%s\n", id, name)
	}

	return cli.Exit(nil, 0) // exit early
}
