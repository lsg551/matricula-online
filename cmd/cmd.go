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

	"github.com/urfave/cli/v3"
)

type (
	stopFuncKey          struct{}
	loggerCtxKey         struct{}
	useColorStderrCtxKey struct{}
	useColorStdoutCtxKey struct{}
)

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

// newCmd creates a new instance of the root command for the CLI application.
func newCmd() *cli.Command {
	return &cli.Command{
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

			var (
				loglevel = cmd.String("loglevel")
				debug    = cmd.Bool("debug")

				// NOTE: not actually used here, but propagated through the context
				// for use by downstream code.
				useColorStdout = cmd.Bool("color")
				useColorStderr = cmd.Bool("color") // for the writer 'w' (stderr)
			)

			// if the user did not set --[no-]color (but default value is still set)
			// use "auto", i.e., tty-aware color output
			if !cmd.IsSet("color") {
				// colorprofile.Detect(w, os.Environ())

				// FIXME: use "github.com/charmbracelet/colorprofile" instead,
				// maybe via https://github.com/charmbracelet/colorprofile?tab=readme-ov-file#automatic-downsampling-with-a-writer
				useColorStderr = streamIsTerminal(cmd.ErrWriter)
				useColorStdout = streamIsTerminal(cmd.Writer)
			}

			ctx = context.WithValue(ctx, useColorStderrCtxKey{}, useColorStderr)
			ctx = context.WithValue(ctx, useColorStdoutCtxKey{}, useColorStdout)

			if loglevel != "" && debug {
				return nil, cli.Exit(fmt.Errorf("cannot set --loglevel and --debug at the same time"), 1)
			}
			if debug {
				loglevel = "debug"
			}

			if loglevel != "" {
				var level slog.Level
				switch loglevel {
				case "debug":
					level = slog.LevelDebug
				case "info":
					level = slog.LevelInfo
				case "warn":
					level = slog.LevelWarn
				case "error":
					level = slog.LevelError
				default:
					return nil, cli.Exit(fmt.Errorf("invalid log level: %v", loglevel), 1)
				}
				logger := defaultLogger(cmd.ErrWriter, level, useColorStderr)
				ctx = context.WithValue(ctx, loggerCtxKey{}, logger)
			} else {
				logger := slog.New(slog.DiscardHandler)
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
			&cli.StringFlag{
				// If not set (default), do not log. If set, log with the specified
				// level to stderr.
				Name:        "loglevel",
				Usage:       "set the log `LEVEL` (debug, info, warn, error)",
				DefaultText: "discard",
				Validator: func(s string) error {
					if s == "" {
						return nil
					}
					switch s {
					case "debug", "info", "warn", "error":
						return nil
					default:
						return cli.Exit(fmt.Errorf("invalid log level: %v", s), 1)
					}
				},
			},
			&cli.BoolFlag{
				// sets --loglevel=debug. If already set, errors out to avoid confusion.
				Name:  "debug",
				Usage: "set log level to DEBUG",
				Value: false,
			},
			&cli.BoolWithInverseFlag{
				// accepts (true|false|auto) where "auto" is tty-aware
				Name:  "color",
				Usage: "colorise text output",
				// BUG: there seems to be a bug in urfave/cli/v3 – the default text
				// is not shown but set to the actual default value "false"
				DefaultText: "auto",
			},
		},
	}
}

// versionPrinter is a custom version printer for the --version flag.
func versionPrinter(cmd *cli.Command) {
	var buildDateStr string

	if date, err := time.Parse(time.RFC3339, config.BuildDate); err != nil {
		buildDateStr = "n/a"
	} else {
		buildDateStr = date.Format("2006-01-02 15:04:05 MST")
	}

	fmt.Fprintf(cmd.Writer,
		"matricula %s (rev %s, built %s)\n",
		cmd.Root().Version,
		config.Revision,
		buildDateStr,
	)
}

// ---------- Context Getters ----------

// loggerFromCtx retrieves a logger from the context. It is guaranteed to
// return a non-nil logger, but it may be a no-op logger that discards all
// messages.
func loggerFromCtx(ctx context.Context) *slog.Logger {
	if v := ctx.Value(loggerCtxKey{}); v != nil {
		if logger, ok := v.(*slog.Logger); ok {
			return logger
		}
	}
	return slog.New(slog.DiscardHandler)
}

// useColorStderr returns true if color output to [cmd.ErrWriter] should be
// enabled. It is tty-aware and respects the user's --color choice (if set).
func useColorStderr(ctx context.Context) bool {
	if v := ctx.Value(useColorStderrCtxKey{}); v != nil {
		if useColor, ok := v.(bool); ok {
			return useColor
		}
	}
	panic("useColorStderr value not found in context")
}

// useColorStdout returns true if color output to [cmd.Writer] should be
// enabled. It is tty-aware and respects the user's --color choice (if set).
func useColorStdout(ctx context.Context) bool {
	if v := ctx.Value(useColorStdoutCtxKey{}); v != nil {
		if useColor, ok := v.(bool); ok {
			return useColor
		}
	}
	panic("useColorStdout value not found in context")
}
