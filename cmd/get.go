package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"matricula-online/cmd/ui"
	"matricula-online/internal/exit"
	"matricula-online/pkg/matricula"
	"matricula-online/pkg/matricula/scraper"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/urfave/cli/v3"
)

var getCmd = &cli.Command{
	Name:  "get",
	Usage: "download church registers",
	Description: `At the heart of Matricula Online lay the scanned church registers. This command
allows to download these images, either a few, complete books, volumes etc.`,
	Action: get,
	Arguments: []cli.Argument{
		&cli.StringArg{
			Name:      "URL",
			UsageText: "url of a church register to download; reads from STDIN if no URL is provided",
		},
	},
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:        "output",
			Aliases:     []string{"o"},
			Usage:       "directory to save downloaded files to; use '-' to write to STDOUT",
			Value:       "matricula-data",
			DefaultText: "in the current directory, based on the church register",
			TakesFile:   true,
			Validator: func(s string) error {
				if s == "" {
					return cli.Exit(fmt.Errorf("output directory cannot be empty"), exit.CLI_MISUSE)
				}
				if err := os.MkdirAll(s, 0o755); err != nil {
					return cli.Exit(fmt.Errorf("could not create the output directory: %w", err), exit.ERR)
				}
				return nil
			},
		},
		// &cli.IntSliceFlag{
		// 	Name:    "pages",
		// 	Aliases: []string{"p"},
		// 	Usage:   "only download specified page numbers",
		// 	Validator: func(v []int) error {
		// 		for _, i := range v {
		// 			if i < 1 {
		// 				return fmt.Errorf("page numbers must be >= 1")
		// 			}
		// 		}
		// 		return nil
		// 	},
		// },
		// &cli.StringFlag{
		// 	Name:  "structure",
		// 	Usage: "how the output directory should be structured; available ",
		// 	Value: defaults.FlatOutDir.String(),
		// 	Validator: func(s string) error {
		// 		if s == "" {
		// 			return cli.Exit(fmt.Errorf("output directory structure cannot be empty"), exit.CLI_MISUSE)
		// 		}
		// 		if _, err := ParseOutDirStructure(s); err != nil {
		// 			return cli.Exit(err, exit.CLI_MISUSE)
		// 		}
		// 		return nil
		// 	},
		// },
	},
}

// validateURL is a convenience function to validate that the provided URL
// is a valid church register URL.
func validateURL(url string) (matricula.URL, error) {
	u, err := matricula.NewURL(url)
	var zero matricula.URL
	if err != nil {
		return zero, err
	}
	if !u.IsChurchRegister() {
		return zero, fmt.Errorf("the provided arg for 'URL' %v is not a valid church register URL", url)
	}
	return u, nil
}

// get is a subcommand that scrapes a church register page by its URL.
// For simplicity, it expects either a single URL as an argument or '-' to read
// multiple URLs from STDIN (one URL per line).
func get(ctx context.Context, cmd *cli.Command) error {

	// --- arguments and flags ---
	var (
		arg = cmd.StringArg("URL")
		out = cmd.String("out")
		// pages = cmd.IntArgs("pages")
	)

	// --- validate arguments and flags ---
	var urls []matricula.URL

	// read from STDIN and/or evaluate URLs
	if arg == "-" {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if u, err := validateURL(scanner.Text()); err != nil {
				return cli.Exit(err, exit.CLI_MISUSE)
			} else {
				urls = append(urls, u)
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
	} else {
		if u, err := validateURL(arg); err != nil {
			return cli.Exit(err, exit.CLI_MISUSE)
		} else {
			urls = append(urls, u)
		}
	}

	// replace the default placerholder value
	// if out == "matricula" {
	// 	out = defaultOutDir()
	// }

	// --- start scraping ---

	// NOTE: The TUI is built on charmbracelet's bubbletea, which relies on
	// the ELM architecture. The implementation dictates that any I/O method
	// must run inside [tea.Cmd] methods. These run concurrently as goroutines
	// in bubbletea's own "runtime" – but still need to be wrapped here to be
	// compatible with the API.
	//
	// I definitely do not want to implement everything after bubbletea's UI
	// rendering method. I would prefer to decouple these two parts. The idea
	// is to, against charmbracelet's recommendation, use these [tea.Cmd] methods
	// solely as consumers, which read a buffer of new messages, created by the
	// independent scraping goroutine(s).
	//
	// I.e., the scraper runs, this method (get) reads from the channel to a
	// buffer of messages for the TUI, and whenever the bubbletea runtime likes
	// to update, it can consume these messages and update the TUI accordingly.
	//
	// The drawback is that the TUI – in theory – looses its responsiveness, as
	// it wouldn't be updated based on progress, but dependent on when bubbletea's
	// runtime decides to invoke these methods.

	var msgBuf = make(chan scraper.ImageResult, 128)

	// implements [tea.Cmd] – although not as intended by bubbletea
	msgBufConsumer := func() tea.Msg {
		// TODO: pass more than one message at a time?
		val, ok := <-msgBuf
		if !ok {
			return ui.DoneSignal{}
		}
		return val
	}

	s := scraper.New(&scraper.Options{})

	go func() {
		defer close(msgBuf)

		for img := range s.ChurchRegister(ctx, urls...) {

			// feed the TUI for its own handling
			msgBuf <- img

			// and then just take care of logging errors (to the logfile)
			// and actually writing the files to disk

			// no source URLs => fatal error for this church register
			if img.Err != nil && errors.Is(img.Err, scraper.ErrNoSourceURLs) {
				fmt.Fprintf(os.Stderr, "Fatal error downloading church register: %v\n", img.Err)
				continue
			}

			// (likely) non-fatal error for this specific image
			if img.Err != nil && !errors.Is(img.Err, scraper.ErrNoSourceURLs) {
				fmt.Fprintf(os.Stderr, "Error downloading image %q: %v\n", img.Name, img.Err)
				continue
			}

			filename := img.Name + ".jpg"
			path := filepath.Join(out, filename)
			if err := os.WriteFile(path, img.Data, 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing image %q to disk: %v\n", img.SourceURL, err)
			}
		}
	}()

	tui := ui.NewChurchRegisterModel(urls, msgBufConsumer)
	program := tea.NewProgram(tui)
	if _, err := program.Run(); err != nil {
		return cli.Exit(fmt.Errorf("TUI error: %w", err), exit.ERR)
	}

	// TODO: if the TUI exits early, cancel the scraping
	ctx.Done()

	return nil
}
