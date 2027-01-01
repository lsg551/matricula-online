package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/lsg551/matricula-online"
	"github.com/lsg551/matricula-online/extract"
	"github.com/lsg551/matricula-online/internal/httpclient"
	"github.com/lsg551/matricula-online/internal/util"

	"github.com/PuerkitoBio/goquery"
	"github.com/urfave/cli/v3"
)

// fetchDioceseOptions fetches the (empty) search page and extracts the diocese
// filter options from it. It is a variable so tests can stub the network.
//
// HACK: don't start a scraper, just get the raw and *empty* search page.
var fetchDioceseOptions = func(ctx context.Context) (map[int]string, error) {
	url := matricula.DefaultSearchURL
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch diocese filter options from %s: create request: %w", url, err)
	}
	client := httpclient.New(slog.Default())
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch diocese filter options from %s: %w", url, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch diocese filter options from %s: status %d", url, res.StatusCode)
	}

	s, err := goquery.NewDocumentFromReader(res.Body)
	if err != nil {
		return nil, fmt.Errorf("fetch diocese filter options from %s: parse search page: %w", url, err)
	}

	options, err := extract.SearchDioceseMap(s.Selection)
	if err != nil {
		return nil, fmt.Errorf("fetch diocese filter options from %s: extract: %w", url, err)
	}
	return options, nil
}

// showDioceseIDs prints available diocese filter options and exits. It is the
// action of the --diocese-ids flag, so returning a code-0 [cli.ExitCoder] stops
// the command before it runs its own action.
func showDioceseIDs(ctx context.Context, cmd *cli.Command, val bool) error {
	if !val {
		return nil
	}

	options, err := fetchDioceseOptions(ctx)
	if err != nil {
		return cli.Exit(err, 1)
	}

	fmt.Fprintf(cmd.Writer, "\n\t ID\tDiocese\n\n")
	for _, id := range util.SortedKeys(options) {
		fmt.Fprintf(cmd.Writer, "\t%3d\t%s\n", id, options[id])
	}

	return cli.Exit("", 0) // exit early without printing anything
}
