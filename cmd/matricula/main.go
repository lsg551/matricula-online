package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync/atomic"

	"github.com/charmbracelet/colorprofile"
	"github.com/urfave/cli/v3"
)

// exitCodeInterrupted is the exit status for a cancelled run.
//
// 130 follows the shell convention for a process interrupted by SIGINT;
// SIGTERM uses the same code because signal.NotifyContext currently does not
// distinguish between signals.
const exitCodeInterrupted = 130

type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }

// usageErrorHandler suppresses urfave/cli's default usage rendering on errors.
func usageErrorHandler(_ context.Context, _ *cli.Command, err error, _ bool) error {
	return usageError{err}
}

func applyUsageErrorHandler(c *cli.Command, h cli.OnUsageErrorFunc) {
	if c == nil {
		return
	}
	c.OnUsageError = h
	for _, sub := range c.Commands {
		applyUsageErrorHandler(sub, h)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (exit int, err error) {
	// Save and restore the process-wide default logger so parallel in-process
	// invocations (e.g. the t.Parallel() sub-tests) do not observe each other's
	// --loglevel configuration.
	prevLogger := slog.Default()
	defer slog.SetDefault(prevLogger)

	cmd := newCmd()
	cmd.Writer = stdout
	cmd.ErrWriter = stderr
	cmd.Reader = stdin
	// exitErrHandler prevents urfave/cli from invoking its default handler
	// (cli.HandleExitCoder), which prints to the global cli.ErrWriter and exits.
	applyUsageErrorHandler(cmd, usageErrorHandler)

	cmd.ExitErrHandler = func(context.Context, *cli.Command, error) {}

	if err = cmd.Run(ctx, args); err != nil {
		if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
			// A code-0 exit (cli.Exit("", 0)) stops the command on purpose:
			// that is a success and must not be reported as an error.
			if exitErr.ExitCode() == 0 {
				return 0, nil
			}
			return exitErr.ExitCode(), err
		}
		if errors.Is(err, context.Canceled) {
			return exitCodeInterrupted, err
		}
		return 1, err
	}

	return 0, nil
}

// fatalErrWriter is the colour-filtering stderr resolved by the Before hook.
// It is per-run state stored atomically: tests call run() in parallel and do not
// read it, while main() reads it once after its own run returns.
var fatalErrWriter atomic.Pointer[colorprofile.Writer]

func init() {
	cli.VersionPrinter = versionPrinter
}

// renderFatalError renders the final error once, in plain form. Unlike in-band
// messages it deliberately does not follow --loglevel: it is the process' last
// line of output, not a log record (cf. "Incorrect usage: …" and "Operation
// cancelled by user." in main). Errors raised before the Before hook (e.g. flag
// validation) could not use the ctx logger anyway.
//
// It reuses the color profile the Before hook resolved onto the command's
// stderr (so --color=false is honoured); only if the hook never ran (error
// before bootstrap) do we fall back to detecting it from the environment.
func renderFatalError(err error) {
	// TODO: This may be integrated into the normal logging flow in the future
	// so fatal messages are structured too...
	cw := fatalErrWriter.Load()
	if cw == nil {
		cw = colorprofile.NewWriter(os.Stderr, os.Environ())
	}
	logger := slog.New(newPrintfHandler(cw, slog.LevelError, cw.Profile != colorprofile.NoTTY))
	logger.Error("", "error", err)
}

func main() {
	if exitCode, err := run(context.Background(), os.Args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "\nOperation cancelled by user.")
			os.Exit(exitCode)
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(os.Stderr, "\nOperation timed out.")
			os.Exit(exitCode)
			return
		}

		if _, ok := errors.AsType[usageError](err); ok {
			fmt.Fprintf(os.Stderr, "Incorrect usage: %v\n", err)
		} else {
			renderFatalError(err)
		}

		os.Exit(exitCode)
	}
}
