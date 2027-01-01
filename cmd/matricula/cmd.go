package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/lmittmann/tint"
	"github.com/lsg551/matricula-online/internal/config"

	"github.com/charmbracelet/colorprofile"
	"github.com/urfave/cli/v3"
)

type (
	stopFuncKey                 struct{}
	cliLoggerCtxKey             struct{}
	cmdWriterColorprofileKey    struct{}
	cmdErrWriterColorprofileKey struct{}
	errWriterRawKey             struct{}
	errWriterIsTTYKey           struct{}
	verboseLoggingKey           struct{}
)

// parseLogLevel parses a --loglevel value case-insensitively. An empty value is
// valid and disables logging.
func parseLogLevel(s string) (slog.Level, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(s)); err != nil {
		return 0, false
	}
	return level, true
}

// newLogger creates a new [slog.Logger] with the specified level, writing
// to the provided [io.Writer]. If colour is enabled, log messages will be
// colourised.
func newLogger(w io.Writer, level slog.Level, color bool) *slog.Logger {
	return slog.New(
		tint.NewTextHandler(w, &tint.Options{NoColor: !color, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Value.Kind() == slog.KindAny {
				if _, ok := a.Value.Any().(error); ok {
					return tint.Attr(9, a)
				}
			}
			return a
		}, Level: level}),
	)
}

// subcommands returns the base commands plus any build-tag gated extras.
func subcommands() []*cli.Command {
	return append(
		[]*cli.Command{getCmd(), listCmd(), findCmd()},
		extraCommands()...,
	)
}

// newCmd creates a new instance of the root command for the CLI application.
//
// Subcommands are constructed fresh on every call: urfave/cli caches per-run
// state (Writer, Reader, flag sets) on the command values, so sharing them
// between runs would make a second [run] in the same process lose its output.
func newCmd() *cli.Command {
	return &cli.Command{
		Name:    "matricula",
		Usage:   "download data from data.matricula-online.eu",
		Version: config.Version,
		// Adds "Did you mean …?" to the "No help topic" error of the help
		// command ("matricula help gst"). The suggestion for an unknown
		// command comes from the root's Action, and misspelled flags are
		// never suggested (this CLI handles usage errors itself).
		Suggest: true,
		Description: `matricula is a command line interface to scrape data from data.matricula-online.eu,
a website hosting digitised church registers from various central European regions.

The source code is available at https://github.com/lsg551/matricula-online.
Please report any issues there, including seeking help. For more detailed
documentation, including usage examples, please see the docs at:

	Docs: https://lsg551.github.io/matricula-online`,
		Commands: subcommands(),
		// Without an argument the root shows its help. An argument that names
		// no command is a usage error. (The default action of urfave/cli treats
		// it as a missing help topic and exits with code 3.)
		Action: func(_ context.Context, cmd *cli.Command) error {
			name := cmd.Args().First()
			if name == "" {
				return cli.ShowRootCommandHelp(cmd)
			}
			err := fmt.Sprintf("unknown command %q", name)
			if suggestion := cli.SuggestCommand(cmd.Commands, name); suggestion != "" {
				err += ". " + fmt.Sprintf(cli.SuggestDidYouMeanTemplate, suggestion)
			}
			return usageError{errors.New(err)}
		},
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			// NOTE: os.Interrupt == syscall.SIGINT (but cross-platform)
			sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			ctx = context.WithValue(sigCtx, stopFuncKey{}, stop)

			var (
				loglevel = cmd.String("loglevel")
				debug    = cmd.Bool("debug")
				useColor = cmd.Bool("color")
			)

			// Make all the writers tty-aware by default... colorprofile/lipgloss will
			// automatically downsample
			var (
				// keep the un-wrapped stderr for rendering that needs cursor
				// control (progress bars); colour filtering strips ANSI.
				rawErrWriter = cmd.ErrWriter
				errIsTTY     = streamIsTerminal(rawErrWriter)

				cmdWriter    = colorprofile.NewWriter(cmd.Writer, os.Environ())
				cmdErrWriter = colorprofile.NewWriter(cmd.ErrWriter, os.Environ())
				// NOTE: interestingly, although not used, setting NO_COLOR works.
				// I suspect colorprofile is doing this automatically under the hood.
				// TERM=dumb also disables colour.
			)
			// As a boolean value, useColor can not be set to "auto" and therefore
			// defaults to false as its zero-value. Check if the user actually set the
			// flag, and if they did AND set explicitly userColor=false, disable any
			// colour. Otherwise "auto"==true by just assigning the writers created
			// before. (This means the user can't force colour if the output is not a tty
			// and setting useColor==true explicitly therefore meaningless.)
			if cmd.IsSet("color") && !useColor {
				cmdErrWriter.Profile = colorprofile.NoTTY
				cmdWriter.Profile = colorprofile.NoTTY
			}
			// renderFatalError runs after this hook, from main.
			fatalErrWriter.Store(cmdErrWriter)
			cmd.Writer = cmdWriter
			cmd.ErrWriter = cmdErrWriter

			ctx = context.WithValue(ctx, cmdWriterColorprofileKey{}, cmdWriter.Profile)
			ctx = context.WithValue(ctx, cmdErrWriterColorprofileKey{}, cmdErrWriter.Profile)
			ctx = context.WithValue(ctx, errWriterRawKey{}, rawErrWriter)
			ctx = context.WithValue(ctx, errWriterIsTTYKey{}, errIsTTY)

			if loglevel != "" && debug {
				return nil, cli.Exit(fmt.Errorf("cannot set --loglevel and --debug at the same time"), 1)
			}
			if debug {
				loglevel = "debug"
			}

			useColorLogger := cmdErrWriter.Profile != colorprofile.NoTTY

			// The normal logger carries structured, diagnostic logging and is
			// disabled by default (see --loglevel/--debug). It is installed as
			// the process-wide default so downstream code can access it via
			// [slog.Default].
			var normalLogger *slog.Logger
			if loglevel != "" {
				level, ok := parseLogLevel(loglevel)
				if !ok {
					return nil, cli.Exit(fmt.Errorf("invalid log level: %v", loglevel), 1)
				}
				normalLogger = newLogger(cmd.ErrWriter, level, useColorLogger)
			} else {
				normalLogger = slog.New(slog.DiscardHandler)
			}
			slog.SetDefault(normalLogger)

			// The CLI logger carries user-facing, informational one-liners
			// (status, success, errors). By default it formats like a plain
			// printf; when verbose logging is enabled it is the same structured
			// logger as the normal one.
			cliLogger := normalLogger
			if loglevel == "" {
				cliLogger = slog.New(newPrintfHandler(cmd.ErrWriter, slog.LevelDebug, useColorLogger))
			}
			ctx = context.WithValue(ctx, cliLoggerCtxKey{}, cliLogger)
			// Verbose logging shares stderr with any progress rendering, so
			// callers must not animate the terminal in that mode.
			ctx = context.WithValue(ctx, verboseLoggingKey{}, loglevel != "")

			normalLogger.Debug("set colour mode", "stdout", cmdWriter.Profile, "stderr", cmdErrWriter.Profile)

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
					if _, ok := parseLogLevel(s); !ok {
						return cli.Exit(fmt.Errorf("invalid log level: %v", s), 1)
					}
					return nil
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
				Name:        "color",
				Usage:       "colorise text output",
				DefaultText: "auto",
				// TODO: this would need to be inverted...
				// Sources:     cli.NewValueSourceChain(cli.EnvVar("NO_COLOR")),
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

// cliLoggerFromCtx retrieves the CLI logger from the context. It carries
// user-facing, informational one-liners (status, success, errors). The CLI
// logger is intentionally scoped to package cmd (the context key is not
// exported), so user-facing messages can never leak into library code or a
// TUI. The key is always set by the Before hook; if it is missing (a developer
// error) it becomes a no-op ([slog.DiscardHandler]).
func cliLoggerFromCtx(ctx context.Context) *slog.Logger {
	if v := ctx.Value(cliLoggerCtxKey{}); v != nil {
		if logger, ok := v.(*slog.Logger); ok {
			return logger
		}
	}
	return slog.New(slog.DiscardHandler)
}

func colorprofilesFromCtx(ctx context.Context) (writer, errWriter colorprofile.Profile) {
	if v := ctx.Value(cmdWriterColorprofileKey{}); v != nil {
		if profile, ok := v.(colorprofile.Profile); ok {
			writer = profile
		}
	}
	if v := ctx.Value(cmdErrWriterColorprofileKey{}); v != nil {
		if profile, ok := v.(colorprofile.Profile); ok {
			errWriter = profile
		}
	}
	return
}

// NOTE: cmd.ErrWriter is available on every command handler! But by the time
// an action runs, that writer has been replaced by colorprofile's wrapper;
// some consumers (like the progress bar) need it unwrapped though...

// errWriterFromCtx returns the un-wrapped error writer and whether it is a
// terminal. The wrapper applies colour filtering, which strips the ANSI cursor
// control that progress rendering needs; verbose logging also disables
// animation, since both write to the same stream.
func errWriterFromCtx(ctx context.Context) (w io.Writer, interactive bool) {
	if v := ctx.Value(errWriterRawKey{}); v != nil {
		w, _ = v.(io.Writer)
	}
	if v := ctx.Value(errWriterIsTTYKey{}); v != nil {
		interactive, _ = v.(bool)
	}
	if v := ctx.Value(verboseLoggingKey{}); v != nil {
		if verbose, ok := v.(bool); ok && verbose {
			interactive = false
		}
	}
	return w, interactive
}
