package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/lsg551/matricula-online/cmd"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
	"github.com/urfave/cli/v3"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)
	// write everything except actual data to stderr
	w := os.Stderr

	slog.New(
		tint.NewHandler(w, &tint.Options{
			NoColor: !isatty.IsTerminal(w.Fd()),
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				if a.Value.Kind() == slog.KindAny {
					if _, ok := a.Value.Any().(error); ok {
						return tint.Attr(9, a)
					}
				}
				return a
			},
		}),
	)

	// write everything to stderr except actual data
	cmd.CLI.Writer = w
	cmd.CLI.ErrWriter = w

	cli.VersionPrinter = cmd.VersionPrinter // set custom version printer

	if err := cmd.CLI.Run(context.Background(), os.Args); err != nil {
		// TODO: when err is nil and exit code 0, don't print anything
		cli.HandleExitCoder(err)
	}
}
