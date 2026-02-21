package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lmittmann/tint"
	"github.com/lsg551/matricula-online/internal/config"
	"github.com/mattn/go-isatty"

	"github.com/urfave/cli/v3"
)

type stopFuncKey struct{}
type loggerCtxKey struct{}

// defaultLogger creates a new [slog.Logger] with the specified level, writing
// to the provided [io.Writer]. If color is enabled, log messages will be
// colorised.
func defaultLogger(w io.Writer, level slog.Level, color bool) *slog.Logger {
	return slog.New(
		tint.NewHandler(w, &tint.Options{
			NoColor: !color,
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				if a.Value.Kind() == slog.KindAny {
					if _, ok := a.Value.Any().(error); ok {
						return tint.Attr(9, a)
					}
				}
				return a
			},
			Level: level,
		}),
	)
}

var cmd = &cli.Command{
	Name:    "matricula",
	Usage:   "download data from data.matricula-online.eu",
	Version: config.Version,
	Suggest: true, // TODO: what does this do?
	Description: `matricula is a command line interface to scrape data from data.matricula-online.eu,
a website hosting digitised church registers from various central European regions.

The source code is available at https://github.com/lsg551/matricula-online.
Please report any issues there, including seeking help. For more detailed
documentation, including usage examples, please see the docs at:

	Docs: https://lsg551.github.io/matricula-online`,
	Commands: []*cli.Command{getCmd, listCmd, findCmd, backupCmd},
	Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		// NOTE: os.Interrupt == syscall.SIGINT (but cross-platform)
		sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		ctx = context.WithValue(sigCtx, stopFuncKey{}, stop)

		if cmd.Bool("debug") {
			w := os.Stderr
			logger := defaultLogger(w, slog.LevelDebug, isatty.IsTerminal(w.Fd()))
			ctx = context.WithValue(ctx, loggerCtxKey{}, logger)
		}

		return ctx, nil
	},
	After: func(ctx context.Context, cmd *cli.Command) error {
		// call the stop func returned by signal.NotifyContext to clean up
		// resources. The cancellation itself will already have happened if a
		// signal was received; calling stop just releases the signal handler.
		if v := ctx.Value(stopFuncKey{}); v != nil {
			if stop, ok := v.(context.CancelFunc); ok {
				stop()
			}
		}
		return nil
	},
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:  "debug",
			Usage: "print log message with DEBUG severity",
			Value: false,
		},
		// TODO: add a --ci flag that does not print color or progress bars
		// should also be set automatically via isatty (true|false|auto)
	},
}

// versionPrinter is a custom version printer for the --version flag.
func versionPrinter(cmd *cli.Command) {
	var buildDateStr string

	if date, err := time.Parse(time.RFC3339, config.BuildDate); err != nil {
		buildDateStr = "n/a"
	} else {
		buildDateStr = date.Format("2006-01-02 15:04:05 MST")
	}

	fmt.Printf(
		"matricula %s (rev %s, built %s)\n",
		cmd.Root().Version,
		config.Revision,
		buildDateStr,
	)
}

// loggerFromCtx retrieves a logger from the context, if available.
// If no logger is found, it returns a [slog.DiscardHandler].
func loggerFromCtx(ctx context.Context) *slog.Logger {
	if v := ctx.Value(loggerCtxKey{}); v != nil {
		if logger, ok := v.(*slog.Logger); ok {
			return logger
		}
	}
	return slog.New(slog.DiscardHandler)
}
