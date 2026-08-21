package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/urfave/cli/v3"
)

type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }

// TODO: can we manage to wrap these two with the two hooks?
// type unknownCommandError struct{ name string }
// type unknownFlagError struct{ name string }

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
	cli.VersionPrinter = versionPrinter
	cli.ErrWriter = stderr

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
			return exitErr.ExitCode(), err
		}
		return 1, err
	}

	return 0, nil
}

func main() {
	if exitCode, err := run(context.Background(), os.Args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "\nOperation cancelled by user.")
			// For a cancelled context, do NOT exit with non-zero code
			// TODO: ideally this is wrapper in a cli.Exit as well...
			os.Exit(0)
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(os.Stderr, "\nOperation timed out.")
			os.Exit(exitCode)
			return
		}

		// TODO: handle MultiErrors?
		// TODO: handle unknownCommandError and unknownFlagError
		if _, ok := errors.AsType[usageError](err); ok {
			fmt.Fprintf(os.Stderr, "Incorrect usage: %v\n", err)
		} else {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}

		os.Exit(exitCode)
	}
}
