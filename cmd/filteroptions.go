package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/util"

	"github.com/PuerkitoBio/goquery"
	"github.com/urfave/cli/v3"
)

// showDioceseIDs prints available diocese filter options to stdout and exits.
func showDioceseIDs(ctx context.Context, cmd *cli.Command, val bool) error {
	if !val {
		return nil
	}

	// HACK: don't start a scraper, just get the raw and *empty* search page
	res, err := http.Get(matricula.DefaultSearchURL)
	if err != nil {
		return cli.Exit(fmt.Errorf("get search page: %w", err), 1)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return cli.Exit(fmt.Errorf("get search page (status %d)", res.StatusCode), 1)
	}

	s, err := goquery.NewDocumentFromReader(res.Body)
	if err != nil {
		return cli.Exit(fmt.Errorf("parse search page: %w", err), 1)
	}

	options, err := extract.SearchDioceseMap(s.Selection)
	if err != nil {
		return cli.Exit(fmt.Errorf("extract filter options: %w", err), 1)
	}

	fmt.Fprintf(cmd.Writer, "\n\t ID\tDiocese\n\n")
	for _, id := range util.SortedKeys(options) {
		name := options[id]
		fmt.Fprintf(cmd.Writer, "\t%3d\t%s\n", id, name)
	}

	return nil
}
